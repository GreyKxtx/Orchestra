package llm

import (
	"encoding/json"
	"math"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// ModelFacts is what is known of one model at one endpoint. A nil or empty
// field is a fact nobody has stated: it is not "no", and not "free".
type ModelFacts struct {
	Name string
	// PriceIn and PriceOut are USD per million tokens. A provider that says a
	// model is free gives a 0 here.
	PriceIn, PriceOut *float64

	Vision, Tools, Reasoning *bool

	// Local: the server is on this machine or its own network.
	Local *bool
}

// Facts is what the server said of m in its listing, and for a hosted provider
// of the catalogue what the built-in snapshot has beside it. The snapshot is
// not asked about any other server: a local model that shares a hosted one's
// name has no price, and what it can do depends on how it was started.
func (m RemoteModel) Facts(apiBase string) ModelFacts {
	f := ModelFacts{Name: m.reportedName(), Local: endpointIsLocal(apiBase)}
	f.PriceIn, f.PriceOut = m.reportedPrice()
	f.Vision, f.Tools, f.Reasoning = m.reportedAbilities()
	if !IsKnownCloudEndpoint(apiBase) {
		return f
	}
	mi, ok := LookupModelInfo(m.ID)
	if !ok {
		return f
	}
	if f.Name == "" {
		f.Name = mi.Name
	}
	// A variant (":free") has a price of its own, which the snapshot drops.
	if f.PriceIn == nil && f.PriceOut == nil && !strings.Contains(m.ID, ":") {
		f.PriceIn, f.PriceOut = statedPrice(mi.InputPer1M), statedPrice(mi.OutputPer1M)
	}
	if mi.CapsKnown {
		for _, c := range []struct {
			to  **bool
			has bool
		}{{&f.Vision, mi.Vision}, {&f.Tools, mi.Tools}, {&f.Reasoning, mi.Reasoning}} {
			if *c.to == nil {
				*c.to = &c.has
			}
		}
	}
	return f
}

// statedPrice is a price of the snapshot, where 0 means that it has none.
func statedPrice(per1M float64) *float64 {
	if per1M <= 0 {
		return nil
	}
	return &per1M
}

func (m RemoteModel) reportedName() string {
	for _, raw := range []json.RawMessage{m.DisplayName, m.Name} {
		var s string
		if json.Unmarshal(raw, &s) == nil && strings.TrimSpace(s) != "" && s != m.ID {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

// reportedPrice reads OpenRouter's pricing: USD per token, as text. A negative
// one means "it depends". Other shapes are not guessed at.
func (m RemoteModel) reportedPrice() (in, out *float64) {
	var p struct {
		Prompt     string `json:"prompt"`
		Completion string `json:"completion"`
	}
	if json.Unmarshal(m.Pricing, &p) != nil {
		return nil, nil
	}
	per1M := func(s string) *float64 {
		n, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
		if err != nil || n < 0 || math.IsInf(n, 0) || math.IsNaN(n) {
			return nil
		}
		n = math.Round(n*1e12) / 1e6 // no 2.9999999999999996
		return &n
	}
	return per1M(p.Prompt), per1M(p.Completion)
}

// reportedAbilities reads what OpenRouter lists: the kinds of input a model
// takes and the request parameters it supports.
func (m RemoteModel) reportedAbilities() (vision, tools, reasoning *bool) {
	var arch struct {
		Input []string `json:"input_modalities"`
	}
	if json.Unmarshal(m.Architecture, &arch) == nil && len(arch.Input) > 0 {
		has := slices.Contains(arch.Input, "image")
		vision = &has
	}
	var params []string
	if json.Unmarshal(m.SupportedParameters, &params) == nil && len(params) > 0 {
		calls, thinks := slices.Contains(params, "tools"), slices.Contains(params, "reasoning")
		tools, reasoning = &calls, &thinks
	}
	return vision, tools, reasoning
}

// endpointIsLocal goes by the address, not by the provider's name: a local
// server is often configured as "openai", for it speaks the dialect. Nil when
// the address does not tell, as with a tunnel to somebody's own server.
func endpointIsLocal(apiBase string) *bool {
	yes, no := true, false
	base := strings.TrimSpace(apiBase)
	if !strings.Contains(base, "://") {
		base = "http://" + base
	}
	u, err := url.Parse(base)
	if err != nil || u.Hostname() == "" {
		return nil
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || host == "host.docker.internal" {
		return &yes
	}
	if ip := net.ParseIP(host); ip != nil && (ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()) {
		return &yes
	}
	if IsKnownCloudEndpoint(apiBase) || host == "api.cloudflare.com" {
		return &no
	}
	return nil
}

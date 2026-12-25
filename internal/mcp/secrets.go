package mcp

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/orchestra/orchestra/internal/execpolicy"
	"github.com/orchestra/orchestra/internal/mcpauth"
	"github.com/orchestra/orchestra/llm"
)

// shortestSecret is the least a value has to be, in bytes, to be taken out of
// what a server says: "true", "8080" and "debug" are words of any message.
const shortestSecret = 6

const hidden = "***"

// secrets is what a server was given and must not be repeated from it: its
// words reach the settings page, the notices and the logs.
type secrets struct {
	values  []string
	compile sync.Once
	re      *regexp.Regexp // of values, made at the first hide
}

// serverSecrets are the values a local server gets from Orchestra: each one of
// its env, the variables they name, the keys on its command line, and those of
// Orchestra's own environment that go by the name of a secret.
func serverSecrets(command []string, env map[string]string) *secrets {
	s := &secrets{}
	for _, v := range env {
		s.add(os.Expand(v, func(name string) string {
			named := os.Getenv(name)
			s.add(named)
			return named
		}))
	}
	for _, kv := range os.Environ() {
		if name, value, _ := strings.Cut(kv, "="); execpolicy.IsSecretEnvName(name) {
			s.add(value)
		}
	}
	for i, arg := range command {
		s.addInside(arg)
		if i > 0 && reSecretFlag.MatchString(command[i-1]) {
			s.add(arg)
		}
	}
	return s
}

// remoteSecrets are the values a remote server gets: the token, the headers,
// the stored sign-in, and what its address holds.
func remoteSecrets(cfg RemoteConfig) *secrets {
	s := &secrets{}
	s.addInside(cfg.URL)
	if cfg.OAuth {
		if tok, err := mcpauth.LoadToken(cfg.Name); err == nil {
			s.add(tok.AccessToken)
			s.add(tok.RefreshToken)
			s.add(tok.ClientSecret)
		}
		return s
	}
	if cfg.BearerTokenEnv != "" {
		s.add(os.Getenv(strings.TrimSpace(cfg.BearerTokenEnv)))
	}
	for _, v := range cfg.Headers {
		s.add(v)
	}
	return s
}

var (
	reSecretFlag  = regexp.MustCompile(`(?i)^-.*(?:key|token|secret|password|passwd|pwd)$`)
	reSecretField = regexp.MustCompile(`(?i)(?:key|token|secret|password|passwd|pwd)\s*=\s*("[^"]*"|'[^']*'|[^;&\s]+)`)
	reAuthScheme  = regexp.MustCompile(`^[A-Za-z]+\s+(\S+)$`)
)

// add takes a value and what in it is a secret on its own.
func (s *secrets) add(value string) {
	s.addValue(value)
	if m := reAuthScheme.FindStringSubmatch(strings.TrimSpace(value)); m != nil {
		s.addValue(m[1]) // "Bearer …"
	}
	// A server prints a key of many lines line by line.
	if strings.Contains(strings.TrimSpace(value), "\n") {
		for _, line := range strings.Split(value, "\n") {
			s.addValue(line)
		}
	}
	s.addInside(value)
}

// addInside takes the password of an address (scheme://user:password@host) and
// the fields of a connection string or a query (Password=…; ?token=…).
func (s *secrets) addInside(value string) {
	if _, rest, ok := strings.Cut(value, "://"); ok {
		authority, _, _ := strings.Cut(rest, "/")
		if !strings.Contains(authority, "@") {
			authority = rest // a password with a slash that was not encoded
		}
		if at := strings.LastIndex(authority, "@"); at >= 0 {
			if _, password, ok := strings.Cut(authority[:at], ":"); ok && password != "" {
				s.addValue(password)
				// Of any length where it stands as a password.
				if password = asText(password); password != "" {
					s.values = append(s.values, ":"+password+"@")
				}
			}
		}
	}
	for _, m := range reSecretField.FindAllStringSubmatch(value, -1) {
		s.addValue(strings.Trim(m[1], `"'`))
	}
}

func (s *secrets) addValue(value string) {
	value = strings.TrimSpace(value)
	forms := []string{value, percentDecoded(value)}
	if quoted, err := json.Marshal(value); err == nil {
		forms = append(forms, strings.Trim(string(quoted), `"`))
	}
	for _, form := range forms {
		// Before its length is looked at: of bytes that are no text nothing is
		// left, and nothing is found everywhere.
		if form = asText(form); len(form) >= shortestSecret {
			s.values = append(s.values, form)
		}
	}
}

// asText is s without the bytes that are no text, and without the marks they
// become on their way through JSON.
func asText(s string) string {
	return strings.ReplaceAll(strings.ToValidUTF8(s, ""), "\ufffd", "")
}

var rePercent = regexp.MustCompile(`%[0-9A-Fa-f]{2}`)

func percentDecoded(value string) string {
	return rePercent.ReplaceAllStringFunc(value, func(hex string) string {
		var b byte
		_, _ = fmt.Sscanf(hex, "%%%02x", &b)
		return string([]byte{b})
	})
}

// hide is text without the values, each as it is or with any of its characters
// percent-encoded, and without what looks like a key anyway.
func (s *secrets) hide(text string) string {
	s.compile.Do(func() {
		// The longest first: a value can be a part of another.
		values := slices.Clone(s.values)
		slices.SortFunc(values, func(a, b string) int { return len(b) - len(a) })
		var forms []string
		for _, v := range slices.Compact(values) {
			forms = append(forms, percentForms(v))
		}
		if len(forms) > 0 {
			s.re = regexp.MustCompile(strings.Join(forms, "|"))
		}
	})
	if s.re != nil {
		text = s.re.ReplaceAllString(asText(text), hidden)
	}
	return llm.RedactSecrets(text)
}

// percentForms is a pattern of value in which any character but a letter or a
// digit may be percent-encoded, and a space a plus: the escapers of addresses
// do not agree on which are.
func percentForms(value string) string {
	var b strings.Builder
	for _, r := range value {
		if r >= '0' && r <= '9' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' {
			b.WriteRune(r)
			continue
		}
		b.WriteString("(?:" + regexp.QuoteMeta(string(r)) + "|(?i:")
		for _, c := range []byte(string(r)) {
			fmt.Fprintf(&b, "%%%02x", c)
		}
		b.WriteString(")")
		if r == ' ' {
			b.WriteString(`|\+`)
		}
		b.WriteString(")")
	}
	return b.String()
}

// hideIn is err without the values; errors.Is still sees what it was.
func (s *secrets) hideIn(err error) error {
	if text := s.hide(err.Error()); text != err.Error() {
		return &hiddenError{text, err}
	}
	return err
}

type hiddenError struct {
	text string
	err  error
}

func (e *hiddenError) Error() string { return e.text }
func (e *hiddenError) Unwrap() error { return e.err }

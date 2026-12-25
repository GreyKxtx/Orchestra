package wire

import (
	"strings"
)

// mcp.list, mcp.upsert, mcp.delete, mcp.set_disabled, mcp.test, mcp.sign_in, mcp.sign_in_wait, mcp.sign_in_cancel, mcp.search, mcp.prompts, mcp.prompt.get.

// MCPServerParams is the JSON shape for one MCP server (upsert / test).
// Updating a server, mcp.upsert keeps what is not sent: how it is reached
// (url, bearer_token_env, headers, oauth) and what it may ask for (sampling,
// elicitation). A command takes the place of the URL, and another URL starts
// without the old one's token, headers and sign-in. allowed_tools left out
// keeps the server's list, and an empty one allows every tool.
type MCPServerParams struct {
	Name    string   `json:"name"`
	Command []string `json:"command"`
	// URL is a remote server's address (Streamable HTTP), in place of Command.
	URL string `json:"url,omitempty"`
	// BearerTokenEnv names the variable that holds the token, never the token.
	BearerTokenEnv string            `json:"bearer_token_env,omitempty"`
	Headers        map[string]string `json:"headers,omitempty"`
	// OAuth: the server wants a browser sign-in (mcp.sign_in). A client id and
	// scopes set in the config stay; false takes the sign-in back, with them.
	OAuth        *bool             `json:"oauth,omitempty"`
	Env          map[string]string `json:"env,omitempty"`
	Disabled     bool              `json:"disabled,omitempty"`
	CallTimeoutS int               `json:"call_timeout_s,omitempty"`
	AllowedTools []string          `json:"allowed_tools,omitempty"`
}

// MCPListParams is reserved.
type MCPListParams struct{}

// MCPServerView is one row in mcp.list.
type MCPServerView struct {
	Name    string   `json:"name"`
	Command []string `json:"command"`
	URL     string   `json:"url,omitempty"` // a remote server's address, in place of command
	// BearerTokenEnv and OAuth say how a remote server lets Orchestra in; its
	// headers, which can hold a key, are not in the list.
	BearerTokenEnv string            `json:"bearer_token_env,omitempty"`
	OAuth          bool              `json:"oauth,omitempty"`
	Env            map[string]string `json:"env,omitempty"`
	Disabled       bool              `json:"disabled"`
	CallTimeoutS   int               `json:"call_timeout_s,omitempty"`
	AllowedTools   []string          `json:"allowed_tools,omitempty"`
	Status         string            `json:"status"` // running | disabled | error | stopped
	ToolCount      int               `json:"tool_count"`
	Tools          []string          `json:"tools,omitempty"` // discovered tool names (for settings toggles)
	Error          string            `json:"error,omitempty"`
	// MissingEnv is that of mcp.test: a running server can still be without its key.
	MissingEnv []string `json:"missing_env,omitempty"`
}

// MCPListResult is returned by mcp.list.
type MCPListResult struct {
	Servers []MCPServerView `json:"servers"`
}

// MCPUpsertParams adds or updates a server by name.
type MCPUpsertParams struct {
	Server  MCPServerParams `json:"server"`
	Persist *bool           `json:"persist,omitempty"` // default true
}

// MCPUpsertResult is returned after upsert + hot reload.
type MCPUpsertResult struct {
	Servers   []MCPServerView `json:"servers"`
	Persisted bool            `json:"persisted"`
	Warnings  []string        `json:"warnings,omitempty"`
}

// MCPDeleteParams removes a server by name.
type MCPDeleteParams struct {
	Name    string `json:"name"`
	Persist *bool  `json:"persist,omitempty"`
}

// MCPDeleteResult mirrors list after delete.
type MCPDeleteResult struct {
	Servers   []MCPServerView `json:"servers"`
	Persisted bool            `json:"persisted"`
	Warnings  []string        `json:"warnings,omitempty"`
}

// MCPSetDisabledParams toggles disabled.
type MCPSetDisabledParams struct {
	Name     string `json:"name"`
	Disabled bool   `json:"disabled"`
	Persist  *bool  `json:"persist,omitempty"`
}

// MCPSetDisabledResult mirrors list after toggle.
type MCPSetDisabledResult struct {
	Servers   []MCPServerView `json:"servers"`
	Persisted bool            `json:"persisted"`
	Warnings  []string        `json:"warnings,omitempty"`
}

// MCPTestParams probes a server config (or named cfg entry) without persisting.
type MCPTestParams struct {
	Name   string           `json:"name,omitempty"`   // use existing cfg entry
	Server *MCPServerParams `json:"server,omitempty"` // or ad-hoc config
}

// MCPTestResult lists tools from a temporary connection.
type MCPTestResult struct {
	OK      bool     `json:"ok"`
	Name    string   `json:"name"`
	Tools   []string `json:"tools,omitempty"`
	Error   string   `json:"error,omitempty"`
	Elapsed string   `json:"elapsed,omitempty"`
	// MissingEnv names the variables the server's settings refer to that are
	// empty or not set where the core runs. A server can start without its key
	// and fail at the first call, so this is said when OK is true too.
	MissingEnv []string `json:"missing_env,omitempty"`
}

// MCPSignInParams names a configured server with a browser sign-in (oauth).
type MCPSignInParams struct {
	Name string `json:"name"`
}

// MCPSignInResult is a sign-in that has begun. The client opens URL in the
// browser, for the person who asked; mcp.sign_in_wait says how it ended. One
// that did not get as far as a page has no URL, and State and the rest as in
// MCPSignInWaitResult.
type MCPSignInResult struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	URL    string `json:"url,omitempty"`
	State  string `json:"state,omitempty"` // failed | cancelled
	Code   string `json:"code,omitempty"`
	Detail string `json:"detail,omitempty"`
	Error  string `json:"error,omitempty"`
}

// MCPSignInWaitParams names a sign-in by the id mcp.sign_in gave.
type MCPSignInWaitParams struct {
	ID string `json:"id"`
}

// MCPSignInCancelParams names a sign-in by the id mcp.sign_in gave, or by its
// server while there is no answer yet.
type MCPSignInCancelParams struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"name,omitempty"`
}

// MCPSignInWaitResult is how a sign-in ended. The token is never in it.
type MCPSignInWaitResult struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	State string `json:"state"` // signed_in | failed | cancelled
	// Code is why it failed: timeout (nobody signed in), no_page (the server did
	// not say in time where to), bad_page (it gave no web address), refused (by
	// the sign-in page), no_token (from the sign-in server), again (it asks once
	// more), not_asked (it works without a sign-in), not_saved, no_sign_in (the
	// config has none for it), no_secret (the variable in detail is not set),
	// closing (the core), server (anything else it said).
	Code   string `json:"code,omitempty"`
	Detail string `json:"detail,omitempty"` // what is not in the code: a server's words, a name
	Error  string `json:"error,omitempty"`  // the whole of it in English
}

// MCPSearchParams is a text to look for in the public registry of MCP servers.
// The registry is sent that text and nothing else, and only when a person asks:
// a client never searches by itself.
type MCPSearchParams struct {
	Query string `json:"query"`
}

// MCPSearchResult is what the registry has. Every text in it was written by
// whoever published the server: it is shown as text, never as markup.
type MCPSearchResult struct {
	Servers []MCPRegistryServer `json:"servers"`
	More    bool                `json:"more,omitempty"` // there are others: a longer text finds them
	// Problem is why there is no answer: offline | slow | refused | unreadable.
	Problem string `json:"problem,omitempty"`
}

// MCPRegistryServer is an entry of the registry with what adding it saves: one
// command, word by word, or one address.
type MCPRegistryServer struct {
	ID          string                `json:"id"`
	Name        string                `json:"name"` // a name for the config
	Title       string                `json:"title"`
	Description string                `json:"description,omitempty"`
	Publisher   string                `json:"publisher,omitempty"`
	Version     string                `json:"version,omitempty"`
	Homepage    string                `json:"homepage,omitempty"`
	Command     []string              `json:"command,omitempty"`
	URL         string                `json:"url,omitempty"`
	Bearer      bool                  `json:"bearer,omitempty"` // the address wants a token
	Env         []MCPRegistryVariable `json:"env,omitempty"`    // has to be given
	Optional    []string              `json:"optional,omitempty"`
	// Blocked is why it cannot be added from here: package (nothing Orchestra
	// can run), arguments (something is to be filled in), version (not one release
	// by its whole number), characters (signs a shell could read), unsafe.
	Blocked string `json:"blocked,omitempty"`
}

// MCPRegistryVariable is a variable a server has to be given.
type MCPRegistryVariable struct {
	Name   string `json:"name"`
	Value  string `json:"value,omitempty"`
	Secret bool   `json:"secret,omitempty"`
}

// MCPPromptArgView is one argument an MCP prompt accepts.
type MCPPromptArgView struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Required    bool   `json:"required,omitempty"`
}

// MCPPromptCommand is one MCP prompt as a slash command a person can run.
//
// An MCP prompt is the server's own recipe, meant for a human to pick — not
// for the model to call. So it belongs in the command palette next to /model
// and /skill, not in the tool list.
type MCPPromptCommand struct {
	Server      string             `json:"server"`
	Name        string             `json:"name"`
	Description string             `json:"description,omitempty"`
	Arguments   []MCPPromptArgView `json:"arguments,omitempty"`

	// Slash and Hint are the rendered palette row. They travel over the wire
	// so the TUI and the VS Code panel do not each re-derive the formatting
	// and drift apart.
	Slash string `json:"slash,omitempty"`
	Hint  string `json:"hint,omitempty"`
}

// Fill computes the rendered fields.
func (c *MCPPromptCommand) Fill() {
	c.Slash = c.Command()
	c.Hint = c.Describe()
}

// Command returns the slash form. The server is part of the name because two
// servers may well offer a prompt called "review".
func (c MCPPromptCommand) Command() string {
	return "/mcp:" + c.Server + ":" + c.Name
}

// Describe is the palette's right-hand column: the server's description plus
// the argument shape, so the user can see what to type without running it.
// Required arguments are <angled>, optional ones [square].
func (c MCPPromptCommand) Describe() string {
	var args []string
	for _, a := range c.Arguments {
		if a.Required {
			args = append(args, "<"+a.Name+">")
		} else {
			args = append(args, "["+a.Name+"]")
		}
	}
	desc := strings.TrimSpace(c.Description)
	if len(args) == 0 {
		return desc
	}
	shape := strings.Join(args, " ")
	if desc == "" {
		return shape
	}
	return desc + " — " + shape
}

// MCPPromptListParams is reserved.
type MCPPromptListParams struct{}

// MCPPromptListResult is returned by mcp.prompts.
type MCPPromptListResult struct {
	Prompts []MCPPromptCommand `json:"prompts"`
}

// MCPPromptGetParams names the prompt to render. Args is the raw text typed
// after the command; the core maps it onto the prompt's declared arguments.
type MCPPromptGetParams struct {
	Server string `json:"server"`
	Name   string `json:"name"`
	Args   string `json:"args,omitempty"`
}

// MCPPromptGetResult carries the text to send as the user's turn.
type MCPPromptGetResult struct {
	Text string `json:"text"`
}

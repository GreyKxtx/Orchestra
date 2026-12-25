package mcp

import (
	"fmt"
	"os"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/mcpauth"
)

// SignInConfig is what the browser sign-in to a configured server needs,
// whoever asks for it.
func SignInConfig(srv config.MCPServerConfig) (mcpauth.LoginConfig, error) {
	if srv.OAuth == nil {
		return mcpauth.LoginConfig{}, mcpauth.Failed(mcpauth.FailedNoSignIn, fmt.Sprintf("mcp server %q has no browser sign-in: there is no oauth: block for it in the config", srv.Name), "")
	}
	if srv.URL == "" {
		return mcpauth.LoginConfig{}, mcpauth.Failed(mcpauth.FailedNoSignIn, fmt.Sprintf("mcp server %q: a sign-in requires url (a remote server)", srv.Name), "")
	}
	var secret string
	if env := srv.OAuth.ClientSecretEnv; env != "" {
		if secret = os.Getenv(env); secret == "" {
			return mcpauth.LoginConfig{}, mcpauth.Failed(mcpauth.FailedNoSecret, fmt.Sprintf("mcp server %q: the variable of client_secret_env is empty or unset", srv.Name), env)
		}
	}
	return mcpauth.LoginConfig{
		ServerName: srv.Name, ServerURL: srv.URL,
		ClientID: srv.OAuth.ClientID, ClientSecret: secret, Scopes: srv.OAuth.Scopes,
	}, nil
}

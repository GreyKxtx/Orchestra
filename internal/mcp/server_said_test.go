package mcp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/orchestra/orchestra/internal/mcpauth"
	"github.com/orchestra/orchestra/internal/toolspec"
)

// The shapes the SDK gives its errors that no small server can bring about on
// demand. "said" stands for the server's text: it is marked, or not there.
func TestServerSaid_WhatTheSDKQuotes(t *testing.T) {
	rejected := &jsonrpc.Error{Code: -32005, Message: "rejected by transport"}
	closing := &jsonrpc.Error{Code: -32004, Message: "server is closing"}
	for name, tc := range map[string]struct {
		err     error
		foreign bool
		want    string
	}{
		"sign-in that quotes the server": {fmt.Errorf("%w: %w", rejected, errors.New("oauth2: said")), false, "sign-in failed"},
		"no sign-in yet":                 {fmt.Errorf("said: %w: %w", rejected, fmt.Errorf("said: %w", mcpauth.ErrNotAuthenticated)), false, "not authenticated, run: orchestra mcp login s"},
		"closed, quoting the last error": {fmt.Errorf("%w: calling: %v", mcpsdk.ErrConnectionClosed, "said"), false, "closed the connection"},
		"closed while it was asked":      {fmt.Errorf("%w: said: %w", closing, io.EOF), false, "closed the connection"},
		"session named by the server":    {fmt.Errorf("session said: %w", mcpsdk.ErrSessionMissing), false, "session"},
		"stopped by the caller":          {errors.Join(context.Canceled, errors.New("said")), false, "canceled"},
		"an answer beside a stop":        {errors.Join(context.Canceled, &jsonrpc.Error{Code: 1, Message: "said"}), true, ""},
		"an answer inside a rejection":   {fmt.Errorf("%w: %w", rejected, &jsonrpc.Error{Code: 1, Message: "said"}), true, ""},
		"an answer with the SDK's code":  {&jsonrpc.Error{Code: -32004, Message: "said"}, true, ""},
		"not known":                      {errors.New("decoding result: said"), true, ""},
	} {
		got := (&RemoteClient{name: "s"}).serverSaid(tc.err)
		var foreign *toolspec.ForeignError
		if errors.As(got, &foreign) != tc.foreign {
			t.Errorf("%s: foreign %v: %v", name, !tc.foreign, got)
		}
		if !tc.foreign && (strings.Contains(got.Error(), "said") || !strings.Contains(got.Error(), tc.want)) {
			t.Errorf("%s: %v", name, got)
		}
		if name == "stopped by the caller" && !errors.Is(got, context.Canceled) {
			t.Errorf("%s: the stop is lost: %v", name, got)
		}
	}
}

package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/mcp"
	"github.com/spf13/cobra"
)

var mcpCmd = &cobra.Command{
	Use:   "mcp",
	Short: "Inspect MCP (Model Context Protocol) servers",
	Long: `Commands for configuring and inspecting MCP servers.

Servers come from two places: .orchestra.yml's own mcp.servers, and a
.mcp.json in the project root (the manifest Claude Code, Cursor, and other
MCP clients already read) — a server configured there works here too,
without retyping it. A name defined in both places uses .orchestra.yml's
version.

  mcp:
    servers:
      - name: myserver
        command: ["npx", "-y", "@modelcontextprotocol/server-filesystem", "/tmp"]
        env:
          API_KEY: "${MY_API_KEY}"
      - name: other-server
        command: ["./bin/my-mcp-server"]
        disabled: true

Use 'orchestra mcp add/remove/get' to manage .orchestra.yml's servers from
the command line instead of hand-editing the file.
`,
}

var mcpListToolsCmd = &cobra.Command{
	Use:   "list-tools",
	Short: "List all tools from configured MCP servers",
	Long:  "Connect to all enabled MCP servers and list their available tools.",
	Args:  cobra.NoArgs,
	RunE:  runMCPListTools,
}

func init() {
	mcpCmd.AddCommand(mcpListToolsCmd)
	rootCmd.AddCommand(mcpCmd)
}

func runMCPListTools(cmd *cobra.Command, args []string) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	cfg, err := config.Load(filepath.Join(cwd, ".orchestra.yml"))
	if err != nil {
		return fmt.Errorf("config: %w (run 'orchestra init' first)", err)
	}
	return printMCPTools(cmd.Context(), cmd.OutOrStdout(), cfg.MCP, cwd)
}

func printMCPTools(ctx context.Context, w io.Writer, cfg config.MCPConfig, workDir string) error {
	if len(cfg.Servers) == 0 {
		fmt.Fprintln(w, "No MCP servers configured in .orchestra.yml")
		fmt.Fprintln(w)
		fmt.Fprintln(w, "Add servers under the 'mcp:' section:")
		fmt.Fprintln(w)
		fmt.Fprintln(w, "  mcp:")
		fmt.Fprintln(w, "    servers:")
		fmt.Fprintln(w, "      - name: myserver")
		fmt.Fprintln(w, `        command: ["npx", "-y", "@modelcontextprotocol/server-filesystem", "/tmp"]`)
		return nil
	}

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	for _, srv := range mcp.Probe(ctx, cfg, workDir) {
		switch {
		case srv.Disabled:
			fmt.Fprintf(w, "▷ %s [disabled]\n\n", srv.Name)
			continue
		case srv.Err != nil:
			fmt.Fprintf(w, "▷ %s [did not start: %v]\n\n", srv.Name, srv.Err)
			continue
		}
		plural := "s"
		if len(srv.Tools) == 1 {
			plural = ""
		}
		fmt.Fprintf(w, "▶ %s (%d tool%s)\n", srv.Name, len(srv.Tools), plural)
		for _, def := range srv.Tools {
			fmt.Fprintf(w, "  %-42s %s\n", def.Function.Name, def.Function.Description)
		}
		fmt.Fprintln(w)
	}
	return nil
}

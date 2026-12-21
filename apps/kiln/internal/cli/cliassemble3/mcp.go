package cliassemble3

import (
	"context"
	"errors"
	"flag"
	"io"
	"runtime/debug"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
)

var McpCommand = &cliassemble2.Command{
	Name:    "mcp",
	Summary: "Serve check, inspect, build, render, views and compare as Model Context Protocol tools, the agent skill as a prompt and resources, and each format's spec and schema as resources, over stdin and stdout, running each call as its own kiln process",
	Define:  defineMCP,
	NoStep:  "kiln mcp serves until its client goes away",
}

func defineMCP(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	return func(args []string) error {
		if len(args) != 0 {
			return clicore.Usagef("mcp takes no arguments, got %d", len(args))
		}
		t := &mcp.IOTransport{Reader: io.NopCloser(a.Stdin), Writer: clibakemaps.NopWriteCloser{Writer: a.Stdout}}
		err := NewMCPServer(a).Run(context.Background(), t)
		if errors.Is(err, io.EOF) || errors.Is(err, mcp.ErrConnectionClosed) {
			return nil
		}
		return err
	}
}

// newMCPServer returns the MCP server of kiln mcp, its tools running kiln as the executable of a.
func NewMCPServer(a *cliassemble2.App) *mcp.Server {
	version := "devel"
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" {
		version = bi.Main.Version
	}
	s := mcp.NewServer(&mcp.Implementation{Name: "kiln", Version: version}, &mcp.ServerOptions{Instructions: clibakemaps.McpInstructions})
	clibakemaps.AddMCPSkill(s)
	clibakemaps.AddMCPFormatResources(s)
	for _, t := range clibakemaps.McpTools {
		props := map[string]any{"path": clibakemaps.McpPath, "text": clibakemaps.McpText, "dir": clibakemaps.McpDir, "args": clibakemaps.McpArgs}
		if t.FileOnly {
			props = map[string]any{"path": clibakemaps.McpPath, "dir": clibakemaps.McpDirFile, "args": clibakemaps.McpArgs}
		}
		for k, v := range t.Props {
			props[k] = v
		}
		schema := map[string]any{"type": "object", "properties": props}
		s.AddTool(&mcp.Tool{Name: t.Name, Description: t.Desc, InputSchema: schema}, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return a.CallMCPTool(ctx, t, req.Params.Arguments)
		})
	}
	return s
}

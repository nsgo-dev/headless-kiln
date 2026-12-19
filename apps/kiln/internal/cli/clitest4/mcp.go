package clitest4

import (
	"context"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
)

// mcpSession connects a client to kiln mcp's server over the SDK's in-memory transport; each tool call runs the test binary as kiln.
func McpSession(t *testing.T) *mcp.ClientSession {
	t.Helper()
	t.Setenv(clitest2.RunAsKiln, "1")
	ctx := context.Background()
	st, ct := mcp.NewInMemoryTransports()
	ss, err := cliassemble3.NewMCPServer(&cliassemble2.App{}).Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ss.Close() })
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v0"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs
}

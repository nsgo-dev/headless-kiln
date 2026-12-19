package clitest2

import (
	"bytes"
	"context"
	"os"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// callTool calls the tool name with args and returns its result and its first text content.
func CallTool(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) (*mcp.CallToolResult, string) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if len(res.Content) == 0 {
		t.Fatalf("%s: no content", name)
	}
	text, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("%s: first content is %T", name, res.Content[0])
	}
	return res, text.Text
}

// assertImageContent checks that res is a report followed by the PNG at path as an image.
func AssertImageContent(t *testing.T, res *mcp.CallToolResult, path string) {
	t.Helper()
	if len(res.Content) != 2 {
		t.Fatalf("%d contents, want the report and an image", len(res.Content))
	}
	img, ok := res.Content[1].(*mcp.ImageContent)
	want, err := os.ReadFile(path)
	if !ok || err != nil || img.MIMEType != "image/png" || !bytes.Equal(img.Data, want) {
		t.Errorf("image content %T does not hold %s: %v", res.Content[1], path, err)
	}
}

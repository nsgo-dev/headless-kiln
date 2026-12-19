package clitest3

import (
	"os"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// parseBlocks returns the fenced code blocks of a Markdown document in order.
func ParseBlocks(t *testing.T, path string) []clitest1.MdBlock {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(data), "\n")
	var blocks []clitest1.MdBlock
	marker := ""
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if m := clitest1.MarkerRE.FindStringSubmatch(line); m != nil {
			marker = m[1]
			continue
		}
		if !strings.HasPrefix(line, "```") {
			if strings.TrimSpace(line) != "" && marker != "" {
				t.Fatalf("%s:%d: a kiln marker must be followed directly by a code block", path, i)
			}
			continue
		}
		b := clitest1.MdBlock{Lang: strings.TrimPrefix(line, "```"), Marker: marker, Line: i + 1}
		marker = ""
		var body []string
		for i++; i < len(lines) && lines[i] != "```"; i++ {
			body = append(body, lines[i])
		}
		if i == len(lines) {
			t.Fatalf("%s:%d: code block is not closed", path, b.Line)
		}
		b.Body = strings.Join(body, "\n") + "\n"
		blocks = append(blocks, b)
	}
	return blocks
}

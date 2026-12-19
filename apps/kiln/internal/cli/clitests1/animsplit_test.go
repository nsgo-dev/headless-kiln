package clitests1

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestAnimSplitCLIJSONAndText(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "monolith.glb")
	outJSON := filepath.Join(dir, "split_json.glb")
	outText := filepath.Join(dir, "split_text.glb")
	clitest1.AsplWriteTestGLB(t, inPath)

	var stdout, stderr strings.Builder
	code := cliassetgraph.Run([]string{
		"animsplit", inPath,
		"-ranges", "idle:0-1.2,walk:1.2-2.0,attack:2.0-2.8",
		"-o", outJSON,
		"-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("animsplit -json exited %d: stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var parsed struct {
		OK              bool   `json:"ok"`
		Command         string `json:"command"`
		SourceClip      string `json:"sourceClip"`
		ClipsCreated    int    `json:"clipsCreated"`
		TotalAnimations int    `json:"totalAnimations"`
		Clips           []struct {
			Name     string  `json:"name"`
			Duration float64 `json:"duration"`
			Channels int     `json:"channels"`
		} `json:"clips"`
	}
	if err := json.Unmarshal([]byte(stdout.String()), &parsed); err != nil {
		t.Fatalf("invalid json output: %v\n%s", err, stdout.String())
	}
	if !parsed.OK || parsed.Command != "animsplit" || parsed.SourceClip != "Take 001" {
		t.Fatalf("unexpected envelope: %+v", parsed)
	}
	if parsed.ClipsCreated != 3 || parsed.TotalAnimations != 3 || len(parsed.Clips) != 3 {
		t.Fatalf("unexpected clip counts: %+v", parsed)
	}

	// Verify frame-based split with -keep-source in text mode.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{
		"animsplit", inPath,
		"-fps", "30",
		"-frames", "idle:0-36,walk:36-60",
		"-keep-source",
		"-o", outText,
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("animsplit -frames exited %d: stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "created=2 total=3") {
		t.Fatalf("unexpected text stdout: %s", stdout.String())
	}

	raw, err := os.ReadFile(outText)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(doc.Animations) != 3 {
		t.Fatalf("len(doc.Animations) = %d, want 3", len(doc.Animations))
	}
}

func TestAnimSplitCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "monolith.glb")
	outPath := filepath.Join(dir, "out.glb")
	clitest1.AsplWriteTestGLB(t, inPath)

	cases := [][]string{
		{"animsplit"},
		{"animsplit", inPath, "-o", outPath},
		{"animsplit", inPath, "-ranges", "idle:0-1", "-frames", "idle:0-30", "-o", outPath},
		{"animsplit", inPath, "-ranges", "idle:0-1"},
		{"animsplit", inPath, "-frames", "idle:0-30", "-fps", "0", "-o", outPath},
		{"animsplit", inPath, "-ranges", "badspec", "-o", outPath},
	}
	for _, args := range cases {
		var stdout, stderr strings.Builder
		code := cliassetgraph.Run(args, nil, &stdout, &stderr)
		if code != clicore.ExitUsage {
			t.Errorf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, clicore.ExitUsage, stderr.String())
		}
	}
}

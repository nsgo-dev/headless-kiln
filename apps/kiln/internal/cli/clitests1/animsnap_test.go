package clitests1

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestAnimSnapCLIEndToEnd(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "walk.glb")
	outPath := filepath.Join(dir, "walk_step2.glb")
	clitest1.WriteAnimSnapTestGLB(t, inPath)

	code, stdout, stderr := clitest1.RunCapture(t, "animsnap", inPath, "-fps", "30", "-step", "2", "-stepped", "-o", outPath, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("animsnap exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}

	var resp struct {
		OK                bool    `json:"ok"`
		Command           string  `json:"command"`
		ClipsProcessed    int     `json:"clipsProcessed"`
		ChannelsSnapped   int     `json:"channelsSnapped"`
		KeyframesBefore   int     `json:"keyframesBefore"`
		KeyframesAfter    int     `json:"keyframesAfter"`
		DuplicatesRemoved int     `json:"duplicatesRemoved"`
		MaxTimeShiftMs    float64 `json:"maxTimeShiftMs"`
		FPS               float64 `json:"fps"`
		Step              int     `json:"step"`
		Stepped           bool    `json:"stepped"`
	}
	if err := json.Unmarshal([]byte(stdout), &resp); err != nil {
		t.Fatalf("parse json: %v\nstdout=%s", err, stdout)
	}
	if !resp.OK || resp.Command != "animsnap" || resp.ClipsProcessed != 1 || resp.ChannelsSnapped != 1 {
		t.Fatalf("unexpected envelope: %+v", resp)
	}
	if resp.FPS != 30 || resp.Step != 2 || !resp.Stepped || resp.DuplicatesRemoved == 0 {
		t.Fatalf("unexpected snap metrics: %+v", resp)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("load output glb: %v", err)
	}
	if doc.Animations[0].Channels[0].Interpolation != gltf.InterpolationStep {
		t.Fatalf("expected STEP interpolation, got %v", doc.Animations[0].Channels[0].Interpolation)
	}
}

func TestAnimSnapCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "walk.glb")
	outPath := filepath.Join(dir, "out.glb")
	clitest1.WriteAnimSnapTestGLB(t, inPath)

	code, _, stderr := clitest1.RunCapture(t, "animsnap", inPath)
	if code != clicore.ExitUsage || !strings.Contains(stderr, "-o") {
		t.Fatalf("missing -o: code=%d stderr=%s", code, stderr)
	}

	code, _, stderr = clitest1.RunCapture(t, "animsnap", inPath, "-fps", "500", "-o", outPath)
	if code != clicore.ExitUsage || !strings.Contains(stderr, "-fps") {
		t.Fatalf("bad -fps: code=%d stderr=%s", code, stderr)
	}

	code, _, stderr = clitest1.RunCapture(t, "animsnap", inPath, "-step", "0", "-o", outPath)
	if code != clicore.ExitUsage || !strings.Contains(stderr, "-step") {
		t.Fatalf("bad -step: code=%d stderr=%s", code, stderr)
	}

	code, _, stderr = clitest1.RunCapture(t, "animsnap", inPath, "-mode", "invalid", "-o", outPath)
	if code != clicore.ExitUsage || !strings.Contains(stderr, "-mode") {
		t.Fatalf("bad -mode: code=%d stderr=%s", code, stderr)
	}

	code, stdout, _ := clitest1.RunCapture(t, "animsnap", inPath, "-clip", "missing", "-o", outPath, "-json")
	if code != clicore.ExitFailed {
		t.Fatalf("missing clip: code=%d want %d", code, clicore.ExitFailed)
	}
	var failDoc struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(stdout), &failDoc); err != nil {
		t.Fatalf("parse failure json: %v\nstdout=%s", err, stdout)
	}
	if failDoc.OK || failDoc.Error == "" {
		t.Fatalf("expected error json, got %+v", failDoc)
	}
}

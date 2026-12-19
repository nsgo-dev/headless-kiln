package clitests7

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMorphAnimCLISuccessAndJSON(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "face.glb")
	outPath := filepath.Join(dir, "face_anim.glb")
	clitest2.ManmTestWriteMorphGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"morphanim", inPath,
		"-clip", "happy",
		"-target", "smile",
		"-curve", "breathe",
		"-duration", "2.0",
		"-fps", "10",
		"-amp", "0.9",
		"-cycles", "1",
		"-o", outPath,
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var parsed struct {
		OK              bool    `json:"ok"`
		Command         string  `json:"command"`
		Clip            string  `json:"clip"`
		TargetIndex     int     `json:"targetIndex"`
		TargetName      string  `json:"targetName"`
		TargetCount     int     `json:"targetCount"`
		Curve           string  `json:"curve"`
		Keyframes       int     `json:"keyframes"`
		TotalAnimations int     `json:"totalAnimations"`
		Duration        float64 `json:"duration"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &parsed); err != nil {
		t.Fatalf("json.Unmarshal: %v\n%s", err, stdout.String())
	}
	if !parsed.OK || parsed.Command != "morphanim" || parsed.Clip != "happy" || parsed.TargetIndex != 1 || parsed.TargetName != "smile" || parsed.TargetCount != 2 || parsed.TotalAnimations != 1 {
		t.Fatalf("unexpected json response: %+v", parsed)
	}

	// Append a second clip using -curve keys and -replace=false.
	outPath2 := filepath.Join(dir, "face_anim2.glb")
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{
		"morphanim", outPath,
		"-clip", "wink",
		"-target", "0",
		"-curve", "keys",
		"-keys", "0:0,0.5:1,1.0:0",
		"-duration", "1.0",
		"-fps", "10",
		"-o", outPath2,
	}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("keys exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	if !strings.Contains(stdout.String(), "animations=2") {
		t.Fatalf("expected animations=2 in stdout, got %q", stdout.String())
	}

	b, err := os.ReadFile(outPath2)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Animations) != 2 {
		t.Fatalf("expected 2 animations, got %d", len(doc.Animations))
	}
}

func TestMorphAnimCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "face.glb")
	outPath := filepath.Join(dir, "out.glb")
	clitest2.ManmTestWriteMorphGLB(t, inPath)

	badArgs := [][]string{
		{"morphanim"},
		{"morphanim", inPath},
		{"morphanim", inPath, "-o", outPath, "-curve", "bogus"},
		{"morphanim", inPath, "-o", outPath, "-curve", "keys"},
		{"morphanim", inPath, "-o", outPath, "-curve", "breathe", "-keys", "0:0,1:1"},
		{"morphanim", inPath, "-o", outPath, "-amp", "1.5"},
	}
	for _, args := range badArgs {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, clicore.ExitUsage, stderr.String())
		}
	}
}

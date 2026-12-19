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

func TestAnimSmoothCLIJSONAndText(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "walk.glb")
	outJSON := filepath.Join(dir, "smooth_json.glb")
	outText := filepath.Join(dir, "smooth_text.glb")
	clitest1.AsmtWriteTestGLB(t, inPath)

	// 1. JSON mode with Gaussian smoothing.
	code, stdout, stderr := clitest1.RunCapture(t, "animsmooth", inPath,
		"-clip", "walk",
		"-method", "gaussian",
		"-window", "5",
		"-sigma", "1.2",
		"-iterations", "2",
		"-strength", "0.8",
		"-o", outJSON,
		"-json",
	)
	if code != clicore.ExitOK {
		t.Fatalf("animsmooth json exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}

	var resp struct {
		OK                  bool    `json:"ok"`
		Command             string  `json:"command"`
		Method              string  `json:"method"`
		Window              int     `json:"window"`
		Iterations          int     `json:"iterations"`
		Strength            float64 `json:"strength"`
		ClipsProcessed      int     `json:"clipsProcessed"`
		ChannelsSmoothed    int     `json:"channelsSmoothed"`
		KeyframesSmoothed   int     `json:"keyframesSmoothed"`
		MaxPositionDelta    float64 `json:"maxPositionDelta"`
		MaxRotationDegDelta float64 `json:"maxRotationDegDelta"`
	}
	if err := json.Unmarshal([]byte(stdout), &resp); err != nil {
		t.Fatalf("unmarshal json: %v\nstdout=%s", err, stdout)
	}
	if !resp.OK || resp.Command != "animsmooth" {
		t.Fatalf("unexpected envelope: %+v", resp)
	}
	if resp.Method != "gaussian" || resp.Window != 5 || resp.Iterations != 2 || resp.Strength != 0.8 {
		t.Fatalf("unexpected params in report: %+v", resp)
	}
	if resp.ClipsProcessed != 1 || resp.ChannelsSmoothed != 2 || resp.KeyframesSmoothed != 14 {
		t.Fatalf("unexpected counts: %+v", resp)
	}
	if resp.MaxPositionDelta <= 0 || resp.MaxRotationDegDelta <= 0 {
		t.Fatalf("expected positive deltas: %+v", resp)
	}

	glbBytes, err := os.ReadFile(outJSON)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(glbBytes, nil)
	if err != nil {
		t.Fatalf("load output glb: %v", err)
	}
	if len(doc.Animations) != 1 || doc.Animations[0].Name != "walk" {
		t.Fatalf("unexpected animations in output: %d", len(doc.Animations))
	}

	// 2. Text mode with box + loop + unlocked ends.
	code, stdout, stderr = clitest1.RunCapture(t, "animsmooth", inPath,
		"-method", "box",
		"-window", "3",
		"-lock-ends=false",
		"-loop",
		"-channels", "translation,rotation",
		"-o", outText,
	)
	if code != clicore.ExitOK {
		t.Fatalf("animsmooth text exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, "animsmooth:") || !strings.Contains(stdout, "wrote "+outText) {
		t.Fatalf("unexpected text stdout: %s", stdout)
	}
}

func TestAnimSmoothCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "walk.glb")
	outPath := filepath.Join(dir, "out.glb")
	clitest1.AsmtWriteTestGLB(t, inPath)

	usageCases := [][]string{
		{"animsmooth", inPath},
		{"animsmooth", inPath, "-window", "4", "-o", outPath},
		{"animsmooth", inPath, "-method", "bogus", "-o", outPath},
		{"animsmooth", inPath, "-sigma", "0", "-o", outPath},
		{"animsmooth", inPath, "-iterations", "25", "-o", outPath},
		{"animsmooth", inPath, "-strength", "0", "-o", outPath},
		{"animsmooth", inPath, "-strength", "1.5", "-o", outPath},
		{"animsmooth", inPath, "-channels", "bogus", "-o", outPath},
	}
	for _, args := range usageCases {
		code, _, _ := clitest1.RunCapture(t, args...)
		if code != clicore.ExitUsage {
			t.Fatalf("args=%v exit=%d, want ExitUsage", args, code)
		}
	}

	// Missing clip fails with ExitFailed and valid JSON envelope.
	code, stdout, _ := clitest1.RunCapture(t, "animsmooth", inPath, "-clip", "missing", "-o", outPath, "-json")
	if code != clicore.ExitFailed {
		t.Fatalf("missing clip exit=%d, want ExitFailed", code)
	}
	var errResp struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(stdout), &errResp); err != nil {
		t.Fatalf("unmarshal error json: %v\nstdout=%s", err, stdout)
	}
	if errResp.OK || !strings.Contains(errResp.Error, "not found") {
		t.Fatalf("unexpected error envelope: %+v", errResp)
	}
}

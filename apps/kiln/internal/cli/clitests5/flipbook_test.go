package clitests5

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climatops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
)

func TestFlipbookCLIJSONAndNormalMap(t *testing.T) {
	dir := t.TempDir()
	colorPath := filepath.Join(dir, "fire.png")
	normalPath := filepath.Join(dir, "fire_normal.png")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"gen", "tex", "flipbook",
		"-effect", "fire",
		"-o", colorPath,
		"-normal-out", normalPath,
		"-grid", "4x4",
		"-cell-size", "32",
		"-fps", "30",
		"-seed", "7",
		"-color", "#ff6622",
		"-loop",
		"-json",
	}, bytes.NewReader(nil), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("flipbook exit %d; stderr:\n%s\nstdout:\n%s", code, stderr.String(), stdout.String())
	}

	var doc climatops.FlipbookResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" {
		t.Fatalf("unexpected envelope: %+v", doc.JSONResult)
	}
	if doc.Effect != "fire" || doc.Cols != 4 || doc.Rows != 4 || doc.Frames != 16 ||
		doc.CellSize != 32 || doc.Width != 128 || doc.Height != 128 || doc.FPS != 30 ||
		!doc.Loop || doc.Output != colorPath || doc.NormalOutput != normalPath {
		t.Fatalf("unexpected flipbook JSON result: %+v", doc)
	}

	for _, p := range []string{colorPath, normalPath} {
		f, err := os.Open(p)
		if err != nil {
			t.Fatalf("open %s: %v", p, err)
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatalf("decode %s: %v", p, err)
		}
		if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
			t.Fatalf("%s bounds = %v, want 128x128", p, img.Bounds())
		}
	}
}

func TestFlipbookCLIAllEffectsAndDefaultLoop(t *testing.T) {
	dir := t.TempDir()
	for _, eff := range mediatrimsheet.FlipbookEffects() {
		out := filepath.Join(dir, eff+".png")
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run([]string{
			"gen", "tex", "flipbook",
			"-effect", eff,
			"-o", out,
			"-grid", "2x2",
			"-cell-size", "24",
			"-json",
		}, bytes.NewReader(nil), &stdout, &stderr)
		if code != clicore.ExitOK {
			t.Fatalf("flipbook -effect %s exit %d: %s", eff, code, stderr.String())
		}
		var doc climatops.FlipbookResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json for %s: %v", eff, err)
		}
		wantLoop := mediatrimsheet.DefaultFlipbookLoop(mediatrimsheet.FlipbookEffect(eff))
		if doc.Loop != wantLoop {
			t.Fatalf("effect %s default loop = %t, want %t", eff, doc.Loop, wantLoop)
		}
		if doc.NormalOutput != "" {
			t.Fatalf("effect %s expected empty normalOutput, got %q", eff, doc.NormalOutput)
		}
	}
}

func TestFlipbookCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := [][]string{
		{"gen", "tex", "flipbook"},
		{"gen", "tex", "flipbook", "-o", filepath.Join(dir, "out.jpg")},
		{"gen", "tex", "flipbook", "-effect", "unknown", "-o", filepath.Join(dir, "out.png")},
		{"gen", "tex", "flipbook", "-grid", "bad", "-o", filepath.Join(dir, "out.png")},
		{"gen", "tex", "flipbook", "-fps", "0", "-o", filepath.Join(dir, "out.png")},
		{"gen", "tex", "flipbook", "-o", filepath.Join(dir, "out.png"), "extra"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run(append(args, "-json"), bytes.NewReader(nil), &stdout, &stderr)
		if code != clicore.ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d)", args, code, clicore.ExitUsage)
		}
		var env clicore.JSONResult
		if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
			t.Fatalf("args %v: invalid json failure envelope: %v\n%s", args, err, stdout.String())
		}
		if env.OK || env.Error == "" {
			t.Fatalf("args %v: expected ok=false with error, got %+v", args, env)
		}
	}
}

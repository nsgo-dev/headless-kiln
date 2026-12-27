package clitests4

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenespline"
)

func runCurveSection(t *testing.T, args ...string) (int, clidraw.CurveResult) {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := cliassetgraph.Run(append([]string{"curve", "-json"}, args...), bytes.NewReader(nil), &out, &errBuf)
	var doc clidraw.CurveResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("curve %v: %v\n%s%s", args, err, out.String(), errBuf.String())
	}
	return code, doc
}

// TestCurveSections sweeps every profile kiln curve took over from kiln gen mesh spline.
func TestCurveSections(t *testing.T) {
	dir := t.TempDir()
	for _, profile := range scenespline.SplineProfiles() {
		args := []string{"-profile", profile, "-points", "0,0,0;5,0.5,2;10,0,-1;15,0,0", "-segments", "8", "-uv-scale", "1.2", "-o", filepath.Join(dir, profile+".glb")}
		if profile == scenespline.SplineProfileCustom {
			args = append(args, "-profile-points", "-0.3,0;0.3,0;0.2,0.5;-0.2,0.5")
		}
		code, doc := runCurveSection(t, args...)
		if code != clicore.ExitOK || doc.Stats.Profile != profile || doc.Stats.ControlPoints != 4 || !doc.Stats.Caps || !doc.Stats.HasTangents || doc.Bytes == 0 {
			t.Errorf("-profile %s: exit %d, %+v", profile, code, doc)
			continue
		}
		if doc.Section == nil || doc.Section.Width <= 0 || len(doc.Section.Materials) == 0 || len(doc.Section.Materials) != doc.Materials {
			t.Errorf("-profile %s: section %+v with %d materials", profile, doc.Section, doc.Materials)
		}
	}
	code, doc := runCurveSection(t, "-profile", "track", "-points", "0,0,0;10,0,0;16,0,8;10,0,16;0,0,16;-6,0,8", "-closed", "-segments", "10", "-width", "3.6", "-height", "0.5", "-bank", "22", "-o", filepath.Join(dir, "loop.glb"))
	if code != clicore.ExitOK || !doc.Stats.Closed || doc.Stats.Caps || doc.Section.MaxBankDeg < 21.5 || doc.Section.MaxBankDeg > 22.5 {
		t.Errorf("a banked loop: exit %d, %+v, section %+v", code, doc.Stats, doc.Section)
	}
	if code, doc := runCurveSection(t, "-profile", "guardrail", "-preset", "s-curve", "-o", filepath.Join(dir, "preset.glb")); code != clicore.ExitOK || doc.Stats.ControlPoints != 4 {
		t.Errorf("-preset: exit %d, %+v", code, doc.Stats)
	}
}

func TestCurveSectionUsage(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out.glb")
	for _, args := range [][]string{
		{"-profile", "curb"},
		{"-profile", "curb", "-points", "0,0,0;5,0,0", "-taper", "0.5"},
		{"-profile", "curb", "-points", "0,0,0;5,0,0", "-color", "#ffffff"},
		{"-profile", "curb", "-points", "0,0,0;5,0,0", "-profile-points", "0,0;1,0"},
		{"-profile", "curb", "-points", "0,0,0;5,0,0", "-preset", "arch"},
		{"-profile", "curb", "-points", "0,0,0;5,0,0", "-bank", "90"},
		{"-profile", "curb", "path.curve.yaml"},
		{"-points", "0,0,0;5,0,0", "-profile-points", "0,0;1,0"},
		{"-points", "0,0,0;5,0,0", "-profile", "custom", "-profile-points", "0,0;1,0", "-twist", "90"},
		{"-points", "0,0,0;5,0,0", "-bank", "10"},
	} {
		if code, _ := runCurveSection(t, append(args, "-o", out)...); code != clicore.ExitUsage {
			t.Errorf("curve %v: exit %d, want %d", args, code, clicore.ExitUsage)
		}
	}
}

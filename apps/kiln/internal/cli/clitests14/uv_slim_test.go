package clitests14

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
)

func TestUVSlimCLI(t *testing.T) {
	dir := t.TempDir()
	rock := filepath.Join(dir, "rock.glb")
	if code, _, stderr := clitest1.RunCapture(t, "gen", "mesh", "rock", "-o", rock); code != clicore.ExitOK {
		t.Fatalf("rock: exit %d, stderr=%s", code, stderr)
	}
	uv := func(args ...string) cliuv.UvResult {
		t.Helper()
		code, stdout, stderr := clitest1.RunCapture(t, append([]string{"uv"}, args...)...)
		if code != clicore.ExitOK {
			t.Fatalf("uv %v: exit %d, stderr=%s", args, code, stderr)
		}
		var doc cliuv.UvResult
		clitest1.DecodeOne(t, stdout, &doc)
		return doc
	}
	clean := func(what string, doc cliuv.UvResult) {
		t.Helper()
		for id, st := range doc.Objects {
			if !st.HasUV || st.OutOfBoundsTriangles != 0 || st.OverlapRatio != 0 || st.ZeroAreaUVTriangles != 0 {
				t.Errorf("%s: object %s: %+v", what, id, st)
			}
		}
	}

	out := filepath.Join(dir, "slim.glb")
	doc := uv(rock, "-project", "slim", "-o", out, "-json")
	if doc.Project != "slim" || doc.Seams != "auto" || !doc.Packed || doc.SlimFallbacks != 0 || doc.DistortionAfter == nil {
		t.Fatalf("unexpected doc %+v", doc)
	}
	clean("slim", doc)
	if l2 := doc.DistortionAfter.L2Stretch; l2 > 1.1 {
		t.Errorf("l2 stretch %v, want at most 1.1", l2)
	}
	tighter := uv(rock, "-project", "slim", "-max-stretch", "1.02", "-o", filepath.Join(dir, "tight.glb"), "-json")
	clean("max-stretch", tighter)
	if tighter.DistortionAfter.L2Stretch > 1.02 || tighter.Charts <= doc.Charts {
		t.Errorf("-max-stretch 1.02: l2 stretch %v in %d charts, against %v in %d", tighter.DistortionAfter.L2Stretch, tighter.Charts, doc.DistortionAfter.L2Stretch, doc.Charts)
	}

	// Islands that change shape are packed again, wherever they were.
	smart := filepath.Join(dir, "smart.glb")
	uv(rock, "-project", "smart", "-uv-offset", "0.4,0.7", "-o", smart, "-json")
	relaxed := uv(smart, "-minimize-stretch", "-o", filepath.Join(dir, "relaxed.glb"), "-json")
	if !relaxed.Packed || relaxed.DistortionAfter.L2Stretch >= relaxed.DistortionBefore.L2Stretch {
		t.Errorf("minimize-stretch: packed %v, %v -> %v", relaxed.Packed, relaxed.DistortionBefore, relaxed.DistortionAfter)
	}
	clean("minimize-stretch", relaxed)

	for _, args := range [][]string{
		{"-project", "lscm", "-max-stretch", "1.2"},
		{"-project", "slim", "-seams", "sharp", "-max-stretch", "1.2"},
		{"-project", "slim", "-max-stretch", "1"},
		{"-project", "slim", "-max-stretch", "NaN"},
	} {
		if code, _, stderr := clitest1.RunCapture(t, append([]string{"uv", rock}, args...)...); code != clicore.ExitUsage || !strings.Contains(stderr, "-max-stretch") {
			t.Errorf("%v: exit %d, stderr=%s", args, code, stderr)
		}
	}
}

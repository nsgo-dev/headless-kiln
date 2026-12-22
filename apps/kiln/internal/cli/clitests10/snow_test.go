package clitests10

import (
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/commands/cmdsn"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

// TestSnowBenchGolden covers a generated park bench with snow through kiln itself and holds its render, which shows the cover on the seat and backrest and none under them.
func TestSnowBenchGolden(t *testing.T) {
	dir := t.TempDir()
	bench := filepath.Join(dir, "bench.glb")
	if code, _, stderr := clitest1.RunCapture(t, "gen", "mesh", "bench", "-o", bench); code != clicore.ExitOK {
		t.Fatalf("meshbench: exit %d\n%s", code, stderr)
	}
	snowy := filepath.Join(dir, "bench-snow.glb")
	code, stdout, stderr := clitest1.RunCapture(t, "snow", bench, "-o", snowy, "-json")
	var doc cmdsn.SnowResult
	clitest1.DecodeOne(t, stdout, &doc)
	if code != clicore.ExitOK || !doc.OK || doc.Triangles == 0 || doc.ReceivingArea <= 0 {
		t.Fatalf("snow: exit %d %+v\n%s", code, doc, stderr)
	}
	png := filepath.Join(dir, "bench-snow.png")
	if code, _, stderr := clitest1.RunCapture(t, "render", snowy, "-size", "64x36", "-device", "cpu", "-o", png); code != clicore.ExitOK {
		t.Fatalf("render: exit %d\n%s", code, stderr)
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "golden", "snow-bench.png"), clitest2.DecodePNGFile(t, png), gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.005})
}

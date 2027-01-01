package clitests14

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// TestBakePasses bakes the passes of the test room: each lightmap atlas gets a file per pass of its own size, the surfaces mirror some light, and nothing comes through a room without glass.
func TestBakePasses(t *testing.T) {
	dir := t.TempDir()
	scene := filepath.Join(dir, "room.scene.yaml")
	if err := os.WriteFile(scene, []byte(clitest1.BakeRoomScene), 0o644); err != nil {
		t.Fatal(err)
	}
	args := []string{"bake", scene, "-resolution", "96", "-texels-per-unit", "4", "-samples", "4", "-no-probes", "-format", "hdr", "-json"}
	code, stdout, stderr := clitest1.RunCapture(t, append(args, "-passes", "glossy,transmission")...)
	var res cliassetgraph.BakeResult
	clitest1.DecodeOne(t, stdout, &res)
	if code != clicore.ExitOK || res.Stats == nil || len(res.Passes) != 2*res.Stats.Atlases {
		t.Fatalf("exit %d, stderr=%s, result %+v", code, stderr, res)
	}
	for _, p := range res.Passes {
		f, err := os.Open(filepath.FromSlash(p.File))
		if err != nil {
			t.Fatal(err)
		}
		img, err := render3d.DecodeHDR(f)
		f.Close()
		if err != nil || img.Width != 96 || img.Height != 96 {
			t.Fatalf("%s: %v, %+v", p.File, err, img)
		}
		lit := 0
		for _, c := range img.RGB {
			if c != [3]float32{} {
				lit++
			}
		}
		if !strings.HasSuffix(p.File, "_"+p.Pass+".hdr") || (p.Pass == "glossy") != (lit > 0) {
			t.Errorf("%s pass in %s has %d lit texels", p.Pass, p.File, lit)
		}
	}
	if code, _, stderr := clitest1.RunCapture(t, append(args, "-passes", "glossy,diffuse")...); code != clicore.ExitUsage {
		t.Errorf("an unknown pass: exit %d, %s", code, stderr)
	}
}

func TestBakemapsLimits(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"-size", "32768"}, "between 64 and 16384"},
		{[]string{"-size", "8192", "-material-preset", "brick"}, "at most 4096"},
		{[]string{"-light-samples", "8"}, "needs glossy or transmission"},
		{[]string{"-maps", "glossy", "-light-samples", "0"}, "between 1 and 4096"},
		{[]string{"-maps", "glossy", "-light-bounces", "99"}, "between 0 and 32"},
	} {
		code, _, stderr := clitest1.RunCapture(t, append([]string{"bakemaps", "missing.glb"}, c.args...)...)
		if code != clicore.ExitUsage || !strings.Contains(stderr, c.want) {
			t.Errorf("%v: exit %d, %s, want %q", c.args, code, stderr, c.want)
		}
	}
}

package clitests9

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderpasses"
)

func TestRegionDepthRangeAndPassesCLI(t *testing.T) {
	spinScene := filepath.Join("testdata", "spin.scene.yaml")
	spinCut := filepath.Join("testdata", "spin.cutscene.yaml")

	// Validation errors.
	badCases := [][]string{
		{"render", spinScene, "-region", "1,2,3", "-size", "64x36", "-o", filepath.Join(t.TempDir(), "a.png")},
		{"render", spinScene, "-region", "0,0,70,36", "-size", "64x36", "-o", filepath.Join(t.TempDir(), "a.png")},
		{"render", spinScene, "-region", "-1,0,10,10", "-size", "64x36", "-o", filepath.Join(t.TempDir(), "a.png")},
		{"render", spinScene, "-depth-range", "5,2", "-o", filepath.Join(t.TempDir(), "a.png")},
		{"render", spinScene, "-depth-range", "0,5", "-o", filepath.Join(t.TempDir(), "a.png")},
		{"render", spinScene, "-passes", "beauty,bogus", "-o", filepath.Join(t.TempDir(), "a.png")},
		{"render", spinScene, "-passes", "beauty,depth", "-shading", "normal", "-o", filepath.Join(t.TempDir(), "a.png")},
	}
	for _, args := range badCases {
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("args %v: exit %d, want ExitUsage (stderr=%s)", args, code, stderr)
		}
	}

	// Render full frame vs region, verify pixel crop parity and JSON fields.
	fullOut := filepath.Join(t.TempDir(), "full.png")
	regOut := filepath.Join(t.TempDir(), "reg.png")
	if code, _, stderr := clitest1.RunCapture(t, "render", spinScene, "-size", "64x36", "-o", fullOut); code != clicore.ExitOK {
		t.Fatalf("full render: exit %d, stderr=%s", code, stderr)
	}
	code, stdoutReg, stderr := clitest1.RunCapture(t, "render", spinScene, "-size", "64x36", "-region", "16,8,32,20", "-o", regOut, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("region render: exit %d, stderr=%s", code, stderr)
	}
	var docReg climesh.RenderResult
	clitest1.DecodeOne(t, stdoutReg, &docReg)
	if docReg.Width != 32 || docReg.Height != 20 || !slices.Equal(docReg.Region, []int{16, 8, 32, 20}) {
		t.Errorf("region result = %+v", docReg)
	}
	fullImg := clitest2.DecodePNGFile(t, fullOut)
	regImg := clitest2.DecodePNGFile(t, regOut)
	for y := range 20 {
		for x := range 32 {
			g, f := regImg.RGBAAt(x, y), fullImg.RGBAAt(16+x, 8+y)
			for _, d := range []int{int(g.R) - int(f.R), int(g.G) - int(f.G), int(g.B) - int(f.B)} {
				if d < -1 || d > 1 {
					t.Fatalf("region pixel (%d,%d) = %v, full = %v", x, y, g, f)
				}
			}
		}
	}

	// Multi-pass AOV render with -passes all and -depth-range 1,12: writes 5 files and populates idMap matching actual id pixels.
	passDir := t.TempDir()
	passOut := filepath.Join(passDir, "shot.png")
	code, stdoutP, stderr := clitest1.RunCapture(t, "render", spinScene, "-size", "48x27", "-passes", "all", "-depth-range", "1,12", "-o", passOut, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("render -passes all: exit %d, stderr=%s", code, stderr)
	}
	var docP climesh.RenderResult
	clitest1.DecodeOne(t, stdoutP, &docP)
	if len(docP.Passes) != len(renderpasses.AllPasses) {
		t.Fatalf("passes = %+v, want %d entries", docP.Passes, len(renderpasses.AllPasses))
	}
	for _, p := range renderpasses.AllPasses {
		if _, err := os.Stat(docP.Passes[p]); err != nil {
			t.Errorf("pass %s file %q missing: %v", p, docP.Passes[p], err)
		}
	}
	if len(docP.MaterialIDMap) == 0 {
		t.Fatal("materialIDMap is empty")
	}
	if len(docP.IDMap) == 0 {
		t.Fatal("idMap is empty")
	}
	// Verify every non-black pixel in shot.id.png maps to an object in docP.IDMap!
	idImg := clitest2.DecodePNGFile(t, docP.Passes["id"])
	matched := 0
	for y := range 27 {
		for x := range 48 {
			c := idImg.RGBAAt(x, y)
			if c.R == 0 && c.G == 0 && c.B == 0 {
				continue
			}
			hex := fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
			if docP.IDMap[hex] == "" {
				t.Fatalf("id pass pixel (%d,%d) colour %s not in idMap %v", x, y, hex, docP.IDMap)
			}
			matched++
		}
	}
	if matched == 0 {
		t.Error("id pass had no non-black object pixels")
	}

	// frames with -passes beauty,depth,id writes per-frame pass PNGs and records passes + idMap in manifest.json.
	fdir := t.TempDir()
	if code, _, stderr := clitest1.RunCapture(t, "frames", spinScene, "-anim", spinCut, "-fps", "4", "-size", "32x18", "-passes", "beauty,depth,id", "-o", fdir); code != clicore.ExitOK {
		t.Fatalf("frames -passes: exit %d, stderr=%s", code, stderr)
	}
	mdata, err := os.ReadFile(filepath.Join(fdir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var man mediacore.Manifest
	if err := json.Unmarshal(mdata, &man); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(man.Passes, []string{"beauty", "depth", "id"}) || len(man.IDMap) == 0 {
		t.Errorf("manifest passes/idMap = %+v / %+v", man.Passes, man.IDMap)
	}
	if len(man.Rendered) == 0 || man.Rendered[0].Passes["depth"] == "" || man.Rendered[0].Passes["id"] == "" {
		t.Fatalf("frame 0 passes = %+v", man.Rendered)
	}
	for _, p := range []string{"depth", "id"} {
		if _, err := os.Stat(filepath.Join(fdir, man.Rendered[0].Passes[p])); err != nil {
			t.Errorf("frame 1 pass %s missing: %v", p, err)
		}
	}
}

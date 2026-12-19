package clitests7

import (
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewrinkle"
)

func TestMorphCLIWrinkle(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "head.glb")
	faced := filepath.Join(dir, "head-facial.glb")
	clitest2.WriteMorphTestHeadGLB(t, src, false)
	if code, _, stderr := clitest1.RunCapture(t, "morph", "-pack", "facial", "-o", faced, src); code != clicore.ExitOK {
		t.Fatalf("morph -pack facial failed (%d): %s", code, stderr)
	}
	if code, _, _ := clitest1.RunCapture(t, "morph", "-wrinkle", filepath.Join(dir, "w.yaml"), faced); code != clicore.ExitUsage {
		t.Errorf("-wrinkle without .json exit = %d, want usage", code)
	}

	table := filepath.Join(dir, "maps", "head_wrinkle.json")
	code, stdout, stderr := clitest1.RunCapture(t, "morph", "-wrinkle", table, "-wrinkle-size", "64", "-json", faced)
	if code != clicore.ExitOK {
		t.Fatalf("morph -wrinkle failed (%d): %s", code, stderr)
	}
	var res clipose.MorphResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout)
	}
	if res.Wrinkle == nil || len(res.Wrinkle.Masks) != 2 || res.Wrinkle.Normal == "" {
		t.Fatalf("wrinkle result = %+v", res.Wrinkle)
	}
	for _, p := range append(res.Wrinkle.Masks, res.Wrinkle.Normal) {
		f, err := os.Open(p)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		if b := img.Bounds(); b.Dx() != 64 || b.Dy() != 64 {
			t.Errorf("%s is %v, want 64x64", p, b)
		}
	}
	data, err := os.ReadFile(table)
	if err != nil {
		t.Fatal(err)
	}
	var drv scenewrinkle.WrinkleDriver
	if err := json.Unmarshal(data, &drv); err != nil {
		t.Fatal(err)
	}
	if drv.Masks[0] != "head_wrinkle_mask0.png" || drv.Normal != "head_wrinkle_normal.png" || len(drv.Regions) != len(scenewrinkle.WrinkleRegionNames) {
		t.Errorf("driver table = %+v", drv)
	}
	driven := 0
	for _, tg := range drv.Targets {
		driven += len(tg.Regions)
	}
	if len(drv.Targets) != 8 || driven == 0 {
		t.Errorf("driver targets = %+v, want the 8 facial targets driving some region", drv.Targets)
	}

	code, stdout, stderr = clitest1.RunCapture(t, "morph", "-wrinkle", table, "-wrinkle-size", "16", "-wrinkle-normal=false", "-wrinkle-targets", "brow_*", faced)
	if code != clicore.ExitOK || !strings.Contains(stdout, "brow_up") || strings.Contains(stdout, "smile") || strings.Contains(stdout, "_normal.png") {
		t.Errorf("text output (%d):\n%s%s", code, stdout, stderr)
	}
}

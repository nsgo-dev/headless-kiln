package clitest4

import (
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
)

// writeVariantTestGLB writes the two-slot helmet with a red and a blue variant of its Armor slot, the base Visor darkened before the first -variant.
func WriteVariantTestGLB(t *testing.T, dir string) string {
	t.Helper()
	in := clitest2.WriteMultiSlotTestGLB(t, dir)
	out := filepath.Join(dir, "helmet-variants.glb")
	code, stdout, stderr := clitest1.RunCapture(t, "matswap", in, "-slot", "Visor", "-color", "#202020",
		"-variant", "red", "-slot", "Armor", "-color", "#e02020", "-roughness", "0.4",
		"-variant", "blue", "-slot", "Armor", "-color", "#2050e0",
		"-o", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("matswap -variant: exit %d, stderr %s", code, stderr)
	}
	var doc clipose.MatswapResult
	clitest1.DecodeOne(t, stdout, &doc)
	if doc.MaterialsModified != 1 || len(doc.Variants) != 2 || doc.Variants[0].Name != "red" || doc.Variants[1].Primitives != 1 {
		t.Fatalf("matswap report = %+v", doc.MatSwapReport)
	}
	return out
}

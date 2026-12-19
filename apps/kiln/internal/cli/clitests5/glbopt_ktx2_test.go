package clitests5

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

func TestGLBOptKTX2Textures(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "box.glb")
	if code, _, stderr := clitest1.RunCapture(t, "export", clitest4.WriteTexturedBoxScene(t, dir), "-o", in); code != clicore.ExitOK {
		t.Fatalf("export: exit %d, stderr=%s", code, stderr)
	}
	run := func(name string, args ...string) (climesh.GlboptResult, []byte) {
		t.Helper()
		out := filepath.Join(dir, name)
		code, stdout, stderr := clitest1.RunCapture(t, append([]string{"glbopt", in, "-o", out, "-json"}, args...)...)
		if code != clicore.ExitOK {
			t.Fatalf("glbopt %v: exit %d, stderr=%s", args, code, stderr)
		}
		var doc climesh.GlboptResult
		clitest1.DecodeOne(t, stdout, &doc)
		b, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		return doc, b
	}

	// The default keeps the textures as they are, byte for byte the same as asking for that.
	def, defBytes := run("default.glb")
	_, keepBytes := run("keep.glb", "-texture-format", "keep", "-ktx2-mips=false")
	if def.Textures != nil || !bytes.Equal(defBytes, keepBytes) || bytes.Contains(defBytes, []byte("KHR_texture_basisu")) {
		t.Fatalf("default glbopt rewrote textures: %+v", def.Textures)
	}

	doc, ktxBytes := run("ktx2.glb", "-texture-format", "ktx2")
	if doc.Textures == nil || len(doc.Textures.Changed) != 2 {
		t.Fatalf("textures = %+v, want both maps converted", doc.Textures)
	}
	for _, c := range doc.Textures.Changed {
		want := map[string]string{"baseColor": "srgb", "normal": "linear"}[c.Role]
		if c.MimeType != "image/ktx2" || c.ColorSpace != want || c.To != [2]int{64, 48} || c.Levels != 7 {
			t.Errorf("%s map: %+v, want a 64x48 %s KTX2 with 7 levels", c.Role, c, want)
		}
	}
	if !bytes.Equal(ktxBytes, func() []byte { _, b := run("ktx2-again.glb", "-texture-format", "ktx2"); return b }()) {
		t.Error("two KTX2 runs differ")
	}
	gl, _ := clitest2.GlbParts(t, filepath.Join(dir, "ktx2.glb"))
	var required []string
	_ = json.Unmarshal(gl["extensionsRequired"], &required)
	if !slices.Contains(required, "KHR_texture_basisu") {
		t.Errorf("extensionsRequired = %v", required)
	}
	// NSGo Game loads the converted model, taking its KTX2 images through KHR_texture_basisu.
	sc, ds, err := climesh.LoadMeshInput(filepath.Join(dir, "ktx2.glb"))
	if err != nil || diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		t.Fatalf("load converted glb: %v %v", err, ds)
	}

	flat, _ := run("flat.glb", "-texture-format", "ktx2", "-ktx2-mips=false")
	if flat.Textures.Changed[0].Levels != 1 {
		t.Errorf("-ktx2-mips=false wrote %d levels", flat.Textures.Changed[0].Levels)
	}
	// The box has a normal map but no metallic-roughness texture, so -specular-aa reports its material and writes the same file.
	aa, aaBytes := run("aa.glb", "-texture-format", "ktx2", "-specular-aa")
	if len(aa.Textures.SpecularAA) != 1 || aa.Textures.SpecularAA[0].Reason != "it has no metallic-roughness texture to carry the variance" || !bytes.Equal(aaBytes, ktxBytes) {
		t.Errorf("-specular-aa: %+v", aa.Textures.SpecularAA)
	}
	for _, args := range [][]string{{"-specular-aa"}, {"-texture-format", "ktx2", "-ktx2-mips=false", "-specular-aa"}} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"glbopt", in, "-o", filepath.Join(dir, "x.glb")}, args...)...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want ExitUsage", args, code)
		}
	}
	if code, _, _ := clitest1.RunCapture(t, "glbopt", in, "-o", filepath.Join(dir, "x.glb"), "-texture-format", "webp"); code != clicore.ExitUsage {
		t.Errorf("-texture-format webp: exit %d, want ExitUsage", code)
	}
}

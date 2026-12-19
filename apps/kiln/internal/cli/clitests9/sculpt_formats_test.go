package clitests9

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// sidecarNames returns the base names of the sidecars a sculpt result lists, after checking each was written.
func sidecarNames(t *testing.T, sr clicore.SculptResult) []string {
	t.Helper()
	var names []string
	for _, p := range sr.Sidecars {
		if fi, err := os.Stat(p); err != nil || fi.Size() == 0 {
			t.Errorf("sidecar %s: %v, want a written file", p, err)
		}
		names = append(names, filepath.Base(p))
	}
	return names
}

// diagWith reports whether ds holds a diagnostic with code whose message contains every word of words.
func diagWith(ds []diag.Diagnostic, code string, words ...string) bool {
	for _, d := range ds {
		if d.Code != code {
			continue
		}
		ok := true
		for _, w := range words {
			ok = ok && strings.Contains(d.Message, w)
		}
		if ok {
			return true
		}
	}
	return false
}

// TestSculptUSDBakesMaps checks that a .usda sculpt bakes the normal, occlusion and ORM maps a .glb would, connects them to UsdPreviewSurface inputs, writes each PNG the layer names beside it, and warns about none of them.
func TestSculptUSDBakesMaps(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "totem.usda")
	sr, data := clitest4.SculptIn(t, dir, "totem", clitest3.PbrSculptYAML, out, "-normal-map", "128", "-ao-map", "128", "-orm-map", "128")
	if sr.NormalMap == nil || sr.AOMap == nil || sr.ORMMap == nil {
		t.Fatalf("normalMap %+v, aoMap %+v, ormMap %+v, want all three baked", sr.NormalMap, sr.AOMap, sr.ORMMap)
	}
	layer := string(data)
	for _, in := range []string{"inputs:normal.connect", "inputs:occlusion.connect", "inputs:metallic.connect", "inputs:roughness.connect"} {
		if !strings.Contains(layer, in) {
			t.Errorf("the layer has no %s", in)
		}
	}
	written := sidecarNames(t, sr)
	files := regexp.MustCompile(`asset inputs:file = @([^@]+)@`).FindAllStringSubmatch(layer, -1)
	if len(files) == 0 {
		t.Fatal("the layer names no texture")
	}
	for _, f := range files {
		if _, err := os.Stat(filepath.Join(dir, f[1])); err != nil {
			t.Errorf("the layer names %s, which is not beside it (sidecars %v)", f[1], written)
		}
	}
	for _, d := range sr.Diagnostics {
		if d.Code == diag.CodeExportAttributeDropped || d.Code == diag.CodeSculptDetailUnbaked {
			t.Errorf("unexpected %s", d.String())
		}
	}
}

// TestSculptFBXBakesNormalMap checks that an .fbx sculpt bakes the normal map, which its material's NormalMap slot names as a PNG written beside the file, and that the occlusion and ORM settings it cannot keep bake nothing and warn.
func TestSculptFBXBakesNormalMap(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "totem.fbx")
	sr, data := clitest4.SculptIn(t, dir, "totem", clitest3.PbrSculptYAML, out, "-normal-map", "128")
	if sr.NormalMap == nil || sr.NormalMap.Size != 128 {
		t.Fatalf("normalMap %+v, want a 128-texel map", sr.NormalMap)
	}
	var normal string
	for _, n := range sidecarNames(t, sr) {
		if strings.HasPrefix(n, "totem_") && strings.HasSuffix(n, "_normal.png") {
			normal = n
		}
	}
	if normal == "" {
		t.Fatalf("sidecars %v, want a totem_*_normal.png", sr.Sidecars)
	}
	if !bytes.Contains(data, []byte(normal)) || !bytes.Contains(data, []byte("NormalMap")) {
		t.Errorf("the .fbx does not reference %s from a NormalMap slot", normal)
	}
	if diagWith(sr.Diagnostics, diag.CodeSculptDetailUnbaked) {
		t.Errorf("an .fbx with a baked normal map reports %s", diag.CodeSculptDetailUnbaked)
	}

	// The puppet's aoDarken and curvatureRoughness ask for AO and ORM maps: USD bakes them, an .fbx bakes neither and says so.
	usd, _ := clitest4.SculptIn(t, dir, "puppet_usd", clitest3.SkinnedPBRSculptYAML, filepath.Join(dir, "puppet.usda"))
	if usd.AOMap == nil || usd.ORMMap == nil || diagWith(usd.Diagnostics, diag.CodeExportAttributeDropped, "ambient occlusion") {
		t.Errorf("usda: aoMap %+v, ormMap %+v, diagnostics %+v, want both baked without a warning", usd.AOMap, usd.ORMMap, usd.Diagnostics)
	}
	fbx, _ := clitest4.SculptIn(t, dir, "puppet_fbx", clitest3.SkinnedPBRSculptYAML, filepath.Join(dir, "puppet.fbx"))
	if fbx.AOMap != nil || fbx.ORMMap != nil || !diagWith(fbx.Diagnostics, diag.CodeExportAttributeDropped, "ambient occlusion", "metallic-roughness") {
		t.Errorf("fbx: aoMap %+v, ormMap %+v, diagnostics %+v, want neither baked and an export-attribute-dropped warning", fbx.AOMap, fbx.ORMMap, fbx.Diagnostics)
	}
}

// TestSculptShapesFollowFormat checks that a sculpt's shapes become blend shapes in .fbx and USD outputs without a sculpt-shape-dropped warning, which an .obj still reports.
func TestSculptShapesFollowFormat(t *testing.T) {
	dir := t.TempDir()
	names := []string{"blink", "jawOpen", "flat", "squint"}
	for _, c := range []struct {
		ext  string
		mark string
	}{{"fbx", "BlendShapeChannel"}, {"usda", "def BlendShape"}} {
		sr, data := clitest4.SculptIn(t, dir, "face_"+c.ext, clitest3.ShapesSculpt, filepath.Join(dir, "face."+c.ext), "-target-tris", "1200")
		if diagWith(sr.Diagnostics, diag.CodeSculptShapeDropped) {
			t.Errorf("%s: reports %s", c.ext, diag.CodeSculptShapeDropped)
		}
		if !bytes.Contains(data, []byte(c.mark)) {
			t.Errorf("%s: the file has no %s", c.ext, c.mark)
		}
		for _, n := range names {
			if !bytes.Contains(data, []byte(n)) {
				t.Errorf("%s: the file does not name the shape %s", c.ext, n)
			}
		}
	}
	sr, _ := clitest4.SculptIn(t, dir, "face_obj", clitest3.ShapesSculpt, filepath.Join(dir, "face.obj"), "-target-tris", "1200")
	if !diagWith(sr.Diagnostics, diag.CodeSculptShapeDropped) {
		t.Errorf("obj: no %s warning", diag.CodeSculptShapeDropped)
	}
}

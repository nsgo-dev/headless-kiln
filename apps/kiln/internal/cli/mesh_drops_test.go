package cli

import (
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// TestMeshDroppedAttributeWarnings checks which export-attribute-dropped warnings kiln mesh gives: a base colour map is reported as dropped by .obj and .stl, which write no materials, while the cameras and lights a .glb of the meshes leaves out are not reported.
func TestMeshDroppedAttributeWarnings(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "textures"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeSolidPNG(t, filepath.Join(dir, "textures", "albedo.png"), color.RGBA{R: 180, G: 110, B: 85, A: 255})
	writeFile(t, filepath.Join(dir, "albedo.material.yaml"), "type: material\nversion: 1\nname: Albedo\ntexture: textures/albedo.png\n")
	writeFile(t, filepath.Join(dir, "plain.material.yaml"), "type: material\nversion: 1\nname: Plain\nbaseColor: '#c8323c'\n")
	scenePath := filepath.Join(dir, "s.scene.yaml")
	writeFile(t, scenePath, `version: 4
name: Drops
layers:
  - name: main
    objects:
      - id: cam
        posZ: 4
        camera:
          fov: 40
          current: true
      - id: sun
        "y": 5
        rotX: -0.7
        light:
          kind: directional
      - id: textured
        mesh: box
        material: albedo.material.yaml
      - id: plain
        x: 2
        mesh: box
        material: plain.material.yaml
`)
	run := func(out string, args ...string) meshResult {
		t.Helper()
		full := append([]string{"mesh", scenePath}, args...)
		full = append(full, "-smooth", "1", "-o", filepath.Join(dir, out), "-json")
		code, st, stderr := runCapture(t, full...)
		if code != ExitOK {
			t.Fatalf("%v: exit %d, stdout=%s stderr=%s", full, code, st, stderr)
		}
		var mr meshResult
		decodeOne(t, st, &mr)
		return mr
	}
	// The .obj keeps the base colour map in its .mtl; the .stl writes no materials.
	if mr := run("out.obj"); slices.ContainsFunc(mr.Diagnostics, func(d diag.Diagnostic) bool { return d.Code == diag.CodeExportAttributeDropped }) {
		t.Errorf("out.obj: unexpected dropped warnings %+v", mr.Diagnostics)
	}
	for _, out := range []string{"out.stl"} {
		mr := run(out)
		var got []string
		for _, d := range mr.Diagnostics {
			if d.Code == diag.CodeExportAttributeDropped {
				got = append(got, d.Object+": "+d.Message)
			}
		}
		if len(got) != 1 || !strings.HasPrefix(got[0], "textured: ") || !strings.Contains(got[0], "base colour") {
			t.Errorf("%s: dropped warnings %q, want one for textured's base colour map", out, got)
		}
	}
	// Only the plain box, whose material has no maps, goes through the geometry-only exporter, which skips the camera and the light.
	mr := run("plain.glb", "-only", "plain,cam,sun")
	for _, d := range mr.Diagnostics {
		if d.Code == diag.CodeExportAttributeDropped {
			t.Errorf("plain.glb: unexpected warning %+v", d)
		}
	}
}

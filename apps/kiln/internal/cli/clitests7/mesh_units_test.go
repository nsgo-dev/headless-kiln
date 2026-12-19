package clitests7

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clirestored"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
)

// stlBounds reads a binary STL and returns the min and max of its vertices.
func stlBounds(t *testing.T, path string) (lo, hi [3]float64) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	n := int(binary.LittleEndian.Uint32(data[80:84]))
	if len(data) != 84+n*50 {
		t.Fatalf("%s: %d bytes for %d triangles", path, len(data), n)
	}
	for k := range 3 {
		lo[k], hi[k] = math.Inf(1), math.Inf(-1)
	}
	for i := range n {
		for v := range 3 {
			off := 84 + i*50 + 12 + v*12
			for k := range 3 {
				c := float64(math.Float32frombits(binary.LittleEndian.Uint32(data[off+k*4:])))
				lo[k], hi[k] = min(lo[k], c), max(hi[k], c)
			}
		}
	}
	return lo, hi
}

// TestCADSTLMillimetresZUp writes the cad template's 80 mm plate to .stl: it comes out in millimetres with Z up, as slicers read STL, and kiln import followed by kiln export keeps its size.
func TestCADSTLMillimetresZUp(t *testing.T) {
	dir := t.TempDir()
	code, stdout, stderr := clitest1.RunApp(t, nil, "init", dir, "-template", "cad", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln init: exit %d\n%s\n%s", code, stdout, stderr)
	}
	var initDoc clirestored.InitResult
	clitest1.DecodeOne(t, stdout, &initDoc)
	stl := filepath.Join(dir, "part.stl")
	if code, stdout, stderr := clitest1.RunCapture(t, "cad", initDoc.CAD, "-o", stl, "-json"); code != clicore.ExitOK {
		t.Fatalf("kiln cad -o .stl: exit %d\n%s\n%s", code, stdout, stderr)
	}
	lo, hi := stlBounds(t, stl)
	if !clitest2.Near(lo[0], -40, 1e-3) || !clitest2.Near(hi[0], 40, 1e-3) || !clitest2.Near(lo[1], -40, 1e-3) || !clitest2.Near(hi[1], 40, 1e-3) {
		t.Fatalf("STL X and Y span %v..%v, want the 80 mm plate at ±40", lo, hi)
	}
	if lo[2] < -1e-3 || hi[2] < 8 || hi[2] > 80 {
		t.Fatalf("STL Z spans %v..%v, want the part standing on Z = 0, up along Z", lo[2], hi[2])
	}

	scenePath := filepath.Join(dir, "part.scene.yaml")
	code, stdout, stderr = clitest1.RunCapture(t, "import", stl, "-o", scenePath, "-floor=false", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln import: exit %d\n%s\n%s", code, stdout, stderr)
	}
	var imp clibakemaps.ImportResult
	clitest1.DecodeOne(t, stdout, &imp)
	if imp.Bounds == nil || !clitest2.Near(imp.Bounds.Max[0]-imp.Bounds.Min[0], 0.08, 1e-4) || !clitest2.Near(imp.Bounds.Max[1]-imp.Bounds.Min[1], hi[2]/1000, 1e-4) {
		t.Fatalf("imported bounds %+v, want 0.08 m wide and %v m tall", imp.Bounds, hi[2]/1000)
	}
	again := filepath.Join(dir, "again.stl")
	if code, stdout, stderr := clitest1.RunCapture(t, "export", scenePath, "-o", again, "-json"); code != clicore.ExitOK {
		t.Fatalf("kiln export: exit %d\n%s\n%s", code, stdout, stderr)
	}
	lo2, hi2 := stlBounds(t, again)
	for k := range 3 {
		if !clitest2.Near(hi2[k]-lo2[k], hi[k]-lo[k], 1e-3) {
			t.Fatalf("round trip size %v, want %v", [3]float64{hi2[0] - lo2[0], hi2[1] - lo2[1], hi2[2] - lo2[2]}, [3]float64{hi[0] - lo[0], hi[1] - lo[1], hi[2] - lo[2]})
		}
	}

	metres := filepath.Join(dir, "metres.stl")
	if code, stdout, stderr := clitest1.RunCapture(t, "export", scenePath, "-o", metres, "-unit", "m", "-up", "y", "-json"); code != clicore.ExitOK {
		t.Fatalf("kiln export -unit m -up y: exit %d\n%s\n%s", code, stdout, stderr)
	}
	lo3, hi3 := stlBounds(t, metres)
	if !clitest2.Near(hi3[0]-lo3[0], 0.08, 1e-6) || !clitest2.Near(hi3[1]-lo3[1], hi[2]/1000, 1e-6) {
		t.Fatalf("-unit m -up y spans %v..%v, want 0.08 m wide and %v m tall along Y", lo3, hi3, hi[2]/1000)
	}
	if code, _, _ := clitest1.RunCapture(t, "export", scenePath, "-o", filepath.Join(dir, "x.glb"), "-unit", "mm"); code != clicore.ExitUsage {
		t.Fatalf("-unit with .glb: exit %d, want a usage error", code)
	}
	if code, _, _ := clitest1.RunCapture(t, "export", scenePath, "-o", filepath.Join(dir, "x.3mf"), "-up", "y"); code != clicore.ExitUsage {
		t.Fatalf("-up with .3mf: exit %d, want a usage error", code)
	}
}

// TestOBJWritesMaterialLibrary exports the character template to .obj: the OBJ names its .mtl and the body and accent materials, the JSON lists the library, and kiln import of the OBJ keeps the colours.
func TestOBJWritesMaterialLibrary(t *testing.T) {
	dir := t.TempDir()
	if code, _, stderr := clitest1.RunCapture(t, "init", "-template", "character", dir); code != clicore.ExitOK {
		t.Fatalf("kiln init: exit %d\n%s", code, stderr)
	}
	src := filepath.Join(dir, "character.scene.yaml")
	obj := filepath.Join(dir, "out", "char.obj")
	code, stdout, stderr := clitest1.RunCapture(t, "export", src, "-o", obj, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln export -o .obj: exit %d\n%s\n%s", code, stdout, stderr)
	}
	var r clibakemaps.ExportResult
	clitest1.DecodeOne(t, stdout, &r)
	mtl := filepath.Join(dir, "out", "char.mtl")
	if !slices.Equal(r.Sidecars, []string{mtl}) {
		t.Fatalf("sidecars = %v, want [%s]", r.Sidecars, mtl)
	}
	data, err := os.ReadFile(obj)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{"mtllib char.mtl\n", "usemtl body\n", "usemtl accent\n"} {
		if !strings.Contains(text, want) {
			t.Errorf("OBJ lacks %q", strings.TrimSpace(want))
		}
	}
	lib, err := os.ReadFile(mtl)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"newmtl body\n", "newmtl accent\n", "Kd ", "Pr ", "Pm "} {
		if !strings.Contains(string(lib), want) {
			t.Errorf("MTL lacks %q:\n%s", strings.TrimSpace(want), lib)
		}
	}

	orig, ds, err := sceneclothedit1.Load(src, scenecore2.LoadOptions{})
	if err != nil {
		t.Fatalf("load %s: %v %v", src, err, ds)
	}
	back := filepath.Join(dir, "out", "char.scene.yaml")
	if code, stdout, stderr := clitest1.RunCapture(t, "import", obj, "-o", back, "-floor=false"); code != clicore.ExitOK {
		t.Fatalf("kiln import .obj: exit %d\n%s\n%s", code, stdout, stderr)
	}
	re, ds, err := sceneclothedit1.Load(back, scenecore2.LoadOptions{})
	if err != nil {
		t.Fatalf("load %s: %v %v", back, err, ds)
	}
	colours := func(sc *sceneclothedit1.Scene, skip string) [][4]float32 {
		var out [][4]float32
		for _, d := range sc.Built.Drawables {
			if d.Object == skip {
				continue
			}
			for _, p := range d.Parts {
				c := p.Material.BaseColor
				k := [4]float32{float32(math.Round(float64(c.X)*1e4) / 1e4), float32(math.Round(float64(c.Y)*1e4) / 1e4), float32(math.Round(float64(c.Z)*1e4) / 1e4), c.W}
				if !slices.Contains(out, k) {
					out = append(out, k)
				}
			}
		}
		slices.SortFunc(out, func(a, b [4]float32) int {
			for i := range 4 {
				if a[i] != b[i] {
					if a[i] < b[i] {
						return -1
					}
					return 1
				}
			}
			return 0
		})
		return out
	}
	want, got := colours(orig, "ground"), colours(re, "")
	if len(want) != 2 || !slices.Equal(want, got) {
		t.Fatalf("base colours after the OBJ round trip = %v, want %v", got, want)
	}
}

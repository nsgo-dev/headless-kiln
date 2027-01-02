package clitests14

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
)

// TestGenMeshHD checks -hd on a mesh generator: more triangles in the same place, the same file each time, and its counts in the -json document.
func TestGenMeshHD(t *testing.T) {
	dir := t.TempDir()
	gen := func(kind, name string, flags ...string) (string, string) {
		t.Helper()
		file := filepath.Join(dir, name)
		c, stdout, errOut := clitest3.RunCLIForTest(t, append([]string{"gen", "mesh", kind, "-o", file}, flags...)...)
		if c != 0 {
			t.Fatalf("exit %d: %s%s", c, stdout, errOut)
		}
		return file, stdout
	}
	plain, _ := gen("barrel", "plain.glb")
	fine, stdout := gen("barrel", "fine.glb", "-hd", "-json")
	again, _ := gen("barrel", "again.glb", "-hd")
	var doc struct {
		OK        bool `json:"ok"`
		Triangles int  `json:"triangles"`
		HD        struct {
			Before    int `json:"trianglesBefore"`
			Triangles int `json:"triangles"`
			Vertices  int `json:"vertices"`
			Bytes     int `json:"bytes"`
		} `json:"hd"`
	}
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("%v in %s", err, stdout)
	}
	a, _ := os.ReadFile(fine)
	b, _ := os.ReadFile(again)
	if !doc.OK || doc.HD.Before != doc.Triangles || doc.HD.Triangles < 4*doc.Triangles || doc.HD.Vertices == 0 || doc.HD.Bytes != len(a) {
		t.Errorf("document %+v of a file of %d bytes", doc, len(a))
	}
	if !bytes.Equal(a, b) {
		t.Error("two runs of -hd wrote different files")
	}
	height := func(file string) float64 {
		sc, _, err := climesh.LoadMeshInput(file)
		if err != nil {
			t.Fatal(err)
		}
		hi := 0.0
		for _, d := range sc.Built.Drawables {
			for i := range d.Parts {
				for _, p := range d.Parts[i].Mesh.Positions {
					hi = max(hi, float64(d.Node.WorldMatrix().TransformPoint(p).Y))
				}
			}
		}
		return hi
	}
	if was, is := height(plain), height(fine); is > was+0.001 || is < was-0.001 {
		t.Errorf("the barrel is %.4f high with -hd, want %.4f", is, was)
	}

	for _, args := range [][]string{{"-o", filepath.Join(dir, "x.obj"), "-hd"}, {"-hd"}} {
		if c, _, _ := clitest3.RunCLIForTest(t, append([]string{"gen", "mesh", "barrel"}, args...)...); c != 2 {
			t.Errorf("gen mesh barrel %v exits %d, want 2", args, c)
		}
	}
}

// TestGenMeshTextured checks -textured gives a generator's plain materials their maps in the same command, with -hd too, and lists them in the -json document.
func TestGenMeshTextured(t *testing.T) {
	file := filepath.Join(t.TempDir(), "barrel.glb")
	c, stdout, errOut := clitest3.RunCLIForTest(t, "gen", "mesh", "barrel", "-textured", "-hd", "-o", file, "-json")
	if c != 0 {
		t.Fatalf("exit %d: %s%s", c, stdout, errOut)
	}
	var doc struct {
		HD       struct{ Triangles int }
		Textured struct {
			Surfaces []struct{ Material, Surface string }
			Bytes    int
		}
	}
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("%v in %s", err, stdout)
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if doc.HD.Triangles == 0 || len(doc.Textured.Surfaces) == 0 || doc.Textured.Bytes != len(raw) {
		t.Errorf("document %+v of a file of %d bytes", doc, len(raw))
	}
	sc, _, err := climesh.LoadMeshInput(file)
	if err != nil {
		t.Fatal(err)
	}
	maps := 0
	for _, d := range sc.Built.Drawables {
		for i := range d.Parts {
			if d.Parts[i].Material.NormalTexture != nil {
				maps++
			}
		}
	}
	if maps == 0 {
		t.Error("no part has a normal map")
	}
	if c, _, _ := clitest3.RunCLIForTest(t, "gen", "mesh", "barrel", "-textured", "-o", file+".obj"); c != 2 {
		t.Errorf("-textured on an .obj exits %d, want 2", c)
	}
}

// TestGenMeshCrystalHasItsSurface checks that a crystal comes with its maps unless -textured=false.
func TestGenMeshCrystalHasItsSurface(t *testing.T) {
	dir := t.TempDir()
	mapped := func(name string, flags ...string) bool {
		t.Helper()
		file := filepath.Join(dir, name)
		if c, stdout, errOut := clitest3.RunCLIForTest(t, append([]string{"gen", "mesh", "crystal", "-o", file}, flags...)...); c != 0 {
			t.Fatalf("%v: exit %d: %s%s", flags, c, stdout, errOut)
		}
		sc, _, err := climesh.LoadMeshInput(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range sc.Built.Drawables {
			for i := range d.Parts {
				if m := &d.Parts[i].Material; m.NormalTexture != nil && m.EmissiveTexture != nil {
					return true
				}
			}
		}
		return false
	}
	if !mapped("crystal.glb") {
		t.Error("a crystal has no maps of its surface and its light")
	}
	if mapped("plain.glb", "-textured=false") {
		t.Error("-textured=false gives the crystal maps")
	}
}

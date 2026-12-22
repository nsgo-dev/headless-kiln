package clitests4

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// testVox returns a .vox file of one 2x2x2 cube of palette index 1 and a glowing voxel of index 2 on top, with a palette and a MATL chunk.
func testVox() []byte {
	i32 := func(b []byte, v int) []byte { return binary.LittleEndian.AppendUint32(b, uint32(v)) }
	str := func(b []byte, s string) []byte { return append(i32(b, len(s)), s...) }
	var chunks []byte
	chunk := func(id string, content []byte) {
		chunks = append(i32(i32(append(chunks, id...), len(content)), 0), content...)
	}
	chunk("SIZE", i32(i32(i32(nil, 2), 2), 3))
	xyzi := i32(nil, 9)
	for z := range 2 {
		for y := range 2 {
			for x := range 2 {
				xyzi = append(xyzi, byte(x), byte(y), byte(z), 1)
			}
		}
	}
	chunk("XYZI", append(xyzi, 0, 0, 2, 2))
	pal := make([]byte, 1024)
	copy(pal, []byte{60, 140, 220, 255, 255, 200, 40, 255})
	chunk("RGBA", pal)
	matl := str(str(str(str(i32(i32(nil, 2), 2), "_type"), "_emit"), "_emit"), "1.5")
	chunk("MATL", matl)
	out := i32([]byte("VOX "), 150)
	out = i32(i32(append(out, "MAIN"...), 0), len(chunks))
	return append(out, chunks...)
}

// TestConvertVox converts a .vox with kiln convert in both colour modes, refuses voxel flags on other formats, and feeds the .vox to import and the shared mesh loader.
func TestConvertVox(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "crate.vox")
	if err := os.WriteFile(in, testVox(), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, colors := range []string{"vertex", "texture"} {
		out := filepath.Join(dir, "crate-"+colors+".glb")
		code, st, stderr := clitest1.RunCapture(t, "convert", in, "-o", out, "-voxel-size", "0.05", "-voxel-colors", colors, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("convert -voxel-colors %s: exit %d\n%s\n%s", colors, code, st, stderr)
		}
		var res cliassemble3.ConvertResult
		clitest1.DecodeOne(t, st, &res)
		// The cube's five whole faces and its top, split around the glowing voxel into two rectangles, and the glowing voxel's five visible faces.
		if r := res.Vox; r == nil || r.Triangles != 24 || r.Materials != 2 || r.Voxels != 9 || math.Abs(r.Size[0]-0.1) > 1e-6 || math.Abs(r.Size[1]-0.15) > 1e-6 || math.Abs(r.Size[2]-0.1) > 1e-6 {
			t.Fatalf("convert report %+v", res.Vox)
		}
		if fi, err := os.Stat(out); err != nil || int(fi.Size()) != res.Bytes {
			t.Fatalf("output %v, JSON says %d bytes", err, res.Bytes)
		}
	}

	sc, ds, err := climesh.LoadMeshInput(in)
	if err != nil || sc == nil || len(sc.Built.Drawables) == 0 {
		t.Fatalf("loadMeshInput .vox: %v %v", err, ds)
	}

	// An -o the scene could not reference the model from is refused before the converted GLB is written beside the model.
	if code, _, stderr := clitest1.RunCapture(t, "import", in, "-o", filepath.Join(dir, "elsewhere", "crate.scene.yaml")); code != clicore.ExitUsage {
		t.Fatalf("import -o outside the model's directory: exit %d, want usage (%s)", code, strings.TrimSpace(stderr))
	}
	if _, err := os.Stat(in + ".glb"); !os.IsNotExist(err) {
		t.Fatalf("import with a refused -o wrote %s.glb: %v", in, err)
	}

	code, st, stderr := clitest1.RunCapture(t, "import", in, "-o", filepath.Join(dir, "crate.scene.yaml"), "-json")
	if code != clicore.ExitOK {
		t.Fatalf("import: exit %d\n%s\n%s", code, st, stderr)
	}
	var imp clibakemaps.ImportResult
	clitest1.DecodeOne(t, st, &imp)
	if imp.Vox == nil || imp.Converted != in+".glb" || imp.Triangles != 24 {
		t.Fatalf("import result %+v", imp)
	}

	glb := filepath.Join(dir, "a.glb")
	clitest1.WriteTestFile(t, glb, "")
	for _, args := range [][]string{
		{"convert", glb, "-voxel-size", "0.2", "-o", filepath.Join(dir, "b.glb")},
		{"convert", in, "-voxel-pivot", "top"},
		{"convert", in, "-voxel-colors", "rgb"},
		{"convert", in, "-voxel-size", "0"},
		{"import", in, "-unit", "cm"},
	} {
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want usage (%s)", args, code, strings.TrimSpace(stderr))
		}
	}
	bad := filepath.Join(dir, "bad.vox")
	clitest1.WriteTestFile(t, bad, "VOX \x96\x00\x00\x00MAIN")
	code, st, _ = clitest1.RunCapture(t, "convert", bad, "-json")
	var res cliassemble3.ConvertResult
	clitest1.DecodeOne(t, st, &res)
	if code == clicore.ExitOK || res.Error == "" {
		t.Errorf("truncated .vox: exit %d, error %q", code, res.Error)
	}
}

package clitests9

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/particles"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
)

func runSDFBake(t *testing.T, args ...string) clispatial.SdfbakeResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run(append([]string{"sdfbake"}, append(args, "-json")...), nil, &stdout, &stderr); code != 0 {
		t.Fatalf("sdfbake %v exited %d: %s%s", args, code, stdout.String(), stderr.String())
	}
	var res clispatial.SdfbakeResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("decode result: %v\n%s", err, stdout.String())
	}
	return res
}

func readSDFMeta(t *testing.T, dir string) clispatial.SdfMeta {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "sdf.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m clispatial.SdfMeta
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// TestSDFBakeCLINSGo bakes the test cube for NSGo Game and reads the emitter back with NSGo Game: its sdf collider holds the raw-float volume's distances on the voxel centres.
func TestSDFBakeCLINSGo(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "cube.glb")
	clitest2.WriteRemeshTestGLB(t, in, false)
	res := runSDFBake(t, in, "-resolution", "20", "-format", "nsgo", "-o", filepath.Join(dir, "nsgo"))
	if filepath.Base(res.File) != "sdf.particles3d.yaml" || res.Resolution != [3]int{20, 20, 20} {
		t.Fatalf("result = %+v", res)
	}
	cfg, err := particles.LoadConfig3DFile(res.File)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Colliders) != 1 || cfg.Colliders[0].Kind != particles.Collider3DSDF || cfg.Colliders[0].SDF == nil {
		t.Fatalf("colliders = %+v", cfg.Colliders)
	}
	g := cfg.Colliders[0].SDF
	// The cube spans ±0.5 m inside 20 voxels of 1/16 m, so the voxel centres run ±(0.625 - 1/32).
	if g.SizeX != 20 || g.SizeY != 20 || g.SizeZ != 20 || g.Min != (math3d.Vec3{X: -0.59375, Y: -0.59375, Z: -0.59375}) || g.Max != (math3d.Vec3{X: 0.59375, Y: 0.59375, Z: 0.59375}) {
		t.Fatalf("grid %dx%dx%d over %v-%v", g.SizeX, g.SizeY, g.SizeZ, g.Min, g.Max)
	}
	runSDFBake(t, in, "-resolution", "20", "-format", "raw-float", "-o", filepath.Join(dir, "float"))
	raw, err := os.ReadFile(filepath.Join(dir, "float", "sdf.raw"))
	if err != nil {
		t.Fatal(err)
	}
	for i, d := range g.Distances {
		if want := math.Float32frombits(binary.LittleEndian.Uint32(raw[4*i:])); d != want {
			t.Fatalf("distance %d is %v, raw-float has %v", i, d, want)
		}
	}
	if m := readSDFMeta(t, filepath.Join(dir, "nsgo")); m.Format != "nsgo" || m.File != "sdf.particles3d.yaml" || m.Encoding.Type != "float32" {
		t.Errorf("meta = %+v", m)
	}
}

// TestSDFBakeCLIFormats bakes the test cube in every format and checks sdf.json against the files: sizes, encodings, the atlas layout, and that the 16-bit values decode to the float volume within one step.
func TestSDFBakeCLIFormats(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "cube.glb")
	clitest2.WriteRemeshTestGLB(t, in, false)

	floatDir := filepath.Join(dir, "float")
	res := runSDFBake(t, in, "-resolution", "20", "-format", "raw-float", "-o", floatDir)
	if res.Resolution != [3]int{20, 20, 20} || res.InsideVoxels == 0 || res.MinDistance >= 0 || res.MaxDistance <= 0 {
		t.Fatalf("result = %+v", res)
	}
	fm := readSDFMeta(t, floatDir)
	if fm.Version != 1 || fm.File != "sdf.raw" || fm.Format != "raw-float" || fm.Resolution != res.Resolution || fm.Padding != 2 {
		t.Errorf("float meta = %+v", fm)
	}
	if want := 1.0 / 16; math.Abs(fm.VoxelSize-want) > 1e-9 {
		t.Errorf("voxelSize = %v, want %v", fm.VoxelSize, want)
	}
	for a := range 3 {
		if math.Abs(fm.Bounds.Max[a]-fm.Bounds.Min[a]-20*fm.VoxelSize) > 1e-9 || math.Abs(fm.MeshBounds.Max[a]-0.5) > 1e-6 {
			t.Errorf("axis %d: bounds %v, mesh bounds %v", a, fm.Bounds, fm.MeshBounds)
		}
	}
	if fm.Encoding.Type != "float32" || fm.Encoding.Endian != "little" || fm.Encoding.Scale != 1 || fm.Encoding.Offset != 0 {
		t.Errorf("float encoding = %+v", fm.Encoding)
	}
	if len(fm.AxisOrder) != 3 || fm.AxisOrder[0] != "x" || fm.AxisOrder[2] != "z" || fm.Inside != "negative" || fm.Sign != "generalized-winding-number" || fm.Atlas != nil {
		t.Errorf("float meta = %+v", fm)
	}
	raw, err := os.ReadFile(filepath.Join(floatDir, "sdf.raw"))
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) != 4*20*20*20 {
		t.Fatalf("float volume is %d bytes", len(raw))
	}
	floats := make([]float64, len(raw)/4)
	for i := range floats {
		floats[i] = float64(math.Float32frombits(binary.LittleEndian.Uint32(raw[4*i:])))
	}
	// Voxel (10, 10, 10) is centred half a voxel off the cube's middle on every axis.
	if c := floats[(10*20+10)*20+10]; math.Abs(c+0.5-0.5/16) > 1e-6 {
		t.Errorf("centre voxel distance = %v", c)
	}

	r16Dir := filepath.Join(dir, "r16")
	runSDFBake(t, in, "-resolution", "20", "-format", "raw16", "-narrow-band", "0.2", "-o", r16Dir)
	rm := readSDFMeta(t, r16Dir)
	if rm.Encoding.Type != "uint16" || rm.Encoding.Endian != "little" || rm.NarrowBand != 0.2 || rm.Encoding.Offset != -32768*rm.Encoding.Scale || math.Abs(rm.Encoding.UnormScale-65535*rm.Encoding.Scale) > 1e-12 {
		t.Errorf("raw16 meta = %+v", rm)
	}
	raw16, err := os.ReadFile(filepath.Join(r16Dir, "sdf.raw"))
	if err != nil {
		t.Fatal(err)
	}
	if len(raw16) != 2*len(floats) {
		t.Fatalf("raw16 volume is %d bytes", len(raw16))
	}
	for i, f := range floats {
		got := float64(binary.LittleEndian.Uint16(raw16[2*i:]))*rm.Encoding.Scale + rm.Encoding.Offset
		if want := max(-0.2, min(0.2, f)); math.Abs(got-want) > rm.Encoding.Scale {
			t.Fatalf("voxel %d decodes to %v, want %v", i, got, want)
		}
	}

	pngDir := filepath.Join(dir, "png")
	runSDFBake(t, in, "-resolution", "20", "-o", pngDir)
	pm := readSDFMeta(t, pngDir)
	if pm.File != "sdf.png" || pm.Atlas == nil || pm.Atlas.Columns*pm.Atlas.Rows != pm.Resolution[2] || pm.Atlas.TileWidth != 20 || pm.Atlas.TileHeight != 20 || pm.Resolution[2] != 20 {
		t.Fatalf("png meta = %+v atlas %+v", pm, pm.Atlas)
	}
	f, err := os.Open(filepath.Join(pngDir, "sdf.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	g, ok := img.(*image.Gray16)
	if !ok || g.Bounds().Dx() != pm.Atlas.Columns*20 || g.Bounds().Dy() != pm.Atlas.Rows*20 {
		t.Fatalf("atlas is %T %v", img, img.Bounds())
	}
	// Slice k=3, voxel (i=2, j=5): Y runs up inside a tile.
	k, i, j := 3, 2, 5
	px := g.Gray16At((k%pm.Atlas.Columns)*20+i, (k/pm.Atlas.Columns)*20+19-j).Y
	got := float64(px)*pm.Encoding.Scale + pm.Encoding.Offset
	if want := floats[(k*20+j)*20+i]; math.Abs(got-want) > pm.Encoding.Scale {
		t.Errorf("atlas texel decodes to %v, want %v", got, want)
	}
}

// TestSDFBakeCLIDeterministic requires two bakes of the same input to write byte-identical files.
func TestSDFBakeCLIDeterministic(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "cube.glb")
	clitest2.WriteRemeshTestGLB(t, in, false)
	runSDFBake(t, in, "-resolution", "16", "-o", filepath.Join(dir, "a"))
	runSDFBake(t, in, "-resolution", "16", "-o", filepath.Join(dir, "b"))
	for _, name := range []string{"sdf.png", "sdf.json"} {
		a, errA := os.ReadFile(filepath.Join(dir, "a", name))
		b, errB := os.ReadFile(filepath.Join(dir, "b", name))
		if errA != nil || errB != nil || !bytes.Equal(a, b) {
			t.Errorf("%s differs between runs (%v, %v)", name, errA, errB)
		}
	}
}

func TestSDFBakeCLIUsage(t *testing.T) {
	for _, args := range [][]string{
		{"sdfbake", "x.glb", "-resolution", "4"},
		{"sdfbake", "x.glb", "-resolution", "16", "-padding", "8"},
		{"sdfbake", "x.glb", "-narrow-band", "-1"},
		{"sdfbake", "x.glb", "-format", "vdb"},
		{"sdfbake"},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != 2 {
			t.Errorf("%v exited %d, want 2", args, code)
		}
	}
}

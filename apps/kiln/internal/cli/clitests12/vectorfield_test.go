package clitests12

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/particles"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
)

// TestVectorfieldCLIAroundMesh flows wind around the test cube and checks every output against field.json: zero inside the cube, the wind untouched far from it, the engine files' axes and sizes, and identical bytes on a second run.
func TestVectorfieldCLIAroundMesh(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "cube.glb")
	clitest2.WriteRemeshTestGLB(t, in, false)
	out := filepath.Join(dir, "vf")
	args := []string{"-mesh", in, "-wind", "1,0,0.5", "-resolution", "16,12,8", "-format", "fga,vf,slices-png,raw-float,raw-half", "-o", out}
	res := clitest3.RunVectorfield(t, args...)
	if !res.OK || res.Resolution != [3]int{16, 12, 8} || res.Triangles == 0 || len(res.Files) != 5 || res.Preview == "" {
		t.Fatalf("result = %+v", res)
	}
	// The cube spans ±0.5 m; the default falloff is a fifth of that and the box grows by a quarter more.
	if math.Abs(res.Bounds.Max[0]-0.95) > 1e-6 || math.Abs(res.Bounds.Min[1]+0.95) > 1e-6 {
		t.Errorf("bounds = %+v, want ±0.95", res.Bounds)
	}
	if math.Abs(res.MaxMagnitude-math.Hypot(1, 0.5)) > 1e-5 {
		t.Errorf("max magnitude %v, want the wind's", res.MaxMagnitude)
	}
	var meta clispatial.VfMeta
	data, err := os.ReadFile(filepath.Join(out, "field.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &meta); err != nil {
		t.Fatal(err)
	}
	if len(meta.Outputs) != 5 {
		t.Fatalf("outputs = %+v", meta.Outputs)
	}
	byFormat := map[string]clispatial.VfOutput{}
	for _, o := range meta.Outputs {
		byFormat[o.Format] = o
	}
	if o := byFormat["fga"]; o.Frame.Name != "unreal" || o.Resolution != [3]int{16, 8, 12} || o.Frame.Units != "cm" || math.Abs(o.Bounds.Max[2]-95) > 1e-4 || math.Abs(o.MaxMagnitude-100*res.MaxMagnitude) > 1e-3 {
		t.Errorf("fga = %+v", o)
	}
	if o := byFormat["vf"]; o.Frame.Name != "unity" || o.Resolution != [3]int{16, 12, 8} {
		t.Errorf("vf = %+v", o)
	}
	if o := byFormat["slices-png"]; o.Atlas == nil || o.Atlas.Columns != 3 || o.Atlas.TileWidth != 16 || o.Encoding == nil {
		t.Errorf("slices-png = %+v", o)
	}

	raw, err := os.ReadFile(filepath.Join(out, "field.raw"))
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) != 12*16*12*8 {
		t.Fatalf("raw is %d bytes", len(raw))
	}
	vel := func(i, j, k int) [3]float32 {
		o := 12 * (i + 16*(j+12*k))
		var v [3]float32
		for c := range 3 {
			v[c] = math.Float32frombits(binary.LittleEndian.Uint32(raw[o+4*c:]))
		}
		return v
	}
	if v := vel(8, 6, 4); v != ([3]float32{}) {
		t.Errorf("centre cell inside the cube = %v, want 0", v)
	}
	if v := vel(0, 0, 0); v != ([3]float32{1, 0, 0.5}) {
		t.Errorf("corner cell far from the cube = %v, want the wind", v)
	}
	// Beside the +Y face, the wind is already parallel to it and passes unchanged; the normal component is zero there.
	if v := vel(8, 9, 4); math.Abs(float64(v[1])) > 1e-6 {
		t.Errorf("cell above the cube = %v, want no vertical flow", v)
	}

	fga, err := os.ReadFile(filepath.Join(out, "field.fga"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(fga), "16,8,12,\n-95,-95,-95,\n95,95,95,\n") {
		t.Errorf("fga header %q", fga[:min(len(fga), 40)])
	}
	vf, err := os.ReadFile(filepath.Join(out, "field.vf"))
	if err != nil {
		t.Fatal(err)
	}
	if string(vf[:4]) != "VF_V" || binary.LittleEndian.Uint16(vf[4:]) != 16 || len(vf) != 10+12*16*12*8 {
		t.Errorf("vf header %q, %d bytes", vf[:10], len(vf))
	}
	// Unity mirrors X: its first cell is glTF's last along X, with X negated.
	first := [3]float32{math.Float32frombits(binary.LittleEndian.Uint32(vf[10:])), math.Float32frombits(binary.LittleEndian.Uint32(vf[14:])), math.Float32frombits(binary.LittleEndian.Uint32(vf[18:]))}
	if g := vel(15, 0, 0); first != [3]float32{-g[0], g[1], g[2]} {
		t.Errorf("vf first cell %v, glTF cell (15,0,0) %v", first, g)
	}

	again := clitest3.RunVectorfield(t, append(args[:len(args)-1], filepath.Join(dir, "vf2"))...)
	for i, f := range res.Files {
		a, _ := os.ReadFile(f)
		b, _ := os.ReadFile(again.Files[i])
		if !bytes.Equal(a, b) {
			t.Errorf("%s differs between runs", filepath.Base(f))
		}
	}
}

func TestVectorfieldCLISourcesAndNormalize(t *testing.T) {
	out := t.TempDir()
	res := clitest3.RunVectorfield(t, "-curl", "1", "-vortex", "0,0,0,0,1,0,2,0.5", "-attractor", "0.5,0,0,1,0.3", "-repulsor", "-0.5,0,0,1,0.3", "-normalize", "-strength", "3", "-resolution", "12", "-format", "vf", "-preview", "z", "-o", out)
	if math.Abs(res.MaxMagnitude-3) > 1e-5 || res.Resolution != [3]int{12, 12, 12} {
		t.Errorf("result = %+v", res)
	}
	if _, err := os.Stat(filepath.Join(out, "preview.png")); err != nil {
		t.Error(err)
	}
}

// TestVectorfieldCLINSGo writes the NSGo Game emitter and reads it back with NSGo Game: its field is the grid on the cell centres and its attractor is tight at -tightness per second, with no drag.
func TestVectorfieldCLINSGo(t *testing.T) {
	out := t.TempDir()
	res := clitest3.RunVectorfield(t, "-wind", "1,0,0", "-vortex", "0,0,0,0,1,0,1,0.5", "-resolution", "8,4,6", "-bounds", "-1,0,-1,1,1,2", "-format", "nsgo", "-tightness", "2.5", "-preview", "none", "-o", out)
	if !res.OK || len(res.Files) != 1 || filepath.Base(res.Files[0]) != "field.particles3d.yaml" {
		t.Fatalf("result = %+v", res)
	}
	cfg, err := particles.LoadConfig3DFile(res.Files[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Attractors) != 1 || cfg.Attractors[0].Kind != particles.Attractor3DVectorField || cfg.Attractors[0].Strength != 1 || cfg.Drag != 0 || math.Abs(float64(cfg.Attractors[0].Tightness)+math.Expm1(-2.5/60)) > 1e-6 {
		t.Fatalf("emitter = %+v", cfg)
	}
	vf := cfg.Attractors[0].VectorField
	// Cells are 0.25 x 0.25 x 0.5 m, so the nodes run from the first cell centre to the last.
	if vf.SizeX != 8 || vf.SizeY != 4 || vf.SizeZ != 6 || vf.Min != (math3d.Vec3{X: -0.875, Y: 0.125, Z: -0.75}) || vf.Max != (math3d.Vec3{X: 0.875, Y: 0.875, Z: 1.75}) {
		t.Fatalf("field %dx%dx%d over %v-%v", vf.SizeX, vf.SizeY, vf.SizeZ, vf.Min, vf.Max)
	}
	var meta clispatial.VfMeta
	data, err := os.ReadFile(filepath.Join(out, "field.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &meta); err != nil {
		t.Fatal(err)
	}
	if o := meta.Outputs[0]; o.Format != "nsgo" || o.Frame.Name != "gltf" || o.Resolution != [3]int{8, 4, 6} || o.Bounds.Min[0] != -0.875 || o.Bounds.Max[2] != 1.75 {
		t.Errorf("nsgo output = %+v", o)
	}
}

func TestVectorfieldCLIUsage(t *testing.T) {
	for _, args := range [][]string{
		{},
		{"-curl", "1", "-format", "vdb"},
		{"-curl", "1", "-resolution", "1"},
		{"-curl", "1", "-bounds", "1,1,1,0,0,0"},
		{"-vortex", "0,0,0,0,0,0,1,1"},
		{"-attractor", "0,0,0,1"},
		{"-curl", "1", "-preview", "w"},
		{"-curl", "1", "-format", "nsgo", "-tightness", "0"},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(append([]string{"vectorfield", "-o", t.TempDir()}, args...), nil, &stdout, &stderr); code != 2 {
			t.Errorf("%v exited %d, want 2: %s", args, code, stderr.String())
		}
	}
}

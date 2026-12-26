package clitests14

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// glbVertexData returns the attributes and indices of each primitive of the GLB at path, in mesh then primitive order, as the numbers its accessors store. It reads them itself because a glTF loader rejects the broken rig in skin.glb.
func glbVertexData(t *testing.T, path string) []map[string][][]float64 {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	n := int(binary.LittleEndian.Uint32(raw[12:]))
	bin := raw[20+n+8:]
	var doc struct {
		Meshes []struct {
			Primitives []struct {
				Attributes map[string]int `json:"attributes"`
				Indices    *int           `json:"indices"`
			} `json:"primitives"`
		} `json:"meshes"`
		Accessors []struct {
			BufferView    int    `json:"bufferView"`
			ByteOffset    int    `json:"byteOffset"`
			ComponentType int    `json:"componentType"`
			Count         int    `json:"count"`
			Type          string `json:"type"`
		} `json:"accessors"`
		BufferViews []struct {
			ByteOffset int `json:"byteOffset"`
			ByteStride int `json:"byteStride"`
		} `json:"bufferViews"`
	}
	if err := json.Unmarshal(raw[20:20+n], &doc); err != nil {
		t.Fatal(err)
	}
	read := func(i int) [][]float64 {
		acc := doc.Accessors[i]
		view := doc.BufferViews[acc.BufferView]
		parts := map[string]int{"SCALAR": 1, "VEC2": 2, "VEC3": 3, "VEC4": 4}[acc.Type]
		size := map[int]int{5121: 1, 5123: 2, 5125: 4, 5126: 4}[acc.ComponentType]
		stride := view.ByteStride
		if stride == 0 {
			stride = parts * size
		}
		out := make([][]float64, acc.Count)
		for v := range out {
			at := bin[view.ByteOffset+acc.ByteOffset+v*stride:]
			for c := range parts {
				var x float64
				switch b := at[c*size:]; acc.ComponentType {
				case 5121:
					x = float64(b[0])
				case 5123:
					x = float64(binary.LittleEndian.Uint16(b))
				case 5125:
					x = float64(binary.LittleEndian.Uint32(b))
				default:
					x = float64(math.Float32frombits(binary.LittleEndian.Uint32(b)))
				}
				out[v] = append(out[v], x)
			}
		}
		return out
	}
	var prims []map[string][][]float64
	for _, m := range doc.Meshes {
		for _, p := range m.Primitives {
			data := map[string][][]float64{}
			for name, i := range p.Attributes {
				data[name] = read(i)
			}
			if p.Indices != nil {
				data["indices"] = read(*p.Indices)
			}
			prims = append(prims, data)
		}
	}
	return prims
}

// TestMergedUVAndSnapCommandsKeepGeometry runs the call each former kiln meshuvtile, meshalign and rigcheck -fix call maps to. Each writes the vertices the old command wrote, recorded in old.json by the last kiln that had them: the attributes listed there, and every other one as in the input.
func TestMergedUVAndSnapCommandsKeepGeometry(t *testing.T) {
	const dir = "testdata/uvsnap"
	now := map[string]string{
		"meshuvtile -channel 1 -repeat-u 2 -repeat-v 3 -udim 1013":            "uvfix -channel 1 -scale 2,3 -pivot 0,0 -offset 2,1 -recalc-tangents=false",
		"meshuvtile -match wood -texel-density 300 -tex-size 512 -repeat-u 2": "uvfix -match wood -texel-density 300 -tex-size 512 -scale 2,1 -pivot 0,0 -recalc-tangents=false",
		"meshuvtile -texel-density 700 -udim 1001":                            "uvfix -texel-density 700 -pivot 0,0 -recalc-tangents=false",
		"meshalign": "meshquantize -grid 0.05 -drop-degenerate=false",
		"meshalign -grid 0.2 -axes zx -mode floor -texel-size 64 -ground": "meshquantize -grid 0.2 -axes zx -mode floor -texel-size 64 -ground -drop-degenerate=false",
		"meshalign -grid 0 -uv-grid 0.125 -mode ceil":                     "meshquantize -pos-bits 0 -uv-grid 0.125 -mode ceil -drop-degenerate=false",
		"meshalign -grid 0.13 -mode ceil -recalc-normals":                 "meshquantize -grid 0.13 -mode ceil -recalc-normals -smooth-seams -drop-degenerate=false",
		"rigcheck -fix": "meshskinfix -prune 0 -sort=false",
	}
	raw, err := os.ReadFile(filepath.Join(dir, "old.json"))
	if err != nil {
		t.Fatal(err)
	}
	var old []struct {
		Command string                   `json:"command"`
		Input   string                   `json:"input"`
		Changed []map[string][][]float64 `json:"changed"`
	}
	if err := json.Unmarshal(raw, &old); err != nil {
		t.Fatal(err)
	}
	if len(old) != len(now) {
		t.Fatalf("old.json records %d calls, want %d", len(old), len(now))
	}
	for _, o := range old {
		t.Run(o.Command, func(t *testing.T) {
			in, out := filepath.Join(dir, o.Input), filepath.Join(t.TempDir(), "out.glb")
			call := strings.Fields(now[o.Command])
			if len(call) == 0 {
				t.Fatal("no call replaces it")
			}
			args := append([]string{call[0], in, "-o", out}, call[1:]...)
			if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			before, got := glbVertexData(t, in), glbVertexData(t, out)
			if len(got) != len(o.Changed) || len(before) != len(got) {
				t.Fatalf("%d primitives, want %d", len(got), len(o.Changed))
			}
			for i, prim := range got {
				want := before[i]
				for name, v := range o.Changed[i] {
					want[name] = v
				}
				if len(prim) != len(want) {
					t.Errorf("primitive %d has %d attributes, want %d", i, len(prim), len(want))
				}
				for name := range want {
					if len(prim[name]) != len(want[name]) {
						t.Errorf("primitive %d %s: %d vertices, want %d", i, name, len(prim[name]), len(want[name]))
						continue
					}
					for v := range want[name] {
						for c, x := range want[name][v] {
							if math.Abs(prim[name][v][c]-x) > 1e-5 {
								t.Fatalf("primitive %d %s vertex %d: %v, want %v", i, name, v, prim[name][v], want[name][v])
							}
						}
					}
				}
			}
		})
	}
}

// TestUVFixTexelDensity covers uvfix -texel-density and a -match that filters a transform: the wood quad reaches the density alone, and kiln texel measures the same.
func TestUVFixTexelDensity(t *testing.T) {
	dir := t.TempDir()
	in, out := filepath.Join(dir, "prop.glb"), filepath.Join(dir, "out.glb")
	uv0, _ := writeUVChannelGLB(t, in)
	code, stdout, stderr := clitest1.RunCapture(t, "uvfix", in, "-match", "wall", "-texel-density", "256", "-tex-size", "512", "-pivot", "0,0", "-o", out, "-json")
	var doc struct {
		Before float64 `json:"texelDensityBefore"`
		After  float64 `json:"texelDensityAfter"`
		Scale  float64 `json:"densityScale"`
	}
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil || code != clicore.ExitOK {
		t.Fatalf("exit %d, %v: %s", code, err, stderr)
	}
	// One square metre over the whole 512 px texture is 512 px/m.
	if math.Abs(doc.Before-512) > 1e-3 || math.Abs(doc.After-256) > 1e-3 || math.Abs(doc.Scale-0.5) > 1e-6 {
		t.Errorf("density %+v, want 512 to 256 by 0.5", doc)
	}
	got := glbVertexData(t, out)
	for v, uv := range uv0 {
		wall, trim := got[0]["TEXCOORD_0"][v], got[1]["TEXCOORD_0"][v]
		if math.Abs(wall[0]-float64(uv.X)/2) > 1e-6 || math.Abs(wall[1]-float64(uv.Y)/2) > 1e-6 {
			t.Errorf("wall UV %d is %v, want half of %v", v, wall, uv)
		}
		if trim[0] != float64(uv.X) || trim[1] != float64(uv.Y) {
			t.Errorf("trim UV %d is %v, want %v as it was", v, trim, uv)
		}
	}

	obj := filepath.Join(dir, "out.obj")
	if code, _, stderr := clitest1.RunCapture(t, "uvfix", in, "-texel-density", "256", "-o", obj); code != clicore.ExitOK {
		t.Fatalf("-o out.obj: exit %d: %s", code, stderr)
	}
	if b, err := os.ReadFile(obj); err != nil || !bytes.Contains(b, []byte("\nvt ")) {
		t.Errorf("-o out.obj: %v, %.60q", err, b)
	}

	for _, c := range []struct {
		want int
		args []string
	}{
		{clicore.ExitUsage, []string{"-tex-size", "512"}},
		{clicore.ExitUsage, []string{"-texel-density", "256", "-tex-size", "8"}},
		{clicore.ExitUsage, []string{"-texel-density", "-1"}},
		{clicore.ExitUsage, []string{"-texel-density", "256", "-normalize"}},
		{clicore.ExitUsage, []string{"-texel-density", "256", "-move-uv", "1:2"}},
		{clicore.ExitUsage, []string{"-move-uv", "1:2", "-o", obj}},
		{clicore.ExitFailed, []string{"-flip-v", "-match", "glass"}},
	} {
		if code, _, stderr := clitest1.RunCapture(t, append([]string{"uvfix", in, "-o", out}, c.args...)...); code != c.want {
			t.Errorf("uvfix %v: exit %d, want %d: %s", c.args, code, c.want, stderr)
		}
	}
}

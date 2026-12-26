package clitests14

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// uvsetKind is a way to spell one picture: at the second UV set, or at the first through a transform.
type uvsetKind struct {
	name string
	tr   render3d.UVTransform // the zero one for the second set
}

var uvsetKinds = []uvsetKind{
	{name: "second set"},
	{"turned", render3d.UVTransform{Scale: [2]float32{1, 1}, Rotation: math.Pi / 2, Offset: [2]float32{0, 1}}},
	{"scaled", render3d.UVTransform{Scale: [2]float32{2, 2}}},
}

const (
	uvsetPlain   = iota // read at the first UV set as it is
	uvsetSpelled        // the same picture spelled as the kind says
	uvsetMixed          // the base colour spelled as the kind says, the other maps at the first set
)

// uvsetFaces are a cube's faces: the normal, and the directions U and V grow in.
var uvsetFaces = [6][3]math3d.Vec3{
	{{X: 1}, {Z: -1}, {Y: -1}}, {{X: -1}, {Z: 1}, {Y: -1}}, {{Y: 1}, {X: 1}, {Z: 1}},
	{{Y: -1}, {X: 1}, {Z: -1}}, {{Z: 1}, {X: 1}, {Y: -1}}, {{Z: -1}, {X: -1}, {Y: -1}},
}

// uvsetImage draws an atlas of 3x2 cells, 8 texels each, with a gradient that tells a cell's corners apart.
func uvsetImage(t *testing.T, at func(cell int, k float64) color.NRGBA) map[string]any {
	t.Helper()
	m := image.NewNRGBA(image.Rect(0, 0, 24, 16))
	for y := range 16 {
		for x := range 24 {
			m.SetNRGBA(x, y, at(y/8*3+x/8, (float64(x%8)*0.6+float64(y%8)*0.4)/7))
		}
	}
	var w bytes.Buffer
	if err := png.Encode(&w, m); err != nil {
		t.Fatal(err)
	}
	return map[string]any{"uri": "data:image/png;base64," + base64.StdEncoding.EncodeToString(w.Bytes())}
}

// writeUVSetCube writes a cube with a base colour, metallic-roughness and normal map as glTF, spelled as mode says. With two, a second cube has a material that differs from the first one's only in being read at the first set as it is.
func writeUVSetCube(t *testing.T, path string, k uvsetKind, mode int, two bool) {
	t.Helper()
	const n = 3
	var pos, nrm, uv, other []float32
	var idx []uint16
	for f, d := range uvsetFaces {
		base := uint16(len(pos) / 3)
		cell := func(f int, s, t float32) []float32 {
			return []float32{(float32(f%3) + 0.1 + 0.8*s) / 3, (float32(f/3) + 0.1 + 0.8*t) / 2}
		}
		for j := range n {
			for i := range n {
				s, v := float32(i)/(n-1), float32(j)/(n-1)
				p := d[0].Scale(0.5).Add(d[1].Scale(s - 0.5)).Add(d[2].Scale(v - 0.5))
				pos, nrm = append(pos, p.X, p.Y, p.Z), append(nrm, d[0].X, d[0].Y, d[0].Z)
				uv, other = append(uv, cell(f, s, v)...), append(other, cell((f+2)%6, 1-s, v)...)
			}
		}
		for j := range uint16(n - 1) {
			for i := range uint16(n - 1) {
				a := base + j*n + i
				idx = append(idx, a, a+n, a+1, a+1, a+n, a+n+1)
			}
		}
	}
	sets := [][]float32{uv}
	info := map[string]any{}
	turn := 0.0
	switch {
	case mode == uvsetPlain:
	case k.tr == render3d.UVTransform{}:
		sets, info = [][]float32{other, uv}, map[string]any{"texCoord": 1}
	default:
		// The coordinates the transform takes to uv.
		a := k.tr.Affine2x3()
		det := a[0]*a[4] - a[1]*a[3]
		raw := make([]float32, len(uv))
		for i := 0; i < len(uv); i += 2 {
			x, y := uv[i]-a[2], uv[i+1]-a[5]
			raw[i], raw[i+1] = (a[4]*x-a[1]*y)/det, (a[0]*y-a[3]*x)/det
		}
		sets = [][]float32{raw}
		info = map[string]any{"extensions": map[string]any{"KHR_texture_transform": map[string]any{"offset": k.tr.Offset, "scale": k.tr.Scale, "rotation": k.tr.Rotation}}}
		turn = float64(k.tr.Rotation)
	}
	ref := func(tex int, info map[string]any) map[string]any {
		out := map[string]any{"index": tex}
		for k, v := range info {
			out[k] = v
		}
		return out
	}
	rest := info
	if mode == uvsetMixed {
		rest = nil
	}
	var buf []byte
	var views, accs []any
	add := func(v any, comp int, typ string, count int) int {
		for len(buf)%4 != 0 {
			buf = append(buf, 0)
		}
		off := len(buf)
		buf, _ = binary.Append(buf, binary.LittleEndian, v)
		views = append(views, map[string]any{"buffer": 0, "byteOffset": off, "byteLength": len(buf) - off})
		acc := map[string]any{"bufferView": len(views) - 1, "componentType": comp, "type": typ, "count": count}
		if len(accs) == 0 {
			acc["min"], acc["max"] = []float64{-.5, -.5, -.5}, []float64{.5, .5, .5}
		}
		accs = append(accs, acc)
		return len(accs) - 1
	}
	attrs := map[string]any{"POSITION": add(pos, 5126, "VEC3", len(pos)/3), "NORMAL": add(nrm, 5126, "VEC3", len(pos)/3)}
	for i, s := range sets {
		attrs[fmt.Sprintf("TEXCOORD_%d", i)] = add(s, 5126, "VEC2", len(pos)/3)
	}
	prim := func(mat int) []any {
		return []any{map[string]any{"attributes": attrs, "indices": len(accs) - 1, "material": mat}}
	}
	add(idx, 5123, "SCALAR", len(idx))
	material := func(name string, info, rest map[string]any) map[string]any {
		return map[string]any{"name": name, "pbrMetallicRoughness": map[string]any{"baseColorTexture": ref(0, info), "metallicRoughnessTexture": ref(1, rest), "metallicFactor": 0}, "normalTexture": ref(2, rest)}
	}
	cols := [6][3]float64{{220, 40, 40}, {40, 200, 60}, {50, 80, 230}, {230, 210, 40}, {200, 60, 210}, {60, 210, 220}}
	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"}, "scene": 0, "scenes": []any{map[string]any{"nodes": []int{0}}}, "nodes": []any{map[string]any{"mesh": 0, "name": "Cube"}},
		"meshes": []any{map[string]any{"name": "Cube", "primitives": prim(0)}}, "materials": []any{material("Skin", info, rest)},
		"textures": []any{map[string]any{"source": 0}, map[string]any{"source": 1}, map[string]any{"source": 2}},
		"images": []any{
			uvsetImage(t, func(cell int, k float64) color.NRGBA {
				k = 0.5 + 0.5*k
				return color.NRGBA{uint8(cols[cell][0] * k), uint8(cols[cell][1] * k), uint8(cols[cell][2] * k), 255}
			}),
			uvsetImage(t, func(cell int, _ float64) color.NRGBA { return color.NRGBA{255, uint8(90 + cell*30), 0, 255} }),
			uvsetImage(t, func(cell int, _ float64) color.NRGBA {
				// The renderer keeps the directions of the coordinates before a transform, so the same bumps are written turned back.
				s, c := math.Sincos(turn)
				x, y := 0.1*float64(cell), 0.3
				return color.NRGBA{uint8(math.Round(127.5 + 127.5*(c*x+s*y))), uint8(math.Round(127.5 + 127.5*(c*y-s*x))), 230, 255}
			}),
		},
		"extensionsUsed": []string{"KHR_texture_transform"},
	}
	if two {
		doc["nodes"] = append(doc["nodes"].([]any), map[string]any{"mesh": 1, "name": "Other", "translation": []float64{3, 0, 0}})
		doc["scenes"] = []any{map[string]any{"nodes": []int{0, 1}}}
		doc["meshes"] = append(doc["meshes"].([]any), map[string]any{"name": "Other", "primitives": prim(1)})
		doc["materials"] = append(doc["materials"].([]any), material("Skin2", nil, nil))
	}
	doc["buffers"] = []any{map[string]any{"byteLength": len(buf), "uri": "data:application/octet-stream;base64," + base64.StdEncoding.EncodeToString(buf)}}
	doc["bufferViews"], doc["accessors"] = views, accs
	data, err := json.Marshal(doc)
	if err == nil {
		err = os.WriteFile(path, data, 0o644)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// uvsetSample is a triangle's middle, face normal, base colour, and the direction its normal map bends the surface to, zero without one.
type uvsetSample struct{ p, n, c, bump math3d.Vec3 }

func uvsetTexel(tex *scenemodel.Texture, uv math3d.Vec2) color.NRGBA {
	b := tex.Image.Bounds()
	at := func(v float32, n int) int { return min(int((v-float32(math.Floor(float64(v))))*float32(n)), n-1) }
	return color.NRGBAModel.Convert(tex.Image.At(b.Min.X+at(uv.X, b.Dx()), b.Min.Y+at(uv.Y, b.Dy()))).(color.NRGBA)
}

// drawnUVSets samples the model at path in the middle of its triangles as the renderer draws it, converting the formats kiln does not load.
func drawnUVSets(t *testing.T, path string) []uvsetSample {
	t.Helper()
	if ext := filepath.Ext(path); ext != ".glb" && ext != ".gltf" && ext != ".obj" {
		runUVSets(t, "convert", path, "-o", path+".glb")
		path += ".glb"
	}
	dir, base := filepath.Split(path)
	sc, ds, err := sceneclothedit1.LoadBytes(filepath.Join(dir, "drawn.scene.yaml"), scenecore8.WrapModelYAML("p", "p", base), scenecore2.LoadOptions{})
	if err != nil {
		t.Fatalf("%s: %v %v", base, err, ds)
	}
	sc.World.UpdateTransforms()
	var out []uvsetSample
	for _, d := range sc.Built.Drawables {
		w := d.Node.WorldMatrix()
		for i := range d.Parts {
			p := &d.Parts[i]
			m, mat := &p.Mesh, &p.Material
			uvs := map[sceneuvsets.Map][]math3d.Vec2{sceneuvsets.BaseColor: sceneuvsets.Of(m, mat, sceneuvsets.BaseColor), sceneuvsets.Normal: sceneuvsets.Of(m, mat, sceneuvsets.Normal)}
			for k := 0; k+2 < len(m.Indices); k += 3 {
				tri := m.Indices[k : k+3]
				mid := func(s sceneuvsets.Map) (uv math3d.Vec2) {
					for _, v := range tri {
						uv = uv.Add(uvs[s][v].Scale(1.0 / 3))
					}
					return uv
				}
				var s uvsetSample
				var q [3]math3d.Vec3
				for c, v := range tri {
					q[c] = w.TransformPoint(m.Positions[v])
					s.p = s.p.Add(q[c].Scale(1.0 / 3))
				}
				s.n = q[1].Sub(q[0]).Cross(q[2].Sub(q[0])).Norm()
				if mat.BaseColorTexture != nil {
					c := uvsetTexel(mat.BaseColorTexture, mid(sceneuvsets.BaseColor))
					s.c = math3d.Vec3{X: float32(c.R), Y: float32(c.G), Z: float32(c.B)}
				} else {
					s.c = math3d.Vec3{X: mat.BaseColor.X, Y: mat.BaseColor.Y, Z: mat.BaseColor.Z}.Scale(255)
				}
				if len(p.VertexColors) == len(m.Positions) {
					var vc math3d.Vec3
					for _, v := range tri {
						vc = vc.Add(math3d.Vec3{X: p.VertexColors[v].X, Y: p.VertexColors[v].Y, Z: p.VertexColors[v].Z}.Scale(1.0 / 3))
					}
					s.c = math3d.Vec3{X: s.c.X * vc.X, Y: s.c.Y * vc.Y, Z: s.c.Z * vc.Z}
				}
				if mat.NormalTexture != nil && len(m.Tangents) == len(m.Positions) {
					c := uvsetTexel(mat.NormalTexture, mid(sceneuvsets.Normal))
					x, y := float32(c.R)/127.5-1, float32(c.G)/127.5-1
					tr := sceneuvsets.Resolve(mat, sceneuvsets.Normal).Transform
					if tr.Scale[0] < 0 {
						x = -x
					}
					if tr.Scale[1] < 0 {
						y = -y
					}
					tan := m.Tangents[tri[0]]
					dir := w.Mat3().MulVec3(math3d.Vec3{X: tan.X, Y: tan.Y, Z: tan.Z}).Norm()
					s.bump = dir.Scale(x).Add(s.n.Cross(dir).Scale(tan.W * y)).Add(s.n.Scale(float32(c.B)/127.5 - 1)).Norm()
				}
				out = append(out, s)
			}
		}
	}
	return out
}

// uvsetErrors returns how far got is from want, triangle by the nearest one that faces its way: the mean difference in colour of 255, and the greatest between the bumps in degrees.
func uvsetErrors(want, got []uvsetSample) (colour, bump float64) {
	for _, g := range got {
		var near *uvsetSample
		for i := range want {
			w := &want[i]
			if w.n.Dot(g.n) > 0.5 && (near == nil || w.p.Sub(g.p).Len() < near.p.Sub(g.p).Len()) {
				near = w
			}
		}
		if near == nil {
			return math.Inf(1), math.Inf(1)
		}
		d := near.c.Sub(g.c)
		colour += (math.Abs(float64(d.X)) + math.Abs(float64(d.Y)) + math.Abs(float64(d.Z))) / 3 / float64(len(got))
		if g.bump != (math3d.Vec3{}) {
			bump = max(bump, math.Acos(min(float64(near.bump.Dot(g.bump)), 1))*180/math.Pi)
		}
	}
	return colour, bump
}

func runUVSets(t *testing.T, args ...string) string {
	t.Helper()
	var so, se bytes.Buffer
	if code := cliassetgraph.Run(args, nil, &so, &se); code != 0 {
		t.Fatalf("kiln %s: exit %d: %s", strings.Join(args, " "), code, se.String())
	}
	return so.String() + se.String()
}

// A tool that knows only a mesh's first UV set must write the same model whether the textures are read there, at the second set, or through a transform.
func TestToolsReadMaterialUVSets(t *testing.T) {
	view := filepath.Join(t.TempDir(), "view.png")
	m := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for i := 4; i < 28; i++ {
		for j := 4; j < 28; j++ {
			m.SetNRGBA(i, j, color.NRGBA{200, 60, 210, 255})
		}
	}
	var w bytes.Buffer
	if err := png.Encode(&w, m); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(view, w.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		args  string  // IN is the model, LEVEL a scene of it, PLAIN the plain one, OUT the output directory
		out   string  // the model or image to compare
		tol   float64 // the greatest colour error, 1 without, or the share of an image's pixels that may differ, 0.01 without
		bump  bool    // whether the output keeps the normal map
		plain bool    // whether the truth is what the plain model gives rather than the input, for a tool that repaints
		two   bool
		mixed bool // whether maps read in different places all fit
	}{
		{args: "export LEVEL -o OUT/o.obj", out: "o.obj"},
		{args: "export LEVEL -o OUT/o.fbx", out: "o.fbx", bump: true},
		{args: "export LEVEL -o OUT/o.usda", out: "o.usda", bump: true},
		{args: "export LEVEL -o OUT/o.dae", out: "o.dae", bump: true},
		{args: "export LEVEL -decompose -o OUT/o.map", out: "o.map", plain: true},
		{args: "export LEVEL -o OUT/o.geo.json", out: "o.png", plain: true},
		{args: "project IN -view front=VIEW -size 128 -fill texture -o OUT/o.glb", out: "o.glb", plain: true, bump: true, tol: 2},
		{args: "project IN -view front=VIEW -size 128 -uv keep -o OUT/o.glb", out: "o.glb", plain: true, bump: true, tol: 2},
		{args: "decalstamp IN -texture VIEW -size 0.6 -depth 0.4 -tex-size 96 -pos 0,0,0.5 -dir 0,0,-1 -out-normal OUT/n.png -out-glb OUT/o.glb -o OUT/o.png", out: "o.glb", plain: true, bump: true, tol: 2},
		{args: "tintmask IN -size 64 -r Skin -o OUT", out: "in_tintbase.png", plain: true},
		{args: "transfer -from IN -attrs uv -o OUT/o.glb PLAIN", out: "o.glb", plain: true, bump: true},
		{args: "transfer -from PLAIN -attrs uv -o OUT/o.glb IN", out: "o.glb", plain: true, bump: true},
		{args: "lightmapuv IN -o OUT/o.glb", out: "o.glb", bump: true},
		{args: "uv IN -generate-uv2 -o OUT/o.glb", out: "o.glb", bump: true},
		{args: "uv IN -drop-uv2 -o OUT/o.glb", out: "o.glb", bump: true},
		{args: "glbopt IN -strip-uv1 -o OUT/o.glb", out: "o.glb", bump: true},
		{args: "matops merge IN -o OUT/o.glb", out: "o.glb", bump: true, two: true},
		{args: "merge IN -o OUT/o.glb", out: "o.glb", bump: true, two: true},
		{args: "atlas IN -size 256 -o OUT/o.glb", out: "o.glb", plain: true, bump: true},
		{args: "atlas IN -size 256 -mode rebake -o OUT/o.glb", out: "o.glb", bump: true, tol: 3, mixed: true},
		{args: "atlas IN -size 256 -o OUT/o.glb -json", out: "o.glb", bump: true, two: true, tol: 4},
		{args: "hlod LEVEL -cell 64 -tex-size 256 -o OUT", out: "hlod1_0_0.glb", plain: true, bump: true},
		{args: "bakemaps IN -size 128 -ao-samples 1 -target-tris 100 -maps basecolor,normal,orm -maps-dir OUT -o OUT/o.glb", out: "o.glb", plain: true, bump: true, tol: 2},
		{args: "texel IN -mode set -target 64 -o OUT/o.glb", out: "o.glb", plain: true, bump: true},
		{args: "vcolor IN -bake basecolor -o OUT/o.glb", out: "o.glb", plain: true, bump: true},
		{args: "vbake IN -o OUT/o.glb", out: "o.glb", plain: true, bump: true},
		{args: "voxelize IN -resolution 8 -o OUT/o.glb", out: "o.glb", plain: true, tol: 3},
		{args: "spritestack IN -layers 8 -size 32 -o OUT/o.png", out: "o.png", plain: true, tol: 0.05},
		{args: "render IN -fast -size 64x48 -o OUT/o.png", out: "o.png", plain: true, tol: 0.05},
		{args: "render IN -device cpu -size 64x64 -passes albedo,roughness -o OUT/o.png", out: "o.albedo.png", plain: true, tol: 0.05},
		{args: "render IN -device cpu -size 64x64 -passes roughness -o OUT/o.png", out: "o.roughness.png", plain: true, tol: 0.05},
	} {
		t.Run(strings.ReplaceAll(c.args, "/", ":"), func(t *testing.T) {
			t.Parallel()
			run := func(k uvsetKind, mode int) (in, out string) {
				dir := t.TempDir()
				in, out = filepath.Join(dir, "in.gltf"), filepath.Join(dir, "out")
				plain, level := filepath.Join(dir, "plain.gltf"), filepath.Join(dir, "level.scene.yaml")
				writeUVSetCube(t, in, k, mode, c.two)
				writeUVSetCube(t, plain, k, uvsetPlain, c.two)
				if err := os.WriteFile(level, scenecore8.WrapModelYAML("level", "cube", "in.gltf"), 0o644); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(out, 0o755); err != nil {
					t.Fatal(err)
				}
				args := strings.Fields(c.args)
				for i := range args {
					args[i] = strings.NewReplacer("LEVEL", level, "VIEW", view, "PLAIN", plain, "IN", in, "OUT", out).Replace(args[i])
				}
				runUVSets(t, args...)
				return in, filepath.Join(out, c.out)
			}
			for i := range len(uvsetKinds) * 2 {
				k, mode := uvsetKinds[i/2], uvsetSpelled
				if i%2 == 1 {
					if !c.mixed {
						continue
					}
					k.name, mode = k.name+" base colour", uvsetMixed
				}
				in, out := run(k, mode)
				if c.plain {
					_, in = run(k, uvsetPlain)
				}
				if filepath.Ext(c.out) == ".png" {
					if n := differingPixels(t, in, out); n > max(c.tol, 0.01) { // a turn may round to the texel beside
						t.Errorf("%s: %.0f%% of the pixels differ from the plain model's", k.name, 100*n)
					}
					continue
				}
				want, got := drawnUVSets(t, in), drawnUVSets(t, out)
				if len(got) == 0 {
					t.Fatalf("%s: no triangles", k.name)
				}
				colour, bump := uvsetErrors(want, got)
				if tol := max(c.tol, 1); colour > tol {
					t.Errorf("%s: the colour is off by %.1f", k.name, colour)
				}
				if has := got[0].bump != (math3d.Vec3{}); has != c.bump || bump > 4 {
					t.Errorf("%s: normal map %v, off by up to %.0f degrees", k.name, has, bump)
				}
			}
		})
	}
}

// differingPixels returns the share of pixels that differ between two images.
func differingPixels(t *testing.T, a, b string) (n float64) {
	t.Helper()
	load := func(path string) image.Image {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		m, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	x, y := load(a), load(b)
	if x.Bounds() != y.Bounds() {
		t.Fatalf("sizes %v and %v", x.Bounds(), y.Bounds())
	}
	for j := x.Bounds().Min.Y; j < x.Bounds().Max.Y; j++ {
		for i := x.Bounds().Min.X; i < x.Bounds().Max.X; i++ {
			c, d := color.NRGBAModel.Convert(x.At(i, j)).(color.NRGBA), color.NRGBAModel.Convert(y.At(i, j)).(color.NRGBA)
			if max(math.Abs(float64(c.R)-float64(d.R)), math.Abs(float64(c.G)-float64(d.G)), math.Abs(float64(c.B)-float64(d.B)), math.Abs(float64(c.A)-float64(d.A))) > 8 {
				n++
			}
		}
	}
	return n / float64(x.Bounds().Dx()*x.Bounds().Dy())
}

// An exporter with one UV set carries the base colour's and says which maps it leaves out; a tool that needs the second set says why it cannot have it.
func TestMaterialUVSetsThatDoNotFit(t *testing.T) {
	dir := t.TempDir()
	in, level := filepath.Join(dir, "in.gltf"), filepath.Join(dir, "level.scene.yaml")
	writeUVSetCube(t, in, uvsetKinds[0], uvsetMixed, false)
	if err := os.WriteFile(level, scenecore8.WrapModelYAML("level", "cube", "in.gltf"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, ext := range []string{"fbx", "dae", "usda"} {
		out := filepath.Join(dir, "o."+ext)
		said := runUVSets(t, "export", level, "-o", out)
		if !strings.Contains(said, `normal map of material "Skin"`) {
			t.Errorf("%s: does not name the normal map: %s", ext, said)
		}
		got := drawnUVSets(t, out)
		if colour, _ := uvsetErrors(drawnUVSets(t, in), got); colour > 1 || got[0].bump != (math3d.Vec3{}) {
			t.Errorf("%s: the colour is off by %.1f, normal map %v", ext, colour, got[0].bump != (math3d.Vec3{}))
		}
	}
	out := filepath.Join(dir, "atlas.glb")
	if log := runUVSets(t, "atlas", in, "-size", "256", "-o", out); !strings.Contains(log, "normal map of material") {
		t.Errorf("atlas does not say that the normal map is left out: %s", log)
	}
	if colour, _ := uvsetErrors(drawnUVSets(t, in), drawnUVSets(t, out)); colour > 3 {
		t.Errorf("atlas: the colour is off by %.1f", colour)
	}
	runUVSets(t, "voxelize", in, "-resolution", "4", "-keep-materials", "-o", filepath.Join(dir, "blocks.glb"))
	for _, args := range []string{"lightmapuv", "uv -generate-uv2", "glbopt -strip-uv1"} {
		var so, se bytes.Buffer
		f := append(strings.Fields(args), in, "-o", filepath.Join(dir, "o.glb"))
		if code := cliassetgraph.Run(f, nil, &so, &se); code == 0 || !strings.Contains(se.String(), "second UV set") {
			t.Errorf("%s: exit %d: %s", args, code, se.String())
		}
	}

	data, err := os.ReadFile(in)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}

	// A sheen map on the first set beside a base colour on the second, as every other map is read there.
	skin := doc["materials"].([]any)[0].(map[string]any)
	normal := skin["normalTexture"]
	delete(skin, "normalTexture")
	skin["extensions"] = map[string]any{"KHR_materials_sheen": map[string]any{"sheenColorFactor": []float64{1, 1, 1}, "sheenColorTexture": map[string]any{"index": 0}}}
	sheen := filepath.Join(dir, "sheen.gltf")
	sheenLevel := filepath.Join(dir, "sheen.scene.yaml")
	if data, err = json.Marshal(doc); err == nil {
		err = os.WriteFile(sheen, data, 0o644)
	}
	if err == nil {
		err = os.WriteFile(sheenLevel, scenecore8.WrapModelYAML("sheen", "cube", "sheen.gltf"), 0o644)
	}
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"export", sheenLevel, "-o", filepath.Join(dir, "sheen.usda")},
		{"atlas", sheen, "-size", "256", "-o", filepath.Join(dir, "sheen-atlas.glb")},
	} {
		if said := runUVSets(t, args...); !strings.Contains(said, `sheen colour map of material "Skin"`) {
			t.Errorf("%s does not say that the sheen map is left out: %s", args[0], said)
		}
	}
	delete(skin, "extensions")
	skin["normalTexture"] = normal

	// A turned and stretched base colour leaves the second set to one of the other two maps.
	pbr := skin["pbrMetallicRoughness"].(map[string]any)
	pbr["baseColorTexture"].(map[string]any)["extensions"] = map[string]any{"KHR_texture_transform": map[string]any{"scale": []float64{2, 1}, "rotation": 0.5}}
	pbr["metallicRoughnessTexture"].(map[string]any)["texCoord"] = 1
	if data, err = json.Marshal(doc); err == nil {
		err = os.WriteFile(in, data, 0o644)
	}
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range []string{
		"tintmask IN -size 64 -r Skin -o OUT",
		"decalstamp IN -texture OUT/in_tintbase.png -size 0.6 -tex-size 64 -pos 0,0,0.5 -dir 0,0,-1 -out-glb OUT/o.glb -o OUT/o.png",
		"transfer -from IN -attrs uv -o OUT/o.glb IN",
		"project IN -view front=OUT/in_tintbase.png -size 64 -fill texture -o OUT/o.glb",
	} {
		f := strings.Fields(strings.NewReplacer("IN", in, "OUT", dir).Replace(args))
		if said := runUVSets(t, f...); !strings.Contains(said, `map of material "Skin", which is read at other texture coordinates`) {
			t.Errorf("%s: does not name the map it leaves out: %s", args, said)
		}
	}
}

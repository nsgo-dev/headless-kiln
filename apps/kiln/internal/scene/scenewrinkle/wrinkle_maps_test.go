package scenewrinkle

import (
	"bytes"
	"encoding/json"
	"math"
	"reflect"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// wrinkleGridFace is a flat 2 x 2 m face in the XY plane, a vertex every 10 cm, its UVs u = (x+1)/2 and v = 1-y/2. browInnerUp lifts the brow rows 1.2-1.6 m by 8 cm so the forehead band 1.6-1.8 m shrinks to 60% of its height, eyeSquint_L squeezes x 0.6-1.0 m of the rows 0.9-1.2 m to 60% of their width, and jawOpen only stretches the chin rows.
func wrinkleGridFace(t *testing.T) *scenemodel.Built {
	t.Helper()
	const n = 21
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("face")
	if err := root.AddChild(node); err != nil {
		t.Fatal(err)
	}
	var mesh render3d.Mesh
	brow := make([]math3d.Vec3, n*n)
	squint := make([]math3d.Vec3, n*n)
	jaw := make([]math3d.Vec3, n*n)
	for j := range n {
		for i := range n {
			x, y := -1+0.1*float64(i), 0.1*float64(j)
			mesh.Positions = append(mesh.Positions, math3d.Vec3{X: float32(x), Y: float32(y)})
			mesh.Normals = append(mesh.Normals, math3d.Vec3{Z: 1})
			mesh.UVs = append(mesh.UVs, math3d.Vec2{X: float32((x + 1) / 2), Y: float32(1 - y/2)})
			v := j*n + i
			switch {
			case j >= 12 && j <= 16:
				brow[v].Y = 0.08
			case j == 17:
				brow[v].Y = 0.04
			}
			if j >= 9 && j <= 12 && i >= 16 {
				squint[v].X = float32(-(x - 0.6) * 0.4)
			}
			if j <= 3 {
				jaw[v].Y = float32(-(0.4 - y) * 0.5)
			}
		}
	}
	for j := range n - 1 {
		for i := range n - 1 {
			a := uint32(j*n + i)
			mesh.Indices = append(mesh.Indices, a, a+1, a+n+1, a, a+n+1, a+n)
		}
	}
	d := &scenemodel.Drawable{Node: node, Object: "face", Parts: []scenemodel.Part{{Mesh: mesh, MeshID: 1, MaterialID: 1}}}
	if err := d.SetMorphTargets(0, []scenemodel.MorphTarget{
		{Name: "browInnerUp", Positions: brow},
		{Name: "eyeSquint_L", Positions: squint},
		{Name: "jawOpen", Positions: jaw},
	}); err != nil {
		t.Fatal(err)
	}
	return &scenemodel.Built{Drawables: []*scenemodel.Drawable{d}}
}

func wrinkleTestBake(t *testing.T, b *scenemodel.Built, opts WrinkleOptions) *WrinkleMaps {
	t.Helper()
	wm, err := BakeWrinkleMaps(b, opts)
	if err != nil {
		t.Fatal(err)
	}
	return wm
}

func TestWrinkleMorphStrain(t *testing.T) {
	b := wrinkleGridFace(t)
	d := b.Drawables[0]
	mesh := d.Parts[0].Mesh
	brow := d.MorphTargets(0)[0]
	rest := make([][3]float64, len(mesh.Positions))
	def := make([][3]float64, len(mesh.Positions))
	uv := make([][2]float64, len(mesh.Positions))
	for i, p := range mesh.Positions {
		rest[i] = scenecore3.V64(p)
		def[i] = scenecore3.V64(p.Add(brow.Positions[i]))
		uv[i] = [2]float64{float64(mesh.UVs[i].X), float64(mesh.UVs[i].Y)}
	}
	var tris [][3]int
	for i := 0; i < len(mesh.Indices); i += 3 {
		tris = append(tris, [3]int{int(mesh.Indices[i]), int(mesh.Indices[i+1]), int(mesh.Indices[i+2])})
	}
	s := MorphStrain(rest, def, uv, tris)
	at := func(i, j int) WrinkleStrain { return s[j*21+i] }

	band := at(10, 17)
	if math.Abs(band.AreaStrain+0.4) > 1e-3 || math.Abs(band.Compression-0.4) > 1e-3 || band.Stretch > 1e-3 {
		t.Errorf("forehead band strain = %+v, want area -0.4, compression 0.4, no stretch", band)
	}
	if math.Abs(band.Dir[0]) > 1e-3 || math.Abs(math.Abs(band.Dir[1])-1) > 1e-3 {
		t.Errorf("forehead band compresses along UV %v, want along v", band.Dir)
	}
	lifted := at(10, 14)
	if math.Abs(lifted.AreaStrain) > 1e-4 || lifted.Compression > 1e-4 || lifted.Stretch > 1e-4 {
		t.Errorf("translated brow strain = %+v, want none", lifted)
	}
	stretched := at(10, 11)
	if stretched.Compression > 1e-4 || stretched.Stretch < 0.3 || stretched.AreaStrain < 0.3 {
		t.Errorf("stretched brow edge strain = %+v, want stretch only", stretched)
	}
	if still := at(10, 5); math.Abs(still.AreaStrain) > 1e-9 || still.Compression > 1e-9 || still.Stretch > 1e-9 {
		t.Errorf("untouched cheek strain = %+v, want zero", still)
	}
}

func TestWrinkleMasksAndDriver(t *testing.T) {
	const size = 128
	wm := wrinkleTestBake(t, wrinkleGridFace(t), WrinkleOptions{Size: size, Normal: true})

	regions := map[string]map[string]float64{}
	for _, tg := range wm.Targets {
		regions[tg.Name] = tg.Regions
	}
	if want := map[string]float64{"forehead": 1}; !reflect.DeepEqual(regions["browInnerUp"], want) {
		t.Errorf("browInnerUp drives %v, want %v", regions["browInnerUp"], want)
	}
	if want := map[string]float64{"crowsFeet_l": 1}; !reflect.DeepEqual(regions["eyeSquint_L"], want) {
		t.Errorf("eyeSquint_L drives %v, want %v", regions["eyeSquint_L"], want)
	}
	if regions["jawOpen"] != nil {
		t.Errorf("jawOpen only stretches but drives %v", regions["jawOpen"])
	}

	// A margin of the widened raster plus the dilation passes, in UV.
	const margin = 6.0 / size
	uvOf := func(x, y int) (float64, float64) {
		return (float64(x) + 0.5) / size, (float64(y) + 0.5) / size
	}
	var foreheadMax, squintMax uint8
	for y := range size {
		for x := range size {
			u, v := uvOf(x, y)
			m0 := wm.Masks[0].NRGBAAt(x, y)
			m1 := wm.Masks[1].NRGBAAt(x, y)
			if m0.R > 0 {
				// The band is v 0.1-0.2; its edge vertices carry half its strain into the next row of cells.
				if v < 0.05-margin || v > 0.25+margin {
					t.Fatalf("forehead mask %d at uv (%.3f, %.3f), outside the band", m0.R, u, v)
				}
				foreheadMax = max(foreheadMax, m0.R)
			}
			if m0.B > 0 {
				if u < 0.75-margin || v < 0.3-margin || v > 0.65+margin {
					t.Fatalf("crow's feet mask %d at uv (%.3f, %.3f), outside the squint", m0.B, u, v)
				}
				squintMax = max(squintMax, m0.B)
			}
			if m0.G != 0 || m0.A != 0 || m1.R|m1.G|m1.B|m1.A != 0 {
				t.Fatalf("unused regions masked at uv (%.3f, %.3f): %v %v", u, v, m0, m1)
			}
		}
	}
	if foreheadMax < 230 || squintMax < 230 {
		t.Errorf("mask peaks forehead %d, crow's feet %d, want near 255", foreheadMax, squintMax)
	}

	// Furrows run across the compression: the normal tilts only along it.
	check := func(name string, u0, u1, v0, v1 float64, alongV bool) {
		t.Helper()
		tilted := 0
		for y := range size {
			for x := range size {
				u, v := uvOf(x, y)
				if u < u0 || u > u1 || v < v0 || v > v1 {
					continue
				}
				c := wm.Normal.NRGBAAt(x, y)
				nx, ny := float64(c.R)/255*2-1, float64(c.G)/255*2-1
				l := math.Hypot(nx, ny)
				if l < 0.15 {
					continue
				}
				tilted++
				across := math.Abs(nx)
				if !alongV {
					across = math.Abs(ny)
				}
				if across > 0.1*l {
					t.Fatalf("%s normal tilts (%.3f, %.3f) at uv (%.3f, %.3f), off the compression axis", name, nx, ny, u, v)
				}
			}
		}
		if tilted == 0 {
			t.Errorf("%s normal map is flat", name)
		}
	}
	check("forehead", 0.05, 0.95, 0.13, 0.17, true)
	check("crow's feet", 0.85, 0.99, 0.45, 0.5, false)
	if c := wm.Normal.NRGBAAt(size/2, size*3/4); c != (wm.Normal.NRGBAAt(size/2, size*3/4-1)) || c.B != 255 || c.R != 128 || c.G != 128 {
		t.Errorf("relaxed skin normal = %v, want flat", c)
	}
}

func TestWrinkleTargetsFilterAndClips(t *testing.T) {
	b := wrinkleGridFace(t)
	wm := wrinkleTestBake(t, b, WrinkleOptions{Size: 32, Targets: []string{"brow*"}})
	if len(wm.Targets) != 1 || wm.Targets[0].Name != "browInnerUp" {
		t.Fatalf("filtered targets = %+v, want browInnerUp only", wm.Targets)
	}
	if wm.Normal != nil {
		t.Error("normal map made without Normal")
	}
	clips := wm.BakeWrinkleClips([]scenemodel.GLBAnimation{{
		Name:  "raise",
		Times: []float32{0, 0.5, 1},
		Channels: []scenemodel.GLBChannel{{
			Node:    b.Drawables[0].Node,
			Path:    scenemodel.GLBPathWeights,
			Weights: [][]float32{{0, 1, 1}, {0.5, 1, 0}, {2, 0, 0}},
		}},
	}})
	want := []WrinkleClip{{Name: "raise", Times: []float64{0, 0.5, 1}, Regions: map[string][]float64{"forehead": {0, 0.5, 1}}}}
	if !reflect.DeepEqual(clips, want) {
		t.Errorf("clip weights = %+v, want %+v", clips, want)
	}
}

func TestWrinkleDeterministic(t *testing.T) {
	encode := func() ([]byte, [][]byte) {
		b := wrinkleGridFace(t)
		wm := wrinkleTestBake(t, b, WrinkleOptions{Size: 48, Normal: true})
		js, err := json.Marshal(wm.Driver([]string{"a.png", "b.png"}, "n.png", nil))
		if err != nil {
			t.Fatal(err)
		}
		return js, [][]byte{wm.Masks[0].Pix, wm.Masks[1].Pix, wm.Normal.Pix}
	}
	j1, p1 := encode()
	j2, p2 := encode()
	if !bytes.Equal(j1, j2) {
		t.Error("driver JSON differs between runs")
	}
	for i := range p1 {
		if !bytes.Equal(p1[i], p2[i]) {
			t.Errorf("texture %d differs between runs", i)
		}
	}
}

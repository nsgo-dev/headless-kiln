package bedrock

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/draw"
	"math"
	"slices"
	"strings"
	"testing"
)

// shelfPack lays sprites out left to right in rows, as a stand-in for Kiln's atlas packer.
func shelfPack(sprites []*image.NRGBA) (*image.NRGBA, []image.Point, error) {
	const width = 256
	var pos []image.Point
	x, y, rowH, w := 0, 0, 0, 0
	for _, s := range sprites {
		sz := s.Rect.Size()
		if x+sz.X > width {
			x, y, rowH = 0, y+rowH, 0
		}
		pos = append(pos, image.Point{X: x, Y: y})
		x += sz.X
		w, rowH = max(w, x), max(rowH, sz.Y)
	}
	atlas := image.NewNRGBA(image.Rect(0, 0, w, y+rowH))
	for i, s := range sprites {
		draw.Draw(atlas, s.Rect.Add(pos[i]), s, image.Point{}, draw.Src)
	}
	return atlas, pos, nil
}

var white = [4]float64{1, 1, 1, 1}

// boxTris is the closed surface of the box lo-hi, outward facing, in one colour.
func boxTris(lo, hi Vec3, col [4]float64) []Tri {
	c := func(i int) Vec3 {
		return Vec3{[2]float64{lo[0], hi[0]}[i&1], [2]float64{lo[1], hi[1]}[i>>1&1], [2]float64{lo[2], hi[2]}[i>>2&1]}
	}
	quads := [][4]int{{0, 2, 3, 1}, {4, 5, 7, 6}, {0, 4, 6, 2}, {1, 3, 7, 5}, {0, 1, 5, 4}, {2, 6, 7, 3}}
	var out []Tri
	for _, q := range quads {
		for _, t := range [][3]int{{q[0], q[1], q[2]}, {q[0], q[2], q[3]}} {
			out = append(out, Tri{P: [3]Vec3{c(t[0]), c(t[1]), c(t[2])}, Color: [3][4]float64{col, col, col}, Tex: -1})
		}
	}
	return out
}

func sphereTris(center Vec3, r float64, seg int) []Tri {
	pt := func(i, j int) Vec3 {
		th, ph := math.Pi*float64(i)/float64(seg), 2*math.Pi*float64(j)/float64(seg)
		return add(center, Vec3{r * math.Sin(th) * math.Cos(ph), r * math.Cos(th), r * math.Sin(th) * math.Sin(ph)})
	}
	var out []Tri
	for i := range seg {
		for j := range seg {
			a, b, c, d := pt(i, j), pt(i+1, j), pt(i+1, j+1), pt(i, j+1)
			out = append(out, Tri{P: [3]Vec3{a, b, c}, Color: [3][4]float64{white, white, white}, Tex: -1}, Tri{P: [3]Vec3{a, c, d}, Color: [3][4]float64{white, white, white}, Tex: -1})
		}
	}
	return out
}

func export(t *testing.T, m *Model, o Options) *Result {
	t.Helper()
	if o.Identifier == "" {
		o.Identifier = "geometry.test"
	}
	if o.CubeSize == 0 {
		o.CubeSize = 1
	}
	o.Pack = shelfPack
	r, err := Export(m, o)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

type geoFile struct {
	FormatVersion string `json:"format_version"`
	Geometry      []struct {
		Description struct {
			Identifier    string     `json:"identifier"`
			TextureWidth  int        `json:"texture_width"`
			TextureHeight int        `json:"texture_height"`
			BoundsWidth   float64    `json:"visible_bounds_width"`
			BoundsHeight  float64    `json:"visible_bounds_height"`
			BoundsOffset  [3]float64 `json:"visible_bounds_offset"`
		} `json:"description"`
		Bones []geoFileBone `json:"bones"`
	} `json:"minecraft:geometry"`
}

type geoFileBone struct {
	Name     string     `json:"name"`
	Parent   string     `json:"parent"`
	Pivot    [3]float64 `json:"pivot"`
	Rotation [3]float64 `json:"rotation"`
	Cubes    []struct {
		Origin  [3]float64      `json:"origin"`
		Size    [3]float64      `json:"size"`
		Inflate float64         `json:"inflate"`
		UV      json.RawMessage `json:"uv"`
	} `json:"cubes"`
	PolyMesh *struct {
		Positions [][3]float64 `json:"positions"`
		Polys     [][][3]int   `json:"polys"`
	} `json:"poly_mesh"`
}

func parseGeo(t *testing.T, data []byte) geoFile {
	t.Helper()
	var f geoFile
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&f); err != nil {
		t.Fatalf("geometry: %v\n%s", err, data)
	}
	if len(f.Geometry) != 1 {
		t.Fatalf("%d geometries, want 1", len(f.Geometry))
	}
	return f
}

// boneWorld evaluates the bones of a Bedrock file as Blockbench and the game place them: each bone rotates about its pivot, inside its parent, after taking the file back out of its mirrored X into Blockbench's frame. It returns the map of a file point of that bone to Kiln's world, in units, turning Blockbench's frame back by the same half turn.
func boneWorld(bones []geoFileBone) map[string]func(Vec3) Vec3 {
	type frame struct {
		rot   Quat
		pivot Vec3
		org   Vec3
	}
	frames := map[string]frame{}
	out := map[string]func(Vec3) Vec3{}
	for _, b := range bones {
		p := mirror(b.Pivot)
		q := quatZYX(scale(mirrorRot(b.Rotation), math.Pi/180))
		f := frame{rot: q, pivot: p, org: p}
		if b.Parent != "" {
			pf := frames[b.Parent]
			f.rot = qmul(pf.rot, q)
			f.org = add(pf.org, qrot(pf.rot, sub(p, pf.pivot)))
		}
		frames[b.Name] = f
		out[b.Name] = func(v Vec3) Vec3 { return turn(add(f.org, qrot(f.rot, sub(mirror(v), f.pivot)))) }
	}
	return out
}

func approx(t *testing.T, what string, got, want Vec3, tol float64) {
	t.Helper()
	for i := range 3 {
		if math.Abs(got[i]-want[i]) > tol {
			t.Fatalf("%s = %v, want %v", what, got, want)
		}
	}
}

func TestBoxIsOneCube(t *testing.T) {
	m := &Model{Bones: []Bone{{Name: "body", Parent: -1, Rot: Quat{0, 0, 0, 1}, Tris: boxTris(Vec3{0.25, 0, -0.5}, Vec3{0.75, 0.25, 0.25}, [4]float64{0.2, 0.4, 0.6, 1})}}}
	r := export(t, m, Options{})
	f := parseGeo(t, r.Geometry)
	if f.FormatVersion != GeometryFormat {
		t.Fatalf("format_version %q", f.FormatVersion)
	}
	bones := f.Geometry[0].Bones
	if len(bones) != 1 || len(bones[0].Cubes) != 1 {
		t.Fatalf("want one bone with one cube:\n%s", r.Geometry)
	}
	c := bones[0].Cubes[0]
	// Kiln's x 4..12 and z -8..4 are Bedrock's 4..12 and -4..8: the half turn and the mirror leave X and reverse Z.
	approx(t, "origin", c.Origin, Vec3{4, 0, -4}, 1e-9)
	approx(t, "size", c.Size, Vec3{8, 4, 12}, 1e-9)
	var uv map[string]struct {
		UV     [2]float64 `json:"uv"`
		UVSize [2]float64 `json:"uv_size"`
	}
	if err := json.Unmarshal(c.UV, &uv); err != nil {
		t.Fatal(err)
	}
	want := map[string][2]float64{"north": {8, 4}, "south": {8, 4}, "east": {12, 4}, "west": {12, 4}, "up": {8, 12}, "down": {8, 12}}
	for face, sz := range want {
		got, ok := uv[face]
		if !ok || got.UVSize != sz {
			t.Fatalf("face %s uv %+v, want size %v", face, got, sz)
		}
		// Every texel of the face carries the box's colour.
		px := r.Texture.NRGBAAt(int(got.UV[0])+int(sz[0])/2, int(got.UV[1])+int(sz[1])/2)
		if px.A != 255 || px.R != linearToSRGB8(0.2) || px.B != linearToSRGB8(0.6) {
			t.Fatalf("face %s texel %v", face, px)
		}
	}
	if !strings.Contains(string(r.Geometry), `"size": [8, 4, 12]`) {
		t.Fatalf("points are not written on one line:\n%s", r.Geometry)
	}
	if r.Report.BoxCubes != 1 || r.Report.VoxelCubes != 0 {
		t.Fatalf("report %+v", r.Report)
	}
}

func TestBoxUVLayout(t *testing.T) {
	m := &Model{Bones: []Bone{{Name: "head", Parent: -1, Rot: Quat{0, 0, 0, 1}, Tris: boxTris(Vec3{-0.25, 1.5, -0.25}, Vec3{0.25, 2, 0.25}, white)}}}
	r := export(t, m, Options{BoxUV: true})
	f := parseGeo(t, r.Geometry)
	c := f.Geometry[0].Bones[0].Cubes[0]
	var uv [2]float64
	if err := json.Unmarshal(c.UV, &uv); err != nil {
		t.Fatalf("box uv %s: %v", c.UV, err)
	}
	// An 8x8x8 head lays out over 32x16 texels, as a skin's head does.
	if r.Report.Texture != [2]int{32, 16} {
		t.Fatalf("texture %v", r.Report.Texture)
	}
	if px := r.Texture.NRGBAAt(0, 0); px.A != 0 {
		t.Fatalf("the corner outside the layout is painted: %v", px)
	}
	if px := r.Texture.NRGBAAt(12, 12); px.A != 255 {
		t.Fatalf("the north face is not painted: %v", px)
	}
}

func TestSkinnedHierarchyKeepsPivots(t *testing.T) {
	tilt := Quat{0, 0, math.Sin(math.Pi / 4), math.Cos(math.Pi / 4)}
	lean := qmul(tilt, Quat{math.Sin(math.Pi / 12), 0, 0, math.Cos(math.Pi / 12)})
	upperOrigin := Vec3{0.1, 0.5, 0}
	lowerOrigin := add(upperOrigin, qrot(tilt, Vec3{0, 0.5, 0}))
	world := map[string][]Vec3{}
	local := func(name string, origin Vec3, rot Quat, lo, hi Vec3) []Tri {
		tris := boxTris(lo, hi, white)
		for _, tr := range tris {
			for _, p := range tr.P {
				world[name] = append(world[name], add(origin, qrot(rot, p)))
			}
		}
		return tris
	}
	m := &Model{Bones: []Bone{
		{Name: "root", Parent: -1, Rot: Quat{0, 0, 0, 1}},
		{Name: "upper", Parent: 0, Origin: upperOrigin, Rot: tilt, Tris: local("upper", upperOrigin, tilt, Vec3{-0.05, 0, -0.05}, Vec3{0.05, 0.5, 0.05})},
		{Name: "lower", Parent: 1, Origin: lowerOrigin, Rot: lean, Tris: local("lower", lowerOrigin, lean, Vec3{-0.05, 0, -0.05}, Vec3{0.05, 0.4, 0.05})},
	}}
	r := export(t, m, Options{})
	f := parseGeo(t, r.Geometry)
	bones := f.Geometry[0].Bones
	if len(bones) != 3 || bones[1].Parent != "root" || bones[2].Parent != "upper" {
		t.Fatalf("hierarchy lost:\n%s", r.Geometry)
	}
	approx(t, "upper pivot", bones[1].Pivot, Vec3{1.6, 8, 0}, 1e-9)
	// The lower bone sits 8 units up its parent's unrotated frame.
	approx(t, "lower pivot", bones[2].Pivot, Vec3{1.6, 16, 0}, 1e-9)
	// The half turn reverses turns about X and Z, and Bedrock's mirrored X reverses X and Y again: a turn about X keeps its sign, one about Z reverses.
	approx(t, "upper rotation", bones[1].Rotation, Vec3{0, 0, -90}, 1e-3)
	approx(t, "lower rotation", bones[2].Rotation, Vec3{30, 0, 0}, 1e-3)
	place := boneWorld(bones)
	for _, b := range bones[1:] {
		c := b.Cubes[0]
		for i := range 8 {
			corner := c.Origin
			for a := range 3 {
				if i>>a&1 == 1 {
					corner[a] += c.Size[a]
				}
			}
			p := scale(place[b.Name](corner), 1.0/UnitsPerMetre)
			found := false
			for _, w := range world[b.Name] {
				if length(sub(w, p)) < 1e-6 {
					found = true
				}
			}
			if !found {
				t.Fatalf("%s corner %v lands at %v, not on the source box", b.Name, corner, p)
			}
		}
	}
}

// TestFacing holds the turn from glTF's front, +Z with the model's left at +X, to the entity's: the vanilla player's face is its head's north face, its cape hangs at +Z of the file and its left arm at +X, so the nose lands north, the left-hand marker at the file's +X (west in Blockbench), the +Z and +X faces' colours on the north and west UVs, and a turn of the head to the model's left still turns it to the entity's left.
func TestFacing(t *testing.T) {
	red, green := [4]float64{1, 0, 0, 1}, [4]float64{0, 1, 0, 1}
	body := boxTris(Vec3{-0.25, 0, -0.125}, Vec3{0.25, 0.5, 0.125}, white)
	for i := range body {
		tr := &body[i]
		switch {
		case tr.P[0][2] == 0.125 && tr.P[1][2] == 0.125 && tr.P[2][2] == 0.125:
			tr.Color = [3][4]float64{red, red, red}
		case tr.P[0][0] == 0.25 && tr.P[1][0] == 0.25 && tr.P[2][0] == 0.25:
			tr.Color = [3][4]float64{green, green, green}
		}
	}
	body = append(body, boxTris(Vec3{0.25, 0.125, -0.0625}, Vec3{0.3125, 0.25, 0.0625}, white)...)
	head := append(boxTris(Vec3{-0.125, 0, -0.125}, Vec3{0.125, 0.25, 0.125}, white), boxTris(Vec3{-0.03125, 0.0625, 0.125}, Vec3{0.03125, 0.125, 0.25}, white)...)
	id := Quat{0, 0, 0, 1}
	left := Quat{0, math.Sin(math.Pi / 8), 0, math.Cos(math.Pi / 8)}
	m := &Model{Bones: []Bone{
		{Name: "body", Parent: -1, Rot: id, Tris: body},
		{Name: "head", Parent: 0, Origin: Vec3{0, 0.5, 0}, Rot: id, Tris: head},
	}}
	pose := func(r Quat) []Pose {
		return []Pose{{Rot: id, Scale: Vec3{1, 1, 1}}, {Origin: Vec3{0, 0.5, 0}, Rot: r, Scale: Vec3{1, 1, 1}}}
	}
	m.Clips = []Clip{{Name: "look", Times: []float64{0, 1}, Poses: [][]Pose{pose(id), pose(left)}}}
	r := export(t, m, Options{})
	bones := parseGeo(t, r.Geometry).Geometry[0].Bones
	if len(bones) != 2 || len(bones[0].Cubes) != 2 || len(bones[1].Cubes) != 2 {
		t.Fatalf("want two bones of two cubes:\n%s", r.Geometry)
	}
	torso, marker := bones[0].Cubes[0], bones[0].Cubes[1]
	skull, nose := bones[1].Cubes[0], bones[1].Cubes[1]
	approx(t, "torso origin", torso.Origin, Vec3{-4, 0, -2}, 1e-9)
	approx(t, "marker origin", marker.Origin, Vec3{4, 2, -1}, 1e-9)
	approx(t, "nose origin", nose.Origin, Vec3{-0.5, 9, -4}, 1e-9)
	if nose.Origin[2]+nose.Size[2] > skull.Origin[2]+1e-9 {
		t.Fatalf("nose %v is not on the north side of the head %v", nose.Origin, skull.Origin)
	}
	var uv map[string]struct {
		UV     [2]float64 `json:"uv"`
		UVSize [2]float64 `json:"uv_size"`
	}
	if err := json.Unmarshal(torso.UV, &uv); err != nil {
		t.Fatal(err)
	}
	for face, want := range map[string][4]float64{"north": red, "west": green, "south": white, "east": white} {
		f := uv[face]
		px := r.Texture.NRGBAAt(int(f.UV[0]+f.UVSize[0]/2), int(f.UV[1]+f.UVSize[1]/2))
		if px.R != linearToSRGB8(want[0]) || px.G != linearToSRGB8(want[1]) || px.B != linearToSRGB8(want[2]) {
			t.Fatalf("%s face texel %v, want %v", face, px, want)
		}
	}
	var af struct {
		Animations map[string]struct {
			Bones map[string]struct {
				Rotation map[string][3]float64 `json:"rotation"`
			} `json:"bones"`
		} `json:"animations"`
	}
	if err := json.Unmarshal(r.Animation, &af); err != nil {
		t.Fatal(err)
	}
	key := af.Animations["animation.test.look"].Bones["head"].Rotation["1.0"]
	approx(t, "head key", key, Vec3{0, -45, 0}, 1e-3)
	// Read as Blockbench reads the files, the turned head's nose moves from north towards west, the entity's left.
	pivot := mirror(bones[1].Pivot)
	rot := quatZYX(scale(mirrorRot(add(bones[1].Rotation, key)), math.Pi/180))
	centre := mirror(add(nose.Origin, scale(nose.Size, 0.5)))
	p := add(pivot, qrot(rot, sub(centre, pivot)))
	if p[0] > -1 || p[2] > -1 {
		t.Fatalf("the turned nose is at %v in Blockbench's frame, not north-west", p)
	}
}

func TestVoxelSphereStaysWithinCubeSize(t *testing.T) {
	const r, cube = 0.3, 1.5
	center := Vec3{0, 0.5, 0}
	m := &Model{Bones: []Bone{{Name: "ball", Parent: -1, Rot: Quat{0, 0, 0, 1}, Tris: sphereTris(center, r, 24)}}}
	res := export(t, m, Options{CubeSize: cube})
	f := parseGeo(t, res.Geometry)
	cubes := f.Geometry[0].Bones[0].Cubes
	if len(cubes) < 2 || res.Report.VoxelCubes != len(cubes) {
		t.Fatalf("%d cubes, report %+v", len(cubes), res.Report)
	}
	cu, ru := scale(center, UnitsPerMetre), r*UnitsPerMetre
	var volume float64
	for _, c := range cubes {
		lo := mirror(Vec3{c.Origin[0] + c.Size[0], c.Origin[1], c.Origin[2]})
		for a := range 3 {
			if n := c.Size[a] / cube; math.Abs(n-math.Round(n)) > 1e-6 || math.Abs(lo[a]/cube-math.Round(lo[a]/cube)) > 1e-6 {
				t.Fatalf("cube %+v is off the %v lattice", c, cube)
			}
		}
		volume += c.Size[0] * c.Size[1] * c.Size[2]
		// Every voxel of the cube is within a cube's diagonal of the sphere's surface.
		for i := 0.5; i < c.Size[0]/cube; i++ {
			for j := 0.5; j < c.Size[1]/cube; j++ {
				for k := 0.5; k < c.Size[2]/cube; k++ {
					v := add(lo, Vec3{i * cube, j * cube, k * cube})
					if d := length(sub(v, cu)); d > ru+cube*math.Sqrt(3)/2 {
						t.Fatalf("voxel at %v is %v from the centre, past %v", v, d, ru+cube*math.Sqrt(3)/2)
					}
				}
			}
		}
	}
	// The solid fill keeps the volume near the sphere's, within a shell a cube thick.
	sphere := 4.0 / 3 * math.Pi * ru * ru * ru
	if hi := 4.0 / 3 * math.Pi * math.Pow(ru+cube, 3); volume < sphere*0.5 || volume > hi {
		t.Fatalf("voxel volume %v, sphere %v", volume, sphere)
	}
	// Every point of the surface is inside or within a cube of some cube.
	for _, tr := range m.Bones[0].Tris {
		p := scale(turn(tr.P[0]), UnitsPerMetre)
		ok := false
		for _, c := range cubes {
			lo := mirror(Vec3{c.Origin[0] + c.Size[0], c.Origin[1], c.Origin[2]})
			inside := true
			for a := range 3 {
				if p[a] < lo[a]-cube || p[a] > lo[a]+c.Size[a]+cube {
					inside = false
				}
			}
			ok = ok || inside
		}
		if !ok {
			t.Fatalf("surface point %v is not covered", p)
		}
	}
}

func TestShellBecomesInflatedCube(t *testing.T) {
	tris := append(boxTris(Vec3{-0.25, 0, -0.25}, Vec3{0.25, 0.5, 0.25}, white), boxTris(Vec3{-0.25 - 1.0/32, -1.0 / 32, -0.25 - 1.0/32}, Vec3{0.25 + 1.0/32, 0.5 + 1.0/32, 0.25 + 1.0/32}, white)...)
	// The shell does not share corners with the head, so they are two boxes.
	m := &Model{Bones: []Bone{{Name: "head", Parent: -1, Rot: Quat{0, 0, 0, 1}, Tris: tris}}}
	r := export(t, m, Options{})
	cubes := parseGeo(t, r.Geometry).Geometry[0].Bones[0].Cubes
	if len(cubes) != 2 || cubes[1].Inflate != 0.5 || cubes[1].Size != cubes[0].Size || cubes[1].Origin != cubes[0].Origin {
		t.Fatalf("want the shell as the head inflated by 0.5:\n%s", r.Geometry)
	}
}

func TestPolyMesh(t *testing.T) {
	p := [4]Vec3{{0, 0, 0}, {0.5, 0, 0}, {0, 0.5, 0}, {0, 0, 0.5}}
	var tris []Tri
	for _, f := range [][3]int{{0, 2, 1}, {0, 1, 3}, {0, 3, 2}, {1, 2, 3}} {
		tris = append(tris, Tri{P: [3]Vec3{p[f[0]], p[f[1]], p[f[2]]}, Color: [3][4]float64{white, white, white}, Tex: -1})
	}
	m := &Model{Bones: []Bone{{Name: "tet", Parent: -1, Rot: Quat{0, 0, 0, 1}, Tris: tris}}}
	r := export(t, m, Options{PolyMesh: true})
	f := parseGeo(t, r.Geometry)
	pm := f.Geometry[0].Bones[0].PolyMesh
	if f.FormatVersion != PolyGeometryFormat || pm == nil || len(pm.Positions) != 4 || len(pm.Polys) != 4 {
		t.Fatalf("want a 4-face poly mesh:\n%s", r.Geometry)
	}
	// Turned and mirrored, Kiln's +X stays +X and its +Z becomes -Z.
	if !slices.Contains(pm.Positions, [3]float64{8, 0, 0}) || !slices.Contains(pm.Positions, [3]float64{0, 8, 0}) || !slices.Contains(pm.Positions, [3]float64{0, 0, -8}) {
		t.Fatalf("positions %v not turned and mirrored", pm.Positions)
	}
	if strings.Contains(string(r.Geometry), "-0,") || strings.Contains(string(r.Geometry), "-0\n") {
		t.Fatalf("negative zero written:\n%s", r.Geometry)
	}
}

func TestAnimationRoundTrips(t *testing.T) {
	restLower := Quat{math.Sin(0.2), 0, 0, math.Cos(0.2)}
	m := &Model{Bones: []Bone{
		{Name: "root", Parent: -1, Origin: Vec3{0, 0.5, 0}, Rot: Quat{0, 0, 0, 1}, Tris: boxTris(Vec3{-0.1, 0, -0.1}, Vec3{0.1, 0.2, 0.1}, white)},
		{Name: "arm", Parent: 0, Origin: Vec3{0.2, 0.7, 0}, Rot: restLower, Tris: boxTris(Vec3{0, -0.3, -0.05}, Vec3{0.1, 0, 0.05}, white)},
	}}
	times := []float64{0, 0.25, 0.5, 1}
	var poses [][]Pose
	var locals []Quat
	var rootMoves []Vec3
	for i, tm := range times {
		rootRot := qnorm(Quat{0, math.Sin(tm), 0, math.Cos(tm)})
		rootPos := Vec3{0, 0.5 + 0.1*tm, 0.05 * float64(i)}
		local := qnorm(qmul(qmul(Quat{math.Sin(tm), 0, 0, math.Cos(tm)}, Quat{0, 0, math.Sin(0.3 * tm), math.Cos(0.3 * tm)}), qmul(Quat{0, math.Sin(-0.5 * tm), 0, math.Cos(-0.5 * tm)}, restLower)))
		armRot := qmul(rootRot, local)
		armPos := add(rootPos, qrot(rootRot, Vec3{0.2, 0.2, 0}))
		poses = append(poses, []Pose{{Origin: rootPos, Rot: rootRot, Scale: Vec3{1, 1, 1}}, {Origin: armPos, Rot: armRot, Scale: Vec3{1, 1 + tm, 1}}})
		locals = append(locals, local)
		rootMoves = append(rootMoves, sub(scale(rootPos, UnitsPerMetre), Vec3{0, 8, 0}))
	}
	m.Clips = []Clip{{Name: "Wave Hand", Times: times, Poses: poses}}
	r := export(t, m, Options{})
	f := parseGeo(t, r.Geometry)
	var af struct {
		FormatVersion string `json:"format_version"`
		Animations    map[string]struct {
			Loop   bool    `json:"loop"`
			Length float64 `json:"animation_length"`
			Bones  map[string]struct {
				Rotation map[string][3]float64 `json:"rotation"`
				Position map[string][3]float64 `json:"position"`
				Scale    map[string][3]float64 `json:"scale"`
			} `json:"bones"`
		} `json:"animations"`
	}
	if err := json.Unmarshal(r.Animation, &af); err != nil {
		t.Fatalf("animation: %v\n%s", err, r.Animation)
	}
	a, ok := af.Animations["animation.test.wave_hand"]
	if !ok || af.FormatVersion != AnimationFormat || a.Length != 1 || a.Loop {
		t.Fatalf("animation file:\n%s", r.Animation)
	}
	rest := f.Geometry[0].Bones[1].Rotation
	for i, tm := range times {
		key := timeKey(tm)
		k, ok := a.Bones["arm"].Rotation[key]
		if !ok {
			t.Fatalf("no arm rotation key at %q:\n%s", key, r.Animation)
		}
		got, want := quatZYX(scale(mirrorRot(add(rest, k)), math.Pi/180)), turnQ(locals[i])
		if d := math.Abs(got[0]*want[0] + got[1]*want[1] + got[2]*want[2] + got[3]*want[3]); d < 1-1e-7 {
			t.Fatalf("arm rotation at %v: key %v gives %v, want %v", tm, k, got, want)
		}
		if s := a.Bones["arm"].Scale[key]; math.Abs(s[1]-(1+tm)) > 1e-4 {
			t.Fatalf("arm scale at %v: %v", tm, s)
		}
		approx(t, "root position", mirror(a.Bones["root"].Position[key]), turn(rootMoves[i]), 1e-4)
		if _, moved := a.Bones["arm"].Position[key]; moved {
			t.Fatalf("the arm keys a position although it only rides on its parent:\n%s", r.Animation)
		}
	}
}

func TestEulerNearIsTheSameRotation(t *testing.T) {
	for _, q := range []Quat{{0, 0, 0, 1}, qnorm(Quat{0.3, -0.5, 0.2, 0.7}), qnorm(Quat{0, 0.7071, 0, 0.7071}), qnorm(Quat{0.9, 0.1, -0.3, 0.05})} {
		for _, prev := range []Vec3{{}, {3, -2, 6}, {-7, 1, 0.5}} {
			e := eulerNear(q, prev)
			back := quatZYX(e)
			if d := math.Abs(back[0]*q[0] + back[1]*q[1] + back[2]*q[2] + back[3]*q[3]); d < 1-1e-9 {
				t.Fatalf("eulerNear(%v, %v) = %v turns to %v", q, prev, e, back)
			}
		}
	}
}

func TestBBModelAndDeterminism(t *testing.T) {
	m := &Model{Bones: []Bone{
		{Name: "body", Parent: -1, Rot: Quat{0, 0, 0, 1}, Tris: boxTris(Vec3{-0.25, 0, -0.125}, Vec3{0.25, 0.75, 0.25}, white)},
		{Name: "head", Parent: 0, Origin: Vec3{0, 0.75, 0}, Rot: Quat{0, 0, 0, 1}, Tris: sphereTris(Vec3{0, 0.2, 0}, 0.2, 12)},
	}}
	m.Clips = []Clip{{Name: "nod", Times: []float64{0, 1}, Poses: [][]Pose{
		{{Rot: Quat{0, 0, 0, 1}, Scale: Vec3{1, 1, 1}}, {Origin: Vec3{0, 0.75, 0}, Rot: Quat{0, 0, 0, 1}, Scale: Vec3{1, 1, 1}}},
		{{Rot: Quat{0, 0, 0, 1}, Scale: Vec3{1, 1, 1}}, {Origin: Vec3{0, 0.75, 0}, Rot: Quat{0.2, 0, 0, 0.98}, Scale: Vec3{1, 1, 1}}},
	}}}
	a := export(t, m, Options{})
	b := export(t, m, Options{})
	pa, pb := a.BBModel("test", "test.png", []byte("png")), b.BBModel("test", "test.png", []byte("png"))
	if !bytes.Equal(a.Geometry, b.Geometry) || !bytes.Equal(a.Animation, b.Animation) || !bytes.Equal(pa, pb) || !bytes.Equal(a.Texture.Pix, b.Texture.Pix) {
		t.Fatal("two exports of one model differ")
	}
	var proj struct {
		Meta struct {
			Format string `json:"format_version"`
			Model  string `json:"model_format"`
		} `json:"meta"`
		Resolution struct{ Width, Height int } `json:"resolution"`
		Elements   []struct {
			Type string     `json:"type"`
			UUID string     `json:"uuid"`
			From [3]float64 `json:"from"`
			To   [3]float64 `json:"to"`
		} `json:"elements"`
		Outliner []struct {
			Name     string            `json:"name"`
			Children []json.RawMessage `json:"children"`
		} `json:"outliner"`
		Textures []struct {
			Source string `json:"source"`
		} `json:"textures"`
		Animations []struct {
			Name      string                     `json:"name"`
			Loop      string                     `json:"loop"`
			Animators map[string]json.RawMessage `json:"animators"`
		} `json:"animations"`
	}
	if err := json.Unmarshal(pa, &proj); err != nil {
		t.Fatalf("bbmodel: %v", err)
	}
	if proj.Meta.Model != "bedrock" || proj.Meta.Format != BBModelFormat || proj.Resolution.Width != a.Report.Texture[0] {
		t.Fatalf("bbmodel meta: %+v", proj)
	}
	if len(proj.Elements) != a.Report.Cubes || len(proj.Outliner) != 1 || proj.Outliner[0].Name != "body" {
		t.Fatalf("bbmodel has %d elements and %d roots", len(proj.Elements), len(proj.Outliner))
	}
	// The body cube is in Blockbench's frame: Kiln's turned to face north, not mirrored, so its z -2..4 is -4..2.
	if proj.Elements[0].From != [3]float64{-4, 0, -4} || proj.Elements[0].To != [3]float64{4, 12, 2} {
		t.Fatalf("body cube %v..%v", proj.Elements[0].From, proj.Elements[0].To)
	}
	if !strings.HasPrefix(proj.Textures[0].Source, "data:image/png;base64,") {
		t.Fatal("texture not embedded")
	}
	if len(proj.Animations) != 1 || proj.Animations[0].Name != "animation.test.nod" || len(proj.Animations[0].Animators) != 1 {
		t.Fatalf("bbmodel animations %+v", proj.Animations)
	}
}

// TestGeometryStructure holds every file to the shape Bedrock reads: the fields and their types, not only what the other tests look at.
func TestGeometryStructure(t *testing.T) {
	m := &Model{Bones: []Bone{
		{Name: "body", Parent: -1, Rot: Quat{0, 0, 0, 1}, Tris: boxTris(Vec3{-0.25, 0, -0.125}, Vec3{0.25, 0.75, 0.125}, white)},
		{Name: "head", Parent: 0, Origin: Vec3{0, 0.75, 0}, Rot: Quat{0, 0, 0, 1}, Tris: sphereTris(Vec3{0, 0.2, 0}, 0.2, 12)},
	}}
	for _, o := range []Options{{}, {BoxUV: true}, {PolyMesh: true}} {
		r := export(t, m, o)
		var doc map[string]any
		if err := json.Unmarshal(r.Geometry, &doc); err != nil {
			t.Fatal(err)
		}
		if _, ok := doc["format_version"].(string); !ok {
			t.Fatalf("format_version missing")
		}
		geos, _ := doc["minecraft:geometry"].([]any)
		if len(geos) != 1 {
			t.Fatalf("minecraft:geometry: %v", doc["minecraft:geometry"])
		}
		g := geos[0].(map[string]any)
		desc := g["description"].(map[string]any)
		for _, k := range []string{"texture_width", "texture_height", "visible_bounds_width", "visible_bounds_height"} {
			if v, ok := desc[k].(float64); !ok || v <= 0 {
				t.Fatalf("description.%s = %v", k, desc[k])
			}
		}
		if id, _ := desc["identifier"].(string); !strings.HasPrefix(id, "geometry.") {
			t.Fatalf("identifier %v", desc["identifier"])
		}
		vec := func(v any, n int) bool {
			a, ok := v.([]any)
			if !ok || len(a) != n {
				return false
			}
			for _, x := range a {
				if _, ok := x.(float64); !ok {
					return false
				}
			}
			return true
		}
		names := map[string]bool{}
		for _, bv := range g["bones"].([]any) {
			b := bv.(map[string]any)
			name, _ := b["name"].(string)
			if name == "" || names[name] || !vec(b["pivot"], 3) {
				t.Fatalf("bone %v", b)
			}
			if p, ok := b["parent"]; ok && !names[p.(string)] {
				t.Fatalf("bone %s names parent %v before it", name, p)
			}
			names[name] = true
			if r, ok := b["rotation"]; ok && !vec(r, 3) {
				t.Fatalf("bone %s rotation %v", name, r)
			}
			cubes, _ := b["cubes"].([]any)
			for _, cv := range cubes {
				c := cv.(map[string]any)
				if !vec(c["origin"], 3) || !vec(c["size"], 3) {
					t.Fatalf("cube %v", c)
				}
				switch uv := c["uv"].(type) {
				case []any:
					if !o.BoxUV || !vec(uv, 2) {
						t.Fatalf("cube uv %v", uv)
					}
				case map[string]any:
					if o.BoxUV {
						t.Fatalf("per-face uv with box UV")
					}
					for face, fv := range uv {
						fo := fv.(map[string]any)
						if !strings.Contains("north east south west up down", face) || !vec(fo["uv"], 2) || !vec(fo["uv_size"], 2) {
							t.Fatalf("face %s %v", face, fo)
						}
					}
				default:
					t.Fatalf("cube uv %v", c["uv"])
				}
			}
			if pm, ok := b["poly_mesh"].(map[string]any); ok {
				np := len(pm["positions"].([]any))
				for _, pv := range pm["polys"].([]any) {
					for _, corner := range pv.([]any) {
						idx := corner.([]any)
						if len(idx) != 3 || int(idx[0].(float64)) >= np {
							t.Fatalf("poly corner %v", idx)
						}
					}
				}
			}
		}
	}
}

// discTris is a flat disc at height y about the vertical axis, facing up or down.
func discTris(y, r float64, up bool) []Tri {
	const seg = 12
	pt := func(i int) Vec3 {
		a := 2 * math.Pi * float64(i%seg) / seg
		return Vec3{r * math.Cos(a), y, r * math.Sin(a)}
	}
	var out []Tri
	for i := range seg {
		p := [3]Vec3{{0, y, 0}, pt(i + 1), pt(i)}
		if !up {
			p[1], p[2] = p[2], p[1]
		}
		out = append(out, Tri{P: p, Color: [3][4]float64{white, white, white}, Tex: -1})
	}
	return out
}

// TestFlatSheetOnLattice holds a sheet that lies on a lattice plane at the edge of a bone to a layer of cubes behind it, whichever way it faces.
func TestFlatSheetOnLattice(t *testing.T) {
	for _, c := range []struct {
		name  string
		y     float64
		up    bool
		layer float64
	}{{"floor facing up", 0, true, -1}, {"floor facing down", 0, false, 0}, {"ceiling facing up", 0.5, true, 7}, {"ceiling facing down", 0.5, false, 8}} {
		m := &Model{Bones: []Bone{{Name: "disc", Parent: -1, Rot: Quat{0, 0, 0, 1}, Tris: discTris(c.y, 0.25, c.up)}}}
		r := export(t, m, Options{})
		var area float64
		for _, q := range parseGeo(t, r.Geometry).Geometry[0].Bones[0].Cubes {
			if q.Origin[1] != c.layer || q.Size[1] != 1 {
				t.Errorf("%s: cube %v size %v, want the layer from %v", c.name, q.Origin, q.Size, c.layer)
			}
			area += q.Size[0] * q.Size[2]
		}
		if full := math.Pi * 16; area < full || area > 64 {
			t.Errorf("%s: cubes cover %v, want between the disc's %v and its square's 64", c.name, area, full)
		}
	}
}

func TestNothingToDraw(t *testing.T) {
	p := Vec3{0.5, 0.5, 0.5}
	m := &Model{Bones: []Bone{{Name: "dot", Parent: -1, Rot: Quat{0, 0, 0, 1}, Tris: []Tri{{P: [3]Vec3{p, p, p}, Tex: -1}}}}}
	if _, err := Export(m, Options{Identifier: "geometry.test", CubeSize: 1, Pack: shelfPack}); err != nil && !errors.Is(err, ErrEmpty) {
		t.Fatal(err)
	}
}

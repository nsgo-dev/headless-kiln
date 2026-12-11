package scene

import (
	"context"
	"image"
	"image/color"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// testBoxFaces are a box's faces as their outward normal and the corners' signs along x, y and z, counter-clockwise seen from outside.
var testBoxFaces = [6]struct {
	n [3]float32
	c [4][3]float32
}{
	{[3]float32{0, 0, 1}, [4][3]float32{{-1, -1, 1}, {1, -1, 1}, {1, 1, 1}, {-1, 1, 1}}},
	{[3]float32{0, 0, -1}, [4][3]float32{{1, -1, -1}, {-1, -1, -1}, {-1, 1, -1}, {1, 1, -1}}},
	{[3]float32{1, 0, 0}, [4][3]float32{{1, -1, 1}, {1, -1, -1}, {1, 1, -1}, {1, 1, 1}}},
	{[3]float32{-1, 0, 0}, [4][3]float32{{-1, -1, -1}, {-1, -1, 1}, {-1, 1, 1}, {-1, 1, -1}}},
	{[3]float32{0, 1, 0}, [4][3]float32{{-1, 1, 1}, {1, 1, 1}, {1, 1, -1}, {-1, 1, -1}}},
	{[3]float32{0, -1, 0}, [4][3]float32{{-1, -1, -1}, {1, -1, -1}, {1, -1, 1}, {-1, -1, 1}}},
}

// testBox is a box from lo to hi, a quad of two triangles per face, each face's UVs filling with a margin one cell of a 3 x 2 grid of cells cell wide whose corner is at uv0; face f is in column f%3, row f/3.
func testBox(lo, hi [3]float32, uv0 [2]float32, cell float32) render3d.Mesh {
	var m render3d.Mesh
	for f, face := range testBoxFaces {
		base := uint32(len(m.Positions))
		for k, c := range face.c {
			var p math3d.Vec3
			p.X = lo[0] + (c[0]+1)/2*(hi[0]-lo[0])
			p.Y = lo[1] + (c[1]+1)/2*(hi[1]-lo[1])
			p.Z = lo[2] + (c[2]+1)/2*(hi[2]-lo[2])
			m.Positions = append(m.Positions, p)
			m.Normals = append(m.Normals, math3d.Vec3{X: face.n[0], Y: face.n[1], Z: face.n[2]})
			s, t := testBoxST(k)
			m.UVs = append(m.UVs, testBoxUV(uv0, cell, f, s, t))
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m
}

// testBoxST is corner k's parameters across its face.
func testBoxST(k int) (float32, float32) {
	return [4]float32{0, 1, 1, 0}[k], [4]float32{1, 1, 0, 0}[k]
}

// testBoxUV is the UV of parameter (s, t) on face f of testBox.
func testBoxUV(uv0 [2]float32, cell float32, f int, s, t float32) math3d.Vec2 {
	margin := cell * 0.08
	ox, oy := uv0[0]+float32(f%3)*cell+margin, uv0[1]+float32(f/3)*cell+margin
	return math3d.Vec2{X: ox + s*(cell-2*margin), Y: oy + t*(cell-2*margin)}
}

// testSphere is a UV sphere of radius r at centre c without UVs.
func testSphere(c [3]float32, r float32, rings, segs int) render3d.Mesh {
	var m render3d.Mesh
	for i := 0; i <= rings; i++ {
		th := math.Pi * float64(i) / float64(rings)
		for j := 0; j <= segs; j++ {
			ph := 2 * math.Pi * float64(j) / float64(segs)
			n := math3d.Vec3{X: float32(math.Sin(th) * math.Cos(ph)), Y: float32(math.Cos(th)), Z: float32(math.Sin(th) * math.Sin(ph))}
			m.Positions = append(m.Positions, math3d.Vec3{X: c[0] + r*n.X, Y: c[1] + r*n.Y, Z: c[2] + r*n.Z})
			m.Normals = append(m.Normals, n)
		}
	}
	for i := range rings {
		for j := range segs {
			a := uint32(i*(segs+1) + j)
			b := a + uint32(segs+1)
			m.Indices = append(m.Indices, a, a+1, b, a+1, b+1, b)
		}
	}
	return m
}

func testBuilt(meshes ...render3d.Mesh) *scenemodel.Built {
	parts := make([]scenemodel.Part, len(meshes))
	for i, m := range meshes {
		parts[i] = scenemodel.Part{Mesh: m, Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}}}
	}
	return WrapSculptAsScene("test", parts).Built
}

// testView is a w x h view whose subject is the rectangle sub, painted by paint.
func testView(view string, w, h int, sub image.Rectangle, paint func(x, y int) color.NRGBA) ProjectView {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	mask := make([]bool, w*h)
	for y := range h {
		for x := range w {
			c := color.NRGBA{255, 255, 255, 255}
			if image.Pt(x, y).In(sub) {
				c = paint(x, y)
				mask[y*w+x] = true
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return ProjectView{View: view, Image: img, Mask: mask}
}

func solid(c color.NRGBA) func(x, y int) color.NRGBA { return func(int, int) color.NRGBA { return c } }

var (
	testRed   = color.NRGBA{220, 30, 30, 255}
	testBlue  = color.NRGBA{30, 40, 220, 255}
	testGreen = color.NRGBA{30, 200, 60, 255}
)

func atlasAt(img *image.NRGBA, uv math3d.Vec2) color.NRGBA {
	s := img.Bounds().Dx()
	return img.NRGBAAt(int(uv.X*float32(s)), int(uv.Y*float32(s)))
}

func near(a, b color.NRGBA, tol int) bool {
	d := func(x, y uint8) int { return max(int(x)-int(y), int(y)-int(x)) }
	return d(a.R, b.R) <= tol && d(a.G, b.G) <= tol && d(a.B, b.B) <= tol
}

// TestProjectBakeCubeColours paints a unit cube from a front view, red on its left half and blue on its right, and a green back view, over the cube's own UVs: the front face takes red and blue on the matching halves, the back face green, and the sides, edge-on to both views, are filled rather than seen.
func TestProjectBakeCubeColours(t *testing.T) {
	b := testBuilt(testBox([3]float32{-0.5, 0, -0.5}, [3]float32{0.5, 1, 0.5}, [2]float32{0, 0}, 1.0/3))
	sub := image.Rect(50, 50, 150, 150)
	front := testView(ViewFront, 200, 200, sub, func(x, _ int) color.NRGBA {
		if x < 100 {
			return testRed
		}
		return testBlue
	})
	back := testView(ViewBack, 200, 200, sub, solid(testGreen))
	res, err := ProjectBake(context.Background(), b, []ProjectView{front, back}, ProjectOptions{Size: 256, UV: ProjectUVKeep, Register: ProjectRegisterNone})
	if err != nil {
		t.Fatal(err)
	}
	if res.UV != "kept" || len(res.Views) != 2 {
		t.Fatalf("%+v", res)
	}
	uv := func(f int, s, t float32) math3d.Vec2 { return testBoxUV([2]float32{0, 0}, 1.0/3, f, s, t) }
	// Face 0 is the front: s runs along +x. Face 1 is the back.
	for _, c := range []struct {
		f    int
		s, t float32
		want color.NRGBA
	}{{0, 0.25, 0.5, testRed}, {0, 0.75, 0.5, testBlue}, {0, 0.25, 0.2, testRed}, {1, 0.5, 0.5, testGreen}, {1, 0.2, 0.8, testGreen}} {
		if got := atlasAt(res.BaseColor, uv(c.f, c.s, c.t)); !near(got, c.want, 6) {
			t.Errorf("face %d at %v,%v: %v, want %v", c.f, c.s, c.t, got, c.want)
		}
	}
	if got := atlasAt(res.Coverage, uv(4, 0.5, 0.5)); got.R != 220 {
		t.Errorf("the top face is %v on the coverage map, want red (unseen)", got)
	}
	if res.Seen < 0.3 || res.Unseen < 0.6 {
		t.Errorf("seen %v unseen %v", res.Seen, res.Unseen)
	}
	if b.Drawables[0].Parts[0].Material.BaseColorTexture == nil {
		t.Error("the part does not sample the baked atlas")
	}
}

// TestProjectBakeOcclusion paints a small box standing in front of a large one from a red front view: the large box's front face behind the small box is hidden, so it is unseen on the coverage map, while its uncovered rim and the small box's front are seen.
func TestProjectBakeOcclusion(t *testing.T) {
	cell := float32(1.0 / 6)
	large := testBox([3]float32{-0.5, 0, -0.5}, [3]float32{0.5, 1, 0}, [2]float32{0, 0}, cell)
	small := testBox([3]float32{-0.2, 0.3, 0.3}, [3]float32{0.2, 0.7, 0.5}, [2]float32{0, 0.5}, cell)
	b := testBuilt(large, small)
	front := testView(ViewFront, 200, 200, image.Rect(50, 50, 150, 150), solid(testRed))
	res, err := ProjectBake(context.Background(), b, []ProjectView{front}, ProjectOptions{Size: 256, UV: ProjectUVKeep, Register: ProjectRegisterNone})
	if err != nil {
		t.Fatal(err)
	}
	class := func(uv math3d.Vec2) string {
		switch atlasAt(res.Coverage, uv) {
		case color.NRGBA{48, 190, 90, 255}:
			return "seen"
		case color.NRGBA{220, 60, 60, 255}:
			return "unseen"
		}
		return "other"
	}
	if c := class(testBoxUV([2]float32{0, 0}, cell, 0, 0.5, 0.5)); c != "unseen" {
		t.Errorf("the large box's front behind the small box is %s", c)
	}
	if c := class(testBoxUV([2]float32{0, 0}, cell, 0, 0.1, 0.1)); c != "seen" {
		t.Errorf("the large box's uncovered rim is %s", c)
	}
	if c := class(testBoxUV([2]float32{0, 0.5}, cell, 0, 0.5, 0.5)); c != "seen" {
		t.Errorf("the small box's front is %s", c)
	}
}

// TestProjectBakeFillsUnseen paints a sphere, unwrapped and tightly packed, from one red front view: about half of it is unseen, yet the fill gives every texel of the atlas the seen red.
func TestProjectBakeFillsUnseen(t *testing.T) {
	b := testBuilt(testSphere([3]float32{0, 0.5, 0}, 0.5, 24, 48))
	front := testView(ViewFront, 160, 160, image.Rect(30, 30, 130, 130), solid(testRed))
	res, err := ProjectBake(context.Background(), b, []ProjectView{front}, ProjectOptions{Size: 256, Register: ProjectRegisterNone})
	if err != nil {
		t.Fatal(err)
	}
	if res.UV != "unwrapped" || res.UVCharts == 0 {
		t.Fatalf("uv %q charts %d", res.UV, res.UVCharts)
	}
	if res.Unseen < 0.4 || res.Unseen > 0.65 {
		t.Errorf("unseen %v, want about half", res.Unseen)
	}
	img := res.BaseColor
	for y := 0; y < 256; y += 3 {
		for x := 0; x < 256; x += 3 {
			if c := img.NRGBAAt(x, y); !near(c, testRed, 4) {
				t.Fatalf("texel %d,%d is %v, want the seen red", x, y, c)
			}
		}
	}
}

// TestProjectBakeDeterministic bakes the same input twice to the same atlas.
func TestProjectBakeDeterministic(t *testing.T) {
	run := func() *image.NRGBA {
		b := testBuilt(testSphere([3]float32{0, 0.5, 0}, 0.5, 16, 32), testBox([3]float32{-0.3, 0, 0.3}, [3]float32{0.3, 0.2, 0.7}, [2]float32{}, 0.3))
		front := testView(ViewFront, 120, 120, image.Rect(20, 10, 100, 110), func(x, y int) color.NRGBA { return color.NRGBA{uint8(2 * x), uint8(2 * y), 90, 255} })
		res, err := ProjectBake(context.Background(), b, []ProjectView{front}, ProjectOptions{Size: 128, UV: ProjectUVUnwrap, Flatten: 1, Posterize: 6})
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Palette) != 6 {
			t.Errorf("palette %v", res.Palette)
		}
		return res.BaseColor
	}
	a, b := run(), run()
	if !slices.Equal(a.Pix, b.Pix) {
		t.Error("two bakes of one input differ")
	}
	colours := map[color.NRGBA]bool{}
	for y := range 128 {
		for x := range 128 {
			colours[a.NRGBAAt(x, y)] = true
		}
	}
	if len(colours) > 6 {
		t.Errorf("-posterize 6 left %d colours", len(colours))
	}
}

// TestRegisterViewRecoversOffset moves, scales and turns an ellipse's mask by a known similarity and checks registration finds it back.
func TestRegisterViewRecoversOffset(t *testing.T) {
	const w, h = 300, 400
	ellipse := func(r projectSimilarity) []bool {
		m := make([]bool, w*h)
		for y := range h {
			for x := range w {
				mx, my := r.inverse(float64(x)+0.5, float64(y)+0.5)
				dx, dy := (mx-150)/70, (my-200)/130
				// A notch keeps the turn observable.
				m[y*w+x] = dx*dx+dy*dy <= 1 && !(mx > 170 && my < 120)
			}
		}
		return m
	}
	model := ellipse(projectSimilarity{s: 1, px: 150, py: 200})
	want := projectSimilarity{s: 1.06, theta: 2.5 * math.Pi / 180, tx: 9, ty: -6}
	pivot := newRegisterMask(model, w, h, 1)
	want.px, want.py = pivot.cx, pivot.cy
	img := ellipse(want)
	got, before, after := registerView(model, img, w, h, ProjectOptions{}.withDefaults())
	if math.Abs(got.s-want.s) > 0.01 || math.Abs(got.theta-want.theta) > 0.6*math.Pi/180 || math.Abs(got.tx-want.tx) > 1.5 || math.Abs(got.ty-want.ty) > 1.5 {
		t.Errorf("registered %+v, want %+v", got, want)
	}
	if !(after > 0.97 && after > before) {
		t.Errorf("IoU %v -> %v", before, after)
	}
	opts := ProjectOptions{Register: ProjectRegisterNone}.withDefaults()
	if id, b, a := registerView(model, img, w, h, opts); id.s != 1 || id.tx != 0 || a != b {
		t.Errorf("-register none moved the view: %+v %v %v", id, b, a)
	}
}

// TestRepackUVCharts unwraps a sphere and two boxes, then packs their charts into one atlas: no texel centre lies in two charts, the atlas is covered more than the unwrapper covers the sphere's own texture, and a second run gives the same UVs.
func TestRepackUVCharts(t *testing.T) {
	const size = 512
	build := func() (*scenemodel.Built, float64) {
		b := testBuilt(testSphere([3]float32{0, 0.5, 0}, 0.5, 24, 48), testBox([3]float32{1, 0, 0}, [3]float32{1.4, 2, 0.3}, [2]float32{}, 0.3), testBox([3]float32{-2, 0, 0}, [3]float32{-1.9, 0.1, 0.1}, [2]float32{}, 0.3))
		rep, err := ApplyMeshModifiers(b, MeshProcessOptions{UnwrapUV: true, UnwrapAtlasSize: size, UnwrapAtlasMax: 4096})
		if err != nil {
			t.Fatal(err)
		}
		return b, rep.UVCoverage
	}
	pack := func(b *scenemodel.Built) ([]projectPart, UVPackReport) {
		parts := collectProjectParts(b)
		meshes := make([]*render3d.Mesh, len(parts))
		pos := make([][][3]float64, len(parts))
		for i := range parts {
			meshes[i], pos[i] = &parts[i].p.Mesh, parts[i].pos
		}
		rep, err := repackUVCharts(meshes, pos, size, nil)
		if err != nil {
			t.Fatal(err)
		}
		return parts, rep
	}
	// The sphere alone, as the unwrapper packs it, against the repacked sphere.
	single := testBuilt(testSphere([3]float32{0, 0.5, 0}, 0.5, 24, 48))
	urep, err := ApplyMeshModifiers(single, MeshProcessOptions{UnwrapUV: true, UnwrapAtlasSize: size, UnwrapAtlasMax: 4096})
	if err != nil {
		t.Fatal(err)
	}
	_, srep := pack(single)
	if srep.Coverage <= urep.UVCoverage*1.15 {
		t.Errorf("repacked coverage %v, the unwrapper's %v", srep.Coverage, urep.UVCoverage)
	}

	b, _ := build()
	parts, rep := pack(b)
	if rep.Charts < 3 || rep.Coverage < 0.3 {
		t.Errorf("%+v", rep)
	}
	// Every texel centre lies in at most one chart.
	chartOf := map[[2]int]int32{}
	owner := make([]int32, size*size)
	for i := range owner {
		owner[i] = -1
	}
	fs := float64(size)
	for pi, pp := range parts {
		m := &pp.p.Mesh
		cs, err := uvIslands(m, pp.pos, pi)
		if err != nil {
			t.Fatal(err)
		}
		for ci, c := range cs {
			for _, v := range c.verts {
				chartOf[[2]int{pi, v}] = int32(1000*pi + ci)
			}
		}
		for tri := range len(m.Indices) / 3 {
			var px, py [3]float64
			id := chartOf[[2]int{pi, int(m.Indices[3*tri])}]
			for k := range 3 {
				uv := m.UVs[m.Indices[3*tri+k]]
				if uv.X < 0 || uv.Y < 0 || uv.X > 1 || uv.Y > 1 {
					t.Fatalf("UV %v leaves the unit square", uv)
				}
				px[k], py[k] = float64(uv.X)*fs, float64(uv.Y)*fs
			}
			area := (px[1]-px[0])*(py[2]-py[0]) - (py[1]-py[0])*(px[2]-px[0])
			if math.Abs(area) < 1e-12 {
				continue
			}
			for y := max(int(min(py[0], py[1], py[2]))-1, 0); y <= min(int(max(py[0], py[1], py[2]))+1, size-1); y++ {
				for x := max(int(min(px[0], px[1], px[2]))-1, 0); x <= min(int(max(px[0], px[1], px[2]))+1, size-1); x++ {
					if _, in := atlasBary(px, py, area, x, y); in {
						if o := owner[y*size+x]; o >= 0 && o != id {
							t.Fatalf("texel %d,%d lies in charts %d and %d", x, y, o, id)
						}
						owner[y*size+x] = id
					}
				}
			}
		}
	}
	b2, _ := build()
	parts2, _ := pack(b2)
	for i := range parts {
		if !slices.Equal(parts[i].p.Mesh.UVs, parts2[i].p.Mesh.UVs) {
			t.Fatalf("part %d packs differently on a second run", i)
		}
	}
}

// TestProjectBakeFillOriginal paints a yellow cube from a red front view with -fill original: the front takes red and the unseen back keeps its yellow, where the diffuse fill spreads the red.
func TestProjectBakeFillOriginal(t *testing.T) {
	yellow := color.NRGBA{230, 200, 20, 255}
	for _, c := range []struct {
		fill ProjectFill
		back color.NRGBA
	}{{ProjectFillOriginal, yellow}, {ProjectFillDiffuse, testRed}} {
		b := testBuilt(testBox([3]float32{-0.5, 0, -0.5}, [3]float32{0.5, 1, 0.5}, [2]float32{0, 0}, 1.0/3))
		p := &b.Drawables[0].Parts[0]
		p.Material.BaseColor = math3d.Vec4{X: srgbByteToLinear(yellow.R), Y: srgbByteToLinear(yellow.G), Z: srgbByteToLinear(yellow.B), W: 1}
		front := testView(ViewFront, 200, 200, image.Rect(50, 50, 150, 150), solid(testRed))
		res, err := ProjectBake(context.Background(), b, []ProjectView{front}, ProjectOptions{Size: 256, UV: ProjectUVKeep, Register: ProjectRegisterNone, Fill: c.fill})
		if err != nil {
			t.Fatal(err)
		}
		uv := func(f int) math3d.Vec2 { return testBoxUV([2]float32{0, 0}, 1.0/3, f, 0.5, 0.5) }
		if got := atlasAt(res.BaseColor, uv(0)); !near(got, testRed, 10) {
			t.Errorf("%s: front %v", c.fill, got)
		}
		if got := atlasAt(res.BaseColor, uv(1)); !near(got, c.back, 6) {
			t.Errorf("%s: back %v, want %v", c.fill, got, c.back)
		}
	}
}

// TestRepackUVChartsDensity packs two equal boxes, one at three times the other's texel density: its charts cover nine times the texels.
func TestRepackUVChartsDensity(t *testing.T) {
	const size = 512
	b := testBuilt(testBox([3]float32{0, 0, 0}, [3]float32{1, 1, 1}, [2]float32{}, 0.3), testBox([3]float32{2, 0, 0}, [3]float32{3, 1, 1}, [2]float32{}, 0.3))
	if _, err := ApplyMeshModifiers(b, MeshProcessOptions{UnwrapUV: true, UnwrapAtlasSize: size, UnwrapAtlasMax: 4096}); err != nil {
		t.Fatal(err)
	}
	parts := collectProjectParts(b)
	meshes := []*render3d.Mesh{&parts[0].p.Mesh, &parts[1].p.Mesh}
	if _, err := repackUVCharts(meshes, [][][3]float64{parts[0].pos, parts[1].pos}, size, []float64{1, 3}); err != nil {
		t.Fatal(err)
	}
	area := func(m *render3d.Mesh) float64 {
		a := 0.0
		for tri := range projectTriCount(m) {
			vi := cornerIdx(m.Indices, tri)
			p, q, r := m.UVs[vi[0]], m.UVs[vi[1]], m.UVs[vi[2]]
			a += math.Abs(float64((q.X-p.X)*(r.Y-p.Y)-(q.Y-p.Y)*(r.X-p.X))) / 2
		}
		return a
	}
	if r := area(meshes[1]) / area(meshes[0]); math.Abs(r-9) > 0.5 {
		t.Errorf("the denser box covers %.2f times the texels, want 9", r)
	}
}

// TestProjectCamBicubicStaysInRange reads a view across a sharp black-to-white edge: bicubic reads never overshoot the neighbouring pixels' range, and a point inside a flat area reads its colour exactly.
func TestProjectCamBicubicStaysInRange(t *testing.T) {
	const w, h = 16, 16
	c := &projectCam{w: w, h: h, lin: make([]float32, 3*w*h), mask: make([]bool, w*h), feather: make([]float32, w*h)}
	for o := range w * h {
		c.mask[o], c.feather[o] = true, 1
		if o%w >= 8 {
			c.lin[3*o], c.lin[3*o+1], c.lin[3*o+2] = 1, 1, 1
		}
	}
	for x := 6.0; x <= 10; x += 0.1 {
		_, col, ok := c.read(x, 8.3, groupAll)
		if !ok || col[0] < 0 || col[0] > 1 {
			t.Fatalf("read at %.1f: %v %v", x, col, ok)
		}
	}
	if _, col, _ := c.read(3.3, 8.6, groupAll); col[0] != 0 {
		t.Errorf("flat black reads %v", col)
	}
}

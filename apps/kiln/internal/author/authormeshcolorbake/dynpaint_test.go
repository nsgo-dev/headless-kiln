package authormeshcolorbake

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// dpntTestPlane is a y=0 plane over [-1, 1]^2 with segs x segs quads. Its UVs put vertex (i, j) on the centre of texel (i*step, j*step) of a size-texel map, with step = (size-1)/segs, so image and vertex bakes sample the same points.
func dpntTestPlane(segs, size int) render3d.Mesh {
	var m render3d.Mesh
	for j := 0; j <= segs; j++ {
		for i := 0; i <= segs; i++ {
			fx, fz := float64(i)/float64(segs), float64(j)/float64(segs)
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(2*fx - 1), Z: float32(2*fz - 1)})
			m.Normals = append(m.Normals, math3d.Vec3{Y: 1})
			m.UVs = append(m.UVs, math3d.Vec2{
				X: float32((0.5 + fx*float64(size-1)) / float64(size)),
				Y: float32((0.5 + fz*float64(size-1)) / float64(size)),
			})
		}
	}
	row := uint32(segs + 1)
	for j := range uint32(segs) {
		for i := range uint32(segs) {
			a := j*row + i
			m.Indices = append(m.Indices, a, a+row, a+row+1, a, a+row+1, a+1)
		}
	}
	return m
}

func dpntTestSphere(r float32, seg, rings int) render3d.Mesh {
	var m render3d.Mesh
	for j := 0; j <= rings; j++ {
		th := math.Pi * float64(j) / float64(rings)
		for i := 0; i <= seg; i++ {
			ph := 2 * math.Pi * float64(i) / float64(seg)
			n := math3d.Vec3{X: float32(math.Sin(th) * math.Cos(ph)), Y: float32(math.Cos(th)), Z: float32(math.Sin(th) * math.Sin(ph))}
			m.Positions = append(m.Positions, math3d.Vec3{X: n.X * r, Y: n.Y * r, Z: n.Z * r})
			m.Normals = append(m.Normals, n)
		}
	}
	row := uint32(seg + 1)
	for j := range uint32(rings) {
		for i := range uint32(seg) {
			a := j*row + i
			m.Indices = append(m.Indices, a, a+1, a+row, a+1, a+row+1, a+row)
		}
	}
	return m
}

func dpntTestCanvas(segs, size int) *scenemodel.Built {
	return vbakTestWrapBuilt(dpntTestPlane(segs, size))
}

// dpntTestRollingBrushGLB writes a sphere brush whose node slides from -0.8 to 0.8 along x over one second, and loads it back.
func dpntTestRollingBrushGLB(t *testing.T, radius float32) *scenemodel.Built {
	t.Helper()
	root := scene3d.NewNode("main")
	n := scene3d.NewNode("wheel")
	_ = root.AddChild(n)
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"wheel": n},
		Drawables: []*scenemodel.Drawable{{Node: n, Object: "wheel", Parts: []scenemodel.Part{{
			Mesh: dpntTestSphere(radius, 24, 12), MeshID: 1, MaterialID: 1,
			Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5},
		}}}},
		Meshes: 1, Materials: 1,
	}
	anims := []scenemodel.GLBAnimation{{
		Name:  "roll",
		Times: []float32{0, 1},
		Channels: []scenemodel.GLBChannel{{
			Node:         n,
			Path:         scenemodel.GLBPathTranslation,
			Translations: []math3d.Vec3{{X: -0.8}, {X: 0.8}},
		}},
	}}
	path := filepath.Join(t.TempDir(), "wheel.glb")
	data, err := sceneexportglb.EncodeGLBFull(b, anims)
	if err != nil {
		t.Fatalf("EncodeGLBFull: %v", err)
	}
	if err := vbakWriteAtomic(path, data); err != nil {
		t.Fatal(err)
	}
	built, err := vbakLoadGLB(path)
	if err != nil {
		t.Fatalf("load brush: %v", err)
	}
	return built
}

// dpntBakeImage runs an image bake and returns the final frame.
func dpntBakeImage(t *testing.T, canvas *scenemodel.Built, brush DynPaintBrush, opts DynPaintOptions) (*image.NRGBA, DynPaintReport) {
	t.Helper()
	var last *image.NRGBA
	opts.Format = DynPaintImage
	opts.Final = true
	opts.OnFrame = func(_ int, img *image.NRGBA) error { last = img; return nil }
	rep, err := DynPaint(canvas, nil, brush, opts)
	if err != nil {
		t.Fatalf("DynPaint: %v", err)
	}
	if last == nil {
		t.Fatal("no frame written")
	}
	return last, rep
}

// dpntColumnWidth measures, in metres, the painted extent along z of the texel column at world x = 0 of a size-texel map over the [-1, 1] test plane.
func dpntColumnWidth(img *image.NRGBA, size int, channel int) float64 {
	col := size / 2
	minRow, maxRow := size, -1
	for y := range size {
		if img.Pix[img.PixOffset(col, y)+channel] > 0 {
			minRow, maxRow = min(minRow, y), max(maxRow, y)
		}
	}
	if maxRow < 0 {
		return 0
	}
	texel := 2.0 / float64(size-1)
	return float64(maxRow-minRow+1) * texel
}

func dpntBaseOpts() DynPaintOptions {
	return DynPaintOptions{Radius: 0.2, Strength: 1, Frames: 31, FPS: 30, Substeps: -1, Size: 64, Dilate: 0}
}

func TestDynPaintPathTrackIsContinuousAndTwoRadiiWide(t *testing.T) {
	const size = 64
	opts := dpntBaseOpts()
	opts.Frames = 5 // 0.4 m per frame: only substeps keep the track whole
	img, rep := dpntBakeImage(t, dpntTestCanvas(1, size), DynPaintBrush{Path: [][3]float64{{-0.8, 0, 0}, {0.8, 0, 0}}}, opts)
	if rep.Substeps < 1 || rep.MaxStepTravel > 0.5*opts.Radius+1e-9 {
		t.Fatalf("auto substeps should keep travel within half the radius: %+v", rep)
	}
	if w := dpntColumnWidth(img, size, 3); math.Abs(w-2*opts.Radius) > 0.07 {
		t.Fatalf("track width %.3f, want %.3f", w, 2*opts.Radius)
	}
	// Every texel on the centre line between the endpoints is painted.
	row := size / 2
	for x := range size {
		wx := -1 + 2*float64(x)/float64(size-1)
		if math.Abs(wx) > 0.8 {
			continue
		}
		if a := img.Pix[img.PixOffset(x, row)+3]; a == 0 {
			t.Fatalf("gap in track at x=%.3f", wx)
		}
	}
	// Nothing beyond the radius off the route.
	for y := range size {
		wz := -1 + 2*float64(y)/float64(size-1)
		if math.Abs(wz) <= opts.Radius {
			continue
		}
		for x := range size {
			if img.Pix[img.PixOffset(x, y)+3] != 0 {
				t.Fatalf("paint at z=%.3f outside the radius", wz)
			}
		}
	}
}

func TestDynPaintMeshBrushVolumeTrackWidth(t *testing.T) {
	const size = 64
	const r = 0.25
	brushBuilt := dpntTestRollingBrushGLB(t, r)
	brushNodes, _, err := DynPaintSplitNodes(brushBuilt, "wheel")
	if err != nil || len(brushNodes) != 1 {
		t.Fatalf("split nodes: %v %d", err, len(brushNodes))
	}
	opts := dpntBaseOpts()
	opts.Frames = 0 // the clip's length
	opts.Mode = DynPaintVolume
	img, rep := dpntBakeImage(t, dpntTestCanvas(1, size), DynPaintBrush{Built: brushBuilt, Drawables: brushNodes}, opts)
	if rep.Clip != "roll" || rep.Frames != 31 || rep.BrushTriangles == 0 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if w := dpntColumnWidth(img, size, 3); math.Abs(w-2*r) > 0.07 {
		t.Fatalf("volume track width %.3f, want %.3f", w, 2*r)
	}
	// The clip ends at x = 0.8: nothing past the sphere there.
	for x := range size {
		if wx := -1 + 2*float64(x)/float64(size-1); wx > 0.8+r+0.04 && img.Pix[img.PixOffset(x, size/2)+3] != 0 {
			t.Fatalf("paint at x=%.3f past the clip's end", wx)
		}
	}
	// The clip's node is back at rest afterwards.
	if p := brushNodes[0].Node.Local.Pos; p.X != 0 {
		t.Fatalf("brush node not restored: %+v", p)
	}
}

func TestDynPaintStaticBrushOutsideRadiusPaintsNothing(t *testing.T) {
	opts := dpntBaseOpts()
	opts.Frames = 5
	img, rep := dpntBakeImage(t, dpntTestCanvas(1, 32), DynPaintBrush{Path: [][3]float64{{0, 0.25, 0}}}, opts)
	if rep.Painted != 0 || rep.MaxValue != 0 {
		t.Fatalf("static brush 0.25 above the plane with radius 0.2 painted: %+v", rep)
	}
	for i := 3; i < len(img.Pix); i += 4 {
		if img.Pix[i] != 0 {
			t.Fatal("non-zero paint alpha")
		}
	}
	// The same brush 0.15 above the plane does reach it.
	_, rep = dpntBakeImage(t, dpntTestCanvas(1, 32), DynPaintBrush{Path: [][3]float64{{0, 0.15, 0}}}, opts)
	if rep.Painted == 0 {
		t.Fatalf("brush within the radius painted nothing: %+v", rep)
	}
}

func TestDynPaintWetmapDriesAtDrySpeed(t *testing.T) {
	const dry = 2.0
	canvas := dpntTestCanvas(40, 64)
	opts := dpntBaseOpts()
	opts.Surface = DynPaintWetmap
	opts.Format = DynPaintVertex
	opts.Mode = DynPaintVolume
	opts.Radius = 0.1
	opts.Dry = dry
	rep, err := DynPaint(canvas, nil, DynPaintBrush{Path: [][3]float64{{-0.8, 0, 0}, {0.8, 0, 0}}}, opts)
	if err != nil {
		t.Fatal(err)
	}
	step := 1.0 / float64(opts.FPS*(rep.Substeps+1))
	part := &canvas.Drawables[0].Parts[0]
	checked := 0
	for i, p := range part.Mesh.Positions {
		x, z := float64(p.X), float64(p.Z)
		if z != 0 || x < -0.6 || x > 0.6 {
			continue
		}
		// The brush centre moves at 1.6 m/s from x = -0.8 and last covers x within the radius at tLast.
		tLast := (x + opts.Radius + 0.8) / 1.6
		want := 1 - (1-tLast)/dry
		got := float64(part.VertexColors[i].X)
		if got > want+1e-4 || got < want-step/dry-1e-4 {
			t.Fatalf("wetness at x=%.2f is %.4f, want %.4f (one step of drying below at most)", x, got, want)
		}
		checked++
	}
	if checked < 10 {
		t.Fatalf("checked only %d vertices", checked)
	}
	// Drying faster than the remaining time leaves the early track dry.
	canvas = dpntTestCanvas(40, 64)
	opts.Dry = 0.5
	if _, err := DynPaint(canvas, nil, DynPaintBrush{Path: [][3]float64{{-0.8, 0, 0}, {0.8, 0, 0}}}, opts); err != nil {
		t.Fatal(err)
	}
	part = &canvas.Drawables[0].Parts[0]
	for i, p := range part.Mesh.Positions {
		if p.Z == 0 && p.X < -0.2 && part.VertexColors[i].X != 0 {
			t.Fatalf("x=%.2f should have dried, wetness %.3f", p.X, part.VertexColors[i].X)
		}
	}
}

func TestDynPaintDisplaceNeverExceedsMaxDepth(t *testing.T) {
	const maxDepth = 0.05
	canvas := dpntTestCanvas(20, 64)
	opts := dpntBaseOpts()
	opts.Surface = DynPaintDisplace
	opts.Format = DynPaintVertex
	opts.Strength = 10
	opts.MaxDepth = maxDepth
	rep, err := DynPaint(canvas, nil, DynPaintBrush{Path: [][3]float64{{-0.8, 0, 0}, {0.8, 0, 0}}}, opts)
	if err != nil {
		t.Fatal(err)
	}
	if rep.MaxValue != maxDepth {
		t.Fatalf("max depth %v, want %v", rep.MaxValue, maxDepth)
	}
	minY := 0.0
	for _, p := range canvas.Drawables[0].Parts[0].Mesh.Positions {
		minY = min(minY, float64(p.Y))
	}
	if minY < -maxDepth-1e-6 || minY > -maxDepth+1e-6 {
		t.Fatalf("deepest vertex at %v, want %v", minY, -maxDepth)
	}
	img, _ := dpntBakeImage(t, dpntTestCanvas(1, 32), DynPaintBrush{Path: [][3]float64{{-0.8, 0, 0}, {0.8, 0, 0}}}, opts)
	var top uint8
	for i := 0; i < len(img.Pix); i += 4 {
		top = max(top, img.Pix[i])
	}
	if top != 255 {
		t.Fatalf("deepest texel %d, want 255 (max depth)", top)
	}
}

func TestDynPaintImageAndVertexAgreeAtVertices(t *testing.T) {
	const segs, size = 9, 64 // vertex (i, j) sits on texel (7i, 7j)
	brush := DynPaintBrush{Path: [][3]float64{{-0.9, 0, -0.7}, {0.2, 0, 0.1}, {0.9, 0, 0.8}}, Spline: true}
	for _, surface := range []DynPaintSurface{DynPaintPaint, DynPaintWetmap} {
		opts := dpntBaseOpts()
		opts.Surface = surface
		opts.Radius = 0.45
		opts.Strength = 0.4
		opts.Dissolve = 3
		img, _ := dpntBakeImage(t, dpntTestCanvas(segs, size), brush, opts)

		canvas := dpntTestCanvas(segs, size)
		opts.Format = DynPaintVertex
		if _, err := DynPaint(canvas, nil, brush, opts); err != nil {
			t.Fatal(err)
		}
		part := &canvas.Drawables[0].Parts[0]
		step := (size - 1) / segs
		painted := 0
		for j := 0; j <= segs; j++ {
			for i := 0; i <= segs; i++ {
				vi := j*(segs+1) + i
				c := part.VertexColors[vi]
				vert, channel := float64(c.X), 0
				if surface == DynPaintPaint {
					vert, channel = float64(c.W), 3
				}
				texel := float64(img.Pix[img.PixOffset(i*step, j*step)+channel]) / 255
				if math.Abs(texel-vert) > 0.6/255 {
					t.Fatalf("%s at vertex (%d,%d): image %.4f, vertex %.4f", surface, i, j, texel, vert)
				}
				if vert > 0 {
					painted++
				}
			}
		}
		if painted < 10 {
			t.Fatalf("%s: only %d vertices painted", surface, painted)
		}
	}
}

func TestDynPaintDeterministic(t *testing.T) {
	brushBuilt := dpntTestRollingBrushGLB(t, 0.2)
	run := func(format DynPaintFormat) []byte {
		canvas := dpntTestCanvas(12, 48)
		var buf bytes.Buffer
		opts := dpntBaseOpts()
		opts.Size = 48
		opts.Dilate = 2
		opts.Format = format
		opts.OnFrame = func(_ int, img *image.NRGBA) error { return png.Encode(&buf, img) }
		if _, err := DynPaint(canvas, nil, DynPaintBrush{Built: brushBuilt, Drawables: brushBuilt.Drawables}, opts); err != nil {
			t.Fatal(err)
		}
		if format == DynPaintVertex {
			data, _, err := sceneexportglb.ExportGLB(canvas, nil)
			if err != nil {
				t.Fatal(err)
			}
			buf.Write(data)
		}
		return buf.Bytes()
	}
	for _, f := range []DynPaintFormat{DynPaintImage, DynPaintVertex} {
		a, b := run(f), run(f)
		if len(a) == 0 || !bytes.Equal(a, b) {
			t.Fatalf("%s output differs between runs (%d vs %d bytes)", f, len(a), len(b))
		}
	}
}

func TestDynPaintRejectsBadOptions(t *testing.T) {
	canvas := dpntTestCanvas(1, 16)
	path := DynPaintBrush{Path: [][3]float64{{0, 0, 0}}}
	for name, mut := range map[string]func(*DynPaintOptions){
		"radius":   func(o *DynPaintOptions) { o.Radius = 0 },
		"strength": func(o *DynPaintOptions) { o.Strength = 11 },
		"dry":      func(o *DynPaintOptions) { o.Dry = 1 },
		"depth":    func(o *DynPaintOptions) { o.Surface, o.MaxDepth = DynPaintDisplace, 0 },
		"size":     func(o *DynPaintOptions) { o.Size = 4 },
		"surface":  func(o *DynPaintOptions) { o.Surface = "waves" },
	} {
		opts := dpntBaseOpts()
		mut(&opts)
		if _, err := DynPaint(canvas, nil, path, opts); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	noUV := vbakTestWrapBuilt(vbakTestBoxMesh(0, 0, 0, 1, 1, 1))
	noUV.Drawables[0].Parts[0].Mesh.UVs = nil
	if _, err := DynPaint(noUV, nil, path, dpntBaseOpts()); err == nil {
		t.Error("image bake of a mesh without UVs should fail")
	}
}

func vbakTestBoxMesh(x0, y0, z0, x1, y1, z1 float32) render3d.Mesh {
	type face struct {
		n     math3d.Vec3
		verts [4]math3d.Vec3
	}
	faces := []face{
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: x0, Y: y1, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x1, Y: y1, Z: z0}, {X: x0, Y: y1, Z: z0}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: x0, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z1}, {X: x0, Y: y0, Z: z1}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: x1, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y1, Z: z0}, {X: x1, Y: y1, Z: z1}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: x0, Y: y0, Z: z0}, {X: x0, Y: y0, Z: z1}, {X: x0, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z0}}},
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: x0, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z1}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: x1, Y: y0, Z: z0}, {X: x0, Y: y0, Z: z0}, {X: x0, Y: y1, Z: z0}, {X: x1, Y: y1, Z: z0}}},
	}
	var m render3d.Mesh
	for _, f := range faces {
		base := uint32(len(m.Positions))
		for i, v := range f.verts {
			m.Positions = append(m.Positions, v)
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(i % 2), Y: float32(i / 2)})
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m
}

func vbakTestWrapBuilt(meshes ...render3d.Mesh) *scenemodel.Built {
	root := scene3d.NewNode("root")
	layer := scene3d.NewNode("main")
	_ = root.AddChild(layer)
	node := scene3d.NewNode("obj")
	_ = layer.AddChild(node)

	parts := make([]scenemodel.Part, len(meshes))
	mat := scenemodel.Material{
		BaseColor: math3d.Vec4{X: 0.8, Y: 0.7, Z: 0.6, W: 1},
		Roughness: 0.5,
	}
	for i, m := range meshes {
		parts[i] = scenemodel.Part{
			Mesh:       m,
			MeshID:     uint32(i + 1),
			Material:   mat,
			MaterialID: 1,
		}
	}
	d := &scenemodel.Drawable{Node: node, Object: "obj", Parts: parts}
	return &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{d},
		Layers:    map[string]*scene3d.Node{"main": layer},
		Objects:   map[string]*scene3d.Node{"obj": node},
	}
}

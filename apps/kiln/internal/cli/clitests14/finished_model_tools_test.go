package clitests14

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/gpu"
)

// paintedBall is a model as an agent has it when it is done: a closed ball of radius 1 whose texture, one atlas of six charts, paints it a face, split into parts by material where no chart ends.
type paintedBall struct {
	materials int
	// bumps roughens the surface.
	bumps float64
	// hole leaves out the faces round it, by the direction of their middle.
	hole func(at math3d.Vec3) bool
	// seamed turns the face so that three charts meet in one of its eyes.
	seamed bool
	// blank leaves the texels of the missing faces, but for a margin along the rim, the background's colour, as a bake of the open model does.
	blank bool
}

const (
	ballCells = 20
	ballTile  = 64
	ballGap   = 4
	// ballRows of tiles make up the atlas, the last one empty.
	ballRows = 3
)

var ballBackground = color.NRGBA{R: 60, G: 60, B: 60, A: 255}

var ballSides = [6][3]math3d.Vec3{
	{{Z: 1}, {X: 1}, {Y: 1}}, {{Z: -1}, {X: -1}, {Y: 1}}, {{X: 1}, {Z: -1}, {Y: 1}},
	{{X: -1}, {Z: 1}, {Y: 1}}, {{Y: 1}, {X: 1}, {Z: -1}}, {{Y: -1}, {X: 1}, {Z: 1}},
}

func ballDir(side int, a, b float64) math3d.Vec3 {
	s := ballSides[side]
	return s[0].Add(s[1].Scale(float32(a))).Add(s[2].Scale(float32(b))).Norm()
}

// ballPaint is a face looking along +Z under red hair, over a striped collar.
func ballPaint(d math3d.Vec3) color.NRGBA {
	near := func(x, y, r float64) bool { return d.Z > 0 && math.Hypot(float64(d.X)-x, float64(d.Y)-y) < r }
	switch {
	case near(-0.3, 0.12, 0.08), near(0.3, 0.12, 0.08):
		return color.NRGBA{R: 20, G: 120, B: 50, A: 255}
	case near(-0.3, 0.12, 0.17), near(0.3, 0.12, 0.17):
		return color.NRGBA{R: 250, G: 250, B: 250, A: 255}
	case d.Z > 0 && math.Abs(float64(d.X)) < 0.25 && math.Abs(float64(d.Y)+0.35) < 0.05:
		return color.NRGBA{R: 170, G: 20, B: 30, A: 255}
	case d.Y > 0.5 || d.Z < -0.2 && d.Y > -0.4:
		return color.NRGBA{R: 200, G: 80, B: 30, A: 255}
	case d.Y < -0.6 && int(math.Floor(math.Atan2(float64(d.X), float64(d.Z))*4))%2 == 0:
		return color.NRGBA{R: 40, G: 60, B: 200, A: 255}
	}
	return color.NRGBA{R: 235, G: 190, B: 150, A: 255}
}

// paint is the colour the ball has in a direction.
func (o paintedBall) paint(d math3d.Vec3) color.NRGBA {
	if o.seamed {
		// It takes the corner of the cube the charts are the sides of to the eye.
		turn := func(a, b float32, degrees float64) (float32, float32) {
			sin, cos := math.Sincos(degrees * math.Pi / 180)
			return a*float32(cos) + b*float32(sin), b*float32(cos) - a*float32(sin)
		}
		d.X, d.Z = turn(d.X, d.Z, -45)
		d.Y, d.Z = turn(d.Y, d.Z, -28.4)
		d.X, d.Z = turn(d.X, d.Z, 17.6)
	}
	return ballPaint(d)
}

func (o paintedBall) write(t *testing.T, path string) {
	t.Helper()
	tex := image.NewNRGBA(image.Rect(0, 0, 3*ballTile, ballRows*ballTile))
	const inner = ballTile - 2*ballGap
	// missing says whether the face at a, b of a side is left out.
	missing := func(side int, a, b float64) bool {
		cell := func(v float64) float64 {
			return 2*(min(max(math.Floor((v+1)/2*ballCells), 0), ballCells-1)+0.5)/ballCells - 1
		}
		return o.hole != nil && o.hole(ballDir(side, cell(a), cell(b)))
	}
	for y := range ballRows * ballTile {
		for x := range 3 * ballTile {
			if y >= 2*ballTile {
				tex.SetNRGBA(x, y, ballBackground)
				continue
			}
			side := x/ballTile + 3*(y/ballTile)
			at := func(x, y float64) (a, b float64) {
				return 2*(x-ballGap)/inner - 1, 1 - 2*(y-ballGap)/inner
			}
			px, py := float64(x%ballTile)+0.5, float64(y%ballTile)+0.5
			a, b := at(px, py)
			c := o.paint(ballDir(side, a, b))
			if o.blank {
				inside := true
				for _, by := range [][2]float64{{0, 0}, {-2, 0}, {2, 0}, {0, -2}, {0, 2}} {
					a, b := at(px+by[0], py+by[1])
					inside = inside && missing(side, a, b)
				}
				if inside {
					c = ballBackground
				}
			}
			tex.SetNRGBA(x, y, c)
		}
	}
	root, node := scene3d.NewNode("main"), scene3d.NewNode("ball")
	_ = root.AddChild(node)
	parts := make([]scenemodel.Part, o.materials)
	shared := &scenemodel.Texture{Name: "paint.png", Image: tex, Mipmaps: true, Sampler: render3d.SamplerOptions{
		MinFilter: gpu.FilterLinear, MagFilter: gpu.FilterLinear, MipmapFilter: gpu.FilterLinear, AddressU: gpu.AddressRepeat, AddressV: gpu.AddressRepeat,
	}}
	for i := range parts {
		parts[i] = scenemodel.Part{MeshID: uint32(i + 1), MaterialID: uint32(i + 1), Material: scenemodel.Material{
			Name: fmt.Sprintf("m%d", i), BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.4 + 0.05*float32(i), BaseColorTexture: shared,
		}}
	}
	index := map[[4]int]uint32{}
	vert := func(pi, side, i, j int) uint32 {
		k := [4]int{pi, side, i, j}
		if v, ok := index[k]; ok {
			return v
		}
		m := &parts[pi].Mesh
		a, b := 2*float64(i)/ballCells-1, 2*float64(j)/ballCells-1
		d := ballDir(side, a, b)
		r := 1 + o.bumps*math.Sin(17*float64(d.X))*math.Sin(13*float64(d.Y)+1)*math.Sin(11*float64(d.Z)+2)
		round := func(v float32) float32 { return float32(math.Round(float64(v)*r*1e5) / 1e5) }
		v := uint32(len(m.Positions))
		m.Positions = append(m.Positions, math3d.Vec3{X: round(d.X), Y: round(d.Y), Z: round(d.Z)})
		m.Normals = append(m.Normals, d)
		m.UVs = append(m.UVs, math3d.Vec2{
			X: float32((float64(side%3*ballTile) + ballGap + (a+1)/2*inner) / (3 * ballTile)),
			Y: float32((float64(side/3*ballTile) + ballGap + (1-b)/2*inner) / (ballRows * ballTile)),
		})
		index[k] = v
		return v
	}
	for side := range ballSides {
		for j := range ballCells {
			for i := range ballCells {
				a, b := 2*(float64(i)+0.5)/ballCells-1, 2*(float64(j)+0.5)/ballCells-1
				d := ballDir(side, a, b)
				if missing(side, a, b) {
					continue
				}
				// The materials are slices of the ball, as an orange has them, turned so that no border runs along a chart's.
				pi := int(math.Floor((math.Atan2(float64(d.X), float64(d.Z))+math.Pi)/(2*math.Pi)*float64(o.materials)+0.3)) % o.materials
				m := &parts[pi].Mesh
				p := [4]uint32{vert(pi, side, i, j), vert(pi, side, i+1, j), vert(pi, side, i+1, j+1), vert(pi, side, i, j+1)}
				m.Indices = append(m.Indices, p[0], p[1], p[2], p[0], p[2], p[3])
			}
		}
	}
	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"ball": node},
		Drawables: []*scenemodel.Drawable{{Node: node, Object: "ball", Parts: parts}},
		Meshes:    o.materials, Materials: o.materials,
	}
	data, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func runKiln(t *testing.T, args ...string) (stdout, stderr string) {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, args...)
	if code != clicore.ExitOK {
		t.Fatalf("kiln %v: exit %d\n%s\n%s", args, code, stdout, stderr)
	}
	return stdout, stderr
}

// modelCounts loads the model at path and counts its vertices, its triangles and the edges only one triangle has once vertices at one place are one, whatever part they are of.
func modelCounts(t *testing.T, path string) (verts, tris, open int) {
	t.Helper()
	sc, ds, err := climesh.LoadMeshInput(path)
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("load %s: %v %v", path, err, ds)
	}
	type place [3]int64
	uses := map[[2]place]int{}
	for _, d := range sc.Built.Drawables {
		wm := d.Node.WorldMatrix()
		for _, p := range d.Parts {
			at := make([]place, len(p.Mesh.Positions))
			for v, pos := range p.Mesh.Positions {
				w := wm.TransformPoint(pos)
				at[v] = place{int64(math.Round(float64(w.X) * 2e4)), int64(math.Round(float64(w.Y) * 2e4)), int64(math.Round(float64(w.Z) * 2e4))}
			}
			verts += len(at)
			scenecore2.ForEachTriangle(p.Mesh, func(i0, i1, i2 int) {
				tris++
				q := [3]place{at[i0], at[i1], at[i2]}
				if q[0] == q[1] || q[1] == q[2] || q[2] == q[0] {
					return
				}
				for k := range 3 {
					e := [2]place{q[k], q[(k+1)%3]}
					if slices.Compare(e[1][:], e[0][:]) < 0 {
						e[0], e[1] = e[1], e[0]
					}
					uses[e]++
				}
			})
		}
	}
	for _, n := range uses {
		if n == 1 {
			open++
		}
	}
	return verts, tris, open
}

// looks renders the model at path from the front.
func looks(t *testing.T, path string, view string) *image.RGBA {
	t.Helper()
	png := path + ".png"
	runKiln(t, "render", path, "-o", png, "-size", "64x64", "-device", "cpu", "-orbit", view, "-look-at", "0,0,0")
	return clitest1.ReadPNG(t, png)
}

// changed is the share of the pixels of a and b that differ by more than a shade, in thousandths. A model fills the scale up to white, where a shade is that much wider.
func changed(a, b *image.RGBA) int {
	n, all := 0, 0
	for i := 0; i+3 < len(a.Pix); i += 4 {
		all++
		for k := range 3 {
			if d := int(a.Pix[i+k]) - int(b.Pix[i+k]); d < -48 || d > 48 {
				n++
				break
			}
		}
	}
	return 1000 * n / all
}

const (
	ballFront = "15,5,3.2"
	// ballCorner looks at the eye of a seamed ball.
	ballCorner = "40,30,2"
)

// TestToolsKeepAFinishedModel runs each tool that works on a finished model on a closed ball with a painted face and parts split by material, and holds it to the vertices, the closed surface and the look the ball had.
func TestToolsKeepAFinishedModel(t *testing.T) {
	for _, c := range []struct {
		name  string
		ball  paintedBall
		steps [][]string
		// verts and tris are the most the result may have, 0 for those of the ball.
		verts, tris int
		// changed is the most of the picture, in thousandths, that may differ; so few triangles as meshdecimate leaves bend the outline, and so close to an eye its rim moves by a part of a pixel.
		changed int
	}{
		{name: "mesh -smooth", ball: paintedBall{materials: 3, bumps: 0.02}, steps: [][]string{{"mesh", "IN", "-smooth", "5", "-o", "OUT"}}, changed: 5},
		{name: "smooth", ball: paintedBall{materials: 3, bumps: 0.02}, steps: [][]string{{"smooth", "IN", "-iterations", "5", "-o", "OUT"}}, changed: 5},
		{name: "mesh -target-tris", ball: paintedBall{materials: 3}, steps: [][]string{{"mesh", "IN", "-target-tris", "1200", "-o", "OUT"}}, tris: 1200, changed: 5},
		{name: "mesh -target-tris with seams in an eye", ball: paintedBall{materials: 3, seamed: true}, steps: [][]string{{"mesh", "IN", "-target-tris", "600", "-o", "OUT"}}, tris: 600, changed: 22},
		{name: "meshdecimate", ball: paintedBall{materials: 3}, steps: [][]string{{"meshdecimate", "IN", "-target-tris", "300", "-o", "OUT"}}, tris: 300, changed: 80},
		{name: "meshdecimate -attr-weight", ball: paintedBall{materials: 3}, steps: [][]string{{"meshdecimate", "IN", "-target-tris", "300", "-attr-weight", "1", "-o", "OUT"}}, tris: 300, changed: 80},
		{name: "atlas -mode rebake", ball: paintedBall{materials: 3}, steps: [][]string{{"atlas", "IN", "-size", "256", "-mode", "rebake", "-o", "OUT"}}, verts: 3600, changed: 5},
		{name: "obj", ball: paintedBall{materials: 3}, steps: [][]string{{"export", "IN", "-o", "OBJ"}, {"convert", "OBJ", "-o", "OUT"}}, changed: 5},
		{name: "budgetfit", ball: paintedBall{materials: 10}, steps: [][]string{{"budgetfit", "IN", "-profile", "small", "-budget-file", "BUDGET", "-out-dir", "DIR"}}, verts: 3600, tris: 3000, changed: 5},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			in, out := filepath.Join(dir, "in.glb"), filepath.Join(dir, "out.glb")
			budget := filepath.Join(dir, "budget.yaml")
			if err := os.WriteFile(budget, []byte("small:\n  maxDrawCalls: 4\n  maxTextureDim: 256\n  maxTriangles: 3000\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			c.ball.write(t, in)
			for _, step := range c.steps {
				args := slices.Clone(step)
				for i, a := range args {
					switch a {
					case "IN":
						args[i] = in
					case "OUT":
						args[i] = out
					case "OBJ":
						args[i] = filepath.Join(dir, "ball.obj")
					case "BUDGET":
						args[i] = budget
					case "DIR":
						args[i], out = dir, filepath.Join(dir, "in.small.glb")
					}
				}
				runKiln(t, args...)
			}
			verts, tris, open := modelCounts(t, in)
			if open != 0 {
				t.Fatalf("the ball has %d open edges as built", open)
			}
			wantVerts, wantTris := c.verts, c.tris
			if wantVerts == 0 {
				wantVerts = verts
			}
			if wantTris == 0 {
				wantTris = tris
			}
			gotVerts, gotTris, gotOpen := modelCounts(t, out)
			view := ballFront
			if c.ball.seamed {
				view = ballCorner
			}
			diff := changed(looks(t, in, view), looks(t, out, view))
			t.Logf("vertices %d -> %d, triangles %d -> %d, open edges %d, %d‰ of the pixels changed", verts, gotVerts, tris, gotTris, gotOpen, diff)
			if gotOpen != 0 {
				t.Errorf("%d open edges, want the ball closed", gotOpen)
			}
			if gotVerts > wantVerts || gotTris > wantTris {
				t.Errorf("%d vertices and %d triangles, want at most %d and %d", gotVerts, gotTris, wantVerts, wantTris)
			}
			if diff > c.changed {
				t.Errorf("%d‰ of the pixels changed, want at most %d", diff, c.changed)
			}
		})
	}
}

// TestSmoothingHoldsThePaint smooths the painted ball, rough and of uneven triangles: its vertices move in and out but keep their places under the paint, and the shading runs on across the borders between its parts.
func TestSmoothingHoldsThePaint(t *testing.T) {
	for _, args := range [][]string{{"mesh", "-smooth", "5"}, {"smooth", "-iterations", "5"}} {
		dir := t.TempDir()
		in, out := filepath.Join(dir, "in.glb"), filepath.Join(dir, "out.glb")
		paintedBall{materials: 3, bumps: 0.02}.write(t, in)
		runKiln(t, append([]string{args[0], in, "-o", out}, args[1:]...)...)
		var meshes [2][]render3d.Mesh
		for i, path := range []string{in, out} {
			sc, ds, err := climesh.LoadMeshInput(path)
			if err != nil || sc == nil || sc.Built == nil {
				t.Fatalf("load %s: %v %v", path, err, ds)
			}
			for _, d := range sc.Built.Drawables {
				for _, p := range d.Parts {
					meshes[i] = append(meshes[i], p.Mesh)
				}
			}
		}
		if len(meshes[0]) != len(meshes[1]) {
			t.Fatalf("%v: %d parts became %d", args, len(meshes[0]), len(meshes[1]))
		}
		var moved, slid, turn float64
		normals := map[[3]int]math3d.Vec3{}
		for i, was := range meshes[0] {
			now := meshes[1][i]
			if len(was.Positions) != len(now.Positions) {
				t.Fatalf("%v: %d vertices became %d", args, len(was.Positions), len(now.Positions))
			}
			for v, p := range was.Positions {
				by, out := now.Positions[v].Sub(p), p.Norm()
				along := by.Sub(out.Scale(by.Dot(out)))
				moved, slid = max(moved, float64(by.Len())), max(slid, float64(along.Len()))
				at := [3]int{int(math.Round(float64(p.X) * 1e4)), int(math.Round(float64(p.Y) * 1e4)), int(math.Round(float64(p.Z) * 1e4))}
				if n, ok := normals[at]; ok {
					turn = max(turn, math.Acos(min(float64(n.Dot(now.Normals[v])), 1))*180/math.Pi)
				}
				normals[at] = now.Normals[v]
			}
		}
		t.Logf("%v: vertices move up to %.4f, along the surface up to %.4f; normals of one place differ by up to %.2f degrees", args, moved, slid, turn)
		if moved < 0.005 {
			t.Errorf("%v: no vertex moves more than %.4f", args, moved)
		}
		if slid > 0.004 {
			t.Errorf("%v: a vertex slides %.4f along the surface", args, slid)
		}
		if turn > 1 {
			t.Errorf("%v: the shading breaks by %.1f degrees between vertices at one place", args, turn)
		}
	}
}

// TestFilledHolesTakeTheColourAround fills holes of the painted ball: one inside a chart, one where three charts meet, one across a border between materials, each with the picture of the missing faces still in the texture and without it. The cap shows the picture, or what is around the hole, and nothing of the rest of the texture.
func TestFilledHolesTakeTheColourAround(t *testing.T) {
	within := func(at math3d.Vec3, r float32) func(math3d.Vec3) bool {
		at = at.Norm()
		return func(d math3d.Vec3) bool { return d.Sub(at).Len() < r }
	}
	for _, c := range []struct {
		name  string
		hole  func(math3d.Vec3) bool
		blank bool
		view  string
		// changed is the most of the picture that may differ from the ball without the hole.
		changed int
	}{
		{name: "in a chart", hole: within(math3d.Vec3{X: 0.05, Y: -0.12, Z: 1}, 0.22), view: ballFront, changed: 12},
		{name: "in a chart without its picture", hole: within(math3d.Vec3{X: 0.05, Y: -0.12, Z: 1}, 0.22), blank: true, view: ballFront, changed: 15},
		{name: "where three charts meet", hole: within(math3d.Vec3{X: 1, Y: 0.9, Z: -1}, 0.2), view: "135,35,3.2", changed: 12},
		{name: "where three charts meet without its picture", hole: within(math3d.Vec3{X: 1, Y: 0.9, Z: -1}, 0.2), blank: true, view: "135,35,3.2", changed: 12},
		{name: "across two materials", hole: within(math3d.Vec3{X: 0.407, Y: -0.3, Z: 0.914}, 0.2), view: "24,-10,3.2", changed: 12},
		{name: "across two materials without its picture", hole: within(math3d.Vec3{X: 0.407, Y: -0.3, Z: 0.914}, 0.2), blank: true, view: "24,-10,3.2", changed: 12},
	} {
		for _, tool := range [][]string{{"cap"}, {"meshclean", "-fill-holes"}} {
			t.Run(c.name+", "+tool[0], func(t *testing.T) {
				dir := t.TempDir()
				whole, in, out := filepath.Join(dir, "whole.glb"), filepath.Join(dir, "in.glb"), filepath.Join(dir, "out.glb")
				paintedBall{materials: 3}.write(t, whole)
				paintedBall{materials: 3, hole: c.hole, blank: c.blank}.write(t, in)
				if _, _, open := modelCounts(t, in); open == 0 {
					t.Fatal("the ball has no hole")
				}
				runKiln(t, append(tool, in, "-o", out)...)
				_, _, open := modelCounts(t, out)
				diff := changed(looks(t, whole, c.view), looks(t, out, c.view))
				t.Logf("open edges %d, %d‰ of the pixels changed", open, diff)
				if open != 0 {
					t.Errorf("%d open edges, want the hole closed", open)
				}
				if diff > c.changed {
					t.Errorf("%d‰ of the pixels changed, want at most %d", diff, c.changed)
				}
			})
		}
	}
}

// TestBakemapsUnwrapsATexturedLowPoly bakes the painted ball onto a decimated copy that has its texture still: the bake replaces the texture, so -unwrap-uv may replace the UVs, the charts fill the atlas, and a warning that they do not never advises the flag that was given.
func TestBakemapsUnwrapsATexturedLowPoly(t *testing.T) {
	dir := t.TempDir()
	in, low, out := filepath.Join(dir, "in.glb"), filepath.Join(dir, "low.glb"), filepath.Join(dir, "out.glb")
	paintedBall{materials: 3}.write(t, in)
	runKiln(t, "mesh", in, "-target-tris", "1200", "-o", low)
	for _, args := range [][]string{{"-low", low, "-unwrap-uv"}, {"-target-tris", "1200"}} {
		stdout, _ := runKiln(t, append([]string{"bakemaps", in, "-json", "-size", "256", "-o", out}, args...)...)
		var doc clibakemaps.BakemapsResult
		clitest1.DecodeOne(t, stdout, &doc)
		diff := changed(looks(t, in, ballFront), looks(t, out, ballFront))
		t.Logf("%v: UV coverage %.3f, hit rate %.3f, %d‰ of the pixels changed", args, doc.UVCoverage, doc.RayHitRate, diff)
		if doc.UVCoverage < 0.36 {
			t.Errorf("%v: the charts cover %.0f%% of the atlas, want 36%% or more", args, 100*doc.UVCoverage)
		}
		if diff > 5 {
			t.Errorf("%v: %d‰ of the pixels changed, want at most 5", args, diff)
		}
	}
	for _, unwrapped := range []bool{false, true} {
		d := clibakemaps.LowUVCoverage(0.1, low, 256, 0, unwrapped)
		if d.Code != diag.CodeBakeUVCoverageLow || strings.Contains(d.Fix, "with -unwrap-uv") == unwrapped {
			t.Errorf("fix after -unwrap-uv=%v: %q", unwrapped, d.Fix)
		}
	}
}

package cli

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/fbx/scenefbx"
)

func mdefcliWriteGLB(t *testing.T, path, name string, pos []math3d.Vec3, idx []uint32, anims func(*scene3d.Node) []scenemodel.GLBAnimation) {
	t.Helper()
	nrm := make([]math3d.Vec3, len(pos))
	for i, p := range pos {
		nrm[i] = p.Norm()
	}
	root := scene3d.NewNode("root")
	node := scene3d.NewNode(name)
	_ = root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{name: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: name,
			Parts: []scenemodel.Part{{
				Mesh:     render3d.Mesh{Positions: pos, Normals: nrm, Indices: idx},
				Material: scenemodel.Material{Name: "clay", BaseColor: math3d.Vec4{X: 0.7, Y: 0.6, Z: 0.5, W: 1}, Roughness: 0.6},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	var a []scenemodel.GLBAnimation
	if anims != nil {
		a = anims(node)
	}
	glb, _, err := sceneexportglb.ExportGLB(built, a)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatal(err)
	}
}

func mdefcliSphere(r float64, rings, segs int) ([]math3d.Vec3, []uint32) {
	var pos []math3d.Vec3
	for i := 0; i <= rings; i++ {
		th := math.Pi * float64(i) / float64(rings)
		for j := 0; j <= segs; j++ {
			ph := 2 * math.Pi * float64(j) / float64(segs)
			pos = append(pos, math3d.Vec3{X: float32(r * math.Sin(th) * math.Cos(ph)), Y: float32(r * math.Cos(th)), Z: float32(r * math.Sin(th) * math.Sin(ph))})
		}
	}
	var idx []uint32
	for i := range rings {
		for j := range segs {
			a := uint32(i*(segs+1) + j)
			b := a + uint32(segs+1)
			idx = append(idx, a, b, a+1, a+1, b, b+1)
		}
	}
	return pos, idx
}

// mdefcliBox is the cube [-1, 1]^3 with 2x2 quads per face, moved by f.
func mdefcliBox(f func([3]float64) [3]float64) ([]math3d.Vec3, []uint32) {
	const k = 2
	var pos []math3d.Vec3
	var idx []uint32
	for axis := range 3 {
		for _, sgn := range []float64{-1, 1} {
			b, c := (axis+1)%3, (axis+2)%3
			base := uint32(len(pos))
			for i := 0; i <= k; i++ {
				for j := 0; j <= k; j++ {
					var p [3]float64
					p[axis], p[b], p[c] = sgn, -1+2*float64(i)/k, -1+2*float64(j)/k
					if f != nil {
						p = f(p)
					}
					pos = append(pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
				}
			}
			for i := range k {
				for j := range k {
					a := base + uint32(i*(k+1)+j)
					bb := a + k + 1
					if sgn > 0 {
						idx = append(idx, a, bb, bb+1, a, bb+1, a+1)
					} else {
						idx = append(idx, a, bb+1, bb, a, a+1, bb+1)
					}
				}
			}
		}
	}
	return pos, idx
}

func mdefcliRun(t *testing.T, args ...string) (int, meshdeformResult, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(append([]string{"meshdeform"}, args...), nil, &stdout, &stderr)
	var doc meshdeformResult
	if strings.Contains(strings.Join(args, " "), "-json") {
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
		}
	}
	return code, doc, stderr.String()
}

func mdefcliPositions(t *testing.T, path string) []math3d.Vec3 {
	t.Helper()
	sc, _, err := loadMeshInput(path)
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("load %s: %v", path, err)
	}
	var out []math3d.Vec3
	for _, d := range sc.Built.Drawables {
		wm := d.Node.WorldMatrix()
		for _, p := range d.Parts {
			for _, v := range p.Mesh.Positions {
				out = append(out, wm.TransformPoint(v))
			}
		}
	}
	return out
}

func TestMeshDeformCLI(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "ball.glb")
	sp, si := mdefcliSphere(0.8, 12, 16)
	mdefcliWriteGLB(t, target, "ball", sp, si, nil)
	rest := filepath.Join(dir, "cage.glb")
	bp, bi := mdefcliBox(nil)
	mdefcliWriteGLB(t, rest, "cage", bp, bi, nil)
	affine := func(p [3]float64) [3]float64 {
		return [3]float64{1.5*p[0] + 0.2*p[1] + 0.3, 0.8 * p[1], p[2] + 0.1*p[0] - 0.2}
	}
	deformed := filepath.Join(dir, "cage-deformed.glb")
	dp, _ := mdefcliBox(affine)
	mdefcliWriteGLB(t, deformed, "cage", dp, bi, nil)

	out := filepath.Join(dir, "out.glb")
	code, doc, stderr := mdefcliRun(t, target, "-cage", rest, "-deformed", deformed, "-o", out, "-json")
	if code != ExitOK || !doc.OK || doc.File != out || doc.Bind != "mvc" || !doc.CageClosed || doc.CageTriangles != 48 || doc.CageVertices != 26 || doc.VerticesMoved == 0 || doc.VerticesOutside != 0 {
		t.Fatalf("exit %d stderr=%s doc=%+v", code, stderr, doc)
	}
	before := mdefcliPositions(t, target)
	after := mdefcliPositions(t, out)
	if len(after) != len(before) {
		t.Fatalf("vertex count %d -> %d", len(before), len(after))
	}
	for i := range before {
		w := affine([3]float64{float64(before[i].X), float64(before[i].Y), float64(before[i].Z)})
		if d := after[i].Sub(math3d.Vec3{X: float32(w[0]), Y: float32(w[1]), Z: float32(w[2])}).Len(); d > 1e-5 {
			t.Fatalf("vertex %d off the affine map by %g", i, d)
		}
	}

	// The same run is byte-identical.
	out2 := filepath.Join(dir, "out2.glb")
	if code, _, stderr := mdefcliRun(t, target, "-cage", rest, "-deformed", deformed, "-o", out2); code != ExitOK {
		t.Fatalf("second run exit %d: %s", code, stderr)
	}
	a, _ := os.ReadFile(out)
	b, _ := os.ReadFile(out2)
	if !bytes.Equal(a, b) {
		t.Fatal("output differs between identical runs")
	}

	// A larger target pokes out of the cage, which the report counts and warns about.
	big := filepath.Join(dir, "big.glb")
	gp, gi := mdefcliSphere(1.4, 8, 12)
	mdefcliWriteGLB(t, big, "big", gp, gi, nil)
	code, doc, _ = mdefcliRun(t, big, "-cage", rest, "-deformed", deformed, "-o", filepath.Join(dir, "big.obj"), "-json")
	if code != ExitOK || doc.VerticesOutside == 0 || len(doc.Warnings) == 0 {
		t.Fatalf("outside: exit %d doc %+v", code, doc)
	}
}

func TestMeshDeformCLIAnim(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "ball.glb")
	sp, si := mdefcliSphere(0.8, 8, 12)
	mdefcliWriteGLB(t, target, "ball", sp, si, nil)
	cage := filepath.Join(dir, "cage-anim.glb")
	bp, bi := mdefcliBox(nil)
	mdefcliWriteGLB(t, cage, "cage", bp, bi, func(n *scene3d.Node) []scenemodel.GLBAnimation {
		return []scenemodel.GLBAnimation{{
			Name:     "lift",
			Times:    []float32{0, 1},
			Channels: []scenemodel.GLBChannel{{Node: n, Path: scenemodel.GLBPathTranslation, Translations: []math3d.Vec3{{}, {Y: 2}}}},
		}}
	})

	out := filepath.Join(dir, "anim.glb")
	code, doc, stderr := mdefcliRun(t, target, "-cage", cage, "-anim", "-fps", "4", "-o", out, "-json")
	if code != ExitOK || !doc.Animated || doc.Clip != "lift" || doc.Frames != 5 || doc.MorphTargets != 5 || doc.FPS != 4 || doc.CageMoved != 26 {
		t.Fatalf("exit %d stderr=%s doc=%+v", code, stderr, doc)
	}
	sc, _, err := loadMeshInput(out)
	if err != nil {
		t.Fatal(err)
	}
	d := sc.Built.Drawables[0]
	targets := d.MorphTargets(0)
	if len(targets) != 5 {
		t.Fatalf("morph targets %d", len(targets))
	}
	for f, mt := range targets {
		want := 2 * float32(f) / 4
		for i, dp := range mt.Positions {
			if math.Abs(float64(dp.Y-want)) > 1e-5 || math.Abs(float64(dp.X)) > 1e-5 || math.Abs(float64(dp.Z)) > 1e-5 {
				t.Fatalf("frame %d vertex %d delta %v, want y %v", f, i, dp, want)
			}
		}
	}
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	if len(clips) != 1 || clips[0].Animation.Name != "lift" {
		t.Fatalf("clips %+v", clips)
	}

	// The output carries morph targets, so baking onto it again is refused.
	if code, _, _ := mdefcliRun(t, out, "-cage", cage, "-anim", "-o", filepath.Join(dir, "again.glb")); code != ExitUsage {
		t.Fatalf("rebake onto morph targets: exit %d", code)
	}
}

func TestMeshDeformCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "ball.glb")
	sp, si := mdefcliSphere(0.8, 6, 8)
	mdefcliWriteGLB(t, target, "ball", sp, si, nil)
	rest := filepath.Join(dir, "cage.glb")
	bp, bi := mdefcliBox(nil)
	mdefcliWriteGLB(t, rest, "cage", bp, bi, nil)
	other := filepath.Join(dir, "other.glb")
	mdefcliWriteGLB(t, other, "cage", sp, si, nil)
	open := filepath.Join(dir, "open.glb")
	mdefcliWriteGLB(t, open, "cage", bp, bi[24:], nil)
	out := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{},
		{target, target},
		{target, "-deformed", rest, "-o", out},
		{target, "-cage", rest, "-o", out},
		{target, "-cage", rest, "-deformed", rest, "-anim", "-o", out},
		{target, "-cage", rest, "-deformed", rest, "-fps", "10", "-o", out},
		{target, "-cage", rest, "-anim", "-fps", "0", "-o", out},
		{target, "-cage", rest, "-anim", "-o", filepath.Join(dir, "out.obj")},
		{target, "-cage", rest, "-anim", "-o", out},
		{target, "-cage", rest, "-deformed", other, "-o", out},
		{target, "-cage", rest, "-deformed", rest, "-bind", "harmonic", "-o", out},
		{target, "-cage", rest, "-deformed", rest, "-strength", "1.5", "-o", out},
		{target, "-cage", rest, "-deformed", rest, "-vgroup", "bone:x", "-o", out},
		{target, "-cage", rest, "-deformed", rest, "-vgroup", "joint:Spine", "-o", out},
		{target, "-cage", filepath.Join(dir, "missing.glb"), "-deformed", rest, "-o", out},
		{target, "-cage", rest, "-deformed", rest, "-o", filepath.Join(dir, "out.txt")},
	}
	for _, args := range cases {
		if code, _, stderr := mdefcliRun(t, args...); code != ExitUsage {
			t.Fatalf("args %v: exit %d, want ExitUsage; stderr=%s", args, code, stderr)
		}
	}

	// An open cage binds with a warning.
	code, doc, stderr := mdefcliRun(t, target, "-cage", open, "-deformed", open, "-o", out, "-json")
	if code != ExitOK || doc.CageClosed || len(doc.Warnings) == 0 || !strings.Contains(doc.Warnings[0], "open") {
		t.Fatalf("open cage: exit %d stderr=%s doc=%+v", code, stderr, doc)
	}
}

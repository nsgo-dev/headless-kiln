package clitests11

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func runSurfaceDeform(t *testing.T, args ...string) clitintmask.SurfaceDeformResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run(append([]string{"surfacedeform"}, append(args, "-json")...), nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("surfacedeform %v exit=%d stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
	}
	var res clitintmask.SurfaceDeformResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
	}
	return res
}

// sdefFixture writes a body sphere of radius 1, a shell of radius 1.1 and, with extra, a far quad on the shell file.
func sdefFixture(t *testing.T, dir string, extra bool) (body, shell string, shellMeshes []render3d.Mesh) {
	t.Helper()
	body = filepath.Join(dir, "body.glb")
	shell = filepath.Join(dir, "shell.glb")
	clitest3.SdefWriteGLB(t, body, []render3d.Mesh{clitest3.SdefSphere(1, 12, 16, clitest3.SdefIdentity)}, nil, nil)
	shellMeshes = []render3d.Mesh{clitest3.SdefSphere(1.1, 7, 10, clitest3.SdefIdentity)}
	if extra {
		shellMeshes = append(shellMeshes, render3d.Mesh{
			Positions: []math3d.Vec3{{X: 5}, {X: 6}, {X: 6, Y: 1}, {X: 5, Y: 1}},
			Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}},
			UVs:       []math3d.Vec2{{}, {X: 1}, {X: 1, Y: 1}, {Y: 1}},
			Indices:   []uint32{0, 1, 2, 0, 2, 3},
		})
	}
	clitest3.SdefWriteGLB(t, shell, shellMeshes, nil, nil)
	return body, shell, shellMeshes
}

func TestSurfaceDeformIdenticalTargetKeepsMesh(t *testing.T) {
	dir := t.TempDir()
	body, shell, meshes := sdefFixture(t, dir, false)
	out := filepath.Join(dir, "out.glb")
	res := runSurfaceDeform(t, shell, "-target", body, "-target-deformed", body, "-o", out)
	if res.Vertices != len(meshes[0].Positions) || res.BoundVertices != res.Vertices || res.UnboundVertices != 0 {
		t.Fatalf("report %+v, want every vertex bound", res.SurfaceDeformReport)
	}
	if res.MaxDisplacement > 1e-6 {
		t.Fatalf("max displacement %v, want 0", res.MaxDisplacement)
	}
	got := clitest3.SdefLoadParts(t, out)[0].Parts[0].Mesh
	for i, p := range got.Positions {
		if d := clitest3.SdefDist(p, meshes[0].Positions[i]); d > 1e-6 {
			t.Fatalf("vertex %d moved %v", i, d)
		}
		if d := clitest3.SdefDist(got.Normals[i], meshes[0].Normals[i]); d > 1e-5 {
			t.Fatalf("normal %d turned %v", i, d)
		}
	}
}

func TestSurfaceDeformFollowsSimilarityTransform(t *testing.T) {
	dir := t.TempDir()
	body, shell, meshes := sdefFixture(t, dir, false)
	tr := math3d.Vec3{X: 0.3, Y: -0.2, Z: 0.5}
	xf := func(p math3d.Vec3) math3d.Vec3 { return p.Scale(1.5).Add(tr) }
	moved := filepath.Join(dir, "moved.glb")
	clitest3.SdefWriteGLB(t, moved, []render3d.Mesh{clitest3.SdefSphere(1, 12, 16, xf)}, nil, nil)
	out := filepath.Join(dir, "out.glb")
	res := runSurfaceDeform(t, shell, "-target", body, "-target-deformed", moved, "-o", out)
	got := clitest3.SdefLoadParts(t, out)[0].Parts[0].Mesh
	for i, p := range got.Positions {
		if d := clitest3.SdefDist(p, xf(meshes[0].Positions[i])); d > 1e-4 {
			t.Fatalf("vertex %d at %v, want %v (off %v)", i, p, xf(meshes[0].Positions[i]), d)
		}
		if d := clitest3.SdefDist(got.Normals[i], meshes[0].Normals[i]); d > 1e-4 {
			t.Fatalf("normal %d turned %v under a uniform scale", i, d)
		}
		if got.UVs[i] != meshes[0].UVs[i] {
			t.Fatalf("uv %d changed", i)
		}
	}
	if want := 1.1*0.5 + float64(tr.Len()); res.MaxDisplacement > want+1e-3 || res.MaxDisplacement < 0.3 {
		t.Fatalf("max displacement %v, want at most %v", res.MaxDisplacement, want)
	}
}

func TestSurfaceDeformWritesTargetMorphs(t *testing.T) {
	dir := t.TempDir()
	body := filepath.Join(dir, "body.glb")
	shell := filepath.Join(dir, "shell.glb")
	bm := clitest3.SdefSphere(1, 12, 16, clitest3.SdefIdentity)
	inflate := scenemodel.MorphTarget{Name: "inflate", Positions: make([]math3d.Vec3, len(bm.Positions))}
	for i, n := range bm.Normals {
		inflate.Positions[i] = n.Scale(0.2)
	}
	clitest3.SdefWriteGLB(t, body, []render3d.Mesh{bm}, []scenemodel.MorphTarget{inflate}, nil)
	sm := clitest3.SdefSphere(1.1, 7, 10, clitest3.SdefIdentity)
	clitest3.SdefWriteGLB(t, shell, []render3d.Mesh{sm}, nil, nil)

	out := filepath.Join(dir, "out.glb")
	res := runSurfaceDeform(t, shell, "-target", body, "-morphs", "-o", out)
	if len(res.Morphs) != 1 || res.Morphs[0].Name != "inflate" || res.Morphs[0].Vertices != len(sm.Positions) {
		t.Fatalf("morphs %+v, want inflate on every vertex", res.Morphs)
	}
	d := clitest3.SdefLoadParts(t, out)[0]
	if names := d.MorphTargetNames(); len(names) != 1 || names[0] != "inflate" {
		t.Fatalf("morph names %v", names)
	}
	mt := d.MorphTargets(0)[0]
	for i, p := range d.Parts[0].Mesh.Positions {
		q := p.Add(mt.Positions[i])
		r := float64(q.Len())
		// The body inflates to radius 1.2, so the shell's offset scales to 1.1 * 1.2.
		if r < 1.2+0.05 || math.Abs(r-1.32) > 0.02 {
			t.Fatalf("vertex %d inflates to radius %v, want about 1.32 and outside the body's 1.2", i, r)
		}
		if dir := mt.Positions[i].Norm(); float64(p.Len()) > 1e-3 && dir.Dot(p.Norm()) < 0.99 {
			t.Fatalf("vertex %d delta %v is not radial", i, mt.Positions[i])
		}
	}

	// A target without morph targets is an error.
	plain := filepath.Join(dir, "plain.glb")
	clitest3.SdefWriteGLB(t, plain, []render3d.Mesh{bm}, nil, nil)
	if code, _, stderr := clitest1.RunCapture(t, "surfacedeform", shell, "-target", plain, "-morphs", "-o", out); code == clicore.ExitOK || !strings.Contains(stderr, "no morph targets") {
		t.Fatalf("morphs without targets: exit %d stderr %s", code, stderr)
	}
}

func TestSurfaceDeformBindMaxDistLeavesFarVerticesUnbound(t *testing.T) {
	dir := t.TempDir()
	body, shell, meshes := sdefFixture(t, dir, true)
	moved := filepath.Join(dir, "moved.glb")
	clitest3.SdefWriteGLB(t, moved, []render3d.Mesh{clitest3.SdefSphere(1, 12, 16, func(p math3d.Vec3) math3d.Vec3 { return p.Scale(1.3) })}, nil, nil)
	out := filepath.Join(dir, "out.glb")
	res := runSurfaceDeform(t, shell, "-target", body, "-target-deformed", moved, "-bind-max-dist", "0.5", "-o", out)
	if res.UnboundVertices != 4 || res.BoundVertices != len(meshes[0].Positions) {
		t.Fatalf("report %+v, want the quad's 4 vertices unbound", res.SurfaceDeformReport)
	}
	ds := clitest3.SdefLoadParts(t, out)
	for i, p := range ds[1].Parts[0].Mesh.Positions {
		if p != meshes[1].Positions[i] {
			t.Fatalf("unbound vertex %d moved to %v", i, p)
		}
	}
	if p := ds[0].Parts[0].Mesh.Positions[len(meshes[0].Positions)/2]; p.Len() < 1.4 {
		t.Fatalf("bound vertex stayed at radius %v", p.Len())
	}
}

func TestSurfaceDeformClipBakesFrames(t *testing.T) {
	dir := t.TempDir()
	body := filepath.Join(dir, "body.glb")
	shell := filepath.Join(dir, "shell.glb")
	clitest3.SdefWriteGLB(t, body, []render3d.Mesh{clitest3.SdefSphere(1, 12, 16, clitest3.SdefIdentity)}, nil, func(n *scene3d.Node) []scenemodel.GLBAnimation {
		return []scenemodel.GLBAnimation{{Name: "slide", Times: []float32{0, 0.1}, Channels: []scenemodel.GLBChannel{{
			Node: n, NodeName: n.Name, Path: scenemodel.GLBPathTranslation, Translations: []math3d.Vec3{{}, {X: 1}},
		}}}}
	})
	sm := clitest3.SdefSphere(1.1, 7, 10, clitest3.SdefIdentity)
	clitest3.SdefWriteGLB(t, shell, []render3d.Mesh{sm}, nil, nil)
	out := filepath.Join(dir, "out.glb")
	res := runSurfaceDeform(t, shell, "-target", body, "-clip", "slide", "-fps", "20", "-o", out)
	if res.Frames != 3 || len(res.Morphs) != 3 || res.Morphs[2].Name != "slide_002" {
		t.Fatalf("frames %d morphs %+v, want 3 frames", res.Frames, res.Morphs)
	}
	d := clitest3.SdefLoadParts(t, out)[0]
	ts := d.MorphTargets(0)
	for f, want := range []float32{0, 0.5, 1} {
		for i, dp := range ts[f].Positions {
			if math.Abs(float64(dp.X-want)) > 1e-4 || math.Abs(float64(dp.Y)) > 1e-4 || math.Abs(float64(dp.Z)) > 1e-4 {
				t.Fatalf("frame %d vertex %d delta %v, want (%v, 0, 0)", f, i, dp, want)
			}
		}
	}
	clips, _ := scenefbx.ModelClips(func() *scenemodel.Built {
		sc, _, _ := climesh.LoadMeshInput(out)
		return sc.Built
	}(), 30)
	found := false
	for _, c := range clips {
		found = found || c.Animation.Name == "slide"
	}
	if !found {
		t.Fatal("output has no slide clip playing the frames")
	}
}

func TestSurfaceDeformDeterministic(t *testing.T) {
	dir := t.TempDir()
	body, shell, _ := sdefFixture(t, dir, true)
	moved := filepath.Join(dir, "moved.glb")
	clitest3.SdefWriteGLB(t, moved, []render3d.Mesh{clitest3.SdefSphere(1, 12, 16, func(p math3d.Vec3) math3d.Vec3 { return math3d.Vec3{X: p.X * 1.2, Y: p.Y, Z: p.Z * 0.9} })}, nil, nil)
	var outs [2][]byte
	for i := range outs {
		out := filepath.Join(dir, "out"+string(rune('a'+i))+".glb")
		runSurfaceDeform(t, shell, "-target", body, "-target-deformed", moved, "-o", out)
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		outs[i] = data
	}
	if !bytes.Equal(outs[0], outs[1]) {
		t.Fatal("two runs wrote different bytes")
	}
}

func TestSurfaceDeformUsageErrors(t *testing.T) {
	dir := t.TempDir()
	body, shell, _ := sdefFixture(t, dir, false)
	other := filepath.Join(dir, "other.glb")
	clitest3.SdefWriteGLB(t, other, []render3d.Mesh{clitest3.SdefSphere(1, 10, 16, clitest3.SdefIdentity)}, nil, nil)
	out := filepath.Join(dir, "out.glb")
	for _, tc := range []struct {
		args []string
		code int
		msg  string
	}{
		{[]string{shell, "-target", body, "-target-deformed", other, "-o", out}, clicore.ExitFailed, "vertex counts must match"},
		{[]string{shell, "-target", body, "-o", out}, clicore.ExitUsage, "exactly one of"},
		{[]string{shell, "-target", body, "-morphs", "-clip", "x", "-o", out}, clicore.ExitUsage, "exactly one of"},
		{[]string{shell, "-target-deformed", body, "-o", out}, clicore.ExitUsage, "-target"},
		{[]string{shell, "-target", body, "-morphs", "-falloff", "0"}, clicore.ExitUsage, "-falloff"},
		{[]string{shell, "-target", body, "-morphs", "-bind-max-dist", "-1"}, clicore.ExitUsage, "-bind-max-dist"},
		{[]string{shell, "-target", body, "-morphs", "-o", "out.obj"}, clicore.ExitUsage, ".glb"},
	} {
		code, _, stderr := clitest1.RunCapture(t, append([]string{"surfacedeform"}, tc.args...)...)
		if code != tc.code || !strings.Contains(stderr, tc.msg) {
			t.Errorf("%v: exit %d stderr %q, want exit %d containing %q", tc.args, code, stderr, tc.code, tc.msg)
		}
	}
}

func TestSurfaceDeformMorphsPadsExistingClipWeights(t *testing.T) {
	dir := t.TempDir()
	body := filepath.Join(dir, "body.glb")
	shell := filepath.Join(dir, "shell.glb")
	bm := clitest3.SdefSphere(1, 12, 16, clitest3.SdefIdentity)
	inflate := scenemodel.MorphTarget{Name: "inflate", Positions: make([]math3d.Vec3, len(bm.Positions))}
	for i, n := range bm.Normals {
		inflate.Positions[i] = n.Scale(0.2)
	}
	clitest3.SdefWriteGLB(t, body, []render3d.Mesh{bm}, []scenemodel.MorphTarget{inflate}, nil)
	// The shell's own clip animates its one existing morph target.
	sm := clitest3.SdefSphere(1.1, 7, 10, clitest3.SdefIdentity)
	keep := scenemodel.MorphTarget{Name: "keep", Positions: make([]math3d.Vec3, len(sm.Positions))}
	for i := range keep.Positions {
		keep.Positions[i] = math3d.Vec3{Z: 0.3}
	}
	clitest3.SdefWriteGLB(t, shell, []render3d.Mesh{sm}, []scenemodel.MorphTarget{keep}, clitest3.PulseClip)

	out := filepath.Join(dir, "out.glb")
	runSurfaceDeform(t, shell, "-target", body, "-morphs", "-o", out)
	if names := clitest3.SdefLoadParts(t, out)[0].MorphTargetNames(); len(names) != 2 || names[0] != "keep" || names[1] != "inflate" {
		t.Fatalf("morph names %v", names)
	}
	w := clitest3.ClipWeights(t, out, "pulse")
	if last := w[len(w)-1]; len(last) != 2 || last[0] != 1 || last[1] != 0 {
		t.Fatalf("pulse weights end at %v, want [1 0]", last)
	}
}

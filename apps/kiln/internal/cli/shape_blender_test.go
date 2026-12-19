package cli

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/fbx/scenefbx"
)

func runShape(t *testing.T, args ...string) shapeResult {
	t.Helper()
	code, stdout, stderr := runCapture(t, append([]string{"shape"}, append(args, "-json")...)...)
	if code != ExitOK {
		t.Fatalf("shape %v exit=%d stderr=%s stdout=%s", args, code, stderr, stdout)
	}
	var res shapeResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout)
	}
	return res
}

// pulseClip is a clip that drives the first drawable's single morph target from 0 to 1.
func pulseClip(n *scene3d.Node) []scenemodel.GLBAnimation {
	return []scenemodel.GLBAnimation{{
		Name:     "pulse",
		Times:    []float32{0, 1},
		Channels: []scenemodel.GLBChannel{{Node: n, Path: scenemodel.GLBPathWeights, Weights: [][]float32{{0}, {1}}}},
	}}
}

// clipWeights returns the keys of the weights channel of clip in the model at path.
func clipWeights(t *testing.T, path, clip string) [][]float32 {
	t.Helper()
	sc, _, err := loadMeshInput(path)
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("load %s: %v", path, err)
	}
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		if mc.Animation.Name != clip {
			continue
		}
		for _, ch := range mc.Animation.Channels {
			if ch.Path == scenemodel.GLBPathWeights {
				return ch.Weights
			}
		}
	}
	t.Fatalf("%s has no weights channel in clip %q", path, clip)
	return nil
}

func morphByName(t *testing.T, d *scenemodel.Drawable, name string) scenemodel.MorphTarget {
	t.Helper()
	i := d.MorphTargetIndex(name)
	if i < 0 {
		t.Fatalf("no morph target %q in %v", name, d.MorphTargetNames())
	}
	return d.MorphTargets(0)[i]
}

func TestShapeJoinReproducesSources(t *testing.T) {
	dir := t.TempDir()
	base := sdefSphere(1, 8, 12, sdefIdentity)
	inflate := scenemodel.MorphTarget{Name: "inflate", Positions: make([]math3d.Vec3, len(base.Positions))}
	for i, n := range base.Normals {
		inflate.Positions[i] = n.Scale(0.1)
	}
	basePath := filepath.Join(dir, "base.glb")
	sdefWriteGLB(t, basePath, []render3d.Mesh{base}, []scenemodel.MorphTarget{inflate}, pulseClip)

	tallF := func(p math3d.Vec3) math3d.Vec3 { return math3d.Vec3{X: p.X, Y: 1.5 * p.Y, Z: p.Z} }
	waveF := func(p math3d.Vec3) math3d.Vec3 {
		return p.Add(math3d.Vec3{X: 0.05 * float32(math.Sin(3*float64(p.Y)))})
	}
	tall, wave := sdefSphere(1, 8, 12, tallF), sdefSphere(1, 8, 12, waveF)
	tallPath, wavePath := filepath.Join(dir, "a.glb"), filepath.Join(dir, "b.glb")
	sdefWriteGLB(t, tallPath, []render3d.Mesh{tall}, nil, nil)
	sdefWriteGLB(t, wavePath, []render3d.Mesh{wave}, nil, nil)

	out := filepath.Join(dir, "joined.glb")
	res := runShape(t, "join", "-from", tallPath, "-from", wavePath, "-names", "tall,wave", "-normals", "-o", out, basePath)
	if res.Join == nil || len(res.Join.Shapes) != 2 || res.Join.Shapes[0].Name != "tall" || res.Join.Shapes[0].Vertices == 0 {
		t.Fatalf("join report %+v", res.Join)
	}
	d := sdefLoadParts(t, out)[0]
	if got := d.MorphTargetNames(); !slices.Equal(got, []string{"inflate", "tall", "wave"}) {
		t.Fatalf("names %v", got)
	}
	for name, want := range map[string]render3d.Mesh{"tall": tall, "wave": wave} {
		mt := morphByName(t, d, name)
		if len(mt.Normals) != len(mt.Positions) {
			t.Fatalf("%s has no normal deltas", name)
		}
		for i, p := range d.Parts[0].Mesh.Positions {
			if e := sdefDist(p.Add(mt.Positions[i]), want.Positions[i]); e > 1e-6 {
				t.Fatalf("%s vertex %d at weight 1 is %v from the source", name, i, e)
			}
		}
	}
	// The existing clip keeps driving inflate and holds the joined shapes at 0.
	w := clipWeights(t, out, "pulse")
	if last := w[len(w)-1]; !slices.Equal(last, []float32{1, 0, 0}) {
		t.Fatalf("pulse weights end at %v, want [1 0 0]", last)
	}

	// Without -names a shape is named after its file, and the default output is deterministic.
	out2 := filepath.Join(dir, "joined2.glb")
	out3 := filepath.Join(dir, "joined3.glb")
	runShape(t, "join", "-from", tallPath, "-o", out2, basePath)
	runShape(t, "join", "-from", tallPath, "-o", out3, basePath)
	if names := sdefLoadParts(t, out2)[0].MorphTargetNames(); !slices.Equal(names, []string{"inflate", "a"}) {
		t.Fatalf("default names %v", names)
	}
	b2, _ := os.ReadFile(out2)
	b3, _ := os.ReadFile(out3)
	if !bytes.Equal(b2, b3) {
		t.Fatal("join is not deterministic")
	}
}

func TestShapeJoinMatchPosition(t *testing.T) {
	dir := t.TempDir()
	base := sdefSphere(1, 8, 12, sdefIdentity)
	basePath := filepath.Join(dir, "base.glb")
	sdefWriteGLB(t, basePath, []render3d.Mesh{base}, nil, nil)

	// The source is the base nudged outward with its vertices in reverse order.
	nudge := func(p math3d.Vec3) math3d.Vec3 { return p.Scale(1 + 4e-5) }
	src := sdefSphere(1, 8, 12, nudge)
	slices.Reverse(src.Positions)
	slices.Reverse(src.Normals)
	slices.Reverse(src.UVs)
	for i := range src.Indices {
		src.Indices[i] = uint32(len(src.Positions)-1) - src.Indices[i]
	}
	srcPath := filepath.Join(dir, "src.glb")
	sdefWriteGLB(t, srcPath, []render3d.Mesh{src}, nil, nil)

	out := filepath.Join(dir, "out.glb")
	res := runShape(t, "join", "-from", srcPath, "-names", "puff", "-match", "position", "-o", out, basePath)
	if res.Join.Match != "position" || res.Join.Shapes[0].MaxMatchDist <= 0 {
		t.Fatalf("join report %+v", res.Join)
	}
	d := sdefLoadParts(t, out)[0]
	mt := morphByName(t, d, "puff")
	for i, p := range d.Parts[0].Mesh.Positions {
		if e := sdefDist(p.Add(mt.Positions[i]), nudge(p)); e > 1e-6 {
			t.Fatalf("vertex %d at weight 1 is %v from the source", i, e)
		}
	}

	// A different topology needs -match position, and position matching a tolerance that holds.
	dense := filepath.Join(dir, "dense.glb")
	sdefWriteGLB(t, dense, []render3d.Mesh{sdefSphere(1.2, 10, 14, sdefIdentity)}, nil, nil)
	for _, args := range [][]string{
		{"shape", "join", "-from", dense, "-o", out, basePath},
		{"shape", "join", "-from", dense, "-match", "position", "-tolerance", "0.01", "-o", out, basePath},
	} {
		if code, _, stderr := runCapture(t, args...); code != ExitUsage {
			t.Errorf("kiln %s: exit %d, want usage; stderr %s", strings.Join(args, " "), code, stderr)
		}
	}
}

func TestShapeTransferAcrossTopologies(t *testing.T) {
	dir := t.TempDir()
	coarse := sdefSphere(1, 10, 14, sdefIdentity)
	inflate := scenemodel.MorphTarget{Name: "inflate", Positions: make([]math3d.Vec3, len(coarse.Positions))}
	stretch := scenemodel.MorphTarget{Name: "stretch", Positions: make([]math3d.Vec3, len(coarse.Positions))}
	other := scenemodel.MorphTarget{Name: "other", Positions: make([]math3d.Vec3, len(coarse.Positions))}
	for i, p := range coarse.Positions {
		inflate.Positions[i] = p.Scale(0.2)
		stretch.Positions[i] = math3d.Vec3{Y: 0.5 * p.Y}
		other.Positions[i] = math3d.Vec3{X: 0.1}
	}
	srcPath := filepath.Join(dir, "src.glb")
	sdefWriteGLB(t, srcPath, []render3d.Mesh{coarse}, []scenemodel.MorphTarget{inflate, stretch, other}, nil)

	dense := sdefSphere(1, 24, 32, sdefIdentity)
	keep := scenemodel.MorphTarget{Name: "keep", Positions: make([]math3d.Vec3, len(dense.Positions))}
	for i := range keep.Positions {
		keep.Positions[i] = math3d.Vec3{Z: 0.3}
	}
	dstPath := filepath.Join(dir, "dst.glb")
	sdefWriteGLB(t, dstPath, []render3d.Mesh{dense}, []scenemodel.MorphTarget{keep}, pulseClip)

	out := filepath.Join(dir, "out.glb")
	res := runShape(t, "transfer", "-source", srcPath, "-shapes", "inflate,stretch", "-o", out, dstPath)
	tr := res.Transfer
	if tr == nil || tr.Vertices != len(dense.Positions) || tr.UnboundVertices != 0 || len(tr.Shapes) != 2 {
		t.Fatalf("transfer report %+v", tr)
	}
	if s := tr.Shapes[0]; s.Name != "inflate" || math.Abs(s.MaxDelta-0.2) > 1e-3 || math.Abs(s.MeanDelta-0.2) > 1e-3 {
		t.Fatalf("inflate stats %+v, want max and mean 0.2", s)
	}
	d := sdefLoadParts(t, out)[0]
	if got := d.MorphTargetNames(); !slices.Equal(got, []string{"keep", "inflate", "stretch"}) {
		t.Fatalf("names %v", got)
	}
	if mt := morphByName(t, d, "keep"); mt.Positions[0] != (math3d.Vec3{Z: 0.3}) {
		t.Fatalf("existing target changed: %v", mt.Positions[0])
	}
	// A uniform scale is a similarity of every source triangle, carried exactly; a stretch is affine, carried up to the offset of the denser surface from the coarse chords.
	for name, tc := range map[string]struct {
		f   func(math3d.Vec3) math3d.Vec3
		tol float64
	}{
		"inflate": {func(p math3d.Vec3) math3d.Vec3 { return p.Scale(0.2) }, 1e-4},
		"stretch": {func(p math3d.Vec3) math3d.Vec3 { return math3d.Vec3{Y: 0.5 * p.Y} }, 0.02},
	} {
		mt := morphByName(t, d, name)
		for i, p := range d.Parts[0].Mesh.Positions {
			if e := sdefDist(mt.Positions[i], tc.f(p)); e > tc.tol {
				t.Fatalf("%s vertex %d delta %v, want %v (error %v)", name, i, mt.Positions[i], tc.f(p), e)
			}
		}
	}
	if w := clipWeights(t, out, "pulse"); !slices.Equal(w[len(w)-1], []float32{1, 0, 0}) {
		t.Fatalf("pulse weights end at %v, want [1 0 0]", w[len(w)-1])
	}

	out2 := filepath.Join(dir, "out2.glb")
	runShape(t, "transfer", "-source", srcPath, "-shapes", "inflate,stretch", "-o", out2, dstPath)
	b1, _ := os.ReadFile(out)
	b2, _ := os.ReadFile(out2)
	if !bytes.Equal(b1, b2) {
		t.Fatal("transfer is not deterministic")
	}

	if code, _, stderr := runCapture(t, "shape", "transfer", "-source", srcPath, "-shapes", "frown", "-o", out, dstPath); code != ExitUsage || !strings.Contains(stderr, "frown") {
		t.Fatalf("unknown shape: exit %d stderr %s", code, stderr)
	}
}

// writeBendRig writes a two-bone skinned arm with a morph target "bulge" and a clip "bend" that turns the forearm 90 degrees over a second while driving bulge.
func writeBendRig(t *testing.T, path string) {
	t.Helper()
	root := scene3d.NewNode("main")
	upper := scene3d.NewNode("UpperArm")
	forearm := scene3d.NewNode("Forearm")
	forearm.SetPosition(math3d.Vec3{Y: 1})
	_ = root.AddChild(upper)
	_ = upper.AddChild(forearm)
	meshNode := scene3d.NewNode("arm")
	_ = root.AddChild(meshNode)
	ibm0, _ := upper.WorldMatrix().Inverse()
	ibm1, _ := forearm.WorldMatrix().Inverse()
	skin := &scenemodel.Skin{Joints: []*scene3d.Node{upper, forearm}, InverseBind: []math3d.Mat4{ibm0, ibm1}}
	m := render3d.Mesh{
		Positions: []math3d.Vec3{{X: 0.1, Y: 0.5}, {X: 0.1, Y: 1, Z: 0.1}, {X: -0.1, Y: 1, Z: -0.1}, {X: 0.1, Y: 1.5}, {X: -0.1, Y: 1.8, Z: 0.1}},
		Normals:   []math3d.Vec3{{X: 1}, {Z: 1}, {Z: -1}, {X: 1}, {X: -1}},
		Indices:   []uint32{0, 1, 2, 1, 3, 2, 2, 3, 4},
	}
	d := &scenemodel.Drawable{Node: meshNode, Object: "arm", Skin: skin, Parts: []scenemodel.Part{{
		Mesh: m, MeshID: 1, MaterialID: 1,
		Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5},
		Skin: &scenemodel.PartSkin{
			Joints:  [][4]uint16{{0, 1, 0, 0}, {0, 1, 0, 0}, {0, 1, 0, 0}, {1, 0, 0, 0}, {1, 0, 0, 0}},
			Weights: []math3d.Vec4{{X: 1}, {X: 0.5, Y: 0.5}, {X: 0.5, Y: 0.5}, {X: 1}, {X: 1}},
		},
	}}}
	bulge := scenemodel.MorphTarget{Name: "bulge", Positions: []math3d.Vec3{{}, {X: 0.05}, {X: -0.05}, {}, {}}}
	if err := d.SetMorphTargets(0, []scenemodel.MorphTarget{bulge}); err != nil {
		t.Fatal(err)
	}
	b := &scenemodel.Built{
		Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{"arm": meshNode},
		Drawables: []*scenemodel.Drawable{d}, Skins: []*scenemodel.Skin{skin}, Meshes: 1, Materials: 1,
	}
	q90 := math3d.QuatFromEulerXYZ(0, 0, float32(math.Pi/2))
	bend := scenemodel.GLBAnimation{Name: "bend", Times: []float32{0, 1}, Channels: []scenemodel.GLBChannel{
		{Node: forearm, Path: scenemodel.GLBPathRotation, Rotations: []math3d.Quat{math3d.QuatIdentity(), q90}},
		{Node: meshNode, Path: scenemodel.GLBPathWeights, Weights: [][]float32{{0}, {1}}},
	}}
	data, _, err := sceneexportglb.ExportGLB(b, []scenemodel.GLBAnimation{bend})
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// skinnedWorld returns the world positions of the first drawable of path, posed at clip time tSec when clip is set, with weights applied.
func skinnedWorld(t *testing.T, path, clip string, tSec float64, weights map[string]float32) []math3d.Vec3 {
	t.Helper()
	sc, _, err := loadMeshInput(path)
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("load %s: %v", path, err)
	}
	if clip != "" {
		if _, err := scenecore5.PoseGLTFClip(sc.Built, clip, tSec); err != nil {
			t.Fatal(err)
		}
	}
	d := sc.Built.Drawables[0]
	w := make([]float32, len(d.MorphTargetNames()))
	for name, v := range weights {
		w[d.MorphTargetIndex(name)] = v
	}
	if err := d.SetMorphWeights(w); err != nil {
		t.Fatal(err)
	}
	mesh, mat := d.PosedMesh(0)
	out := make([]math3d.Vec3, len(mesh.Positions))
	for i, p := range mesh.Positions {
		out[i] = mat.TransformPoint(p)
	}
	return out
}

func TestShapeFromPoseMatchesSkinnedPose(t *testing.T) {
	dir := t.TempDir()
	rig := filepath.Join(dir, "arm.glb")
	writeBendRig(t, rig)

	out := filepath.Join(dir, "out.glb")
	res := runShape(t, "from-pose", "-clip", "bend", "-time", "1", "-name", "bent", "-o", out, rig)
	if fp := res.FromPose; fp == nil || fp.Name != "bent" || fp.Vertices != 4 || fp.MaxDelta <= 0 {
		t.Fatalf("from-pose report %+v", res.FromPose)
	}
	want := skinnedWorld(t, rig, "bend", 1, nil)
	got := skinnedWorld(t, out, "", 0, map[string]float32{"bent": 1})
	for i := range want {
		if e := sdefDist(got[i], want[i]); e > 1e-5 {
			t.Fatalf("vertex %d at rest with bent=1 is %v, posed %v (error %v)", i, got[i], want[i], e)
		}
	}
	if names := sdefLoadParts(t, out)[0].MorphTargetNames(); !slices.Equal(names, []string{"bulge", "bent"}) {
		t.Fatalf("names %v", names)
	}
	if w := clipWeights(t, out, "bend"); !slices.Equal(w[len(w)-1], []float32{1, 0}) {
		t.Fatalf("bend weights end at %v, want [1 0]", w[len(w)-1])
	}

	// Relative to the clip's first key, which is the rest pose, the shape is the same; the default name is <clip>_<time>.
	rel := filepath.Join(dir, "rel.glb")
	runShape(t, "from-pose", "-clip", "bend", "-time", "1", "-relative-to", "bend@0", "-o", rel, rig)
	a, b := morphByName(t, sdefLoadParts(t, out)[0], "bent"), morphByName(t, sdefLoadParts(t, rel)[0], "bend_1")
	for i := range a.Positions {
		if e := sdefDist(a.Positions[i], b.Positions[i]); e > 1e-6 {
			t.Fatalf("vertex %d relative to rest differs by %v", i, e)
		}
	}
	// Relative to the half pose, the shape is the difference of the two in rest space, smaller than the full one.
	half := filepath.Join(dir, "half.glb")
	hres := runShape(t, "from-pose", "-clip", "bend", "-time", "1", "-relative-to", "0.5", "-o", half, rig)
	if hres.FromPose.MaxDelta >= res.FromPose.MaxDelta || hres.FromPose.RelativeTo == nil || hres.FromPose.RelativeTo.Time != 0.5 {
		t.Fatalf("relative report %+v vs %+v", hres.FromPose, res.FromPose)
	}

	out2 := filepath.Join(dir, "out2.glb")
	runShape(t, "from-pose", "-clip", "bend", "-time", "1", "-name", "bent", "-o", out2, rig)
	b1, _ := os.ReadFile(out)
	b2, _ := os.ReadFile(out2)
	if !bytes.Equal(b1, b2) {
		t.Fatal("from-pose is not deterministic")
	}
}

func TestShapeBlenderUsageErrors(t *testing.T) {
	dir := t.TempDir()
	rig := filepath.Join(dir, "arm.glb")
	writeBendRig(t, rig)
	out := filepath.Join(dir, "out.glb")
	cases := [][]string{
		{"shape", "join", "-o", out, rig},
		{"shape", "join", "-from", rig, "-names", "a,b", "-o", out, rig},
		{"shape", "join", "-from", rig, "-tolerance", "0.1", "-o", out, rig},
		{"shape", "join", "-from", rig, "-match", "uv", "-o", out, rig},
		{"shape", "join", "-from", rig, "-o", out, rig}, // moves nothing
		{"shape", "transfer", "-o", out, rig},
		{"shape", "transfer", "-source", rig, "-clip", "bend", "-o", out, rig},
		{"shape", "from-pose", "-o", out, rig},
		{"shape", "from-pose", "-clip", "wave", "-o", out, rig},
		{"shape", "from-pose", "-clip", "bend", "-time", "3", "-o", out, rig},
		{"shape", "from-pose", "-clip", "bend", "-relative-to", "x@", "-o", out, rig},
		{"shape", "from-pose", "-clip", "bend", "-relative-to", "wave@0", "-o", out, rig},
	}
	for _, args := range cases {
		if code, _, stderr := runCapture(t, args...); code != ExitUsage {
			t.Errorf("kiln %s: exit %d, want usage; stderr %s", strings.Join(args, " "), code, stderr)
		}
	}
}

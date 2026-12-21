package clitests7

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Fixture sizes: a body tube of radius clothClipBodyR, 1 m tall, and a cloth sleeve of radius clothClipClothR hanging from y = clothClipTop down past the middle joint.
const (
	clothClipBodyR   = 0.15
	clothClipClothR  = 0.22
	clothClipTop     = 0.95
	clothClipSway    = 0.12
	clothClipTiltDeg = 25.0
)

// tubeMesh returns an open tube round the Y axis of radius r with rings at ys and segs segments, and each vertex's ring.
func tubeMesh(r float32, ys []float32, segs int) (render3d.Mesh, []int) {
	var m render3d.Mesh
	var ring []int
	for ri, y := range ys {
		for s := range segs {
			a := 2 * math.Pi * float64(s) / float64(segs)
			c, sn := float32(math.Cos(a)), float32(math.Sin(a))
			m.Positions = append(m.Positions, math3d.Vec3{X: r * c, Y: y, Z: r * sn})
			m.Normals = append(m.Normals, math3d.Vec3{X: c, Z: sn})
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(s) / float32(segs), Y: float32(ri) / float32(len(ys)-1)})
			ring = append(ring, ri)
		}
	}
	for ri := 0; ri+1 < len(ys); ri++ {
		for s := range segs {
			a := uint32(ri*segs + s)
			b := uint32(ri*segs + (s+1)%segs)
			c := a + uint32(segs)
			d := b + uint32(segs)
			m.Indices = append(m.Indices, a, c, b, b, c, d)
		}
	}
	return m, ring
}

// writeClothClipBody writes a skinned tube on two joints, Root at the origin and Upper at y = 0.5, with a clip "sway" of end seconds that slides Root clothClipSway along +X and tilts Upper clothClipTiltDeg degrees about Z at its middle key.
func writeClothClipBody(t *testing.T, path string, end float32) {
	t.Helper()
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode("body")
	j0 := scene3d.NewNode("Root")
	j1 := scene3d.NewNode("Upper")
	j1.SetPosition(math3d.Vec3{Y: 0.5})
	for _, step := range []error{root.AddChild(meshNode), root.AddChild(j0), j0.AddChild(j1)} {
		if step != nil {
			t.Fatal(step)
		}
	}
	ys := []float32{0, 0.125, 0.25, 0.375, 0.5, 0.625, 0.75, 0.875, 1}
	mesh, ring := tubeMesh(clothClipBodyR, ys, 12)
	ps := &scenemodel.PartSkin{}
	for _, ri := range ring {
		j := uint16(0)
		if ys[ri] >= 0.5 {
			j = 1
		}
		ps.Joints = append(ps.Joints, [4]uint16{j})
		ps.Weights = append(ps.Weights, math3d.Vec4{X: 1})
	}
	skin := &scenemodel.Skin{Name: "rig", Joints: []*scene3d.Node{j0, j1}, InverseBind: []math3d.Mat4{math3d.Mat4Identity(), math3d.Translate(math3d.Vec3{Y: -0.5})}}
	built := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"body": meshNode},
		Drawables: []*scenemodel.Drawable{{Node: meshNode, Object: "body", Skin: skin, Parts: []scenemodel.Part{{Mesh: mesh, MeshID: 1, MaterialID: 1, Skin: ps}}}},
		Skins:     []*scenemodel.Skin{skin},
		Meshes:    1,
		Materials: 1,
	}
	tilt := math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, float32(clothClipTiltDeg*math.Pi/180))
	anims := []scenemodel.GLBAnimation{{
		Name:  "sway",
		Times: []float32{0, end / 2, end},
		Channels: []scenemodel.GLBChannel{
			{Node: j0, Path: scenemodel.GLBPathTranslation, Translations: []math3d.Vec3{{}, {X: clothClipSway}, {}}},
			{Node: j1, Path: scenemodel.GLBPathRotation, Rotations: []math3d.Quat{math3d.QuatIdentity(), tilt, math3d.QuatIdentity()}},
		},
	}}
	glb, err := sceneexportglb.EncodeGLBFull(built, anims)
	if err != nil {
		t.Fatalf("EncodeGLBFull body: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatal(err)
	}
}

// writeClothClipSleeve writes the cloth: an open sleeve round the body from y = 0.35, its top ring at clothClipTop.
func writeClothClipSleeve(t *testing.T, path string) {
	t.Helper()
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("sleeve")
	if err := root.AddChild(node); err != nil {
		t.Fatal(err)
	}
	mesh, _ := tubeMesh(clothClipClothR, []float32{0.35, 0.45, 0.55, 0.65, 0.75, 0.85, clothClipTop}, 16)
	built := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"sleeve": node},
		Drawables: []*scenemodel.Drawable{{Node: node, Object: "sleeve", Parts: []scenemodel.Part{{Mesh: mesh, MeshID: 1, MaterialID: 1}}}},
		Meshes:    1,
		Materials: 1,
	}
	glb, err := sceneexportglb.EncodeGLBFull(built, nil)
	if err != nil {
		t.Fatalf("EncodeGLBFull sleeve: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatal(err)
	}
}

func runClothClip(t *testing.T, args ...string) clidraw.ClothBakeResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run(append([]string{"clothbake"}, append(args, "-json")...), strings.NewReader(""), &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("clothbake %v: exit %d: %s %s", args, code, stderr.String(), stdout.String())
	}
	var res clidraw.ClothBakeResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("decode: %v\n%s", err, stdout.String())
	}
	return res
}

// TestClothBakeFollowsBodyClip bakes a sleeve on a swaying, tilting body: the bake keys one frame per clip frame, the pinned top ring follows the Upper joint exactly, every other vertex stays outside the body's posed capsules, a rerun writes the same bytes, and -simbones turns it into bones.
func TestClothBakeFollowsBodyClip(t *testing.T) {
	dir := t.TempDir()
	bodyPath, clothPath := filepath.Join(dir, "body.glb"), filepath.Join(dir, "sleeve.glb")
	writeClothClipBody(t, bodyPath, 1)
	writeClothClipSleeve(t, clothPath)
	args := []string{clothPath, "-body", bodyPath, "-fps", "24", "-warmup", "12", "-wind", "0,0,0", "-turbulence", "0", "-pin", "top"}
	outA := filepath.Join(dir, "a.glb")
	res := runClothClip(t, append(slices.Clone(args), "-o", outA)...)
	if res.Body == nil || res.Body.Clip != "sway" || !slices.Equal(res.Body.PinJoints, []string{"Upper"}) || res.Body.Capsules != 2 {
		t.Fatalf("body report %+v", res.Body)
	}
	const frames = 25 // a 1 s clip at 24 fps, both ends keyed
	if res.Stats == nil || res.Stats.Frames != frames || res.Stats.MorphTargets != frames || res.Stats.PinnedParticles != 16 {
		t.Fatalf("stats %+v", res.Stats)
	}
	const tol = 0.005
	if res.Body.MaxPenetration > tol {
		t.Fatalf("max penetration %g > %g", res.Body.MaxPenetration, tol)
	}

	data, err := os.ReadFile(outA)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	prim := doc.Meshes[0].Primitives[0]
	if len(prim.Targets) != frames || len(doc.Animations) != 1 {
		t.Fatalf("%d morph targets, %d animations", len(prim.Targets), len(doc.Animations))
	}
	if times := doc.Animations[0].Channels[0].Times; len(times) != frames || math.Abs(float64(times[frames-1])-1) > 1e-6 {
		t.Fatalf("bake keys %v, want %d up to the clip's 1 s end", times, frames)
	}

	bsc, _, _, err := clibakemaps.LoadBakeInput(bodyPath)
	if err != nil {
		t.Fatal(err)
	}
	body, err := sceneclothproxy.SampleClothBody(bsc.Built, "", 24)
	if err != nil {
		t.Fatal(err)
	}
	upper := slices.Index(body.Joints, "Upper")
	tilt := clothClipTiltDeg * math.Pi / 180
	minClear := math.Inf(1)
	for f, mt := range prim.Targets {
		for v, base := range prim.Positions {
			p := base.Add(mt.Positions[v])
			at := [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
			if math.Abs(float64(base.Y)-clothClipTop) < 1e-5 {
				rest := [3]float64{float64(base.X), float64(base.Y), float64(base.Z)}
				want := body.Delta[f][upper].Apply(rest)
				if d := math.Sqrt(sq3(at, want)); d > 1e-5 {
					t.Fatalf("frame %d: pinned vertex %d at %v, its joint puts it at %v", f, v, at, want)
				}
				if f == 12 {
					// At the middle key Upper slides clothClipSway and tilts about its joint at y = 0.5.
					x, y := rest[0], rest[1]-0.5
					want := [3]float64{math.Cos(tilt)*x - math.Sin(tilt)*y + clothClipSway, math.Sin(tilt)*x + math.Cos(tilt)*y + 0.5, rest[2]}
					if d := math.Sqrt(sq3(at, want)); d > 1e-4 {
						t.Fatalf("middle key: pinned vertex %d at %v, want %v", v, at, want)
					}
				}
				continue
			}
			for _, c := range body.Capsules {
				x := body.Delta[f][c.Joint]
				d := sceneclothproxy.ClothBodySegmentDist(at, x.Apply(c.A), x.Apply(c.B))
				minClear = math.Min(minClear, d-c.Radius)
				if d < c.Radius-tol {
					t.Fatalf("frame %d: vertex %d at %v is %g inside the capsule of %s", f, v, at, c.Radius-d, body.Joints[c.Joint])
				}
			}
		}
	}

	// The tilt swings the sleeve into the body, so the capsules carry it.
	t.Logf("closest free vertex %.4g m from the body, max penetration %g", minClear, res.Body.MaxPenetration)
	if minClear > 0.03 {
		t.Fatalf("the sleeve never comes near the body: closest %g m", minClear)
	}

	outB := filepath.Join(dir, "b.glb")
	runClothClip(t, append(slices.Clone(args), "-o", outB)...)
	if again, _ := os.ReadFile(outB); !bytes.Equal(data, again) {
		t.Fatal("reruns differ")
	}

	sb := runClothClip(t, append(slices.Clone(args), "-simbones", "4", "-o", filepath.Join(dir, "sb.glb"))...)
	if sb.SimBones == nil || sb.SimBones.Bones != 4 || sb.SimBones.Frames != frames {
		t.Fatalf("simbones %+v", sb.SimBones)
	}

	// -loop cross-fades the free vertices, then collides them again, so the loop stays outside the body too.
	lp := runClothClip(t, append(slices.Clone(args), "-loop", "-o", filepath.Join(dir, "loop.glb"))...)
	if lp.Body == nil || lp.Body.MaxPenetration > tol || lp.Stats.Frames != frames {
		t.Fatalf("-loop: body %+v, stats %+v", lp.Body, lp.Stats)
	}

	vat := runClothClip(t, append(slices.Clone(args), "-format", "vat", "-out-dir", filepath.Join(dir, "vat"))...)
	if vat.VAT == nil || vat.VAT.Frames != frames || vat.VAT.FPS != 24 || vat.Body == nil {
		t.Fatalf("-format vat: vat %+v, body %+v", vat.VAT, vat.Body)
	}

	abc := runClothClip(t, append(slices.Clone(args), "-format", "abc", "-o", filepath.Join(dir, "sleeve.abc"))...)
	if abc.Alembic == nil || abc.Alembic.Frames != frames || abc.Body == nil {
		t.Fatalf("-format abc: alembic %+v, body %+v", abc.Alembic, abc.Body)
	}

	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"clothbake", clothPath, "-body", bodyPath, "-frames", "10", "-o", filepath.Join(dir, "c.glb")}, strings.NewReader(""), &stdout, &stderr); code == clicore.ExitOK {
		t.Fatal("-frames accepted with -body")
	}
	if code := cliassetgraph.Run([]string{"clothbake", clothPath, "-pin-joint", "Upper", "-o", filepath.Join(dir, "d.glb")}, strings.NewReader(""), &stdout, &stderr); code == clicore.ExitOK {
		t.Fatal("-pin-joint accepted without -body")
	}
}

func sq3(a, b [3]float64) float64 {
	dx, dy, dz := a[0]-b[0], a[1]-b[1], a[2]-b[2]
	return dx*dx + dy*dy + dz*dz
}

// TestClothBakeBodyClipEndsWithClip bakes against a 1.03 s clip, which is no whole number of frames at 24 fps: the bake keys round(1.03*24)+1 frames, every one at the clip's frame time and the last at its end, and -simbones keeps them.
func TestClothBakeBodyClipEndsWithClip(t *testing.T) {
	dir := t.TempDir()
	bodyPath, clothPath := filepath.Join(dir, "body.glb"), filepath.Join(dir, "sleeve.glb")
	const end = 1.03
	writeClothClipBody(t, bodyPath, end)
	writeClothClipSleeve(t, clothPath)
	args := []string{clothPath, "-body", bodyPath, "-fps", "24", "-warmup", "4", "-wind", "0,0,0", "-turbulence", "0", "-pin", "top"}
	out := filepath.Join(dir, "a.glb")
	res := runClothClip(t, append(slices.Clone(args), "-o", out)...)
	const frames = 26
	if res.Stats == nil || res.Stats.Frames != frames || res.Body == nil || math.Abs(res.Body.Duration-end) > 1e-6 {
		t.Fatalf("stats %+v, body %+v", res.Stats, res.Body)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	times := doc.Animations[0].Channels[0].Times
	if len(times) != frames {
		t.Fatalf("%d keys, want %d", len(times), frames)
	}
	for i, tm := range times {
		want := float64(i) / 24
		if i == frames-1 {
			want = end
		}
		if math.Abs(float64(tm)-want) > 1e-6 {
			t.Fatalf("key %d at %g, want %g", i, tm, want)
		}
	}
	sb := runClothClip(t, append(slices.Clone(args), "-simbones", "3", "-o", filepath.Join(dir, "sb.glb"))...)
	if sb.SimBones == nil || sb.SimBones.Frames != frames || math.Abs(sb.SimBones.Duration-end) > 1e-6 {
		t.Fatalf("simbones %+v", sb.SimBones)
	}
}

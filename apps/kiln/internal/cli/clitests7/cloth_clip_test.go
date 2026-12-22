package clitests7

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clirestored"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/alembic"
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

// tubeMesh returns an open tube round the Y axis, of radius rx along X and rz along Z, with rings at ys and segs segments, and each vertex's ring.
func tubeMesh(rx, rz float32, ys []float32, segs int) (render3d.Mesh, []int) {
	var m render3d.Mesh
	var ring []int
	for ri, y := range ys {
		for s := range segs {
			a := 2 * math.Pi * float64(s) / float64(segs)
			c, sn := float32(math.Cos(a)), float32(math.Sin(a))
			m.Positions = append(m.Positions, math3d.Vec3{X: rx * c, Y: y, Z: rz * sn})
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

// writeClothClipBody writes a skinned tube of radii rx and rz on two joints, Root at the origin and Upper at y = 0.5, with a clip "sway" of end seconds that slides Root clothClipSway along +X and tilts Upper clothClipTiltDeg degrees about Z at its middle key.
func writeClothClipBody(t *testing.T, path string, end, rx, rz float32) {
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
	mesh, ring := tubeMesh(rx, rz, ys, 12)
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
	mesh, _ := tubeMesh(clothClipClothR, clothClipClothR, []float32{0.35, 0.45, 0.55, 0.65, 0.75, 0.85, clothClipTop}, 16)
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

func runClothClip(t *testing.T, args ...string) clirestored.ClothSimResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run(append([]string{"clothsim"}, append(args, "-json")...), strings.NewReader(""), &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("clothsim %v: exit %d: %s %s", args, code, stderr.String(), stdout.String())
	}
	var res clirestored.ClothSimResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("decode: %v\n%s", err, stdout.String())
	}
	return res
}

// TestClothSimFollowsBodyClip bakes a sleeve on a swaying, tilting body: the bake keys one frame per clip frame, the pinned top ring follows the Upper joint exactly, every other vertex stays outside the body's posed capsules, a rerun writes the same bytes, and -simbones turns it into bones.
func TestClothSimFollowsBodyClip(t *testing.T) {
	dir := t.TempDir()
	bodyPath, clothPath := filepath.Join(dir, "body.glb"), filepath.Join(dir, "sleeve.glb")
	writeClothClipBody(t, bodyPath, 1, clothClipBodyR, clothClipBodyR)
	writeClothClipSleeve(t, clothPath)
	args := []string{clothPath, "-body", bodyPath, "-fps", "24", "-warmup", "12", "-wind", "0,0,0", "-turbulence", "0", "-pin", "top"}
	outA := filepath.Join(dir, "a.glb")
	res := runClothClip(t, append(slices.Clone(args), "-o", outA)...)
	if res.Stats.Body == nil || res.Stats.Body.Clip != "sway" || !slices.Equal(res.Stats.Body.PinJoints, []string{"Upper"}) || res.Stats.Body.Capsules != 2 {
		t.Fatalf("body report %+v", res.Stats.Body)
	}
	const frames = 25 // a 1 s clip at 24 fps, both ends keyed
	if res.Stats == nil || res.Stats.Frames != frames || res.Stats.MorphTargets != frames || res.Stats.PinnedParticles != 16 {
		t.Fatalf("stats %+v", res.Stats)
	}
	const tol = 0.005
	if res.Stats.Body.MaxPenetration > tol {
		t.Fatalf("max penetration %g > %g", res.Stats.Body.MaxPenetration, tol)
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
	for f, mt := range prim.Targets {
		for v, base := range prim.Positions {
			if math.Abs(float64(base.Y)-clothClipTop) >= 1e-5 {
				continue
			}
			p := base.Add(mt.Positions[v])
			at := [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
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
		}
	}
	// The tilt swings the sleeve into the body, so the capsules carry it.
	if minClear := checkClothClipClearance(t, doc, 1, clothClipBodyR, clothClipBodyR, tol); minClear > 0.03 {
		t.Fatalf("the sleeve never comes near the body: closest %g m", minClear)
	}
	if res.Stats.Body.SkinOutside > 1e-5 {
		t.Fatalf("a rigidly weighted tube leaves its capsules by %g m", res.Stats.Body.SkinOutside)
	}

	// The cloth node is named after the output, so the rerun writes the same name into another directory.
	outB := filepath.Join(dir, "rerun", "a.glb")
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
	if lp.Stats.Body == nil || lp.Stats.Body.MaxPenetration > tol || lp.Stats.Frames != frames {
		t.Fatalf("-loop: body %+v, stats %+v", lp.Stats.Body, lp.Stats)
	}

	vat := runClothClip(t, append(slices.Clone(args), "-format", "vat", "-out-dir", filepath.Join(dir, "vat"))...)
	if vat.VAT == nil || vat.VAT.FrameCount != frames || vat.VAT.FPS != 24 || vat.Stats.Body == nil {
		t.Fatalf("-format vat: vat %+v, body %+v", vat.VAT, vat.Stats.Body)
	}

	abc := runClothClip(t, append(slices.Clone(args), "-format", "abc", "-o", filepath.Join(dir, "sleeve.abc"))...)
	if abc.Alembic == nil || abc.Alembic.Frames != frames || abc.Stats.Body == nil {
		t.Fatalf("-format abc: alembic %+v, body %+v", abc.Alembic, abc.Stats.Body)
	}

	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"clothsim", clothPath, "-body", bodyPath, "-frames", "10", "-o", filepath.Join(dir, "c.glb")}, strings.NewReader(""), &stdout, &stderr); code == clicore.ExitOK {
		t.Fatal("-frames accepted with -body")
	}
	if code := cliassetgraph.Run([]string{"clothsim", clothPath, "-pin-joint", "Upper", "-o", filepath.Join(dir, "d.glb")}, strings.NewReader(""), &stdout, &stderr); code == clicore.ExitOK {
		t.Fatal("-pin-joint accepted without -body")
	}
}

func sq3(a, b [3]float64) float64 {
	dx, dy, dz := a[0]-b[0], a[1]-b[1], a[2]-b[2]
	return dx*dx + dy*dy + dz*dz
}

// clothClipPose returns how far the clip "sway" of end seconds has slid Root along +X and tilted Upper about Z, in radians, at time tm: both rise linearly to the middle key and fall back.
func clothClipPose(tm, end float64) (sway, tilt float64) {
	phase := tm / (end / 2)
	if tm > end/2 {
		phase = (end - tm) / (end / 2)
	}
	return clothClipSway * phase, clothClipTiltDeg * math.Pi / 180 * phase
}

// clothClipDepth returns how deep p sits inside the elliptical tube of radii rx and rz that writeClothClipBody poses at time tm, measured radially from the bone's axis, and negative outside: the lower half rides on Root, the upper half on Upper.
func clothClipDepth(p [3]float64, tm, end, rx, rz float64) float64 {
	sway, tilt := clothClipPose(tm, end)
	depth := func(x, z float64) float64 {
		r := math.Hypot(x, z)
		k := math.Sqrt((x/rx)*(x/rx) + (z/rz)*(z/rz))
		if k < 1e-12 {
			return min(rx, rz)
		}
		return r/k - r
	}
	worst := math.Inf(-1)
	if y := p[1]; y >= 0 && y <= 0.5 {
		worst = depth(p[0]-sway, p[2])
	}
	dx, dy := p[0]-sway, p[1]-0.5
	if x, y := math.Cos(tilt)*dx+math.Sin(tilt)*dy, -math.Sin(tilt)*dx+math.Cos(tilt)*dy; y >= 0 && y <= 0.5 {
		worst = max(worst, depth(x, p[2]))
	}
	return worst
}

// checkClothClipClearance fails when a free vertex of the morph bake doc sits more than tol inside the posed body at its key time, and returns the closest any comes to the body's surface.
func checkClothClipClearance(t *testing.T, doc *gltf.Document, end, rx, rz, tol float64) float64 {
	t.Helper()
	prim := doc.Meshes[0].Primitives[0]
	times := doc.Animations[0].Channels[0].Times
	minClear := math.Inf(1)
	for f, mt := range prim.Targets {
		for v, base := range prim.Positions {
			if math.Abs(float64(base.Y)-clothClipTop) < 1e-5 {
				continue
			}
			p := base.Add(mt.Positions[v])
			d := clothClipDepth([3]float64{float64(p.X), float64(p.Y), float64(p.Z)}, float64(times[f]), end, rx, rz)
			minClear = min(minClear, -d)
			if d > tol {
				t.Fatalf("frame %d: vertex %d at %v is %g m inside the body", f, v, p, d)
			}
		}
	}
	t.Logf("closest free vertex %.4g m from the body", minClear)
	return minClear
}

// TestClothSimBodyEllipseClears bakes the sleeve on a body twice as wide as it is deep: each bone's capsule encloses all of its skin, so the cloth clears the wide sides too.
func TestClothSimBodyEllipseClears(t *testing.T) {
	dir := t.TempDir()
	bodyPath, clothPath := filepath.Join(dir, "body.glb"), filepath.Join(dir, "sleeve.glb")
	const rx, rz = 0.2, 0.1
	writeClothClipBody(t, bodyPath, 1, rx, rz)
	writeClothClipSleeve(t, clothPath)
	out := filepath.Join(dir, "a.glb")
	res := runClothClip(t, clothPath, "-body", bodyPath, "-fps", "24", "-warmup", "12", "-wind", "0,0,0", "-turbulence", "0", "-pin", "top", "-o", out)
	if res.Stats.Body == nil || res.Stats.Body.SkinOutside > 1e-5 {
		t.Fatalf("body report %+v", res.Stats.Body)
	}
	bsc, _, _, err := clibakemaps.LoadBakeInput(bodyPath)
	if err != nil {
		t.Fatal(err)
	}
	body, err := sceneclothproxy.SampleClothBody(bsc.Built, "", 24)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range body.Capsules {
		if c.Radius < rx-1e-6 {
			t.Fatalf("capsule of %s has radius %g, narrower than the body's %g", body.Joints[c.Joint], c.Radius, rx)
		}
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if minClear := checkClothClipClearance(t, doc, 1, rx, rz, 0.005); minClear > 0.03 {
		t.Fatalf("the sleeve never comes near the body: closest %g m", minClear)
	}
}

// TestClothSimBodyPinJointAndThickness checks that -pin-joint Root carries the pinned ring with Root's slide alone, that an unknown -pin-joint is rejected naming the body's joints, and that a wider -thickness holds the closest free vertex that much farther from the body.
func TestClothSimBodyPinJointAndThickness(t *testing.T) {
	dir := t.TempDir()
	bodyPath, clothPath := filepath.Join(dir, "body.glb"), filepath.Join(dir, "sleeve.glb")
	writeClothClipBody(t, bodyPath, 1, clothClipBodyR, clothClipBodyR)
	writeClothClipSleeve(t, clothPath)
	args := []string{clothPath, "-body", bodyPath, "-fps", "24", "-warmup", "12", "-wind", "0,0,0", "-turbulence", "0", "-pin", "top"}

	rootOut := filepath.Join(dir, "root.glb")
	res := runClothClip(t, append(slices.Clone(args), "-pin-joint", "Root", "-o", rootOut)...)
	if res.Stats.Body == nil || !slices.Equal(res.Stats.Body.PinJoints, []string{"Root"}) {
		t.Fatalf("body report %+v", res.Stats.Body)
	}
	data, err := os.ReadFile(rootOut)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	bsc, _, _, err := clibakemaps.LoadBakeInput(bodyPath)
	if err != nil {
		t.Fatal(err)
	}
	body, err := sceneclothproxy.SampleClothBody(bsc.Built, "", 24)
	if err != nil {
		t.Fatal(err)
	}
	root := slices.Index(body.Joints, "Root")
	prim := doc.Meshes[0].Primitives[0]
	pinned := 0
	for f, mt := range prim.Targets {
		for v, base := range prim.Positions {
			if math.Abs(float64(base.Y)-clothClipTop) >= 1e-5 {
				continue
			}
			pinned++
			p := base.Add(mt.Positions[v])
			at := [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
			rest := [3]float64{float64(base.X), float64(base.Y), float64(base.Z)}
			if d := math.Sqrt(sq3(at, body.Delta[f][root].Apply(rest))); d > 1e-5 {
				t.Fatalf("frame %d: pinned vertex %d at %v does not follow Root", f, v, at)
			}
			if f == 12 {
				// At the middle key Root has slid clothClipSway along +X and does not rotate.
				want := [3]float64{rest[0] + clothClipSway, rest[1], rest[2]}
				if d := math.Sqrt(sq3(at, want)); d > 1e-4 {
					t.Fatalf("middle key: pinned vertex %d at %v, want %v", v, at, want)
				}
			}
		}
	}
	if pinned == 0 {
		t.Fatal("no pinned vertices checked")
	}

	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run(append([]string{"clothsim"}, append(slices.Clone(args), "-pin-joint", "Bogus", "-o", filepath.Join(dir, "bogus.glb"))...), strings.NewReader(""), &stdout, &stderr); code == clicore.ExitOK {
		t.Fatal("an unknown -pin-joint was accepted")
	}
	if msg := stderr.String(); !strings.Contains(msg, "Bogus") || !strings.Contains(msg, "Root") || !strings.Contains(msg, "Upper") {
		t.Fatalf("unknown -pin-joint error %q", msg)
	}

	const thick = 0.04
	thickOut := filepath.Join(dir, "thick.glb")
	tr := runClothClip(t, append(slices.Clone(args), "-thickness", "0.04", "-o", thickOut)...)
	if tr.Stats.Body == nil || tr.Stats.Body.Thickness != thick {
		t.Fatalf("body report %+v", tr.Stats.Body)
	}
	if data, err = os.ReadFile(thickOut); err != nil {
		t.Fatal(err)
	}
	if doc, err = gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if minClear := checkClothClipClearance(t, doc, 1, clothClipBodyR, clothClipBodyR, 0.005); minClear < thick-0.005 || minClear > thick+0.005 {
		t.Fatalf("-thickness %g: closest free vertex %g m from the body", thick, minClear)
	}
}

// TestClothSimBodyClipEndsWithClip bakes against clips of 1.01 s and 1.03 s, neither a whole number of frames at 24 fps, one rounding down and one up: the bake keys round(end*24)+1 frames, every one at the clip's frame time and the last at its end; -simbones keeps them, the VAT spreads as many rows over the clip, and the Alembic cache, uniform at 24 fps, holds the cloth's last frame as its last sample.
func TestClothSimBodyClipEndsWithClip(t *testing.T) {
	for _, tc := range []struct {
		end    float64
		frames int
	}{{1.01, 25}, {1.03, 26}} {
		t.Run(fmt.Sprint(tc.end), func(t *testing.T) {
			dir := t.TempDir()
			bodyPath, clothPath := filepath.Join(dir, "body.glb"), filepath.Join(dir, "sleeve.glb")
			writeClothClipBody(t, bodyPath, float32(tc.end), clothClipBodyR, clothClipBodyR)
			writeClothClipSleeve(t, clothPath)
			args := []string{clothPath, "-body", bodyPath, "-fps", "24", "-warmup", "4", "-wind", "0,0,0", "-turbulence", "0", "-pin", "top"}
			out := filepath.Join(dir, "a.glb")
			res := runClothClip(t, append(slices.Clone(args), "-o", out)...)
			if res.Stats == nil || res.Stats.Frames != tc.frames || res.Stats.Body == nil || math.Abs(res.Stats.Body.Duration-tc.end) > 1e-6 {
				t.Fatalf("stats %+v, body %+v", res.Stats, res.Stats.Body)
			}
			data, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			doc, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load: %v", err)
			}
			want := make([]float64, tc.frames)
			for i := range want {
				want[i] = float64(i) / 24
			}
			want[tc.frames-1] = tc.end
			times := doc.Animations[0].Channels[0].Times
			if len(times) != tc.frames {
				t.Fatalf("%d keys, want %d", len(times), tc.frames)
			}
			for i, tm := range times {
				if math.Abs(float64(tm)-want[i]) > 1e-6 {
					t.Fatalf("key %d at %g, want %g", i, tm, want[i])
				}
			}
			checkClothClipClearance(t, doc, tc.end, clothClipBodyR, clothClipBodyR, 0.005)

			sb := runClothClip(t, append(slices.Clone(args), "-simbones", "3", "-o", filepath.Join(dir, "sb.glb"))...)
			if sb.SimBones == nil || sb.SimBones.Frames != tc.frames || math.Abs(sb.SimBones.Duration-tc.end) > 1e-6 {
				t.Fatalf("simbones %+v", sb.SimBones)
			}

			vat := runClothClip(t, append(slices.Clone(args), "-format", "vat", "-out-dir", filepath.Join(dir, "vat"))...)
			// A VAT plays its rows at a uniform rate, so they spread the same frame count evenly over the whole clip.
			if vat.VAT == nil || vat.VAT.FrameCount != tc.frames || math.Abs(vat.VAT.Duration-tc.end) > 1e-6 {
				t.Fatalf("-format vat: %+v", vat.VAT)
			}

			abcPath := filepath.Join(dir, "sleeve.abc")
			abc := runClothClip(t, append(slices.Clone(args), "-format", "abc", "-o", abcPath)...)
			if abc.Alembic == nil || abc.Alembic.Frames != tc.frames {
				t.Fatalf("-format abc: %+v", abc.Alembic)
			}
			abcData, err := os.ReadFile(abcPath)
			if err != nil {
				t.Fatal(err)
			}
			a, err := alembic.Read(abcData)
			if err != nil {
				t.Fatal(err)
			}
			last, err := a.Top.Children[0].Children[0].Prop(".geom").Prop("P").Float32s(tc.frames - 1)
			if err != nil {
				t.Fatal(err)
			}
			prim := doc.Meshes[0].Primitives[0]
			if len(last) != 3*len(prim.Positions) {
				t.Fatalf("last Alembic sample has %d floats for %d vertices", len(last), len(prim.Positions))
			}
			for v, base := range prim.Positions {
				p := base.Add(prim.Targets[tc.frames-1].Positions[v])
				if d := math.Sqrt(sq3([3]float64{float64(last[3*v]), float64(last[3*v+1]), float64(last[3*v+2])}, [3]float64{float64(p.X), float64(p.Y), float64(p.Z)})); d > 1e-5 {
					t.Fatalf("last Alembic sample puts vertex %d %g m from the cloth's last frame", v, d)
				}
			}
		})
	}
}

// TestClothSimBodyClipTooLong rejects a 25.1 s clip, which needs 603 frames at a valid -fps 24, naming the clip and -fps, and rejects an -fps out of range before sampling the body.
func TestClothSimBodyClipTooLong(t *testing.T) {
	dir := t.TempDir()
	bodyPath, clothPath := filepath.Join(dir, "body.glb"), filepath.Join(dir, "sleeve.glb")
	writeClothClipBody(t, bodyPath, 25.1, clothClipBodyR, clothClipBodyR)
	writeClothClipSleeve(t, clothPath)
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"clothsim", clothPath, "-body", bodyPath, "-fps", "24", "-o", filepath.Join(dir, "a.glb")}, strings.NewReader(""), &stdout, &stderr); code == clicore.ExitOK {
		t.Fatal("a 603-frame clip was accepted")
	}
	if msg := stderr.String(); !strings.Contains(msg, `clip "sway"`) || !strings.Contains(msg, "-fps") || strings.Contains(msg, "-frames") {
		t.Fatalf("error %q", msg)
	}
	for _, fps := range []string{"0", "121", "240"} {
		stdout.Reset()
		stderr.Reset()
		if code := cliassetgraph.Run([]string{"clothsim", clothPath, "-body", bodyPath, "-fps", fps, "-o", filepath.Join(dir, "b.glb")}, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitUsage {
			t.Fatalf("-fps %s: exit %d, want usage", fps, code)
		}
		if msg := stderr.String(); !strings.Contains(msg, "-fps must be between 1 and 120, got "+fps) {
			t.Fatalf("-fps %s: error %q", fps, msg)
		}
	}
}

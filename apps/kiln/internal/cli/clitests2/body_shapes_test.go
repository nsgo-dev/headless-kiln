package clitests2

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/basebody"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenebodyshapes"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func bbVec(p basebody.V3) math3d.Vec3 {
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

// writeBaseBodyGLB writes Kiln's template body on its standard skeleton as a skinned GLB whose bind space is world space, the joints placed without rotation, and returns the body.
func writeBaseBodyGLB(t *testing.T, path string) *basebody.Body {
	t.Helper()
	sk, err := basebody.NewSkeleton(basebody.StandardLandmarks)
	if err != nil {
		t.Fatal(err)
	}
	body, err := basebody.Build(basebody.Layout(sk))
	if err != nil {
		t.Fatal(err)
	}
	infl, err := basebody.Weights(body, sk)
	if err != nil {
		t.Fatal(err)
	}
	layer := scene3d.NewNode("main")
	root := scene3d.NewNode("Armature")
	_ = layer.AddChild(root)
	joints := make([]*scene3d.Node, len(sk.Joints))
	ibms := make([]math3d.Mat4, len(sk.Joints))
	for i, j := range sk.Joints {
		n := scene3d.NewNode(j.Name)
		parent, local := root, j.Pos
		if j.Parent >= 0 {
			parent = joints[j.Parent]
			pp := sk.Joints[j.Parent].Pos
			local = basebody.V3{j.Pos[0] - pp[0], j.Pos[1] - pp[1], j.Pos[2] - pp[2]}
		}
		n.SetPosition(bbVec(local))
		_ = parent.AddChild(n)
		joints[i] = n
		ibms[i] = math3d.Translate(bbVec(basebody.V3{-j.Pos[0], -j.Pos[1], -j.Pos[2]}))
	}
	skin := &scenemodel.Skin{Name: "Armature", Joints: joints, InverseBind: ibms}
	var m render3d.Mesh
	ps := &scenemodel.PartSkin{}
	for v := range body.Pos {
		m.Positions = append(m.Positions, bbVec(body.Pos[v]))
		m.Normals = append(m.Normals, bbVec(body.Nrm[v]))
		var js [4]uint16
		var ws math3d.Vec4
		in := infl[v]
		for k := range 4 {
			js[k] = uint16(in.Joints[k])
		}
		ws = math3d.Vec4{X: float32(in.Weights[0]), Y: float32(in.Weights[1]), Z: float32(in.Weights[2]), W: float32(in.Weights[3])}
		ps.Joints = append(ps.Joints, js)
		ps.Weights = append(ps.Weights, ws)
	}
	for _, tri := range body.Triangles() {
		m.Indices = append(m.Indices, uint32(tri[0]), uint32(tri[1]), uint32(tri[2]))
	}
	meshNode := scene3d.NewNode("Body")
	_ = root.AddChild(meshNode)
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layer},
		Objects: map[string]*scene3d.Node{"Armature": root},
		Drawables: []*scenemodel.Drawable{{
			Object: "Armature", Node: meshNode, Skin: skin,
			Parts: []scenemodel.Part{{
				Mesh: m, MeshID: 1, MaterialID: 1, Skin: ps,
				Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 0.85, Y: 0.68, Z: 0.58, W: 1}, Roughness: 0.7},
			}},
		}},
		Skins:     []*scenemodel.Skin{skin},
		Meshes:    1,
		Materials: 1,
	}
	data, err := sceneexportglb.EncodeGLBFull(b, nil)
	if err != nil {
		t.Fatalf("EncodeGLBFull: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return body
}

type bodyShapesDoc struct {
	Shapes     []scenecore3.AddedShape          `json:"shapes"`
	BodyShapes scenebodyshapes.BodyShapesReport `json:"bodyShapes"`
}

// runBodyShapes runs kiln mesh -add-shapes body on in, writing out, and returns its report.
func runBodyShapes(t *testing.T, in, out string, extra ...string) bodyShapesDoc {
	t.Helper()
	args := append([]string{"mesh", in, "-add-shapes", "body", "-o", out, "-json"}, extra...)
	code, stdout, stderr := clitest1.RunCapture(t, args...)
	if code != clicore.ExitOK {
		t.Fatalf("kiln mesh -add-shapes body: exit %d\n%s\n%s", code, stdout, stderr)
	}
	var doc bodyShapesDoc
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("decode: %v\n%s", err, stdout)
	}
	return doc
}

// bodyPart is the single skinned part of a loaded body and its morph targets by name.
type bodyPart struct {
	b       *scenemodel.Built
	d       *scenemodel.Drawable
	p       *scenemodel.Part
	targets map[string]scenemodel.MorphTarget
}

func loadBodyPart(t *testing.T, path string) bodyPart {
	t.Helper()
	sc, _, err := climesh.LoadMeshInput(path)
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("load %s: %v", path, err)
	}
	for _, d := range sc.Built.Drawables {
		if d.Skin == nil || len(d.Parts) == 0 {
			continue
		}
		bp := bodyPart{b: sc.Built, d: d, p: &d.Parts[0], targets: map[string]scenemodel.MorphTarget{}}
		for _, mt := range d.MorphTargets(0) {
			bp.targets[mt.Name] = mt
		}
		return bp
	}
	t.Fatalf("%s has no skinned part", path)
	return bodyPart{}
}

func v3(v math3d.Vec3) [3]float64 { return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)} }

// posed returns the part's world positions with morph name at weight w and its bone offsets, scaled by w, added to the joints' rest translations, as an engine plays the slider.
func (bp bodyPart) posed(t *testing.T, name string, w float64, offsets []scenebodyshapes.BodyBoneOffset) [][3]float64 {
	t.Helper()
	saved := map[*scene3d.Node]math3d.Vec3{}
	for _, o := range offsets {
		var n *scene3d.Node
		for _, j := range bp.d.Skin.Joints {
			if j.Name == o.Joint {
				n = j
			}
		}
		if n == nil {
			t.Fatalf("offset on unknown joint %s", o.Joint)
		}
		saved[n] = n.Local.Pos
		n.SetPosition(n.Local.Pos.Add(math3d.Vec3{X: float32(w * o.Translation[0]), Y: float32(w * o.Translation[1]), Z: float32(w * o.Translation[2])}))
	}
	defer func() {
		for n, p := range saved {
			n.SetPosition(p)
		}
	}()
	jm := make([]math3d.Mat4, len(bp.d.Skin.Joints))
	for i, j := range bp.d.Skin.Joints {
		jm[i] = j.WorldMatrix().Mul(bp.d.Skin.InverseBind[i])
	}
	mt, ok := bp.targets[name]
	if name != "" && !ok {
		t.Fatalf("no morph target %s", name)
	}
	out := make([][3]float64, len(bp.p.Mesh.Positions))
	for v, lp := range bp.p.Mesh.Positions {
		if ok {
			lp = lp.Add(mt.Positions[v].Scale(float32(w)))
		}
		ws := render3d.NormalizeSkinWeights(bp.p.Skin.Weights[v])
		wa := [4]float32{ws.X, ws.Y, ws.Z, ws.W}
		var p [3]float64
		for k := range 4 {
			if wa[k] == 0 {
				continue
			}
			q := v3(jm[bp.p.Skin.Joints[v][k]].TransformPoint(lp))
			for c := range 3 {
				p[c] += float64(wa[k]) * q[c]
			}
		}
		out[v] = p
	}
	return out
}

// regionWeight is each vertex's skin weight on the joints of the slots, by base name, in bones.
func (bp bodyPart) regionWeight(bones map[string]string, region []string) []float64 {
	in := map[int]bool{}
	for _, base := range region {
		for _, s := range []string{base, base + "_l", base + "_r"} {
			name, ok := bones[s]
			if !ok {
				continue
			}
			for i, j := range bp.d.Skin.Joints {
				if j.Name == name {
					in[i] = true
				}
			}
		}
	}
	out := make([]float64, len(bp.p.Mesh.Positions))
	for v := range out {
		ws := render3d.NormalizeSkinWeights(bp.p.Skin.Weights[v])
		wa := [4]float32{ws.X, ws.Y, ws.Z, ws.W}
		for k := range 4 {
			if in[int(bp.p.Skin.Joints[v][k])] {
				out[v] += float64(wa[k])
			}
		}
	}
	return out
}

// mirrorPairs maps each vertex to the vertex at its mirror image across X=0, -1 when there is none within tol.
func mirrorPairs(pos [][3]float64, tol float64) []int {
	key := func(p [3]float64) [3]int64 {
		return [3]int64{int64(math.Round(p[0] / tol)), int64(math.Round(p[1] / tol)), int64(math.Round(p[2] / tol))}
	}
	grid := map[[3]int64][]int{}
	for v, p := range pos {
		grid[key(p)] = append(grid[key(p)], v)
	}
	out := make([]int, len(pos))
	for v, p := range pos {
		out[v] = -1
		m := [3]float64{-p[0], p[1], p[2]}
		k := key(m)
		best := tol
		for dx := int64(-1); dx <= 1; dx++ {
			for dy := int64(-1); dy <= 1; dy++ {
				for dz := int64(-1); dz <= 1; dz++ {
					for _, u := range grid[[3]int64{k[0] + dx, k[1] + dy, k[2] + dz}] {
						if d := math.Sqrt(sq3(clitest1.Sub3f(pos[u], m))); d <= best {
							best, out[v] = d, u
						}
					}
				}
			}
		}
	}
	return out
}

func sq3(a [3]float64) float64 { return a[0]*a[0] + a[1]*a[1] + a[2]*a[2] }

func triNormal(a, b, c [3]float64) [3]float64 {
	u, w := clitest1.Sub3f(b, a), clitest1.Sub3f(c, a)
	return [3]float64{u[1]*w[2] - u[2]*w[1], u[2]*w[0] - u[0]*w[2], u[0]*w[1] - u[1]*w[0]}
}

// TestMeshAddShapesBody checks the body sliders on Kiln's template body: each moves only the skin of its region, mirrors left and right, stays finite and flips no face at weight ±1, and leg_length with its bone offsets keeps the feet on the floor.
func TestMeshAddShapesBody(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "body.glb")
	writeBaseBodyGLB(t, in)
	out := filepath.Join(dir, "sliders.glb")
	sidecar := filepath.Join(dir, "offsets.json")
	doc := runBodyShapes(t, in, out, "-body-offsets", sidecar)

	var names []string
	for _, s := range doc.Shapes {
		names = append(names, s.Name)
	}
	if !slices.Equal(names, scenebodyshapes.BodyShapeNames) {
		t.Fatalf("shapes %v, want %v", names, scenebodyshapes.BodyShapeNames)
	}
	data, err := os.ReadFile(sidecar)
	if err != nil {
		t.Fatal(err)
	}
	var side scenebodyshapes.BodyShapesReport
	if err := json.Unmarshal(data, &side); err != nil {
		t.Fatal(err)
	}
	if len(side.Sliders) != len(scenebodyshapes.BodyShapeNames) || side.Bones["upper_leg_l"] != "LeftUpperLeg" {
		t.Fatalf("sidecar %s", data)
	}

	bp := loadBodyPart(t, out)
	rest := bp.posed(t, "", 0, nil)
	pairs := mirrorPairs(rest, 1e-5)
	paired := 0
	for _, m := range pairs {
		if m >= 0 {
			paired++
		}
	}
	if paired < len(rest)*9/10 {
		t.Fatalf("only %d of %d vertices have a mirror image", paired, len(rest))
	}
	withOffsets := map[string]bool{"body_height_torso": true, "body_shoulders": true, "body_arm_length": true, "body_leg_length": true}
	idx := bp.p.Mesh.Indices
	for _, sl := range doc.BodyShapes.Sliders {
		if withOffsets[sl.Name] != (len(sl.BoneOffsets) > 0) {
			t.Errorf("%s: %d bone offsets", sl.Name, len(sl.BoneOffsets))
		}
		mt := bp.targets[sl.Name]
		rw := bp.regionWeight(doc.BodyShapes.Bones, sl.Region)
		var leak, inside, asym float64
		for v, d := range mt.Positions {
			l := math.Sqrt(sq3(v3(d)))
			if math.IsNaN(l) || math.IsInf(l, 0) {
				t.Fatalf("%s: vertex %d moves by %v", sl.Name, v, d)
			}
			if rw[v] == 0 {
				leak = max(leak, l)
			} else {
				inside = max(inside, l)
			}
			if m := pairs[v]; m >= 0 {
				e := v3(mt.Positions[m])
				asym = max(asym, math.Sqrt(sq3(clitest1.Sub3f(v3(d), [3]float64{-e[0], e[1], e[2]}))))
			}
		}
		flips := 0
		for _, w := range []float64{-1, 1} {
			moved := bp.posed(t, sl.Name, w, sl.BoneOffsets)
			for i := 0; i+2 < len(idx); i += 3 {
				a, b, c := idx[i], idx[i+1], idx[i+2]
				n0, n1 := triNormal(rest[a], rest[b], rest[c]), triNormal(moved[a], moved[b], moved[c])
				if sq3(n0) > 1e-14 && n0[0]*n1[0]+n0[1]*n1[1]+n0[2]*n1[2] <= 0 {
					flips++
				}
			}
		}
		t.Logf("%s: region %v, max move %.4f, leak %.2g, asym %.2g, flips %d, offsets %d", sl.Name, sl.Region, inside, leak, asym, flips, len(sl.BoneOffsets))
		if leak > 1e-6 {
			t.Errorf("%s moves a vertex outside its region %v by %.3g m", sl.Name, sl.Region, leak)
		}
		if inside < 0.005 {
			t.Errorf("%s moves its region by only %.3g m", sl.Name, inside)
		}
		if asym > 1e-4 {
			t.Errorf("%s: mirrored vertices move %.3g m apart from mirrored", sl.Name, asym)
		}
		if flips > 0 {
			t.Errorf("%s flips %d faces at weight ±1", sl.Name, flips)
		}
	}

	// leg_length with its bone offsets keeps the feet where they stand and raises the head by what the legs gain.
	var legs scenebodyshapes.BodySlider
	for _, sl := range doc.BodyShapes.Sliders {
		if sl.Name == "body_leg_length" {
			legs = sl
		}
	}
	feet := bp.regionWeight(doc.BodyShapes.Bones, []string{"foot", "toe"})
	moved := bp.posed(t, legs.Name, 1, legs.BoneOffsets)
	var footDrift, top0, top1 float64
	for v := range rest {
		if feet[v] > 0.999 {
			footDrift = max(footDrift, math.Abs(moved[v][1]-rest[v][1]))
		}
		top0, top1 = max(top0, rest[v][1]), max(top1, moved[v][1])
	}
	if footDrift > 1e-4 {
		t.Errorf("leg_length moves the feet %.3g m up or down", footDrift)
	}
	if top1-top0 < 0.05 {
		t.Errorf("leg_length raises the top of the body by %.3g m", top1-top0)
	}
}

// writeShellGLB writes, as an unskinned outfit, the side walls of the body's tubes named tubes, pushed out along the body's normals by offset metres.
func writeShellGLB(t *testing.T, path string, body *basebody.Body, tubes []string, offset float64) {
	t.Helper()
	var m render3d.Mesh
	remap := map[int]uint32{}
	vert := func(v int) uint32 {
		if i, ok := remap[v]; ok {
			return i
		}
		p, n := body.Pos[v], body.Nrm[v]
		remap[v] = uint32(len(m.Positions))
		m.Positions = append(m.Positions, bbVec(basebody.V3{p[0] + offset*n[0], p[1] + offset*n[1], p[2] + offset*n[2]}))
		m.Normals = append(m.Normals, bbVec(n))
		return remap[v]
	}
	for qi, q := range body.Quads {
		if body.Cap[qi] || !slices.Contains(tubes, body.Tubes[body.QuadTube[qi]].Name) {
			continue
		}
		a, b, c, d := vert(q[0]), vert(q[1]), vert(q[2]), vert(q[3])
		m.Indices = append(m.Indices, a, b, c, a, c, d)
	}
	layer := scene3d.NewNode("main")
	node := scene3d.NewNode("Shirt")
	_ = layer.AddChild(node)
	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": layer},
		Objects:   map[string]*scene3d.Node{"Shirt": node},
		Drawables: []*scenemodel.Drawable{{Object: "Shirt", Node: node, Parts: []scenemodel.Part{{Mesh: m, MeshID: 1, MaterialID: 1, Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 0.2, Y: 0.35, Z: 0.7, W: 1}, Roughness: 0.8}}}}},
		Meshes:    1,
		Materials: 1,
	}
	data, err := sceneexportglb.EncodeGLBFull(b, nil)
	if err != nil {
		t.Fatalf("EncodeGLBFull: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

type propagateDoc struct {
	Propagate struct {
		Names   []string `json:"names"`
		Outfits []struct {
			File string `json:"file"`
			sceneface.PropagateShapeReport
		} `json:"outfits"`
	} `json:"propagate"`
}

// TestShapePropagateBody checks that kiln shape propagate carries every body slider onto two outfits, each under the same names, and that the outfits keep clear of the body at every slider's weight 1.
func TestShapePropagateBody(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "body.glb")
	body := writeBaseBodyGLB(t, in)
	sliders := filepath.Join(dir, "sliders.glb")
	runBodyShapes(t, in, sliders)
	shirt, pants := filepath.Join(dir, "shirt.glb"), filepath.Join(dir, "pants.glb")
	writeShellGLB(t, shirt, body, []string{"torso"}, 0.012)
	writeShellGLB(t, pants, body, []string{"legL", "legR"}, 0.012)
	outDir := filepath.Join(dir, "dressed")
	code, stdout, stderr := clitest1.RunCapture(t, "shape", "propagate", sliders, "-to", shirt+","+pants, "-o-dir", outDir, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln shape propagate: exit %d\n%s\n%s", code, stdout, stderr)
	}
	var doc propagateDoc
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("decode: %v\n%s", err, stdout)
	}
	if !slices.Equal(doc.Propagate.Names, scenebodyshapes.BodyShapeNames) || len(doc.Propagate.Outfits) != 2 {
		t.Fatalf("propagate %s", stdout)
	}
	// The template body's tubes cross at the armpits and the crotch, where an inflated limb can sweep over the few outfit vertices bound to the other tube.
	const limit = 0.005
	for _, o := range doc.Propagate.Outfits {
		sc, _, err := climesh.LoadMeshInput(o.File)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, s := range sceneface.ListMorphShapes(sc.Built) {
			got = append(got, s.Name)
		}
		if !slices.Equal(got, scenebodyshapes.BodyShapeNames) {
			t.Errorf("%s has morph targets %v, want %v", o.File, got, scenebodyshapes.BodyShapeNames)
		}
		t.Logf("%s: rest %.4f (%d inside)", filepath.Base(o.File), o.Rest.MaxPenetration, o.Rest.InsideVertices)
		for _, p := range o.Penetration {
			t.Logf("  %s: %.4f (%d inside)", p.Name, p.MaxPenetration, p.InsideVertices)
			if p.MaxPenetration > limit {
				t.Errorf("%s pokes %.3g m into the body at %s=1", filepath.Base(o.File), p.MaxPenetration, p.Name)
			}
		}
	}

	// The same inputs give the same bytes.
	again := filepath.Join(dir, "again")
	if code, stdout, stderr := clitest1.RunCapture(t, "shape", "propagate", sliders, "-to", shirt+","+pants, "-o-dir", again); code != clicore.ExitOK {
		t.Fatalf("kiln shape propagate: exit %d\n%s\n%s", code, stdout, stderr)
	}
	for _, name := range []string{"shirt.glb", "pants.glb"} {
		a, _ := os.ReadFile(filepath.Join(outDir, name))
		b, _ := os.ReadFile(filepath.Join(again, name))
		if len(a) == 0 || !bytes.Equal(a, b) {
			t.Errorf("%s differs between two runs", name)
		}
	}
}

// TestMeshAddShapesBodyDeterministic checks that -add-shapes body writes the same bytes on every run.
func TestMeshAddShapesBodyDeterministic(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "body.glb")
	writeBaseBodyGLB(t, in)
	var outs [2][]byte
	for i := range outs {
		out := filepath.Join(dir, "s"+string(rune('a'+i))+".glb")
		runBodyShapes(t, in, out)
		outs[i], _ = os.ReadFile(out)
	}
	if len(outs[0]) == 0 || !bytes.Equal(outs[0], outs[1]) {
		t.Fatal("-add-shapes body writes different bytes on two runs")
	}
}

// TestMeshAddShapesBodyErrors checks the -add-shapes body usage errors.
func TestMeshAddShapesBodyErrors(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "body.glb")
	body := writeBaseBodyGLB(t, in)
	shirt := filepath.Join(dir, "shirt.glb")
	writeShellGLB(t, shirt, body, []string{"torso"}, 0.01)
	sliders := filepath.Join(dir, "sliders.glb")
	runBodyShapes(t, in, sliders)
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"offsets without body", []string{"mesh", in, "-add-shapes", "arkit", "-body-offsets", filepath.Join(dir, "o.json"), "-o", filepath.Join(dir, "x.glb")}, "-body-offsets needs -add-shapes body"},
		{"offsets not json", []string{"mesh", in, "-add-shapes", "body", "-body-offsets", filepath.Join(dir, "o.txt"), "-o", filepath.Join(dir, "x.glb")}, "must end with .json"},
		{"unrigged", []string{"mesh", shirt, "-add-shapes", "body", "-o", filepath.Join(dir, "x.glb")}, "no skin"},
		{"propagate without -to", []string{"shape", "propagate", in}, "requires -to"},
		{"propagate no shapes", []string{"shape", "propagate", in, "-to", shirt, "-o-dir", filepath.Join(dir, "d")}, "matches none"},
		{"propagate over input", []string{"shape", "propagate", sliders, "-to", shirt, "-o-dir", dir}, "would overwrite"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := clitest1.RunCapture(t, tc.args...)
			if code == clicore.ExitOK || !strings.Contains(stdout+stderr, tc.want) {
				t.Fatalf("exit %d, want an error with %q\n%s\n%s", code, tc.want, stdout, stderr)
			}
		})
	}
}

// TestMeshAddShapesBodyKeepsFace checks, on the autorigged clothed figure, that adding the body sliders beside the face sets leaves the face sets' targets as they are without them, and that the sliders find the figure's humanoid bones.
func TestMeshAddShapesBodyKeepsFace(t *testing.T) {
	dir := t.TempDir()
	rigged, _ := clitest4.RigModel(t, dir, filepath.Join("..", "character", "autorig", "testdata", "clothed.obj"))
	face, both := filepath.Join(dir, "face.glb"), filepath.Join(dir, "both.glb")
	if code, st, stderr := clitest1.RunCapture(t, "mesh", rigged, "-add-shapes", "arkit,visemes", "-o", face, "-json"); code != clicore.ExitOK {
		t.Fatalf("mesh -add-shapes arkit,visemes: exit %d\n%s\n%s", code, st, stderr)
	}
	if code, st, stderr := clitest1.RunCapture(t, "mesh", rigged, "-add-shapes", "arkit,visemes,body", "-o", both, "-json"); code != clicore.ExitOK {
		t.Fatalf("mesh -add-shapes arkit,visemes,body: exit %d\n%s\n%s", code, st, stderr)
	}
	targets := func(path string) map[string][]math3d.Vec3 {
		sc, _, err := climesh.LoadMeshInput(path)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string][]math3d.Vec3{}
		for di, d := range sc.Built.Drawables {
			for pi := range d.Parts {
				for _, mt := range d.MorphTargets(pi) {
					key := mt.Name + "/" + string(rune('a'+di)) + string(rune('a'+pi))
					out[key] = mt.Positions
				}
			}
		}
		return out
	}
	a, b := targets(face), targets(both)
	bodyKeys := 0
	for k, pos := range b {
		if strings.HasPrefix(k, "body_") {
			bodyKeys++
			continue
		}
		if !slices.Equal(a[k], pos) {
			t.Errorf("face target %s differs with the body sliders added", k)
		}
	}
	if bodyKeys == 0 || len(b)-bodyKeys != len(a) {
		t.Fatalf("%d face and %d body targets, want the %d face targets and the sliders", len(b)-bodyKeys, bodyKeys, len(a))
	}
}

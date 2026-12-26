package clitests5

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// hmTube is one open tube of a hidemask fixture: rings round axis from origin, wound outward and skinned wholly to joint.
type hmTube struct {
	name        string
	origin      [3]float64
	axis        [3]float64
	radius, len float64
	rings, segs int
	joint       uint16
}

// hmTri is one fixture triangle: the tube it belongs to and its rest centroid.
type hmTri struct {
	tube string
	c    [3]float64
}

// hmSkeleton builds the shared cylinder-man skeleton under root: Hips at y=1, Neck above it, LeftArm and RightArm at the shoulders.
func hmSkeleton(root *scene3d.Node) []*scene3d.Node {
	hips := scene3d.NewNode("Hips")
	hips.SetPosition(math3d.Vec3{Y: 1})
	_ = root.AddChild(hips)
	neck := scene3d.NewNode("Neck")
	neck.SetPosition(math3d.Vec3{Y: 0.5})
	_ = hips.AddChild(neck)
	left := scene3d.NewNode("LeftArm")
	left.SetPosition(math3d.Vec3{X: 0.15, Y: 0.4})
	_ = hips.AddChild(left)
	right := scene3d.NewNode("RightArm")
	right.SetPosition(math3d.Vec3{X: -0.15, Y: 0.4})
	_ = hips.AddChild(right)
	return []*scene3d.Node{hips, neck, left, right}
}

// writeHideMaskModel writes the tubes as one skinned part on the cylinder-man skeleton, with anims played on the joints anim picks, and returns the triangles in index order.
func writeHideMaskModel(t *testing.T, path string, color math3d.Vec4, tubes []hmTube, anim func(joints []*scene3d.Node) []scenemodel.GLBAnimation) []hmTri {
	t.Helper()
	layer := scene3d.NewNode("main")
	root := scene3d.NewNode("rig")
	_ = layer.AddChild(root)
	joints := hmSkeleton(root)
	ibms := make([]math3d.Mat4, len(joints))
	for i, j := range joints {
		ibms[i], _ = j.WorldMatrix().Inverse()
	}
	skin := &scenemodel.Skin{Name: "rig", Joints: joints, InverseBind: ibms}

	var m render3d.Mesh
	ps := &scenemodel.PartSkin{}
	var tris []hmTri
	for _, tb := range tubes {
		ax := tb.axis
		a := [3]float64{0, 1, 0}
		if math.Abs(ax[1]) > 0.9 {
			a = [3]float64{1, 0, 0}
		}
		u := hmNorm(hmCross(ax, a))
		v := hmCross(ax, u)
		base := uint32(len(m.Positions))
		for r := range tb.rings {
			s := tb.len * float64(r) / float64(tb.rings-1)
			for k := range tb.segs {
				ang := 2 * math.Pi * float64(k) / float64(tb.segs)
				var p, n [3]float64
				for c := range 3 {
					n[c] = math.Cos(ang)*u[c] + math.Sin(ang)*v[c]
					p[c] = tb.origin[c] + ax[c]*s + tb.radius*n[c]
				}
				m.Positions = append(m.Positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
				m.Normals = append(m.Normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
				ps.Joints = append(ps.Joints, [4]uint16{tb.joint})
				ps.Weights = append(ps.Weights, math3d.Vec4{X: 1})
			}
		}
		for r := range tb.rings - 1 {
			for k := range tb.segs {
				i0 := base + uint32(r*tb.segs+k)
				i1 := base + uint32(r*tb.segs+(k+1)%tb.segs)
				i2, i3 := i0+uint32(tb.segs), i1+uint32(tb.segs)
				for _, tri := range [2][3]uint32{{i0, i1, i2}, {i1, i3, i2}} {
					p := [3][3]float64{}
					for c, idx := range tri {
						q := m.Positions[idx]
						p[c] = [3]float64{float64(q.X), float64(q.Y), float64(q.Z)}
					}
					cen := [3]float64{(p[0][0] + p[1][0] + p[2][0]) / 3, (p[0][1] + p[1][1] + p[2][1]) / 3, (p[0][2] + p[1][2] + p[2][2]) / 3}
					fn := hmCross([3]float64{p[1][0] - p[0][0], p[1][1] - p[0][1], p[1][2] - p[0][2]}, [3]float64{p[2][0] - p[0][0], p[2][1] - p[0][1], p[2][2] - p[0][2]})
					nrm := m.Normals[tri[0]]
					if fn[0]*float64(nrm.X)+fn[1]*float64(nrm.Y)+fn[2]*float64(nrm.Z) < 0 {
						tri[1], tri[2] = tri[2], tri[1]
					}
					m.Indices = append(m.Indices, tri[0], tri[1], tri[2])
					tris = append(tris, hmTri{tube: tb.name, c: cen})
				}
			}
		}
	}
	meshNode := scene3d.NewNode("mesh")
	_ = root.AddChild(meshNode)
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layer},
		Objects: map[string]*scene3d.Node{"rig": root},
		Drawables: []*scenemodel.Drawable{{
			Object: "rig", Node: meshNode, Skin: skin,
			Parts: []scenemodel.Part{{
				Mesh: m, MeshID: 1, MaterialID: 1, Skin: ps,
				Material: scenemodel.Material{BaseColor: color, Roughness: 0.8},
			}},
		}},
		Skins:     []*scenemodel.Skin{skin},
		Meshes:    1,
		Materials: 1,
	}
	var anims []scenemodel.GLBAnimation
	if anim != nil {
		anims = anim(joints)
	}
	data, err := sceneexportglb.EncodeGLBFull(b, anims)
	if err != nil {
		t.Fatalf("EncodeGLBFull(%s): %v", path, err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return tris
}

func hmCross(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

func hmNorm(a [3]float64) [3]float64 {
	l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

var (
	hmY  = [3]float64{0, 1, 0}
	hmX  = [3]float64{1, 0, 0}
	hmNX = [3]float64{-1, 0, 0}
)

// writeHideMaskFixture writes the cylinder man (torso, neck, arms and legs, with a clip "raise" that lifts the left arm straight up), a jacket (a torso tube open at both ends, its hem 5 cm above the torso's lower end, and a stiff left sleeve skinned to Hips) and pants (a tube round each leg). Garment and body tubes have different segment counts so no ray runs exactly along a garment edge.
func writeHideMaskFixture(t *testing.T, dir string) (body, jacket, pants string, tris []hmTri) {
	t.Helper()
	body, jacket, pants = filepath.Join(dir, "body.glb"), filepath.Join(dir, "jacket.glb"), filepath.Join(dir, "pants.glb")
	tris = writeHideMaskModel(t, body, math3d.Vec4{X: 0.9, Y: 0.62, Z: 0.5, W: 1}, []hmTube{
		{name: "torso", origin: [3]float64{0, 1, 0}, axis: hmY, radius: 0.15, len: 0.5, rings: 11, segs: 16},
		{name: "neck", origin: [3]float64{0, 1.5, 0}, axis: hmY, radius: 0.05, len: 0.15, rings: 4, segs: 8, joint: 1},
		{name: "leftArm", origin: [3]float64{0.15, 1.4, 0}, axis: hmX, radius: 0.05, len: 0.6, rings: 13, segs: 8, joint: 2},
		{name: "rightArm", origin: [3]float64{-0.15, 1.4, 0}, axis: hmNX, radius: 0.05, len: 0.6, rings: 13, segs: 8, joint: 3},
		{name: "leftLeg", origin: [3]float64{0.1, 0, 0}, axis: hmY, radius: 0.06, len: 1, rings: 21, segs: 8},
		{name: "rightLeg", origin: [3]float64{-0.1, 0, 0}, axis: hmY, radius: 0.06, len: 1, rings: 21, segs: 8},
	}, func(joints []*scene3d.Node) []scenemodel.GLBAnimation {
		return []scenemodel.GLBAnimation{{
			Name: "raise", Times: []float32{0, 1},
			Channels: []scenemodel.GLBChannel{{
				Node: joints[2], NodeName: "LeftArm", Path: scenemodel.GLBPathRotation,
				Rotations: []math3d.Quat{math3d.QuatIdentity(), math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, math.Pi/2)},
			}},
		}}
	})
	writeHideMaskModel(t, jacket, math3d.Vec4{X: 0.15, Y: 0.3, Z: 0.65, W: 1}, []hmTube{
		{name: "jacket", origin: [3]float64{0, 1.05, 0}, axis: hmY, radius: 0.19, len: 0.4, rings: 5, segs: 15},
		{name: "sleeve", origin: [3]float64{0.12, 1.4, 0}, axis: hmX, radius: 0.08, len: 0.38, rings: 5, segs: 7},
	}, nil)
	writeHideMaskModel(t, pants, math3d.Vec4{X: 0.2, Y: 0.2, Z: 0.22, W: 1}, []hmTube{
		{name: "leftPant", origin: [3]float64{0.1, 0.2, 0}, axis: hmY, radius: 0.09, len: 0.75, rings: 6, segs: 7},
		{name: "rightPant", origin: [3]float64{-0.1, 0.2, 0}, axis: hmY, radius: 0.09, len: 0.75, rings: 6, segs: 7},
	}, nil)
	return body, jacket, pants, tris
}

type hidemaskDoc struct {
	OK      bool   `json:"ok"`
	Error   string `json:"error"`
	File    string `json:"file"`
	Sidecar string `json:"sidecar"`
	Faces   int    `json:"faces"`
	Poses   []string
	Outfits []struct {
		Name            string `json:"name"`
		Bit             int    `json:"bit"`
		HiddenFaces     int    `json:"hiddenFaces"`
		MaskFaces       int    `json:"maskFaces"`
		FlaggedVertices int    `json:"flaggedVertices"`
	} `json:"outfits"`
}

type hidemaskSidecarDoc struct {
	Attribute string `json:"attribute"`
	Outfits   []struct {
		Name  string `json:"name"`
		Bit   int    `json:"bit"`
		Mask  string `json:"mask"`
		Parts []struct {
			Faces []int `json:"faces"`
		} `json:"parts"`
	} `json:"outfits"`
}

func runHideMask(t *testing.T, args ...string) (int, hidemaskDoc, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run(append([]string{"hidemask"}, args...), nil, &stdout, &stderr)
	var doc hidemaskDoc
	if code != clicore.ExitUsage {
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("json: %v\n%s\n%s", err, stdout.String(), stderr.String())
		}
	}
	return code, doc, stderr.String()
}

func readHideMaskSidecar(t *testing.T, path string) hidemaskSidecarDoc {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var sc hidemaskSidecarDoc
	if err := json.Unmarshal(raw, &sc); err != nil {
		t.Fatal(err)
	}
	return sc
}

// hmRegion names where a fixture triangle lies, for the checks below.
func hmRegion(tr hmTri) string {
	c := tr.c
	switch tr.tube {
	case "torso":
		switch {
		case c[1] > 1.15 && c[1] < 1.33:
			return "covered torso"
		case c[1] > 1.46 || c[1] < 1.1:
			// Above the jacket, below its hem, or within the 4 cm gap of the hem, where a camera looking up under it sees the skin.
			return "open torso"
		}
	case "leftArm":
		switch {
		case c[0] > 0.25 && c[0] < 0.42:
			return "sleeved arm"
		case c[0] > 0.55:
			return "hand"
		}
	case "rightArm":
		return "bare arm"
	case "neck":
		return "neck"
	case "leftLeg", "rightLeg":
		switch {
		case c[1] > 0.35 && c[1] < 0.8:
			return "covered leg"
		case c[1] < 0.15:
			return "foot"
		}
	}
	return ""
}

// hmCount counts, per region, the triangles listed in faces and in all.
func hmCount(tris []hmTri, faces []int) (hidden, all map[string]int) {
	hidden, all = map[string]int{}, map[string]int{}
	for _, tr := range tris {
		all[hmRegion(tr)]++
	}
	for _, f := range faces {
		hidden[hmRegion(tris[f])]++
	}
	return hidden, all
}

func TestHideMaskCLI(t *testing.T) {
	dir := t.TempDir()
	body, jacket, pants, tris := writeHideMaskFixture(t, dir)

	// At rest the jacket hides the torso under it and the sleeved arm, never the open torso, neck, hands or legs; the pants hide the covered legs only.
	out := filepath.Join(dir, "rest.glb")
	side := filepath.Join(dir, "rest.json")
	code, doc, stderr := runHideMask(t, body, "-outfit", jacket+","+pants, "-poses", "rest", "-o", out, "-sidecar", side, "-json")
	if code != clicore.ExitOK || !doc.OK {
		t.Fatalf("exit %d: %+v %s", code, doc, stderr)
	}
	if doc.Faces != len(tris) || len(doc.Outfits) != 2 || doc.Outfits[0].Bit != 0 || doc.Outfits[1].Bit != 1 {
		t.Fatalf("report %+v, fixture has %d triangles", doc, len(tris))
	}
	sc := readHideMaskSidecar(t, side)
	if sc.Attribute != "_HIDE" || len(sc.Outfits) != 2 || len(sc.Outfits[0].Parts) != 1 {
		t.Fatalf("sidecar %+v", sc)
	}
	jh, all := hmCount(tris, sc.Outfits[0].Parts[0].Faces)
	t.Logf("jacket hides %v of %v", jh, all)
	for region, want := range map[string]int{"covered torso": all["covered torso"], "sleeved arm": all["sleeved arm"]} {
		if jh[region] != want || want == 0 {
			t.Errorf("jacket at rest hides %d of %d %s faces", jh[region], want, region)
		}
	}
	for _, region := range []string{"open torso", "hand", "bare arm", "neck", "covered leg", "foot"} {
		if jh[region] != 0 {
			t.Errorf("jacket hides %d %s faces", jh[region], region)
		}
	}
	ph, _ := hmCount(tris, sc.Outfits[1].Parts[0].Faces)
	if ph["covered leg"] != all["covered leg"] || len(sc.Outfits[1].Parts[0].Faces) != ph["covered leg"]+ph[""] {
		t.Errorf("pants hide %v of %v", ph, all)
	}
	for _, region := range []string{"foot", "covered torso", "sleeved arm"} {
		if ph[region] != 0 {
			t.Errorf("pants hide %d %s faces", ph[region], region)
		}
	}
	if doc.Outfits[0].HiddenFaces != len(sc.Outfits[0].Parts[0].Faces) || doc.Outfits[0].MaskFaces == 0 || doc.Outfits[0].MaskFaces > doc.Outfits[0].HiddenFaces {
		t.Errorf("jacket counts %+v", doc.Outfits[0])
	}

	// The bitmask carries one bit per outfit.
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	vals, width, err := sceneclothproxy.ReadVertexAttributeGLB(raw, "_HIDE")
	if err != nil || width != 1 || len(vals) != 1 {
		t.Fatalf("_HIDE: %v width %d, %d primitives", err, width, len(vals))
	}
	seen := map[float32]int{}
	for _, v := range vals[0] {
		seen[v]++
	}
	if seen[1] == 0 || seen[2] == 0 || seen[3] != 0 || seen[0] == 0 || len(seen) != 3 {
		t.Errorf("bitmask values %v", seen)
	}

	// Sampling the clip, which lifts the arm out of the stiff sleeve, keeps the arm; the torso stays hidden.
	allOut := filepath.Join(dir, "all.glb")
	allSide := filepath.Join(dir, "all.json")
	code, adoc, stderr := runHideMask(t, body, "-outfit", jacket, "-poses", "all", "-samples", "5", "-o", allOut, "-sidecar", allSide, "-json")
	if code != clicore.ExitOK || !adoc.OK || len(adoc.Poses) != 6 {
		t.Fatalf("exit %d: %+v %s", code, adoc, stderr)
	}
	ah, _ := hmCount(tris, readHideMaskSidecar(t, allSide).Outfits[0].Parts[0].Faces)
	if ah["sleeved arm"] != 0 || ah["covered torso"] != all["covered torso"] {
		t.Errorf("with every pose the jacket hides %v", ah)
	}
	code, cdoc, _ := runHideMask(t, body, "-outfit", jacket, "-poses", "clip=raise", "-o", filepath.Join(dir, "clip.glb"), "-json")
	if code != clicore.ExitOK || len(cdoc.Poses) != 8 || cdoc.Outfits[0].HiddenFaces != adoc.Outfits[0].HiddenFaces {
		t.Errorf("clip=raise: exit %d %+v", code, cdoc)
	}

	// Vertex mode hides no more than face mode allows here and never the open regions.
	vside := filepath.Join(dir, "v.json")
	code, vdoc, _ := runHideMask(t, body, "-outfit", jacket, "-mode", "vertices", "-o", filepath.Join(dir, "v.glb"), "-sidecar", vside, "-json")
	if code != clicore.ExitOK || vdoc.Outfits[0].HiddenFaces == 0 {
		t.Fatalf("vertices: exit %d %+v", code, vdoc)
	}
	vh, _ := hmCount(tris, readHideMaskSidecar(t, vside).Outfits[0].Parts[0].Faces)
	for _, region := range []string{"open torso", "hand", "bare arm", "neck", "foot"} {
		if vh[region] != 0 {
			t.Errorf("vertex mode hides %d %s faces", vh[region], region)
		}
	}

	// Deterministic: the same call writes the same bytes.
	dir2 := filepath.Join(dir, "again")
	again := filepath.Join(dir2, "rest.glb")
	againSide := filepath.Join(dir2, "rest.json")
	if err := os.MkdirAll(dir2, 0o755); err != nil {
		t.Fatal(err)
	}
	if code, doc, stderr := runHideMask(t, body, "-outfit", jacket+","+pants, "-poses", "rest", "-o", again, "-sidecar", againSide, "-json"); code != clicore.ExitOK {
		t.Fatalf("again: exit %d %+v %s", code, doc, stderr)
	}
	for _, pair := range [][2]string{{out, again}, {side, againSide}} {
		a, _ := os.ReadFile(pair[0])
		b, _ := os.ReadFile(pair[1])
		if !bytes.Equal(a, b) {
			t.Errorf("%s and %s differ", pair[0], pair[1])
		}
	}

	// kiln mask consumes the bit: the jacket's faces go, and the CPU render loses the torso.
	masked := filepath.Join(dir, "masked.glb")
	code, mdoc, stderr := clitest4.RunMask(t, out, "-attr", "_HIDE", "-bit", "0", "-invert", "-o", masked, "-json")
	if code != clicore.ExitOK || !mdoc.OK || mdoc.TrianglesBefore != len(tris) || mdoc.TrianglesAfter != len(tris)-doc.Outfits[0].MaskFaces {
		t.Fatalf("mask: exit %d %+v %s", code, mdoc, stderr)
	}
	before, after := filepath.Join(dir, "before.png"), filepath.Join(dir, "after.png")
	for _, r := range [][2]string{{out, before}, {masked, after}} {
		if code, _, stderr := clitest1.RunCapture(t, "render", r[0], "-size", "64x36", "-device", "cpu", "-o", r[1]); code != clicore.ExitOK {
			t.Fatalf("render %s: exit %d %s", r[0], code, stderr)
		}
	}
	if changed := hmChangedPixels(t, before, after); changed < 20 {
		t.Errorf("masking the jacket's faces changed %d pixels", changed)
	}

	// Both bits at once remove the skin under the jacket and the pants.
	code, both, stderr := clitest4.RunMask(t, out, "-attr", "_HIDE", "-bit", "0,1", "-invert", "-o", filepath.Join(dir, "both.glb"), "-json")
	if code != clicore.ExitOK || both.TrianglesAfter != len(tris)-doc.Outfits[0].MaskFaces-doc.Outfits[1].MaskFaces {
		t.Fatalf("mask both: exit %d %+v %s", code, both, stderr)
	}

	// The single-outfit vertex colour channel masks the same way.
	vc := filepath.Join(dir, "vc.glb")
	if code, doc, stderr := runHideMask(t, body, "-outfit", jacket, "-vcolor-channel", "a", "-o", vc, "-json"); code != clicore.ExitOK || !doc.OK {
		t.Fatalf("vcolor: exit %d %+v %s", code, doc, stderr)
	}
	code, vm, stderr := clitest4.RunMask(t, vc, "-vgroup", "color:a", "-threshold", "0.5", "-invert", "-o", filepath.Join(dir, "vcm.glb"), "-json")
	if code != clicore.ExitOK || vm.TrianglesAfter != mdoc.TrianglesAfter {
		t.Fatalf("color mask: exit %d %+v (attribute mask kept %d) %s", code, vm, mdoc.TrianglesAfter, stderr)
	}

	for _, args := range [][]string{
		{body},
		{body, "-outfit", jacket, "-poses", "some"},
		{body, "-outfit", jacket, "-mode", "edges"},
		{body, "-outfit", jacket, "-samples", "0"},
		{body, "-outfit", jacket, "-offset", "-1"},
		{body, "-outfit", jacket + "," + pants, "-vcolor-channel", "a"},
		{body, "-outfit", jacket, "-vcolor-channel", "x"},
		{body, "-outfit", jacket, "-out-attr", "HIDE"},
		{body, "-outfit", jacket, "-o", filepath.Join(dir, "x.obj")},
	} {
		if code, _, _ := runHideMask(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want usage", args[1:], code)
		}
	}
	if code, doc, _ := runHideMask(t, body, "-outfit", jacket, "-poses", "clip=walk", "-o", filepath.Join(dir, "walk.glb"), "-json"); code == clicore.ExitOK || doc.OK {
		t.Errorf("missing clip: exit %d %+v", code, doc)
	}
	for _, args := range [][]string{
		{out, "-attr", "HIDE"},
		{out, "-attr", "_HIDE", "-joints", "Hips"},
		{out, "-joints", "Hips", "-bit", "1"},
		{out, "-attr", "_HIDE", "-bit", "24"},
		{out, "-attr", "_HIDE", "-bit", "one"},
	} {
		if code, _, _ := clitest4.RunMask(t, args...); code != clicore.ExitUsage {
			t.Errorf("mask %v: exit %d, want usage", args[1:], code)
		}
	}
}

func hmChangedPixels(t *testing.T, a, b string) int {
	t.Helper()
	load := func(p string) image.Image {
		f, err := os.Open(p)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		img, err := png.Decode(f)
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	ia, ib := load(a), load(b)
	n := 0
	for y := ia.Bounds().Min.Y; y < ia.Bounds().Max.Y; y++ {
		for x := ia.Bounds().Min.X; x < ia.Bounds().Max.X; x++ {
			if ia.At(x, y) != ib.At(x, y) {
				n++
			}
		}
	}
	return n
}

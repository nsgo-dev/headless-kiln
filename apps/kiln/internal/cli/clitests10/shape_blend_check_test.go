package clitests10

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// loadFaceTargets returns the morph targets of the single drawable of the model at path, by name.
func loadFaceTargets(t *testing.T, path string) map[string]scenemodel.MorphTarget {
	t.Helper()
	sc, _, err := climesh.LoadMeshInput(path)
	if err != nil || sc == nil || sc.Built == nil || len(sc.Built.Drawables) != 1 {
		t.Fatalf("load %s: %v", path, err)
	}
	d := sc.Built.Drawables[0]
	out := map[string]scenemodel.MorphTarget{}
	for i, n := range d.MorphTargetNames() {
		out[n] = d.MorphTargets(0)[i]
	}
	return out
}

// TestShapeBlendFromShape checks Blender's Blend from Shape: interpolating moves -factor of the way from the target to the source, -add adds -factor of the source's offset, and the other targets are untouched.
func TestShapeBlendFromShape(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "face.glb")
	clitest3.WriteShapeTestGLB(t, src)
	before := loadFaceTargets(t, src)
	smile, brow := before["smile"], before["browUp"]

	near := func(a, b math3d.Vec3) bool {
		return math.Abs(float64(a.X-b.X)) < 1e-6 && math.Abs(float64(a.Y-b.Y)) < 1e-6 && math.Abs(float64(a.Z-b.Z)) < 1e-6
	}
	for _, tc := range []struct {
		name string
		args []string
		want func(s, b math3d.Vec3) math3d.Vec3
	}{
		{"interpolate", []string{"-factor", "0.25"}, func(s, b math3d.Vec3) math3d.Vec3 { return s.Add(b.Sub(s).Scale(0.25)) }},
		{"add", []string{"-factor", "0.5", "-add"}, func(s, b math3d.Vec3) math3d.Vec3 { return s.Add(b.Scale(0.5)) }},
		{"subtract", []string{"-factor", "-1", "-add"}, func(s, b math3d.Vec3) math3d.Vec3 { return s.Sub(b) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, tc.name+".glb")
			res := clitest4.RunShape(t, append([]string{"blend", "-target", "smile", "-blend-from", "browUp", "-o", out}, append(tc.args, src)...)...)
			if res.Blend == nil || res.Blend.Target != "smile" || res.Blend.From != "browUp" || res.Blend.Vertices == 0 {
				t.Fatalf("blend report %+v", res.Blend)
			}
			after := loadFaceTargets(t, out)
			for v := range smile.Positions {
				if got, want := after["smile"].Positions[v], tc.want(smile.Positions[v], brow.Positions[v]); !near(got, want) {
					t.Errorf("smile vertex %d = %v, want %v", v, got, want)
				}
			}
			if !slices.Equal(after["browUp"].Positions, brow.Positions) || !slices.Equal(after["tiny"].Positions, before["tiny"].Positions) {
				t.Error("blend changed a target other than -target")
			}
			if after["smile"].Normals == nil {
				t.Error("blend dropped smile's normal deltas")
			}
		})
	}

	// factor 1 without -add makes the target a copy of the source.
	full := filepath.Join(dir, "full.glb")
	clitest4.RunShape(t, "blend", "-target", "smile", "-blend-from", "browUp", "-o", full, src)
	for v, p := range loadFaceTargets(t, full)["smile"].Positions {
		if !near(p, brow.Positions[v]) {
			t.Errorf("full blend vertex %d = %v, want %v", v, p, brow.Positions[v])
		}
	}

	for _, args := range [][]string{
		{"shape", "blend", "-target", "smile", src},
		{"shape", "blend", "-target", "smile", "-blend-from", "smile", src},
		{"shape", "blend", "-target", "smile", "-blend-from", "nope", "-o", filepath.Join(dir, "x.glb"), src},
		{"shape", "blend", "-target", "smile", "-blend-from", "browUp", "-factor", "NaN", src},
		{"shape", "blend", "-target", "smile", "-blend-from", "browUp", "-weights", "a=1", src},
	} {
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("kiln %s: exit %d, want usage; stderr %s", strings.Join(args, " "), code, stderr)
		}
	}
}

// writeNamedShapesGLB writes a one-triangle model with a small morph target for each of names.
func writeNamedShapesGLB(t *testing.T, path string, names []string) {
	t.Helper()
	root := scene3d.NewNode("main")
	n := scene3d.NewNode("head")
	_ = root.AddChild(n)
	d := &scenemodel.Drawable{Node: n, Object: "head", Parts: []scenemodel.Part{{
		Mesh: render3d.Mesh{
			Positions: []math3d.Vec3{{X: -0.1}, {X: 0.1}, {Y: 0.1}},
			Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}},
			Indices:   []uint32{0, 1, 2},
		},
		MeshID: 1, Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5}, MaterialID: 1,
	}}}
	targets := make([]scenemodel.MorphTarget, len(names))
	for i, name := range names {
		targets[i] = scenemodel.MorphTarget{Name: name, Positions: []math3d.Vec3{{Z: 0.01}, {}, {}}}
	}
	if err := d.SetMorphTargets(0, targets); err != nil {
		t.Fatal(err)
	}
	b := &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{"head": n}, Drawables: []*scenemodel.Drawable{d}, Meshes: 1, Materials: 1}
	data, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestShapeCheckARKit checks a face exported with Maya namespaces and _L/_R sides against ARKit's 52: it fails, names each misnamed shape's rename and the missing ones, and once renamed with the suggested -map it passes.
func TestShapeCheckARKit(t *testing.T) {
	dir := t.TempDir()
	var names []string
	for _, n := range scenecore1.ARKitShapeNames {
		switch n {
		case "tongueOut":
			continue // missing
		case "eyeBlinkLeft":
			n = "blendShape1.eyeBlink_L"
		case "eyeBlinkRight":
			n = "EyeBlink.R"
		case "jawOpen":
			n = "JawOpen"
		case "mouthSmileLeft":
			n = "mouth_smile_left"
		}
		names = append(names, n)
	}
	names = append(names, "custom_corrective")
	face := filepath.Join(dir, "face.glb")
	writeNamedShapesGLB(t, face, names)

	code, stdout, stderr := clitest1.RunCapture(t, "shape", "check", "-json", face)
	if code == clicore.ExitOK {
		t.Fatalf("check passed a face missing tongueOut: %s", stdout)
	}
	var res climesh.ShapeResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("unmarshal: %v\n%s\n%s", err, stdout, stderr)
	}
	c := res.Check
	if c == nil || c.Set != "arkit" || c.Expected != 52 || len(c.Present) != 47 {
		t.Fatalf("check report %+v", c)
	}
	wantMis := []sceneface.ShapeRename{
		{Old: "blendShape1.eyeBlink_L", New: "eyeBlinkLeft"},
		{Old: "EyeBlink.R", New: "eyeBlinkRight"},
		{Old: "JawOpen", New: "jawOpen"},
		{Old: "mouth_smile_left", New: "mouthSmileLeft"},
	}
	if !slices.Equal(c.Misnamed, wantMis) || !slices.Equal(c.Missing, []string{"tongueOut"}) || !slices.Equal(c.Extra, []string{"custom_corrective"}) {
		t.Fatalf("misnamed %v missing %v extra %v", c.Misnamed, c.Missing, c.Extra)
	}
	var codes []string
	for _, d := range res.Diagnostics {
		codes = append(codes, d.Code)
	}
	if !slices.Contains(codes, diag.CodeShapeSetMisnamed) || !slices.Contains(codes, diag.CodeShapeSetMissing) {
		t.Fatalf("diagnostics %v", codes)
	}

	renamed := filepath.Join(dir, "renamed.glb")
	clitest4.RunShape(t, "rename", "-map", c.Map, "-o", renamed, face)
	code, stdout, _ = clitest1.RunCapture(t, "shape", "check", "-json", renamed)
	var after climesh.ShapeResult
	if err := json.Unmarshal([]byte(stdout), &after); err != nil {
		t.Fatal(err)
	}
	if len(after.Check.Misnamed) != 0 || len(after.Check.Present) != 51 || code == clicore.ExitOK {
		t.Fatalf("after rename: exit %d, %+v", code, after.Check)
	}

	full := filepath.Join(dir, "full.glb")
	writeNamedShapesGLB(t, full, scenecore1.ARKitShapeNames)
	if code, stdout, stderr := clitest1.RunCapture(t, "shape", "check", full); code != clicore.ExitOK || !strings.Contains(stdout, "52/52 present") {
		t.Fatalf("complete face: exit %d stdout %s stderr %s", code, stdout, stderr)
	}
}

// TestShapeCheckVisemes checks the viseme set accepts names without the viseme_ prefix as misnamed and rejects an unknown set.
func TestShapeCheckVisemes(t *testing.T) {
	dir := t.TempDir()
	face := filepath.Join(dir, "v.glb")
	writeNamedShapesGLB(t, face, append(slices.Clone(scenecore1.VisemeShapeNames[1:]), "sil"))
	code, stdout, _ := clitest1.RunCapture(t, "shape", "check", "-set", "visemes", "-json", face)
	var res climesh.ShapeResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatal(err)
	}
	if code == clicore.ExitOK || !slices.Equal(res.Check.Misnamed, []sceneface.ShapeRename{{Old: "sil", New: "viseme_sil"}}) || len(res.Check.Missing) != 0 {
		t.Fatalf("exit %d, %+v", code, res.Check)
	}
	for _, args := range [][]string{
		{"shape", "check", "-set", "vrm", face},
		{"shape", "check", "-o", filepath.Join(dir, "x.glb"), face},
	} {
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("kiln %s: exit %d, want usage; stderr %s", strings.Join(args, " "), code, stderr)
		}
	}
}

// writeTwoMeshShapesGLB writes two one-triangle meshes, a and b, with morph targets aShapes and bShapes, each moving the first vertex by 0.01 times its 1-based index along Z.
func writeTwoMeshShapesGLB(t *testing.T, path string, aShapes, bShapes []string) {
	t.Helper()
	root := scene3d.NewNode("main")
	b := &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{}, Meshes: 2, Materials: 1}
	for i, shapes := range [][]string{aShapes, bShapes} {
		name := string(rune('a' + i))
		n := scene3d.NewNode(name)
		_ = root.AddChild(n)
		x := float32(i)
		d := &scenemodel.Drawable{Node: n, Object: name, Parts: []scenemodel.Part{{
			Mesh: render3d.Mesh{
				Positions: []math3d.Vec3{{X: x - 0.1}, {X: x + 0.1}, {X: x, Y: 0.1}},
				Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}},
				Indices:   []uint32{0, 1, 2},
			},
			MeshID: uint32(i + 1), Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5}, MaterialID: 1,
		}}}
		targets := make([]scenemodel.MorphTarget, len(shapes))
		for k, s := range shapes {
			targets[k] = scenemodel.MorphTarget{Name: s, Positions: []math3d.Vec3{{Z: 0.01 * float32(k+1)}, {}, {}}}
		}
		if err := d.SetMorphTargets(0, targets); err != nil {
			t.Fatal(err)
		}
		b.Objects[name] = n
		b.Drawables = append(b.Drawables, d)
	}
	data, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestShapeBlendSkipsMeshesWithoutSource checks that blend, like Blender's within one mesh, leaves the target unchanged on a mesh without the source and warns about it, and fails when no mesh has both.
func TestShapeBlendSkipsMeshesWithoutSource(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "two.glb")
	writeTwoMeshShapesGLB(t, src, []string{"smile", "browUp"}, []string{"smile"})
	out := filepath.Join(dir, "out.glb")
	res := clitest4.RunShape(t, "blend", "-target", "smile", "-blend-from", "browUp", "-factor", "0.5", "-o", out, src)
	if !slices.Equal(res.Blend.Drawables, []string{"a"}) || !slices.Equal(res.Blend.Skipped, []string{"b"}) {
		t.Fatalf("drawables %v skipped %v", res.Blend.Drawables, res.Blend.Skipped)
	}
	if len(res.Diagnostics) != 1 || res.Diagnostics[0].Code != diag.CodeShapeBlendSkipped || res.Diagnostics[0].Severity != diag.Warning {
		t.Fatalf("diagnostics %+v", res.Diagnostics)
	}
	sc, _, err := climesh.LoadMeshInput(out)
	if err != nil || sc == nil || len(sc.Built.Drawables) != 2 {
		t.Fatalf("load %s: %v", out, err)
	}
	for _, d := range sc.Built.Drawables {
		got := clitest3.MorphByName(t, d, "smile").Positions[0].Z
		want := float32(0.01) // b keeps its own smile
		if d.MorphTargetIndex("browUp") >= 0 {
			want = 0.015 // a: halfway from 0.01 to 0.02
		}
		if math.Abs(float64(got-want)) > 1e-6 {
			t.Errorf("%s smile z = %v, want %v", d.Object, got, want)
		}
	}

	apart := filepath.Join(dir, "apart.glb")
	writeTwoMeshShapesGLB(t, apart, []string{"smile"}, []string{"browUp"})
	if code, _, stderr := clitest1.RunCapture(t, "shape", "blend", "-target", "smile", "-blend-from", "browUp", "-o", out, apart); code != clicore.ExitUsage || !strings.Contains(stderr, "no mesh has both") {
		t.Fatalf("no shared mesh: exit %d stderr %s", code, stderr)
	}
}

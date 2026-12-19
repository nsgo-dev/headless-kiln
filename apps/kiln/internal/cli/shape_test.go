package cli

import (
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
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/lod/sceneface"
)

func writeShapeTestGLB(t *testing.T, path string) {
	t.Helper()
	root := scene3d.NewNode("main")
	n := scene3d.NewNode("face")
	_ = root.AddChild(n)
	mesh := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -0.5, Y: 0, Z: 0},
			{X: 0.5, Y: 0, Z: 0},
			{X: -0.01, Y: 1, Z: 0},
			{X: 0.01, Y: 1, Z: 0},
		},
		Normals: []math3d.Vec3{
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
		},
		Indices: []uint32{0, 1, 2, 1, 3, 2},
	}
	d := &scenemodel.Drawable{
		Node:   n,
		Object: "face",
		Parts: []scenemodel.Part{{
			Mesh:       mesh,
			MeshID:     1,
			Material:   scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5},
			MaterialID: 1,
		}},
	}
	targets := []scenemodel.MorphTarget{
		{
			Name: "smile",
			Positions: []math3d.Vec3{
				{X: -0.1, Y: 0.2, Z: 0},
				{X: 0.1, Y: 0.2, Z: 0},
				{X: 0, Y: 0.05, Z: 0},
				{X: 0, Y: 0.05, Z: 0},
			},
			Normals: []math3d.Vec3{
				{X: -0.1, Y: 0, Z: 0},
				{X: 0.1, Y: 0, Z: 0},
				{},
				{},
			},
		},
		{
			Name: "browUp",
			Positions: []math3d.Vec3{
				{},
				{},
				{X: 0, Y: 0.3, Z: 0.05},
				{X: 0, Y: 0.3, Z: 0.05},
			},
		},
		{
			Name:      "tiny",
			Positions: []math3d.Vec3{{X: 1e-6}, {}, {}, {}},
		},
	}
	if err := d.SetMorphTargets(0, targets); err != nil {
		t.Fatal(err)
	}
	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"face": n},
		Drawables: []*scenemodel.Drawable{d},
		Meshes:    1,
		Materials: 1,
	}
	data, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestShapeCLIListMixSplitMirrorPruneRenameNormalize(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "face.glb")
	writeShapeTestGLB(t, src)

	// 1. list (text + json)
	code, stdout, stderr := runCapture(t, "shape", "list", src)
	if code != ExitOK {
		t.Fatalf("shape list text failed (%d): %s", code, stderr)
	}
	if !strings.Contains(stdout, "smile") || !strings.Contains(stdout, "browUp") || !strings.Contains(stdout, "tiny") {
		t.Fatalf("shape list text missing targets:\n%s", stdout)
	}

	code, stdout, stderr = runCapture(t, "shape", "list", "-json", src)
	if code != ExitOK {
		t.Fatalf("shape list json failed (%d): %s", code, stderr)
	}
	var listRes shapeResult
	if err := json.Unmarshal([]byte(stdout), &listRes); err != nil {
		t.Fatalf("unmarshal list json: %v\n%s", err, stdout)
	}
	if !listRes.OK || len(listRes.Shapes) != 3 || listRes.Shapes[0].Name != "smile" || listRes.Shapes[0].Vertices != 4 {
		t.Fatalf("unexpected list result: %+v", listRes)
	}

	// 2. mix -> new target
	mixed := filepath.Join(dir, "mixed.glb")
	code, stdout, stderr = runCapture(t, "shape", "mix", "-weights", "smile=0.6,browUp=0.4", "-name", "happy", "-o", mixed, "-json", src)
	if code != ExitOK {
		t.Fatalf("shape mix failed (%d): %s", code, stderr)
	}
	var mixRes shapeResult
	if err := json.Unmarshal([]byte(stdout), &mixRes); err != nil {
		t.Fatal(err)
	}
	if !mixRes.OK || mixRes.Mix == nil || mixRes.Mix.Name != "happy" || mixRes.Mix.Vertices != 4 {
		t.Fatalf("unexpected mix result: %+v", mixRes)
	}

	// 2b. mix -bake
	baked := filepath.Join(dir, "baked.glb")
	code, _, stderr = runCapture(t, "shape", "mix", "-weights", "smile=1", "-bake", "-o", baked, src)
	if code != ExitOK {
		t.Fatalf("shape mix -bake failed (%d): %s", code, stderr)
	}

	// 3. split with falloff
	splitOut := filepath.Join(dir, "split.glb")
	code, stdout, stderr = runCapture(t, "shape", "split", "-target", "smile", "-falloff", "0.02", "-suffix-l", "_Left", "-suffix-r", "_Right", "-o", splitOut, "-json", mixed)
	if code != ExitOK {
		t.Fatalf("shape split failed (%d): %s", code, stderr)
	}
	var splitRes shapeResult
	if err := json.Unmarshal([]byte(stdout), &splitRes); err != nil {
		t.Fatal(err)
	}
	if !splitRes.OK || splitRes.Split == nil || splitRes.Split.Left != "smile_Left" || splitRes.Split.Right != "smile_Right" {
		t.Fatalf("unexpected split result: %+v", splitRes)
	}

	// 4. mirror
	mirOut := filepath.Join(dir, "mirrored.glb")
	code, stdout, stderr = runCapture(t, "shape", "mirror", "-target", "smile_Left", "-name", "smile_Mirrored", "-o", mirOut, "-json", splitOut)
	if code != ExitOK {
		t.Fatalf("shape mirror failed (%d): %s", code, stderr)
	}
	var mirRes shapeResult
	if err := json.Unmarshal([]byte(stdout), &mirRes); err != nil {
		t.Fatal(err)
	}
	if !mirRes.OK || mirRes.Mirror == nil || mirRes.Mirror.Name != "smile_Mirrored" || mirRes.Mirror.MaxMatchDist > 1e-4 {
		t.Fatalf("unexpected mirror result: %+v", mirRes)
	}

	// 5. prune by threshold + explicit drop
	prunedOut := filepath.Join(dir, "pruned.glb")
	code, stdout, stderr = runCapture(t, "shape", "prune", "-threshold", "1e-5", "-drop", "happy", "-o", prunedOut, "-json", mirOut)
	if code != ExitOK {
		t.Fatalf("shape prune failed (%d): %s", code, stderr)
	}
	var pruneRes shapeResult
	if err := json.Unmarshal([]byte(stdout), &pruneRes); err != nil {
		t.Fatal(err)
	}
	if !pruneRes.OK || pruneRes.Prune == nil || len(pruneRes.Prune.Removed) != 2 {
		t.Fatalf("unexpected prune result: %+v", pruneRes)
	}

	// 6. rename (simultaneous swap)
	renamedOut := filepath.Join(dir, "renamed.glb")
	code, stdout, stderr = runCapture(t, "shape", "rename", "-map", "smile=browUp,browUp=smile", "-o", renamedOut, "-json", prunedOut)
	if code != ExitOK {
		t.Fatalf("shape rename failed (%d): %s", code, stderr)
	}
	var renameRes shapeResult
	if err := json.Unmarshal([]byte(stdout), &renameRes); err != nil {
		t.Fatal(err)
	}
	if !renameRes.OK || renameRes.Rename == nil || len(renameRes.Rename.Renamed) != 2 {
		t.Fatalf("unexpected rename result: %+v", renameRes)
	}

	// 7. normalize
	normOut := filepath.Join(dir, "norm.glb")
	code, stdout, stderr = runCapture(t, "shape", "normalize", "-scale", "2", "-max-delta", "0.1", "-o", normOut, "-json", renamedOut)
	if code != ExitOK {
		t.Fatalf("shape normalize failed (%d): %s", code, stderr)
	}
	var normRes shapeResult
	if err := json.Unmarshal([]byte(stdout), &normRes); err != nil {
		t.Fatal(err)
	}
	if !normRes.OK || normRes.Normalize == nil || normRes.Normalize.MaxDelta > 0.1+1e-6 {
		t.Fatalf("unexpected normalize result: %+v", normRes)
	}
}

func TestShapeCLICorrectiveWithEmbeddedAnim(t *testing.T) {
	dir := t.TempDir()
	rigPath := filepath.Join(dir, "arm.glb")
	sculptPath := filepath.Join(dir, "arm_sculpt.glb")
	outPath := filepath.Join(dir, "arm_corrective.glb")

	// Build a two-bone rigged arm with an embedded glTF clip "bend" rotating Forearm 0 -> 90 deg over 1.0s.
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
	skin := &scenemodel.Skin{
		Joints:      []*scene3d.Node{upper, forearm},
		InverseBind: []math3d.Mat4{ibm0, ibm1},
	}
	baseMesh := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0.1, Y: 0.5, Z: 0},
			{X: 0.1, Y: 1.0, Z: 0.1},
			{X: -0.1, Y: 1.0, Z: -0.1},
			{X: 0.1, Y: 1.5, Z: 0},
		},
		Normals: []math3d.Vec3{
			{X: 1, Y: 0, Z: 0},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: -1},
			{X: 1, Y: 0, Z: 0},
		},
		Indices: []uint32{0, 1, 2, 1, 3, 2},
	}
	d := &scenemodel.Drawable{
		Node:   meshNode,
		Object: "arm",
		Skin:   skin,
		Parts: []scenemodel.Part{{
			Mesh:       baseMesh,
			MeshID:     1,
			Material:   scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5},
			MaterialID: 1,
			Skin: &scenemodel.PartSkin{
				Joints:  [][4]uint16{{0, 1, 0, 0}, {0, 1, 0, 0}, {0, 1, 0, 0}, {1, 0, 0, 0}},
				Weights: []math3d.Vec4{{X: 1}, {X: 0.5, Y: 0.5}, {X: 0.5, Y: 0.5}, {X: 1}},
			},
		}},
	}
	rigBuilt := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"arm": meshNode},
		Drawables: []*scenemodel.Drawable{d},
		Skins:     []*scenemodel.Skin{skin},
		Meshes:    1,
		Materials: 1,
	}

	q90 := math3d.QuatFromEulerXYZ(0, 0, float32(math.Pi/2))
	bendAnim := scenemodel.GLBAnimation{
		Name:  "bend",
		Times: []float32{0, 1},
		Channels: []scenemodel.GLBChannel{{
			Node:      forearm,
			Path:      scenemodel.GLBPathRotation,
			Rotations: []math3d.Quat{math3d.QuatIdentity(), q90},
		}},
	}
	rigBytes, _, err := sceneexportglb.ExportGLB(rigBuilt, []scenemodel.GLBAnimation{bendAnim})
	if err != nil {
		t.Fatalf("ExportGLB rig: %v", err)
	}
	if err := os.WriteFile(rigPath, rigBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	// Build sculpted target mesh at t=1.0 (Forearm bent 90 deg).
	forearm.SetRotation(q90)
	posedMesh, posedMat := d.PosedMesh(0)
	sculptPos := make([]math3d.Vec3, len(posedMesh.Positions))
	for v := range posedMesh.Positions {
		wp := posedMat.TransformPoint(posedMesh.Positions[v])
		if v == 1 || v == 2 {
			wp = wp.Add(math3d.Vec3{X: 0.04, Y: 0.07, Z: 0.02})
		}
		sculptPos[v] = wp
	}
	writeTestGLB(t, sculptPath, "arm", render3d.Mesh{
		Positions: sculptPos,
		Normals:   posedMesh.Normals,
		Indices:   baseMesh.Indices,
	}, nil)

	// Run kiln shape corrective -sculpt <sculptPath> -anim bend -t 1.0 -name elbow_fix
	code, stdout, stderr := runCapture(t, "shape", "corrective",
		"-sculpt", sculptPath,
		"-anim", "bend",
		"-t", "1.0",
		"-name", "elbow_fix",
		"-o", outPath,
		"-json",
		rigPath,
	)
	if code != ExitOK {
		t.Fatalf("shape corrective failed (%d): %s", code, stderr)
	}
	var res shapeResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("unmarshal corrective json: %v\n%s", err, stdout)
	}
	if !res.OK || res.Corrective == nil || res.Corrective.Name != "elbow_fix" || res.Corrective.Vertices != 2 {
		t.Fatalf("unexpected corrective result: %+v", res)
	}

	// Reload output GLB and verify:
	// 1. Embedded clip "bend" is still present.
	// 2. Rig was saved in rest pose, and posing at t=1.0 with elbow_fix=1.0 reproduces sculptPos.
	reloaded, ds, err := loadMeshInput(outPath)
	if err != nil || reloaded == nil || reloaded.Built == nil {
		t.Fatalf("reload corrective GLB: err=%v ds=%v", err, ds)
	}
	if _, ok := scenecore5.GLTFClipDuration(reloaded.Built, "bend"); !ok {
		t.Fatalf("embedded animation clip 'bend' was not preserved in corrective output")
	}
	if _, err := scenecore5.PoseGLTFClip(reloaded.Built, "bend", 1.0); err != nil {
		t.Fatalf("PoseGLTFClip on reloaded output: %v", err)
	}
	rd := reloaded.Built.Drawables[0]
	idx := rd.MorphTargetIndex("elbow_fix")
	if idx < 0 {
		t.Fatalf("missing corrective target 'elbow_fix' in reloaded GLB")
	}
	w := make([]float32, len(rd.MorphTargetNames()))
	w[idx] = 1
	if err := rd.SetMorphWeights(w); err != nil {
		t.Fatal(err)
	}
	gotMesh, gotMat := rd.PosedMesh(0)
	for v := range sculptPos {
		gotW := gotMat.TransformPoint(gotMesh.Positions[v])
		if diff := gotW.Sub(sculptPos[v]).Len(); diff > 1e-3 {
			t.Fatalf("reloaded v%d with elbow_fix=1: got %v, want %v (err=%v)", v, gotW, sculptPos[v], diff)
		}
	}
}

func TestShapeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "face.glb")
	writeShapeTestGLB(t, src)

	cases := [][]string{
		{"shape"},
		{"shape", "bogus", src},
		{"shape", "list", "-o", "out.glb", src},
		{"shape", "mix", "-weights", "smile=1", "-name", "a", "-bake", src},
		{"shape", "corrective", "-sculpt", src, "-name", "c", "-anim", "a", "-frame", "1", "-t", "0.5", src},
	}
	for _, args := range cases {
		code, _, _ := runCapture(t, args...)
		if code != ExitUsage {
			t.Errorf("kiln %s: got exit %d, want ExitUsage (%d)", strings.Join(args, " "), code, ExitUsage)
		}
	}
}

func TestShapeCLICompress(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "face.glb")
	writeShapeTestGLB(t, src)
	list := func(path string) []sceneface.MorphShapeInfo {
		t.Helper()
		code, stdout, stderr := runCapture(t, "shape", "list", "-json", path)
		if code != ExitOK {
			t.Fatalf("shape list %s (%d): %s", path, code, stderr)
		}
		var res shapeResult
		if err := json.Unmarshal([]byte(stdout), &res); err != nil {
			t.Fatal(err)
		}
		return res.Shapes
	}
	before := list(src)
	srcBytes, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}

	for _, q := range []string{"float", "int16"} {
		out := filepath.Join(dir, "face-"+q+".glb")
		code, stdout, stderr := runCapture(t, "shape", "compress", "-quantize", q, "-o", out, "-json", src)
		if code != ExitOK {
			t.Fatalf("shape compress -quantize %s (%d): %s", q, code, stderr)
		}
		var res shapeResult
		if err := json.Unmarshal([]byte(stdout), &res); err != nil {
			t.Fatal(err)
		}
		if !res.OK || res.Compress == nil || len(res.Compress.Targets) != 3 {
			t.Fatalf("-quantize %s: %+v", q, res.Compress)
		}
		// On four vertices the extension's JSON outweighs what int16 saves, so only the target data has to shrink.
		var dataBefore, dataAfter int
		for _, tc := range res.Compress.Targets {
			dataBefore, dataAfter = dataBefore+tc.BytesBefore, dataAfter+tc.BytesAfter
		}
		if dataAfter >= dataBefore || q == "float" && res.Bytes >= len(srcBytes) {
			t.Errorf("-quantize %s: target data %d -> %d bytes, file %d -> %d", q, dataBefore, dataAfter, len(srcBytes), res.Bytes)
		}
		// tiny moves 1e-6 m, under the default tolerance: it stays a target with nothing stored.
		if tiny := res.Compress.Targets[2]; tiny.Name != "tiny" || tiny.Moved != 0 || tiny.BytesAfter != 0 {
			t.Errorf("-quantize %s: tiny %+v", q, tiny)
		}
		if browUp := res.Compress.Targets[1]; browUp.Moved != 2 {
			t.Errorf("-quantize %s: browUp %+v", q, browUp)
		}
		after := list(out)
		if len(after) != len(before) {
			t.Fatalf("-quantize %s: kiln lists %d shapes, want %d", q, len(after), len(before))
		}
		for i := range before {
			if after[i].Name != before[i].Name || math.Abs(after[i].MaxDelta-before[i].MaxDelta) > 1e-4 {
				t.Errorf("-quantize %s shape %d: %+v, want %+v", q, i, after[i], before[i])
			}
		}
	}

	code, stdout, stderr := runCapture(t, "shape", "compress", "-o", filepath.Join(dir, "text.glb"), src)
	if code != ExitOK || !strings.Contains(stdout, "face/smile: 4/4 vertices moved") {
		t.Errorf("text output (%d): %s%s", code, stdout, stderr)
	}
	for _, args := range [][]string{
		{"shape", "compress", "-quantize", "int4", src},
		{"shape", "compress", "-tolerance", "-1", src},
		{"shape", "compress", "-normal-tolerance", "NaN", src},
		{"shape", "compress", filepath.Join(dir, "face.gltf")},
		{"shape", "list", "-quantize", "int8", src},
	} {
		if code, _, _ := runCapture(t, args...); code != ExitUsage {
			t.Errorf("%v: exit %d, want usage error", args, code)
		}
	}
}

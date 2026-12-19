package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authormeshchest"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
)

func writeHitboxTestBoxesGLB(t *testing.T, path string, boxes [][6]float32) {
	t.Helper()
	var positions []math3d.Vec3
	var indices []uint32
	for _, b := range boxes {
		minX, minY, minZ, maxX, maxY, maxZ := b[0], b[1], b[2], b[3], b[4], b[5]
		v := []math3d.Vec3{
			{X: minX, Y: minY, Z: minZ},
			{X: maxX, Y: minY, Z: minZ},
			{X: maxX, Y: maxY, Z: minZ},
			{X: minX, Y: maxY, Z: minZ},
			{X: minX, Y: minY, Z: maxZ},
			{X: maxX, Y: minY, Z: maxZ},
			{X: maxX, Y: maxY, Z: maxZ},
			{X: minX, Y: maxY, Z: maxZ},
		}
		idx := []uint32{
			0, 2, 1, 0, 3, 2,
			4, 5, 6, 4, 6, 7,
			0, 1, 5, 0, 5, 4,
			2, 3, 7, 2, 7, 6,
			0, 4, 7, 0, 7, 3,
			1, 2, 6, 1, 6, 5,
		}
		base := uint32(len(positions))
		positions = append(positions, v...)
		for _, k := range idx {
			indices = append(indices, base+k)
		}
	}
	normals := make([]math3d.Vec3, len(positions))
	for i := range normals {
		normals[i] = math3d.Vec3{Y: 1}
	}
	root := scene3d.NewNode("main")
	obj := scene3d.NewNode("mesh")
	if err := root.AddChild(obj); err != nil {
		t.Fatal(err)
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"mesh": obj},
		Drawables: []*scenemodel.Drawable{{
			Node:   obj,
			Object: "mesh",
			Parts: []scenemodel.Part{{
				Mesh:       render3d.Mesh{Positions: positions, Normals: normals, Indices: indices},
				MeshID:     1,
				MaterialID: 1,
				Material:   scenemodel.Material{Name: "mat", BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1}, Roughness: 0.5},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	glb, err := sceneexportglb.EncodeGLBFull(built, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeTestRiggedHumanoidGLB(t *testing.T, path string) {
	t.Helper()
	type bdef struct {
		name   string
		parent int
		pos    math3d.Vec3
		box    [6]float32
	}
	defs := []bdef{
		{name: "Hips", parent: -1, pos: math3d.Vec3{X: 0, Y: 0.90, Z: 0}, box: [6]float32{-0.15, 0.80, -0.10, 0.15, 1.00, 0.10}},
		{name: "Chest", parent: 0, pos: math3d.Vec3{X: 0, Y: 1.25, Z: 0}, box: [6]float32{-0.18, 1.02, -0.11, 0.18, 1.48, 0.11}},
		{name: "Head", parent: 1, pos: math3d.Vec3{X: 0, Y: 1.62, Z: 0}, box: [6]float32{-0.10, 1.52, -0.10, 0.10, 1.76, 0.10}},
		{name: "UpperArm_L", parent: 1, pos: math3d.Vec3{X: 0.22, Y: 1.40, Z: 0}, box: [6]float32{0.20, 1.15, -0.05, 0.30, 1.44, 0.05}},
		{name: "Forearm_L", parent: 3, pos: math3d.Vec3{X: 0.25, Y: 1.14, Z: 0}, box: [6]float32{0.21, 0.88, -0.04, 0.29, 1.14, 0.04}},
		{name: "UpperArm_R", parent: 1, pos: math3d.Vec3{X: -0.22, Y: 1.40, Z: 0}, box: [6]float32{-0.30, 1.15, -0.05, -0.20, 1.44, 0.05}},
		{name: "Forearm_R", parent: 5, pos: math3d.Vec3{X: -0.25, Y: 1.14, Z: 0}, box: [6]float32{-0.29, 0.88, -0.04, -0.21, 1.14, 0.04}},
		{name: "Thigh_L", parent: 0, pos: math3d.Vec3{X: 0.10, Y: 0.80, Z: 0}, box: [6]float32{0.03, 0.42, -0.07, 0.17, 0.80, 0.07}},
		{name: "Shin_L", parent: 7, pos: math3d.Vec3{X: 0.10, Y: 0.42, Z: 0}, box: [6]float32{0.04, 0.02, -0.05, 0.16, 0.42, 0.05}},
		{name: "Thigh_R", parent: 0, pos: math3d.Vec3{X: -0.10, Y: 0.80, Z: 0}, box: [6]float32{-0.17, 0.42, -0.07, -0.03, 0.80, 0.07}},
		{name: "Shin_R", parent: 9, pos: math3d.Vec3{X: -0.10, Y: 0.42, Z: 0}, box: [6]float32{-0.16, 0.02, -0.05, -0.04, 0.42, 0.05}},
	}
	root := scene3d.NewNode("main")
	arm := scene3d.NewNode("Armature")
	body := scene3d.NewNode("Body")
	_ = root.AddChild(arm)
	_ = root.AddChild(body)

	joints := make([]*scene3d.Node, len(defs))
	for i, d := range defs {
		j := scene3d.NewNode(d.name)
		var lp math3d.Vec3
		if d.parent < 0 {
			lp = d.pos
			_ = arm.AddChild(j)
		} else {
			lp = d.pos.Sub(defs[d.parent].pos)
			_ = joints[d.parent].AddChild(j)
		}
		j.SetPosition(lp)
		joints[i] = j
	}
	invBinds := make([]math3d.Mat4, len(joints))
	for i, j := range joints {
		inv, _ := j.WorldMatrix().Inverse()
		invBinds[i] = inv
	}

	var positions []math3d.Vec3
	var indices []uint32
	var skinJoints [][4]uint16
	var skinWeights []math3d.Vec4
	for ji, d := range defs {
		b := d.box
		v := []math3d.Vec3{
			{X: b[0], Y: b[1], Z: b[2]},
			{X: b[3], Y: b[1], Z: b[2]},
			{X: b[3], Y: b[4], Z: b[2]},
			{X: b[0], Y: b[4], Z: b[2]},
			{X: b[0], Y: b[1], Z: b[5]},
			{X: b[3], Y: b[1], Z: b[5]},
			{X: b[3], Y: b[4], Z: b[5]},
			{X: b[0], Y: b[4], Z: b[5]},
		}
		idx := []uint32{
			0, 2, 1, 0, 3, 2,
			4, 5, 6, 4, 6, 7,
			0, 1, 5, 0, 5, 4,
			2, 3, 7, 2, 7, 6,
			0, 4, 7, 0, 7, 3,
			1, 2, 6, 1, 6, 5,
		}
		base := uint32(len(positions))
		positions = append(positions, v...)
		for range v {
			skinJoints = append(skinJoints, [4]uint16{uint16(ji), 0, 0, 0})
			skinWeights = append(skinWeights, math3d.Vec4{X: 1})
		}
		for _, k := range idx {
			indices = append(indices, base+k)
		}
	}
	normals := make([]math3d.Vec3, len(positions))
	for i := range normals {
		normals[i] = math3d.Vec3{Y: 1}
	}
	skin := &scenemodel.Skin{Joints: joints, InverseBind: invBinds}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"Body": body},
		Skins:   []*scenemodel.Skin{skin},
		Drawables: []*scenemodel.Drawable{{
			Node:   body,
			Object: "Body",
			Skin:   skin,
			Parts: []scenemodel.Part{{
				Mesh:       render3d.Mesh{Positions: positions, Normals: normals, Indices: indices},
				Skin:       &scenemodel.PartSkin{Joints: skinJoints, Weights: skinWeights},
				MeshID:     1,
				MaterialID: 1,
				Material:   scenemodel.Material{Name: "body", BaseColor: math3d.Vec4{X: 0.6, Y: 0.6, Z: 0.6, W: 1}, Roughness: 0.5},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	glb, err := sceneexportglb.EncodeGLBFull(built, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestHitboxCLIRiggedHumanoidAndDebugGLB(t *testing.T) {
	dir := t.TempDir()
	inGLB := filepath.Join(dir, "hero.glb")
	outJSON := filepath.Join(dir, "hitboxes.json")
	debugGLB := filepath.Join(dir, "debug.glb")
	writeTestRiggedHumanoidGLB(t, inGLB)

	var stdout, stderr bytes.Buffer
	code := Run([]string{"hitbox", inGLB, "-preset", "humanoid", "-padding", "0.01", "-o", outJSON, "-mesh", debugGLB, "-json"}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln hitbox exited %d: stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var rep hitboxCommandResult
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
		t.Fatalf("unmarshal stdout JSON: %v\n%s", err, stdout.String())
	}
	if !rep.OK || rep.Command != "hitbox" || rep.Volumes != 11 || rep.Manifest == nil || !rep.Manifest.Rigged {
		t.Fatalf("unexpected CLI report: %+v", rep)
	}

	raw, err := os.ReadFile(outJSON)
	if err != nil {
		t.Fatalf("read %s: %v", outJSON, err)
	}
	var manifest authormeshchest.HitboxManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatalf("unmarshal hitboxes.json: %v", err)
	}
	if manifest.Version != authormeshchest.HitboxManifestVersion || len(manifest.Volumes) != 11 {
		t.Fatalf("unexpected manifest: %+v", manifest)
	}

	// Reload debug GLB to prove it is valid glTF 2.0 with translucent materials.
	dbgScene, ds, err := loadMeshInput(debugGLB)
	if err != nil || dbgScene == nil || dbgScene.Built == nil {
		t.Fatalf("reload debug GLB failed: err=%v ds=%v", err, ds)
	}
	if len(dbgScene.Built.Drawables) != 11 {
		t.Fatalf("debug GLB drawables = %d, want 11", len(dbgScene.Built.Drawables))
	}
}

func TestHitboxCLIWeaponAndProp(t *testing.T) {
	dir := t.TempDir()
	weaponGLB := filepath.Join(dir, "sword.glb")
	writeHitboxTestBoxesGLB(t, weaponGLB, [][6]float32{
		{-0.02, 0.0, -0.02, 0.02, 0.25, 0.02},
		{-0.06, 0.25, -0.015, 0.06, 1.25, 0.015},
	})
	weaponOut := filepath.Join(dir, "sword_hitboxes.json")
	weaponDbg := filepath.Join(dir, "sword_debug.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{"hitbox", weaponGLB, "-preset", "weapon", "-o", weaponOut, "-mesh", weaponDbg, "-json"}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("weapon hitbox exited %d: %s", code, stderr.String())
	}
	var wrep hitboxCommandResult
	if err := json.Unmarshal(stdout.Bytes(), &wrep); err != nil {
		t.Fatal(err)
	}
	if !wrep.OK || wrep.Volumes != 2 || wrep.Manifest.GripSafeZone == nil {
		t.Fatalf("unexpected weapon report: %+v", wrep)
	}

	propGLB := filepath.Join(dir, "crate.glb")
	writeHitboxTestBoxesGLB(t, propGLB, [][6]float32{{-0.4, 0, -0.4, 0.4, 0.8, 0.4}})
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"hitbox", propGLB, "-preset", "prop", "-json"}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("prop hitbox exited %d: %s", code, stderr.String())
	}
	var prep hitboxCommandResult
	if err := json.Unmarshal(stdout.Bytes(), &prep); err != nil {
		t.Fatal(err)
	}
	if !prep.OK || prep.Volumes != 1 || prep.Manifest.Volumes[0].Type != authormeshchest.HitboxShapeOBB {
		t.Fatalf("unexpected prop report: %+v", prep)
	}
}

func TestHitboxCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inGLB := filepath.Join(dir, "crate.glb")
	writeHitboxTestBoxesGLB(t, inGLB, [][6]float32{{-0.5, 0, -0.5, 0.5, 1.0, 0.5}})

	cases := [][]string{
		{"hitbox"},
		{"hitbox", inGLB, "-preset", "invalid"},
		{"hitbox", inGLB, "-mesh", filepath.Join(dir, "debug.obj")},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
			t.Errorf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

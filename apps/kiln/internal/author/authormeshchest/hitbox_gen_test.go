package authormeshchest

import (
	"bytes"
	"encoding/json"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func makeBoxMesh(minX, minY, minZ, maxX, maxY, maxZ float32) ([]math3d.Vec3, []uint32) {
	verts := []math3d.Vec3{
		{X: minX, Y: minY, Z: minZ},
		{X: maxX, Y: minY, Z: minZ},
		{X: maxX, Y: maxY, Z: minZ},
		{X: minX, Y: maxY, Z: minZ},
		{X: minX, Y: minY, Z: maxZ},
		{X: maxX, Y: minY, Z: maxZ},
		{X: maxX, Y: maxY, Z: maxZ},
		{X: minX, Y: maxY, Z: maxZ},
	}
	indices := []uint32{
		0, 2, 1, 0, 3, 2, // -Z
		4, 5, 6, 4, 6, 7, // +Z
		0, 1, 5, 0, 5, 4, // -Y
		2, 3, 7, 2, 7, 6, // +Y
		0, 4, 7, 0, 7, 3, // -X
		1, 2, 6, 1, 6, 5, // +X
	}
	return verts, indices
}

func makeStaticScene(parts [][6]float32) *sceneclothedit1.Scene {
	var positions []math3d.Vec3
	var indices []uint32
	for _, b := range parts {
		v, idx := makeBoxMesh(b[0], b[1], b[2], b[3], b[4], b[5])
		base := uint32(len(positions))
		positions = append(positions, v...)
		for _, i := range idx {
			indices = append(indices, base+i)
		}
	}
	normals := make([]math3d.Vec3, len(positions))
	for i := range normals {
		normals[i] = math3d.Vec3{Y: 1}
	}
	root := scene3d.NewNode("main")
	obj := scene3d.NewNode("model")
	_ = root.AddChild(obj)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"model": obj},
		Drawables: []*scenemodel.Drawable{{
			Node:   obj,
			Object: "model",
			Parts: []scenemodel.Part{{
				Mesh: render3d.Mesh{
					Positions: positions,
					Normals:   normals,
					Indices:   indices,
				},
				MeshID:     1,
				MaterialID: 1,
				Material:   scenemodel.Material{Name: "default", BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1}, Roughness: 0.5},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	return &sceneclothedit1.Scene{Path: "test.glb", Built: built}
}

func makeRiggedHumanoidScene() *sceneclothedit1.Scene {
	type boneDef struct {
		name   string
		parent int
		pos    math3d.Vec3
		box    [6]float32
	}
	defs := []boneDef{
		{name: "Hips", parent: -1, pos: math3d.Vec3{X: 0, Y: 0.90, Z: 0}, box: [6]float32{-0.16, 0.80, -0.10, 0.16, 1.02, 0.10}},
		{name: "Chest", parent: 0, pos: math3d.Vec3{X: 0, Y: 1.25, Z: 0}, box: [6]float32{-0.18, 1.04, -0.11, 0.18, 1.48, 0.11}},
		{name: "Head", parent: 1, pos: math3d.Vec3{X: 0, Y: 1.62, Z: 0}, box: [6]float32{-0.10, 1.54, -0.10, 0.10, 1.76, 0.10}},
		{name: "UpperArm_L", parent: 1, pos: math3d.Vec3{X: 0.22, Y: 1.40, Z: 0}, box: [6]float32{0.20, 1.15, -0.05, 0.30, 1.44, 0.05}},
		{name: "Forearm_L", parent: 3, pos: math3d.Vec3{X: 0.25, Y: 1.14, Z: 0}, box: [6]float32{0.21, 0.88, -0.04, 0.29, 1.14, 0.04}},
		{name: "UpperArm_R", parent: 1, pos: math3d.Vec3{X: -0.22, Y: 1.40, Z: 0}, box: [6]float32{-0.30, 1.15, -0.05, -0.20, 1.44, 0.05}},
		{name: "Forearm_R", parent: 5, pos: math3d.Vec3{X: -0.25, Y: 1.14, Z: 0}, box: [6]float32{-0.29, 0.88, -0.04, -0.21, 1.14, 0.04}},
		{name: "Thigh_L", parent: 0, pos: math3d.Vec3{X: 0.10, Y: 0.82, Z: 0}, box: [6]float32{0.03, 0.44, -0.07, 0.17, 0.82, 0.07}},
		{name: "Shin_L", parent: 7, pos: math3d.Vec3{X: 0.10, Y: 0.44, Z: 0}, box: [6]float32{0.04, 0.04, -0.05, 0.16, 0.44, 0.05}},
		{name: "Thigh_R", parent: 0, pos: math3d.Vec3{X: -0.10, Y: 0.82, Z: 0}, box: [6]float32{-0.17, 0.44, -0.07, -0.03, 0.82, 0.07}},
		{name: "Shin_R", parent: 9, pos: math3d.Vec3{X: -0.10, Y: 0.44, Z: 0}, box: [6]float32{-0.16, 0.04, -0.05, -0.04, 0.44, 0.05}},
	}

	root := scene3d.NewNode("main")
	armature := scene3d.NewNode("Armature")
	_ = root.AddChild(armature)
	meshNode := scene3d.NewNode("Body")
	_ = root.AddChild(meshNode)

	joints := make([]*scene3d.Node, len(defs))
	for i, d := range defs {
		jn := scene3d.NewNode(d.name)
		var localPos math3d.Vec3
		if d.parent < 0 {
			localPos = d.pos
			_ = armature.AddChild(jn)
		} else {
			localPos = d.pos.Sub(defs[d.parent].pos)
			_ = joints[d.parent].AddChild(jn)
		}
		jn.SetPosition(localPos)
		joints[i] = jn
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
		v, idx := makeBoxMesh(d.box[0], d.box[1], d.box[2], d.box[3], d.box[4], d.box[5])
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

	skin := &scenemodel.Skin{
		Joints:      joints,
		InverseBind: invBinds,
	}
	partSkin := &scenemodel.PartSkin{
		Joints:  skinJoints,
		Weights: skinWeights,
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"Body": meshNode},
		Skins:   []*scenemodel.Skin{skin},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: "Body",
			Skin:   skin,
			Parts: []scenemodel.Part{{
				Mesh: render3d.Mesh{
					Positions: positions,
					Normals:   normals,
					Indices:   indices,
				},
				Skin:       partSkin,
				MeshID:     1,
				MaterialID: 1,
				Material:   scenemodel.Material{Name: "body", BaseColor: math3d.Vec4{X: 0.6, Y: 0.6, Z: 0.6, W: 1}, Roughness: 0.5},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	return &sceneclothedit1.Scene{Path: "rigged_humanoid.glb", Built: built}
}

func TestGenerateHitboxesHumanoidRigged(t *testing.T) {
	sc := makeRiggedHumanoidScene()
	m, err := GenerateHitboxes(sc, HitboxOptions{Preset: HitboxPresetHumanoid})
	if err != nil {
		t.Fatalf("GenerateHitboxes failed: %v", err)
	}
	if m.Version != HitboxManifestVersion {
		t.Fatalf("version = %d, want %d", m.Version, HitboxManifestVersion)
	}
	if !m.Rigged {
		t.Fatalf("expected Rigged=true")
	}
	if len(m.Volumes) != 11 {
		t.Fatalf("volumes = %d, want 11", len(m.Volumes))
	}

	byName := map[string]HitboxVolume{}
	for _, v := range m.Volumes {
		byName[v.Name] = v
	}

	want := map[string]struct {
		typ  HitboxShapeType
		zone HitboxZone
		bone string
		mult float64
	}{
		"head":        {HitboxShapeSphere, HitboxZoneHead, "Head", 2.0},
		"chest":       {HitboxShapeOBB, HitboxZoneTorso, "Chest", 1.0},
		"pelvis":      {HitboxShapeOBB, HitboxZoneTorso, "Hips", 0.9},
		"upper_arm_l": {HitboxShapeCapsule, HitboxZoneLimb, "UpperArm_L", 0.75},
		"forearm_l":   {HitboxShapeCapsule, HitboxZoneLimb, "Forearm_L", 0.75},
		"upper_arm_r": {HitboxShapeCapsule, HitboxZoneLimb, "UpperArm_R", 0.75},
		"forearm_r":   {HitboxShapeCapsule, HitboxZoneLimb, "Forearm_R", 0.75},
		"thigh_l":     {HitboxShapeCapsule, HitboxZoneLimb, "Thigh_L", 0.75},
		"shin_l":      {HitboxShapeCapsule, HitboxZoneLimb, "Shin_L", 0.75},
		"thigh_r":     {HitboxShapeCapsule, HitboxZoneLimb, "Thigh_R", 0.75},
		"shin_r":      {HitboxShapeCapsule, HitboxZoneLimb, "Shin_R", 0.75},
	}
	for name, exp := range want {
		v, ok := byName[name]
		if !ok {
			t.Errorf("missing expected volume %q", name)
			continue
		}
		if v.Type != exp.typ || v.Role != HitboxRoleHurtbox || v.Zone != exp.zone || v.ParentBone != exp.bone || v.DamageMultiplier != exp.mult {
			t.Errorf("%s: got (%s,%s,%s,%s,%.2f), want (%s,%s,%s,%s,%.2f)",
				name, v.Type, v.Role, v.Zone, v.ParentBone, v.DamageMultiplier,
				exp.typ, HitboxRoleHurtbox, exp.zone, exp.bone, exp.mult)
		}
		if v.WorldAABB.Max[1] <= v.WorldAABB.Min[1] {
			t.Errorf("%s: invalid WorldAABB %+v", name, v.WorldAABB)
		}
	}
}

func TestGenerateHitboxesHumanoidUnriggedFallback(t *testing.T) {
	sc := makeStaticScene([][6]float32{
		{-0.25, 0.0, -0.15, 0.25, 1.80, 0.15},
	})
	m, err := GenerateHitboxes(sc, HitboxOptions{Preset: HitboxPresetHumanoid})
	if err != nil {
		t.Fatalf("GenerateHitboxes failed: %v", err)
	}
	if m.Rigged {
		t.Fatalf("expected Rigged=false for unrigged mesh")
	}
	if len(m.Volumes) != 11 {
		t.Fatalf("volumes = %d, want 11 anatomical segments", len(m.Volumes))
	}

	byName := map[string]HitboxVolume{}
	for _, v := range m.Volumes {
		byName[v.Name] = v
	}
	if byName["head"].DamageMultiplier != 2.0 || byName["head"].Zone != HitboxZoneHead {
		t.Errorf("head volume unexpected: %+v", byName["head"])
	}
	if byName["chest"].DamageMultiplier != 1.0 || byName["chest"].Zone != HitboxZoneTorso {
		t.Errorf("chest volume unexpected: %+v", byName["chest"])
	}
	if byName["pelvis"].DamageMultiplier != 0.9 || byName["pelvis"].Zone != HitboxZoneTorso {
		t.Errorf("pelvis volume unexpected: %+v", byName["pelvis"])
	}
	for _, limb := range []string{"upper_arm_l", "forearm_l", "upper_arm_r", "forearm_r", "thigh_l", "shin_l", "thigh_r", "shin_r"} {
		v, ok := byName[limb]
		if !ok {
			t.Errorf("missing limb volume %q", limb)
			continue
		}
		if v.DamageMultiplier != 0.75 || v.Zone != HitboxZoneLimb || v.Type != HitboxShapeCapsule {
			t.Errorf("limb %s unexpected: %+v", limb, v)
		}
	}
}

func TestGenerateHitboxesWeapon(t *testing.T) {
	// Sword along +Y: narrow grip [0, 0.25], wider blade [0.25, 1.25].
	sc := makeStaticScene([][6]float32{
		{-0.02, 0.0, -0.02, 0.02, 0.25, 0.02},
		{-0.06, 0.25, -0.015, 0.06, 1.25, 0.015},
	})
	m, err := GenerateHitboxes(sc, HitboxOptions{Preset: HitboxPresetWeapon})
	if err != nil {
		t.Fatalf("GenerateHitboxes weapon failed: %v", err)
	}
	if len(m.Volumes) != 2 {
		t.Fatalf("weapon volumes = %d, want 2 (sweep capsule + impact obb)", len(m.Volumes))
	}
	if m.GripSafeZone == nil {
		t.Fatalf("expected non-nil GripSafeZone")
	}
	sweep, impact := m.Volumes[0], m.Volumes[1]
	if sweep.Name != "weapon_sweep" || sweep.Type != HitboxShapeCapsule || sweep.Role != HitboxRoleHitbox || sweep.Zone != HitboxZoneWeapon {
		t.Errorf("unexpected sweep volume: %+v", sweep)
	}
	if impact.Name != "weapon_impact" || impact.Type != HitboxShapeOBB || impact.Role != HitboxRoleHitbox || impact.Zone != HitboxZoneWeapon {
		t.Errorf("unexpected impact volume: %+v", impact)
	}
	// Grip safe zone is bottom 25% of 1.25m = 0.3125m; active hitboxes must start >= 0.30m.
	if sweep.WorldAABB.Min[1] < 0.29 {
		t.Errorf("sweep capsule intruded into grip safe zone: minY=%v", sweep.WorldAABB.Min[1])
	}
	if impact.WorldAABB.Min[1] < 0.29 {
		t.Errorf("impact box intruded into grip safe zone: minY=%v", impact.WorldAABB.Min[1])
	}
	if impact.WorldAABB.Max[1] < 1.20 {
		t.Errorf("impact box does not reach blade tip: maxY=%v", impact.WorldAABB.Max[1])
	}
}

func TestGenerateHitboxesProp(t *testing.T) {
	sc := makeStaticScene([][6]float32{
		{-0.5, 0.0, -0.4, 0.5, 0.8, 0.4},
	})
	m, err := GenerateHitboxes(sc, HitboxOptions{Preset: HitboxPresetProp})
	if err != nil {
		t.Fatalf("GenerateHitboxes prop failed: %v", err)
	}
	if len(m.Volumes) != 1 {
		t.Fatalf("prop volumes = %d, want 1", len(m.Volumes))
	}
	v := m.Volumes[0]
	if v.Type != HitboxShapeOBB || v.Role != HitboxRoleHurtbox || v.Zone != HitboxZoneProp || v.DamageMultiplier != 1.0 {
		t.Errorf("unexpected prop volume: %+v", v)
	}
	if v.Extents == nil {
		t.Fatalf("expected non-nil OBB extents")
	}
	if math.Abs(v.WorldAABB.Min[0]-(-0.5)) > 1e-3 || math.Abs(v.WorldAABB.Max[0]-0.5) > 1e-3 {
		t.Errorf("prop WorldAABB X mismatch: %+v", v.WorldAABB)
	}
}

func TestGenerateHitboxesPadding(t *testing.T) {
	sc := makeStaticScene([][6]float32{
		{-0.5, 0.0, -0.5, 0.5, 1.0, 0.5},
	})
	base, err := GenerateHitboxes(sc, HitboxOptions{Preset: HitboxPresetProp, Padding: 0})
	if err != nil {
		t.Fatal(err)
	}
	inflated, err := GenerateHitboxes(sc, HitboxOptions{Preset: HitboxPresetProp, Padding: 0.05})
	if err != nil {
		t.Fatal(err)
	}
	deflated, err := GenerateHitboxes(sc, HitboxOptions{Preset: HitboxPresetProp, Padding: -10.0})
	if err != nil {
		t.Fatal(err)
	}

	for axis := range 3 {
		if inflated.Volumes[0].Extents[axis] <= base.Volumes[0].Extents[axis]+0.04 {
			t.Errorf("axis %d not inflated: base=%v inflated=%v", axis, base.Volumes[0].Extents[axis], inflated.Volumes[0].Extents[axis])
		}
		if deflated.Volumes[0].Extents[axis] < minHitboxExtent {
			t.Errorf("axis %d not clamped to positive minimum: %v", axis, deflated.Volumes[0].Extents[axis])
		}
	}
}

func TestEncodeHitboxDebugGLB(t *testing.T) {
	sc := makeRiggedHumanoidScene()
	m, err := GenerateHitboxes(sc, HitboxOptions{Preset: HitboxPresetHumanoid})
	if err != nil {
		t.Fatal(err)
	}
	glb, err := EncodeHitboxDebugGLB(m)
	if err != nil {
		t.Fatalf("EncodeHitboxDebugGLB failed: %v", err)
	}
	if len(glb) < 12 || string(glb[:4]) != "glTF" {
		t.Fatalf("invalid GLB header")
	}

	// Verify color coding logic.
	headCol := hitboxDebugColor(HitboxVolume{Role: HitboxRoleHurtbox, Zone: HitboxZoneHead, DamageMultiplier: 2.0})
	if headCol.X <= headCol.Y || headCol.X <= headCol.Z {
		t.Errorf("head color should be red, got %+v", headCol)
	}
	torsoCol := hitboxDebugColor(HitboxVolume{Role: HitboxRoleHurtbox, Zone: HitboxZoneTorso, DamageMultiplier: 1.0})
	if torsoCol.Y <= torsoCol.X || torsoCol.Y <= torsoCol.Z {
		t.Errorf("torso color should be green, got %+v", torsoCol)
	}
	limbCol := hitboxDebugColor(HitboxVolume{Role: HitboxRoleHurtbox, Zone: HitboxZoneLimb, DamageMultiplier: 0.75})
	if limbCol.X <= 0.5 || limbCol.Y <= 0.5 || limbCol.Z >= 0.2 {
		t.Errorf("limb color should be yellow, got %+v", limbCol)
	}
	weaponCol := hitboxDebugColor(HitboxVolume{Role: HitboxRoleHitbox, Zone: HitboxZoneWeapon, DamageMultiplier: 1.0})
	if weaponCol.X <= weaponCol.Y || weaponCol.X <= weaponCol.Z {
		t.Errorf("weapon hitbox color should be red, got %+v", weaponCol)
	}
}

func TestGenerateHitboxesDeterminism(t *testing.T) {
	sc := makeRiggedHumanoidScene()
	m1, err := GenerateHitboxes(sc, HitboxOptions{Preset: HitboxPresetHumanoid, Padding: 0.01})
	if err != nil {
		t.Fatal(err)
	}
	m2, err := GenerateHitboxes(sc, HitboxOptions{Preset: HitboxPresetHumanoid, Padding: 0.01})
	if err != nil {
		t.Fatal(err)
	}
	j1, _ := json.Marshal(m1)
	j2, _ := json.Marshal(m2)
	if !bytes.Equal(j1, j2) {
		t.Fatalf("manifest JSON not deterministic")
	}
	g1, err := EncodeHitboxDebugGLB(m1)
	if err != nil {
		t.Fatal(err)
	}
	g2, err := EncodeHitboxDebugGLB(m2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(g1, g2) {
		t.Fatalf("debug GLB bytes not deterministic")
	}
}

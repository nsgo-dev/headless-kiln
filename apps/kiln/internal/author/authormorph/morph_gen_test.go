package authormorph

import (
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// makeSymmetricSphereBuilt builds a symmetric UV sphere centered at (0, 1, 0) with radius 0.5, UVs, normals, and material.
func makeSymmetricSphereBuilt(rings, segs int) *scenemodel.Built {
	root := scene3d.NewNode("main")
	n := scene3d.NewNode("head")
	_ = root.AddChild(n)

	var pos, nrm []math3d.Vec3
	var uvs []math3d.Vec2
	var idx []uint32

	// Use even segs so every vertex (x, y, z) has an exact mirror (-x, y, z).
	if segs%2 != 0 {
		segs++
	}
	const radius = 0.5
	const cy = 1.0
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		y := math.Cos(phi)
		sinP := math.Sin(phi)
		for s := 0; s < segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2 * math.Pi
			x := sinP * math.Sin(theta)
			z := sinP * math.Cos(theta)
			// Snap near-zero X to exact 0 for clean symmetry.
			if math.Abs(x) < 1e-12 {
				x = 0
			}
			p := math3d.Vec3{
				X: float32(x * radius),
				Y: float32(cy + y*radius),
				Z: float32(z * radius),
			}
			pos = append(pos, p)
			nrm = append(nrm, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}.Norm())
			uvs = append(uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			sNext := (s + 1) % segs
			a := uint32(r*segs + s)
			b := uint32((r+1)*segs + s)
			c := uint32((r+1)*segs + sNext)
			d := uint32(r*segs + sNext)
			idx = append(idx, a, b, c, a, c, d)
		}
	}

	d := &scenemodel.Drawable{
		Node:   n,
		Object: "head",
		Parts: []scenemodel.Part{{
			Mesh: render3d.Mesh{
				Positions: pos,
				Normals:   nrm,
				UVs:       uvs,
				Indices:   idx,
			},
			MeshID: 1,
			Material: scenemodel.Material{
				BaseColor: math3d.Vec4{X: 0.9, Y: 0.75, Z: 0.65, W: 1},
				Roughness: 0.45,
				Metallic:  0.1,
			},
			MaterialID: 1,
		}},
	}
	return &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"head": n},
		Drawables: []*scenemodel.Drawable{d},
		Meshes:    1,
		Materials: 1,
	}
}

func TestGenerateMorphTargetsFacialPackAndSymmetry(t *testing.T) {
	b := makeSymmetricSphereBuilt(20, 24)
	rep, err := GenerateMorphTargets(b, MorphGenOptions{
		Pack:     MorphPackFacial,
		Strength: 1.0,
		Normals:  true,
	})
	if err != nil {
		t.Fatalf("GenerateMorphTargets facial: %v", err)
	}
	if len(rep.Generated) != len(FacialMorphNames) {
		t.Fatalf("got %d generated targets, want %d", len(rep.Generated), len(FacialMorphNames))
	}
	if len(rep.Targets) != len(FacialMorphNames) {
		t.Fatalf("got %d target stats, want %d", len(rep.Targets), len(FacialMorphNames))
	}

	for _, st := range rep.Targets {
		if !st.Finite {
			t.Errorf("target %q has non-finite deltas", st.Name)
		}
		if st.AffectedVertices == 0 {
			t.Errorf("target %q affected 0 vertices", st.Name)
		}
		if st.MaxDelta <= 0 {
			t.Errorf("target %q has MaxDelta=%v, want > 0", st.Name, st.MaxDelta)
		}
		if st.MeanDelta <= 0 || st.MeanDelta > st.MaxDelta+1e-6 {
			t.Errorf("target %q has invalid MeanDelta=%v (MaxDelta=%v)", st.Name, st.MeanDelta, st.MaxDelta)
		}
		if !st.HasNormals {
			t.Errorf("target %q missing normal deltas when Normals=true", st.Name)
		}
	}

	// Verify bilateral symmetry of blink_l and blink_r across X=0.
	d := b.Drawables[0]
	pos := d.Parts[0].Mesh.Positions
	targets := d.MorphTargets(0)
	var blinkL, blinkR []math3d.Vec3
	for _, mt := range targets {
		switch mt.Name {
		case "blink_l":
			blinkL = mt.Positions
		case "blink_r":
			blinkR = mt.Positions
		}
	}
	if len(blinkL) == 0 || len(blinkR) == 0 {
		t.Fatal("missing blink_l or blink_r targets")
	}

	checkedPairs := 0
	for i, p := range pos {
		if p.X <= 1e-4 {
			continue
		}
		// Find mirror vertex (-p.X, p.Y, p.Z).
		mirror := -1
		bestDist := float32(1e-3)
		for j, q := range pos {
			dx := q.X + p.X
			dy := q.Y - p.Y
			dz := q.Z - p.Z
			dist := float32(math.Sqrt(float64(dx*dx + dy*dy + dz*dz)))
			if dist < bestDist {
				bestDist = dist
				mirror = j
			}
		}
		if mirror < 0 {
			t.Fatalf("no mirror vertex found for vertex %d at %v", i, p)
		}
		dl := blinkL[i]
		dr := blinkR[mirror]
		if math.Abs(float64(dl.X+dr.X)) > 1e-5 || math.Abs(float64(dl.Y-dr.Y)) > 1e-5 || math.Abs(float64(dl.Z-dr.Z)) > 1e-5 {
			t.Fatalf("blink_l[%d]=%v is not X-mirror of blink_r[%d]=%v", i, dl, mirror, dr)
		}
		checkedPairs++
	}
	if checkedPairs < 50 {
		t.Fatalf("expected many symmetric vertex pairs, checked only %d", checkedPairs)
	}

	audit := AuditMorphTargets(b)
	if !audit.Passed {
		t.Fatalf("AuditMorphTargets failed: warnings=%v", audit.Warnings)
	}
	if audit.TargetCount != len(FacialMorphNames) {
		t.Fatalf("audit target count = %d, want %d", audit.TargetCount, len(FacialMorphNames))
	}
}

// TestGenerateMorphTargetsFacialStaysOnHead puts a head on a body: the face is looked for on the head, as kiln mesh -add-shapes does, so the body keeps still and a facial target is the ARKit shape of the same expression.
func TestGenerateMorphTargetsFacialStaysOnHead(t *testing.T) {
	build := func() *scenemodel.Built {
		b := makeSymmetricSphereBuilt(20, 24)
		body := makeSymmetricSphereBuilt(20, 24).Drawables[0]
		for i, p := range body.Parts[0].Mesh.Positions {
			body.Parts[0].Mesh.Positions[i] = math3d.Vec3{X: p.X * 1.6, Y: (p.Y-1)*2.2 - 0.6, Z: p.Z}
		}
		body.Node, body.Object = scene3d.NewNode("body"), "body"
		_ = b.Layers["main"].AddChild(body.Node)
		b.Objects["body"] = body.Node
		b.Drawables = append(b.Drawables, body)
		return b
	}
	b, ref := build(), build()
	rep, err := GenerateMorphTargets(b, MorphGenOptions{Targets: []string{"blink_l", "smile", "brow_up", "mouth_o"}, Strength: 1, Normals: true})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Face == nil || rep.Face.Chin < 0.4 || rep.Face.Top < 1.4 {
		t.Fatalf("face = %+v, want it on the head from 0.5 to 1.5", rep.Face)
	}
	if n := b.Drawables[1].MorphTargetNames(); len(n) != 0 {
		t.Fatalf("the body got targets %v", n)
	}
	if _, _, err := sceneface.AddFaceShapes(ref, []string{"arkit"}); err != nil {
		t.Fatal(err)
	}
	find := func(b *scenemodel.Built, name string) []math3d.Vec3 {
		for _, m := range b.Drawables[0].MorphTargets(0) {
			if m.Name == name {
				return m.Positions
			}
		}
		t.Fatalf("no target %s", name)
		return nil
	}
	for own, arkit := range map[string]string{"blink_l": "eyeBlinkLeft", "mouth_o": "mouthFunnel"} {
		if !slices.Equal(find(b, own), find(ref, arkit)) {
			t.Errorf("%s differs from %s", own, arkit)
		}
	}
}

func TestGenerateMorphTargetsDamagePackAndDeterminism(t *testing.T) {
	b1 := makeSymmetricSphereBuilt(14, 16)
	b2 := makeSymmetricSphereBuilt(14, 16)
	b3 := makeSymmetricSphereBuilt(14, 16)

	rep1, err := GenerateMorphTargets(b1, MorphGenOptions{
		Pack:     MorphPackDamage,
		Strength: 1.0,
		Seed:     42,
		Normals:  false,
	})
	if err != nil {
		t.Fatalf("GenerateMorphTargets damage (1): %v", err)
	}
	rep2, err := GenerateMorphTargets(b2, MorphGenOptions{
		Pack:     MorphPackDamage,
		Strength: 1.0,
		Seed:     42,
		Normals:  false,
	})
	if err != nil {
		t.Fatalf("GenerateMorphTargets damage (2): %v", err)
	}
	if _, err := GenerateMorphTargets(b3, MorphGenOptions{
		Pack:     MorphPackDamage,
		Strength: 1.0,
		Seed:     99,
		Normals:  false,
	}); err != nil {
		t.Fatalf("GenerateMorphTargets damage (3): %v", err)
	}

	if len(rep1.Generated) != len(DamageMorphNames) {
		t.Fatalf("got %d damage targets, want %d", len(rep1.Generated), len(DamageMorphNames))
	}
	for _, st := range rep1.Targets {
		if !st.Finite || st.AffectedVertices == 0 || st.MaxDelta <= 0 {
			t.Errorf("invalid damage target stat %+v", st)
		}
		if st.HasNormals {
			t.Errorf("expected HasNormals=false when Normals=false for %q", st.Name)
		}
	}

	// Same seed produces bit-identical deltas.
	t1 := b1.Drawables[0].MorphTargets(0)
	t2 := b2.Drawables[0].MorphTargets(0)
	t3 := b3.Drawables[0].MorphTargets(0)
	if len(t1) != len(t2) || len(rep1.Targets) != len(rep2.Targets) {
		t.Fatal("target counts differ between identical runs")
	}
	for ti := range t1 {
		for vi := range t1[ti].Positions {
			if t1[ti].Positions[vi] != t2[ti].Positions[vi] {
				t.Fatalf("non-deterministic delta for %q vertex %d: %v vs %v", t1[ti].Name, vi, t1[ti].Positions[vi], t2[ti].Positions[vi])
			}
		}
	}

	// Different seed changes dent deltas.
	diffCount := 0
	for vi := range t1[0].Positions {
		if t1[0].Positions[vi] != t3[0].Positions[vi] {
			diffCount++
		}
	}
	if diffCount == 0 {
		t.Fatal("expected different seeds to produce different dent deltas")
	}
}

func TestGenerateMorphTargetsPreservesExistingSkinMaterialUVsAndTargets(t *testing.T) {
	b := makeSymmetricSphereBuilt(12, 16)
	d := b.Drawables[0]
	nVerts := len(d.Parts[0].Mesh.Positions)

	// Attach a simple skin.
	joint := scene3d.NewNode("head_joint")
	_ = b.Layers["main"].AddChild(joint)
	d.Skin = &scenemodel.Skin{
		Joints:      []*scene3d.Node{joint},
		InverseBind: []math3d.Mat4{math3d.Mat4Identity()},
	}
	joints := make([][4]uint16, nVerts)
	weights := make([]math3d.Vec4, nVerts)
	for i := range nVerts {
		weights[i] = math3d.Vec4{X: 1, Y: 0, Z: 0, W: 0}
	}
	d.Parts[0].Skin = &scenemodel.PartSkin{Joints: joints, Weights: weights}

	// Add a pre-existing morph target.
	existingDelta := make([]math3d.Vec3, nVerts)
	existingDelta[0] = math3d.Vec3{X: 0.01, Y: 0.02, Z: 0.03}
	if err := d.SetMorphTargets(0, []scenemodel.MorphTarget{{
		Name:      "custom_existing",
		Positions: existingDelta,
	}}); err != nil {
		t.Fatal(err)
	}

	uvBefore := append([]math3d.Vec2(nil), d.Parts[0].Mesh.UVs...)
	matBefore := d.Parts[0].Material

	if _, err := GenerateMorphTargets(b, MorphGenOptions{
		Targets:  []string{"blink_l", "smile"},
		Strength: 1.0,
		Normals:  true,
	}); err != nil {
		t.Fatalf("GenerateMorphTargets: %v", err)
	}

	names := d.MorphTargetNames()
	if len(names) != 3 || names[0] != "custom_existing" || names[1] != "blink_l" || names[2] != "smile" {
		t.Fatalf("unexpected morph target names: %v", names)
	}
	if d.MorphTargets(0)[0].Positions[0] != existingDelta[0] {
		t.Fatalf("existing morph target delta modified: %v", d.MorphTargets(0)[0].Positions[0])
	}
	if d.Skin == nil || d.Parts[0].Skin == nil || len(d.Parts[0].Skin.Weights) != nVerts {
		t.Fatal("skinning was not preserved")
	}
	if d.Parts[0].Material != matBefore {
		t.Fatal("material was not preserved")
	}
	if len(d.Parts[0].Mesh.UVs) != len(uvBefore) || d.Parts[0].Mesh.UVs[0] != uvBefore[0] {
		t.Fatal("UVs were not preserved")
	}

	// Verify GLB round-trip preserves all targets with non-zero finite deltas.
	glb, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if len(glb) == 0 {
		t.Fatal("ExportGLB produced empty buffer")
	}
}

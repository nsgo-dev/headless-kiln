package scene

import (
	"math"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

func makeTiledOverlappingBoxMesh() render3d.Mesh {
	m := makeTestBoxMesh(2, 1, 1)
	// Tile UV0 across [0, 4] x [0, 3] with mirrored U on alternating faces, all overlapping.
	for f := range 6 {
		base := f * 4
		if f%2 == 0 {
			m.UVs[base+0] = math3d.Vec2{X: 0, Y: 3}
			m.UVs[base+1] = math3d.Vec2{X: 4, Y: 3}
			m.UVs[base+2] = math3d.Vec2{X: 4, Y: 0}
			m.UVs[base+3] = math3d.Vec2{X: 0, Y: 0}
		} else {
			m.UVs[base+0] = math3d.Vec2{X: 4, Y: 3}
			m.UVs[base+1] = math3d.Vec2{X: 0, Y: 3}
			m.UVs[base+2] = math3d.Vec2{X: 0, Y: 0}
			m.UVs[base+3] = math3d.Vec2{X: 4, Y: 0}
		}
	}
	return m
}

// makeWeldedBoxMesh builds an 8-vertex shared-corner cube so UV2 Smart charting
// must split vertices along every 90-degree seam.
func makeWeldedBoxMesh() render3d.Mesh {
	positions := []math3d.Vec3{
		{X: -0.5, Y: -0.5, Z: -0.5},
		{X: 0.5, Y: -0.5, Z: -0.5},
		{X: 0.5, Y: 0.5, Z: -0.5},
		{X: -0.5, Y: 0.5, Z: -0.5},
		{X: -0.5, Y: -0.5, Z: 0.5},
		{X: 0.5, Y: -0.5, Z: 0.5},
		{X: 0.5, Y: 0.5, Z: 0.5},
		{X: -0.5, Y: 0.5, Z: 0.5},
	}
	normals := make([]math3d.Vec3, 8)
	tangents := make([]math3d.Vec4, 8)
	uvs := make([]math3d.Vec2, 8)
	colors := make([]core.Color, 8)
	linColors := make([]math3d.Vec4, 8)
	for i, p := range positions {
		n := p.Norm()
		normals[i] = n
		tangents[i] = math3d.Vec4{X: 1, Y: 0, Z: 0, W: 1}
		uvs[i] = math3d.Vec2{X: float32(i) * 0.25, Y: float32(i%3) * 0.5}
		colors[i] = core.RGBA(uint32(0x204060+i*0x111111), 1.0)
		linColors[i] = math3d.Vec4{X: float32(i) * 0.1, Y: 0.5, Z: 1.0 - float32(i)*0.1, W: 1}
	}
	indices := []uint32{
		// +Z
		4, 5, 6, 4, 6, 7,
		// -Z
		1, 0, 3, 1, 3, 2,
		// +X
		5, 1, 2, 5, 2, 6,
		// -X
		0, 4, 7, 0, 7, 3,
		// +Y
		7, 6, 2, 7, 2, 3,
		// -Y
		0, 1, 5, 0, 5, 4,
	}
	return render3d.Mesh{
		Positions:    positions,
		Normals:      normals,
		Tangents:     tangents,
		UVs:          uvs,
		Colors:       colors,
		LinearColors: linColors,
		Indices:      indices,
	}
}

func TestUV2GeneratePreservesTiledOverlappingUV0(t *testing.T) {
	orig := makeTiledOverlappingBoxMesh()
	// Snapshot per-triangle UV0 corners before UV2 generation.
	triCount := len(orig.Indices) / 3
	origTriUV0 := make([][3]math3d.Vec2, triCount)
	for ti := range triCount {
		origTriUV0[ti] = [3]math3d.Vec2{
			orig.UVs[orig.Indices[ti*3+0]],
			orig.UVs[orig.Indices[ti*3+1]],
			orig.UVs[orig.Indices[ti*3+2]],
		}
	}

	b1 := makeBuiltSingle("box", cloneMesh(orig))
	rep1, err := GenerateBuiltUV2(b1, "", UV2GenerateOptions{
		Size:       512,
		Margin:     4,
		AngleLimit: 66,
	})
	if err != nil {
		t.Fatalf("GenerateBuiltUV2: %v", err)
	}
	if rep1.Charts != 6 {
		t.Errorf("UV2 charts = %d, want 6", rep1.Charts)
	}
	if rep1.Coverage < 0.4 {
		t.Errorf("UV2 coverage = %v, want >= 0.4", rep1.Coverage)
	}

	m1 := b1.Drawables[0].Parts[0].Mesh
	if err := m1.Validate(); err != nil {
		t.Fatalf("generated mesh invalid: %v", err)
	}
	if len(m1.UV2s) != len(m1.Positions) {
		t.Fatalf("UV2s len = %d, want %d", len(m1.UV2s), len(m1.Positions))
	}

	// Verify UV0 is 100% preserved per triangle corner.
	if len(m1.Indices)/3 != triCount {
		t.Fatalf("triangle count changed: got %d, want %d", len(m1.Indices)/3, triCount)
	}
	for ti := range triCount {
		for k := range 3 {
			got := m1.UVs[m1.Indices[ti*3+k]]
			want := origTriUV0[ti][k]
			if got != want {
				t.Fatalf("tri %d corner %d UV0 changed: got %v, want %v", ti, k, got, want)
			}
		}
	}

	// Audit UV0 (tiled/OOB/overlapping) vs UV2 (strictly non-overlapping, lightmap-ready).
	img0, stats0, err := RenderUVLayoutWithOptions(&Scene{Built: b1}, "", UVLayoutOptions{Size: 256, UVSize: 512, Channel: 0})
	if err != nil {
		t.Fatalf("audit UV0: %v", err)
	}
	if stats0["box"].OutOfBoundsTriangles == 0 {
		t.Errorf("expected tiled UV0 to remain out-of-bounds, got %+v", stats0["box"])
	}

	img1, stats1, err := RenderUVLayoutWithOptions(&Scene{Built: b1}, "", UVLayoutOptions{Size: 256, UVSize: 512, Channel: 1})
	if err != nil {
		t.Fatalf("audit UV2: %v", err)
	}
	st1 := stats1["box"]
	if !st1.HasUV || st1.OutOfBoundsTriangles != 0 || st1.ZeroAreaUVTriangles != 0 {
		t.Errorf("UV2 audit invalid: %+v", st1)
	}
	if st1.OverlapRatio > 0.01 {
		t.Errorf("UV2 overlap = %v, want <= 0.01", st1.OverlapRatio)
	}
	if st1.Charts != 6 {
		t.Errorf("UV2 audited charts = %d, want 6", st1.Charts)
	}
	if st1.MinChartMarginPx < 3.5 {
		t.Errorf("UV2 minChartMarginPx = %v, want >= 3.5 for 4px margin", st1.MinChartMarginPx)
	}
	if st1.LightmapReady == nil || !*st1.LightmapReady {
		t.Errorf("UV2 should be lightmapReady, got %+v", st1)
	}
	if len(img0.Pix) == len(img1.Pix) {
		same := true
		for i := range img0.Pix {
			if img0.Pix[i] != img1.Pix[i] {
				same = false
				break
			}
		}
		if same {
			t.Errorf("UV0 and UV2 rendered PNGs should differ")
		}
	}

	// Determinism: second run must produce bit-identical UV2s.
	b2 := makeBuiltSingle("box", cloneMesh(orig))
	if _, err := GenerateBuiltUV2(b2, "", UV2GenerateOptions{Size: 512, Margin: 4, AngleLimit: 66}); err != nil {
		t.Fatalf("second GenerateBuiltUV2: %v", err)
	}
	m2 := b2.Drawables[0].Parts[0].Mesh
	if len(m1.UV2s) != len(m2.UV2s) {
		t.Fatalf("determinism UV2 len mismatch: %d vs %d", len(m1.UV2s), len(m2.UV2s))
	}
	for i := range m1.UV2s {
		if m1.UV2s[i] != m2.UV2s[i] {
			t.Fatalf("UV2[%d] not deterministic: %v vs %v", i, m1.UV2s[i], m2.UV2s[i])
		}
	}
}

func TestUV2GenerateSeamSplitPreservesAllAttributes(t *testing.T) {
	orig := makeWeldedBoxMesh()
	nOrig := len(orig.Positions)

	vcols := make([]math3d.Vec4, nOrig)
	joints := make([][4]uint16, nOrig)
	weights := make([]math3d.Vec4, nOrig)
	morphPos := make([]math3d.Vec3, nOrig)
	morphNorm := make([]math3d.Vec3, nOrig)
	for i := range nOrig {
		vcols[i] = math3d.Vec4{X: float32(i) * 0.1, Y: 0.25, Z: 0.75, W: 1}
		joints[i] = [4]uint16{uint16(i % 2), uint16((i + 1) % 2), 0, 0}
		weights[i] = math3d.Vec4{X: 0.7, Y: 0.3, Z: 0, W: 0}
		morphPos[i] = math3d.Vec3{X: float32(i) * 0.01, Y: 0.02, Z: -0.01}
		morphNorm[i] = math3d.Vec3{X: 0, Y: 0.1, Z: 0}
	}

	node := scene3d.NewNode("welded")
	joint0 := scene3d.NewNode("j0")
	joint1 := scene3d.NewNode("j1")
	skin := &scenemodel.Skin{
		Joints:      []*scene3d.Node{joint0, joint1},
		InverseBind: []math3d.Mat4{math3d.Mat4Identity(), math3d.Mat4Identity()},
	}
	d := &scenemodel.Drawable{
		Object: "welded",
		Node:   node,
		Skin:   skin,
		Parts: []scenemodel.Part{{
			Mesh:         cloneMesh(orig),
			VertexColors: append([]math3d.Vec4(nil), vcols...),
			Skin: &scenemodel.PartSkin{
				Joints:  append([][4]uint16(nil), joints...),
				Weights: append([]math3d.Vec4(nil), weights...),
			},
		}},
	}
	if err := d.SetMorphTargets(0, []scenemodel.MorphTarget{{
		Name:      "puff",
		Positions: append([]math3d.Vec3(nil), morphPos...),
		Normals:   append([]math3d.Vec3(nil), morphNorm...),
	}}); err != nil {
		t.Fatalf("SetMorphTargets: %v", err)
	}
	b := &scenemodel.Built{
		Objects:   map[string]*scene3d.Node{"welded": node},
		Drawables: []*scenemodel.Drawable{d},
		Skins:     []*scenemodel.Skin{skin},
	}

	rep, err := GenerateBuiltUV2(b, "", UV2GenerateOptions{Size: 512, Margin: 4, AngleLimit: 66})
	if err != nil {
		t.Fatalf("GenerateBuiltUV2 welded: %v", err)
	}
	if rep.Charts != 6 {
		t.Errorf("charts = %d, want 6", rep.Charts)
	}

	p := &d.Parts[0]
	m := p.Mesh
	if len(m.Positions) != 24 {
		t.Fatalf("expected 8 welded vertices to split into 24 across 6 face seams, got %d", len(m.Positions))
	}
	if err := m.Validate(); err != nil {
		t.Fatalf("split mesh invalid: %v", err)
	}
	if len(p.VertexColors) != len(m.Positions) {
		t.Fatalf("VertexColors len = %d, want %d", len(p.VertexColors), len(m.Positions))
	}
	if len(p.Skin.Joints) != len(m.Positions) || len(p.Skin.Weights) != len(m.Positions) {
		t.Fatalf("Skin len = %d/%d, want %d", len(p.Skin.Joints), len(p.Skin.Weights), len(m.Positions))
	}
	mts := d.MorphTargets(0)
	if len(mts) != 1 || len(mts[0].Positions) != len(m.Positions) || len(mts[0].Normals) != len(m.Positions) {
		t.Fatalf("MorphTargets not expanded properly: %+v", mts)
	}

	// Every triangle corner must carry the exact original vertex attributes.
	triCount := len(orig.Indices) / 3
	for ti := range triCount {
		for k := range 3 {
			src := int(orig.Indices[ti*3+k])
			dst := int(m.Indices[ti*3+k])
			if m.Positions[dst] != orig.Positions[src] {
				t.Fatalf("tri %d corner %d pos mismatch", ti, k)
			}
			if m.Normals[dst] != orig.Normals[src] {
				t.Fatalf("tri %d corner %d normal mismatch", ti, k)
			}
			if m.Tangents[dst] != orig.Tangents[src] {
				t.Fatalf("tri %d corner %d tangent mismatch", ti, k)
			}
			if m.UVs[dst] != orig.UVs[src] {
				t.Fatalf("tri %d corner %d UV0 mismatch", ti, k)
			}
			if m.Colors[dst] != orig.Colors[src] {
				t.Fatalf("tri %d corner %d Color mismatch", ti, k)
			}
			if m.LinearColors[dst] != orig.LinearColors[src] {
				t.Fatalf("tri %d corner %d LinearColor mismatch", ti, k)
			}
			if p.VertexColors[dst] != vcols[src] {
				t.Fatalf("tri %d corner %d VertexColor mismatch", ti, k)
			}
			if p.Skin.Joints[dst] != joints[src] || p.Skin.Weights[dst] != weights[src] {
				t.Fatalf("tri %d corner %d Skin mismatch", ti, k)
			}
			if mts[0].Positions[dst] != morphPos[src] || mts[0].Normals[dst] != morphNorm[src] {
				t.Fatalf("tri %d corner %d MorphTarget mismatch", ti, k)
			}
		}
	}
}

func TestUV2GLBRoundTrip(t *testing.T) {
	b := makeBuiltSingle("box", makeTiledOverlappingBoxMesh())
	if _, err := GenerateBuiltUV2(b, "", UV2GenerateOptions{Size: 512, Margin: 4, AngleLimit: 66}); err != nil {
		t.Fatalf("GenerateBuiltUV2: %v", err)
	}
	wantMesh := b.Drawables[0].Parts[0].Mesh

	glb, report, err := ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	for _, sk := range report.Skipped {
		if sk.Kind == "texcoord_1" {
			t.Fatalf("TEXCOORD_1 was unexpectedly skipped during GLB export: %+v", sk)
		}
	}

	model, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(model.Meshes) == 0 || len(model.Meshes[0].Primitives) == 0 {
		t.Fatalf("reloaded GLB has no mesh primitives")
	}
	prim := model.Meshes[0].Primitives[0]
	if len(prim.TexCoords0) != len(wantMesh.UVs) {
		t.Fatalf("reloaded TEXCOORD_0 len = %d, want %d", len(prim.TexCoords0), len(wantMesh.UVs))
	}
	if len(prim.TexCoords1) != len(wantMesh.UV2s) {
		t.Fatalf("reloaded TEXCOORD_1 len = %d, want %d", len(prim.TexCoords1), len(wantMesh.UV2s))
	}
	for i := range wantMesh.UVs {
		if math.Abs(float64(prim.TexCoords0[i].X-wantMesh.UVs[i].X)) > 1e-5 ||
			math.Abs(float64(prim.TexCoords0[i].Y-wantMesh.UVs[i].Y)) > 1e-5 {
			t.Fatalf("TEXCOORD_0[%d] mismatch: got %v, want %v", i, prim.TexCoords0[i], wantMesh.UVs[i])
		}
		if math.Abs(float64(prim.TexCoords1[i].X-wantMesh.UV2s[i].X)) > 1e-5 ||
			math.Abs(float64(prim.TexCoords1[i].Y-wantMesh.UV2s[i].Y)) > 1e-5 {
			t.Fatalf("TEXCOORD_1[%d] mismatch: got %v, want %v", i, prim.TexCoords1[i], wantMesh.UV2s[i])
		}
	}
}

func TestUVChannelCopySwapDrop(t *testing.T) {
	b := makeBuiltSingle("box", makeTiledOverlappingBoxMesh())
	if _, err := GenerateBuiltUV2(b, "", UV2GenerateOptions{Size: 512, Margin: 4, AngleLimit: 66}); err != nil {
		t.Fatalf("GenerateBuiltUV2: %v", err)
	}
	m := &b.Drawables[0].Parts[0].Mesh
	origUV0 := append([]math3d.Vec2(nil), m.UVs...)
	origUV1 := append([]math3d.Vec2(nil), m.UV2s...)

	// Swap UV0 <-> UV1.
	rep, err := SwapBuiltUVChannels(b, "")
	if err != nil {
		t.Fatalf("SwapBuiltUVChannels: %v", err)
	}
	if rep.Parts != 1 || rep.Vertices != len(origUV0) {
		t.Errorf("swap report = %+v", rep)
	}
	for i := range origUV0 {
		if m.UVs[i] != origUV1[i] || m.UV2s[i] != origUV0[i] {
			t.Fatalf("swap mismatch at %d", i)
		}
	}
	if len(m.Tangents) != len(m.Positions) {
		t.Errorf("expected tangents regenerated after swap")
	}

	// Copy 0:1 -> UV1 becomes copy of current UV0 (= origUV1).
	if _, err := CopyBuiltUVChannel(b, "", 0, 1); err != nil {
		t.Fatalf("CopyBuiltUVChannel 0:1: %v", err)
	}
	for i := range origUV1 {
		if m.UV2s[i] != origUV1[i] {
			t.Fatalf("copy 0:1 mismatch at %d", i)
		}
	}

	// Modify UV2s and copy 1:0.
	m.UV2s[0] = math3d.Vec2{X: 0.125, Y: 0.875}
	if _, err := CopyBuiltUVChannel(b, "", 1, 0); err != nil {
		t.Fatalf("CopyBuiltUVChannel 1:0: %v", err)
	}
	if m.UVs[0] != (math3d.Vec2{X: 0.125, Y: 0.875}) {
		t.Fatalf("copy 1:0 did not update UV0: got %v", m.UVs[0])
	}

	// Drop UV2.
	dropRep, err := DropBuiltUV2(b, "")
	if err != nil {
		t.Fatalf("DropBuiltUV2: %v", err)
	}
	if dropRep.Parts != 1 || len(m.UV2s) != 0 {
		t.Fatalf("drop-uv2 failed: rep=%+v len=%d", dropRep, len(m.UV2s))
	}

	// Audit channel 1 after drop -> HasUV false, LightmapReady false.
	_, stats, err := RenderUVLayoutWithOptions(&Scene{Built: b}, "", UVLayoutOptions{Size: 128, UVSize: 512, Channel: 1})
	if err != nil {
		t.Fatalf("audit dropped UV2: %v", err)
	}
	st := stats["box"]
	if st.HasUV || st.LightmapReady == nil || *st.LightmapReady {
		t.Errorf("expected HasUV=false and LightmapReady=false after drop, got %+v", st)
	}

	// Idempotent second drop succeeds with 0 parts modified.
	dropRep2, err := DropBuiltUV2(b, "")
	if err != nil || dropRep2.Parts != 0 {
		t.Errorf("second DropBuiltUV2 = %+v, %v; want Parts=0, nil", dropRep2, err)
	}

	// Swap without UV2 must return an error.
	if _, err := SwapBuiltUVChannels(b, ""); err == nil {
		t.Errorf("expected SwapBuiltUVChannels to fail when UV2 is absent")
	}
}

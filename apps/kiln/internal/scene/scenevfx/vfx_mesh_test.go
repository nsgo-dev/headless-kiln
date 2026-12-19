package scenevfx

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestVFXMeshAllTypesAndDeterminism(t *testing.T) {
	cases := []struct {
		name string
		spec VFXMeshSpec
	}{
		{name: "slash", spec: VFXMeshSpec{Type: VFXTypeSlash}},
		{name: "shockwave", spec: VFXMeshSpec{Type: VFXTypeShockwave, Height: 0.25}},
		{name: "beam_tube", spec: VFXMeshSpec{Type: VFXTypeBeam}},
		{name: "beam_crossed_jagged", spec: VFXMeshSpec{Type: VFXTypeBeam, Crossed: true, Jagged: 0.2, Seed: 42}},
		{name: "vortex", spec: VFXMeshSpec{Type: VFXTypeVortex}},
		{name: "aura_sphere", spec: VFXMeshSpec{Type: VFXTypeAura}},
		{name: "aura_hemi", spec: VFXMeshSpec{Type: VFXTypeAura, Hemi: true}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			scA, stA, err := BuildVFXMesh(tc.spec)
			if err != nil {
				t.Fatalf("BuildVFXMesh failed: %v", err)
			}
			scB, stB, err := BuildVFXMesh(tc.spec)
			if err != nil {
				t.Fatalf("second BuildVFXMesh failed: %v", err)
			}
			if stA != stB {
				t.Fatalf("stats not deterministic: %+v vs %+v", stA, stB)
			}
			if stA.Vertices == 0 || stA.Triangles == 0 {
				t.Fatalf("expected non-empty mesh, got %+v", stA)
			}
			if !stA.HasUVs || !stA.HasNormals || !stA.HasTangents || !stA.HasVertexColors {
				t.Fatalf("expected UVs, normals, tangents and vertex colors: %+v", stA)
			}
			if !stA.DoubleSided || !stA.Unlit {
				t.Fatalf("expected double-sided unlit material: %+v", stA)
			}
			if stA.UVFlow == "" || stA.AlphaFade == "" {
				t.Fatalf("expected non-empty UVFlow and AlphaFade metadata: %+v", stA)
			}
			if stA.AlphaMin > 1e-5 || stA.AlphaMax < 0.95 {
				t.Fatalf("expected alpha fade range covering [0, ~1], got [%v, %v]", stA.AlphaMin, stA.AlphaMax)
			}

			part := scA.Built.Drawables[0].Parts[0]
			if part.Material.AlphaMode != render3d.AlphaBlend {
				t.Fatalf("expected AlphaBlend material, got %v", part.Material.AlphaMode)
			}
			m := part.Mesh
			var minU, maxU, minV, maxV float32 = 10, -10, 10, -10
			for i, uv := range m.UVs {
				if uv.X < -1e-5 || uv.X > 1+1e-5 || uv.Y < -1e-5 || uv.Y > 1+1e-5 {
					t.Fatalf("vertex %d UV out of [0,1]^2: %v", i, uv)
				}
				minU, maxU = min(minU, uv.X), max(maxU, uv.X)
				minV, maxV = min(minV, uv.Y), max(maxV, uv.Y)
			}
			if minU > 1e-4 || maxU < 1-1e-4 || minV > 1e-4 || maxV < 1-1e-4 {
				t.Fatalf("expected UVs to span [0,1]^2, got U=[%v,%v] V=[%v,%v]", minU, maxU, minV, maxV)
			}
			for i, n := range m.Normals {
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("vertex %d non-unit normal %v (len=%v)", i, n, l)
				}
			}
			for i, c := range part.VertexColors {
				if c.W < -1e-5 || c.W > 1+1e-5 {
					t.Fatalf("vertex %d alpha out of [0,1]: %v", i, c.W)
				}
			}

			glbA, rep, err := sceneexportglb.ExportGLB(scA.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB A failed: %v", err)
			}
			glbB, _, err := sceneexportglb.ExportGLB(scB.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB B failed: %v", err)
			}
			if !bytes.Equal(glbA, glbB) {
				t.Fatalf("GLB output not deterministic")
			}
			if rep.Meshes != 1 || rep.Materials != 1 {
				t.Fatalf("expected 1 mesh and 1 material in GLB, got meshes=%d materials=%d", rep.Meshes, rep.Materials)
			}
		})
	}
}

func TestVFXSlashCrescentTaperAndAlpha(t *testing.T) {
	taper := 1.0
	sc, stats, err := BuildVFXMesh(VFXMeshSpec{
		Type:     VFXTypeSlash,
		Radius:   2.0,
		Width:    0.6,
		ArcDeg:   160,
		Segments: 32,
		Taper:    &taper,
	})
	if err != nil {
		t.Fatalf("BuildVFXMesh slash failed: %v", err)
	}
	part := sc.Built.Drawables[0].Parts[0]
	pos := part.Mesh.Positions
	vc := part.VertexColors

	// Row stride is 3 (inner=0, core=1, outer=2).
	// At start tip (i=0) and end tip (i=32), inner and outer should pinch to sharp points at radius 2.0.
	dist := func(idx int) float64 {
		p := pos[idx]
		return math.Hypot(float64(p.X), float64(p.Z))
	}
	if math.Abs(dist(0)-2.0) > 1e-3 || math.Abs(dist(2)-2.0) > 1e-3 {
		t.Fatalf("expected sharp tip at radius 2.0, got inner=%v outer=%v", dist(0), dist(2))
	}
	// At mid-swing (i=16), outer radius is 2.0 and inner radius is 2.0 - 0.6 = 1.4.
	midBase := 16 * 3
	if math.Abs(dist(midBase)-1.4) > 1e-3 || math.Abs(dist(midBase+2)-2.0) > 1e-3 {
		t.Fatalf("expected mid-swing radii [1.4, 2.0], got [%v, %v]", dist(midBase), dist(midBase+2))
	}
	// Alpha fade: 0 at tips and edges, 1 at center core.
	if vc[0].W > 1e-5 || vc[midBase].W > 1e-5 || vc[midBase+2].W > 1e-5 {
		t.Fatalf("expected zero alpha on tips/edges, got tip=%v inner=%v outer=%v", vc[0].W, vc[midBase].W, vc[midBase+2].W)
	}
	if math.Abs(float64(vc[midBase+1].W)-1.0) > 1e-4 {
		t.Fatalf("expected full alpha at blade core, got %v", vc[midBase+1].W)
	}
	if stats.Bounds.Min[1] != 0 || stats.Bounds.Max[1] != 0 {
		t.Fatalf("expected flat XZ slash ribbon, got Y bounds [%v, %v]", stats.Bounds.Min[1], stats.Bounds.Max[1])
	}
}

func TestVFXShockwaveDomeAndNormals(t *testing.T) {
	sc, stats, err := BuildVFXMesh(VFXMeshSpec{
		Type:     VFXTypeShockwave,
		Radius:   1.5,
		Width:    0.4,
		Height:   0.3,
		Segments: 48,
	})
	if err != nil {
		t.Fatalf("BuildVFXMesh shockwave failed: %v", err)
	}
	if math.Abs(stats.Bounds.Max[1]-0.3) > 1e-3 || math.Abs(stats.Bounds.Min[1]) > 1e-3 {
		t.Fatalf("expected dome Y bounds [0, 0.3], got [%v, %v]", stats.Bounds.Min[1], stats.Bounds.Max[1])
	}
	if math.Abs(stats.Bounds.Max[0]-1.7) > 1e-2 {
		t.Fatalf("expected outer radius 1.7, got max X %v", stats.Bounds.Max[0])
	}
	vc := sc.Built.Drawables[0].Parts[0].VertexColors
	// 5 radial rows: inner (j=0) and outer (j=4) fade to 0, crest (j=2) is 1.
	if vc[0].W > 1e-5 || vc[4].W > 1e-5 || math.Abs(float64(vc[2].W)-1.0) > 1e-4 {
		t.Fatalf("unexpected shockwave alpha profile: inner=%v crest=%v outer=%v", vc[0].W, vc[2].W, vc[4].W)
	}
}

func TestVFXBeamCrossedAndJaggedLightning(t *testing.T) {
	sc1, st1, err := BuildVFXMesh(VFXMeshSpec{
		Type:     VFXTypeBeam,
		Length:   4.0,
		Radius:   0.2,
		Segments: 24,
		Jagged:   0.35,
		Seed:     7,
		Crossed:  true,
	})
	if err != nil {
		t.Fatalf("BuildVFXMesh beam failed: %v", err)
	}
	sc2, _, err := BuildVFXMesh(VFXMeshSpec{
		Type:     VFXTypeBeam,
		Length:   4.0,
		Radius:   0.2,
		Segments: 24,
		Jagged:   0.35,
		Seed:     99,
		Crossed:  true,
	})
	if err != nil {
		t.Fatalf("BuildVFXMesh beam seed 99 failed: %v", err)
	}
	if st1.Bounds.Min[2] < -0.2 || st1.Bounds.Max[2] > 4.2 {
		t.Fatalf("expected Z bounds within [-radius, length+radius], got [%v, %v]", st1.Bounds.Min[2], st1.Bounds.Max[2])
	}
	// Spine center vertices (j=1) at start (i=0) and end (i=24) must stay pinned at (0,0,0) and (0,0,4).
	p1 := sc1.Built.Drawables[0].Parts[0].Mesh.Positions
	p2 := sc2.Built.Drawables[0].Parts[0].Mesh.Positions
	if math.Abs(float64(p1[1].X)) > 1e-5 || math.Abs(float64(p1[1].Y)) > 1e-5 || math.Abs(float64(p1[1].Z)) > 1e-5 {
		t.Fatalf("expected beam start spine pinned at origin, got %v", p1[1])
	}
	endCenter := p1[24*3+1]
	if math.Abs(float64(endCenter.X)) > 1e-5 || math.Abs(float64(endCenter.Y)) > 1e-5 || math.Abs(float64(endCenter.Z)-4.0) > 1e-5 {
		t.Fatalf("expected beam end spine pinned at (0,0,4), got %v", endCenter)
	}
	// Different seeds should produce different jagged lightning geometry.
	diffs := 0
	for i := range p1 {
		if math.Abs(float64(p1[i].X-p2[i].X)) > 1e-4 || math.Abs(float64(p1[i].Y-p2[i].Y)) > 1e-4 {
			diffs++
		}
	}
	if diffs == 0 {
		t.Fatalf("expected different seeds to produce different jagged lightning displacements")
	}
}

func TestVFXVortexSpiralUVAndBounds(t *testing.T) {
	twist := 360.0
	sc, stats, err := BuildVFXMesh(VFXMeshSpec{
		Type:         VFXTypeVortex,
		Height:       3.0,
		RadiusBottom: 0.2,
		RadiusTop:    1.2,
		TwistDeg:     &twist,
		Segments:     32,
		Rings:        24,
	})
	if err != nil {
		t.Fatalf("BuildVFXMesh vortex failed: %v", err)
	}
	if math.Abs(stats.Bounds.Min[1]) > 1e-3 || math.Abs(stats.Bounds.Max[1]-3.0) > 1e-3 {
		t.Fatalf("expected vortex Y bounds [0, 3.0], got [%v, %v]", stats.Bounds.Min[1], stats.Bounds.Max[1])
	}
	if math.Abs(stats.Bounds.Max[0]-1.2) > 1e-2 {
		t.Fatalf("expected vortex top radius 1.2, got max X %v", stats.Bounds.Max[0])
	}
	part := sc.Built.Drawables[0].Parts[0]
	vc := part.VertexColors
	stride := 32 + 1
	// Bottom ring (r=0) and top ring (r=24) fade to 0; mid ring (r=12) is opaque 1.
	if vc[0].W > 1e-5 || vc[24*stride].W > 1e-5 || math.Abs(float64(vc[12*stride].W)-1.0) > 1e-4 {
		t.Fatalf("unexpected vortex alpha: bottom=%v mid=%v top=%v", vc[0].W, vc[12*stride].W, vc[24*stride].W)
	}
}

func TestVFXAuraSphereAndHemiFresnel(t *testing.T) {
	scHemi, stHemi, err := BuildVFXMesh(VFXMeshSpec{
		Type:     VFXTypeAura,
		Radius:   1.5,
		Hemi:     true,
		Segments: 32,
		Rings:    16,
	})
	if err != nil {
		t.Fatalf("BuildVFXMesh aura hemi failed: %v", err)
	}
	if math.Abs(stHemi.Bounds.Min[1]) > 1e-3 || math.Abs(stHemi.Bounds.Max[1]-1.5) > 1e-3 {
		t.Fatalf("expected hemi Y bounds [0, 1.5], got [%v, %v]", stHemi.Bounds.Min[1], stHemi.Bounds.Max[1])
	}
	part := scHemi.Built.Drawables[0].Parts[0]
	for i, p := range part.Mesh.Positions {
		n := part.Mesh.Normals[i]
		dot := (float64(p.X)*float64(n.X) + float64(p.Y)*float64(n.Y) + float64(p.Z)*float64(n.Z)) / 1.5
		if dot < 0.999 {
			t.Fatalf("vertex %d normal not outward radial for Fresnel: dot=%v", i, dot)
		}
	}
	// Apex (r=0) has alpha 1, ground base (r=16) fades to 0.
	stride := 32 + 1
	if math.Abs(float64(part.VertexColors[0].W)-1.0) > 1e-4 || part.VertexColors[16*stride].W > 1e-5 {
		t.Fatalf("unexpected aura hemi alpha: apex=%v base=%v", part.VertexColors[0].W, part.VertexColors[16*stride].W)
	}

	_, stFull, err := BuildVFXMesh(VFXMeshSpec{Type: VFXTypeAura, Radius: 1.5, Hemi: false})
	if err != nil {
		t.Fatalf("BuildVFXMesh aura sphere failed: %v", err)
	}
	if math.Abs(stFull.Bounds.Min[1]+1.5) > 1e-3 || math.Abs(stFull.Bounds.Max[1]-1.5) > 1e-3 {
		t.Fatalf("expected full sphere Y bounds [-1.5, 1.5], got [%v, %v]", stFull.Bounds.Min[1], stFull.Bounds.Max[1])
	}
}

func TestVFXValidationErrors(t *testing.T) {
	neg := -1.0
	badTaper := 1.5
	cases := []VFXMeshSpec{
		{Type: ""},
		{Type: "fireball"},
		{Type: VFXTypeSlash, Radius: -1},
		{Type: VFXTypeSlash, ArcDeg: 400},
		{Type: VFXTypeSlash, Taper: &badTaper},
		{Type: VFXTypeShockwave, Segments: 2},
		{Type: VFXTypeBeam, Jagged: -0.1},
		{Type: VFXTypeVortex, RadiusTop: -0.5},
		{Type: VFXTypeAura, Rings: 1},
		{Type: VFXTypeAura, Emissive: &neg},
		{Type: VFXTypeAura, Color: "not-a-color"},
	}
	for i, spec := range cases {
		if _, _, err := BuildVFXMesh(spec); err == nil {
			t.Errorf("case %d (%+v): expected error, got nil", i, spec)
		}
	}
}

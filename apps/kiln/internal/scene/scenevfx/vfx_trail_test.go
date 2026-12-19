package scenevfx

import (
	"bytes"
	"image"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestVFXTrailAllTypesDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()

	cases := []struct {
		name string
		spec VFXTrailSpec
	}{
		{
			name: "slash_arc",
			spec: VFXTrailSpec{Type: VFXTrailSlashArc, AngleDeg: 150, TiltDeg: 15, TwistDeg: 25},
		},
		{
			name: "spin_vortex",
			spec: VFXTrailSpec{Type: VFXTrailSpinVortex, Turns: 1.75, Height: 2.0, TwistDeg: 45},
		},
		{
			name: "thrust_cone",
			spec: VFXTrailSpec{Type: VFXTrailThrustCone, Height: 2.4, Blades: 4, TwistDeg: 60},
		},
		{
			name: "projectile_ribbon_default",
			spec: VFXTrailSpec{Type: VFXTrailProjectileRibbon, TwistDeg: 30},
		},
		{
			name: "claw_swipe",
			spec: VFXTrailSpec{Type: VFXTrailClawSwipe, Blades: 3, AngleDeg: 140},
		},
		{
			name: "shockwave_ring",
			spec: VFXTrailSpec{Type: VFXTrailShockwaveRing, Height: 0.7, AngleDeg: 360},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			scA, stA, err := BuildVFXTrail(tc.spec)
			if err != nil {
				t.Fatalf("BuildVFXTrail A failed: %v", err)
			}
			scB, stB, err := BuildVFXTrail(tc.spec)
			if err != nil {
				t.Fatalf("BuildVFXTrail B failed: %v", err)
			}
			if stA != stB {
				t.Fatalf("stats not deterministic: %+v vs %+v", stA, stB)
			}
			if stA.Vertices == 0 || stA.Triangles == 0 {
				t.Fatalf("expected non-empty mesh, got %+v", stA)
			}
			if !stA.HasUVs || !stA.HasNormals || !stA.HasTangents || !stA.HasVertexColors {
				t.Fatalf("missing required vertex attributes: %+v", stA)
			}
			if !stA.DoubleSided {
				t.Fatalf("expected double-sided material: %+v", stA)
			}
			if stA.AlphaMin > 1e-5 || stA.AlphaMax < 1.0-1e-5 {
				t.Fatalf("expected alpha range [0, 1], got [%v, %v]", stA.AlphaMin, stA.AlphaMax)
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

				// Verify alpha tracks U: 0 at tail (U=0), 1 at leading edge (U=1).
				a := part.VertexColors[i].W
				if uv.X <= 1e-6 && a > 1e-5 {
					t.Fatalf("vertex %d at tail U=0 has non-zero alpha %v", i, a)
				}
				if uv.X >= 1.0-1e-6 && math.Abs(float64(a)-1.0) > 1e-4 {
					t.Fatalf("vertex %d at head U=1 has alpha %v, want 1.0", i, a)
				}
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

			// GLB export determinism + round-trip reload.
			glbA, rep, err := sceneexportglb.ExportGLB(scA.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB A failed: %v", err)
			}
			glbB, _, err := sceneexportglb.ExportGLB(scB.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB B failed: %v", err)
			}
			if !bytes.Equal(glbA, glbB) {
				t.Fatalf("GLB output not deterministic for %s", tc.name)
			}
			if rep.Meshes != 1 || rep.Materials != 1 {
				t.Fatalf("expected 1 mesh and 1 material, got meshes=%d materials=%d", rep.Meshes, rep.Materials)
			}

			glbName := tc.name + ".glb"
			if err := os.WriteFile(filepath.Join(dir, glbName), glbA, 0o644); err != nil {
				t.Fatalf("write glb: %v", err)
			}
			reloaded, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(dir), glbName, scenecore2.ImportOptions{})
			if err != nil {
				t.Fatalf("LoadModelFS(%s): %v (diags: %+v)", glbName, err, ds)
			}
			if reloaded.Built == nil || len(reloaded.Built.Drawables) == 0 || len(reloaded.Built.Drawables[0].Parts) == 0 {
				t.Fatalf("reloaded GLB %s has no drawable parts", glbName)
			}
			rp := reloaded.Built.Drawables[0].Parts[0]
			if len(rp.Mesh.Positions) != stA.Vertices {
				t.Fatalf("round-trip vertex count mismatch: got %d, want %d", len(rp.Mesh.Positions), stA.Vertices)
			}
			if len(rp.Mesh.UVs) != stA.Vertices {
				t.Fatalf("round-trip UV count mismatch: got %d, want %d", len(rp.Mesh.UVs), stA.Vertices)
			}
			if !rp.Material.DoubleSided {
				t.Fatalf("round-trip lost DoubleSided flag")
			}
		})
	}
}

func TestVFXTrailUMonotonicAndColorGradient(t *testing.T) {
	segs := 24
	sc, _, err := BuildVFXTrail(VFXTrailSpec{
		Type:      VFXTrailSlashArc,
		Segments:  segs,
		HeadColor: "#ff2200",
		TailColor: "#0022ff",
	})
	if err != nil {
		t.Fatalf("BuildVFXTrail slash-arc failed: %v", err)
	}
	part := sc.Built.Drawables[0].Parts[0]
	const acrossRows = 3

	prevU := float32(-1)
	prevA := float32(-1)
	for i := 0; i <= segs; i++ {
		idx := i*acrossRows + 1 // center row v=0.5
		u := part.Mesh.UVs[idx].X
		c := part.VertexColors[idx]
		if u <= prevU {
			t.Fatalf("station %d: U not strictly increasing (%v <= %v)", i, u, prevU)
		}
		if c.W <= prevA {
			t.Fatalf("station %d: COLOR_0.A not strictly increasing (%v <= %v)", i, c.W, prevA)
		}
		prevU = u
		prevA = c.W
	}

	// Verify tail (i=0) is blue-dominant with alpha 0, head (i=segs) is red-dominant with alpha 1.
	tailC := part.VertexColors[0]
	headC := part.VertexColors[segs*acrossRows+2]
	if tailC.W != 0 || tailC.Z <= tailC.X {
		t.Fatalf("unexpected tail color %+v (want alpha=0, blue > red)", tailC)
	}
	if math.Abs(float64(headC.W)-1.0) > 1e-5 || headC.X <= headC.Z {
		t.Fatalf("unexpected head color %+v (want alpha=1, red > blue)", headC)
	}
}

func TestVFXTrailClawSwipeBladeCount(t *testing.T) {
	segs := 20
	sc3, st3, err := BuildVFXTrail(VFXTrailSpec{
		Type:     VFXTrailClawSwipe,
		Blades:   3,
		Segments: segs,
		Height:   0.6,
	})
	if err != nil {
		t.Fatalf("BuildVFXTrail claw-swipe(3): %v", err)
	}
	sc5, st5, err := BuildVFXTrail(VFXTrailSpec{
		Type:     VFXTrailClawSwipe,
		Blades:   5,
		Segments: segs,
		Height:   0.6,
	})
	if err != nil {
		t.Fatalf("BuildVFXTrail claw-swipe(5): %v", err)
	}

	vertsPerBlade := (segs + 1) * 3
	if st3.Blades != 3 || st3.Vertices != 3*vertsPerBlade {
		t.Fatalf("expected 3 blades / %d verts, got blades=%d verts=%d", 3*vertsPerBlade, st3.Blades, st3.Vertices)
	}
	if st5.Blades != 5 || st5.Vertices != 5*vertsPerBlade {
		t.Fatalf("expected 5 blades / %d verts, got blades=%d verts=%d", 5*vertsPerBlade, st5.Blades, st5.Vertices)
	}

	// Verify each blade in claw-swipe has monotonic U from 0 -> 1 and distinct Y offsets.
	part := sc3.Built.Drawables[0].Parts[0]
	var ys [3]float32
	for b := range 3 {
		start := b * vertsPerBlade
		ys[b] = part.Mesh.Positions[start].Y
		prevU := float32(-1)
		for i := 0; i <= segs; i++ {
			u := part.Mesh.UVs[start+i*3].X
			if u <= prevU {
				t.Fatalf("blade %d station %d: U not monotonic (%v <= %v)", b, i, u, prevU)
			}
			prevU = u
		}
	}
	if !(ys[0] < ys[1] && ys[1] < ys[2]) {
		t.Fatalf("expected 3 claw blades vertically staggered, got Y=%v", ys)
	}
	_ = sc5
}

func TestVFXTrailProjectileRibbonCrossedPlanesAndCustomPoints(t *testing.T) {
	pts, err := ParseTrailPoints("0,0,0; 0.5,1.0,1.5; 0,0.5,3.5")
	if err != nil {
		t.Fatalf("ParseTrailPoints: %v", err)
	}
	segs := 24
	sc, st, err := BuildVFXTrail(VFXTrailSpec{
		Type:     VFXTrailProjectileRibbon,
		Points:   pts,
		Segments: segs,
	})
	if err != nil {
		t.Fatalf("BuildVFXTrail projectile-ribbon: %v", err)
	}
	if st.Blades != 2 {
		t.Fatalf("expected 2 crossed planes (Blades=2), got %d", st.Blades)
	}
	vertsPerPlane := (segs + 1) * 3
	if st.Vertices != 2*vertsPerPlane {
		t.Fatalf("expected %d verts for 2 crossed planes, got %d", 2*vertsPerPlane, st.Vertices)
	}

	// At mid-trail station, the two plane normals must be orthogonal (dot ≈ 0).
	part := sc.Built.Drawables[0].Parts[0]
	midStation := segs / 2
	n0 := part.Mesh.Normals[midStation*3+1]
	n1 := part.Mesh.Normals[vertsPerPlane+midStation*3+1]
	dot := math.Abs(float64(dotVec3(n0, n1)))
	if dot > 1e-3 {
		t.Fatalf("expected orthogonal crossed planes at mid-trail, got |n0·n1|=%v (n0=%v, n1=%v)", dot, n0, n1)
	}

	// Both planes share the same spine center at v=0.5 and monotonic U 0->1.
	for p := range 2 {
		base := p * vertsPerPlane
		prevU := float32(-1)
		for i := 0; i <= segs; i++ {
			u := part.Mesh.UVs[base+i*3+1].X
			if u <= prevU {
				t.Fatalf("plane %d station %d: U not monotonic (%v <= %v)", p, i, u, prevU)
			}
			prevU = u
		}
	}
	c0 := part.Mesh.Positions[midStation*3+1]
	c1 := part.Mesh.Positions[vertsPerPlane+midStation*3+1]
	if lenVec3(subVec3(c0, c1)) > 1e-4 {
		t.Fatalf("expected crossed planes to intersect along spine center, got %v vs %v", c0, c1)
	}
}

func TestVFXTrailWithTextureEmbeddedAndRoundTrip(t *testing.T) {
	sc, st, err := BuildVFXTrail(VFXTrailSpec{
		Type:        VFXTrailSlashArc,
		WithTexture: true,
		HeadColor:   "#ffaa33",
		TailColor:   "#661100",
		Seed:        7,
	})
	if err != nil {
		t.Fatalf("BuildVFXTrail with texture: %v", err)
	}
	if !st.HasTexture {
		t.Fatal("expected HasTexture=true")
	}
	mat := sc.Built.Drawables[0].Parts[0].Material
	if mat.BaseColorTexture == nil || mat.BaseColorTexture.Image == nil {
		t.Fatal("expected BaseColorTexture image")
	}
	if mat.EmissiveTexture == nil || mat.EmissiveTexture.Image == nil {
		t.Fatal("expected EmissiveTexture image")
	}

	// Verify texture is non-uniform and alpha increases from tail (x=0) to head (x=w-1).
	nrgba, ok := mat.BaseColorTexture.Image.(*image.NRGBA)
	if !ok {
		t.Fatalf("expected *image.NRGBA, got %T", mat.BaseColorTexture.Image)
	}
	b := nrgba.Bounds()
	midY := b.Dy() / 2
	tailAlpha := nrgba.NRGBAAt(0, midY).A
	headAlpha := nrgba.NRGBAAt(b.Dx()-1, midY).A
	if tailAlpha != 0 || headAlpha <= tailAlpha {
		t.Fatalf("expected streak texture alpha to fade from 0 at tail to bright at head, got tail=%d head=%d", tailAlpha, headAlpha)
	}

	// Round-trip through GLB and verify textures survive.
	glb, _, err := sceneexportglb.ExportGLB(sc.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "textured.glb"), glb, 0o644); err != nil {
		t.Fatalf("write glb: %v", err)
	}
	reloaded, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(dir), "textured.glb", scenecore2.ImportOptions{})
	if err != nil {
		t.Fatalf("LoadModelFS: %v (diags: %+v)", err, ds)
	}
	rmat := reloaded.Built.Drawables[0].Parts[0].Material
	if rmat.BaseColorTexture == nil || rmat.EmissiveTexture == nil {
		t.Fatalf("round-trip lost embedded textures: base=%v emissive=%v", rmat.BaseColorTexture != nil, rmat.EmissiveTexture != nil)
	}
}

func TestVFXTrailValidationErrors(t *testing.T) {
	neg := -1.0
	innerBig := 2.0
	outerSmall := 1.0
	cases := []VFXTrailSpec{
		{Type: ""},
		{Type: "unknown"},
		{Type: VFXTrailSlashArc, AngleDeg: 400},
		{Type: VFXTrailSlashArc, InnerRadius: &innerBig, OuterRadius: &outerSmall},
		{Type: VFXTrailSlashArc, Segments: 2},
		{Type: VFXTrailSpinVortex, Turns: -1},
		{Type: VFXTrailSpinVortex, Height: -0.5},
		{Type: VFXTrailThrustCone, Blades: -1},
		{Type: VFXTrailClawSwipe, Blades: -2},
		{Type: VFXTrailProjectileRibbon, Points: []math3d.Vec3{{X: 0, Y: 0, Z: 0}}},
		{Type: VFXTrailProjectileRibbon, Points: []math3d.Vec3{{X: 1, Y: 1, Z: 1}, {X: 1, Y: 1, Z: 1}}},
		{Type: VFXTrailSlashArc, Emissive: &neg},
		{Type: VFXTrailSlashArc, HeadColor: "not-a-color"},
		{Type: VFXTrailSlashArc, TailColor: "not-a-color"},
	}
	for i, spec := range cases {
		if _, _, err := BuildVFXTrail(spec); err == nil {
			t.Errorf("case %d (%+v): expected error, got nil", i, spec)
		}
	}
	if _, err := ParseTrailPoints("1,2"); err == nil {
		t.Error("ParseTrailPoints(1,2): expected error")
	}
	if _, err := ParseTrailPoints("0,0,0"); err == nil {
		t.Error("ParseTrailPoints(single point): expected error")
	}
}

package authormeshuvcopy

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mtrkBoolPtr(v bool) *bool { return &v }

func TestMeshTrackAllStylesGeometryAndNormals(t *testing.T) {
	styles := []struct {
		name           string
		defaultGauge   float64
		defaultBallast bool
		defaultGlow    bool
		wantMats       []string
	}{
		{"railroad", 1.435, true, false, []string{"track_rail", "track_tie", "track_ballast", "track_hardware"}},
		{"minecart", 0.75, false, false, []string{"track_rail", "track_tie", "track_hardware"}},
		{"tram", 1.435, false, false, []string{"track_rail", "track_tie", "track_ballast", "track_hardware"}},
		{"bumper", 1.435, true, false, []string{"track_rail", "track_tie", "track_ballast", "track_hardware", "track_accent"}},
		{"monorail", 0.85, false, true, []string{"track_rail", "track_tie", "track_ballast", "track_hardware", "track_accent", "track_glow"}},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshTrackOptions()
			opts.Style = tc.name
			built, rep, err := BuildMeshTrack(opts)
			if err != nil {
				t.Fatalf("BuildMeshTrack(%s): %v", tc.name, err)
			}
			if rep.Style != tc.name {
				t.Fatalf("expected style %q, got %q", tc.name, rep.Style)
			}
			if math.Abs(rep.Gauge-tc.defaultGauge) > 1e-6 {
				t.Fatalf("expected default gauge %g for %s, got %g", tc.defaultGauge, tc.name, rep.Gauge)
			}
			if rep.Ballast != tc.defaultBallast {
				t.Fatalf("expected default ballast=%v for %s, got %v", tc.defaultBallast, tc.name, rep.Ballast)
			}
			if rep.Glow != tc.defaultGlow || rep.HasEmissive != tc.defaultGlow {
				t.Fatalf("expected glow/hasEmissive=%v for %s, got glow=%v hasEmissive=%v",
					tc.defaultGlow, tc.name, rep.Glow, rep.HasEmissive)
			}
			if rep.Vertices < 100 || rep.Triangles < 60 {
				t.Fatalf("expected non-trivial geometry for %s, got verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("expected grounded Y=0 for %s, got minY=%g", tc.name, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= 0.1 {
				t.Fatalf("expected positive height for %s, got maxY=%g", tc.name, rep.BoundsMax[1])
			}
			for _, wantMat := range tc.wantMats {
				if !slices.Contains(rep.Materials, wantMat) {
					t.Fatalf("%s missing expected material %q in %v", tc.name, wantMat, rep.Materials)
				}
			}

			mtrkAssertValidMesh(t, built)
		})
	}
}

func TestMeshTrackCurveArc(t *testing.T) {
	straightOpts := DefaultMeshTrackOptions()
	straightOpts.Style = "railroad"
	straightOpts.Length = 8.0
	straightOpts.Curve = 0
	_, straightRep, err := BuildMeshTrack(straightOpts)
	if err != nil {
		t.Fatalf("straight railroad: %v", err)
	}

	curvedOpts := straightOpts
	curvedOpts.Curve = 45.0
	curvedBuilt, curvedRep, err := BuildMeshTrack(curvedOpts)
	if err != nil {
		t.Fatalf("curved railroad (45 deg): %v", err)
	}
	if curvedRep.Curve != 45.0 {
		t.Fatalf("expected curve=45, got %g", curvedRep.Curve)
	}
	if math.Abs(curvedRep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("curved track not grounded: minY=%g", curvedRep.BoundsMin[1])
	}
	// A 45-degree bend on an 8m segment shifts +X bounds substantially vs straight.
	if curvedRep.BoundsMax[0] <= straightRep.BoundsMax[0]+0.5 {
		t.Fatalf("expected curved +X bound > straight +X bound + 0.5, got curved=%g straight=%g",
			curvedRep.BoundsMax[0], straightRep.BoundsMax[0])
	}
	mtrkAssertValidMesh(t, curvedBuilt)

	// Negative curve bends toward -X and stays valid.
	negOpts := straightOpts
	negOpts.Curve = -45.0
	negBuilt, negRep, err := BuildMeshTrack(negOpts)
	if err != nil {
		t.Fatalf("curved railroad (-45 deg): %v", err)
	}
	if negRep.BoundsMin[0] >= straightRep.BoundsMin[0]-0.5 {
		t.Fatalf("expected negative curve -X bound < straight -X bound - 0.5, got neg=%g straight=%g",
			negRep.BoundsMin[0], straightRep.BoundsMin[0])
	}
	mtrkAssertValidMesh(t, negBuilt)

	// Extreme short length + 90-degree curve must still produce valid outward normals.
	extremeOpts := DefaultMeshTrackOptions()
	extremeOpts.Style = "monorail"
	extremeOpts.Length = 1.5
	extremeOpts.Curve = 90.0
	extBuilt, _, err := BuildMeshTrack(extremeOpts)
	if err != nil {
		t.Fatalf("extreme curve monorail: %v", err)
	}
	mtrkAssertValidMesh(t, extBuilt)
}

func TestMeshTrackBallastAndGlowToggles(t *testing.T) {
	// Railroad with ballast=false should omit track_ballast and be lower.
	rrBase := DefaultMeshTrackOptions()
	rrBase.Style = "railroad"
	_, repWithBallast, err := BuildMeshTrack(rrBase)
	if err != nil {
		t.Fatalf("railroad default: %v", err)
	}

	rrNoBallast := rrBase
	rrNoBallast.Ballast = mtrkBoolPtr(false)
	_, repNoBallast, err := BuildMeshTrack(rrNoBallast)
	if err != nil {
		t.Fatalf("railroad no ballast: %v", err)
	}
	if repNoBallast.Ballast {
		t.Fatalf("expected ballast=false")
	}
	if slices.Contains(repNoBallast.Materials, "track_ballast") {
		t.Fatalf("expected track_ballast omitted when ballast=false, got %v", repNoBallast.Materials)
	}
	if repNoBallast.BoundsMax[1] >= repWithBallast.BoundsMax[1] {
		t.Fatalf("expected lower maxY without ballast: with=%g without=%g", repWithBallast.BoundsMax[1], repNoBallast.BoundsMax[1])
	}

	// Minecart with ballast=true should include track_ballast.
	mcBallast := DefaultMeshTrackOptions()
	mcBallast.Style = "minecart"
	mcBallast.Ballast = mtrkBoolPtr(true)
	_, mcRep, err := BuildMeshTrack(mcBallast)
	if err != nil {
		t.Fatalf("minecart with ballast: %v", err)
	}
	if !mcRep.Ballast || !slices.Contains(mcRep.Materials, "track_ballast") {
		t.Fatalf("expected track_ballast on minecart with ballast=true, got %v", mcRep.Materials)
	}

	// Monorail with glow=false should disable emissive strips.
	monoNoGlow := DefaultMeshTrackOptions()
	monoNoGlow.Style = "monorail"
	monoNoGlow.Glow = mtrkBoolPtr(false)
	builtNoGlow, repNoGlow, err := BuildMeshTrack(monoNoGlow)
	if err != nil {
		t.Fatalf("monorail glow=false: %v", err)
	}
	if repNoGlow.Glow || repNoGlow.HasEmissive {
		t.Fatalf("expected glow=false and hasEmissive=false, got glow=%v hasEmissive=%v", repNoGlow.Glow, repNoGlow.HasEmissive)
	}
	if slices.Contains(repNoGlow.Materials, "track_glow") {
		t.Fatalf("expected track_glow omitted when glow=false, got %v", repNoGlow.Materials)
	}
	for _, d := range builtNoGlow.Drawables {
		for _, p := range d.Parts {
			em := p.Material.Emissive
			if em.X != 0 || em.Y != 0 || em.Z != 0 {
				t.Fatalf("unexpected non-zero emissive on %s: %+v", p.Material.Name, em)
			}
		}
	}
}

func TestMeshTrackDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "track_a.glb")
	outB := filepath.Join(dir, "track_b.glb")

	opts := DefaultMeshTrackOptions()
	opts.Style = "railroad"
	opts.Length = 7.5
	opts.Curve = 30.0
	opts.RailColor = "#9aa0a8"
	opts.TieColor = "#4e3824"
	opts.BallastColor = "#757068"

	repA, err := WriteMeshTrackGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshTrackGLB A: %v", err)
	}
	repB, err := WriteMeshTrackGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshTrackGLB B: %v", err)
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles {
		t.Fatalf("report mismatch across deterministic runs: %+v vs %+v", repA, repB)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical GLB outputs across runs")
	}

	g, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Meshes) == 0 || len(g.Materials) < 4 {
		t.Fatalf("unexpected gltf mesh/material count: meshes=%d mats=%d", len(g.Meshes), len(g.Materials))
	}
}

func TestMeshTrackValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		edit func(*MeshTrackOptions)
	}{
		{"bad style", func(o *MeshTrackOptions) { o.Style = "coaster" }},
		{"length too small", func(o *MeshTrackOptions) { o.Length = 0.5 }},
		{"length too large", func(o *MeshTrackOptions) { o.Length = 50.0 }},
		{"length NaN", func(o *MeshTrackOptions) { o.Length = math.NaN() }},
		{"gauge too small", func(o *MeshTrackOptions) { o.Gauge = 0.2 }},
		{"gauge too large", func(o *MeshTrackOptions) { o.Gauge = 4.0 }},
		{"curve out of range", func(o *MeshTrackOptions) { o.Curve = 120.0 }},
		{"curve negative out of range", func(o *MeshTrackOptions) { o.Curve = -95.0 }},
		{"bad rail color", func(o *MeshTrackOptions) { o.RailColor = "not-a-hex" }},
		{"bad tie color", func(o *MeshTrackOptions) { o.TieColor = "#12345" }},
		{"bad ballast color", func(o *MeshTrackOptions) { o.BallastColor = "#gggggg" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshTrackOptions()
			tc.edit(&opts)
			if _, _, err := BuildMeshTrack(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshTrackGLB("", DefaultMeshTrackOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func mtrkAssertValidMesh(t *testing.T, built *scenemodel.Built) {
	t.Helper()
	for _, d := range built.Drawables {
		for _, part := range d.Parts {
			pos := part.Mesh.Positions
			norms := part.Mesh.Normals
			uvs := part.Mesh.UVs
			idx := part.Mesh.Indices
			if len(pos) != len(norms) || len(pos) != len(uvs) {
				t.Fatalf("attribute length mismatch in %s: pos=%d norm=%d uv=%d",
					part.Material.Name, len(pos), len(norms), len(uvs))
			}
			for i, n := range norms {
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("non-unit normal at %s[%d]: (%g,%g,%g) len=%g",
						part.Material.Name, i, n.X, n.Y, n.Z, l)
				}
			}
			for i, uv := range uvs {
				if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
					math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
					t.Fatalf("non-finite UV at %s[%d]: %+v", part.Material.Name, i, uv)
				}
			}
			for tIdx := 0; tIdx+2 < len(idx); tIdx += 3 {
				a := pos[idx[tIdx]]
				b := pos[idx[tIdx+1]]
				c := pos[idx[tIdx+2]]
				e1x, e1y, e1z := float64(b.X-a.X), float64(b.Y-a.Y), float64(b.Z-a.Z)
				e2x, e2y, e2z := float64(c.X-a.X), float64(c.Y-a.Y), float64(c.Z-a.Z)
				cx := e1y*e2z - e1z*e2y
				cy := e1z*e2x - e1x*e2z
				cz := e1x*e2y - e1y*e2x
				area := math.Sqrt(cx*cx + cy*cy + cz*cz)
				if area < 1e-9 {
					continue
				}
				na := norms[idx[tIdx]]
				dot := cx*float64(na.X) + cy*float64(na.Y) + cz*float64(na.Z)
				if dot < 0 {
					t.Fatalf("inverted triangle winding in %s tri %d (dot=%g)", part.Material.Name, tIdx/3, dot)
				}
			}
		}
	}
}

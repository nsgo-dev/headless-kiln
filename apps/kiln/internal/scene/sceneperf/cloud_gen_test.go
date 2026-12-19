package sceneperf

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestBuildCloudAllTypesDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()

	for _, kind := range CloudTypes() {
		t.Run(kind, func(t *testing.T) {
			spec := CloudSpec{
				Type: kind,
				Seed: 17,
			}
			scA, stA, err := BuildCloud(spec)
			if err != nil {
				t.Fatalf("BuildCloud(%s) A failed: %v", kind, err)
			}
			scB, stB, err := BuildCloud(spec)
			if err != nil {
				t.Fatalf("BuildCloud(%s) B failed: %v", kind, err)
			}
			if !reflect.DeepEqual(stA, stB) {
				t.Fatalf("non-deterministic stats: %+v vs %+v", stA, stB)
			}
			if stA.Type != kind || stA.Vertices == 0 || stA.Triangles == 0 {
				t.Fatalf("unexpected empty geometry: %+v", stA)
			}
			if !stA.HasUVs || !stA.HasNormals || !stA.HasTangents || stA.MaskAttribute != CloudMaskAttribute {
				t.Fatalf("missing required attributes: %+v", stA)
			}
			// Only alpha-blended cirrus keeps COLOR_0, as white carrying the edge fade.
			if stA.HasVertexColors != (kind == CloudTypeCirrus) {
				t.Fatalf("%s hasVertexColors = %v", kind, stA.HasVertexColors)
			}
			if math.Abs(stA.Bounds.Min[1]) > 1e-4 {
				t.Fatalf("expected bottom-anchored minY=0, got %.6f", stA.Bounds.Min[1])
			}
			if stA.Bounds.Max[0] <= stA.Bounds.Min[0] || stA.Bounds.Max[1] <= stA.Bounds.Min[1] || stA.Bounds.Max[2] <= stA.Bounds.Min[2] {
				t.Fatalf("degenerate bounds: %+v", stA.Bounds)
			}

			part := scA.Built.Drawables[0].Parts[0]
			if len(part.Mesh.Positions) != len(part.Mesh.Normals) ||
				len(part.Mesh.Positions) != len(part.Mesh.UVs) ||
				len(part.Mesh.Positions) != len(part.Mesh.Tangents) {
				t.Fatalf("attribute length mismatch on %s", kind)
			}
			mask := cloudMask(t, part)

			for i, n := range part.Mesh.Normals {
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("vertex %d non-unit normal %v (len=%v)", i, n, l)
				}
			}
			for i, uv := range part.Mesh.UVs {
				if uv.X < -1e-4 || uv.X > 1.0001 || uv.Y < -1e-4 || uv.Y > 1.0001 {
					t.Fatalf("vertex %d out-of-range UV %v", i, uv)
				}
			}

			// Verify the mask's R vertical sun-lit gradient: top band strictly brighter than bottom band.
			minY := stA.Bounds.Min[1]
			spanY := stA.Bounds.Max[1] - minY
			var topSum, botSum float64
			var topCount, botCount int
			for i, p := range part.Mesh.Positions {
				r := float64(mask[i].X)
				if r < -1e-4 || r > 1.0001 {
					t.Fatalf("vertex %d mask R out of [0,1]: %v", i, r)
				}
				h := (float64(p.Y) - minY) / spanY
				if h >= 0.75 {
					topSum += r
					topCount++
				} else if h <= 0.25 {
					botSum += r
					botCount++
				}
			}
			if topCount == 0 || botCount == 0 {
				t.Fatalf("%s missing top (%d) or bottom (%d) vertices", kind, topCount, botCount)
			}
			topAvg := topSum / float64(topCount)
			botAvg := botSum / float64(botCount)
			if topAvg <= botAvg+0.4 {
				t.Fatalf("%s mask R top avg (%.3f) should be substantially higher than bottom avg (%.3f)", kind, topAvg, botAvg)
			}

			// GLB export determinism + reload round-trip.
			glbA, rep, err := sceneexportglb.ExportGLB(scA.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB A failed: %v", err)
			}
			glbB, _, err := sceneexportglb.ExportGLB(scB.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB B failed: %v", err)
			}
			if !bytes.Equal(glbA, glbB) {
				t.Fatalf("%s GLB bytes not deterministic", kind)
			}
			if rep.Meshes != 1 || rep.Materials != 1 {
				t.Fatalf("expected 1 mesh and 1 material, got meshes=%d materials=%d", rep.Meshes, rep.Materials)
			}

			glbName := kind + ".glb"
			if err := os.WriteFile(filepath.Join(dir, glbName), glbA, 0o644); err != nil {
				t.Fatalf("write glb: %v", err)
			}
			reloaded, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(dir), glbName, scenecore2.ImportOptions{})
			if err != nil {
				t.Fatalf("LoadModelFS(%s): %v (diags=%+v)", glbName, err, ds)
			}
			if reloaded.Built == nil || len(reloaded.Built.Drawables) == 0 || len(reloaded.Built.Drawables[0].Parts) == 0 {
				t.Fatalf("reloaded GLB %s has no drawable parts", glbName)
			}
			rp := reloaded.Built.Drawables[0].Parts[0]
			if len(rp.Mesh.Positions) != stA.Vertices {
				t.Fatalf("round-trip vertex count mismatch: got %d, want %d", len(rp.Mesh.Positions), stA.Vertices)
			}
			if len(rp.Mesh.Indices)/3 != stA.Triangles {
				t.Fatalf("round-trip triangle count mismatch: got %d, want %d", len(rp.Mesh.Indices)/3, stA.Triangles)
			}
			if a, ok := rp.Mesh.Custom[CloudMaskAttribute]; !ok || a.Components != 4 || len(a.Data) != 4*stA.Vertices {
				t.Fatalf("round-trip lost the %s attribute", CloudMaskAttribute)
			}
			if bytes.Contains(glbA, []byte(`"COLOR_0"`)) != stA.HasVertexColors {
				t.Fatalf("%s GLB COLOR_0 presence disagrees with hasVertexColors=%v", kind, stA.HasVertexColors)
			}
		})
	}
}

func TestBuildCloudAllMoods(t *testing.T) {
	seenBase := map[string]bool{}
	for _, mood := range CloudMoods() {
		sc, st, err := BuildCloud(CloudSpec{
			Type: CloudTypeCumulus,
			Mood: mood,
			Seed: 3,
		})
		if err != nil {
			t.Fatalf("BuildCloud mood=%s failed: %v", mood, err)
		}
		if st.Mood != mood {
			t.Fatalf("got mood %q, want %q", st.Mood, mood)
		}
		if st.TopColor == "" || st.BottomColor == "" || st.TopColor == st.BottomColor {
			t.Fatalf("mood %s expected distinct top/bottom colors, got top=%q bottom=%q", mood, st.TopColor, st.BottomColor)
		}
		if seenBase[st.TopColor] {
			t.Fatalf("duplicate top color %q across moods", st.TopColor)
		}
		seenBase[st.TopColor] = true

		part := sc.Built.Drawables[0].Parts[0]
		if mood == CloudMoodAlien && part.Material.Emissive.X <= 0 && part.Material.Emissive.Y <= 0 && part.Material.Emissive.Z <= 0 {
			t.Fatalf("alien mood expected luminous emissive > 0, got %v", part.Material.Emissive)
		}
	}

	// storm-anvil defaults to storm mood when mood is omitted.
	_, st, err := BuildCloud(CloudSpec{Type: CloudTypeStormAnvil, Seed: 5})
	if err != nil {
		t.Fatalf("storm-anvil default mood failed: %v", err)
	}
	if st.Mood != CloudMoodStorm {
		t.Fatalf("storm-anvil default mood = %q, want %q", st.Mood, CloudMoodStorm)
	}
}

func TestBuildCloudCumulusFlatBottom(t *testing.T) {
	for _, kind := range []string{CloudTypeCumulus, CloudTypeStylizedPuff} {
		sc, st, err := BuildCloud(CloudSpec{
			Type:   kind,
			Width:  10,
			Height: 5,
			Seed:   11,
		})
		if err != nil {
			t.Fatalf("BuildCloud(%s) failed: %v", kind, err)
		}
		if !st.FlatBottom {
			t.Fatalf("%s expected FlatBottom=true", kind)
		}
		if math.Abs(st.Bounds.Min[1]) > 1e-4 {
			t.Fatalf("%s minY = %.6f, want 0", kind, st.Bounds.Min[1])
		}
		part := sc.Built.Drawables[0].Parts[0]
		flatVerts := 0
		for _, p := range part.Mesh.Positions {
			if p.Y <= 1e-3 {
				flatVerts++
			}
		}
		if flatVerts < 20 {
			t.Fatalf("%s expected substantial flat bottom footprint at y=0, got only %d verts", kind, flatVerts)
		}
	}
}

func TestBuildCloudCirrusFeatheredAlpha(t *testing.T) {
	sc, st, err := BuildCloud(CloudSpec{
		Type: CloudTypeCirrus,
		Seed: 9,
	})
	if err != nil {
		t.Fatalf("BuildCloud(cirrus) failed: %v", err)
	}
	if st.FlatBottom {
		t.Fatalf("cirrus expected FlatBottom=false")
	}
	part := sc.Built.Drawables[0].Parts[0]
	if part.Material.AlphaMode != render3d.AlphaBlend || !part.Material.DoubleSided {
		t.Fatalf("cirrus expected AlphaBlend + DoubleSided, got mode=%v doubleSided=%v", part.Material.AlphaMode, part.Material.DoubleSided)
	}
	// The fade is the mask's A and, on this alpha-blended part, the alpha of an otherwise white COLOR_0.
	mask := cloudMask(t, part)
	if len(part.VertexColors) != len(mask) {
		t.Fatalf("cirrus has %d vertex colours for %d vertices", len(part.VertexColors), len(mask))
	}
	minA, maxA := 1.0, 0.0
	for i, c := range part.VertexColors {
		if c.X != 1 || c.Y != 1 || c.Z != 1 || c.W != mask[i].W {
			t.Fatalf("cirrus vertex %d COLOR_0 = %+v, want white with the mask's fade %v", i, c, mask[i].W)
		}
		a := float64(c.W)
		if a < minA {
			minA = a
		}
		if a > maxA {
			maxA = a
		}
	}
	if minA > 0.05 || maxA < 0.80 {
		t.Fatalf("cirrus expected tapered edge alpha [0..~1], got [%.3f..%.3f]", minA, maxA)
	}
}

func TestBuildCloudStormAnvilGlow(t *testing.T) {
	sc, st, err := BuildCloud(CloudSpec{
		Type:      CloudTypeStormAnvil,
		StormGlow: true,
		Seed:      13,
	})
	if err != nil {
		t.Fatalf("BuildCloud(storm-anvil + glow) failed: %v", err)
	}
	if !st.StormGlow {
		t.Fatalf("expected StormGlow=true")
	}
	parts := sc.Built.Drawables[0].Parts
	if len(parts) != 2 {
		t.Fatalf("expected 2 parts (cloud + storm_glow), got %d", len(parts))
	}
	if len(st.Materials) != 2 || st.Materials[1] != "storm_glow" {
		t.Fatalf("expected storm_glow material, got %v", st.Materials)
	}
	if len(parts[0].VertexColors) > 0 || len(parts[1].VertexColors) != len(parts[1].Mesh.Positions) || !st.HasVertexColors {
		t.Fatalf("expected COLOR_0 only on the alpha-blended storm glow")
	}
	cloudMask(t, parts[0])
	cloudMask(t, parts[1])
	em := parts[1].Material.Emissive
	if em.X <= 0.5 && em.Y <= 0.5 && em.Z <= 0.5 {
		t.Fatalf("expected bright emissive on storm_glow, got %v", em)
	}
}

func TestBuildCloudNormalBlendSphericalAlignment(t *testing.T) {
	zero := 0.0
	full := 1.0
	scGeo, stGeo, err := BuildCloud(CloudSpec{
		Type:        CloudTypeCumulus,
		NormalBlend: &zero,
		Seed:        21,
	})
	if err != nil {
		t.Fatalf("BuildCloud normalBlend=0 failed: %v", err)
	}
	scSph, stSph, err := BuildCloud(CloudSpec{
		Type:        CloudTypeCumulus,
		NormalBlend: &full,
		Seed:        21,
	})
	if err != nil {
		t.Fatalf("BuildCloud normalBlend=1 failed: %v", err)
	}

	// Measure average alignment with outward vector from cloud center.
	alignScore := func(sc *sceneclothedit1.Scene, b scenecore4.Box) float64 {
		cx := (b.Min[0] + b.Max[0]) * 0.5
		cy := b.Min[1] + (b.Max[1]-b.Min[1])*0.36
		cz := (b.Min[2] + b.Max[2]) * 0.5
		p := sc.Built.Drawables[0].Parts[0].Mesh
		sum := 0.0
		for i, pos := range p.Positions {
			r := scenecore2.UnitVec3([3]float64{float64(pos.X) - cx, float64(pos.Y) - cy, float64(pos.Z) - cz})
			n := [3]float64{float64(p.Normals[i].X), float64(p.Normals[i].Y), float64(p.Normals[i].Z)}
			sum += scenecore3.Dot3(r, n)
		}
		return sum / float64(len(p.Positions))
	}

	geoAlign := alignScore(scGeo, stGeo.Bounds)
	sphAlign := alignScore(scSph, stSph.Bounds)
	if sphAlign <= geoAlign+0.15 {
		t.Fatalf("expected normal-blend=1 (%.3f) to align much more radially than normal-blend=0 (%.3f)", sphAlign, geoAlign)
	}
}

func TestBuildCloudValidationErrors(t *testing.T) {
	badNB := 1.5
	negNB := -0.1
	cases := []CloudSpec{
		{Type: "tornado"},
		{Type: CloudTypeCumulus, Mood: "neon"},
		{Type: CloudTypeCumulus, Width: -2},
		{Type: CloudTypeCumulus, Height: -1},
		{Type: CloudTypeCumulus, PuffCount: -1},
		{Type: CloudTypeCumulus, PuffCount: MaxCloudPuffCount + 1},
		{Type: CloudTypeCumulus, Detail: MaxCloudDetail + 1},
		{Type: CloudTypeCumulus, NormalBlend: &badNB},
		{Type: CloudTypeCumulus, NormalBlend: &negNB},
	}
	for i, tc := range cases {
		if _, _, err := BuildCloud(tc); err == nil {
			t.Fatalf("case %d (%+v): expected error, got nil", i, tc)
		}
	}
}

// cloudMask returns part's CloudMaskAttribute values, failing when it has no four-float mask or its colours carry anything but white.
func cloudMask(t *testing.T, part scenemodel.Part) []math3d.Vec4 {
	t.Helper()
	a, ok := part.Mesh.Custom[CloudMaskAttribute]
	if !ok || a.Components != 4 || a.Validate(len(part.Mesh.Positions)) != nil {
		t.Fatalf("part has no valid four-float %s attribute", CloudMaskAttribute)
	}
	for i, c := range part.VertexColors {
		if c.X != 1 || c.Y != 1 || c.Z != 1 {
			t.Fatalf("vertex %d COLOR_0 = %+v tints the cloud", i, c)
		}
	}
	out := make([]math3d.Vec4, len(part.Mesh.Positions))
	for i := range out {
		out[i] = math3d.Vec4{X: a.Data[4*i], Y: a.Data[4*i+1], Z: a.Data[4*i+2], W: a.Data[4*i+3]}
	}
	return out
}

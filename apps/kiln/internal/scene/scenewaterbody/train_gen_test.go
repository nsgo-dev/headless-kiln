package scenewaterbody

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestTrainGenAllTypesAndGLBHierarchy(t *testing.T) {
	types := TrainTypes()
	if len(types) != 6 {
		t.Fatalf("expected 6 train types, got %d: %v", len(types), types)
	}

	for _, tType := range types {
		t.Run(tType, func(t *testing.T) {
			sc, stats, err := BuildTrain(TrainSpec{
				Type:  tType,
				Theme: TrainThemeIndustrial,
				Cargo: TrainCargoOre,
				Seed:  1,
			})
			if err != nil {
				t.Fatalf("BuildTrain(%s): %v", tType, err)
			}
			if stats.Type != tType || stats.Theme != TrainThemeIndustrial {
				t.Fatalf("unexpected type/theme: %+v", stats)
			}
			wantGauge := DefaultTrainGaugeForType(tType)
			if math.Abs(stats.Gauge-wantGauge) > 1e-4 {
				t.Errorf("%s gauge = %.4f, want %.4f", tType, stats.Gauge, wantGauge)
			}
			if stats.Vertices <= 0 || stats.Triangles <= 0 {
				t.Fatalf("expected non-empty geometry: %+v", stats)
			}
			if !stats.HasTangents {
				t.Fatalf("expected glTF tangents on %s", tType)
			}

			// Exact wheel rail contact at Y = 0.
			if math.Abs(stats.Bounds.Min[1]) > 1e-3 {
				t.Errorf("%s MinY = %.6f, want 0.0 (rail contact)", tType, stats.Bounds.Min[1])
			}
			if stats.Bounds.Max[1] <= 0.8 {
				t.Errorf("%s MaxY = %.6f, expected positive height", tType, stats.Bounds.Max[1])
			}

			// Symmetric across X = 0.
			cx := 0.5 * (stats.Bounds.Min[0] + stats.Bounds.Max[0])
			if math.Abs(cx) > 1e-2 {
				t.Errorf("%s X center = %.6f (min=%.4f max=%.4f), want symmetric across X=0", tType, cx, stats.Bounds.Min[0], stats.Bounds.Max[0])
			}

			// Verify unit normals, UVs, and tangents on all drawables and parts.
			for _, d := range sc.Built.Drawables {
				for pi, p := range d.Parts {
					if len(p.Mesh.Normals) != len(p.Mesh.Positions) {
						t.Fatalf("%s part %d normals count mismatch", d.Object, pi)
					}
					if len(p.Mesh.UVs) != len(p.Mesh.Positions) {
						t.Fatalf("%s part %d UVs count mismatch", d.Object, pi)
					}
					if len(p.Mesh.Tangents) != len(p.Mesh.Positions) {
						t.Fatalf("%s part %d tangents count mismatch", d.Object, pi)
					}
					for vi, n := range p.Mesh.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %d normal %d not unit length: %.6f", d.Object, pi, vi, nLen)
						}
					}
				}
			}

			// Verify expected axle count: 2 for minecart, 4 for dual-bogie rail cars.
			wantAxles := 4
			if tType == TrainTypeMinecart {
				wantAxles = 2
			}
			if stats.AxleCount != wantAxles {
				t.Fatalf("%s AxleCount = %d, want %d", tType, stats.AxleCount, wantAxles)
			}

			// Export to GLB and parse back to verify articulated hierarchy & coupler sockets.
			glb, report, err := ExportTrainGLB(sc, stats)
			if err != nil {
				t.Fatalf("ExportTrainGLB(%s): %v", tType, err)
			}
			wantNodes := 1 + 2 + wantAxles + 2 // train_body + 2 bogies + axles + 2 coupler sockets
			if len(glb) == 0 || report.Nodes != wantNodes {
				t.Fatalf("unexpected GLB export report for %s: bytes=%d report=%+v wantNodes=%d", tType, len(glb), report, wantNodes)
			}

			doc, err := gltf.Load(glb, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tType, err)
			}
			nodeByName := make(map[string]int, len(doc.Nodes))
			for i, n := range doc.Nodes {
				nodeByName[n.Name] = i
			}

			bodyIdx, okBody := nodeByName["train_body"]
			frontIdx, okFront := nodeByName["bogie_front"]
			rearIdx, okRear := nodeByName["bogie_rear"]
			if !okBody || !okFront || !okRear {
				t.Fatalf("missing core articulated nodes in %s GLB: body=%v front=%v rear=%v", tType, okBody, okFront, okRear)
			}
			if !slices.Contains(doc.Nodes[bodyIdx].Children, frontIdx) || !slices.Contains(doc.Nodes[bodyIdx].Children, rearIdx) {
				t.Fatalf("bogies must be children of train_body in %s GLB", tType)
			}
			if doc.Nodes[bodyIdx].Mesh < 0 || doc.Nodes[frontIdx].Mesh < 0 || doc.Nodes[rearIdx].Mesh < 0 {
				t.Fatalf("expected mesh on train_body, bogie_front, bogie_rear in %s GLB", tType)
			}

			// Verify wheel axle nodes are children of their respective bogies.
			if tType == TrainTypeMinecart {
				a0, ok0 := nodeByName["wheel_axle_0"]
				a1, ok1 := nodeByName["wheel_axle_1"]
				if !ok0 || !ok1 {
					t.Fatalf("minecart missing wheel_axle_0/1")
				}
				if !slices.Contains(doc.Nodes[frontIdx].Children, a0) || !slices.Contains(doc.Nodes[rearIdx].Children, a1) {
					t.Fatalf("minecart wheel axles not parented to bogie_front/bogie_rear")
				}
			} else {
				for ai, parentIdx := range []int{frontIdx, frontIdx, rearIdx, rearIdx} {
					name := "wheel_axle_" + string(rune('0'+ai))
					aIdx, ok := nodeByName[name]
					if !ok {
						t.Fatalf("%s missing %s", tType, name)
					}
					if !slices.Contains(doc.Nodes[parentIdx].Children, aIdx) {
						t.Fatalf("%s %s not child of expected bogie", tType, name)
					}
					if doc.Nodes[aIdx].Mesh < 0 {
						t.Fatalf("%s %s should carry wheelset mesh", tType, name)
					}
				}
			}

			// Verify empty coupler sockets attached under train_body on opposite Z ends.
			cFrontIdx, okCF := nodeByName["socket_coupler_front"]
			cRearIdx, okCR := nodeByName["socket_coupler_rear"]
			if !okCF || !okCR {
				t.Fatalf("%s missing coupler sockets: front=%v rear=%v", tType, okCF, okCR)
			}
			if !slices.Contains(doc.Nodes[bodyIdx].Children, cFrontIdx) || !slices.Contains(doc.Nodes[bodyIdx].Children, cRearIdx) {
				t.Fatalf("%s coupler sockets must be children of train_body", tType)
			}
			if doc.Nodes[cFrontIdx].Mesh >= 0 || doc.Nodes[cRearIdx].Mesh >= 0 {
				t.Fatalf("%s coupler sockets must be empty nodes (Mesh < 0)", tType)
			}
			if doc.Nodes[cFrontIdx].Translation.Z <= 0 || doc.Nodes[cRearIdx].Translation.Z >= 0 {
				t.Fatalf("%s coupler sockets must sit on +Z and -Z ends: front=%v rear=%v",
					tType, doc.Nodes[cFrontIdx].Translation, doc.Nodes[cRearIdx].Translation)
			}
		})
	}
}

func TestTrainGenAllThemes(t *testing.T) {
	themes := TrainThemes()
	if len(themes) != 4 {
		t.Fatalf("expected 4 train themes, got %d: %v", len(themes), themes)
	}

	bodyColors := make(map[math3d.Vec4]string)
	for _, theme := range themes {
		t.Run(theme, func(t *testing.T) {
			sc, stats, err := BuildTrain(TrainSpec{
				Type:  TrainTypeLocomotive,
				Theme: theme,
				Seed:  1,
			})
			if err != nil {
				t.Fatalf("BuildTrain theme %s: %v", theme, err)
			}
			if stats.Theme != theme {
				t.Fatalf("stats.Theme = %q, want %q", stats.Theme, theme)
			}
			var bodyCol math3d.Vec4
			found := false
			for _, p := range sc.Built.Drawables[0].Parts {
				if p.Material.Name == "body" {
					bodyCol = p.Material.BaseColor
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("theme %s missing body material", theme)
			}
			if prev, dup := bodyColors[bodyCol]; dup {
				t.Errorf("theme %s shares body color with %s", theme, prev)
			}
			bodyColors[bodyCol] = theme
		})
	}
}

func TestTrainGenMinecartCargoModes(t *testing.T) {
	modes := TrainCargoModes()
	if len(modes) != 4 {
		t.Fatalf("expected 4 cargo modes, got %d: %v", len(modes), modes)
	}

	emptySc, emptyStats, err := BuildTrain(TrainSpec{
		Type:  TrainTypeMinecart,
		Cargo: TrainCargoEmpty,
		Seed:  3,
	})
	if err != nil {
		t.Fatalf("BuildTrain minecart empty: %v", err)
	}
	if slices.Contains(emptyStats.Materials, "cargo") {
		t.Errorf("empty minecart should not include cargo material: %v", emptyStats.Materials)
	}
	if _, _, err := ExportTrainGLB(emptySc, emptyStats); err != nil {
		t.Fatalf("ExportTrainGLB empty minecart: %v", err)
	}

	for _, mode := range []string{TrainCargoOre, TrainCargoCoal, TrainCargoGems} {
		t.Run(mode, func(t *testing.T) {
			sc, stats, err := BuildTrain(TrainSpec{
				Type:  TrainTypeMinecart,
				Cargo: mode,
				Seed:  3,
			})
			if err != nil {
				t.Fatalf("BuildTrain minecart %s: %v", mode, err)
			}
			if stats.Cargo != mode {
				t.Fatalf("stats.Cargo = %q, want %q", stats.Cargo, mode)
			}
			if !slices.Contains(stats.Materials, "cargo") {
				t.Errorf("minecart %s missing cargo material in %v", mode, stats.Materials)
			}
			if stats.Triangles <= emptyStats.Triangles {
				t.Errorf("minecart %s tris (%d) should exceed empty minecart tris (%d)", mode, stats.Triangles, emptyStats.Triangles)
			}
			if stats.Bounds.Max[1] <= emptyStats.Bounds.Max[1] {
				t.Errorf("minecart %s mound should rise above empty rim: maxY=%.4f vs empty=%.4f", mode, stats.Bounds.Max[1], emptyStats.Bounds.Max[1])
			}
			if _, _, err := ExportTrainGLB(sc, stats); err != nil {
				t.Fatalf("ExportTrainGLB minecart %s: %v", mode, err)
			}
		})
	}

	// Verify flatcar empty vs loaded cargo mode.
	_, flatEmpty, err := BuildTrain(TrainSpec{Type: TrainTypeFlatcar, Cargo: TrainCargoEmpty, Seed: 1})
	if err != nil {
		t.Fatalf("BuildTrain flatcar empty: %v", err)
	}
	_, flatLoaded, err := BuildTrain(TrainSpec{Type: TrainTypeFlatcar, Cargo: TrainCargoOre, Seed: 1})
	if err != nil {
		t.Fatalf("BuildTrain flatcar loaded: %v", err)
	}
	if flatLoaded.Triangles <= flatEmpty.Triangles {
		t.Errorf("loaded flatcar tris (%d) should exceed empty flatcar tris (%d)", flatLoaded.Triangles, flatEmpty.Triangles)
	}
}

func TestTrainGenCustomGaugeAlignment(t *testing.T) {
	scNarrow, statsNarrow, err := BuildTrain(TrainSpec{
		Type:  TrainTypeBoxcar,
		Gauge: 1.000, // meter gauge
		Seed:  2,
	})
	if err != nil {
		t.Fatalf("BuildTrain narrow boxcar: %v", err)
	}
	scBroad, statsBroad, err := BuildTrain(TrainSpec{
		Type:  TrainTypeBoxcar,
		Gauge: 1.676, // broad gauge
		Seed:  2,
	})
	if err != nil {
		t.Fatalf("BuildTrain broad boxcar: %v", err)
	}
	if math.Abs(statsNarrow.Gauge-1.000) > 1e-4 || math.Abs(statsBroad.Gauge-1.676) > 1e-4 {
		t.Fatalf("unexpected gauges: narrow=%.4f broad=%.4f", statsNarrow.Gauge, statsBroad.Gauge)
	}

	axleHalfWidth := func(sc *sceneclothedit1.Scene) float64 {
		for _, d := range sc.Built.Drawables {
			if d.Object == "wheel_axle_0" {
				maxX := 0.0
				for _, p := range d.Parts {
					for _, pos := range p.Mesh.Positions {
						maxX = max(maxX, math.Abs(float64(pos.X)))
					}
				}
				return maxX
			}
		}
		return 0
	}
	wNarrow := axleHalfWidth(scNarrow)
	wBroad := axleHalfWidth(scBroad)
	if wBroad <= wNarrow+0.25 {
		t.Errorf("broad gauge axle half-width (%.4f) should exceed narrow gauge (%.4f)", wBroad, wNarrow)
	}
}

func TestTrainGenDeterminismAndValidation(t *testing.T) {
	spec := TrainSpec{
		Type:  TrainTypeMinecart,
		Theme: TrainThemeRusty,
		Cargo: TrainCargoGems,
		Gauge: 0.6,
		Scale: 1.15,
		Seed:  42,
	}
	scA, statsA, err := BuildTrain(spec)
	if err != nil {
		t.Fatalf("BuildTrain A: %v", err)
	}
	scB, statsB, err := BuildTrain(spec)
	if err != nil {
		t.Fatalf("BuildTrain B: %v", err)
	}
	glbA, _, err := ExportTrainGLB(scA, statsA)
	if err != nil {
		t.Fatalf("ExportTrainGLB A: %v", err)
	}
	glbB, _, err := ExportTrainGLB(scB, statsB)
	if err != nil {
		t.Fatalf("ExportTrainGLB B: %v", err)
	}
	if !bytes.Equal(glbA, glbB) {
		t.Fatalf("BuildTrain/ExportTrainGLB is not byte-deterministic")
	}

	badSpecs := []TrainSpec{
		{Type: "hovercraft"},
		{Type: TrainTypeLocomotive, Theme: "neon-invalid"},
		{Type: TrainTypeMinecart, Cargo: "bananas"},
		{Type: TrainTypeBoxcar, Gauge: -1.0},
		{Type: TrainTypeTram, Scale: -0.5},
	}
	for _, bs := range badSpecs {
		if _, _, err := BuildTrain(bs); err == nil {
			t.Errorf("expected error for invalid spec %+v", bs)
		}
	}
}

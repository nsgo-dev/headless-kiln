package meshdu

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestMeshDunkTankStylesAndValidity(t *testing.T) {
	styles := []struct {
		name     string
		minMats  int
		wantMats []string
	}{
		{
			name:     mdktStyleCarnival,
			minMats:  9,
			wantMats: []string{"carnival_blue_steel", "carnival_red_steel", "carnival_yellow_trim", "tank_water", "acrylic_window", "dark_iron"},
		},
		{
			name:     mdktStyleMedieval,
			minMats:  7,
			wantMats: []string{"aged_oak_wood", "dark_iron", "hemp_rope", "tank_water"},
		},
		{
			name:     mdktStyleBoardwalk,
			minMats:  10,
			wantMats: []string{"boardwalk_teal", "tank_water", "acrylic_window", "marquee_bulb", "clown_coral_accent"},
		},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "dunktank",
				"-style", tc.name,
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("gen mesh dunktank %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mdktResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Vertices <= 0 || doc.Triangles <= 0 ||
				doc.Submeshes < tc.minMats || doc.Dropped {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			for _, want := range tc.wantMats {
				if !slices.Contains(doc.Materials, want) {
					t.Fatalf("style %s missing expected material %q (got %v)", tc.name, want, doc.Materials)
				}
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: bounds_min=%v bounds_max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) < tc.minMats {
				t.Fatalf("style %s: got %d materials, want >= %d", tc.name, len(g.Materials), tc.minMats)
			}

			// Verify mesh geometry integrity directly via mdktBuildScene.
			built, _, err := mdktBuildScene(mdktOptions{
				Style:   tc.name,
				Width:   mdktDefaultWidth,
				Depth:   mdktDefaultDepth,
				Height:  mdktDefaultHeight,
				Dropped: false,
				Seed:    mdktDefaultSeed,
			})
			if err != nil {
				t.Fatalf("mdktBuildScene(%s): %v", tc.name, err)
			}
			mdktAssertValidBuilt(t, tc.name, built)
		})
	}
}

func TestMeshDunkTankDroppedPoseAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	for _, style := range []string{mdktStyleCarnival, mdktStyleMedieval, mdktStyleBoardwalk} {
		t.Run(style, func(t *testing.T) {
			armedPath := filepath.Join(dir, style+"_armed.glb")
			droppedA := filepath.Join(dir, style+"_dropped_a.glb")
			droppedB := filepath.Join(dir, style+"_dropped_b.glb")

			var outArmed, errArmed bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "dunktank",
				"-style", style,
				"-width", "3.6",
				"-depth", "2.2",
				"-height", "3.0",
				"-dropped=false",
				"-seed", "42",
				"-json",
				"-o", armedPath,
			}, nil, &outArmed, &errArmed); code != ExitOK {
				t.Fatalf("armed run exit %d: %s", code, errArmed.String())
			}

			var outDropA, errDropA, outDropB, errDropB bytes.Buffer
			argsDropA := []string{
				"gen", "mesh", "dunktank",
				"-style", style,
				"-width", "3.6",
				"-depth", "2.2",
				"-height", "3.0",
				"-dropped=true",
				"-seed", "42",
				"-json",
				"-o", droppedA,
			}
			argsDropB := []string{
				"gen", "mesh", "dunktank",
				"-style", style,
				"-width", "3.6",
				"-depth", "2.2",
				"-height", "3.0",
				"-dropped=true",
				"-seed", "42",
				"-json",
				"-o", droppedB,
			}
			if code := Run(argsDropA, nil, &outDropA, &errDropA); code != ExitOK {
				t.Fatalf("dropped A exit %d: %s", code, errDropA.String())
			}
			if code := Run(argsDropB, nil, &outDropB, &errDropB); code != ExitOK {
				t.Fatalf("dropped B exit %d: %s", code, errDropB.String())
			}

			bArmed, err := os.ReadFile(armedPath)
			if err != nil {
				t.Fatalf("read armed: %v", err)
			}
			bDropA, err := os.ReadFile(droppedA)
			if err != nil {
				t.Fatalf("read dropped A: %v", err)
			}
			bDropB, err := os.ReadFile(droppedB)
			if err != nil {
				t.Fatalf("read dropped B: %v", err)
			}

			if !bytes.Equal(bDropA, bDropB) {
				t.Fatalf("style %s: expected deterministic GLB output for identical flags and seed", style)
			}
			if bytes.Equal(bArmed, bDropA) {
				t.Fatalf("style %s: expected -dropped=true to produce different geometry from armed pose", style)
			}

			var docArmed, docDrop mdktResult
			if err := json.Unmarshal(outArmed.Bytes(), &docArmed); err != nil {
				t.Fatalf("unmarshal armed: %v", err)
			}
			if err := json.Unmarshal(outDropA.Bytes(), &docDrop); err != nil {
				t.Fatalf("unmarshal dropped: %v", err)
			}
			if docArmed.Dropped || !docDrop.Dropped {
				t.Fatalf("unexpected dropped flags: armed=%t drop=%t", docArmed.Dropped, docDrop.Dropped)
			}
			if docDrop.Triangles <= docArmed.Triangles {
				t.Fatalf("style %s: expected dropped splash geometry to add triangles (armed=%d, dropped=%d)", style, docArmed.Triangles, docDrop.Triangles)
			}

			builtDrop, _, err := mdktBuildScene(mdktOptions{
				Style:   style,
				Width:   3.6,
				Depth:   2.2,
				Height:  3.0,
				Dropped: true,
				Seed:    42,
			})
			if err != nil {
				t.Fatalf("mdktBuildScene dropped %s: %v", style, err)
			}
			mdktAssertValidBuilt(t, style+"-dropped", builtDrop)
		})
	}

	// Plain text output check.
	outPlain := filepath.Join(dir, "plain.glb")
	var stdoutP, stderrP bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "dunktank",
		"-style", "boardwalk",
		"-dropped",
		"-o", outPlain,
	}, nil, &stdoutP, &stderrP); code != ExitOK {
		t.Fatalf("plain run exit %d: %s", code, stderrP.String())
	}
	if !strings.Contains(stdoutP.String(), outPlain) || !strings.Contains(stdoutP.String(), "style=boardwalk") || !strings.Contains(stdoutP.String(), "dropped=true") {
		t.Fatalf("unexpected plain output: %q", stdoutP.String())
	}
}

func TestMeshDunkTankUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "dunktank"},
		{"gen", "mesh", "dunktank", "extra.glb", "-o", outPath},
		{"gen", "mesh", "dunktank", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "dunktank", "-width", "0.5", "-o", outPath},
		{"gen", "mesh", "dunktank", "-width", "12.0", "-o", outPath},
		{"gen", "mesh", "dunktank", "-depth", "0.5", "-o", outPath},
		{"gen", "mesh", "dunktank", "-depth", "10.0", "-o", outPath},
		{"gen", "mesh", "dunktank", "-height", "1.0", "-o", outPath},
		{"gen", "mesh", "dunktank", "-height", "9.0", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func mdktAssertValidBuilt(t *testing.T, label string, b *scenemodel.Built) {
	t.Helper()
	for _, d := range b.Drawables {
		for _, p := range d.Parts {
			nVerts := uint32(len(p.Mesh.Positions))
			if nVerts == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
				t.Fatalf("%s part %s has invalid counts verts=%d indices=%d", label, p.Material.Name, nVerts, len(p.Mesh.Indices))
			}
			if len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
				t.Fatalf("%s part %s attribute length mismatch", label, p.Material.Name)
			}
			for i, v := range p.Mesh.Positions {
				if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
					math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
					math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
					t.Fatalf("%s part %s vertex %d non-finite: %v", label, p.Material.Name, i, v)
				}
			}
			for i, n := range p.Mesh.Normals {
				mag := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(mag) || math.Abs(mag-1.0) > 1e-2 {
					t.Fatalf("%s part %s normal %d not unit-length (mag=%v): %v", label, p.Material.Name, i, mag, n)
				}
			}
			for i, uv := range p.Mesh.UVs {
				if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
					math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
					t.Fatalf("%s part %s uv %d non-finite: %v", label, p.Material.Name, i, uv)
				}
			}
			for i, idx := range p.Mesh.Indices {
				if idx >= nVerts {
					t.Fatalf("%s part %s index %d out of bounds (%d >= %d)", label, p.Material.Name, i, idx, nVerts)
				}
			}
		}
	}
}

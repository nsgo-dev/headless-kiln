package meshbu

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestMeshButterChurnAllStylesAndValidity(t *testing.T) {
	styles := []struct {
		name       string
		wantFinish string
		minSubmesh int
		wantMats   []string
	}{
		{
			name:       "dasher",
			wantFinish: "oak",
			minSubmesh: 6,
			wantMats:   []string{"churn_oak_staves", "churn_wood_turned", "churn_brass_hoops", "churn_galvanized_metal", "churn_butter_cream", "churn_ceramic_dish"},
		},
		{
			name:       "barrel",
			wantFinish: "aged",
			minSubmesh: 6,
			wantMats:   []string{"churn_oak_staves", "churn_timber_frame", "churn_forged_iron", "churn_wood_turned", "churn_galvanized_metal", "churn_butter_cream"},
		},
		{
			name:       "tabletop",
			wantFinish: "painted",
			minSubmesh: 6,
			wantMats:   []string{"churn_glass_jar", "churn_forged_iron", "churn_galvanized_metal", "churn_wood_turned", "churn_butter_cream", "churn_timber_frame"},
		},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "butterchurn",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh butterchurn %s exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mbtcResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Finish != tc.wantFinish ||
				doc.Hoops != mbtcDefaultHoops || !doc.Props || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmesh || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: min=%v max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}
			if doc.BoundsMax[1] <= 0.3 {
				t.Fatalf("%s height too small: max=%v", tc.name, doc.BoundsMax)
			}

			matSet := make(map[string]bool, len(doc.Materials))
			for _, m := range doc.Materials {
				matSet[m] = true
			}
			for _, want := range tc.wantMats {
				if !matSet[want] {
					t.Fatalf("%s missing expected material %q in %v", tc.name, want, doc.Materials)
				}
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s glb: %v", tc.name, err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s failed: %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s glTF material count %d != report submeshes %d", tc.name, len(g.Materials), doc.Submeshes)
			}

			built, _, err := mbtcBuild(mbtcOptions{
				Style: tc.name,
				Hoops: mbtcDefaultHoops,
				Props: true,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mbtcBuild %s: %v", tc.name, err)
			}
			mbtcAssertBuiltValid(t, tc.name, built)
		})
	}
}

func mbtcAssertBuiltValid(t *testing.T, label string, built *scenemodel.Built) {
	t.Helper()
	for _, dr := range built.Drawables {
		for _, part := range dr.Parts {
			nVerts := len(part.Mesh.Positions)
			if nVerts == 0 || len(part.Mesh.Normals) != nVerts || len(part.Mesh.UVs) != nVerts {
				t.Fatalf("%s part %s attribute mismatch: pos=%d norm=%d uv=%d",
					label, part.Material.Name, nVerts, len(part.Mesh.Normals), len(part.Mesh.UVs))
			}
			if len(part.Mesh.Indices) == 0 || len(part.Mesh.Indices)%3 != 0 {
				t.Fatalf("%s part %s invalid index count %d", label, part.Material.Name, len(part.Mesh.Indices))
			}
			for _, idx := range part.Mesh.Indices {
				if int(idx) >= nVerts {
					t.Fatalf("%s part %s index %d out of range (%d)", label, part.Material.Name, idx, nVerts)
				}
			}
			for i, p := range part.Mesh.Positions {
				if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
					math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
					t.Fatalf("%s part %s non-finite position at %d: %+v", label, part.Material.Name, i, p)
				}
			}
			for i, n := range part.Mesh.Normals {
				nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-3 {
					t.Fatalf("%s part %s non-unit normal at %d: %+v (len=%v)", label, part.Material.Name, i, n, nLen)
				}
			}
			for i, uv := range part.Mesh.UVs {
				if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
					math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
					t.Fatalf("%s part %s non-finite UV at %d: %+v", label, part.Material.Name, i, uv)
				}
			}
		}
	}
}

func TestMeshButterChurnGeometryIntegrity(t *testing.T) {
	for _, style := range []string{"dasher", "barrel", "tabletop"} {
		built, _, err := mbtcBuild(mbtcOptions{
			Style:  style,
			Width:  0.65,
			Depth:  0.50,
			Height: 1.10,
			Hoops:  4,
			Props:  true,
			Seed:   13,
		})
		if err != nil {
			t.Fatalf("mbtcBuild %s: %v", style, err)
		}
		mbtcAssertBuiltValid(t, style, built)
	}
}

func TestMeshButterChurnFlagsAndDimensions(t *testing.T) {
	dir := t.TempDir()

	// Props toggle reduces triangles and submeshes.
	_, repWithProps, err := mbtcBuild(mbtcOptions{Style: "dasher", Hoops: 4, Props: true, Seed: 7})
	if err != nil {
		t.Fatalf("dasher with props: %v", err)
	}
	_, repNoProps, err := mbtcBuild(mbtcOptions{Style: "dasher", Hoops: 4, Props: false, Seed: 7})
	if err != nil {
		t.Fatalf("dasher without props: %v", err)
	}
	if repNoProps.Triangles >= repWithProps.Triangles {
		t.Fatalf("expected props=false tris (%d) < props=true tris (%d)", repNoProps.Triangles, repWithProps.Triangles)
	}
	if repNoProps.Submeshes >= repWithProps.Submeshes {
		t.Fatalf("expected props=false submeshes (%d) < props=true submeshes (%d)", repNoProps.Submeshes, repWithProps.Submeshes)
	}

	// Hoops count increases triangle count.
	_, rep2Hoops, err := mbtcBuild(mbtcOptions{Style: "barrel", Hoops: 2, Props: false, Seed: 7})
	if err != nil {
		t.Fatalf("barrel 2 hoops: %v", err)
	}
	_, rep6Hoops, err := mbtcBuild(mbtcOptions{Style: "barrel", Hoops: 6, Props: false, Seed: 7})
	if err != nil {
		t.Fatalf("barrel 6 hoops: %v", err)
	}
	if rep6Hoops.Triangles <= rep2Hoops.Triangles {
		t.Fatalf("expected 6 hoops tris (%d) > 2 hoops tris (%d)", rep6Hoops.Triangles, rep2Hoops.Triangles)
	}

	// Explicit width, depth, height override bounds cleanly while staying grounded.
	_, repDim, err := mbtcBuild(mbtcOptions{
		Style:  "tabletop",
		Width:  0.42,
		Depth:  0.30,
		Height: 0.55,
		Hoops:  4,
		Props:  true,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("tabletop custom dims: %v", err)
	}
	gotW := repDim.BoundsMax[0] - repDim.BoundsMin[0]
	gotH := repDim.BoundsMax[1] - repDim.BoundsMin[1]
	gotD := repDim.BoundsMax[2] - repDim.BoundsMin[2]
	if math.Abs(repDim.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled tabletop not grounded: minY=%v", repDim.BoundsMin[1])
	}
	if math.Abs(gotW-0.42) > 1e-3 || math.Abs(gotD-0.30) > 1e-3 || math.Abs(gotH-0.55) > 1e-3 {
		t.Fatalf("custom dims mismatch: got (%.4f, %.4f, %.4f) want (0.42, 0.30, 0.55)", gotW, gotD, gotH)
	}

	// Verify all explicit finishes via CLI plain output.
	for _, fin := range []string{"oak", "aged", "cedar", "painted"} {
		outPath := filepath.Join(dir, "finish-"+fin+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "butterchurn",
			"-style", "dasher",
			"-finish", fin,
			"-props=false",
			"-o", outPath,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("finish %s exit %d: stderr=%s", fin, code, stderr.String())
		}
		outStr := stdout.String()
		if !strings.Contains(outStr, outPath) || !strings.Contains(outStr, "finish="+fin) {
			t.Fatalf("plain output missing expected fields for %s: %q", fin, outStr)
		}
	}
}

func TestMeshButterChurnDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "butterchurn",
			"-style", "barrel",
			"-hoops", "5",
			"-seed", "99",
			"-o", out,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("determinism run failed (%d): %s", code, stderr.String())
		}
	}
	rawA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a.glb: %v", err)
	}
	rawB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b.glb: %v", err)
	}
	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("gen mesh butterchurn output not deterministic: lenA=%d lenB=%d", len(rawA), len(rawB))
	}
}

func TestMeshButterChurnUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "butterchurn"}},
		{"positional_arg", []string{"gen", "mesh", "butterchurn", "-o", outPath, "extra"}},
		{"bad_style", []string{"gen", "mesh", "butterchurn", "-o", outPath, "-style", "electric"}},
		{"bad_finish", []string{"gen", "mesh", "butterchurn", "-o", outPath, "-finish", "plastic"}},
		{"hoops_low", []string{"gen", "mesh", "butterchurn", "-o", outPath, "-hoops", "1"}},
		{"hoops_high", []string{"gen", "mesh", "butterchurn", "-o", outPath, "-hoops", "9"}},
		{"neg_width", []string{"gen", "mesh", "butterchurn", "-o", outPath, "-width", "-0.5"}},
		{"neg_depth", []string{"gen", "mesh", "butterchurn", "-o", outPath, "-depth", "-0.5"}},
		{"neg_height", []string{"gen", "mesh", "butterchurn", "-o", outPath, "-height", "-1.0"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("%s expected ExitUsage (%d), got %d (stderr=%s)", tc.name, ExitUsage, code, stderr.String())
			}
		})
	}
}

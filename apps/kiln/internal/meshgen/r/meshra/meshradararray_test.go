package meshra

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshRadarArrayStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
		minHeight    float64
	}{
		{"phased", 7, 12.0},
		{"telemetry", 7, 13.0},
		{"airsearch", 7, 16.0},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "radararray",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh radararray %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mrdraResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Lit || !doc.HasEmissive || doc.Seed != 42 ||
				math.Abs(doc.Yaw-mrdraDefaultYaw) > 1e-6 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.minSubmeshes || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.Height < tc.minHeight {
				t.Fatalf("%s height too small: %.3f < %.3f", tc.name, doc.Height, tc.minHeight)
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

			// Verify mesh invariants directly via builder.
			built, _, err := mrdraBuildModel(mrdraOptions{
				Style: tc.name,
				Yaw:   mrdraDefaultYaw,
				Lit:   true,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mrdraBuildModel %s: %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for pi, p := range d.Parts {
					m := p.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("%s part %d invalid counts: pos=%d idx=%d", tc.name, pi, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("%s part %d attribute length mismatch", tc.name, pi)
					}
					for vi, v := range m.Positions {
						if !mrdraIsFinite(float64(v.X)) || !mrdraIsFinite(float64(v.Y)) || !mrdraIsFinite(float64(v.Z)) {
							t.Fatalf("%s part %d vert %d non-finite position: %v", tc.name, pi, vi, v)
						}
						n := m.Normals[vi]
						nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nl-1.0) > 1e-2 {
							t.Fatalf("%s part %d vert %d non-unit normal %v (len=%v)", tc.name, pi, vi, n, nl)
						}
						uv := m.UVs[vi]
						if !mrdraIsFinite(float64(uv.X)) || !mrdraIsFinite(float64(uv.Y)) {
							t.Fatalf("%s part %d vert %d non-finite uv: %v", tc.name, pi, vi, uv)
						}
					}
					for _, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("%s part %d index %d out of range (%d)", tc.name, pi, idx, len(m.Positions))
						}
					}
				}
			}
		})
	}
}

func TestMeshRadarArrayFlagsDeterminismAndValidation(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two identical writes produce byte-identical GLBs.
	p1 := filepath.Join(dir, "det1.glb")
	p2 := filepath.Join(dir, "det2.glb")
	opts := mrdraOptions{
		Style:  "telemetry",
		Width:  11.0,
		Depth:  10.5,
		Height: 16.5,
		Yaw:    -65.0,
		Lit:    true,
		Seed:   99,
	}
	rep1, err := mrdraWriteGLB(p1, opts)
	if err != nil {
		t.Fatalf("write p1: %v", err)
	}
	if _, err := mrdraWriteGLB(p2, opts); err != nil {
		t.Fatalf("write p2: %v", err)
	}
	b1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read p1: %v", err)
	}
	b2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatalf("read p2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("non-deterministic GLB output for identical options")
	}

	// Custom dimensions fit accurately and remain grounded.
	if math.Abs(rep1.Width-11.0) > 1e-3 || math.Abs(rep1.Depth-10.5) > 1e-3 || math.Abs(rep1.Height-16.5) > 1e-3 {
		t.Fatalf("custom dimensions mismatch: got %.4fx%.4fx%.4f", rep1.Width, rep1.Depth, rep1.Height)
	}
	if math.Abs(rep1.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled radar array not grounded: boundsMin=%v", rep1.BoundsMin)
	}

	// -yaw rotates the turret and changes the GLB output.
	pYaw0 := filepath.Join(dir, "yaw0.glb")
	pYaw90 := filepath.Join(dir, "yaw90.glb")
	if _, err := mrdraWriteGLB(pYaw0, mrdraOptions{Style: "airsearch", Yaw: 0, Lit: true, Seed: 7}); err != nil {
		t.Fatalf("write yaw0: %v", err)
	}
	if _, err := mrdraWriteGLB(pYaw90, mrdraOptions{Style: "airsearch", Yaw: 90, Lit: true, Seed: 7}); err != nil {
		t.Fatalf("write yaw90: %v", err)
	}
	by0, err := os.ReadFile(pYaw0)
	if err != nil {
		t.Fatalf("read yaw0: %v", err)
	}
	by90, err := os.ReadFile(pYaw90)
	if err != nil {
		t.Fatalf("read yaw90: %v", err)
	}
	if bytes.Equal(by0, by90) {
		t.Fatalf("expected different -yaw values to produce distinct GLB output")
	}

	// -lit=false disables emissive materials while keeping geometry grounded.
	_, litRep, err := mrdraBuildModel(mrdraOptions{Style: "phased", Yaw: 25, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("lit phased: %v", err)
	}
	_, unlitRep, err := mrdraBuildModel(mrdraOptions{Style: "phased", Yaw: 25, Lit: false, Seed: 1})
	if err != nil {
		t.Fatalf("unlit phased: %v", err)
	}
	if !litRep.HasEmissive || unlitRep.HasEmissive || unlitRep.Lit {
		t.Fatalf("expected lit=%v/emissive=%v vs unlit=%v/emissive=%v", litRep.Lit, litRep.HasEmissive, unlitRep.Lit, unlitRep.HasEmissive)
	}

	// Non-JSON text output works.
	outTxt := filepath.Join(dir, "text.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "radararray", "-style", "airsearch", "-yaw", "-45", "-lit=false", "-o", outTxt}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("text output exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=airsearch") ||
		!strings.Contains(stdout.String(), "yaw=-45.0") ||
		!strings.Contains(stdout.String(), "lit=false") ||
		!strings.Contains(stdout.String(), outTxt) {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}

	// Validation error cases.
	badCases := [][]string{
		{"gen", "mesh", "radararray"},
		{"gen", "mesh", "radararray", "-o", filepath.Join(dir, "x.glb"), "extra"},
		{"gen", "mesh", "radararray", "-o", filepath.Join(dir, "x.glb"), "-style", "unknown"},
		{"gen", "mesh", "radararray", "-o", filepath.Join(dir, "x.glb"), "-width", "-1"},
		{"gen", "mesh", "radararray", "-o", filepath.Join(dir, "x.glb"), "-depth", "200"},
		{"gen", "mesh", "radararray", "-o", filepath.Join(dir, "x.glb"), "-height", "0.1"},
		{"gen", "mesh", "radararray", "-o", filepath.Join(dir, "x.glb"), "-yaw", "181"},
		{"gen", "mesh", "radararray", "-o", filepath.Join(dir, "x.glb"), "-yaw", "-181"},
	}
	for _, args := range badCases {
		var outBuf, errBuf bytes.Buffer
		if code := Run(args, nil, &outBuf, &errBuf); code != ExitUsage {
			t.Fatalf("expected ExitUsage for args %v, got %d (stderr=%s)", args, code, errBuf.String())
		}
	}
}

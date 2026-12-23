package meshcat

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

func TestMeshCatamaranStylesAndValidity(t *testing.T) {
	cases := []struct {
		style          string
		width          float64
		depth          float64
		height         float64
		wantW          float64
		wantD          float64
		wantH          float64
		wantMinSubmesh int
	}{
		{"beach", 0, 0, 0, 2.5, 5.2, 7.8, 7},
		{"cruiser", 0, 0, 0, 6.8, 13.5, 17.5, 8},
		{"polynesian", 0, 0, 0, 4.2, 11.0, 9.6, 7},
		{"beach", 3.0, 6.0, 8.5, 3.0, 6.0, 8.5, 7},
	}

	for _, tc := range cases {
		name := tc.style
		if tc.width > 0 {
			name += "_custom"
		}
		t.Run(name, func(t *testing.T) {
			opts := mctmrOptions{
				Style:   tc.style,
				Width:   tc.width,
				Depth:   tc.depth,
				Height:  tc.height,
				Sails:   true,
				Rudders: 10.0,
				Seed:    42,
			}
			built, rep, err := mctmrBuild(opts)
			if err != nil {
				t.Fatalf("mctmrBuild(%s) failed: %v", tc.style, err)
			}
			if rep.Style != tc.style {
				t.Fatalf("style = %q, want %q", rep.Style, tc.style)
			}
			if rep.Submeshes < tc.wantMinSubmesh {
				t.Fatalf("submeshes = %d, want >= %d (materials=%v)", rep.Submeshes, tc.wantMinSubmesh, rep.Materials)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("catamaran not grounded on y=0: BoundsMin=%v", rep.BoundsMin)
			}

			gotW := rep.BoundsMax[0] - rep.BoundsMin[0]
			gotH := rep.BoundsMax[1] - rep.BoundsMin[1]
			gotD := rep.BoundsMax[2] - rep.BoundsMin[2]
			if math.Abs(gotW-tc.wantW) > 1e-2 || math.Abs(gotH-tc.wantH) > 1e-2 || math.Abs(gotD-tc.wantD) > 1e-2 {
				t.Fatalf("bounds size = (%.3f, %.3f, %.3f), want (%.3f, %.3f, %.3f)",
					gotW, gotH, gotD, tc.wantW, tc.wantH, tc.wantD)
			}

			if len(built.Drawables) != 1 {
				t.Fatalf("expected 1 drawable, got %d", len(built.Drawables))
			}
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("invalid part %s: pos=%d idx=%d", part.Material.Name, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("mismatched attributes on %s: pos=%d norm=%d uv=%d",
						part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				for i, p := range m.Positions {
					if !mctmrIsFinite(float64(p.X)) || !mctmrIsFinite(float64(p.Y)) || !mctmrIsFinite(float64(p.Z)) {
						t.Fatalf("non-finite position %d in %s: %+v", i, part.Material.Name, p)
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("non-unit normal %d in %s: len=%v", i, part.Material.Name, l)
					}
				}
				for i, uv := range m.UVs {
					if !mctmrIsFinite(float64(uv.X)) || !mctmrIsFinite(float64(uv.Y)) {
						t.Fatalf("non-finite uv %d in %s: %+v", i, part.Material.Name, uv)
					}
				}
				vCount := uint32(len(m.Positions))
				for i, idx := range m.Indices {
					if idx >= vCount {
						t.Fatalf("index %d out of range (%d >= %d) in %s", i, idx, vCount, part.Material.Name)
					}
				}
			}

			// Verify GLB round-trip with gltf.Load.
			outPath := filepath.Join(t.TempDir(), tc.style+".glb")
			if _, err := mctmrWriteGLB(outPath, opts); err != nil {
				t.Fatalf("mctmrWriteGLB failed: %v", err)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) < tc.wantMinSubmesh {
				t.Fatalf("expected >= %d materials in GLB, got %d", tc.wantMinSubmesh, len(g.Materials))
			}
		})
	}
}

func TestMeshCatamaranSailsAndRuddersVariations(t *testing.T) {
	for _, style := range []string{"beach", "cruiser", "polynesian"} {
		t.Run(style, func(t *testing.T) {
			dir := t.TempDir()
			outSails := filepath.Join(dir, "sails.glb")
			outBare := filepath.Join(dir, "bare.glb")

			repSails, err := mctmrWriteGLB(outSails, mctmrOptions{
				Style: style, Sails: true, Rudders: 0, Seed: 7,
			})
			if err != nil {
				t.Fatalf("sails build failed: %v", err)
			}
			repBare, err := mctmrWriteGLB(outBare, mctmrOptions{
				Style: style, Sails: false, Rudders: 0, Seed: 7,
			})
			if err != nil {
				t.Fatalf("bare build failed: %v", err)
			}
			if repBare.Triangles >= repSails.Triangles || repBare.Vertices >= repSails.Vertices {
				t.Fatalf("expected bare mast to have fewer verts/tris than hoisted sails: bare=(%d,%d) sails=(%d,%d)",
					repBare.Vertices, repBare.Triangles, repSails.Vertices, repSails.Triangles)
			}
			if math.Abs(repBare.BoundsMin[1]) > 1e-4 {
				t.Fatalf("bare mast catamaran not grounded: BoundsMin=%v", repBare.BoundsMin)
			}

			// Rudder steering variations (-25 deg vs +25 deg).
			outPort := filepath.Join(dir, "port.glb")
			outStbd := filepath.Join(dir, "stbd.glb")
			if _, err := mctmrWriteGLB(outPort, mctmrOptions{
				Style: style, Sails: true, Rudders: -25, Seed: 7,
			}); err != nil {
				t.Fatalf("port rudder build failed: %v", err)
			}
			if _, err := mctmrWriteGLB(outStbd, mctmrOptions{
				Style: style, Sails: true, Rudders: 25, Seed: 7,
			}); err != nil {
				t.Fatalf("starboard rudder build failed: %v", err)
			}
			bPort, err := os.ReadFile(outPort)
			if err != nil {
				t.Fatalf("read port.glb: %v", err)
			}
			bStbd, err := os.ReadFile(outStbd)
			if err != nil {
				t.Fatalf("read stbd.glb: %v", err)
			}
			if bytes.Equal(bPort, bStbd) {
				t.Fatalf("expected -rudders=-25 and -rudders=25 to produce different GLB bytes for style %s", style)
			}
		})
	}
}

func TestMeshCatamaranDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	argsFor := func(out string) []string {
		return []string{
			"gen", "mesh", "catamaran",
			"-style", "cruiser",
			"-width", "7.0",
			"-depth", "14.0",
			"-height", "18.0",
			"-sails=true",
			"-rudders", "-15",
			"-seed", "99",
			"-o", out,
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run(argsFor(outA), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("first run failed: exit=%d stderr=%s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run(argsFor(outB), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("second run failed: exit=%d stderr=%s", code, stderr.String())
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a.glb: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b.glb: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("GLB output is not byte-for-byte deterministic (%d vs %d bytes)", len(bytesA), len(bytesB))
	}
}

func TestMeshCatamaranCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outJSON := filepath.Join(dir, "beach.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "catamaran",
		"-style", "beach",
		"-rudders", "12.5",
		"-seed", "7",
		"-json",
		"-o", outJSON,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh catamaran json exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mctmrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outJSON ||
		doc.Style != "beach" || !doc.Sails || doc.Rudders != 12.5 ||
		doc.Submeshes < 7 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded catamaran, BoundsMin=%v", doc.BoundsMin)
	}

	// Plain text run for polynesian with sails=false.
	outPlain := filepath.Join(dir, "poly.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "catamaran",
		"-style", "polynesian",
		"-sails=false",
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh catamaran plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) ||
		!strings.Contains(stdout.String(), "style=polynesian") ||
		!strings.Contains(stdout.String(), "sails=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshCatamaranCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "catamaran"},
		{"gen", "mesh", "catamaran", "extra.glb", "-o", outPath},
		{"gen", "mesh", "catamaran", "-style", "trimaran", "-o", outPath},
		{"gen", "mesh", "catamaran", "-width", "0.5", "-o", outPath},
		{"gen", "mesh", "catamaran", "-width", "41", "-o", outPath},
		{"gen", "mesh", "catamaran", "-width", "-2", "-o", outPath},
		{"gen", "mesh", "catamaran", "-depth", "1.0", "-o", outPath},
		{"gen", "mesh", "catamaran", "-depth", "65", "-o", outPath},
		{"gen", "mesh", "catamaran", "-height", "1.0", "-o", outPath},
		{"gen", "mesh", "catamaran", "-height", "50", "-o", outPath},
		{"gen", "mesh", "catamaran", "-rudders", "-31", "-o", outPath},
		{"gen", "mesh", "catamaran", "-rudders", "31", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

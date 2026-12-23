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

func TestMeshRadarVanAllStylesAndMeshValidity(t *testing.T) {
	styles := []string{"news", "weather", "military"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mrdrvBuildScene(mrdrvOptions{
				Style:   style,
				Width:   mrdrvDefaultWidth,
				Depth:   mrdrvDefaultDepth,
				Height:  mrdrvDefaultHeight,
				Azimuth: 25.0,
				Elev:    30.0,
				Lit:     true,
				Seed:    42,
			})
			if err != nil {
				t.Fatalf("mrdrvBuildScene(%s): %v", style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 8 {
				t.Fatalf("unexpected report for %s: %+v", style, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s: expected grounded BoundsMin[1]=0, got %v", style, rep.BoundsMin)
			}
			if !rep.HasEmissive {
				t.Fatalf("%s: expected HasEmissive=true when lit=true", style)
			}
			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("%s: drawable/parts mismatch", style)
			}

			for _, part := range built.Drawables[0].Parts {
				pos := part.Mesh.Positions
				nrm := part.Mesh.Normals
				uvs := part.Mesh.UVs
				idx := part.Mesh.Indices
				if len(pos) == 0 || len(pos) != len(nrm) || len(pos) != len(uvs) {
					t.Fatalf("%s/%s: attribute length mismatch pos=%d nrm=%d uvs=%d",
						style, part.Material.Name, len(pos), len(nrm), len(uvs))
				}
				if len(idx) == 0 || len(idx)%3 != 0 {
					t.Fatalf("%s/%s: invalid index count %d", style, part.Material.Name, len(idx))
				}
				for i, p := range pos {
					if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
						math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
						math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("%s/%s: non-finite position at %d: %+v", style, part.Material.Name, i, p)
					}
					n := nrm[i]
					nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(nl) || math.Abs(nl-1.0) > 1e-3 {
						t.Fatalf("%s/%s: non-unit normal at %d: len=%v (%+v)", style, part.Material.Name, i, nl, n)
					}
					uv := uvs[i]
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s/%s: non-finite UV at %d: %+v", style, part.Material.Name, i, uv)
					}
				}
				for _, k := range idx {
					if int(k) >= len(pos) {
						t.Fatalf("%s/%s: index %d out of range %d", style, part.Material.Name, k, len(pos))
					}
				}
			}
		})
	}
}

func TestMeshRadarVanVariationsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical options yield byte-for-byte identical GLB.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	opts := mrdrvOptions{
		Style:   "weather",
		Width:   2.5,
		Depth:   6.8,
		Height:  3.9,
		Azimuth: -45.0,
		Elev:    40.0,
		Lit:     true,
		Seed:    77,
	}
	if _, err := mrdrvWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mrdrvWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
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
		t.Fatalf("expected deterministic GLB output for identical options")
	}

	// Unlit disables emissive flag across styles.
	_, unlitRep, err := mrdrvBuildScene(mrdrvOptions{
		Style:   "news",
		Width:   mrdrvDefaultWidth,
		Depth:   mrdrvDefaultDepth,
		Height:  mrdrvDefaultHeight,
		Azimuth: 0,
		Elev:    20,
		Lit:     false,
		Seed:    1,
	})
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}
	if unlitRep.HasEmissive {
		t.Fatalf("expected HasEmissive=false when lit=false")
	}

	// Changing azimuth and elevation changes the generated GLB bytes.
	outAz0 := filepath.Join(dir, "az0.glb")
	outAz90 := filepath.Join(dir, "az90.glb")
	outEl70 := filepath.Join(dir, "el70.glb")
	base := mrdrvOptions{
		Style:   "military",
		Width:   mrdrvDefaultWidth,
		Depth:   mrdrvDefaultDepth,
		Height:  mrdrvDefaultHeight,
		Azimuth: 0,
		Elev:    10,
		Lit:     true,
		Seed:    5,
	}
	if _, err := mrdrvWriteGLB(outAz0, base); err != nil {
		t.Fatalf("write az0: %v", err)
	}
	az90 := base
	az90.Azimuth = 90
	if _, err := mrdrvWriteGLB(outAz90, az90); err != nil {
		t.Fatalf("write az90: %v", err)
	}
	el70 := base
	el70.Elev = 70
	if _, err := mrdrvWriteGLB(outEl70, el70); err != nil {
		t.Fatalf("write el70: %v", err)
	}
	b0, _ := os.ReadFile(outAz0)
	bAz, _ := os.ReadFile(outAz90)
	bEl, _ := os.ReadFile(outEl70)
	if bytes.Equal(b0, bAz) {
		t.Fatalf("expected different GLB when -azimuth changes")
	}
	if bytes.Equal(b0, bEl) {
		t.Fatalf("expected different GLB when -elev changes")
	}
}

func TestMeshRadarVanCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outNews := filepath.Join(dir, "news.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "radarvan",
		"-style", "news",
		"-width", "2.4",
		"-depth", "6.6",
		"-height", "3.8",
		"-azimuth", "35",
		"-elev", "45",
		"-lit=true",
		"-seed", "9",
		"-json",
		"-o", outNews,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh radarvan news exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mrdrvResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outNews ||
		doc.Style != "news" || !doc.Lit || !doc.HasEmissive ||
		doc.Submeshes < 8 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded BoundsMin[1]=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outNews)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
	}

	// Plain text run for military style.
	outMil := filepath.Join(dir, "military.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "radarvan",
		"-style", "military",
		"-azimuth", "-120",
		"-elev", "15",
		"-lit=false",
		"-o", outMil,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh radarvan military exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outMil) || !strings.Contains(stdout.String(), "style=military") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshRadarVanCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "radarvan"},
		{"gen", "mesh", "radarvan", "extra.glb", "-o", outPath},
		{"gen", "mesh", "radarvan", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "radarvan", "-width", "0", "-o", outPath},
		{"gen", "mesh", "radarvan", "-depth", "-2", "-o", outPath},
		{"gen", "mesh", "radarvan", "-height", "0", "-o", outPath},
		{"gen", "mesh", "radarvan", "-azimuth", "200", "-o", outPath},
		{"gen", "mesh", "radarvan", "-azimuth", "-181", "-o", outPath},
		{"gen", "mesh", "radarvan", "-elev", "-5", "-o", outPath},
		{"gen", "mesh", "radarvan", "-elev", "80", "-o", outPath},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: expected ExitUsage (%d), got %d (stderr=%q)", args, ExitUsage, code, stderr.String())
		}
	}
}

package clitests2

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestBevelCLICubeJSONAndRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "cube-bevel.glb")
	outPath2 := filepath.Join(dir, "cube-bevel-2.glb")

	clitest2.WriteTransformedTestGLB(t, inPath, "cube", clitest1.MakeCLISharpCube(1.0), math3d.TransformIdentity())

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"bevel", inPath, "-width", "0.05", "-segments", "2", "-angle", "30", "-o", outPath, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln bevel exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc cliassetgraph.BevelResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "bevel" {
		t.Fatalf("unexpected header: %+v", doc)
	}
	if doc.Parts != 1 || doc.BeveledEdges != 12 || doc.BeveledCorners != 8 {
		t.Fatalf("unexpected bevel counts: %+v", doc.BevelReport)
	}
	if doc.After.Triangles != 92 {
		t.Fatalf("After.Triangles = %d, want 92", doc.After.Triangles)
	}
	for axis := range 3 {
		if math.Abs(doc.After.BoundsMin[axis]-(-0.5)) > 1e-4 || math.Abs(doc.After.BoundsMax[axis]-0.5) > 1e-4 {
			t.Fatalf("axis %d bounds = [%v, %v], want [-0.5, 0.5]", axis, doc.After.BoundsMin[axis], doc.After.BoundsMax[axis])
		}
	}

	// Reload output GLB to verify round-trip fidelity.
	reloaded, ds, err := climesh.LoadMeshInput(outPath)
	if err != nil || len(ds) > 0 || reloaded == nil || reloaded.Built == nil {
		t.Fatalf("reload beveled GLB failed: err=%v ds=%v", err, ds)
	}

	// Determinism: second run writes byte-identical GLB.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"bevel", inPath, "-width", "0.05", "-segments", "2", "-angle", "30", "-o", outPath2}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("second run exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "beveled-edges 12") {
		t.Fatalf("expected text summary with beveled-edges 12, got:\n%s", stdout.String())
	}
	b1, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(outPath2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("GLB output not deterministic (%d vs %d bytes)", len(b1), len(b2))
	}
}

func TestBevelCLISolidifyQuad(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "quad.glb")
	outPath := filepath.Join(dir, "plate.glb")

	clitest2.WriteTransformedTestGLB(t, inPath, "quad", clitest1.MakeCLIFlatQuad(), math3d.TransformIdentity())

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"bevel", inPath, "-thickness", "0.1", "-width", "0", "-offset", "-1", "-o", outPath, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln bevel -solidify exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc cliassetgraph.BevelResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.RimQuads != 4 || doc.After.Triangles != 12 {
		t.Fatalf("unexpected solidify report: %+v", doc.BevelReport)
	}
	reloaded, ds, err := climesh.LoadMeshInput(outPath)
	if err != nil || len(ds) > 0 || reloaded == nil || reloaded.Built == nil {
		t.Fatalf("reload solidified GLB failed: err=%v ds=%v", err, ds)
	}
}

func TestBevelCLIUsageErrors(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"no args", []string{"bevel"}},
		{"negative width", []string{"bevel", "a.glb", "-width", "-0.01"}},
		{"segments too low", []string{"bevel", "a.glb", "-segments", "0"}},
		{"segments too high", []string{"bevel", "a.glb", "-segments", "17"}},
		{"angle out of range", []string{"bevel", "a.glb", "-angle", "200"}},
		{"negative solidify", []string{"bevel", "a.glb", "-thickness", "-0.1"}},
		{"offset out of range", []string{"bevel", "a.glb", "-thickness", "0.1", "-offset", "2"}},
		{"no active operation", []string{"bevel", "a.glb", "-width", "0", "-thickness", "0", "-weighted-normals=false"}},
		{"bad output ext", []string{"bevel", "a.glb", "-o", "out.png"}},
		{"unknown affect", []string{"bevel", "a.glb", "-affect", "faces"}},
		{"unknown profile", []string{"bevel", "a.glb", "-profile", "round"}},
		{"superellipse shape out of range", []string{"bevel", "a.glb", "-profile", "superellipse:2"}},
		{"unknown select source", []string{"bevel", "a.glb", "-select", "sharp"}},
		{"profile with vertex bevel", []string{"bevel", "a.glb", "-affect", "vertices", "-profile", "superellipse"}},
		{"selection with vertex bevel", []string{"bevel", "a.glb", "-affect", "vertices", "-select", "material"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := cliassetgraph.Run(tc.args, nil, &stdout, &stderr)
			if code != clicore.ExitUsage {
				t.Fatalf("args=%v: exit=%d, want %d (stderr=%s)", tc.args, code, clicore.ExitUsage, stderr.String())
			}
		})
	}
}

// TestBevelCLIMissingProfile: a custom profile file that is not there fails, since the call was right.
func TestBevelCLIMissingProfile(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"bevel", "a.glb", "-profile", "custom:missing.txt"}, nil, &stdout, &stderr); code != clicore.ExitFailed || !strings.Contains(stderr.String(), "-profile: ") {
		t.Errorf("exit=%d, want %d (stderr=%s)", code, clicore.ExitFailed, stderr.String())
	}
}

func TestBevelCLIAffectVertices(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "panel.glb")
	clitest2.WriteTransformedTestGLB(t, inPath, "panel", clitest1.MakeCLIFlatQuad(), math3d.TransformIdentity())

	run := func(args ...string) []byte {
		t.Helper()
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(append([]string{"bevel", inPath}, args...), nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("kiln bevel %v exit=%d stderr=%s", args, code, stderr.String())
		}
		return stdout.Bytes()
	}

	var doc cliassetgraph.BevelResult
	out := run("-affect", "vertices", "-width", "0.1", "-segments", "3", "-o", filepath.Join(dir, "round.glb"), "-json")
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, out)
	}
	// Four rounded corners of four arc points each, fanned into 14 triangles.
	if !doc.OK || doc.BeveledVertices != 4 || doc.BeveledEdges != 0 || doc.After.Triangles != 14 {
		t.Fatalf("unexpected vertex bevel report: %+v", doc.BevelReport)
	}
	if text := run("-affect", "vertices", "-width", "0.1", "-o", filepath.Join(dir, "oct.glb")); !strings.Contains(string(text), "beveled-vertices 4") {
		t.Fatalf("text summary missing beveled-vertices 4:\n%s", text)
	}

	// The default stays an edge bevel: same file as -affect edges, and no vertex count in its JSON.
	def := run("-o", filepath.Join(dir, "default.glb"), "-json")
	if strings.Contains(string(def), "beveledVertices") {
		t.Fatalf("default JSON reports beveledVertices:\n%s", def)
	}
	run("-affect", "edges", "-o", filepath.Join(dir, "edges.glb"))
	a, _ := os.ReadFile(filepath.Join(dir, "default.glb"))
	b, _ := os.ReadFile(filepath.Join(dir, "edges.glb"))
	if len(a) == 0 || !bytes.Equal(a, b) {
		t.Fatalf("default and -affect edges outputs differ (%d vs %d bytes)", len(a), len(b))
	}
}

func TestBevelCLIProfileAndEdgeSelection(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	clitest2.WriteTransformedTestGLB(t, inPath, "cube", clitest1.MakeCLISharpCube(1.0), math3d.TransformIdentity())
	edges := filepath.Join(dir, "edge.txt")
	if err := os.WriteFile(edges, []byte("# the +x +y edge\n0.5 0.5 -0.5  0.5 0.5 0.5\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	profile := filepath.Join(dir, "step.json")
	if err := os.WriteFile(profile, []byte(`{"points": [[1, 0], [1, 0.5], [0.5, 0.5], [0.5, 1], [0, 1]]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, prof := range []string{"superellipse:0.8", "custom:" + profile} {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run([]string{"bevel", inPath, "-width", "0.1", "-segments", "4", "-profile", prof, "-select", "edges:" + edges, "-o", filepath.Join(dir, "out.glb"), "-json"}, nil, &stdout, &stderr)
		if code != clicore.ExitOK {
			t.Fatalf("-profile %s: exit=%d stderr=%s", prof, code, stderr.String())
		}
		var doc cliassetgraph.BevelResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
		}
		if !doc.OK || doc.BeveledEdges != 1 || doc.BeveledCorners != 0 {
			t.Fatalf("-profile %s: beveled %d edges and %d corners, want only the listed edge", prof, doc.BeveledEdges, doc.BeveledCorners)
		}
	}

	far := filepath.Join(dir, "far.txt")
	if err := os.WriteFile(far, []byte("5 5 5  6 6 6\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"bevel", inPath, "-select", "edges:" + far, "-o", filepath.Join(dir, "far.glb")}, nil, &stdout, &stderr); code == clicore.ExitOK || !strings.Contains(stderr.String(), "matches no connected pair") {
		t.Fatalf("an edge off the mesh gave exit=%d stderr=%s, want an error naming it", code, stderr.String())
	}
}

// TestBevelCLIFlatNormals bevels a cube with one-segment chamfers and checks that -flat-normals gives every corner of every triangle its face's normal, where the default face-weighted normals shade the chamfers smoothly.
func TestBevelCLIFlatNormals(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "crate.glb")
	clitest2.MbvlModWriteTestCubeGLB(t, inPath)

	faceted := func(name string, args ...string) (cliassetgraph.BevelResult, int) {
		t.Helper()
		outPath := filepath.Join(dir, name+".glb")
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(append([]string{"bevel", inPath, "-width", "0.1", "-angle", "30", "-o", outPath, "-json"}, args...), nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("kiln bevel %v exit=%d stderr=%s", args, code, stderr.String())
		}
		var doc cliassetgraph.BevelResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
		}
		sc, ds, err := climesh.LoadMeshInput(outPath)
		if err != nil || sc == nil || sc.Built == nil {
			t.Fatalf("reload %s: err=%v ds=%+v", outPath, err, ds)
		}
		bent := 0
		for _, d := range sc.Built.Drawables {
			for _, p := range d.Parts {
				m := p.Mesh
				for i := 0; i+2 < len(m.Indices); i += 3 {
					a, b, c := m.Positions[m.Indices[i]], m.Positions[m.Indices[i+1]], m.Positions[m.Indices[i+2]]
					fn := b.Sub(a).Cross(c.Sub(a)).Norm()
					for _, v := range m.Indices[i : i+3] {
						if n := m.Normals[v]; math.Abs(float64(n.Dot(fn))-1) > 1e-4 {
							bent++
						}
					}
				}
			}
		}
		return doc, bent
	}

	flat, bent := faceted("flat", "-flat-normals")
	if flat.BeveledEdges != 12 || flat.BeveledCorners != 8 || flat.Before.Triangles != 12 || flat.After.Triangles != 44 {
		t.Fatalf("flat bevel report %+v, want 12 edges, 8 corners and 12 -> 44 triangles", flat.BevelReport)
	}
	if bent != 0 {
		t.Fatalf("-flat-normals left %d triangle corners with a normal off their face's", bent)
	}
	if _, bent := faceted("weighted"); bent == 0 {
		t.Fatal("face-weighted normals are flat everywhere; the test no longer tells -flat-normals apart")
	}
}

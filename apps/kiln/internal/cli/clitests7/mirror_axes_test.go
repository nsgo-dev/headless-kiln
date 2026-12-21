package clitests7

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clirestored"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// runMirror runs kiln mirror with -json and returns its document.
func runMirror(t *testing.T, args ...string) clirestored.MirrorOpResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	args = append([]string{"mirror"}, append(args, "-json")...)
	if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("%v exit=%d stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
	}
	var doc clirestored.MirrorOpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil || doc.MirrorReport == nil {
		t.Fatalf("%v: %v\n%s", args, err, stdout.String())
	}
	return doc
}

// reloadMesh loads a written GLB and returns the mesh of its one part.
func reloadMesh(t *testing.T, path string) render3d.Mesh {
	t.Helper()
	sc, _, err := climesh.LoadMeshInput(path)
	if err != nil || sc == nil || sc.Built == nil || len(sc.Built.Drawables) != 1 || len(sc.Built.Drawables[0].Parts) != 1 {
		t.Fatalf("reload %s: %v", path, err)
	}
	return sc.Built.Drawables[0].Parts[0].Mesh
}

func meshMinX(m render3d.Mesh) float32 {
	minX := float32(math.Inf(1))
	for _, p := range m.Positions {
		minX = min(minX, p.X)
	}
	return minX
}

func TestMirrorCLISeveralAxesMirrorEachInTurn(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "half.glb")
	clitest2.WriteTransformedTestGLB(t, in, "half", clitest2.MakeCLIHalfBoxMesh(), math3d.TransformIdentity())

	out := filepath.Join(dir, "xz.glb")
	doc := runMirror(t, in, "-axis", "xz", "-o", out)
	if doc.Axis != "xz" || doc.Before.Triangles != 10 || doc.After.Triangles != 40 || doc.MirroredTriangles != 30 {
		t.Fatalf("mirror -axis xz: %+v", doc.MirrorReport)
	}
	m := reloadMesh(t, out)
	if got := meshMinX(m); math.Abs(float64(got)+1) > 1e-5 {
		t.Fatalf("mirror -axis xz min x = %v, want -1", got)
	}

	one := runMirror(t, in, "-axis", "x", "-o", filepath.Join(dir, "x.glb"))
	if one.Axis != "x" || one.After.Triangles != 20 {
		t.Fatalf("mirror -axis x: %+v", one.MirrorReport)
	}
}

func TestMirrorCLIFlipVAndRecomputeNormalsAndTangents(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "half.glb")
	src := clitest2.MakeCLIHalfBoxMesh()
	clitest2.WriteTransformedTestGLB(t, in, "half", src, math3d.TransformIdentity())

	out := filepath.Join(dir, "flipped.glb")
	doc := runMirror(t, in, "-flip-v", "-weld-eps", "-1", "-recompute-normals", "-recalc-tangents", "-o", out)
	if !doc.FlipV || !doc.RecomputeNormals || !doc.RecalcTangents {
		t.Fatalf("report lacks the new options: %+v", doc.MirrorReport)
	}
	m := reloadMesh(t, out)
	if len(m.UVs) != 2*len(src.Positions) || len(m.Normals) != len(m.Positions) {
		t.Fatalf("got %d positions, %d UVs, %d normals", len(m.Positions), len(m.UVs), len(m.Normals))
	}
	// The loader drops tangents a material without a normal map does not use, so read them from the file.
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	gdoc, err := gltf.Load(raw, nil)
	if err != nil || len(gdoc.Meshes) != 1 || len(gdoc.Meshes[0].Primitives) != 1 {
		t.Fatalf("load %s: %v", out, err)
	}
	if prim := gdoc.Meshes[0].Primitives[0]; len(prim.Tangents) != len(prim.Positions) {
		t.Fatalf("-recalc-tangents wrote %d tangents for %d vertices", len(prim.Tangents), len(prim.Positions))
	}
	// Every mirrored vertex sits at -x with its source's V flipped.
	for i, p := range src.Positions {
		found := false
		for j, q := range m.Positions {
			if math.Abs(float64(q.X+p.X)) < 1e-5 && math.Abs(float64(q.Y-p.Y)) < 1e-5 && math.Abs(float64(q.Z-p.Z)) < 1e-5 &&
				math.Abs(float64(m.UVs[j].Y-(1-src.UVs[i].Y))) < 1e-5 {
				found = true
			}
		}
		if !found {
			t.Fatalf("no mirrored copy of vertex %d %v with flipped V", i, p)
		}
	}
	// Normals at one position agree across the split centre seam.
	for i, p := range m.Positions {
		for j, q := range m.Positions {
			if p == q && m.Normals[i].Sub(m.Normals[j]).Len() > 1e-5 {
				t.Fatalf("seam normals differ at %v: %v vs %v", p, m.Normals[i], m.Normals[j])
			}
		}
	}
}

func TestMirrorCLIWorldMirrorsThroughNodeTransform(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "moved.glb")
	xform := math3d.TransformIdentity()
	xform.Pos = math3d.Vec3{X: 2}
	clitest2.WriteTransformedTestGLB(t, in, "half", clitest2.MakeCLIHalfBoxMesh(), xform)

	local := filepath.Join(dir, "local.glb")
	if doc := runMirror(t, in, "-o", local); doc.World {
		t.Fatalf("world set without -world: %+v", doc.MirrorReport)
	}
	if got := meshMinX(reloadMesh(t, local)); math.Abs(float64(got)+1) > 1e-5 {
		t.Fatalf("local mirror min x = %v, want -1", got)
	}

	world := filepath.Join(dir, "world.glb")
	doc := runMirror(t, in, "-world", "-o", world)
	if !doc.World || doc.WeldedVertices != 0 {
		t.Fatalf("mirror -world: %+v", doc.MirrorReport)
	}
	// The world copy spans x in [-3, -2], which is [-5, -4] in the node's space.
	if got := meshMinX(reloadMesh(t, world)); math.Abs(float64(got)+5) > 1e-4 {
		t.Fatalf("world mirror min x = %v, want -5", got)
	}
}

func TestMirrorCLINewFlagUsageErrors(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "half.glb")
	clitest2.WriteTransformedTestGLB(t, in, "half", clitest2.MakeCLIHalfBoxMesh(), math3d.TransformIdentity())
	for _, args := range [][]string{
		{"mirror", in, "-axis", "xx"},
		{"mirror", in, "-axis", "xw"},
		{"mirror", in, "-axis", "xz", "-audit"},
		{"mirror", in, "-axis", "xz", "-snap"},
		{"mirror", in, "-snap", "-flip-v"},
		{"mirror", in, "-snap", "-world"},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want %d; stderr=%s", args, code, clicore.ExitUsage, stderr.String())
		}
	}
}

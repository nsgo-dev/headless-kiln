package clitests8

import (
	"bytes"
	"encoding/json"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func makeCLIShuffledGridMesh(cols, rows int) render3d.Mesh {
	w := cols + 1
	h := rows + 1
	pos := make([]math3d.Vec3, 0, w*h+1)
	nrm := make([]math3d.Vec3, 0, w*h+1)
	uvs := make([]math3d.Vec2, 0, w*h+1)
	for r := range h {
		for c := range w {
			pos = append(pos, math3d.Vec3{X: float32(c), Y: 0, Z: float32(r)})
			nrm = append(nrm, math3d.Vec3{Y: 1})
			uvs = append(uvs, math3d.Vec2{X: float32(c) / float32(cols), Y: float32(r) / float32(rows)})
		}
	}
	// Append an unreferenced stray vertex to verify vertex-fetch compaction drops it.
	pos = append(pos, math3d.Vec3{X: 999, Y: 999, Z: 999})
	nrm = append(nrm, math3d.Vec3{Y: 1})
	uvs = append(uvs, math3d.Vec2{})

	tris := make([][3]uint32, 0, cols*rows*2+2)
	for r := range rows {
		for c := range cols {
			v00 := uint32(r*w + c)
			v10 := uint32(r*w + c + 1)
			v01 := uint32((r+1)*w + c)
			v11 := uint32((r+1)*w + c + 1)
			tris = append(tris, [3]uint32{v00, v01, v10}, [3]uint32{v10, v01, v11})
		}
	}
	// Deterministic shuffle.
	state := uint64(0x123456789abcdef)
	for i := len(tris) - 1; i > 0; i-- {
		state = state*6364136223846793005 + 1442695040888963407
		j := int((state >> 33) % uint64(i+1))
		tris[i], tris[j] = tris[j], tris[i]
	}
	// Add two degenerate triangles.
	tris = append(tris, [3]uint32{0, 0, 1}, [3]uint32{2, 3, 2})

	idx := make([]uint32, 0, len(tris)*3)
	for _, tri := range tris {
		idx = append(idx, tri[0], tri[1], tri[2])
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx}
}

func TestOptimizeCLIGridAndJSON(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "grid.glb")
	outPath := filepath.Join(dir, "grid-opt.glb")

	clitest2.WriteTransformedTestGLB(t, inPath, "grid", makeCLIShuffledGridMesh(24, 24), math3d.TransformIdentity())

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"optimize", inPath, "-o", outPath, "-cache-size", "16", "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln optimize exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc clipose.OptimizeResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "optimize" || doc.CacheSize != 16 {
		t.Fatalf("unexpected report header: %+v", doc)
	}
	if doc.RemovedDegenerates != 2 {
		t.Fatalf("removedDegenerates = %d, want 2", doc.RemovedDegenerates)
	}
	if doc.RemovedVertices < 1 {
		t.Fatalf("expected unreferenced vertex to be removed, got removedVertices=%d", doc.RemovedVertices)
	}
	if doc.Before.ACMR < 1.8 {
		t.Fatalf("before.acmr = %.4f, want >= 1.8", doc.Before.ACMR)
	}
	if doc.After.ACMR >= 0.85 {
		t.Fatalf("after.acmr = %.4f, want < 0.85", doc.After.ACMR)
	}
	if doc.After.ATVR >= 1.5 {
		t.Fatalf("after.atvr = %.4f, want < 1.5", doc.After.ATVR)
	}
	if doc.ACMR != doc.After.ACMR || doc.ATVR != doc.After.ATVR {
		t.Fatalf("top-level acmr/atvr mismatch: %+v", doc)
	}

	// Reload output GLB and verify ACMR and sequential first-use vertex order.
	reloaded, ds, err := climesh.LoadMeshInput(outPath)
	if err != nil || (len(ds) > 0 && reloaded == nil) {
		t.Fatalf("reload optimized GLB: %v", err)
	}
	gotMesh := reloaded.Built.Drawables[0].Parts[0].Mesh
	gotStats := scenemesh.MeasureVertexCache(gotMesh, 16)
	if gotStats.ACMR != doc.After.ACMR {
		t.Fatalf("reloaded GLB ACMR = %.4f, want %.4f", gotStats.ACMR, doc.After.ACMR)
	}
	// Verify first-use vertex index monotonicity.
	maxSeen := int64(-1)
	for _, idx := range gotMesh.Indices {
		if int64(idx) > maxSeen+1 {
			t.Fatalf("vertex fetch not in first-use order: saw index %d after max %d", idx, maxSeen)
		}
		if int64(idx) > maxSeen {
			maxSeen = int64(idx)
		}
	}
}

func TestOptimizeCLIDedupAndUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "soup.glb")
	outPath := filepath.Join(dir, "soup-opt.glb")

	// Expand a 12x12 grid into an unshared triangle soup (every triangle owns 3 duplicate vertices).
	src := makeCLIShuffledGridMesh(12, 12)
	// Drop the 2 trailing degenerates before expanding to a clean soup.
	srcIdx := src.Indices[:len(src.Indices)-6]
	soupPos := make([]math3d.Vec3, len(srcIdx))
	soupNrm := make([]math3d.Vec3, len(srcIdx))
	soupUV := make([]math3d.Vec2, len(srcIdx))
	soupIdx := make([]uint32, len(srcIdx))
	for i, vi := range srcIdx {
		soupPos[i] = src.Positions[vi]
		soupNrm[i] = src.Normals[vi]
		soupUV[i] = src.UVs[vi]
		soupIdx[i] = uint32(i)
	}
	clitest2.WriteTransformedTestGLB(t, inPath, "soup", render3d.Mesh{
		Positions: soupPos,
		Normals:   soupNrm,
		UVs:       soupUV,
		Indices:   soupIdx,
	}, math3d.TransformIdentity())

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"optimize", inPath, "-o", outPath, "-dedup", "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln optimize -dedup exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc clipose.OptimizeResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.Dedup || doc.After.Vertices != 13*13 {
		t.Fatalf("expected 169 deduplicated vertices, got %+v", doc)
	}
	if doc.After.ACMR >= 0.9 {
		t.Fatalf("expected post-dedup Forsyth ACMR < 0.9, got %.4f (before=%.4f)", doc.After.ACMR, doc.Before.ACMR)
	}

	// Usage error checks.
	for _, args := range [][]string{
		{"optimize"},
		{"optimize", inPath, "-cache-size", "0"},
		{"optimize", inPath, "-cache-size", "999"},
		{"optimize", inPath, "-o", filepath.Join(dir, "bad.txt")},
		{"optimize", inPath, "-overdraw", "0.5"},
		{"optimize", inPath, "-overdraw", "4"},
		{"optimize", inPath, "-cache=false", "-tune-cache"},
		{"optimize", inPath, "-cache=false", "-overdraw", "1.05"},
		{"optimize", inPath, "-tune-cache", "-cache-size", "4"},
		{"optimize", inPath, "-tune-cache", "-cache-size", "100"},
	} {
		stdout.Reset()
		stderr.Reset()
		if got := cliassetgraph.Run(args, nil, &stdout, &stderr); got != clicore.ExitUsage {
			t.Fatalf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, got, clicore.ExitUsage, stderr.String())
		}
	}
}

// makeCLISphereRow returns a row of outward-facing UV spheres along x that occlude each other from the x views.
func makeCLISphereRow(count, segs, rings int) render3d.Mesh {
	var m render3d.Mesh
	for s := range count {
		base := uint32(len(m.Positions))
		for r := 0; r <= rings; r++ {
			phi := math.Pi * float64(r) / float64(rings)
			for g := 0; g <= segs; g++ {
				theta := 2 * math.Pi * float64(g) / float64(segs)
				n := math3d.Vec3{X: float32(math.Sin(phi) * math.Cos(theta)), Y: float32(math.Cos(phi)), Z: float32(math.Sin(phi) * math.Sin(theta))}
				m.Positions = append(m.Positions, math3d.Vec3{X: n.X + float32(s)*1.5, Y: n.Y, Z: n.Z})
				m.Normals = append(m.Normals, n)
				m.UVs = append(m.UVs, math3d.Vec2{X: float32(g) / float32(segs), Y: float32(r) / float32(rings)})
			}
		}
		row := uint32(segs + 1)
		for r := range uint32(rings) {
			for g := range uint32(segs) {
				a, b := base+r*row+g, base+r*row+g+1
				m.Indices = append(m.Indices, a, b, b+row, a, b+row, a+row)
			}
		}
	}
	return m
}

func TestOptimizeCLIOverdraw(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "spheres.glb")
	clitest2.WriteTransformedTestGLB(t, inPath, "spheres", makeCLISphereRow(4, 24, 12), math3d.TransformIdentity())

	run := func(out string, extra ...string) clipose.OptimizeResult {
		t.Helper()
		var stdout, stderr bytes.Buffer
		args := append([]string{"optimize", inPath, "-o", out, "-json"}, extra...)
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("kiln %v exit=%d stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
		}
		var doc clipose.OptimizeResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
		}
		return doc
	}
	cacheOnly := run(filepath.Join(dir, "cache.glb"))
	if cacheOnly.Overdraw != nil {
		t.Fatalf("overdraw reported without -overdraw: %+v", cacheOnly.Overdraw)
	}
	outPath := filepath.Join(dir, "overdraw.glb")
	doc := run(outPath, "-overdraw", "1.05")
	od := doc.Overdraw
	if od == nil || od.Threshold != 1.05 || od.After.Covered != od.Before.Covered {
		t.Fatalf("overdraw report = %+v", od)
	}

	reloaded, _, err := climesh.LoadMeshInput(outPath)
	if err != nil || reloaded == nil {
		t.Fatalf("reload optimized GLB: %v", err)
	}
	mesh := reloaded.Built.Drawables[0].Parts[0].Mesh
	if got := scenemesh.MeasureOverdraw(mesh); got != od.After {
		t.Fatalf("reloaded overdraw %+v, report %+v", got, od.After)
	}
	cached, _, err := climesh.LoadMeshInput(filepath.Join(dir, "cache.glb"))
	if err != nil || cached == nil {
		t.Fatalf("reload cache-only GLB: %v", err)
	}
	cacheOverdraw := scenemesh.MeasureOverdraw(cached.Built.Drawables[0].Parts[0].Mesh)
	if od.After.Overdraw >= cacheOverdraw.Overdraw-0.05 {
		t.Fatalf("overdraw %.4f, cache-only order %.4f: want a reduction of at least 0.05", od.After.Overdraw, cacheOverdraw.Overdraw)
	}
	if doc.After.ACMR > cacheOnly.After.ACMR*1.05*1.05 {
		t.Fatalf("acmr %.4f grew past the threshold over the cache-only %.4f", doc.After.ACMR, cacheOnly.After.ACMR)
	}
	if doc.After.Triangles != cacheOnly.After.Triangles || doc.After.Vertices != cacheOnly.After.Vertices {
		t.Fatalf("overdraw ordering changed counts: %+v vs %+v", doc.After, cacheOnly.After)
	}
}

// TestOptimizeCLICacheFetchAndTune checks that -cache=false keeps the triangle order and -fetch=false the vertex order, and that -tune-cache orders triangles for a small -cache-size cache better than the standard 32-entry order does.
func TestOptimizeCLICacheFetchAndTune(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "grid.glb")
	clitest2.WriteTransformedTestGLB(t, inPath, "grid", makeCLIShuffledGridMesh(24, 24), math3d.TransformIdentity())
	src, _, err := climesh.LoadMeshInput(inPath)
	if err != nil || src == nil {
		t.Fatalf("load input: %v", err)
	}
	in := src.Built.Drawables[0].Parts[0].Mesh

	run := func(name string, args ...string) (clipose.OptimizeResult, render3d.Mesh) {
		t.Helper()
		out := filepath.Join(dir, name+".glb")
		var stdout, stderr bytes.Buffer
		args = append([]string{"optimize", inPath, "-o", out, "-json"}, args...)
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("kiln %v exit=%d stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
		}
		var doc clipose.OptimizeResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
		}
		sc, _, err := climesh.LoadMeshInput(out)
		if err != nil || sc == nil {
			t.Fatalf("reload %s: %v", out, err)
		}
		return doc, sc.Built.Drawables[0].Parts[0].Mesh
	}

	// Without either reorder only the two degenerate triangles go, so the indices are the input's minus their last six.
	_, kept := run("kept", "-cache=false", "-fetch=false")
	want := in.Indices[:len(in.Indices)-6]
	if len(kept.Indices) != len(want) || len(kept.Positions) != len(in.Positions) {
		t.Fatalf("-cache=false -fetch=false wrote %d indices and %d vertices, want %d and %d", len(kept.Indices), len(kept.Positions), len(want), len(in.Positions))
	}
	for i := range want {
		if kept.Indices[i] != want[i] {
			t.Fatalf("-cache=false -fetch=false index %d = %d, want %d", i, kept.Indices[i], want[i])
		}
	}

	// -fetch=false reorders triangles but leaves every vertex where it was.
	noFetch, noFetchMesh := run("nofetch", "-fetch=false")
	if noFetch.After.ACMR >= noFetch.Before.ACMR || len(noFetchMesh.Positions) != len(in.Positions) {
		t.Fatalf("-fetch=false: acmr %.4f->%.4f, %d vertices of %d", noFetch.Before.ACMR, noFetch.After.ACMR, len(noFetchMesh.Positions), len(in.Positions))
	}
	for i, p := range noFetchMesh.Positions {
		if p != in.Positions[i] {
			t.Fatalf("-fetch=false moved vertex %d from %v to %v", i, in.Positions[i], p)
		}
	}

	standard, _ := run("standard", "-cache-size", "8")
	tuned, _ := run("tuned", "-cache-size", "8", "-tune-cache")
	if tuned.CacheSize != 8 || tuned.After.ACMR >= tuned.Before.ACMR {
		t.Fatalf("-tune-cache: cache %d, acmr %.4f->%.4f", tuned.CacheSize, tuned.Before.ACMR, tuned.After.ACMR)
	}
	if tuned.After.ACMR > standard.After.ACMR {
		t.Fatalf("-tune-cache for 8 entries acmr %.4f, worse than the standard order's %.4f", tuned.After.ACMR, standard.After.ACMR)
	}
}

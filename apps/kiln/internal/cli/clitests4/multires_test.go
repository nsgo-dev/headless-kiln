package clitests4

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// multiresCube is a cube of half-size h with flat faces and a UV cell per face.
func multiresCube(h float32) render3d.Mesh {
	type face struct{ n, u, v math3d.Vec3 }
	faces := []face{
		{math3d.Vec3{X: 1}, math3d.Vec3{Z: -1}, math3d.Vec3{Y: 1}},
		{math3d.Vec3{X: -1}, math3d.Vec3{Z: 1}, math3d.Vec3{Y: 1}},
		{math3d.Vec3{Y: 1}, math3d.Vec3{X: 1}, math3d.Vec3{Z: -1}},
		{math3d.Vec3{Y: -1}, math3d.Vec3{X: 1}, math3d.Vec3{Z: 1}},
		{math3d.Vec3{Z: 1}, math3d.Vec3{X: 1}, math3d.Vec3{Y: 1}},
		{math3d.Vec3{Z: -1}, math3d.Vec3{X: -1}, math3d.Vec3{Y: 1}},
	}
	var m render3d.Mesh
	for f, fc := range faces {
		col, row := float32(f%3), float32(f/3)
		base := uint32(len(m.Positions))
		for _, c := range [4][2]float32{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}} {
			m.Positions = append(m.Positions, fc.n.Add(fc.u.Scale(c[0])).Add(fc.v.Scale(c[1])).Scale(h))
			m.Normals = append(m.Normals, fc.n)
			m.UVs = append(m.UVs, math3d.Vec2{X: (col + 0.03 + (c[0]+1)/2*0.94) / 3, Y: (row + 0.03 + (1-c[1])/2*0.94) / 2})
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m
}

// multiresBumpySphere is a sphere of radius 1 with bumps of 0.06.
func multiresBumpySphere(t *testing.T) render3d.Mesh {
	const rings, segs = 64, 128
	var m render3d.Mesh
	for i := 0; i <= rings; i++ {
		theta := math.Pi * float64(i) / rings
		for j := 0; j <= segs; j++ {
			phi := 2 * math.Pi * float64(j) / segs
			r := 1 + 0.06*math.Sin(3*theta)*math.Cos(4*phi)
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(r * math.Sin(theta) * math.Cos(phi)), Y: float32(r * math.Cos(theta)), Z: float32(-r * math.Sin(theta) * math.Sin(phi))})
		}
	}
	for i := range uint32(rings) {
		for j := range uint32(segs) {
			a, b := i*(segs+1)+j, i*(segs+1)+j+1
			if i > 0 {
				m.Indices = append(m.Indices, a, a+segs+1, b)
			}
			if i < rings-1 {
				m.Indices = append(m.Indices, b, a+segs+1, b+segs+1)
			}
		}
	}
	if err := m.GenerateNormals(true, 0); err != nil {
		t.Fatal(err)
	}
	return m
}

func runMultires(t *testing.T, args ...string) clitintmask.MultiresResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run(append([]string{"multires"}, append(args, "-json")...), nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln multires %v: exit %d\nstderr: %s\nstdout: %s", args, code, stderr.String(), stdout.String())
	}
	var doc clitintmask.MultiresResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("kiln multires -json: %v\n%s", err, stdout.String())
	}
	return doc
}

func readBytes(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func multiresPositions(t *testing.T, path string) []math3d.Vec3 {
	t.Helper()
	sc, _, _, err := clibakemaps.LoadBakeInput(path)
	if err != nil {
		t.Fatal(err)
	}
	var out []math3d.Vec3
	for _, d := range sc.Built.Drawables {
		for _, p := range d.Parts {
			out = append(out, p.Mesh.Positions...)
		}
	}
	return out
}

func TestMultiresCLICaptureRebuildAndVDMRoundTrip(t *testing.T) {
	dir := t.TempDir()
	cage := filepath.Join(dir, "cage.glb")
	high := filepath.Join(dir, "high.glb")
	clitest2.WriteTransformedTestGLB(t, cage, "cage", multiresCube(0.8), math3d.TransformIdentity())
	clitest2.WriteTransformedTestGLB(t, high, "high", multiresBumpySphere(t), math3d.TransformIdentity())

	capture := func(tag string) clitintmask.MultiresResult {
		return runMultires(t, cage, "-target", high, "-levels", "3",
			"-save", filepath.Join(dir, tag+".multires.json"),
			"-o", filepath.Join(dir, tag+".glb"),
			"-vdm", filepath.Join(dir, tag+".exr"), "-vdm-size", "256")
	}
	doc := capture("a")
	if doc.Levels != 3 || doc.Level != 3 || doc.Capture == nil || len(doc.Capture.Levels) != 3 || doc.Mesh == nil || doc.Mesh.Triangles != 12*64 {
		t.Fatalf("unexpected result %+v", doc)
	}
	if l := doc.Capture.Levels[2]; l.MaxError > 1e-5 || l.MeanTargetError > 0.02 {
		t.Errorf("level 3 lies up to %g from the target, which lies %g from it on average", l.MaxError, l.MeanTargetError)
	}
	if doc.VDM == nil || doc.VDM.MaxRoundTripError > 0.02*doc.VDM.MaxDisplacement {
		t.Fatalf("vector displacement map %+v", doc.VDM)
	}

	// The same inputs write the same layer, map and mesh.
	again := capture("b")
	for _, ext := range []string{".multires.json", ".exr", ".glb"} {
		if !bytes.Equal(readBytes(t, filepath.Join(dir, "a"+ext)), readBytes(t, filepath.Join(dir, "b"+ext))) {
			t.Errorf("two captures wrote different %s files", ext)
		}
	}
	if again.Capture.Levels[2] != doc.Capture.Levels[2] {
		t.Errorf("two captures reported %+v and %+v", doc.Capture.Levels[2], again.Capture.Levels[2])
	}

	// The cage and the layer file alone rebuild the captured level byte for byte.
	rebuilt := filepath.Join(dir, "rebuilt.glb")
	runMultires(t, cage, "-layer", doc.Layer, "-o", rebuilt)
	if !bytes.Equal(readBytes(t, rebuilt), readBytes(t, doc.File)) {
		t.Error("the level rebuilt from the layer file differs from the captured level")
	}
	// A posed copy of the cage in a file of another name takes the layer too.
	posed := multiresCube(0.8)
	turn := math3d.RotateY(0.7)
	for i, p := range posed.Positions {
		posed.Positions[i] = turn.TransformPoint(p)
		posed.Normals[i] = turn.TransformPoint(posed.Normals[i])
	}
	posedCage := filepath.Join(dir, "posed.glb")
	clitest2.WriteTransformedTestGLB(t, posedCage, "posed", posed, math3d.TransformIdentity())
	if pd := runMultires(t, posedCage, "-layer", doc.Layer, "-o", filepath.Join(dir, "posed-out.glb")); pd.Mesh.Triangles != doc.Mesh.Triangles {
		t.Errorf("the posed cage rebuilt %d triangles, the cage %d", pd.Mesh.Triangles, doc.Mesh.Triangles)
	}
	lower := runMultires(t, cage, "-layer", doc.Layer, "-level", "1", "-o", filepath.Join(dir, "level1.glb"))
	if lower.Level != 1 || lower.Mesh.Triangles != 48 {
		t.Errorf("level 1 has %d triangles, want 48", lower.Mesh.Triangles)
	}

	// The vector displacement map rebuilds the level within the round trip error the bake reported.
	fromMap := filepath.Join(dir, "frommap.glb")
	runMultires(t, cage, "-from-vdm", doc.VDM.File, "-level", "3", "-o", fromMap)
	got, want := multiresPositions(t, fromMap), multiresPositions(t, doc.File)
	if len(got) != len(want) {
		t.Fatalf("the map rebuilt %d vertices, the layer %d", len(got), len(want))
	}
	far := 0.0
	for i := range got {
		far = max(far, float64(got[i].Sub(want[i]).Len()))
	}
	if far > doc.VDM.MaxRoundTripError+1e-5 {
		t.Errorf("the map rebuilt the level within %g, the bake reported %g", far, doc.VDM.MaxRoundTripError)
	}
}

func TestMultiresCLIUsage(t *testing.T) {
	for _, args := range [][]string{
		{"cage.glb"},
		{"cage.glb", "-target", "a.glb", "-layer", "b.json"},
		{"cage.glb", "-layer", "b.json", "-levels", "2"},
		{"cage.glb", "-from-vdm", "m.exr"},
		{"cage.glb", "-target", "a.glb", "-levels", "7"},
		{"cage.glb", "-target", "a.glb", "-vdm", "m.png"},
		{"cage.glb", "-target", "a.glb", "-vdm-size", "512"},
		{"cage.glb", "-target", "a.glb", "-vdm", "m.exr", "-vdm-size", "100"},
		{"cage.glb", "-target", "a.glb", "-levels", "2", "-level", "3"},
		{"cage.glb", "-target", "a.glb", "-vdm", "m.exr", "-level", "0"},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(append([]string{"multires"}, args...), nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("kiln multires %v: exit %d, want %d (usage); stderr: %s", args, code, clicore.ExitUsage, stderr.String())
		}
	}
}

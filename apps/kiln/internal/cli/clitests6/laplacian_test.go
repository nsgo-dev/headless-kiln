package clitests6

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climatops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// laplacianTestTube is an open tube along +Y, two metres tall, with its UV seam split at u = 1.
func laplacianTestTube() render3d.Mesh {
	const segs, rings = 12, 10
	var m render3d.Mesh
	for r := 0; r <= rings; r++ {
		v := float64(r) / rings
		for s := 0; s <= segs; s++ {
			u := float64(s) / segs
			th := 2 * math.Pi * u
			rad := 0.3 * (1 + 0.1*math.Sin(4*th))
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(rad * math.Cos(th)), Y: float32(2 * v), Z: float32(rad * math.Sin(th))})
			m.Normals = append(m.Normals, math3d.Vec3{X: float32(math.Cos(th)), Z: float32(math.Sin(th))})
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	for r := range uint32(rings) {
		for s := range uint32(segs) {
			a := r*(segs+1) + s
			c := a + segs + 1
			m.Indices = append(m.Indices, a, c, a+1, a+1, c, c+1)
		}
	}
	return m
}

func TestLaplacianCLIRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "tube.glb")
	src := laplacianTestTube()
	clitest2.WriteTransformedTestGLB(t, inPath, "tube", src, math3d.TransformIdentity())
	groups := filepath.Join(dir, "groups.modifiers.yaml")
	if err := os.WriteFile(groups, []byte("vertexGroups:\n  base: {type: box, min: [-1, -1, -1], max: [1, 0.25, 1]}\nmodifiers: []\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	outPath := filepath.Join(dir, "tube-bent.glb")
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"laplacian", inPath, "-groups", groups, "-anchor", "group:base", "-handle", "box:-1,1.75,-1,1,3,1",
		"-translate", "-0.5,-0.1,0", "-rotate", "z,40", "-scale", "1.1", "-repeat", "3", "-o", outPath, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln laplacian exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc climatops.LaplacianResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "laplacian" || doc.AnchorVertices != 24 || doc.HandleVertices != 24 || doc.FreeVertices == 0 || doc.Repeat != 3 || doc.MaxDisplacement < 0.3 {
		t.Fatalf("unexpected report: %+v", doc)
	}
	reloaded, ds, err := climesh.LoadMeshInput(outPath)
	if err != nil || len(ds) > 0 || reloaded == nil || reloaded.Built == nil {
		t.Fatalf("reload: err=%v ds=%v", err, ds)
	}
	m := reloaded.Built.Drawables[0].Parts[0].Mesh
	if len(m.Positions) != len(src.Positions) || len(m.UVs) != len(m.Positions) || len(m.Normals) != len(m.Positions) {
		t.Fatalf("lost attributes: pos=%d uv=%d nrm=%d", len(m.Positions), len(m.UVs), len(m.Normals))
	}
	for i, p := range src.Positions {
		if p.Y <= 0.25 && m.Positions[i].Sub(p).Len() > 1e-6 {
			t.Fatalf("anchor vertex %d moved from %v to %v", i, p, m.Positions[i])
		}
	}

	stdout.Reset()
	code = cliassetgraph.Run([]string{"laplacian", inPath, "-anchor", "box:-1,-1,-1,1,0.25,1", "-handle", "sphere:0,2,0,0.5", "-translate", "0,0,0.2", "-o", filepath.Join(dir, "t.obj")}, nil, &stdout, &stderr)
	if code != clicore.ExitOK || !strings.Contains(stdout.String(), "anchors=24") {
		t.Fatalf("text run exit=%d stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
}

func TestLaplacianCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "tube.glb")
	clitest2.WriteTransformedTestGLB(t, inPath, "tube", laplacianTestTube(), math3d.TransformIdentity())
	anchor := "box:-1,-1,-1,1,0.25,1"
	handle := "box:-1,1.75,-1,1,3,1"
	usage := [][]string{
		{"laplacian"},
		{"laplacian", inPath, "-handle", handle},
		{"laplacian", inPath, "-anchor", anchor},
		{"laplacian", inPath, "-anchor", anchor, "-handle", ""},
		{"laplacian", inPath, "-anchor", anchor, "-handle", "base"},
		{"laplacian", inPath, "-anchor", "box:-1,-1,-1..1,0.25,1", "-handle", handle},
		{"laplacian", inPath, "-anchor", anchor, "-handle", "cone:1,2"},
		{"laplacian", inPath, "-anchor", "box:1,1,1,0,0,0", "-handle", handle},
		{"laplacian", inPath, "-anchor", anchor, "-handle", "sphere:0,2,0"},
		{"laplacian", inPath, "-anchor", anchor, "-handle", handle, "-rotate", "w,30"},
		{"laplacian", inPath, "-anchor", anchor, "-handle", handle, "-scale", "0"},
		{"laplacian", inPath, "-anchor", anchor, "-handle", handle, "-repeat", "51"},
		{"laplacian", inPath, "-anchor", anchor, "-handle", handle, "-translate", "1,2"},
		{"laplacian", inPath, "-anchor", anchor, "-handle", handle, "-o", "x.png"},
	}
	for _, argv := range usage {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(argv, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("Run(%q) = %d, want ExitUsage; stderr=%s", argv, code, stderr.String())
		}
	}

	// A handle that selects no vertex is a failure of this mesh, not a usage error.
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"laplacian", inPath, "-anchor", anchor, "-handle", "box:5,5,5,6,6,6", "-o", filepath.Join(dir, "x.glb"), "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitFailed {
		t.Fatalf("empty handle selection exit=%d, want ExitFailed; stdout=%s", code, stdout.String())
	}
	var doc clicore.JSONResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil || doc.OK || !strings.Contains(doc.Error, "handle") {
		t.Fatalf("unexpected failure envelope: %+v (%v)", doc, err)
	}
}

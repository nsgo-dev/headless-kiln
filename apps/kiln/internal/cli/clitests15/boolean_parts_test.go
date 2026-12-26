package clitests15

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

func runBoolean(t *testing.T, args ...string) (int, cliassemble2.BooleanResult) {
	t.Helper()
	code, stdout, _ := clitest1.RunCapture(t, slices.Concat([]string{"boolean"}, args, []string{"-json"})...)
	var doc cliassemble2.BooleanResult
	clitest1.DecodeOne(t, stdout, &doc)
	return code, doc
}

// box is a closed box of the given size centred at c.
func box(t *testing.T, x, y, z float64, c cadcore.Vec3) *cadcore.PolyMesh {
	t.Helper()
	m, err := cadcore.Box(x, y, z)
	if err != nil {
		t.Fatal(err)
	}
	m.Transform(cadcore.Mat4Translate(c))
	return m
}

// TestBooleanTouchingParts computes with models that are no single solid because their parts share an edge or a face: the volumes are those of the parts, and what is left out is said.
func TestBooleanTouchingParts(t *testing.T) {
	t.Chdir(t.TempDir())
	// Two unit boxes meeting at the edge x = z = 0.5, where four faces meet.
	edge := box(t, 1, 1, 1, cadcore.Vec3{})
	edge.Merge(box(t, 1, 1, 1, cadcore.Vec3{X: 1, Z: 1}))
	clitest1.WriteCADPolyGLB(t, "edge.glb", "edge", edge)
	clitest1.WriteCADPolyGLB(t, "bar.glb", "bar", box(t, 4, 0.5, 0.5, cadcore.Vec3{}))
	for _, tc := range []struct {
		op     string
		shells int
		volume float64
	}{
		// The bar runs through the first box only and touches the second at z = 0.5 not at all.
		{"difference", 2, 2 - 0.25},
		{"intersect", 1, 0.25},
	} {
		code, doc := runBoolean(t, "edge.glb", "bar.glb", "-op", tc.op, "-o", tc.op+".glb")
		if code != clicore.ExitOK || !doc.Watertight || doc.Shells != tc.shells || math.Abs(doc.ResultVolume-tc.volume) > 1e-4 {
			t.Errorf("%s: exit %d, %s, %+v; want %d shells of %v m3", tc.op, code, doc.Error, doc.MeshBooleanReport, tc.shells, tc.volume)
		}
	}
	code, doc := runBoolean(t, "edge.glb", "bar.glb", "-repair=false", "-o", "whole.glb")
	if code != clicore.ExitFailed || !strings.Contains(doc.Error, "leave out -repair=false") {
		t.Errorf("-repair=false: exit %d, %q; want an error that says what to do", code, doc.Error)
	}
}

// TestBooleanGeneratedProps cuts the props kiln makes itself, whose planks, hoops and panels touch or overlap: each gives a result, and a surface that is left out is a warning.
func TestBooleanGeneratedProps(t *testing.T) {
	t.Chdir(t.TempDir())
	clitest1.WriteCADPolyGLB(t, "bar.glb", "bar", box(t, 0.2, 0.2, 4, cadcore.Vec3{}))
	if code, _, stderr := clitest1.RunCapture(t, "modular", "-o", "kit"); code != clicore.ExitOK {
		t.Fatalf("modular: exit %d, %s", code, stderr)
	}
	props := map[string]string{"wall": "kit/wall.glb"}
	for _, kind := range []string{"crate", "chest", "door", "barrel"} {
		props[kind] = kind + ".glb"
		if code, _, stderr := clitest1.RunCapture(t, "gen", "mesh", kind, "-o", props[kind]); code != clicore.ExitOK {
			t.Fatalf("gen mesh %s: exit %d, %s", kind, code, stderr)
		}
	}
	for kind, path := range props {
		code, doc := runBoolean(t, path, "bar.glb", "-offset", "0,0.4,0", "-o", "cut-"+kind+".glb")
		if code != clicore.ExitOK || doc.CutFaceTriangles == 0 {
			t.Errorf("%s: exit %d, %s, %+v; want a hole through it", kind, code, doc.Error, doc.MeshBooleanReport)
			continue
		}
		warned := slices.ContainsFunc(doc.Diagnostics, func(d diag.Diagnostic) bool { return d.Code == diag.CodeBooleanSurfaceDropped })
		if warned != (doc.OpenSurfacesLost > 0) {
			t.Errorf("%s: %d surfaces lost, diagnostics %+v", kind, doc.OpenSurfacesLost, doc.Diagnostics)
		}
	}
}

// TestBooleanLosesFlatCard cuts a box with a flat card on it: the card has no volume, so the cutter that meets it leaves it out with a warning, and one that does not keeps it.
func TestBooleanLosesFlatCard(t *testing.T) {
	t.Chdir(t.TempDir())
	m := box(t, 1, 1, 1, cadcore.Vec3{})
	card := cadcore.NewPolyMesh()
	var ids []int
	for _, v := range []cadcore.Vec3{{X: 0.6, Y: -0.2, Z: -0.2}, {X: 0.6, Y: 0.2, Z: -0.2}, {X: 0.6, Y: 0.2, Z: 0.2}, {X: 0.6, Y: -0.2, Z: 0.2}} {
		ids = append(ids, card.AddVert(v))
	}
	card.AddFace(ids, "", false)
	m.Merge(card)
	clitest1.WriteCADPolyGLB(t, "carded.glb", "carded", m)
	clitest1.WriteCADPolyGLB(t, "bar.glb", "bar", box(t, 4, 0.1, 0.1, cadcore.Vec3{}))
	for offset, lost := range map[string]int{"0,0,0": 1, "0,0.4,0": 0} {
		code, doc := runBoolean(t, "carded.glb", "bar.glb", "-offset", offset, "-o", "cut.glb")
		if code != clicore.ExitOK || doc.OpenSurfacesLost != lost || len(doc.Diagnostics) != lost {
			t.Errorf("bar at %s: exit %d, %s, %+v, %+v; want %d surface left out", offset, code, doc.Error, doc.MeshBooleanReport, doc.Diagnostics, lost)
		}
	}
}

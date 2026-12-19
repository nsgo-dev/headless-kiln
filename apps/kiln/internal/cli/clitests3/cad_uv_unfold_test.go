package clitests3

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// curvedCAD has a curved part of each kind whose planar UV charts the projection squeezes toward their rims.
const curvedCAD = `version: 1
name: curved
units: mm
parts:
  - name: cyl
    primitive: cylinder
    radius: 20
    height: 60
    segments: 48
  - name: ball
    primitive: sphere
    radius: 20
    segments: 32
    rings: 16
    move: [80, 0, 0]
  - name: ring
    primitive: torus
    majorRadius: 25
    minorRadius: 6
    majorSegments: 48
    minorSegments: 16
    move: [160, 0, 0]
`

// uvDensities returns the UV length per unit of surface length of every triangle of the drawable, sorted.
func uvDensities(t *testing.T, sc *sceneclothedit1.Scene, object string) []float64 {
	t.Helper()
	var ds []float64
	for _, d := range sc.Built.Drawables {
		if d.Object != object {
			continue
		}
		for _, p := range d.Parts {
			m := p.Mesh
			for i := 0; i+2 < len(m.Indices); i += 3 {
				a, b, c := m.Indices[i], m.Indices[i+1], m.Indices[i+2]
				w := 0.5 * float64(m.Positions[b].Sub(m.Positions[a]).Cross(m.Positions[c].Sub(m.Positions[a])).Len())
				ua, ub, uc := m.UVs[a], m.UVs[b], m.UVs[c]
				uv := 0.5 * math.Abs(float64((ub.X-ua.X)*(uc.Y-ua.Y)-(ub.Y-ua.Y)*(uc.X-ua.X)))
				if w > 1e-12 {
					ds = append(ds, math.Sqrt(uv/w))
				}
			}
		}
	}
	if len(ds) == 0 {
		t.Fatalf("%s has no UV triangles", object)
	}
	slices.Sort(ds)
	return ds
}

// TestCADUnwrapUnfoldsCurvedParts checks that kiln cad's UVs give a cylinder, a sphere and a torus one texel density across their surface, where planar charts vary it by about a fifth, and never leave the worst-resolved part of the surface fewer texels than planar charts do.
func TestCADUnwrapUnfoldsCurvedParts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "curved.cad.yaml")
	if err := os.WriteFile(path, []byte(curvedCAD), 0o644); err != nil {
		t.Fatal(err)
	}
	build := func(unfold bool) *sceneclothedit1.Scene {
		sc, _, ds, err := clicore.CompileCADFile(path, clicore.CadOverrides{})
		if err != nil || sc == nil {
			t.Fatalf("compile: %v %+v", err, ds)
		}
		if _, err := scenemeshops.ApplyMeshModifiers(sc.Built, scenemesh.MeshProcessOptions{UnwrapUV: true, UnwrapAtlasSize: scenemesh.DefaultUVSize, UnwrapAtlasMax: scenemesh.MaxCADUVSize, UnwrapUnfold: unfold}); err != nil {
			t.Fatal(err)
		}
		return sc
	}
	planar, unfolded := build(false), build(true)
	p5 := func(ds []float64) float64 { return ds[len(ds)/20] }
	p95 := func(ds []float64) float64 { return ds[len(ds)*19/20] }
	for _, object := range []string{"cyl", "ball", "ring"} {
		before, after := uvDensities(t, planar, object), uvDensities(t, unfolded, object)
		if spread := p95(after) / p5(after); spread > 1.06 {
			t.Errorf("%s: unfolded texel density varies %.3fx between the 5th and 95th percentile, want at most 1.06x", object, spread)
		}
		if spread := p95(before) / p5(before); spread < 1.1 {
			t.Errorf("%s: planar texel density varies only %.3fx; the test no longer shows what unfolding fixes", object, spread)
		}
		if p5(after) < p5(before) {
			t.Errorf("%s: unfolded 5th-percentile texel density %.4g is below the planar %.4g", object, p5(after), p5(before))
		}
	}
}

// TestLoadAssetCADUVsMatchCLI checks that pkg/kiln.LoadAsset gives a CAD file the UVs kiln cad writes into its .glb: every part has them, laid out the same.
func TestLoadAssetCADUVsMatchCLI(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("curved.cad.yaml", []byte(curvedCAD), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out, errOut := clitest1.RunCapture(t, "cad", "curved.cad.yaml", "-o", "curved.glb"); code != clicore.ExitOK {
		t.Fatalf("cad: exit %d\n%s\n%s", code, out, errOut)
	}
	shipped := clitest2.LoadRestScene(t, "curved.glb")
	lib, ds, err := kiln.LoadAsset("curved.cad.yaml", kiln.AssetOptions{})
	if err != nil || kiln.HasErrors(ds) {
		t.Fatalf("LoadAsset: %v %+v", err, ds)
	}
	// Both hold one drawable per part in file order; the .glb names them all after the scene object that loads it.
	uvArea := func(b *scenemodel.Built) []float64 {
		var out []float64
		for _, d := range b.Drawables {
			area := 0.0
			for _, p := range d.Parts {
				m := p.Mesh
				if len(m.UVs) != len(m.Positions) {
					t.Fatalf("%s: a part of %d vertices has %d UVs", d.Object, len(m.Positions), len(m.UVs))
				}
				for i := 0; i+2 < len(m.Indices); i += 3 {
					a, b, c := m.UVs[m.Indices[i]], m.UVs[m.Indices[i+1]], m.UVs[m.Indices[i+2]]
					area += 0.5 * math.Abs(float64((b.X-a.X)*(c.Y-a.Y)-(b.Y-a.Y)*(c.X-a.X)))
				}
			}
			out = append(out, area)
		}
		return out
	}
	want, got := uvArea(shipped.Built), uvArea(lib.Built())
	if len(want) != 3 || len(got) != 3 {
		t.Fatalf("kiln cad wrote %d parts and LoadAsset built %d, want 3", len(want), len(got))
	}
	for i, object := range []string{"cyl", "ball", "ring"} {
		if math.Abs(want[i]-got[i]) > 1e-4 || want[i] == 0 {
			t.Errorf("%s: LoadAsset's UVs cover %.4f of the square, kiln cad's %.4f", object, got[i], want[i])
		}
	}
}

// TestCheckCADBudgetSeesShippedUVs checks that pkg/kiln.Check holds a CAD file to a budget with the UVs and vertices kiln cad ships, as kiln check -budget does.
func TestCheckCADBudgetSeesShippedUVs(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("curved.cad.yaml", []byte(curvedCAD), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, _ := clitest1.RunCapture(t, "check", "curved.cad.yaml", "-require-uv", "-max-verts", "1", "-json", "-no-cache")
	var r clicore.JSONResult
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	res, err := kiln.Check(context.Background(), "curved.cad.yaml", kiln.CheckOptions{Budget: kiln.BudgetOptions{RequireUV: true, MaxVertices: 1}})
	if err != nil {
		t.Fatal(err)
	}
	msgs := func(codes []string, messages []string) []string {
		var out []string
		for i, c := range codes {
			if c == string(diag.CodeBudgetExceeded) || c == string(diag.CodeAssetMissingUV) {
				out = append(out, c+": "+messages[i])
			}
		}
		slices.Sort(out)
		return out
	}
	var cliCodes, cliMsgs, libCodes, libMsgs []string
	for _, d := range r.Diagnostics {
		cliCodes, cliMsgs = append(cliCodes, string(d.Code)), append(cliMsgs, d.Message)
	}
	for _, d := range res.Diagnostics {
		libCodes, libMsgs = append(libCodes, d.Code), append(libMsgs, d.Message)
	}
	want, got := msgs(cliCodes, cliMsgs), msgs(libCodes, libMsgs)
	if code == clicore.ExitOK || len(want) == 0 || !slices.Equal(want, got) {
		t.Errorf("kiln check -budget (exit %d) found %q, kiln.Check %q", code, want, got)
	}
}

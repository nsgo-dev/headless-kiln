package cadcompile

import (
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

func TestCADSilhouetteAndPartAttribution(t *testing.T) {
	src := `version: 1
name: two_part
units: m
parts:
  - name: base
    primitive: box
    size: [1.0, 0.4, 0.6]
    move: [0, 0.2, 0]
  - name: tower
    primitive: box
    size: [0.4, 0.6, 0.4]
    move: [0, 0.7, 0]
`
	doc, ds := cadcore.Parse("two_part.cad.yaml", []byte(src))
	if len(ds) > 0 {
		t.Fatalf("parse: %v", ds)
	}
	asm, ds := Compile(doc)
	if len(ds) > 0 {
		t.Fatalf("compile: %v", ds)
	}

	// Front orthographic camera: +Z looking at origin, 100x100 px, 0.02 m/px, origin at pixel (50, 90).
	const w, h = 100, 100
	const mpp = 0.02
	cam := scene3d.NewOrthographicCamera(math3d.Vec3{X: 0, Y: 0.8, Z: 5}, float32(h)*mpp, float32(w)/float32(h), 0.05, 20)
	cam.LookAt(math3d.Vec3{X: 0, Y: 0.8, Z: 0}, math3d.Vec3{X: 0, Y: 1, Z: 0})

	bits, depth, partIdx := asm.Silhouette(cam, w, h)
	count := 0
	baseHits, towerHits := 0, 0
	for i, hit := range bits {
		if !hit {
			if !math.IsNaN(depth[i]) || partIdx[i] != -1 {
				t.Fatalf("pixel %d background has depth=%v partIdx=%d", i, depth[i], partIdx[i])
			}
			continue
		}
		count++
		if math.IsNaN(depth[i]) || depth[i] <= 0 {
			t.Fatalf("pixel %d hit has bad depth=%v", i, depth[i])
		}
		switch asm.Parts[partIdx[i]].Name {
		case "base":
			baseHits++
		case "tower":
			towerHits++
		default:
			t.Fatalf("unexpected part %q", asm.Parts[partIdx[i]].Name)
		}
	}
	// Expected area: base 1.0*0.4 = 0.4 m^2 (1000 px), tower 0.4*0.6 = 0.24 m^2 (600 px).
	if math.Abs(float64(baseHits-1000)) > 40 {
		t.Errorf("baseHits = %d, want ~1000", baseHits)
	}
	if math.Abs(float64(towerHits-600)) > 40 {
		t.Errorf("towerHits = %d, want ~600", towerHits)
	}
	if count != baseHits+towerHits {
		t.Errorf("count %d != %d + %d", count, baseHits, towerHits)
	}
}

func TestResolveCADParamsAndSplice(t *testing.T) {
	src := `# Header comment
version: 1
name: bracket
units: mm
params:
  width: 100   # inline width comment
  height: 50
  derived: width * 0.5
parts:
  - name: body
    primitive: box
    size: [width, height, 40]
    move: [0, 25, 0] # move comment
`
	raw := []byte(src)
	doc, ds := cadcore.Parse("bracket.cad.yaml", raw)
	if len(ds) > 0 {
		t.Fatalf("parse: %v", ds)
	}

	// Resolve params.width and shorthand width -> same canonical path.
	p1, err := ResolveCADParams(doc, raw, "params.width")
	if err != nil {
		t.Fatalf("ResolveCADParams(params.width): %v", err)
	}
	p2, err := ResolveCADParams(doc, raw, "width")
	if err != nil {
		t.Fatalf("ResolveCADParams(width): %v", err)
	}
	if len(p1) != 1 || len(p2) != 1 || p1[0].Path != "params.width" || p2[0].Path != "params.width" || p1[0].Line != 6 {
		t.Fatalf("got p1=%+v p2=%+v", p1, p2)
	}

	// Resolve part field by name and component.
	pMove, err := ResolveCADParams(doc, raw, "parts[body].move[1]")
	if err != nil {
		t.Fatalf("ResolveCADParams(parts[body].move[1]): %v", err)
	}
	if len(pMove) != 1 || pMove[0].Get(doc) != 25 || pMove[0].Line != 13 {
		t.Fatalf("got pMove=%+v", pMove)
	}

	// Expression-only param must be refused with line info.
	if _, err := ResolveCADParams(doc, raw, "params.derived"); err == nil || !strings.Contains(err.Error(), "line 8") {
		t.Errorf("expected line-accurate error for expression param, got %v", err)
	}
	// Expression inside part size[0] must be refused.
	if _, err := ResolveCADParams(doc, raw, "parts[0].size[0]"); err == nil || !strings.Contains(err.Error(), "line 12") {
		t.Errorf("expected line-accurate error for expression size[0], got %v", err)
	}
	// Unknown param must be refused.
	if _, err := ResolveCADParams(doc, raw, "params.nope"); err == nil {
		t.Errorf("expected error for unknown param")
	}

	// Splice width and move[1] and verify comments and expressions survive.
	params := []CADParam{p1[0], pMove[0]}
	spliced, err := SpliceCADNumbers("bracket.cad.yaml", raw, params, []float64{125.5, 30})
	if err != nil {
		t.Fatalf("SpliceCADNumbers: %v", err)
	}
	outStr := string(spliced)
	for _, want := range []string{
		"# Header comment",
		"width: 125.5   # inline width comment",
		"height: 50",
		"derived: width * 0.5",
		"move: [0, 30, 0] # move comment",
	} {
		if !strings.Contains(outStr, want) {
			t.Errorf("spliced output missing %q:\n%s", want, outStr)
		}
	}
	reparsed, ds := cadcore.Parse("bracket.cad.yaml", spliced)
	if len(ds) > 0 {
		t.Fatalf("reparse: %v", ds)
	}
	if _, ds := Compile(reparsed); len(ds) > 0 {
		t.Fatalf("recompile: %v", ds)
	}
}

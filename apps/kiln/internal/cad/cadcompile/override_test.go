package cadcompile

import (
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

const overrideSrc = `version: 1
units: mm
params:
  len: 20
  half: len / 2
parts:
  - name: bolt
    primitive: box
    size: [4, len, 4]
    pos: [0, half, 0]
`

func TestOverrideParams(t *testing.T) {
	compile := func(values map[string]float64) *CompiledAssembly {
		t.Helper()
		doc, ds := cadcore.Parse("bolt.cad.yaml", []byte(overrideSrc))
		if len(ds) > 0 {
			t.Fatalf("parse: %v", ds)
		}
		if ds := cadcore.OverrideParams(doc, values, "bolt.cad.yaml", ""); len(ds) > 0 {
			t.Fatalf("override: %v", ds)
		}
		asm, ds := Compile(doc)
		if diag.HasErrors(ds) {
			t.Fatalf("compile: %v", ds)
		}
		return asm
	}
	base := compile(nil)
	long := compile(map[string]float64{"len": 40})
	height := func(a *CompiledAssembly) float64 { return a.Bounds.Max.Y - a.Bounds.Min.Y }
	if got := height(base); math.Abs(got-0.020) > 1e-9 {
		t.Fatalf("default height %v m, want 0.020", got)
	}
	if got := height(long); math.Abs(got-0.040) > 1e-9 {
		t.Fatalf("len=40 height %v m, want 0.040", got)
	}
	// half is computed from len, so the override reaches it: the bolt still starts at y=0.
	if got := long.Bounds.Min.Y; math.Abs(got) > 1e-9 {
		t.Fatalf("len=40 min y %v, want 0 (dependent param half not recomputed)", got)
	}
}

func TestOverrideParamsUnknown(t *testing.T) {
	doc, _ := cadcore.Parse("bolt.cad.yaml", []byte(overrideSrc))
	ds := cadcore.OverrideParams(doc, map[string]float64{"lenght": 40, "dia": 3}, "bolts.assembly.yaml", "parts[1].params")
	if len(ds) != 2 {
		t.Fatalf("got %d diagnostics, want 2: %v", len(ds), ds)
	}
	d := ds[0]
	if d.Severity != diag.Error || d.Code != diag.CodeSchema || d.File != "bolts.assembly.yaml" || d.Field != "parts[1].params.dia" {
		t.Fatalf("diagnostic %+v", d)
	}
	if !strings.Contains(ds[1].Message, `"lenght"`) || !strings.Contains(ds[1].Fix, "len, half") {
		t.Fatalf("diagnostic %+v should name lenght and list the declared params", ds[1])
	}
}

package clitests7

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hpinc/go3mf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

const bracketCAD = `version: 1
name: bracket
units: mm
materials:
  steel:
    color: '#8e99a4'
  brass:
    color: '#c9a24b'
parts:
  - name: base
    material: steel
    primitive: box
    size: [80, 8, 50]
  - name: hub
    material: brass
    primitive: pipe
    outerRadius: 14
    innerRadius: 7
    height: 14
    on: base
`

// TestCADSolidFormats writes a millimetre CAD file to .3mf and .step: each keeps the declared unit, one object or product per part named after it, and the same bytes on every run.
func TestCADSolidFormats(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "bracket.cad.yaml")
	clitest2.WriteFile(t, in, bracketCAD)
	for _, ext := range []string{".3mf", ".step", ".stp"} {
		out := filepath.Join(dir, "bracket"+ext)
		var first []byte
		for run := range 2 {
			code, stdout, stderr := clitest1.RunCapture(t, "cad", in, "-o", out, "-json")
			if code != clicore.ExitOK {
				t.Fatalf("kiln cad -o %s: exit %d\n%s\n%s", ext, code, stdout, stderr)
			}
			var r clicore.CadResult
			clitest1.DecodeOne(t, stdout, &r)
			wantFormat := strings.TrimPrefix(ext, ".")
			if ext == ".stp" {
				wantFormat = "step"
			}
			if r.Format != wantFormat || r.File != out {
				t.Fatalf("result format %q file %q, want %q %q", r.Format, r.File, wantFormat, out)
			}
			data, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			if run == 0 {
				first = data
			} else if !bytes.Equal(first, data) {
				t.Fatalf("%s output is not deterministic", ext)
			}
		}
		if ext == ".3mf" {
			var m go3mf.Model
			if err := go3mf.NewDecoder(bytes.NewReader(first), int64(len(first))).Decode(&m); err != nil {
				t.Fatal(err)
			}
			if m.Units != go3mf.UnitMillimeter || len(m.Resources.Objects) != 2 || m.Resources.Objects[0].Name != "base" || m.Resources.Objects[1].Name != "hub" {
				t.Errorf("3mf: units %v, objects %d", m.Units, len(m.Resources.Objects))
			}
			bm := m.Resources.Assets[0].(*go3mf.BaseMaterials)
			if len(bm.Materials) != 2 || bm.Materials[0].Name != "steel" || bm.Materials[0].Color.R != 0x8e || bm.Materials[1].Name != "brass" {
				t.Errorf("3mf base materials = %+v, want steel #8e99a4 and brass", bm.Materials)
			}
			continue
		}
		s := string(first)
		for _, want := range []string{"SI_UNIT(.MILLI.,.METRE.)", "PRODUCT('base','base'", "PRODUCT('hub','hub'", "COLOUR_RGB('steel',"} {
			if !strings.Contains(s, want) {
				t.Errorf("%s lacks %s", ext, want)
			}
		}
		// The hub's pipe walls are exact cylinders, and both parts are components of the bracket.
		if n := strings.Count(s, "CYLINDRICAL_SURFACE("); n != 2 {
			t.Errorf("%s has %d cylindrical surfaces, want the hub's 2", ext, n)
		}
		if n := strings.Count(s, "NEXT_ASSEMBLY_USAGE_OCCURRENCE("); n != 2 {
			t.Errorf("%s has %d assembly occurrences, want 2", ext, n)
		}
	}
	// A mesh without CAD history gets its cylinders back from feature recognition.
	glb := filepath.Join(dir, "bracket.glb")
	if code, stdout, stderr := clitest1.RunCapture(t, "cad", in, "-o", glb); code != clicore.ExitOK {
		t.Fatalf("kiln cad -o bracket.glb: exit %d\n%s\n%s", code, stdout, stderr)
	}
	out := filepath.Join(dir, "imported.step")
	if code, stdout, stderr := clitest1.RunCapture(t, "mesh", glb, "-o", out); code != clicore.ExitOK {
		t.Fatalf("kiln mesh -o imported.step: exit %d\n%s\n%s", code, stdout, stderr)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(data), "CYLINDRICAL_SURFACE("); n != 2 {
		t.Errorf("imported mesh has %d cylindrical surfaces, want the hub's 2", n)
	}
}

// TestSolidFormatsOnOpenMesh checks that an open mesh is refused as .step with export-not-solid naming its open edges and written as .3mf with the same finding as a warning.
func TestSolidFormatsOnOpenMesh(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "open.obj")
	clitest2.WriteFile(t, in, "o lid\nv 0 0 0\nv 1 0 0\nv 1 1 0\nv 0 1 0\nv 0 0 1\nv 1 0 1\nv 1 1 1\nv 0 1 1\n"+
		"f 1 3 2\nf 1 4 3\nf 5 6 7\nf 5 7 8\nf 1 2 6\nf 1 6 5\nf 2 3 7\nf 2 7 6\nf 3 4 8\nf 3 8 7\n")

	step := filepath.Join(dir, "open.step")
	code, stdout, _ := clitest1.RunCapture(t, "mesh", in, "-o", step, "-json")
	if code != clicore.ExitFailed {
		t.Fatalf("kiln mesh -o open.step: exit %d, want %d\n%s", code, clicore.ExitFailed, stdout)
	}
	var r climesh.MeshResult
	clitest1.DecodeOne(t, stdout, &r)
	found := false
	for _, d := range r.Diagnostics {
		if d.Code == diag.CodeExportNotSolid {
			found = d.Severity == diag.Error && strings.Contains(d.Message, "4 open (boundary) edges; first at (0, 0, 0)-(0, 1, 0)")
		}
	}
	if !found {
		t.Errorf("diagnostics = %+v, want an export-not-solid error naming the open edges", r.Diagnostics)
	}
	if _, err := os.Stat(step); !os.IsNotExist(err) {
		t.Errorf("refused .step was written (stat err %v)", err)
	}

	tmf := filepath.Join(dir, "open.3mf")
	code, stdout, _ = clitest1.RunCapture(t, "mesh", in, "-o", tmf, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln mesh -o open.3mf: exit %d\n%s", code, stdout)
	}
	r = climesh.MeshResult{}
	clitest1.DecodeOne(t, stdout, &r)
	if len(r.Diagnostics) != 1 || r.Diagnostics[0].Code != diag.CodeExportNotSolid || r.Diagnostics[0].Severity != diag.Warning {
		t.Errorf("diagnostics = %+v, want one export-not-solid warning", r.Diagnostics)
	}
}

// TestSolidFormatsFromScenesAndAssemblies writes a scene to .step with kiln export and checks that kiln assemble refuses -scene beside a non-.glb output.
func TestSolidFormatsFromScenesAndAssemblies(t *testing.T) {
	dir := t.TempDir()
	scenePath := filepath.Join(dir, "two.scene.yaml")
	clitest2.WriteFile(t, scenePath, `version: 4
name: Two
layers:
  - name: main
    objects:
      - id: a
        mesh: box
      - id: b
        x: 2
        mesh: box
`)
	out := filepath.Join(dir, "two.step")
	code, stdout, stderr := clitest1.RunCapture(t, "export", scenePath, "-o", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln export -o two.step: exit %d\n%s\n%s", code, stdout, stderr)
	}
	var r clibakemaps.ExportResult
	clitest1.DecodeOne(t, stdout, &r)
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if r.Format != "step" || r.Triangles != 24 || strings.Count(string(data), "=ADVANCED_FACE(") != 12 || !strings.Contains(string(data), "SI_UNIT($,.METRE.)") {
		t.Errorf("export: format %q, %d triangles, %d faces; want step, 24 and 12 in metres", r.Format, r.Triangles, strings.Count(string(data), "=ADVANCED_FACE("))
	}

	asm := filepath.Join(dir, "x.assembly.yaml")
	clitest2.WriteFile(t, filepath.Join(dir, "bracket.cad.yaml"), bracketCAD)
	clitest2.WriteFile(t, asm, "version: 1\nname: x\nparts:\n  - id: bracket\n    cad: bracket.cad.yaml\n")
	code, _, stderr = clitest1.RunCapture(t, "assemble", asm, "-o", filepath.Join(dir, "x.step"), "-scene", filepath.Join(dir, "x.scene.yaml"))
	if code != clicore.ExitUsage || !strings.Contains(stderr, "-scene needs a .glb -o") {
		t.Errorf("assemble -scene with .step: exit %d, stderr %q", code, stderr)
	}
}

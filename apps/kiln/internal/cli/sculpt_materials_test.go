package cli

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

const beetleSculpt = `version: 1
name: beetle
resolution: 32
smoothness: 0.1
mirror: x
color: '#e0b090'
roughness: 0.6
materials:
  - name: shell
    color: '#2b2b30'
    roughness: 0.25
    metallic: 0.6
  - name: skin
primitives:
  - shape: sphere
    pos: [0, 0.35, 0.45]
    radius: 0.25
    material: skin
  - shape: ellipsoid
    pos: [0, 0.35, -0.1]
    radii: [0.35, 0.28, 0.45]
    material: shell
  - shape: capsule
    a: [0.3, 0.25, 0]
    b: [0.6, 0, 0]
    radius: 0.06
    color: '#c03020'
`

// TestSculptMultiMaterialOBJWatertight checks that a multi-material sculpt written as .obj, which carries no materials, is one mesh closed by vertex index (every vertex written once, every edge shared by two faces) rather than one vertex block per material with the seam vertices repeated, and that kiln still warns that the materials are dropped.
func TestSculptMultiMaterialOBJWatertight(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "beetle.sculpt.yaml")
	writeFile(t, in, beetleSculpt)
	out := filepath.Join(dir, "beetle.obj")
	code, st, stderr := runCapture(t, "sculpt", in, "-o", out, "-json")
	if code != ExitOK {
		t.Fatalf("kiln sculpt: exit %d, stdout=%s stderr=%s", code, st, stderr)
	}
	var sr sculptResult
	decodeOne(t, st, &sr)
	if len(sr.Materials) != 3 {
		t.Errorf("materials = %+v, want default, shell and skin", sr.Materials)
	}
	dropped := false
	for _, d := range sr.Diagnostics {
		dropped = dropped || (d.Code == diag.CodeExportAttributeDropped && strings.Contains(d.Message, "the materials default, shell, skin"))
	}
	if !dropped {
		t.Errorf("diagnostics = %+v, want an export-attribute-dropped warning naming the materials", sr.Diagnostics)
	}
	topo, ok := sr.Topology["beetle"]
	if !ok || !topo.Watertight {
		t.Fatalf("topology = %+v, want a watertight beetle", sr.Topology)
	}

	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	verts := 0
	edges := map[[2]int]int{}
	for line := range strings.SplitSeq(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		switch fields[0] {
		case "v":
			verts++
		case "f":
			ids := make([]int, len(fields)-1)
			for i, f := range fields[1:] {
				n, err := strconv.Atoi(strings.SplitN(f, "/", 2)[0])
				if err != nil {
					t.Fatalf("bad face line %q", line)
				}
				ids[i] = n
			}
			for i := range ids {
				a, b := ids[i], ids[(i+1)%len(ids)]
				edges[[2]int{min(a, b), max(a, b)}]++
			}
		}
	}
	if verts != topo.UniqueVertices {
		t.Errorf("the .obj writes %d vertices for %d unique positions, want each once", verts, topo.UniqueVertices)
	}
	open := 0
	for _, n := range edges {
		if n != 2 {
			open++
		}
	}
	if open != 0 {
		t.Errorf("%d of %d edges are not shared by exactly two faces by index, want 0", open, len(edges))
	}
}

// TestSculptReservedMaterialName checks that declaring a material named default, the name kiln reports for the document's own material, is an error diagnostic on its name and writes nothing, so -json and the .glb never show two materials named default.
func TestSculptReservedMaterialName(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "dflt.sculpt.yaml")
	writeFile(t, in, `version: 1
name: blob
smoothness: 0.1
color: '#ff0000'
materials:
  - name: default
    color: '#0000ff'
    roughness: 0.1
primitives:
  - shape: sphere
    pos: [-0.3, 0, 0]
    radius: 0.4
  - shape: sphere
    pos: [0.3, 0, 0]
    radius: 0.4
    material: default
`)
	out := filepath.Join(dir, "dflt.glb")
	code, st, _ := runCapture(t, "sculpt", in, "-o", out, "-json")
	if code == ExitOK {
		t.Fatalf("kiln sculpt accepted a material named default: %s", st)
	}
	var sr sculptResult
	decodeOne(t, st, &sr)
	if len(sr.Diagnostics) != 1 || sr.Diagnostics[0].Severity != diag.Error || !strings.Contains(sr.Diagnostics[0].Message, "materials[0].name") {
		t.Errorf("diagnostics = %+v, want one error on materials[0].name", sr.Diagnostics)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Errorf("%s was written (stat err %v), want nothing written", out, err)
	}
}

package meshn

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

// nodes runs kiln meshnodes with -json and returns its document.
func nodes(t *testing.T, args ...string) meshnodesResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(append([]string{"meshnodes", "-json"}, args...), nil, &stdout, &stderr)
	var doc meshnodesResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("%v\n%s%s", err, stdout.String(), stderr.String())
	}
	if doc.OK != (code == ExitOK) {
		t.Fatalf("exit %d, ok %v", code, doc.OK)
	}
	return doc
}

// The graph of the command's help runs as it is written there.
func TestMeshnodesExample(t *testing.T) {
	t.Chdir(t.TempDir())
	var graph []string
	for _, line := range strings.Split(meshnodesExample, "\n") {
		if l, ok := strings.CutPrefix(line, "  "); ok {
			graph = append(graph, l)
		}
	}
	if err := os.WriteFile("spikes.geonodes.yaml", []byte(strings.Join(graph, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "noticeboard", "-o", "ball.glb"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatal(stderr.String())
	}
	few := nodes(t, "spikes.geonodes.yaml", "ball.glb", "-o", "few.glb")
	many := nodes(t, "spikes.geonodes.yaml", "ball.glb", "-set", "density=160", "-o", "many.glb")
	if few.Error != "" || many.Error != "" || few.Instances == 0 || many.Instances < 2*few.Instances {
		t.Errorf("%d and with four times the density %d instances: %s%s", few.Instances, many.Instances, few.Error, many.Error)
	}
	// The file holds what the graph made.
	if err := os.WriteFile("same.geonodes.yaml", []byte("inputs: {model: geometry}\nnodes: {}\noutput: input.model\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if doc := nodes(t, "same.geonodes.yaml", "few.glb", "-o", "same.glb"); doc.Error != "" || doc.Triangles != few.Triangles {
		t.Errorf("%d triangles read back of %d: %s", doc.Triangles, few.Triangles, doc.Error)
	}
	if doc := nodes(t, "spikes.geonodes.yaml", "-o", "alone.glb"); doc.OK || !strings.Contains(doc.Error, "model") {
		t.Errorf("without the model: %q", doc.Error)
	}
	if doc := nodes(t, "spikes.geonodes.yaml", "ball.glb", "-set", "densty=1", "-o", "x.glb"); doc.OK || !strings.Contains(doc.Error, "densty") || !strings.Contains(doc.Error, "density") {
		t.Errorf("-set densty: %q", doc.Error)
	}
}

// -from writes the graph of a .blend file, which meshnodes runs again.
func TestMeshnodesFromBlend(t *testing.T) {
	src, err := filepath.Abs(filepath.Join("..", "..", "..", "formats", "blendgeo", "testdata", "mesh", "prim_b52.blend"))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	doc := nodes(t, "-from", src)
	if doc.OK || !strings.Contains(doc.Error, "-part: ") {
		t.Fatalf("a file with the graphs of many objects: %q", doc.Error)
	}
	_, list, _ := strings.Cut(doc.Error, "-part: ")
	name, _, _ := strings.Cut(list, ", ")
	if doc = nodes(t, "-from", src, "-part", name, "-o", "one.geonodes.yaml"); !doc.OK {
		t.Fatal(doc.Error)
	}
	if doc = nodes(t, "one.geonodes.yaml", "-o", "one.glb"); !doc.OK && !strings.Contains(doc.Error, "model") {
		t.Error(doc.Error)
	}
}

func TestMeshnodesCatalogue(t *testing.T) {
	if doc := nodes(t, "-nodes", "set position"); !strings.Contains(doc.Nodes, "Offset") || !strings.Contains(doc.Nodes, "Selection") {
		t.Errorf("set position: %q %q", doc.Nodes, doc.Error)
	}
	if doc := nodes(t, "-nodes", "distribute"); !strings.Contains(doc.Nodes, "Distribute Points on Faces: Mesh, ") {
		t.Errorf("distribute: %q %q", doc.Nodes, doc.Error)
	}
	if doc := nodes(t, "-nodes", "all"); strings.Count(doc.Nodes, ", ") < 200 {
		t.Errorf("all: %q", doc.Nodes)
	}
	if doc := nodes(t, "-nodes", "bogus"); doc.OK {
		t.Error("-nodes bogus worked")
	}
}

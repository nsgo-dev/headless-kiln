package cmdo

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/importsidecar"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
)

// blockFixture is the synthetic city block the osmcity engine tests use.
var blockFixture = filepath.Join("..", "..", "level", "osmcity", "testdata")

func runOsm(t *testing.T, args ...string) (int, OsmResult, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(append([]string{"osm", "-json"}, args...), strings.NewReader(""), &stdout, &stderr)
	var doc OsmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("osm %v: %v\n%s\n%s", args, err, stdout.String(), stderr.String())
	}
	return code, doc, stderr.String()
}

func TestOsmCLI(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "city", "block.scene.yaml")
	code, doc, stderr := runOsm(t, filepath.Join(blockFixture, "block.osm"), "-o", out)
	if code != ExitOK || !doc.OK {
		t.Fatalf("exit %d %s\n%s", code, doc.Error, stderr)
	}
	if doc.Scene != out || doc.Format != "osm-xml" || doc.Report == nil || doc.Report.Counts.Buildings != 4 || doc.Report.Counts.Roads != 3 {
		t.Fatalf("doc %+v", doc)
	}
	roles := map[string]int{}
	for _, f := range doc.Files {
		roles[f.Role]++
		info, err := os.Stat(f.Path)
		if err != nil || int(info.Size()) != f.Bytes {
			t.Fatalf("%s: %v (%d bytes reported)", f.Path, err, f.Bytes)
		}
		// Every file carries OpenStreetMap's credit in its import sidecar.
		side, err := importsidecar.Read(f.Path)
		if err != nil || side == nil || side.Credit == nil || f.Credit != importsidecar.Path(f.Path) {
			t.Fatalf("%s: sidecar %+v %v", f.Path, side, err)
		}
		if c := side.Credit; c.License != "ODbL-1.0" || c.Author != "OpenStreetMap contributors" || !strings.Contains(c.Notice, "© OpenStreetMap contributors") || !strings.Contains(c.Notice, "opendatacommons.org/licenses/odbl") {
			t.Fatalf("%s: credit %+v", f.Path, c)
		}
	}
	if doc.Files[0].Role != "scene" || roles["model"] != 6 || roles["laneGraph"] != 1 || roles["paths"] != 1 {
		t.Fatalf("files %+v", doc.Files)
	}
	for _, name := range []string{"block.buildings.glb", "block.roads.glb", "block.lanes.json", "block.paths.scene.yaml"} {
		if _, err := os.Stat(filepath.Join(dir, "city", name)); err != nil {
			t.Error(err)
		}
	}
	// Kiln loads the scene with its models, without errors.
	sc, ds, err := sceneclothedit1.Load(out, scenecore2.LoadOptions{})
	if err != nil || diag.HasErrors(ds) || sc.Built == nil || sc.Built.Models["buildings"] == nil || sc.Built.Models["roads"] == nil {
		t.Fatalf("load: %v %v", err, ds)
	}
	if _, ok := sc.Built.ActiveCamera(16.0 / 9); !ok {
		t.Fatal("no camera")
	}
}

// TestOsmCLIDeterministic imports the block as OSM XML twice and as Overpass JSON once, and wants every file the same.
func TestOsmCLIDeterministic(t *testing.T) {
	read := func(src, sub string) map[string][]byte {
		dir := filepath.Join(t.TempDir(), sub)
		code, doc, stderr := runOsm(t, filepath.Join(blockFixture, src), "-o", filepath.Join(dir, "block.scene.yaml"))
		if code != ExitOK {
			t.Fatalf("%s: exit %d %s\n%s", src, code, doc.Error, stderr)
		}
		out := map[string][]byte{}
		for _, f := range doc.Files {
			for _, p := range []string{f.Path, f.Credit} {
				data, err := os.ReadFile(p)
				if err != nil {
					t.Fatal(err)
				}
				out[filepath.Base(p)] = data
			}
		}
		return out
	}
	a, b, j := read("block.osm", "a"), read("block.osm", "b"), read("block.json", "c")
	if len(a) != 18 {
		t.Fatalf("%d files", len(a))
	}
	for name, data := range a {
		if !bytes.Equal(data, b[name]) {
			t.Errorf("%s differs between runs", name)
		}
		if !bytes.Equal(data, j[name]) {
			t.Errorf("%s differs between XML and JSON", name)
		}
	}
}

func TestOsmCLIHeightmap(t *testing.T) {
	dir := t.TempDir()
	// A projected grid in metres, rising 1 m per 10 m cell eastward, centred on the origin.
	var asc strings.Builder
	asc.WriteString("ncols 60\nnrows 60\nxllcorner 500000\nyllcorner 4980000\ncellsize 10\n")
	for range 60 {
		for c := range 60 {
			fmt.Fprintf(&asc, "%d ", 50+c)
		}
		asc.WriteString("\n")
	}
	hm := filepath.Join(dir, "dem.asc")
	if err := os.WriteFile(hm, []byte(asc.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	code, doc, stderr := runOsm(t, filepath.Join(blockFixture, "block.osm"), "-heightmap", hm, "-o", filepath.Join(dir, "hilly.scene.yaml"))
	if code != ExitOK {
		t.Fatalf("exit %d %s\n%s", code, doc.Error, stderr)
	}
	tr := doc.Report.Ground
	if tr == nil || tr.Placed != "centred" || tr.Reference < 79 || tr.Reference > 80 || tr.MinY > -15 || tr.MaxY < 15 {
		t.Fatalf("terrain %+v", tr)
	}
}

func TestOsmCLIErrors(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.osm")
	if err := os.WriteFile(bad, []byte(`<osm><node id="1" lat="200" lon="0"/></osm>`), 0o644); err != nil {
		t.Fatal(err)
	}
	empty := filepath.Join(dir, "empty.json")
	if err := os.WriteFile(empty, []byte(`{"elements": []}`), 0o644); err != nil {
		t.Fatal(err)
	}
	png := filepath.Join(dir, "flat.png")
	if err := os.WriteFile(png, []byte("not a grid"), 0o644); err != nil {
		t.Fatal(err)
	}
	block := filepath.Join(blockFixture, "block.osm")
	for _, tc := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{bad}, ExitFailed, "outside"},
		{[]string{empty}, ExitFailed, "no nodes"},
		{[]string{filepath.Join(dir, "missing.osm")}, ExitFailed, "missing.osm"},
		{[]string{"city.osm.pbf"}, ExitUsage, "PBF"},
		{[]string{block, "-o", filepath.Join(dir, "x.yaml")}, ExitUsage, ".scene.yaml"},
		{[]string{block, "-origin", "95,0"}, ExitUsage, "-origin"},
		{[]string{block, "-levels", "0"}, ExitUsage, "-levels"},
		{[]string{block, "-heightmap", png}, ExitFailed, "elevation grid"},
		{[]string{}, ExitUsage, "one OpenStreetMap file"},
	} {
		code, doc, stderr := runOsm(t, tc.args...)
		if code != tc.code || doc.OK || !strings.Contains(doc.Error+stderr, tc.want) {
			t.Errorf("osm %v: exit %d, error %q %s; want exit %d with %q", tc.args, code, doc.Error, stderr, tc.code, tc.want)
		}
	}
}

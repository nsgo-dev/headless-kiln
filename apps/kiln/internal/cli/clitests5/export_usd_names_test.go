package clitests5

import (
	"archive/zip"
	"encoding/json"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/usdread"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/usdatest"
)

// usdMaterialPrims returns the names of the Material prims under root's Materials scope and the materials the layer binds, by the prim path below root that binds them.
func usdMaterialPrims(t *testing.T, l *usdatest.Layer, root string) (mats []string, binds map[string]string) {
	t.Helper()
	scope := l.Find("/" + root + "/Materials")
	if scope == nil {
		t.Fatalf("no /%s/Materials", root)
	}
	for _, p := range scope.Children {
		if p.Type == "Material" {
			mats = append(mats, p.Name)
		}
	}
	binds = map[string]string{}
	l.Walk(func(path string, p *usdatest.Prim) {
		if b, ok := p.Props["material:binding"]; ok {
			binds[path] = b
		}
	})
	return mats, binds
}

// TestExportUSDGLTFMaterialNames checks that the glTF material names of a loaded model name its USD Material prims in .usda, .usdz and a USD level's prototype layers.
func TestExportUSDGLTFMaterialNames(t *testing.T) {
	dir := t.TempDir()
	glb := clitest2.WriteMultiSlotTestGLB(t, dir)
	scenePath := writeModelScene(t, dir, "helmet", filepath.Base(glb))
	want := []string{"Armor", "Visor"}
	check := func(what string, l *usdatest.Layer, root string) {
		t.Helper()
		mats, binds := usdMaterialPrims(t, l, root)
		if !slices.Equal(mats, want) {
			t.Fatalf("%s materials %v, want %v", what, mats, want)
		}
		var bound []string
		for _, b := range binds {
			bound = append(bound, b)
		}
		slices.Sort(bound)
		if wantBound := []string{"</" + root + "/Materials/Armor>", "</" + root + "/Materials/Visor>"}; !slices.Equal(bound, wantBound) {
			t.Fatalf("%s binds %v, want %v", what, binds, wantBound)
		}
	}

	usda := filepath.Join(dir, "helmet.usda")
	if code, stdout, stderr := clitest1.RunCapture(t, "export", scenePath, "-o", usda); code != clicore.ExitOK {
		t.Fatalf("export .usda: exit %d\n%s\n%s", code, stdout, stderr)
	}
	text := parseUSDAFile(t, usda)
	check("helmet.usda", text, "helmet")

	usdz := filepath.Join(dir, "helmet.usdz")
	if code, stdout, stderr := clitest1.RunCapture(t, "export", scenePath, "-o", usdz); code != clicore.ExitOK {
		t.Fatalf("export .usdz: exit %d\n%s\n%s", code, stdout, stderr)
	}
	zr, err := zip.OpenReader(usdz)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	rc, err := zr.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(rc)
	rc.Close()
	if err != nil {
		t.Fatal(err)
	}
	l, err := usdread.Parse(data, zr.File[0].Name)
	if err != nil {
		t.Fatalf("%s in helmet.usdz: %v", zr.File[0].Name, err)
	}
	var paths []string
	var walk func(path string, p *usdread.Prim)
	walk = func(path string, p *usdread.Prim) {
		path += "/" + p.Name
		bound := ""
		if a := p.Attr("material:binding"); a != nil {
			bound = " <" + a.Targets[0] + ">"
		}
		paths = append(paths, p.Type+" "+path+bound)
		for _, c := range p.Children {
			walk(path, c)
		}
	}
	for _, p := range l.Prims {
		walk("", p)
	}
	var wantPaths []string
	text.Walk(func(path string, p *usdatest.Prim) {
		bound := p.Props["material:binding"]
		if bound != "" {
			bound = " " + bound
		}
		wantPaths = append(wantPaths, p.Type+" "+path+bound)
	})
	if !slices.Equal(paths, wantPaths) {
		t.Fatalf("helmet.usdz holds the prims %q, want %q", paths, wantPaths)
	}

	out := filepath.Join(dir, "lvl")
	code, stdout, stderr := clitest1.RunApp(t, nil, "export", "-level", "usd", "-usd-layers", "materials", "-out-dir", out, "-json", scenePath)
	if code != 0 {
		t.Fatalf("export -level usd exit %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	var rep clibakemaps.ExportLevelResult
	if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
		t.Fatalf("decode: %v\n%s", err, stdout)
	}
	if len(rep.Prototypes) == 0 {
		t.Fatalf("no prototypes: %s", stdout)
	}
	for _, p := range rep.Prototypes {
		stem := strings.TrimSuffix(p.File, ".glb")
		proto := parseUSDAFile(t, filepath.Join(out, stem+".usda"))
		materials := parseUSDAFile(t, filepath.Join(out, stem+".materials.usda"))
		scope := materials.Find("/" + proto.DefaultPrim + "/Materials")
		if scope == nil {
			t.Fatalf("%s.materials.usda has no Materials scope", stem)
		}
		var mats []string
		for _, m := range scope.Children {
			mats = append(mats, m.Name)
		}
		if len(mats) == 0 {
			t.Fatalf("%s.materials.usda defines no materials", stem)
		}
		for _, m := range mats {
			if !slices.Contains(want, m) {
				t.Errorf("%s defines material %s, want one of %v", stem, m, want)
			}
		}
		proto.Walk(func(path string, prim *usdatest.Prim) {
			if b, ok := prim.Props["material:binding"]; ok && !slices.Contains(mats, strings.TrimSuffix(strings.TrimPrefix(b, "</"+proto.DefaultPrim+"/Materials/"), ">")) {
				t.Errorf("%s %s binds %s, which %s.materials.usda does not define", stem, path, b, stem)
			}
		})
	}
}

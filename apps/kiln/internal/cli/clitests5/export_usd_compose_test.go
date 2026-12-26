package clitests5

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/usdatest"
)

// writeModelScene writes a scene drawing the model at model, a path from dir, as object id, and returns its path.
func writeModelScene(t *testing.T, dir, id, model string) string {
	t.Helper()
	path := filepath.Join(dir, id+".scene.yaml")
	clitest2.WriteFile(t, path, "version: 4\nname: "+id+"\nlayers:\n  - name: main\n    objects:\n      - id: "+id+"\n        model: "+model+"\n")
	return path
}

func parseUSDAFile(t *testing.T, path string) *usdatest.Layer {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	l, err := usdatest.Parse(data)
	if err != nil {
		t.Fatalf("%s: %v\n%s", path, err, data)
	}
	return l
}

// variantBindings maps each prim path below a variant to the material it binds there.
func variantBindings(v *usdatest.Prim) map[string]string {
	out := map[string]string{}
	var walk func(path string, p *usdatest.Prim)
	walk = func(path string, p *usdatest.Prim) {
		if b, ok := p.Props["material:binding"]; ok {
			out[path] = b
		}
		for _, c := range p.Children {
			walk(path+"/"+c.Name, c)
		}
	}
	walk("", v)
	return out
}

func TestExportUSDMaterialVariants(t *testing.T) {
	dir := t.TempDir()
	glb := clitest4.WriteVariantTestGLB(t, dir)
	scenePath := writeModelScene(t, dir, "helmet", filepath.Base(glb))
	out := filepath.Join(dir, "helmet.usda")
	code, stdout, stderr := clitest1.RunCapture(t, "export", scenePath, "-usd-variants", "-o", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("export -usd-variants: exit %d\n%s\n%s", code, stdout, stderr)
	}
	l := parseUSDAFile(t, out)
	root := l.Find("/helmet")
	if root == nil || !slices.Equal(root.VariantSets, []string{"materialVariant"}) || root.Selection["materialVariant"] != "default" {
		t.Fatalf("root %+v", root)
	}
	var names []string
	for _, v := range root.Variants["materialVariant"] {
		names = append(names, v.Name)
	}
	if !slices.Equal(names, []string{"default", "red", "blue"}) {
		t.Fatalf("variants %v, want default, red, blue", names)
	}
	// Each variant binds the Armor faces, and only those, to its own Armor.
	want := map[string]string{"default": "Armor", "red": "Armor_red", "blue": "Armor_blue"}
	var prims []string
	for name, mat := range want {
		binds := variantBindings(root.Variant("materialVariant", name))
		if len(binds) != 1 {
			t.Fatalf("variant %s binds %v, want the Armor faces alone", name, binds)
		}
		for path, b := range binds {
			if b != "</helmet/Materials/"+mat+">" {
				t.Errorf("variant %s binds %s to %s, want %s", name, path, b, mat)
			}
			prims = append(prims, path)
		}
		if p := l.Find("/helmet/Materials/" + mat); p == nil || p.Type != "Material" {
			t.Errorf("no material %s", mat)
		}
	}
	if prims[0] != prims[1] || prims[1] != prims[2] {
		t.Fatalf("the variants bind different prims: %v", prims)
	}
	// The model exported without a scene keeps its variants too.
	direct := filepath.Join(dir, "direct.usda")
	if code, stdout, stderr := clitest1.RunCapture(t, "export", glb, "-usd-variants", "-o", direct, "-json"); code != clicore.ExitOK {
		t.Fatalf("export -usd-variants of a model: exit %d\n%s\n%s", code, stdout, stderr)
	}
	stem := strings.ReplaceAll(strings.TrimSuffix(filepath.Base(glb), ".glb"), "-", "_")
	if p := parseUSDAFile(t, direct).Find("/" + stem); p == nil || p.Variant("materialVariant", "blue") == nil || len(p.Variants["materialVariant"]) != 3 {
		t.Errorf("the model's own export has no materialVariant set of default, red and blue: %+v", p)
	}
	if usdcat, err := exec.LookPath("usdcat"); err == nil {
		pick := filepath.Join(dir, "pick.usda")
		clitest2.WriteFile(t, pick, "#usda 1.0\n\ndef \"Pick\" (\n    variants = {\n        string materialVariant = \"blue\"\n    }\n    prepend references = @./helmet.usda@\n)\n{\n}\n")
		flat, err := exec.Command(usdcat, "--flatten", pick).CombinedOutput()
		if err != nil {
			t.Fatalf("usdcat: %v\n%s", err, flat)
		}
		fl, err := usdatest.Parse(flat)
		if err != nil {
			t.Fatal(err)
		}
		p := fl.Find("/Pick" + prims[0])
		if p == nil || p.Props["material:binding"] != "</Pick/Materials/Armor_blue>" {
			t.Fatalf("selecting blue does not bind Armor_blue at %s:\n%s", prims[0], flat)
		}
	}

	// The scene again with no variant set: the option changes nothing.
	plainDir := t.TempDir()
	clitest2.WriteTestInstancerPropGLB(t, filepath.Join(plainDir, "crate.glb"))
	plainScene := writeModelScene(t, plainDir, "crate", "crate.glb")
	a, b := filepath.Join(plainDir, "a.usda"), filepath.Join(plainDir, "b.usda")
	for _, args := range [][]string{{"-o", a}, {"-o", b, "-usd-variants"}} {
		if code, _, stderr := clitest1.RunCapture(t, append([]string{"export", plainScene}, args...)...); code != clicore.ExitOK {
			t.Fatalf("export %v: exit %d\n%s", args, code, stderr)
		}
	}
	da, _ := os.ReadFile(a)
	db, _ := os.ReadFile(b)
	if !bytes.Equal(da, db) {
		t.Fatal("-usd-variants changed the layer of a model without variants or LODs")
	}
}

func TestExportUSDLODVariants(t *testing.T) {
	dir := t.TempDir()
	siblings, err := os.ReadFile(clitest3.WriteAtlasLODFixture(t, dir, 1))
	if err != nil {
		t.Fatal(err)
	}
	msft, _, err := sceneface.WriteGLBMSFTLOD(siblings, []string{"Board"}, 2, []float32{0.4, 0})
	if err != nil {
		t.Fatal(err)
	}
	clitest2.WriteFile(t, filepath.Join(dir, "board-msft.glb"), string(msft))
	// Both layouts of the chain, <node>_LOD<n> nodes and MSFT_lod alternates, become the same lod variant set.
	var layers [][]byte
	for _, model := range []string{"board-1.glb", "board-msft.glb"} {
		scenePath := writeModelScene(t, dir, "board", model)
		out := filepath.Join(dir, strings.TrimSuffix(model, ".glb"), "board.usda")
		code, stdout, stderr := clitest1.RunCapture(t, "export", scenePath, "-usd-variants", "-o", out, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("%s: exit %d\n%s\n%s", model, code, stdout, stderr)
		}
		var doc clibakemaps.ExportResult
		clitest1.DecodeOne(t, stdout, &doc)
		if doc.Triangles != 18 {
			t.Fatalf("%s: %d triangles, want the finest level's 16 and the trim's 2", model, doc.Triangles)
		}
		l := parseUSDAFile(t, out)
		root := l.Find("/board")
		if !slices.Equal(root.VariantSets, []string{"lod"}) || root.Selection["lod"] != "LOD0" || len(root.Variants["lod"]) != 2 {
			t.Fatalf("%s: root variant sets %v selecting %v", model, root.VariantSets, root.Selection)
		}
		for k, faces := range []int{16, 2} {
			var meshes []*usdatest.Prim
			var walk func(p *usdatest.Prim)
			walk = func(p *usdatest.Prim) {
				if p.Type == "Mesh" {
					meshes = append(meshes, p)
				}
				for _, c := range p.Children {
					walk(c)
				}
			}
			walk(root.Variants["lod"][k])
			if len(meshes) != 1 || strings.Count(meshes[0].Props["faceVertexCounts"], ",")+1 != faces {
				t.Fatalf("%s: LOD%d defines %d meshes, want one of %d faces", model, k, len(meshes), faces)
			}
		}
		data, _ := os.ReadFile(out)
		layers = append(layers, data)
	}
	if !bytes.Equal(layers[0], layers[1]) {
		a, b := strings.Split(string(layers[0]), "\n"), strings.Split(string(layers[1]), "\n")
		for i := range min(len(a), len(b)) {
			if a[i] != b[i] {
				t.Fatalf("the two layouts of one chain wrote different layers, first at line %d:\n%s\n%s", i+1, a[i], b[i])
			}
		}
		t.Fatalf("the two layouts of one chain wrote layers of %d and %d lines", len(a), len(b))
	}
}

func TestExportUSDLayers(t *testing.T) {
	scenePath, cutPath := clitest3.WriteUSDScene(t)
	dir := filepath.Dir(scenePath)
	flat := filepath.Join(dir, "flat.usda")
	if code, _, stderr := clitest1.RunCapture(t, "export", scenePath, "-anim", cutPath, "-o", flat); code != clicore.ExitOK {
		t.Fatalf("export: exit %d\n%s", code, stderr)
	}
	out := filepath.Join(dir, "lift.usda")
	code, stdout, stderr := clitest1.RunCapture(t, "export", scenePath, "-anim", cutPath, "-usd-layers", "materials,geometry", "-o", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("export -usd-layers: exit %d\n%s\n%s", code, stdout, stderr)
	}
	var doc clibakemaps.ExportResult
	clitest1.DecodeOne(t, stdout, &doc)
	for _, part := range []string{"geometry", "materials"} {
		if !slices.Contains(doc.Sidecars, filepath.Join(dir, "lift."+part+".usda")) {
			t.Errorf("sidecars %v lack the %s layer", doc.Sidecars, part)
		}
	}
	root := parseUSDAFile(t, out)
	if !slices.Equal(root.SubLayers, []string{"./lift.geometry.usda", "./lift.materials.usda"}) {
		t.Fatalf("subLayers %v", root.SubLayers)
	}
	defs := map[string]int{}
	for _, l := range []*usdatest.Layer{root, parseUSDAFile(t, filepath.Join(dir, "lift.geometry.usda")), parseUSDAFile(t, filepath.Join(dir, "lift.materials.usda"))} {
		l.Walk(func(path string, p *usdatest.Prim) {
			if p.Specifier == "def" {
				defs[path]++
			}
		})
	}
	want := 0
	parseUSDAFile(t, flat).Walk(func(path string, p *usdatest.Prim) {
		want++
		if defs[path] != 1 {
			t.Errorf("%s is defined %d times across the layers", path, defs[path])
		}
	})
	if len(defs) != want {
		t.Errorf("the layers define %d prims, the flat layer %d", len(defs), want)
	}
}

func TestExportUSDCompositionFlags(t *testing.T) {
	scenePath, _ := clitest3.WriteUSDScene(t)
	dir := filepath.Dir(scenePath)
	for _, args := range [][]string{
		{"-usd-variants", "-o", filepath.Join(dir, "x.glb")},
		{"-usd-layers", "geometry", "-o", filepath.Join(dir, "x.fbx")},
		{"-usd-layers", "placements", "-o", filepath.Join(dir, "x.usda")},
		{"-usd-layers", "lights", "-o", filepath.Join(dir, "x.usda")},
		{"-usd-variants", "-deform-only", "-o", filepath.Join(dir, "x.usda")},
		{"-level", "godot", "-usd-layers", "placements"},
		{"-level", "usd", "-usd-layers", "lights"},
	} {
		if code, _, _ := clitest1.RunCapture(t, append(append([]string{"export"}, args...), scenePath)...); code != clicore.ExitUsage {
			t.Errorf("%v exit %d, want %d", args, code, clicore.ExitUsage)
		}
	}
}

func TestExportLevelUSD(t *testing.T) {
	scenePath, _ := clitest3.WriteLevelScene(t)
	out := filepath.Join(t.TempDir(), "lvl")
	code, stdout, stderr := clitest1.RunApp(t, nil, "export", "-level", "usd", "-usd-layers", "placements,materials", "-out-dir", out, "-json", scenePath)
	if code != 0 {
		t.Fatalf("export -level usd exit %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	var rep clibakemaps.ExportLevelResult
	if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
		t.Fatalf("decode: %v\n%s", err, stdout)
	}
	files := clitest1.DirFiles(t, out)
	for _, e := range rep.Engines[0].Files {
		if _, ok := files[e]; !ok {
			t.Errorf("reported file %s was not written", e)
		}
	}
	root := parseUSDAFile(t, filepath.Join(out, "yard.level.usda"))
	if !slices.Equal(root.SubLayers, []string{"./yard.level.placements.usda"}) || root.DefaultPrim != "yard" {
		t.Fatalf("root layer %+v", root)
	}
	if p := root.Find("/yard"); p == nil || p.Specifier != "def" || p.Meta["kind"] != "assembly" || len(p.Children) != 0 {
		t.Fatalf("root prim %+v", p)
	}
	placements := parseUSDAFile(t, filepath.Join(out, "yard.level.placements.usda"))
	instances := map[string]int{}
	for _, p := range rep.Prototypes {
		instances[strings.TrimSuffix(p.File, ".glb")+".usda"] = p.Instances
	}
	refs := map[string]int{}
	placements.Walk(func(path string, p *usdatest.Prim) {
		if len(p.References) == 0 {
			return
		}
		if len(p.References) != 1 || !strings.HasPrefix(p.References[0], "./") {
			t.Errorf("%s references %v, want one relative layer", path, p.References)
			return
		}
		ref := strings.TrimPrefix(p.References[0], "./")
		refs[ref]++
		data, ok := files[ref]
		if !ok {
			t.Errorf("%s references %s, which was not written", path, ref)
			return
		}
		proto, err := usdatest.Parse(data)
		if err != nil {
			t.Fatalf("%s: %v", ref, err)
		}
		if proto.DefaultPrim == "" || proto.Find("/"+proto.DefaultPrim) == nil {
			t.Errorf("%s has no default prim to reference", ref)
		}
		if got, want := p.Meta["instanceable"] == "true", instances[ref] > 1; got != want {
			t.Errorf("%s instanceable %v, want %v (%d placements)", path, got, want, instances[ref])
		}
		if len(p.Children) != 0 {
			t.Errorf("instance %s has children of its own", path)
		}
	})
	for ref, n := range instances {
		if refs[ref] != n {
			t.Errorf("%s is referenced %d times, want %d", ref, refs[ref], n)
		}
	}
	// -usd-layers materials splits each prototype's layer too.
	crate := parseUSDAFile(t, filepath.Join(out, "crate.usda"))
	if !slices.Equal(crate.SubLayers, []string{"./crate.materials.usda"}) {
		t.Fatalf("crate.usda subLayers %v", crate.SubLayers)
	}
	if !clitest3.HasNote(rep, "usd", "sun: the USD level does not carry lights") || !clitest3.HasNote(rep, "usd", "crate_a: the USD level does not carry colliders") {
		t.Errorf("notes %v", clitest1.EngineNotes(rep, "usd"))
	}

	// The same scene writes the same files.
	again := filepath.Join(t.TempDir(), "lvl")
	if code, _, stderr := clitest1.RunApp(t, nil, "export", "-level", "usd", "-usd-layers", "placements,materials", "-out-dir", again, scenePath); code != 0 {
		t.Fatalf("second export exit %d: %s", code, stderr)
	}
	files2 := clitest1.DirFiles(t, again)
	if len(files2) != len(files) {
		t.Fatalf("second export wrote %d files, the first %d", len(files2), len(files))
	}
	for name, data := range files {
		if !bytes.Equal(files2[name], data) {
			t.Errorf("%s differs between runs", name)
		}
	}

	if usdcat, err := exec.LookPath("usdcat"); err == nil {
		flat, err := exec.Command(usdcat, "--flatten", filepath.Join(out, "yard.level.usda")).CombinedOutput()
		if err != nil {
			t.Fatalf("usdcat: %v\n%s", err, flat)
		}
		if _, err := usdatest.Parse(flat); err != nil {
			t.Fatalf("flattened level: %v", err)
		}
		if !strings.Contains(string(flat), "def Mesh ") {
			t.Fatalf("the flattened level draws no mesh:\n%s", flat)
		}
	}
}

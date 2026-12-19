package clitests10

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/cutscene"
	"github.com/nsgo-dev/game/pkg/jsonschema"
	"github.com/nsgo-dev/game/pkg/resource"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cli/clirestored"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/formspec/formspectest"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/game2d/strokes"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/gen"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/level/soundscape/soundscaperules"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/localize"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scenewaterbody"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sculpt/sceneassembly"
	"go.yaml.in/yaml/v3"
)

// specTokenBudget is the most tokens (characters / 4) kiln spec may print for one of kiln's own formats, so an agent can learn a format in one cheap call.
const specTokenBudget = 1500

// kilnFormats are the formats kiln describes itself, with their file suffix and parser.
var kilnFormats = []struct {
	name, suffix string
	parse        func(file string, data []byte) []diag.Diagnostic
}{
	{"cad", ".cad.yaml", func(f string, d []byte) []diag.Diagnostic { _, ds := cadcore.Parse(f, d); return ds }},
	{"sculpt", ".sculpt.yaml", func(f string, d []byte) []diag.Diagnostic { _, ds := sceneparams.ParseSculpt(f, d); return ds }},
	{"assembly", ".assembly.yaml", func(f string, d []byte) []diag.Diagnostic { _, ds := sceneassembly.ParseAssembly(f, d); return ds }},
	{"reference", ".reference.yaml", func(f string, d []byte) []diag.Diagnostic { _, ds := sceneparams.ParseReference(f, d); return ds }},
	{"texture", ".texture.yaml", func(f string, d []byte) []diag.Diagnostic { _, ds := sceneassembly.ParseTexture(f, d); return ds }},
	{"character", ".character.yaml", func(f string, d []byte) []diag.Diagnostic { _, ds := gen.ParseCharacter(f, d); return ds }},
	{"batch", ".batch.yaml", func(f string, d []byte) []diag.Diagnostic {
		if _, _, err := clidraw.ParseBatchManifest(d); err != nil {
			return []diag.Diagnostic{{Severity: diag.Error, File: f, Message: err.Error()}}
		}
		return nil
	}},
	{"strokes", ".strokes.yaml", func(f string, d []byte) []diag.Diagnostic { _, ds := strokes.Parse(f, d); return ds }},
	{"localize", ".localize.yaml", func(f string, d []byte) []diag.Diagnostic { _, err := localize.ParseRecipe(d); return errDiag(f, err) }},
	{"scatter", ".rules.yaml", func(f string, d []byte) []diag.Diagnostic {
		_, err := scenewaterbody.ParseScatterRules(d)
		return errDiag(f, err)
	}},
	{"soundscape", ".rules.yaml", func(f string, d []byte) []diag.Diagnostic {
		_, err := soundscaperules.ParseRules(d)
		return errDiag(f, err)
	}},
}

// errDiag reports a parser's error as one diagnostic.
func errDiag(file string, err error) []diag.Diagnostic {
	if err == nil {
		return nil
	}
	return []diag.Diagnostic{{Severity: diag.Error, File: file, Message: err.Error()}}
}

// TestSpecBudgetAndCoverage checks each of kiln's formats: its reference fits the token budget and names every key, alias and variant, and its description is consistent.
func TestSpecBudgetAndCoverage(t *testing.T) {
	for _, kf := range kilnFormats {
		f, err := clibakemaps.KilnFormat(kf.name)
		if err != nil {
			t.Fatal(err)
		}
		text := formspec.Spec(f)
		if n := formspec.Tokens(text); n > specTokenBudget {
			t.Errorf("kiln spec %s is about %d tokens, over the budget of %d", kf.name, n, specTokenBudget)
		}
		if m := formspectest.MissingFromSpec(f); len(m) > 0 {
			t.Errorf("kiln spec %s never mentions %v", kf.name, m)
		}
		if errs := formspectest.CheckFormat(f); len(errs) > 0 {
			t.Errorf("%s: %s", kf.name, strings.Join(errs, "; "))
		}
	}
}

// formatFile is one authoring file the schema tests validate.
type formatFile struct {
	name string
	data []byte
}

// formatFiles collects every file of kiln's own formats the repository holds: files under the repository, the init templates, the authoring guide's snippets and each reference's example.
func formatFiles(t *testing.T) map[string][]formatFile {
	t.Helper()
	out := map[string][]formatFile{}
	add := func(name string, data []byte) {
		for _, kf := range kilnFormats {
			if strings.HasSuffix(name, kf.suffix) {
				out[kf.name] = append(out[kf.name], formatFile{name, data})
			}
		}
	}
	err := filepath.WalkDir(clitest1.RepoRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == ".git" || d.Name() == "node_modules") {
			return filepath.SkipDir
		}
		if !d.IsDir() && strings.HasSuffix(path, ".yaml") {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			add(path, data)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, tmpl := range []string{"sculpt", "cad", "assembly"} {
		files, _, _, err := clirestored.TemplateFiles(tmpl)
		if err != nil {
			t.Fatal(err)
		}
		for name, body := range files {
			add("init "+tmpl+": "+name, []byte(body))
		}
	}
	for _, b := range clitest3.ParseBlocks(t, clitest1.AuthoringDoc) {
		if b.Lang == "yaml" {
			add("authoring.md:"+strings.Fields(b.Marker)[0], []byte(b.Body))
		}
	}
	add("kiln soundscape -print-rules.rules.yaml", soundscaperules.DefaultRulesYAML())
	for _, kf := range kilnFormats {
		f, err := clibakemaps.KilnFormat(kf.name)
		if err != nil {
			t.Fatal(err)
		}
		add("kiln spec "+kf.name+kf.suffix, []byte(f.Example))
	}
	return out
}

// TestSchemaValidatesFormatFiles validates every file of kiln's formats in the repository that its parser accepts against the format's JSON Schema, with a small checker for the subset the schemas use, and checks the schema refuses a misspelt key.
func TestSchemaValidatesFormatFiles(t *testing.T) {
	files := formatFiles(t)
	for _, kf := range kilnFormats {
		schema, err := clibakemaps.FormatSchema(kf.name)
		if err != nil {
			t.Fatal(err)
		}
		checked := 0
		for _, ff := range files[kf.name] {
			if ds := kf.parse(ff.name, ff.data); diag.HasErrors(ds) {
				continue
			}
			var doc any
			if err := yaml.Unmarshal(ff.data, &doc); err != nil {
				t.Fatalf("%s: %v", ff.name, err)
			}
			if errs := formspectest.Validate(schema, doc); len(errs) > 0 {
				t.Errorf("%s does not match the %s schema:\n%s", ff.name, kf.name, strings.Join(errs, "\n"))
			}
			checked++
		}
		if checked == 0 {
			t.Errorf("no %s file was validated", kf.name)
		}
		t.Logf("%s: %d files validated", kf.name, checked)
		var doc any
		if err := yaml.Unmarshal(files[kf.name][0].data, &doc); err != nil {
			t.Fatal(err)
		}
		doc.(map[string]any)["versoin"] = 1
		if errs := formspectest.Validate(schema, doc); len(errs) == 0 {
			t.Errorf("the %s schema accepts the unknown key versoin", kf.name)
		}
	}
}

// TestSpecExamplesBuild builds each reference's example, so the one example an agent sees is a file kiln accepts.
func TestSpecExamplesBuild(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, kf := range kilnFormats {
		f, err := clibakemaps.KilnFormat(kf.name)
		if err != nil {
			t.Fatal(err)
		}
		file := "example" + kf.suffix
		if ds := kf.parse(file, []byte(f.Example)); len(ds) > 0 {
			t.Errorf("kiln spec %s example: %v", kf.name, ds)
			continue
		}
		switch kf.name {
		case "assembly", "reference", "character", "batch", "localize", "scatter", "soundscape":
			continue // its parts, images, string tables, surfaces or scenes are files the example does not include, and a reference builds nothing
		}
		if err := os.WriteFile(file, []byte(f.Example), 0o644); err != nil {
			t.Fatal(err)
		}
		out := kf.name + ".glb"
		switch kf.name {
		case "texture":
			out = "maps" // a texture writes a directory of maps
		case "strokes":
			out = "strokes.png" // strokes write a flipbook sheet
		}
		if code, stdout, stderr := clitest1.RunApp(t, nil, kf.name, file, "-o", out, "-json"); code != clicore.ExitOK {
			t.Errorf("kiln %s of the spec example: exit %d\n%s\n%s", kf.name, code, stdout, stderr)
		}
	}
}

// TestSchemaAndSpecCommands checks the commands' arguments: kiln schema still writes the scene schema by default, each format's schema is draft 2020-12 JSON, every spec prints, and an unknown format is a usage error.
func TestSchemaAndSpecCommands(t *testing.T) {
	_, def, _ := clitest1.RunApp(t, nil, "schema")
	_, sc, _ := clitest1.RunApp(t, nil, "schema", "scene")
	if def == "" || def != sc {
		t.Error("kiln schema no longer writes the scene schema by default")
	}
	for _, name := range clibakemaps.FormatNames {
		code, stdout, stderr := clitest1.RunApp(t, nil, "schema", name)
		var s map[string]any
		if code != clicore.ExitOK || json.Unmarshal([]byte(stdout), &s) != nil {
			t.Fatalf("kiln schema %s: exit %d, %s", name, code, stderr)
		}
		if game := authoruv.IsGameFormat(name); !game && s["$schema"] != formspec.SchemaDraft || game && s["$schema"] != jsonschema.Draft07 {
			t.Errorf("kiln schema %s: $schema %v", name, s["$schema"])
		}
		if code, stdout, stderr := clitest1.RunApp(t, nil, "spec", name); code != clicore.ExitOK || !strings.HasPrefix(stdout, "kiln "+name+": ") {
			t.Errorf("kiln spec %s: exit %d, %q, %s", name, code, stdout, stderr)
		}
	}
	if code, stdout, _ := clitest1.RunApp(t, nil, "spec"); code != clicore.ExitOK || strings.Count(stdout, "\n") != len(clibakemaps.FormatNames)+1 {
		t.Errorf("kiln spec: exit %d\n%s", code, stdout)
	}
	for _, args := range [][]string{{"spec", "mesh"}, {"schema", "cad", "sculpt"}} {
		if code, _, _ := clitest1.RunApp(t, nil, args...); code != clicore.ExitUsage {
			t.Errorf("kiln %v: exit %d, want %d", args, code, clicore.ExitUsage)
		}
	}
}

// gameFormatParsers are NSGo Game's formats other than the scene, with their file suffix and the upstream parser kiln loads them with.
var gameFormatParsers = []struct {
	name, suffix string
	parse        func(data []byte) error
}{
	{"material", ".material.yaml", func(d []byte) error { _, err := resource.ParseAs[*resource.Material](d); return err }},
	{"animation", ".animation.yaml", func(d []byte) error { _, err := resource.ParseAs[*resource.Animation](d); return err }},
	{"cutscene", ".cutscene.yaml", func(d []byte) error { _, err := cutscene.Parse(d); return err }},
}

// TestGameFormatSchemas checks the material, animation and cutscene descriptions against the upstream parsers: each reference's example parses, every such file in the repository and the init templates that the parser accepts matches the schema, the schema refuses a misspelt key, and the material reference names the keys only the raster renderers draw.
func TestGameFormatSchemas(t *testing.T) {
	files := map[string][]formatFile{}
	add := func(name string, data []byte) {
		for _, g := range gameFormatParsers {
			if strings.HasSuffix(name, g.suffix) {
				files[g.name] = append(files[g.name], formatFile{name, data})
			}
		}
	}
	err := filepath.WalkDir(clitest1.RepoRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == ".git" || d.Name() == "node_modules") {
			return filepath.SkipDir
		}
		if !d.IsDir() && strings.HasSuffix(path, ".yaml") {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			add(path, data)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, tmpl := range []string{"character", "prop", "scene", "assembly"} {
		tf, _, _, err := clirestored.TemplateFiles(tmpl)
		if err != nil {
			t.Fatal(err)
		}
		for name, body := range tf {
			add("init "+tmpl+": "+name, []byte(body))
		}
	}
	for _, g := range gameFormatParsers {
		if err := g.parse([]byte(authoruv.GameFormatExample(g.name))); err != nil {
			t.Errorf("kiln spec %s example: %v", g.name, err)
		}
		add("kiln spec "+g.name+g.suffix, []byte(authoruv.GameFormatExample(g.name)))
		s, err := authoruv.GameFormatSchema(g.name)
		if err != nil {
			t.Fatal(err)
		}
		checked := 0
		for _, ff := range files[g.name] {
			if g.parse(ff.data) != nil {
				continue
			}
			if err := s.ValidateYAML(ff.data); err != nil {
				t.Errorf("%s does not match the %s schema: %v", ff.name, g.name, err)
			}
			checked++
		}
		if checked < 2 {
			t.Errorf("only %d %s files validated", checked, g.name)
		}
		bad := append([]byte("versoin: 1\n"), authoruv.GameFormatExample(g.name)...)
		if s.ValidateYAML(bad) == nil {
			t.Errorf("the %s schema accepts the unknown key versoin", g.name)
		}
	}
	_, spec, _ := clitest1.RunApp(t, nil, "spec", "material")
	for _, want := range []string{"transmission:n", "ior:n", "clearcoatRoughness:n", "pathtrace"} {
		if !strings.Contains(spec, want) {
			t.Errorf("kiln spec material does not mention %s", want)
		}
	}
	_, schema, _ := clitest1.RunApp(t, nil, "schema", "material")
	if !strings.Contains(schema, "index of refraction") {
		t.Error("kiln schema material does not describe ior")
	}
}

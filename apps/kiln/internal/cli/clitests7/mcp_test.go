package clitests7

import (
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kilncli"
)

// mcpSchemaTokenBudget bounds the tool list, at about 4 characters a token, which every MCP session pays for in context. kiln mcp serves only the author, look and compare-to-reference loop for clients without a shell; every other command stays CLI-only, so a new tool or schema property has to be part of that loop and fit under this budget rather than raise it.
const mcpSchemaTokenBudget = 900

func TestMCPListTools(t *testing.T) {
	cs := clitest4.McpSession(t)
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
	}
	if want := []string{"build", "check", "compare", "inspect", "render", "views"}; !slices.Equal(names, want) {
		t.Errorf("tools %v, want %v", names, want)
	}
	data, err := json.Marshal(res.Tools)
	if err != nil {
		t.Fatal(err)
	}
	tokens := len(data) / 4
	t.Logf("tool list: %d characters, about %d tokens", len(data), tokens)
	if tokens > mcpSchemaTokenBudget {
		t.Errorf("tool list is about %d tokens, over the budget of %d", tokens, mcpSchemaTokenBudget)
	}
}

// TestMCPCheckScene checks a scene file with an error on a known line and the same scene given inline, which must report under the path the call named.
func TestMCPCheckScene(t *testing.T) {
	cs := clitest4.McpSession(t)
	dir := t.TempDir()
	scene := "version: 4\nname: Bad\nlayers:\n  - name: main\n    objects:\n      - id: box\n        mesh: box\n        colour: red\n"
	if err := os.WriteFile(filepath.Join(dir, "bad.scene.yaml"), []byte(scene), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range []map[string]any{
		{"path": "bad.scene.yaml", "dir": dir},
		{"path": "inline/bad.scene.yaml", "text": scene},
	} {
		res, text := clitest2.CallTool(t, cs, "check", args)
		var doc cliassemble3.CheckResult
		if err := json.Unmarshal([]byte(text), &doc); err != nil {
			t.Fatalf("%v: %v\n%s", args, err, text)
		}
		if !res.IsError || doc.OK || doc.Command != "check" {
			t.Errorf("%v: isError %v, ok %v", args, res.IsError, doc.OK)
		}
		i := slices.IndexFunc(doc.Diagnostics, func(d diag.Diagnostic) bool { return d.Severity == diag.Error && d.Line == 8 })
		if i < 0 {
			t.Fatalf("%v: no error on line 8: %+v", args, doc.Diagnostics)
		}
		if d := doc.Diagnostics[i]; d.File != args["path"] || d.Fix == "" {
			t.Errorf("%v: diagnostic %+v", args, d)
		}
	}
}

// TestMCPInlineBesideFile checks that inline text next to an existing file of the same name leaves the file alone, reports under the name the call gave and cleans up after itself.
func TestMCPInlineBesideFile(t *testing.T) {
	cs := clitest4.McpSession(t)
	dir := t.TempDir()
	keep := []byte("version: 4\nname: Keep\nlayers: []\n")
	if err := os.WriteFile(filepath.Join(dir, "a.scene.yaml"), keep, 0o644); err != nil {
		t.Fatal(err)
	}
	_, text := clitest2.CallTool(t, cs, "check", map[string]any{"path": "a.scene.yaml", "dir": dir, "text": "version: 4\nname: A\nlayers:\n  - name: main\n    objects:\n      - id: x\n        bogus: 1\n"})
	if strings.Contains(text, ".kiln-mcp-") || !strings.Contains(text, `"file":"a.scene.yaml"`) {
		t.Errorf("report names the temporary file:\n%s", text)
	}
	got, err := os.ReadFile(filepath.Join(dir, "a.scene.yaml"))
	if err != nil || !bytes.Equal(got, keep) {
		t.Errorf("a.scene.yaml changed: %q, %v", got, err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("left behind %v", entries)
	}
}

func TestMCPBuildCAD(t *testing.T) {
	cs := clitest4.McpSession(t)
	dir := t.TempDir()
	cadText := "version: 1\nname: block\nunits: mm\nparts:\n  - name: body\n    primitive: box\n    size: [20, 10, 30]\n"
	res, text := clitest2.CallTool(t, cs, "build", map[string]any{"path": "block.cad.yaml", "text": cadText, "dir": dir, "preview": "block.png", "args": []string{"-size", "32x32"}})
	var doc clicore.CadResult
	if err := json.Unmarshal([]byte(text), &doc); err != nil {
		t.Fatalf("%v\n%s", err, text)
	}
	if res.IsError || !doc.OK || !doc.Watertight || doc.Triangles != 12 || doc.Input != "block.cad.yaml" {
		t.Fatalf("isError %v, report %s", res.IsError, text)
	}
	for _, f := range []string{filepath.Join("out", "block.glb"), "block.png"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Error(err)
		}
	}
	clitest2.AssertImageContent(t, res, filepath.Join(dir, "block.png"))
	if _, err := os.Stat(filepath.Join(dir, "block.cad.yaml")); !os.IsNotExist(err) {
		t.Errorf("inline text left behind: %v", err)
	}

	// -param reaches kiln cad through args.
	res, text = clitest2.CallTool(t, cs, "build", map[string]any{"path": "rod.cad.yaml", "text": "version: 1\nunits: mm\nparams:\n  len: 20\nparts:\n  - name: rod\n    primitive: box\n    size: [2, len, 2]\n", "dir": dir, "args": []string{"-param", "len=40"}})
	doc = clicore.CadResult{}
	if err := json.Unmarshal([]byte(text), &doc); err != nil {
		t.Fatalf("%v\n%s", err, text)
	}
	if res.IsError || doc.Bounds == nil || math.Abs(doc.Bounds.Max[1]-doc.Bounds.Min[1]-0.040) > 1e-6 {
		t.Fatalf("isError %v, -param len=40 report %s", res.IsError, text)
	}

	// check runs kiln check on a model, reporting its build diagnostics on their lines.
	res, text = clitest2.CallTool(t, cs, "check", map[string]any{"path": "broken.cad.yaml", "text": "version: 1\nparts:\n  - name: body\n    primitive: blob\n"})
	var check cliassemble3.CheckResult
	if err := json.Unmarshal([]byte(text), &check); err != nil {
		t.Fatalf("%v\n%s", err, text)
	}
	if !res.IsError || check.OK || check.Command != "check" || len(check.Diagnostics) == 0 || check.Diagnostics[0].Line == 0 {
		t.Errorf("isError %v, report %s", res.IsError, text)
	}
	// The report holds the failure, so stderr's restatement of it is left out.
	if len(res.Content) != 1 {
		t.Errorf("%d contents beside the report", len(res.Content)-1)
	}

	// -print reaches a model: a 0.5 mm plate is under the FDM wall, named on the part's line.
	plate := "version: 1\nname: plate\nunits: mm\nparts:\n  - name: plate\n    primitive: box\n    size: [20, 0.5, 20]\n"
	res, text = clitest2.CallTool(t, cs, "check", map[string]any{"path": "plate.cad.yaml", "text": plate, "args": []string{"-print", "fdm"}})
	check = cliassemble3.CheckResult{}
	if err := json.Unmarshal([]byte(text), &check); err != nil {
		t.Fatalf("%v\n%s", err, text)
	}
	if !res.IsError || check.Print == nil || check.Print.Process.Name != "fdm" {
		t.Fatalf("isError %v, report %s", res.IsError, text)
	}
	i := slices.IndexFunc(check.Diagnostics, func(d diag.Diagnostic) bool { return d.Code == diag.CodeWallTooThin })
	if i < 0 || check.Diagnostics[i].Line != 5 || !strings.Contains(check.Diagnostics[i].Message, "the fdm minimum wall 0.8 mm (override with -min-wall)") {
		t.Errorf("no wall-too-thin on line 5 naming the fdm wall: %s", text)
	}
}

// TestMCPInlineOutputs builds and renders inline text without a dir: the files land in a directory the call never named, so the report must give paths the next call can open, whether the outputs were named or not.
func TestMCPInlineOutputs(t *testing.T) {
	cs := clitest4.McpSession(t)
	t.Setenv("TMPDIR", t.TempDir())
	const block = "version: 1\nname: block\nparts:\n  - name: body\n    primitive: box\n    size: [1, 1, 1]\n"
	for _, tc := range []struct {
		tool  string
		args  map[string]any
		input string
	}{
		{"build", map[string]any{"path": "block.cad.yaml", "text": block, "out": "R&D.glb", "preview": "rel.png", "args": []string{"-size", "32x32"}}, "block.cad.yaml"},
		{"build", map[string]any{"path": "block.cad.yaml", "text": block}, "block.cad.yaml"},
		{"render", map[string]any{"path": "sub/block.cad.yaml", "text": block, "args": []string{"-size", "32x32"}}, ""},
	} {
		res, text := clitest2.CallTool(t, cs, tc.tool, tc.args)
		var doc struct{ Input, File, Preview string }
		if err := json.Unmarshal([]byte(text), &doc); err != nil || res.IsError {
			t.Fatalf("%s: %v\n%s", tc.tool, err, text)
		}
		if tc.input != "" && doc.Input != tc.input {
			t.Errorf("%s names its input %q, want %q as the call gave it", tc.tool, doc.Input, tc.input)
		}
		for _, f := range []string{doc.File, doc.Preview} {
			if f == "" && tc.args["preview"] == nil {
				continue
			}
			if _, err := os.Stat(f); err != nil || !filepath.IsAbs(f) {
				t.Errorf("%s reports %q: %v", tc.tool, f, err)
			}
		}
		if doc.File == "" {
			t.Fatalf("%s reports no file:\n%s", tc.tool, text)
		}
		if tc.tool == "build" {
			if res, text := clitest2.CallTool(t, cs, "inspect", map[string]any{"path": doc.File}); res.IsError {
				t.Errorf("inspect cannot open the built file: %s", text)
			}
		}
	}
}

func TestMCPRenderImage(t *testing.T) {
	cs := clitest4.McpSession(t)
	scene, err := filepath.Abs(clitest1.SpinScene)
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "spin.png")
	res, text := clitest2.CallTool(t, cs, "render", map[string]any{"path": scene, "out": out, "image": true, "args": []string{"-size", "32x18"}})
	if res.IsError {
		t.Fatalf("isError: %s", text)
	}
	clitest2.AssertImageContent(t, res, out)
}

// TestMCPReferenceLoop compares a sculpt with a reference it is too small for, edits it as the regions point, and compares the edited copy, closing the loop through compare alone.
func TestMCPReferenceLoop(t *testing.T) {
	cs := clitest4.McpSession(t)
	sculpt, _ := clitest4.FitFixture(t, "front")
	dir := filepath.Dir(sculpt)
	res, text := clitest2.CallTool(t, cs, "compare", map[string]any{"path": "ball.sculpt.yaml", "dir": dir, "image": true, "args": []string{"ball.reference.yaml"}})
	var before clibakemaps.CompareResult
	if err := json.Unmarshal([]byte(text), &before); err != nil || res.IsError || len(before.Views) != 1 {
		t.Fatalf("isError %v, %v: %s", res.IsError, err, text)
	}
	if v := before.Views[0]; v.IoU <= 0 || v.IoU >= 0.9 || len(v.Regions) == 0 {
		t.Errorf("iou %v, %d regions, want a poor match with regions", v.IoU, len(v.Regions))
	}
	clitest2.AssertImageContent(t, res, filepath.Join(dir, before.File))

	clitest1.WriteTestFile(t, filepath.Join(dir, "edited.sculpt.yaml"), "version: 1\nresolution: 48\nprimitives:\n  - {shape: sphere, pos: [0.1, 0, 0], radius: 0.3}\n")
	res, text = clitest2.CallTool(t, cs, "compare", map[string]any{"path": "edited.sculpt.yaml", "dir": dir, "args": []string{"ball.reference.yaml"}})
	var after clibakemaps.CompareResult
	if err := json.Unmarshal([]byte(text), &after); err != nil || res.IsError || len(after.Views) != 1 || len(res.Content) != 1 {
		t.Fatalf("isError %v, %v, %d contents: %s", res.IsError, err, len(res.Content), text)
	}
	if after.Views[0].IoU < 0.9 {
		t.Errorf("edited iou %v, want at least 0.9", after.Views[0].IoU)
	}
	if res, text := clitest2.CallTool(t, cs, "compare", map[string]any{"path": "x.sculpt.yaml", "text": "version: 1\n"}); !res.IsError || !strings.Contains(text, "takes a path, not text") {
		t.Errorf("compare with text: isError %v, %q", res.IsError, text)
	}
}

// TestMCPViews renders a scene's views sheet back as an image.
func TestMCPViews(t *testing.T) {
	cs := clitest4.McpSession(t)
	scene, err := filepath.Abs(clitest1.SpinScene)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	res, text := clitest2.CallTool(t, cs, "views", map[string]any{"path": scene, "dir": dir, "image": true, "args": []string{"-size", "32x18", "-views", "front,top"}})
	var views clitexpack.ViewsResult
	if err := json.Unmarshal([]byte(text), &views); err != nil || res.IsError {
		t.Fatalf("isError %v, %v: %s", res.IsError, err, text)
	}
	clitest2.AssertImageContent(t, res, filepath.Join(dir, views.File))
}

func TestMCPCallErrors(t *testing.T) {
	cs := clitest4.McpSession(t)
	for _, c := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"check", map[string]any{}, "give path or text"},
		{"build", map[string]any{"text": "version: 1\n"}, "path must name"},
		{"build", map[string]any{"path": "a.scene.yaml", "text": "version: 4\n"}, "build takes"},
		{"inspect", map[string]any{"path": "x.scene.yaml", "dir": filepath.Join(t.TempDir(), "missing")}, "missing"},
	} {
		res, text := clitest2.CallTool(t, cs, c.tool, c.args)
		if !res.IsError || !strings.Contains(text, c.want) {
			t.Errorf("%s %v: isError %v, %q", c.tool, c.args, res.IsError, text)
		}
	}
	if res, text := clitest2.CallTool(t, cs, "check", map[string]any{"pathx": "a"}); !res.IsError || !strings.Contains(text, "pathx") {
		t.Errorf("unknown argument: isError %v, %q", res.IsError, text)
	}
}

// TestMCPFormatResources reads every format's reference and schema as resources: the same text kiln spec and kiln schema print, while the tool list stays as it was.
func TestMCPFormatResources(t *testing.T) {
	cs := clitest4.McpSession(t)
	ctx := context.Background()
	res, err := cs.ListResources(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	formats := 0
	for _, r := range res.Resources {
		if strings.HasPrefix(r.URI, "kiln://spec/") || strings.HasPrefix(r.URI, "kiln://schema/") {
			formats++
		}
	}
	if formats != 2*len(clibakemaps.FormatNames) {
		t.Errorf("%d format resources, want %d", formats, 2*len(clibakemaps.FormatNames))
	}
	if !strings.Contains(cs.InitializeResult().Instructions, "kiln://spec/") {
		t.Error("the server's instructions do not point at the spec resources")
	}
	for _, name := range clibakemaps.FormatNames {
		for _, kind := range []string{"spec", "schema"} {
			r, err := cs.ReadResource(ctx, &mcp.ReadResourceParams{URI: "kiln://" + kind + "/" + name})
			if err != nil {
				t.Fatalf("%s %s: %v", kind, name, err)
			}
			_, want, _ := clitest1.RunApp(t, nil, kind, name, "-full")
			if kind == "schema" {
				var b bytes.Buffer
				if err := json.Compact(&b, []byte(want)); err != nil {
					t.Fatal(err)
				}
				want = b.String()
			}
			if len(r.Contents) != 1 || r.Contents[0].Text != want {
				t.Errorf("kiln://%s/%s differs from kiln %s %s", kind, name, kind, name)
			}
		}
	}
}

// TestMCPSkill holds the skill kiln mcp serves to the one kiln skill prints: the prompt and the resource kiln://skill/SKILL.md carry its text, every file of the embedded skill directory is a resource with that file's content, and the server's instructions name both.
func TestMCPSkill(t *testing.T) {
	cs := clitest4.McpSession(t)
	ctx := context.Background()
	_, want, _ := clitest1.RunApp(t, nil, "skill")
	if want == "" {
		t.Fatal("kiln skill printed nothing")
	}
	instructions := cs.InitializeResult().Instructions
	for _, name := range []string{clibakemaps.McpSkillPrompt, clibakemaps.McpSkillURI + "SKILL.md"} {
		if !strings.Contains(instructions, name) {
			t.Errorf("the server's instructions do not name %s: %q", name, instructions)
		}
	}
	if !strings.HasPrefix(instructions, "Before authoring a model, read the prompt "+clibakemaps.McpSkillPrompt) {
		t.Errorf("the server's instructions do not start with the skill: %q", instructions)
	}

	prompts, err := cs.ListPrompts(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(prompts.Prompts) != 1 || prompts.Prompts[0].Name != clibakemaps.McpSkillPrompt {
		t.Fatalf("prompts %+v, want only %s", prompts.Prompts, clibakemaps.McpSkillPrompt)
	}
	p, err := cs.GetPrompt(ctx, &mcp.GetPromptParams{Name: clibakemaps.McpSkillPrompt})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Messages) != 1 || p.Messages[0].Role != "user" {
		t.Fatalf("prompt %s: %d messages, want one from the user", clibakemaps.McpSkillPrompt, len(p.Messages))
	}
	if tc, ok := p.Messages[0].Content.(*mcp.TextContent); !ok || tc.Text != want {
		t.Errorf("prompt %s differs from kiln skill", clibakemaps.McpSkillPrompt)
	}

	res, err := cs.ListResources(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var served []string
	for _, r := range res.Resources {
		if name, ok := strings.CutPrefix(r.URI, clibakemaps.McpSkillURI); ok {
			served = append(served, name)
		}
	}
	var files []string
	if err := fs.WalkDir(kilncli.Skill(), ".", func(name string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files = append(files, name)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	slices.Sort(served)
	slices.Sort(files)
	if !slices.Equal(served, files) {
		t.Errorf("skill resources %v, want the skill directory's files %v", served, files)
	}
	for _, name := range files {
		r, err := cs.ReadResource(ctx, &mcp.ReadResourceParams{URI: clibakemaps.McpSkillURI + name})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		data, err := fs.ReadFile(kilncli.Skill(), name)
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Contents) != 1 || r.Contents[0].Text != string(data) {
			t.Errorf("%s%s differs from the embedded skill", clibakemaps.McpSkillURI, name)
		}
	}
	r, err := cs.ReadResource(ctx, &mcp.ReadResourceParams{URI: clibakemaps.McpSkillURI + "SKILL.md"})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Contents) != 1 || r.Contents[0].Text != want || r.Contents[0].MIMEType != "text/markdown" {
		t.Errorf("%sSKILL.md differs from kiln skill", clibakemaps.McpSkillURI)
	}
}

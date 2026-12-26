package clitests8

import (
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cligen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// referenceDir is where the generated command reference is committed, from this package's directory.
var referenceDir = filepath.Join("..", "..", "..", "..", "docs", "public", "en")

// referenceHeader follows the front matter of each generated page, telling a reader of the Markdown not to edit it by hand.
const referenceHeader = "<!-- Code generated from kiln's command table by `go test ./internal/cli/clitests8 -run TestReference -update` in apps/kiln. DO NOT EDIT. -->\n"

// referenceIntro opens the overview: where each command is, and what holds for every command, which the per-command sections do not repeat.
const referenceIntro = "The commands of `kiln`, with their usage lines and flags, generated from the command table so they always match `kiln help`. The mesh and texture tools, named `mesh…` and `tex…`, are on [Mesh commands](cli-reference-mesh.md) and [Texture commands](cli-reference-texture.md), and the procedural generators `kiln gen` runs on [Mesh generators](cli-reference-gen-mesh.md), [Kit generators](cli-reference-gen-kit.md) and [Texture generators](cli-reference-gen-texture.md); this page holds the rest.\n\nFor every command, flags may come before or after the scene file (`kiln check scene.yaml -json`), and `--` ends the flags. Exit codes: 0 for success or help, 1 when the command fails or reports an error-severity diagnostic, 2 when it is called wrongly. With `-json`, stdout carries exactly one JSON document, also on failure. [Authoring scenes](authoring.md) explains the files these commands read and every diagnostic code they report."

// referencePage is one page of the generated command reference. The table has no category field, so a command's page follows from its name: one page per prefix, the overview for the rest, which keeps a command findable from its name alone.
type referencePage struct {
	file, title, description string
	order                    int
	prefix                   string // the name prefix of the commands the page holds; "" for the overview, which holds every command no other page does
	intro                    string
}

// referencePages are the generated pages in the order nsgo.dev's sidebar shows them, the overview first.
var referencePages = []referencePage{
	{
		file: "cli-reference.md", title: "Command reference", order: 50,
		description: "Every kiln command but the mesh and texture families, with its usage line and flags, generated from the command table.",
		intro:       referenceIntro,
	},
	{
		file: "cli-reference-mesh.md", title: "Mesh commands", order: 51, prefix: "mesh",
		description: "The kiln mesh commands, the tools that edit, inspect and repair meshes, with their usage lines and flags, generated from the command table.",
		intro:       "Every `kiln mesh…` command, with its usage line and flags: the tools that edit, inspect and repair meshes. The procedural mesh generators are on [Mesh generators](cli-reference-gen-mesh.md), and the [Command reference](cli-reference.md) covers flags, exit codes and `-json` output for every command, and lists the rest.",
	},
	{
		file: "cli-reference-texture.md", title: "Texture commands", order: 52, prefix: "tex",
		description: "The kiln tex commands, the tools that filter, pack, bake and audit textures, with their usage lines and flags, generated from the command table.",
		intro:       "Every `kiln tex…` command, with its usage line and flags: the tools that filter, pack, bake and audit textures. The procedural texture generators are on [Texture generators](cli-reference-gen-texture.md), and the [Command reference](cli-reference.md) covers flags, exit codes and `-json` output for every command, and lists the rest.",
	},
	{
		file: "cli-reference-gen-mesh.md", title: "Mesh generators", order: 53, prefix: "gen mesh ",
		description: "The procedural mesh generators kiln gen mesh runs, each making a game-ready model from its flags alone, with their usage lines and flags, generated from the gen catalog.",
		intro:       "Every generator `kiln gen mesh <kind>` runs, with its usage line and flags. `kiln gen -list mesh` lists them and `kiln gen -search <words>` finds one; each writes JSON documents whose `command` is `gen` and whose `generator` is `mesh/<kind>`. The [Command reference](cli-reference.md) covers flags, exit codes and `-json` output for every command.",
	},
	{
		file: "cli-reference-gen-kit.md", title: "Kit generators", order: 54, prefix: "gen kit ",
		description: "The procedural generators of themed sets and whole places kiln gen kit runs, each working from its flags alone, with their usage lines and flags, generated from the gen catalog.",
		intro:       "Every generator `kiln gen kit <kind>` runs, with its usage line and flags: themed sets, such as a tavern's furniture, and whole places, most with a companion scene. `kiln gen -list kit` lists them and `kiln gen -search <words>` finds one; each writes JSON documents whose `command` is `gen` and whose `generator` is `kit/<kind>`. The [Command reference](cli-reference.md) covers flags, exit codes and `-json` output for every command.",
	},
	{
		file: "cli-reference-gen-texture.md", title: "Texture generators", order: 55, prefix: "gen tex ",
		description: "The procedural texture generators kiln gen tex runs, each making a texture or PBR material from its flags alone, with their usage lines and flags, generated from the gen catalog.",
		intro:       "Every generator `kiln gen tex <kind>` runs, with its usage line and flags. `kiln gen -list tex` lists them and `kiln gen -search <words>` finds one; each writes JSON documents whose `command` is `gen` and whose `generator` is `tex/<kind>`. The [Command reference](cli-reference.md) covers flags, exit codes and `-json` output for every command.",
	},
}

// frontMatter opens the page with what nsgo.dev's docs site reads: its title, description and place in the sidebar.
func (p referencePage) frontMatter() string {
	return fmt.Sprintf("---\ntitle: %s\ndescription: %s\ngroup: Reference\norder: %d\n---\n", p.title, p.description, p.order)
}

// referencePageOf returns the index in referencePages of the page that documents the command name.
func referencePageOf(name string) int {
	for i, p := range referencePages {
		if p.prefix != "" && strings.HasPrefix(name, p.prefix) {
			return i
		}
	}
	return 0
}

// flagSpec is one flag of a command as the reference shows it.
type flagSpec struct {
	name, valueName, usage, def string
}

// commandSpec is one command as the reference shows it.
type commandSpec struct {
	name, usage, summary string
	note                 string // the Markdown paragraph naming the command to prefer, or the duplicates it is preferred over; "" for most commands
	flags                []flagSpec
}

// commandSpecs reads every command in the table, then help, then every generator of kiln gen's catalog, by defining each command's flags on a flag set of its own; the function define returns is never run.
func commandSpecs() []commandSpec {
	specs := make([]commandSpec, 0, len(cliassetgraph.Commands)+1+len(cligen.Catalog))
	for _, c := range slices.Concat(cliassetgraph.Commands, []*cliassemble2.Command{cliassetgraph.HelpCommand}) {
		specs = append(specs, specOf(c))
	}
	for _, g := range cligen.Catalog {
		specs = append(specs, specOf(g.Named()))
	}
	return specs
}

// specOf reads the command c as the reference shows it.
func specOf(c *cliassemble2.Command) commandSpec {
	fs := flag.NewFlagSet("kiln "+c.Name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	c.Define(&cliassemble2.App{Stdin: strings.NewReader(""), Stdout: io.Discard, Stderr: io.Discard}, fs)
	s := commandSpec{name: c.Name, usage: c.Usage(fs), summary: c.Summary, note: preferenceNote(c.Name)}
	fs.VisitAll(func(f *flag.Flag) {
		valueName, usage := flag.UnquoteUsage(f)
		s.flags = append(s.flags, flagSpec{name: f.Name, valueName: valueName, usage: usage, def: defaultText(f)})
	})
	return s
}

// preferenceNote returns the Markdown form of the paragraph kiln help shows about the command name's place among duplicates: the command to prefer and why, or the commands it is preferred over.
func preferenceNote(name string) string {
	if d, ok := clicore.DuplicateOf(name); ok {
		return fmt.Sprintf("Prefer `kiln %s`: %s.", d.Preferred, mdEscape(d.Why))
	}
	if names := clicore.DuplicatedBy(name); len(names) > 0 {
		return "Preferred over " + clicore.JoinCommands(names, "`kiln ", "`") + "."
	}
	return ""
}

// defaultText returns f's default, or "" when it is its type's zero value, which kiln help leaves out as flag.PrintDefaults does.
func defaultText(f *flag.Flag) string {
	t := reflect.TypeOf(f.Value)
	var zero reflect.Value
	if t.Kind() == reflect.Pointer {
		zero = reflect.New(t.Elem())
	} else {
		zero = reflect.Zero(t)
	}
	if v, ok := zero.Interface().(flag.Value); ok && v.String() == f.DefValue {
		return ""
	}
	return f.DefValue
}

// writeReference returns the Markdown command reference for specs, one page per file of referencePages, each command on its page in the table's order.
func writeReference(specs []commandSpec) map[string]string {
	bs := make([]strings.Builder, len(referencePages))
	for i, p := range referencePages {
		fmt.Fprintf(&bs[i], "%s\n%s\n%s\n", p.frontMatter(), referenceHeader, p.intro)
	}
	for _, s := range specs {
		writeCommand(&bs[referencePageOf(s.name)], s)
	}
	pages := make(map[string]string, len(referencePages))
	for i, p := range referencePages {
		pages[p.file] = bs[i].String()
	}
	return pages
}

// writeCommand writes the section of one command.
func writeCommand(b *strings.Builder, s commandSpec) {
	fmt.Fprintf(b, "\n## kiln %s\n\n%s.\n\n", s.name, mdEscape(s.summary))
	if s.note != "" {
		fmt.Fprintf(b, "%s\n\n", s.note)
	}
	fmt.Fprintf(b, "```sh\n%s\n```\n\n", s.usage)
	if len(s.flags) == 0 {
		b.WriteString("No flags.\n")
		return
	}
	b.WriteString("| Flag | Default | Description |\n| --- | --- | --- |\n")
	for _, f := range s.flags {
		name := "-" + f.name
		if f.valueName != "" {
			name += " " + f.valueName
		}
		def := ""
		if f.def != "" {
			def = codeSpan(f.def)
		}
		fmt.Fprintf(b, "| %s | %s | %s |\n", codeSpan(name), def, mdEscape(f.usage))
	}
}

// mdEscape escapes the characters of s that Markdown, or a GFM table cell, would otherwise read as markup.
func mdEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, "|", `\|`, "`", "\\`", "*", `\*`, "_", `\_`, "<", `\<`, "[", `\[`, "]", `\]`).Replace(s)
}

// codeSpan returns s as a Markdown code span, fenced with more backticks than s holds in a row and padded when s starts or ends with one, and with any | escaped for a table cell.
func codeSpan(s string) string {
	run, longest := 0, 0
	for _, r := range s {
		if r == '`' {
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}
	fence := strings.Repeat("`", longest+1)
	if strings.HasPrefix(s, "`") || strings.HasSuffix(s, "`") || strings.TrimSpace(s) == "" {
		s = " " + s + " "
	}
	return fence + strings.ReplaceAll(s, "|", `\|`) + fence
}

// TestReference keeps the reference pages in docs/public/en equal to what the command table generates; run it with -update to rewrite them after changing a command.
func TestReference(t *testing.T) {
	pages := writeReference(commandSpecs())
	if *clitest1.Update {
		for _, p := range referencePages {
			if err := os.WriteFile(filepath.Join(referenceDir, p.file), []byte(pages[p.file]), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return
	}
	for _, p := range referencePages {
		path := filepath.Join(referenceDir, p.file)
		got, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("%v (run go test ./internal/cli/clitests8 -run TestReference -update to generate it)", err)
			continue
		}
		if string(got) != pages[p.file] {
			t.Errorf("%s is out of date with the command table; run go test ./internal/cli/clitests8 -run TestReference -update", path)
		}
	}
	// A page left over from an earlier split would still be published.
	committed, err := filepath.Glob(filepath.Join(referenceDir, "cli-reference*.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range committed {
		if _, ok := pages[filepath.Base(path)]; !ok {
			t.Errorf("%s is not generated from the command table; delete it", path)
		}
	}
}

// referenceSections returns every command section of the pages: for each command name, the files whose sections document it, and each file's section text.
func referenceSections(pages map[string]string) (files map[string][]string, sections map[string]string) {
	files, sections = map[string][]string{}, map[string]string{}
	names := slices.Sorted(maps.Keys(pages))
	for _, file := range names {
		page := pages[file]
		for {
			start := strings.Index(page, "\n## kiln ")
			if start < 0 {
				break
			}
			page = page[start+len("\n## kiln "):]
			name, rest, _ := strings.Cut(page, "\n")
			section := rest
			if next := strings.Index(section, "\n## "); next >= 0 {
				section = section[:next]
			}
			files[name] = append(files[name], file)
			sections[file+"#"+name] = section
			page = rest
		}
	}
	return files, sections
}

// referenceCoverage reports every command the pages do not document exactly once, and every section of a command specs do not hold.
func referenceCoverage(pages map[string]string, specs []commandSpec) []string {
	files, _ := referenceSections(pages)
	var problems []string
	known := map[string]bool{}
	for _, s := range specs {
		known[s.name] = true
		if n := len(files[s.name]); n != 1 {
			problems = append(problems, fmt.Sprintf("kiln %s has %d sections, want 1: %v", s.name, n, files[s.name]))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if !known[name] {
			problems = append(problems, fmt.Sprintf("%v document kiln %s, which is not a command", files[name], name))
		}
	}
	return problems
}

// TestReferenceCoversEveryCommandAndFlag checks the generated pages themselves: each opens with its front matter and header, and every command has exactly one section across them, on its page, with its usage line and a row per flag.
func TestReferenceCoversEveryCommandAndFlag(t *testing.T) {
	specs := commandSpecs()
	if len(specs) != len(cliassetgraph.Commands)+1+len(cligen.Catalog) {
		t.Fatalf("%d specs for %d commands plus help and %d generators", len(specs), len(cliassetgraph.Commands), len(cligen.Catalog))
	}
	pages := writeReference(specs)
	if len(pages) != len(referencePages) {
		t.Fatalf("%d pages for %d files", len(pages), len(referencePages))
	}
	for _, p := range referencePages {
		if !strings.HasPrefix(pages[p.file], p.frontMatter()+"\n"+referenceHeader+"\n") {
			t.Errorf("%s does not start with its front matter and header", p.file)
		}
		if p.prefix != "" && !strings.Contains(referencePages[0].intro, "]("+p.file+")") {
			t.Errorf("the overview does not link to %s", p.file)
		}
	}
	for _, problem := range referenceCoverage(pages, specs) {
		t.Error(problem)
	}
	_, sections := referenceSections(pages)
	for _, s := range specs {
		file := referencePages[referencePageOf(s.name)].file
		section, ok := sections[file+"#"+s.name]
		if !ok {
			t.Errorf("kiln %s is not on %s", s.name, file)
			continue
		}
		if !strings.Contains(section, "```sh\n"+s.usage+"\n```") {
			t.Errorf("%s section lacks its usage line:\n%s", s.name, section)
		}
		for _, f := range s.flags {
			if !strings.Contains(section, "| `-"+f.name) {
				t.Errorf("%s section lacks -%s:\n%s", s.name, f.name, section)
			}
		}
		if len(s.flags) == 0 && !strings.Contains(section, "No flags.") {
			t.Errorf("%s section neither lists flags nor says it has none:\n%s", s.name, section)
		}
	}
	// The usage lines must be the ones kiln help prints.
	commands := slices.Clone(cliassetgraph.Commands)
	for _, g := range cligen.Catalog {
		commands = append(commands, g.Named())
	}
	for _, c := range commands {
		_, stdout, _ := clitest1.RunCapture(t, append([]string{"help"}, strings.Fields(c.Name)...)...)
		usage := strings.TrimPrefix(strings.SplitN(stdout, "\n", 2)[0], "usage: ")
		if !strings.Contains(sections[referencePages[referencePageOf(c.Name)].file+"#"+c.Name], "```sh\n"+usage+"\n```") {
			t.Errorf("kiln help %s prints a usage line its section does not hold: %q", c.Name, stdout)
		}
	}
}

// TestReferenceCoverage pins that a command missing from every page, or documented twice, is reported, as is a section of no command.
func TestReferenceCoverage(t *testing.T) {
	specs := []commandSpec{{name: "render"}, {name: "gen mesh tree"}, {name: "gen tex wood"}}
	section := func(name string) string { return "\n## kiln " + name + "\n\nSummary.\n" }
	pages := map[string]string{
		"cli-reference.md":             "intro\n" + section("render") + section("gone"),
		"cli-reference-gen-mesh.md":    "intro\n" + section("gen mesh tree"),
		"cli-reference-gen-texture.md": "intro\n" + section("gen mesh tree"),
	}
	got := referenceCoverage(pages, specs)
	want := []string{
		"kiln gen mesh tree has 2 sections, want 1: [cli-reference-gen-mesh.md cli-reference-gen-texture.md]",
		"kiln gen tex wood has 0 sections, want 1: []",
		"[cli-reference.md] document kiln gone, which is not a command",
	}
	if !slices.Equal(got, want) {
		t.Errorf("referenceCoverage = %q, want %q", got, want)
	}
	if got := referenceCoverage(writeReference(specs), specs); got != nil {
		t.Errorf("the generated pages: %q", got)
	}
}

// TestReferencePageOf pins which page documents a command: its name's prefix, else the overview.
func TestReferencePageOf(t *testing.T) {
	cases := map[string]string{
		"render":        "cli-reference.md",
		"help":          "cli-reference.md",
		"remesh":        "cli-reference.md",
		"mesh":          "cli-reference-mesh.md",
		"meshclean":     "cli-reference-mesh.md",
		"gen mesh tree": "cli-reference-gen-mesh.md",
		"gen":           "cli-reference.md",
		"texture":       "cli-reference-texture.md",
		"texblur":       "cli-reference-texture.md",
		"gen kit farm":  "cli-reference-gen-kit.md",
		"gen tex wood":  "cli-reference-gen-texture.md",
		"bakemaps":      "cli-reference.md",
		"vertexpack":    "cli-reference.md",
	}
	for name, want := range cases {
		if got := referencePages[referencePageOf(name)].file; got != want {
			t.Errorf("kiln %s is on %s, want %s", name, got, want)
		}
	}
}

// TestReferenceDefaults pins how defaults are shown: zero values are left out, as kiln help does.
func TestReferenceDefaults(t *testing.T) {
	defaults := map[string]map[string]string{}
	for _, s := range commandSpecs() {
		defaults[s.name] = map[string]string{}
		for _, f := range s.flags {
			defaults[s.name][f.name] = f.def
		}
	}
	cases := []struct{ command, flag, want string }{
		{"render", "size", "960x540"},
		{"render", "ss", "1"},
		{"render", "json", ""},
		{"render", "o", ""},
		{"frames", "sheet", "true"},
		{"frames", "gif", ""},
		{"inspect", "t", ""},
	}
	for _, c := range cases {
		got, ok := defaults[c.command][c.flag]
		if !ok {
			t.Errorf("kiln %s has no -%s", c.command, c.flag)
			continue
		}
		if got != c.want {
			t.Errorf("kiln %s -%s default = %q, want %q", c.command, c.flag, got, c.want)
		}
	}
}

func TestCodeSpan(t *testing.T) {
	cases := map[string]string{
		"-size WxH": "`-size WxH`",
		"a`b":       "``a`b``",
		"`x":        "`` `x ``",
		"a|b":       "`a\\|b`",
		" ":         "`   `",
	}
	for in, want := range cases {
		if got := codeSpan(in); got != want {
			t.Errorf("codeSpan(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMDEscape(t *testing.T) {
	if got, want := mdEscape(`a|b *c* _d_ <e> [f] \g`+"`h`"), `a\|b \*c\* \_d\_ \<e> \[f\] \\g`+"\\`h\\`"; got != want {
		t.Errorf("mdEscape = %q, want %q", got, want)
	}
}

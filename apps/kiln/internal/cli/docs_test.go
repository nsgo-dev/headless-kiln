package cli

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scenewaterbody"
)

// Paths of the documents the tests read, from this package's directory.
var (
	repoRoot     = filepath.Join("..", "..", "..", "..")
	moduleRoot   = filepath.Join("..", "..")
	authoringDoc = filepath.Join(repoRoot, "docs", "public", "en", "authoring.md")
	assetsDoc    = filepath.Join(repoRoot, "docs", "public", "en", "assets.md")
	generateDoc  = filepath.Join(repoRoot, "docs", "public", "en", "generate.md")
	publicDocs   = filepath.Join(repoRoot, "docs", "public")
	readmeEN     = filepath.Join(repoRoot, "README.md")
	readmeZH     = filepath.Join(repoRoot, "README.zh-CN.md")
	pelicanDoc   = filepath.Join(moduleRoot, "examples", "pelican", "README.md")
	hopDoc       = filepath.Join(moduleRoot, "examples", "hop", "README.md")
)

// mdBlock is one fenced code block of a Markdown document.
type mdBlock struct {
	lang   string
	marker string // the text of a <!-- kiln: ... --> comment on the line before the fence, if any
	body   string
	line   int // 1-based line of the opening fence
}

var markerRE = regexp.MustCompile(`^<!-- kiln: (.+) -->$`)

// parseBlocks returns the fenced code blocks of a Markdown document in order.
func parseBlocks(t *testing.T, path string) []mdBlock {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(data), "\n")
	var blocks []mdBlock
	marker := ""
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if m := markerRE.FindStringSubmatch(line); m != nil {
			marker = m[1]
			continue
		}
		if !strings.HasPrefix(line, "```") {
			if strings.TrimSpace(line) != "" && marker != "" {
				t.Fatalf("%s:%d: a kiln marker must be followed directly by a code block", path, i)
			}
			continue
		}
		b := mdBlock{lang: strings.TrimPrefix(line, "```"), marker: marker, line: i + 1}
		marker = ""
		var body []string
		for i++; i < len(lines) && lines[i] != "```"; i++ {
			body = append(body, lines[i])
		}
		if i == len(lines) {
			t.Fatalf("%s:%d: code block is not closed", path, b.line)
		}
		b.body = strings.Join(body, "\n") + "\n"
		blocks = append(blocks, b)
	}
	return blocks
}

// snippet is a YAML file of the authoring guide and what kiln check must say about it.
type snippet struct {
	file   string
	scene  string   // for a cutscene, the scene it is checked against
	flags  []string // for a cutscene, extra flags of kiln check, such as -loop
	expect []string // codes check must report; any other warning or error fails the test
	export string   // for a scene, the .glb kiln export writes from it once it is checked, so a later snippet can load it as a model
	line   int
}

// parseMarker reads a YAML block's marker: the file name, then optional scene=<file>, flags=<flag,...>, expect=<code,...> and export=<file.glb>.
func parseMarker(t *testing.T, b mdBlock) snippet {
	t.Helper()
	fields := strings.Fields(b.marker)
	if len(fields) == 0 {
		t.Fatalf("authoring.md:%d: a YAML block needs a <!-- kiln: <file> --> marker", b.line)
	}
	s := snippet{file: fields[0], line: b.line}
	for _, f := range fields[1:] {
		key, value, ok := strings.Cut(f, "=")
		switch {
		case ok && key == "scene":
			s.scene = value
		case ok && key == "flags":
			s.flags = strings.Split(value, ",")
		case ok && key == "expect":
			s.expect = strings.Split(value, ",")
		case ok && key == "export" && strings.HasSuffix(fields[0], ".scene.yaml"):
			s.export = value
		default:
			t.Fatalf("authoring.md:%d: unknown marker field %q", b.line, f)
		}
	}
	return s
}

// TestAuthoringSnippets writes every YAML block of the authoring guide to a directory under the names their markers give, runs kiln check on each scene and each cutscene and kiln sculpt on each sculpt file, in the guide's order, and requires exactly the findings the marker expects; a scene marked export=<file.glb> is then exported there for the snippets after it. Every text block marked as output must be what kiln prints for its command.
func TestAuthoringSnippets(t *testing.T) {
	blocks := parseBlocks(t, authoringDoc)
	dir := t.TempDir()
	var snippets []snippet
	type output struct {
		args []string
		want string
		line int
	}
	var outputs []output
	seen := map[string]bool{}
	for _, b := range blocks {
		switch b.lang {
		case "yaml":
			s := parseMarker(t, b)
			if seen[s.file] {
				t.Fatalf("authoring.md:%d: %s is written twice", b.line, s.file)
			}
			seen[s.file] = true
			path := filepath.Join(dir, filepath.FromSlash(s.file))
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(b.body), 0o644); err != nil {
				t.Fatal(err)
			}
			snippets = append(snippets, s)
		case "text":
			args, ok := strings.CutPrefix(b.marker, "output ")
			if !ok {
				t.Fatalf("authoring.md:%d: a text block needs a <!-- kiln: output <command> --> marker", b.line)
			}
			outputs = append(outputs, output{args: strings.Fields(args), want: b.body, line: b.line})
		default:
			if b.marker != "" {
				t.Fatalf("authoring.md:%d: a kiln marker on a %q block", b.line, b.lang)
			}
		}
	}
	t.Chdir(dir)

	checked := 0
	for _, s := range snippets {
		var args []string
		switch {
		case strings.HasSuffix(s.file, ".scene.yaml"):
			args = []string{"check", s.file, "-json"}
		case strings.HasSuffix(s.file, ".cutscene.yaml"):
			if s.scene == "" {
				t.Fatalf("authoring.md:%d: cutscene %s needs scene=<file> in its marker", s.line, s.file)
			}
			args = append([]string{"check", s.scene, "-anim", s.file, "-json"}, s.flags...)
		case strings.HasSuffix(s.file, ".sculpt.yaml"):
			if s.scene != "" {
				t.Fatalf("authoring.md:%d: sculpt file %s takes no scene=<file>", s.line, s.file)
			}
			args = append([]string{"sculpt", s.file, "-o", strings.TrimSuffix(s.file, ".sculpt.yaml") + ".glb", "-json"}, s.flags...)
		case strings.HasSuffix(s.file, ".cad.yaml"):
			if s.scene != "" {
				t.Fatalf("authoring.md:%d: cad file %s takes no scene=<file>", s.line, s.file)
			}
			args = append([]string{"cad", s.file, "-o", strings.TrimSuffix(s.file, ".cad.yaml") + ".glb", "-json"}, s.flags...)
		case strings.HasSuffix(s.file, ".texture.yaml"):
			args = append([]string{"texture", s.file, "-o", strings.TrimSuffix(s.file, ".texture.yaml"), "-json"}, s.flags...)
		case strings.HasSuffix(s.file, ".reference.yaml"):
			// A reference file is parsed strictly; its images are read only by kiln compare, so the guide's need not exist.
			if s.scene != "" || s.flags != nil {
				t.Fatalf("authoring.md:%d: reference file %s takes no scene or flags", s.line, s.file)
			}
			checked++
			data, err := os.ReadFile(s.file)
			if err != nil {
				t.Fatal(err)
			}
			_, ds := sceneparams.ParseReference(s.file, data)
			got := map[string]bool{}
			for _, d := range ds {
				got[d.Code] = true
				if !slices.Contains(s.expect, d.Code) {
					t.Errorf("authoring.md:%d: %s: unexpected %s", s.line, s.file, d.String())
				}
			}
			for _, c := range s.expect {
				if !got[c] {
					t.Errorf("authoring.md:%d: %s: ParseReference does not report %s", s.line, s.file, c)
				}
			}
			continue
		case strings.HasSuffix(s.file, ".rules.yaml"):
			// A kiln scatter -rules file is parsed strictly; the assets and zone files it names need not exist.
			if s.scene != "" || s.flags != nil || s.expect != nil {
				t.Fatalf("authoring.md:%d: rules file %s takes no scene, flags or expect", s.line, s.file)
			}
			checked++
			data, err := os.ReadFile(s.file)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := scenewaterbody.ParseScatterRules(data); err != nil {
				t.Errorf("authoring.md:%d: %s: %v", s.line, s.file, err)
			}
			continue
		case strings.HasSuffix(s.file, ".roadnet.yaml"):
			// A kiln roadnet network names no other file, so it is built.
			if s.scene != "" || s.flags != nil || s.expect != nil {
				t.Fatalf("authoring.md:%d: network %s takes no scene, flags or expect", s.line, s.file)
			}
			checked++
			if code, stdout, stderr := runApp(t, nil, "roadnet", s.file, "-o", strings.TrimSuffix(s.file, ".roadnet.yaml")+".glb", "-json"); code != ExitOK {
				t.Errorf("authoring.md:%d: kiln roadnet %s: exit %d\n%s\n%s", s.line, s.file, code, stdout, stderr)
			}
			continue
		default:
			if s.scene != "" || s.flags != nil || s.expect != nil {
				t.Fatalf("authoring.md:%d: %s is not checked, so its marker takes no scene, flags or expect", s.line, s.file)
			}
			continue
		}
		checked++
		code, stdout, stderr := runApp(t, nil, args...)
		var doc checkResult
		decodeOne(t, stdout, &doc)
		got := map[string]bool{}
		hasError := false
		for _, d := range doc.Diagnostics {
			got[d.Code] = true
			hasError = hasError || d.Severity == diag.Error
			if d.Severity != diag.Info && !slices.Contains(s.expect, d.Code) {
				t.Errorf("authoring.md:%d: %s: unexpected %s", s.line, s.file, d.String())
			}
		}
		for _, c := range s.expect {
			if !got[c] {
				t.Errorf("authoring.md:%d: %s: check does not report %s", s.line, s.file, c)
			}
		}
		if want := map[bool]int{false: ExitOK, true: ExitFailed}[hasError]; code != want {
			t.Errorf("authoring.md:%d: %s: exit %d, want %d; stderr %q", s.line, s.file, code, want, stderr)
		}
		if s.export != "" {
			if code, stdout, stderr := runApp(t, nil, "export", s.file, "-o", s.export, "-json"); code != ExitOK {
				t.Errorf("authoring.md:%d: kiln export %s -o %s: exit %d\n%s\n%s", s.line, s.file, s.export, code, stdout, stderr)
			}
		}
	}
	if checked < 4 {
		t.Errorf("only %d YAML blocks were checked; the guide's markers were not read", checked)
	}

	for _, o := range outputs {
		_, stdout, _ := runApp(t, nil, o.args...)
		if stdout != o.want {
			t.Errorf("authoring.md:%d: kiln %s prints\n%s\nbut the guide shows\n%s", o.line, strings.Join(o.args, " "), stdout, o.want)
		}
	}
	if len(outputs) == 0 {
		t.Error("the guide shows no command output")
	}
}

// diagCodes returns the value of every Code constant the diag package declares.
func diagCodes(t *testing.T) []string {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), filepath.Join("..", "diag", "diag.go"), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var codes []string
	for _, decl := range f.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.CONST {
			continue
		}
		for _, spec := range gd.Specs {
			vs := spec.(*ast.ValueSpec)
			for i, name := range vs.Names {
				if !strings.HasPrefix(name.Name, "Code") || i >= len(vs.Values) {
					continue
				}
				lit, ok := vs.Values[i].(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					t.Fatalf("diag.%s is not a string literal", name.Name)
				}
				v, err := strconv.Unquote(lit.Value)
				if err != nil {
					t.Fatal(err)
				}
				codes = append(codes, v)
			}
		}
	}
	return codes
}

// TestAuthoringCodeTable keeps the guide's table of diagnostic codes equal to the codes the diag package declares, one row each.
func TestAuthoringCodeTable(t *testing.T) {
	data, err := os.ReadFile(authoringDoc)
	if err != nil {
		t.Fatal(err)
	}
	_, table, ok := strings.Cut(string(data), "\n## Diagnostic codes\n")
	if !ok {
		t.Fatal("authoring.md has no Diagnostic codes section")
	}
	if next := strings.Index(table, "\n## "); next >= 0 {
		table = table[:next]
	}
	row := regexp.MustCompile("(?m)^\\| `([a-z0-9-]+)` \\| ([a-z ]+) \\| ([a-z ]+) \\| .+ \\|$")
	documented := map[string]int{}
	for _, m := range row.FindAllStringSubmatch(table, -1) {
		documented[m[1]]++
		for _, sev := range strings.Split(m[3], " or ") {
			if sev != diag.Error && sev != diag.Warning && sev != diag.Info {
				t.Errorf("%s: unknown severity %q", m[1], sev)
			}
		}
	}
	codes := diagCodes(t)
	if len(codes) < 40 {
		t.Fatalf("read only %d codes from diag.go", len(codes))
	}
	for _, c := range codes {
		if documented[c] != 1 {
			t.Errorf("code %s has %d rows in the guide's table, want 1", c, documented[c])
		}
	}
	for c := range documented {
		if !slices.Contains(codes, c) {
			t.Errorf("the guide documents %s, which diag does not declare", c)
		}
	}
}

// TestDocCommands parses every kiln command line in the documentation with the command's own flags, so a renamed command or flag fails here; where a document's commands run from apps/kiln, the files they name must exist.
func TestDocCommands(t *testing.T) {
	docs := []struct {
		path string
		base string // directory the commands run from, when their files are in the repository
	}{
		{readmeEN, moduleRoot},
		{readmeZH, moduleRoot},
		{pelicanDoc, moduleRoot},
		{hopDoc, moduleRoot},
		{authoringDoc, ""},
		{assetsDoc, ""},
		{generateDoc, ""},
		{filepath.Join(publicDocs, "en", "index.md"), ""},
		{filepath.Join(publicDocs, "en", "getting-started.md"), moduleRoot},
		{filepath.Join(publicDocs, "zh", "getting-started.md"), moduleRoot},
	}
	total := 0
	for _, d := range docs {
		for _, b := range parseBlocks(t, d.path) {
			if b.lang != "sh" {
				continue
			}
			for _, line := range strings.Split(b.body, "\n") {
				line, _, _ = strings.Cut(line, "#")
				line = strings.TrimSpace(line)
				line = strings.Replace(line, "go run ./cmd/kiln ", "kiln ", 1)
				args, ok := strings.CutPrefix(line, "kiln ")
				if !ok {
					continue
				}
				total++
				checkDocCommand(t, d.path, d.base, strings.Fields(args))
			}
		}
	}
	if total < 10 {
		t.Errorf("found only %d kiln command lines in the documentation", total)
	}
}

// checkDocCommand parses one documented command line, args without the leading kiln.
func checkDocCommand(t *testing.T, doc, base string, args []string) {
	t.Helper()
	where := filepath.Base(doc) + ": kiln " + strings.Join(args, " ")
	if args[0] == "help" {
		return
	}
	c := lookup(args[0])
	if c == nil {
		t.Errorf("%s: no command %q", where, args[0])
		return
	}
	fs := newFlagSet(c, io.Discard)
	c.define(&app{stdin: strings.NewReader(""), stdout: io.Discard, stderr: io.Discard}, fs)
	positional, err := parseInterspersed(fs, args[1:])
	if err != nil {
		t.Errorf("%s: %v", where, err)
		return
	}
	if base == "" {
		return
	}
	files := positional
	if f := fs.Lookup("anim"); f != nil && f.Value.String() != "" {
		files = append(files, f.Value.String())
	}
	for _, f := range files {
		if _, err := os.Stat(filepath.Join(base, filepath.FromSlash(f))); err != nil {
			t.Errorf("%s: %v", where, err)
		}
	}
}

// mdLink matches a Markdown link or image target, and htmlLink matches HTML href/src attributes.
var (
	mdLink   = regexp.MustCompile(`\]\(([^)\s]+)\)`)
	htmlLink = regexp.MustCompile(`\b(?:href|src)="([^"]+)"`)
)

// TestReadmesEquivalent checks what can be compared between README.md and its Chinese translation without reading the prose: the same headings at the same levels, the same code blocks and the same link and image targets, in order.
func TestReadmesEquivalent(t *testing.T) {
	read := func(path string) string {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	en, zh := read(readmeEN), read(readmeZH)

	levels := func(doc string) []string {
		var out []string
		inCode := false
		for _, line := range strings.Split(doc, "\n") {
			if strings.HasPrefix(line, "```") {
				inCode = !inCode
			}
			if !inCode && strings.HasPrefix(line, "#") {
				level, _, _ := strings.Cut(line, " ")
				out = append(out, level)
			}
		}
		return out
	}
	if a, b := levels(en), levels(zh); !slices.Equal(a, b) {
		t.Errorf("heading levels differ: %v vs %v", a, b)
	}

	bodies := func(path string) []string {
		var out []string
		for _, b := range parseBlocks(t, path) {
			out = append(out, b.lang+"\n"+b.body)
		}
		return out
	}
	if a, b := bodies(readmeEN), bodies(readmeZH); !slices.Equal(a, b) {
		t.Errorf("code blocks differ:\n%q\nvs\n%q", a, b)
	}

	links := func(doc string) []string {
		var out []string
		for _, re := range []*regexp.Regexp{mdLink, htmlLink} {
			for _, m := range re.FindAllStringSubmatch(doc, -1) {
				if m[1] != "README.md" && m[1] != "README.zh-CN.md" {
					out = append(out, m[1])
				}
			}
		}
		return out
	}
	normBanner := func(s string) string {
		if strings.HasPrefix(s, ".github/banner/en-") {
			return ".github/banner/<lang>-" + strings.TrimPrefix(s, ".github/banner/en-")
		}
		if strings.HasPrefix(s, ".github/banner/zh-") {
			return ".github/banner/<lang>-" + strings.TrimPrefix(s, ".github/banner/zh-")
		}
		return s
	}
	a, b := links(en), links(zh)
	aNorm, bNorm := make([]string, len(a)), make([]string, len(b))
	for i, s := range a {
		aNorm[i] = normBanner(s)
	}
	for i, s := range b {
		bNorm[i] = normBanner(s)
	}
	if !slices.Equal(aNorm, bNorm) {
		t.Errorf("link targets differ:\n%v\nvs\n%v", a, b)
	}
	if !slices.Contains(a, "docs/images/pelican.gif") {
		t.Error("README.md does not show docs/images/pelican.gif")
	}
	for _, target := range append(append([]string(nil), a...), b...) {
		if strings.Contains(target, "://") {
			continue
		}
		if _, err := os.Stat(filepath.Join(repoRoot, filepath.FromSlash(target))); err != nil {
			t.Errorf("README link %s: %v", target, err)
		}
	}
	hasZH := strings.Contains(en, "[简体中文](README.zh-CN.md)") || strings.Contains(en, `href="README.zh-CN.md"`)
	hasEN := strings.Contains(zh, "[English](README.md)") || strings.Contains(zh, `href="README.md"`)
	if !hasZH || !hasEN {
		t.Error("the READMEs do not link to each other")
	}
}

// TestParseBlocks pins the Markdown reading the documentation tests rely on.
func TestParseBlocks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "doc.md")
	doc := "# T\n\n<!-- kiln: a.scene.yaml expect=x,y -->\n```yaml\nversion: 4\n```\n\ntext\n\n```sh\nkiln check a.scene.yaml\n\nkiln help\n```\n"
	if err := os.WriteFile(path, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	got := parseBlocks(t, path)
	want := []mdBlock{
		{lang: "yaml", marker: "a.scene.yaml expect=x,y", body: "version: 4\n", line: 4},
		{lang: "sh", body: "kiln check a.scene.yaml\n\nkiln help\n", line: 10},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("parseBlocks = %+v, want %+v", got, want)
	}
	s := parseMarker(t, got[0])
	if s.file != "a.scene.yaml" || !slices.Equal(s.expect, []string{"x", "y"}) || s.scene != "" {
		t.Errorf("parseMarker = %+v", s)
	}
}

// fenceRE and codeSpanRE match fenced code blocks and code spans, whose text is not Markdown.
var (
	fenceRE    = regexp.MustCompile("(?ms)^```.*?^```$")
	codeSpanRE = regexp.MustCompile("`[^`\\n]*`")
)

// TestPublicDocs checks the reader docs nsgo.dev renders from docs/public/<lang>/: every page opens with the front matter the site reads, a translation is of an English page and keeps its code blocks, and every relative link leads to a page, which the site may show in English, or to a file of the repository, and to a heading of that page when it names one, such as a command of the reference pages.
func TestPublicDocs(t *testing.T) {
	langs, err := os.ReadDir(publicDocs)
	if err != nil {
		t.Fatal(err)
	}
	frontMatter := regexp.MustCompile(`\A---\ntitle: .+\ndescription: .+\ngroup: .+\norder: \d+\n---\n`)
	pages := 0
	for _, lang := range langs {
		dir := filepath.Join(publicDocs, lang.Name())
		files, err := filepath.Glob(filepath.Join(dir, "*.md"))
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range files {
			pages++
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			doc := string(data)
			if !frontMatter.MatchString(doc) {
				t.Errorf("%s does not open with title, description, group and order", path)
			}
			en := filepath.Join(publicDocs, "en", filepath.Base(path))
			if lang.Name() != "en" {
				if _, err := os.Stat(en); err != nil {
					t.Errorf("%s translates no English page: %v", path, err)
				} else {
					a, b := parseBlocks(t, en), parseBlocks(t, path)
					if len(a) != len(b) {
						t.Errorf("%s has %d code blocks, %s %d", path, len(b), en, len(a))
					} else {
						for i := range a {
							if a[i].lang != b[i].lang || a[i].body != b[i].body {
								t.Errorf("%s:%d: code block differs from %s:%d", path, b[i].line, en, a[i].line)
							}
						}
					}
				}
			}
			for _, m := range mdLink.FindAllStringSubmatch(codeSpanRE.ReplaceAllString(fenceRE.ReplaceAllString(doc, ""), ""), -1) {
				target, fragment, _ := strings.Cut(m[1], "#")
				if strings.Contains(target, "://") {
					continue
				}
				linked := path
				if target != "" {
					linked = filepath.Join(dir, filepath.FromSlash(target))
					_, errHere := os.Stat(linked)
					if errHere != nil && strings.HasSuffix(target, ".md") && !strings.Contains(target, "/") {
						linked = filepath.Join(publicDocs, "en", target)
						_, errHere = os.Stat(linked)
					}
					if errHere != nil {
						t.Errorf("%s links to %s: %v", path, m[1], errHere)
						continue
					}
				}
				checkAnchor(t, path, m[1], linked, fragment)
			}
		}
	}
	if pages < 6 {
		t.Errorf("found only %d pages under %s", pages, publicDocs)
	}
}

// TestDocAnchors checks the links of the repository's own documents that name a heading of a Markdown page, such as a command of the reference pages, so a link to a section that moved fails.
func TestDocAnchors(t *testing.T) {
	docs := []string{readmeEN, readmeZH, filepath.Join(repoRoot, "AGENTS.md"), filepath.Join(repoRoot, "ARCHITECTURE.md")}
	subjects, err := filepath.Glob(filepath.Join(repoRoot, "docs", "architecture", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range append(docs, subjects...) {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range mdLink.FindAllStringSubmatch(codeSpanRE.ReplaceAllString(fenceRE.ReplaceAllString(string(data), ""), ""), -1) {
			target, fragment, ok := strings.Cut(m[1], "#")
			if !ok || strings.Contains(target, "://") {
				continue
			}
			linked := path
			if target != "" {
				linked = filepath.Join(filepath.Dir(path), filepath.FromSlash(target))
			}
			checkAnchor(t, path, m[1], linked, fragment)
		}
	}
}

// checkAnchor fails unless the Markdown page linked has a heading whose anchor is fragment; it checks nothing for an empty fragment or a file that is not Markdown.
func checkAnchor(t *testing.T, from, link, linked, fragment string) {
	t.Helper()
	if fragment == "" || !strings.HasSuffix(linked, ".md") {
		return
	}
	data, err := os.ReadFile(linked)
	if err != nil {
		t.Errorf("%s links to %s: %v", from, link, err)
		return
	}
	if !slices.Contains(headingAnchors(string(data)), fragment) {
		t.Errorf("%s links to %s, but %s has no heading #%s", from, link, filepath.Base(linked), fragment)
	}
}

// headingAnchors returns the anchors GitHub and nsgo.dev give a page's headings: lower case, spaces as hyphens, punctuation dropped, and -1, -2 and so on after a repeated one.
func headingAnchors(doc string) []string {
	var anchors []string
	seen := map[string]int{}
	inCode := false
	for _, line := range strings.Split(doc, "\n") {
		if strings.HasPrefix(line, "```") {
			inCode = !inCode
		}
		text, ok := strings.CutPrefix(strings.TrimLeft(line, "#"), " ")
		if inCode || !ok || !strings.HasPrefix(line, "#") || len(line)-len(strings.TrimLeft(line, "#")) > 6 {
			continue
		}
		var b strings.Builder
		for _, r := range strings.ToLower(strings.TrimSpace(text)) {
			switch {
			case r == ' ':
				b.WriteRune('-')
			case r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r):
				b.WriteRune(r)
			}
		}
		anchor := b.String()
		if n := seen[anchor]; n > 0 {
			anchor += "-" + strconv.Itoa(n)
		}
		seen[b.String()]++
		anchors = append(anchors, anchor)
	}
	return anchors
}

// TestHeadingAnchors pins the anchors the link checks expect.
func TestHeadingAnchors(t *testing.T) {
	doc := "---\ntitle: x\n---\n# Title\n\n## kiln render\n\n```sh\n# not a heading\n```\n\n### Frames and `poses`, too\n\n## kiln render\n\n## 命令参考\n"
	want := []string{"title", "kiln-render", "frames-and-poses-too", "kiln-render-1", "命令参考"}
	if got := headingAnchors(doc); !slices.Equal(got, want) {
		t.Errorf("headingAnchors = %q, want %q", got, want)
	}
}

package clitests15

import (
	"bytes"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"maps"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cligen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

// commandNames knows every command and generator as it runs after kiln, such as render or gen mesh crate, with its flags.
type commandNames struct {
	sets map[string]*flag.FlagSet
	// renamed maps each flag name any command gave up to the names that replaced it, and every flag name in use to nothing.
	renamed map[string][]string
	inUse   map[string]bool
}

func newCommandNames() *commandNames {
	n := &commandNames{sets: map[string]*flag.FlagSet{}, renamed: map[string][]string{}, inUse: map[string]bool{}}
	add := func(c *cliassemble2.Command) {
		set := cliassemble2.NewFlagSet(c, io.Discard)
		c.Define(&cliassemble2.App{Stdin: strings.NewReader(""), Stdout: io.Discard, Stderr: io.Discard}, set)
		set.VisitAll(func(f *flag.Flag) { n.inUse[f.Name] = true })
		n.sets[c.Name] = set
	}
	for _, c := range cliassetgraph.Commands {
		add(c)
	}
	for i := range cligen.Catalog {
		add(cligen.Catalog[i].Named())
	}
	for _, table := range append([]map[string]string{clikit.RenamedFlags}, slices.Collect(maps.Values(clikit.CommandRenamedFlags))...) {
		for old, now := range table {
			if !slices.Contains(n.renamed[old], now) {
				n.renamed[old] = append(n.renamed[old], now)
			}
		}
	}
	return n
}

// has reports whether one of the commands takes the flag; -h and -full are every command's.
func (n *commandNames) has(cmds []string, name string) bool {
	return name == "h" || name == "help" || name == "full" || slices.ContainsFunc(cmds, func(c string) bool {
		return n.sets[c] != nil && n.sets[c].Lookup(name) != nil
	})
}

// replacements returns the flags of cmds that took the place of the flag name.
func (n *commandNames) replacements(cmds []string, name string) []string {
	var out []string
	for _, c := range cmds {
		for _, table := range []map[string]string{clikit.CommandRenamedFlags[c], clikit.RenamedFlags} {
			if now, ok := table[name]; ok && n.has([]string{c}, now) && !slices.Contains(out, now) {
				out = append(out, now)
			}
		}
	}
	return out
}

// resolve reads the command at the start of the words of a code span: every command and generator it may name, of which some may not exist, the words after it, and whether it is written as a whole command, kiln render or gen mesh crate, rather than by its bare name, crate.
func resolve(words []string) (cmds, rest []string, whole bool) {
	if len(words) > 0 && words[0] == "kiln" {
		words, whole = words[1:], true
	}
	if len(words) == 0 || !commandWord.MatchString(words[0]) {
		return nil, nil, false
	}
	if words[0] == clikit.GenCommand && len(words) > 1 && cligen.IsFamily(words[1]) {
		if len(words) == 2 || !commandWord.MatchString(words[2]) {
			return nil, nil, false // a family, or a placeholder such as gen mesh <kind>
		}
		return []string{strings.Join(words[:3], " ")}, words[3:], true
	}
	cmds = []string{words[0]}
	if !whole {
		for _, family := range cligen.Families {
			cmds = append(cmds, clikit.GenCommand+" "+family+" "+words[0])
		}
	}
	return cmds, words[1:], whole
}

// existing returns the cmds that exist.
func (n *commandNames) existing(cmds []string) []string {
	return slices.DeleteFunc(slices.Clone(cmds), func(c string) bool { return n.sets[c] == nil })
}

// successor returns what the removed command, in one of cmds, became, or "" when none was removed.
func successor(cmds []string) string {
	for _, c := range cmds {
		// The merged generators keep the names they had before kiln gen, such as meshcanoecraft for gen mesh canoecraft.
		if m, ok := clicore.MergedInto(strings.ReplaceAll(strings.TrimPrefix(c, clikit.GenCommand+" "), " ", "")); ok {
			return m.Into
		}
		// A generator that had no such prefix before kiln gen keeps its bare name, such as skybox for gen tex skybox.
		if kind := c[strings.LastIndex(c, " ")+1:]; strings.HasPrefix(c, clikit.GenCommand+" ") {
			if m, ok := clicore.MergedInto(kind); ok && (strings.HasPrefix(m.Into, clikit.GenCommand+" ") || m.Into == "curve") {
				return m.Into
			}
		}
		if g, ok := cligen.Moved(c); ok {
			return g.Name()
		}
	}
	return ""
}

var (
	commandWord = regexp.MustCompile(`^[a-z][a-z0-9]*$`)
	flagWord    = regexp.MustCompile(`^\[?-([a-zA-Z][a-zA-Z0-9]*(?:-[a-zA-Z0-9]+)*)`)
	proseFlag   = regexp.MustCompile("(?:^|[\\s(`'\"/,<])-([a-zA-Z][a-zA-Z0-9]*(?:-[a-zA-Z0-9]+)*)")
	kilnCommand = regexp.MustCompile(`\bkiln ((?:gen (?:mesh|kit|tex) )?[a-z][a-z0-9]*)\b`)
	codeSpan    = regexp.MustCompile("`[^`\\n]+`")
)

// namesFlag reports whether text names the flag, not only one whose name it starts.
func namesFlag(text, name string) bool {
	return slices.ContainsFunc(proseFlag.FindAllStringSubmatch(text, -1), func(m []string) bool { return m[1] == name })
}

// lineFlags returns the flags of the command line that rest, the text after a command's name, goes on with: it ends where prose takes over, at closing punctuation or at a word that is neither a flag, a flag's value, a placeholder, a file nor the command's operation.
func lineFlags(rest string) []string {
	if !strings.HasPrefix(rest, " ") {
		return nil
	}
	var flags []string
	afterFlag := false
	for i, word := range strings.Fields(rest) {
		bare := strings.TrimRight(word, ",;.:)`'\"]")
		switch m := flagWord.FindStringSubmatch(bare); {
		case m != nil:
			flags = append(flags, m[1])
			afterFlag = !strings.Contains(bare, "=")
		case strings.HasPrefix(bare, "<") || strings.HasPrefix(bare, "%") || strings.Contains(bare, ".") || afterFlag:
			afterFlag = false
		case i == 0 && !slices.Contains([]string{"and", "as", "for", "in", "on", "or", "to", "when", "with"}, bare):
			// an operation, such as the proximity of kiln vweight proximity
		default:
			return flags
		}
		if bare != word && !strings.HasSuffix(word, bare+`"`) {
			return flags
		}
	}
	return flags
}

// commandLines returns what is wrong with the command lines text gives in prose, such as kiln glbopt -max-texture: a flag its command lacks, or a command that was removed.
func (n *commandNames) commandLines(text string) []string {
	var wrong []string
	for _, m := range kilnCommand.FindAllStringSubmatchIndex(text, -1) {
		cmd := text[m[2]:m[3]]
		if n.sets[cmd] == nil {
			if now := successor([]string{cmd}); now != "" {
				wrong = append(wrong, fmt.Sprintf("kiln %s is now kiln %s", cmd, now))
			}
			continue
		}
		for _, name := range lineFlags(text[m[1]:]) {
			if !n.has([]string{cmd}, name) {
				wrong = append(wrong, fmt.Sprintf("kiln %s has no -%s", cmd, name))
			}
		}
	}
	return wrong
}

// clause returns the part of line around the byte offset at, between the semicolons and full stops outside its code spans.
func clause(line string, at int) string {
	masked := codeSpan.ReplaceAllStringFunc(line, func(s string) string { return strings.Repeat("x", len(s)) })
	start, end := 0, len(line)
	for _, stop := range []string{";", ". "} {
		start = max(start, strings.LastIndex(masked[:at], stop)+1)
		if i := strings.Index(masked[at:], stop); i >= 0 {
			end = min(end, at+i)
		}
	}
	return line[start:end]
}

var (
	// ownFlags matches a command and the flags named as its own right after it: `gen tex water`, whose `-wave-normal`, or `weld`'s `-weld-tol`.
	ownFlags = regexp.MustCompile("(`[^`\\n]+`)(?:, whose |'s | )((?:`-[^`\\n]+`(?:, and |, or |, | and | or )?)+)")
	// addedFlags matches a changelog entry that adds flags to commands.
	addedFlags = regexp.MustCompile("^- Add (.*?) to (`[^`\\n]+`(?:(?:, | and )`[^`\\n]+`)*)")
	// removedCommand matches a changelog entry that removes a whole command.
	removedCommand = regexp.MustCompile("^- Remove `kiln ([^`\\n]+)`")
)

// markdownLine returns what is wrong with the commands and flags in the code spans of a line of Markdown. A removed command or a renamed flag may be named only to say what replaced it, in the same clause; a renamed flag given a value is a command to run, so it is always wrong.
func (n *commandNames) markdownLine(line string) []string {
	var wrong []string
	renamed := func(cmds []string, name, context string) bool {
		return slices.ContainsFunc(n.replacements(cmds, name), func(now string) bool { return namesFlag(context, now) })
	}
	for _, at := range codeSpan.FindAllStringIndex(line, -1) {
		span, _, _ := strings.Cut(line[at[0]+1:at[1]-1], " | ") // what follows a pipe is another program
		context := clause(line, at[0])
		if strings.HasPrefix(span, "-") {
			m := flagWord.FindStringSubmatch(span)
			if m == nil || n.inUse[m[1]] || n.renamed[m[1]] == nil {
				continue
			}
			if !slices.ContainsFunc(n.renamed[m[1]], func(now string) bool { return namesFlag(context, now) }) {
				wrong = append(wrong, fmt.Sprintf("`%s`: no command has -%s, now -%s", span, m[1], strings.Join(n.renamed[m[1]], " or -")))
			}
			continue
		}
		cmds, rest, whole := resolve(strings.Fields(span))
		if cmds == nil {
			continue
		}
		found := n.existing(cmds)
		if len(found) == 0 {
			now := successor(cmds)
			switch {
			case now == "" && whole && cmds[0] != "help":
				wrong = append(wrong, fmt.Sprintf("`%s`: kiln has no command %s", span, cmds[0]))
			case now != "" && (whole || len(rest) > 0) && !regexp.MustCompile(`\b`+now[strings.LastIndex(now, " ")+1:]+`\b`).MatchString(context):
				wrong = append(wrong, fmt.Sprintf("`%s`: %s is now %s", span, cmds[0], now))
			}
			continue
		}
		for i, word := range rest {
			m := flagWord.FindStringSubmatch(word)
			if m == nil || n.has(found, m[1]) {
				continue
			}
			value := strings.Contains(word, "=") || i+1 < len(rest) && !strings.HasPrefix(rest[i+1], "-")
			if value || !renamed(found, m[1], context) {
				wrong = append(wrong, fmt.Sprintf("`%s`: %s has no -%s", span, found[0], m[1]))
			}
		}
	}

	own := func(cmds []string, flags, context string) {
		for _, span := range codeSpan.FindAllString(flags, -1) {
			if m := flagWord.FindStringSubmatch(strings.Trim(span, "`")); m != nil && !n.has(cmds, m[1]) && !renamed(cmds, m[1], context) {
				wrong = append(wrong, fmt.Sprintf("%s has no %s", strings.Join(cmds, " or "), span))
			}
		}
	}
	commandOf := func(span string) []string {
		cmds, _, _ := resolve(strings.Fields(strings.Trim(span, "`")))
		return n.existing(cmds)
	}
	for _, m := range ownFlags.FindAllStringSubmatchIndex(line, -1) {
		if cmds := commandOf(line[m[2]:m[3]]); len(cmds) > 0 {
			own(cmds, line[m[4]:m[5]], clause(line, m[0]))
		}
	}
	if m := addedFlags.FindStringSubmatch(line); m != nil {
		for _, span := range codeSpan.FindAllString(m[2], -1) {
			if cmds := commandOf(span); len(cmds) > 0 {
				own(cmds, m[1], line)
			}
		}
	}
	if m := removedCommand.FindStringSubmatch(line); m != nil && n.sets[m[1]] != nil {
		wrong = append(wrong, fmt.Sprintf("kiln %s is still a command", m[1]))
	}
	return wrong
}

// mergedNote returns what is wrong with the How of a merged command: a flag it gives for a command that lacks it, or a renamed flag it does not translate.
func (n *commandNames) mergedNote(m clicore.Merged) []string {
	wrong := n.commandLines(m.How)
	cmds := []string{m.Into}
	for _, c := range kilnCommand.FindAllStringSubmatch(m.How, -1) {
		cmds = append(cmds, c[1])
	}
	for _, c := range noteTarget.FindAllStringSubmatch(m.How, -1) {
		found, _, _ := resolve(c[1:])
		cmds = append(cmds, found...)
	}
	cmds = n.existing(cmds)
	for _, c := range noteOffers.FindAllStringSubmatch(m.How, -1) {
		if !n.has(cmds, c[1]) {
			wrong = append(wrong, fmt.Sprintf("%s has no -%s", strings.Join(cmds, " or "), c[1]))
		}
	}
	for _, c := range noteKeeps.FindAllStringSubmatch(m.How, -1) {
		for _, f := range proseFlag.FindAllStringSubmatch(c[1], -1) {
			if !n.has(cmds, f[1]) {
				wrong = append(wrong, fmt.Sprintf("%s has no -%s to keep", strings.Join(cmds, " or "), f[1]))
			}
		}
	}
	for _, part := range strings.Split(m.How, ";") {
		for _, f := range proseFlag.FindAllStringSubmatch(part, -1) {
			now := n.replacements(cmds, f[1])
			translated := regexp.MustCompile(`-` + f[1] + `(?: [^ ,]+)? (?:is|are) `).MatchString(part)
			if len(now) > 0 && !n.has(cmds, f[1]) && !translated && !slices.ContainsFunc(now, func(now string) bool { return namesFlag(part, now) }) {
				wrong = append(wrong, fmt.Sprintf("-%s is now -%s", f[1], strings.Join(now, " or -")))
			}
		}
	}
	return wrong
}

var (
	// noteTarget matches a command a note names without kiln, as in -yaw keeps its name on cranetruck.
	noteTarget = regexp.MustCompile(`\bon ([a-z][a-z0-9]*)`)
	// noteOffers matches a flag a note gives for the command to run.
	noteOffers = regexp.MustCompile(`\b(?:is|are|add|adding|run it with|run it with the same flags and) -([a-zA-Z][a-zA-Z0-9-]*)`)
	// noteKeeps matches the flags a note says the command still takes.
	noteKeeps = regexp.MustCompile(`(?:^|[\s(])((?:-[a-zA-Z][a-zA-Z0-9-]*(?:, and |, | and ))*-[a-zA-Z][a-zA-Z0-9-]*) keeps? (?:its|their) name`)
)

// sourceStrings calls visit with every string constant of kiln's own Go files that may name a command or flag, its parts joined where the source adds them up.
func sourceStrings(t *testing.T, visit func(where, text string)) {
	t.Helper()
	fset := token.NewFileSet()
	files := 0
	err := filepath.WalkDir(clitest1.ModuleRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "testdata" || strings.HasPrefix(d.Name(), "clitest") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !bytes.Contains(src, []byte("kiln ")) && !bytes.Contains(src, []byte(": -")) {
			return nil
		}
		f, err := parser.ParseFile(fset, path, src, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		files++
		ast.Inspect(f, func(node ast.Node) bool {
			e, ok := node.(ast.Expr)
			if !ok {
				return true
			}
			text, ok := constantString(e)
			if ok {
				visit(fset.Position(e.Pos()).String(), text)
			}
			return !ok
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files == 0 {
		t.Fatal("found no source files")
	}
}

// constantString returns the string e spells out: a literal, or literals added up.
func constantString(e ast.Expr) (string, bool) {
	switch e := e.(type) {
	case *ast.BasicLit:
		if e.Kind != token.STRING {
			return "", false
		}
		s, err := strconv.Unquote(e.Value)
		return s, err == nil
	case *ast.BinaryExpr:
		if e.Op != token.ADD {
			return "", false
		}
		x, ok := constantString(e.X)
		if !ok {
			return "", false
		}
		y, ok := constantString(e.Y)
		return x + y, ok
	}
	return "", false
}

// TestMessagesNameCommands checks the commands and flags kiln's own messages name: the command lines in fix hints, errors, summaries and flag help, the flags of an error that starts with its command and a flag, such as "weld: -weld-tol 1 collapses", and the flags a command's help mentions, which must not go by a name the command gave up.
func TestMessagesNameCommands(t *testing.T) {
	n := newCommandNames()
	ownError := regexp.MustCompile(`^([a-z][a-z0-9]*): -`)
	sourceStrings(t, func(where, text string) {
		for _, w := range n.commandLines(text) {
			t.Errorf("%s: %q: %s", where, text, w)
		}
		if m := ownError.FindStringSubmatch(text); m != nil && n.sets[m[1]] != nil {
			cmds := []string{m[1]}
			for _, c := range kilnCommand.FindAllStringSubmatch(text, -1) {
				cmds = append(cmds, c[1])
			}
			for _, f := range proseFlag.FindAllStringSubmatch(text, -1) {
				if !n.has(cmds, f[1]) {
					t.Errorf("%s: %q: kiln %s has no -%s", where, text, m[1], f[1])
				}
			}
		}
	})
	for name, set := range n.sets {
		set.VisitAll(func(f *flag.Flag) {
			cmds := []string{name}
			for _, c := range kilnCommand.FindAllStringSubmatch(f.Usage, -1) {
				cmds = append(cmds, c[1])
			}
			for _, m := range proseFlag.FindAllStringSubmatch(f.Usage, -1) {
				if now := n.replacements([]string{name}, m[1]); len(now) > 0 && !n.has(cmds, m[1]) {
					t.Errorf("the help of kiln %s -%s names -%s, now -%s: %s", name, f.Name, m[1], strings.Join(now, " or -"), f.Usage)
				}
			}
		})
	}
}

// TestMergedNotesNameFlags checks that what a removed command prints gives only flags its successor takes.
func TestMergedNotesNameFlags(t *testing.T) {
	n := newCommandNames()
	for _, m := range clicore.MergedCommands {
		for _, w := range n.mergedNote(m) {
			t.Errorf("the note of kiln %s, %q: %s", m.Name, m.How, w)
		}
	}
	for cmd, ops := range clikit.RemovedOperations {
		for op, r := range ops {
			for _, w := range n.mergedNote(clicore.Merged{Name: cmd + " " + op, Into: r.Into, How: r.How}) {
				t.Errorf("the note of kiln %s %s, %q: %s", cmd, op, r.How, w)
			}
		}
	}
}

// TestRemovedFlagsNameFlags checks that what the error of a flag in clikit.RemovedFlags says names commands and flags kiln has, for a flag its command no longer defines.
func TestRemovedFlagsNameFlags(t *testing.T) {
	n := newCommandNames()
	for cmd, flags := range clikit.RemovedFlags {
		for old, how := range flags {
			if len(n.existing([]string{cmd})) == 0 || n.has([]string{cmd}, old) {
				t.Errorf("kiln %s -%s is not a removed flag of a command", cmd, old)
			}
			for _, w := range n.commandLines(how) {
				t.Errorf("the note of kiln %s -%s, %q: %s", cmd, old, how, w)
			}
		}
	}
}

// TestDocsNameCommands checks the commands and flags in the inline code of the READMEs, the agent skill and its recipes, the reader docs and the pending changelog fragments, which become the next release's notes. TestDocCommands checks the documents' code blocks.
func TestDocsNameCommands(t *testing.T) {
	n := newCommandNames()
	docs := []string{clitest1.ReadmeEN, clitest1.ReadmeZH, filepath.Join(clitest1.ModuleRoot, "skills", "kiln", "SKILL.md")}
	for _, pattern := range []string{filepath.Join(clitest1.ModuleRoot, "skills", "kiln", "recipes", "*.md"), filepath.Join(clitest1.PublicDocs, "*", "*.md"), filepath.Join(clitest1.RepoRoot, "changelog.d", "*.md")} {
		files, err := filepath.Glob(pattern) // changelog.d is empty after a release
		if err != nil {
			t.Fatal(err)
		}
		docs = append(docs, files...)
	}
	for _, path := range docs {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		inCode := false
		for i, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(line, "```") {
				inCode = !inCode
			}
			if inCode {
				continue
			}
			for _, w := range n.markdownLine(line) {
				t.Errorf("%s:%d: %s", filepath.Base(path), i+1, w)
			}
		}
	}
}

// TestReadmeFacts checks what the READMEs count and list against kiln: the number of generators, to the nearest hundred, the commands without -json and the templates of kiln init.
func TestReadmeFacts(t *testing.T) {
	n := newCommandNames()
	generators := strconv.Itoa(int(math.Round(float64(len(cligen.Catalog))/100)) * 100)
	var noJSON []string
	for _, c := range cliassetgraph.Commands {
		if c.Name != "help" && !n.has([]string{c.Name}, "json") {
			noJSON = append(noJSON, c.Name)
		}
	}
	slices.Sort(noJSON)
	_, _, stderr := clitest1.RunCapture(t, "init", "-template", "none", t.TempDir())
	m := regexp.MustCompile(`\(want ([^)]+)\)`).FindStringSubmatch(stderr)
	if m == nil {
		t.Fatalf("kiln init -template none does not list the templates: %q", stderr)
	}
	templates := regexp.MustCompile(`, | or `).Split(m[1], -1)
	slices.Sort(templates)

	names := func(text string) []string {
		var out []string
		for _, s := range codeSpan.FindAllString(text, -1) {
			out = append(out, strings.Trim(s, "`"))
		}
		slices.Sort(out)
		return out
	}
	for _, doc := range []struct {
		path                         string
		generators, noJSON, scaffold *regexp.Regexp
	}{
		{clitest1.ReadmeEN, regexp.MustCompile(`about ([\d,]+) procedural generators`), regexp.MustCompile("Every command but (.+?) accepts `-json`"), regexp.MustCompile("(?m)^\\| `init` \\| (.+) \\|$")},
		{clitest1.ReadmeZH, regexp.MustCompile(`约 ([\d,]+) 个程序化生成器`), regexp.MustCompile("除 (.+?) 外每个命令都支持 `-json`"), regexp.MustCompile("(?m)^\\| `init` \\| (.+) \\|$")},
	} {
		data, err := os.ReadFile(doc.path)
		if err != nil {
			t.Fatal(err)
		}
		find := func(re *regexp.Regexp) string {
			m := re.FindStringSubmatch(string(data))
			if m == nil {
				t.Fatalf("%s has no match for %s", doc.path, re)
			}
			return m[1]
		}
		if got := strings.ReplaceAll(find(doc.generators), ",", ""); got != generators {
			t.Errorf("%s says kiln has about %s generators, but it has %d", doc.path, got, len(cligen.Catalog))
		}
		if got := names(find(doc.noJSON)); !slices.Equal(got, noJSON) {
			t.Errorf("%s says %v take no -json, want %v", doc.path, got, noJSON)
		}
		if got := names(find(doc.scaffold)); !slices.Equal(got, templates) {
			t.Errorf("%s lists the templates %v, want %v", doc.path, got, templates)
		}
	}
}

// TestStaleNamesAreFound pins what the checks above catch, on names kiln gave up, and what they let pass.
func TestStaleNamesAreFound(t *testing.T) {
	n := newCommandNames()
	for _, c := range []struct {
		text string
		ok   bool
	}{
		{"shrink the file: kiln budgetfit, kiln glbopt -texture-max or kiln optimize", false},
		{"shrink the file: kiln budgetfit, kiln glbopt -max-texture or kiln optimize", true},
		{"scale the model with kiln mesh -scale", false},
		{"build it with kiln meshbevel <model>", false},
		{"rig it again with kiln rig -chains hair,skirt, or pass -springs off", true},
		{"the clip kiln rig -map-out wrote with -map", true},
	} {
		if wrong := n.commandLines(c.text); (len(wrong) == 0) != c.ok {
			t.Errorf("commandLines(%q) = %q", c.text, wrong)
		}
	}
	for _, c := range []struct {
		line string
		ok   bool
	}{
		{"as `kiln vweight -op proximity` takes them", false},
		{"as `kiln vweight proximity` takes them", true},
		{"and `kiln diff` compares two PNGs", false},
		{"- Remove `kiln diff`, merged into `kiln texdiff`", true},
		{"or, with `-res WxHx1`, a 2D texture", false},
		{"- `kiln weld` fails when `-dist` collapses a part", false},
		{"weld's `-dist` is `-weld-tol`; the rest keep their names", true},
		{"weld's `-dist` is gone; mirror takes `-weld-tol`", false},
		{"`animfilter -include` is `-joints`", true},
		{"`gen mesh canoecraft` is `gen mesh canoe -preset cedar`, `kayakboat` is `kayak -style playboat`", false},
		{"merged into `kiln gen tex water`, whose `-preset ocean` draws the same maps", false},
		{"- Add `-invert` and `-linear` to `kiln texchannel`", false},
		{"- Remove `kiln texchannel`, merged into `kiln texchan`", false},
		{"`kiln gen mesh <kind>` runs one", true},
		{"`kiln nosuch` runs", false},
	} {
		if wrong := n.markdownLine(c.line); (len(wrong) == 0) != c.ok {
			t.Errorf("markdownLine(%q) = %q", c.line, wrong)
		}
	}
	for _, c := range []struct {
		note clicore.Merged
		ok   bool
	}{
		{clicore.Merged{Name: "animextract", Into: "animfilter", How: "-mask a is -include '*a*'"}, false},
		{clicore.Merged{Name: "animextract", Into: "animfilter", How: "-mask a is -joints '*a*' and -name keeps its name"}, true},
		{clicore.Merged{Name: "meshcraneboom", Into: "gen mesh crane", How: "-yaw is -slew on cranetruck"}, false},
		{clicore.Merged{Name: "posebake", Into: "pose", How: "-frame wins over -time"}, false},
		{clicore.Merged{Name: "posebake", Into: "pose", How: "-time is -t"}, true},
	} {
		if wrong := n.mergedNote(c.note); (len(wrong) == 0) != c.ok {
			t.Errorf("mergedNote(%q) = %q", c.note.How, wrong)
		}
	}
}

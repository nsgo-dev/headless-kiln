package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// referencePath is where the generated command reference is committed, from this package's directory.
var referencePath = filepath.Join("..", "..", "..", "..", "docs", "public", "en", "cli-reference.md")

// referenceFrontMatter opens the generated page with what nsgo.dev's docs site reads: its title, description and place in the sidebar.
const referenceFrontMatter = "---\ntitle: Command reference\ndescription: Every kiln command with its usage line and flags, generated from the command table.\ngroup: Reference\norder: 50\n---\n"

// referenceHeader follows the front matter of the generated page, telling a reader of the Markdown not to edit it by hand.
const referenceHeader = "<!-- Code generated from kiln's command table by `go test ./internal/cli -run TestReference -update` in apps/kiln. DO NOT EDIT. -->\n"

// referenceIntro is the paragraph under the title: what holds for every command, which the per-command sections do not repeat.
const referenceIntro = "Every command of `kiln`, with its usage line and flags, generated from the command table so it always matches `kiln help`. Flags may come before or after the scene file (`kiln check scene.yaml -json`), and `--` ends the flags. Exit codes: 0 for success or help, 1 when the command fails or reports an error-severity diagnostic, 2 when it is called wrongly. With `-json`, stdout carries exactly one JSON document, also on failure. [Authoring scenes](authoring.md) explains the files these commands read and every diagnostic code they report."

// flagSpec is one flag of a command as the reference shows it.
type flagSpec struct {
	name, valueName, usage, def string
}

// commandSpec is one command as the reference shows it.
type commandSpec struct {
	name, usage, summary string
	flags                []flagSpec
}

// commandSpecs reads every command in the table, then help, by defining each command's flags on a flag set of its own; the function define returns is never run.
func commandSpecs() []commandSpec {
	specs := make([]commandSpec, 0, len(commands)+1)
	for _, c := range commands {
		fs := flag.NewFlagSet("kiln "+c.name, flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		c.define(&app{stdin: strings.NewReader(""), stdout: io.Discard, stderr: io.Discard}, fs)
		s := commandSpec{name: c.name, usage: c.usage(fs), summary: c.summary}
		fs.VisitAll(func(f *flag.Flag) {
			valueName, usage := flag.UnquoteUsage(f)
			s.flags = append(s.flags, flagSpec{name: f.Name, valueName: valueName, usage: usage, def: defaultText(f)})
		})
		specs = append(specs, s)
	}
	return append(specs, commandSpec{name: "help", usage: "kiln help [command]", summary: helpSummary})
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

// writeReference writes the Markdown command reference for specs.
func writeReference(w io.Writer, specs []commandSpec) {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n%s\n%s\n", referenceFrontMatter, referenceHeader, referenceIntro)
	for _, s := range specs {
		fmt.Fprintf(&b, "\n## kiln %s\n\n%s.\n\n```sh\n%s\n```\n\n", s.name, mdEscape(s.summary), s.usage)
		if len(s.flags) == 0 {
			b.WriteString("No flags.\n")
			continue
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
			fmt.Fprintf(&b, "| %s | %s | %s |\n", codeSpan(name), def, mdEscape(f.usage))
		}
	}
	_, _ = io.WriteString(w, b.String())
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

// TestReference keeps docs/public/en/cli-reference.md equal to what the command table generates; run it with -update to rewrite the page after changing a command.
func TestReference(t *testing.T) {
	var b strings.Builder
	writeReference(&b, commandSpecs())
	want := b.String()
	if *update {
		if err := os.WriteFile(referencePath, []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	got, err := os.ReadFile(referencePath)
	if err != nil {
		t.Fatalf("%v (run go test ./internal/cli -run TestReference -update to generate it)", err)
	}
	if string(got) != want {
		t.Errorf("%s is out of date with the command table; run go test ./internal/cli -run TestReference -update", referencePath)
	}
}

// TestReferenceCoversEveryCommandAndFlag checks the generated page itself: a section per command with its usage line, and a row per flag.
func TestReferenceCoversEveryCommandAndFlag(t *testing.T) {
	specs := commandSpecs()
	if len(specs) != len(commands)+1 {
		t.Fatalf("%d specs for %d commands plus help", len(specs), len(commands))
	}
	var b strings.Builder
	writeReference(&b, specs)
	page := b.String()
	if !strings.HasPrefix(page, referenceFrontMatter+"\n"+referenceHeader+"\n") {
		t.Errorf("page does not start with the front matter and header:\n%s", page)
	}
	for _, s := range specs {
		start := strings.Index(page, "\n## kiln "+s.name+"\n")
		if start < 0 {
			t.Fatalf("no section for %s", s.name)
		}
		section := page[start+1:]
		if next := strings.Index(section, "\n## "); next >= 0 {
			section = section[:next]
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
	for _, c := range commands {
		_, stdout, _ := runCapture(t, "help", c.name)
		if !strings.Contains(page, "```sh\n"+strings.TrimPrefix(strings.SplitN(stdout, "\n", 2)[0], "usage: ")+"\n```") {
			t.Errorf("kiln help %s prints a usage line the page does not hold: %q", c.name, stdout)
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

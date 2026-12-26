package clitests8

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cligen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// TestDuplicatesAreCommands holds the table of duplicate commands to commands that exist: each duplicate listed once, never preferred over itself, and never pointing at a command that is itself a duplicate, so following a pointer ends at the command to run.
func TestDuplicatesAreCommands(t *testing.T) {
	seen := map[string]bool{}
	for _, d := range clicore.Duplicates {
		if cliassetgraph.Lookup(d.Name) == nil {
			t.Errorf("duplicate %s is not a command", d.Name)
		}
		if cliassetgraph.Lookup(d.Preferred) == nil {
			t.Errorf("%s prefers %s, which is not a command", d.Name, d.Preferred)
		}
		if d.Name == d.Preferred {
			t.Errorf("%s is preferred over itself", d.Name)
		}
		if seen[d.Name] {
			t.Errorf("%s is listed twice", d.Name)
		}
		seen[d.Name] = true
		if _, ok := clicore.DuplicateOf(d.Preferred); ok {
			t.Errorf("%s prefers %s, which duplicates another command", d.Name, d.Preferred)
		}
		if _, ok := clicore.MergedInto(d.Name); ok {
			t.Errorf("%s is both a duplicate and merged", d.Name)
		}
		if d.Why == "" || unicode.IsUpper([]rune(d.Why)[0]) || strings.HasSuffix(d.Why, ".") {
			t.Errorf("%s: Why %q must be a clause that follows a colon, without a closing full stop", d.Name, d.Why)
		}
	}
}

// TestHelpNamesPreferredCommand checks that every duplicate pair names its preferred command wherever kiln help shows either command: the listing and the help of the duplicate point at the preferred command, and the help of the preferred command names its duplicates.
func TestHelpNamesPreferredCommand(t *testing.T) {
	_, listing, _ := clitest1.RunCapture(t, "help", "-all")
	lines := map[string]string{}
	for _, line := range strings.Split(listing, "\n") {
		if fields := strings.Fields(line); len(fields) > 1 && strings.HasPrefix(line, "  ") {
			lines[fields[0]] = line
		}
	}
	for _, d := range clicore.Duplicates {
		if want := "(prefer kiln " + d.Preferred + ")"; !strings.HasSuffix(lines[d.Name], want) {
			t.Errorf("kiln help -all lists %s as %q, want it to end with %q", d.Name, lines[d.Name], want)
		}
		code, stdout, stderr := clitest1.RunCapture(t, "help", d.Name)
		if want := "\n\nPrefer kiln " + d.Preferred + ": " + d.Why + ".\n"; code != 0 || !strings.Contains(stdout, want) {
			t.Errorf("kiln help %s: exit %d, stdout %q lacks %q; stderr %q", d.Name, code, stdout, want, stderr)
		}
		// -h prints the same usage on stderr, through the command's own flag set.
		if code, _, stderr := clitest1.RunCapture(t, d.Name, "-h"); code != 0 || !strings.Contains(stderr, "Prefer kiln "+d.Preferred+": ") {
			t.Errorf("kiln %s -h: exit %d, stderr %q does not name kiln %s", d.Name, code, stderr, d.Preferred)
		}
		_, stdout, _ = clitest1.RunCapture(t, "help", d.Preferred)
		if !strings.Contains(stdout, "\n\nPreferred over ") || !regexp.MustCompile(`\bkiln `+d.Name+`\b`).MatchString(stdout) {
			t.Errorf("kiln help %s does not say it is preferred over kiln %s:\n%s", d.Preferred, d.Name, stdout)
		}
	}
	for _, name := range []string{"render", "gen", "mesh", "tree"} {
		_, stdout, _ := clitest1.RunCapture(t, "help", name)
		if strings.Contains(stdout, "Prefer") || strings.Contains(lines[name], "(prefer") {
			t.Errorf("kiln help %s mentions a preferred command, though it duplicates none:\n%s", name, stdout)
		}
	}
}

// TestPreferenceNote pins the wording of the paragraph kiln help adds and how a list of duplicates reads, on a table of its own, since every duplicate kiln had has been merged.
func TestPreferenceNote(t *testing.T) {
	saved := clicore.Duplicates
	t.Cleanup(func() { clicore.Duplicates = saved })
	clicore.Duplicates = []clicore.Duplicate{
		{Name: "meshfoo", Preferred: "foo", Why: "it also reads any model or scene"},
		{Name: "foo2", Preferred: "foo", Why: "it writes every mesh format"},
	}
	d := clicore.Duplicates[0]
	if got, want := clicore.PreferenceNote(d.Name), "Prefer kiln "+d.Preferred+": "+d.Why+"."; got != want {
		t.Errorf("PreferenceNote(%s) = %q, want %q", d.Name, got, want)
	}
	if got, want := clicore.PreferenceNote(d.Preferred), "Preferred over kiln meshfoo and kiln foo2."; got != want {
		t.Errorf("PreferenceNote(%s) = %q, want %q", d.Preferred, got, want)
	}
	if got, want := clicore.JoinCommands([]string{"a", "b", "c"}, "kiln ", ""), "kiln a, kiln b and kiln c"; got != want {
		t.Errorf("JoinCommands of three names = %q, want %q", got, want)
	}
	if got, want := clicore.JoinCommands([]string{"a"}, "kiln ", ""), "kiln a"; got != want {
		t.Errorf("JoinCommands of one name = %q, want %q", got, want)
	}
	if got := clicore.PreferenceNote("render"); got != "" {
		t.Errorf("PreferenceNote(render) = %q, want none", got)
	}
	if got, want := clicore.PreferenceHint(d.Name), " (prefer kiln "+d.Preferred+")"; got != want {
		t.Errorf("PreferenceHint(%s) = %q, want %q", d.Name, got, want)
	}
	if got := clicore.PreferenceHint(d.Preferred); got != "" {
		t.Errorf("PreferenceHint(%s) = %q, want none", d.Preferred, got)
	}
}

// TestReferenceNamesPreferredCommand checks the generated command reference: each duplicate's section names the command to prefer, and each preferred command's section names its duplicates.
func TestReferenceNamesPreferredCommand(t *testing.T) {
	_, sections := referenceSections(writeReference(commandSpecs()))
	section := func(name string) string {
		return sections[referencePages[referencePageOf(name)].file+"#"+name]
	}
	for _, d := range clicore.Duplicates {
		if want := "\nPrefer `kiln " + d.Preferred + "`: "; !strings.Contains(section(d.Name), want) {
			t.Errorf("the reference section of kiln %s lacks %q", d.Name, want)
		}
		if want := "`kiln " + d.Name + "`"; !strings.Contains(section(d.Preferred), "\nPreferred over ") || !strings.Contains(section(d.Preferred), want) {
			t.Errorf("the reference section of kiln %s does not say it is preferred over %s", d.Preferred, want)
		}
	}
}

// TestAuthoringDuplicatesTable keeps the authoring guide's table of duplicate mesh commands equal to the table kiln help reads: one row per preferred command, listing exactly its duplicates.
func TestAuthoringDuplicatesTable(t *testing.T) {
	data, err := os.ReadFile(clitest1.AuthoringDoc)
	if err != nil {
		t.Fatal(err)
	}
	_, section, ok := strings.Cut(string(data), "\n### Duplicate mesh commands\n")
	if !ok {
		t.Fatal("authoring.md has no Duplicate mesh commands section")
	}
	if next := strings.Index(section, "\n#"); next >= 0 {
		section = section[:next]
	}
	row := regexp.MustCompile("(?m)^\\| `([a-z0-9]+(?: [a-z0-9]+)*)` \\| (.+) \\|$")
	name := regexp.MustCompile("`([a-z0-9-]+)`")
	documented := map[string][]string{}
	for _, m := range row.FindAllStringSubmatch(section, -1) {
		if _, dup := documented[m[1]]; dup {
			t.Errorf("authoring.md lists %s in two rows", m[1])
		}
		documented[m[1]] = []string{}
		for _, n := range name.FindAllStringSubmatch(m[2], -1) {
			documented[m[1]] = append(documented[m[1]], n[1])
		}
	}
	want := map[string][]string{}
	for _, d := range clicore.Duplicates {
		want[d.Preferred] = clicore.DuplicatedBy(d.Preferred)
	}
	for _, m := range clicore.MergedCommands {
		if !slices.Contains(want[m.Into], m.Name) {
			want[m.Into] = append(want[m.Into], m.Name)
		}
	}
	for _, names := range want {
		slices.Sort(names)
	}
	for k, names := range documented {
		documented[k] = slices.Sorted(slices.Values(names))
	}
	for preferred, names := range want {
		if got, ok := documented[preferred]; !ok {
			t.Errorf("authoring.md has no row for %s, preferred over %v", preferred, names)
		} else if !slices.Equal(got, names) {
			t.Errorf("authoring.md lists %v under %s, want %v", got, preferred, names)
		}
	}
	for preferred := range documented {
		if _, ok := want[preferred]; !ok {
			t.Errorf("authoring.md prefers %s, which the table of duplicates does not", preferred)
		}
	}
}

// TestMergedCommands holds the table of commands merged into others: each removed command is gone, named once, and points at a command that exists and is neither a duplicate nor merged, and running it, asking for its help or naming it as a pipeline step fails with what to run instead.
func TestMergedCommands(t *testing.T) {
	if len(clicore.MergedCommands) == 0 {
		t.Fatal("no merged commands")
	}
	seen := map[string]bool{}
	for _, m := range clicore.MergedCommands {
		if cliassetgraph.Lookup(m.Name) != nil {
			t.Errorf("merged command %s is still a command", m.Name)
		}
		if into := strings.Fields(m.Into); len(into) == 3 && into[0] == "gen" {
			if _, _, err := cligen.Resolve(into[1:]); err != nil {
				t.Errorf("%s was merged into %s, which is not a generator: %v", m.Name, m.Into, err)
			}
		} else if cliassetgraph.Lookup(m.Into) == nil {
			t.Errorf("%s was merged into %s, which is not a command", m.Name, m.Into)
		}
		if _, ok := clicore.DuplicateOf(m.Into); ok {
			t.Errorf("%s was merged into %s, which duplicates another command", m.Name, m.Into)
		}
		if seen[m.Name] {
			t.Errorf("%s is listed twice", m.Name)
		}
		seen[m.Name] = true
		if m.How == "" || unicode.IsUpper([]rune(m.How)[0]) || strings.HasSuffix(m.How, ".") {
			t.Errorf("%s: How %q must be a clause that follows a colon, without a closing full stop", m.Name, m.How)
		}
		want := "kiln " + m.Name + " was merged into kiln " + m.Into + ": " + m.How
		if code, _, stderr := clitest1.RunCapture(t, m.Name, "-h"); code != clicore.ExitUsage || !strings.Contains(stderr, want) {
			t.Errorf("kiln %s: exit %d, stderr %q lacks %q", m.Name, code, stderr, want)
		}
		if code, _, stderr := clitest1.RunCapture(t, "help", m.Name); code != clicore.ExitUsage || !strings.Contains(stderr, want) {
			t.Errorf("kiln help %s: exit %d, stderr %q lacks %q", m.Name, code, stderr, want)
		}
		_, listing, _ := clitest1.RunCapture(t, "help", "-all")
		if regexp.MustCompile(`(?m)^  ` + m.Name + `\s`).MatchString(listing) {
			t.Errorf("kiln help -all still lists %s", m.Name)
		}
	}
}

// TestHelpNamesTheCommandForTheRest checks that image commands which share a part of their work name each other in their help, as text and as JSON.
func TestHelpNamesTheCommandForTheRest(t *testing.T) {
	for _, pair := range [][2]string{
		{"texlut", "texcolorgrade"}, {"texlevels", "texcolorgrade"}, {"texcolorize", "texcolorgrade"}, {"texcolorize", "texgradientmap"},
		{"texchannel", "texnormalfix"}, {"texchannel", "texpack"}, {"dilate", "texpremul"},
	} {
		for _, p := range [][2]string{pair, {pair[1], pair[0]}} {
			for _, args := range [][]string{{"help", p[0]}, {"help", "-json", p[0]}} {
				if _, stdout, stderr := clitest1.RunCapture(t, args...); !strings.Contains(stdout, "kiln "+p[1]) {
					t.Errorf("kiln %s does not name kiln %s; stderr %q", strings.Join(args, " "), p[1], stderr)
				}
			}
		}
	}
}

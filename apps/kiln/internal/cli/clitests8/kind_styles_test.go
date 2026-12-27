package clitests8

import (
	"flag"
	"io"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cligen"
)

// differentSubjects are the pairs of kinds, in alphabetical order, that make different things although the styles of one are all styles of the other, each with what tells them apart.
var differentSubjects = map[[2]string]string{
	{"flakcannon", "submarine"}: "a gun and a boat, both by era",
	{"tavern", "tavernbar"}:     "a building and the bar counter that stands in one",
}

// TestNoKindIsAnotherKindsStyles fails when every style of a mesh kind is also a style of another, which is how two kinds that make the same thing show: merge the one into the other with clikit.WithStyles, or say in clicore.Duplicates which to prefer and why, or in differentSubjects what tells them apart.
func TestNoKindIsAnotherKindsStyles(t *testing.T) {
	styles := map[string][]string{}
	var kinds []string
	for _, g := range cligen.Catalog {
		if g.Family != cligen.Mesh {
			continue
		}
		// A kind with a single style has no set to compare.
		if names := kindStyles(selectorUsage(g)); len(names) > 1 {
			styles[g.Kind] = names
			kinds = append(kinds, g.Kind)
		}
	}
	if len(kinds) < 700 {
		t.Fatalf("read the styles of %d mesh kinds, want at least 700", len(kinds))
	}
	within := func(a, b string) bool {
		return !slices.ContainsFunc(styles[a], func(s string) bool { return !slices.Contains(styles[b], s) })
	}
	explained := func(a, b string) bool {
		return slices.ContainsFunc(clicore.Duplicates, func(d clicore.Duplicate) bool {
			names := []string{strings.TrimPrefix(d.Name, "gen mesh "), strings.TrimPrefix(d.Preferred, "gen mesh ")}
			return slices.Contains(names, a) && slices.Contains(names, b)
		})
	}
	found := map[[2]string]bool{}
	for i, a := range kinds {
		for _, b := range kinds[i+1:] {
			if !within(a, b) && !within(b, a) {
				continue
			}
			pair := [2]string{a, b}
			found[pair] = true
			if differentSubjects[pair] == "" && !explained(a, b) {
				t.Errorf("the styles of kiln gen mesh %s (%s) and kiln gen mesh %s (%s) hold one another: merge them, or explain the pair in clicore.Duplicates or differentSubjects", a, strings.Join(styles[a], ", "), b, strings.Join(styles[b], ", "))
			}
		}
	}
	for pair := range differentSubjects {
		if !found[pair] {
			t.Errorf("differentSubjects explains %s and %s, whose styles do not hold one another", pair[0], pair[1])
		}
	}
}

// selectorUsage returns the help of the flag that picks what the generator makes, without its placeholder's quotes, or "" for one that has no such flag.
func selectorUsage(g cligen.Generator) string {
	fs := flag.NewFlagSet("", flag.ContinueOnError)
	g.Command.Define(&cliassemble2.App{Stdin: strings.NewReader(""), Stdout: io.Discard, Stderr: io.Discard}, fs)
	for _, name := range []string{"style", "type", "preset"} {
		if f := fs.Lookup(name); f != nil {
			return strings.ReplaceAll(f.Usage, "`", "")
		}
	}
	return ""
}

var (
	parenthesized = regexp.MustCompile(`\([^)]*\)`)
	listSeparator = regexp.MustCompile(`[,;]| or | and `)
	styleName     = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
)

// kindStyles reads the styles that a selector's help lists after its colon, such as "bench style: bench, floor, or scifi; or benchtop or domed-scifi": the last word of each item, since a few lists have words between the names. A clause after a semicolon that does not go on with "or" is a note.
func kindStyles(usage string) []string {
	_, list, ok := strings.Cut(parenthesized.ReplaceAllString(usage, ""), ":")
	if !ok {
		return nil
	}
	clauses := strings.Split(list, ";")
	list = clauses[0]
	for _, c := range clauses[1:] {
		if strings.HasPrefix(c, " or ") {
			list += c
		}
	}
	var names []string
	for _, item := range listSeparator.Split(list, -1) {
		if words := strings.Fields(item); len(words) > 0 && styleName.MatchString(words[len(words)-1]) {
			names = append(names, words[len(words)-1])
		}
	}
	return names
}

// TestKindStyles pins how the list of styles is read from a selector's help.
func TestKindStyles(t *testing.T) {
	for usage, want := range map[string]string{
		"tavern bar style: medieval, saloon, or pirate":                                                           "medieval saloon pirate",
		"lighthouse style: coastal, or stone; or skeletal or paneled-scifi; kiln gen kit dock makes one on water": "coastal stone skeletal paneled-scifi",
		"submarine style: naval, one of the hulls wwii (WWII U-boat, yellow)":                                     "naval wwii",
		"overall height in meters": "",
	} {
		if got := strings.Join(kindStyles(usage), " "); got != want {
			t.Errorf("%q: styles %q, want %q", usage, got, want)
		}
	}
}

// TestSiblingKindsNameEachOther holds the generators that make part of the same things and were kept apart to telling so in both helps, each naming the other by the command that runs it.
func TestSiblingKindsNameEachOther(t *testing.T) {
	for _, pair := range [][2]string{
		{"mesh galleon", "mesh ship"},
		{"mesh ship", "kit ship"},
		{"mesh arena", "kit arena"},
		{"mesh crystal", "kit crystal"},
		{"mesh pagoda", "kit pagoda"},
		{"mesh bowling", "kit bowling"},
		{"mesh boxing", "kit boxing"},
		{"mesh circus", "kit circus"},
		{"mesh planetarium", "kit planetarium"},
		{"mesh skatepark", "kit skatepark"},
		{"mesh pier", "kit dock"},
		{"mesh arena", "mesh colosseum"},
		{"mesh crane", "mesh harborcrane"},
		{"mesh gazebo", "mesh bandstand"},
		{"mesh pier", "mesh floatingdock"},
		{"mesh pier", "mesh jetty"},
		{"mesh podium", "mesh pulpit"},
		{"mesh wagon", "mesh horsewagon"},
	} {
		for i, name := range pair {
			family, kind, _ := strings.Cut(name, " ")
			g := cligen.Lookup(family, kind)
			if g == nil {
				t.Errorf("kiln gen %s is not a generator", name)
				continue
			}
			if usage := selectorUsage(*g); !regexp.MustCompile(`kiln gen ` + pair[1-i] + `\b`).MatchString(usage) {
				t.Errorf("the help of kiln gen %s does not say what kiln gen %s makes: %q", name, pair[1-i], usage)
			}
		}
	}
}

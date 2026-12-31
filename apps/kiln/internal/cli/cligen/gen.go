package cligen

import (
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

// Command is kiln gen: the catalog's generators, run as kiln gen <family> <kind> before any flag of gen's own is read, the catalog's -list and -search, and the paid image, turnaround, model and keys operations of cliassemble2.GenCommand.
var Command = &cliassemble2.Command{
	Name:    clikit.GenCommand,
	Args:    "mesh|kit|tex <kind> [generator flags] | -list [mesh|kit|tex] | -search <words> [mesh|kit|tex] | " + cliassemble2.GenCommand.Args,
	Summary: "Generate an asset from nothing: a mesh, themed kit or texture from kiln's catalog of procedural generators (kiln gen -list and kiln gen -search find one, kiln gen mesh <kind> -h shows its flags), or, from paid services, concept images and character turnarounds with an OpenAI-compatible images API and 3D models with Tencent Hunyuan 3D, cached so a rerun never pays twice, each file with a provenance sidecar",
	Define:  defineGen,
}

// CatalogEntry is one generator in kiln gen -list's and -search's documents.
type CatalogEntry struct {
	// Family is mesh, kit or tex, or command for a command outside the catalog that -search found, whose Kind is its name.
	Family  string `json:"family"`
	Kind    string `json:"kind"`
	Run     string `json:"run"`
	Summary string `json:"summary"`
	// Score is how well the generator matched -search's words; absent from -list.
	Score int `json:"score,omitempty"`
}

// CatalogResult is kiln gen -list's and -search's -json document.
type CatalogResult struct {
	clicore.JSONResult
	Family     string         `json:"family,omitempty"`
	Search     string         `json:"search,omitempty"`
	Generators []CatalogEntry `json:"generators"`
	clicore.SearchReading
}

func defineGen(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	list := fs.Bool("list", false, "list the catalog's generators, or one family's (mesh, kit or tex), with what each makes")
	search := fs.String("search", "", "rank the catalog's generators, or one family's, by how well they match these `words`, English or Chinese, with the commands that make sound, UI and 2D art, places and skies")
	paid := cliassemble2.GenCommand.Define(a, fs)
	return func(args []string) error {
		if !*list && *search == "" {
			if len(args) == 0 {
				writeOverview(a.Stdout)
				return nil
			}
			if IsFamily(args[0]) {
				return clicore.Usagef("put the generator's flags after its kind: kiln gen %s <kind> [flags]", args[0])
			}
			if err := UnknownOperation(args[0]); err != nil {
				return err
			}
			return paid(args)
		}
		var other []string
		fs.Visit(func(f *flag.Flag) {
			if f.Name != "list" && f.Name != "search" && f.Name != "json" {
				other = append(other, "-"+f.Name)
			}
		})
		switch {
		case *list && *search != "":
			return clicore.Usagef("-list and -search do not go together")
		case len(other) > 0:
			return clicore.Usagef("-list and -search do not take %s", strings.Join(other, ", "))
		case len(args) > 1 || len(args) == 1 && !IsFamily(args[0]):
			return clicore.Usagef("-list and -search take at most a family, mesh, kit or tex, got %q", strings.Join(args, " "))
		}
		family := ""
		if len(args) == 1 {
			family = args[0]
		}
		asJSON := fs.Lookup("json").Value.String() == "true"
		return writeCatalog(a, family, *search, asJSON)
	}
}

// writeOverview writes what bare kiln gen prints: the families, their counts and how to find and run a generator.
func writeOverview(w io.Writer) {
	fmt.Fprint(w, "usage: kiln gen <family> <kind> [flags]\n\nMake an asset from nothing with one of kiln's procedural generators:\n")
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, f := range Families {
		fmt.Fprintf(tw, "  %s\t%d generators of %s\tkiln gen %s <kind>\n", f, Count(f), familyNouns[f], f)
	}
	_ = tw.Flush()
	fmt.Fprint(w, "\n  kiln gen -list [mesh|kit|tex]   list the kinds and what each makes\n  kiln gen -search <words>        find the kinds that match words\n  kiln gen mesh <kind> -h         show a generator's flags\n\nkiln gen image, turnaround, model and keys call paid services; kiln help gen shows their flags.\n")
}

// writeCatalog writes kiln gen -list, or with search kiln gen -search, over family or every family.
func writeCatalog(a *cliassemble2.App, family, search string, asJSON bool) error {
	doc := &CatalogResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: clikit.GenCommand}, Family: family, Search: search, Generators: []CatalogEntry{}}
	if search != "" {
		matches := Search(search, family)
		doc.SearchReading = clicore.ReadingOf(search, "kiln help -search", Unmatched(search, family), len(matches) > 0)
		for _, m := range matches {
			doc.Generators = append(doc.Generators, entry(m.Generator, m.Score))
		}
	} else {
		for _, g := range Catalog {
			if family == "" || g.Family == family {
				doc.Generators = append(doc.Generators, entry(g, 0))
			}
		}
	}
	return a.FinishReport(asJSON, doc, &doc.JSONResult, func(w io.Writer) {
		if len(doc.Generators) == 0 {
			fmt.Fprintf(w, "No generator matches %s. Try other words, %s for every command, or kiln gen -list for every generator.\n", doc.Title(search), doc.Next)
			doc.WriteNote(w)
			return
		}
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		for _, e := range doc.Generators {
			fmt.Fprintf(tw, "%s\t%s\n", e.Run, e.Summary)
		}
		_ = tw.Flush()
		if search != "" {
			fmt.Fprintf(w, "\nBest first for %s. Add -h to one for its flags. To work on a model, image or sound you have: %s\n", doc.Title(search), doc.Next)
			doc.WriteNote(w)
		}
	})
}

func entry(g Generator, score int) CatalogEntry {
	return CatalogEntry{Family: g.Family, Kind: g.Kind, Run: "kiln " + g.Name(), Summary: g.Command.Summary, Score: score}
}

// Run runs kiln gen <family> <kind> [flags]: args are what follows gen, starting with a family. It returns the exit code.
func Run(a *cliassemble2.App, args []string) int {
	g, rest, err := Resolve(args)
	if err != nil {
		return clikit.FailUnknown(append([]string{clikit.GenCommand}, args...), err, *a.KitIO())
	}
	code := clikit.Exec(clikit.AsGenerator(g.Command.Kit(a), g.Family, g.Kind), rest, *a.KitIO())
	if code == 0 && g.Family == "mesh" && !slices.ContainsFunc(rest, func(arg string) bool {
		name, _, _ := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		return strings.HasPrefix(arg, "-") && slices.Contains([]string{"json", "h", "help", textured.flag}, name)
	}) && !hasImages(outputOf(rest)) {
		fmt.Fprintln(a.Stderr, "Its materials are flat colours; -textured gives them wood grain, metal, stone, cloth and other detail to match, as kiln texture -auto does for any model.")
	}
	return code
}

// outputOf returns the file that a generator's arguments write their model to with -o, or "".
func outputOf(args []string) string {
	for i, arg := range args {
		name, value, joined := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		switch {
		case !strings.HasPrefix(arg, "-") || name != "o" && name != "out":
		case joined:
			return value
		case i+1 < len(args):
			return args[i+1]
		}
	}
	return ""
}

// hasImages reports whether the .glb at path holds images of its own, so that its materials are not flat colours.
func hasImages(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var head struct{ Magic, Version, Length, JSONLength, JSONType uint32 }
	if binary.Read(f, binary.LittleEndian, &head) != nil || head.Magic != 0x46546c67 {
		return false
	}
	var doc struct {
		Images []json.RawMessage `json:"images"`
	}
	return json.NewDecoder(io.LimitReader(f, int64(head.JSONLength))).Decode(&doc) == nil && len(doc.Images) > 0
}

// Resolve finds the generator args name, a family then a kind, and returns it with the arguments after its kind; the error says what is wrong when args name none.
func Resolve(args []string) (*Generator, []string, error) {
	family := args[0]
	if len(args) < 2 || strings.HasPrefix(args[1], "-") {
		return nil, nil, UnknownName("", nil, "kiln gen %s takes a kind: kiln gen -list %s lists them", family, family)
	}
	kind := args[1]
	if g := Lookup(family, kind); g != nil {
		return g, args[2:], nil
	}
	return nil, nil, unknownKind(family, kind)
}

// UnknownName returns the error of a name that is no command or generator, with the command to run instead or the closest names, either of which may be empty.
func UnknownName(replacement string, suggestions []string, format string, args ...any) error {
	return &clikit.UnknownNameError{UsageError: clikit.UsageError{Msg: fmt.Sprintf(format, args...)}, Replacement: replacement, Suggestions: suggestions}
}

// unknownKind says that family has no generator kind, and what to run instead: the command it was merged into, the generator of that kind in another family, or the generators closest to it.
func unknownKind(family, kind string) error {
	msg := fmt.Sprintf("kiln gen has no %s generator %q", family, kind)
	if m, ok := clicore.MergedInto(family + kind); ok {
		return UnknownName(m.Into, nil, "%s; %s", msg, clicore.MergedMessage(m.Name))
	}
	// kiln texture makes its maps from a preset alone, as a generator does, and kiln curve took over gen mesh spline.
	if m, ok := clicore.MergedInto(kind); ok && (strings.HasPrefix(m.Into, clikit.GenCommand+" ") || m.Into == "texture" || m.Into == "curve") {
		return UnknownName(m.Into, nil, "%s; %s", msg, clicore.MergedMessage(m.Name))
	}
	if trimmed, ok := strings.CutPrefix(kind, family); ok {
		if g := Lookup(family, trimmed); g != nil {
			return UnknownName(g.Name(), nil, "%s; did you mean kiln %s?", msg, g.Name())
		}
	}
	if names := OfKind(kind); len(names) > 0 {
		return RunInstead(msg, names)
	}
	names := Near(kind, family, nil)
	for _, m := range Search(kind, family) {
		if len(names) >= maxSuggestions {
			break
		}
		if !slices.Contains(names, m.Name()) {
			names = append(names, m.Name())
		}
	}
	if len(names) > 0 {
		return UnknownName("", names, "%s; did you mean %s? kiln gen -search finds more", msg, Runs(names, ", "))
	}
	return UnknownName("", nil, "%s; kiln gen -list %s lists them", msg, family)
}

// UnknownOperation returns the error of op, the word after kiln gen, when it is neither a family nor an operation of the paid services, with the generators it may mean, or nil when kiln gen takes op or op is a flag.
func UnknownOperation(op string) error {
	if _, ok := clicore.GenFlags[op]; ok || op == "keys" || IsFamily(op) || strings.HasPrefix(op, "-") {
		return nil
	}
	msg := fmt.Sprintf("unknown gen operation %q", op)
	if names := OfKind(op); len(names) > 0 {
		return RunInstead(msg, names)
	}
	if names := Near(op, "", nil); len(names) > 0 {
		return UnknownName("", names, "%s; did you mean %s?", msg, Runs(names, ", "))
	}
	return UnknownName("", nil, "%s: want %s <kind> for a procedural generator (kiln gen -search finds one), or image, turnaround, model or keys set|list|remove|base", msg, strings.Join(Families, " <kind>, "))
}

// RunInstead returns the error msg starts for a name that is no command but the kind of the generators names: the one to run, or, when several families have the kind, each of them.
func RunInstead(msg string, names []string) error {
	err := &clikit.UnknownNameError{UsageError: clikit.UsageError{Msg: fmt.Sprintf("%s; did you mean %s?", msg, Runs(names, " or "))}}
	if len(names) == 1 {
		err.Replacement = names[0]
	} else {
		err.Suggestions = names
	}
	return err
}

// Runs joins names, each as kiln runs it, with sep.
func Runs(names []string, sep string) string {
	return "kiln " + strings.Join(names, sep+"kiln ")
}

package cligen

import (
	"flag"
	"fmt"
	"io"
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
}

func defineGen(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	list := fs.Bool("list", false, "list the catalog's generators, or one family's (mesh, kit or tex), with what each makes")
	search := fs.String("search", "", "rank the catalog's generators, or one family's, by how well their kind and summary match these `words`")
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
		for _, m := range Search(search, family) {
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
			fmt.Fprintf(w, "No generator matches %q; kiln gen -list lists them all.\n", search)
			return
		}
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		for _, e := range doc.Generators {
			fmt.Fprintf(tw, "%s\t%s\n", e.Run, e.Summary)
		}
		_ = tw.Flush()
	})
}

func entry(g Generator, score int) CatalogEntry {
	return CatalogEntry{Family: g.Family, Kind: g.Kind, Run: "kiln " + g.Name(), Summary: g.Command.Summary, Score: score}
}

// Run runs kiln gen <family> <kind> [flags]: args are what follows gen, starting with a family. It returns the exit code.
func Run(a *cliassemble2.App, args []string) int {
	g, rest, err := Resolve(args)
	if err != nil {
		fmt.Fprintf(a.Stderr, "kiln gen: %v\n", err)
		return clicore.ExitUsage
	}
	return clikit.Exec(clikit.AsGenerator(g.Command.Kit(a), g.Family, g.Kind), rest, *a.KitIO())
}

// Resolve finds the generator args name, a family then a kind, and returns it with the arguments after its kind; the error says what is wrong when args name none.
func Resolve(args []string) (*Generator, []string, error) {
	family := args[0]
	if len(args) < 2 || strings.HasPrefix(args[1], "-") {
		return nil, nil, fmt.Errorf("kiln gen %s takes a kind: kiln gen -list %s lists them", family, family)
	}
	kind := args[1]
	if g := Lookup(family, kind); g != nil {
		return g, args[2:], nil
	}
	return nil, nil, fmt.Errorf("%s", unknownKind(family, kind))
}

// unknownKind says that family has no generator kind, and what to run instead: the command it was merged into, or the generators that match it best.
func unknownKind(family, kind string) string {
	msg := fmt.Sprintf("kiln gen has no %s generator %q", family, kind)
	if merged := clicore.MergedMessage(family + kind); merged != "" {
		return msg + "; " + merged
	}
	if m, ok := clicore.MergedInto(kind); ok && strings.HasPrefix(m.Into, clikit.GenCommand+" ") {
		return msg + "; " + clicore.MergedMessage(kind)
	}
	if trimmed, ok := strings.CutPrefix(kind, family); ok && Lookup(family, trimmed) != nil {
		return msg + fmt.Sprintf("; did you mean kiln gen %s %s?", family, trimmed)
	}
	var names []string
	for _, other := range Families {
		if g := Lookup(other, kind); g != nil {
			names = append(names, "kiln "+g.Name())
		}
	}
	if len(names) > 0 {
		return msg + "; did you mean " + strings.Join(names, " or ") + "?"
	}
	for _, m := range Search(kind, family) {
		if len(names) == 3 {
			break
		}
		names = append(names, "kiln "+m.Name())
	}
	if len(names) > 0 {
		return msg + "; did you mean " + strings.Join(names, ", ") + "? kiln gen -search finds more"
	}
	return msg + "; kiln gen -list " + family + " lists them"
}

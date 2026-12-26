package cmdl

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clireport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/loottable"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/inventory"
	"github.com/nsgo-dev/nsgo-game/pkg/loot"
)

// LoottableCommand writes NSGo Game loot tables from rarity tiers and target drop rates and checks them by Monte Carlo simulation.
var LoottableCommand = &clikit.Command{
	Name:    "loottable",
	OutExts: []string{".yaml"},
	Args:    "<file.loottable.yaml>",
	Summary: "Write an NSGo Game loot document from drop tables with rarity tiers, target percentages converted exactly to integer weights, quantity ranges, nested tables, guaranteed drops and pity rules, checking item IDs against an inventory catalog, and with -simulate roll it on NSGo Game's own loot.Roller to report each entry's observed rate against its pity-adjusted expectation and 95% interval, pity triggers and rolls to the first legendary, with a chart PNG",
	Define:  loottableDefine,
}

// LoottableResult is kiln loottable -json's document.
type LoottableResult struct {
	clikit.Result
	Input      string                `json:"input"`
	Items      string                `json:"items,omitempty"`
	Output     string                `json:"output,omitempty"`
	Chart      string                `json:"chart,omitempty"`
	Tables     []loottable.TableInfo `json:"tables"`
	Simulation *loottable.Report     `json:"simulation,omitempty"`
}

func loottableDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		out, itemsPath, table, chartPath string
		rolls                            int
		seed                             uint64
		asJSON                           bool
	)
	fs.StringVar(&out, "o", "", "NSGo Game loot document `file` (default the file's name with .loot.yaml)")
	fs.StringVar(&itemsPath, "items", "", "NSGo Game inventory item catalog `file` whose item IDs every entry must name")
	fs.IntVar(&rolls, "simulate", 0, fmt.Sprintf("roll every table this many `times` as single picks and the simulated table as whole rolls on NSGo Game's loot.Roller (at most %d; 0 skips the simulation)", loottable.MaxRolls))
	fs.Uint64Var(&seed, "seed", 1, "random.NewStreams `seed` of the simulation; the same seed gives the same report")
	fs.StringVar(&table, "table", "", "`name` of the table -simulate rolls whole (default the first table no other table names)")
	fs.StringVar(&chartPath, "chart", "", "PNG `file` of the simulation's expected and observed drops per roll by rarity")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	report := clireport.Define(fs)

	return func(args []string) error {
		if err := report.Validate(asJSON); err != nil {
			return clikit.Usagef("%v", err)
		}
		if len(args) != 1 {
			return clikit.Usagef("loottable takes one loot table file, got %d arguments", len(args))
		}
		in := args[0]
		if ext := strings.ToLower(filepath.Ext(in)); ext != ".yaml" && ext != ".yml" {
			return clikit.Usagef("%q must be a .loottable.yaml file", in)
		}
		var usage error
		fs.Visit(func(f *flag.Flag) {
			if (f.Name == "seed" || f.Name == "table" || f.Name == "chart") && rolls == 0 && usage == nil {
				usage = clikit.Usagef("-%s needs -simulate", f.Name)
			}
		})
		if usage != nil {
			return usage
		}
		if out == "" {
			out = strings.TrimSuffix(strings.TrimSuffix(in, filepath.Ext(in)), ".loottable") + ".loot.yaml"
		}
		switch {
		case rolls < 0 || rolls > loottable.MaxRolls:
			return clikit.Usagef("-simulate must lie in 0..%d rolls, got %d", loottable.MaxRolls, rolls)
		case !strings.HasSuffix(strings.ToLower(out), ".yaml"):
			return clikit.Usagef("-o must end in .yaml, got %q", out)
		case filepath.Clean(out) == filepath.Clean(in):
			return clikit.Usagef("-o %q would overwrite the loot table file", out)
		case chartPath != "" && !strings.EqualFold(filepath.Ext(chartPath), ".png"):
			return clikit.Usagef("-chart must end in .png, got %q", chartPath)
		}

		doc := LoottableResult{Result: clikit.Result{Version: clikit.JSONVersion, Command: "loottable", Diagnostics: []diag.Diagnostic{}}, Input: in, Items: itemsPath, Tables: []loottable.TableInfo{}}
		finish := func() error { return finishLoottable(a, report, asJSON, &doc) }
		data, err := os.ReadFile(in)
		if err != nil {
			return err
		}
		fail := func(err error, file string, src []byte) error {
			d, ok := diag.FromLoadErr(err, diag.StageParse)
			if !ok {
				d = diag.Diagnostic{Severity: diag.Error, Code: diag.CodeParse, Stage: diag.StageParse, Message: err.Error()}
			}
			d.File = file
			d.Locate(src)
			doc.Diagnostics = append(doc.Diagnostics, d)
			return finish()
		}
		var items *inventory.Catalog
		if itemsPath != "" {
			itemData, err := os.ReadFile(itemsPath)
			if err != nil {
				return err
			}
			if items, err = inventory.Parse(itemData); err != nil {
				return fail(err, itemsPath, itemData)
			}
		}
		spec, err := loottable.Parse(data)
		if err != nil {
			return fail(err, in, data)
		}
		compiled, ds := loottable.Build(spec, in, data, items)
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if compiled == nil {
			return finish()
		}
		doc.Tables = compiled.Tables
		if rolls > 0 {
			if table == "" {
				table = rootTable(compiled.Doc)
			} else if !slices.ContainsFunc(compiled.Doc.Tables, func(t loot.Table) bool { return t.Name == table }) {
				return clikit.Usagef("-table %q is not a table of %s", table, in)
			}
		}
		if dir := filepath.Dir(out); dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return err
			}
		}
		if err := mediaexr.WriteFile(out, compiled.YAML); err != nil {
			return err
		}
		doc.Output = out
		if rolls == 0 {
			return finish()
		}
		rep, ds, err := loottable.Simulate(compiled, table, rolls, seed, in, data)
		if err != nil {
			return err
		}
		doc.Simulation = rep
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if chartPath != "" {
			if dir := filepath.Dir(chartPath); dir != "." {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					return err
				}
			}
			if err := mediaexr.WritePNG(chartPath, loottable.Chart(rep, loottable.DefaultChart)); err != nil {
				return err
			}
			doc.Chart = chartPath
		}
		return finish()
	}
}

// rootTable is the first table no other table's entries name, or the first table when every one is named.
func rootTable(doc *loot.Document) string {
	named := map[string]bool{}
	for _, t := range doc.Tables {
		for _, list := range [][]loot.Entry{t.Guaranteed, t.Entries} {
			for _, e := range list {
				named[e.Table] = true
			}
		}
	}
	for _, t := range doc.Tables {
		if !named[t.Name] {
			return t.Name
		}
	}
	return doc.Tables[0].Name
}

func finishLoottable(a *clikit.IO, report *clireport.Flags, asJSON bool, doc *LoottableResult) error {
	diag.Sort(doc.Diagnostics)
	inputs := []string{doc.Input}
	if doc.Items != "" {
		inputs = append(inputs, doc.Items)
	}
	run := &clireport.Run{Command: "loottable", Inputs: inputs, Findings: clireport.Diagnostics(doc.Diagnostics)}
	stdout := a.Stdout
	if err := report.Write(stdout, run); err != nil {
		return err
	}
	a.Stdout = report.Stdout(stdout, a.Stderr)
	return a.FinishReport(asJSON, doc, &doc.Result, func(w io.Writer) {
		if doc.Output == "" {
			return
		}
		fmt.Fprintf(w, "%d table(s) -> %s\n", len(doc.Tables), doc.Output)
		for _, t := range doc.Tables {
			if t.Mode == "percent" {
				fmt.Fprintf(w, "table %s: percentages as integer weights, rounding error %g points\n", t.Name, t.RoundingError)
			}
		}
		rep := doc.Simulation
		if rep == nil {
			return
		}
		inside, checks := 0, 0
		count := func(c loottable.Check) {
			if c.Inside != nil {
				checks++
				if *c.Inside {
					inside++
				}
			}
		}
		for _, p := range rep.Picks {
			for _, e := range p.Entries {
				count(e.Rate)
			}
		}
		for _, p := range rep.Pity {
			count(p.Forced)
		}
		for _, it := range rep.Items {
			count(it.Drops)
			count(it.Quantity)
		}
		fmt.Fprintf(w, "simulated %d rolls of %s, seed %d: %d of %d checks inside their 95%% interval\n", rep.Rolls, rep.Table, rep.Seed, inside, checks)
		for _, r := range rep.Rarities {
			fmt.Fprintf(w, "  %s: %.4g drops per roll", r.Rarity, r.Drops.Observed)
			if r.Drops.Expected != nil {
				fmt.Fprintf(w, ", expected %.4g [%.4g, %.4g]", *r.Drops.Expected, *r.Drops.Low, *r.Drops.High)
			}
			fmt.Fprintln(w)
		}
		for _, p := range rep.Pity {
			fmt.Fprintf(w, "  pity %s/%s: %d trigger(s), longest wait %d pick(s)\n", p.Table, p.Rule, p.Triggers, p.LongestWait)
		}
		if f := rep.FirstLegendary; f != nil {
			if f.Censored {
				fmt.Fprintf(w, "  first %s: none in %d rolls\n", f.Rarity, f.Max)
			} else {
				fmt.Fprintf(w, "  first %s: %.4g rolls on average [%.4g, %.4g], at most %d, over %d players\n", f.Rarity, f.Mean, f.Low, f.High, f.Max, f.Episodes)
			}
		}
		if doc.Chart != "" {
			fmt.Fprintf(w, "chart -> %s (%dx%d)\n", doc.Chart, loottable.DefaultChart.W, loottable.DefaultChart.H)
		}
	})
}

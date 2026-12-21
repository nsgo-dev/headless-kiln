package loottable

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/inventory"
	"github.com/nsgo-dev/nsgo-game/pkg/loot"
)

func readSample(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func catalog(t *testing.T) *inventory.Catalog {
	t.Helper()
	cat, err := inventory.Parse(readSample(t, "dungeon.items.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return cat
}

func build(t *testing.T, data []byte, items *inventory.Catalog) *Compiled {
	t.Helper()
	s, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	c, ds := Build(s, "t.loottable.yaml", data, items)
	if c == nil || diag.HasErrors(ds) {
		t.Fatalf("Build: %v", ds)
	}
	return c
}

func TestPercentWeights(t *testing.T) {
	for _, tc := range []struct {
		ps   []float64
		want []float64
	}{
		{[]float64{60, 9.5, 0.5, 30}, []float64{120, 19, 1, 60}},
		{[]float64{0.6, 5.1, 94.3}, []float64{6, 51, 943}},
		{[]float64{25, 25, 50}, []float64{1, 1, 2}},
		{[]float64{0.000001, 99.999999}, []float64{1, 99999999}},
	} {
		got, ok := PercentWeights(tc.ps)
		if !ok || !slices.Equal(got, tc.want) {
			t.Errorf("PercentWeights(%v) = %v, %v, want %v", tc.ps, got, ok, tc.want)
		}
	}
	if _, ok := PercentWeights([]float64{0.0000001, 99.9999999}); ok {
		t.Error("a percentage below 0.000001 converted to a weight")
	}
}

// TestPercentRatios holds every converted table's weight ratios to its percentages within the rounding error Build reports, which is 0 for percentages of at most 6 decimals and below one unit of the 6th decimal otherwise.
func TestPercentRatios(t *testing.T) {
	for _, ps := range [][]string{
		{"60", "9.5", "0.5", "30"},
		{"33.3333333", "33.3333333", "33.3333334"},
		{"12.3456789", "45.6789012", "41.9754199"},
		{"0.6", "5.1", "94.3"},
	} {
		var b strings.Builder
		b.WriteString("version: 1\ntables:\n  - name: t\n    entries:\n")
		for i, p := range ps {
			b.WriteString("      - item: i" + string(rune('a'+i)) + "\n        percent: " + p + "\n")
		}
		c := build(t, []byte(b.String()), nil)
		info := c.Tables[0]
		exact := true
		for _, p := range ps {
			if i := strings.IndexByte(p, '.'); i >= 0 && len(p)-i-1 > percentDigits {
				exact = false
			}
		}
		if exact && info.RoundingError != 0 {
			t.Errorf("%v: rounding error %g, want 0", ps, info.RoundingError)
		}
		if info.RoundingError > 1e-6 {
			t.Errorf("%v: rounding error %g is above one unit of the 6th decimal", ps, info.RoundingError)
		}
		var total float64
		for _, e := range c.Doc.Tables[0].Entries {
			if e.Weight != math.Trunc(e.Weight) {
				t.Errorf("%v: weight %v is not an integer", ps, e.Weight)
			}
			total += e.Weight
		}
		for i, e := range c.Doc.Tables[0].Entries {
			if gap := math.Abs(100*e.Weight/total - *info.Entries[i].Percent); gap > info.RoundingError+1e-12 {
				t.Errorf("%v: entry %d gives %v%%, %g off its percentage, beyond the reported %g", ps, i, 100*e.Weight/total, gap, info.RoundingError)
			}
		}
	}
}

func TestBuildRoundTrip(t *testing.T) {
	data := readSample(t, "dungeon.loottable.yaml")
	c := build(t, data, catalog(t))
	if !bytes.HasPrefix(c.YAML, []byte(loot.SchemaComment+"\n")) {
		t.Errorf("document does not start with the schema comment:\n%s", c.YAML)
	}
	back, err := loot.Parse(c.YAML)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back, c.Doc) {
		t.Errorf("loot.Parse reads back\n%+v\nwant\n%+v", back, c.Doc)
	}
	again, err := loot.Encode(back)
	if err != nil || !bytes.Equal(again, c.YAML) {
		t.Errorf("loot.Encode of the parsed document differs: %v\n%s", err, again)
	}
	var ws []float64
	for _, e := range c.Doc.Tables[0].Entries {
		ws = append(ws, e.Weight)
	}
	if !slices.Equal(ws, []float64{120, 19, 1, 60}) {
		t.Errorf("chest weights %v, want 120, 19, 1, 60", ws)
	}
	want := map[string]string{"gold": "common", "potion": "common", "arrow": "common", "gold-ring": "rare", "dragon-scale": "epic", "crown": "legendary"}
	if !reflect.DeepEqual(c.Rarity, want) {
		t.Errorf("rarities %v, want %v", c.Rarity, want)
	}
}

func TestBuildDiagnostics(t *testing.T) {
	const head = "version: 1\ntables:\n  - name: t\n"
	for _, tc := range []struct {
		name, src, code, field string
		items                  bool
	}{
		{"unknown item", head + "    entries:\n      - item: sword\n        weight: 1\n", diag.CodeLoottableItemUnknown, "tables[0].entries[0].item", true},
		{"unknown guaranteed item", head + "    guaranteed:\n      - item: sword\n", diag.CodeLoottableItemUnknown, "tables[0].guaranteed[0].item", true},
		{"percent sum", head + "    entries:\n      - item: a\n        percent: 60\n      - item: b\n        percent: 30\n", diag.CodeLoottableWeight, "tables[0].entries", false},
		{"mixed", head + "    entries:\n      - item: a\n        percent: 60\n      - item: b\n        weight: 2\n", diag.CodeLoottableWeight, "tables[0].entries[1]", false},
		{"both", head + "    entries:\n      - item: a\n        percent: 100\n        weight: 2\n", diag.CodeLoottableWeight, "tables[0].entries[0]", false},
		{"no weight", head + "    entries:\n      - item: a\n", diag.CodeLoottableWeight, "tables[0].entries[0]", false},
		{"percent range", head + "    entries:\n      - item: a\n        percent: 120\n", diag.CodeLoottableWeight, "tables[0].entries[0].percent", false},
		{"guaranteed weight", head + "    guaranteed:\n      - item: a\n        weight: 1\n", diag.CodeLoottableWeight, "tables[0].guaranteed[0]", false},
		{"unknown rarity", head + "    entries:\n      - item: a\n        weight: 1\n        rarity: mythic\n", diag.CodeLoottableRarity, "tables[0].entries[0].rarity", false},
		{"two rarities", head + "    entries:\n      - item: a\n        weight: 1\n        rarity: rare\n  - name: u\n    entries:\n      - item: a\n        weight: 1\n", diag.CodeLoottableRarity, "tables[1].entries[0]", false},
		{"bad colour", "version: 1\nrarities:\n  - {name: x, color: blue}\ntables:\n  - name: t\n    entries:\n      - item: a\n        weight: 1\n", diag.CodeLoottableRarity, "rarities[0].color", false},
		{"unknown table", head + "    entries:\n      - table: nope\n        weight: 1\n", diag.CodeSchema, "tables[0].entries[0].table", false},
		{"cycle", head + "    entries:\n      - table: u\n        weight: 1\n  - name: u\n    entries:\n      - table: t\n        weight: 1\n", diag.CodeSchema, "", false},
		{"pity target", head + "    entries:\n      - item: a\n        weight: 1\n    pity:\n      - {name: p, item: b, guaranteeAt: 3}\n", diag.CodeSchema, "tables[0].pity[0].item", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, err := Parse([]byte(tc.src))
			if err != nil {
				t.Fatal(err)
			}
			var items *inventory.Catalog
			if tc.items {
				items = catalog(t)
			}
			c, ds := Build(s, "t.loottable.yaml", []byte(tc.src), items)
			if c != nil {
				t.Fatalf("Build compiled an invalid table: %s", c.YAML)
			}
			i := slices.IndexFunc(ds, func(d diag.Diagnostic) bool { return d.Code == tc.code })
			if i < 0 {
				t.Fatalf("no %s in %v", tc.code, ds)
			}
			if d := ds[i]; d.Severity != diag.Error || (tc.field != "" && d.Field != tc.field) || d.Line == 0 || d.File != "t.loottable.yaml" {
				t.Errorf("diagnostic %+v, want an error at %s with a line", d, tc.field)
			}
		})
	}
	for _, src := range []string{"", "version: 2\ntables: []\n", "version: 1\ntables: []\n", "version: 1\ntables:\n  - name: t\n    odds: 3\n", "version: 1\ntables:\n  - name: t\n---\nversion: 1\n"} {
		if _, err := Parse([]byte(src)); err == nil {
			t.Errorf("Parse(%q) succeeded", src)
		}
	}
}

func simulate(t *testing.T, file, table string, rolls int, seed uint64) (*Report, []diag.Diagnostic) {
	t.Helper()
	data := readSample(t, file)
	c := build(t, data, nil)
	rep, ds, err := Simulate(c, table, rolls, seed, file, data)
	if err != nil {
		t.Fatal(err)
	}
	return rep, ds
}

// allInside fails on every check of rep that is unsolved or outside its interval.
func allInside(t *testing.T, rep *Report, ds []diag.Diagnostic) {
	t.Helper()
	if len(ds) != 0 {
		t.Errorf("diagnostics: %v", ds)
	}
	in := func(what string, c Check) {
		if c.Inside == nil || !*c.Inside {
			t.Errorf("%s: %+v not inside its interval", what, c)
		}
	}
	for _, p := range rep.Picks {
		for _, e := range p.Entries {
			in(p.Table+" "+e.Entry, e.Rate)
		}
	}
	for _, p := range rep.Pity {
		in(p.Table+" pity "+p.Rule, p.Forced)
	}
	for _, it := range rep.Items {
		in(it.Item+" drops", it.Drops)
		in(it.Item+" quantity", it.Quantity)
	}
	for _, r := range rep.Rarities {
		in(r.Rarity, r.Drops)
	}
}

func TestSimulateDeterministic(t *testing.T) {
	a, ds := simulate(t, "dungeon.loottable.yaml", "chest", 40000, 7)
	allInside(t, a, ds)
	b, _ := simulate(t, "dungeon.loottable.yaml", "chest", 40000, 7)
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	if !bytes.Equal(ja, jb) {
		t.Error("two simulations with one seed differ")
	}
	c, _ := simulate(t, "dungeon.loottable.yaml", "chest", 40000, 8)
	if jc, _ := json.Marshal(c); bytes.Equal(ja, jc) {
		t.Error("another seed gives the same report")
	}
	f := a.FirstLegendary
	if f == nil || f.Rarity != "legendary" || f.Censored || f.Episodes < 100 || f.Mean < 1 || f.Max > 80 || f.Low > f.Mean || f.High < f.Mean {
		t.Errorf("first legendary %+v", f)
	}
	gold := a.Items[slices.IndexFunc(a.Items, func(it ItemRate) bool { return it.Item == "gold" })]
	if *gold.Drops.Expected != 1 || gold.Drops.Observed != 1 || *gold.Quantity.Expected != 15 {
		t.Errorf("guaranteed gold %+v", gold)
	}
}

// TestPityGuarantee holds hard pity to its limit: the soft and hard crown rule of the chest, and the banner's two hard rules, where the four-star rule may wait one pick more when the five-star rule forces the same pick.
func TestPityGuarantee(t *testing.T) {
	rep, ds := simulate(t, "dungeon.loottable.yaml", "chest", 40000, 7)
	allInside(t, rep, ds)
	if len(rep.Pity) != 1 || rep.Pity[0].Triggers == 0 || rep.Pity[0].LongestWait > 80 {
		t.Errorf("crown pity %+v", rep.Pity)
	}

	rep, ds = simulate(t, "banner.loottable.yaml", "banner", 60000, 3)
	allInside(t, rep, ds)
	limits := map[string]int{"five": 90, "four": 11}
	for _, p := range rep.Pity {
		if p.Triggers == 0 || p.LongestWait > limits[p.Rule] || p.LongestWait < limits[p.Rule]-30 {
			t.Errorf("banner pity %+v, limit %d", p, limits[p.Rule])
		}
	}
	// Soft pity from the 74th pick makes the five-star rate about 1.6%, well above its 0.6% base.
	five := rep.Picks[0].Entries[0]
	if five.Base != 0.006 || *five.Rate.Expected < 0.014 || *five.Rate.Expected > 0.018 {
		t.Errorf("five-star rate %+v", five)
	}
}

// TestPityLimit reports a hard rule whose target took longer than guaranteeAt, and one more pick per other hard rule of the table, as loottable-pity-limit, and a rule within its limit as nothing.
func TestPityLimit(t *testing.T) {
	src := []byte("version: 1\ntables:\n  - name: t\n    entries:\n      - item: a\n        weight: 1\n      - item: b\n        weight: 99\n    pity:\n      - {name: p, item: a, guaranteeAt: 20}\n      - {name: q, item: b, softFrom: 3, softStep: 1}\n")
	c := build(t, src, nil)
	tb := &c.Doc.Tables[0]
	held := []PityRate{{Rule: "p", GuaranteeAt: 20, LongestWait: 20}, {Rule: "q", LongestWait: 400}}
	if ds := pityLimits(tb, held, 0, "t.loottable.yaml", src); len(ds) != 0 {
		t.Errorf("a rule within its limit reports %v", ds)
	}
	late := []PityRate{{Rule: "p", GuaranteeAt: 20, LongestWait: 21}, {Rule: "q", LongestWait: 400}}
	ds := pityLimits(tb, late, 0, "t.loottable.yaml", src)
	if len(ds) != 1 || ds[0].Code != diag.CodeLoottablePityLimit || ds[0].Severity != diag.Error || ds[0].Field != "tables[0].pity[0]" || ds[0].Line == 0 {
		t.Errorf("diagnostics %v, want one loottable-pity-limit at tables[0].pity[0]", ds)
	}
}

// TestNestedRates multiplies rates through nested tables: the root picks the sub-table 20% of the time and it rolls twice, picking the item half the time, for 0.2 drops per roll and, at counts of 1 to 5, a quantity of 0.6.
func TestNestedRates(t *testing.T) {
	src := []byte("version: 1\ntables:\n  - name: root\n    entries:\n      - table: sub\n        percent: 20\n        count: 2\n      - nothing: true\n        percent: 80\n  - name: sub\n    entries:\n      - item: gem\n        percent: 50\n        count: {min: 1, max: 5}\n      - item: shard\n        percent: 50\n")
	c := build(t, src, nil)
	rep, ds, err := Simulate(c, "root", 50000, 4, "t.loottable.yaml", src)
	if err != nil {
		t.Fatal(err)
	}
	allInside(t, rep, ds)
	gem := rep.Items[0]
	if gem.Item != "gem" || math.Abs(*gem.Drops.Expected-0.2) > 1e-12 || math.Abs(*gem.Quantity.Expected-0.6) > 1e-12 {
		t.Errorf("gem %+v, want 0.2 drops and 0.6 quantity per roll", gem)
	}
}

// TestPickRatesChain checks the Markov chain of several pity rules against the renewal solution of one: a second rule that can never fire leaves the rates of the first unchanged.
func TestPickRatesChain(t *testing.T) {
	one := loot.Table{Name: "t", Entries: []loot.Entry{{Item: "a", Weight: 1}, {Item: "b", Weight: 9}, {Item: "c", Weight: 90}}, Pity: []loot.Pity{{Name: "a", Item: "a", GuaranteeAt: 30, SoftFrom: 20, SoftStep: 2}}}
	two := one
	two.Pity = append(slices.Clone(one.Pity), loot.Pity{Name: "c", Item: "c", GuaranteeAt: 1000})
	r1, f1, ok1 := pickRates(&one)
	r2, f2, ok2 := pickRates(&two)
	if !ok1 || !ok2 {
		t.Fatalf("unsolved: %v %v", ok1, ok2)
	}
	for i := range r1 {
		if math.Abs(r1[i]-r2[i]) > 1e-9 {
			t.Errorf("entry %d: renewal %v, chain %v", i, r1[i], r2[i])
		}
	}
	if math.Abs(f1[0]-f2[0]) > 1e-9 || f2[1] > 1e-12 {
		t.Errorf("forced: renewal %v, chain %v", f1, f2)
	}
}

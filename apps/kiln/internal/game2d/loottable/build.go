package loottable

import (
	"bytes"
	"fmt"
	"math"
	"reflect"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/inputprompts"
	"github.com/nsgo-dev/nsgo-game/pkg/inventory"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"github.com/nsgo-dev/nsgo-game/pkg/loot"
)

// percentTolerance is how far a table's percentages may sum from 100.
const percentTolerance = 1e-6

// Compiled is a loottable file compiled to an NSGo Game loot document: Doc is the document loot.Parse read back from YAML, the text loot.Encode wrote; Tiers are the rarity tiers, rarest last, Rarity maps each item to its tier, and Tables say how each table's entries became weights.
type Compiled struct {
	Doc    *loot.Document
	YAML   []byte
	Tiers  []Rarity
	Rarity map[string]string
	Tables []TableInfo
}

// TableInfo is how one table's entries became weights. Mode is percent when the entries give target percentages and weight otherwise; RoundingError is the largest gap, in percentage points, between an entry's target percentage and the chance its integer weight gives.
type TableInfo struct {
	Name          string      `json:"name"`
	Mode          string      `json:"mode"`
	RoundingError float64     `json:"roundingError"`
	Entries       []EntryInfo `json:"entries"`
}

// EntryInfo is one weighted entry: the percentage it asked for, the weight written and the chance that weight gives, in percent.
type EntryInfo struct {
	Entry         string   `json:"entry"`
	Rarity        string   `json:"rarity,omitempty"`
	Percent       *float64 `json:"percent,omitempty"`
	Weight        float64  `json:"weight"`
	Chance        float64  `json:"chance"`
	RoundingError float64  `json:"roundingError"`
}

// Build checks s, read from file's data, and compiles it into an NSGo Game loot document. A non-nil items catalog makes every item ID one it defines. Problems come back as diagnostics, positioned in data; the result is nil when any is an error.
func Build(s *Spec, file string, data []byte, items *inventory.Catalog) (*Compiled, []diag.Diagnostic) {
	var ds []diag.Diagnostic
	add := func(code, field, fix, format string, args ...any) {
		d := diag.Diagnostic{Severity: diag.Error, Code: code, Stage: diag.StageLint, File: file, Field: field, Message: fmt.Sprintf(format, args...), Fix: fix}
		d.Locate(data)
		ds = append(ds, d)
	}

	tiers := s.tiers()
	known := map[string]bool{}
	for i, r := range s.Rarities {
		field := loaderr.Path("rarities", i)
		switch {
		case r.Name == "":
			add(diag.CodeLoottableRarity, loaderr.Join(field, "name"), "name every rarity tier", "rarities[%d] has no name", i)
		case known[r.Name]:
			add(diag.CodeLoottableRarity, loaderr.Join(field, "name"), "give each rarity tier a unique name", "rarity %q is listed twice", r.Name)
		}
		known[r.Name] = true
		if _, err := inputprompts.ParseColor(r.Color); err != nil {
			add(diag.CodeLoottableRarity, loaderr.Join(field, "color"), "set color to #rrggbb", "rarity %q: color %v", r.Name, err)
		}
	}
	for _, r := range tiers {
		known[r.Name] = true
	}
	tierList := func() string {
		out := ""
		for i, r := range tiers {
			if i > 0 {
				out += ", "
			}
			out += r.Name
		}
		return out
	}

	itemRarity := map[string]string{}
	itemAt := map[string]string{}
	checkItem := func(field, item, rarity string) {
		if item == "" {
			return
		}
		if items != nil && !items.Has(item) {
			add(diag.CodeLoottableItemUnknown, loaderr.Join(field, "item"), "name an item the -items catalog defines, or add it there", "item %q is not in the -items catalog", item)
		}
		if prev, ok := itemRarity[item]; ok && prev != rarity {
			add(diag.CodeLoottableRarity, field, fmt.Sprintf("give %s one rarity in every table", item), "item %q is %s here but %s at %s", item, rarity, prev, itemAt[item])
			return
		}
		itemRarity[item], itemAt[item] = rarity, field
	}
	rarityOf := func(field, tableRarity string, e EntrySpec) string {
		r := e.Rarity
		if r == "" {
			r = tableRarity
		}
		if r == "" {
			return tiers[0].Name
		}
		if !known[r] {
			add(diag.CodeLoottableRarity, loaderr.Join(field, "rarity"), "use one of the rarity tiers: "+tierList(), "unknown rarity %q", r)
		}
		return r
	}

	doc := &loot.Document{Version: loot.CurrentVersion, Tables: make([]loot.Table, len(s.Tables))}
	infos := make([]TableInfo, len(s.Tables))
	for ti, t := range s.Tables {
		tPath := loaderr.Path("tables", ti)
		if t.Rarity != "" && !known[t.Rarity] {
			add(diag.CodeLoottableRarity, loaderr.Join(tPath, "rarity"), "use one of the rarity tiers: "+tierList(), "table %q: unknown rarity %q", t.Name, t.Rarity)
		}
		lt := loot.Table{Name: t.Name, Rolls: t.Rolls, Pity: t.Pity}
		for gi, e := range t.Guaranteed {
			field := loaderr.Join(tPath, "guaranteed", gi)
			if e.Weight != nil || e.Percent != nil {
				add(diag.CodeLoottableWeight, field, "remove weight and percent from a guaranteed entry, which drops on every roll", "table %q: guaranteed entry %s has a weight or percent", t.Name, e.Label())
			}
			checkItem(field, e.Item, rarityOf(field, t.Rarity, e))
			lt.Guaranteed = append(lt.Guaranteed, loot.Entry{Item: e.Item, Table: e.Table, Nothing: e.Nothing, Count: e.Count})
		}

		info := TableInfo{Name: t.Name, Mode: "weight", Entries: []EntryInfo{}}
		percents := 0
		for _, e := range t.Entries {
			if e.Percent != nil {
				percents++
			}
		}
		if percents > 0 {
			info.Mode = "percent"
		}
		ps := make([]float64, len(t.Entries))
		ws := make([]float64, len(t.Entries))
		weightsOK := true
		for ei, e := range t.Entries {
			field := loaderr.Join(tPath, "entries", ei)
			switch {
			case e.Weight != nil && e.Percent != nil:
				add(diag.CodeLoottableWeight, field, "keep either weight or percent", "table %q: entry %s sets both weight and percent", t.Name, e.Label())
				weightsOK = false
			case percents > 0 && e.Percent == nil:
				add(diag.CodeLoottableWeight, field, "give every entry of the table a percent, or every entry a weight", "table %q: entry %s has no percent while other entries of the table do", t.Name, e.Label())
				weightsOK = false
			case e.Percent != nil:
				p := *e.Percent
				if !(p > 0 && p <= 100) {
					add(diag.CodeLoottableWeight, loaderr.Join(field, "percent"), "set percent in (0, 100]", "table %q: entry %s: percent %v is outside (0, 100]", t.Name, e.Label(), p)
					weightsOK = false
				}
				ps[ei] = p
			case e.Weight == nil:
				add(diag.CodeLoottableWeight, field, "give the entry a weight or a percent", "table %q: entry %s has no weight or percent", t.Name, e.Label())
				weightsOK = false
			default:
				ws[ei] = *e.Weight
			}
			checkItem(field, e.Item, rarityOf(field, t.Rarity, e))
		}
		if percents > 0 && weightsOK {
			var sum float64
			for _, p := range ps {
				sum += p
			}
			if math.Abs(sum-100) > percentTolerance {
				fix := fmt.Sprintf("make the percentages add up to 100, for example with a nothing entry of %s%%", trimFloat(100-sum))
				if sum > 100 {
					fix = "lower the percentages so they add up to 100"
				}
				add(diag.CodeLoottableWeight, loaderr.Join(tPath, "entries"), fix, "table %q: percentages add up to %s, not 100", t.Name, trimFloat(sum))
				weightsOK = false
			} else if conv, ok := PercentWeights(ps); !ok {
				add(diag.CodeLoottableWeight, loaderr.Join(tPath, "entries"), fmt.Sprintf("raise every percentage to at least %s", trimFloat(100/float64(percentScale))), "table %q: a percentage is too small for an integer weight at %d parts per 100%%", t.Name, percentScale)
				weightsOK = false
			} else {
				ws = conv
			}
		}
		var total float64
		for _, w := range ws {
			total += w
		}
		for ei, e := range t.Entries {
			ee := loot.Entry{Item: e.Item, Table: e.Table, Nothing: e.Nothing, Weight: ws[ei], Count: e.Count}
			lt.Entries = append(lt.Entries, ee)
			ei2 := EntryInfo{Entry: e.Label(), Weight: ws[ei]}
			if e.Item != "" {
				ei2.Rarity = itemRarity[e.Item]
			}
			if weightsOK && total > 0 {
				ei2.Chance = round10(100 * ws[ei] / total)
			}
			if e.Percent != nil {
				p := *e.Percent
				ei2.Percent = &p
				ei2.RoundingError = round10(math.Abs(ei2.Chance - p))
				info.RoundingError = max(info.RoundingError, ei2.RoundingError)
			}
			info.Entries = append(info.Entries, ei2)
		}
		doc.Tables[ti] = lt
		infos[ti] = info
	}
	if diag.HasErrors(ds) {
		return nil, ds
	}

	fromLoot := func(err error) []diag.Diagnostic {
		d, ok := diag.FromLoadErr(err, diag.StageSchema)
		if !ok {
			d = diag.Diagnostic{Severity: diag.Error, Code: diag.CodeSchema, Stage: diag.StageSchema, Message: err.Error()}
		}
		d.File = file
		d.Locate(data)
		return append(ds, d)
	}
	encoded, err := loot.Encode(doc)
	if err != nil {
		return nil, fromLoot(err)
	}
	back, err := loot.Parse(encoded)
	if err != nil {
		return nil, fromLoot(err)
	}
	if !reflect.DeepEqual(back, normalized(doc)) {
		return nil, fromLoot(fmt.Errorf("loottable: loot.Parse read back a different document than loot.Encode wrote"))
	}
	if again, err := loot.Encode(back); err != nil || !bytes.Equal(again, encoded) {
		return nil, fromLoot(fmt.Errorf("loottable: loot.Encode does not round-trip its own text"))
	}
	return &Compiled{Doc: back, YAML: encoded, Tiers: tiers, Rarity: itemRarity, Tables: infos}, ds
}

// normalized returns doc with the empty lists loot.Parse reads as nil set to nil, so it compares equal to what Parse returns.
func normalized(doc *loot.Document) *loot.Document {
	out := &loot.Document{Version: doc.Version, Tables: make([]loot.Table, len(doc.Tables))}
	for i, t := range doc.Tables {
		if len(t.Guaranteed) == 0 {
			t.Guaranteed = nil
		}
		if len(t.Entries) == 0 {
			t.Entries = nil
		}
		if len(t.Pity) == 0 {
			t.Pity = nil
		}
		out.Tables[i] = t
	}
	return out
}

// round10 rounds f to 10 decimals, so reports leave out floating-point noise.
func round10(f float64) float64 { return math.Round(f*1e10) / 1e10 }

// trimFloat formats f with at most 6 decimals and no trailing zeros.
func trimFloat(f float64) string {
	s := fmt.Sprintf("%.6f", f)
	for s[len(s)-1] == '0' {
		s = s[:len(s)-1]
	}
	if s[len(s)-1] == '.' {
		s = s[:len(s)-1]
	}
	if s == "-0" {
		s = "0"
	}
	return s
}

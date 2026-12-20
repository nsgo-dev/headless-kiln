// Package mergeart draws the item art of a merge game (merge-2, as Merge Mansion and Travel Town play it) in NSGo Game's own terms (pkg/mergegame) for kiln mergeset: per chain a ladder of tiers whose icons grow in size, detail and value, a generator chain whose levels drop the chain's low tiers, and optional order-board and crate frames, packed into a TexturePacker atlas whose frame names are mergegame's tier IDs. It also writes the chains and generators documents mergegame.Parse and mergegame.ParseGenerators read, and draws a sample board filled by tapping the generators with mergegame's Board.Tap.
package mergeart

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Theme is a built-in chain look: the silhouette its tiers share, the colours its tiers ramp through from the lowest to the highest, a name for each tier and the sell value of tier 1.
type Theme struct {
	ID     string   `json:"id"`
	Labels []string `json:"labels"`
	Base   int      `json:"base"`
	shape  shapeKind
	ramp   []rgb
}

type shapeKind int

const (
	shapeFlower shapeKind = iota
	shapeCoin
	shapeGem
	shapeFlask
	shapeStar
)

// MaxTiers is the most tiers a chain has; mergegame needs at least two (MinTiers).
const MaxTiers = 8

// MinTiers is the fewest tiers mergegame accepts in a chain.
const MinTiers = 2

// Themes are the built-in chain looks, in the order kiln mergeset lists them.
var Themes = []Theme{
	{ID: "plant", Base: 1, shape: shapeFlower, Labels: []string{"seed", "sprout", "bud", "flower", "bouquet", "vase", "planter", "garden"}, ramp: []rgb{{0.42, 0.68, 0.3}, {0.96, 0.62, 0.3}, {0.93, 0.36, 0.6}}},
	{ID: "coin", Base: 2, shape: shapeCoin, Labels: []string{"copper", "silver", "gold", "stack", "purse", "chest", "vault", "hoard"}, ramp: []rgb{{0.72, 0.42, 0.2}, {0.78, 0.8, 0.84}, {1, 0.8, 0.22}}},
	{ID: "gem", Base: 3, shape: shapeGem, Labels: []string{"shard", "chip", "gem", "cut gem", "ring", "tiara", "crown", "treasure"}, ramp: []rgb{{0.36, 0.62, 0.92}, {0.55, 0.38, 0.95}, {0.96, 0.32, 0.55}}},
	{ID: "potion", Base: 2, shape: shapeFlask, Labels: []string{"drop", "vial", "flask", "potion", "tonic", "elixir", "cauldron", "fountain"}, ramp: []rgb{{0.3, 0.78, 0.7}, {0.4, 0.5, 0.95}, {0.82, 0.3, 0.9}}},
	{ID: "star", Base: 1, shape: shapeStar, Labels: []string{"spark", "glint", "twinkle", "star", "comet", "nova", "galaxy", "cosmos"}, ramp: []rgb{{0.98, 0.88, 0.45}, {1, 0.66, 0.22}, {1, 0.42, 0.3}}},
}

// ThemeIDs are the built-in theme IDs in order.
func ThemeIDs() []string {
	out := make([]string, len(Themes))
	for i, th := range Themes {
		out[i] = th.ID
	}
	return out
}

func themeOf(id string) (Theme, bool) {
	i := slices.IndexFunc(Themes, func(th Theme) bool { return th.ID == id })
	if i < 0 {
		return Theme{}, false
	}
	return Themes[i], true
}

// Chain is one chain a set draws: its mergegame chain ID, the theme it is drawn in and its number of tiers.
type Chain struct {
	ID    string `json:"id"`
	Theme string `json:"theme"`
	Tiers int    `json:"tiers"`
}

// Reserved are the names a chain ID may not take, since they name the extra frames.
var Reserved = []string{"order", "crate"}

// ParseChains reads a comma-separated list of id[=theme][:tiers] entries: a chain id that is not a theme's needs =theme, and a chain without :tiers gets tiers.
func ParseChains(spec string, tiers int) ([]Chain, error) {
	var out []Chain
	for entry := range strings.SplitSeq(spec, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			return nil, fmt.Errorf("an empty chain entry; write id[=theme][:tiers], such as plant or herb=plant:6")
		}
		c := Chain{Tiers: tiers}
		if head, n, ok := strings.Cut(entry, ":"); ok {
			v, err := strconv.Atoi(n)
			if err != nil {
				return nil, fmt.Errorf("chain %q: tiers %q is not a number", head, n)
			}
			entry, c.Tiers = head, v
		}
		c.ID, c.Theme = entry, entry
		if id, th, ok := strings.Cut(entry, "="); ok {
			c.ID, c.Theme = id, th
		}
		if err := validID(c.ID); err != nil {
			return nil, err
		}
		if _, ok := themeOf(c.Theme); !ok {
			return nil, fmt.Errorf("chain %q: unknown theme %q; the themes are %s, and another id names one with id=theme", c.ID, c.Theme, strings.Join(ThemeIDs(), ", "))
		}
		if c.Tiers < MinTiers || c.Tiers > MaxTiers {
			return nil, fmt.Errorf("chain %q has %d tiers; a chain has %d to %d (mergegame needs at least %d)", c.ID, c.Tiers, MinTiers, MaxTiers, MinTiers)
		}
		if slices.ContainsFunc(out, func(o Chain) bool { return o.ID == c.ID }) {
			return nil, fmt.Errorf("chain %q is listed twice", c.ID)
		}
		out = append(out, c)
	}
	return out, nil
}

// validID accepts the chain IDs that make plain frame and file names: letters, digits, '_' and '-', not one of Reserved.
func validID(id string) error {
	if id == "" {
		return fmt.Errorf("a chain id is empty")
	}
	for _, r := range id {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
			return fmt.Errorf("chain id %q may hold only letters, digits, '_' and '-'", id)
		}
	}
	if slices.Contains(Reserved, id) {
		return fmt.Errorf("chain id %q names an extra frame; pick another", id)
	}
	return nil
}

// TierName is the frame name and mergegame tier ID of tier t (from 1) of chain.
func TierName(chain string, t int) string { return chain + "_" + strconv.Itoa(t) }

// GeneratorChain is the mergegame chain ID of chain's generators.
func GeneratorChain(chain string) string { return chain + "_gen" }

// GeneratorName is the frame name and mergegame tier ID of level k (from 1) of chain's generator.
func GeneratorName(chain string, k int) string { return GeneratorChain(chain) + "_" + strconv.Itoa(k) }

// Value is the sell value of tier t (from 1) of a chain whose tier 1 is worth base: base times 2^t-1, so a merged item is always worth more than the two it took.
func Value(base, t int) int { return base * (1<<t - 1) }

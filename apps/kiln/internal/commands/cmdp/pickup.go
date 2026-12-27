package cmdp

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
)

// pickupCommand generates procedural RPG and shooter game pickups, collectibles, and loot containers.
var PickupCommand = &clikit.Command{
	Name:    "pickup",
	Summary: "Generate procedural RPG and shooter game pickups, collectibles and loot containers",
	Define:  definePickup,
}

type pickupResult struct {
	clikit.Result
	Type        string          `json:"type"`
	Rarity      string          `json:"rarity"`
	Pivot       string          `json:"pivot"`
	Open        float64         `json:"open"`
	Emissive    float64         `json:"emissive"`
	Scale       float64         `json:"scale"`
	Seed        int64           `json:"seed"`
	File        string          `json:"file"`
	Bytes       int             `json:"bytes"`
	Meshes      int             `json:"meshes"`
	Materials   []string        `json:"materials"`
	Vertices    int             `json:"vertices"`
	Triangles   int             `json:"triangles"`
	Bounds      *scenecore4.Box `json:"bounds"`
	HasTangents bool            `json:"hasTangents"`
}

func definePickup(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		pickupType string
		rarity     string
		pivot      string
		open       float64
		emissive   float64
		scale      float64
		seed       int64
		out        string
		asJSON     bool
	)
	fs.StringVar(&pickupType, "type", sceneprop.DefaultPickupType, "pickup `type`: health-potion, mana-potion, coin-stack, gem-crystal, ammo-crate, medkit, keycard, treasure-chest, or orb-relic; kiln gen mesh potion, coin, gem, ammobox, medkit, key and chest are the full version of each but orb-relic")
	fs.StringVar(&rarity, "rarity", sceneprop.DefaultPickupRarity, "rarity `tier` tuning trim metal and emissive glow: common, uncommon, rare, epic, or legendary")
	fs.StringVar(&pivot, "pivot", sceneprop.DefaultPickupPivot, "origin `mode`: bottom (rests flush on Y=0) or center (geometric center at origin for hovering/spinning)")
	fs.Float64Var(&open, "open", sceneprop.DefaultPickupOpen, "lid opening `fraction` in [0, 1] for treasure-chest")
	fs.Float64Var(&emissive, "emissive", sceneprop.DefaultPickupEmissive, "emissive glow intensity `multiplier` (>= 0)")
	fs.Float64Var(&scale, "scale", sceneprop.DefaultPickupScale, "uniform scale `factor` applied to the pickup")
	fs.Int64Var(&seed, "seed", sceneprop.DefaultPickupSeed, "deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("pickup takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("pickup needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		emissiveExplicit := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "emissive" {
				emissiveExplicit = true
			}
		})

		spec := sceneprop.PickupSpec{
			Type:             pickupType,
			Rarity:           rarity,
			Pivot:            pivot,
			Open:             open,
			Emissive:         emissive,
			EmissiveExplicit: emissiveExplicit,
			Scale:            scale,
			Seed:             seed,
		}
		builtScene, stats, err := sceneprop.BuildPickup(spec)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		glbBytes, report, err := sceneexportglb.ExportGLB(builtScene.Built, nil)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, glbBytes); err != nil {
			return err
		}

		bounds := stats.Bounds
		doc := pickupResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "pickup",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        stats.Type,
			Rarity:      stats.Rarity,
			Pivot:       stats.Pivot,
			Open:        stats.Open,
			Emissive:    stats.Emissive,
			Scale:       stats.Scale,
			Seed:        stats.Seed,
			File:        out,
			Bytes:       len(glbBytes),
			Meshes:      report.Meshes,
			Materials:   stats.Materials,
			Vertices:    stats.Vertices,
			Triangles:   stats.Triangles,
			Bounds:      &bounds,
			HasTangents: stats.HasTangents,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated pickup %s (%s, pivot %s, scale %.2f, seed %d, %d tris, materials: %s) -> %s (%d bytes)\n",
				stats.Type, stats.Rarity, stats.Pivot, stats.Scale, stats.Seed, stats.Triangles, strings.Join(stats.Materials, ","), out, len(glbBytes))
		})
	}
}

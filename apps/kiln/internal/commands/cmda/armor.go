package cmda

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

// armorCommand generates socket-origin-aligned modular RPG armor and equipment pieces.
var ArmorCommand = &clikit.Command{
	Name:    "armor",
	Summary: "Generate socket-aligned modular RPG armor and equipment pieces",
	Define:  defineArmor,
}

type armorResult struct {
	clikit.Result
	Piece           string          `json:"piece"`
	Material        string          `json:"material"`
	Side            string          `json:"side"`
	Socket          string          `json:"socket"`
	Scale           float64         `json:"scale"`
	Ornate          float64         `json:"ornate"`
	Seed            int64           `json:"seed"`
	File            string          `json:"file"`
	Bytes           int             `json:"bytes"`
	Meshes          int             `json:"meshes"`
	Materials       []string        `json:"materials"`
	Vertices        int             `json:"vertices"`
	Triangles       int             `json:"triangles"`
	Bounds          *scenecore4.Box `json:"bounds"`
	HasTangents     bool            `json:"hasTangents"`
	HasVertexColors bool            `json:"hasVertexColors"`
}

func defineArmor(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		piece      string
		material   string
		side       string
		scale      float64
		ornate     float64
		seed       int64
		windColors bool
		out        string
		asJSON     bool
	)
	fs.StringVar(&piece, "piece", sceneprop.DefaultArmorPiece, "armor `piece`: helmet, pauldron, chestplate, gauntlet, greaves, shield, cape, or backpack; pieces of one -material match, and kiln gen mesh helm, shield and backpack are the full version of helmet, shield and backpack")
	fs.StringVar(&material, "material", sceneprop.DefaultArmorMaterial, "PBR material `style`: iron, steel, gold, obsidian, leather, or scifi-composite")
	fs.StringVar(&side, "side", "", "attachment `side`: left, right, or pair for paired pieces (pauldron, gauntlet, greaves) and left or right for shield; defaults to left for sided pieces")
	fs.Float64Var(&scale, "scale", sceneprop.DefaultArmorScale, "uniform scale `factor` applied to the armor piece")
	fs.Float64Var(&ornate, "ornate", sceneprop.DefaultArmorOrnate, "ornateness `level` in [0, 1] controlling crests, trim, and rivets")
	fs.Int64Var(&seed, "seed", sceneprop.DefaultArmorSeed, "deterministic RNG `seed` for procedural variations")
	fs.BoolVar(&windColors, "wind-colors", false, "with -piece cape, write the cloth-pin weights kiln clothsim -pin vcolor reads into COLOR_0 (R, G and B, 0 at the shoulders to 1 at the hem), which viewers multiply into the base color")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("armor takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("armor needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		spec := sceneprop.ArmorSpec{
			Piece:      piece,
			Material:   material,
			Side:       side,
			Scale:      scale,
			Ornate:     ornate,
			Seed:       seed,
			WindColors: windColors,
		}
		builtScene, stats, err := sceneprop.BuildArmor(spec)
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
		doc := armorResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "armor",
				Diagnostics: []diag.Diagnostic{},
			},
			Piece:           stats.Piece,
			Material:        stats.Material,
			Side:            stats.Side,
			Socket:          stats.Socket,
			Scale:           stats.Scale,
			Ornate:          stats.Ornate,
			Seed:            stats.Seed,
			File:            out,
			Bytes:           len(glbBytes),
			Meshes:          report.Meshes,
			Materials:       stats.Materials,
			Vertices:        stats.Vertices,
			Triangles:       stats.Triangles,
			Bounds:          &bounds,
			HasTangents:     stats.HasTangents,
			HasVertexColors: stats.HasVertexColors,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated armor %s (%s, side %s, socket %s, scale %.2f, ornate %.2f, seed %d, %d tris, materials: %s) -> %s (%d bytes)\n",
				stats.Piece, stats.Material, stats.Side, stats.Socket, stats.Scale, stats.Ornate, stats.Seed, stats.Triangles, strings.Join(stats.Materials, ","), out, len(glbBytes))
		})
	}
}

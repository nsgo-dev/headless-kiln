package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// armorCommand generates socket-origin-aligned modular RPG armor and equipment pieces.
var armorCommand = &command{
	name:    "armor",
	summary: "Generate socket-aligned modular RPG armor and equipment pieces",
	define:  defineArmor,
}

type armorResult struct {
	result
	Piece           string     `json:"piece"`
	Material        string     `json:"material"`
	Side            string     `json:"side"`
	Socket          string     `json:"socket"`
	Scale           float64    `json:"scale"`
	Ornate          float64    `json:"ornate"`
	Seed            int64      `json:"seed"`
	File            string     `json:"file"`
	Bytes           int        `json:"bytes"`
	Meshes          int        `json:"meshes"`
	Materials       []string   `json:"materials"`
	Vertices        int        `json:"vertices"`
	Triangles       int        `json:"triangles"`
	Bounds          *scene.Box `json:"bounds"`
	HasTangents     bool       `json:"hasTangents"`
	HasVertexColors bool       `json:"hasVertexColors"`
}

func defineArmor(a *app, fs *flag.FlagSet) func([]string) error {
	var (
		piece    string
		material string
		side     string
		scale    float64
		ornate   float64
		seed     int64
		out      string
		asJSON   bool
	)
	fs.StringVar(&piece, "piece", scene.DefaultArmorPiece, "armor `piece`: helmet, pauldron, chestplate, gauntlet, greaves, shield, cape, or backpack")
	fs.StringVar(&material, "material", scene.DefaultArmorMaterial, "PBR material `style`: iron, steel, gold, obsidian, leather, or scifi-composite")
	fs.StringVar(&side, "side", "", "attachment `side`: left, right, or pair for paired pieces (pauldron, gauntlet, greaves) and left or right for shield; defaults to left for sided pieces")
	fs.Float64Var(&scale, "scale", scene.DefaultArmorScale, "uniform scale `factor` applied to the armor piece")
	fs.Float64Var(&ornate, "ornate", scene.DefaultArmorOrnate, "ornateness `level` in [0, 1] controlling crests, trim, and rivets")
	fs.Int64Var(&seed, "seed", scene.DefaultArmorSeed, "deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return usagef("armor takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return usagef("armor needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o must end in .glb, got %q", out)
		}

		spec := scene.ArmorSpec{
			Piece:    piece,
			Material: material,
			Side:     side,
			Scale:    scale,
			Ornate:   ornate,
			Seed:     seed,
		}
		builtScene, stats, err := scene.BuildArmor(spec)
		if err != nil {
			return usagef("%v", err)
		}
		glbBytes, report, err := scene.ExportGLB(builtScene.Built, nil)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := media.WriteFile(out, glbBytes); err != nil {
			return err
		}

		bounds := stats.Bounds
		doc := armorResult{
			result: result{
				Version:     jsonVersion,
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
		return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
			fmt.Fprintf(w, "generated armor %s (%s, side %s, socket %s, scale %.2f, ornate %.2f, seed %d, %d tris, materials: %s) -> %s (%d bytes)\n",
				stats.Piece, stats.Material, stats.Side, stats.Socket, stats.Scale, stats.Ornate, stats.Seed, stats.Triangles, strings.Join(stats.Materials, ","), out, len(glbBytes))
		})
	}
}

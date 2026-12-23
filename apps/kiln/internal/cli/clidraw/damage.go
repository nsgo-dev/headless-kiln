package clidraw

import (
	"flag"
	"fmt"
	iofs "io/fs"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshcolorbake"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
)

var DamageCommand = &cliassemble2.Command{
	Name:    "damage",
	Args:    "<prop" + clicore.ModelArgExts + ">",
	Summary: "Make progressive damage stages of a model (dents, scorch and crack decals, missing pieces) with a health swap manifest and engine sidecars",
	Define:  defineDamage,
}

type DamageResult struct {
	clicore.JSONResult
	Input        string                             `json:"input"`
	OutDir       string                             `json:"outDir"`
	ManifestFile string                             `json:"manifestFile"`
	Files        []string                           `json:"files"`
	Manifest     authormeshcolorbake.DamageManifest `json:"manifest"`
}

func defineDamage(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		stages      int
		names       string
		thresholds  string
		dent        string
		dentFreq    float64
		decals      int
		decalStyles string
		decalSize   string
		texSize     int
		chunks      int
		missing     float64
		missingFrom int
		holes       string
		material    string
		impactStr   string
		seed        int64
		outDir      string
		export      string
		asJSON      bool
	)
	fs.IntVar(&stages, "stages", authormeshcolorbake.DefaultDamageStages, fmt.Sprintf("number of stages `N` in [2, %d], intact first", authormeshcolorbake.MaxDamageStages))
	fs.StringVar(&names, "names", "", "stage `names` n1,n2,... naming each stage's .glb (default intact,scuffed,damaged,wrecked for 4 stages)")
	fs.StringVar(&thresholds, "thresholds", "", "health `h1,h2,...` in [0, 1] at or below which each stage shows, falling strictly from 1 (default evenly spaced)")
	fs.StringVar(&dent, "dent", "auto", "dent depth on the last stage: auto (1.2% of the bounds' diagonal) or `metres` (0 for none)")
	fs.Float64Var(&dentFreq, "dent-freq", 0, "spatial `frequency` of the dent noise (default 3 over the bounds' diagonal)")
	fs.IntVar(&decals, "decals", authormeshcolorbake.DefaultDamageDecals, fmt.Sprintf("scorch and crack decals on the last stage `N` in [0, %d]; earlier stages carry a share", authormeshcolorbake.MaxDamageDecals))
	fs.StringVar(&decalStyles, "decal-styles", strings.Join(authormeshcolorbake.DefaultDamageDecalStyles, ","), "kiln gen tex damage `styles` the decals cycle through: "+strings.Join(mediatexdelight.ListTexDamageStyles(), ", "))
	fs.StringVar(&decalSize, "decal-size", "auto", "decal width: auto (25% of the bounds' diagonal) or `metres`")
	fs.IntVar(&texSize, "tex-size", authormeshcolorbake.DefaultDamageTexSize, fmt.Sprintf("stamped base color texture `size` in [%d, %d]", authormeshcolorbake.MinDecalStampTexSize, authormeshcolorbake.MaxDecalStampTexSize))
	fs.IntVar(&chunks, "chunks", authormeshcolorbake.DefaultDamageChunks, "Voronoi cells `N` of the partial fracture")
	fs.Float64Var(&missing, "missing", authormeshcolorbake.DefaultDamageMissing, "`share` in [0, 1) of the cells gone on the last stage; 0 keeps every piece")
	fs.IntVar(&missingFrom, "missing-from", 0, "first `stage` index with missing pieces (default the last two stages)")
	fs.StringVar(&holes, "holes", "cap", "finish the holes of missing pieces: "+strings.Join(authormeshcolorbake.DamageHoleModes, " (close with cut faces) or ")+" (leave open)")
	fs.StringVar(&material, "material", "wood", "destruct `preset` for the cut faces and the debris mass: "+strings.Join(authormeshislands.DestructMaterialNames, ", "))
	fs.StringVar(&impactStr, "impact", "", "point `x,y,z` damage spreads from (default a seeded point on the upper surface)")
	fs.Int64Var(&seed, "seed", 1, "deterministic `seed` for decals, impact point, fracture and noise")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` (default out/<name>-damage)")
	fs.StringVar(&export, "engine", "", "write swap sidecars for the `engines` "+strings.Join(authormeshcolorbake.DamageExportEngines, ", ")+" (comma-separated)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("damage takes one input model, got %d arguments", len(args))
		}
		inPath := args[0]
		if !clicore.IsMeshModel(inPath) {
			return clicore.Usagef("damage reads a model file (%s), got %q", clicore.ModelArgExts, inPath)
		}
		opts := authormeshcolorbake.DamageOptions{
			Stages:        stages,
			DentFrequency: dentFreq,
			Decals:        decals,
			TexSize:       texSize,
			Chunks:        chunks,
			Missing:       missing,
			MissingFrom:   missingFrom,
			Holes:         holes,
			Material:      material,
			Seed:          seed,
		}
		if stages < 2 || stages > authormeshcolorbake.MaxDamageStages {
			return clicore.Usagef("-stages must be in [2, %d], got %d", authormeshcolorbake.MaxDamageStages, stages)
		}
		if s := strings.TrimSpace(names); s != "" {
			for n := range strings.SplitSeq(s, ",") {
				opts.StageNames = append(opts.StageNames, strings.TrimSpace(n))
			}
		}
		if s := strings.TrimSpace(thresholds); s != "" {
			ts, err := clicore.ParseDestructList("-thresholds", s)
			if err != nil {
				return err
			}
			opts.Thresholds = ts
		}
		var err error
		if opts.Dent, err = parseAutoMetres("-dent", dent, true); err != nil {
			return err
		}
		if opts.DecalSize, err = parseAutoMetres("-decal-size", decalSize, false); err != nil {
			return err
		}
		if opts.DecalSize < 0 {
			opts.DecalSize = 0
		}
		for st := range strings.SplitSeq(decalStyles, ",") {
			if st = strings.TrimSpace(st); st != "" {
				opts.DecalStyles = append(opts.DecalStyles, st)
			}
		}
		if s := strings.TrimSpace(impactStr); s != "" {
			iv, err := climesh.ParseVec3Flag("-impact", s)
			if err != nil {
				return err
			}
			opts.Impact = &cadcore.Vec3{X: float64(iv.X), Y: float64(iv.Y), Z: float64(iv.Z)}
		}
		if opts.Exports, err = clicore.ParseExportEngines(export, authormeshcolorbake.DamageExportEngines); err != nil {
			return err
		}
		stem := clicore.SanitizeFilePart(strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath)))
		opts.Name = stem
		if outDir == "" {
			outDir = filepath.Join("out", stem+"-damage")
		}

		if err := opts.Normalize(); err != nil {
			return clicore.Usagef("%s", strings.TrimPrefix(err.Error(), "damage: "))
		}
		if clicore.IsConvertedModel(inPath) {
			// Every stage starts from the model as loaded, so convert it once.
			abs, err := filepath.Abs(inPath)
			if err != nil {
				return err
			}
			fsys, name, err := climesh.ModelDirFS(abs)
			if err != nil {
				return err
			}
			opts.OpenModel = func(string) (iofs.FS, string, error) { return fsys, name, nil }
		}
		res, err := authormeshcolorbake.BuildDamageStates(inPath, opts)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}
		doc := DamageResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "damage", Diagnostics: []diag.Diagnostic{}},
			Input:      inPath,
			OutDir:     outDir,
			Manifest:   res.Manifest,
		}
		for _, f := range append(append([]authormeshcolorbake.DamageFile{}, res.Models...), res.Exports...) {
			p := filepath.Join(outDir, f.Name)
			if err := mediaexr.WriteFile(p, f.Data); err != nil {
				return err
			}
			doc.Files = append(doc.Files, p)
		}
		doc.ManifestFile = filepath.Join(outDir, "damage.json")
		if err := mediaexr.WriteFile(doc.ManifestFile, res.ManifestJSON); err != nil {
			return err
		}
		if !asJSON {
			for _, w := range res.Manifest.Warnings {
				fmt.Fprintf(a.Stderr, "kiln damage: warning: %s\n", w)
			}
			for _, st := range res.Manifest.Stages {
				fmt.Fprintf(a.Stdout, "%s (health<=%.3g, dent=%.4gm, decals=%d, missing=%d, tris=%d)\n",
					filepath.Join(outDir, st.File), st.Health, st.Dent, st.Decals, len(st.Missing), st.Triangles)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// parseAutoMetres reads auto, returned as -1, or a length in metres, >= 0 when zeroOK and > 0 otherwise.
func parseAutoMetres(flagName, s string, zeroOK bool) (float64, error) {
	s = strings.TrimSpace(s)
	if s == "auto" {
		return -1, nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || (!zeroOK && v == 0) {
		want := "> 0"
		if zeroOK {
			want = ">= 0"
		}
		return 0, clicore.Usagef("%s wants auto or metres %s, got %q", flagName, want, s)
	}
	return v, nil
}

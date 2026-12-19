package cmdt

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
)

// trimtexCommand synthesizes horizontally-seamless AAA procedural PBR trim-sheet texture sets.
var TrimtexCommand = &clikit.Command{
	Name:    "trimtex",
	Summary: "Generate horizontally-seamless procedural PBR trim-sheet texture sets and UV band layout",
	Define:  defineTrimTex,
}

type trimtexResult struct {
	clikit.Result
	Theme     mediatrimsheet.TrimTexTheme  `json:"theme"`
	Size      int                          `json:"size"`
	Wear      float64                      `json:"wear"`
	DirectX   bool                         `json:"directx"`
	Seed      int64                        `json:"seed"`
	OutDir    string                       `json:"outDir"`
	Albedo    string                       `json:"albedo"`
	Normal    string                       `json:"normal"`
	Roughness string                       `json:"roughness"`
	Metallic  string                       `json:"metallic"`
	AO        string                       `json:"ao"`
	Height    string                       `json:"height"`
	ORM       string                       `json:"orm"`
	Emissive  string                       `json:"emissive,omitempty"`
	Manifest  string                       `json:"manifest"`
	Bands     []mediatrimsheet.TrimTexBand `json:"bands"`
}

func defineTrimTex(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		themeRaw string
		size     int
		wear     float64
		directX  bool
		seed     int64
		outDir   string
		asJSON   bool
	)

	fs.StringVar(&themeRaw, "theme", string(mediatrimsheet.DefaultTrimTexTheme),
		fmt.Sprintf("trim-sheet `theme`: %s", strings.Join(mediatrimsheet.TrimTexThemes(), ", ")))
	fs.IntVar(&size, "size", mediatrimsheet.DefaultTrimTexSize,
		fmt.Sprintf("square texture resolution in `pixels` (%d..%d)", mediatrimsheet.MinTrimTexSize, mediatrimsheet.MaxTrimTexSize))
	fs.Float64Var(&wear, "wear", mediatrimsheet.DefaultTrimTexWear, "edge wear, grime, and roughness variation `amount` (0..1)")
	fs.BoolVar(&directX, "directx", false, "flip normal map green channel for DirectX/Unreal (-Y up) instead of OpenGL (+Y up)")
	fs.Int64Var(&seed, "seed", mediatrimsheet.DefaultTrimTexSeed, "deterministic integer `seed`")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for PBR maps and trimsheet.json (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("trimtex takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(outDir) == "" {
			return clikit.Usagef("trimtex needs -out-dir <dir>")
		}
		theme, err := mediatrimsheet.ParseTrimTexTheme(themeRaw)
		if err != nil {
			return clikit.Usagef("-theme: %v", err)
		}
		if size < mediatrimsheet.MinTrimTexSize || size > mediatrimsheet.MaxTrimTexSize {
			return clikit.Usagef("-size must be between %d and %d, got %d", mediatrimsheet.MinTrimTexSize, mediatrimsheet.MaxTrimTexSize, size)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		res, err := mediatrimsheet.GenerateTrimTex(mediatrimsheet.TrimTexOptions{
			Theme:   theme,
			Size:    size,
			Wear:    wear,
			WearSet: true,
			DirectX: directX,
			Seed:    seed,
		})
		if err != nil {
			return err
		}

		manifest, err := mediatrimsheet.WriteTrimTexDir(outDir, res)
		if err != nil {
			return err
		}

		doc := trimtexResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "trimtex",
				Diagnostics: []diag.Diagnostic{},
			},
			Theme:     res.Theme,
			Size:      res.Size,
			Wear:      res.Wear,
			DirectX:   res.DirectX,
			Seed:      res.Seed,
			OutDir:    outDir,
			Albedo:    filepath.Join(outDir, manifest.Albedo),
			Normal:    filepath.Join(outDir, manifest.Normal),
			Roughness: filepath.Join(outDir, manifest.Roughness),
			Metallic:  filepath.Join(outDir, manifest.Metallic),
			AO:        filepath.Join(outDir, manifest.AO),
			Height:    filepath.Join(outDir, manifest.Height),
			ORM:       filepath.Join(outDir, manifest.ORM),
			Manifest:  filepath.Join(outDir, "trimsheet.json"),
			Bands:     res.Bands,
		}
		if manifest.Emissive != "" {
			doc.Emissive = filepath.Join(outDir, manifest.Emissive)
		}

		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s, %dx%d, %d bands)\n", outDir, doc.Theme, doc.Size, doc.Size, len(doc.Bands))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

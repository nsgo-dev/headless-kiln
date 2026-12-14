package cli

import (
	"flag"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

var trimCommand = &command{
	name:    "trim",
	args:    "map <model.glb|scene.yaml> -sheet <file.trim.yaml> | guide <file.trim.yaml>",
	summary: "Map modular mesh faces onto named trim-sheet UV bands with world-scale U tiling, and render labeled trim-sheet layout guides",
	define:  defineTrim,
}

var trimFlags = map[string][]string{
	"map":   {"sheet", "o", "object"},
	"guide": {"o", "size"},
}

type trimMapResult struct {
	result
	Operation string `json:"operation"`
	Model     string `json:"model"`
	Sheet     string `json:"sheet"`
	Object    string `json:"object,omitempty"`
	File      string `json:"file,omitempty"`
	Bytes     int    `json:"bytes,omitempty"`
	scene.TrimMapReport
}

type trimGuideResult struct {
	result
	Operation   string                `json:"operation"`
	Sheet       string                `json:"sheet"`
	File        string                `json:"file,omitempty"`
	Size        int                   `json:"size,omitempty"`
	PixelSHA256 string                `json:"pixelSha256,omitempty"`
	Strips      []scene.TrimStripSpec `json:"strips,omitempty"`
}

func defineTrim(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		sheetPath string
		out       string
		objectID  string
		sz        int
		asJSON    bool
	)
	fs.StringVar(&sheetPath, "sheet", "", "map: declarative trim-sheet spec `file` (*.trim.yaml)")
	fs.StringVar(&out, "o", "", "output GLB `file` for map (default out/<name>-trim.glb) or PNG `file` for guide (default out/<name>-trim-guide.png)")
	fs.StringVar(&objectID, "object", "", "map: optional object `id` (and descendants) to map instead of the whole scene")
	fs.IntVar(&sz, "size", scene.DefaultTrimSheetSize, "guide: square output PNG image size in `pixels` (64-4096)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) < 1 {
			return usagef("trim requires a subcommand: map or guide")
		}
		op := strings.ToLower(strings.TrimSpace(args[0]))
		allowed, ok := trimFlags[op]
		if !ok {
			return usagef("unknown trim subcommand %q (want map or guide)", args[0])
		}
		var badFlags []string
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "json" {
				return
			}
			if !slices.Contains(allowed, f.Name) {
				badFlags = append(badFlags, "-"+f.Name)
			}
		})
		if len(badFlags) > 0 {
			return usagef("trim %s does not accept %s", op, strings.Join(badFlags, ", "))
		}

		rest := args[1:]
		switch op {
		case "map":
			if len(rest) != 1 {
				return usagef("trim map takes one model or scene file, got %d arguments", len(rest))
			}
			if strings.TrimSpace(sheetPath) == "" {
				return usagef("trim map requires -sheet <file.trim.yaml>")
			}
			inputPath := rest[0]
			if out == "" {
				out = filepath.Join("out", sceneBase(inputPath)+"-trim.glb")
			}
			if strings.ToLower(filepath.Ext(out)) != ".glb" {
				return usagef("trim map -o must end in .glb, got %q", out)
			}

			spec, err := scene.LoadTrimSheetSpec(sheetPath)
			if err != nil {
				return err
			}
			sc, ds, err := loadMeshInput(inputPath)
			if err != nil && sc == nil {
				return err
			}
			doc := trimMapResult{
				result:    result{Version: jsonVersion, Command: "trim", Diagnostics: ds},
				Operation: "map",
				Model:     inputPath,
				Sheet:     sheetPath,
				Object:    objectID,
			}
			if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
				return a.finish(asJSON, &doc, &doc.result)
			}

			rep, err := scene.MapBuiltTrimSheet(sc.Built, objectID, spec)
			if err != nil {
				return err
			}
			var modelAnims []scenemodel.GLBAnimation
			modelClips, _ := scene.ModelClips(sc.Built, 30)
			for _, mc := range modelClips {
				modelAnims = append(modelAnims, mc.Animation)
			}
			glbBytes, _, err := scene.ExportGLB(sc.Built, modelAnims)
			if err != nil {
				return fmt.Errorf("trim export: %w", err)
			}
			if err := writeBytesAtomic(out, glbBytes); err != nil {
				return err
			}
			doc.File = out
			doc.Bytes = len(glbBytes)
			doc.TrimMapReport = rep

			if !asJSON {
				fmt.Fprintln(a.stdout, out)
				tw := tabwriter.NewWriter(a.stdout, 0, 0, 2, ' ', 0)
				fmt.Fprintln(tw, "STRIP\tMATCH\tBAND\tTRIS\tAREA")
				for _, st := range rep.Strips {
					band := fmt.Sprintf("v=%.2f..%.2f", st.V0, st.V1)
					if st.U0 != 0 || st.U1 != 1 {
						band = fmt.Sprintf("u=%.2f..%.2f %s", st.U0, st.U1, band)
					}
					if st.TileU {
						band += " tileU"
					}
					fmt.Fprintf(tw, "%s\t%s\t%s\t%d\t%.4f\n", st.Name, st.Match, band, st.Triangles, st.Area)
				}
				_ = tw.Flush()
			}
			return a.finish(asJSON, &doc, &doc.result)

		case "guide":
			if len(rest) != 1 {
				return usagef("trim guide takes one *.trim.yaml file, got %d arguments", len(rest))
			}
			if sz < 64 || sz > 4096 {
				return usagef("-size must be between 64 and 4096, got %d", sz)
			}
			specPath := rest[0]
			if out == "" {
				out = filepath.Join("out", sceneBase(specPath)+"-trim-guide.png")
			}
			if strings.ToLower(filepath.Ext(out)) != ".png" {
				return usagef("trim guide -o must end in .png, got %q", out)
			}

			spec, err := scene.LoadTrimSheetSpec(specPath)
			if err != nil {
				return err
			}
			img, err := scene.RenderTrimGuide(spec, sz)
			if err != nil {
				return err
			}
			if err := writePNGFile(out, img); err != nil {
				return err
			}

			doc := trimGuideResult{
				result:      result{Version: jsonVersion, Command: "trim", Diagnostics: []diag.Diagnostic{}},
				Operation:   "guide",
				Sheet:       specPath,
				File:        out,
				Size:        sz,
				PixelSHA256: render.PixelHash(img),
				Strips:      spec.Strips,
			}
			if !asJSON {
				fmt.Fprintf(a.stdout, "%s (%dx%d, %d strips)\n", out, sz, sz, len(spec.Strips))
			}
			return a.finish(asJSON, &doc, &doc.result)
		}
		return nil
	}
}

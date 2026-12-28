package cliuv

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevetclinic"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var TrimCommand = &cliassemble2.Command{
	Name:    "trim",
	OutExts: []string{".glb", ".png"},
	Args:    "map|hotspot <model" + clicore.ModelArgExts + "|scene.yaml> -sheet <file.trim.yaml> | guide <file.trim.yaml>",
	Summary: "Map modular mesh faces onto named trim-sheet UV bands with world-scale U tiling, hotspot face islands onto the trim-sheet rects that best fit their aspect and texel density, and render labeled trim-sheet layout guides",
	Define:  defineTrim,
}

var trimFlags = map[string][]string{
	"map":     {"sheet", "o", "object"},
	"hotspot": {"sheet", "o", "object", "islands", "tags", "margin"},
	"guide":   {"o", "size"},
}

type TrimMapResult struct {
	clicore.JSONResult
	Operation string `json:"operation"`
	Model     string `json:"model"`
	Sheet     string `json:"sheet"`
	Object    string `json:"object,omitempty"`
	File      string `json:"file,omitempty"`
	Bytes     int    `json:"bytes,omitempty"`
	scenevetclinic.TrimMapReport
}

type TrimHotspotResult struct {
	clicore.JSONResult
	Operation string `json:"operation"`
	Model     string `json:"model"`
	Sheet     string `json:"sheet"`
	Object    string `json:"object,omitempty"`
	File      string `json:"file,omitempty"`
	Bytes     int    `json:"bytes,omitempty"`
	scenevetclinic.HotspotReport
}

type TrimGuideResult struct {
	clicore.JSONResult
	Operation   string                         `json:"operation"`
	Sheet       string                         `json:"sheet"`
	File        string                         `json:"file,omitempty"`
	Size        int                            `json:"size,omitempty"`
	PixelSHA256 string                         `json:"pixelSha256,omitempty"`
	Strips      []scenevetclinic.TrimStripSpec `json:"strips,omitempty"`
}

func defineTrim(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		sheetPath string
		out       string
		objectID  string
		sz        int
		islands   string
		tags      string
		margin    float64
		asJSON    bool
	)
	fs.StringVar(&sheetPath, "sheet", "", "map, hotspot: declarative trim-sheet spec `file` (*.trim.yaml)")
	fs.StringVar(&out, "o", "", "output GLB `file` for map (default out/<name>-trim.glb) and hotspot (default out/<name>-hotspot.glb) or PNG file for guide (default out/<name>-trim-guide.png)")
	fs.StringVar(&objectID, "object", "", "map, hotspot: optional object `id` (and descendants) to map instead of the whole scene")
	fs.StringVar(&islands, "islands", string(scenevetclinic.HotspotIslandsPlanar), "hotspot: island `source`: planar (faces grouped by normal and connectivity) or uv (the existing UV islands, moved whole)")
	fs.StringVar(&tags, "tags", "", "hotspot: comma-separated rect `tags`; only rects carrying one of them take islands")
	fs.Float64Var(&margin, "margin", -1, "hotspot: `texels` kept clear inside every rect edge; negative uses each strip's padding, else the sheet's")
	fs.IntVar(&sz, "size", scenevetclinic.DefaultTrimSheetSize, "guide: square output PNG image size in `pixels` (64-4096)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) < 1 {
			return clicore.Usagef("trim requires a subcommand: map, hotspot or guide")
		}
		op := strings.ToLower(strings.TrimSpace(args[0]))
		allowed, ok := trimFlags[op]
		if !ok {
			return clicore.Usagef("unknown trim subcommand %q (want map, hotspot or guide)", args[0])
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
			return clicore.Usagef("trim %s does not accept %s", op, strings.Join(badFlags, ", "))
		}

		rest := args[1:]
		switch op {
		case "map":
			if len(rest) != 1 {
				return clicore.Usagef("trim map takes one model or scene file, got %d arguments", len(rest))
			}
			if strings.TrimSpace(sheetPath) == "" {
				return clicore.Usagef("trim map requires -sheet <file.trim.yaml>")
			}
			inputPath := rest[0]
			if out == "" {
				out = filepath.Join("out", clicore.SceneBase(inputPath)+"-trim.glb")
			}
			if strings.ToLower(filepath.Ext(out)) != ".glb" {
				return clicore.Usagef("trim map -o must end in .glb, got %q", out)
			}

			spec, err := scenevetclinic.LoadTrimSheetSpec(sheetPath)
			if err != nil {
				return err
			}
			sc, ds, err := climesh.LoadMeshInput(inputPath)
			if err != nil && sc == nil {
				return err
			}
			doc := TrimMapResult{
				JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "trim", Diagnostics: ds},
				Operation:  "map",
				Model:      inputPath,
				Sheet:      sheetPath,
				Object:     objectID,
			}
			if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}

			rep, err := scenevetclinic.MapBuiltTrimSheet(sc.Built, objectID, spec)
			if err != nil {
				return err
			}
			var modelAnims []scenemodel.GLBAnimation
			modelClips, _ := scenefbx.ModelClips(sc.Built, 30)
			for _, mc := range modelClips {
				modelAnims = append(modelAnims, mc.Animation)
			}
			glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
			if err != nil {
				return fmt.Errorf("trim export: %w", err)
			}
			if err := WriteBytesAtomic(out, glbBytes); err != nil {
				return err
			}
			doc.File = out
			doc.Bytes = len(glbBytes)
			doc.TrimMapReport = rep

			if !asJSON {
				fmt.Fprintln(a.Stdout, out)
				tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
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
			return a.Finish(asJSON, &doc, &doc.JSONResult)

		case "hotspot":
			if len(rest) != 1 {
				return clicore.Usagef("trim hotspot takes one model or scene file, got %d arguments", len(rest))
			}
			if strings.TrimSpace(sheetPath) == "" {
				return clicore.Usagef("trim hotspot requires -sheet <file.trim.yaml>")
			}
			source := scenevetclinic.HotspotIslandSource(strings.ToLower(strings.TrimSpace(islands)))
			if source != scenevetclinic.HotspotIslandsPlanar && source != scenevetclinic.HotspotIslandsUV {
				return clicore.Usagef("-islands must be planar or uv, got %q", islands)
			}
			if math.IsNaN(margin) || math.IsInf(margin, 0) {
				return clicore.Usagef("-margin must be finite, got %v", margin)
			}
			inputPath := rest[0]
			if out == "" {
				out = filepath.Join("out", clicore.SceneBase(inputPath)+"-hotspot.glb")
			}
			if strings.ToLower(filepath.Ext(out)) != ".glb" {
				return clicore.Usagef("trim hotspot -o must end in .glb, got %q", out)
			}

			spec, err := scenevetclinic.LoadTrimSheetSpec(sheetPath)
			if err != nil {
				return err
			}
			sc, ds, err := climesh.LoadMeshInput(inputPath)
			if err != nil && sc == nil {
				return err
			}
			doc := TrimHotspotResult{
				JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "trim", Diagnostics: ds},
				Operation:  "hotspot",
				Model:      inputPath,
				Sheet:      sheetPath,
				Object:     objectID,
			}
			if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			var tagList []string
			for t := range strings.SplitSeq(tags, ",") {
				if t = strings.TrimSpace(t); t != "" {
					tagList = append(tagList, t)
				}
			}
			rep, err := scenevetclinic.MapBuiltHotspots(sc.Built, objectID, spec, scenevetclinic.HotspotOptions{Islands: source, Tags: tagList, Margin: margin})
			if err != nil {
				return err
			}
			var modelAnims []scenemodel.GLBAnimation
			modelClips, _ := scenefbx.ModelClips(sc.Built, 30)
			for _, mc := range modelClips {
				modelAnims = append(modelAnims, mc.Animation)
			}
			glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
			if err != nil {
				return fmt.Errorf("trim export: %w", err)
			}
			if err := WriteBytesAtomic(out, glbBytes); err != nil {
				return err
			}
			doc.File = out
			doc.Bytes = len(glbBytes)
			doc.HotspotReport = rep

			if !asJSON {
				fmt.Fprintln(a.Stdout, out)
				tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
				fmt.Fprintln(tw, "PART\tISLAND\tRECT\tSIZE\tROT\tSCALE\tTEXELS/M")
				for _, isl := range rep.Islands {
					rect := isl.Rect
					if rect == "" {
						rect = "-"
					} else if isl.Tiled != "" {
						rect += " tile" + isl.Tiled
					}
					fmt.Fprintf(tw, "%s\t%d\t%s\t%gx%g\t%g\t%.3f\t%.1f\n", isl.Part, isl.Island, rect, isl.Length, isl.Breadth, isl.Rotation, isl.Scale, isl.Density)
				}
				_ = tw.Flush()
				fmt.Fprintf(a.Stdout, "%d/%d triangles mapped, target %.1f texels/m, scale error mean %.3f max %.3f\n", rep.MappedTriangles, rep.TotalTriangles, rep.TargetDensity, rep.MeanScaleError, rep.MaxScaleError)
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)

		case "guide":
			if len(rest) != 1 {
				return clicore.Usagef("trim guide takes one *.trim.yaml file, got %d arguments", len(rest))
			}
			if sz < 64 || sz > 4096 {
				return clicore.Usagef("-size must be between 64 and 4096, got %d", sz)
			}
			specPath := rest[0]
			if out == "" {
				out = filepath.Join("out", clicore.SceneBase(specPath)+"-trim-guide.png")
			}
			if strings.ToLower(filepath.Ext(out)) != ".png" {
				return clicore.Usagef("trim guide -o must end in .png, got %q", out)
			}

			spec, err := scenevetclinic.LoadTrimSheetSpec(specPath)
			if err != nil {
				return err
			}
			img, err := scenevetclinic.RenderTrimGuide(spec, sz)
			if err != nil {
				return err
			}
			if err := climesh.WritePNGFile(out, img); err != nil {
				return err
			}

			doc := TrimGuideResult{
				JSONResult:  clicore.JSONResult{Version: clicore.JsonVersion, Command: "trim", Diagnostics: []diag.Diagnostic{}},
				Operation:   "guide",
				Sheet:       specPath,
				File:        out,
				Size:        sz,
				PixelSHA256: renderanime.PixelHash(img),
				Strips:      spec.Strips,
			}
			if !asJSON {
				fmt.Fprintf(a.Stdout, "%s (%dx%d, %d strips)\n", out, sz, sz, len(spec.Strips))
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		return nil
	}
}

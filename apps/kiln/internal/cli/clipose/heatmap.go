package clipose

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	_ "image/jpeg" // decode a JPEG minimap
	_ "image/png"  // decode a PNG minimap
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/heatmap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
)

var HeatmapCommand = &cliassemble2.Command{
	Name:    "heatmap",
	Args:    "<level" + clicore.ModelArgExts + "|scene.yaml|minimap.png>",
	Summary: "Draw playtest heatmaps of death, idle or pickup events from a CSV or JSON Lines log over a level's minimap, with per-type layers, session paths and a JSON list of the hotspots",
	Define:  defineHeatmap,
}

// maxHeatmapRowDiagnostics bounds how many malformed rows are listed one by one.
const maxHeatmapRowDiagnostics = 50

// Heatmap layer modes.
const (
	heatmapLayersCombined = "combined"
	heatmapLayersPerType  = "per-type"
)

// HeatmapLayer is one event type's density in the summary.
type HeatmapLayer struct {
	Type string `json:"type"`
	// Events is how many events of the type were read, OffMap of them outside the minimap.
	Events int    `json:"events"`
	OffMap int    `json:"offMap"`
	Ramp   string `json:"ramp"`
	// Image is the type's own PNG with -layers per-type.
	Image string `json:"image,omitempty"`
	// Peak is the highest density in events per square metre.
	Peak     float64           `json:"peak"`
	Hotspots []heatmap.Hotspot `json:"hotspots"`
}

// HeatmapSummary is what kiln heatmap found, written to -summary and inside the -json document.
type HeatmapSummary struct {
	Version   int     `json:"version"`
	Events    string  `json:"events"`
	Format    string  `json:"format"`
	Axes      string  `json:"axes"`
	Scale     float64 `json:"scale"`
	Mode      string  `json:"mode"`
	Radius    float64 `json:"radius,omitempty"`
	Cell      float64 `json:"cell,omitempty"`
	Normalize string  `json:"normalize"`
	// Rows is how many events were read, of every type.
	Rows int `json:"rows"`
	// Sessions is how many session paths -paths drew.
	Sessions int                         `json:"sessions,omitempty"`
	Meta     mediatexdelight.MinimapMeta `json:"meta"`
	Layers   []HeatmapLayer              `json:"layers"`
}

type HeatmapResult struct {
	clicore.JSONResult
	Input   string   `json:"input"`
	Outputs []string `json:"outputs"`
	// SummaryOutput is the -summary file.
	SummaryOutput string         `json:"summaryOutput,omitempty"`
	PixelHash     string         `json:"pixelHash,omitempty"`
	Summary       HeatmapSummary `json:"summary"`
}

func defineHeatmap(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath, eventsPath, typesArg, normalize, layersMode, rampArg string
		axesArg, metaPath, summaryPath, styleStr, assetRoot           string
		cell, radius, padding, scale                                  float64
		mapSize, top                                                  int
		paths, legend, jsonOut                                        bool
	)
	fs.StringVar(&outPath, "o", "", "output PNG `file` (default out/<name>-heatmap.png); with -layers per-type each type writes <file stem>-<type>.png")
	fs.StringVar(&eventsPath, "events", "", "playtest event log `file`, CSV with a header or JSON Lines, with x, y, z and optional type, session and t per row (required)")
	fs.StringVar(&typesArg, "type", "", "comma-separated event `types` to draw, in legend order (default every type, sorted)")
	fs.Float64Var(&cell, "cell", 0, "bin events into square cells of this size in `metres`, aligned to the minimap's origin, instead of the Gaussian kernel")
	fs.Float64Var(&radius, "radius", 0, "Gaussian kernel standard deviation in `metres` (0 picks 1/64 of the map's width)")
	fs.StringVar(&normalize, "normalize", heatmap.NormalizePerType, "colour scale: per-type scales each type by its own peak, global by the peak of all types")
	fs.StringVar(&layersMode, "layers", heatmapLayersCombined, "combined draws every type on one image with a hue each, per-type writes one image per type")
	fs.StringVar(&rampArg, "ramp", "", fmt.Sprintf("comma-separated texgradientmap `ramps` given to the types in turn: %s (default thermal for one type, else fire,ice,toxic,gold,sunset,thermal)", strings.Join(heatmap.Ramps, ", ")))
	fs.BoolVar(&paths, "paths", false, "draw each session's trajectory through its events in t order, from every row with a session and a t")
	fs.StringVar(&axesArg, "axes", "x,y,z", "source `axes` giving Kiln's X, Y and Z, each x, y or z with an optional sign; x,z,-y reads a right-handed Z-up export such as Blender's")
	fs.Float64Var(&scale, "scale", 1, "multiply event positions by this `factor` after -axes, such as 0.01 for centimetres")
	fs.IntVar(&top, "top", 10, "hotspots listed per type")
	fs.BoolVar(&legend, "legend", true, "add a legend strip below the map; the map's pixels keep the minimap's coordinates either way")
	fs.StringVar(&metaPath, "meta", "", "the minimap's world-to-pixel metadata JSON `file` from kiln minimap -meta, required when the input is a minimap image")
	fs.StringVar(&summaryPath, "summary", "", "write the hotspot summary JSON to `file`")
	fs.IntVar(&mapSize, "size", mediatexdelight.DefaultMinimapSize, "minimap width and height in `pixels` when the input is a level, as kiln minimap -size")
	fs.Float64Var(&padding, "padding", mediatexdelight.DefaultMinimapPadding, "minimap margin when the input is a level, as kiln minimap -padding")
	fs.StringVar(&styleStr, "style", mediatexdelight.MinimapStyleTactical, "minimap `style` when the input is a level, as kiln minimap -style")
	fs.StringVar(&assetRoot, "asset-root", "", clicore.AssetRootUsage)
	fs.BoolVar(&jsonOut, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if len(args) != 1 {
			return clicore.Usagef("expected one level, scene or minimap image, got %d", len(args))
		}
		inPath := args[0]
		if eventsPath == "" {
			return clicore.Usagef("-events is required")
		}
		if set["cell"] && set["radius"] {
			return clicore.Usagef("give -cell or -radius, not both")
		}
		if math.IsNaN(cell) || math.IsInf(cell, 0) || cell < 0 {
			return clicore.Usagef("-cell must be a size in metres above 0, got %v", cell)
		}
		if set["cell"] && cell == 0 {
			return clicore.Usagef("-cell must be above 0")
		}
		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < 0 {
			return clicore.Usagef("-radius must be a size in metres, 0 or above, got %v", radius)
		}
		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clicore.Usagef("-scale must be above 0, got %v", scale)
		}
		if normalize != heatmap.NormalizePerType && normalize != heatmap.NormalizeGlobal {
			return clicore.Usagef("-normalize must be per-type or global, got %q", normalize)
		}
		if layersMode != heatmapLayersCombined && layersMode != heatmapLayersPerType {
			return clicore.Usagef("-layers must be combined or per-type, got %q", layersMode)
		}
		if top < 0 {
			return clicore.Usagef("-top must not be negative, got %d", top)
		}
		axes, err := heatmap.ParseAxes(axesArg)
		if err != nil {
			return clicore.Usagef("-axes: %v", err)
		}
		axes.Scale = scale
		var ramps []string
		if rampArg != "" {
			if ramps, err = heatmap.ParseRamps(rampArg); err != nil {
				return clicore.Usagef("-ramp: %v", err)
			}
		}
		var wantTypes []string
		if typesArg != "" {
			for _, t := range strings.Split(typesArg, ",") {
				if t = strings.TrimSpace(t); t != "" && !slices.Contains(wantTypes, t) {
					wantTypes = append(wantTypes, t)
				}
			}
			if len(wantTypes) == 0 {
				return clicore.Usagef("-type names no type")
			}
		}
		fromImage := isHeatmapImage(inPath)
		if fromImage && metaPath == "" {
			return clicore.Usagef("a minimap image needs its metadata: pass -meta, written by kiln minimap -meta")
		}
		if !fromImage && metaPath != "" {
			return clicore.Usagef("-meta goes with a minimap image; a level's minimap is baked with its metadata")
		}
		if !fromImage {
			if mapSize < mediatexdelight.MinimapMinSize || mapSize > mediatexdelight.MinimapMaxSize {
				return clicore.Usagef("-size must be between %d and %d, got %d", mediatexdelight.MinimapMinSize, mediatexdelight.MinimapMaxSize, mapSize)
			}
			if math.IsNaN(padding) || math.IsInf(padding, 0) || padding < 0 || padding > 0.45 {
				return clicore.Usagef("-padding must be in [0, 0.45], got %v", padding)
			}
			if styleStr, err = mediatexdelight.ParseMinimapStyle(styleStr); err != nil {
				return clicore.Usagef("-style: %v", err)
			}
		}
		if outPath == "" {
			outPath = filepath.Join("out", clicore.SceneBase(inPath)+"-heatmap.png")
			if fromImage {
				outPath = filepath.Join("out", strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))+"-heatmap.png")
			}
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".png") {
			return clicore.Usagef("-o must end in .png, got %q", outPath)
		}

		rep := HeatmapResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "heatmap", Diagnostics: []diag.Diagnostic{}},
			Input:      inPath,
			Outputs:    []string{},
		}
		finish := func() error { return a.FinishReport(jsonOut, &rep, &rep.JSONResult, nil) }

		raw, err := os.ReadFile(eventsPath)
		if err != nil {
			return err
		}
		format := heatmap.FormatOf(eventsPath, raw[:min(len(raw), 512)])
		events, bad, err := heatmap.ReadEvents(bytes.NewReader(raw), format, axes)
		if err != nil {
			rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{Severity: diag.Error, Code: diag.CodeParse, Stage: diag.StageParse, File: eventsPath, Line: heatmapErrLine(err), Message: err.Error()})
			return finish()
		}
		for i, b := range bad {
			if i == maxHeatmapRowDiagnostics {
				rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{Severity: diag.Error, Code: diag.CodeParse, Stage: diag.StageParse, File: eventsPath, Line: b.Line, Message: fmt.Sprintf("%d more malformed rows from here on", len(bad)-i)})
				break
			}
			rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{Severity: diag.Error, Code: diag.CodeParse, Stage: diag.StageParse, File: eventsPath, Line: b.Line, Message: "malformed event row: " + b.Msg, Fix: "give x, y and z as finite numbers in metres and t, when present, as a number"})
		}
		if len(bad) > 0 {
			return finish()
		}

		present := map[string]bool{}
		for _, e := range events {
			present[e.Type] = true
		}
		types := wantTypes
		if types == nil {
			for t := range present {
				types = append(types, t)
			}
			slices.Sort(types)
		}
		if len(types) == 0 {
			rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{Severity: diag.Error, Code: diag.CodeParse, Stage: diag.StageParse, File: eventsPath, Message: "the event log holds no events"})
			return finish()
		}
		for _, t := range types {
			if !present[t] {
				rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeParse, Stage: diag.StageParse, File: eventsPath, Message: fmt.Sprintf("no events of type %q", t)})
			}
		}
		if layersMode == heatmapLayersPerType {
			seen := map[string]string{}
			for _, t := range types {
				part := clicore.SanitizeFilePart(t)
				if other, dup := seen[part]; dup {
					return clicore.Usagef("types %q and %q would both write %s; rename one or use -layers combined", other, t, heatmapTypePath(outPath, t))
				}
				seen[part] = t
			}
		}

		var (
			base image.Image
			meta mediatexdelight.MinimapMeta
		)
		if fromImage {
			if base, meta, err = readMinimapImage(inPath, metaPath); err != nil {
				return err
			}
		} else {
			sc, ds, err := LoadMinimapLevel(inPath, assetRoot)
			if err != nil {
				return err
			}
			rep.Diagnostics = append(rep.Diagnostics, ds...)
			if diag.HasErrors(ds) {
				return finish()
			}
			tris, _, err := MinimapTriangles(sc, nil)
			if err != nil {
				return err
			}
			res, err := mediatexdelight.BakeMinimap(tris, mediatexdelight.MinimapOptions{
				Size: mapSize, Padding: padding, Style: styleStr,
				MaxSlopeDeg: mediatexdelight.DefaultMinimapMaxSlopeDeg, MaxStep: mediatexdelight.DefaultMinimapMaxStep, ContourInterval: mediatexdelight.DefaultMinimapContourInterval,
			})
			if err != nil {
				return err
			}
			base, meta = res.Image, res.Meta
		}

		m, err := heatmap.Build(events, types, heatmap.Options{Meta: meta, Radius: radius, Cell: cell, Top: top})
		if err != nil {
			return clicore.Usagef("%v", err)
		}
		var trajectories []heatmap.Path
		if paths {
			trajectories = heatmap.Paths(events)
			if len(trajectories) == 0 {
				rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeParse, Stage: diag.StageParse, File: eventsPath, Message: "-paths found no rows with both a session and a t"})
			}
		}
		if ramps == nil {
			ramps = heatmap.SingleRamp
			if len(types) > 1 && layersMode == heatmapLayersCombined {
				ramps = heatmap.LayerRamps
			}
		}
		scales := m.Scales(normalize)

		sum := HeatmapSummary{
			Version: 1, Events: eventsPath, Format: format, Axes: axes.String(), Scale: scale,
			Mode: m.Mode, Radius: m.Radius, Cell: m.Cell, Normalize: normalize,
			Rows: len(events), Sessions: len(trajectories), Meta: meta, Layers: []HeatmapLayer{},
		}
		for i, l := range m.Layers {
			hl := HeatmapLayer{Type: l.Type, Events: len(l.Events), OffMap: l.OffMap, Ramp: ramps[i%len(ramps)], Peak: l.Peak, Hotspots: l.Hotspots}
			if hl.Hotspots == nil {
				hl.Hotspots = []heatmap.Hotspot{}
			}
			if l.OffMap > 0 {
				rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeParse, Stage: diag.StageParse, File: eventsPath, Message: fmt.Sprintf("%d %q event(s) fall outside the minimap", l.OffMap, l.Type), Fix: "check -axes and -scale against the engine's export"})
			}
			sum.Layers = append(sum.Layers, hl)
		}

		var hashes []string
		writeImage := func(path string, layers []int, r []string) error {
			img, err := heatmap.Render(base, m, layers, heatmap.RenderOptions{Ramps: r, Scales: scales, Paths: trajectories, Legend: legend})
			if err != nil {
				return err
			}
			if err := climesh.WritePNGFile(path, img); err != nil {
				return err
			}
			rep.Outputs = append(rep.Outputs, path)
			// PixelHash reads the bytes row by row, so the NRGBA samples hash as they are written
			hashes = append(hashes, renderanime.PixelHash(&image.RGBA{Pix: img.Pix, Stride: img.Stride, Rect: img.Rect}))
			return nil
		}
		if layersMode == heatmapLayersCombined {
			all := make([]int, len(m.Layers))
			for i := range all {
				all[i] = i
			}
			if err := writeImage(outPath, all, ramps); err != nil {
				return err
			}
		} else {
			for i, l := range m.Layers {
				p := heatmapTypePath(outPath, l.Type)
				if err := writeImage(p, []int{i}, []string{ramps[i%len(ramps)]}); err != nil {
					return err
				}
				sum.Layers[i].Image = p
			}
		}
		rep.PixelHash = strings.Join(hashes, ",")
		rep.Summary = sum
		if summaryPath != "" {
			if err := os.MkdirAll(filepath.Dir(summaryPath), 0o755); err != nil {
				return err
			}
			var buf bytes.Buffer
			enc := json.NewEncoder(&buf)
			enc.SetIndent("", "  ")
			enc.SetEscapeHTML(false)
			if err := enc.Encode(sum); err != nil {
				return fmt.Errorf("encode heatmap summary: %w", err)
			}
			if err := mediaexr.WriteFile(summaryPath, buf.Bytes()); err != nil {
				return err
			}
			rep.SummaryOutput = summaryPath
		}

		return a.FinishReport(jsonOut, &rep, &rep.JSONResult, func(w io.Writer) {
			fmt.Fprintf(w, "heatmap: %d events, %s", len(events), m.Mode)
			if m.Mode == heatmap.ModeCell {
				fmt.Fprintf(w, " %g m", m.Cell)
			} else {
				fmt.Fprintf(w, " radius %g m", m.Radius)
			}
			fmt.Fprintf(w, ", %s normalization\n", normalize)
			for _, l := range sum.Layers {
				fmt.Fprintf(w, "  %s: %d events, peak %.3g/m2", l.Type, l.Events, l.Peak)
				if len(l.Hotspots) > 0 {
					h := l.Hotspots[0]
					fmt.Fprintf(w, ", top hotspot %d at (%.2f, %.2f, %.2f)", h.Count, h.X, h.Y, h.Z)
				}
				fmt.Fprintln(w)
			}
			for _, p := range rep.Outputs {
				fmt.Fprintf(w, "wrote %s\n", p)
			}
			if summaryPath != "" {
				fmt.Fprintf(w, "wrote %s\n", summaryPath)
			}
		})
	}
}

// isHeatmapImage reports whether path names a minimap image rather than a level.
func isHeatmapImage(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg":
		return true
	}
	return false
}

// heatmapTypePath is the -layers per-type image of event type t.
func heatmapTypePath(out, t string) string {
	return strings.TrimSuffix(out, filepath.Ext(out)) + "-" + clicore.SanitizeFilePart(t) + filepath.Ext(out)
}

// heatmapErrLine pulls the line number out of a fatal event-log error, which ReadEvents writes as "line N: ...".
func heatmapErrLine(err error) int {
	var line int
	if _, scanErr := fmt.Sscanf(err.Error(), "line %d:", &line); scanErr != nil {
		return 0
	}
	return line
}

// readMinimapImage reads a minimap image and its kiln minimap -meta file, checking that they belong together.
func readMinimapImage(imgPath, metaPath string) (image.Image, mediatexdelight.MinimapMeta, error) {
	var meta mediatexdelight.MinimapMeta
	raw, err := os.ReadFile(metaPath)
	if err != nil {
		return nil, meta, err
	}
	if err := json.Unmarshal(raw, &meta); err != nil {
		return nil, meta, clicore.Usagef("-meta %s: %v", metaPath, err)
	}
	if err := heatmap.ValidateMeta(meta); err != nil {
		return nil, meta, clicore.Usagef("-meta %s: %v", metaPath, err)
	}
	f, err := os.Open(imgPath)
	if err != nil {
		return nil, meta, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, meta, clicore.Usagef("%s: %v", imgPath, err)
	}
	if b := img.Bounds(); b.Dx() != meta.ImageSize || b.Dy() != meta.ImageSize {
		return nil, meta, clicore.Usagef("%s is %dx%d but -meta %s describes a %dx%d minimap", imgPath, b.Dx(), b.Dy(), metaPath, meta.ImageSize, meta.ImageSize)
	}
	return img, meta, nil
}

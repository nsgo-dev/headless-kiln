package climatops

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/interiormap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
)

// interiormapCommand bakes fake-interior room atlases and tags facade windows for them.
var InteriormapCommand = &cliassemble2.Command{
	Name:    "interiormap",
	Summary: "Bake fake-interior room atlases and tag building windows with a room per window for an interior-mapping shader",
	Define:  defineInteriormap,
}

type interiormapAtlasDoc struct {
	File    string `json:"file"`
	Sidecar string `json:"sidecar"`
	interiormap.AtlasReport
}

type interiormapFacadeDoc struct {
	Input    string  `json:"input"`
	File     string  `json:"file"`
	Bytes    int     `json:"bytes"`
	Seed     int64   `json:"seed"`
	LitRatio float64 `json:"litRatio"`
	interiormap.FacadeReport
}

type InteriormapResult struct {
	clicore.JSONResult
	Atlas   *interiormapAtlasDoc  `json:"atlas,omitempty"`
	Facade  *interiormapFacadeDoc `json:"facade,omitempty"`
	NSGo    *InteriormapNSGoDoc   `json:"nsgo,omitempty"`
	Preview string                `json:"preview,omitempty"`
}

func defineInteriormap(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	var (
		atlasOut, variantsRaw, style, device       string
		facadeIn, out, glassRaw, preview, prevSize string
		engine                                     string
		rooms, cell                                int
		depth, minWindow, litRatio                 float64
		seed                                       int64
		asJSON                                     bool
	)
	fs.StringVar(&atlasOut, "atlas", "", "bake the room atlas to this `.png`, rooms across and variants down, with its grid in a .json beside it")
	fs.IntVar(&rooms, "rooms", interiormap.DefaultRooms, fmt.Sprintf("number of furnished `rooms`, the atlas columns (1-%d)", interiormap.MaxRooms))
	fs.StringVar(&variantsRaw, "variants", interiormap.DefaultVariants, "comma-separated atlas rows, each '+'-joined `modifiers`: lit or unlit, curtains or blinds, occupied or empty, warm or cool (with lit)")
	fs.IntVar(&cell, "cell", interiormap.DefaultCell, fmt.Sprintf("room image width and height in `pixels` (%d-%d)", interiormap.MinCell, interiormap.MaxCell))
	fs.Float64Var(&depth, "depth", interiormap.DefaultDepth, fmt.Sprintf("room depth over its width (%g-%g), which the shader's room depth must match; the back wall fills 1/(1+2*depth) of a cell", interiormap.MinDepth, interiormap.MaxDepth))
	fs.StringVar(&style, "style", interiormap.DefaultStyle, "furniture `style`: "+strings.Join(sceneobject.FurnitureStyles(), ", "))
	fs.Int64Var(&seed, "seed", 1, "`seed` for the rooms and for which window shows which room")
	clicore.AddAssetDeviceFlag(fs, &device)
	fs.StringVar(&facadeIn, "facade", "", "building `model` or scene (such as kiln gen mesh building output) whose glass faces become interior windows")
	fs.StringVar(&out, "o", "", "tagged facade output `.glb`, with the windows in an \"interior\" material")
	fs.StringVar(&glassRaw, "glass", interiormap.DefaultGlass, "comma-separated glass material `names` whose outward vertical faces are windows")
	fs.Float64Var(&minWindow, "min-window", interiormap.DefaultMinWindow, "smallest window width and height in `metres`; smaller glass stays glass")
	fs.Float64Var(&litRatio, "lit-ratio", interiormap.DefaultLitRatio, "share of windows given a lit variant, `0-1`, for night")
	fs.StringVar(&engine, "engine", "", "engine `files` to write beside -o, needing -atlas: nsgo (<name>.scene.yaml, an NSGo Game scene of <name>.shell.glb and of <name>.windows.glb drawn through <name>.interior.material.yaml and kiln_interior.wgsl)")
	fs.StringVar(&preview, "preview", "", "render the tagged facade with its rooms to this `.png` (needs -atlas and -facade)")
	fs.StringVar(&prevSize, "preview-size", "640x480", "preview `WxH` in pixels")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clicore.Usagef("interiormap takes no positional arguments, got %d", len(args))
		}
		if atlasOut == "" && facadeIn == "" {
			return clicore.Usagef("interiormap needs -atlas <rooms.png>, -facade <building.glb> -o <out.glb>, or both")
		}
		if atlasOut != "" && !strings.EqualFold(filepath.Ext(atlasOut), ".png") {
			return clicore.Usagef("-atlas must end in .png, got %q", atlasOut)
		}
		if facadeIn != "" && (out == "" || !strings.EqualFold(filepath.Ext(out), ".glb")) {
			return clicore.Usagef("-facade needs -o <out.glb>")
		}
		if facadeIn == "" && out != "" {
			return clicore.Usagef("-o names the tagged facade, so it needs -facade")
		}
		if err := clikit.OnlyWith(fs, preview != "", "-preview", "preview-size"); err != nil {
			return err
		}
		if preview != "" && (atlasOut == "" || facadeIn == "") {
			return clicore.Usagef("-preview needs both -atlas and -facade")
		}
		engine = strings.ToLower(strings.TrimSpace(engine))
		if engine != "" && engine != "nsgo" {
			return clicore.Usagef("-engine must be nsgo, got %q", engine)
		}
		if engine != "" && (atlasOut == "" || facadeIn == "") {
			return clicore.Usagef("-engine nsgo needs both -atlas and -facade")
		}
		if err := clikit.CheckValue("style", cmp.Or(style, interiormap.DefaultStyle), sceneobject.FurnitureStyles()...); err != nil {
			return err
		}
		pw, ph, err := parsePreviewSize(prevSize)
		if err != nil {
			return err
		}
		variants, err := interiormap.ParseVariants(variantsRaw)
		if err != nil {
			return clicore.Usagef("-variants: %v", err)
		}
		if rooms < 1 || rooms > interiormap.MaxRooms {
			return clicore.Usagef("-rooms must be in 1..%d, got %d", interiormap.MaxRooms, rooms)
		}
		if len(variants) > interiormap.MaxVariants {
			return clicore.Usagef("-variants lists %d variants, more than %d", len(variants), interiormap.MaxVariants)
		}
		if math.IsNaN(litRatio) || litRatio < 0 || litRatio > 1 {
			return clicore.Usagef("-lit-ratio must be in 0..1, got %v", litRatio)
		}
		if math.IsNaN(minWindow) || minWindow <= 0 {
			return clicore.Usagef("-min-window must be positive, got %v", minWindow)
		}
		dev, err := clicore.ParseDeviceFlag(device)
		if err != nil {
			return err
		}
		doc := InteriormapResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "interiormap", Diagnostics: []diag.Diagnostic{}}}

		var atlasImg *image.RGBA
		var atlasRep interiormap.AtlasReport
		if atlasOut != "" {
			if cell < interiormap.MinCell || cell > interiormap.MaxCell {
				return clicore.Usagef("-cell must be in %d..%d, got %d", interiormap.MinCell, interiormap.MaxCell, cell)
			}
			if math.IsNaN(depth) || depth < interiormap.MinDepth || depth > interiormap.MaxDepth {
				return clicore.Usagef("-depth must be in %g..%g, got %v", interiormap.MinDepth, interiormap.MaxDepth, depth)
			}
			atlasImg, atlasRep, err = interiormap.BakeAtlas(context.Background(), interiormap.AtlasOptions{
				Rooms: rooms, Variants: variants, Cell: cell, Depth: depth, Style: strings.ToLower(strings.TrimSpace(style)), Seed: seed, Device: dev,
			})
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(atlasOut), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WritePNG(atlasOut, atlasImg); err != nil {
				return err
			}
			sidecar := strings.TrimSuffix(atlasOut, filepath.Ext(atlasOut)) + ".json"
			var buf bytes.Buffer
			enc := json.NewEncoder(&buf)
			enc.SetIndent("", "  ")
			if err := enc.Encode(atlasRep); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(sidecar, buf.Bytes()); err != nil {
				return err
			}
			doc.Atlas = &interiormapAtlasDoc{File: atlasOut, Sidecar: sidecar, AtlasReport: atlasRep}
		}

		if facadeIn != "" {
			sc, ds, err := climesh.LoadMeshInput(facadeIn)
			if err != nil && sc == nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			var glass []string
			for g := range strings.SplitSeq(glassRaw, ",") {
				if g = strings.TrimSpace(g); g != "" {
					glass = append(glass, g)
				}
			}
			if len(glass) == 0 {
				return clicore.Usagef("-glass names no material")
			}
			fr, err := interiormap.TagFacade(sc.Built, interiormap.FacadeOptions{
				Glass: glass, MinSize: minWindow, Rooms: rooms, Variants: variants, LitRatio: litRatio, Seed: seed,
			})
			if err != nil {
				return clicore.Usagef("%v", err)
			}
			if len(fr.Windows) == 0 {
				return fmt.Errorf("%s: no window faces in materials %s at least %g m across", facadeIn, strings.Join(glass, ", "), minWindow)
			}
			glb, _, err := sceneexportglb.ExportGLB(sc.Built, scenefbx.ModelAnimations(sc.Built))
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(out, glb); err != nil {
				return err
			}
			doc.Facade = &interiormapFacadeDoc{Input: facadeIn, File: out, Bytes: len(glb), Seed: seed, LitRatio: litRatio, FacadeReport: fr}
			if engine == "nsgo" {
				if doc.NSGo, err = writeInteriormapNSGo(sc.Built, out, atlasOut, atlasRep); err != nil {
					return err
				}
			}
			if preview != "" {
				img, err := interiormap.RenderPreview(sc.Built, fr, atlasImg, atlasRep, interiormap.PreviewOptions{W: pw, H: ph, Device: atlasRep.Device})
				if err != nil {
					return err
				}
				if err := os.MkdirAll(filepath.Dir(preview), 0o755); err != nil {
					return err
				}
				if err := mediaexr.WritePNG(preview, img); err != nil {
					return err
				}
				doc.Preview = preview
			}
		}
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			if at := doc.Atlas; at != nil {
				fmt.Fprintf(w, "baked %d rooms x %d variants (%dx%d, depth %g, back wall %.3f) -> %s, %s\n", at.Cols, at.Rows, at.Width, at.Height, at.Depth, at.BackWall, at.File, at.Sidecar)
			}
			if f := doc.Facade; f != nil {
				fmt.Fprintf(w, "tagged %d windows (%d lit, rooms %v) -> %s (%d bytes)\n", len(f.Windows), f.Lit, f.RoomUse, f.File, f.Bytes)
			}
			if n := doc.NSGo; n != nil {
				fmt.Fprintf(w, "nsgo -> %s (%s, %s through %s)\n", n.Scene, n.Shell, n.Windows, n.Material)
			}
			if doc.Preview != "" {
				fmt.Fprintf(w, "preview -> %s\n", doc.Preview)
			}
		})
	}
}

func parsePreviewSize(s string) (int, int, error) {
	ws, hs, ok := strings.Cut(strings.ToLower(strings.TrimSpace(s)), "x")
	w, errW := strconv.Atoi(ws)
	h, errH := strconv.Atoi(hs)
	if !ok || errW != nil || errH != nil || w < 16 || h < 16 || w > 4096 || h > 4096 {
		return 0, 0, clicore.Usagef("-preview-size must be WxH between 16 and 4096, got %q", s)
	}
	return w, h, nil
}

package clidraw

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritesheet"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
)

var SpritesliceCommand = &cliassemble2.Command{
	Name:    "spriteslice",
	Summary: "Slice an irregular sprite sheet into frames by its opaque regions, keying out a solid background, and write its atlas",
	Define:  defineSpriteslice,
}

type SpritesliceResult struct {
	clicore.JSONResult
	Input       string `json:"input"`
	Atlas       string `json:"atlas"`
	AtlasFormat string `json:"atlasFormat"`
	// Image is the sheet the atlas names: the input, or the cleaned sheet written with -sheet.
	Image      string   `json:"image"`
	Sheet      string   `json:"sheet,omitempty"`
	Overlay    string   `json:"overlay,omitempty"`
	CellWidth  int      `json:"cellWidth"`
	CellHeight int      `json:"cellHeight"`
	Clips      []string `json:"clips,omitempty"`
	mediasprite.SpriteSliceReport
}

func defineSpriteslice(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	d := mediasprite.DefaultSpriteSliceOptions()
	opts := d
	var (
		in, out, sheet, overlay, atlasFormat, clipNames string
		rowsAsClips, asJSON                             bool
		fps                                             int
		loop                                            loopFlag
	)
	fs.StringVar(&in, "in", "", "sprite sheet image `file`, PNG or JPEG (required)")
	fs.StringVar(&out, "o", "", "output atlas JSON `file` (required)")
	fs.StringVar(&sheet, "sheet", "", "write the cleaned sheet, keyed and holding only the frames' pixels, to this PNG `file` and name it in the atlas (default <atlas>.png when the background is keyed by colour, else the atlas names -in)")
	fs.StringVar(&overlay, "overlay", "", "write a PNG `file` of the sheet with each frame outlined in its row's colour and its anchor marked, to check the slicing")
	fs.StringVar(&opts.Key, "key", d.Key, "background `key`: auto (the sheet's alpha when any pixel is not opaque, else the colour of its corners), alpha, green, blue, magenta, black, white or #rrggbb")
	fs.Float64Var(&opts.Tolerance, "tolerance", d.Tolerance, "colour key `distance` (0-1) within which a pixel is background, as kiln texchroma's")
	fs.Float64Var(&opts.Threshold, "threshold", d.Threshold, "alpha `fraction` (0-1) a pixel must exceed to belong to a frame")
	fs.IntVar(&opts.MinArea, "min-area", d.MinArea, "fewest opaque `pixels` a part needs to be a frame; smaller parts join a frame within -merge-gap or are dropped as specks")
	fs.IntVar(&opts.MergeGap, "merge-gap", d.MergeGap, "merge parts whose bounding boxes are fewer than this many empty `pixels` apart, such as a detached weapon tip or particle and its figure (0 merges only overlapping boxes)")
	fs.StringVar(&opts.Pivot, "pivot", d.Pivot, "frame `anchor`: bottom-center (under the middle of each frame's lowest pixels), centroid (alpha-weighted), or baseline (bottom-center's x on the lowest pixel row of the frame's row, so a jump keeps its height)")
	fs.BoolVar(&rowsAsClips, "rows-as-clips", false, "make each row of frames a clip, named row1, row2, ... unless -clips names them")
	fs.StringVar(&clipNames, "clips", "", "comma-separated clip `names` for the rows, top to bottom (implies -rows-as-clips)")
	fs.IntVar(&fps, "fps", 12, "frames per second `N` the clips play at (1-240)")
	fs.Var(&loop, "loop", "mark every clip as looping, or with -loop=name,... only those clips; the others play once")
	fs.StringVar(&atlasFormat, "atlas-format", spritesheet.FormatTexturePacker, "atlas JSON `format`: texturepacker (TexturePacker JSON Hash with an Aseprite meta.frameTags tag per clip), which NSGo Game's sprite.LoadAtlas and most engines read, or kiln")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clicore.Usagef("spriteslice takes its sheet as -in, got %d arguments", len(args))
		}
		in, out = strings.TrimSpace(in), strings.TrimSpace(out)
		if in == "" {
			return clicore.Usagef("spriteslice needs -in <sheet.png>")
		}
		if out == "" {
			return clicore.Usagef("spriteslice needs -o <atlas.json>")
		}
		if err := mediasprite.ValidateSpriteSliceOptions(opts); err != nil {
			return clicore.Usagef("-%s", err)
		}
		if atlasFormat != spritesheet.FormatTexturePacker && atlasFormat != spritesheet.FormatKiln {
			return clicore.Usagef("-atlas-format must be texturepacker or kiln, got %q", atlasFormat)
		}
		if fps < 1 || fps > 240 {
			return clicore.Usagef("-fps must be from 1 to 240, got %d", fps)
		}
		names, err := climesh.ParseListFlag("-clips", clipNames)
		if err != nil {
			return err
		}
		rowsAsClips = rowsAsClips || len(names) > 0
		if !rowsAsClips && (loop.all || len(loop.names) > 0) {
			return clicore.Usagef("-loop needs clips: add -rows-as-clips or -clips")
		}
		for _, n := range append(names, loop.names...) {
			if !spritesheet.ClipNameValid(n) {
				return clicore.Usagef("clip names take letters, digits and -, got %q", n)
			}
		}

		src, err := clibakemaps.ReadImage(in)
		if err != nil {
			return err
		}
		cleaned, rep, err := mediasprite.SliceSprites(src, opts)
		if err != nil {
			return err
		}
		doc := SpritesliceResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "spriteslice"}, Input: in, Atlas: out, AtlasFormat: atlasFormat, Overlay: overlay, SpriteSliceReport: rep}

		var clips []spritesheet.ClipInfo
		if rowsAsClips {
			if len(names) > 0 && len(names) != rep.Rows {
				return fmt.Errorf("-clips names %d clips, but the sheet has %d rows of frames", len(names), rep.Rows)
			}
			for r := range rep.Rows {
				name := fmt.Sprintf("row%d", r+1)
				if len(names) > 0 {
					name = names[r]
				}
				clips = append(clips, spritesheet.ClipInfo{Name: name, Loop: loop.all})
				doc.Clips = append(doc.Clips, name)
			}
			for _, n := range loop.names {
				i := -1
				for ci, c := range clips {
					if c.Name == n {
						i = ci
					}
				}
				if i < 0 {
					return clicore.Usagef("-loop=%s: no clip is named %q", strings.Join(loop.names, ","), n)
				}
				clips[i].Loop = true
			}
		}

		if sheet == "" && rep.ColorKeyed() {
			sheet = strings.TrimSuffix(out, filepath.Ext(out)) + ".png"
		}
		imgPath := in
		if sheet != "" {
			if filepath.Clean(sheet) == filepath.Clean(in) {
				return clicore.Usagef("-sheet %s would overwrite -in; name another file", sheet)
			}
			if err := climesh.WritePNGFile(sheet, cleaned); err != nil {
				return err
			}
			imgPath, doc.Sheet = sheet, sheet
		}
		doc.Image = imgPath
		if overlay != "" {
			if err := climesh.WritePNGFile(overlay, mediasprite.SpriteSliceOverlay(cleaned, rep)); err != nil {
				return err
			}
		}

		frames := make([]spritesheet.SlicedFrame, len(rep.Frames))
		for i, f := range rep.Frames {
			frames[i] = spritesheet.SlicedFrame{Rect: f.Rect(), AnchorX: f.AnchorX, AnchorY: f.AnchorY, Clip: -1}
			if rowsAsClips {
				frames[i].Clip = f.Row
			}
		}
		stem := strings.TrimSuffix(filepath.Base(in), filepath.Ext(in))
		at := spritesheet.Sliced(frames, spritesheet.SlicedOptions{Image: atlasRelPath(out, imgPath), Name: stem, Width: rep.Width, Height: rep.Height, FPS: fps, Clips: clips})
		doc.CellWidth, doc.CellHeight = at.CellWidth, at.CellHeight
		data, err := spritesheet.Encode(at, atlasFormat)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, append(data, '\n')); err != nil {
			return err
		}
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			fmt.Fprintf(w, "%d frames in %d rows (%d parts, %d merged, %d dropped), key %s, cell %dx%d\n", len(rep.Frames), rep.Rows, rep.Parts, rep.Merged, rep.Dropped, rep.Key, at.CellWidth, at.CellHeight)
			for _, p := range []string{doc.Atlas, doc.Sheet, doc.Overlay} {
				if p != "" {
					fmt.Fprintf(w, "  %s\n", p)
				}
			}
		})
	}
}

// atlasRelPath is img's path from the atlas file's directory, with forward slashes, as meta.image names the sheet; img's base name when no relative path exists.
func atlasRelPath(atlas, img string) string {
	da, errA := filepath.Abs(filepath.Dir(atlas))
	ai, errI := filepath.Abs(img)
	if errA == nil && errI == nil {
		if rel, err := filepath.Rel(da, ai); err == nil {
			return filepath.ToSlash(rel)
		}
	}
	return filepath.Base(img)
}

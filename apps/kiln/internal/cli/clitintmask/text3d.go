package clitintmask

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/draw/typeface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
)

var Text3dCommand = &cliassemble2.Command{
	Name:    "text3d",
	Summary: "Build extruded, bevelled 3D text from a font as a mesh (Blender Text object)",
	Define:  defineText3D,
	OutExts: []string{".glb", ".obj", ".stl", ".ply", ".3mf", ".step", ".stp", ".fbx", ".dae", ".usda", ".usdc", ".usdz"},
}

type Text3dResult struct {
	clicore.JSONResult
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authorglb.Text3DReport
}

func defineText3D(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	o := authorglb.DefaultText3DOptions()
	var (
		text, fontArg, out string
		asJSON             bool
	)
	fs.StringVar(&text, "text", "", "UTF-8 `text` to build, with \\n for a line break and \\\\ for a backslash (required)")
	fs.StringVar(&fontArg, "font", "regular", "TrueType or OpenType font `file`, fonts.ttc#2 for font 2 of a collection, or an embedded Go font: "+strings.Join(cadcore.TextFontNames(), ", "))
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/text3d.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.Float64Var(&o.Size, "size", o.Size, "em `size` in metres")
	fs.Float64Var(&o.Extrude, "extrude", o.Extrude, "`depth` in metres the text extends each way along Z, so it is twice this thick")
	fs.Float64Var(&o.BevelDepth, "bevel-depth", o.BevelDepth, "`metres` the bevel rounds the edges out and the caps forward")
	fs.IntVar(&o.BevelResolution, "bevel-resolution", o.BevelResolution, "extra bevel profile `segments`, 0-32; 0 is a straight chamfer")
	fs.Float64Var(&o.Offset, "offset", o.Offset, "`metres` every outline grows, or shrinks when negative")
	fs.StringVar(&o.Fill, "fill", o.Fill, "which caps to close: "+strings.Join(authorglb.Text3DFills, ", "))
	fs.StringVar(&o.Align, "align", o.Align, "horizontal alignment of each line on X = 0: "+strings.Join(authorglb.Text3DAligns, ", ")+"; justify stretches the word gaps of every line but the last to the widest")
	fs.StringVar(&o.VAlign, "valign", o.VAlign, "vertical alignment on Y = 0: baseline (of the first line), top, center or bottom")
	fs.Float64Var(&o.LineSpacing, "line-spacing", o.LineSpacing, "line height `factor`")
	fs.Float64Var(&o.CharSpacing, "char-spacing", o.CharSpacing, "advance `factor` of every character")
	fs.Float64Var(&o.WordSpacing, "word-spacing", o.WordSpacing, "advance `factor` of whitespace")
	fs.IntVar(&o.Resolution, "resolution", o.Resolution, "straight `segments` per curve of an outline, 1-64")
	fs.StringVar(&o.FaceColor, "color", o.FaceColor, "sRGB `#rrggbb` of the front and back faces")
	fs.StringVar(&o.SideColor, "side-color", o.SideColor, "sRGB `#rrggbb` of the extruded and bevelled sides")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clicore.Usagef("text3d takes no positional arguments, got %d", len(args))
		}
		if text == "" {
			return clicore.Usagef("text3d needs -text")
		}
		if out == "" {
			out = filepath.Join("out", "text3d.glb")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}
		o.Text = authorglb.UnescapeText3D(text)
		o.FontName = fontArg
		if slices.Contains(cadcore.TextFontNames(), fontArg) {
			o.Font, _ = cadcore.TextFont(fontArg)
		} else {
			face, err := typeface.Load(fontArg, "")
			if err != nil {
				return clicore.Usagef("-font: %v", err)
			}
			o.Face = face.Font()
		}

		built, rep, err := authorglb.BuildText3D(o)
		if err != nil {
			return clicore.Usagef("%v", err)
		}
		doc := Text3dResult{
			JSONResult:   clicore.JSONResult{Version: clicore.JsonVersion, Command: "text3d", Diagnostics: []diag.Diagnostic{}},
			Format:       format,
			Text3DReport: rep,
		}

		var outBytes []byte
		var sidecars []sceneexportmesh.MeshFile
		if format == "glb" {
			if outBytes, _, err = sceneexportglb.ExportGLB(built, nil); err != nil {
				return err
			}
		} else {
			var eds []diag.Diagnostic
			stem := strings.TrimSuffix(filepath.Base(out), filepath.Ext(out))
			outBytes, _, sidecars, eds, err = clibakemaps.EncodeMeshFile(built, format, out, out, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: stem})
			if err != nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, eds...)
			diag.Sort(doc.Diagnostics)
			if diag.HasErrors(eds) {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return err
		}
		if doc.Sidecars, err = clibakemaps.WriteMeshFiles(out, sidecars); err != nil {
			return err
		}
		doc.File = out
		doc.Bytes = len(outBytes)

		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d glyphs on %d lines, %d tris, %d bytes)\n", out, rep.Glyphs, rep.Lines, rep.Triangles, doc.Bytes)
			if len(rep.MissingGlyphs) > 0 {
				fmt.Fprintf(a.Stdout, "missing glyphs in %s: %s\n", rep.Font, strings.Join(rep.MissingGlyphs, " ")+typeface.Hint(o.Text, false))
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

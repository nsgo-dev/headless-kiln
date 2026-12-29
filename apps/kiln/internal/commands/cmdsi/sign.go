package cmdsi

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/s/meshsi"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
)

// SignCommand generates a sign with one of two builders: with a face that shows text and an icon, or with blank panels to texture.
var SignCommand = &clikit.Command{
	Name:    "sign",
	Summary: "Generate signs: road, tavern, neon, banner, notice-board, kiosk and milestone signs that show text and an icon, or a waypost, billboard and blank signs with panels to texture",
	Define:  defineSign,
}

// signFace builds signs whose display face shows text and an icon.
var signFace = &clikit.Command{Name: "sign", Define: defineSignFace}

func defineSign(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	face, blank := strings.Join(sceneprop.SignTypes(), ", "), strings.Join(meshsi.MeshsignTypes, ", ")
	typ := fs.String("type", sceneprop.SignTypeRoadSign, "sign `type`: showing -text and -icon "+face+"; with blank panels, their UVs [0, 1], "+blank+"; kiln gen mesh noticeboard is the full version of notice-board")
	builders := clikit.JoinBuilders(a, fs, clikit.Builder{Command: signFace, For: "the types that show text"}, clikit.Builder{Command: meshsi.MeshsignCommand, For: "the blank types"})
	fs.Lookup("height").Usage = "`height` in metres (0 uses the type's default): of the display face, or of the whole sign for the blank types"
	return func(args []string) error {
		t := strings.ToLower(strings.TrimSpace(*typ))
		i := 0
		if slices.Contains(meshsi.MeshsignTypes, t) {
			i = 1
		} else if !slices.Contains(sceneprop.SignTypes(), t) {
			return clikit.Usagef("-type must be one of %s, %s, got %q", face, blank, *typ)
		}
		return builders.Run(i, "-type "+t, map[string]string{"type": t}, args)
	}
}

type signResult struct {
	clikit.Result
	Type               string          `json:"type"`
	Text               string          `json:"text,omitempty"`
	Icon               string          `json:"icon"`
	Width              float64         `json:"width"`
	Height             float64         `json:"height"`
	Emissive           float64         `json:"emissive"`
	Seed               int64           `json:"seed"`
	File               string          `json:"file"`
	Bytes              int             `json:"bytes"`
	Meshes             int             `json:"meshes"`
	Materials          []string        `json:"materials"`
	Vertices           int             `json:"vertices"`
	Triangles          int             `json:"triangles"`
	Bounds             *scenecore4.Box `json:"bounds"`
	HasTangents        bool            `json:"hasTangents"`
	HasDisplayTexture  bool            `json:"hasDisplayTexture"`
	HasEmissiveTexture bool            `json:"hasEmissiveTexture"`
	HasWindColors      bool            `json:"hasWindColors"`
	TextureWidth       int             `json:"textureWidth"`
	TextureHeight      int             `json:"textureHeight"`
	Scene              string          `json:"scene,omitempty"`
	LabelSize          float64         `json:"labelSize,omitempty"`
}

func defineSignFace(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		signType   string
		text       string
		icon       string
		bgColor    string
		fgColor    string
		emissive   float64
		width      float64
		height     float64
		seed       int64
		windColors bool
		out        string
		layer      float64
		engine     string
		font       string
		asJSON     bool
	)
	fs.StringVar(&signType, "type", sceneprop.SignTypeRoadSign, "sign `type`: road-sign, tavern-sign, neon-sign, war-banner, notice-board, holo-kiosk, or milestone")
	fs.StringVar(&text, "text", "", "display `text` rendered onto the sign face (with -engine nsgo, drawn over it as a label3d)")
	fs.StringVar(&icon, "icon", mediatrimsheet.SignIconNone, "emblem `icon`: none, arrow-left, arrow-right, arrow-up, skull, sword, shield, potion, star, or hazard")
	fs.StringVar(&bgColor, "bg-color", "", "display background sRGB `#rrggbb` color (default per sign type)")
	fs.StringVar(&fgColor, "fg-color", "", "display foreground/text sRGB `#rrggbb` color (default per sign type)")
	fs.Float64Var(&emissive, "emissive", 0, "emissive `strength` for the sign display face (neon-sign and holo-kiosk default to 2.0 when unset)")
	fs.Float64Var(&width, "width", 0, "sign display `width` in meters (0 uses sign-type default)")
	fs.Float64Var(&height, "height", 0, "sign display `height` in meters (0 uses sign-type default)")
	fs.Int64Var(&seed, "seed", sceneprop.DefaultSignSeed, "deterministic RNG `seed` for procedural variations")
	fs.Float64Var(&layer, "depth-layer", 0, "write the sign_display material's glTF extras.depthLayer, the coplanar draw `layer` (-16 to 16) NSGo Game draws the display face on over the board's 0, beside its few-millimetre lift (0 writes none)")
	fs.StringVar(&engine, "engine", "", "also write the sign for an `engine`: nsgo writes <stem>.scene.yaml beside -o, an NSGo Game prefab drawing the .glb with a blank display face and the -text as a label3d child on each face, centred on the box the text would be baked in, its size fitted to that box, and in -fg-color through the object's selfModulate, so a game can change or translate it")
	fs.StringVar(&font, "font", "", "with -engine nsgo, the .ttf, .otf, or SDF .json or .fnt font `file` inside the NSGo Game project that the label3d draws in (default Go Regular)")
	fs.BoolVar(&windColors, "wind-colors", false, "with -type war-banner, write its cloth's wind weights into COLOR_0 (R=sway, 0 at the rod to 1 at the hem, G=edge flutter, B=phase, A=1), which viewers multiply into the base color")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("gen mesh sign takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("gen mesh sign needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}
		if err := sceneexportglb.ValidateDepthLayer(layer); err != nil {
			return clikit.Usagef("-depth-layer %v", err)
		}
		nsgo := false
		switch engine {
		case "":
		case SignEngineNSGo:
			nsgo = true
		default:
			return clikit.Usagef("-engine must be %s, got %q", SignEngineNSGo, engine)
		}
		labelText := signLabelText(text)
		if nsgo && labelText == "" {
			return clikit.Usagef("-engine nsgo needs -text, which it writes as a label3d")
		}
		if font != "" {
			if !nsgo {
				return clikit.Usagef("-font needs -engine nsgo")
			}
			if st, err := os.Stat(font); err != nil {
				return clikit.Usagef("-font: %v", err)
			} else if st.IsDir() {
				return clikit.Usagef("-font %s is not a font file", font)
			}
		}

		for _, c := range []struct{ flag, value string }{{"bg-color", bgColor}, {"fg-color", fgColor}} {
			if strings.TrimSpace(c.value) == "" {
				continue
			}
			if _, err := scenescatter.ParseCurveColor(c.value); err != nil {
				return clikit.Usagef("-%s must be #rrggbb, got %q", c.flag, c.value)
			}
		}

		emissiveExplicit := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "emissive" {
				emissiveExplicit = true
			}
		})

		spec := sceneprop.SignSpec{
			Type:             signType,
			Text:             text,
			Icon:             icon,
			BgColor:          bgColor,
			FgColor:          fgColor,
			Emissive:         emissive,
			EmissiveExplicit: emissiveExplicit,
			Width:            width,
			Height:           height,
			Seed:             seed,
			WindColors:       windColors,
		}
		if nsgo {
			// The label3d draws the text, so the face keeps only its place.
			spec.DrawText = SignBlankText
		}

		builtScene, stats, err := sceneprop.BuildSign(spec)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		if layer != 0 {
			if err := sceneexportglb.SetMaterialDepthLayer(builtScene.Built, sceneprop.SignDisplayMaterial, float32(layer)); err != nil {
				return err
			}
		}
		glbBytes, report, err := sceneexportglb.ExportGLB(builtScene.Built, nil)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		scene, labelSize := "", 0.0
		if nsgo {
			scene = SignNSGoScenePath(out)
			labelSize, err = writeSignNSGo(signNSGo{Scene: scene, Model: out, Text: labelText, Font: font, Color: stats.FgColor, Stats: stats})
			if ue := (*signUsageError)(nil); errors.As(err, &ue) {
				return clikit.Usagef("%v", ue)
			}
			if err != nil {
				return err
			}
		}
		if err := mediaexr.WriteFile(out, glbBytes); err != nil {
			return err
		}

		bounds := stats.Bounds
		doc := signResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "sign",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:               stats.Type,
			Text:               stats.Text,
			Icon:               stats.Icon,
			Width:              stats.Width,
			Height:             stats.Height,
			Emissive:           stats.Emissive,
			Seed:               stats.Seed,
			File:               out,
			Bytes:              len(glbBytes),
			Meshes:             report.Meshes,
			Materials:          stats.Materials,
			Vertices:           stats.Vertices,
			Triangles:          stats.Triangles,
			Bounds:             &bounds,
			HasTangents:        stats.HasTangents,
			HasDisplayTexture:  stats.HasDisplayTexture,
			HasEmissiveTexture: stats.HasEmissiveTexture,
			HasWindColors:      stats.HasWindColors,
			TextureWidth:       stats.TextureWidth,
			TextureHeight:      stats.TextureHeight,
			Scene:              scene,
			LabelSize:          labelSize,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated sign %s (%.2fx%.2fm, tex %dx%d, %d tris, materials: %s) -> %s (%d bytes)\n",
				stats.Type, stats.Width, stats.Height, stats.TextureWidth, stats.TextureHeight,
				stats.Triangles, strings.Join(stats.Materials, ","), out, len(glbBytes))
			if scene != "" {
				fmt.Fprintf(w, "wrote NSGo Game scene %s (label3d size %g)\n", scene, labelSize)
			}
		})
	}
}

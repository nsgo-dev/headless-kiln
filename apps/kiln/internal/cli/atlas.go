package cli

import (
	"flag"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

var atlasCommand = &command{
	name:    "atlas",
	args:    "<model.glb>",
	summary: "Combine multiple GLB materials into a single packed PBR texture atlas and merge static parts into one draw call",
	define:  defineAtlas,
}

type atlasOutputFiles struct {
	BaseColor string `json:"baseColor"`
	Normal    string `json:"normal,omitempty"`
	ORM       string `json:"orm,omitempty"`
}

type atlasResult struct {
	result
	Model      string            `json:"model"`
	File       string            `json:"file,omitempty"`
	Bytes      int               `json:"bytes,omitempty"`
	AtlasFiles *atlasOutputFiles `json:"atlasFiles,omitempty"`
	scene.MaterialAtlasReport
}

func defineAtlas(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		out       string
		sizePx    int
		marginPx  int
		atlasDir  string
		joinParts bool
		asJSON    bool
	)
	fs.StringVar(&out, "o", "", "output GLB `file` (defaults to out/<model>-atlas.glb)")
	fs.IntVar(&sizePx, "size", scene.DefaultMaterialAtlasSize, fmt.Sprintf("square atlas resolution in `pixels` (16-%d)", scene.MaxMaterialAtlasSize))
	fs.IntVar(&marginPx, "margin", scene.DefaultMaterialAtlasMargin, "edge-padding dilation gutter in `pixels` around each packed tile (>= 0)")
	fs.StringVar(&atlasDir, "atlas-dir", "", "optional `directory` to also write standalone basecolor.png, normal.png and orm.png atlas images")
	fs.BoolVar(&joinParts, "join-parts", true, "merge compatible static un-animated rigid parts into a single draw call")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("atlas takes one model file, got %d arguments", len(args))
		}
		if sizePx < 16 || sizePx > scene.MaxMaterialAtlasSize {
			return usagef("-size must be between 16 and %d, got %d", scene.MaxMaterialAtlasSize, sizePx)
		}
		if marginPx < 0 {
			return usagef("-margin must be >= 0, got %d", marginPx)
		}
		if marginPx*2 >= sizePx {
			return usagef("-margin %d is too large for %dpx atlas", marginPx, sizePx)
		}

		modelPath := args[0]
		if out == "" {
			out = filepath.Join("out", sceneBase(modelPath)+"-atlas.glb")
		}
		if strings.ToLower(filepath.Ext(out)) != ".glb" {
			return usagef("-o must end in .glb, got %q", out)
		}

		sc, ds, err := loadMeshInput(modelPath)
		if err != nil && sc == nil {
			return err
		}
		doc := atlasResult{
			result: result{Version: jsonVersion, Command: "atlas", Diagnostics: ds},
			Model:  modelPath,
		}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}

		atlasRes, err := scene.BuildMaterialAtlas(sc.Built, scene.MaterialAtlasOptions{
			Size:      sizePx,
			Margin:    marginPx,
			JoinParts: joinParts,
		})
		if err != nil {
			return err
		}

		if strings.TrimSpace(atlasDir) != "" {
			files := &atlasOutputFiles{
				BaseColor: filepath.Join(atlasDir, "basecolor.png"),
			}
			if err := writePNGFile(files.BaseColor, atlasRes.BaseColor); err != nil {
				return err
			}
			if atlasRes.Normal != nil {
				files.Normal = filepath.Join(atlasDir, "normal.png")
				if err := writePNGFile(files.Normal, atlasRes.Normal); err != nil {
					return err
				}
			}
			if atlasRes.ORM != nil {
				files.ORM = filepath.Join(atlasDir, "orm.png")
				if err := writePNGFile(files.ORM, atlasRes.ORM); err != nil {
					return err
				}
			}
			doc.AtlasFiles = files
		}

		var modelAnims []scenemodel.GLBAnimation
		modelClips, _ := scene.ModelClips(sc.Built, 30)
		for _, mc := range modelClips {
			modelAnims = append(modelAnims, mc.Animation)
		}
		glbBytes, _, err := scene.ExportGLB(sc.Built, modelAnims)
		if err != nil {
			return fmt.Errorf("atlas export: %w", err)
		}
		if err := writeBytesAtomic(out, glbBytes); err != nil {
			return err
		}

		doc.File = out
		doc.Bytes = len(glbBytes)
		doc.MaterialAtlasReport = atlasRes.Report

		if !asJSON {
			rep := atlasRes.Report
			fmt.Fprintf(a.stdout, "%s (%dx%d atlas, materials: %d -> %d, draw calls: %d -> %d)\n",
				out, rep.AtlasSize, rep.AtlasSize, rep.MaterialsBefore, rep.MaterialsAfter, rep.DrawCallsBefore, rep.DrawCallsAfter)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

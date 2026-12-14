package cli

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

var transferCommand = &command{
	name:    "transfer",
	args:    "<target.glb|.gltf|.obj|.stl|scene.yaml>",
	summary: "Transfer vertex normals, UV0 coordinates or vertex colours from a source mesh or bounding ellipsoid onto a target mesh",
	define:  defineTransfer,
}

type transferResult struct {
	result
	Target   string   `json:"target"`
	Source   string   `json:"source,omitempty"`
	Mode     string   `json:"mode"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	Mix      float64  `json:"mix"`
	scene.TransferReport
}

func defineTransfer(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		fromPath   string
		fromSphere bool
		fromBounds bool
		attrsStr   string
		mix        float64
		maxDist    float64
		out        string
		asJSON     bool
	)
	fs.StringVar(&fromPath, "from", "", "source mesh or scene `file` (.glb, .gltf, .obj, .stl or *.scene.yaml) to sample attributes from")
	fs.BoolVar(&fromSphere, "from-sphere", false, "transfer smooth radial normals from the target mesh's own bounding ellipsoid instead of a source file")
	fs.BoolVar(&fromBounds, "from-bounds", false, "alias for -from-sphere")
	fs.StringVar(&attrsStr, "attrs", "normals", "comma-separated `attributes` to transfer: normals, uv, colors")
	fs.Float64Var(&mix, "mix", 1.0, "blend `factor` in [0, 1] (0 keeps target attributes, 1 replaces with transferred values)")
	fs.Float64Var(&maxDist, "max-dist", 0, "maximum world-space search distance in `metres` (0 unlimited)")
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+meshFormatExts+" (default out/<name>-transferred.glb)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("transfer takes one target mesh or scene file, got %d arguments", len(args))
		}
		targetPath := args[0]

		useSphere := fromSphere || fromBounds
		fromPath = strings.TrimSpace(fromPath)
		if useSphere && fromPath != "" {
			return usagef("-from cannot be combined with -from-sphere or -from-bounds")
		}
		if !useSphere && fromPath == "" {
			return usagef("transfer needs -from <source> or -from-sphere / -from-bounds")
		}

		attrs, err := scene.ParseTransferAttrs(attrsStr)
		if err != nil {
			return usagef("-attrs: %v", err)
		}
		if useSphere {
			for _, attr := range attrs {
				if attr != scene.TransferNormals {
					return usagef("-from-sphere / -from-bounds only supports -attrs normals, got %q", attr)
				}
			}
		}
		if math.IsNaN(mix) || math.IsInf(mix, 0) || mix < 0 || mix > 1 {
			return usagef("-mix must be in [0, 1], got %v", mix)
		}
		if math.IsNaN(maxDist) || math.IsInf(maxDist, 0) || maxDist < 0 {
			return usagef("-max-dist must be non-negative, got %v", maxDist)
		}

		stem := strings.TrimSuffix(filepath.Base(targetPath), filepath.Ext(targetPath))
		if !isMeshModel(targetPath) {
			stem = sceneBase(targetPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-transferred.glb")
		}
		format, ok := meshFormat(out)
		if !ok {
			return usagef("-o %q must end with %s", out, meshFormatExts)
		}

		mode := "surface"
		if useSphere {
			mode = "bounds"
		}
		doc := transferResult{
			result: result{Version: jsonVersion, Command: "transfer"},
			Target: targetPath,
			Source: fromPath,
			Mode:   mode,
			Format: format,
			Mix:    mix,
		}

		targetScene, tds, err := loadMeshInput(targetPath)
		if err != nil && targetScene == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, tds...)
		if diag.HasErrors(tds) || targetScene == nil || targetScene.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}

		var sourceBuilt *scenemodel.Built
		if !useSphere {
			sourceScene, sds, err := loadMeshInput(fromPath)
			if err != nil && sourceScene == nil {
				return fmt.Errorf("-from %s: %w", fromPath, err)
			}
			doc.Diagnostics = append(doc.Diagnostics, sds...)
			if diag.HasErrors(sds) || sourceScene == nil || sourceScene.Built == nil {
				return a.finish(asJSON, &doc, &doc.result)
			}
			sourceBuilt = sourceScene.Built
		}

		rep, err := scene.TransferAttributes(targetScene.Built, sourceBuilt, scene.TransferOptions{
			Attrs:      attrs,
			Mix:        mix,
			MaxDist:    maxDist,
			FromSphere: useSphere,
		})
		if err != nil {
			return err
		}
		doc.TransferReport = rep
		doc.MaxDistance = sig6(rep.MaxDistance)

		var outBytes []byte
		var sidecars []scene.MeshFile
		switch format {
		case "glb":
			var modelAnims []scenemodel.GLBAnimation
			clips, _ := scene.ModelClips(targetScene.Built, 30)
			for _, mc := range clips {
				modelAnims = append(modelAnims, mc.Animation)
			}
			outBytes, _, err = scene.ExportGLB(targetScene.Built, modelAnims)
			if err != nil {
				return err
			}
		default:
			var eds []diag.Diagnostic
			outBytes, _, sidecars, eds, err = encodeMeshFile(targetScene.Built, format, targetPath, out, scene.SolidOptions{Name: stem})
			if err != nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, eds...)
			diag.Sort(doc.Diagnostics)
			if diag.HasErrors(eds) {
				return a.finish(asJSON, &doc, &doc.result)
			}
		}

		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := media.WriteFile(out, outBytes); err != nil {
			return err
		}
		if doc.Sidecars, err = writeMeshFiles(out, sidecars); err != nil {
			return err
		}

		doc.File = out
		doc.Bytes = len(outBytes)

		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%d/%d vertices matched, %s, %d bytes)\n",
				out, rep.MatchedVertices, rep.TotalVertices, strings.Join(rep.Attrs, ","), doc.Bytes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

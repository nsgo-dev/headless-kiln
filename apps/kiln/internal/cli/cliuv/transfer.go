package cliuv

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authornormal"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshtransfer"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var TransferCommand = &cliassemble2.Command{
	Name:    "transfer",
	Args:    "<target" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Transfer vertex normals, UV0 coordinates, vertex colours or skin weights from a source mesh onto a target mesh",
	Define:  defineTransfer,
}

type TransferResult struct {
	clicore.JSONResult
	Target   string   `json:"target"`
	Source   string   `json:"source,omitempty"`
	Mode     string   `json:"mode"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	Mix      float64  `json:"mix"`
	// Mapping, Skin and Clips describe the skin layer: its vertex mapping, what it bound, and how many of the source's animation clips the output carries.
	Mapping string                     `json:"mapping,omitempty"`
	Skin    *scenelod.SkinWeightReport `json:"skin,omitempty"`
	Clips   int                        `json:"clips,omitempty"`
	scenemesh.TransferReport
}

func defineTransfer(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		fromPath string
		attrsStr string
		mix      float64
		maxDist  float64
		mapping  string
		smooth   int
		out      string
		asJSON   bool
	)
	fs.StringVar(&fromPath, "from", "", "source mesh or scene `file` ("+clicore.ModelArgExts+" or *.scene.yaml) to sample attributes from (required); kiln normaledit makes radial, ellipsoid and hemisphere normals without a source")
	fs.StringVar(&attrsStr, "attrs", "normals", "comma-separated `attributes` to transfer: normals, uv, colors, skin (the source's skeleton binding, skin weights and clips)")
	fs.Float64Var(&mix, "mix", 1.0, "blend `factor` in [0, 1] (0 keeps target attributes, 1 replaces with transferred values)")
	fs.Float64Var(&maxDist, "max-dist", 0, "maximum world-space search distance in `metres` (0 unlimited); unmatched skin vertices keep the target's weights on shared joints, else the nearest source vertices'")
	fs.StringVar(&mapping, "mapping", string(scenelod.SkinMapNearestFace), "vertex `mapping`: nearest (nearest vertex), nearest-face-interpolated or projected (ray along the normal); with -attrs normals alone only nearest and nearest-face-interpolated")
	fs.IntVar(&smooth, "smooth", 0, "skin weight smoothing `passes` over the target's topology")
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-transferred.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("transfer takes one target mesh or scene file, got %d arguments", len(args))
		}
		targetPath := args[0]
		var (
			attrs []scenemesh.TransferAttr
			err   error
		)

		fromPath = strings.TrimSpace(fromPath)
		if fromPath == "" {
			return clicore.Usagef("transfer needs -from <source>; kiln normaledit makes radial, ellipsoid and hemisphere normals without one")
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

		attrs, err = scenemesh.ParseTransferAttrs(attrsStr)
		if err != nil {
			return clicore.Usagef("-attrs: %v", err)
		}
		wantSkin := slices.Contains(attrs, scenemesh.TransferSkin)
		surfaceAttrs := slices.DeleteFunc(slices.Clone(attrs), func(a scenemesh.TransferAttr) bool { return a == scenemesh.TransferSkin })
		skinMapping, err := scenelod.ParseSkinMapping(mapping)
		if err != nil {
			return clicore.Usagef("-mapping: %v", err)
		}
		normalsOnly := len(attrs) == 1 && attrs[0] == scenemesh.TransferNormals
		// -mapping nearest with -attrs normals alone copies the nearest source vertex's normal, as the former kiln normalxfer -mode nearest-vertex did.
		nearestVertexNormals := normalsOnly && set["mapping"] && skinMapping == scenelod.SkinMapNearest
		if !wantSkin {
			var skinFlags []string
			if set["mapping"] && (!normalsOnly || skinMapping == scenelod.SkinMapProjected) {
				skinFlags = append(skinFlags, "-mapping")
			}
			if set["smooth"] {
				skinFlags = append(skinFlags, "-smooth")
			}
			if len(skinFlags) > 0 {
				return clicore.Usagef("%s only applies to -attrs skin (or -mapping nearest to -attrs normals from -from)", strings.Join(skinFlags, " and "))
			}
		}
		if smooth < 0 {
			return clicore.Usagef("-smooth must be non-negative, got %d", smooth)
		}
		if math.IsNaN(mix) || math.IsInf(mix, 0) || mix < 0 || mix > 1 {
			return clicore.Usagef("-mix must be in [0, 1], got %v", mix)
		}
		if math.IsNaN(maxDist) || math.IsInf(maxDist, 0) || maxDist < 0 {
			return clicore.Usagef("-max-dist must be non-negative, got %v", maxDist)
		}

		stem := strings.TrimSuffix(filepath.Base(targetPath), filepath.Ext(targetPath))
		if !clicore.IsMeshModel(targetPath) {
			stem = clicore.SceneBase(targetPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-transferred.glb")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}
		if wantSkin && !sceneexportmesh.FormatKeepsSkins(format) {
			return clicore.Usagef("-attrs skin writes a skin and its clips, which a .%s output does not keep; -o %q must end with .glb, .fbx, .dae, .usda, .usdc or .usdz", format, out)
		}

		doc := TransferResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "transfer"},
			Target:     targetPath,
			Source:     fromPath,
			Mode:       "surface",
			Format:     format,
			Mix:        mix,
		}

		targetScene, tds, err := climesh.LoadMeshInput(targetPath)
		if err != nil && targetScene == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, tds...)
		if diag.HasErrors(tds) || targetScene == nil || targetScene.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		sourceScene, sds, err := climesh.LoadMeshInput(fromPath)
		if err != nil && sourceScene == nil {
			return fmt.Errorf("-from %s: %w", fromPath, err)
		}
		doc.Diagnostics = append(doc.Diagnostics, sds...)
		if diag.HasErrors(sds) || sourceScene == nil || sourceScene.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		sourceBuilt := sourceScene.Built
		if wantSkin && !scenelod.HasSkin(sourceBuilt) {
			return clicore.Usagef("-attrs skin needs a skinned -from source; %s has no skin", fromPath)
		}

		var rep scenemesh.TransferReport
		if nearestVertexNormals {
			doc.Mapping = string(skinMapping)
			nrep, err := authornormal.NormalTransferBuilt(targetScene.Built, sourceBuilt, authornormal.NormalTransferOptions{
				Mode:              authornormal.NormalTransferNearestVertex,
				Blend:             mix,
				BlendSet:          true,
				MaxDist:           maxDist,
				RecalcTangents:    true,
				RecalcTangentsSet: true,
			})
			if err != nil {
				return err
			}
			rep = scenemesh.TransferReport{TotalVertices: nrep.VerticesTotal, MatchedVertices: nrep.VerticesTransferred, UnmatchedVertices: nrep.VerticesSkipped, PartsProcessed: nrep.Parts}
		} else if len(surfaceAttrs) > 0 {
			if rep, err = scenemeshtransfer.TransferAttributes(targetScene.Built, sourceBuilt, scenemesh.TransferOptions{
				Attrs:   surfaceAttrs,
				Mix:     mix,
				MaxDist: maxDist,
			}); err != nil {
				return err
			}
		}
		// The skin layer runs last: it rebinds the target under the source's skeleton, baking its vertices (and any normals transferred above) into the skin's bind space.
		if wantSkin {
			skinned, wrep, err := sceneface.TransferSkinWeights(sourceBuilt, targetScene.Built, scenelod.TransferWeightsOptions{
				Mapping: skinMapping,
				Cutoff:  maxDist,
				Keep:    1 - mix,
				Smooth:  smooth,
			})
			if err != nil {
				return err
			}
			targetScene.Built = skinned
			wrep.MaxDistance = clispatial.Sig6(wrep.MaxDistance)
			doc.Skin, doc.Mapping = &wrep, string(skinMapping)
			if len(surfaceAttrs) == 0 {
				parts := 0
				for _, d := range skinned.Drawables {
					parts += len(d.Parts)
				}
				rep = scenemesh.TransferReport{TotalVertices: wrep.Vertices, MatchedVertices: wrep.Vertices - wrep.Unmatched, UnmatchedVertices: wrep.Unmatched, PartsProcessed: parts, MaxDistance: wrep.MaxDistance}
			}
		}
		doc.Diagnostics = append(doc.Diagnostics, sceneuvsets.Diagnostics(targetPath, rep.Left)...)
		rep.Attrs = make([]string, len(attrs))
		for i, a := range attrs {
			rep.Attrs[i] = string(a)
		}
		doc.TransferReport = rep
		doc.MaxDistance = clispatial.Sig6(rep.MaxDistance)

		var outBytes []byte
		var sidecars []sceneexportmesh.MeshFile
		switch format {
		case "glb":
			var modelAnims []scenemodel.GLBAnimation
			clips, _ := scenefbx.ModelClips(targetScene.Built, 30)
			for _, mc := range clips {
				modelAnims = append(modelAnims, mc.Animation)
			}
			if wantSkin {
				doc.Clips = len(modelAnims)
			}
			outBytes, _, err = sceneexportglb.ExportGLB(targetScene.Built, modelAnims)
			if err != nil {
				return err
			}
		default:
			// The skin's clips go into the formats that keep skins, as into a .glb.
			var anims []scenemodel.GLBAnimation
			if wantSkin {
				clips, _ := scenefbx.ModelClips(targetScene.Built, 30)
				for _, mc := range clips {
					anims = append(anims, mc.Animation)
				}
				doc.Clips = len(anims)
				if clibakemaps.IsUSD(format) {
					doc.Clips = min(len(anims), 1)
				}
			}
			var eds []diag.Diagnostic
			outBytes, _, sidecars, eds, err = clibakemaps.EncodeClipMeshFile(targetScene.Built, anims, 30, format, targetPath, out, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: stem})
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
			fmt.Fprintf(a.Stdout, "%s (%d/%d vertices matched, %s, %d bytes)\n",
				out, rep.MatchedVertices, rep.TotalVertices, strings.Join(rep.Attrs, ","), doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

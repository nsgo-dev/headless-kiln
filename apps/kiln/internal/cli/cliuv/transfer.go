package cliuv

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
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
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var TransferCommand = &cliassemble2.Command{
	Name:    "transfer",
	Args:    "<target.glb|.gltf|.obj|.stl|scene.yaml>",
	Summary: "Transfer vertex normals, UV0 coordinates, vertex colours or skin weights from a source mesh or bounding ellipsoid onto a target mesh",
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
		fromPath   string
		fromSphere bool
		fromBounds bool
		fromRadial bool
		fromHemi   bool
		centerStr  string
		upBias     float64
		attrsStr   string
		mix        float64
		maxDist    float64
		mapping    string
		smooth     int
		out        string
		asJSON     bool
	)
	fs.StringVar(&fromPath, "from", "", "source mesh or scene `file` (.glb, .gltf, .obj, .stl or *.scene.yaml) to sample attributes from")
	fs.BoolVar(&fromSphere, "from-sphere", false, "transfer smooth radial normals from the target mesh's own bounding ellipsoid instead of a source file")
	fs.BoolVar(&fromBounds, "from-bounds", false, "alias for -from-sphere")
	fs.BoolVar(&fromRadial, "from-radial", false, "point every normal away from -center instead of sampling a source file, for stylized foliage and blobs")
	fs.BoolVar(&fromHemi, "from-hemisphere", false, "point every normal away from -center and up by -up-bias instead of sampling a source file, for stylized foliage")
	fs.StringVar(&centerStr, "center", "", "`x,y,z` centre for -from-radial and -from-hemisphere (default the bounding-box centre, or its bottom centre for -from-hemisphere)")
	fs.Float64Var(&upBias, "up-bias", authornormal.DefaultNormalTransferUpBias, "upward +Y `bias` added to -from-hemisphere normals")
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

		useSphere := fromSphere || fromBounds
		fromPath = strings.TrimSpace(fromPath)
		sources := 0
		for _, set := range []bool{fromPath != "", useSphere, fromRadial, fromHemi} {
			if set {
				sources++
			}
		}
		if sources > 1 {
			return clicore.Usagef("pass only one of -from, -from-sphere / -from-bounds, -from-radial and -from-hemisphere")
		}
		if sources == 0 {
			return clicore.Usagef("transfer needs -from <source>, -from-sphere / -from-bounds, -from-radial or -from-hemisphere")
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if set["center"] && !fromRadial && !fromHemi {
			return clicore.Usagef("-center only applies to -from-radial and -from-hemisphere")
		}
		if set["up-bias"] && !fromHemi {
			return clicore.Usagef("-up-bias only applies to -from-hemisphere")
		}
		if math.IsNaN(upBias) || math.IsInf(upBias, 0) {
			return clicore.Usagef("-up-bias must be finite, got %v", upBias)
		}
		var center [3]float64
		if set["center"] {
			if center, err = parseTransferCenter(centerStr); err != nil {
				return clicore.Usagef("-center: %v", err)
			}
		}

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
		nearestVertexNormals := normalsOnly && fromPath != "" && set["mapping"] && skinMapping == scenelod.SkinMapNearest
		if !wantSkin {
			var skinFlags []string
			if set["mapping"] && (!normalsOnly || fromPath == "" || skinMapping == scenelod.SkinMapProjected) {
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
		if useSphere || fromRadial || fromHemi {
			for _, attr := range attrs {
				if attr != scenemesh.TransferNormals {
					return clicore.Usagef("-from-sphere, -from-bounds, -from-radial and -from-hemisphere only support -attrs normals, got %q", attr)
				}
			}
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
			return clicore.Usagef("-attrs skin writes a skin and its clips, which a .%s output does not keep; -o %q must end with .glb, .fbx, .dae, .usda or .usdz", format, out)
		}

		mode := "surface"
		switch {
		case useSphere:
			mode = "bounds"
		case fromRadial:
			mode = "radial"
		case fromHemi:
			mode = "hemisphere"
		}
		doc := TransferResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "transfer"},
			Target:     targetPath,
			Source:     fromPath,
			Mode:       mode,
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

		var sourceBuilt *scenemodel.Built
		if fromPath != "" {
			sourceScene, sds, err := climesh.LoadMeshInput(fromPath)
			if err != nil && sourceScene == nil {
				return fmt.Errorf("-from %s: %w", fromPath, err)
			}
			doc.Diagnostics = append(doc.Diagnostics, sds...)
			if diag.HasErrors(sds) || sourceScene == nil || sourceScene.Built == nil {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			sourceBuilt = sourceScene.Built
			if wantSkin && !scenelod.HasSkin(sourceBuilt) {
				return clicore.Usagef("-attrs skin needs a skinned -from source; %s has no skin", fromPath)
			}
		}

		var rep scenemesh.TransferReport
		var normalMode authornormal.NormalTransferMode
		switch {
		case fromRadial:
			normalMode = authornormal.NormalTransferRadial
		case fromHemi:
			normalMode = authornormal.NormalTransferHemisphere
		case nearestVertexNormals:
			normalMode = authornormal.NormalTransferNearestVertex
			doc.Mapping = string(skinMapping)
		}
		if normalMode != "" {
			nrep, err := authornormal.NormalTransferBuilt(targetScene.Built, sourceBuilt, authornormal.NormalTransferOptions{
				Mode:              normalMode,
				Blend:             mix,
				BlendSet:          true,
				MaxDist:           maxDist,
				Center:            center,
				CenterSet:         set["center"],
				UpBias:            upBias,
				UpBiasSet:         true,
				RecalcTangents:    true,
				RecalcTangentsSet: true,
			})
			if err != nil {
				return err
			}
			rep = scenemesh.TransferReport{TotalVertices: nrep.VerticesTotal, MatchedVertices: nrep.VerticesTransferred, UnmatchedVertices: nrep.VerticesSkipped, PartsProcessed: nrep.Parts}
		} else if len(surfaceAttrs) > 0 {
			if rep, err = scenemeshtransfer.TransferAttributes(targetScene.Built, sourceBuilt, scenemesh.TransferOptions{
				Attrs:      surfaceAttrs,
				Mix:        mix,
				MaxDist:    maxDist,
				FromSphere: useSphere,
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

// parseTransferCenter parses the x,y,z centre of -center.
func parseTransferCenter(s string) ([3]float64, error) {
	parts := strings.Split(s, ",")
	if len(parts) != 3 {
		return [3]float64{}, fmt.Errorf("want x,y,z, got %q", s)
	}
	var out [3]float64
	for i, part := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return [3]float64{}, fmt.Errorf("invalid coordinate %q in %q", part, s)
		}
		out[i] = v
	}
	return out, nil
}

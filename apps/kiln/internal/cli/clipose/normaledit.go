package clipose

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authornormal"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var NormaleditCommand = &cliassemble2.Command{
	Name:    "normaledit",
	Args:    "<model.glb|.gltf|.obj|.stl|scene.yaml>",
	Summary: "Run Blender's Normal Edit modifier: radial (ellipsoid around a center), directional (toward a target) or hemisphere (dome-like foliage) custom normals, mixed with the existing ones by factor, angle limit and vertex group",
	Define:  defineNormalEdit,
}

type NormaleditResult struct {
	clicore.JSONResult
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authornormal.NormalEditReport
}

func defineNormalEdit(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		modeStr, mixStr          string
		target, centerStr        string
		offsetStr, sizeStr       string
		parallel                 bool
		mixFactor, mixLimit      float64
		upBias                   float64
		vgroup                   string
		invertVGroup, noPolynors bool
		out                      string
		asJSON                   bool
	)
	fs.StringVar(&modeStr, "mode", string(authornormal.NormalEditRadial), "`mode`: radial (away from a center), directional (toward -target or -center) or hemisphere (away from a center and up by -up-bias in world space, for stylized foliage; the center defaults to the bottom centre of the bounding box)")
	fs.StringVar(&target, "target", "", "`node` whose origin is the radial or hemisphere center or the directional target; its own meshes are left alone")
	fs.StringVar(&centerStr, "center", "", "world-space `x,y,z` point used as -target's origin would be, or bounds for the centre of the visible meshes' bounding box (its bottom centre in -mode hemisphere)")
	fs.Float64Var(&upBias, "up-bias", authornormal.DefaultNormalEditUpBias, "world +Y `bias` added to each -mode hemisphere direction before normalizing")
	fs.StringVar(&offsetStr, "offset", "", "`x,y,z` in each object's space: radial center without -target or -center, and the start of -parallel directions (default 0,0,0)")
	fs.StringVar(&sizeStr, "size", "", "radial ellipsoid half extents `x,y,z` in object space (default half the object's bounding box, or a sphere with -target or -center)")
	fs.BoolVar(&parallel, "parallel", false, "directional: make every normal the direction from -offset to the target")
	fs.StringVar(&mixStr, "mix", string(authornormal.NormalEditCopy), "how new normals combine with the existing ones: `mode` copy, add, subtract or multiply")
	fs.Float64Var(&mixFactor, "mix-factor", 1, "blend `factor` in [0, 1] from the existing normals (0) to the mixed ones (1)")
	fs.Float64Var(&mixLimit, "mix-limit", 180, "largest angle in `degrees` (0-180) a normal may turn; 180 does not limit")
	fs.StringVar(&vgroup, "vgroup", "", "`channel` scaling -mix-factor per vertex: joint:<name> (skin weight) or color:r|g|b|a (COLOR_0 channel)")
	fs.BoolVar(&invertVGroup, "invert-vgroup", false, "use 1 - the -vgroup weight")
	fs.BoolVar(&noPolynors, "no-polynors", false, "lock polygon normals: keep the triangles' winding and flip normals that face away from their faces, instead of flipping triangles")
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-normaledit.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("normaledit takes one model or scene file, got %d arguments", len(args))
		}
		mode, err := authornormal.ParseNormalEditMode(modeStr)
		if err != nil {
			return clicore.Usagef("-mode: %v", err)
		}
		mix, err := authornormal.ParseNormalEditMix(mixStr)
		if err != nil {
			return clicore.Usagef("-mix: %v", err)
		}
		opts := authornormal.NormalEditOptions{Mode: mode, Mix: mix, MixFactor: mixFactor, MixLimitDeg: mixLimit, Parallel: parallel, InvertWeights: invertVGroup, LockPolygons: noPolynors}
		if !(mixFactor >= 0 && mixFactor <= 1) {
			return clicore.Usagef("-mix-factor must be in [0, 1], got %v", mixFactor)
		}
		if !(mixLimit >= 0 && mixLimit <= 180) {
			return clicore.Usagef("-mix-limit must be in [0, 180] degrees, got %v", mixLimit)
		}
		target = strings.TrimSpace(target)
		if target != "" && centerStr != "" {
			return clicore.Usagef("-target and -center are exclusive")
		}
		if strings.TrimSpace(centerStr) == "bounds" {
			opts.CenterBounds = true
		} else if centerStr != "" {
			c, err := clispatial.ParseVec3CSV(centerStr)
			if err != nil {
				return clicore.Usagef("-center: %v (want x,y,z or bounds)", err)
			}
			opts.Center = &c
		}
		if clicore.FlagSet(fs, "up-bias") && mode != authornormal.NormalEditHemisphere {
			return clicore.Usagef("-up-bias needs -mode hemisphere")
		}
		if math.IsNaN(upBias) || math.IsInf(upBias, 0) {
			return clicore.Usagef("-up-bias must be finite, got %v", upBias)
		}
		if mode == authornormal.NormalEditHemisphere {
			opts.UpBias = upBias
		}
		if offsetStr != "" {
			if opts.Offset, err = clispatial.ParseVec3CSV(offsetStr); err != nil {
				return clicore.Usagef("-offset: %v", err)
			}
		}
		switch mode {
		case authornormal.NormalEditRadial:
			if parallel {
				return clicore.Usagef("-parallel needs -mode directional")
			}
			if offsetStr != "" && (target != "" || centerStr != "") {
				return clicore.Usagef("-offset moves the radial center only without -target or -center")
			}
			if sizeStr != "" {
				s, err := clispatial.ParseVec3CSV(sizeStr)
				if err != nil {
					return clicore.Usagef("-size: %v", err)
				}
				if s[0] <= 0 || s[1] <= 0 || s[2] <= 0 {
					return clicore.Usagef("-size must be positive on every axis, got %s", sizeStr)
				}
				opts.Size = &s
			}
		case authornormal.NormalEditDirectional:
			if target == "" && centerStr == "" {
				return clicore.Usagef("-mode directional needs -target <node> or -center x,y,z")
			}
			if sizeStr != "" {
				return clicore.Usagef("-size needs -mode radial")
			}
			if offsetStr != "" && !parallel {
				return clicore.Usagef("-offset needs -parallel in -mode directional")
			}
		case authornormal.NormalEditHemisphere:
			if parallel {
				return clicore.Usagef("-parallel needs -mode directional")
			}
			if sizeStr != "" {
				return clicore.Usagef("-size needs -mode radial")
			}
			if offsetStr != "" {
				return clicore.Usagef("-offset does not apply to -mode hemisphere; pass -center")
			}
		}
		if invertVGroup && vgroup == "" {
			return clicore.Usagef("-invert-vgroup needs -vgroup")
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-normaledit.glb")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}

		doc := NormaleditResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "normaledit"},
			Input:      inPath,
			Format:     format,
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		sc, ds, err := climesh.LoadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		if target != "" {
			if opts.TargetNode = scenevertex.FindNode(sc.Built, target); opts.TargetNode == nil {
				return fail(fmt.Errorf("-target: no node named %q", target))
			}
		}
		if vgroup != "" {
			if opts.Weights, err = sceneclothproxy.VertexChannelWeights(sc.Built, vgroup); err != nil {
				return fail(fmt.Errorf("-vgroup: %w", err))
			}
		}

		rep, err := authornormal.NormalEditBuilt(sc.Built, opts)
		if err != nil {
			return fail(err)
		}
		doc.NormalEditReport = rep

		var outBytes []byte
		var sidecars []sceneexportmesh.MeshFile
		switch format {
		case "glb":
			var modelAnims []scenemodel.GLBAnimation
			clips, _ := scenefbx.ModelClips(sc.Built, 30)
			for _, mc := range clips {
				modelAnims = append(modelAnims, mc.Animation)
			}
			if outBytes, _, err = sceneexportglb.ExportGLB(sc.Built, modelAnims); err != nil {
				return fail(err)
			}
		default:
			var eds []diag.Diagnostic
			outBytes, _, sidecars, eds, err = clibakemaps.EncodeMeshFile(sc.Built, format, inPath, out, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: stem})
			if err != nil {
				return fail(err)
			}
			doc.Diagnostics = append(doc.Diagnostics, eds...)
			diag.Sort(doc.Diagnostics)
			if diag.HasErrors(eds) {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return fail(err)
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return fail(err)
		}
		if doc.Sidecars, err = clibakemaps.WriteMeshFiles(out, sidecars); err != nil {
			return fail(err)
		}
		doc.File = out
		doc.Bytes = len(outBytes)

		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s, mix %s %.3g, edited %d/%d vertices, flipped %d faces %d normals, mean %.2f deg, max %.2f deg, %d bytes)\n",
				out, rep.Mode, rep.Mix, rep.MixFactor, rep.VerticesEdited, rep.VerticesTotal, rep.FacesFlipped, rep.NormalsFlipped, rep.MeanAngleDeltaDeg, rep.MaxAngleDeltaDeg, doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

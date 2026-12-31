package clirestored

import (
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var SkinbindCommand = &cliassemble2.Command{
	Name:    "skinbind",
	Args:    "<model.glb|.gltf|.obj|.stl|.usda|.usdc|.usdz|.dae>",
	Summary: "Auto-fit a humanoid or spine skeleton (or copy one from -rig) and bind smooth heat-diffusion or distance skin weights into a skinned .glb; for a character start with kiln rig, whose joints kiln retarget and gltfClip know",
	Define:  defineSkinbind,
}

type SkinbindResult struct {
	clicore.JSONResult
	Input  string `json:"input"`
	Output string `json:"output,omitempty"`
	Rig    string `json:"rig,omitempty"`
	Bytes  int    `json:"bytes,omitempty"`
	authormeshislands.SkinBindReport
}

func defineSkinbind(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		skeletonStr   string
		bones         int
		rigPath       string
		methodStr     string
		smoothIters   int
		falloff       float64
		maxInfluences int
		outPath       string
		asJSON        bool
	)
	fs.StringVar(&skeletonStr, "skeleton", string(authormeshislands.SkinBindSkeletonHumanoid), "skeleton `preset` to fit when -rig is unset: humanoid (19-bone humanoid fitted to the mesh bounding box) or spine (multi-bone chain along the mesh's primary axis)")
	fs.IntVar(&bones, "bones", authormeshislands.DefaultSkinBindBones, fmt.Sprintf("bone count `N` for -skeleton spine (1-%d)", authormeshislands.MaxSkinBindBones))
	fs.StringVar(&rigPath, "rig", "", "copy the skeleton hierarchy from an existing rigged .glb, .gltf, .usda, .usdc, .usdz or .dae `file` and bind the input mesh to it")
	fs.StringVar(&methodStr, "method", string(authormeshislands.SkinBindMethodHeat), "skin-weight solver `method`: heat (Laplacian mesh-graph heat diffusion), distance (smooth inverse-distance envelope) or bone-heat (Blender's automatic weights: heat from the bones each vertex sees, diffused by solving over the cotangent Laplacian; a vertex that sees none takes its nearest bones, counted as noVisibleBone)")
	fs.IntVar(&smoothIters, "smooth-iters", authormeshislands.DefaultSkinBindSmoothIters, "Laplacian mesh-graph heat-diffusion passes `N` (>= 0)")
	fs.Float64Var(&falloff, "falloff", authormeshislands.DefaultSkinBindFalloff, "weight falloff exponent `f` (> 0)")
	fs.IntVar(&maxInfluences, "max-influences", authormeshislands.DefaultSkinBindMaxInfluences, "maximum bone influences per vertex `N` (1-4)")
	fs.StringVar(&outPath, "o", "", "output skinned .glb `file` (default out/<name>-skinned.glb)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("skinbind takes one model file, got %d arguments", len(args))
		}
		var skeletonSet, smoothSet, bonesSet, falloffSet bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "skeleton":
				skeletonSet = true
			case "smooth-iters":
				smoothSet = true
			case "bones":
				bonesSet = true
			case "falloff":
				falloffSet = true
			}
		})
		if rigPath != "" && skeletonSet {
			return clicore.Usagef("-rig and -skeleton are mutually exclusive")
		}
		if rigPath != "" {
			switch strings.ToLower(filepath.Ext(rigPath)) {
			case ".glb", ".gltf", ".usda", ".usdc", ".usdz", ".usd", ".dae":
			default:
				return clicore.Usagef("-rig expects a .glb, .gltf, .usda, .usdc, .usdz or .dae file, got %q", rigPath)
			}
		}
		skeleton, err := authormeshislands.ParseSkinBindSkeleton(skeletonStr)
		if err != nil {
			return clicore.Usagef("-skeleton: %v", err)
		}
		if bones < 1 || bones > authormeshislands.MaxSkinBindBones {
			return clicore.Usagef("-bones must be between 1 and %d, got %d", authormeshislands.MaxSkinBindBones, bones)
		}
		if bonesSet && (rigPath != "" || skeleton != authormeshislands.SkinBindSkeletonSpine) {
			return clicore.Usagef("-bones applies only to -skeleton spine")
		}
		method, err := authormeshislands.ParseSkinBindMethod(methodStr)
		if err != nil {
			return clicore.Usagef("-method: %v", err)
		}
		if method == authormeshislands.SkinBindMethodBoneHeat && (smoothSet || falloffSet) {
			return clicore.Usagef("-method bone-heat solves the weights outright, so it takes neither -smooth-iters nor -falloff")
		}
		if smoothIters < 0 {
			return clicore.Usagef("-smooth-iters must be >= 0, got %d", smoothIters)
		}
		if math.IsNaN(falloff) || math.IsInf(falloff, 0) || falloff <= 0 {
			return clicore.Usagef("-falloff must be > 0, got %v", falloff)
		}
		if maxInfluences < 1 || maxInfluences > 4 {
			return clicore.Usagef("-max-influences must be between 1 and 4, got %d", maxInfluences)
		}

		inPath := args[0]
		switch strings.ToLower(filepath.Ext(inPath)) {
		case ".glb", ".gltf", ".obj", ".stl", ".usda", ".usdc", ".usdz", ".usd", ".dae":
		default:
			return clicore.Usagef("skinbind takes a .glb, .gltf, .obj, .stl, .usda, .usdc, .usdz or .dae model, got %q", inPath)
		}

		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if outPath == "" {
			outPath = filepath.Join("out", stem+"-skinned.glb")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", outPath)
		}

		sc, ds, err := climesh.LoadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		if ds == nil {
			ds = []diag.Diagnostic{}
		}
		doc := SkinbindResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "skinbind", Diagnostics: ds},
			Input:      inPath,
			Rig:        rigPath,
		}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.FinishReport(asJSON, &doc, &doc.JSONResult, nil)
		}

		var rigBuilt *scenemodel.Built
		if rigPath != "" {
			rigScene, rigDS, err := climesh.LoadMeshInput(rigPath)
			if err != nil && rigScene == nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, rigDS...)
			if diag.HasErrors(rigDS) || rigScene == nil || rigScene.Built == nil {
				return a.FinishReport(asJSON, &doc, &doc.JSONResult, nil)
			}
			rigBuilt = rigScene.Built
		}

		doc.Diagnostics = append(doc.Diagnostics, scenefbx.ModelRig(sc.Built).Dropped(inPath, "skinbind, which bakes the pose into the vertices and binds them to a new skeleton,", "animate the new skeleton, or put a rigged model's clips on it with kiln retarget")...)
		rep, err := authormeshislands.BindSkin(sc.Built, authormeshislands.SkinBindOptions{
			Skeleton:       skeleton,
			Bones:          bones,
			RigSource:      rigBuilt,
			Method:         method,
			SmoothIters:    smoothIters,
			SmoothItersSet: smoothSet,
			Falloff:        falloff,
			MaxInfluences:  maxInfluences,
		})
		if err != nil {
			doc.Error = err.Error()
			return a.FinishReport(asJSON, &doc, &doc.JSONResult, nil)
		}

		data, err := sceneexportglb.EncodeGLBFull(sc.Built, nil)
		if err != nil {
			doc.Error = err.Error()
			return a.FinishReport(asJSON, &doc, &doc.JSONResult, nil)
		}
		if rigPath != "" {
			if data, err = carryRigSprings(rigPath, data); err != nil {
				doc.Error = err.Error()
				return a.FinishReport(asJSON, &doc, &doc.JSONResult, nil)
			}
		}
		if err := mediaexr.WriteFile(outPath, data); err != nil {
			doc.Error = err.Error()
			return a.FinishReport(asJSON, &doc, &doc.JSONResult, nil)
		}

		doc.Output = outPath
		doc.Bytes = len(data)
		doc.SkinBindReport = rep
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			fmt.Fprintf(w, "%s (%s/%s: %d bones, %d vertices, avg %.2f / max %d influences, norm err %.2e)\n",
				outPath, rep.Skeleton, rep.Method, rep.BoneCount, rep.VertexCount, rep.AvgInfluences, rep.MaxInfluences, rep.WeightNormMaxError)
		})
	}
}

// carryRigSprings gives the bound model glb the hair and skirt springs of the glTF model it took its skeleton from, so its chains still swing in kiln clip and in engines.
func carryRigSprings(rig string, glb []byte) ([]byte, error) {
	ext := strings.ToLower(filepath.Ext(rig))
	if ext != ".glb" && ext != ".gltf" {
		return glb, nil
	}
	src, err := os.ReadFile(rig)
	if err != nil {
		return nil, err
	}
	if ext == ".gltf" {
		src = scenecore1.PackGLB(src, nil)
	}
	out, _, err := scenelod.CarryGLBSpringBones(src, glb)
	return out, err
}

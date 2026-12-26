package clitexpack

import (
	"flag"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var VweightCommand = &cliassemble2.Command{
	Name:    "vweight",
	Args:    "<edit|mix|proximity> <input.glb|.gltf|.obj|.stl|scene.yaml>",
	Summary: "Run Blender's Vertex Weight Edit, Mix or Proximity modifier on a joint's skin weights or a COLOR_0 channel, renormalizing skins to at most 4 influences",
	Define:  defineVWeight,
}

type vweightResult struct {
	clicore.JSONResult
	Input string `json:"input"`
	File  string `json:"file,omitempty"`
	Bytes int    `json:"bytes,omitempty"`
	scenevertex.VWeightReport
}

func defineVWeight(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		group, groupB      string
		defA, defB         float64
		falloff, curve     string
		invert, normalize  bool
		addThr, remThr     float64
		mixMode, mixSet    string
		target, mode, near string
		minDist, maxDist   float64
		mask               string
		maskFactor         float64
		groupsPath         string
		seed               int64
		maxInfluences      int
		out                string
		asJSON             bool
	)
	fs.StringVar(&group, "vgroup", "", "`channel` to modify: joint:<name> (that joint's skin weights), color:r|g|b|a (a COLOR_0 channel); for mix, group A")
	fs.StringVar(&groupB, "vgroup-b", "", "mix: `channel` B, also group:<name> from -groups")
	fs.Float64Var(&defA, "default", 0, "edit and mix: `weight` of vertices outside -vgroup")
	fs.Float64Var(&defB, "default-b", 0, "mix: `weight` of vertices outside -vgroup-b")
	fs.StringVar(&falloff, "falloff", "", "edit and proximity: `mapping` linear, sharp, smooth, root, sphere, random, step or curve (default linear)")
	fs.StringVar(&curve, "curve", "", "control `points` x:y,... in [0, 1] for -falloff curve, a monotone cubic as kiln texcurves uses")
	fs.BoolVar(&invert, "invert", false, "edit and proximity: invert the mapped weight (1 - w)")
	fs.BoolVar(&normalize, "normalize", false, "remap the affected weights so they span [0, 1]")
	fs.Float64Var(&addThr, "add-threshold", 0, "edit: add vertices outside -vgroup whose new weight reaches `t`")
	fs.Float64Var(&remThr, "remove-threshold", 0, "edit: remove members whose new weight falls below `t`")
	fs.StringVar(&mixMode, "mix-mode", "", "mix: `mode` set, add, subtract, multiply, divide, difference, average, min or max (default set)")
	fs.StringVar(&mixSet, "mix-set", "", "mix: vertices `set` to affect: all, a, b, or (A or B) or and (A and B) (default and)")
	fs.StringVar(&target, "target", "", "proximity: `node` to measure distance to; its own meshes are left alone")
	fs.StringVar(&mode, "mode", "", "proximity: measure to the target's `origin`: object, or its geometry: geometry (default object)")
	fs.StringVar(&near, "nearest", "", "proximity -mode geometry: target `elements` vertex, edge and face, comma-separated (default vertex)")
	fs.Float64Var(&minDist, "min-dist", 0, "proximity: `distance` mapped to weight 0")
	fs.Float64Var(&maxDist, "max-dist", 1, "proximity: `distance` mapped to weight 1; below -min-dist, weights fall with distance")
	fs.StringVar(&mask, "mask", "", "`channel` whose weight scales the effect per vertex: joint:, color: or group:<name>")
	fs.Float64Var(&maskFactor, "mask-factor", 1, "global influence `factor` in [0, 1]")
	fs.StringVar(&groupsPath, "groups", "", "modifier stack `file` (*.modifiers.yaml) whose vertexGroups group:<name> channels read")
	fs.Int64Var(&seed, "seed", 0, "`seed` of -falloff random")
	fs.IntVar(&maxInfluences, "max-influences", 4, "most joints `N` (1-4) a rewritten skin vertex keeps, pruning the smallest")
	fs.StringVar(&out, "o", "", "output `.glb` file (default out/<name>-vweight.glb)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 2 {
			return clicore.Usagef("vweight takes an operation (edit, mix or proximity) and one input file, got %d arguments", len(args))
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

		spec := scenevertex.VWeightSpec{
			Op:             scenevertex.VWeightOp(args[0]),
			Group:          group,
			GroupB:         groupB,
			DefaultWeight:  defA,
			DefaultWeightB: defB,
			Falloff:        scenevertex.VWeightFalloff(falloff),
			Curve:          curve,
			Invert:         invert,
			Normalize:      normalize,
			MixMode:        scenevertex.VWeightMixMode(mixMode),
			MixSet:         scenevertex.VWeightSet(mixSet),
			Target:         target,
			Mode:           scenevertex.VWeightProximityMode(mode),
			Nearest:        near,
			MinDist:        minDist,
			Mask:           mask,
			Seed:           seed,
			MaxInfluences:  maxInfluences,
		}
		if set["add-threshold"] {
			spec.AddThreshold = &addThr
		}
		if set["remove-threshold"] {
			spec.RemoveThreshold = &remThr
		}
		if set["max-dist"] {
			spec.MaxDist = &maxDist
		}
		if set["mask-factor"] {
			spec.MaskFactor = &maskFactor
		}
		if set["seed"] && spec.Falloff != scenevertex.VWeightRandom {
			return clicore.Usagef("-seed applies only to -falloff random")
		}
		if err := scenevertex.ValidateVWeightSpec(spec); err != nil {
			return clicore.Usagef("vweight %s: %v", args[0], VweightFlagNames(err))
		}

		var groups map[string]scenecore5.MaskSpec
		if groupsPath != "" {
			st, err := sceneclothproxy.LoadModifierStackFile(groupsPath)
			if err != nil {
				return fmt.Errorf("-groups %s: %w", groupsPath, err)
			}
			groups = st.VertexGroups
		}
		for _, g := range spec.GroupNames() {
			if _, ok := groups[g]; !ok {
				if groupsPath == "" {
					return clicore.Usagef("group:%s needs -groups <file.modifiers.yaml>", g)
				}
				return clicore.Usagef("-groups %s has no vertex group %q", groupsPath, g)
			}
		}

		inPath := args[1]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-vweight.glb")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}

		doc := vweightResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "vweight"},
			Input:      inPath,
		}
		inScene, ds, err := climesh.LoadMeshInput(inPath)
		if err != nil && inScene == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || inScene == nil || inScene.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		rep, err := sceneclothproxy.ApplyVertexWeights(inScene.Built, spec, groups)
		doc.VWeightReport = rep
		if err != nil {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		var anims []scenemodel.GLBAnimation
		clips, _ := scenefbx.ModelClips(inScene.Built, 30)
		for _, mc := range clips {
			anims = append(anims, mc.Animation)
		}
		data, _, err := sceneexportglb.ExportGLB(inScene.Built, anims)
		if err != nil {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		if err := mediaexr.WriteFile(out, data); err != nil {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		doc.File = out
		doc.Bytes = len(data)
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s %s: %d vertices, %d affected, %d changed, %d added, %d removed, %d members, weight %.3f..%.3f mean %.3f)\n",
				out, rep.Op, rep.Group, rep.Vertices, rep.Affected, rep.Changed, rep.Added, rep.Removed, rep.Members, rep.MinWeight, rep.MaxWeight, rep.MeanWeight)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// vweightFlagNames rewrites the YAML key names in a VWeightSpec validation error to the flags that set them.
func VweightFlagNames(err error) string {
	return strings.NewReplacer(
		"groupB", "-vgroup-b", "defaultWeightB", "-default-b", "defaultWeight", "-default",
		"addThreshold", "-add-threshold", "removeThreshold", "-remove-threshold",
		"mixMode", "-mix-mode", "mixSet", "-mix-set", "minDist", "-min-dist", "maxDist", "-max-dist",
		"maskFactor", "-mask-factor", "maxInfluences", "-max-influences",
	).Replace(err.Error())
}

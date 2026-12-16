package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshskinfixCommand = &command{
	name:    "meshskinfix",
	args:    "<input.glb>",
	summary: "Clean, prune, limit per-vertex bone influences, repair out-of-range joints, and renormalize skin weights in a rigged GLB, or mirror them from one side to the other",
	define:  mskfDefine,
}

type mskfResult struct {
	result
	author.MeshSkinFixReport
}

func mskfDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshSkinFixOptions()
	var (
		prune         float64
		maxInfluences int
		fallbackJoint int
		sortDesc      bool
		mirror        string
		mirrorTol     float64
		outPath       string
		asJSON        bool
	)

	fs.Float64Var(&prune, "prune", defaults.PruneThreshold, "prune bone weights strictly below `threshold` in [0, 0.5]")
	fs.IntVar(&maxInfluences, "max-influences", defaults.MaxInfluences, "maximum bone influences per vertex in `[1, 4]`")
	fs.IntVar(&fallbackJoint, "fallback-joint", defaults.FallbackJoint, "fallback joint `index` (>= 0) assigned to zero-weight vertices")
	fs.BoolVar(&sortDesc, "sort", defaults.SortDescending, "sort each vertex's (joint, weight) pairs descending by weight")
	fs.StringVar(&mirror, "mirror", "", "copy the weights of the `side` +x or -x of each mesh's local X = 0 plane onto the other, swapping left and right joints, as Blender's Symmetrize with X-Mirror; only the other side and the centre line are rewritten")
	fs.Float64Var(&mirrorTol, "mirror-tolerance", defaults.MirrorTolerance, "-mirror: `distance` in mesh units within which a mirrored position matches a vertex, and the centre line's half-width; farther vertices interpolate the nearest source surface point")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("meshskinfix takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshskinfix needs -o <output.glb>")
		}
		if math.IsNaN(prune) || math.IsInf(prune, 0) || prune < 0 || prune > 0.5 {
			return usagef("-prune must be finite and in [0, 0.5], got %v", prune)
		}
		if maxInfluences < 1 || maxInfluences > 4 {
			return usagef("-max-influences must be in [1, 4], got %d", maxInfluences)
		}
		if fallbackJoint < 0 || fallbackJoint > math.MaxUint16 {
			return usagef("-fallback-joint must be in [0, %d], got %d", math.MaxUint16, fallbackJoint)
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if set["mirror"] && mirror != "+x" && mirror != "-x" {
			return usagef("-mirror must be +x or -x, got %q", mirror)
		}
		if set["mirror-tolerance"] && mirror == "" {
			return usagef("-mirror-tolerance applies only to -mirror")
		}
		if math.IsNaN(mirrorTol) || math.IsInf(mirrorTol, 0) || mirrorTol <= 0 {
			return usagef("-mirror-tolerance must be finite and > 0, got %v", mirrorTol)
		}

		opts := author.MeshSkinFixOptions{
			PruneThreshold:  prune,
			MaxInfluences:   maxInfluences,
			FallbackJoint:   fallbackJoint,
			SortDescending:  sortDesc,
			Mirror:          mirror,
			MirrorTolerance: mirrorTol,
		}
		rep, err := author.FixMeshSkinGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mskfResult{
			result:            result{Version: jsonVersion, Command: "meshskinfix"},
			MeshSkinFixReport: rep,
		}
		if !asJSON && rep.MeshSkinMirrorReport != nil {
			m := rep.MeshSkinMirrorReport
			fmt.Fprintf(a.stdout, "%s (mirror %s: %d skinned vertices, %d source, %d exact mirrors, %d nearest-surface, %d without source, %d centre-line, %d joint pairs, max weight error %.2e)\n",
				rep.Output, m.Mirror, rep.SkinnedVertices, m.Source, m.Exact, m.Nearest, m.Missing, m.Centre, len(m.Pairs), rep.MaxWeightErrorAfter)
			for _, v := range m.NoMirror {
				how := fmt.Sprintf("nearest source surface %.4g away", v.Distance)
				if v.Distance < 0 {
					how = "kept, nothing to copy from"
				}
				fmt.Fprintf(a.stdout, "  no mirror: mesh %d primitive %d vertex %d at (%.4g, %.4g, %.4g), %s\n",
					v.Mesh, v.Primitive, v.Vertex, v.Position[0], v.Position[1], v.Position[2], how)
			}
		} else if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%d skinned primitives, %d vertices, %d unnormalized, %d zero-weight, %d out-of-range joints, %d pruned, max weight error %.2e -> %.2e)\n",
				rep.Output, rep.SkinnedPrimitives, rep.SkinnedVertices, rep.FixedUnnormalized,
				rep.FixedZeroWeight, rep.FixedOutOfRangeJoint, rep.PrunedWeights,
				rep.MaxWeightErrorBefore, rep.MaxWeightErrorAfter)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

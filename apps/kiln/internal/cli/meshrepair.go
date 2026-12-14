package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshrepairCommand = &command{
	name:    "meshrepair",
	args:    "<input.glb>",
	summary: "Clean and repair GLB mesh geometry: weld vertices preserving UV seams, drop degenerate/duplicate triangles, compact unused vertices, fix invalid normals, and orient closed shells outward",
	define:  mrprDefine,
}

type mrprResult struct {
	result
	author.MeshRepairReport
}

func mrprDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshRepairOptions()
	var (
		outPath           string
		weld              float64
		preserveUVSeams   bool
		dropDegenerate    bool
		areaEps           float64
		dropDuplicateTris bool
		compactUnused     bool
		fixWinding        bool
		fixNormals        bool
		asJSON            bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.Float64Var(&weld, "weld", defaults.WeldEpsilon, "spatial vertex weld distance in `metres` (>= 0; 0 disables welding)")
	fs.BoolVar(&preserveUVSeams, "preserve-uv-seams", defaults.PreserveUVSeams, "preserve UV seams (UV distance > 1e-4) when welding coincident vertices")
	fs.BoolVar(&dropDegenerate, "drop-degenerate", defaults.DropDegenerate, "remove triangles with repeated vertex indices or area below -area-eps")
	fs.Float64Var(&areaEps, "area-eps", defaults.AreaEpsilon, "minimum triangle area in `m^2` kept by -drop-degenerate (>= 0)")
	fs.BoolVar(&dropDuplicateTris, "drop-duplicate-tris", defaults.DropDuplicateTris, "remove exact duplicate triangles sharing the same unordered vertex triple")
	fs.BoolVar(&compactUnused, "compact-unused", defaults.CompactUnused, "remove unreferenced orphan vertices and remap indices densely")
	fs.BoolVar(&fixWinding, "fix-winding", defaults.FixWinding, "flip closed connected components (0 boundary edges) with negative signed volume outward")
	fs.BoolVar(&fixNormals, "fix-normals", defaults.FixNormals, "replace NaN/Inf/near-zero normals (|n| < 1e-6) with incident smooth normals and normalize all normals")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("meshrepair takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshrepair needs -o <output.glb>")
		}
		if math.IsNaN(weld) || math.IsInf(weld, 0) || weld < 0 {
			return usagef("-weld must be finite and >= 0, got %v", weld)
		}
		if math.IsNaN(areaEps) || math.IsInf(areaEps, 0) || areaEps < 0 {
			return usagef("-area-eps must be finite and >= 0, got %v", areaEps)
		}

		opts := author.MeshRepairOptions{
			WeldEpsilon:       weld,
			PreserveUVSeams:   preserveUVSeams,
			DropDegenerate:    dropDegenerate,
			AreaEpsilon:       areaEps,
			DropDuplicateTris: dropDuplicateTris,
			CompactUnused:     compactUnused,
			FixWinding:        fixWinding,
			FixNormals:        fixNormals,
		}

		rep, err := author.RepairMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mrprResult{
			result:           result{Version: jsonVersion, Command: "meshrepair"},
			MeshRepairReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (verts %d->%d welded=%d unused=%d, tris %d->%d degen=%d dups=%d, fixed-normals=%d, flipped-components=%d)\n",
				rep.Output,
				rep.InputVertices, rep.OutputVertices, rep.WeldedVertices, rep.RemovedUnusedVerts,
				rep.InputTriangles, rep.OutputTriangles, rep.RemovedDegenerateTris, rep.RemovedDuplicateTris,
				rep.FixedNormals, rep.FlippedComponents)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

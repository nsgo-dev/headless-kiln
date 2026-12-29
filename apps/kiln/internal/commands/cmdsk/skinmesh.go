package cmdsk

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetannery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// skinmeshCommand converts a branching 3D edge/node graph into a smooth, watertight organic mesh and optional matching glTF armature.
var SkinmeshCommand = &clikit.Command{
	Name:    "skinmesh",
	Args:    "[spec.skin.yaml]",
	Summary: "Generate a watertight organic mesh and optional armature from a branching node/edge graph",
	Define:  defineSkinMesh,
}

type skinmeshResult struct {
	clikit.Result
	Input     string                     `json:"input,omitempty"`
	File      string                     `json:"file"`
	Bytes     int                        `json:"bytes"`
	Meshes    int                        `json:"meshes"`
	Materials int                        `json:"materials"`
	Stats     scenescatter.SkinMeshStats `json:"stats"`
}

func defineSkinMesh(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		edgesStr   string
		radius     float64
		resolution int
		blend      float64
		smooth     int
		subdivide  int
		color      string
		roughness  float64
		metallic   float64
		rig        bool
		root       string
		out        string
		asJSON     bool
	)
	fs.StringVar(&edgesStr, "edges", "", "inline edge graph `spec` as \"x,y,z[:r|rx,ry] -> x,y,z[:r|rx,ry]; ...\" (alternative to spec.skin.yaml)")
	fs.Float64Var(&radius, "radius", scenelod.DefaultSkinMeshRadius, "default node radius in `metres` for -edges endpoints that omit :r")
	fs.IntVar(&resolution, "resolution", scenelod.DefaultSkinMeshResolution, fmt.Sprintf("voxel extraction resolution `N` along the longest axis (%d-%d)", scenesculpt.SculptMinResolution, scenesculpt.SculptMaxResolution))
	fs.Float64Var(&blend, "blend", scenelod.DefaultSkinMeshBlend, "smooth-union blend `factor` relative to edge radius (>= 0; 0 for sharp union)")
	fs.IntVar(&smooth, "smooth", 0, "Taubin volume-preserving smoothing passes `N` (>= 0)")
	fs.IntVar(&subdivide, "subdivide", 0, fmt.Sprintf("Loop subdivision levels `N` (0-%d)", scenelod.MaxSkinMeshSubdivide))
	fs.StringVar(&color, "color", scenelod.DefaultSkinMeshColor, "material base sRGB `#rrggbb` color")
	fs.Float64Var(&roughness, "roughness", scenelod.DefaultSkinMeshRoughness, "material roughness `0..1`")
	fs.Float64Var(&metallic, "metallic", 0, "material metallic `0..1`")
	fs.BoolVar(&rig, "rig", false, "build a matching glTF armature from the node graph (BFS tree) and bind skin weights")
	fs.StringVar(&root, "root", "", "root node `id` for the -rig skeleton tree (defaults to node marked root, \"root\", or first node)")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 1 {
			return clikit.Usagef("skinmesh takes at most one spec YAML file, got %d arguments", len(args))
		}
		if out == "" {
			return clikit.Usagef("skinmesh needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

		var spec scenelod.SkinMeshSpec
		var inputPath string
		if len(args) == 1 {
			inputPath = args[0]
			data, err := os.ReadFile(inputPath)
			if err != nil {
				return err
			}
			spec, err = scenelod.ParseSkinMeshSpec(data)
			if err != nil {
				return err
			}
			if spec.Name == "" {
				base := filepath.Base(inputPath)
				spec.Name = strings.TrimSuffix(strings.TrimSuffix(base, ".yaml"), ".skin")
			}
		} else if !set["edges"] {
			return clikit.Usagef("skinmesh needs either a *.skin.yaml file or -edges \"x,y,z:r -> x,y,z:r; ...\"")
		}

		if set["edges"] {
			nodes, edges, err := scenelod.ParseSkinEdgesFlag(edgesStr, radius)
			if err != nil {
				return clikit.Usagef("-edges: %v", err)
			}
			spec.Nodes = nodes
			spec.Edges = edges
		}
		if set["resolution"] {
			spec.Resolution = resolution
		}
		if set["blend"] {
			v := blend
			spec.Blend = &v
		}
		if set["smooth"] {
			spec.Smooth = smooth
		}
		if set["subdivide"] {
			spec.Subdivide = subdivide
		}
		if set["color"] {
			if strings.TrimSpace(color) != "" {
				if _, err := scenesculpt.ParseSculptColor("-color", color); err != nil {
					return clikit.Usagef("%v", err)
				}
			}
			spec.Color = color
		}
		if set["roughness"] {
			v := roughness
			spec.Roughness = &v
		}
		if set["metallic"] {
			v := metallic
			spec.Metallic = &v
		}
		if set["rig"] {
			spec.Rig = rig
		}
		if set["root"] {
			spec.Root = root
		}

		builtScene, stats, err := scenetannery.BuildSkinMesh(spec)
		if err != nil {
			return err
		}

		glbBytes, report, err := sceneexportglb.ExportGLB(builtScene.Built, nil)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, glbBytes); err != nil {
			return err
		}

		doc := skinmeshResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "skinmesh",
				Diagnostics: []diag.Diagnostic{},
			},
			Input:     inputPath,
			File:      out,
			Bytes:     len(glbBytes),
			Meshes:    report.Meshes,
			Materials: report.Materials,
			Stats:     stats,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			if stats.Rigged {
				fmt.Fprintf(w, "generated rigged skinmesh (%d nodes, %d edges, %d verts, %d tris, %d joints, watertight=%v) -> %s (%d bytes)\n",
					stats.Nodes, stats.Edges, stats.Vertices, stats.Triangles, stats.Joints, stats.Watertight, out, len(glbBytes))
			} else {
				fmt.Fprintf(w, "generated skinmesh (%d nodes, %d edges, %d verts, %d tris, watertight=%v) -> %s (%d bytes)\n",
					stats.Nodes, stats.Edges, stats.Vertices, stats.Triangles, stats.Watertight, out, len(glbBytes))
			}
		})
	}
}

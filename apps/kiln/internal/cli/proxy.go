package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
)

var proxyCommand = &command{
	name:    "proxy",
	args:    "<model.glb|.gltf|.obj|.stl>",
	summary: "Bake multi-convex hull (V-HACD) or compound box/capsule physics colliders for concave meshes",
	define:  defineProxy,
}

type proxyCommandResult struct {
	result
	Input        string                       `json:"input"`
	Mode         author.ProxyMode             `json:"mode"`
	Output       string                       `json:"output,omitempty"`
	ManifestPath string                       `json:"manifestPath,omitempty"`
	HullCount    int                          `json:"hullCount"`
	Manifest     *author.PhysicsProxyManifest `json:"manifest,omitempty"`
}

func defineProxy(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		modeStr      string
		maxHulls     int
		maxHullVerts int
		concavity    float64
		resolution   int
		prefix       string
		manifestPath string
		outPath      string
		jsonOut      bool
	)
	fs.StringVar(&modeStr, "mode", string(author.ProxyModeVHACD), "collider decomposition `mode`: vhacd (recursive BSP/voxel-PCA convex hulls), boxes (compound oriented boxes) or capsules (compound capsules/spheres)")
	fs.IntVar(&maxHulls, "max-hulls", author.DefaultProxyMaxHulls, fmt.Sprintf("maximum number of compound colliders `N` (1-%d)", author.MaxProxyHulls))
	fs.IntVar(&maxHullVerts, "max-hull-verts", author.DefaultProxyMaxHullVerts, fmt.Sprintf("maximum vertices per convex hull `N` (%d-%d, 64 for PhysX/Jolt/Bullet compliance)", author.MinProxyHullVerts, author.MaxProxyHullVerts))
	fs.Float64Var(&concavity, "concavity", author.DefaultProxyConcavity, "stop splitting a part when `(hullVolume - voxelVolume) / hullVolume` drops below `threshold` (0-1)")
	fs.IntVar(&resolution, "resolution", author.DefaultProxyResolution, fmt.Sprintf("voxel grid resolution `N` along the longest bounding axis (%d-%d)", author.MinProxyResolution, author.MaxProxyResolution))
	fs.StringVar(&prefix, "prefix", author.DefaultProxyPrefix, "node name `prefix` for exported colliders (e.g. UCX -> UCX_<base>_00)")
	fs.StringVar(&manifestPath, "manifest", "", "optional output collider manifest JSON `file` (e.g. colliders.json)")
	fs.StringVar(&outPath, "o", "", "output multi-node collider `.glb` `file` (e.g. colliders.glb)")
	fs.BoolVar(&jsonOut, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("proxy takes one model file, got %d arguments", len(args))
		}
		mode, err := author.ParseProxyMode(modeStr)
		if err != nil {
			return usagef("-mode: %v", err)
		}
		if maxHulls < 1 || maxHulls > author.MaxProxyHulls {
			return usagef("-max-hulls must be between 1 and %d, got %d", author.MaxProxyHulls, maxHulls)
		}
		if maxHullVerts < author.MinProxyHullVerts || maxHullVerts > author.MaxProxyHullVerts {
			return usagef("-max-hull-verts must be between %d and %d, got %d", author.MinProxyHullVerts, author.MaxProxyHullVerts, maxHullVerts)
		}
		if math.IsNaN(concavity) || math.IsInf(concavity, 0) || concavity < 0 || concavity > 1 {
			return usagef("-concavity must be between 0 and 1, got %v", concavity)
		}
		if resolution < author.MinProxyResolution || resolution > author.MaxProxyResolution {
			return usagef("-resolution must be between %d and %d, got %d", author.MinProxyResolution, author.MaxProxyResolution, resolution)
		}
		if outPath != "" && !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return usagef("-o expects a .glb output path, got %q", outPath)
		}

		inPath := args[0]
		sc, ds, err := loadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		if ds == nil {
			ds = []diag.Diagnostic{}
		}
		rep := proxyCommandResult{
			result:       result{Version: jsonVersion, Command: "proxy", Diagnostics: ds},
			Input:        inPath,
			Mode:         mode,
			Output:       outPath,
			ManifestPath: manifestPath,
		}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.finishReport(jsonOut, &rep, &rep.result, nil)
		}

		manifest, err := author.BakePhysicsProxy(sc, author.ProxyOptions{
			Mode:         mode,
			MaxHulls:     maxHulls,
			MaxHullVerts: maxHullVerts,
			Concavity:    concavity,
			Resolution:   resolution,
			Prefix:       prefix,
			BaseName:     sceneBase(inPath),
		})
		if err != nil {
			return err
		}

		if outPath != "" {
			glb, err := author.EncodePhysicsProxyGLB(manifest)
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(outPath, glb); err != nil {
				return err
			}
		}

		if manifestPath != "" {
			data, err := json.MarshalIndent(manifest, "", "  ")
			if err != nil {
				return fmt.Errorf("encode proxy manifest json: %w", err)
			}
			data = append(data, '\n')
			if err := mediaexr.WriteFile(manifestPath, data); err != nil {
				return err
			}
		}

		rep.HullCount = manifest.HullCount
		rep.Manifest = manifest
		return a.finishReport(jsonOut, &rep, &rep.result, func(w io.Writer) {
			fmt.Fprintf(w, "proxy %s: %d collider(s), %d verts, %d tris, volume %.4g vs single hull %.4g (%.1f%% reduction)\n",
				manifest.Mode, manifest.HullCount, manifest.TotalVertices, manifest.TotalTriangles,
				manifest.TotalColliderVolume, manifest.SingleHullVolume, 100*manifest.ConcavityImprovementRatio)
			tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
			fmt.Fprintln(tw, "NAME\tKIND\tVERTS\tTRIS\tVOLUME\tCONCAVITY")
			for _, h := range manifest.Hulls {
				fmt.Fprintf(tw, "%s\t%s\t%d\t%d\t%.4g\t%.3f\n", h.Name, h.Kind, h.VertexCount, h.TriangleCount, h.Volume, h.Concavity)
			}
			_ = tw.Flush()
			if outPath != "" {
				fmt.Fprintf(w, "wrote %s\n", outPath)
			}
			if manifestPath != "" {
				fmt.Fprintf(w, "wrote %s\n", manifestPath)
			}
		})
	}
}

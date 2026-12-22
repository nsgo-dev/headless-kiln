package clirestored

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var hullCommand = &cliassemble2.Command{
	Name:    "hull",
	Args:    "<model.glb|.gltf|.obj|.stl>",
	Summary: "Generate tight low-poly physics collision hulls (convex, multi-box, box, oriented box, capsule, cylinder or sphere) with game-engine naming and manifest",
	Define:  defineHull,
}

type HullCommandResult struct {
	clicore.JSONResult
	Input        string `json:"input"`
	Output       string `json:"output,omitempty"`
	ManifestPath string `json:"manifestPath,omitempty"`
	Bytes        int    `json:"bytes,omitempty"`
	authormeshchest.PhysicsHullReport
}

func defineHull(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		modeStr      string
		resolution   int
		maxBoxes     int
		margin       float64
		perPart      bool
		name         string
		manifestPath string
		axisStr      string
		segments     int
		outPath      string
		jsonOut      bool
	)
	fs.StringVar(&modeStr, "mode", string(authormeshchest.PhysicsHullModeConvex), "collider `mode`: convex (exact 3D QuickHull), boxes (greedy-merged voxel multi-box decomposition), box (single AABB), obb (box along the principal axes, with its rotation in the manifest), capsule (tight dominant-axis capsule), cylinder (tight capped cylinder, named UCX_ as a convex mesh) or sphere (tight bounding sphere)")
	fs.IntVar(&resolution, "resolution", authormeshchest.DefaultPhysicsHullResolution, fmt.Sprintf("voxel grid resolution `N` along the longest axis for boxes mode (%d-%d)", authormeshchest.MinPhysicsHullResolution, authormeshchest.MaxPhysicsHullResolution))
	fs.IntVar(&maxBoxes, "max-boxes", authormeshchest.DefaultPhysicsHullMaxBoxes, fmt.Sprintf("maximum number of axis-aligned boxes `N` for boxes mode (1-%d)", authormeshchest.MaxPhysicsHullBoxes))
	fs.Float64Var(&margin, "margin", 0, "physics skin margin in `metres` (>= 0) inflating colliders outward")
	fs.BoolVar(&perPart, "per-part", false, "generate separate colliders per disconnected mesh part")
	fs.StringVar(&name, "name", authormeshchest.DefaultPhysicsHullName, "base `name` for exported glTF collider nodes (e.g. UCX_<name>_00, UBX_<name>_00, UCP_<name>_00, USP_<name>_00)")
	fs.StringVar(&axisStr, "axis", "auto", "`axis` of capsule and cylinder colliders: auto (the tightest of X, Y, Z and the principal axis), x, y or z")
	fs.IntVar(&segments, "segments", 0, fmt.Sprintf("radial `segments` of sphere, capsule and cylinder colliders (%d-%d; 0 keeps an icosphere for spheres and %d for capsules and cylinders)", authormeshchest.MinPhysicsHullSegments, authormeshchest.MaxPhysicsHullSegments, authormeshchest.DefaultPhysicsHullSegments))
	fs.StringVar(&manifestPath, "manifest", "", "optional output engine-ready collider manifest JSON `file` (e.g. colliders.json)")
	fs.StringVar(&outPath, "o", "", "output multi-node collider `.glb` `file` (default out/<name>-hull.glb)")
	fs.BoolVar(&jsonOut, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("hull takes one model file, got %d arguments", len(args))
		}
		mode, err := authormeshchest.ParsePhysicsHullMode(modeStr)
		if err != nil {
			return clicore.Usagef("-mode: %v", err)
		}
		if resolution < authormeshchest.MinPhysicsHullResolution || resolution > authormeshchest.MaxPhysicsHullResolution {
			return clicore.Usagef("-resolution must be between %d and %d, got %d", authormeshchest.MinPhysicsHullResolution, authormeshchest.MaxPhysicsHullResolution, resolution)
		}
		if maxBoxes < 1 || maxBoxes > authormeshchest.MaxPhysicsHullBoxes {
			return clicore.Usagef("-max-boxes must be between 1 and %d, got %d", authormeshchest.MaxPhysicsHullBoxes, maxBoxes)
		}
		if math.IsNaN(margin) || math.IsInf(margin, 0) || margin < 0 {
			return clicore.Usagef("-margin must be >= 0, got %v", margin)
		}
		axis, err := authormeshchest.ParsePhysicsHullAxis(axisStr)
		if err != nil {
			return clicore.Usagef("-axis: %v", err)
		}
		if axis != "auto" && mode != authormeshchest.PhysicsHullModeCapsule && mode != authormeshchest.PhysicsHullModeCylinder {
			return clicore.Usagef("-axis applies to -mode capsule or cylinder, not %s", mode)
		}
		if segments != 0 && (segments < authormeshchest.MinPhysicsHullSegments || segments > authormeshchest.MaxPhysicsHullSegments) {
			return clicore.Usagef("-segments must be between %d and %d, got %d", authormeshchest.MinPhysicsHullSegments, authormeshchest.MaxPhysicsHullSegments, segments)
		}
		if segments != 0 && mode != authormeshchest.PhysicsHullModeSphere && mode != authormeshchest.PhysicsHullModeCapsule && mode != authormeshchest.PhysicsHullModeCylinder {
			return clicore.Usagef("-segments applies to -mode sphere, capsule or cylinder, not %s", mode)
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if outPath == "" {
			outPath = filepath.Join("out", stem+"-hull.glb")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clicore.Usagef("-o expects a .glb output path, got %q", outPath)
		}

		sc, ds, err := climesh.LoadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		if ds == nil {
			ds = []diag.Diagnostic{}
		}
		rep := HullCommandResult{
			JSONResult:   clicore.JSONResult{Version: clicore.JsonVersion, Command: "hull", Diagnostics: ds},
			Input:        inPath,
			Output:       outPath,
			ManifestPath: manifestPath,
		}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.FinishReport(jsonOut, &rep, &rep.JSONResult, nil)
		}

		res, err := authormeshchest.GeneratePhysicsHull(sc, authormeshchest.PhysicsHullOptions{
			Mode:       mode,
			Resolution: resolution,
			MaxBoxes:   maxBoxes,
			Margin:     margin,
			PerPart:    perPart,
			Name:       name,
			Axis:       axis,
			Segments:   segments,
		})
		if err != nil {
			return err
		}

		glb, err := authormeshchest.EncodePhysicsHullGLB(res)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(outPath, glb); err != nil {
			return err
		}

		if manifestPath != "" {
			data, err := json.MarshalIndent(res.Report, "", "  ")
			if err != nil {
				return fmt.Errorf("encode hull manifest json: %w", err)
			}
			data = append(data, '\n')
			if err := os.MkdirAll(filepath.Dir(manifestPath), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(manifestPath, data); err != nil {
				return err
			}
		}

		rep.Bytes = len(glb)
		rep.PhysicsHullReport = res.Report
		return a.FinishReport(jsonOut, &rep, &rep.JSONResult, func(w io.Writer) {
			r := res.Report
			fmt.Fprintf(w, "hull %s: %d collider(s), %d input tris -> %d collider tris, volume %.4g, tightness %.3f\n",
				r.Mode, r.HullsCount, r.InputTriangles, r.ColliderTriangles, r.ColliderVolume, r.Tightness)
			tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
			fmt.Fprintln(tw, "NAME\tTYPE\tVERTS\tTRIS\tVOLUME")
			for _, h := range r.Hulls {
				fmt.Fprintf(tw, "%s\t%s\t%d\t%d\t%.4g\n", h.Name, h.Type, h.Vertices, h.Triangles, h.Volume)
			}
			_ = tw.Flush()
			fmt.Fprintf(w, "wrote %s (%d bytes)\n", outPath, len(glb))
			if manifestPath != "" {
				fmt.Fprintf(w, "wrote %s\n", manifestPath)
			}
		})
	}
}

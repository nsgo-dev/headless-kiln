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
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Write physics colliders for a model to a GLB of their own, without the model (convex, a convex decomposition, voxel or oriented boxes, capsules, or one box, capsule, cylinder or sphere), with game-engine names and a manifest; kiln collision writes them into the model",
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
		maxHulls     int
		maxHullVerts int
		concavity    float64
		prefix       string
		margin       float64
		perPart      bool
		name         string
		manifestPath string
		axisStr      string
		segments     int
		outPath      string
		jsonOut      bool
	)
	fs.StringVar(&modeStr, "mode", string(authormeshchest.PhysicsHullModeConvex), "collider `mode`: convex (exact 3D QuickHull), decompose (up to -max-hulls convex hulls that follow a concave mesh), boxes (greedy-merged voxel grid of axis-aligned boxes), oriented-boxes (up to -max-hulls boxes turned to fit the pieces of a concave mesh), capsules (up to -max-hulls capsules and spheres on those pieces), box (single AABB), obb (box along the principal axes, with its rotation in the manifest), capsule (tight dominant-axis capsule), cylinder (tight capped cylinder, named UCX_ as a convex mesh) or sphere (tight bounding sphere)")
	fs.IntVar(&resolution, "resolution", 0, fmt.Sprintf("voxel grid resolution `N` along the longest axis for boxes mode (%d-%d, default %d) and for decompose, oriented-boxes and capsules modes (%d-%d, default %d)", authormeshchest.MinPhysicsHullResolution, authormeshchest.MaxPhysicsHullResolution, authormeshchest.DefaultPhysicsHullResolution, authormeshchest.MinProxyResolution, authormeshchest.MaxProxyResolution, authormeshchest.DefaultProxyResolution))
	fs.IntVar(&maxHulls, "max-hulls", authormeshchest.DefaultProxyMaxHulls, fmt.Sprintf("maximum number of colliders `N` for decompose, oriented-boxes and capsules modes (1-%d), of each part with -per-part", authormeshchest.MaxProxyHulls))
	fs.IntVar(&maxHullVerts, "max-hull-verts", authormeshchest.DefaultProxyMaxHullVerts, fmt.Sprintf("maximum vertices `N` of each convex hull for decompose mode, and for convex mode, which keeps every vertex unless this is given (%d-%d; PhysX, Jolt and Bullet take 64); a reduced hull lies inside the exact one", authormeshchest.MinProxyHullVerts, authormeshchest.MaxProxyHullVerts))
	fs.Float64Var(&concavity, "concavity", authormeshchest.DefaultProxyConcavity, "`share` of a collider's volume that may lie outside the mesh before decompose, oriented-boxes and capsules modes split it further (0-1)")
	fs.IntVar(&maxBoxes, "max-boxes", authormeshchest.DefaultPhysicsHullMaxBoxes, fmt.Sprintf("maximum number of axis-aligned boxes `N` for boxes mode (1-%d)", authormeshchest.MaxPhysicsHullBoxes))
	fs.Float64Var(&margin, "margin", 0, "physics skin margin in `metres` (>= 0) inflating colliders outward")
	fs.BoolVar(&perPart, "per-part", false, "generate separate colliders per disconnected mesh part")
	fs.StringVar(&name, "name", authormeshchest.DefaultPhysicsHullName, "base `name` for exported glTF collider nodes (e.g. UCX_<name>_00, UBX_<name>_00, UCP_<name>_00, USP_<name>_00)")
	fs.StringVar(&prefix, "prefix", "", "`prefix` of every collider's node name instead of Unreal's UCX (convex), UBX (box), UCP (capsule) or USP (sphere)")
	fs.StringVar(&axisStr, "axis", "auto", "`axis` of capsule and cylinder colliders: auto (the tightest of X, Y, Z and the principal axis), x, y or z")
	fs.IntVar(&segments, "segments", 0, fmt.Sprintf("radial `segments` of sphere, capsule and cylinder colliders (%d-%d; 0 keeps an icosphere for spheres and %d for capsules and cylinders)", authormeshchest.MinPhysicsHullSegments, authormeshchest.MaxPhysicsHullSegments, authormeshchest.DefaultPhysicsHullSegments))
	fs.StringVar(&manifestPath, "manifest", "", "optional output engine-ready collider manifest JSON `file` (e.g. colliders.json)")
	fs.StringVar(&outPath, "o", "", "output .glb `file`, one node per collider and nothing of the model (default out/<name>-hull.glb)")
	fs.BoolVar(&jsonOut, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("hull takes one model file, got %d arguments", len(args))
		}
		mode, err := authormeshchest.ParsePhysicsHullMode(modeStr)
		if err != nil {
			return clicore.Usagef("-mode: %v", err)
		}
		if lo, hi, _ := authormeshchest.PhysicsHullResolutions(mode); clicore.FlagSet(fs, "resolution") && (resolution < lo || resolution > hi) {
			return clicore.Usagef("-resolution must be between %d and %d for -mode %s, got %d", lo, hi, mode, resolution)
		}
		if maxHulls < 1 || maxHulls > authormeshchest.MaxProxyHulls {
			return clicore.Usagef("-max-hulls must be between 1 and %d, got %d", authormeshchest.MaxProxyHulls, maxHulls)
		}
		if maxHullVerts < authormeshchest.MinProxyHullVerts || maxHullVerts > authormeshchest.MaxProxyHullVerts {
			return clicore.Usagef("-max-hull-verts must be between %d and %d, got %d", authormeshchest.MinProxyHullVerts, authormeshchest.MaxProxyHullVerts, maxHullVerts)
		}
		if math.IsNaN(concavity) || concavity < 0 || concavity > 1 {
			return clicore.Usagef("-concavity must be between 0 and 1, got %v", concavity)
		}
		splits := mode == authormeshchest.PhysicsHullModeDecompose || mode == authormeshchest.PhysicsHullModeOrientedBoxes || mode == authormeshchest.PhysicsHullModeCapsules
		for _, name := range []string{"max-hulls", "concavity"} {
			if !splits && clicore.FlagSet(fs, name) {
				return clicore.Usagef("-%s applies to -mode decompose, oriented-boxes or capsules, not %s", name, mode)
			}
		}
		if mode != authormeshchest.PhysicsHullModeDecompose && mode != authormeshchest.PhysicsHullModeConvex && clicore.FlagSet(fs, "max-hull-verts") {
			return clicore.Usagef("-max-hull-verts applies to -mode decompose or convex, not %s", mode)
		}
		if mode == authormeshchest.PhysicsHullModeConvex && !clicore.FlagSet(fs, "max-hull-verts") {
			maxHullVerts = 0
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
			Mode:         mode,
			MaxHulls:     maxHulls,
			MaxHullVerts: maxHullVerts,
			Concavity:    concavity,
			Prefix:       prefix,
			Resolution:   resolution,
			MaxBoxes:     maxBoxes,
			Margin:       margin,
			PerPart:      perPart,
			Name:         name,
			Axis:         axis,
			Segments:     segments,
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
		rep.Diagnostics = append(rep.Diagnostics, hullTooDense(res.Report, outPath)...)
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

// hullEngineMaxVerts is the most vertices the game engines take in one convex hull: PhysX stops at 255 and Jolt at 256.
const hullEngineMaxVerts = 255

// hullTooDense warns when convex colliders of r have more vertices than hullEngineMaxVerts, naming the densest.
func hullTooDense(r authormeshchest.PhysicsHullReport, file string) []diag.Diagnostic {
	n, worst := 0, -1
	for i, h := range r.Hulls {
		if h.Type != string(authormeshchest.PhysicsHullModeConvex) || h.Vertices <= hullEngineMaxVerts {
			continue
		}
		n++
		if worst < 0 || h.Vertices > r.Hulls[worst].Vertices {
			worst = i
		}
	}
	if n == 0 {
		return nil
	}
	h := r.Hulls[worst]
	msg := fmt.Sprintf("the convex collider has %d vertices", h.Vertices)
	if n > 1 {
		msg = fmt.Sprintf("%d convex colliders have more than %d vertices, up to %d", n, hullEngineMaxVerts, h.Vertices)
	}
	return []diag.Diagnostic{{
		Severity: diag.Warning, Code: diag.CodeColliderTooDense, Stage: diag.StageMesh, File: file, Object: h.Name,
		Message: msg + "; PhysX, Jolt and Bullet take 64 to 255 in one hull and reject or cut down a larger one",
		Fix:     fmt.Sprintf("add -max-hull-verts %d, or for a concave model use -mode decompose, whose hulls have at most %d", authormeshchest.DefaultProxyMaxHullVerts, authormeshchest.DefaultProxyMaxHullVerts),
	}}
}

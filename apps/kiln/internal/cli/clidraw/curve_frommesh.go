package clidraw

import (
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterraingen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"go.yaml.in/yaml/v3"
)

// curveFromMesh holds the kiln curve flags of Blender's Convert Mesh to Curve: chaining a mesh's edges into curves and sweeping the profile along each.
type curveFromMesh struct {
	path       string
	edges      string
	angle      float64
	saveCurves string
}

var curveFromMeshFlags = []string{"from-mesh", "from-mesh-edges", "from-mesh-angle", "save-curves"}

func defineCurveFromMesh(fs *flag.FlagSet) *curveFromMesh {
	fm := &curveFromMesh{}
	fs.StringVar(&fm.path, "from-mesh", "", "sweep the profile along chains of edges of a `model` ("+clicore.ModelArgExts+") or scene instead of -points; each chain splits at junctions and becomes its own open or closed curve, polyline unless -spline is given")
	fs.StringVar(&fm.edges, "from-mesh-edges", scenescatter.MeshCurveEdgesBoundary, "edges to chain with -from-mesh, by `mode`: boundary (open rims) or sharp (rims plus creases of at least -from-mesh-angle)")
	fs.Float64Var(&fm.angle, "from-mesh-angle", scenescatter.DefaultMeshCurveSharpAngle, "crease angle in `degrees` for -from-mesh-edges sharp")
	fs.StringVar(&fm.saveCurves, "save-curves", "", "also write each chained path as a curve YAML into `dir` (with -from-mesh)")
	return fm
}

type CurveFromMeshResult struct {
	clicore.JSONResult
	Input     string                       `json:"input,omitempty"`
	Mesh      string                       `json:"mesh"`
	File      string                       `json:"file,omitempty"`
	Bytes     int                          `json:"bytes,omitempty"`
	Meshes    int                          `json:"meshes,omitempty"`
	Materials int                          `json:"materials,omitempty"`
	Stats     scenescatter.CurveMeshStats  `json:"stats"`
	FromMesh  scenescatter.MeshCurveReport `json:"fromMesh"`
	Curves    []string                     `json:"curves,omitempty"`
}

// run converts the mesh edges into curves swept with spec, whose points and closure each path replaces.
// It reports whether -from-mesh was given, and so whether it handled the command.
func (fm *curveFromMesh) Run(a *cliassemble2.App, set map[string]bool, spec scenescatter.CurveMeshSpec, inputPath, out string, asJSON bool) (bool, error) {
	if fm.path == "" {
		for _, f := range curveFromMeshFlags[1:] {
			if set[f] {
				return true, clicore.Usagef("-%s requires -from-mesh <model>", f)
			}
		}
		return false, nil
	}
	return true, fm.convert(a, set, spec, inputPath, out, asJSON)
}

func (fm *curveFromMesh) convert(a *cliassemble2.App, set map[string]bool, spec scenescatter.CurveMeshSpec, inputPath, out string, asJSON bool) error {
	for _, f := range []string{"points", "closed", "deform"} {
		if set[f] {
			return clicore.Usagef("-%s cannot be combined with -from-mesh, which takes points and closure from the mesh edges", f)
		}
	}
	if math.IsNaN(fm.angle) || fm.angle < 0 || fm.angle > 180 {
		return clicore.Usagef("-from-mesh-angle must be in [0, 180], got %v", fm.angle)
	}
	if set["from-mesh-angle"] && fm.edges != scenescatter.MeshCurveEdgesSharp {
		return clicore.Usagef("-from-mesh-angle requires -from-mesh-edges sharp")
	}
	if fm.edges != scenescatter.MeshCurveEdgesBoundary && fm.edges != scenescatter.MeshCurveEdgesSharp {
		return clicore.Usagef("-from-mesh-edges must be boundary or sharp, got %q", fm.edges)
	}
	if spec.Name == "" {
		spec.Name = meshFileStem(fm.path)
	}

	doc := CurveFromMeshResult{
		JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "curve", Diagnostics: []diag.Diagnostic{}},
		Input:      inputPath,
		Mesh:       fm.path,
	}
	sc, ds, err := climesh.LoadMeshInput(fm.path)
	if err != nil && sc == nil {
		return err
	}
	doc.Diagnostics = append(doc.Diagnostics, ds...)
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
	rep, err := sceneterraingen.MeshEdgeCurvePaths(sc, scenescatter.MeshCurveOptions{Edges: fm.edges, SharpAngleDeg: fm.angle})
	if err != nil {
		return err
	}
	doc.FromMesh = rep
	if len(rep.Paths) == 0 {
		return fmt.Errorf("curve: %s has no %s edges to convert into curves", fm.path, fm.edges)
	}
	built, stats, err := sceneterraingen.BuildCurvesFromMeshPaths(spec, rep.Paths)
	if err != nil {
		return err
	}
	doc.Stats = stats
	glbBytes, report, err := sceneexportglb.ExportGLB(built.Built, nil)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	if err := mediaexr.WriteFile(out, glbBytes); err != nil {
		return err
	}
	doc.File, doc.Bytes, doc.Meshes, doc.Materials = out, len(glbBytes), report.Meshes, report.Materials

	if fm.saveCurves != "" {
		if err := os.MkdirAll(fm.saveCurves, 0o755); err != nil {
			return err
		}
		for _, ps := range scenescatter.MeshCurvePathSpecs(spec, rep.Paths) {
			data, err := yaml.Marshal(ps)
			if err != nil {
				return err
			}
			p := filepath.Join(fm.saveCurves, ps.Name+".curve.yaml")
			if err := mediaexr.WriteFile(p, data); err != nil {
				return err
			}
			doc.Curves = append(doc.Curves, p)
		}
	}
	return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
		fmt.Fprintf(w, "converted %d %s edges of %s into %d curves (%d open, %d closed, %d junctions; %d verts, %d tris, len %.3f m) -> %s (%d bytes)\n",
			rep.Selected, rep.Edges, filepath.Base(fm.path), len(rep.Paths), rep.Open, rep.Closed, rep.Junctions,
			stats.Vertices, stats.Triangles, stats.ArcLength, out, len(glbBytes))
	})
}

func meshFileStem(p string) string {
	if !clicore.IsMeshModel(p) {
		return clicore.SceneBase(p)
	}
	base := filepath.Base(p)
	return base[:len(base)-len(filepath.Ext(base))]
}

package cadcompile

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshrepair"
)

// buildMesh reads a mesh part's file through the compiler's loader, in the document's units and at the file's own coordinates, repairs it when the part asks, and refuses a surface that is not a closed, outward manifold, which the booleans and the solid exporters need. It returns nil after reporting why.
func (c *compiler) buildMesh(pd cadcore.PartDecl, obj string) *cadcore.PolyMesh {
	if pd.File == "" {
		c.err(diag.CodeSchema, pd.Span, "file", obj, "a mesh part needs file", "set file to a .stl, .obj, .glb or .gltf path relative to this file")
		return nil
	}
	if c.opts.LoadMesh == nil {
		c.err(diag.CodeCADGeometry, pd.Span, "file", obj, "mesh parts cannot be loaded here", "")
		return nil
	}
	path := pd.File
	if !filepath.IsAbs(path) && !strings.HasPrefix(path, "/") {
		path = filepath.Join(filepath.Dir(c.doc.File), path)
	}
	verts, tris, err := c.opts.LoadMesh(path)
	if err != nil {
		code := diag.CodeCADGeometry
		if errors.Is(err, fs.ErrNotExist) {
			code = diag.CodeMissingAsset
		}
		c.err(code, pd.Span, "file", obj, fmt.Sprintf("mesh %s: %v", pd.File, err), "")
		return nil
	}
	var rep meshrepair.Report
	if pd.Repair {
		lo, hi := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
		for _, v := range verts {
			for k := range 3 {
				lo[k], hi[k] = min(lo[k], v[k]), max(hi[k], v[k])
			}
		}
		res := meshrepair.Repair(verts, tris, meshrepair.Tolerance(cadcore.Vec3{X: hi[0] - lo[0], Y: hi[1] - lo[1], Z: hi[2] - lo[2]}.Len()))
		verts, rep = res.Verts, res.Report
		tris = tris[:0]
		for _, t := range res.Tris {
			tris = append(tris, t.V)
		}
	}
	scale, _ := cadcore.UnitScale(c.doc.Units)
	m := cadcore.NewPolyMesh()
	for _, v := range verts {
		m.AddVert(cadcore.Vec3{X: v[0] / scale, Y: v[1] / scale, Z: v[2] / scale})
	}
	for _, t := range tris {
		m.AddFace([]int{int(t[0]), int(t[1]), int(t[2])}, "", false)
	}
	topo := m.CheckTopology()
	if topo.Watertight && topo.NonManifoldEdges == 0 && topo.OrientationErrors == 0 && topo.Volume > 0 {
		return m
	}
	msg := fmt.Sprintf("mesh %s is not a closed outward solid: %d open, %d non-manifold and %d misoriented edges, volume %.6g", pd.File, topo.BoundaryEdges, topo.NonManifoldEdges, topo.OrientationErrors, topo.Volume)
	fix := "add repair: true to weld, orient and close it"
	if pd.Repair {
		msg += fmt.Sprintf(" after repair (%d holes filled)", rep.HolesFilled)
		fix = "repair cannot split edges shared by more than two faces or close a flat sheet; fix the model in a modelling tool"
	}
	c.err(diag.CodeCADNonManifold, pd.Span, "file", obj, msg, fix)
	return nil
}

package authorglb

import (
	"context"
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcompile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenefactory"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenestable"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenesubway"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetopology"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevetclinic"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneworldmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewrinkle"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/glassdepth"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneclinic"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

const contactTol = 1e-4

// SpatialPart is one object's mesh prepared for spatial queries.
type SpatialPart struct {
	ID   string
	Poly *cadcore.PolyMesh
	Mesh *cadcore.SpatialMesh
}

// SpatialLocator places a finding about object, near world point at, in its file.
type SpatialLocator func(object string, at cadcore.Vec3) (field string, line, col int)

// SpatialOptions configures clearance and wall-thickness checks.
type SpatialOptions struct {
	MinClearance   float64
	MinWall        float64
	ClearanceLimit string
	WallLimit      string
	Units          string
}

func toPolyMesh(m sceneworldmesh.WorldMesh) *cadcore.PolyMesh {
	p := cadcore.NewPolyMesh()
	p.Verts = make([]cadcore.Vec3, len(m.Verts))
	for i, v := range m.Verts {
		p.Verts[i] = cadcore.Vec3{X: v[0], Y: v[1], Z: v[2]}
	}
	p.Faces = make([]cadcore.Face, len(m.Tris))
	for i, t := range m.Tris {
		p.Faces[i] = cadcore.Face{Verts: []int{int(t[0]), int(t[1]), int(t[2])}}
	}
	return p
}

// SpatialParts prepares every visible object that draws triangles, in draw order.
func SpatialParts(sc *sceneclothedit1.Scene) []SpatialPart {
	meshes := sceneclothedit3.WorldMeshes(sc)
	out := make([]SpatialPart, len(meshes))
	for i, m := range meshes {
		p := toPolyMesh(m)
		out[i] = SpatialPart{ID: m.Object, Poly: p, Mesh: cadcore.NewSpatialMesh(p)}
	}
	return out
}

// SpatialFindings turns clearance and wall thresholds into error diagnostics.
func SpatialFindings(file string, parts []SpatialPart, loc SpatialLocator, opts SpatialOptions) []diag.Diagnostic {
	if opts.MinClearance <= 0 && opts.MinWall <= 0 {
		return nil
	}
	var ds []diag.Diagnostic
	add := func(code, object string, at cadcore.Vec3, msg, fix string) {
		d := diag.Diagnostic{Severity: diag.Error, Code: code, Stage: diag.StageScene, File: file, Object: object, Message: msg, Fix: fix}
		if loc != nil {
			d.Field, d.Line, d.Column = loc(object, at)
		}
		ds = append(ds, d)
	}
	u := opts.Units
	length := func(v float64) string { return cadcore.FormatLength(v, u) }
	point := func(p cadcore.Vec3) string { return cadcore.FormatPoint(p, u) }
	unitsName := func(units string) string {
		name, _ := cadcore.CanonicalUnits(units)
		return name
	}
	clearanceLimit, wallLimit := opts.ClearanceLimit, opts.WallLimit
	if clearanceLimit == "" {
		clearanceLimit = "-min-clearance " + length(opts.MinClearance)
	}
	if wallLimit == "" {
		wallLimit = "-min-wall " + length(opts.MinWall)
	}
	if opts.MinClearance > 0 {
		for i := range parts {
			for j := i + 1; j < len(parts); j++ {
				q := cadcore.QueryPair(parts[i].Mesh, parts[j].Mesh, contactTol, opts.MinClearance)
				switch {
				case q.State == cadcore.ContactIntersecting:
					msg := fmt.Sprintf("%q and %q intersect", parts[i].ID, parts[j].ID)
					fix := fmt.Sprintf("move %q out of %q to leave at least %s between them, or join them into one part", parts[j].ID, parts[i].ID, length(opts.MinClearance))
					if q.Penetration > 0 {
						msg += fmt.Sprintf(": a vertex lies %s deep", length(q.Penetration))
						fix = fmt.Sprintf("move %q out of %q by at least %s to leave %s between them, or join them into one part", parts[j].ID, parts[i].ID, length(q.Penetration+opts.MinClearance), length(opts.MinClearance))
					}
					add(diag.CodePartsIntersect, parts[j].ID, q.PointB, msg, fix)
				case q.State == cadcore.ContactNearGap && q.Clearance < opts.MinClearance:
					away := q.PointB.Sub(q.PointA).Norm().Scale(opts.MinClearance - q.Clearance)
					add(diag.CodeClearanceTooSmall, parts[j].ID, q.PointB,
						fmt.Sprintf("%q is %s from %q at %s, under %s", parts[j].ID, length(q.Clearance), parts[i].ID, point(q.PointB), clearanceLimit),
						fmt.Sprintf("move %q by %s %s, away from %q, or bring them into contact", parts[j].ID, point(away), unitsName(u), parts[i].ID))
				}
			}
		}
	}
	if opts.MinWall > 0 {
		for _, p := range parts {
			r := p.Mesh.WallThickness(opts.MinWall)
			if r.Samples == 0 || r.Min >= opts.MinWall {
				continue
			}
			add(diag.CodeWallTooThin, p.ID, r.MinAt,
				fmt.Sprintf("%q has a wall %s thick at %s in %d of %d samples, under %s", p.ID, length(r.Min), point(r.MinAt), r.Thin, r.Samples, wallLimit),
				fmt.Sprintf("thicken %q there to at least %s", p.ID, length(opts.MinWall)))
		}
	}
	return ds
}

// CADExportLeakDiagnostic reports a part that compiled watertight but is not once exported.
func CADExportLeakDiagnostic(inPath string, p cadcompile.CompiledPart, topo map[string]scenetopology.TopologyInfo) (diag.Diagnostic, bool) {
	t, ok := topo[p.Name]
	if !ok || t.Watertight || !p.Topology.Watertight {
		return diag.Diagnostic{}, false
	}
	return diag.Diagnostic{
		Severity: diag.Error,
		Code:     diag.CodeCADNonManifold,
		Stage:    diag.StageCAD,
		File:     inPath,
		Line:     p.Span.Line,
		Column:   p.Span.Col,
		Object:   p.Name,
		Message: fmt.Sprintf("part %q is not watertight once exported (boundary=%d, nonManifold=%d): vertices closer than 0.01 mm merge in the exported mesh",
			p.Name, t.BoundaryEdges, t.NonManifoldEdges),
		Fix: "remove features thinner than 0.01 mm, or check the units",
	}, true
}

// CADBuildFindings reports export watertightness leaks and craftsmanship critique for a compiled CAD assembly.
func CADBuildFindings(path string, sc *sceneclothedit1.Scene, asm *cadcompile.CompiledAssembly) []diag.Diagnostic {
	topo := sceneclothedit2.AnalyzeTopology(sc)
	var ds []diag.Diagnostic
	for _, p := range asm.Parts {
		if d, ok := CADExportLeakDiagnostic(path, p, topo); ok {
			ds = append(ds, d)
		}
	}
	// A game or render model is parts set into one another; kiln cad -critique still warns of every overlap.
	opts := cadcore.CraftsmanshipOptions{Units: asm.Units, Seated: true}
	return append(ds, cadcore.CritiqueDiagnostics(path, cadcompile.AnalyzeCraftsmanship(asm, opts), opts)...)
}

// CompiledSculpt holds an extracted sculpt surface and metadata for diagnostics.
type CompiledSculpt struct {
	Scene      *sceneclothedit1.Scene
	Field      *sceneclothedit2.SculptField
	Raw        []byte
	Shells     []scenesculpt.SculptShellInfo
	Extraction scenesculpt.SculptExtraction
	Shapes     []*scenestable.SculptShapeField
}

// SculptBuildFindings returns ds with what kiln sculpt reports on the field and its surface:
// thin features, colour blends, groups, detail layers, shells, sharp edges, paint, skin, shapes and ownership.
func SculptBuildFindings(ctx context.Context, path string, cs *CompiledSculpt, ds []diag.Diagnostic) ([]diag.Diagnostic, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return ds, err
	}
	f, raw := cs.Field, cs.Raw
	ds = append(ds, sceneclothedit2.SculptThinDiagnostics(path, raw, f)...)
	ds = append(ds, sceneclothedit2.SculptColorBlendDiagnostics(path, raw, f)...)
	ds = append(ds, sceneclothedit2.SculptGroupDiagnostics(path, raw, f)...)
	ds = append(ds, sceneclothedit2.SculptNoteDiagnostics(path, raw, f)...)
	ds = append(ds, sceneclothedit2.LoweredDiagnostics(path, raw, f)...)
	ds = append(ds, scenevetclinic.SculptDetailDiagnostics(path, raw, f)...)
	ds = append(ds, formspec.AngleUnits(path, raw, "sculpt")...)
	ds = append(ds, scenesculpt.SculptShellDiagnostics(path, raw, cs.Shells)...)
	ds = append(ds, scenefactory.SculptSharpDiagnostics(path, raw, f, cs.Extraction)...)
	toWorld := math3d.Mat4Identity()
	paint, err := sceneclinic.PaintSculptCtx(ctx, cs.Scene, f, toWorld, true)
	if err != nil {
		return ds, err
	}
	sceneclinic.NameSculptMaterials(cs.Scene, paint)
	glassdepth.Apply(cs.Scene.Built)
	paint.Textured = true
	ds = append(ds, scenesculpt.SculptPaintDiagnostics(path, raw, paint)...)
	if f.HasBones() {
		if _, err := scenesubway.SkinSculptCtx(ctx, cs.Scene, f, toWorld); err != nil {
			return ds, err
		}
		for _, d := range scenesubway.SkinCheckDiagnostics(cs.Scene) {
			d.File = path
			ds = append(ds, d)
		}
	}
	morphs, shapes, err := authorbuild.SculptShapeFindings(ctx, path, raw, cs.Scene, f, cs.Shapes)
	if err != nil {
		return ds, err
	}
	ds = append(ds, shapes...)
	own, err := scenewrinkle.AnalyzeSculptOwnersCtx(ctx, cs.Scene, f, toWorld, raw)
	if err != nil {
		return ds, err
	}
	if err := authorbuild.UseSculptShapes(ctx, own, cs.Scene, f, cs.Shapes, morphs, toWorld); err != nil {
		return ds, err
	}
	return own.Diagnostics(path, raw, f, ds), nil
}

// NameModelNodes attributes the drawables of an imported model to their named child nodes.
func NameModelNodes(sc *sceneclothedit1.Scene) {
	for _, d := range sc.Built.Drawables {
		if d == nil || d.Node == nil || d.Node.Name == "" {
			continue
		}
		if d.Node.Name != "main" {
			d.Object = d.Node.Name
			if sc.Built.Objects == nil {
				sc.Built.Objects = map[string]*scene3d.Node{}
			}
			if _, exists := sc.Built.Objects[d.Node.Name]; !exists {
				sc.Built.Objects[d.Node.Name] = d.Node
			}
		}
	}
}

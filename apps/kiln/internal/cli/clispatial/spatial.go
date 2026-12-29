package clispatial

import (
	"context"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcompile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneworldmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
)

// contactTol is the surface distance at or under which two parts touch, as kiln cad classifies them.
const contactTol = 1e-4

// spatialFlags are the geometric queries kiln inspect and kiln check run on the built model at the pose being inspected.
type SpatialFlags struct {
	Contacts     bool    `json:"-" yaml:"-" xml:"-"`
	NearGap      float64 `json:"-" yaml:"-" xml:"-"`
	section      string
	SectionSVG   string
	Thickness    bool    `json:"-" yaml:"-" xml:"-"`
	MinWall      float64 `json:"-" yaml:"-" xml:"-"`
	MinClearance float64
	// wallLimit and clearanceLimit name where minWall and minClearance came from in messages; empty names the flag.
	wallLimit, clearanceLimit string
	// units are the file's units, which messages give lengths in; empty is metres.
	Units string `json:"-" yaml:"-" xml:"-"`
	// vars are the -param and -seed values of a model file.
	Vars clicore.ModelVars `json:"-" yaml:"-" xml:"-"`
	// palette is kiln check's -palette file.
	Palette string `json:"-" yaml:"-" xml:"-"`
}

// lengthFlag is a length flag in metres that also takes a unit after the number, as 0.8mm.
type lengthFlag float64

func (l *lengthFlag) String() string {
	if l == nil {
		return "0"
	}
	return Num(float64(*l))
}

func (l *lengthFlag) Set(s string) error {
	v, err := cadcore.ParseLength(s)
	if err != nil {
		return err
	}
	*l = lengthFlag(v)
	return nil
}

// lengthVar defines a length flag on p with its value as the default.
func lengthVar(fs *flag.FlagSet, p *float64, name, usage string) {
	fs.Var((*lengthFlag)(p), name, usage)
}

func (f *SpatialFlags) DefineInspect(fs *flag.FlagSet) {
	fs.BoolVar(&f.Contacts, "contacts", false, "classify every pair of objects as INTERSECTING, CONTACT (within 0.0001 m), NEAR_GAP (within -near-gap) or DISJOINT, with the exact clearance between their meshes and the nearest points")
	f.NearGap = 0.002
	lengthVar(fs, &f.NearGap, "near-gap", "largest clearance -contacts reports as NEAR_GAP, a `length` in metres or with a unit such as 2mm")
	fs.StringVar(&f.section, "section", "", "cut the model with the axis-aligned plane `axis=value` (for example y=0.2) and report its closed loops with their area, perimeter and bounds")
	fs.StringVar(&f.SectionSVG, "section-svg", "", "also draw the -section loops to an SVG `file`")
	fs.BoolVar(&f.Thickness, "thickness", false, "measure each object's wall thickness by inward ray casts from its surface: minimum, 5th percentile and median")
	lengthVar(fs, &f.MinWall, "min-wall", "count each object's wall thickness samples thinner than `length`, in metres or with a unit such as 0.8mm; implies -thickness")
	fs.Var(&f.Vars.Params, "param", clicore.ParamUsage)
	fs.Var(&f.Vars.Seed, "seed", clicore.SeedUsage)
	fs.BoolVar(&f.Vars.NoCache, "no-cache", false, clicore.NoCacheUsage)
}

func (f *SpatialFlags) DefineCheck(fs *flag.FlagSet) {
	lengthVar(fs, &f.MinClearance, "min-clearance", "fail on objects whose meshes intersect, or are closer than `length` without touching, in metres or with a unit such as 0.5mm")
	lengthVar(fs, &f.MinWall, "min-wall", "fail on objects with a wall thinner than `length`, in metres or with a unit such as 0.8mm, measured by inward ray casts")
	fs.Var(&f.Vars.Params, "param", clicore.ParamUsage)
	fs.Var(&f.Vars.Seed, "seed", clicore.SeedUsage)
	fs.BoolVar(&f.Vars.NoCache, "no-cache", false, clicore.NoCacheUsage)
	fs.StringVar(&f.Palette, "palette", "", "fail on colours a *.cad.yaml, *.sculpt.yaml or *.assembly.yaml writes that are not in this .hex `file`, in place of the file's own palette key")
}

// validate checks the values and parses -section.
func (f *SpatialFlags) Validate() (SectionPlane, error) {
	for _, v := range []struct {
		name string
		v    float64
	}{{"-near-gap", f.NearGap}, {"-min-wall", f.MinWall}, {"-min-clearance", f.MinClearance}} {
		if math.IsNaN(v.v) || math.IsInf(v.v, 0) || v.v < 0 {
			return SectionPlane{}, clicore.Usagef("%s must be a non-negative number of metres, got %v", v.name, v.v)
		}
	}
	if f.MinWall > 0 {
		f.Thickness = true
	}
	if f.SectionSVG != "" && f.section == "" {
		return SectionPlane{}, clicore.Usagef("-section-svg needs -section, the plane to draw")
	}
	return parseSectionPlane(f.section)
}

func (f *SpatialFlags) Any() bool {
	return f.Contacts || f.section != "" || f.Thickness || f.MinClearance > 0
}

// sectionPlane is a parsed -section: the plane axis = coord.
type SectionPlane struct {
	Axis  string `json:"-" yaml:"-" xml:"-"`
	coord float64
}

func parseSectionPlane(s string) (SectionPlane, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return SectionPlane{}, nil
	}
	axis, val, ok := strings.Cut(s, "=")
	axis = strings.ToLower(strings.TrimSpace(axis))
	v, err := strconv.ParseFloat(strings.TrimSpace(val), 64)
	if !ok || (axis != "x" && axis != "y" && axis != "z") || err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return SectionPlane{}, clicore.Usagef("-section expects axis=value with axis x, y or z, got %q", s)
	}
	return SectionPlane{Axis: axis, coord: v}, nil
}

// spatialPart is one object's mesh prepared for spatial queries.
type spatialPart struct {
	id   string
	poly *cadcore.PolyMesh
	mesh *cadcore.SpatialMesh
}

func ToPolyMesh(m sceneworldmesh.WorldMesh) *cadcore.PolyMesh {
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

// spatialParts prepares every visible object that draws triangles, in the order the scene draws them.
func SpatialParts(sc *sceneclothedit1.Scene) []spatialPart {
	meshes := sceneclothedit3.WorldMeshes(sc)
	out := make([]spatialPart, len(meshes))
	for i, m := range meshes {
		p := ToPolyMesh(m)
		out[i] = spatialPart{id: m.Object, poly: p, mesh: cadcore.NewSpatialMesh(p)}
	}
	return out
}

// r6 rounds a spatial length to the micrometre, enough for fits and walls of small parts.
func R6(v float64) float64 {
	r := math.Round(v*1e6) / 1e6
	if r == 0 {
		return 0
	}
	return r
}

// sig6 rounds an area to 6 significant digits, so square millimetres of a small part keep their precision.
func Sig6(v float64) float64 {
	r, _ := strconv.ParseFloat(strconv.FormatFloat(v, 'g', 6, 64), 64)
	if r == 0 {
		return 0
	}
	return r
}

func V6(v cadcore.Vec3) scenecore2.Vec { return scenecore2.Vec{R6(v.X), R6(v.Y), R6(v.Z)} }

// measureObjects measures the exact closest distance between the surfaces of object a and object b, each with every object under it; an object that draws nothing measures from its pivot.
func MeasureObjects(sc *sceneclothedit1.Scene, a, b string) (*scenecore5.MeasureResult, error) {
	ma, pa, err := sceneclothedit3.SubtreeMesh(sc, a)
	if err != nil {
		return nil, err
	}
	mb, pb, err := sceneclothedit3.SubtreeMesh(sc, b)
	if err != nil {
		return nil, err
	}
	centre := func(m sceneworldmesh.WorldMesh, pivot scenecore2.Vec) cadcore.Vec3 {
		if len(m.Tris) == 0 {
			return cadcore.Vec3{X: pivot[0], Y: pivot[1], Z: pivot[2]}
		}
		box := cadcore.EmptyBBox()
		for _, v := range m.Verts {
			box.Expand(cadcore.Vec3{X: v[0], Y: v[1], Z: v[2]})
		}
		return box.Center()
	}
	ca, cb := centre(ma, pa), centre(mb, pb)
	var q cadcore.PairQuery
	switch {
	case len(ma.Tris) > 0 && len(mb.Tris) > 0:
		q = cadcore.QueryPair(cadcore.NewSpatialMesh(ToPolyMesh(ma)), cadcore.NewSpatialMesh(ToPolyMesh(mb)), contactTol, 0)
	case len(ma.Tris) > 0:
		q.PointA, q.PointB = cadcore.NewSpatialMesh(ToPolyMesh(ma)).ClosestPoint(cb), cb
	case len(mb.Tris) > 0:
		q.PointA, q.PointB = ca, cadcore.NewSpatialMesh(ToPolyMesh(mb)).ClosestPoint(ca)
	default:
		q.PointA, q.PointB = ca, cb
	}
	if q.State != cadcore.ContactIntersecting {
		q.Clearance = q.PointB.Sub(q.PointA).Len()
	}
	return &scenecore5.MeasureResult{
		A:            a,
		B:            b,
		Distance:     R6(q.Clearance),
		Touching:     q.Clearance <= 2*scenescatter.IslandGap,
		Intersecting: q.State == cadcore.ContactIntersecting,
		Penetration:  R6(q.Penetration),
		PointA:       V6(q.PointA),
		PointB:       V6(q.PointB),
		Delta:        V6(q.PointB.Sub(q.PointA)),
		CenterDelta:  V6(cb.Sub(ca)),
	}, nil
}

// contactsInfo classifies every pair of objects, as kiln cad -json classifies a CAD assembly's parts.
type ContactsInfo struct {
	ContactTol        float64               `json:"contactTol"`
	NearGap           float64               `json:"nearGap"`
	IntersectingPairs int                   `json:"intersectingPairs"`
	ContactPairs      int                   `json:"contactPairs"`
	NearGapPairs      int                   `json:"nearGapPairs"`
	DisjointPairs     int                   `json:"disjointPairs"`
	Pairs             []clicore.ContactPair `json:"pairs"`
}

func ContactsOf(parts []spatialPart, nearGap float64) *ContactsInfo {
	out := &ContactsInfo{ContactTol: contactTol, NearGap: nearGap, Pairs: []clicore.ContactPair{}}
	for i := range parts {
		for j := i + 1; j < len(parts); j++ {
			q := cadcore.QueryPair(parts[i].mesh, parts[j].mesh, contactTol, nearGap)
			switch q.State {
			case cadcore.ContactIntersecting:
				out.IntersectingPairs++
			case cadcore.ContactTouching:
				out.ContactPairs++
			case cadcore.ContactNearGap:
				out.NearGapPairs++
			default:
				out.DisjointPairs++
			}
			out.Pairs = append(out.Pairs, clicore.ContactPair{
				PartA: parts[i].id, PartB: parts[j].id, State: q.State, Clearance: R6(q.Clearance),
				PointA: V6(q.PointA), PointB: V6(q.PointB), Penetration: R6(q.Penetration), Query: q,
			})
		}
	}
	return out
}

// sectionInfo is the cut of the model by one axis-aligned plane: its closed loops, their summed area (holes subtract) and perimeter, and the bounds of every loop.
type SectionInfo struct {
	Axis      string          `json:"axis"`
	Coord     float64         `json:"coord"`
	LoopCount int             `json:"loopCount"`
	Area      float64         `json:"area"`
	Perimeter float64         `json:"perimeter"`
	Bounds    *scenecore4.Box `json:"bounds,omitempty"`
	Loops     []sectionLoop   `json:"loops"`
	SVG       string          `json:"svg,omitempty"`
}

// sectionLoop is one closed loop of a section: the object it cuts, its signed area (negative for a hole), perimeter, world bounds and point count.
type sectionLoop struct {
	Object    string         `json:"object"`
	Area      float64        `json:"area"`
	Perimeter float64        `json:"perimeter"`
	Bounds    scenecore4.Box `json:"bounds"`
	Points    int            `json:"points"`
	world     []cadcore.Vec3
}

// unproject turns a point of cad.CrossSection's plane coordinates back into world space.
func (p SectionPlane) unproject(v cadcore.Vec2) cadcore.Vec3 {
	switch p.Axis {
	case "x":
		return cadcore.Vec3{X: p.coord, Y: v.X, Z: v.Y}
	case "y":
		return cadcore.Vec3{X: v.X, Y: p.coord, Z: -v.Y}
	}
	return cadcore.Vec3{X: v.X, Y: v.Y, Z: p.coord}
}

func SectionOf(parts []spatialPart, plane SectionPlane) (*SectionInfo, error) {
	out := &SectionInfo{Axis: plane.Axis, Coord: plane.coord, Loops: []sectionLoop{}}
	all := cadcore.EmptyBBox()
	var area, perim float64
	for _, p := range parts {
		cs, err := cadcore.CrossSection(p.poly, plane.Axis, plane.coord)
		if err != nil {
			return nil, err
		}
		for _, l := range cs.Loops {
			box := cadcore.EmptyBBox()
			world := make([]cadcore.Vec3, len(l.Points))
			for i, pt := range l.Points {
				world[i] = plane.unproject(pt)
				box.Expand(world[i])
			}
			all.ExpandBox(box)
			area += l.Area
			perim += l.Perimeter
			out.Loops = append(out.Loops, sectionLoop{
				Object: p.id, Area: Sig6(l.Area), Perimeter: R6(l.Perimeter),
				Bounds: scenecore4.Box{Min: V6(box.Min), Max: V6(box.Max)}, Points: len(l.Points), world: world,
			})
		}
	}
	out.LoopCount, out.Area, out.Perimeter = len(out.Loops), Sig6(area), R6(perim)
	if !all.IsEmpty() {
		out.Bounds = &scenecore4.Box{Min: V6(all.Min), Max: V6(all.Max)}
	}
	return out, nil
}

// sectionSVG draws the loops of s seen from the positive side of the cut axis: x to the right and z down for a y cut, x right and y up for a z cut, -z right and y up for an x cut. Outer loops fill, holes cut out of them.
func SectionSVG(s *SectionInfo) []byte {
	view := func(p cadcore.Vec3) (float64, float64) {
		switch s.Axis {
		case "x":
			return -p.Z, -p.Y
		case "y":
			return p.X, p.Z
		}
		return p.X, -p.Y
	}
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, l := range s.Loops {
		for _, p := range l.world {
			x, y := view(p)
			minX, minY, maxX, maxY = math.Min(minX, x), math.Min(minY, y), math.Max(maxX, x), math.Max(maxY, y)
		}
	}
	if len(s.Loops) == 0 {
		minX, minY, maxX, maxY = 0, 0, 1, 1
	}
	span := math.Max(maxX-minX, maxY-minY)
	if span <= 0 {
		span = 1
	}
	pad := span * 0.05
	scale := 512 / (span + 2*pad)
	w, h := (maxX-minX+2*pad)*scale, (maxY-minY+2*pad)*scale
	num := func(v float64) string { return strconv.FormatFloat(v, 'f', 2, 64) }
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%s" height="%s" viewBox="0 0 %s %s">`+"\n", num(w), num(h), num(w), num(h))
	fmt.Fprintf(&b, "<title>section %s=%g: %d loops, area %g, perimeter %g</title>\n", s.Axis, s.Coord, s.LoopCount, s.Area, s.Perimeter)
	b.WriteString(`<rect width="100%" height="100%" fill="#ffffff"/>` + "\n")
	// One path per object so its holes cut out of its outer loops under the even-odd rule.
	var objects []string
	for _, l := range s.Loops {
		if !slices.Contains(objects, l.Object) {
			objects = append(objects, l.Object)
		}
	}
	for _, id := range objects {
		var d strings.Builder
		for _, l := range s.Loops {
			if l.Object != id {
				continue
			}
			for i, p := range l.world {
				x, y := view(p)
				if i == 0 {
					d.WriteString("M")
				} else {
					d.WriteString(" L")
				}
				d.WriteString(num((x-minX+pad)*scale) + " " + num((y-minY+pad)*scale))
			}
			d.WriteString(" Z ")
		}
		fmt.Fprintf(&b, `<path data-object="%s" d="%s" fill="#9db4c8" fill-rule="evenodd" stroke="#1f3a52" stroke-width="1.5"/>`+"\n", svgEscape(id), strings.TrimSpace(d.String()))
	}
	b.WriteString("</svg>\n")
	return []byte(b.String())
}

func svgEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}

func ThicknessOf(parts []spatialPart, minWall float64) map[string]clicore.WallInfo {
	out := make(map[string]clicore.WallInfo, len(parts))
	for _, p := range parts {
		r := p.mesh.WallThickness(minWall)
		out[p.id] = clicore.WallInfo{Min: R6(r.Min), P05: R6(r.P05), Median: R6(r.Median), Samples: r.Samples, Thin: r.Thin, MinAt: V6(r.MinAt), Report: r}
	}
	return out
}

// spatialLocator places a finding about object, near world point at, in its file: the line of the scene object, CAD part, assembly part or nearest sculpt primitive.
type spatialLocator func(object string, at cadcore.Vec3) (field string, line, col int)

func SceneLocator(sc *sceneclothedit1.Scene) spatialLocator {
	return func(object string, _ cadcore.Vec3) (string, int, int) { return sc.Locate(object, "") }
}

// spatialFindings turns the clearance and wall thresholds into error diagnostics on the line of the object to change.
func spatialFindings(file string, parts []spatialPart, loc spatialLocator, f SpatialFlags) []diag.Diagnostic {
	var ds []diag.Diagnostic
	add := func(code, object string, at cadcore.Vec3, msg, fix string) {
		d := diag.Diagnostic{Severity: diag.Error, Code: code, Stage: diag.StageScene, File: file, Object: object, Message: msg, Fix: fix}
		if loc != nil {
			d.Field, d.Line, d.Column = loc(object, at)
		}
		ds = append(ds, d)
	}
	u := f.Units
	length, point := func(v float64) string { return cadcore.FormatLength(v, u) }, func(p cadcore.Vec3) string { return cadcore.FormatPoint(p, u) }
	clearanceLimit, wallLimit := f.clearanceLimit, f.wallLimit
	if clearanceLimit == "" {
		clearanceLimit = "-min-clearance " + length(f.MinClearance)
	}
	if wallLimit == "" {
		wallLimit = "-min-wall " + length(f.MinWall)
	}
	if f.MinClearance > 0 {
		for _, c := range ContactsOf(parts, f.MinClearance).Pairs {
			q := c.Query
			switch {
			case q.State == cadcore.ContactIntersecting:
				msg := fmt.Sprintf("%q and %q intersect", c.PartA, c.PartB)
				fix := fmt.Sprintf("move %q out of %q to leave at least %s between them, or join them into one part", c.PartB, c.PartA, length(f.MinClearance))
				if q.Penetration > 0 {
					msg += fmt.Sprintf(": a vertex lies %s deep", length(q.Penetration))
					fix = fmt.Sprintf("move %q out of %q by at least %s to leave %s between them, or join them into one part", c.PartB, c.PartA, length(q.Penetration+f.MinClearance), length(f.MinClearance))
				}
				add(diag.CodePartsIntersect, c.PartB, q.PointB, msg, fix)
			case q.State == cadcore.ContactNearGap && q.Clearance < f.MinClearance:
				away := q.PointB.Sub(q.PointA).Norm().Scale(f.MinClearance - q.Clearance)
				add(diag.CodeClearanceTooSmall, c.PartB, q.PointB,
					fmt.Sprintf("%q is %s from %q at %s, under %s", c.PartB, length(q.Clearance), c.PartA, point(q.PointB), clearanceLimit),
					fmt.Sprintf("move %q by %s %s, away from %q, or bring them into contact", c.PartB, point(away), unitsName(u), c.PartA))
			}
		}
	}
	if f.MinWall > 0 {
		for _, p := range parts {
			r := p.mesh.WallThickness(f.MinWall)
			if r.Samples == 0 || r.Min >= f.MinWall {
				continue
			}
			add(diag.CodeWallTooThin, p.id, r.MinAt,
				fmt.Sprintf("%q has a wall %s thick at %s in %d of %d samples, under %s", p.id, length(r.Min), point(r.MinAt), r.Thin, r.Samples, wallLimit),
				fmt.Sprintf("thicken %q there to at least %s", p.id, length(f.MinWall)))
		}
	}
	return ds
}

func Num(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }

// unitsName is the short name of the units messages give lengths in.
func unitsName(units string) string {
	name, _ := cadcore.CanonicalUnits(units)
	return name
}

// isModelFile reports whether path is a model kiln inspect and check measure without a scene: *.cad.yaml, *.sculpt.yaml, *.assembly.yaml or an imported model file (clicore.IsMeshModel).
func IsModelFile(path string) bool {
	return clicore.IsCADFile(path) || clibakemaps.IsSculptFile(path) || clicore.IsAssemblyFile(path) || clicore.IsStandaloneModelPath(path)
}

// loadModelFile builds a *.cad.yaml, *.sculpt.yaml or *.assembly.yaml into a scene of its geometry, and the locator that places findings in it. The scene is nil when a diagnostic is an error.
func LoadModelFile(path string, vars clicore.ModelVars) (*sceneclothedit1.Scene, []diag.Diagnostic, spatialLocator, error) {
	m, ds, err := LoadModelBuild(path, vars)
	if m == nil {
		return nil, ds, nil, err
	}
	return m.Sc, ds, m.Loc, nil
}

// builtModel is a model file built into a scene of its geometry.
type builtModel struct {
	Sc  *sceneclothedit1.Scene `json:"-" yaml:"-" xml:"-"`
	Loc spatialLocator
	// buildFindings returns ds with what the model's own build command reports beyond loading it, so kiln check agrees with kiln cad and kiln sculpt. It may change the scene, so it runs last; nil adds nothing.
	BuildFindings func(ds []diag.Diagnostic) ([]diag.Diagnostic, error) `json:"-" yaml:"-" xml:"-"`
}

// loadModelBuild is loadModelFile with the model's build findings. The model is nil when a diagnostic is an error.
func LoadModelBuild(path string, vars clicore.ModelVars) (*builtModel, []diag.Diagnostic, error) {
	switch {
	case clicore.IsCADFile(path):
		sc, asm, ds, err := clicore.CompileCADFile(path, clicore.CadOverrides{Values: vars.Params})
		if sc == nil || err != nil {
			return nil, ds, err
		}
		return &builtModel{
			Sc: sc,
			Loc: func(object string, _ cadcore.Vec3) (string, int, int) {
				for _, p := range asm.Parts {
					if p.Name == object {
						return "", p.Span.Line, p.Span.Col
					}
				}
				return "", 0, 0
			},
			BuildFindings: func(ds []diag.Diagnostic) ([]diag.Diagnostic, error) {
				return append(ds, cadBuildFindings(path, sc, asm)...), nil
			},
		}, ds, nil
	case clibakemaps.IsSculptFile(path):
		cs, ds, err := clicore.CompileSculptFile(path, vars.SceneVars())
		if cs == nil || err != nil {
			return nil, ds, err
		}
		return &builtModel{
			Sc: cs.Sc,
			Loc: func(_ string, at cadcore.Vec3) (string, int, int) {
				near := cs.Field.NearestPrimitives([3]float64{at.X, at.Y, at.Z}, 1)
				if len(near) == 0 {
					return "", 0, 0
				}
				line, col := scenesculpt.SculptFieldLine(cs.Raw, near[0].Path)
				return near[0].Path, line, col
			},
			BuildFindings: func(ds []diag.Diagnostic) ([]diag.Diagnostic, error) {
				return sculptBuildFindings(path, cs, ds)
			},
		}, ds, nil
	}
	if clicore.IsStandaloneModelPath(path) {
		// An imported model has no lines to point at: findings name the file and the glTF node.
		sc, ds, _, err := clibakemaps.LoadBakeInput(path)
		if sc == nil || sc.Built == nil || err != nil || diag.HasErrors(ds) {
			return nil, ds, err
		}
		clibakemaps.NameModelNodes(sc)
		return &builtModel{Sc: sc}, ds, nil
	}
	sc, doc, raw, ds, err := clibakemaps.LoadAssemblyGeometry(path, vars.SceneVars())
	if sc == nil || err != nil {
		return nil, ds, err
	}
	return &builtModel{Sc: sc, Loc: func(object string, _ cadcore.Vec3) (string, int, int) {
		id, _, _ := strings.Cut(object, "/")
		for i, p := range doc.Parts {
			if p.ID == id {
				field := fmt.Sprintf("parts[%d]", i)
				line, col := loaderr.FindField(raw, field)
				return field, line, col
			}
		}
		return "", 0, 0
	}}, ds, nil
}

func cadBuildFindings(path string, sc *sceneclothedit1.Scene, asm *cadcompile.CompiledAssembly) []diag.Diagnostic {
	return authorglb.CADBuildFindings(path, sc, asm)
}

func sculptBuildFindings(path string, cs *clicore.CompiledSculpt, ds []diag.Diagnostic) ([]diag.Diagnostic, error) {
	return authorglb.SculptBuildFindings(context.Background(), path, &authorglb.CompiledSculpt{
		Scene:      cs.Sc,
		Field:      cs.Field,
		Raw:        cs.Raw,
		Shells:     cs.Shells,
		Extraction: cs.Extraction,
		Shapes:     cs.Shapes,
	}, ds)
}

// modelFlags are the flags kiln inspect and check take for a model file; every other flag needs a scene.
var modelFlags = map[string]bool{
	"budget": true, "max-tris": true, "max-verts": true, "max-materials": true, "max-draw-calls": true, "max-bones": true, "max-skin-joints": true, "max-file-mb": true, "max-vram-mb": true, "max-influences": true, "fix": true, "o": true, "max-texture-size": true, "max-texture-mb": true, "max-texel-spread": true, "pbr-ranges": true, "require-uv": true, "require-watertight": true, "require-whole-watertight": true, "no-nonmanifold": true, "no-degenerate": true, "require-unit-uv": true, "require-grounded": true,
	"json": true, "measure": true, "contacts": true, "near-gap": true, "section": true, "section-svg": true,
	"thickness": true, "min-wall": true, "min-clearance": true, "topology": true, "features": true, "isolate": true, "hide": true,
	"param": true, "seed": true, "no-cache": true, "collider-tolerance": true, "lightmap-res": true, "min-gutter-px": true, "palette": true, "print": true, "print-up": true, "print-overhang": true, "print-bridge": true, "print-min-hole": true, "print-min-pin": true, "print-volume": true, "print-heatmap": true,
	"anim-penetration": true, "margin": true, "report": true, "report-out": true,
}

// modelFindings runs kiln check's geometric checks on a built model: the spatial ones the flags ask for and, with -print, the printability ones, with walls and clearances held to the process's limits.
func ModelFindings(file string, sc *sceneclothedit1.Scene, loc spatialLocator, sf SpatialFlags, ps *PrintSetup) ([]diag.Diagnostic, *climesh.PrintInfo, error) {
	if ps == nil {
		if !sf.Any() {
			return nil, nil, nil
		}
		return spatialFindings(file, SpatialParts(sc), loc, sf), nil, nil
	}
	run, err := RunPrint(sc, ps)
	if err != nil {
		return nil, nil, err
	}
	ds := spatialFindings(file, run.parts, loc, ps.spatialFlags(sf))
	return append(ds, run.Findings(file, loc, sf.Units)...), run.Info, nil
}

func RejectSceneFlags(fs *flag.FlagSet, path string) error {
	var bad []string
	fs.Visit(func(f *flag.Flag) {
		if !modelFlags[f.Name] {
			bad = append(bad, "-"+f.Name)
		}
	})
	if len(bad) > 0 {
		return clicore.Usagef("%s need a scene, and %s is a model: load the model in a scene to use them", strings.Join(bad, ", "), path)
	}
	return nil
}

// modelVariants lists the KHR_materials_variants of the .glb or .gltf at path; nil for any other model file.
func ModelVariants(path string) ([]authorbuild.MaterialVariantInfo, error) {
	if ext := strings.ToLower(filepath.Ext(path)); ext != ".glb" && ext != ".gltf" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return authorbuild.ListGLBVariants(data)
}

package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cad/cadcompile"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sceneworldmesh"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sculpt/scenefloristry"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// contactTol is the surface distance at or under which two parts touch, as kiln cad classifies them.
const contactTol = 1e-4

// spatialFlags are the geometric queries kiln inspect and kiln check run on the built model at the pose being inspected.
type spatialFlags struct {
	contacts     bool
	nearGap      float64
	section      string
	sectionSVG   string
	thickness    bool
	minWall      float64
	minClearance float64
	// wallLimit and clearanceLimit name where minWall and minClearance came from in messages; empty names the flag.
	wallLimit, clearanceLimit string
	// units are the file's units, which messages give lengths in; empty is metres.
	units string
	// vars are the -param and -seed values of a model file.
	vars modelVars
	// palette is kiln check's -palette file.
	palette string
}

// lengthFlag is a length flag in metres that also takes a unit after the number, as 0.8mm.
type lengthFlag float64

func (l *lengthFlag) String() string {
	if l == nil {
		return "0"
	}
	return num(float64(*l))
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

func (f *spatialFlags) defineInspect(fs *flag.FlagSet) {
	fs.BoolVar(&f.contacts, "contacts", false, "classify every pair of objects as INTERSECTING, CONTACT (within 0.0001 m), NEAR_GAP (within -near-gap) or DISJOINT, with the exact clearance between their meshes and the nearest points")
	f.nearGap = 0.002
	lengthVar(fs, &f.nearGap, "near-gap", "largest clearance -contacts reports as NEAR_GAP, a `length` in metres or with a unit such as 2mm")
	fs.StringVar(&f.section, "section", "", "cut the model with the axis-aligned plane `axis=value` (for example y=0.2) and report its closed loops with their area, perimeter and bounds")
	fs.StringVar(&f.sectionSVG, "section-svg", "", "also draw the -section loops to an SVG `file`")
	fs.BoolVar(&f.thickness, "thickness", false, "measure each object's wall thickness by inward ray casts from its surface: minimum, 5th percentile and median")
	lengthVar(fs, &f.minWall, "min-wall", "count each object's wall thickness samples thinner than `length`, in metres or with a unit such as 0.8mm; implies -thickness")
	fs.Var(&f.vars.params, "param", paramUsage)
	fs.Var(&f.vars.seed, "seed", seedUsage)
	fs.BoolVar(&f.vars.noCache, "no-cache", false, noCacheUsage)
}

func (f *spatialFlags) defineCheck(fs *flag.FlagSet) {
	lengthVar(fs, &f.minClearance, "min-clearance", "fail on objects whose meshes intersect, or are closer than `length` without touching, in metres or with a unit such as 0.5mm")
	lengthVar(fs, &f.minWall, "min-wall", "fail on objects with a wall thinner than `length`, in metres or with a unit such as 0.8mm, measured by inward ray casts")
	fs.Var(&f.vars.params, "param", paramUsage)
	fs.Var(&f.vars.seed, "seed", seedUsage)
	fs.BoolVar(&f.vars.noCache, "no-cache", false, noCacheUsage)
	fs.StringVar(&f.palette, "palette", "", "fail on colours a *.cad.yaml, *.sculpt.yaml or *.assembly.yaml writes that are not in this .hex `file`, in place of the file's own palette key")
}

// validate checks the values and parses -section.
func (f *spatialFlags) validate() (sectionPlane, error) {
	for _, v := range []struct {
		name string
		v    float64
	}{{"-near-gap", f.nearGap}, {"-min-wall", f.minWall}, {"-min-clearance", f.minClearance}} {
		if math.IsNaN(v.v) || math.IsInf(v.v, 0) || v.v < 0 {
			return sectionPlane{}, usagef("%s must be a non-negative number of metres, got %v", v.name, v.v)
		}
	}
	if f.minWall > 0 {
		f.thickness = true
	}
	if f.sectionSVG != "" && f.section == "" {
		return sectionPlane{}, usagef("-section-svg needs -section, the plane to draw")
	}
	return parseSectionPlane(f.section)
}

func (f *spatialFlags) any() bool {
	return f.contacts || f.section != "" || f.thickness || f.minClearance > 0
}

// sectionPlane is a parsed -section: the plane axis = coord.
type sectionPlane struct {
	axis  string
	coord float64
}

func parseSectionPlane(s string) (sectionPlane, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return sectionPlane{}, nil
	}
	axis, val, ok := strings.Cut(s, "=")
	axis = strings.ToLower(strings.TrimSpace(axis))
	v, err := strconv.ParseFloat(strings.TrimSpace(val), 64)
	if !ok || (axis != "x" && axis != "y" && axis != "z") || err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return sectionPlane{}, usagef("-section expects axis=value with axis x, y or z, got %q", s)
	}
	return sectionPlane{axis: axis, coord: v}, nil
}

// spatialPart is one object's mesh prepared for spatial queries.
type spatialPart struct {
	id   string
	poly *cadcore.PolyMesh
	mesh *cadcore.SpatialMesh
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

// spatialParts prepares every visible object that draws triangles, in the order the scene draws them.
func spatialParts(sc *sceneclothedit1.Scene) []spatialPart {
	meshes := sceneclothedit3.WorldMeshes(sc)
	out := make([]spatialPart, len(meshes))
	for i, m := range meshes {
		p := toPolyMesh(m)
		out[i] = spatialPart{id: m.Object, poly: p, mesh: cadcore.NewSpatialMesh(p)}
	}
	return out
}

// r6 rounds a spatial length to the micrometre, enough for fits and walls of small parts.
func r6(v float64) float64 {
	r := math.Round(v*1e6) / 1e6
	if r == 0 {
		return 0
	}
	return r
}

// sig6 rounds an area to 6 significant digits, so square millimetres of a small part keep their precision.
func sig6(v float64) float64 {
	r, _ := strconv.ParseFloat(strconv.FormatFloat(v, 'g', 6, 64), 64)
	if r == 0 {
		return 0
	}
	return r
}

func v6(v cadcore.Vec3) scenecore2.Vec { return scenecore2.Vec{r6(v.X), r6(v.Y), r6(v.Z)} }

// measureObjects measures the exact closest distance between the surfaces of object a and object b, each with every object under it; an object that draws nothing measures from its pivot.
func measureObjects(sc *sceneclothedit1.Scene, a, b string) (*scenecore5.MeasureResult, error) {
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
		q = cadcore.QueryPair(cadcore.NewSpatialMesh(toPolyMesh(ma)), cadcore.NewSpatialMesh(toPolyMesh(mb)), contactTol, 0)
	case len(ma.Tris) > 0:
		q.PointA, q.PointB = cadcore.NewSpatialMesh(toPolyMesh(ma)).ClosestPoint(cb), cb
	case len(mb.Tris) > 0:
		q.PointA, q.PointB = ca, cadcore.NewSpatialMesh(toPolyMesh(mb)).ClosestPoint(ca)
	default:
		q.PointA, q.PointB = ca, cb
	}
	if q.State != cadcore.ContactIntersecting {
		q.Clearance = q.PointB.Sub(q.PointA).Len()
	}
	return &scenecore5.MeasureResult{
		A:            a,
		B:            b,
		Distance:     r6(q.Clearance),
		Touching:     q.Clearance <= 2*scenescatter.IslandGap,
		Intersecting: q.State == cadcore.ContactIntersecting,
		Penetration:  r6(q.Penetration),
		PointA:       v6(q.PointA),
		PointB:       v6(q.PointB),
		Delta:        v6(q.PointB.Sub(q.PointA)),
		CenterDelta:  v6(cb.Sub(ca)),
	}, nil
}

// contactsInfo classifies every pair of objects, as kiln cad -json classifies a CAD assembly's parts.
type contactsInfo struct {
	ContactTol        float64       `json:"contactTol"`
	NearGap           float64       `json:"nearGap"`
	IntersectingPairs int           `json:"intersectingPairs"`
	ContactPairs      int           `json:"contactPairs"`
	NearGapPairs      int           `json:"nearGapPairs"`
	DisjointPairs     int           `json:"disjointPairs"`
	Pairs             []contactPair `json:"pairs"`
}

// contactPair is one pair of objects: its state, the exact clearance between their meshes (0 when they intersect) and the nearest point of each.
type contactPair struct {
	PartA       string               `json:"partA"`
	PartB       string               `json:"partB"`
	State       cadcore.ContactState `json:"state"`
	Clearance   float64              `json:"clearance"`
	PointA      scenecore2.Vec       `json:"pointA"`
	PointB      scenecore2.Vec       `json:"pointB"`
	Penetration float64              `json:"penetration,omitempty"`
	// query keeps the unrounded measurement for the check diagnostics.
	query cadcore.PairQuery
}

func contactsOf(parts []spatialPart, nearGap float64) *contactsInfo {
	out := &contactsInfo{ContactTol: contactTol, NearGap: nearGap, Pairs: []contactPair{}}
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
			out.Pairs = append(out.Pairs, contactPair{
				PartA: parts[i].id, PartB: parts[j].id, State: q.State, Clearance: r6(q.Clearance),
				PointA: v6(q.PointA), PointB: v6(q.PointB), Penetration: r6(q.Penetration), query: q,
			})
		}
	}
	return out
}

// sectionInfo is the cut of the model by one axis-aligned plane: its closed loops, their summed area (holes subtract) and perimeter, and the bounds of every loop.
type sectionInfo struct {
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
func (p sectionPlane) unproject(v cadcore.Vec2) cadcore.Vec3 {
	switch p.axis {
	case "x":
		return cadcore.Vec3{X: p.coord, Y: v.X, Z: v.Y}
	case "y":
		return cadcore.Vec3{X: v.X, Y: p.coord, Z: -v.Y}
	}
	return cadcore.Vec3{X: v.X, Y: v.Y, Z: p.coord}
}

func sectionOf(parts []spatialPart, plane sectionPlane) (*sectionInfo, error) {
	out := &sectionInfo{Axis: plane.axis, Coord: plane.coord, Loops: []sectionLoop{}}
	all := cadcore.EmptyBBox()
	var area, perim float64
	for _, p := range parts {
		cs, err := cadcore.CrossSection(p.poly, plane.axis, plane.coord)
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
				Object: p.id, Area: sig6(l.Area), Perimeter: r6(l.Perimeter),
				Bounds: scenecore4.Box{Min: v6(box.Min), Max: v6(box.Max)}, Points: len(l.Points), world: world,
			})
		}
	}
	out.LoopCount, out.Area, out.Perimeter = len(out.Loops), sig6(area), r6(perim)
	if !all.IsEmpty() {
		out.Bounds = &scenecore4.Box{Min: v6(all.Min), Max: v6(all.Max)}
	}
	return out, nil
}

// sectionSVG draws the loops of s seen from the positive side of the cut axis: x to the right and z down for a y cut, x right and y up for a z cut, -z right and y up for an x cut. Outer loops fill, holes cut out of them.
func sectionSVG(s *sectionInfo) []byte {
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

// wallInfo is one object's wall thickness: the thinnest sample and where it starts, the 5th percentile, the median, how many rays found the far side of a wall and, with -min-wall, how many of them were thinner.
type wallInfo struct {
	Min     float64        `json:"min"`
	P05     float64        `json:"p05"`
	Median  float64        `json:"median"`
	Samples int            `json:"samples"`
	Thin    int            `json:"thin,omitempty"`
	MinAt   scenecore2.Vec `json:"minAt"`
	report  cadcore.WallThicknessReport
}

func thicknessOf(parts []spatialPart, minWall float64) map[string]wallInfo {
	out := make(map[string]wallInfo, len(parts))
	for _, p := range parts {
		r := p.mesh.WallThickness(minWall)
		out[p.id] = wallInfo{Min: r6(r.Min), P05: r6(r.P05), Median: r6(r.Median), Samples: r.Samples, Thin: r.Thin, MinAt: v6(r.MinAt), report: r}
	}
	return out
}

// spatialLocator places a finding about object, near world point at, in its file: the line of the scene object, CAD part, assembly part or nearest sculpt primitive.
type spatialLocator func(object string, at cadcore.Vec3) (field string, line, col int)

func sceneLocator(sc *sceneclothedit1.Scene) spatialLocator {
	return func(object string, _ cadcore.Vec3) (string, int, int) { return sc.Locate(object, "") }
}

// spatialFindings turns the clearance and wall thresholds into error diagnostics on the line of the object to change.
func spatialFindings(file string, parts []spatialPart, loc spatialLocator, f spatialFlags) []diag.Diagnostic {
	var ds []diag.Diagnostic
	add := func(code, object string, at cadcore.Vec3, msg, fix string) {
		d := diag.Diagnostic{Severity: diag.Error, Code: code, Stage: diag.StageScene, File: file, Object: object, Message: msg, Fix: fix}
		if loc != nil {
			d.Field, d.Line, d.Column = loc(object, at)
		}
		ds = append(ds, d)
	}
	u := f.units
	length, point := func(v float64) string { return cadcore.FormatLength(v, u) }, func(p cadcore.Vec3) string { return cadcore.FormatPoint(p, u) }
	clearanceLimit, wallLimit := f.clearanceLimit, f.wallLimit
	if clearanceLimit == "" {
		clearanceLimit = "-min-clearance " + length(f.minClearance)
	}
	if wallLimit == "" {
		wallLimit = "-min-wall " + length(f.minWall)
	}
	if f.minClearance > 0 {
		for _, c := range contactsOf(parts, f.minClearance).Pairs {
			q := c.query
			switch {
			case q.State == cadcore.ContactIntersecting:
				msg := fmt.Sprintf("%q and %q intersect", c.PartA, c.PartB)
				fix := fmt.Sprintf("move %q out of %q to leave at least %s between them, or join them into one part", c.PartB, c.PartA, length(f.minClearance))
				if q.Penetration > 0 {
					msg += fmt.Sprintf(": a vertex lies %s deep", length(q.Penetration))
					fix = fmt.Sprintf("move %q out of %q by at least %s to leave %s between them, or join them into one part", c.PartB, c.PartA, length(q.Penetration+f.minClearance), length(f.minClearance))
				}
				add(diag.CodePartsIntersect, c.PartB, q.PointB, msg, fix)
			case q.State == cadcore.ContactNearGap && q.Clearance < f.minClearance:
				away := q.PointB.Sub(q.PointA).Norm().Scale(f.minClearance - q.Clearance)
				add(diag.CodeClearanceTooSmall, c.PartB, q.PointB,
					fmt.Sprintf("%q is %s from %q at %s, under %s", c.PartB, length(q.Clearance), c.PartA, point(q.PointB), clearanceLimit),
					fmt.Sprintf("move %q by %s %s, away from %q, or bring them into contact", c.PartB, point(away), unitsName(u), c.PartA))
			}
		}
	}
	if f.minWall > 0 {
		for _, p := range parts {
			r := p.mesh.WallThickness(f.minWall)
			if r.Samples == 0 || r.Min >= f.minWall {
				continue
			}
			add(diag.CodeWallTooThin, p.id, r.MinAt,
				fmt.Sprintf("%q has a wall %s thick at %s in %d of %d samples, under %s", p.id, length(r.Min), point(r.MinAt), r.Thin, r.Samples, wallLimit),
				fmt.Sprintf("thicken %q there to at least %s", p.id, length(f.minWall)))
		}
	}
	return ds
}

func num(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }

// unitsName is the short name of the units messages give lengths in.
func unitsName(units string) string {
	name, _ := cadcore.CanonicalUnits(units)
	return name
}

// runSpatialInspect adds the -measure, -contacts, -section and -thickness results to doc.
func runSpatialInspect(doc *inspectResult, sc *sceneclothedit1.Scene, f spatialFlags, plane sectionPlane, measureA, measureB string) error {
	if measureA != "" {
		mr, err := measureObjects(sc, measureA, measureB)
		if err != nil {
			return usagef("-measure: %v", err)
		}
		doc.Measure = mr
	}
	if !f.contacts && plane.axis == "" && !f.thickness {
		return nil
	}
	parts := spatialParts(sc)
	if f.contacts {
		doc.Contacts = contactsOf(parts, f.nearGap)
	}
	if plane.axis != "" {
		s, err := sectionOf(parts, plane)
		if err != nil {
			return err
		}
		if f.sectionSVG != "" {
			if err := os.MkdirAll(filepath.Dir(f.sectionSVG), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(f.sectionSVG, sectionSVG(s)); err != nil {
				return err
			}
			s.SVG = f.sectionSVG
		}
		doc.Section = s
	}
	if f.thickness {
		doc.Thickness = thicknessOf(parts, f.minWall)
	}
	return nil
}

// writeSpatialSummary writes the text form of the spatial results.
func writeSpatialSummary(w io.Writer, doc *inspectResult) {
	if c := doc.Contacts; c != nil {
		fmt.Fprintf(w, "contacts: %d intersecting, %d touching, %d near gap, %d disjoint\n", c.IntersectingPairs, c.ContactPairs, c.NearGapPairs, c.DisjointPairs)
		for _, p := range c.Pairs {
			if p.State == cadcore.ContactDisjoint {
				continue
			}
			fmt.Fprintf(w, "  %s %s - %s: clearance %g m at %s\n", p.State, p.PartA, p.PartB, p.Clearance, fmtVec(p.PointB))
		}
	}
	if s := doc.Section; s != nil {
		fmt.Fprintf(w, "section %s=%g: %d loops, area %g m2, perimeter %g m\n", s.Axis, s.Coord, s.LoopCount, s.Area, s.Perimeter)
		for _, l := range s.Loops {
			fmt.Fprintf(w, "  %s: area %g m2, perimeter %g m, bounds %s..%s\n", l.Object, l.Area, l.Perimeter, fmtVec(l.Bounds.Min), fmtVec(l.Bounds.Max))
		}
	}
	for _, id := range sortedKeys(doc.Thickness) {
		t := doc.Thickness[id]
		fmt.Fprintf(w, "thickness %s: min %g m at %s, p05 %g m, median %g m, %d samples", id, t.Min, fmtVec(t.MinAt), t.P05, t.Median, t.Samples)
		if t.Thin > 0 {
			fmt.Fprintf(w, ", %d thinner than -min-wall", t.Thin)
		}
		fmt.Fprintln(w)
	}
}

// isModelFile reports whether path is a model kiln inspect and check measure without a scene: *.cad.yaml, *.sculpt.yaml, *.assembly.yaml or an imported .glb, .gltf, .obj or .stl.
func isModelFile(path string) bool {
	return isCADFile(path) || isSculptFile(path) || isAssemblyFile(path) || isStandaloneModelPath(path)
}

// loadModelFile builds a *.cad.yaml, *.sculpt.yaml or *.assembly.yaml into a scene of its geometry, and the locator that places findings in it. The scene is nil when a diagnostic is an error.
func loadModelFile(path string, vars modelVars) (*sceneclothedit1.Scene, []diag.Diagnostic, spatialLocator, error) {
	m, ds, err := loadModelBuild(path, vars)
	if m == nil {
		return nil, ds, nil, err
	}
	return m.sc, ds, m.loc, nil
}

// builtModel is a model file built into a scene of its geometry.
type builtModel struct {
	sc  *sceneclothedit1.Scene
	loc spatialLocator
	// buildFindings returns ds with what the model's own build command reports beyond loading it, so kiln check agrees with kiln cad and kiln sculpt. It may change the scene, so it runs last; nil adds nothing.
	buildFindings func(ds []diag.Diagnostic) ([]diag.Diagnostic, error)
}

// loadModelBuild is loadModelFile with the model's build findings. The model is nil when a diagnostic is an error.
func loadModelBuild(path string, vars modelVars) (*builtModel, []diag.Diagnostic, error) {
	switch {
	case isCADFile(path):
		sc, asm, ds, err := compileCADFile(path, cadOverrides{values: vars.params})
		if sc == nil || err != nil {
			return nil, ds, err
		}
		return &builtModel{
			sc: sc,
			loc: func(object string, _ cadcore.Vec3) (string, int, int) {
				for _, p := range asm.Parts {
					if p.Name == object {
						return "", p.Span.Line, p.Span.Col
					}
				}
				return "", 0, 0
			},
			buildFindings: func(ds []diag.Diagnostic) ([]diag.Diagnostic, error) {
				return append(ds, cadBuildFindings(path, sc, asm)...), nil
			},
		}, ds, nil
	case isSculptFile(path):
		cs, ds, err := compileSculptFile(path, vars.sceneVars())
		if cs == nil || err != nil {
			return nil, ds, err
		}
		return &builtModel{
			sc: cs.sc,
			loc: func(_ string, at cadcore.Vec3) (string, int, int) {
				near := cs.field.NearestPrimitives([3]float64{at.X, at.Y, at.Z}, 1)
				if len(near) == 0 {
					return "", 0, 0
				}
				line, col := scenesculpt.SculptFieldLine(cs.raw, near[0].Path)
				return near[0].Path, line, col
			},
			buildFindings: func(ds []diag.Diagnostic) ([]diag.Diagnostic, error) {
				return sculptBuildFindings(path, cs, ds)
			},
		}, ds, nil
	}
	if isStandaloneModelPath(path) {
		// An imported model has no lines to point at: findings name the file and the glTF node.
		sc, ds, _, err := loadBakeInput(path)
		if sc == nil || sc.Built == nil || err != nil || diag.HasErrors(ds) {
			return nil, ds, err
		}
		nameModelNodes(sc)
		return &builtModel{sc: sc}, ds, nil
	}
	sc, doc, raw, ds, err := loadAssemblyGeometry(path, vars.sceneVars())
	if sc == nil || err != nil {
		return nil, ds, err
	}
	return &builtModel{sc: sc, loc: func(object string, _ cadcore.Vec3) (string, int, int) {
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

// compileCADFile parses and compiles a *.cad.yaml file into a scene with one object per part. The scene is nil when a diagnostic is an error.
func compileCADFile(path string, ov cadOverrides) (*sceneclothedit1.Scene, *cadcompile.CompiledAssembly, []diag.Diagnostic, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, nil, err
	}
	parsed, ds := cadcore.Parse(path, raw)
	if diag.HasErrors(ds) {
		return nil, nil, ds, nil
	}
	if ods := ov.apply(parsed, path); len(ods) > 0 {
		return nil, nil, append(ds, ods...), nil
	}
	if parsed.Name == "" {
		parsed.Name = sanitizeFilePart(cadStem(path))
	}
	asm, compDiags := compileCAD(parsed)
	ds = append(ds, compDiags...)
	if diag.HasErrors(ds) {
		return nil, nil, ds, nil
	}
	return buildCADScene(asm), asm, ds, nil
}

func cadBuildFindings(path string, sc *sceneclothedit1.Scene, asm *cadcompile.CompiledAssembly) []diag.Diagnostic {
	return authorglb.CADBuildFindings(path, sc, asm)
}

// compiledSculpt is a *.sculpt.yaml file built as kiln check and inspect measure it: its surface, unpainted, with what kiln sculpt's findings read.
type compiledSculpt struct {
	sc         *sceneclothedit1.Scene
	field      *sceneclothedit2.SculptField
	raw        []byte
	shells     []scenesculpt.SculptShellInfo
	extraction scenesculpt.SculptExtraction
}

// compileSculptFile parses and compiles a *.sculpt.yaml file with vars and extracts its surface, unpainted, into a scene. The result is nil when a diagnostic is an error.
func compileSculptFile(path string, vars scenecore3.Vars) (*compiledSculpt, []diag.Diagnostic, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	sdoc, ds := sceneparams.ParseSculptVars(path, raw, vars)
	if diag.HasErrors(ds) {
		return nil, ds, nil
	}
	if sdoc.Name == "" {
		sdoc.Name = sanitizeFilePart(sculptStem(path))
	}
	field, err := sceneclothedit2.CompileSculpt(sdoc, 0)
	if err != nil {
		return nil, []diag.Diagnostic{scenesculpt.SculptDiagnostic(path, raw, err)}, nil
	}
	cs := &compiledSculpt{field: field, raw: raw}
	if field.HasShells() {
		var surf scenesculpt.SculptSurfaces
		if cs.sc, surf, err = scenefloristry.BuildSculptShellScene(sdoc.Name, field, scenesculpt.SculptSurfaceOptions{}); err != nil {
			return nil, []diag.Diagnostic{scenesculpt.SculptDiagnostic(path, raw, err)}, nil
		}
		cs.shells, cs.extraction = surf.Shells, surf.Extraction
	} else {
		mesh, _, ext, err := field.PolygonizeStats()
		if err != nil {
			return nil, []diag.Diagnostic{scenesculpt.SculptDiagnostic(path, raw, err)}, nil
		}
		cs.sc, cs.extraction = sceneclothedit2.WrapSculptAsScene(sdoc.Name, []scenemodel.Part{{Mesh: mesh, Material: field.BaseMaterial()}}), ext
	}
	return cs, ds, nil
}

func sculptBuildFindings(path string, cs *compiledSculpt, ds []diag.Diagnostic) ([]diag.Diagnostic, error) {
	return authorglb.SculptBuildFindings(context.Background(), path, &authorglb.CompiledSculpt{
		Scene:      cs.sc,
		Field:      cs.field,
		Raw:        cs.raw,
		Shells:     cs.shells,
		Extraction: cs.extraction,
	}, ds)
}

func cadStem(path string) string {
	return strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(filepath.Base(path), ".yaml"), ".yml"), ".cad")
}

func sculptStem(path string) string {
	return strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(filepath.Base(path), ".yaml"), ".yml"), ".sculpt")
}

// modelFlags are the flags kiln inspect and check take for a model file; every other flag needs a scene.
var modelFlags = map[string]bool{
	"budget": true, "max-tris": true, "max-verts": true, "max-materials": true, "max-draw-calls": true, "max-bones": true, "max-texture-size": true, "max-texture-mb": true, "max-texel-spread": true, "pbr-ranges": true, "require-uv": true, "require-watertight": true, "require-grounded": true,
	"json": true, "measure": true, "contacts": true, "near-gap": true, "section": true, "section-svg": true,
	"thickness": true, "min-wall": true, "min-clearance": true, "topology": true, "features": true, "isolate": true, "hide": true,
	"param": true, "seed": true, "no-cache": true, "collider-tolerance": true, "lightmap-res": true, "min-gutter-px": true, "palette": true, "print": true, "print-up": true, "print-overhang": true, "print-bridge": true, "print-min-hole": true, "print-min-pin": true, "print-volume": true, "print-heatmap": true,
	"anim-penetration": true, "margin": true,
}

// modelFindings runs kiln check's geometric checks on a built model: the spatial ones the flags ask for and, with -print, the printability ones, with walls and clearances held to the process's limits.
func modelFindings(file string, sc *sceneclothedit1.Scene, loc spatialLocator, sf spatialFlags, ps *printSetup) ([]diag.Diagnostic, *printInfo, error) {
	if ps == nil {
		if !sf.any() {
			return nil, nil, nil
		}
		return spatialFindings(file, spatialParts(sc), loc, sf), nil, nil
	}
	run, err := runPrint(sc, ps)
	if err != nil {
		return nil, nil, err
	}
	ds := spatialFindings(file, run.parts, loc, ps.spatialFlags(sf))
	return append(ds, run.findings(file, loc, sf.units)...), run.info, nil
}

func rejectSceneFlags(fs *flag.FlagSet, path string) error {
	var bad []string
	fs.Visit(func(f *flag.Flag) {
		if !modelFlags[f.Name] {
			bad = append(bad, "-"+f.Name)
		}
	})
	if len(bad) > 0 {
		return usagef("%s need a scene, and %s is a model: load the model in a scene to use them", strings.Join(bad, ", "), path)
	}
	return nil
}

// budgetScene is the scene a model's game-asset budget is measured on. A model file that kiln cad, kiln sculpt or kiln assemble builds is measured as the .glb that command writes, the file an engine imports, so the triangle count follows the sculpt's triangles, the bones its skin and the textures its baked maps; an imported model is measured as loaded, in sc. The scene is nil, with the build's diagnostics, when that build fails.
func budgetScene(path string, sc *sceneclothedit1.Scene, vars modelVars) (*sceneclothedit1.Scene, []diag.Diagnostic, buildCacheUse, error) {
	if name, _ := modelBuilder(path); name != "" {
		return loadModelGLB(path, vars)
	}
	return sc, nil, "", nil
}

// inspectModel measures a *.cad.yaml, *.sculpt.yaml or *.assembly.yaml model as built, with no camera, lights or animation.
func inspectModel(a *app, fs *flag.FlagSet, c *common, path string, sf spatialFlags, plane sectionPlane, measureA, measureB string, topology, featuresOn bool, isolateStr, hideStr string, ps *printSetup) error {
	if err := rejectSceneFlags(fs, path); err != nil {
		return err
	}
	isoIDs, err := parseListFlag("-isolate", isolateStr)
	if err != nil {
		return err
	}
	hideIDs, err := parseListFlag("-hide", hideStr)
	if err != nil {
		return err
	}
	sc, ds, _, err := loadModelFile(path, sf.vars)
	if err != nil {
		return err
	}
	doc := inspectResult{
		result: result{Version: jsonVersion, Command: "inspect", Diagnostics: ds},
		Scene:  inspectScene{File: path, GOARCH: runtime.GOARCH},
		Lights: []scenescatter.LightInfo{}, Islands: []scenescatter.Island{},
	}
	if sc == nil {
		return a.finishReport(c.json, &doc, &doc.result, nil)
	}
	restoreVis, err := scenecore6.ApplyVisibility(sc.Built, isoIDs, hideIDs)
	if err != nil {
		return usagef("%v", err)
	}
	defer restoreVis()
	if err := inspectModelAsset(&doc, path, sc, sf.vars, isoIDs, hideIDs); err != nil {
		return err
	}
	if doc.Variants, err = modelVariants(path); err != nil {
		return err
	}
	if b, ok, _ := scenecore8.TargetBounds(sc.Built, ""); ok {
		doc.Scene.WorldBounds = &scenecore4.Box{Min: scenecore2.Vec{round4(b.Min.X), round4(b.Min.Y), round4(b.Min.Z)}, Max: scenecore2.Vec{round4(b.Max.X), round4(b.Max.Y), round4(b.Max.Z)}}
	}
	if err := runSpatialInspect(&doc, sc, sf, plane, measureA, measureB); err != nil {
		return err
	}
	if topology {
		doc.Topology = sceneclothedit2.AnalyzeTopology(sc)
	}
	if ps != nil {
		run, err := runPrint(sc, ps)
		if err != nil {
			return err
		}
		doc.Print = run.info
	}
	if featuresOn {
		units, scale, err := modelUnits(path)
		if err != nil {
			return err
		}
		doc.Features = featuresOf(sc, units, scale)
	}
	diag.Sort(doc.Diagnostics)
	return a.finishReport(c.json, &doc, &doc.result, func(w io.Writer) { writeInspectSummary(w, &doc) })
}

// modelVariants lists the KHR_materials_variants of the .glb or .gltf at path; nil for any other model file.
func modelVariants(path string) ([]authorbuild.MaterialVariantInfo, error) {
	if ext := strings.ToLower(filepath.Ext(path)); ext != ".glb" && ext != ".gltf" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return authorbuild.ListGLBVariants(data)
}

// inspectModelAsset sets doc's asset to what check -budget measures on the model, with -isolate and -hide applied. A failed build leaves it unset and adds the build's errors.
func inspectModelAsset(doc *inspectResult, path string, sc *sceneclothedit1.Scene, vars modelVars, isoIDs, hideIDs []string) error {
	asc, bds, use, err := budgetScene(path, sc, vars)
	doc.BuildCache = use
	if err != nil {
		return err
	}
	if asc == nil {
		for _, d := range bds {
			if d.Severity == diag.Error {
				doc.Diagnostics = append(doc.Diagnostics, d)
			}
		}
		return nil
	}
	if asc != sc {
		restore, err := scenecore6.ApplyVisibility(asc.Built, isoIDs, hideIDs)
		if err != nil {
			return usagef("%v", err)
		}
		defer restore()
	}
	doc.Scene.Asset = sceneprop.MeasureAsset(asc)
	return nil
}

// checkModel builds a *.cad.yaml, *.sculpt.yaml or *.assembly.yaml model and checks its clearances and walls against -min-clearance and -min-wall.
func checkModel(a *app, fs *flag.FlagSet, c *common, path string, sf spatialFlags, ps *printSetup, budget sceneprop.BudgetOptions, colliderTol float64, lm lightmapGate, pen *penetrationRun) error {
	if err := rejectSceneFlags(fs, path); err != nil {
		return err
	}
	m, ds, err := loadModelBuild(path, sf.vars)
	if err != nil {
		return err
	}
	if sf.units, _, err = modelUnits(path); err != nil {
		return err
	}
	if !isStandaloneModelPath(path) {
		pds, err := authorglb.PaletteFindings(context.Background(), path, sf.palette)
		if err != nil {
			if ue, ok := errors.AsType[*authorcore.UsageError](err); ok {
				return usagef("%s", ue.Msg)
			}
			return err
		}
		ds = append(ds, pds...)
	}
	doc := checkResult{result: result{Version: jsonVersion, Command: "check", Diagnostics: ds}, Scene: path}
	if m != nil {
		mds, info, err := modelFindings(path, m.sc, m.loc, sf, ps)
		if err != nil {
			return err
		}
		doc.Diagnostics, doc.Print = append(doc.Diagnostics, mds...), info
		if m.buildFindings != nil {
			if doc.Diagnostics, err = m.buildFindings(doc.Diagnostics); err != nil {
				return err
			}
		}
		if budget.Active() {
			if doc.Diagnostics, doc.BuildCache, err = modelBudgetFindings(path, m.sc, budget, sf.vars, doc.Diagnostics); err != nil {
				return err
			}
		}
		doc.Diagnostics = append(doc.Diagnostics, lm.findings(path, m.sc, false)...)
		cds, cr := colliderFindings(path, m.sc, colliderTol)
		doc.Diagnostics, doc.Collision = append(doc.Diagnostics, cds...), cr
	}
	pen.add(&doc)
	diag.Sort(doc.Diagnostics)
	return a.finishReport(c.json, &doc, &doc.result, func(w io.Writer) { writeCollisionSummary(w, doc.Collision) })
}

// modelBudgetFindings returns ds with path held to a game-asset budget, measured on the scene budgetScene gives, and how that build used the build cache. When that build fails, its errors that ds lacks are added instead.
func modelBudgetFindings(path string, sc *sceneclothedit1.Scene, budget sceneprop.BudgetOptions, vars modelVars, ds []diag.Diagnostic) ([]diag.Diagnostic, buildCacheUse, error) {
	sc, bds, use, err := budgetScene(path, sc, vars)
	if err != nil {
		return ds, use, err
	}
	if sc == nil {
		have := make(map[string]bool, len(ds))
		for _, d := range ds {
			have[d.String()] = true
		}
		for _, d := range bds {
			if d.Severity == diag.Error && !have[d.String()] {
				ds = append(ds, d)
			}
		}
		return ds, use, nil
	}
	for _, d := range sceneprop.CheckBudget(sc, budget) {
		d.File = path
		ds = append(ds, d)
	}
	return ds, use, nil
}

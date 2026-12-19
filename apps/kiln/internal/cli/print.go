package cli

import (
	"flag"
	"fmt"
	"image"
	"image/draw"
	"io"
	"math"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore8"
)

// printFlags pick the printing process kiln inspect -print and kiln check -print measure against, and override its limits. -min-wall and -min-clearance, shared with the spatial queries, override the process's wall and clearance.
type printFlags struct {
	process, up, volume, heatmap      string
	overhang, bridge, minHole, minPin float64
}

// printFlagNames are the flags that only mean something with -print.
var printFlagNames = []string{"print-up", "print-overhang", "print-bridge", "print-min-hole", "print-min-pin", "print-volume", "print-heatmap"}

func (f *printFlags) define(fs *flag.FlagSet, sf *spatialFlags) {
	fs.StringVar(&f.process, "print", "", "check 3D printability for the `process` fdm, sla or sls: watertightness, support area, bridges, walls, holes, pins, part clearances and build volume, with the orientation that needs the least support")
	fs.StringVar(&f.up, "print-up", "+y", "with -print, the `side` of the model that faces up the build direction: +y, -y, +x, -x, +z, -z, a 45-degree tilt such as +x+y, or auto for the one needing the least support")
	fs.Float64Var(&f.overhang, "print-overhang", 0, "with -print, the steepest `degrees` from vertical a downward face prints at without support, instead of the process's")
	lengthVar(fs, &f.bridge, "print-bridge", "with -print, the longest flat span printed between two supports without support, a `length` in metres or with a unit such as 10mm, instead of the process's")
	lengthVar(fs, &f.minHole, "print-min-hole", "with -print, the narrowest hole that stays open, a `length` in metres or with a unit such as 2mm, instead of the process's")
	lengthVar(fs, &f.minPin, "print-min-pin", "with -print, the thinnest pin that prints, a `length` in metres or with a unit such as 2mm, instead of the process's")
	fs.StringVar(&f.volume, "print-volume", "", "with -print, the build volume `x,y,z` in metres, y up the build direction, instead of the process's")
	fs.StringVar(&f.heatmap, "print-heatmap", "", "with -print, render the model at its print orientation from above and below to a PNG `file`, coloured by what each face needs: red support, orange too-long bridge, blue thin wall, magenta thin pin, cyan small hole")
	if fs.Lookup("min-clearance") == nil {
		lengthVar(fs, &sf.minClearance, "min-clearance", "with -print, the gap separate parts printed in place need, a `length` in metres or with a unit such as 0.4mm, instead of the process's")
	}
}

// printSetup is a resolved -print: the process with every override applied and the orientation to check, nil for automatic.
type printSetup struct {
	proc    cadcore.PrintProcess
	up      *cadcore.PrintUp
	heatmap string
	// explicit holds the flags that overrode a process limit, so messages name them rather than the process.
	explicit map[string]bool
}

// resolve applies the overrides to the chosen process; it is nil without -print.
func (f *printFlags) resolve(fs *flag.FlagSet, sf *spatialFlags) (*printSetup, error) {
	set := map[string]bool{}
	fs.Visit(func(fl *flag.Flag) { set[fl.Name] = true })
	if f.process == "" {
		for _, n := range printFlagNames {
			if set[n] {
				return nil, usagef("-%s needs -print, the process to check against", n)
			}
		}
		return nil, nil
	}
	proc, ok := cadcore.LookupPrintProcess(strings.TrimSpace(f.process))
	if !ok {
		return nil, usagef("-print must be fdm, sla or sls, got %q", f.process)
	}
	ps := &printSetup{heatmap: f.heatmap, explicit: set}
	if u := strings.TrimSpace(f.up); !strings.EqualFold(u, "auto") {
		up, ok := cadcore.ParsePrintUp(u)
		if !ok {
			return nil, usagef("-print-up must be auto, +y, -y, +x, -x, +z, -z or a 45-degree tilt such as +x+y, got %q", f.up)
		}
		ps.up = &up
	}
	for _, o := range []struct {
		name string
		v    float64
		dst  *float64
	}{
		{"print-bridge", f.bridge, &proc.MaxBridge}, {"print-min-hole", f.minHole, &proc.MinHole}, {"print-min-pin", f.minPin, &proc.MinPin},
		{"min-wall", sf.minWall, &proc.MinWall}, {"min-clearance", sf.minClearance, &proc.MinClearance},
	} {
		if !set[o.name] {
			continue
		}
		if math.IsNaN(o.v) || math.IsInf(o.v, 0) || o.v < 0 {
			return nil, usagef("-%s must be a non-negative number of metres, got %v", o.name, o.v)
		}
		*o.dst = o.v
	}
	if set["print-overhang"] {
		if math.IsNaN(f.overhang) || f.overhang < 0 || f.overhang > 90 {
			return nil, usagef("-print-overhang must be between 0 and 90 degrees, got %v", f.overhang)
		}
		proc.MaxOverhang = f.overhang
	}
	if set["print-volume"] {
		v, err := parseVec3Flag("-print-volume", f.volume)
		if err != nil {
			return nil, err
		}
		if !(v.X > 0 && v.Y > 0 && v.Z > 0) {
			return nil, usagef("-print-volume must be three positive lengths in metres, got %q", f.volume)
		}
		proc.BuildVolume = cadcore.Vec3{X: float64(v.X), Y: float64(v.Y), Z: float64(v.Z)}
	}
	ps.proc = proc
	return ps, nil
}

// spatialFlags returns the spatial thresholds check applies along with -print: the process's wall and clearance.
func (ps *printSetup) spatialFlags(sf spatialFlags) spatialFlags {
	sf.minWall, sf.minClearance = ps.proc.MinWall, ps.proc.MinClearance
	sf.wallLimit = ps.limit("min-wall", "minimum wall", cadcore.FormatLength(sf.minWall, sf.units))
	sf.clearanceLimit = ps.limit("min-clearance", "minimum clearance", cadcore.FormatLength(sf.minClearance, sf.units))
	return sf
}

// limit names a threshold in a message: the flag that set it, or else the process with the flag that overrides it.
func (ps *printSetup) limit(flag, what, value string) string {
	if ps.explicit[flag] {
		return "-" + flag + " " + value
	}
	return fmt.Sprintf("the %s %s %s (override with -%s)", ps.proc.Name, what, value, flag)
}

// printInfo is the printability of the model as kiln inspect -print -json reports it.
type printInfo struct {
	Process printProcessInfo `json:"process"`
	// Up is the side of the model facing up the build direction; Rotate turns the model as authored to put it there.
	Up     string       `json:"up"`
	Rotate *printRotate `json:"rotate,omitempty"`
	// Size is the model's extent along the build x, y (up) and z.
	Size scenecore2.Vec `json:"size"`
	Fits bool           `json:"fits"`
	// Scale is the largest uniform scale at which the model fits the build volume, present when it does not fit.
	Scale       float64 `json:"scale,omitempty"`
	SupportArea float64 `json:"supportArea"`
	// Orientations are the 18 candidates, best first: fitting the build volume, then least support area, then lowest.
	Orientations []printOrientationInfo `json:"orientations"`
	Parts        []printPartInfo        `json:"parts"`
	// Clearances are the pairs of parts closer than the process's clearance, intersecting ones included.
	Clearances []contactPair `json:"clearances,omitempty"`
	Heatmap    string        `json:"heatmap,omitempty"`
}

type printProcessInfo struct {
	Name         string         `json:"name"`
	LayerHeight  float64        `json:"layerHeight"`
	MinWall      float64        `json:"minWall"`
	MinPin       float64        `json:"minPin"`
	MinHole      float64        `json:"minHole"`
	MaxOverhang  float64        `json:"maxOverhang"`
	MaxBridge    float64        `json:"maxBridge"`
	MinClearance float64        `json:"minClearance"`
	BuildVolume  scenecore2.Vec `json:"buildVolume"`
}

type printRotate struct {
	Axis    scenecore2.Vec `json:"axis"`
	Degrees float64        `json:"degrees"`
}

type printOrientationInfo struct {
	Up          string         `json:"up"`
	SupportArea float64        `json:"supportArea"`
	Size        scenecore2.Vec `json:"size"`
	Fits        bool           `json:"fits"`
}

type printPartInfo struct {
	Object           string `json:"object"`
	Watertight       bool   `json:"watertight"`
	BoundaryEdges    int    `json:"boundaryEdges"`
	NonManifoldEdges int    `json:"nonManifoldEdges"`
	InvertedWinding  bool   `json:"invertedWinding,omitempty"`
	// SupportArea is the area of the faces needing support, projected on the build plate, and Supports the connected areas, largest first.
	SupportArea float64           `json:"supportArea"`
	Supports    []printRegionInfo `json:"supports,omitempty"`
	LongBridges []printRegionInfo `json:"longBridges,omitempty"`
	// Wall is the part's wall thickness, as -thickness measures it, with the samples under the process's minimum wall.
	Wall wallInfo `json:"wall"`
	// Hole and Pin are the narrowest hole and thinnest pin under the process's limits.
	Hole *printFeatureInfo `json:"hole,omitempty"`
	Pin  *printFeatureInfo `json:"pin,omitempty"`
}

type printRegionInfo struct {
	Area   float64        `json:"area"`
	Span   float64        `json:"span,omitempty"`
	Center scenecore2.Vec `json:"center"`
}

type printFeatureInfo struct {
	Size    float64        `json:"size"`
	At      scenecore2.Vec `json:"at"`
	Samples int            `json:"samples"`
}

// printRun is one -print analysis of a built model.
type printRun struct {
	setup *printSetup
	parts []spatialPart
	rep   cadcore.PrintReport
	info  *printInfo
}

// runPrint measures the visible objects of sc, each printed as a separate part, against the process.
func runPrint(sc *sceneclothedit1.Scene, ps *printSetup) (*printRun, error) {
	parts := spatialParts(sc)
	pp := make([]cadcore.PrintPart, len(parts))
	for i, p := range parts {
		pp[i] = cadcore.PrintPart{Name: p.id, Mesh: p.poly}
	}
	rep, err := cadcore.AnalyzePrint(pp, ps.proc, ps.up)
	if err != nil {
		return nil, usagef("-print: %v", err)
	}
	proc := rep.Process
	info := &printInfo{
		Process: printProcessInfo{
			Name: proc.Name, LayerHeight: proc.LayerHeight, MinWall: proc.MinWall, MinPin: proc.MinPin, MinHole: proc.MinHole,
			MaxOverhang: proc.MaxOverhang, MaxBridge: proc.MaxBridge, MinClearance: proc.MinClearance, BuildVolume: v6(proc.BuildVolume),
		},
		Up: rep.Orientation.Up.Label, Size: v6(rep.Orientation.Size), Fits: rep.Orientation.Fits,
		SupportArea: sig6(rep.Orientation.SupportArea), Parts: []printPartInfo{},
	}
	if d := rep.Orientation.Degrees; math.Abs(d) > 1e-9 {
		info.Rotate = &printRotate{Axis: v6(rep.Orientation.Axis), Degrees: r6(d)}
	}
	if !rep.Orientation.Fits {
		info.Scale = r6(rep.Scale)
	}
	for _, o := range rep.Orientations {
		info.Orientations = append(info.Orientations, printOrientationInfo{Up: o.Up.Label, SupportArea: sig6(o.SupportArea), Size: v6(o.Size), Fits: o.Fits})
	}
	walls := thicknessOf(parts, proc.MinWall)
	regions := func(rs []cadcore.PrintRegion) []printRegionInfo {
		var out []printRegionInfo
		for _, r := range rs {
			out = append(out, printRegionInfo{Area: sig6(r.Area), Span: r6(r.Span), Center: v6(r.Center)})
		}
		return out
	}
	feature := func(f *cadcore.PrintFeature) *printFeatureInfo {
		if f == nil {
			return nil
		}
		return &printFeatureInfo{Size: r6(f.Size), At: v6(f.At), Samples: f.Samples}
	}
	for _, p := range rep.Parts {
		info.Parts = append(info.Parts, printPartInfo{
			Object: p.Name, Watertight: p.Topology.Watertight, BoundaryEdges: p.Topology.BoundaryEdges, NonManifoldEdges: p.Topology.NonManifoldEdges,
			InvertedWinding: p.Topology.InvertedWinding, SupportArea: sig6(p.SupportArea), Supports: regions(p.Supports), LongBridges: regions(p.LongBridges),
			Wall: walls[p.Name], Hole: feature(p.Hole), Pin: feature(p.Pin),
		})
	}
	if len(parts) > 1 && proc.MinClearance > 0 {
		for _, c := range contactsOf(parts, proc.MinClearance).Pairs {
			if c.State == cadcore.ContactIntersecting || (c.State == cadcore.ContactNearGap && c.query.Clearance < proc.MinClearance) {
				info.Clearances = append(info.Clearances, c)
			}
		}
	}
	run := &printRun{setup: ps, parts: parts, rep: rep, info: info}
	if ps.heatmap != "" {
		if err := writePrintHeatmap(ps.heatmap, rep); err != nil {
			return nil, err
		}
		info.Heatmap = ps.heatmap
	}
	return run, nil
}

// findings turns the printability into diagnostics on the line of the object, CAD part, assembly part or sculpt primitive to change. Walls and clearances come from the spatial checks run with the process's limits.
func (r *printRun) findings(file string, loc spatialLocator, units string) []diag.Diagnostic {
	var ds []diag.Diagnostic
	add := func(sev, code, object string, at cadcore.Vec3, msg, fix string) {
		d := diag.Diagnostic{Severity: sev, Code: code, Stage: diag.StageScene, File: file, Object: object, Message: msg, Fix: fix}
		if loc != nil && object != "" {
			d.Field, d.Line, d.Column = loc(object, at)
		}
		ds = append(ds, d)
	}
	rep, proc, info, ps := r.rep, r.rep.Process, r.info, r.setup
	length, point, area := func(v float64) string { return cadcore.FormatLength(v, units) }, func(p cadcore.Vec3) string { return cadcore.FormatPoint(p, units) }, func(v float64) string { return cadcore.FormatArea(v, units) }
	size := func(p cadcore.Vec3) string { return point(p) + " " + unitsName(units) }
	up := rep.Orientation.Up.Label
	best := rep.Orientations[0]
	for _, p := range rep.Parts {
		t := p.Topology
		if !t.Watertight {
			at := cadcore.Vec3{}
			if len(p.Tris) > 0 {
				at = p.Tris[0][0]
			}
			add(diag.Error, diag.CodePrintNotWatertight, p.Name, at,
				fmt.Sprintf("%q is not a closed solid: %d open edges, %d edges shared by more than two faces, %d edges wound against their neighbour; a slicer cannot tell its inside from its outside", p.Name, t.BoundaryEdges, t.NonManifoldEdges, t.OrientationErrors),
				fmt.Sprintf("close %q so every edge joins exactly two faces wound the same way: fill its holes, or remove the stray faces", p.Name))
		}
		if len(p.Supports) > 0 {
			big := p.Supports[0]
			fix := fmt.Sprintf("lean the underside at %s within %s degrees of vertical, or accept supports", point(big.Center), num(proc.MaxOverhang))
			if best.Up.Label != up && best.SupportArea < rep.Orientation.SupportArea {
				fix = fmt.Sprintf("print with %s up (-print-up %s), which needs %s of support, or lean the underside at %s within %s degrees of vertical", best.Up.Label, best.Up.Label, area(best.SupportArea), point(big.Center), num(proc.MaxOverhang))
			}
			add(diag.Warning, diag.CodePrintNeedsSupport, p.Name, big.Center,
				fmt.Sprintf("%q needs %s of %s support printed with %s up, in %s leaning further from vertical than %s; the largest, %s, is at %s", p.Name, area(p.SupportArea), proc.Name, up, plural(len(p.Supports), "area"), ps.limit("print-overhang", "overhang", num(proc.MaxOverhang)+" degrees"), area(big.Area), point(big.Center)),
				fix)
		}
		for _, b := range p.LongBridges {
			add(diag.Warning, diag.CodePrintBridgeTooLong, p.Name, b.Center,
				fmt.Sprintf("%q bridges %s at %s, longer than %s", p.Name, length(b.Span), point(b.Center), ps.limit("print-bridge", "longest bridge", length(proc.MaxBridge))),
				fmt.Sprintf("add a pillar or a wall under it to cut the span to %s, or arch it", length(proc.MaxBridge)))
		}
		if h := p.Hole; h != nil {
			add(diag.Error, diag.CodePrintHoleTooSmall, p.Name, h.At,
				fmt.Sprintf("%q has a hole %s across at %s in %d samples, narrower than %s", p.Name, length(h.Size), point(h.At), h.Samples, ps.limit("print-min-hole", "minimum hole", length(proc.MinHole))),
				fmt.Sprintf("widen it to at least %s, or drill it after printing", length(proc.MinHole)))
		}
		if pin := p.Pin; pin != nil {
			add(diag.Error, diag.CodePrintPinTooThin, p.Name, pin.At,
				fmt.Sprintf("%q has a pin %s thick at %s in %d samples, thinner than %s", p.Name, length(pin.Size), point(pin.At), pin.Samples, ps.limit("print-min-pin", "minimum pin", length(proc.MinPin))),
				fmt.Sprintf("thicken it to at least %s", length(proc.MinPin)))
		}
	}
	if !rep.Orientation.Fits {
		v := proc.BuildVolume
		fix := fmt.Sprintf("scale the model by %s or less, or split it into parts", num(info.Scale))
		for _, o := range rep.Orientations {
			if o.Fits {
				fix = fmt.Sprintf("print with %s up (-print-up %s), where it is %s, or scale it by %s or less", o.Up.Label, o.Up.Label, size(o.Size), num(info.Scale))
				break
			}
		}
		add(diag.Error, diag.CodePrintTooLarge, "", cadcore.Vec3{},
			fmt.Sprintf("the model is %s printed with %s up, larger than %s", size(cadcore.Vec3{X: info.Size[0], Y: info.Size[1], Z: info.Size[2]}), up, ps.limit("print-volume", "build volume", size(v))),
			fix)
	}
	return ds
}

// plural counts n of noun, adding an s unless n is 1.
func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// writePrintSummary writes the text form of -print.
func writePrintSummary(w io.Writer, p *printInfo) {
	if p == nil {
		return
	}
	fmt.Fprintf(w, "print %s with %s up: %s, fits %v, support %g m2\n", p.Process.Name, p.Up, fmtVec(p.Size), p.Fits, p.SupportArea)
	if len(p.Orientations) > 0 {
		o := p.Orientations[0]
		fmt.Fprintf(w, "  best: %s up, support %g m2, %s\n", o.Up, o.SupportArea, fmtVec(o.Size))
	}
	for _, pt := range p.Parts {
		fmt.Fprintf(w, "  %s: watertight %v, support %g m2 in %d areas, %d long bridges, wall min %g m", pt.Object, pt.Watertight, pt.SupportArea, len(pt.Supports), len(pt.LongBridges), pt.Wall.Min)
		if pt.Hole != nil {
			fmt.Fprintf(w, ", hole %g m", pt.Hole.Size)
		}
		if pt.Pin != nil {
			fmt.Fprintf(w, ", pin %g m", pt.Pin.Size)
		}
		fmt.Fprintln(w)
	}
	for _, c := range p.Clearances {
		fmt.Fprintf(w, "  clearance %s - %s: %s %g m\n", c.PartA, c.PartB, c.State, c.Clearance)
	}
	if p.Heatmap != "" {
		fmt.Fprintf(w, "  heatmap: %s\n", p.Heatmap)
	}
}

// printColors are the heatmap's linear vertex colours, in the order a face takes the first flag it has.
var printColors = []struct {
	flag cadcore.PrintFlag
	c    math3d.Vec4
}{
	{cadcore.PrintThinPin, math3d.Vec4{X: 0.75, Y: 0.05, Z: 0.75, W: 1}},
	{cadcore.PrintSmallHole, math3d.Vec4{X: 0.02, Y: 0.7, Z: 0.75, W: 1}},
	{cadcore.PrintThin, math3d.Vec4{X: 0.05, Y: 0.2, Z: 0.9, W: 1}},
	{cadcore.PrintLongBridge, math3d.Vec4{X: 1, Y: 0.35, Z: 0.02, W: 1}},
	{cadcore.PrintSupport, math3d.Vec4{X: 0.85, Y: 0.03, Z: 0.02, W: 1}},
}

// writePrintHeatmap renders every part at the print orientation, flat-shaded with one colour per face, from above and below side by side.
func writePrintHeatmap(path string, rep cadcore.PrintReport) error {
	// The picture is drawn at a size of one metre: the framing camera keeps a minimum distance that leaves a small part a speck.
	bb := cadcore.EmptyBBox()
	for _, p := range rep.Parts {
		for _, tri := range p.Tris {
			for _, q := range tri {
				bb.Expand(rep.Orientation.Rotate(q))
			}
		}
	}
	sz := bb.Size()
	scale := 1 / max(sz.X, sz.Y, sz.Z, 1e-12)
	place := func(q cadcore.Vec3) cadcore.Vec3 { return rep.Orientation.Rotate(q).Sub(bb.Center()).Scale(scale) }
	root := scene3d.NewNode("main")
	b := &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{}}
	grey := math3d.Vec4{X: 0.6, Y: 0.6, Z: 0.6, W: 1}
	for i, p := range rep.Parts {
		if len(p.Tris) == 0 {
			continue
		}
		var mesh render3d.Mesh
		var cols []math3d.Vec4
		for t, tri := range p.Tris {
			var r [3]cadcore.Vec3
			for k, q := range tri {
				r[k] = place(q)
			}
			nn := r[1].Sub(r[0]).Cross(r[2].Sub(r[0])).Norm()
			n := math3d.Vec3{X: float32(nn.X), Y: float32(nn.Y), Z: float32(nn.Z)}
			c := grey
			for _, pc := range printColors {
				if p.Flags[t]&pc.flag != 0 {
					c = pc.c
					break
				}
			}
			for k := range 3 {
				mesh.Positions = append(mesh.Positions, math3d.Vec3{X: float32(r[k].X), Y: float32(r[k].Y), Z: float32(r[k].Z)})
				mesh.Normals = append(mesh.Normals, n)
				cols = append(cols, c)
			}
		}
		n := scene3d.NewNode(p.Name)
		_ = root.AddChild(n)
		b.Objects[p.Name] = n
		b.Drawables = append(b.Drawables, &scenemodel.Drawable{Node: n, Object: p.Name, Parts: []scenemodel.Part{{
			Mesh: mesh, VertexColors: cols, MeshID: uint32(i + 1), MaterialID: 1,
			Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.8},
		}}})
	}
	b.Meshes, b.Materials = len(b.Drawables), 1
	wb, ok, _ := scenecore8.TargetBounds(b, "")
	if !ok {
		return fmt.Errorf("-print-heatmap: the model draws nothing")
	}
	const w, h = 480, 480
	out := image.NewRGBA(image.Rect(0, 0, 2*w, h))
	for i, view := range [][2]float32{{32, 24}, {212, -32}} {
		cam := scenecore7.OrbitCamera(wb, view[0], view[1], 0, 38, 1)
		img, _, err := renderanime.FastPreview(b, cam, renderlookdev.FastPreviewOptions{W: w, H: h, Shading: rendercore.ShadingLit, Workers: 1})
		if err != nil {
			return err
		}
		draw.Draw(out, image.Rect(i*w, 0, (i+1)*w, h), img, img.Bounds().Min, draw.Src)
	}
	return writePNGFile(path, out)
}

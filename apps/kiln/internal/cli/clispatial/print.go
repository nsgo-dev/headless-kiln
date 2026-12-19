package clispatial

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
)

// printFlags pick the printing process kiln inspect -print and kiln check -print measure against, and override its limits. -min-wall and -min-clearance, shared with the spatial queries, override the process's wall and clearance.
type PrintFlags struct {
	process, up, volume, heatmap      string
	overhang, bridge, minHole, minPin float64
}

func (f *PrintFlags) Define(fs *flag.FlagSet, sf *SpatialFlags) {
	fs.StringVar(&f.process, "print", "", "check 3D printability for the `process` fdm, sla or sls: watertightness, support area, bridges, walls, holes, pins, part clearances and build volume, with the orientation that needs the least support")
	fs.StringVar(&f.up, "print-up", "+y", "with -print, the `side` of the model that faces up the build direction: +y, -y, +x, -x, +z, -z, a 45-degree tilt such as +x+y, or auto for the one needing the least support")
	fs.Float64Var(&f.overhang, "print-overhang", 0, "with -print, the steepest `degrees` from vertical a downward face prints at without support, instead of the process's")
	lengthVar(fs, &f.bridge, "print-bridge", "with -print, the longest flat span printed between two supports without support, a `length` in metres or with a unit such as 10mm, instead of the process's")
	lengthVar(fs, &f.minHole, "print-min-hole", "with -print, the narrowest hole that stays open, a `length` in metres or with a unit such as 2mm, instead of the process's")
	lengthVar(fs, &f.minPin, "print-min-pin", "with -print, the thinnest pin that prints, a `length` in metres or with a unit such as 2mm, instead of the process's")
	fs.StringVar(&f.volume, "print-volume", "", "with -print, the build volume `x,y,z` in metres, y up the build direction, instead of the process's")
	fs.StringVar(&f.heatmap, "print-heatmap", "", "with -print, render the model at its print orientation from above and below to a PNG `file`, coloured by what each face needs: red support, orange too-long bridge, blue thin wall, magenta thin pin, cyan small hole")
	if fs.Lookup("min-clearance") == nil {
		lengthVar(fs, &sf.MinClearance, "min-clearance", "with -print, the gap separate parts printed in place need, a `length` in metres or with a unit such as 0.4mm, instead of the process's")
	}
}

// printSetup is a resolved -print: the process with every override applied and the orientation to check, nil for automatic.
type PrintSetup struct {
	proc    cadcore.PrintProcess
	up      *cadcore.PrintUp
	heatmap string
	// explicit holds the flags that overrode a process limit, so messages name them rather than the process.
	explicit map[string]bool
}

// resolve applies the overrides to the chosen process; it is nil without -print.
func (f *PrintFlags) Resolve(fs *flag.FlagSet, sf *SpatialFlags) (*PrintSetup, error) {
	set := map[string]bool{}
	fs.Visit(func(fl *flag.Flag) { set[fl.Name] = true })
	if f.process == "" {
		for _, n := range climesh.PrintFlagNames {
			if set[n] {
				return nil, clicore.Usagef("-%s needs -print, the process to check against", n)
			}
		}
		return nil, nil
	}
	proc, ok := cadcore.LookupPrintProcess(strings.TrimSpace(f.process))
	if !ok {
		return nil, clicore.Usagef("-print must be fdm, sla or sls, got %q", f.process)
	}
	ps := &PrintSetup{heatmap: f.heatmap, explicit: set}
	if u := strings.TrimSpace(f.up); !strings.EqualFold(u, "auto") {
		up, ok := cadcore.ParsePrintUp(u)
		if !ok {
			return nil, clicore.Usagef("-print-up must be auto, +y, -y, +x, -x, +z, -z or a 45-degree tilt such as +x+y, got %q", f.up)
		}
		ps.up = &up
	}
	for _, o := range []struct {
		name string
		v    float64
		dst  *float64
	}{
		{"print-bridge", f.bridge, &proc.MaxBridge}, {"print-min-hole", f.minHole, &proc.MinHole}, {"print-min-pin", f.minPin, &proc.MinPin},
		{"min-wall", sf.MinWall, &proc.MinWall}, {"min-clearance", sf.MinClearance, &proc.MinClearance},
	} {
		if !set[o.name] {
			continue
		}
		if math.IsNaN(o.v) || math.IsInf(o.v, 0) || o.v < 0 {
			return nil, clicore.Usagef("-%s must be a non-negative number of metres, got %v", o.name, o.v)
		}
		*o.dst = o.v
	}
	if set["print-overhang"] {
		if math.IsNaN(f.overhang) || f.overhang < 0 || f.overhang > 90 {
			return nil, clicore.Usagef("-print-overhang must be between 0 and 90 degrees, got %v", f.overhang)
		}
		proc.MaxOverhang = f.overhang
	}
	if set["print-volume"] {
		v, err := climesh.ParseVec3Flag("-print-volume", f.volume)
		if err != nil {
			return nil, err
		}
		if !(v.X > 0 && v.Y > 0 && v.Z > 0) {
			return nil, clicore.Usagef("-print-volume must be three positive lengths in metres, got %q", f.volume)
		}
		proc.BuildVolume = cadcore.Vec3{X: float64(v.X), Y: float64(v.Y), Z: float64(v.Z)}
	}
	ps.proc = proc
	return ps, nil
}

// spatialFlags returns the spatial thresholds check applies along with -print: the process's wall and clearance.
func (ps *PrintSetup) spatialFlags(sf SpatialFlags) SpatialFlags {
	sf.MinWall, sf.MinClearance = ps.proc.MinWall, ps.proc.MinClearance
	sf.wallLimit = ps.limit("min-wall", "minimum wall", cadcore.FormatLength(sf.MinWall, sf.Units))
	sf.clearanceLimit = ps.limit("min-clearance", "minimum clearance", cadcore.FormatLength(sf.MinClearance, sf.Units))
	return sf
}

// limit names a threshold in a message: the flag that set it, or else the process with the flag that overrides it.
func (ps *PrintSetup) limit(flag, what, value string) string {
	if ps.explicit[flag] {
		return "-" + flag + " " + value
	}
	return fmt.Sprintf("the %s %s %s (override with -%s)", ps.proc.Name, what, value, flag)
}

// printRun is one -print analysis of a built model.
type printRun struct {
	setup *PrintSetup
	parts []spatialPart
	rep   cadcore.PrintReport
	Info  *climesh.PrintInfo `json:"-" yaml:"-" xml:"-"`
}

// runPrint measures the visible objects of sc, each printed as a separate part, against the process.
func RunPrint(sc *sceneclothedit1.Scene, ps *PrintSetup) (*printRun, error) {
	parts := SpatialParts(sc)
	pp := make([]cadcore.PrintPart, len(parts))
	for i, p := range parts {
		pp[i] = cadcore.PrintPart{Name: p.id, Mesh: p.poly}
	}
	rep, err := cadcore.AnalyzePrint(pp, ps.proc, ps.up)
	if err != nil {
		return nil, clicore.Usagef("-print: %v", err)
	}
	proc := rep.Process
	info := &climesh.PrintInfo{
		Process: climesh.PrintProcessInfo{
			Name: proc.Name, LayerHeight: proc.LayerHeight, MinWall: proc.MinWall, MinPin: proc.MinPin, MinHole: proc.MinHole,
			MaxOverhang: proc.MaxOverhang, MaxBridge: proc.MaxBridge, MinClearance: proc.MinClearance, BuildVolume: V6(proc.BuildVolume),
		},
		Up: rep.Orientation.Up.Label, Size: V6(rep.Orientation.Size), Fits: rep.Orientation.Fits,
		SupportArea: Sig6(rep.Orientation.SupportArea), Parts: []climesh.PrintPartInfo{},
	}
	if d := rep.Orientation.Degrees; math.Abs(d) > 1e-9 {
		info.Rotate = &climesh.PrintRotate{Axis: V6(rep.Orientation.Axis), Degrees: R6(d)}
	}
	if !rep.Orientation.Fits {
		info.Scale = R6(rep.Scale)
	}
	for _, o := range rep.Orientations {
		info.Orientations = append(info.Orientations, climesh.PrintOrientationInfo{Up: o.Up.Label, SupportArea: Sig6(o.SupportArea), Size: V6(o.Size), Fits: o.Fits})
	}
	walls := ThicknessOf(parts, proc.MinWall)
	regions := func(rs []cadcore.PrintRegion) []climesh.PrintRegionInfo {
		var out []climesh.PrintRegionInfo
		for _, r := range rs {
			out = append(out, climesh.PrintRegionInfo{Area: Sig6(r.Area), Span: R6(r.Span), Center: V6(r.Center)})
		}
		return out
	}
	feature := func(f *cadcore.PrintFeature) *climesh.PrintFeatureInfo {
		if f == nil {
			return nil
		}
		return &climesh.PrintFeatureInfo{Size: R6(f.Size), At: V6(f.At), Samples: f.Samples}
	}
	for _, p := range rep.Parts {
		info.Parts = append(info.Parts, climesh.PrintPartInfo{
			Object: p.Name, Watertight: p.Topology.Watertight, BoundaryEdges: p.Topology.BoundaryEdges, NonManifoldEdges: p.Topology.NonManifoldEdges,
			InvertedWinding: p.Topology.InvertedWinding, SupportArea: Sig6(p.SupportArea), Supports: regions(p.Supports), LongBridges: regions(p.LongBridges),
			Wall: walls[p.Name], Hole: feature(p.Hole), Pin: feature(p.Pin),
		})
	}
	if len(parts) > 1 && proc.MinClearance > 0 {
		for _, c := range ContactsOf(parts, proc.MinClearance).Pairs {
			if c.State == cadcore.ContactIntersecting || (c.State == cadcore.ContactNearGap && c.Query.Clearance < proc.MinClearance) {
				info.Clearances = append(info.Clearances, c)
			}
		}
	}
	run := &printRun{setup: ps, parts: parts, rep: rep, Info: info}
	if ps.heatmap != "" {
		if err := climesh.WritePrintHeatmap(ps.heatmap, rep); err != nil {
			return nil, err
		}
		info.Heatmap = ps.heatmap
	}
	return run, nil
}

// findings turns the printability into diagnostics on the line of the object, CAD part, assembly part or sculpt primitive to change. Walls and clearances come from the spatial checks run with the process's limits.
func (r *printRun) Findings(file string, loc spatialLocator, units string) []diag.Diagnostic {
	var ds []diag.Diagnostic
	add := func(sev, code, object string, at cadcore.Vec3, msg, fix string) {
		d := diag.Diagnostic{Severity: sev, Code: code, Stage: diag.StageScene, File: file, Object: object, Message: msg, Fix: fix}
		if loc != nil && object != "" {
			d.Field, d.Line, d.Column = loc(object, at)
		}
		ds = append(ds, d)
	}
	rep, proc, info, ps := r.rep, r.rep.Process, r.Info, r.setup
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
			fix := fmt.Sprintf("lean the underside at %s within %s degrees of vertical, or accept supports", point(big.Center), Num(proc.MaxOverhang))
			if best.Up.Label != up && best.SupportArea < rep.Orientation.SupportArea {
				fix = fmt.Sprintf("print with %s up (-print-up %s), which needs %s of support, or lean the underside at %s within %s degrees of vertical", best.Up.Label, best.Up.Label, area(best.SupportArea), point(big.Center), Num(proc.MaxOverhang))
			}
			add(diag.Warning, diag.CodePrintNeedsSupport, p.Name, big.Center,
				fmt.Sprintf("%q needs %s of %s support printed with %s up, in %s leaning further from vertical than %s; the largest, %s, is at %s", p.Name, area(p.SupportArea), proc.Name, up, climesh.Plural(len(p.Supports), "area"), ps.limit("print-overhang", "overhang", Num(proc.MaxOverhang)+" degrees"), area(big.Area), point(big.Center)),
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
		fix := fmt.Sprintf("scale the model by %s or less, or split it into parts", Num(info.Scale))
		for _, o := range rep.Orientations {
			if o.Fits {
				fix = fmt.Sprintf("print with %s up (-print-up %s), where it is %s, or scale it by %s or less", o.Up.Label, o.Up.Label, size(o.Size), Num(info.Scale))
				break
			}
		}
		add(diag.Error, diag.CodePrintTooLarge, "", cadcore.Vec3{},
			fmt.Sprintf("the model is %s printed with %s up, larger than %s", size(cadcore.Vec3{X: info.Size[0], Y: info.Size[1], Z: info.Size[2]}), up, ps.limit("print-volume", "build volume", size(v))),
			fix)
	}
	return ds
}

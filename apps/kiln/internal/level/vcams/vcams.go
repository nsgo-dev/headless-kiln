// Package vcams is kiln vcams' engine, a port of Unity Cinemachine's per-room virtual cameras, CinemachineConfiner and trigger zones and of Unreal's camera volumes to NSGo Game: it splits a level into camera zones (zone objects, walkable regions or a grid), fits each zone a "vcam" whose view stays inside the zone's walkable bounds, a confiner box holding it there and a "vcam_trigger" volume activating it, checks the result for zones the camera cannot fit, tied triggers and zones no trigger reaches, and steps NSGo Game's own vcam system with a target walking from zone to zone.
package vcams

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// Version is the version of the report layout.
const Version = 1

// Group tags every object Apply writes, so a rerun replaces them.
const Group = "kiln-vcams"

// Dimensions of a level.
const (
	Dim3D = "3d"
	Dim2D = "2d"
)

// Split modes: how a level becomes zones. Auto takes zone objects when there are any, else walkable regions when there is more than one, else a grid.
const (
	SplitAuto    = "auto"
	SplitZones   = "zones"
	SplitRegions = "regions"
	SplitGrid    = "grid"
)

// Splits are the split modes in flag order.
var Splits = []string{SplitAuto, SplitZones, SplitRegions, SplitGrid}

// Zone sources.
const (
	SourceObject = "object"
	SourceRegion = "region"
	SourceGrid   = "grid"
)

// Camera kinds written: an orbit camera following the target at a fixed yaw, pitch and distance in 3D, NSGo Game's follow2d rig in 2D.
const (
	KindOrbit    = "orbit"
	KindFollow2D = "follow2d"
)

// DefaultZoneGroups are the groups, or Tiled and LDtk object names and types, that mark zone objects.
var DefaultZoneGroups = []string{"camera_zone", "vcam_zone", "room", "zone"}

// BlendCurves are the blend styles NSGo Game's vcam blendCurve names (sceneformat's vcamBlendCurveSet).
var BlendCurves = []string{"cut", "linear", "smooth", "ease_in", "ease_out", "ease_in_out"}

// Defaults for Options.
const (
	DefaultTarget        = "player"
	DefaultTag           = "player"
	DefaultPriority      = 100
	DefaultBlend         = 0.6
	DefaultBlendCurve    = "ease_in_out"
	DefaultDamping       = 6.0
	DefaultFOV           = 40.0
	DefaultPitch         = 60.0
	DefaultYaw           = 0.0
	DefaultDistance      = 10.0
	DefaultMinDistance   = 3.0
	DefaultTriggerHeight = 2.5
	DefaultSample        = 0.5
	DefaultViewWidth     = 320.0
	DefaultViewHeight    = 180.0
	DefaultZoom          = 1.0
	DefaultMaxZoom       = 2.0
	DefaultDeadZone      = 0.1
)

// Aspect is the aspect ratio NSGo Game gives every scene-built 3D vcam's projection (sceneformat/vcam.go buildVCam3D), and MaxZones bounds how many zones a level splits into.
const (
	Aspect   = 16.0 / 9.0
	MaxZones = 256
)

// Options choose the zones and the cameras fitted to them. Lengths are metres in 3D and pixels in 2D.
//
// Split, ZoneGroups and Cell choose the zones: Cell is a grid cell's width and depth (or height in 2D), zero for two camera views at the widest setting. Target is the object id the cameras follow, and Tag the body tag, group or id the triggers react to. Priority is the trigger priority of the largest zone; smaller zones get higher ones, so a room inside a hall wins. Blend is the incoming blend in seconds, BlendCurve its style, and Damping the follow smoothing rate per second. Offset is the target offset, nil for 0,1,0 in 3D and 0,0 in 2D.
//
// In 3D, FOV, Pitch and Yaw are in degrees: the camera looks down at Pitch from behind the target at Yaw, as NSGo Game's orbit controller places it (yaw 0 puts it toward +Z). Distance is the follow distance a zone gets when its view fits, MinDistance the closest it may come to fit a small zone, TriggerHeight how far above the floor a trigger reaches, and Sample the spacing of the floor samples.
//
// In 2D, ViewWidth and ViewHeight are the viewport in pixels, Zoom the zoom a zone gets when its view fits, MaxZoom the most it may zoom in to fit a small zone, and DeadZone each side's drag margin as a fraction of the view.
type Options struct {
	Split      string
	ZoneGroups []string
	Cell       [2]float64
	Target     string
	Tag        string
	Priority   int
	Blend      float64
	BlendCurve string
	Damping    float64
	Offset     *[3]float64

	FOV           float64
	Pitch         float64
	Yaw           float64
	Distance      float64
	MinDistance   float64
	TriggerHeight float64
	Sample        float64

	ViewWidth  float64
	ViewHeight float64
	Zoom       float64
	MaxZoom    float64
	DeadZone   float64
}

// DefaultOptions returns the defaults of kiln vcams.
func DefaultOptions() Options {
	return Options{
		Split: SplitAuto, ZoneGroups: DefaultZoneGroups, Target: DefaultTarget, Tag: DefaultTag, Priority: DefaultPriority,
		Blend: DefaultBlend, BlendCurve: DefaultBlendCurve, Damping: DefaultDamping,
		FOV: DefaultFOV, Pitch: DefaultPitch, Yaw: DefaultYaw, Distance: DefaultDistance, MinDistance: DefaultMinDistance,
		TriggerHeight: DefaultTriggerHeight, Sample: DefaultSample,
		ViewWidth: DefaultViewWidth, ViewHeight: DefaultViewHeight, Zoom: DefaultZoom, MaxZoom: DefaultMaxZoom, DeadZone: DefaultDeadZone,
	}
}

// Validate reports the first option out of range, named as its flag.
func (o Options) Validate() error {
	finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
	if !slices.Contains(Splits, o.Split) {
		return fmt.Errorf("-split must be one of %s, got %q", strings.Join(Splits, ", "), o.Split)
	}
	if !slices.Contains(BlendCurves, o.BlendCurve) {
		return fmt.Errorf("-blend-curve must be one of %s, got %q", strings.Join(BlendCurves, ", "), o.BlendCurve)
	}
	if strings.TrimSpace(o.Target) == "" {
		return errors.New("-target must name the object the cameras follow")
	}
	for _, f := range []struct {
		name string
		v    float64
		pos  bool
	}{
		{"blend", o.Blend, false}, {"damping", o.Damping, false}, {"distance", o.Distance, true}, {"min-distance", o.MinDistance, true},
		{"trigger-height", o.TriggerHeight, true}, {"sample", o.Sample, true}, {"zoom", o.Zoom, true}, {"max-zoom", o.MaxZoom, true},
		{"cell", o.Cell[0], false}, {"cell", o.Cell[1], false}, {"view", o.ViewWidth, true}, {"view", o.ViewHeight, true},
	} {
		if !finite(f.v) || f.v < 0 || (f.pos && f.v == 0) {
			if f.pos {
				return fmt.Errorf("-%s must be positive and finite, got %v", f.name, f.v)
			}
			return fmt.Errorf("-%s must be >= 0 and finite, got %v", f.name, f.v)
		}
	}
	if (o.Cell[0] == 0) != (o.Cell[1] == 0) {
		return fmt.Errorf("-cell needs both sizes positive, got %v", o.Cell)
	}
	if o.Blend > 60 {
		return fmt.Errorf("-blend must be at most 60 seconds, got %v", o.Blend)
	}
	if !(o.FOV >= 1 && o.FOV <= 179) {
		return fmt.Errorf("-fov must lie in 1..179 degrees, got %v", o.FOV)
	}
	if !(o.Pitch > o.FOV/2+1 && o.Pitch <= 89) {
		return fmt.Errorf("-pitch must lie above half of -fov plus 1 (%v) and at most 89 degrees, so the view's far edge meets the floor, got %v", o.FOV/2+1, o.Pitch)
	}
	if !finite(o.Yaw) {
		return fmt.Errorf("-yaw must be finite, got %v", o.Yaw)
	}
	if o.MinDistance > o.Distance {
		return fmt.Errorf("-min-distance %v must be at most -distance %v", o.MinDistance, o.Distance)
	}
	if o.Zoom > o.MaxZoom {
		return fmt.Errorf("-zoom %v must be at most -max-zoom %v", o.Zoom, o.MaxZoom)
	}
	if !(o.DeadZone >= 0 && o.DeadZone <= 0.5) {
		return fmt.Errorf("-dead-zone must lie in 0..0.5 of the view a side, got %v", o.DeadZone)
	}
	if o.Offset != nil {
		for _, v := range o.Offset {
			if !finite(v) {
				return fmt.Errorf("-offset must be finite, got %v", *o.Offset)
			}
		}
	}
	return nil
}

// offset is o.Offset or the dimension's default.
func (o Options) offset(dim string) [3]float64 {
	if o.Offset != nil {
		return *o.Offset
	}
	if dim == Dim3D {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{}
}

// Rect is an axis-aligned rectangle in the level's plane: X and Z in 3D, X and Y (down) in 2D.
type Rect struct {
	Min [2]float64 `json:"min"`
	Max [2]float64 `json:"max"`
}

func (r Rect) size() [2]float64 { return [2]float64{r.Max[0] - r.Min[0], r.Max[1] - r.Min[1]} }

func (r Rect) center() [2]float64 {
	return [2]float64{0.5 * (r.Min[0] + r.Max[0]), 0.5 * (r.Min[1] + r.Max[1])}
}

func (r Rect) area() float64 { s := r.size(); return math.Max(0, s[0]) * math.Max(0, s[1]) }

func (r Rect) contains(p [2]float64) bool {
	return p[0] >= r.Min[0] && p[0] <= r.Max[0] && p[1] >= r.Min[1] && p[1] <= r.Max[1]
}

func (r Rect) intersect(s Rect) Rect {
	return Rect{Min: [2]float64{math.Max(r.Min[0], s.Min[0]), math.Max(r.Min[1], s.Min[1])}, Max: [2]float64{math.Min(r.Max[0], s.Max[0]), math.Min(r.Max[1], s.Max[1])}}
}

func (r Rect) union(s Rect) Rect {
	return Rect{Min: [2]float64{math.Min(r.Min[0], s.Min[0]), math.Min(r.Min[1], s.Min[1])}, Max: [2]float64{math.Max(r.Max[0], s.Max[0]), math.Max(r.Max[1], s.Max[1])}}
}

func emptyRect() Rect {
	return Rect{Min: [2]float64{math.Inf(1), math.Inf(1)}, Max: [2]float64{math.Inf(-1), math.Inf(-1)}}
}

func (r Rect) empty() bool { return !(r.Max[0] > r.Min[0] && r.Max[1] > r.Min[1]) }

// Box is an axis-aligned box in world space; a 2D box has Z 0.
type Box struct {
	Min [3]float64 `json:"min"`
	Max [3]float64 `json:"max"`
}

func (b Box) center() [3]float64 {
	return [3]float64{0.5 * (b.Min[0] + b.Max[0]), 0.5 * (b.Min[1] + b.Max[1]), 0.5 * (b.Min[2] + b.Max[2])}
}

func (b Box) size() [3]float64 {
	return [3]float64{b.Max[0] - b.Min[0], b.Max[1] - b.Min[1], b.Max[2] - b.Min[2]}
}

// overlaps reports whether b and c share a volume (an area in 2D) of positive size.
func (b Box) overlaps(c Box, dims int) bool {
	const eps = 1e-6
	for k := range dims {
		if math.Min(b.Max[k], c.Max[k])-math.Max(b.Min[k], c.Min[k]) <= eps {
			return false
		}
	}
	return true
}

func (b Box) containsPoint(p [3]float64, dims int) bool {
	for k := range dims {
		if p[k] < b.Min[k] || p[k] > b.Max[k] {
			return false
		}
	}
	return true
}

// Area is a zone object read from the level: its name, the object it came from, its rectangle in the plane and, for a 3D zone object, the heights it spans.
type Area struct {
	Name   string
	Object string
	Rect   Rect
	Y      *[2]float64
}

// Camera is a zone's fitted camera. In 3D, Distance, FOV, Pitch and Yaw are the orbit's settings and Height how far above the floor the camera stands; in 2D, Zoom is the follow2d zoom and DeadZone each side's margin. View is the width and depth (or height) of what the camera shows, on the floor in 3D.
type Camera struct {
	Kind     string     `json:"kind"`
	Distance float64    `json:"distance,omitempty"`
	FOV      float64    `json:"fov,omitempty"`
	Pitch    float64    `json:"pitch,omitempty"`
	Yaw      float64    `json:"yaw,omitempty"`
	Height   float64    `json:"height,omitempty"`
	Zoom     float64    `json:"zoom,omitempty"`
	DeadZone float64    `json:"deadZone,omitempty"`
	Offset   [3]float64 `json:"offset"`
	View     [2]float64 `json:"view"`
}

// Zone is one camera zone. Area is its rectangle and Walk the walkable bounds inside it, which the view keeps within; Cells counts its floor samples and Floor the heights they span in 3D. VCam, Trigger and Confiner are the ids of the objects Apply writes, Priority the trigger's priority, Trigger and Confiner boxes their volumes: in 3D the confiner holds the camera's position, in 2D it bounds the view. Fits is false when even the closest camera shows more than Walk, and Reached counts the floor samples where the zone's trigger is the one that wins.
type Zone struct {
	Name        string      `json:"name"`
	Source      string      `json:"source"`
	Object      string      `json:"object,omitempty"`
	Area        Rect        `json:"area"`
	Walk        Rect        `json:"walk"`
	Cells       int         `json:"cells"`
	Floor       *[2]float64 `json:"floor,omitempty"`
	VCam        string      `json:"vcam"`
	TriggerID   string      `json:"triggerId"`
	ConfinerID  string      `json:"confinerId"`
	Priority    int         `json:"priority"`
	Trigger     Box         `json:"trigger"`
	Confiner    Box         `json:"confiner"`
	Camera      Camera      `json:"camera"`
	Fits        bool        `json:"fits"`
	Reached     int         `json:"reached"`
	floorPoints [][3]float64
	span        *[2]float64
	region      int
}

// Volume is a vcam_trigger volume in the level, one Apply writes or one the scene already had: the trigger object's id, the vcam it raises, its effective priority, its box and its order among the triggers.
type Volume struct {
	ID       string
	VCam     string
	Priority int
	Box      Box
	order    int
}

// Tie is a pair of triggers that overlap with the same priority: NSGo Game's director then keeps the vcam listed first in the scene, whichever trigger the player entered last.
type Tie struct {
	A        string `json:"a"`
	B        string `json:"b"`
	Priority int    `json:"priority"`
	Overlap  Box    `json:"overlap"`
}

// Result is the report of Plan: the split it took, with Cell the cell size of a grid split, the floor, the zones and the tied triggers.
type Result struct {
	Version   int         `json:"version"`
	Dimension string      `json:"dimension"`
	Split     string      `json:"split"`
	Cell      *[2]float64 `json:"cell,omitempty"`
	Floor     FloorInfo   `json:"floor"`
	Zones     []Zone      `json:"zones"`
	Ties      []Tie       `json:"ties"`
	Target    string      `json:"target"`
	Tag       string      `json:"tag"`
	opt       Options
	route     func(a, b [3]float64) [][3]float64
}

// FloorInfo summarizes the floor: its samples, walkable regions and bounds.
type FloorInfo struct {
	Cells   int  `json:"cells"`
	Regions int  `json:"regions"`
	Bounds  Rect `json:"bounds"`
}

// Plan splits floor into zones, fits each a camera, a confiner and a trigger, and checks them against existing, the vcam_trigger volumes the level already has. areas are the level's zone objects.
func Plan(floor *Floor, areas []Area, existing []Volume, o Options) (*Result, []diag.Diagnostic, error) {
	if err := o.Validate(); err != nil {
		return nil, nil, err
	}
	if floor == nil || len(floor.Cells) == 0 {
		return nil, nil, errors.New("vcams: the level has no walkable floor")
	}
	res := &Result{Version: Version, Dimension: floor.Dim, Zones: []Zone{}, Ties: []Tie{}, Target: o.Target, Tag: o.Tag, opt: o, route: floor.route,
		Floor: FloorInfo{Cells: len(floor.Cells), Regions: floor.Regions, Bounds: floor.Bounds}}
	split := o.Split
	if split == SplitAuto {
		switch {
		case len(areas) > 0:
			split = SplitZones
		case floor.Regions > 1:
			split = SplitRegions
		default:
			split = SplitGrid
		}
	}
	if split == SplitZones && len(areas) == 0 {
		return nil, nil, fmt.Errorf("-split zones needs zone objects in a group named %s", strings.Join(o.ZoneGroups, ", "))
	}
	res.Split = split
	switch split {
	case SplitZones:
		for _, a := range areas {
			res.Zones = append(res.Zones, Zone{Name: a.Name, Source: SourceObject, Object: a.Object, Area: a.Rect, span: a.Y})
		}
	case SplitRegions:
		bounds := make([]Rect, floor.Regions)
		for i := range bounds {
			bounds[i] = emptyRect()
		}
		for _, c := range floor.Cells {
			bounds[c.Region] = bounds[c.Region].union(c.Rect)
		}
		for i, b := range bounds {
			if !b.empty() {
				res.Zones = append(res.Zones, Zone{Name: fmt.Sprintf("region_%d", i), Source: SourceRegion, Area: b, region: i})
			}
		}
	case SplitGrid:
		cell := o.Cell
		if cell[0] == 0 {
			v := res.view(floor.Dim, o.Distance, o.Zoom)
			cell = [2]float64{2 * v[0], 2 * v[1]}
		}
		b := floor.Bounds
		s := b.size()
		nx, ny := max(1, int(math.Floor(s[0]/cell[0]+1e-9))), max(1, int(math.Floor(s[1]/cell[1]+1e-9)))
		if nx*ny > 4*MaxZones {
			return nil, nil, fmt.Errorf("-cell %gx%g splits the %.4gx%.4g floor into %d cells; give a larger -cell", cell[0], cell[1], s[0], s[1], nx*ny)
		}
		w, h := s[0]/float64(nx), s[1]/float64(ny)
		res.Cell = &[2]float64{round4(w), round4(h)}
		for j := range ny {
			for i := range nx {
				r := Rect{Min: [2]float64{b.Min[0] + float64(i)*w, b.Min[1] + float64(j)*h}, Max: [2]float64{b.Min[0] + float64(i+1)*w, b.Min[1] + float64(j+1)*h}}
				if i == nx-1 {
					r.Max[0] = b.Max[0]
				}
				if j == ny-1 {
					r.Max[1] = b.Max[1]
				}
				res.Zones = append(res.Zones, Zone{Name: fmt.Sprintf("cell_%d_%d", i, j), Source: SourceGrid, Area: r})
			}
		}
	}

	// Each floor sample belongs to the first zone holding it; grid cells and regions without one are dropped.
	taken := make([]bool, len(floor.Cells))
	kept := res.Zones[:0]
	for _, z := range res.Zones {
		walk := emptyRect()
		var lo, hi = math.Inf(1), math.Inf(-1)
		for ci, c := range floor.Cells {
			ctr := c.Rect.center()
			if !z.Area.contains(ctr) || (z.span != nil && (c.Y < z.span[0] || c.Y > z.span[1])) {
				continue
			}
			if z.Source != SourceObject && taken[ci] {
				continue
			}
			if z.Source == SourceRegion && c.Region != z.region {
				continue
			}
			taken[ci] = true
			z.Cells++
			walk = walk.union(c.Rect.intersect(z.Area))
			lo, hi = math.Min(lo, c.Y), math.Max(hi, c.Y)
			z.floorPoints = append(z.floorPoints, [3]float64{ctr[0], c.Y, ctr[1]})
		}
		if z.Cells == 0 {
			if z.Source != SourceObject {
				continue
			}
			walk = z.Area
		}
		z.Walk = walk
		if floor.Dim == Dim3D {
			switch {
			case z.Cells > 0:
				z.Floor = &[2]float64{round4(lo), round4(hi)}
			case z.span != nil:
				z.Floor = &[2]float64{z.span[0], z.span[0]}
			default:
				z.Floor = &[2]float64{floor.Bounds3DY[0], floor.Bounds3DY[0]}
			}
		}
		kept = append(kept, z)
	}
	res.Zones = kept
	if len(res.Zones) == 0 {
		return nil, nil, errors.New("vcams: no zone holds any walkable floor")
	}
	if len(res.Zones) > MaxZones {
		return nil, nil, fmt.Errorf("vcams: %d zones are more than %d; give a larger -cell", len(res.Zones), MaxZones)
	}
	if err := res.name(); err != nil {
		return nil, nil, err
	}

	// Smaller zones win: the largest zone's trigger has Priority, each smaller one one more.
	order := make([]int, len(res.Zones))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(res.Zones[b].Area.area(), res.Zones[a].Area.area()) })
	for rank, i := range order {
		res.Zones[i].Priority = o.Priority + rank
	}

	var ds []diag.Diagnostic
	for i := range res.Zones {
		z := &res.Zones[i]
		if floor.Dim == Dim3D {
			res.fit3D(z)
		} else {
			res.fit2D(z)
		}
		if !z.Fits {
			ds = append(ds, res.tooSmall(z))
		}
	}

	// Triggers: the scene's own first, in document order, then the zones'.
	vols := slices.Clone(existing)
	for i := range vols {
		vols[i].order = i
	}
	for _, z := range res.Zones {
		vols = append(vols, Volume{ID: z.TriggerID, VCam: z.VCam, Priority: z.Priority, Box: z.Trigger, order: len(vols)})
	}
	dims := 3
	if floor.Dim == Dim2D {
		dims = 2
	}
	for i := range vols {
		for j := i + 1; j < len(vols); j++ {
			a, b := vols[i], vols[j]
			if a.VCam == b.VCam || a.Priority != b.Priority || !a.Box.overlaps(b.Box, dims) {
				continue
			}
			ov := Box{}
			for k := range 3 {
				ov.Min[k], ov.Max[k] = round4(math.Max(a.Box.Min[k], b.Box.Min[k])), round4(math.Min(a.Box.Max[k], b.Box.Max[k]))
			}
			res.Ties = append(res.Ties, Tie{A: a.ID, B: b.ID, Priority: a.Priority, Overlap: ov})
			ds = append(ds, diag.Diagnostic{Severity: diag.Warning, Stage: diag.StageInspect, Code: diag.CodeVCamTriggerTie, Field: "triggers." + b.ID,
				Message: fmt.Sprintf("triggers %q and %q overlap with priority %d, so where both hold the player the vcam listed first wins, not the one entered last", a.ID, b.ID, a.Priority),
				Fix:     "give one trigger a higher priority, or make them meet without overlapping"})
		}
	}
	for i := range res.Zones {
		z := &res.Zones[i]
		for _, p := range z.floorPoints {
			q := p
			if dims == 3 {
				q[1] += 0.5
			} else {
				q = [3]float64{p[0], p[2], 0}
			}
			if winner(vols, q, dims) == z.TriggerID {
				z.Reached++
			}
		}
	}
	// A floor sample is reached by a zone when its trigger wins there; floor no zone's area holds still counts toward the triggers that cover it.
	for ci, c := range floor.Cells {
		if taken[ci] {
			continue
		}
		ctr := c.Rect.center()
		q := [3]float64{ctr[0], c.Y + 0.5, ctr[1]}
		if dims == 2 {
			q = [3]float64{ctr[0], ctr[1], 0}
		}
		w := winner(vols, q, dims)
		for i := range res.Zones {
			if res.Zones[i].TriggerID == w {
				res.Zones[i].Reached++
			}
		}
	}
	for i := range res.Zones {
		z := &res.Zones[i]
		if z.Reached > 0 {
			continue
		}
		why := "its trigger covers no walkable floor"
		if z.Cells > 0 {
			why = "triggers of a higher priority, or listed first at the same priority, cover all of its floor"
		}
		ds = append(ds, diag.Diagnostic{Severity: diag.Warning, Stage: diag.StageInspect, Code: diag.CodeVCamZoneUnreached, Field: "zones." + z.Name,
			Message: fmt.Sprintf("zone %q's camera never activates: %s", z.Name, why), Fix: "move or resize the zone over floor the player walks on, or lower the triggers that hide it"})
	}
	return res, ds, nil
}

// winner is the trigger whose vcam the director picks for a body at p: the highest priority among the triggers holding p, the first on a tie.
func winner(vols []Volume, p [3]float64, dims int) string {
	best := -1
	for i, v := range vols {
		if !v.Box.containsPoint(p, dims) {
			continue
		}
		if best < 0 || v.Priority > vols[best].Priority {
			best = i
		}
	}
	if best < 0 {
		return ""
	}
	return vols[best].ID
}

// name gives every zone a unique object-safe name and its objects' ids.
func (r *Result) name() error {
	seen := map[string]int{}
	for i := range r.Zones {
		z := &r.Zones[i]
		n := safeID(z.Name)
		if seen[n]++; seen[n] > 1 {
			n = fmt.Sprintf("%s_%d", n, seen[n])
		}
		z.Name = n
		z.VCam = "vcam_" + n
		z.TriggerID = z.VCam + "_trigger"
		z.ConfinerID = z.VCam + "_confiner"
	}
	return nil
}

func safeID(s string) string {
	b := []byte(strings.TrimSpace(s))
	for i, c := range b {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-') {
			b[i] = '_'
		}
	}
	if len(b) == 0 {
		return "zone"
	}
	return string(b)
}

func (r *Result) tooSmall(z *Zone) diag.Diagnostic {
	s := z.Walk.size()
	what := fmt.Sprintf("-min-distance %g", r.opt.MinDistance)
	if r.Dimension == Dim2D {
		what = fmt.Sprintf("-max-zoom %g", r.opt.MaxZoom)
	}
	return diag.Diagnostic{Severity: diag.Warning, Stage: diag.StageInspect, Code: diag.CodeVCamZoneTooSmall, Field: "zones." + z.Name,
		Message: fmt.Sprintf("zone %q's walkable area is %.4g x %.4g, smaller than the %.4g x %.4g its camera shows at %s, so its confiner cannot keep the view inside it", z.Name, s[0], s[1], z.Camera.View[0], z.Camera.View[1], what),
		Fix:     "merge the zone with a neighbour or enlarge it, or lower -min-distance or -fov (3D) or raise -max-zoom (2D)"}
}

// view is the size of what a camera at distance d (3D) or zoom z (2D) shows: in 3D the bounds of its footprint on the floor.
func (r *Result) view(dim string, d, zoom float64) [2]float64 {
	if dim == Dim2D {
		return [2]float64{r.opt.ViewWidth / zoom, r.opt.ViewHeight / zoom}
	}
	lo, hi := r.footprint(d)
	return [2]float64{hi[0] - lo[0], hi[1] - lo[1]}
}

// footprint is the bounds in X and Z of the floor a 3D camera at distance d shows, relative to the target's feet on a flat floor: its rays at the top and bottom of the view meet the floor at depression angles pitch ∓ fov/2, and the far edge is the widest.
func (r *Result) footprint(d float64) (lo, hi [2]float64) {
	o := r.opt
	off := o.offset(Dim3D)
	rad := math.Pi / 180
	p, a := o.Pitch*rad, o.FOV/2*rad
	h := off[1] + d*math.Sin(p)
	back := d * math.Cos(p)
	far := h/math.Tan(p-a) - back
	near := h/math.Tan(p+a) - back
	slant := h / math.Sin(p-a)
	half := slant * math.Cos(a) * Aspect * math.Tan(a)
	// The camera looks along forward, away from the side yaw puts it on.
	sy, cy := math.Sincos(o.Yaw * rad)
	fwd := [2]float64{-sy, -cy}
	right := [2]float64{cy, -sy}
	lo, hi = [2]float64{math.Inf(1), math.Inf(1)}, [2]float64{math.Inf(-1), math.Inf(-1)}
	for _, f := range []float64{near, far} {
		for _, s := range []float64{-half, half} {
			for k := range 2 {
				v := off[2*k] + f*fwd[k] + s*right[k]
				lo[k], hi[k] = math.Min(lo[k], v), math.Max(hi[k], v)
			}
		}
	}
	return lo, hi
}

// fit3D picks the farthest distance up to Distance whose footprint fits the zone's walkable bounds, and the confiner holding the camera where the footprint stays inside them.
func (r *Result) fit3D(z *Zone) {
	o := r.opt
	ws := z.Walk.size()
	fits := func(d float64) bool {
		v := r.view(Dim3D, d, 0)
		return v[0] <= ws[0]+1e-9 && v[1] <= ws[1]+1e-9
	}
	d := o.Distance
	z.Fits = true
	switch {
	case fits(d):
	case !fits(o.MinDistance):
		d, z.Fits = o.MinDistance, false
	default:
		lo, hi := o.MinDistance, o.Distance
		for range 60 {
			mid := 0.5 * (lo + hi)
			if fits(mid) {
				lo = mid
			} else {
				hi = mid
			}
		}
		d = math.Floor(lo*1e4) / 1e4
	}
	off := o.offset(Dim3D)
	rad := math.Pi / 180
	sy, cy := math.Sincos(o.Yaw * rad)
	back := d * math.Cos(o.Pitch*rad)
	height := off[1] + d*math.Sin(o.Pitch*rad)
	cam := [2]float64{off[0] + back*sy, off[2] + back*cy}
	flo, fhi := r.footprint(d)
	z.Camera = Camera{Kind: KindOrbit, Distance: round4(d), FOV: o.FOV, Pitch: o.Pitch, Yaw: o.Yaw, Height: round4(height), Offset: off,
		View: [2]float64{round4(fhi[0] - flo[0]), round4(fhi[1] - flo[1])}}
	// The target's feet may stand where the footprint stays in the walkable bounds; the confiner is that range moved to the camera.
	var lo, hi [2]float64
	for k := range 2 {
		lo[k], hi[k] = z.Walk.Min[k]-flo[k], z.Walk.Max[k]-fhi[k]
		if lo[k] > hi[k] {
			m := 0.5 * (lo[k] + hi[k])
			lo[k], hi[k] = m, m
		}
		lo[k], hi[k] = lo[k]+cam[k], hi[k]+cam[k]
	}
	fy := *z.Floor
	z.Confiner = boxOf(lo[0], fy[0]+height, lo[1], hi[0], fy[1]+height, hi[1])
	ty := [2]float64{fy[0] - 0.5, fy[1] + o.TriggerHeight}
	if z.span != nil {
		ty = *z.span
	}
	z.Trigger = boxOf(z.Area.Min[0], ty[0], z.Area.Min[1], z.Area.Max[0], ty[1], z.Area.Max[1])
}

// fit2D picks the zoom from Zoom up to MaxZoom at which the view fits the zone's walkable bounds, which the confiner then bounds the view by.
func (r *Result) fit2D(z *Zone) {
	o := r.opt
	ws := z.Walk.size()
	need := math.Max(o.ViewWidth/ws[0], o.ViewHeight/ws[1])
	zoom := math.Max(o.Zoom, math.Ceil(need*1e4)/1e4)
	z.Fits = zoom <= o.MaxZoom+1e-9
	if !z.Fits {
		zoom = o.MaxZoom
	}
	off := o.offset(Dim2D)
	z.Camera = Camera{Kind: KindFollow2D, Zoom: round4(zoom), DeadZone: o.DeadZone, Offset: off,
		View: [2]float64{round4(o.ViewWidth / zoom), round4(o.ViewHeight / zoom)}}
	z.Confiner = Box{Min: [3]float64{round4(z.Walk.Min[0]), round4(z.Walk.Min[1]), 0}, Max: [3]float64{round4(z.Walk.Max[0]), round4(z.Walk.Max[1]), 0}}
	z.Trigger = Box{Min: [3]float64{round4(z.Area.Min[0]), round4(z.Area.Min[1]), 0}, Max: [3]float64{round4(z.Area.Max[0]), round4(z.Area.Max[1]), 0}}
}

// boxOf is the box from x0, y0, z0 to x1, y1, z1, rounded.
func boxOf(x0, y0, z0, x1, y1, z1 float64) Box {
	return Box{Min: [3]float64{round4(x0), round4(y0), round4(z0)}, Max: [3]float64{round4(x1), round4(y1), round4(z1)}}
}

func round4(v float64) float64 {
	r := math.Round(v*1e4) / 1e4
	if r == 0 {
		return 0
	}
	return r
}

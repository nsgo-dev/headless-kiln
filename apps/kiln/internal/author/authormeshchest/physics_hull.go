package authormeshchest

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultPhysicsHullResolution is the default voxel grid resolution along the longest axis for boxes mode.
	DefaultPhysicsHullResolution = 12
	// MinPhysicsHullResolution is the minimum voxel grid resolution for boxes mode.
	MinPhysicsHullResolution = 2
	// MaxPhysicsHullResolution is the maximum voxel grid resolution for boxes mode.
	MaxPhysicsHullResolution = 64

	// DefaultPhysicsHullMaxBoxes is the default maximum number of axis-aligned boxes in boxes mode.
	DefaultPhysicsHullMaxBoxes = 16
	// MaxPhysicsHullBoxes is the upper bound for -max-boxes.
	MaxPhysicsHullBoxes = 256

	// DefaultPhysicsHullName is the default base name for exported collider nodes.
	DefaultPhysicsHullName = "collider"

	// MinPhysicsHullSegments and MaxPhysicsHullSegments bound the radial segments of sphere, capsule and cylinder colliders.
	MinPhysicsHullSegments = 4
	MaxPhysicsHullSegments = 128
	// DefaultPhysicsHullSegments is the radial segment count of capsule and cylinder colliders when none is given.
	DefaultPhysicsHullSegments = 16
)

// PhysicsHullMode selects the game-engine physics collision hull generation algorithm.
type PhysicsHullMode string

const (
	PhysicsHullModeConvex  PhysicsHullMode = "convex"
	PhysicsHullModeBoxes   PhysicsHullMode = "boxes"
	PhysicsHullModeBox     PhysicsHullMode = "box"
	PhysicsHullModeCapsule PhysicsHullMode = "capsule"
	PhysicsHullModeSphere  PhysicsHullMode = "sphere"
	// PhysicsHullModeCylinder fits a tight capped cylinder along an axis.
	PhysicsHullModeCylinder PhysicsHullMode = "cylinder"
	// PhysicsHullModeOBB fits a box oriented along the principal axes of the vertices.
	PhysicsHullModeOBB PhysicsHullMode = "obb"
	// PhysicsHullModeDecompose splits a concave mesh into several convex hulls that waste less space than one.
	PhysicsHullModeDecompose PhysicsHullMode = "decompose"
	// PhysicsHullModeOrientedBoxes covers the pieces PhysicsHullModeDecompose would split the mesh into with oriented boxes.
	PhysicsHullModeOrientedBoxes PhysicsHullMode = "oriented-boxes"
	// PhysicsHullModeCapsules covers those pieces with capsules and spheres.
	PhysicsHullModeCapsules PhysicsHullMode = "capsules"
)

// ParsePhysicsHullMode validates and normalizes a -mode flag value.
func ParsePhysicsHullMode(s string) (PhysicsHullMode, error) {
	switch m := PhysicsHullMode(strings.ToLower(strings.TrimSpace(s))); m {
	case PhysicsHullModeDecompose, PhysicsHullModeOrientedBoxes, PhysicsHullModeCapsules:
		return m, nil
	case "", PhysicsHullModeConvex:
		return PhysicsHullModeConvex, nil
	case PhysicsHullModeBoxes:
		return PhysicsHullModeBoxes, nil
	case PhysicsHullModeBox:
		return PhysicsHullModeBox, nil
	case PhysicsHullModeCapsule:
		return PhysicsHullModeCapsule, nil
	case PhysicsHullModeSphere:
		return PhysicsHullModeSphere, nil
	case PhysicsHullModeCylinder:
		return PhysicsHullModeCylinder, nil
	case PhysicsHullModeOBB:
		return PhysicsHullModeOBB, nil
	default:
		return "", fmt.Errorf("unknown mode %q (want convex, decompose, boxes, oriented-boxes, capsules, box, obb, capsule, cylinder or sphere)", s)
	}
}

// ParsePhysicsHullAxis validates an -axis flag value: auto (or empty) picks the tightest axis, x, y or z fixes it.
func ParsePhysicsHullAxis(s string) (string, error) {
	switch a := strings.ToLower(strings.TrimSpace(s)); a {
	case "", "auto":
		return "auto", nil
	case "x", "y", "z":
		return a, nil
	default:
		return "", fmt.Errorf("unknown axis %q (want auto, x, y or z)", s)
	}
}

// PhysicsHullOptions configures GeneratePhysicsHull and GeneratePhysicsHullBuilt.
type PhysicsHullOptions struct {
	Mode PhysicsHullMode
	// Resolution is the voxels along the longest axis of the modes that voxelize; 0 is DefaultPhysicsHullResolution for boxes and DefaultProxyResolution for decompose, oriented-boxes and capsules.
	Resolution int
	// MaxHulls bounds the colliders of decompose, oriented-boxes and capsules (0 means DefaultProxyMaxHulls), for each part with PerPart.
	MaxHulls int
	// MaxHullVerts bounds the vertices of each convex hull of decompose (0 means DefaultProxyMaxHullVerts) and convex (0 keeps the exact hull).
	MaxHullVerts int
	// Concavity is the share of a collider's volume that may be empty before decompose, oriented-boxes and capsules split it.
	Concavity float64
	// Prefix starts each collider's name instead of the UCX, UBX, UCP or USP its type has in Unreal.
	Prefix   string
	MaxBoxes int
	Margin   float64
	PerPart  bool
	Name     string
	// Axis is the axis of capsule and cylinder colliders: auto (or empty) picks the tightest of X, Y, Z and the principal axis, x, y or z fixes it.
	Axis string
	// Segments is the radial segment count of sphere, capsule and cylinder colliders; 0 keeps the defaults: an icosphere for spheres and 16 segments for capsules and cylinders.
	Segments int
}

// DefaultPhysicsHullOptions returns the default physics hull generator options.
func DefaultPhysicsHullOptions() PhysicsHullOptions {
	return PhysicsHullOptions{
		Mode:       PhysicsHullModeConvex,
		Resolution: DefaultPhysicsHullResolution,
		MaxBoxes:   DefaultPhysicsHullMaxBoxes,
		Margin:     0,
		PerPart:    false,
		Name:       DefaultPhysicsHullName,
	}
}

// PhysicsHullBounds is a world-space axis-aligned bounding box.
type PhysicsHullBounds struct {
	Min [3]float64 `json:"min"`
	Max [3]float64 `json:"max"`
}

// PhysicsHullEntry describes one generated physics collider primitive or convex hull.
type PhysicsHullEntry struct {
	Type       string     `json:"type"`
	Name       string     `json:"name"`
	Center     [3]float64 `json:"center"`
	Extents    [3]float64 `json:"extents"`
	Axis       [3]float64 `json:"axis,omitempty"`
	Radius     float64    `json:"radius,omitempty"`
	HalfHeight float64    `json:"halfHeight,omitempty"`
	Height     float64    `json:"height,omitempty"`
	// Rotation is the xyzw quaternion that turns the collider's local axes into world space, set for obb colliders whose Extents run along those local axes.
	Rotation []float64 `json:"rotation,omitempty"`
	Volume   float64   `json:"volume"`
	// Concavity is the share of a decompose, oriented-boxes or capsules collider's volume the mesh does not fill.
	Concavity float64           `json:"concavity,omitempty"`
	Vertices  int               `json:"vertices"`
	Triangles int               `json:"triangles"`
	Bounds    PhysicsHullBounds `json:"bounds"`

	verts []phullVec3
	tris  [][3]int
}

// PhysicsHullReport summarizes the generated physics colliders and their engine-ready parameters.
type PhysicsHullReport struct {
	Mode              PhysicsHullMode   `json:"mode"`
	HullsCount        int               `json:"hullsCount"`
	InputTriangles    int               `json:"inputTriangles"`
	ColliderTriangles int               `json:"colliderTriangles"`
	InputBounds       PhysicsHullBounds `json:"inputBounds"`
	ColliderBounds    PhysicsHullBounds `json:"colliderBounds"`
	ColliderVolume    float64           `json:"colliderVolume"`
	// SingleHullVolume is the volume of the convex hull, or with PerPart the convex hulls, that decompose, oriented-boxes and capsules split up.
	SingleHullVolume float64 `json:"singleHullVolume,omitempty"`
	// MeshVolume estimates the input's enclosed volume, or its bounding-box volume when the mesh is open.
	MeshVolume float64 `json:"meshVolume"`
	// Tightness is MeshVolume divided by ColliderVolume: 1 is a perfect fit, lower values waste space.
	Tightness float64            `json:"tightness"`
	Hulls     []PhysicsHullEntry `json:"hulls"`
}

// PhysicsHullResult holds the generated multi-node collider scene and its report.
type PhysicsHullResult struct {
	Built  *scenemodel.Built
	Report PhysicsHullReport
}

func phullNormalizeOptions(opts PhysicsHullOptions) (PhysicsHullOptions, error) {
	mode, err := ParsePhysicsHullMode(string(opts.Mode))
	if err != nil {
		return PhysicsHullOptions{}, err
	}
	opts.Mode = mode
	lo, hi, def := PhysicsHullResolutions(opts.Mode)
	if opts.Resolution == 0 {
		opts.Resolution = def
	}
	if opts.Resolution < lo || opts.Resolution > hi {
		return PhysicsHullOptions{}, fmt.Errorf("physics hull: resolution must be between %d and %d, got %d", lo, hi, opts.Resolution)
	}
	opts.Prefix = strings.TrimRight(strings.TrimSpace(opts.Prefix), "_")
	if opts.MaxBoxes == 0 {
		opts.MaxBoxes = DefaultPhysicsHullMaxBoxes
	}
	if opts.MaxBoxes < 1 || opts.MaxBoxes > MaxPhysicsHullBoxes {
		return PhysicsHullOptions{}, fmt.Errorf("physics hull: max-boxes must be between 1 and %d, got %d", MaxPhysicsHullBoxes, opts.MaxBoxes)
	}
	if opts.Mode == PhysicsHullModeConvex && opts.MaxHullVerts != 0 && (opts.MaxHullVerts < MinProxyHullVerts || opts.MaxHullVerts > MaxProxyHullVerts) {
		return PhysicsHullOptions{}, fmt.Errorf("physics hull: max-hull-verts must be between %d and %d, got %d", MinProxyHullVerts, MaxProxyHullVerts, opts.MaxHullVerts)
	}
	if math.IsNaN(opts.Margin) || math.IsInf(opts.Margin, 0) || opts.Margin < 0 {
		return PhysicsHullOptions{}, fmt.Errorf("physics hull: margin must be >= 0, got %v", opts.Margin)
	}
	if opts.Axis, err = ParsePhysicsHullAxis(opts.Axis); err != nil {
		return PhysicsHullOptions{}, fmt.Errorf("physics hull: %w", err)
	}
	if opts.Segments != 0 && (opts.Segments < MinPhysicsHullSegments || opts.Segments > MaxPhysicsHullSegments) {
		return PhysicsHullOptions{}, fmt.Errorf("physics hull: segments must be between %d and %d, got %d", MinPhysicsHullSegments, MaxPhysicsHullSegments, opts.Segments)
	}
	opts.Name = phullSanitizeName(opts.Name)
	return opts, nil
}

// PhysicsHullResolutions returns the smallest, largest and default voxel resolution of mode.
func PhysicsHullResolutions(mode PhysicsHullMode) (lo, hi, def int) {
	if _, ok := phullProxyMode(mode); ok {
		return MinProxyResolution, MaxProxyResolution, DefaultProxyResolution
	}
	return MinPhysicsHullResolution, MaxPhysicsHullResolution, DefaultPhysicsHullResolution
}

func phullSanitizeName(s string) string {
	var b strings.Builder
	prevUnder := false
	for _, r := range strings.TrimSpace(s) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			prevUnder = false
		case !prevUnder && b.Len() > 0:
			b.WriteByte('_')
			prevUnder = true
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		return DefaultPhysicsHullName
	}
	return out
}

// GeneratePhysicsHull generates game-engine physics colliders for all visible geometry in sc.
func GeneratePhysicsHull(sc *sceneclothedit1.Scene, opts PhysicsHullOptions) (*PhysicsHullResult, error) {
	if sc == nil || sc.Built == nil {
		return nil, errors.New("physics hull: scene has no built geometry")
	}
	return GeneratePhysicsHullBuilt(sc.Built, opts)
}

// GeneratePhysicsHullBuilt generates game-engine physics colliders for all visible drawables in built.
func GeneratePhysicsHullBuilt(built *scenemodel.Built, opts PhysicsHullOptions) (*PhysicsHullResult, error) {
	opts, err := phullNormalizeOptions(opts)
	if err != nil {
		return nil, err
	}
	if built == nil {
		return nil, errors.New("physics hull: built scene is nil")
	}

	tris, inputBB := phullExtractTriangles(built)
	if len(tris) == 0 {
		return nil, errors.New("physics hull: input mesh has no triangles")
	}

	var groups [][]phullTri
	if opts.PerPart {
		groups = phullSplitLooseParts(tris)
	} else {
		groups = [][]phullTri{tris}
	}

	var entries []PhysicsHullEntry
	singleVol := 0.0
	for _, group := range groups {
		verts := phullCollectGroupVerts(group)
		if len(verts) == 0 {
			continue
		}
		switch opts.Mode {
		case PhysicsHullModeConvex:
			e := phullBuildConvexEntry(verts, opts.Margin, opts.MaxHullVerts)
			entries = append(entries, e)
		case PhysicsHullModeBox:
			e := phullBuildBoxEntry(phullPointsBBox(verts), opts.Margin)
			entries = append(entries, e)
		case PhysicsHullModeBoxes:
			boxes := phullVoxelizeBoxes(group, opts.Resolution, opts.MaxBoxes, opts.Margin)
			for _, bb := range boxes {
				entries = append(entries, phullBuildBoxEntry(bb, 0))
			}
		case PhysicsHullModeSphere:
			e := phullBuildSphereEntry(verts, opts.Margin, opts.Segments)
			entries = append(entries, e)
		case PhysicsHullModeCapsule:
			e := phullBuildCapsuleEntry(verts, opts.Margin, opts.Axis, opts.Segments)
			entries = append(entries, e)
		case PhysicsHullModeCylinder:
			entries = append(entries, phullBuildCylinderEntry(verts, opts.Margin, opts.Axis, opts.Segments))
		case PhysicsHullModeOBB:
			entries = append(entries, phullBuildOBBEntry(verts, opts.Margin))
		case PhysicsHullModeDecompose, PhysicsHullModeOrientedBoxes, PhysicsHullModeCapsules:
			es, vol, err := phullDecompose(group, opts)
			if err != nil {
				return nil, err
			}
			entries = append(entries, es...)
			singleVol += vol
		}
	}

	if len(entries) == 0 {
		return nil, errors.New("physics hull: no colliders generated")
	}

	// Assign Unreal/Unity/Godot-friendly names deterministically.
	colliderBB := phullEmptyBBox()
	colliderTris := 0
	colliderVol := 0.0
	for i := range entries {
		prefix := opts.Prefix
		if prefix == "" {
			prefix = phullNodePrefix(PhysicsHullMode(entries[i].Type))
		}
		entries[i].Name = fmt.Sprintf("%s_%s_%02d", prefix, opts.Name, i)
		for _, v := range entries[i].verts {
			colliderBB.expand(v)
		}
		colliderTris += entries[i].Triangles
		colliderVol += entries[i].Volume
	}

	outBuilt, err := phullBuildScene(entries)
	if err != nil {
		return nil, err
	}

	meshVol := phullEstimateMeshVolume(tris, inputBB)
	tightness := 0.0
	if colliderVol > 1e-12 {
		tightness = meshVol / colliderVol
	}
	report := PhysicsHullReport{
		Mode:              opts.Mode,
		HullsCount:        len(entries),
		InputTriangles:    len(tris),
		ColliderTriangles: colliderTris,
		InputBounds:       phullToBounds(inputBB),
		ColliderBounds:    phullToBounds(colliderBB),
		ColliderVolume:    phullRound6(colliderVol),
		SingleHullVolume:  phullRound6(singleVol),
		MeshVolume:        phullRound6(meshVol),
		Tightness:         phullRound6(tightness),
		Hulls:             entries,
	}

	return &PhysicsHullResult{
		Built:  outBuilt,
		Report: report,
	}, nil
}

// EncodePhysicsHullGLB encodes a generated PhysicsHullResult into a multi-node GLB binary.
func EncodePhysicsHullGLB(res *PhysicsHullResult) ([]byte, error) {
	if res == nil || res.Built == nil || len(res.Built.Drawables) == 0 {
		return nil, errors.New("physics hull glb: empty result")
	}
	return sceneexportglb.EncodeGLBFull(res.Built, nil)
}

func phullNodePrefix(mode PhysicsHullMode) string {
	switch mode {
	case PhysicsHullModeConvex, PhysicsHullModeCylinder:
		return "UCX"
	case PhysicsHullModeBox, PhysicsHullModeBoxes, PhysicsHullModeOBB:
		return "UBX"
	case PhysicsHullModeSphere:
		return "USP"
	case PhysicsHullModeCapsule:
		return "UCP"
	default:
		return "UCX"
	}
}

// --- Vector and BBox helpers ---

type phullVec3 struct {
	x, y, z float64
}

func (v phullVec3) Add(o phullVec3) phullVec3 { return phullVec3{v.x + o.x, v.y + o.y, v.z + o.z} }

func (v phullVec3) Sub(o phullVec3) phullVec3 { return phullVec3{v.x - o.x, v.y - o.y, v.z - o.z} }

func (v phullVec3) Scale(s float64) phullVec3 { return phullVec3{v.x * s, v.y * s, v.z * s} }

func (v phullVec3) Dot(o phullVec3) float64 { return v.x*o.x + v.y*o.y + v.z*o.z }

func (v phullVec3) LenSq() float64 { return v.Dot(v) }

func (v phullVec3) Len() float64 { return math.Sqrt(v.LenSq()) }

func (v phullVec3) distSq(o phullVec3) float64 { return v.Sub(o).LenSq() }

func (v phullVec3) dist(o phullVec3) float64 { return math.Sqrt(v.distSq(o)) }

func (v phullVec3) Cross(o phullVec3) phullVec3 {
	return phullVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v phullVec3) Normalize() phullVec3 {
	l := v.Len()
	if l <= 1e-15 {
		return phullVec3{}
	}
	return v.Scale(1.0 / l)
}

func (v phullVec3) Axis(i int) float64 {
	switch i {
	case 0:
		return v.x
	case 1:
		return v.y
	default:
		return v.z
	}
}

func (v *phullVec3) setAxis(i int, val float64) {
	switch i {
	case 0:
		v.x = val
	case 1:
		v.y = val
	default:
		v.z = val
	}
}

func (v phullVec3) toArr6() [3]float64 {
	return [3]float64{phullRound6(v.x), phullRound6(v.y), phullRound6(v.z)}
}

func phullRound6(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}

type phullBBox struct {
	min, max phullVec3
	valid    bool
}

func phullEmptyBBox() phullBBox {
	inf := math.Inf(1)
	return phullBBox{
		min:   phullVec3{inf, inf, inf},
		max:   phullVec3{-inf, -inf, -inf},
		valid: false,
	}
}

func (b *phullBBox) expand(p phullVec3) {
	if !b.valid {
		b.min, b.max, b.valid = p, p, true
		return
	}
	b.min.x = min(b.min.x, p.x)
	b.min.y = min(b.min.y, p.y)
	b.min.z = min(b.min.z, p.z)
	b.max.x = max(b.max.x, p.x)
	b.max.y = max(b.max.y, p.y)
	b.max.z = max(b.max.z, p.z)
}

func (b phullBBox) Union(o phullBBox) phullBBox {
	if !b.valid {
		return o
	}
	if !o.valid {
		return b
	}
	return phullBBox{
		min:   phullVec3{min(b.min.x, o.min.x), min(b.min.y, o.min.y), min(b.min.z, o.min.z)},
		max:   phullVec3{max(b.max.x, o.max.x), max(b.max.y, o.max.y), max(b.max.z, o.max.z)},
		valid: true,
	}
}

func (b phullBBox) extents() phullVec3 {
	if !b.valid {
		return phullVec3{}
	}
	return b.max.Sub(b.min)
}

func (b phullBBox) Center() phullVec3 {
	if !b.valid {
		return phullVec3{}
	}
	return b.min.Add(b.max).Scale(0.5)
}

func (b phullBBox) volume() float64 {
	if !b.valid {
		return 0
	}
	e := b.extents()
	return max(0, e.x) * max(0, e.y) * max(0, e.z)
}

func phullPointsBBox(pts []phullVec3) phullBBox {
	bb := phullEmptyBBox()
	for _, p := range pts {
		bb.expand(p)
	}
	return bb
}

func phullToBounds(bb phullBBox) PhysicsHullBounds {
	if !bb.valid {
		return PhysicsHullBounds{}
	}
	return PhysicsHullBounds{
		Min: bb.min.toArr6(),
		Max: bb.max.toArr6(),
	}
}

// --- Scene Triangle Extraction & Loose Parts ---

type phullTri struct {
	v [3]phullVec3
}

func phullNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

// phullExtractTriangles returns the visible triangles of built in world space at its current pose, a skinned part placed by its joints, and their bounds.
func phullExtractTriangles(built *scenemodel.Built) ([]phullTri, phullBBox) {
	bb := phullEmptyBBox()
	var tris []phullTri

	for _, d := range built.Drawables {
		if d == nil || d.Node == nil || !phullNodeVisible(d.Node) {
			continue
		}
		var jm []math3d.Mat4
		for pi := range d.Parts {
			m := &d.Parts[pi].Mesh
			nVerts := len(m.Positions)
			if nVerts == 0 {
				continue
			}
			wPos := make([]phullVec3, nVerts)
			for i, wp := range scenecore6.PartWorldPositions(d, pi, &jm) {
				p := phullVec3{float64(wp.X), float64(wp.Y), float64(wp.Z)}
				wPos[i] = p
				bb.expand(p)
			}
			addTri := func(i0, i1, i2 int) {
				if i0 < 0 || i1 < 0 || i2 < 0 || i0 >= nVerts || i1 >= nVerts || i2 >= nVerts {
					return
				}
				if i0 == i1 || i1 == i2 || i2 == i0 {
					return
				}
				tris = append(tris, phullTri{v: [3]phullVec3{wPos[i0], wPos[i1], wPos[i2]}})
			}
			if len(m.Indices) >= 3 {
				for i := 0; i+2 < len(m.Indices); i += 3 {
					addTri(int(m.Indices[i]), int(m.Indices[i+1]), int(m.Indices[i+2]))
				}
			} else {
				for i := 0; i+2 < nVerts; i += 3 {
					addTri(i, i+1, i+2)
				}
			}
		}
	}
	return tris, bb
}

func phullCollectGroupVerts(tris []phullTri) []phullVec3 {
	pts := make([]phullVec3, 0, len(tris)*3)
	for _, t := range tris {
		pts = append(pts, t.v[0], t.v[1], t.v[2])
	}
	return pts
}

func phullSplitLooseParts(tris []phullTri) [][]phullTri {
	n := len(tris)
	if n == 0 {
		return nil
	}
	parent := make([]int, n)
	for i := range n {
		parent[i] = i
	}
	var find func(int) int
	find = func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	unite := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra != rb {
			if ra < rb {
				parent[rb] = ra
			} else {
				parent[ra] = rb
			}
		}
	}

	type vkey [3]int64
	const quant = 1e5
	vOwner := make(map[vkey]int, n)
	for ti, t := range tris {
		for k := range 3 {
			p := t.v[k]
			key := vkey{
				int64(math.Round(p.x * quant)),
				int64(math.Round(p.y * quant)),
				int64(math.Round(p.z * quant)),
			}
			if prev, ok := vOwner[key]; ok {
				unite(prev, ti)
			} else {
				vOwner[key] = ti
			}
		}
	}

	type comp struct {
		tris []phullTri
		bb   phullBBox
	}
	byRoot := make(map[int]*comp)
	var roots []int
	for ti, t := range tris {
		r := find(ti)
		c, ok := byRoot[r]
		if !ok {
			c = &comp{bb: phullEmptyBBox()}
			byRoot[r] = c
			roots = append(roots, r)
		}
		c.tris = append(c.tris, t)
		c.bb.expand(t.v[0])
		c.bb.expand(t.v[1])
		c.bb.expand(t.v[2])
	}

	comps := make([]*comp, 0, len(roots))
	for _, r := range roots {
		comps = append(comps, byRoot[r])
	}
	slices.SortFunc(comps, func(a, b *comp) int {
		for axis := range 3 {
			da, db := a.bb.min.Axis(axis), b.bb.min.Axis(axis)
			if math.Abs(da-db) > 1e-7 {
				if da < db {
					return -1
				}
				return 1
			}
		}
		if len(a.tris) != len(b.tris) {
			if len(a.tris) > len(b.tris) {
				return -1
			}
			return 1
		}
		return 0
	})

	out := make([][]phullTri, len(comps))
	for i, c := range comps {
		out[i] = c.tris
	}
	return out
}

// --- Mode 1: Exact 3D Incremental Convex Hull (QuickHull) ---

type phullFace struct {
	v       [3]int
	normal  phullVec3
	offset  float64
	outside []int
	alive   bool
	// farthest is the distance of the farthest point of outside.
	farthest float64
}

func phullDedupePoints(pts []phullVec3) []phullVec3 {
	if len(pts) == 0 {
		return nil
	}
	type pkey [3]int64
	const quant = 1e7
	seen := make(map[pkey]struct{}, len(pts))
	out := make([]phullVec3, 0, len(pts))
	for _, p := range pts {
		k := pkey{
			int64(math.Round(p.x * quant)),
			int64(math.Round(p.y * quant)),
			int64(math.Round(p.z * quant)),
		}
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, p)
	}
	slices.SortFunc(out, func(a, b phullVec3) int {
		if a.x != b.x {
			if a.x < b.x {
				return -1
			}
			return 1
		}
		if a.y != b.y {
			if a.y < b.y {
				return -1
			}
			return 1
		}
		if a.z != b.z {
			if a.z < b.z {
				return -1
			}
			return 1
		}
		return 0
	})
	return out
}

func phullComputeConvexHull(rawPts []phullVec3) ([]phullVec3, [][3]int) {
	pts := phullDedupePoints(rawPts)
	bb := phullPointsBBox(pts)
	diag := bb.extents().Len()
	if len(pts) < 4 || diag <= 1e-12 {
		return phullFallbackBoxHull(bb)
	}

	// Build initial non-degenerate tetrahedron from extreme points.
	extIdx := [6]int{0, 0, 0, 0, 0, 0}
	for i, p := range pts {
		if p.x < pts[extIdx[0]].x {
			extIdx[0] = i
		}
		if p.x > pts[extIdx[1]].x {
			extIdx[1] = i
		}
		if p.y < pts[extIdx[2]].y {
			extIdx[2] = i
		}
		if p.y > pts[extIdx[3]].y {
			extIdx[3] = i
		}
		if p.z < pts[extIdx[4]].z {
			extIdx[4] = i
		}
		if p.z > pts[extIdx[5]].z {
			extIdx[5] = i
		}
	}

	i0, i1 := extIdx[0], extIdx[1]
	bestDistSq := -1.0
	for a := range 6 {
		for b := a + 1; b < 6; b++ {
			d2 := pts[extIdx[a]].distSq(pts[extIdx[b]])
			if d2 > bestDistSq {
				bestDistSq = d2
				i0, i1 = extIdx[a], extIdx[b]
			}
		}
	}
	if bestDistSq <= 1e-18 {
		return phullFallbackBoxHull(bb)
	}

	lineDir := pts[i1].Sub(pts[i0]).Normalize()
	i2 := -1
	bestLineDistSq := 0.0
	for i, p := range pts {
		if i == i0 || i == i1 {
			continue
		}
		d := p.Sub(pts[i0])
		proj := d.Sub(lineDir.Scale(d.Dot(lineDir)))
		d2 := proj.LenSq()
		if d2 > bestLineDistSq {
			bestLineDistSq = d2
			i2 = i
		}
	}
	if i2 < 0 || bestLineDistSq <= 1e-16*diag*diag {
		return phullFallbackBoxHull(bb)
	}

	baseNormal := pts[i1].Sub(pts[i0]).Cross(pts[i2].Sub(pts[i0])).Normalize()
	i3 := -1
	bestPlaneDist := 0.0
	for i, p := range pts {
		if i == i0 || i == i1 || i == i2 {
			continue
		}
		d := math.Abs(p.Sub(pts[i0]).Dot(baseNormal))
		if d > bestPlaneDist {
			bestPlaneDist = d
			i3 = i
		}
	}
	if i3 < 0 || bestPlaneDist <= 1e-9*diag {
		return phullFallbackBoxHull(bb)
	}

	// Interior reference point strictly inside the initial tetrahedron.
	interior := pts[i0].Add(pts[i1]).Add(pts[i2]).Add(pts[i3]).Scale(0.25)

	makeFace := func(a, b, c int) (*phullFace, bool) {
		n := pts[b].Sub(pts[a]).Cross(pts[c].Sub(pts[a]))
		l := n.Len()
		if l <= 1e-14*diag*diag {
			return nil, false
		}
		n = n.Scale(1.0 / l)
		// Ensure outward normal points away from interior.
		if n.Dot(pts[a].Sub(interior)) < 0 {
			b, c = c, b
			n = n.Scale(-1)
		}
		return &phullFace{
			v:      [3]int{a, b, c},
			normal: n,
			offset: n.Dot(pts[a]),
			alive:  true,
		}, true
	}

	initTris := [4][3]int{
		{i0, i1, i2},
		{i0, i1, i3},
		{i1, i2, i3},
		{i2, i0, i3},
	}
	faces := make([]*phullFace, 0, 64)
	for _, t := range initTris {
		f, ok := makeFace(t[0], t[1], t[2])
		if !ok {
			return phullFallbackBoxHull(bb)
		}
		faces = append(faces, f)
	}

	eps := max(1e-7, 1e-6*diag)
	visEps := max(1e-10, 1e-9*diag)

	assignPoint := func(pi int, candidates []*phullFace) {
		p := pts[pi]
		bestF := (*phullFace)(nil)
		bestD := eps
		for _, f := range candidates {
			if !f.alive {
				continue
			}
			d := f.normal.Dot(p) - f.offset
			if d > bestD {
				bestD = d
				bestF = f
			}
		}
		if bestF != nil {
			bestF.outside = append(bestF.outside, pi)
			bestF.farthest = max(bestF.farthest, bestD)
		}
	}

	for i := range pts {
		if i == i0 || i == i1 || i == i2 || i == i3 {
			continue
		}
		assignPoint(i, faces)
	}

	type dirEdge struct {
		A, B int `json:"-" yaml:"-" xml:"-"`
	}

	for {
		// Pick the alive face with the furthest outside point deterministically.
		bestFaceIdx := -1
		apex := -1
		bestDist := eps
		for fi, f := range faces {
			// None of the points of a face whose farthest is clearly nearer than the best so far can change it.
			if len(f.outside) == 0 || f.farthest < bestDist-2e-12 {
				continue
			}
			for _, pi := range f.outside {
				d := f.normal.Dot(pts[pi]) - f.offset
				if d > bestDist+1e-12 || (math.Abs(d-bestDist) <= 1e-12 && (apex < 0 || pi < apex)) {
					bestDist = d
					apex = pi
					bestFaceIdx = fi
				}
			}
		}
		if bestFaceIdx < 0 || apex < 0 {
			break
		}

		// Find all alive faces visible from apex.
		visible := make([]*phullFace, 0, 16)
		visSet := make(map[*phullFace]struct{}, 16)
		for _, f := range faces {
			if f.normal.Dot(pts[apex])-f.offset > visEps {
				visible = append(visible, f)
				visSet[f] = struct{}{}
			}
		}
		if len(visible) == 0 {
			// Numerical edge case: clear outside list on bestFaceIdx to prevent stall.
			faces[bestFaceIdx].outside = nil
			continue
		}

		// Collect directed edges of visible faces; internal edges appear in both directions (a,b) and (b,a).
		edgeCount := make(map[dirEdge]int, len(visible)*3)
		for _, f := range visible {
			for k := range 3 {
				e := dirEdge{f.v[k], f.v[(k+1)%3]}
				edgeCount[e]++
			}
		}

		// Horizon edges are visible-face edges whose opposite direction is NOT in visible faces.
		horizon := make([]dirEdge, 0, len(visible)+2)
		for _, f := range visible {
			for k := range 3 {
				e := dirEdge{f.v[k], f.v[(k+1)%3]}
				opp := dirEdge{e.B, e.A}
				if edgeCount[opp] == 0 {
					horizon = append(horizon, e)
				}
			}
		}

		// Collect orphaned outside points and retire visible faces.
		var orphans []int
		for _, f := range visible {
			for _, pi := range f.outside {
				if pi != apex {
					orphans = append(orphans, pi)
				}
			}
			f.outside = nil
			f.alive = false
		}
		faces = slices.DeleteFunc(faces, func(f *phullFace) bool { return !f.alive })

		// Create new cone faces from horizon edges to apex.
		newFaces := make([]*phullFace, 0, len(horizon))
		for _, e := range horizon {
			nf, ok := makeFace(e.A, e.B, apex)
			if ok {
				faces = append(faces, nf)
				newFaces = append(newFaces, nf)
			}
		}

		// Re-assign orphaned points to the new faces.
		for _, pi := range orphans {
			assignPoint(pi, newFaces)
		}
	}

	// Compact vertices and collect alive faces.
	vMap := make(map[int]int)
	var hullVerts []phullVec3
	var hullTris [][3]int
	for _, f := range faces {
		var tri [3]int
		for k := range 3 {
			oldIdx := f.v[k]
			newIdx, ok := vMap[oldIdx]
			if !ok {
				newIdx = len(hullVerts)
				vMap[oldIdx] = newIdx
				hullVerts = append(hullVerts, pts[oldIdx])
			}
			tri[k] = newIdx
		}
		hullTris = append(hullTris, tri)
	}

	if len(hullTris) < 4 || phullSignedVolume(hullVerts, hullTris) <= 0 {
		return phullFallbackBoxHull(bb)
	}
	return hullVerts, hullTris
}

func phullFallbackBoxHull(bb phullBBox) ([]phullVec3, [][3]int) {
	pbb := phullPadDegenerateBBox(bb, 1e-4)
	return phullMakeBoxMesh(pbb)
}

func phullPadDegenerateBBox(bb phullBBox, minHalf float64) phullBBox {
	out := bb
	for a := range 3 {
		if out.max.Axis(a)-out.min.Axis(a) < 2*minHalf {
			c := 0.5 * (out.min.Axis(a) + out.max.Axis(a))
			out.min.setAxis(a, c-minHalf)
			out.max.setAxis(a, c+minHalf)
		}
	}
	return out
}

// phullBuildConvexEntry returns the convex hull of verts moved out by margin, reduced to its maxVerts most prominent vertices when maxVerts is over 0.
func phullBuildConvexEntry(verts []phullVec3, margin float64, maxVerts int) PhysicsHullEntry {
	hv, ht := phullComputeConvexHull(verts)
	if margin > 0 {
		// Inflate convex hull outward by margin via Minkowski-style vertex push along face normals,
		// then take the convex hull of the pushed points.
		pushed := make([]phullVec3, 0, len(ht)*3)
		for _, t := range ht {
			a, b, c := hv[t[0]], hv[t[1]], hv[t[2]]
			n := b.Sub(a).Cross(c.Sub(a)).Normalize()
			off := n.Scale(margin)
			pushed = append(pushed, a.Add(off), b.Add(off), c.Add(off))
		}
		hv, ht = phullComputeConvexHull(pushed)
	}
	if maxVerts > 0 && len(hv) > maxVerts {
		full := make([]cadcore.Vec3, len(hv))
		for i, v := range hv {
			full[i] = cadcore.Vec3{X: v.x, Y: v.y, Z: v.z}
		}
		if fewer, tris, _, err := decimateConvexHull(full, ht, maxVerts); err == nil {
			hv, ht = make([]phullVec3, len(fewer)), tris
			for i, v := range fewer {
				hv[i] = phullVec3{v.X, v.Y, v.Z}
			}
		}
	}

	hv, ht = phullEnsureOutwardWinding(hv, ht)
	bb := phullPointsBBox(hv)
	vol := math.Abs(phullSignedVolume(hv, ht))
	return PhysicsHullEntry{
		Type:      string(PhysicsHullModeConvex),
		Center:    bb.Center().toArr6(),
		Extents:   bb.extents().toArr6(),
		Volume:    phullRound6(vol),
		Vertices:  len(hv),
		Triangles: len(ht),
		Bounds:    phullToBounds(bb),
		verts:     hv,
		tris:      ht,
	}
}

// --- Mode 2 & 3: Single Box and Greedy-Merged Multi-Box Decomposition ---

func phullBuildBoxEntry(bb phullBBox, margin float64) PhysicsHullEntry {
	if margin > 0 {
		bb.min = bb.min.Sub(phullVec3{margin, margin, margin})
		bb.max = bb.max.Add(phullVec3{margin, margin, margin})
	}
	bb = phullPadDegenerateBBox(bb, 1e-5)
	verts, tris := phullMakeBoxMesh(bb)
	return PhysicsHullEntry{
		Type:      string(PhysicsHullModeBox),
		Center:    bb.Center().toArr6(),
		Extents:   bb.extents().toArr6(),
		Volume:    phullRound6(bb.volume()),
		Vertices:  len(verts),
		Triangles: len(tris),
		Bounds:    phullToBounds(bb),
		verts:     verts,
		tris:      tris,
	}
}

func phullMakeBoxMesh(bb phullBBox) ([]phullVec3, [][3]int) {
	x0, y0, z0 := bb.min.x, bb.min.y, bb.min.z
	x1, y1, z1 := bb.max.x, bb.max.y, bb.max.z
	verts := []phullVec3{
		{x0, y0, z0}, // 0
		{x1, y0, z0}, // 1
		{x1, y1, z0}, // 2
		{x0, y1, z0}, // 3
		{x0, y0, z1}, // 4
		{x1, y0, z1}, // 5
		{x1, y1, z1}, // 6
		{x0, y1, z1}, // 7
	}
	// Outward CCW faces.
	tris := [][3]int{
		{0, 2, 1}, {0, 3, 2}, // -Z
		{4, 5, 6}, {4, 6, 7}, // +Z
		{0, 1, 5}, {0, 5, 4}, // -Y
		{3, 7, 6}, {3, 6, 2}, // +Y
		{0, 4, 7}, {0, 7, 3}, // -X
		{1, 2, 6}, {1, 6, 5}, // +X
	}
	return verts, tris
}

func phullVoxelizeBoxes(tris []phullTri, resolution, maxBoxes int, margin float64) []phullBBox {
	bb := phullEmptyBBox()
	for _, t := range tris {
		bb.expand(t.v[0])
		bb.expand(t.v[1])
		bb.expand(t.v[2])
	}
	bb = phullPadDegenerateBBox(bb, 1e-5)
	ext := bb.extents()
	longest := max(ext.x, ext.y, ext.z)
	if longest <= 1e-12 {
		if margin > 0 {
			bb.min = bb.min.Sub(phullVec3{margin, margin, margin})
			bb.max = bb.max.Add(phullVec3{margin, margin, margin})
		}
		return []phullBBox{bb}
	}

	baseCell := longest / float64(resolution)
	var dims [3]int
	var cell [3]float64
	for a := range 3 {
		dims[a] = max(1, int(math.Round(ext.Axis(a)/baseCell)))
		cell[a] = ext.Axis(a) / float64(dims[a])
	}

	nx, ny, nz := dims[0], dims[1], dims[2]
	total := nx * ny * nz
	idx := func(x, y, z int) int { return (x*ny+y)*nz + z }
	occ := make([]bool, total)

	// Rasterize each triangle into intersecting voxels using SAT triangle-AABB overlap.
	halfCell := phullVec3{cell[0] * 0.5, cell[1] * 0.5, cell[2] * 0.5}
	for _, t := range tris {
		tbb := phullEmptyBBox()
		tbb.expand(t.v[0])
		tbb.expand(t.v[1])
		tbb.expand(t.v[2])

		x0 := max(0, min(nx-1, int(math.Floor((tbb.min.x-bb.min.x)/cell[0]-1e-9))))
		x1 := max(0, min(nx-1, int(math.Floor((tbb.max.x-bb.min.x)/cell[0]+1e-9))))
		y0 := max(0, min(ny-1, int(math.Floor((tbb.min.y-bb.min.y)/cell[1]-1e-9))))
		y1 := max(0, min(ny-1, int(math.Floor((tbb.max.y-bb.min.y)/cell[1]+1e-9))))
		z0 := max(0, min(nz-1, int(math.Floor((tbb.min.z-bb.min.z)/cell[2]-1e-9))))
		z1 := max(0, min(nz-1, int(math.Floor((tbb.max.z-bb.min.z)/cell[2]+1e-9))))

		// Guarantee vertices themselves always mark their containing voxel.
		for k := range 3 {
			vx := max(0, min(nx-1, int(math.Floor((t.v[k].x-bb.min.x)/cell[0]))))
			vy := max(0, min(ny-1, int(math.Floor((t.v[k].y-bb.min.y)/cell[1]))))
			vz := max(0, min(nz-1, int(math.Floor((t.v[k].z-bb.min.z)/cell[2]))))
			occ[idx(vx, vy, vz)] = true
		}

		for x := x0; x <= x1; x++ {
			cx := bb.min.x + (float64(x)+0.5)*cell[0]
			for y := y0; y <= y1; y++ {
				cy := bb.min.y + (float64(y)+0.5)*cell[1]
				for z := z0; z <= z1; z++ {
					if occ[idx(x, y, z)] {
						continue
					}
					cz := bb.min.z + (float64(z)+0.5)*cell[2]
					if phullTriBoxOverlap(phullVec3{cx, cy, cz}, halfCell, t.v) {
						occ[idx(x, y, z)] = true
					}
				}
			}
		}
	}

	// Solid-fill enclosed interior voxels via 6-neighbor exterior flood fill on a 1-voxel padded grid.
	px, py, pz := nx+2, ny+2, nz+2
	pIdx := func(x, y, z int) int { return (x*py+y)*pz + z }
	exterior := make([]bool, px*py*pz)
	queue := make([]int, 0, px*py*pz/4)
	exterior[0] = true
	queue = append(queue, 0)
	dirs := [6][3]int{{-1, 0, 0}, {1, 0, 0}, {0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}}
	for head := 0; head < len(queue); head++ {
		cur := queue[head]
		cz := cur % pz
		cy := (cur / pz) % py
		cx := cur / (py * pz)
		for _, d := range dirs {
			nxp, nyp, nzp := cx+d[0], cy+d[1], cz+d[2]
			if nxp < 0 || nxp >= px || nyp < 0 || nyp >= py || nzp < 0 || nzp >= pz {
				continue
			}
			pi := pIdx(nxp, nyp, nzp)
			if exterior[pi] {
				continue
			}
			gx, gy, gz := nxp-1, nyp-1, nzp-1
			if gx >= 0 && gx < nx && gy >= 0 && gy < ny && gz >= 0 && gz < nz && occ[idx(gx, gy, gz)] {
				continue
			}
			exterior[pi] = true
			queue = append(queue, pi)
		}
	}
	for x := range nx {
		for y := range ny {
			for z := range nz {
				if !exterior[pIdx(x+1, y+1, z+1)] {
					occ[idx(x, y, z)] = true
				}
			}
		}
	}

	// Greedy 3D maximal box merging on occupied voxels.
	claimed := make([]bool, total)
	regionFree := func(x0, y0, z0, x1, y1, z1 int) bool {
		for x := x0; x <= x1; x++ {
			for y := y0; y <= y1; y++ {
				for z := z0; z <= z1; z++ {
					i := idx(x, y, z)
					if !occ[i] || claimed[i] {
						return false
					}
				}
			}
		}
		return true
	}

	axisOrders := [6][3]int{
		{0, 1, 2}, {0, 2, 1},
		{1, 0, 2}, {1, 2, 0},
		{2, 0, 1}, {2, 1, 0},
	}

	var boxes []phullBBox
	for x := range nx {
		for y := range ny {
			for z := range nz {
				if !occ[idx(x, y, z)] || claimed[idx(x, y, z)] {
					continue
				}
				bestLo := [3]int{x, y, z}
				bestHi := [3]int{x, y, z}
				bestVol := 1

				for _, order := range axisOrders {
					lo := [3]int{x, y, z}
					hi := [3]int{x, y, z}
					for _, a := range order {
						for hi[a]+1 < dims[a] {
							nlo, nhi := lo, hi
							nlo[a] = hi[a] + 1
							nhi[a] = hi[a] + 1
							if !regionFree(nlo[0], nlo[1], nlo[2], nhi[0], nhi[1], nhi[2]) {
								break
							}
							hi[a]++
						}
						for lo[a]-1 >= 0 {
							nlo, nhi := lo, hi
							nlo[a] = lo[a] - 1
							nhi[a] = lo[a] - 1
							if !regionFree(nlo[0], nlo[1], nlo[2], nhi[0], nhi[1], nhi[2]) {
								break
							}
							lo[a]--
						}
					}
					vol := (hi[0] - lo[0] + 1) * (hi[1] - lo[1] + 1) * (hi[2] - lo[2] + 1)
					if vol > bestVol {
						bestVol = vol
						bestLo, bestHi = lo, hi
					}
				}

				for cx := bestLo[0]; cx <= bestHi[0]; cx++ {
					for cy := bestLo[1]; cy <= bestHi[1]; cy++ {
						for cz := bestLo[2]; cz <= bestHi[2]; cz++ {
							claimed[idx(cx, cy, cz)] = true
						}
					}
				}

				boxBB := phullBBox{
					min: phullVec3{
						bb.min.x + float64(bestLo[0])*cell[0],
						bb.min.y + float64(bestLo[1])*cell[1],
						bb.min.z + float64(bestLo[2])*cell[2],
					},
					max: phullVec3{
						bb.min.x + float64(bestHi[0]+1)*cell[0],
						bb.min.y + float64(bestHi[1]+1)*cell[1],
						bb.min.z + float64(bestHi[2]+1)*cell[2],
					},
					valid: true,
				}
				boxes = append(boxes, boxBB)
			}
		}
	}

	if len(boxes) == 0 {
		boxes = []phullBBox{bb}
	}

	// Merge pairs with minimum added volume until len(boxes) <= maxBoxes.
	for len(boxes) > maxBoxes {
		bestI, bestJ := 0, 1
		bestCost := math.Inf(1)
		for i := range boxes {
			vi := boxes[i].volume()
			for j := i + 1; j < len(boxes); j++ {
				u := boxes[i].Union(boxes[j])
				cost := u.volume() - vi - boxes[j].volume()
				if cost < bestCost-1e-12 {
					bestCost = cost
					bestI, bestJ = i, j
				}
			}
		}
		boxes[bestI] = boxes[bestI].Union(boxes[bestJ])
		boxes = slices.Delete(boxes, bestJ, bestJ+1)
	}

	// Apply margin and sort deterministically (largest volume first, then min X, Y, Z).
	if margin > 0 {
		m := phullVec3{margin, margin, margin}
		for i := range boxes {
			boxes[i].min = boxes[i].min.Sub(m)
			boxes[i].max = boxes[i].max.Add(m)
		}
	}
	slices.SortFunc(boxes, func(a, b phullBBox) int {
		va, vb := a.volume(), b.volume()
		if math.Abs(va-vb) > 1e-9 {
			if va > vb {
				return -1
			}
			return 1
		}
		for axis := range 3 {
			da, db := a.min.Axis(axis), b.min.Axis(axis)
			if math.Abs(da-db) > 1e-9 {
				if da < db {
					return -1
				}
				return 1
			}
		}
		return 0
	})
	return boxes
}

// phullTriBoxOverlap tests exact SAT overlap between a triangle and an axis-aligned box.
func phullTriBoxOverlap(center, half phullVec3, tri [3]phullVec3) bool {
	v0 := tri[0].Sub(center)
	v1 := tri[1].Sub(center)
	v2 := tri[2].Sub(center)

	// 1. Box face normals (X, Y, Z).
	if min(v0.x, v1.x, v2.x) > half.x+1e-9 || max(v0.x, v1.x, v2.x) < -half.x-1e-9 {
		return false
	}
	if min(v0.y, v1.y, v2.y) > half.y+1e-9 || max(v0.y, v1.y, v2.y) < -half.y-1e-9 {
		return false
	}
	if min(v0.z, v1.z, v2.z) > half.z+1e-9 || max(v0.z, v1.z, v2.z) < -half.z-1e-9 {
		return false
	}

	e0 := v1.Sub(v0)
	e1 := v2.Sub(v1)
	e2 := v0.Sub(v2)

	// 2. Triangle plane normal.
	n := e0.Cross(e1)
	r := half.x*math.Abs(n.x) + half.y*math.Abs(n.y) + half.z*math.Abs(n.z)
	if math.Abs(n.Dot(v0)) > r+1e-9 {
		return false
	}

	// 3. 9 cross-product axes (box axes x triangle edges).
	edges := [3]phullVec3{e0, e1, e2}
	axes := [3]phullVec3{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	for _, e := range edges {
		for _, ax := range axes {
			sep := ax.Cross(e)
			if sep.LenSq() <= 1e-18 {
				continue
			}
			p0 := sep.Dot(v0)
			p1 := sep.Dot(v1)
			p2 := sep.Dot(v2)
			rad := half.x*math.Abs(sep.x) + half.y*math.Abs(sep.y) + half.z*math.Abs(sep.z)
			if min(p0, p1, p2) > rad+1e-9 || max(p0, p1, p2) < -rad-1e-9 {
				return false
			}
		}
	}
	return true
}

// --- Mode 4: Tight Bounding Sphere ---

func phullFitSphere(pts []phullVec3) (phullVec3, float64) {
	if len(pts) == 0 {
		return phullVec3{}, 0
	}
	// Find 6 extreme points along cardinal axes.
	ext := [6]int{0, 0, 0, 0, 0, 0}
	for i, p := range pts {
		if p.x < pts[ext[0]].x {
			ext[0] = i
		}
		if p.x > pts[ext[1]].x {
			ext[1] = i
		}
		if p.y < pts[ext[2]].y {
			ext[2] = i
		}
		if p.y > pts[ext[3]].y {
			ext[3] = i
		}
		if p.z < pts[ext[4]].z {
			ext[4] = i
		}
		if p.z > pts[ext[5]].z {
			ext[5] = i
		}
	}

	p0, p1 := pts[ext[0]], pts[ext[1]]
	bestD2 := -1.0
	for a := range 6 {
		for b := a + 1; b < 6; b++ {
			d2 := pts[ext[a]].distSq(pts[ext[b]])
			if d2 > bestD2 {
				bestD2 = d2
				p0, p1 = pts[ext[a]], pts[ext[b]]
			}
		}
	}

	center := p0.Add(p1).Scale(0.5)
	radius := math.Sqrt(max(0, bestD2)) * 0.5

	// Ritter pass + 2 tightening passes.
	for pass := range 3 {
		if pass > 0 {
			// Slightly shrink radius before re-expanding to tighten center.
			radius *= 0.99
		}
		for _, p := range pts {
			d := p.dist(center)
			if d > radius {
				newR := 0.5 * (radius + d)
				shift := (newR - radius) / d
				center = center.Add(p.Sub(center).Scale(shift))
				radius = newR
			}
		}
	}

	// Final exact enclosure pass.
	for _, p := range pts {
		d := p.dist(center)
		if d > radius {
			radius = d
		}
	}
	return center, radius
}

func phullBuildSphereEntry(verts []phullVec3, margin float64, segments int) PhysicsHullEntry {
	center, radius := phullFitSphere(verts)
	radius = max(1e-5, radius+margin)
	var sv []phullVec3
	var st [][3]int
	if segments > 0 {
		sv, st = phullMakeUVSphere(center, radius, segments)
	} else {
		sv, st = phullMakeIcosphere(center, radius, 2)
	}
	bb := phullBBox{
		min:   center.Sub(phullVec3{radius, radius, radius}),
		max:   center.Add(phullVec3{radius, radius, radius}),
		valid: true,
	}
	vol := (4.0 / 3.0) * math.Pi * radius * radius * radius
	return PhysicsHullEntry{
		Type:      string(PhysicsHullModeSphere),
		Center:    center.toArr6(),
		Extents:   phullVec3{2 * radius, 2 * radius, 2 * radius}.toArr6(),
		Radius:    phullRound6(radius),
		Height:    phullRound6(2 * radius),
		Volume:    phullRound6(vol),
		Vertices:  len(sv),
		Triangles: len(st),
		Bounds:    phullToBounds(bb),
		verts:     sv,
		tris:      st,
	}
}

func phullMakeIcosphere(center phullVec3, radius float64, subdiv int) ([]phullVec3, [][3]int) {
	phi := (1.0 + math.Sqrt(5.0)) * 0.5
	verts := []phullVec3{
		{-1, phi, 0}, {1, phi, 0}, {-1, -phi, 0}, {1, -phi, 0},
		{0, -1, phi}, {0, 1, phi}, {0, -1, -phi}, {0, 1, -phi},
		{phi, 0, -1}, {phi, 0, 1}, {-phi, 0, -1}, {-phi, 0, 1},
	}
	for i := range verts {
		verts[i] = verts[i].Normalize()
	}
	tris := [][3]int{
		{0, 11, 5}, {0, 5, 1}, {0, 1, 7}, {0, 7, 10}, {0, 10, 11},
		{1, 5, 9}, {5, 11, 4}, {11, 10, 2}, {10, 7, 6}, {7, 1, 8},
		{3, 9, 4}, {3, 4, 2}, {3, 2, 6}, {3, 6, 8}, {3, 8, 9},
		{4, 9, 5}, {2, 4, 11}, {6, 2, 10}, {8, 6, 7}, {9, 8, 1},
	}

	type edgeKey [2]int
	for range subdiv {
		midCache := make(map[edgeKey]int, len(tris)*3)
		getMid := func(a, b int) int {
			k := edgeKey{min(a, b), max(a, b)}
			if idx, ok := midCache[k]; ok {
				return idx
			}
			m := verts[a].Add(verts[b]).Scale(0.5).Normalize()
			idx := len(verts)
			verts = append(verts, m)
			midCache[k] = idx
			return idx
		}
		next := make([][3]int, 0, len(tris)*4)
		for _, t := range tris {
			ab := getMid(t[0], t[1])
			bc := getMid(t[1], t[2])
			ca := getMid(t[2], t[0])
			next = append(next,
				[3]int{t[0], ab, ca},
				[3]int{t[1], bc, ab},
				[3]int{t[2], ca, bc},
				[3]int{ab, bc, ca},
			)
		}
		tris = next
	}

	for i := range verts {
		verts[i] = center.Add(verts[i].Scale(radius))
	}
	return phullEnsureOutwardWinding(verts, tris)
}

// --- Mode 5: Tight Dominant-Axis Bounding Capsule ---

type phullCapsuleParams struct {
	center     phullVec3
	axis       phullVec3
	radius     float64
	halfHeight float64
	volume     float64
}

func phullFitCapsule(pts []phullVec3) phullCapsuleParams {
	candidates := []phullVec3{
		{0, 1, 0},
		{0, 0, 1},
		{1, 0, 0},
	}
	if pcaAxis, ok := phullPrincipalAxis(pts); ok {
		candidates = append(candidates, pcaAxis)
	}

	var best phullCapsuleParams
	bestVol := math.Inf(1)
	for _, ax := range candidates {
		c := phullFitCapsuleAlongAxis(pts, ax)
		if c.volume < bestVol-1e-9 {
			bestVol = c.volume
			best = c
		}
	}
	return best
}

func phullCanonicalAxis(a phullVec3) phullVec3 {
	a = a.Normalize()
	if a.LenSq() == 0 {
		return phullVec3{0, 1, 0}
	}
	if math.Abs(a.y) >= math.Abs(a.x) && math.Abs(a.y) >= math.Abs(a.z) {
		if a.y < 0 {
			return a.Scale(-1)
		}
		return a
	}
	if math.Abs(a.z) >= math.Abs(a.x) {
		if a.z < 0 {
			return a.Scale(-1)
		}
		return a
	}
	if a.x < 0 {
		return a.Scale(-1)
	}
	return a
}

func phullOrthonormalBasis(axis phullVec3) (phullVec3, phullVec3) {
	ref := phullVec3{1, 0, 0}
	if math.Abs(axis.Dot(ref)) > 0.9 {
		ref = phullVec3{0, 0, 1}
	}
	u := axis.Cross(ref).Normalize()
	w := axis.Cross(u).Normalize()
	return u, w
}

// phullAxisCircle fits the bounding circle of pts projected on the plane perpendicular to axis, returning the plane basis u and w, the circle centre (cu, cw) in that basis and its radius r, and for every point its coordinate pt along axis and squared distance d2 from the circle centre.
func phullAxisCircle(pts []phullVec3, axis phullVec3) (u, w phullVec3, cu, cw, r float64, pt, d2 []float64) {
	u, w = phullOrthonormalBasis(axis)

	// Fit 2D bounding circle in the (u, w) plane perpendicular to axis.
	n := len(pts)
	pu := make([]float64, n)
	pw := make([]float64, n)
	pt = make([]float64, n)
	minU, maxU := math.Inf(1), math.Inf(-1)
	minW, maxW := math.Inf(1), math.Inf(-1)
	for i, p := range pts {
		pu[i] = p.Dot(u)
		pw[i] = p.Dot(w)
		pt[i] = p.Dot(axis)
		minU = min(minU, pu[i])
		maxU = max(maxU, pu[i])
		minW = min(minW, pw[i])
		maxW = max(maxW, pw[i])
	}

	cu = 0.5 * (minU + maxU)
	cw = 0.5 * (minW + maxW)
	for i := range n {
		d := math.Hypot(pu[i]-cu, pw[i]-cw)
		if d > r {
			r = d
		}
	}
	// Refine 2D center via 2 Ritter passes.
	for range 2 {
		r *= 0.99
		for i := range n {
			du, dw := pu[i]-cu, pw[i]-cw
			d := math.Hypot(du, dw)
			if d > r {
				newR := 0.5 * (r + d)
				shift := (newR - r) / d
				cu += du * shift
				cw += dw * shift
				r = newR
			}
		}
	}
	// Exact radial radius around (cu, cw).
	r = 0
	d2 = make([]float64, n)
	for i := range n {
		du, dw := pu[i]-cu, pw[i]-cw
		d2[i] = du*du + dw*dw
		if d := math.Sqrt(d2[i]); d > r {
			r = d
		}
	}
	return u, w, cu, cw, r, pt, d2
}

func phullFitCapsuleAlongAxis(pts []phullVec3, axis phullVec3) phullCapsuleParams {
	axis = phullCanonicalAxis(axis)
	u, w, cu, cw, r, pt, d2 := phullAxisCircle(pts, axis)
	n := len(pts)

	// Exact segment [sLo, sHi] along axis enclosing all points at radius r.
	sLo := math.Inf(1)
	sHi := math.Inf(-1)
	r2 := r * r
	for i := range n {
		dz := math.Sqrt(max(0, r2-d2[i]))
		sLo = min(sLo, pt[i]+dz)
		sHi = max(sHi, pt[i]-dz)
	}

	cPerp := u.Scale(cu).Add(w.Scale(cw))
	var halfHeight, sMid float64
	if sLo >= sHi {
		// Degenerates to a sphere along the axis.
		halfHeight = 0
		sMid = 0.5 * (sLo + sHi)
		center := cPerp.Add(axis.Scale(sMid))
		r = 0
		for _, p := range pts {
			if d := p.dist(center); d > r {
				r = d
			}
		}
	} else {
		halfHeight = 0.5 * (sHi - sLo)
		sMid = 0.5 * (sLo + sHi)
	}

	center := cPerp.Add(axis.Scale(sMid))
	vol := math.Pi*r*r*(2*halfHeight) + (4.0/3.0)*math.Pi*r*r*r
	return phullCapsuleParams{
		center:     center,
		axis:       axis,
		radius:     r,
		halfHeight: halfHeight,
		volume:     vol,
	}
}

func phullPrincipalAxis(pts []phullVec3) (phullVec3, bool) {
	if len(pts) < 3 {
		return phullVec3{}, false
	}
	var mean phullVec3
	for _, p := range pts {
		mean = mean.Add(p)
	}
	mean = mean.Scale(1.0 / float64(len(pts)))

	var c [3][3]float64
	for _, p := range pts {
		d := p.Sub(mean)
		c[0][0] += d.x * d.x
		c[0][1] += d.x * d.y
		c[0][2] += d.x * d.z
		c[1][1] += d.y * d.y
		c[1][2] += d.y * d.z
		c[2][2] += d.z * d.z
	}
	c[1][0], c[2][0], c[2][1] = c[0][1], c[0][2], c[1][2]

	// 3x3 symmetric Jacobi eigensolver (deterministic).
	v := [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	for range 24 {
		p, q := 0, 1
		maxOff := math.Abs(c[0][1])
		if a := math.Abs(c[0][2]); a > maxOff {
			p, q, maxOff = 0, 2, a
		}
		if a := math.Abs(c[1][2]); a > maxOff {
			p, q, maxOff = 1, 2, a
		}
		if maxOff <= 1e-15 {
			break
		}
		tau := (c[q][q] - c[p][p]) / (2 * c[p][q])
		var t float64
		if tau >= 0 {
			t = 1.0 / (tau + math.Hypot(1, tau))
		} else {
			t = -1.0 / (-tau + math.Hypot(1, tau))
		}
		cs := 1.0 / math.Hypot(1, t)
		sn := t * cs

		cpp, cqq, cpq := c[p][p], c[q][q], c[p][q]
		c[p][p] = cpp - t*cpq
		c[q][q] = cqq + t*cpq
		c[p][q], c[q][p] = 0, 0
		for k := range 3 {
			if k == p || k == q {
				continue
			}
			ckp, ckq := c[k][p], c[k][q]
			c[k][p] = cs*ckp - sn*ckq
			c[p][k] = c[k][p]
			c[k][q] = sn*ckp + cs*ckq
			c[q][k] = c[k][q]
		}
		for k := range 3 {
			vkp, vkq := v[k][p], v[k][q]
			v[k][p] = cs*vkp - sn*vkq
			v[k][q] = sn*vkp + cs*vkq
		}
	}

	best := 0
	if c[1][1] > c[best][best] {
		best = 1
	}
	if c[2][2] > c[best][best] {
		best = 2
	}
	ax := phullVec3{v[0][best], v[1][best], v[2][best]}
	if ax.LenSq() <= 1e-12 {
		return phullVec3{}, false
	}
	return phullCanonicalAxis(ax), true
}

func phullBuildCapsuleEntry(verts []phullVec3, margin float64, axis string, segments int) PhysicsHullEntry {
	var cap phullCapsuleParams
	if ax, ok := phullFixedAxis(axis); ok {
		cap = phullFitCapsuleAlongAxis(verts, ax)
	} else {
		cap = phullFitCapsule(verts)
	}
	radius := max(1e-5, cap.radius+margin)
	halfHeight := max(0, cap.halfHeight)
	totalHeight := 2*halfHeight + 2*radius
	vol := math.Pi*radius*radius*(2*halfHeight) + (4.0/3.0)*math.Pi*radius*radius*radius

	segs, hemiRings := DefaultPhysicsHullSegments, 6
	if segments > 0 {
		segs, hemiRings = segments, max(2, segments*3/8)
	}
	cv, ct := phullMakeCapsuleMesh(cap.center, cap.axis, radius, halfHeight, segs, hemiRings)
	bb := phullPointsBBox(cv)
	return PhysicsHullEntry{
		Type:       string(PhysicsHullModeCapsule),
		Center:     cap.center.toArr6(),
		Extents:    bb.extents().toArr6(),
		Axis:       cap.axis.toArr6(),
		Radius:     phullRound6(radius),
		HalfHeight: phullRound6(halfHeight),
		Height:     phullRound6(totalHeight),
		Volume:     phullRound6(vol),
		Vertices:   len(cv),
		Triangles:  len(ct),
		Bounds:     phullToBounds(bb),
		verts:      cv,
		tris:       ct,
	}
}

func phullMakeCapsuleMesh(center, axis phullVec3, radius, halfHeight float64, segs, hemiRings int) ([]phullVec3, [][3]int) {
	u, w := phullOrthonormalBasis(axis)
	var verts []phullVec3
	var tris [][3]int

	topPole := center.Add(axis.Scale(halfHeight + radius))
	botPole := center.Sub(axis.Scale(halfHeight + radius))
	topIdx := 0
	verts = append(verts, topPole)

	// Build rings from top hemisphere down to bottom hemisphere.
	ringStarts := make([]int, 0, hemiRings*2)
	// Top hemisphere rings (phi from pi/2 - dPhi down to 0).
	for r := 1; r <= hemiRings; r++ {
		phi := 0.5 * math.Pi * float64(hemiRings-r) / float64(hemiRings)
		y := halfHeight + radius*math.Sin(phi)
		rad := radius * math.Cos(phi)
		ringStarts = append(ringStarts, len(verts))
		for s := range segs {
			theta := 2.0 * math.Pi * float64(s) / float64(segs)
			p := center.Add(axis.Scale(y)).Add(u.Scale(rad * math.Cos(theta))).Add(w.Scale(rad * math.Sin(theta)))
			verts = append(verts, p)
		}
	}
	// Bottom hemisphere rings (phi from 0 down to -(pi/2 - dPhi)).
	for r := 0; r < hemiRings; r++ {
		phi := -0.5 * math.Pi * float64(r) / float64(hemiRings)
		y := -halfHeight + radius*math.Sin(phi)
		rad := radius * math.Cos(phi)
		ringStarts = append(ringStarts, len(verts))
		for s := range segs {
			theta := 2.0 * math.Pi * float64(s) / float64(segs)
			p := center.Add(axis.Scale(y)).Add(u.Scale(rad * math.Cos(theta))).Add(w.Scale(rad * math.Sin(theta)))
			verts = append(verts, p)
		}
	}

	botIdx := len(verts)
	verts = append(verts, botPole)

	// Top cap fan.
	firstRing := ringStarts[0]
	for s := range segs {
		sNext := (s + 1) % segs
		tris = append(tris, [3]int{topIdx, firstRing + s, firstRing + sNext})
	}
	// Quad strips between consecutive rings.
	for ri := 0; ri+1 < len(ringStarts); ri++ {
		r0 := ringStarts[ri]
		r1 := ringStarts[ri+1]
		for s := range segs {
			sNext := (s + 1) % segs
			tris = append(tris,
				[3]int{r0 + s, r1 + s, r1 + sNext},
				[3]int{r0 + s, r1 + sNext, r0 + sNext},
			)
		}
	}
	// Bottom cap fan.
	lastRing := ringStarts[len(ringStarts)-1]
	for s := range segs {
		sNext := (s + 1) % segs
		tris = append(tris, [3]int{botIdx, lastRing + sNext, lastRing + s})
	}

	return phullEnsureOutwardWinding(verts, tris)
}

// --- Winding, Volume, and Scene Building ---

func phullSignedVolume(verts []phullVec3, tris [][3]int) float64 {
	sum := 0.0
	for _, t := range tris {
		a, b, c := verts[t[0]], verts[t[1]], verts[t[2]]
		sum += a.Dot(b.Cross(c))
	}
	return sum / 6.0
}

func phullEnsureOutwardWinding(verts []phullVec3, tris [][3]int) ([]phullVec3, [][3]int) {
	if phullSignedVolume(verts, tris) < 0 {
		flipped := make([][3]int, len(tris))
		for i, t := range tris {
			flipped[i] = [3]int{t[0], t[2], t[1]}
		}
		return verts, flipped
	}
	return verts, tris
}

func phullBuildMesh(verts []phullVec3, tris [][3]int) render3d.Mesh {
	positions := make([]math3d.Vec3, len(verts))
	accN := make([]phullVec3, len(verts))
	indices := make([]uint32, 0, len(tris)*3)

	for i, v := range verts {
		positions[i] = math3d.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)}
	}
	for _, t := range tris {
		a, b, c := verts[t[0]], verts[t[1]], verts[t[2]]
		fn := b.Sub(a).Cross(c.Sub(a))
		accN[t[0]] = accN[t[0]].Add(fn)
		accN[t[1]] = accN[t[1]].Add(fn)
		accN[t[2]] = accN[t[2]].Add(fn)
		indices = append(indices, uint32(t[0]), uint32(t[1]), uint32(t[2]))
	}

	normals := make([]math3d.Vec3, len(verts))
	for i, n := range accN {
		un := n.Normalize()
		if un.LenSq() == 0 {
			un = phullVec3{0, 1, 0}
		}
		normals[i] = math3d.Vec3{X: float32(un.x), Y: float32(un.y), Z: float32(un.z)}
	}
	return render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		Indices:   indices,
	}
}

func phullColliderColor(index int) math3d.Vec4 {
	palette := [][3]float32{
		{0.18, 0.78, 0.42},
		{0.20, 0.62, 0.90},
		{0.92, 0.64, 0.16},
		{0.78, 0.36, 0.86},
		{0.22, 0.82, 0.80},
		{0.90, 0.34, 0.38},
	}
	c := palette[index%len(palette)]
	return math3d.Vec4{X: c[0], Y: c[1], Z: c[2], W: 0.45}
}

func phullBuildScene(entries []PhysicsHullEntry) (*scenemodel.Built, error) {
	root := scene3d.NewNode("main")
	objects := make(map[string]*scene3d.Node, len(entries))
	drawables := make([]*scenemodel.Drawable, 0, len(entries))

	for i, e := range entries {
		if len(e.verts) == 0 || len(e.tris) == 0 {
			continue
		}
		node := scene3d.NewNode(e.Name)
		if err := root.AddChild(node); err != nil {
			return nil, err
		}
		objects[e.Name] = node

		matID := uint32(i + 1)
		drawables = append(drawables, &scenemodel.Drawable{
			Node:   node,
			Object: e.Name,
			Parts: []scenemodel.Part{{
				Mesh:       phullBuildMesh(e.verts, e.tris),
				MeshID:     matID,
				MaterialID: matID,
				Material: scenemodel.Material{
					Name:      "mat_" + e.Name,
					BaseColor: phullColliderColor(i),
					Roughness: 0.55,
					AlphaMode: render3d.AlphaBlend,
				},
			}},
		})
	}
	if len(drawables) == 0 {
		return nil, errors.New("physics hull: no collider geometry generated")
	}
	return &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   objects,
		Drawables: drawables,
		Meshes:    len(drawables),
		Materials: len(drawables),
	}, nil
}

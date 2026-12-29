package scenescatter

import (
	"fmt"
	"math"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/physics3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Thresholds of the checks Inspect runs on the built scene.
const (
	// TooSmallPx is the projected area in square output pixels below which an object is too small to see.
	TooSmallPx = 16
	// IslandGap is how far, in metres, each drawable grows before two drawables count as touching: two drawables touch when their convex hulls are at most 2*IslandGap apart, or, for a drawable without an exact hull, when their world bounds are.
	IslandGap = 1e-3
	// GroundY is the height in metres at or below which a drawable's bounds rest on the ground plane y=0.
	GroundY = 1e-3
	// FlatY is the largest bounds height in metres of a drawable that counts as a horizontal plane.
	FlatY = 1e-3
	// CoarseShadowFrac is the coarse-shadow threshold: the shadow texel is too large when it exceeds this fraction of the smallest visible caster.
	CoarseShadowFrac = 0.25
	// DegenerateCross is the squared length of a triangle's edge cross product at or below which it has no area.
	DegenerateCross = 1e-12
)

// Default shadow map resolutions of scenemodel.Renderer: InspectOptions.ShadowRes replaces the first two, as render.Options.ShadowRes does for the renderer.
const (
	DirShadowPx   = int(scenemodel.DefaultShadowResolution)
	SpotShadowPx  = int(scenemodel.DefaultShadowResolution)
	PointShadowPx = int(scenemodel.DefaultPointShadowResolution) // per cube face
)

// InspectOptions configures Inspect.
type InspectOptions struct {
	// Width and Height are the output size in pixels: they give the camera's aspect ratio, the projected boxes and the too-small check.
	Width, Height int
	// ShadowRes is the width and height in texels of the directional and spot shadow maps the scene is rendered with, as render.Options.ShadowRes; zero means DirShadowPx.
	ShadowRes int
	// Nodes adds one record per object to the report.
	Nodes bool
	// AnimatedBy, when set, names the kinds of the cutscene tracks that move or show an object (actor, animation, ik, activation); it fills the nodes' animatedBy.
	AnimatedBy func(id string) []string
	// Camera, when set, is the cutscene camera the pose is seen through, which replaces the scene's current camera; CameraTrack names its track for the report and the messages.
	Camera      *scene3d.Camera
	CameraTrack string
}

// Report is what Inspect measured on the built scene at its current pose. Its JSON form is part of kiln inspect's output; floats are rounded to 4 decimals so the output is stable.
type Report struct {
	Counts      Counts          `json:"counts"`
	WorldBounds *scenecore4.Box `json:"worldBounds,omitempty"`
	Camera      *CameraInfo     `json:"camera,omitempty"`
	// Nodes has one record per object in document order; only with InspectOptions.Nodes.
	Nodes   []NodeInfo  `json:"nodes,omitempty"`
	Lights  []LightInfo `json:"lights"`
	Islands []Island    `json:"islands"`
	// Lightmaps summarizes baked lightmaps and/or a baked light probe grid loaded with the scene; nil when none is loaded.
	Lightmaps *LightmapInfo `json:"lightmaps,omitempty"`
}

// LightmapInfo summarizes baked GI loaded for the scene (from a sidecar or glTF lightmaps).
type LightmapInfo struct {
	Atlases            int      `json:"atlases"`
	LightmappedObjects []string `json:"lightmappedObjects"`
	ProbeGrid          bool     `json:"probeGrid"`
}

// Counts are the sizes of the built scene.
type Counts struct {
	Objects             int `json:"objects"`
	Drawables           int `json:"drawables"`
	Lights              int `json:"lights"`
	Cameras             int `json:"cameras"`
	Vertices            int `json:"vertices"`
	Triangles           int `json:"triangles"`
	DegenerateTriangles int `json:"degenerateTriangles,omitempty"`
	SkinnedObjects      int `json:"skinnedObjects,omitempty"`
	// Emitters counts the scene's particles3d emitters, which are not drawables.
	Emitters  int `json:"emitters,omitempty"`
	Meshes    int `json:"meshes"`
	Materials int `json:"materials"`
}

// CameraInfo is the camera the scene is seen through: a camera object of the scene, or the camera of a cutscene's camera track.
type CameraInfo struct {
	Object      string         `json:"object,omitempty"`
	CameraTrack string         `json:"cameraTrack,omitempty"`
	Projection  string         `json:"projection"`
	FOVDeg      float64        `json:"fovDeg,omitempty"`      // vertical field of view of a perspective camera
	OrthoHeight float64        `json:"orthoHeight,omitempty"` // view height of an orthographic camera
	Near        float64        `json:"near"`
	Far         float64        `json:"far"`
	Position    scenecore2.Vec `json:"position"`
	Forward     scenecore2.Vec `json:"forward"`
	Aspect      float64        `json:"aspect"`
}

// NodeInfo is one object of the scene.
type NodeInfo struct {
	ID     string `json:"id"`
	Parent string `json:"parent,omitempty"`
	// Kind is camera, light, mesh (the object draws geometry) or group.
	Kind       string   `json:"kind"`
	Line       int      `json:"line,omitempty"`
	AnimatedBy []string `json:"animatedBy,omitempty"`
	World      World    `json:"world"`
	// AABB bounds the geometry the object itself draws, SubtreeAABB that of the object and its descendants; each is absent when there is none.
	AABB                *scenecore4.Box `json:"aabb,omitempty"`
	SubtreeAABB         *scenecore4.Box `json:"subtreeAabb,omitempty"`
	Vertices            int             `json:"vertices,omitempty"`
	Triangles           int             `json:"triangles"`
	DegenerateTriangles int             `json:"degenerateTriangles"`
	HasUV               *bool           `json:"hasUV,omitempty"`
	SkinJoints          int             `json:"skinJoints,omitempty"`
	CastsShadow         bool            `json:"castsShadow"`
	Screen              *ScreenInfo     `json:"screen,omitempty"`
	// VisibleAfterRender is whether any part of the object survived the renderer's culling; set by kiln inspect -render.
	VisibleAfterRender *bool `json:"visibleAfterRender,omitempty"`
}

// World is an object's world transform; RotDeg are the Euler angles in degrees that compose as Rz·Ry·Rx, as the scene format's rotX, rotY and rotZ do.
type World struct {
	Pos    scenecore2.Vec `json:"pos"`
	RotDeg scenecore2.Vec `json:"rotDeg"`
	Scale  scenecore2.Vec `json:"scale"`
}

// ScreenInfo is where an object's subtree bounds land in the image.
type ScreenInfo struct {
	InFrustum bool `json:"inFrustum"`
	// BehindCamera is set when a corner of the bounds is at or behind the camera's eye plane.
	BehindCamera bool `json:"behindCamera"`
	// BBoxPx is [minX, minY, maxX, maxY] in output pixels, top-left origin, of the corners in front of the camera, clamped to the image; absent when the bounds are outside the view.
	BBoxPx *[4]float64 `json:"bboxPx,omitempty"`
	// AreaFrac is BBoxPx's area as a fraction of the image.
	AreaFrac float64 `json:"areaFrac"`
}

// LightInfo is one light of the scene and its shadow map.
type LightInfo struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Shadows bool   `json:"shadows"`
	// ShadowActive is whether the renderer draws this light's shadow: it is the first visible shadowed light of its kind and, for a directional light, the scene has bounds to fit the shadow map to.
	ShadowActive bool `json:"shadowActive"`
	ShadowMapPx  int  `json:"shadowMapPx,omitempty"`
	// ShadowTexelWorld is the world size in metres of one directional shadow-map texel.
	ShadowTexelWorld float64 `json:"shadowTexelWorld,omitempty"`
}

// Island is a group of drawables whose bounds touch one another. A grounded island holds the largest horizontal plane or rests on y=0.
type Island struct {
	Members  []string `json:"members"`
	Grounded bool     `json:"grounded"`
}

type ObjInfo struct {
	Id         string `json:"-" yaml:"-" xml:"-"`
	Doc        *sceneformat.ObjectDoc
	Parent     *ObjInfo      `json:"-" yaml:"-" xml:"-"`
	Node       *scene3d.Node `json:"-" yaml:"-" xml:"-"`
	Own, Sub   math3d.AABB   // bounds of the drawables of the object, and of its subtree
	Draws      []int         `json:"-" yaml:"-" xml:"-"` // indices into inspector.draws of the object's own drawables
	SubDraws   []int         `json:"-" yaml:"-" xml:"-"` // and of its subtree's, own first, then each child's in order
	Verts      int           `json:"-" yaml:"-" xml:"-"`
	Tris       int
	Degen      int
	HasUV      bool `json:"-" yaml:"-" xml:"-"`
	HasParts   bool
	SkinJoints int `json:"-" yaml:"-" xml:"-"`
	Casts      bool
	Screen     InternalScreenInfo
	IsLight    bool
	IsCamera   bool `json:"-" yaml:"-" xml:"-"`
}

// screenInfo is the projection of an object's subtree bounds.
type InternalScreenInfo struct {
	Valid     bool       `json:"-" yaml:"-" xml:"-"` // the subtree has bounds and there is a camera
	InFrustum bool       `json:"-" yaml:"-" xml:"-"`
	Behind    bool       `json:"-" yaml:"-" xml:"-"`
	Bbox      [4]float32 // clamped pixels; meaningful when hasBox
	HasBox    bool       `json:"-" yaml:"-" xml:"-"`
	Area      float32    // square pixels
}

type DrawInfo struct {
	D     *scenemodel.Drawable `json:"-" yaml:"-" xml:"-"`
	Owner *ObjInfo             `json:"-" yaml:"-" xml:"-"`
	Box   math3d.AABB
	// hull is the convex hull of the drawable's world-space vertices, set when it is exact: the drawable spans a volume and its hull fits in physics3d.MaxHullVertices.
	Hull    physics3d.Shape `json:"-" yaml:"-" xml:"-"`
	HasHull bool
}

// shown reports whether the node and its ancestors are visible and enabled, which is when scenemodel draws it.
func Shown(n *scene3d.Node) bool {
	return n != nil && n.EffectiveVisible() && n.EffectiveEnabled()
}

// drawableBounds is the world bounds of every part d draws at the current pose: a rigid part's mesh bounds through its node's world matrix, as scenemodel.Built.WorldBounds measures them, and a skinned part's vertices through its joints (see partWorldPositions).
func DrawableBounds(d *scenemodel.Drawable) math3d.AABB {
	b := math3d.AABBEmpty()
	world := d.Node.WorldMatrix()
	var jm []math3d.Mat4
	for pi := range d.Parts {
		if scenecore5.SkinnedPart(d, pi) || len(d.MorphWeights()) > 0 {
			for _, w := range scenecore6.PartWorldPositions(d, pi, &jm) {
				b = b.ExpandPoint(w)
			}
			continue
		}
		if pb := d.Parts[pi].Mesh.Bounds(); !pb.Empty() {
			b = b.Union(pb.Transform(world))
		}
	}
	return b
}

// drawableHull returns the convex hull of every vertex d draws, in world space at the current pose (see partWorldPositions). It reports false when the vertices span no volume (a plane), or when the hull would need more than physics3d.MaxHullVertices vertices, since a hull cut short lies inside the drawable and would measure it as smaller than it is.
func DrawableHull(d *scenemodel.Drawable) (physics3d.Shape, bool) {
	var pts []physics3d.Vec3
	var jm []math3d.Mat4
	for pi := range d.Parts {
		for _, w := range scenecore6.PartWorldPositions(d, pi, &jm) {
			pts = append(pts, physics3d.Vec3{X: w.X, Y: w.Y, Z: w.Z})
		}
	}
	h, err := physics3d.NewConvexHull(pts, physics3d.MaxHullVertices)
	if err != nil || h.NumVertices() >= physics3d.MaxHullVertices {
		return physics3d.Shape{}, false
	}
	return physics3d.ConvexHullShape(h), true
}

// countTriangles returns how many triangles m has and how many of them have no area.
func CountTriangles(m render3d.Mesh) (tris, degenerate int) {
	at := func(i int) int { return i }
	n := len(m.Positions)
	if m.Indexed() {
		n = len(m.Indices)
		at = func(i int) int { return int(m.Indices[i]) }
	}
	for i := 0; i+2 < n; i += 3 {
		a, b, c := at(i), at(i+1), at(i+2)
		tris++
		if max(a, b, c) >= len(m.Positions) {
			degenerate++
			continue
		}
		pa, pb, pc := m.Positions[a], m.Positions[b], m.Positions[c]
		e1 := [3]float64{float64(pb.X - pa.X), float64(pb.Y - pa.Y), float64(pb.Z - pa.Z)}
		e2 := [3]float64{float64(pc.X - pa.X), float64(pc.Y - pa.Y), float64(pc.Z - pa.Z)}
		cx := e1[1]*e2[2] - e1[2]*e2[1]
		cy := e1[2]*e2[0] - e1[0]*e2[2]
		cz := e1[0]*e2[1] - e1[1]*e2[0]
		if cx*cx+cy*cy+cz*cz <= DegenerateCross {
			degenerate++
		}
	}
	return tris, degenerate
}

func Clamp(v, lo, hi float32) float32 { return min(max(v, lo), hi) }

// corners returns the 8 corners of b.
func Corners(b math3d.AABB) [8]math3d.Vec3 {
	var cs [8]math3d.Vec3
	for i := range cs {
		c := b.Min
		if i&1 != 0 {
			c.X = b.Max.X
		}
		if i&2 != 0 {
			c.Y = b.Max.Y
		}
		if i&4 != 0 {
			c.Z = b.Max.Z
		}
		cs[i] = c
	}
	return cs
}

// shadowExtent is the width in metres of a res-texel directional shadow map along dir fitted to region, as scenemodel.Renderer fits it from the default config (render3d DirectionalShadowConfig.FitExtent).
func ShadowExtent(dir math3d.Vec3, region math3d.AABB, res int) float32 {
	cfg := render3d.DefaultDirectionalShadowConfig()
	cfg.Resolution = uint32(res)
	extent, _ := cfg.FitExtent(dir, region)
	return extent
}

// casterLabel names the drawable d in a message: its object, followed by its glTF node when the object draws more than one part, since the size measured is that part's and not the whole object's.
func CasterLabel(d *DrawInfo) string {
	label := strconv.Quote(d.Owner.Id)
	if len(d.Owner.Draws) < 2 {
		return label
	}
	if n := scenecore1.NodeName(d.D); n != "" {
		return label + "/" + n
	}
	return "a part of " + label
}

func StrictlyInside(b math3d.AABB, p math3d.Vec3) bool {
	return p.X > b.Min.X && p.X < b.Max.X && p.Y > b.Min.Y && p.Y < b.Max.Y && p.Z > b.Min.Z && p.Z < b.Max.Z
}

// boxesTouch reports whether a and b, each grown by IslandGap, overlap.
func BoxesTouch(a, b math3d.AABB) bool {
	return a.Min.X-IslandGap <= b.Max.X+IslandGap && a.Max.X+IslandGap >= b.Min.X-IslandGap &&
		a.Min.Y-IslandGap <= b.Max.Y+IslandGap && a.Max.Y+IslandGap >= b.Min.Y-IslandGap &&
		a.Min.Z-IslandGap <= b.Max.Z+IslandGap && a.Max.Z+IslandGap >= b.Min.Z-IslandGap
}

// separation returns the per-axis shift that moves a until it touches b: zero on an axis where they overlap.
func Separation(a, b math3d.AABB) math3d.Vec3 {
	axis := func(amin, amax, bmin, bmax float32) float32 {
		switch {
		case amax < bmin:
			return bmin - amax
		case amin > bmax:
			return bmax - amin
		}
		return 0
	}
	return math3d.Vec3{
		X: axis(a.Min.X, a.Max.X, b.Min.X, b.Max.X),
		Y: axis(a.Min.Y, a.Max.Y, b.Min.Y, b.Max.Y),
		Z: axis(a.Min.Z, a.Max.Z, b.Min.Z, b.Max.Z),
	}
}

// toParentSpace converts the world displacement d into the space of a parent with world transform p: S⁻¹·R⁻¹·d.
func ToParentSpace(p math3d.Transform, d math3d.Vec3) math3d.Vec3 {
	v := p.Rot.Norm().Inverse().RotateVec3(d)
	div := func(x, s float32) float32 {
		if s == 0 {
			return x
		}
		return x / s
	}
	return math3d.Vec3{X: div(v.X, p.Scale.X), Y: div(v.Y, p.Scale.Y), Z: div(v.Z, p.Scale.Z)}
}

func (oi *ObjInfo) Kind() string {
	switch {
	case oi.IsCamera:
		return "camera"
	case oi.IsLight:
		return "light"
	case oi.Tris > 0:
		return "mesh"
	}
	return "group"
}

// eulerZYX returns the angles x, y, z in radians with q = Rz(z)·Ry(y)·Rx(x), the order sceneformat.ObjectLocalTransform3D composes rotX, rotY and rotZ in. At y = ±90° it puts the whole turn about Z into z and returns x = 0.
func EulerZYX(q math3d.Quat) (x, y, z float64) {
	q = q.Norm()
	qx, qy, qz, qw := float64(q.X), float64(q.Y), float64(q.Z), float64(q.W)
	m00 := 1 - 2*(qy*qy+qz*qz)
	m01 := 2 * (qx*qy - qw*qz)
	m10 := 2 * (qx*qy + qw*qz)
	m11 := 1 - 2*(qx*qx+qz*qz)
	m20 := 2 * (qx*qz - qw*qy)
	m21 := 2 * (qy*qz + qw*qx)
	m22 := 1 - 2*(qx*qx+qy*qy)
	y = math.Asin(max(-1, min(1, -m20)))
	if math.Hypot(m21, m22) > 1e-6 {
		return math.Atan2(m21, m22), y, math.Atan2(m10, m00)
	}
	return 0, y, math.Atan2(-m01, m11)
}

// rd converts radians to degrees rounded to 4 decimals.
func Rd(rad float64) float64 { return scenecore2.R4(rad * 180 / math.Pi) }

func InternalVec(v math3d.Vec3) scenecore2.Vec {
	return scenecore2.Vec{scenecore2.R4(v.X), scenecore2.R4(v.Y), scenecore2.R4(v.Z)}
}

func InternalBox(b math3d.AABB) *scenecore4.Box {
	return &scenecore4.Box{Min: InternalVec(b.Min), Max: InternalVec(b.Max)}
}

func FmtVec(v scenecore2.Vec) string {
	return "[" + Num(v[0]) + ", " + Num(v[1]) + ", " + Num(v[2]) + "]"
}

func QuoteAll(ids []string) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = fmt.Sprintf("%q", id)
	}
	return out
}

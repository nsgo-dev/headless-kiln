package scene

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/physics3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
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
	Counts      Counts      `json:"counts"`
	WorldBounds *Box        `json:"worldBounds,omitempty"`
	Camera      *CameraInfo `json:"camera,omitempty"`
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

// Vec is a 3D vector rounded to 4 decimals.
type Vec [3]float64

// Box is an axis-aligned box in world space.
type Box struct {
	Min Vec `json:"min"`
	Max Vec `json:"max"`
}

// CameraInfo is the camera the scene is seen through: a camera object of the scene, or the camera of a cutscene's camera track.
type CameraInfo struct {
	Object      string  `json:"object,omitempty"`
	CameraTrack string  `json:"cameraTrack,omitempty"`
	Projection  string  `json:"projection"`
	FOVDeg      float64 `json:"fovDeg,omitempty"`      // vertical field of view of a perspective camera
	OrthoHeight float64 `json:"orthoHeight,omitempty"` // view height of an orthographic camera
	Near        float64 `json:"near"`
	Far         float64 `json:"far"`
	Position    Vec     `json:"position"`
	Forward     Vec     `json:"forward"`
	Aspect      float64 `json:"aspect"`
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
	AABB                *Box        `json:"aabb,omitempty"`
	SubtreeAABB         *Box        `json:"subtreeAabb,omitempty"`
	Vertices            int         `json:"vertices,omitempty"`
	Triangles           int         `json:"triangles"`
	DegenerateTriangles int         `json:"degenerateTriangles"`
	HasUV               *bool       `json:"hasUV,omitempty"`
	SkinJoints          int         `json:"skinJoints,omitempty"`
	CastsShadow         bool        `json:"castsShadow"`
	Screen              *ScreenInfo `json:"screen,omitempty"`
	// VisibleAfterRender is whether any part of the object survived the renderer's culling; set by kiln inspect -render.
	VisibleAfterRender *bool `json:"visibleAfterRender,omitempty"`
}

// World is an object's world transform; RotDeg are the Euler angles in degrees that compose as Rz·Ry·Rx, as the scene format's rotX, rotY and rotZ do.
type World struct {
	Pos    Vec `json:"pos"`
	RotDeg Vec `json:"rotDeg"`
	Scale  Vec `json:"scale"`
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

// Inspect measures the built scene at its current pose, as kiln inspect reports it, and checks what the build cannot: whether there is a camera and light, whether the objects are in view and big enough to see, whether a part floats, and whether the shadow map is fine enough. Every object, light and island is listed in document order; the diagnostics are sorted. It returns nil, nil when nothing was built.
func Inspect(s *Scene, o InspectOptions) (*Report, []diag.Diagnostic) {
	if s == nil || s.Built == nil {
		return nil, nil
	}
	if o.Width <= 0 || o.Height <= 0 {
		o.Width, o.Height = 1, 1
	}
	in := newInspector(s, o)
	rep := &Report{Counts: in.counts(), Lights: in.lights(), Islands: in.islands(), Lightmaps: in.lightmaps()}
	if b, ok := sceneWorldBounds(s.Built); ok {
		rep.WorldBounds = box(b)
	}
	rep.Camera = in.camera()
	if d, ok := NoLightsDiagnostic(s); ok {
		in.ds = append(in.ds, d)
	}
	in.framing()
	in.floating()
	in.coarseShadow(rep.Lights)
	in.skinChecks()
	if o.Nodes {
		rep.Nodes = in.nodes()
	}
	diag.Sort(in.ds)
	return rep, in.ds
}

// NoLightsDiagnostic is the no-lights warning for a built scene that has nothing to light it, as kiln check reports it and kiln render repeats it for lit shading.
func NoLightsDiagnostic(s *Scene) (diag.Diagnostic, bool) {
	if s == nil || s.Built == nil || s.Built.HasSceneLighting() {
		return diag.Diagnostic{}, false
	}
	return diag.Diagnostic{
		Severity: diag.Warning, Code: diag.CodeNoLights, Stage: diag.StageScene, File: s.Path,
		Message: "the scene has no light objects and no environment section, so nothing lights it",
		Fix:     "add an object with light: {kind: directional}, or an environment section with an ambient intensity",
	}, true
}

// inspector holds the scene's objects and drawables with the measurements the checks share.
type inspector struct {
	s       *Scene
	o       InspectOptions
	objs    []*objInfo // document order
	byID    map[string]*objInfo
	draws   []drawInfo         // visible drawables, in Built.Drawables order
	camObj  *scenemodel.Camera // nil without a camera, or when the camera is a cutscene's
	cam     *scene3d.Camera    // nil without a camera
	camRef  string             // the camera as messages name it: camera "id", or cutscene camera "track"
	frustum math3d.Frustum
	view    math3d.Mat4
	ds      []diag.Diagnostic
}

type objInfo struct {
	id         string
	doc        *sceneformat.ObjectDoc
	parent     *objInfo
	node       *scene3d.Node
	own, sub   math3d.AABB // bounds of the drawables of the object, and of its subtree
	draws      []int       // indices into inspector.draws of the object's own drawables
	subDraws   []int       // and of its subtree's, own first, then each child's in order
	verts      int
	tris       int
	degen      int
	hasUV      bool
	hasParts   bool
	skinJoints int
	casts      bool
	screen     screenInfo
	isLight    bool
	isCamera   bool
}

// screenInfo is the projection of an object's subtree bounds.
type screenInfo struct {
	valid     bool // the subtree has bounds and there is a camera
	inFrustum bool
	behind    bool
	bbox      [4]float32 // clamped pixels; meaningful when hasBox
	hasBox    bool
	area      float32 // square pixels
}

type drawInfo struct {
	d     *scenemodel.Drawable
	owner *objInfo
	box   math3d.AABB
	// hull is the convex hull of the drawable's world-space vertices, set when it is exact: the drawable spans a volume and its hull fits in physics3d.MaxHullVertices.
	hull    physics3d.Shape
	hasHull bool
}

func newInspector(s *Scene, o InspectOptions) *inspector {
	in := &inspector{s: s, o: o, byID: map[string]*objInfo{}}
	byDoc := map[*sceneformat.ObjectDoc]*objInfo{}
	walkDoc(s.Doc, func(od, parent *sceneformat.ObjectDoc, _ string) {
		oi := &objInfo{id: od.ID, doc: od, parent: byDoc[parent], node: s.Built.Objects[od.ID], own: math3d.AABBEmpty(), sub: math3d.AABBEmpty()}
		byDoc[od] = oi
		in.objs = append(in.objs, oi)
		if _, dup := in.byID[od.ID]; !dup {
			in.byID[od.ID] = oi
		}
	})
	for _, l := range s.Built.Lights {
		if oi := in.byID[l.Object]; oi != nil {
			oi.isLight = true
		}
	}
	for _, c := range s.Built.Cameras {
		if oi := in.byID[c.Object]; oi != nil {
			oi.isCamera = true
		}
	}
	for _, d := range s.Built.Drawables {
		owner := in.byID[d.Object]
		if owner == nil {
			continue
		}
		if j := drawableSkinJoints(d); j > owner.skinJoints {
			owner.skinJoints = j
		}
		for pi := range d.Parts {
			m := d.Parts[pi].Mesh
			t, dg := countTriangles(m)
			owner.verts += len(m.Positions)
			owner.tris += t
			owner.degen += dg
			owner.hasParts = true
			if len(m.UVs) > 0 {
				owner.hasUV = true
			}
		}
		if !shown(d.Node) {
			continue
		}
		b := drawableBounds(d)
		if b.Empty() {
			continue
		}
		owner.casts = owner.casts || d.Shadow.CastsShadow()
		owner.own = owner.own.Union(b)
		owner.draws = append(owner.draws, len(in.draws))
		di := drawInfo{d: d, owner: owner, box: b}
		di.hull, di.hasHull = drawableHull(d)
		in.draws = append(in.draws, di)
	}
	// Subtree bounds and drawables: children follow their parent in document order, so a reverse walk sees every child before its parent.
	for i := len(in.objs) - 1; i >= 0; i-- {
		oi := in.objs[i]
		oi.sub = oi.sub.Union(oi.own)
		oi.subDraws = append(slices.Clone(oi.draws), oi.subDraws...)
		if p := oi.parent; p != nil {
			p.sub = p.sub.Union(oi.sub)
			p.subDraws = append(slices.Clone(oi.subDraws), p.subDraws...)
		}
	}
	if c, ok := s.Built.ActiveCameraObject(); ok || o.Camera != nil {
		if o.Camera != nil {
			cam := *o.Camera
			in.cam, in.camRef = &cam, fmt.Sprintf("cutscene camera %q", o.CameraTrack)
		} else {
			in.camObj = c
			in.cam, in.camRef = c.SceneCamera(float32(o.Width)/float32(o.Height)), fmt.Sprintf("camera %q", c.Object)
		}
		in.frustum = in.cam.Frustum()
		in.view = in.cam.ViewMatrix()
		for _, oi := range in.objs {
			oi.screen = in.project(oi.sub)
		}
	} else {
		in.add("", "", diag.Error, diag.CodeNoCamera, "the scene has no camera to look through",
			"add an object with camera: {current: true}")
	}
	return in
}

// shown reports whether the node and its ancestors are visible and enabled, which is when scenemodel draws it.
func shown(n *scene3d.Node) bool {
	return n != nil && n.EffectiveVisible() && n.EffectiveEnabled()
}

// drawableBounds is the world bounds of every part d draws at the current pose: a rigid part's mesh bounds through its node's world matrix, as scenemodel.Built.WorldBounds measures them, and a skinned part's vertices through its joints (see partWorldPositions).
func drawableBounds(d *scenemodel.Drawable) math3d.AABB {
	b := math3d.AABBEmpty()
	world := d.Node.WorldMatrix()
	var jm []math3d.Mat4
	for pi := range d.Parts {
		if skinnedPart(d, pi) {
			for _, w := range partWorldPositions(d, pi, &jm) {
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
func drawableHull(d *scenemodel.Drawable) (physics3d.Shape, bool) {
	var pts []physics3d.Vec3
	var jm []math3d.Mat4
	for pi := range d.Parts {
		for _, w := range partWorldPositions(d, pi, &jm) {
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
func countTriangles(m render3d.Mesh) (tris, degenerate int) {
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

// project measures where the box b lands in the image of the inspector's camera.
func (in *inspector) project(b math3d.AABB) screenInfo {
	if b.Empty() || in.cam == nil {
		return screenInfo{}
	}
	si := screenInfo{valid: true, inFrustum: in.frustum.IntersectsAABB(b)}
	w, h := float32(in.o.Width), float32(in.o.Height)
	minX, minY := float32(math.Inf(1)), float32(math.Inf(1))
	maxX, maxY := float32(math.Inf(-1)), float32(math.Inf(-1))
	front := 0
	for _, p := range corners(b) {
		// The view looks down -Z, so a corner with view z at or above zero is at or behind the eye plane.
		if in.view.TransformPoint(p).Z >= -1e-6 {
			si.behind = true
			continue
		}
		sp, _, _ := in.cam.WorldToScreen(p, w, h)
		minX, minY = min(minX, sp.X), min(minY, sp.Y)
		maxX, maxY = max(maxX, sp.X), max(maxY, sp.Y)
		front++
	}
	if !si.inFrustum || front == 0 {
		return si
	}
	x0, y0 := clamp(minX, 0, w), clamp(minY, 0, h)
	x1, y1 := clamp(maxX, 0, w), clamp(maxY, 0, h)
	si.bbox, si.hasBox, si.area = [4]float32{x0, y0, x1, y1}, true, (x1-x0)*(y1-y0)
	return si
}

func clamp(v, lo, hi float32) float32 { return min(max(v, lo), hi) }

// corners returns the 8 corners of b.
func corners(b math3d.AABB) [8]math3d.Vec3 {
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

// add records a scene finding about field on the object id ("" for the scene as a whole).
func (in *inspector) add(id, field, severity, code, msg, fix string) *diag.Diagnostic {
	d := diag.Diagnostic{Severity: severity, Code: code, Stage: diag.StageScene, File: in.s.Path, Object: id, Message: msg, Fix: fix}
	if id != "" {
		d.Field, d.Line, d.Column = in.s.Locate(id, field)
	}
	in.ds = append(in.ds, d)
	return &in.ds[len(in.ds)-1]
}

func (in *inspector) counts() Counts {
	c := Counts{
		Objects:   len(in.objs),
		Drawables: len(in.s.Built.Drawables),
		Lights:    len(in.s.Built.Lights),
		Cameras:   len(in.s.Built.Cameras),
		Emitters:  len(in.s.Built.Emitters3D),
		Meshes:    in.s.Built.Meshes,
		Materials: in.s.Built.Materials,
	}
	for _, oi := range in.objs {
		c.Vertices += oi.verts
		c.Triangles += oi.tris
		c.DegenerateTriangles += oi.degen
		if oi.skinJoints > 0 {
			c.SkinnedObjects++
		}
	}
	return c
}

func (in *inspector) camera() *CameraInfo {
	if in.cam == nil {
		return nil
	}
	if in.camObj == nil {
		p := in.cam.Projection
		ci := &CameraInfo{
			CameraTrack: in.o.CameraTrack,
			Projection:  string(sceneformat.ProjectionPerspective),
			Near:        r4(p.Near),
			Far:         r4(p.Far),
			Position:    vec(in.cam.Pos),
			Forward:     vec(in.cam.Forward()),
			Aspect:      r4(float32(in.o.Width) / float32(in.o.Height)),
		}
		if p.Kind == scene3d.ProjectionOrthographic {
			ci.Projection, ci.OrthoHeight = string(sceneformat.ProjectionOrthographic), r4(p.OrthoHeight)
		} else {
			ci.FOVDeg = r4(p.FOVY * 180 / math.Pi)
		}
		return ci
	}
	doc := &in.camObj.Doc
	ci := &CameraInfo{
		Object:     in.camObj.Object,
		Projection: string(doc.EffectiveProjection()),
		Near:       r4(doc.EffectiveNear()),
		Far:        r4(doc.EffectiveFar()),
		Position:   vec(in.cam.Pos),
		Forward:    vec(in.cam.Forward()),
		Aspect:     r4(float32(in.o.Width) / float32(in.o.Height)),
	}
	if doc.EffectiveProjection() == sceneformat.ProjectionOrthographic {
		ci.OrthoHeight = r4(doc.EffectiveOrthoHeight())
	} else {
		ci.FOVDeg = r4(doc.EffectiveFOV())
	}
	return ci
}

// lights lists the scene's lights. The renderer gives a shadow map to the first visible, enabled shadowed directional and point lights and up to render3d.MaxShadowedSpotLights spot lights; the directional one is fitted to the scene's world bounds every frame (scenemodel Renderer.PrepareScene).
func (in *inspector) lights() []LightInfo {
	out := []LightInfo{}
	activeCount := map[sceneformat.LightKind]int{}
	for _, l := range in.s.Built.Lights {
		li := LightInfo{ID: l.Object, Kind: string(l.Doc.Kind), Shadows: l.Doc.Shadows}
		if l.Doc.Shadows && shown(l.Node) && activeCount[l.Doc.Kind] < shadowLightLimit(l.Doc.Kind) {
			activeCount[l.Doc.Kind]++
			switch l.Doc.Kind {
			case sceneformat.LightDirectional:
				if region, dir, ok := in.dirShadowRegion(l); ok {
					li.ShadowActive, li.ShadowMapPx, li.ShadowTexelWorld = true, in.shadowRes(), r4(shadowExtent(dir, region, in.shadowRes())/float32(in.shadowRes()))
				}
			case sceneformat.LightSpot:
				li.ShadowActive, li.ShadowMapPx = true, in.shadowRes()
			case sceneformat.LightPoint:
				li.ShadowActive, li.ShadowMapPx = true, PointShadowPx
			}
		}
		out = append(out, li)
	}
	return out
}

// lightmaps reports baked lightmaps and/or baked light probe grid loaded for the scene, or nil when none is loaded.
func (in *inspector) lightmaps() *LightmapInfo {
	b := in.s.Built
	hasLM := b.HasLightmaps()
	hasGrid := b.HasBakedLightProbeGrid()
	if !hasLM && !hasGrid && b.LightmapSidecar == nil {
		return nil
	}
	seenObj := map[string]bool{}
	seenTex := map[*scenemodel.LightmapTexture]bool{}
	objs := []string{}
	for _, d := range b.Drawables {
		for pi := range d.Parts {
			lm := d.Parts[pi].Lightmap
			if lm == nil || lm.Texture == nil {
				continue
			}
			seenTex[lm.Texture] = true
			if !seenObj[d.Object] {
				seenObj[d.Object] = true
				objs = append(objs, d.Object)
			}
		}
	}
	atlases := len(seenTex)
	if b.LightmapSidecar != nil && len(b.LightmapSidecar.Atlases) > atlases {
		atlases = len(b.LightmapSidecar.Atlases)
	}
	return &LightmapInfo{
		Atlases:            atlases,
		LightmappedObjects: objs,
		ProbeGrid:          hasGrid,
	}
}

// shadowRes is the directional and spot shadow-map resolution the scene is rendered with.
func (in *inspector) shadowRes() int {
	if in.o.ShadowRes > 0 {
		return in.o.ShadowRes
	}
	return DirShadowPx
}

// dirShadowRegion returns the world box the directional shadow map of l covers, as scenemodel.Renderer fits it, and the light's direction: scenemodel.DirectionalShadowRegion of the posed bounds of the visible drawables, clipped by light.shadow.maxDistance around the camera when there is a camera. Without a camera there is no eye to clip around, so the region is the whole bounds. The caster padding it also returns moves only the map's near plane, not its width, so it is not needed here. It reports false when the renderer would draw no map: the scene has no bounds, nothing lies within maxDistance, or the map cannot be fitted along the light.
func (in *inspector) dirShadowRegion(l *scenemodel.Light) (region math3d.AABB, dir math3d.Vec3, ok bool) {
	bounds, ok := in.s.Built.WorldBounds()
	if !ok {
		return bounds, dir, false
	}
	var eye math3d.Vec3
	maxDistance := l.Doc.Shadow.MaxDistance
	if in.cam != nil {
		eye = in.cam.Pos
	} else {
		maxDistance = 0
	}
	if region, _, ok = scenemodel.DirectionalShadowRegion(bounds, eye, maxDistance); !ok {
		return region, dir, false
	}
	dir = l.Node.WorldTransform().Rot.Norm().RotateVec3(math3d.Vec3Forward())
	if dir.LenSq() <= 1e-12 {
		dir = math3d.Vec3Forward()
	}
	cfg := render3d.DefaultDirectionalShadowConfig()
	cfg.Resolution = uint32(in.shadowRes())
	if _, err := cfg.FitExtent(dir, region); err != nil {
		return region, dir, false
	}
	return region, dir, true
}

// shadowExtent is the width in metres of a res-texel directional shadow map along dir fitted to region, as scenemodel.Renderer fits it from the default config (render3d DirectionalShadowConfig.FitExtent).
func shadowExtent(dir math3d.Vec3, region math3d.AABB, res int) float32 {
	cfg := render3d.DefaultDirectionalShadowConfig()
	cfg.Resolution = uint32(res)
	extent, _ := cfg.FitExtent(dir, region)
	return extent
}

// coarseShadow reports a directional shadow map whose texel is too large for the smallest visible caster to cast a recognisable shadow. A caster's size is the middle edge of its bounds, so a thin plate or rod still counts by its width.
func (in *inspector) coarseShadow(lights []LightInfo) {
	var sun *LightInfo
	for i := range lights {
		if lights[i].Kind == string(sceneformat.LightDirectional) && lights[i].ShadowActive {
			sun = &lights[i]
			break
		}
	}
	if sun == nil || in.cam == nil {
		return
	}
	var smallest *drawInfo
	size := float32(math.Inf(1))
	for i := range in.draws {
		d := &in.draws[i]
		if !d.d.Shadow.CastsShadow() || !in.frustum.IntersectsAABB(d.box) {
			continue
		}
		s := d.box.Size()
		e := []float32{s.X, s.Y, s.Z}
		slices.Sort(e)
		if e[1] < size {
			smallest, size = d, e[1]
		}
	}
	texel := float32(sun.ShadowTexelWorld)
	if smallest == nil || texel <= CoarseShadowFrac*size {
		return
	}
	var region math3d.AABB
	var dir math3d.Vec3
	for _, l := range in.s.Built.Lights {
		if l.Object == sun.ID {
			region, dir, _ = in.dirShadowRegion(l)
			break
		}
	}
	extent := shadowExtent(dir, region, in.shadowRes())
	fix := fmt.Sprintf("set light.shadow.maxDistance to shadow only what is near the camera, or shrink the scene's extent, usually the ground: the %d px shadow map spans %s m", in.shadowRes(), num(r4(extent)))
	if res := in.shadowResFor(dir, region, CoarseShadowFrac*size); res > 0 {
		fix = fmt.Sprintf("pass -shadow-res %d (%s m per texel), or %s", res, num(r4(shadowExtent(dir, region, res)/float32(res))), fix)
	}
	in.add(sun.ID, "light.shadows", diag.Info, diag.CodeCoarseShadow,
		fmt.Sprintf("one shadow-map texel is %s m, more than a quarter of %s (%s m across), so its shadow will be blocky or missing", num(float64(texel)), casterLabel(smallest), num(r4(size))),
		fix)
}

// casterLabel names the drawable d in a message: its object, followed by its glTF node when the object draws more than one part, since the size measured is that part's and not the whole object's.
func casterLabel(d *drawInfo) string {
	label := strconv.Quote(d.owner.id)
	if len(d.owner.draws) < 2 {
		return label
	}
	if n := nodeName(d.d); n != "" {
		return label + "/" + n
	}
	return "a part of " + label
}

// shadowResFor returns the smallest shadow-map resolution above the current one, up to render3d.MaxShadowResolution, whose texel along dir over region is at most texel metres, or 0 when none is.
func (in *inspector) shadowResFor(dir math3d.Vec3, region math3d.AABB, texel float32) int {
	for res := in.shadowRes() * 2; res <= int(render3d.MaxShadowResolution); res *= 2 {
		if shadowExtent(dir, region, res)/float32(res) <= texel {
			return res
		}
	}
	return 0
}

// framing checks every object's subtree bounds against the camera: outside-view (error), behind-camera and too-small (warnings), each reported on the topmost object it holds for, and camera-inside on each object whose own geometry encloses the camera.
func (in *inspector) framing() {
	if in.cam == nil {
		return
	}
	camRef := in.camRef
	outside := func(oi *objInfo) bool { return oi.screen.valid && !oi.screen.inFrustum }
	// A horizontal plane, such as the ground, reaching behind the camera hides nothing.
	behind := func(oi *objInfo) bool {
		return oi.screen.valid && oi.screen.behind && !outside(oi) && oi.sub.Size().Y > FlatY
	}
	small := func(oi *objInfo) bool {
		return oi.screen.valid && oi.screen.hasBox && !oi.screen.behind && oi.screen.area < TooSmallPx
	}
	topmost := func(oi *objInfo, test func(*objInfo) bool) bool {
		return test(oi) && (oi.parent == nil || !test(oi.parent))
	}
	for _, oi := range in.objs {
		c := oi.sub.Center()
		switch {
		case topmost(oi, outside):
			in.add(oi.id, "", diag.Error, diag.CodeOutsideView,
				fmt.Sprintf("%q is outside the view of %s: nothing of it is drawn", oi.id, camRef),
				fmt.Sprintf("move it into view, or aim %s at its centre %s", camRef, fmtVec(vec(c))))
		case topmost(oi, behind):
			in.add(oi.id, "", diag.Warning, diag.CodeBehindCamera,
				fmt.Sprintf("part of %q is behind %s, so the camera sits in or right next to it and the near plane cuts it", oi.id, camRef),
				fmt.Sprintf("move %s back, or move %q in front of it", camRef, oi.id))
		case topmost(oi, small):
			in.add(oi.id, "", diag.Warning, diag.CodeTooSmall,
				fmt.Sprintf("%q covers %s square pixels at %dx%d, too small to see", oi.id, num(r4(oi.screen.area)), in.o.Width, in.o.Height),
				fmt.Sprintf("move %s closer, narrow its field of view, or render larger", camRef))
		}
		if !oi.own.Empty() && strictlyInside(oi.own, in.cam.Pos) {
			in.add(oi.id, "", diag.Warning, diag.CodeCameraInside,
				fmt.Sprintf("%s is inside the bounds of %q, so it may look out from within it", camRef, oi.id),
				fmt.Sprintf("move %s out of %q", camRef, oi.id))
		}
	}
}

func strictlyInside(b math3d.AABB, p math3d.Vec3) bool {
	return p.X > b.Min.X && p.X < b.Max.X && p.Y > b.Min.Y && p.Y < b.Max.Y && p.Z > b.Min.Z && p.Z < b.Max.Z
}

// islandSets groups the drawables into islands by union-find over the touching relation (see IslandGap), and returns each island's drawable indices, islands ordered by their first drawable, and which are grounded.
func (in *inspector) islandSets() (sets [][]int, grounded []bool) {
	n := len(in.draws)
	parent := make([]int, n)
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	for i := range n {
		for j := i + 1; j < n; j++ {
			if in.touching(i, j) {
				ri, rj := find(i), find(j)
				if ri != rj {
					parent[max(ri, rj)] = min(ri, rj)
				}
			}
		}
	}
	ground := in.groundPlane()
	index := map[int]int{}
	for i := range n {
		r := find(i)
		k, ok := index[r]
		if !ok {
			k = len(sets)
			index[r] = k
			sets = append(sets, nil)
			grounded = append(grounded, false)
		}
		sets[k] = append(sets[k], i)
		if i == ground || in.draws[i].box.Min.Y <= GroundY {
			grounded[k] = true
		}
	}
	return sets, grounded
}

// groundPlane returns the index of the horizontal plane drawable with the largest area, or -1.
func (in *inspector) groundPlane() int {
	best, area := -1, float32(0)
	for i, d := range in.draws {
		s := d.box.Size()
		if s.Y <= FlatY && s.X*s.Z > area {
			best, area = i, s.X*s.Z
		}
	}
	return best
}

// touching reports whether drawables i and j touch: their bounds, grown by IslandGap, overlap, and when both have exact hulls, the hulls are at most 2*IslandGap apart.
func (in *inspector) touching(i, j int) bool {
	a, b := &in.draws[i], &in.draws[j]
	if !boxesTouch(a.box, b.box) {
		return false
	}
	if !a.hasHull || !b.hasHull {
		return true
	}
	_, _, dist, _ := physics3d.ClosestPoints(a.hull, b.hull)
	return dist <= 2*IslandGap
}

// boxesTouch reports whether a and b, each grown by IslandGap, overlap.
func boxesTouch(a, b math3d.AABB) bool {
	return a.Min.X-IslandGap <= b.Max.X+IslandGap && a.Max.X+IslandGap >= b.Min.X-IslandGap &&
		a.Min.Y-IslandGap <= b.Max.Y+IslandGap && a.Max.Y+IslandGap >= b.Min.Y-IslandGap &&
		a.Min.Z-IslandGap <= b.Max.Z+IslandGap && a.Max.Z+IslandGap >= b.Min.Z-IslandGap
}

func (in *inspector) islands() []Island {
	sets, grounded := in.islandSets()
	out := make([]Island, len(sets))
	for k, set := range sets {
		out[k] = Island{Members: in.members(set), Grounded: grounded[k]}
	}
	return out
}

// members returns the ids of the objects owning the drawables set, each once, in document order of first appearance.
func (in *inspector) members(set []int) []string {
	ids := []string{}
	for _, i := range set {
		if id := in.draws[i].owner.id; !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids
}

// floating reports every island that touches neither the ground nor anything resting on it, when the scene has a grounded island to compare with. The suggested move is the smallest per-axis shift that makes one of the island's drawables touch a grounded drawable; it is given for the topmost object whose subtree holds only the island's drawables, in that object's parent space.
func (in *inspector) floating() {
	sets, grounded := in.islandSets()
	var ground []int
	for k, set := range sets {
		if grounded[k] {
			ground = append(ground, set...)
		}
	}
	if len(ground) == 0 {
		return
	}
	for k, set := range sets {
		if grounded[k] {
			continue
		}
		var best math3d.Vec3
		bestLen, toward := float32(math.Inf(1)), ""
		for _, i := range set {
			for _, g := range ground {
				d := in.gap(i, g)
				if l := d.Len(); l < bestLen {
					best, bestLen, toward = d, l, in.draws[g].owner.id
				}
			}
		}
		inIsland := map[int]bool{}
		for _, i := range set {
			inIsland[i] = true
		}
		for _, root := range in.islandRoots(set, inIsland) {
			delta := best
			if p := root.node.Parent(); p != nil {
				delta = toParentSpace(p.WorldTransform(), best)
			}
			delta = math3d.Vec3{X: float32(r4(delta.X)), Y: float32(r4(delta.Y)), Z: float32(r4(delta.Z))}
			members := in.members(set)
			d := in.add(root.id, "", diag.Warning, diag.CodeFloatingPart,
				fmt.Sprintf("%q floats %s m from %q: the bounds of its parts (%s) touch neither the ground nor anything resting on it", root.id, num(r4(bestLen)), toward, strings.Join(quoteAll(members), ", ")),
				fmt.Sprintf("move %q by %s in its parent's space, or connect it to the rest", root.id, fmtVec(vec(delta))))
			d.Suggest = &diag.Suggest{Object: root.id, PosDelta: [3]float32{delta.X, delta.Y, delta.Z}}
		}
	}
}

// islandRoots returns, in document order, the topmost objects whose subtree drawables all belong to the island, reached by climbing from each owner of the island's drawables.
func (in *inspector) islandRoots(set []int, inIsland map[int]bool) []*objInfo {
	only := func(oi *objInfo) bool {
		for _, i := range oi.subDraws {
			if !inIsland[i] {
				return false
			}
		}
		return true
	}
	seen := map[*objInfo]bool{}
	for _, i := range set {
		oi := in.draws[i].owner
		for oi.parent != nil && only(oi.parent) {
			oi = oi.parent
		}
		seen[oi] = true
	}
	var roots []*objInfo
	for _, oi := range in.objs {
		if seen[oi] {
			roots = append(roots, oi)
		}
	}
	return roots
}

// gap returns the shift that moves drawable i until it touches drawable g: from i's nearest point to g's when both have exact hulls, otherwise the per-axis separation of their bounds.
func (in *inspector) gap(i, g int) math3d.Vec3 {
	a, b := &in.draws[i], &in.draws[g]
	if a.hasHull && b.hasHull {
		pa, pb, dist, _ := physics3d.ClosestPoints(a.hull, b.hull)
		if !math.IsInf(float64(dist), 0) {
			return math3d.Vec3{X: pb.X - pa.X, Y: pb.Y - pa.Y, Z: pb.Z - pa.Z}
		}
	}
	return separation(a.box, b.box)
}

// separation returns the per-axis shift that moves a until it touches b: zero on an axis where they overlap.
func separation(a, b math3d.AABB) math3d.Vec3 {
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
func toParentSpace(p math3d.Transform, d math3d.Vec3) math3d.Vec3 {
	v := p.Rot.Norm().Inverse().RotateVec3(d)
	div := func(x, s float32) float32 {
		if s == 0 {
			return x
		}
		return x / s
	}
	return math3d.Vec3{X: div(v.X, p.Scale.X), Y: div(v.Y, p.Scale.Y), Z: div(v.Z, p.Scale.Z)}
}

func (in *inspector) nodes() []NodeInfo {
	out := make([]NodeInfo, 0, len(in.objs))
	for _, oi := range in.objs {
		ni := NodeInfo{ID: oi.id, Kind: oi.kind(), Vertices: oi.verts, Triangles: oi.tris, DegenerateTriangles: oi.degen, SkinJoints: oi.skinJoints, CastsShadow: oi.casts}
		if oi.hasParts {
			u := oi.hasUV
			ni.HasUV = &u
		}
		if oi.parent != nil {
			ni.Parent = oi.parent.id
		}
		_, ni.Line, _ = in.s.Locate(oi.id, "")
		if in.o.AnimatedBy != nil {
			ni.AnimatedBy = in.o.AnimatedBy(oi.id)
		}
		if oi.node != nil {
			wt := oi.node.WorldTransform()
			x, y, z := eulerZYX(wt.Rot)
			ni.World = World{Pos: vec(wt.Pos), RotDeg: Vec{rd(x), rd(y), rd(z)}, Scale: vec(wt.Scale)}
		}
		if !oi.own.Empty() {
			ni.AABB = box(oi.own)
		}
		if !oi.sub.Empty() {
			ni.SubtreeAABB = box(oi.sub)
		}
		if si := oi.screen; si.valid {
			ni.Screen = &ScreenInfo{InFrustum: si.inFrustum, BehindCamera: si.behind}
			if si.hasBox {
				ni.Screen.BBoxPx = &[4]float64{r4(si.bbox[0]), r4(si.bbox[1]), r4(si.bbox[2]), r4(si.bbox[3])}
				ni.Screen.AreaFrac = r4(si.area / float32(in.o.Width*in.o.Height))
			}
		}
		out = append(out, ni)
	}
	return out
}

func (oi *objInfo) kind() string {
	switch {
	case oi.isCamera:
		return "camera"
	case oi.isLight:
		return "light"
	case oi.tris > 0:
		return "mesh"
	}
	return "group"
}

// eulerZYX returns the angles x, y, z in radians with q = Rz(z)·Ry(y)·Rx(x), the order sceneformat.ObjectLocalTransform3D composes rotX, rotY and rotZ in. At y = ±90° it puts the whole turn about Z into z and returns x = 0.
func eulerZYX(q math3d.Quat) (x, y, z float64) {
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

// r4 rounds v to 4 decimals, without a negative zero.
func r4[T float32 | float64](v T) float64 {
	r := math.Round(float64(v)*1e4) / 1e4
	if r == 0 {
		return 0
	}
	return r
}

// rd converts radians to degrees rounded to 4 decimals.
func rd(rad float64) float64 { return r4(rad * 180 / math.Pi) }

func vec(v math3d.Vec3) Vec { return Vec{r4(v.X), r4(v.Y), r4(v.Z)} }

func box(b math3d.AABB) *Box { return &Box{Min: vec(b.Min), Max: vec(b.Max)} }

func fmtVec(v Vec) string {
	return "[" + num(v[0]) + ", " + num(v[1]) + ", " + num(v[2]) + "]"
}

func quoteAll(ids []string) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = fmt.Sprintf("%q", id)
	}
	return out
}

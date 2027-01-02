package sceneinspect

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/physics3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Inspect measures the built scene at its current pose, as kiln inspect reports it, and checks what the build cannot: whether there is a camera and light, whether the objects are in view and big enough to see, whether a thing floats, is sunk into the floor or stands in a wall, and whether the shadow map is fine enough. Every object, light and island is listed in document order; the diagnostics are sorted. It returns nil, nil when nothing was built.
func Inspect(s *sceneclothedit1.Scene, o scenescatter.InspectOptions) (*scenescatter.Report, []diag.Diagnostic) {
	if s == nil || s.Built == nil {
		return nil, nil
	}
	if o.Width <= 0 || o.Height <= 0 {
		o.Width, o.Height = 1, 1
	}
	in := newInspector(s, o)
	rep := &scenescatter.Report{Counts: in.counts(), Lights: in.lights(), Islands: in.islands(), Lightmaps: in.lightmaps()}
	if b, ok := scenescatter.SceneWorldBounds(s.Built); ok {
		rep.WorldBounds = scenescatter.InternalBox(b)
	}
	rep.Camera = in.camera()
	if d, ok := NoLightsDiagnostic(s); ok {
		in.Ds = append(in.Ds, d)
	}
	if d, ok := BakeNoLightDiagnostic(s); ok {
		in.Ds = append(in.Ds, d)
	}
	in.framing()
	in.contacts()
	in.coarseShadow(rep.Lights)
	in.lampGlint()
	in.SkinChecks()
	if o.Nodes {
		rep.Nodes = in.nodes()
	}
	diag.Sort(in.Ds)
	return rep, in.Ds
}

// NoLightsDiagnostic is the no-lights warning for a built scene that has nothing to light it, as kiln check reports it and kiln render repeats it for lit shading.
func NoLightsDiagnostic(s *sceneclothedit1.Scene) (diag.Diagnostic, bool) {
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
type Inspector struct {
	S     *sceneclothedit1.Scene `json:"-" yaml:"-" xml:"-"`
	o     scenescatter.InspectOptions
	objs  []*scenescatter.ObjInfo          // document order
	ByID  map[string]*scenescatter.ObjInfo `json:"-" yaml:"-" xml:"-"`
	draws []scenescatter.DrawInfo          // visible drawables, in Built.Drawables order
	// drawables counts the scene's drawables without those of coarser LOD levels.
	drawables int
	camObj    *scenemodel.Camera // nil without a camera, or when the camera is a cutscene's
	cam       *scene3d.Camera    // nil without a camera
	camRef    string             // the camera as messages name it: camera "id", or cutscene camera "track"
	frustum   math3d.Frustum
	view      math3d.Mat4
	surfaces  map[int]*solid    // of the drawables asked for, by index in draws
	Ds        []diag.Diagnostic `json:"-" yaml:"-" xml:"-"`
}

func newInspector(s *sceneclothedit1.Scene, o scenescatter.InspectOptions) *Inspector {
	in := &Inspector{S: s, o: o, ByID: map[string]*scenescatter.ObjInfo{}}
	byDoc := map[*sceneformat.ObjectDoc]*scenescatter.ObjInfo{}
	scenefbx.WalkDoc(s.Doc, func(od, parent *sceneformat.ObjectDoc, _ string) {
		oi := &scenescatter.ObjInfo{Id: od.ID, Doc: od, Parent: byDoc[parent], Node: s.Built.Objects[od.ID], Own: math3d.AABBEmpty(), Sub: math3d.AABBEmpty()}
		byDoc[od] = oi
		in.objs = append(in.objs, oi)
		if _, dup := in.ByID[od.ID]; !dup {
			in.ByID[od.ID] = oi
		}
	})
	for _, l := range s.Built.Lights {
		if oi := in.ByID[l.Object]; oi != nil {
			oi.IsLight = true
		}
	}
	for _, c := range s.Built.Cameras {
		if oi := in.ByID[c.Object]; oi != nil {
			oi.IsCamera = true
		}
	}
	for _, d := range s.Built.Drawables {
		// What a model draws only at a coarser LOD level stands in for geometry its finest level draws.
		if d.LODLevel() > 0 {
			continue
		}
		in.drawables++
		owner := in.ByID[d.Object]
		if owner == nil {
			continue
		}
		if j := scenecore3.DrawableSkinJoints(d); j > owner.SkinJoints {
			owner.SkinJoints = j
		}
		for pi := range d.Parts {
			m := d.Parts[pi].Mesh
			t, dg := scenescatter.CountTriangles(m)
			owner.Verts += len(m.Positions)
			owner.Tris += t
			owner.Degen += dg
			owner.HasParts = true
			if len(m.UVs) > 0 {
				owner.HasUV = true
			}
		}
		if !scenescatter.Shown(d.Node) {
			continue
		}
		b := scenescatter.DrawableBounds(d)
		if b.Empty() {
			continue
		}
		owner.Casts = owner.Casts || d.Shadow.CastsShadow()
		owner.Own = owner.Own.Union(b)
		owner.Draws = append(owner.Draws, len(in.draws))
		di := scenescatter.DrawInfo{D: d, Owner: owner, Box: b}
		di.Hull, di.HasHull = scenescatter.DrawableHull(d)
		in.draws = append(in.draws, di)
	}
	// Subtree bounds and drawables: children follow their parent in document order, so a reverse walk sees every child before its parent.
	for i := len(in.objs) - 1; i >= 0; i-- {
		oi := in.objs[i]
		oi.Sub = oi.Sub.Union(oi.Own)
		oi.SubDraws = append(slices.Clone(oi.Draws), oi.SubDraws...)
		if p := oi.Parent; p != nil {
			p.Sub = p.Sub.Union(oi.Sub)
			p.SubDraws = append(slices.Clone(oi.SubDraws), p.SubDraws...)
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
			oi.Screen = in.Project(oi.Sub)
		}
	} else {
		in.Add("", "", diag.Error, diag.CodeNoCamera, "the scene has no camera to look through",
			"add an object with camera: {current: true}")
	}
	return in
}

// project measures where the box b lands in the image of the inspector's camera.
func (in *Inspector) Project(b math3d.AABB) scenescatter.InternalScreenInfo {
	if b.Empty() || in.cam == nil {
		return scenescatter.InternalScreenInfo{}
	}
	si := scenescatter.InternalScreenInfo{Valid: true, InFrustum: in.frustum.IntersectsAABB(b)}
	w, h := float32(in.o.Width), float32(in.o.Height)
	minX, minY := float32(math.Inf(1)), float32(math.Inf(1))
	maxX, maxY := float32(math.Inf(-1)), float32(math.Inf(-1))
	front := 0
	for _, p := range scenescatter.Corners(b) {
		// The view looks down -Z, so a corner with view z at or above zero is at or behind the eye plane.
		if in.view.TransformPoint(p).Z >= -1e-6 {
			si.Behind = true
			continue
		}
		sp, _, _ := in.cam.WorldToScreen(p, w, h)
		minX, minY = min(minX, sp.X), min(minY, sp.Y)
		maxX, maxY = max(maxX, sp.X), max(maxY, sp.Y)
		front++
	}
	if !si.InFrustum || front == 0 {
		return si
	}
	x0, y0 := scenescatter.Clamp(minX, 0, w), scenescatter.Clamp(minY, 0, h)
	x1, y1 := scenescatter.Clamp(maxX, 0, w), scenescatter.Clamp(maxY, 0, h)
	si.Bbox, si.HasBox, si.Area = [4]float32{x0, y0, x1, y1}, true, (x1-x0)*(y1-y0)
	return si
}

// add records a scene finding about field on the object id ("" for the scene as a whole).
func (in *Inspector) Add(id, field, severity, code, msg, fix string) *diag.Diagnostic {
	d := diag.Diagnostic{Severity: severity, Code: code, Stage: diag.StageScene, File: in.S.Path, Object: id, Message: msg, Fix: fix}
	if id != "" {
		d.Field, d.Line, d.Column = in.S.Locate(id, field)
	}
	in.Ds = append(in.Ds, d)
	return &in.Ds[len(in.Ds)-1]
}

func (in *Inspector) counts() scenescatter.Counts {
	c := scenescatter.Counts{
		Objects:   len(in.objs),
		Drawables: in.drawables,
		Lights:    len(in.S.Built.Lights),
		Cameras:   len(in.S.Built.Cameras),
		Emitters:  len(in.S.Built.Emitters3D),
		Meshes:    in.S.Built.Meshes,
		Materials: in.S.Built.Materials,
	}
	for _, oi := range in.objs {
		c.Vertices += oi.Verts
		c.Triangles += oi.Tris
		c.DegenerateTriangles += oi.Degen
		if oi.SkinJoints > 0 {
			c.SkinnedObjects++
		}
	}
	return c
}

func (in *Inspector) camera() *scenescatter.CameraInfo {
	if in.cam == nil {
		return nil
	}
	if in.camObj == nil {
		p := in.cam.Projection
		ci := &scenescatter.CameraInfo{
			CameraTrack: in.o.CameraTrack,
			Projection:  string(sceneformat.ProjectionPerspective),
			Near:        scenecore2.R4(p.Near),
			Far:         scenecore2.R4(p.Far),
			Position:    scenescatter.InternalVec(in.cam.Pos),
			Forward:     scenescatter.InternalVec(in.cam.Forward()),
			Aspect:      scenecore2.R4(float32(in.o.Width) / float32(in.o.Height)),
		}
		if p.Kind == scene3d.ProjectionOrthographic {
			ci.Projection, ci.OrthoHeight = string(sceneformat.ProjectionOrthographic), scenecore2.R4(p.OrthoHeight)
		} else {
			ci.FOVDeg = scenecore2.R4(p.FOVY * 180 / math.Pi)
		}
		return ci
	}
	doc := &in.camObj.Doc
	ci := &scenescatter.CameraInfo{
		Object:     in.camObj.Object,
		Projection: string(doc.EffectiveProjection()),
		Near:       scenecore2.R4(doc.EffectiveNear()),
		Far:        scenecore2.R4(doc.EffectiveFar()),
		Position:   scenescatter.InternalVec(in.cam.Pos),
		Forward:    scenescatter.InternalVec(in.cam.Forward()),
		Aspect:     scenecore2.R4(float32(in.o.Width) / float32(in.o.Height)),
	}
	if doc.EffectiveProjection() == sceneformat.ProjectionOrthographic {
		ci.OrthoHeight = scenecore2.R4(doc.EffectiveOrthoHeight())
	} else {
		ci.FOVDeg = scenecore2.R4(doc.EffectiveFOV())
	}
	return ci
}

// lights lists the scene's lights. The renderer gives a shadow map to the first visible, enabled shadowed directional and point lights and up to render3d.MaxShadowedSpotLights spot lights; the directional one is fitted to the scene's world bounds every frame (scenemodel Renderer.PrepareScene).
func (in *Inspector) lights() []scenescatter.LightInfo {
	out := []scenescatter.LightInfo{}
	activeCount := map[sceneformat.LightKind]int{}
	for _, l := range in.S.Built.Lights {
		li := scenescatter.LightInfo{ID: l.Object, Kind: string(l.Doc.Kind), Shadows: l.Doc.Shadows}
		if l.Doc.Shadows && scenescatter.Shown(l.Node) && activeCount[l.Doc.Kind] < scenescatter.ShadowLightLimit(l.Doc.Kind) {
			activeCount[l.Doc.Kind]++
			switch l.Doc.Kind {
			case sceneformat.LightDirectional:
				if region, dir, ok := in.DirShadowRegion(l); ok {
					li.ShadowActive, li.ShadowMapPx, li.ShadowTexelWorld = true, in.shadowRes(), scenecore2.R4(scenescatter.ShadowExtent(dir, region, in.shadowRes())/float32(in.shadowRes()))
				}
			case sceneformat.LightSpot:
				li.ShadowActive, li.ShadowMapPx = true, in.shadowRes()
			case sceneformat.LightPoint:
				li.ShadowActive, li.ShadowMapPx = true, scenescatter.PointShadowPx
			}
		}
		out = append(out, li)
	}
	return out
}

// lightmaps reports baked lightmaps and/or baked light probe grid loaded for the scene, or nil when none is loaded.
func (in *Inspector) lightmaps() *scenescatter.LightmapInfo {
	b := in.S.Built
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
	return &scenescatter.LightmapInfo{
		Atlases:            atlases,
		LightmappedObjects: objs,
		ProbeGrid:          hasGrid,
	}
}

// shadowRes is the directional and spot shadow-map resolution the scene is rendered with.
func (in *Inspector) shadowRes() int {
	if in.o.ShadowRes > 0 {
		return in.o.ShadowRes
	}
	return scenescatter.DirShadowPx
}

// dirShadowRegion returns the world box the directional shadow map of l covers, as scenemodel.Renderer fits it, and the light's direction: scenemodel.DirectionalShadowRegion of the posed bounds of the visible drawables, clipped by light.shadow.maxDistance around the camera when there is a camera. Without a camera there is no eye to clip around, so the region is the whole bounds. The caster padding it also returns moves only the map's near plane, not its width, so it is not needed here. It reports false when the renderer would draw no map: the scene has no bounds, nothing lies within maxDistance, or the map cannot be fitted along the light.
func (in *Inspector) DirShadowRegion(l *scenemodel.Light) (region math3d.AABB, dir math3d.Vec3, ok bool) {
	bounds, ok := in.S.Built.WorldBounds()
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

// coarseShadow reports a directional shadow map whose texel is too large for the smallest visible caster to cast a recognisable shadow. A caster's size is the middle edge of its bounds, so a thin plate or rod still counts by its width.
func (in *Inspector) coarseShadow(lights []scenescatter.LightInfo) {
	var sun *scenescatter.LightInfo
	for i := range lights {
		if lights[i].Kind == string(sceneformat.LightDirectional) && lights[i].ShadowActive {
			sun = &lights[i]
			break
		}
	}
	if sun == nil || in.cam == nil {
		return
	}
	var smallest *scenescatter.DrawInfo
	size := float32(math.Inf(1))
	for i := range in.draws {
		d := &in.draws[i]
		if !d.D.Shadow.CastsShadow() || !in.frustum.IntersectsAABB(d.Box) {
			continue
		}
		s := d.Box.Size()
		e := []float32{s.X, s.Y, s.Z}
		slices.Sort(e)
		if e[1] < size {
			smallest, size = d, e[1]
		}
	}
	texel := float32(sun.ShadowTexelWorld)
	if smallest == nil || texel <= scenescatter.CoarseShadowFrac*size {
		return
	}
	var region math3d.AABB
	var dir math3d.Vec3
	for _, l := range in.S.Built.Lights {
		if l.Object == sun.ID {
			region, dir, _ = in.DirShadowRegion(l)
			break
		}
	}
	extent := scenescatter.ShadowExtent(dir, region, in.shadowRes())
	fix := fmt.Sprintf("set light.shadow.maxDistance to shadow only what is near the camera, or shrink the scene's extent, usually the ground: the %d px shadow map spans %s m", in.shadowRes(), scenescatter.Num(scenecore2.R4(extent)))
	if res := in.shadowResFor(dir, region, scenescatter.CoarseShadowFrac*size); res > 0 {
		fix = fmt.Sprintf("pass -shadow-res %d (%s m per texel), or %s", res, scenescatter.Num(scenecore2.R4(scenescatter.ShadowExtent(dir, region, res)/float32(res))), fix)
	}
	in.Add(sun.ID, "light.shadows", diag.Info, diag.CodeCoarseShadow,
		fmt.Sprintf("one shadow-map texel is %s m, more than a quarter of %s (%s m across), so its shadow will be blocky or missing", scenescatter.Num(float64(texel)), scenescatter.CasterLabel(smallest), scenescatter.Num(scenecore2.R4(size))),
		fix)
}

// shadowResFor returns the smallest shadow-map resolution above the current one, up to render3d.MaxShadowResolution, whose texel along dir over region is at most texel metres, or 0 when none is.
func (in *Inspector) shadowResFor(dir math3d.Vec3, region math3d.AABB, texel float32) int {
	for res := in.shadowRes() * 2; res <= int(render3d.MaxShadowResolution); res *= 2 {
		if scenescatter.ShadowExtent(dir, region, res)/float32(res) <= texel {
			return res
		}
	}
	return 0
}

// framing checks every object's subtree bounds against the camera: outside-view (error), behind-camera and too-small (warnings), each reported on the topmost object it holds for, and camera-inside on each object whose own geometry encloses the camera.
func (in *Inspector) framing() {
	if in.cam == nil {
		return
	}
	camRef := in.camRef
	outside := func(oi *scenescatter.ObjInfo) bool { return oi.Screen.Valid && !oi.Screen.InFrustum }
	// A horizontal plane, such as the ground, reaching behind the camera hides nothing.
	behind := func(oi *scenescatter.ObjInfo) bool {
		return oi.Screen.Valid && oi.Screen.Behind && !outside(oi) && oi.Sub.Size().Y > scenescatter.FlatY && in.byCamera(oi.SubDraws)
	}
	tiny := func(oi *scenescatter.ObjInfo) bool {
		return oi.Screen.Valid && oi.Screen.HasBox && !oi.Screen.Behind && oi.Screen.Area < scenescatter.TooSmallPx
	}
	// Of a model the scene repeats, such as grass or trees, some may stand far off while others are seen.
	seen := map[string]bool{}
	for _, oi := range in.objs {
		if m := oi.Doc.Model; m != "" && oi.Screen.Valid && oi.Screen.HasBox && oi.Screen.InFrustum && !tiny(oi) {
			seen[m] = true
		}
	}
	small := func(oi *scenescatter.ObjInfo) bool { return tiny(oi) && !seen[oi.Doc.Model] }
	topmost := func(oi *scenescatter.ObjInfo, test func(*scenescatter.ObjInfo) bool) bool {
		return test(oi) && (oi.Parent == nil || !test(oi.Parent))
	}
	for _, oi := range in.objs {
		c := oi.Sub.Center()
		switch {
		case topmost(oi, outside):
			in.Add(oi.Id, "", diag.Error, diag.CodeOutsideView,
				fmt.Sprintf("%q is outside the view of %s: nothing of it is drawn", oi.Id, camRef),
				fmt.Sprintf("move it into view, or aim %s at its centre %s", camRef, scenescatter.FmtVec(scenescatter.InternalVec(c))))
		case topmost(oi, behind):
			in.Add(oi.Id, "", diag.Warning, diag.CodeBehindCamera,
				fmt.Sprintf("part of %q is behind %s, so the camera sits in or right next to it and the near plane cuts it", oi.Id, camRef),
				fmt.Sprintf("move %s back, or move %q in front of it", camRef, oi.Id))
		case topmost(oi, small):
			in.Add(oi.Id, "", diag.Warning, diag.CodeTooSmall,
				fmt.Sprintf("%q covers %s square pixels at %dx%d, too small to see", oi.Id, scenescatter.Num(scenecore2.R4(oi.Screen.Area)), in.o.Width, in.o.Height),
				fmt.Sprintf("move %s closer, narrow its field of view, or render larger", camRef))
		}
		if !oi.Own.Empty() && scenescatter.StrictlyInside(oi.Own, in.cam.Pos) && in.aroundCamera(oi.Draws) {
			in.Add(oi.Id, "", diag.Warning, diag.CodeCameraInside,
				fmt.Sprintf("%s is inside %q, so it looks out from within it", camRef, oi.Id),
				fmt.Sprintf("move %s out of %q", camRef, oi.Id))
		}
	}
}

// cameraReach is how close, in metres, a surface must be to the camera for it to sit in or right next to it, unless its near plane is farther away than half of that.
const cameraReach = 0.2

// byCamera reports whether the camera sits in or right next to one of draws. Around an object that only reaches past the camera, such as a room or an arch, it has air on all sides. An orthographic camera has no such place: what reaches behind it is cut wherever it is.
func (in *Inspector) byCamera(draws []int) bool {
	if in.cam.Projection.Kind == scene3d.ProjectionOrthographic {
		return true
	}
	reach := max(cameraReach, 2*in.cam.Projection.Near)
	eye := math3d.AABB{Min: in.cam.Pos, Max: in.cam.Pos}
	return in.aroundCamera(draws) || slices.ContainsFunc(draws, func(i int) bool {
		return boxGap(in.draws[i].Box, eye) <= reach && in.surface(i).within(in.cam.Pos, reach)
	})
}

// aroundCamera reports whether the camera is inside the solid one of draws bounds: in the air of a room modelled with its walls it is not.
func (in *Inspector) aroundCamera(draws []int) bool {
	return slices.ContainsFunc(draws, func(i int) bool {
		return scenescatter.StrictlyInside(in.draws[i].Box, in.cam.Pos) && in.surface(i).tree().Inside(wide(in.cam.Pos))
	})
}

// surface returns the surface of drawable i at the current pose, gathering it once.
func (in *Inspector) surface(i int) *solid {
	if in.surfaces == nil {
		in.surfaces = map[int]*solid{}
	}
	s := in.surfaces[i]
	if s == nil {
		s = newSolid([]*scenemodel.Drawable{in.draws[i].D})
		in.surfaces[i] = s
	}
	return s
}

// islandSets groups the drawables into islands by union-find over the touching relation (see IslandGap), and returns each island's drawable indices, islands ordered by their first drawable, and which are grounded.
func (in *Inspector) islandSets() (sets [][]int, grounded []bool) {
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
		if i == ground || in.draws[i].Box.Min.Y <= scenescatter.GroundY {
			grounded[k] = true
		}
	}
	return sets, grounded
}

// groundPlane returns the index of the horizontal plane drawable with the largest area, or -1.
func (in *Inspector) groundPlane() int {
	best, area := -1, float32(0)
	for i, d := range in.draws {
		s := d.Box.Size()
		if s.Y <= scenescatter.FlatY && s.X*s.Z > area {
			best, area = i, s.X*s.Z
		}
	}
	return best
}

// touching reports whether drawables i and j touch: their bounds, grown by IslandGap, overlap, and when both have exact hulls, the hulls are at most 2*IslandGap apart.
func (in *Inspector) touching(i, j int) bool {
	a, b := &in.draws[i], &in.draws[j]
	if !scenescatter.BoxesTouch(a.Box, b.Box) {
		return false
	}
	if !a.HasHull || !b.HasHull {
		return true
	}
	_, _, dist, _ := physics3d.ClosestPoints(a.Hull, b.Hull)
	return dist <= 2*scenescatter.IslandGap
}

func (in *Inspector) islands() []scenescatter.Island {
	sets, grounded := in.islandSets()
	out := make([]scenescatter.Island, len(sets))
	for k, set := range sets {
		out[k] = scenescatter.Island{Members: in.members(set), Grounded: grounded[k]}
	}
	return out
}

// members returns the ids of the objects owning the drawables set, each once, in document order of first appearance.
func (in *Inspector) members(set []int) []string {
	ids := []string{}
	for _, i := range set {
		if id := in.draws[i].Owner.Id; !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids
}

// floating reports every island that touches neither the ground nor anything resting on it, when the scene has a grounded island to compare with. The suggested move is the smallest per-axis shift that makes one of the island's drawables touch a grounded drawable; it is given for the topmost object whose subtree holds only the island's drawables, in that object's parent space. The islands judged says yes to are left out. It returns the drawables of the islands it reported.
func (in *Inspector) floating(judged func(island []int) bool) (reported []bool) {
	reported = make([]bool, len(in.draws))
	sets, grounded := in.islandSets()
	var ground []int
	for k, set := range sets {
		if grounded[k] {
			ground = append(ground, set...)
		}
	}
	if len(ground) == 0 {
		return reported
	}
	for k, set := range sets {
		if grounded[k] || judged(set) {
			continue
		}
		for _, i := range set {
			reported[i] = true
		}
		var best math3d.Vec3
		bestLen, toward := float32(math.Inf(1)), ""
		for _, i := range set {
			for _, g := range ground {
				d := in.Gap(i, g)
				if l := d.Len(); l < bestLen {
					best, bestLen, toward = d, l, in.draws[g].Owner.Id
				}
			}
		}
		inIsland := map[int]bool{}
		for _, i := range set {
			inIsland[i] = true
		}
		for _, root := range in.islandRoots(set, inIsland) {
			delta := best
			if p := root.Node.Parent(); p != nil {
				delta = scenescatter.ToParentSpace(p.WorldTransform(), best)
			}
			delta = math3d.Vec3{X: float32(scenecore2.R4(delta.X)), Y: float32(scenecore2.R4(delta.Y)), Z: float32(scenecore2.R4(delta.Z))}
			members := in.members(set)
			d := in.Add(root.Id, "", diag.Warning, diag.CodeFloatingPart,
				fmt.Sprintf("%q floats %s m from %q: the bounds of its parts (%s) touch neither the ground nor anything resting on it", root.Id, scenescatter.Num(scenecore2.R4(bestLen)), toward, strings.Join(scenescatter.QuoteAll(members), ", ")),
				fmt.Sprintf("move %q by %s in its parent's space, or connect it to the rest", root.Id, scenescatter.FmtVec(scenescatter.InternalVec(delta))))
			d.Suggest = &diag.Suggest{Object: root.Id, PosDelta: [3]float32{delta.X, delta.Y, delta.Z}}
		}
	}
	return reported
}

// islandRoots returns, in document order, the topmost objects whose subtree drawables all belong to the island, reached by climbing from each owner of the island's drawables.
func (in *Inspector) islandRoots(set []int, inIsland map[int]bool) []*scenescatter.ObjInfo {
	only := func(oi *scenescatter.ObjInfo) bool {
		for _, i := range oi.SubDraws {
			if !inIsland[i] {
				return false
			}
		}
		return true
	}
	seen := map[*scenescatter.ObjInfo]bool{}
	for _, i := range set {
		oi := in.draws[i].Owner
		for oi.Parent != nil && only(oi.Parent) {
			oi = oi.Parent
		}
		seen[oi] = true
	}
	var roots []*scenescatter.ObjInfo
	for _, oi := range in.objs {
		if seen[oi] {
			roots = append(roots, oi)
		}
	}
	return roots
}

// gap returns the shift that moves drawable i until it touches drawable g: from i's nearest point to g's when both have exact hulls, otherwise the per-axis separation of their bounds.
func (in *Inspector) Gap(i, g int) math3d.Vec3 {
	a, b := &in.draws[i], &in.draws[g]
	if a.HasHull && b.HasHull {
		pa, pb, dist, _ := physics3d.ClosestPoints(a.Hull, b.Hull)
		if !math.IsInf(float64(dist), 0) {
			return math3d.Vec3{X: pb.X - pa.X, Y: pb.Y - pa.Y, Z: pb.Z - pa.Z}
		}
	}
	return scenescatter.Separation(a.Box, b.Box)
}

func (in *Inspector) nodes() []scenescatter.NodeInfo {
	out := make([]scenescatter.NodeInfo, 0, len(in.objs))
	for _, oi := range in.objs {
		ni := scenescatter.NodeInfo{ID: oi.Id, Kind: oi.Kind(), Vertices: oi.Verts, Triangles: oi.Tris, DegenerateTriangles: oi.Degen, SkinJoints: oi.SkinJoints, CastsShadow: oi.Casts}
		if oi.HasParts {
			u := oi.HasUV
			ni.HasUV = &u
		}
		if oi.Parent != nil {
			ni.Parent = oi.Parent.Id
		}
		_, ni.Line, _ = in.S.Locate(oi.Id, "")
		if in.o.AnimatedBy != nil {
			ni.AnimatedBy = in.o.AnimatedBy(oi.Id)
		}
		if oi.Node != nil {
			wt := oi.Node.WorldTransform()
			x, y, z := scenescatter.EulerZYX(wt.Rot)
			ni.World = scenescatter.World{Pos: scenescatter.InternalVec(wt.Pos), RotDeg: scenecore2.Vec{scenescatter.Rd(x), scenescatter.Rd(y), scenescatter.Rd(z)}, Scale: scenescatter.InternalVec(wt.Scale)}
		}
		if !oi.Own.Empty() {
			ni.AABB = scenescatter.InternalBox(oi.Own)
		}
		if !oi.Sub.Empty() {
			ni.SubtreeAABB = scenescatter.InternalBox(oi.Sub)
		}
		if si := oi.Screen; si.Valid {
			ni.Screen = &scenescatter.ScreenInfo{InFrustum: si.InFrustum, BehindCamera: si.Behind}
			if si.HasBox {
				ni.Screen.BBoxPx = &[4]float64{scenecore2.R4(si.Bbox[0]), scenecore2.R4(si.Bbox[1]), scenecore2.R4(si.Bbox[2]), scenecore2.R4(si.Bbox[3])}
				ni.Screen.AreaFrac = scenecore2.R4(si.Area / float32(in.o.Width*in.o.Height))
			}
		}
		out = append(out, ni)
	}
	return out
}

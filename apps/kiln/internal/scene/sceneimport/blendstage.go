package sceneimport

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"fmt"
	"maps"
	"math"
	"path"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendshader"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/sound"
)

// BlendRender is what a .blend file sets for its renders: the picture's size in pixels and its pixels' aspect, the frame rate and range, which the scene file's render settings carry (RenderDoc), and metres per Blender unit.
type BlendRender struct {
	Width       int        `json:"width"`
	Height      int        `json:"height"`
	PixelAspect [2]float64 `json:"pixelAspect"`
	FPS         float64    `json:"fps"`
	FrameStart  int        `json:"frameStart"`
	FrameEnd    int        `json:"frameEnd"`
	UnitScale   float64    `json:"unitScale"`
}

// BlendStage is how kiln import stages a .blend scene around its GLB in a scene file, as Cycles renders it: the world as an hdr sky, its volume or mist as fog, the colour management as tonemapping, exposure and gamma, and the cameras, lights, light probes, speakers and volumes as objects, all in the GLB's frame and Blender's units until Docs places them. A light that links its light or shadows to collections puts the model's nodes on render layers the light's masks pick, through the model object's node masks.
type BlendStage struct {
	Render BlendRender
	// Dropped lists what the staging leaves out or approximates, which kiln import adds to the report.
	Dropped []Drop
	env     sceneformat.EnvironmentDoc
	world   bool
	objects []stagedObject
	roots   []stagedRoot
	joints  []stagedJoint
	// gravity is the rigid body world's gravity in the GLB's frame, nil when the stage gives the model no rigid bodies.
	gravity *[3]float64
	// nodeMasks holds the render layer light links put each drawing node of the model on, by node name, where it differs from the node above it.
	nodeMasks map[string]uint32
	sounds    []stagedSound
	camera    bool
	clipAt    float64
	clipLen   float64
	seen      map[string]bool
}

// stagedObject is one camera, light, light probe, speaker or fog volume: its world transform in the GLB's frame, which a camera, light or speaker faces down the local -Z of and a fog volume fills the unit box of, and its doc in Blender units, with an area light's size and a probe's half extents before its object's scale.
type stagedObject struct {
	name   string
	m      polymesh.Mat4
	doc    sceneformat.ObjectDoc
	area   [2]float64
	extent [3]float64
	// falloff is the fraction of a reflection probe's influence it fades over.
	falloff float64
	sound   string
	// grid is a fog volume's density grid, gzip-compressed little-endian float32 voxels.
	grid []byte
}

// stagedRoot is a root node of the GLB drawn as its own object, with the components of its rigid body and the Cycles visibility of the objects it draws, nil for Blender's defaults.
type stagedRoot struct {
	node       string
	ix         *ixNode
	m          polymesh.Mat4
	components map[string]any
	vis        *rootVisibility
}

// stagedJoint is a rigid body constraint as a joint3d object: its world transform in the GLB's frame, keeping the constraint object's own axes, its component and the roots, by index into BlendStage.roots, of the bodies it joins, which ModelObjects names.
type stagedJoint struct {
	name string
	m    polymesh.Mat4
	comp map[string]any
	a, b int
}

// stagedSound is a speaker's sound: its bytes and the extension of the file it came from.
type stagedSound struct {
	speaker string
	ext     string
	data    []byte
	pitch   float64
}

// StageFile is a file Docs names that the caller writes beside the scene.
type StageFile struct {
	Path string
	Data []byte
}

func (s *BlendStage) drop(kind, target, format string, args ...any) {
	d := Drop{Kind: kind, Target: target, Detail: fmt.Sprintf(format, args...)}
	key := d.Kind + "\x00" + d.Target + "\x00" + d.Detail
	if s.seen[key] {
		return
	}
	s.seen[key] = true
	s.Dropped = append(s.Dropped, d)
}

// RenderDoc returns the scene file's render settings for r: the picture's size, its pixels' aspect, the frame rate and the frame range, each left out where Blender's is not valid.
func (r BlendRender) RenderDoc() *sceneformat.RenderDoc {
	doc := &sceneformat.RenderDoc{}
	if r.Width > 0 && r.Height > 0 {
		doc.Resolution = &[2]int{r.Width, r.Height}
	}
	if a := r.PixelAspect; a[0] > 0 && a[1] > 0 && a[0] != a[1] {
		doc.PixelAspect = ptr(f32(a[0] / a[1]))
	}
	if r.FPS > 0 {
		doc.FPS = ptr(f32(r.FPS))
	}
	if r.FrameEnd >= r.FrameStart {
		doc.FrameRange = &[2]int{r.FrameStart, r.FrameEnd}
	}
	return doc
}

// HasCamera reports whether the stage holds the scene's active camera.
func (s *BlendStage) HasCamera() bool { return s.camera }

// Stages reports whether the scene has anything to stage: a world, a camera, light, light probe, speaker or volume, rigid bodies or objects Cycles shows otherwise than by default.
func (s *BlendStage) Stages() bool {
	return s.world || s.env.Fog != nil || len(s.objects) > 0 || slices.ContainsFunc(s.roots, func(r stagedRoot) bool { return r.components != nil || r.vis != nil })
}

// Split reports whether rigid bodies, or objects Cycles shows otherwise than by default, draw the model as an object per root node, which ModelObjects returns.
func (s *BlendStage) Split() bool { return len(s.roots) > 0 }

// ClipTiming returns where in its clips a cutscene of the scene's frame range starts and how long it lasts, in seconds: the clips are keyed at each frame's own time, so the range starts at FrameStart / FPS and lasts (FrameEnd - FrameStart) / FPS.
func (s *BlendStage) ClipTiming() (offset, length float64) { return s.clipAt, s.clipLen }

// placement is the model object's transform, which the stage's objects take too: a uniform scale k, then an offset.
type placement struct {
	k      float64
	offset [3]float64
}

func (p placement) apply(m polymesh.Mat4) polymesh.Mat4 {
	return polymesh.Translate(p.offset).Mul(polymesh.Scale([3]float64{p.k, p.k, p.k})).Mul(m)
}

// Docs places the stage as the model object is placed, scaled uniformly by k and then moved by offset, and returns the scene's environment, its sky reading the HDR file at hdr, and the objects, their ids unique among used, which it extends; prefix starts the path of each file the objects name beside the scene, which files returns with its bytes. Distances scale by k, and the power of point, spot and area lights by k² so that what they light keeps its brightness.
func (s *BlendStage) Docs(k float64, offset [3]float64, hdr, prefix string, used map[string]bool) (env *sceneformat.EnvironmentDoc, objects []sceneformat.ObjectDoc, files []StageFile) {
	p := placement{k: k, offset: offset}
	e := s.env
	if s.world {
		e.Sky = &sceneformat.SkyDoc{Kind: sceneformat.SkyHDR, HDR: hdr}
	}
	if f := s.env.Fog; f != nil {
		fog := *f
		fog.Start, fog.End, fog.Density = f32(float64(f.Start)*k), f32(float64(f.End)*k), f32(float64(f.Density)/k)
		e.Fog = &fog
	}
	for _, o := range s.objects {
		doc := o.doc
		doc.ID = uniqueID(o.name, used)
		t, r, sc := decompose(p.apply(o.m))
		doc.X, doc.Y, doc.PosZ = f32(t[0]), f32(t[1]), f32(t[2])
		doc.RotX, doc.RotY, doc.RotZ = f32(r[0]), f32(r[1]), f32(r[2])
		switch {
		case doc.Camera != nil:
			c := *doc.Camera
			c.Near, c.Far = scaled(c.Near, k), scaled(c.Far, k)
			c.OrthoHeight = scaled(c.OrthoHeight, k)
			if d := c.DOF; d != nil {
				dof := *d
				dof.FocusDistance = f32(float64(d.FocusDistance) * k)
				// The aperture is the focal length over the f-number in Blender units, which the scale makes k times as wide in metres.
				dof.FStop = f32(float64(d.FStop) / k)
				c.DOF = &dof
			}
			doc.Camera = &c
		case doc.Light != nil:
			l := *doc.Light
			if l.Kind != sceneformat.LightDirectional && l.Intensity != nil {
				l.Intensity = ptr(f32(float64(*l.Intensity) * k * k))
			}
			l.Radius = f32(float64(l.Radius) * k)
			if l.Kind == sceneformat.LightArea {
				l.Size = [2]float32{f32(o.area[0] * sc[0]), f32(o.area[1] * sc[1])}
			}
			doc.Light = &l
		case doc.ReflectionProbe != nil:
			rp := *doc.ReflectionProbe
			size := [3]float32{f32(2 * o.extent[0] * sc[0]), f32(2 * o.extent[1] * sc[1]), f32(2 * o.extent[2] * sc[2])}
			rp.Size = &size
			rp.BlendDistance = f32(o.falloff * o.extent[0] * min(sc[0], sc[1], sc[2]))
			rp.ClipNear, rp.ClipFar = scaled(rp.ClipNear, k), scaled(rp.ClipFar, k)
			doc.ReflectionProbe = &rp
		case doc.LightProbeGrid != nil:
			g := *doc.LightProbeGrid
			size := [3]float32{f32(2 * sc[0]), f32(2 * sc[1]), f32(2 * sc[2])}
			g.Size = &size
			doc.LightProbeGrid = &g
		case doc.FogVolume != nil:
			fv := *doc.FogVolume
			fv.Density = ptr(f32(float64(*fv.Density) / k))
			g := *fv.DensityGrid
			g.Path = prefix + doc.ID + ".density.f32.gz"
			fv.DensityGrid = &g
			doc.FogVolume = &fv
			doc.ScaleX, doc.ScaleY, doc.ScaleZ = ptr(f32(sc[0])), ptr(f32(sc[1])), ptr(f32(sc[2]))
			files = append(files, StageFile{Path: g.Path, Data: o.grid})
		case doc.Sound != nil:
			sd := *doc.Sound
			sd.Near, sd.Far = f32(float64(sd.Near)*k), f32(float64(sd.Far)*k)
			sd.Sound = prefix + doc.ID + ".sound.yaml"
			doc.Sound = &sd
			for _, snd := range s.sounds {
				if snd.speaker == o.sound {
					audio := prefix + doc.ID + snd.ext
					files = append(files, StageFile{Path: audio, Data: snd.data}, StageFile{Path: sd.Sound, Data: soundResource(audio, snd.pitch)})
				}
			}
		}
		objects = append(objects, doc)
	}
	return &e, objects, files
}

// ModelObjects returns the objects that draw the model at path model when the stage splits it (Split), one per root node with its rigid body's components, the Cycles visibility of the objects it draws and the node masks of the nodes below it, and the objects of the joints between them, placed by k and offset as Docs places the stage; nil when the model draws as one object.
func (s *BlendStage) ModelObjects(model string, k float64, offset [3]float64, used map[string]bool) []sceneformat.ObjectDoc {
	p := placement{k: k, offset: offset}
	var out []sceneformat.ObjectDoc
	for _, r := range s.roots {
		doc := sceneformat.ObjectDoc{ID: uniqueID(r.node, used), Model: model, ModelNode: r.node}
		t, rot, sc := decompose(p.apply(r.m))
		doc.X, doc.Y, doc.PosZ = f32(t[0]), f32(t[1]), f32(t[2])
		doc.RotX, doc.RotY, doc.RotZ = f32(rot[0]), f32(rot[1]), f32(rot[2])
		if slices.ContainsFunc(sc[:], func(v float64) bool { return math.Abs(v-1) > 1e-6 }) {
			doc.ScaleX, doc.ScaleY, doc.ScaleZ = ptr(f32(sc[0])), ptr(f32(sc[1])), ptr(f32(sc[2]))
		}
		doc.Components = r.components
		r.vis.apply(&doc)
		doc.NodeMasks = s.nodeMasksBelow(r.ix)
		out = append(out, doc)
	}
	for _, j := range s.joints {
		comp := maps.Clone(j.comp)
		comp["bodyA"], comp["bodyB"] = out[j.a].ID, out[j.b].ID
		doc := sceneformat.ObjectDoc{ID: uniqueID(j.name, used), Components: map[string]any{sceneformat.Joint3DComponentName: comp}}
		t, rot, _ := decompose(p.apply(j.m))
		doc.X, doc.Y, doc.PosZ = f32(t[0]), f32(t[1]), f32(t[2])
		doc.RotX, doc.RotY, doc.RotZ = f32(rot[0]), f32(rot[1]), f32(rot[2])
		out = append(out, doc)
	}
	return out
}

// NodeMasks returns the node masks of the object that draws the whole model when rigid bodies do not split it: the render layer light links put each drawing node on, for its lighting and its shadows, by node name; nil without light links.
func (s *BlendStage) NodeMasks() map[string]sceneformat.NodeMasksDoc {
	return s.nodeMasksBelow(nil)
}

// nodeMasksBelow returns the node masks of the nodes at and below root, all of the model's for nil.
func (s *BlendStage) nodeMasksBelow(root *ixNode) map[string]sceneformat.NodeMasksDoc {
	if len(s.nodeMasks) == 0 {
		return nil
	}
	out := map[string]sceneformat.NodeMasksDoc{}
	var walk func(n *ixNode)
	walk = func(n *ixNode) {
		if l, ok := s.nodeMasks[n.name]; ok {
			out[n.name] = sceneformat.NodeMasksDoc{LightMask: ptr(l), ShadowMask: ptr(l)}
		}
		for _, k := range n.kids {
			walk(k)
		}
	}
	if root != nil {
		walk(root)
	} else {
		for n := range s.nodeMasks {
			out[n] = sceneformat.NodeMasksDoc{LightMask: ptr(s.nodeMasks[n]), ShadowMask: ptr(s.nodeMasks[n])}
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// Physics3D returns the scene's 3D physics settings when the stage gives the model rigid bodies, nil otherwise: the rigid body world's gravity in the GLB's frame, scaled by k as Docs and ModelObjects place the model, so the bodies fall as Blender's do at the model's size.
func (s *BlendStage) Physics3D(k float64) *sceneformat.Physics3DDoc {
	if s.gravity == nil || !slices.ContainsFunc(s.roots, func(r stagedRoot) bool { return r.components != nil }) {
		return nil
	}
	g := *s.gravity
	return &sceneformat.Physics3DDoc{Gravity: &[3]float32{f32(snap(g[0] * k)), f32(snap(g[1] * k)), f32(snap(g[2] * k))}}
}

// soundResource writes the .sound.yaml resource a speaker's emitter plays: its audio file and pitch.
func soundResource(audio string, pitch float64) []byte {
	var b strings.Builder
	b.WriteString("type: sound\nversion: 1\n")
	if pitch != 1 {
		fmt.Fprintf(&b, "pitch: [%g, %g]\n", f32(pitch), f32(pitch))
	}
	fmt.Fprintf(&b, "variants:\n  - source: %q\n", audio)
	return []byte(b.String())
}

func f32(v float64) float32 { return float32(v) }

func ptr[T any](v T) *T { return &v }

func scaled(v *float32, k float64) *float32 {
	if v == nil {
		return nil
	}
	return ptr(f32(float64(*v) * k))
}

// uniqueID makes a scene object id of a Blender name, its characters other than letters, digits, - and _ replaced by _, numbered when used holds it already, and adds it to used.
func uniqueID(name string, used map[string]bool) string {
	id := strings.Map(func(r rune) rune {
		if r == '-' || r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
			return r
		}
		return '_'
	}, name)
	if id == "" {
		id = "object"
	}
	out := id
	for i := 2; used[out]; i++ {
		out = fmt.Sprintf("%s_%d", id, i)
	}
	used[out] = true
	return out
}

// decompose splits a transform into its translation, its rotation as the angles about X, Y and Z a scene object's rotX, rotY and rotZ take (the rotation Rz·Ry·Rx) and its scale along each local axis, negative on X for a mirroring transform.
func decompose(m polymesh.Mat4) (t, r, s [3]float64) {
	t = [3]float64{m[12], m[13], m[14]}
	var col [3][3]float64
	for c := range 3 {
		v := [3]float64{m[c*4], m[c*4+1], m[c*4+2]}
		s[c] = math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
		if s[c] > 0 {
			v = [3]float64{v[0] / s[c], v[1] / s[c], v[2] / s[c]}
		}
		col[c] = v
	}
	if m.Det3() < 0 {
		s[0] = -s[0]
		col[0] = [3]float64{-col[0][0], -col[0][1], -col[0][2]}
	}
	// Row i, column j of the rotation is col[j][i].
	r20 := col[0][2]
	r[1] = math.Asin(max(-1, min(1, -r20)))
	if math.Abs(r20) < 1-1e-9 {
		r[0] = math.Atan2(col[1][2], col[2][2])
		r[2] = math.Atan2(col[0][1], col[0][0])
	} else {
		r[0] = math.Atan2(-col[2][1], col[1][1])
	}
	// Rounding error leaves a few 1e-8 of a turn or a metre where Blender has none.
	for i := range 3 {
		t[i], r[i], s[i] = snap(t[i]), snap(r[i]), snap(s[i])
	}
	return t, r, s
}

// snap rounds v to a millionth.
func snap(v float64) float64 { return math.Round(v*1e6) / 1e6 }

// stage stages the scene around its GLB; the world image, which bi.world baked, gives the fog its colour, and animated says the scene plays active clips, which a model drawn as one object plays in its cutscene.
func (bi *blendImport) stage(world *WorldImage, animated bool) *BlendStage {
	sc := bi.sc
	st := sc.Staging()
	s := &BlendStage{seen: map[string]bool{}, Render: BlendRender{Width: st.ResolutionX, Height: st.ResolutionY, PixelAspect: [2]float64{snap(st.PixelAspectX), snap(st.PixelAspectY)}, FPS: snap(sc.FPS), FrameStart: sc.FrameStart, FrameEnd: sc.FrameEnd, UnitScale: snap(st.UnitScale)}}
	if sc.FPS > 0 {
		s.clipAt, s.clipLen = float64(sc.FrameStart)/sc.FPS, max(0, float64(sc.FrameEnd-sc.FrameStart))/sc.FPS
	}
	if st.PixelAspectX != st.PixelAspectY {
		s.drop("render", sc.Name, "the scene's render settings keep the picture's %.6g:%.6g pixels, which NSGo Game's renders draw, but kiln's renders draw square pixels: render at the picture's aspect, %.6g, to frame the cameras as Blender does", st.PixelAspectX, st.PixelAspectY, float64(st.ResolutionX)*st.PixelAspectX/(float64(st.ResolutionY)*st.PixelAspectY))
	}
	bi.stageColour(s, st)
	bi.stageWorld(s, st, world)
	worlds := bi.worlds()
	linked := slices.ContainsFunc(sc.Objects, func(o *blend.Object) bool { return o.Light != nil && (o.Receivers != nil || o.Blockers != nil) })
	masks := map[*blend.Object][2]uint32{}
	if linked {
		masks = bi.stageLinks(s)
	}
	for _, o := range sc.Objects {
		n := bi.nodes[o]
		if n == nil {
			continue
		}
		w := worlds[n]
		switch {
		case o.Camera != nil:
			bi.stageCamera(s, o, c(w), worlds)
		case o.Light != nil && o.Hidden:
			// A light disabled in renders lights nothing (-evaluate render).
		case o.Light != nil:
			if doc := bi.stageLight(s, o); doc != nil {
				doc.LightMask, doc.ShadowMask = masks[o][0], masks[o][1]
				so := stagedObject{name: o.Name, m: c(w), doc: sceneformat.ObjectDoc{Light: doc}}
				if o.Light.Type == "area" {
					so.area = [2]float64{o.Light.AreaSize, o.Light.AreaSize}
					if o.Light.AreaShape == "rectangle" || o.Light.AreaShape == "ellipse" {
						so.area[1] = o.Light.AreaSizeY
					}
				}
				s.objects = append(s.objects, so)
			}
		case o.LightProbe != nil:
			bi.stageProbe(s, o, conj(w))
		case o.Speaker != nil:
			bi.stageSpeaker(s, o, st, c(w))
		case o.Volume != nil && !o.Hidden:
			bi.stageVolume(s, o, w)
		}
	}
	bi.stageVisibility(s, st, animated)
	bi.stageRigid(s, worlds)
	return s
}

// c turns a world transform in Blender's frame into the GLB's, keeping the object's own axes: Blender's cameras, lights and speakers face down their local -Z, as a scene's do.
func c(w polymesh.Mat4) polymesh.Mat4 { return blendZUp.Mul(w) }

// conj turns a world transform in Blender's frame into the GLB's, the object's own axes turned with the world's, as the GLB's nodes are.
func conj(w polymesh.Mat4) polymesh.Mat4 { return blendZUp.Mul(w).Mul(blendYUp) }

// worlds returns each node's world transform in Blender's frame, as the scene is posed, the turn of a camera's or light's node undone.
func (bi *blendImport) worlds() map[*ixNode]polymesh.Mat4 {
	out := map[*ixNode]polymesh.Mat4{}
	var walk func(n *ixNode, parent polymesh.Mat4)
	walk = func(n *ixNode, parent polymesh.Mat4) {
		w := parent.Mul(n.m)
		out[n] = w
		for _, k := range n.kids {
			walk(k, w)
		}
	}
	for _, n := range bi.ix.roots {
		walk(n, polymesh.Identity())
	}
	for o, n := range bi.nodes {
		if bi.oriented[o] {
			out[n] = out[n].Mul(blendYUp)
		}
	}
	return out
}

// stageColour maps the colour management's view to tonemapping, exposure and gamma.
func (bi *blendImport) stageColour(s *BlendStage, st blend.Staging) {
	e := &s.env
	// Blender has no ambient light: a scene lights with its world and lamps alone.
	e.AmbientIntensity = ptr(float32(0))
	switch st.ViewTransform {
	case "AgX":
		e.Tonemapping = sceneformat.TonemapAgX
	case "Standard":
		e.Tonemapping = sceneformat.TonemapNone
	case "Khronos PBR Neutral":
		e.Tonemapping = sceneformat.TonemapNeutral
	case "Filmic":
		e.Tonemapping = sceneformat.TonemapAgX
		s.drop("color_management", "Filmic", "the Filmic view transform is drawn with AgX, its successor, as NSGo Game has no Filmic")
	default:
		e.Tonemapping = sceneformat.TonemapNone
		s.drop("color_management", st.ViewTransform, "the %s view transform has no NSGo Game tonemapping and is drawn as Standard", st.ViewTransform)
	}
	if st.Look != "" && st.Look != "None" {
		s.drop("color_management", st.Look, "the look %s is left out, as NSGo Game has no looks", st.Look)
	}
	if st.Exposure != 0 {
		e.Exposure = ptr(f32(math.Exp2(st.Exposure)))
	}
	if st.Gamma != 1 {
		g := max(-1, min(1, st.Gamma-1))
		if g != st.Gamma-1 {
			s.drop("color_management", "gamma", "the gamma %.6g is drawn as %.6g, the furthest NSGo Game's gamma adjustment reaches", st.Gamma, g+1)
		}
		g = snap(g)
		e.Adjustments = &sceneformat.ColorAdjustDoc{Gamma: [3]float32{f32(g), f32(g), f32(g)}}
	}
	if st.Display != "sRGB" {
		s.drop("color_management", st.Display, "the %s display is drawn as sRGB", st.Display)
	}
	if st.Curves {
		s.drop("color_management", "curves", "the view's RGB curves are left out")
	}
	if st.WhiteBalance {
		s.drop("color_management", "white_balance", "the view's white balance is left out")
	}
}

// stageWorld draws the world as an hdr sky and its uniform volume, or the mist of a scene that renders the mist pass, as fog coloured by the world's mean light.
func (bi *blendImport) stageWorld(s *BlendStage, st blend.Staging, img *WorldImage) {
	w := bi.sc.World
	if w == nil {
		return
	}
	s.world = img != nil
	mean := worldMean(img)
	cw := blendshader.CompileWorld(w, blendshader.Options{})
	if v, ok, uniform := cw.Volume(); ok {
		ext := v.Extinction
		top := max(ext[0], ext[1], ext[2])
		switch {
		case !uniform:
			s.drop("world", w.Name, "the world's volume varies through space and is left out, as NSGo Game's fog is uniform")
		case top > 0:
			density := (float64(ext[0]) + float64(ext[1]) + float64(ext[2])) / 3
			// Light scattered in a uniform medium lit evenly by the world tends to its albedo times the world's light, plus what it emits over what it takes out.
			var col [3]float64
			for i := range col {
				if ext[i] > 0 {
					col[i] = float64(v.Scattering[i])/float64(ext[i])*mean[i] + float64(v.Emission[i])/float64(ext[i])
				}
			}
			s.env.Fog = &sceneformat.FogDoc{Mode: sceneformat.FogExp, Density: f32(density), Color: linearHex(col)}
			s.drop("world", w.Name, "the world's volume is drawn as exponential fog of its mean density, coloured by what it scatters of the world's mean light; the lamps' light it scatters is left out")
			if min(ext[0], ext[1], ext[2]) < top*0.99 {
				s.drop("world", w.Name, "the world's volume takes out each colour at its own rate, which NSGo Game's fog cannot, so it fades all of them at their mean")
			}
		}
	}
	if !st.MistPass {
		return
	}
	m := w.Mist()
	switch {
	case s.env.Fog != nil:
		s.drop("world", w.Name, "the mist pass is left out, as the world's volume already makes the fog")
	case m.Depth <= 0:
	default:
		s.env.Fog = &sceneformat.FogDoc{Mode: sceneformat.FogLinear, Start: f32(m.Start), End: f32(m.Start + m.Depth), Color: linearHex(mean)}
		s.drop("world", w.Name, "the mist pass is drawn as linear fog in the world's mean colour, as compositing the pass over the picture does; Blender's own render leaves it out")
		if m.Falloff != "linear" {
			s.drop("world", w.Name, "the mist's %s falloff is drawn linear", strings.ReplaceAll(m.Falloff, "_", " "))
		}
		if m.Intensity > 0 {
			s.drop("world", w.Name, "the mist's minimum intensity %.6g is left out", m.Intensity)
		}
	}
}

// worldMean returns the world image's mean light over every direction, each row weighted by the solid angle it covers.
func worldMean(img *WorldImage) [3]float64 {
	var sum [3]float64
	if img == nil || img.Width <= 0 || img.Height <= 0 {
		return sum
	}
	total := 0.0
	for y := range img.Height {
		wgt := math.Sin(math.Pi * (float64(y) + 0.5) / float64(img.Height))
		for x := range img.Width {
			o := (y*img.Width + x) * 4
			for i := range 3 {
				sum[i] += float64(img.Pix[o+i]) * wgt
			}
			total += wgt
		}
	}
	for i := range sum {
		sum[i] /= total
	}
	return sum
}

// stageCamera stages camera object o, at w in the GLB's frame: its lens and sensor, which NSGo Game fits to the picture as Blender does, an orthographic camera's height at the scene's picture aspect, and its depth of field.
func (bi *blendImport) stageCamera(s *BlendStage, o *blend.Object, w polymesh.Mat4, worlds map[*ixNode]polymesh.Mat4) {
	cam := o.Camera
	doc := &sceneformat.Camera3DDoc{Near: ptr(f32(cam.ClipStart)), Far: ptr(f32(cam.ClipEnd)), Current: bi.sc.Camera == o}
	if cam.ShiftX != 0 {
		doc.ShiftX = ptr(f32(cam.ShiftX))
	}
	if cam.ShiftY != 0 {
		doc.ShiftY = ptr(f32(cam.ShiftY))
	}
	if cam.Ortho {
		doc.Projection = sceneformat.ProjectionOrthographic
		// The ortho scale spans the sensor side the fit names, the wider one for auto.
		wd, ht := bi.sc.Width, bi.sc.Height
		h := cam.OrthoScale
		if cam.SensorFit == 1 || cam.SensorFit == 0 && wd >= ht {
			h = cam.OrthoScale * ht / wd
		}
		doc.OrthoHeight = ptr(f32(h))
	} else {
		doc.Projection = sceneformat.ProjectionPerspective
		doc.FocalLength, doc.SensorWidth, doc.SensorHeight = ptr(f32(cam.Lens)), ptr(f32(cam.SensorX)), ptr(f32(cam.SensorY))
		doc.SensorFit = [...]scene3d.SensorFit{scene3d.SensorFitAuto, scene3d.SensorFitHorizontal, scene3d.SensorFitVertical}[max(0, min(2, cam.SensorFit))]
	}
	if d := cam.DOF; d != nil {
		switch {
		case cam.Ortho:
			s.drop("camera", o.Name, "the orthographic camera's depth of field is left out, as NSGo Game's f-stop is for perspective cameras")
		case d.FStop > 0:
			dof := &sceneformat.DOFDoc{FStop: f32(d.FStop), FocusDistance: f32(d.FocusDistance)}
			if f := d.FocusObject; f != nil {
				fw := f.World
				if n := bi.nodes[f]; n != nil {
					fw = worlds[n]
				}
				cw := bi.cameraWorld(o, worlds)
				// Cycles focuses at the focus object's distance along the camera's view.
				view := [3]float64{-cw[8], -cw[9], -cw[10]}
				l := math.Sqrt(view[0]*view[0] + view[1]*view[1] + view[2]*view[2])
				dist := 0.0
				for i := range 3 {
					dist += view[i] / l * (fw[12+i] - cw[12+i])
				}
				dof.FocusDistance = f32(math.Abs(dist))
				s.drop("camera", o.Name, "the focus object %s is read as its distance at the imported frame, as it is not an object of the scene file", f.Name)
			}
			doc.DOF = dof
			if d.Blades > 0 || math.Abs(d.Ratio-1) > 1e-6 {
				// lightbake.CameraAperture shapes RenderCamera's bokeh, but a scene camera's depth of field (sceneformat.DOFDoc) has no blades or ratio to carry it (https://github.com/nsgo-dev/nsgo-game/issues/4626).
				s.drop("camera", o.Name, "the aperture's blades and ratio are left out: NSGo Game's scene cameras have round bokeh")
			}
		}
	}
	if doc.Current {
		s.camera = true
	}
	s.objects = append(s.objects, stagedObject{name: o.Name, m: w, doc: sceneformat.ObjectDoc{Camera: doc}})
}

// cameraWorld returns camera object o's world transform in Blender's frame, as posed.
func (bi *blendImport) cameraWorld(o *blend.Object, worlds map[*ixNode]polymesh.Mat4) polymesh.Mat4 {
	if n := bi.nodes[o]; n != nil {
		return worlds[n]
	}
	return o.World
}

// lightColour returns light object o's linear colour, times what its node tree emits, with its brightest channel at most 1, and the factor its power takes the rest in.
func (bi *blendImport) lightColour(o *blend.Object) ([3]float64, float64) {
	l := o.Light
	col, scale := l.Color, 1.0
	if l.Nodes {
		// Cycles multiplies the light by the emission of its node tree, which Blender's glTF exporter leaves out; the colour keeps its hue and the rest goes to the intensity, as a light's colour holds no more than 1.
		k := blendshader.LightEmission(l, blendshader.Options{Warn: func(kind, detail string) { bi.bd.drop(kind, o.Name, detail) }})
		top := 0.0
		for i := range col {
			col[i] *= float64(k[i])
			top = max(top, col[i])
		}
		if top > 1 {
			for i := range col {
				col[i] /= top
			}
			scale = top
		}
	}
	return col, scale
}

// stageLight stages light object o as Cycles renders it, its power converted to NSGo Game's radiometric intensity: a sun's strength is its irradiance, a point or spot light radiates its watts over 4π steradians, and an area light's watts leave its area as radiance, so straight ahead it is as bright as a point light of its watts over π.
func (bi *blendImport) stageLight(s *BlendStage, o *blend.Object) *sceneformat.LightDoc {
	l := o.Light
	col, scale := bi.lightColour(o)
	power := l.Energy * math.Exp2(l.Exposure) * scale
	doc := &sceneformat.LightDoc{ColorLinear: linearColour(col)}
	if l.UseTemperature {
		t := max(1000, min(40000, l.Temperature))
		if t != l.Temperature {
			s.drop("light", o.Name, "the temperature %.6g K is drawn as %.6g K, the nearest NSGo Game takes", l.Temperature, t)
		}
		doc.Temperature = ptr(f32(t))
		// Blender's black body colour has a luminance of 1 and NSGo Game's a brightest channel of 1.
		bb := render3d.BlackbodyColor(f32(t))
		power /= 0.2126*float64(bb.X) + 0.7152*float64(bb.Y) + 0.0722*float64(bb.Z)
	}
	if l.Unnormalized && l.Type != "area" {
		s.drop("light", o.Name, "the light's power is not normalized, which only an area light's is drawn with")
	}
	switch l.Type {
	case "sun":
		doc.Kind = sceneformat.LightDirectional
		doc.Angle = f32(l.SunAngle * 180 / math.Pi)
	case "point", "spot":
		doc.Kind = sceneformat.LightPoint
		power /= 4 * math.Pi
		// The radius softens the light's shadows in path-traced renders and lightmap bakes, as in Cycles, and leaves what it lights as bright.
		doc.Radius = f32(max(0, l.Radius))
		if l.Type == "spot" {
			doc.Kind = sceneformat.LightSpot
			// Cycles fades a spot over the outer part of its cone where the cosine of the angle is within the blend of the cone's.
			half := min(l.SpotSize/2, math.Pi/2)
			ci := math.Cos(half) + (1-math.Cos(half))*l.SpotBlend
			doc.OuterCone = ptr(f32(half * 180 / math.Pi))
			doc.InnerCone = min(f32(math.Acos(min(1, ci))*180/math.Pi), *doc.OuterCone*0.999)
		}
	case "area":
		doc.Kind = sceneformat.LightArea
		doc.Shape = sceneformat.AreaRect
		if l.AreaShape == "disk" || l.AreaShape == "ellipse" {
			doc.Shape = sceneformat.AreaDisk
		}
		power /= math.Pi
		if l.Unnormalized {
			a := l.AreaSize * l.AreaSize
			if l.AreaShape == "rectangle" || l.AreaShape == "ellipse" {
				a = l.AreaSize * l.AreaSizeY
			}
			if doc.Shape == sceneformat.AreaDisk {
				a *= math.Pi / 4
			}
			sx, sy := axisLength(o.World, 0), axisLength(o.World, 1)
			power *= a * sx * sy
		}
		if l.Spread > 0 && l.Spread < math.Pi-1e-6 {
			doc.Spread = ptr(f32(l.Spread * 180 / math.Pi))
		}
		if l.Shadow {
			s.drop("light", o.Name, "the area light's shadows are left out, as NSGo Game's area lights cast none")
		}
	default:
		return nil
	}
	doc.Shadows = l.Shadow && l.Type != "area"
	doc.Intensity = ptr(f32(power))
	return doc
}

func axisLength(m polymesh.Mat4, c int) float64 {
	return math.Sqrt(m[c*4]*m[c*4] + m[c*4+1]*m[c*4+1] + m[c*4+2]*m[c*4+2])
}

// stageProbe stages light probe object o, at w in the GLB's frame with its axes turned: a sphere as a reflection probe over its influence's box, a volume as a probe grid over its unit cube with its resolution.
func (bi *blendImport) stageProbe(s *BlendStage, o *blend.Object, w polymesh.Mat4) {
	p := o.LightProbe
	switch p.Type {
	case "sphere":
		rp := &sceneformat.ReflectionProbeDoc{}
		if !p.Box {
			// The ellipsoid inscribed in the influence's box.
			rp.Shape = sceneformat.ReflectionProbeShapeSphere
		}
		if p.ClipStart > 0 && p.ClipEnd > p.ClipStart {
			rp.ClipNear, rp.ClipFar = ptr(f32(p.ClipStart)), ptr(f32(p.ClipEnd))
		}
		so := stagedObject{name: o.Name, m: w, doc: sceneformat.ObjectDoc{ReflectionProbe: rp}, extent: [3]float64{p.Distance, p.Distance, p.Distance}, falloff: p.Falloff}
		if p.Parallax {
			s.drop("light_probe", o.Name, "the sphere probe's custom parallax volume is left out; its influence box is the parallax box")
		}
		s.objects = append(s.objects, so)
	case "volume":
		// The grid's X, Y and Z are Blender's X, Z and -Y in the GLB's frame.
		counts := [3]int{max(1, p.Resolution[0]), max(1, p.Resolution[2]), max(1, p.Resolution[1])}
		for counts[0]*counts[1]*counts[2] > sceneformat.MaxLightProbesPerGrid {
			i := slices.Index(counts[:], max(counts[0], counts[1], counts[2]))
			counts[i] = max(1, counts[i]/2)
		}
		if counts != [3]int{max(1, p.Resolution[0]), max(1, p.Resolution[2]), max(1, p.Resolution[1])} {
			s.drop("light_probe", o.Name, "the volume probe's %dx%dx%d probes are cut to %dx%dx%d, the most an NSGo Game probe grid holds", p.Resolution[0], p.Resolution[1], p.Resolution[2], counts[0], counts[2], counts[1])
		}
		g := &sceneformat.LightProbeGridDoc{Counts: &counts}
		if p.Intensity != 1 {
			g.Intensity = ptr(f32(p.Intensity))
		}
		s.objects = append(s.objects, stagedObject{name: o.Name, m: w, doc: sceneformat.ObjectDoc{LightProbeGrid: g}})
	default:
		// NSGo Game's planarReflectionProbe draws a mirror plane of its own over the scene (scenemodel/planar_reflection.go), where Blender's plane probe only gives the glossy surfaces at it their reflections (https://github.com/nsgo-dev/nsgo-game/issues/4862).
		s.drop("light_probe", o.Name, "the plane probe is left out, as NSGo Game's planar reflection probes draw a mirror of their own rather than lending reflections to the surfaces at them")
	}
}

// rolloffs maps Blender's distance models to NSGo Game's rolloff curves.
var rolloffs = map[string]string{"inverse": "inverse", "inverse_clamped": "inverse", "linear": "linear", "linear_clamped": "linear", "exponent": "exponential", "exponent_clamped": "exponential"}

// stageSpeaker stages speaker object o, at w in the GLB's frame, as a sound emitter that plays its sound once when the scene loads: its volume, the scene's distance model with the speaker's attenuation, its distances and cone, and a sound resource with its pitch.
func (bi *blendImport) stageSpeaker(s *BlendStage, o *blend.Object, st blend.Staging, w polymesh.Mat4) {
	sp := o.Speaker
	if sp.Sound == nil {
		s.drop("speaker", o.Name, "the speaker has no sound and is left out")
		return
	}
	data := sp.Sound.Packed
	if data == nil {
		file, linked := blendPath(bi.tex.dir, sp.Sound.Path)
		var name string
		var err error
		if data, name, _, err = findFile(bi.tex.fsys, bi.tex.dir, file, linked); err != nil {
			s.drop("speaker", o.Name, "the sound %s is neither packed nor readable from its path or beside the file, and the speaker is left out", sp.Sound.Path)
			return
		}
		if strings.HasPrefix(name, "../") {
			// The sound's bytes are copied into the project, so a file from above the .blend's directory has to be a sound (BlendDir).
			if _, err := sound.DecodeAudio(data); err != nil {
				s.drop("speaker", o.Name, "the sound %s is above the file's folder and does not decode as WAV, FLAC or Ogg audio, so the speaker is left out", sp.Sound.Path)
				return
			}
		}
	}
	ext := strings.ToLower(path.Ext(strings.TrimPrefix(sp.Sound.Path, "//")))
	if ext == "" {
		ext = ".wav"
	}
	doc := &sceneformat.SoundEmitterDoc{Autoplay: !sp.Muted && sp.Volume > 0, Near: f32(sp.DistanceReference), RolloffFactor: f32(sp.Attenuation), Volume: f32(max(0, min(1, sp.Volume)))}
	if sp.Volume <= 0 {
		doc.Volume = 0
	}
	if r, ok := rolloffs[st.DistanceModel]; ok {
		doc.Rolloff = r
	} else {
		s.drop("speaker", o.Name, "the scene's distance model none, which plays every speaker at full volume, is drawn with the listener's rolloff")
	}
	if sp.DistanceMax < 1e30 {
		// Past its maximum distance Blender keeps the speaker at the volume it has there.
		doc.Far, doc.FarMode = f32(sp.DistanceMax), "clamp"
	}
	if sp.ConeAngleOuter < 360 {
		doc.Cone = &sceneformat.SoundConeDoc{Inner: f32(min(sp.ConeAngleInner, sp.ConeAngleOuter) * math.Pi / 180), Outer: f32(sp.ConeAngleOuter * math.Pi / 180), OuterGain: f32(max(0, min(1, sp.ConeVolumeOuter)))}
	}
	if sp.VolumeMin > 0 || sp.VolumeMax < 1 {
		s.drop("speaker", o.Name, "the speaker's volume limits %.6g to %.6g are left out", sp.VolumeMin, sp.VolumeMax)
	}
	if sp.Muted {
		s.drop("speaker", o.Name, "the muted speaker does not play when the scene loads")
	}
	s.sounds = append(s.sounds, stagedSound{speaker: o.Name, ext: ext, data: data, pitch: sp.Pitch})
	s.objects = append(s.objects, stagedObject{name: o.Name, m: w, doc: sceneformat.ObjectDoc{Sound: doc}, sound: o.Name})
}

// stageVolume stages volume object o, at w in Blender's frame, as a fog volume filled with its density grid at the scene's frame as its modifiers make it (blendgen.VolumeGrid), the box the fog volume fills fitted to the grid's voxels and a voxel more of nothing all round, where Blender's grid fades out, and shaded by the Volume output of its first material: its extinction per unit of the grid as the density, what it scatters of that as the colour and what it emits as the emission, which NSGo Game's fog volumes take per unit of opacity, and the anisotropy of its scattering.
func (bi *blendImport) stageVolume(s *BlendStage, o *blend.Object, w polymesh.Mat4) {
	open := func(p string) ([]byte, error) { return readBeside(bi.tex.fsys, bi.tex.dir, p) }
	g, gx, err := blendgen.VolumeGrid(o, "density", bi.at.Frame, open)
	if err != nil {
		s.drop("volume", o.Name, "the volume is left out: %v", err)
		return
	}
	if !slices.ContainsFunc(g.Values, func(v float32) bool { return v > 0 }) {
		s.drop("volume", o.Name, "the volume's density grid is empty at frame %.6g, so it is left out", bi.at.Frame)
		return
	}
	// The grid turns into the fog volume's own axes, Y up, as the GLB's nodes do: x stays, y is Blender's z, and z is Blender's -y.
	n := [3]int{g.Size[0] + 2, g.Size[2] + 2, g.Size[1] + 2}
	if n[0]*n[1]*n[2] > sceneformat.MaxFogVolumeGridVoxels {
		s.drop("volume", o.Name, "the volume's density grid of %dx%dx%d voxels is more than a fog volume takes, so it is left out", n[0], n[1], n[2])
		return
	}
	raw := make([]byte, 4*n[0]*n[1]*n[2])
	at := 0
	for c := range n[2] {
		for b := range n[1] {
			for a := range n[0] {
				v := g.At(g.Min[0]-1+a, g.Min[1]+g.Size[1]-c, g.Min[2]-1+b)
				binary.LittleEndian.PutUint32(raw[at:], math.Float32bits(max(v, 0)))
				at += 4
			}
		}
	}
	var buf bytes.Buffer
	zw, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err == nil {
		_, err = zw.Write(raw)
	}
	if err == nil {
		err = zw.Close()
	}
	if err != nil {
		s.drop("volume", o.Name, "the volume's density grid cannot be compressed and is left out: %v", err)
		return
	}
	vs := g.VoxelSize
	var centre, size [3]float64
	for a := range 3 {
		centre[a] = (float64(g.Min[a]) + float64(g.Size[a]-1)/2) * vs
		size[a] = float64(g.Size[a]+2) * vs
	}
	m := blendZUp.Mul(w).Mul(gx).Mul(polymesh.Translate(centre)).Mul(polymesh.Scale(size)).Mul(blendYUp)
	for i := range 3 {
		for j := range i {
			a, b := [3]float64{m[i*4], m[i*4+1], m[i*4+2]}, [3]float64{m[j*4], m[j*4+1], m[j*4+2]}
			if d := (a[0]*b[0] + a[1]*b[1] + a[2]*b[2]) / math.Sqrt((a[0]*a[0]+a[1]*a[1]+a[2]*a[2])*(b[0]*b[0]+b[1]*b[1]+b[2]*b[2])); math.Abs(d) > 1e-4 {
				s.drop("volume", o.Name, "the volume's grid is sheared, which a fog volume's box cannot be, so the box is not the grid's shape")
			}
		}
	}
	fv := &sceneformat.FogVolumeDoc{Shape: sceneformat.FogVolumeBox, DensityGrid: &sceneformat.FogVolumeGridDoc{Format: sceneformat.FogVolumeGridRawFloat32, Compression: sceneformat.FogVolumeGridCompressGzip, Resolution: n}}
	var mat *blend.Material
	if len(o.Materials) > 0 {
		mat = o.Materials[0]
	}
	vol, ok, uniform := blendshader.MaterialVolume(mat, blendshader.Options{Warn: func(kind, detail string) { s.drop(kind, o.Name, "%s", detail) }})
	switch {
	case !ok:
		s.drop("volume", o.Name, "the volume's material has no volume shader, so it draws nothing in Blender and is left out")
		return
	case !uniform:
		s.drop("volume", o.Name, "the volume's shader varies through space and is drawn with Cycles' default volume, as NSGo Game's fog volume has one colour")
		vol, _, _ = blendshader.MaterialVolume(nil, blendshader.Options{})
	}
	ext := vol.Extinction
	mean := (float64(ext[0]) + float64(ext[1]) + float64(ext[2])) / 3
	if mean <= 0 {
		s.drop("volume", o.Name, "the volume's shader takes out no light, so the volume is left out")
		return
	}
	var col, emit [3]float64
	for i := range 3 {
		if ext[i] > 0 {
			col[i] = float64(vol.Scattering[i]) / float64(ext[i])
		}
		emit[i] = float64(vol.Emission[i]) / mean
	}
	fv.Density = ptr(f32(mean))
	fv.Color = linearHex(col)
	if emit != [3]float64{} {
		fv.Emission = linearHex(emit)
		if max(emit[0], emit[1], emit[2]) > 1 {
			s.drop("volume", o.Name, "the volume's emission is brighter than the colour a fog volume's emission holds and is drawn at most white")
		}
	}
	fv.Anisotropy = vol.Anisotropy
	if min(ext[0], ext[1], ext[2]) < float32(mean)*0.99 {
		s.drop("volume", o.Name, "the volume takes out each colour at its own rate, which NSGo Game's fog volume cannot, so it fades all of them at their mean")
	}
	s.objects = append(s.objects, stagedObject{name: o.Name, m: m, doc: sceneformat.ObjectDoc{FogVolume: fv}, grid: buf.Bytes()})
}

// stageLinks puts the model's drawing nodes on render layers for lighting and shadowing by the lights that reach them and the lights they shadow, which the model object's node masks carry, and returns each linked light's light and shadow masks. The objects in no linking collection keep layer 1, which the scene's other objects are on.
func (bi *blendImport) stageLinks(s *BlendStage) map[*blend.Object][2]uint32 {
	var lights []*blend.Object
	for _, o := range bi.sc.Objects {
		if o.Light != nil && (o.Receivers != nil || o.Blockers != nil) {
			lights = append(lights, o)
		}
	}
	signature := func(o *blend.Object) string {
		b := make([]byte, 0, 2*len(lights))
		for _, l := range lights {
			b = append(b, "01"[boolInt(l.Receivers.Affects(o))], "01"[boolInt(l.Blockers.Affects(o))])
		}
		return string(b)
	}
	bits := map[string]int{signature(nil): 0}
	order := []string{signature(nil)}
	nodeObject := map[*ixNode]*blend.Object{}
	for o, n := range bi.nodes {
		nodeObject[n] = o
	}
	// Each drawing node names its layer where it differs from the one it inherits from the node above it, layer 1 at the roots.
	layers := map[string]uint32{}
	var walk func(n *ixNode, inherited uint32)
	walk = func(n *ixNode, inherited uint32) {
		if o := nodeObject[n]; o != nil && len(n.draws) > 0 {
			sig := signature(o)
			if _, ok := bits[sig]; !ok {
				bits[sig] = len(order)
				order = append(order, sig)
			}
			if layer := uint32(1) << min(bits[sig], 31); layer != inherited {
				layers[n.name] = layer
				inherited = layer
			}
		}
		for _, k := range n.kids {
			walk(k, inherited)
		}
	}
	for _, root := range bi.ix.roots {
		walk(root, 1)
	}
	if len(order) > 31 {
		s.drop("light_linking", bi.sc.Name, "the lights link %d different sets of objects, more than NSGo Game's 31 render layers, and the links are left out", len(order))
		return nil
	}
	s.nodeMasks = layers
	masks := map[*blend.Object][2]uint32{}
	for i, l := range lights {
		var m [2]uint32
		for j, sig := range order {
			for k := range 2 {
				if sig[2*i+k] == '1' {
					m[k] |= 1 << j
				}
			}
		}
		for k := range 2 {
			switch {
			case m[k] == 1<<len(order)-1:
				// Every layer: 0 stands for all of them.
				m[k] = 0
			case m[k] == 0:
				// None: a layer no object is on.
				m[k] = 1 << 31
			}
		}
		masks[l] = m
	}
	return masks
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

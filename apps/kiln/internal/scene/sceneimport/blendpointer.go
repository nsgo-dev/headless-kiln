package sceneimport

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
)

// pointerClip is the KHR_animation_pointer tracks an action of a light's or camera's data makes.
type pointerClip struct {
	name   string
	tracks []scenecore4.PointerTrack
}

// pointerClips turns the actions that animate the data of the scene's lights and cameras into KHR_animation_pointer tracks, as Blender's glTF exporter writes them: a light's power and exposure as its intensity, its colour, and a spot's cone, and a camera's focal length and sensor as its vertical field of view and its clip range as its near and far planes. Each action is a clip of its name, sampled at every frame of its range as the object clips are; a property glTF has no pointer for is reported.
func (bi *blendImport) pointerClips() []pointerClip {
	fps := bi.sc.FPS
	if fps <= 0 {
		fps = 24
	}
	var out []pointerClip
	byName := map[string]int{}
	add := func(clip string, tr scenecore4.PointerTrack) {
		i, ok := byName[clip]
		if !ok {
			i = len(out)
			byName[clip] = i
			out = append(out, pointerClip{name: clip})
		}
		out[i].tracks = append(out[i].tracks, tr)
	}
	for _, o := range bi.sc.Objects {
		n := bi.nodes[o]
		if n == nil {
			continue
		}
		var anim *blend.AnimData
		idType, kind := "", ""
		switch {
		case o.Light != nil && n.light != nil:
			anim, idType, kind = o.Light.Anim, "LA", scenecore2.PointerLight
		case o.Camera != nil && n.camera != nil:
			anim, idType, kind = o.Camera.Anim, "CA", scenecore2.PointerCamera
		default:
			continue
		}
		for _, st := range anim.Actions() {
			s := st.Action.SlotFor(st.SlotHandle, idType)
			if s == nil || len(s.Curves) == 0 {
				continue
			}
			start, end := st.Action.Range()
			zero := min(start, 0)
			var frames []float64
			var times []float32
			for f := start; f <= end+1e-6; f++ {
				frames = append(frames, f)
				times = append(times, float32((f-zero)/fps))
			}
			props := map[string][]float32{}
			var order []string
			put := func(prop string, v ...float64) {
				if _, ok := props[prop]; !ok {
					order = append(order, prop)
				}
				for _, x := range v {
					props[prop] = append(props[prop], float32(x))
				}
			}
			for _, f := range frames {
				if kind == scenecore2.PointerLight {
					bi.lightPointers(o, st.Action, s.Curves, f, put)
				} else {
					bi.cameraPointers(o, st.Action, s.Curves, f, put)
				}
			}
			for _, prop := range order {
				width := len(props[prop]) / len(frames)
				add(st.Action.Name, scenecore4.PointerTrack{Target: scenecore2.PointerTarget{Kind: kind, Name: n.name, Property: prop, Width: width}, Interpolation: "LINEAR", Times: times, Values: props[prop]})
			}
		}
	}
	return out
}

// lightPointers puts the glTF light properties the curves animate on o's light at frame f.
func (bi *blendImport) lightPointers(o *blend.Object, a *blend.Action, curves []*blend.FCurve, f float64, put func(string, ...float64)) {
	l := *o.Light
	var power, color, cone bool
	for _, c := range curves {
		v := c.Eval(f)
		switch c.Path {
		case "energy":
			l.Energy, power = v, true
		case "exposure":
			l.Exposure, power = v, true
		case "color":
			if c.Index >= 0 && c.Index < 3 {
				l.Color[c.Index], color = v, true
			}
		case "spot_size":
			l.SpotSize, cone = v, true
		case "spot_blend":
			l.SpotBlend, cone = v, true
		default:
			bi.bd.drop("animation", o.Name, fmt.Sprintf("the action %q animates the light's %s[%d], which glTF has no pointer for", a.Name, c.Path, c.Index))
		}
	}
	lo := *o
	lo.Light = &l
	doc := bi.lightDoc(&lo)
	if doc == nil {
		return
	}
	if power || color {
		put("intensity", float64(*doc.Intensity))
	}
	if color {
		col, _ := bi.lightColour(&lo)
		put("color", col[:]...)
	}
	if cone && l.Type == "spot" {
		put("spot.innerConeAngle", float64(doc.InnerCone)*math.Pi/180)
		put("spot.outerConeAngle", float64(*doc.OuterCone)*math.Pi/180)
	}
}

// cameraPointers puts the glTF camera properties the curves animate on o's camera at frame f.
func (bi *blendImport) cameraPointers(o *blend.Object, a *blend.Action, curves []*blend.FCurve, f float64, put func(string, ...float64)) {
	c := *o.Camera
	var fov, near, far bool
	for _, fc := range curves {
		v := fc.Eval(f)
		switch fc.Path {
		case "lens":
			c.Lens, fov = v, true
		case "sensor_width":
			c.SensorX, fov = v, true
		case "sensor_height":
			c.SensorY, fov = v, true
		case "clip_start":
			c.ClipStart, near = v, true
		case "clip_end":
			c.ClipEnd, far = v, true
		default:
			bi.bd.drop("animation", o.Name, fmt.Sprintf("the action %q animates the camera's %s[%d], which glTF has no pointer for", a.Name, fc.Path, fc.Index))
		}
	}
	if fov && !c.Ortho {
		put("yfov", c.YFov(bi.sc.Width, bi.sc.Height))
	}
	if near {
		put("znear", c.ClipStart)
	}
	if far {
		put("zfar", c.ClipEnd)
	}
}

// addPointerClips writes clips into glb.
func addPointerClips(glb []byte, clips []pointerClip) ([]byte, error) {
	for _, c := range clips {
		c.tracks = slices.DeleteFunc(c.tracks, func(t scenecore4.PointerTrack) bool { return len(t.Times) == 0 })
		if len(c.tracks) == 0 {
			continue
		}
		var err error
		if glb, _, err = scenecore8.WritePointerAnimationGLB(glb, c.name, c.tracks); err != nil {
			return nil, err
		}
	}
	return glb, nil
}

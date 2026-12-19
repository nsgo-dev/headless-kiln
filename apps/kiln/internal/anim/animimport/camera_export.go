package animimport

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportcamera"
	"github.com/nsgo-dev/nsgo-game/pkg/cutscene"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"go.yaml.in/yaml/v3"
)

// Lens is what a camera's lens needs beyond the cutscene: NSGo Game's cutscene format keys focal length and sensor on camera clips but has no focus or aperture field, so Kiln keeps them in a lens sidecar beside the cutscene (LensPath) that kiln camtrack writes and kiln export -cameras reads.
type Lens struct {
	// FocusTarget is the id of the object the camera keeps in focus.
	FocusTarget string `yaml:"focusTarget,omitempty"`
	// FStop is the aperture as an f-number.
	FStop float64 `yaml:"fstop,omitempty"`
}

// LensFile is a lens sidecar: the Lens of each camera track by its id.
type LensFile struct {
	Version int             `yaml:"version"`
	Cameras map[string]Lens `yaml:"cameras"`
}

// LensPath is the lens sidecar of the cutscene at file: shot.cutscene.yaml keeps it in shot.lens.yaml.
func LensPath(file string) string {
	base := filepath.Base(file)
	for _, ext := range []string{".cutscene.yaml", ".cutscene.yml", ".yaml", ".yml"} {
		if s, ok := strings.CutSuffix(base, ext); ok && s != "" {
			base = s
			break
		}
	}
	return filepath.Join(filepath.Dir(file), base+".lens.yaml")
}

// ReadLens reads the lens sidecar of the cutscene at file; a cutscene without one has no lens cameras and no error.
func ReadLens(file string) (map[string]Lens, error) {
	data, err := os.ReadFile(LensPath(file))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var lf LensFile
	if err := yaml.Unmarshal(data, &lf); err != nil {
		return nil, fmt.Errorf("%s: %w", LensPath(file), err)
	}
	for id, l := range lf.Cameras {
		if l.FStop < 0 || math.IsNaN(l.FStop) || math.IsInf(l.FStop, 0) {
			return nil, fmt.Errorf("%s: camera %q: fstop must be positive, got %v", LensPath(file), id, l.FStop)
		}
	}
	return lf.Cameras, nil
}

// EncodeLens is the lens sidecar holding lens for camera.
func EncodeLens(camera string, lens Lens) ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(LensFile{Version: 1, Cameras: map[string]Lens{camera: lens}}); err != nil {
		return nil, err
	}
	return buf.Bytes(), enc.Close()
}

// CameraOptions configures SampleCameras.
type CameraOptions struct {
	// Clip names the animation the cameras' keys belong to.
	Clip string
	// FocusTarget, when set, is the object every camera keeps in focus, over the sidecar's.
	FocusTarget string
	// Lens is the lens sidecar's cameras (ReadLens).
	Lens map[string]Lens
}

// SampleCameras samples each camera track of the cutscene on its own at the times SampleGLTFAnimation samples the clip at fps, for an .fbx or USD export to write as animated cameras. Each track plays alone, the other camera tracks left out, so every camera keeps its own pose rather than the view the latest track holds; before its first clip starts it holds the pose it starts with. The lens comes from the field of view the track gives: the gate is the track's sensor (that of its first clip with a focal length, else 36 × 24 mm) fitted to the frame as NSGo Game fits it, and the focal length is the one that gives the field of view on that gate, so the two agree. Focus is on CameraOptions.FocusTarget, else the sidecar's focus target, else the point the active clip looks at; a camera with none has no focus. It returns the cameras and, for orthographic tracks, which it leaves out, what was dropped.
func (c *Clip) SampleCameras(fps int, o CameraOptions) ([]scenecore.ExportCamera, []string, error) {
	if c == nil || c.newPlayer == nil || c.sc == nil || c.sc.Built == nil {
		return nil, nil, errors.New("anim: clip is not bound to a built scene")
	}
	if fps < cutscene.MinGLTFExportFPS || fps > cutscene.MaxGLTFExportFPS {
		return nil, nil, fmt.Errorf("anim: fps must be between %d and %d, got %d", cutscene.MinGLTFExportFPS, cutscene.MaxGLTFExportFPS, fps)
	}
	times, durs := sampleSchedule(c.Length(), fps)
	var cams []scenecore.ExportCamera
	var dropped []string
	for ti, tr := range c.Cutscene.Tracks {
		if tr.Kind != cutscene.TrackCamera || len(tr.Clips) == 0 {
			continue
		}
		name := trackLabel(tr, ti)
		lens := o.Lens[name]
		focusID := o.FocusTarget
		if focusID == "" {
			focusID = lens.FocusTarget
		}
		var focusNode *scene3d.Node
		if focusID != "" {
			if focusNode = c.sc.LookupNode(focusID).Node; focusNode == nil {
				return nil, nil, fmt.Errorf("focus target %q of camera %s names no object in the scene", focusID, name)
			}
		}
		cam, ok, err := c.sampleCamera(ti, times, durs, focusNode)
		if err != nil {
			return nil, nil, err
		}
		if !ok {
			dropped = append(dropped, name)
			continue
		}
		cam.Name, cam.Clip, cam.FStop = name, o.Clip, lens.FStop
		cams = append(cams, cam)
	}
	return cams, dropped, nil
}

// sampleCamera plays camera track ti alone at durs; ok is false when the track's camera is orthographic.
func (c *Clip) sampleCamera(ti int, times []float32, durs []time.Duration, focusNode *scene3d.Node) (scenecore.ExportCamera, bool, error) {
	tr := c.Cutscene.Tracks[ti]
	alone := c.played
	alone.Tracks = nil
	for i, t := range c.played.Tracks {
		if t.Kind != cutscene.TrackCamera || i == ti {
			alone.Tracks = append(alone.Tracks, t)
		}
	}
	p, err := c.newPlayer(alone)
	if err != nil {
		return scenecore.ExportCamera{}, false, fmt.Errorf("camera %s: %w", trackLabel(tr, ti), err)
	}
	defer p.Reset()
	first := time.Duration(tr.Clips[0].Start)
	sw, sh, fit := trackSensor(tr)
	out := scenecore.ExportCamera{Times: times, Keys: make([]scenecore.CameraKey, len(durs))}
	focused := make([]bool, len(durs))
	var prev math3d.Quat
	for s, d := range durs {
		at := max(d, first)
		p.Seek(at)
		cam, _ := p.Camera3D()
		pr := cam.Projection
		if pr.Kind != scene3d.ProjectionPerspective {
			return scenecore.ExportCamera{}, false, nil
		}
		if s == 0 {
			out.FilmWidth, out.FilmHeight = filmGate(sw, sh, fit, float64(pr.Aspect))
		}
		q := cam.Rot.Norm()
		if s > 0 && prev.Dot(q) < 0 {
			q = math3d.Quat{X: -q.X, Y: -q.Y, Z: -q.Z, W: -q.W}
		}
		prev = q
		k := scenecore.CameraKey{Pos: cam.Pos, Rot: q, FOVY: float64(pr.FOVY), Near: float64(pr.Near), Far: float64(pr.Far)}
		k.FocalLength = sceneexportcamera.FocalLengthFor(k.FOVY, out.FilmHeight)
		var point math3d.Vec3
		ok := false
		if focusNode != nil {
			point, ok = focusNode.WorldMatrix().TransformPoint(math3d.Vec3Zero()), true
		} else {
			point, ok = c.lookPoint(tr, at)
		}
		if ok {
			k.FocusDistance, focused[s] = focusDepth(cam.Pos, cam.Forward(), point), true
		}
		out.Keys[s] = k
	}
	// A key without a focus point holds the focus of the key before it, or the first key's after it.
	if i := slices.Index(focused, true); i >= 0 {
		out.Focus = true
		last := out.Keys[i].FocusDistance
		for s := range out.Keys {
			if focused[s] {
				last = out.Keys[s].FocusDistance
			} else {
				out.Keys[s].FocusDistance = last
			}
		}
	}
	return out, true, nil
}

// focusDepth is how far ahead of a camera at pos looking along forward the point lies, the distance to the plane in focus; a point beside or behind the camera is focused at its distance.
func focusDepth(pos, forward, point math3d.Vec3) float64 {
	v := point.Sub(pos)
	if d := float64(v.Dot(forward)); d > 1e-6 {
		return d
	}
	return float64(v.Len())
}

// lookPoint is the point the camera clip of tr active at at looks at, as NSGo Game aims it: a shot's, orbit's or dolly's lookAt or target, a move's look-at points eased between, or its target. ok is false when the clip aims by Euler angles, the path tangent or another camera, or no clip has started.
func (c *Clip) lookPoint(tr cutscene.Track, at time.Duration) (math3d.Vec3, bool) {
	var cl *cutscene.Clip
	for i := range tr.Clips {
		if at < time.Duration(tr.Clips[i].Start) {
			break
		}
		switch tr.Clips[i].Action {
		case cutscene.ActionShot, cutscene.ActionMove, cutscene.ActionOrbit, cutscene.ActionDolly, cutscene.ActionUseCamera:
			cl = &tr.Clips[i]
		}
	}
	if cl == nil {
		return math3d.Vec3{}, false
	}
	target := func() (math3d.Vec3, bool) {
		if cl.Target == "" {
			return math3d.Vec3{}, false
		}
		n := c.sc.LookupNode(cl.Target).Node
		if n == nil {
			return math3d.Vec3{}, false
		}
		p := n.WorldMatrix().TransformPoint(math3d.Vec3Zero())
		if cl.Offset != nil {
			p = p.Add(camVec3(*cl.Offset))
		}
		return p, true
	}
	switch cl.Action {
	case cutscene.ActionShot:
		if cl.Euler != nil {
			return math3d.Vec3{}, false
		}
		if cl.LookAt != nil {
			return camVec3(*cl.LookAt), true
		}
		return target()
	case cutscene.ActionOrbit:
		if cl.LookAt != nil {
			return camVec3(*cl.LookAt), true
		}
		return target()
	case cutscene.ActionDolly:
		if cl.Orient == "tangent" {
			return math3d.Vec3{}, false
		}
		if p, ok := target(); ok {
			return p, true
		}
		if cl.LookAt != nil {
			return camVec3(*cl.LookAt), true
		}
	case cutscene.ActionMove:
		switch {
		case cl.ToLookAt != nil && cl.FromLookAt != nil:
			start, dur := time.Duration(cl.Start), time.Duration(cl.Duration)
			u := 1.0
			if at < start+dur && dur > 0 {
				u = float64(at-start) / float64(dur)
			}
			return camVec3(*cl.FromLookAt).Lerp(camVec3(*cl.ToLookAt), float32(cl.Easing.At(u))), true
		case cl.ToLookAt != nil:
			return camVec3(*cl.ToLookAt), true
		}
		return target()
	}
	return math3d.Vec3{}, false
}

func camVec3(a [3]float32) math3d.Vec3 { return math3d.Vec3{X: a[0], Y: a[1], Z: a[2]} }

// trackSensor is the sensor of camera track tr in millimetres and its fit: that of its first clip with a focal length, else NSGo Game's default 36 × 24 mm fitted automatically.
func trackSensor(tr cutscene.Track) (w, h float64, fit scene3d.SensorFit) {
	w, h = 36, 24
	for _, cl := range tr.Clips {
		if cl.FocalLength == nil {
			continue
		}
		if cl.SensorWidth != nil {
			w = float64(*cl.SensorWidth)
		}
		if cl.SensorHeight != nil {
			h = float64(*cl.SensorHeight)
		}
		return w, h, cl.SensorFit
	}
	return w, h, scene3d.SensorFitAuto
}

// filmGate is the part of a sensor w × h millimetres that a frame of aspect (width over height) fills, as scene3d.FOVYFromFocalLength fits it: the sensor's height across the frame's height with the vertical fit, else its width across the frame's longer side.
func filmGate(w, h float64, fit scene3d.SensorFit, aspect float64) (gw, gh float64) {
	if aspect <= 0 || math.IsNaN(aspect) || math.IsInf(aspect, 0) {
		aspect = 1
	}
	switch {
	case fit == scene3d.SensorFitVertical:
		return h * aspect, h
	case fit == scene3d.SensorFitHorizontal || aspect >= 1:
		return w, w / aspect
	}
	return w * aspect, w
}

// sampleSchedule is the times SampleGLTFAnimation samples a cutscene of length at fps (NSGo Game's buildSampleSchedule): every 1/fps seconds and the end, a time past the end held at it.
func sampleSchedule(length time.Duration, fps int) ([]float32, []time.Duration) {
	if length <= 0 {
		return []float32{0}, []time.Duration{0}
	}
	lenNs := int64(length)
	sec := lenNs / int64(time.Second)
	rem := lenNs % int64(time.Second)
	extra := (rem*int64(fps) + int64(time.Second) - 1) / int64(time.Second)
	lastK := sec*int64(fps) + extra
	var times []float32
	var durs []time.Duration
	for k := int64(0); k <= lastK; k++ {
		var dur time.Duration
		var t float32
		if k == lastK {
			dur, t = length, float32(length.Seconds())
		} else {
			dur = time.Duration(math.Round(float64(k) * float64(time.Second) / float64(fps)))
			if dur > length {
				dur, t = length, float32(length.Seconds())
			} else {
				t = float32(float64(k) / float64(fps))
			}
		}
		if len(times) > 0 && t <= times[len(times)-1] {
			durs[len(durs)-1] = dur
			continue
		}
		times = append(times, t)
		durs = append(durs, dur)
	}
	return times, durs
}

package scene

import (
	"math"
	"slices"

	"github.com/nsgo-dev/game/pkg/math3d"
)

// ExportCamera is one cutscene camera that EncodeFBX, EncodeUSDA and EncodeUSDZ write as an animated camera node, so a shot reaches Unreal Sequencer or Unity Timeline with its lens.
type ExportCamera struct {
	// Name names the node: the cutscene's camera track id.
	Name string
	// Clip is the animation the keys belong to: the FBX AnimationStack they are curves of, or the clip a USD layer writes.
	Clip string
	// Times are the key times in seconds, the sample times of Clip.
	Times []float32
	Keys  []CameraKey
	// FilmWidth and FilmHeight are the gate in millimetres that the rendered frame fills, so their ratio is the frame's aspect.
	FilmWidth, FilmHeight float64
	// FStop is the lens aperture as an f-number; 0 leaves it out.
	FStop float64
	// Focus says the keys carry a FocusDistance.
	Focus bool
}

// CameraKey is a camera's pose and lens at one key.
type CameraKey struct {
	// Pos and Rot place the camera in the world as NSGo Game does: looking down its -Z axis with +Y up.
	Pos math3d.Vec3
	Rot math3d.Quat
	// FOVY is the vertical field of view in radians; FocalLength, in millimetres, gives it on the camera's film gate.
	FOVY        float64
	FocalLength float64
	// Near, Far and FocusDistance are in metres along the view axis.
	Near, Far     float64
	FocusDistance float64
}

// FocalLengthFor is the focal length in millimetres that gives the vertical field of view fovY (radians) on a gate filmHeight millimetres tall.
func FocalLengthFor(fovY, filmHeight float64) float64 {
	return filmHeight / (2 * math.Tan(fovY/2))
}

// fbxCameraCorrection is the rotation from an FBX camera's frame to NSGo Game's: an FBX camera looks down its local +X with +Y up (FbxCamera, "the camera looks along the positive X axis"), NSGo Game's down -Z, so a camera Model turns by the NSGo camera's rotation times this quarter turn about +Y, which takes +X to -Z, as Blender's io_scene_fbx applies MAT_CONVERT_CAMERA. Unreal's and Unity's FBX importers undo the same quarter turn, so the shot faces the way it does in Kiln.
var fbxCameraCorrection = math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, math.Pi/2)

// fbxCameraRot is the Lcl Rotation of the camera Model for the NSGo camera rotation r.
func fbxCameraRot(r math3d.Quat) math3d.Quat { return r.Norm().Mul(fbxCameraCorrection) }

// fbxInch is the millimetres in an inch: FBX keeps a camera's film gate in inches.
const fbxInch = 25.4

// fbxFOV is the field of view in degrees across a gate size millimetres wide at focal length mm.
func fbxFOV(size, focal float64) float64 { return 2 * math.Atan(size/(2*focal)) * 180 / math.Pi }

// writeCameras writes a camera Model with a Camera NodeAttribute at the scene root for each camera name in cams, posed at its first key; writeAnimation keys them per clip. The properties are FbxCamera's (Autodesk FBX SDK, fbxcamera.h), set as Blender's io_scene_fbx sets them: the gate in FilmWidth and FilmHeight (inches), ApertureMode 3 (focal length drives the view) with GateFit 2 (horizontal), FocalLength (mm), FieldOfView with FieldOfViewX the horizontal and FieldOfViewY the vertical angle (degrees), AspectWidth and AspectHeight the frame, NearPlane and FarPlane, and FocusDistance with FocusSource 1 (a specific distance) when the camera has a focus; the f-stop has no FbxCamera property and is left out.
func (w *fbxWriter) writeCameras(cams []ExportCamera) {
	w.cameras = map[string]fbxCamera{}
	for _, c := range cams {
		if len(c.Keys) == 0 || c.FilmHeight <= 0 || c.FilmWidth <= 0 {
			continue
		}
		if _, ok := w.cameras[c.Name]; ok {
			continue
		}
		k := c.Keys[0]
		id := w.writeModel(c.Name, "Camera", math3d.Transform{Pos: k.Pos, Rot: fbxCameraRot(k.Rot), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}}, 0)
		aid := w.id()
		a := w.object("NodeAttribute", aid, fbxName(c.Name, "NodeAttribute"), "Camera")
		p := newProps70(a)
		aspect := c.FilmWidth / c.FilmHeight
		p.double("AspectWidth", 1080*aspect)
		p.double("AspectHeight", 1080)
		p.double("FilmWidth", c.FilmWidth/fbxInch)
		p.double("FilmHeight", c.FilmHeight/fbxInch)
		p.double("FilmAspectRatio", aspect)
		p.double("FilmSqueezeRatio", 1)
		p.enum("ApertureMode", 3)
		p.enum("GateFit", 2)
		p.set("FieldOfView", "FieldOfView", "", "A", fbxFOV(c.FilmWidth, k.FocalLength))
		p.set("FieldOfViewX", "FieldOfViewX", "", "A", fbxFOV(c.FilmWidth, k.FocalLength))
		p.set("FieldOfViewY", "FieldOfViewY", "", "A", fbxFOV(c.FilmHeight, k.FocalLength))
		p.number("FocalLength", k.FocalLength)
		p.double("NearPlane", k.Near*w.scale)
		p.double("FarPlane", k.Far*w.scale)
		if c.Focus {
			p.enum("FocusSource", 1)
			p.number("FocusDistance", k.FocusDistance*w.scale)
		}
		a.add("TypeFlags", "Camera")
		a.add("GeometryVersion", int32(124))
		pos := w.point(k.Pos)
		up := k.Rot.Norm().RotateVec3(math3d.Vec3{Y: 1})
		look := w.point(k.Pos.Add(k.Rot.Norm().RotateVec3(math3d.Vec3Forward())))
		a.add("Position", pos[0], pos[1], pos[2])
		a.add("Up", float64(up.X), float64(up.Y), float64(up.Z))
		a.add("LookAt", look[0], look[1], look[2])
		a.add("ShowInfoOnMoving", int32(1))
		a.add("ShowAudio", int32(0))
		a.add("AudioColor", 0.0, 1.0, 0.0)
		a.add("CameraOrthoZoom", 1.0)
		w.oo(aid, id)
		w.cameras[c.Name] = fbxCamera{model: id, attr: aid}
	}
	w.cams = cams
}

// fbxCamera is the Model and NodeAttribute of a written camera.
type fbxCamera struct{ model, attr int64 }

// cameraCurves keys, in the layer whose curves curveNode writes, the cameras whose keys belong to clip: the Model's T and R and the attribute's FocalLength, FieldOfView and, with a focus, FocusDistance.
func (w *fbxWriter) cameraCurves(clip string, fps float64, curveNode func(name string, keys []int64, target int64, prop string, axes []string, values [][]float64)) {
	xyz := []string{"X", "Y", "Z"}
	for _, c := range w.cams {
		cam, ok := w.cameras[c.Name]
		if !ok || c.Clip != clip || len(c.Times) != len(c.Keys) || len(c.Keys) == 0 {
			continue
		}
		n := len(c.Keys)
		keys := make([]int64, n)
		for i, t := range c.Times {
			keys[i] = fbxTime(t, fps)
		}
		tv := [][]float64{make([]float64, n), make([]float64, n), make([]float64, n)}
		rv := [][]float64{make([]float64, n), make([]float64, n), make([]float64, n)}
		focal, fov, focus := make([]float64, n), make([]float64, n), make([]float64, n)
		var prev [3]float64
		for i, k := range c.Keys {
			p := w.point(k.Pos)
			tv[0][i], tv[1][i], tv[2][i] = p[0], p[1], p[2]
			e := fbxEuler(fbxCameraRot(k.Rot))
			if i > 0 {
				e = fbxEulerCompatible(e, prev)
			}
			prev = e
			rv[0][i], rv[1][i], rv[2][i] = e[0], e[1], e[2]
			focal[i] = k.FocalLength
			fov[i] = fbxFOV(c.FilmWidth, k.FocalLength)
			focus[i] = k.FocusDistance * w.scale
		}
		curveNode("T", keys, cam.model, "Lcl Translation", xyz, tv)
		curveNode("R", keys, cam.model, "Lcl Rotation", xyz, rv)
		curveNode("FocalLength", keys, cam.attr, "FocalLength", []string{"FocalLength"}, [][]float64{focal})
		curveNode("FieldOfView", keys, cam.attr, "FieldOfView", []string{"FieldOfView"}, [][]float64{fov})
		if c.Focus {
			curveNode("FocusDistance", keys, cam.attr, "FocusDistance", []string{"FocusDistance"}, [][]float64{focus})
		}
	}
}

// writeCameras writes a UsdGeomCamera prim under the root for each camera of opts.Cameras whose clip is the one the layer animates (each camera once), with the attributes of the UsdGeomCamera schema (https://openusd.org/release/api/class_usd_geom_camera.html): projection, horizontalAperture and verticalAperture, focalLength, clippingRange, focusDistance and fStop. The schema measures the lens and film back in tenths of a scene unit, as Blender's USD exporter writes them, so in this metre layer a 35 mm lens is a focalLength of 0.35; clipping and focus distances are in metres. A UsdGeomCamera looks down its -Z with +Y up as NSGo Game's camera does, so its orient op is the camera's rotation unchanged.
func (s *usdStage) writeCameras(used map[string]bool) {
	clip := ""
	if s.opts.Animation != nil {
		clip = s.opts.Animation.Name
	}
	const tenth = 100 // millimetres in a tenth of a metre
	var done []string
	for _, c := range s.opts.Cameras {
		if len(c.Keys) == 0 || len(c.Times) != len(c.Keys) || c.Clip != clip || slices.Contains(done, c.Name) {
			continue
		}
		done = append(done, c.Name)
		times := make([]float64, len(c.Times))
		for i, t := range c.Times {
			times[i] = math.Round(float64(t)*float64(s.fps)*1e4) / 1e4
		}
		animated := len(s.times) > 0
		attr := func(decl string, value func(k int) string) {
			if !animated {
				s.line("%s = %s", decl, value(0))
				return
			}
			s.line("%s.timeSamples = {", decl)
			s.depth++
			for k, t := range times {
				s.line("%s: %s,", usdTime(t), value(k))
			}
			s.depth--
			s.line("}")
		}
		k0 := c.Keys[0]
		s.open("def Camera", uniqueName(used, usdIdent(c.Name), "Camera"))
		s.line("float2 clippingRange = (%s, %s)", usdFloat(float32(k0.Near)), usdFloat(float32(k0.Far)))
		attr("float focalLength", func(k int) string { return usdFloat(float32(c.Keys[k].FocalLength / tenth)) })
		if c.Focus {
			attr("float focusDistance", func(k int) string { return usdFloat(float32(c.Keys[k].FocusDistance)) })
		}
		if c.FStop > 0 {
			s.line("float fStop = %s", usdFloat(float32(c.FStop)))
		}
		s.line("float horizontalAperture = %s", usdFloat(float32(c.FilmWidth/tenth)))
		s.line(`token projection = "perspective"`)
		s.line("float verticalAperture = %s", usdFloat(float32(c.FilmHeight/tenth)))
		attr("float3 xformOp:translate", func(k int) string { return usdVec3(c.Keys[k].Pos) })
		attr("quatf xformOp:orient", func(k int) string { return usdQuat(c.Keys[k].Rot.Norm()) })
		s.line(`uniform token[] xformOpOrder = ["xformOp:translate", "xformOp:orient"]`)
		s.close()
	}
}

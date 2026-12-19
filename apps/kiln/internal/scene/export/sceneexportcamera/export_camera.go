package sceneexportcamera

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportfbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportusd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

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
func (w *fbxWriter) writeCameras(cams []scenecore.ExportCamera) {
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
		aid := w.Id()
		a := w.Object("NodeAttribute", aid, scenefbx.FbxName(c.Name, "NodeAttribute"), "Camera")
		p := scenefbx.NewProps70(a)
		aspect := c.FilmWidth / c.FilmHeight
		p.Double("AspectWidth", 1080*aspect)
		p.Double("AspectHeight", 1080)
		p.Double("FilmWidth", c.FilmWidth/fbxInch)
		p.Double("FilmHeight", c.FilmHeight/fbxInch)
		p.Double("FilmAspectRatio", aspect)
		p.Double("FilmSqueezeRatio", 1)
		p.Enum("ApertureMode", 3)
		p.Enum("GateFit", 2)
		p.Set("FieldOfView", "FieldOfView", "", "A", fbxFOV(c.FilmWidth, k.FocalLength))
		p.Set("FieldOfViewX", "FieldOfViewX", "", "A", fbxFOV(c.FilmWidth, k.FocalLength))
		p.Set("FieldOfViewY", "FieldOfViewY", "", "A", fbxFOV(c.FilmHeight, k.FocalLength))
		p.Number("FocalLength", k.FocalLength)
		p.Double("NearPlane", k.Near*w.scale)
		p.Double("FarPlane", k.Far*w.scale)
		if c.Focus {
			p.Enum("FocusSource", 1)
			p.Number("FocusDistance", k.FocusDistance*w.scale)
		}
		a.Add("TypeFlags", "Camera")
		a.Add("GeometryVersion", int32(124))
		pos := w.Point(k.Pos)
		up := k.Rot.Norm().RotateVec3(math3d.Vec3{Y: 1})
		look := w.Point(k.Pos.Add(k.Rot.Norm().RotateVec3(math3d.Vec3Forward())))
		a.Add("Position", pos[0], pos[1], pos[2])
		a.Add("Up", float64(up.X), float64(up.Y), float64(up.Z))
		a.Add("LookAt", look[0], look[1], look[2])
		a.Add("ShowInfoOnMoving", int32(1))
		a.Add("ShowAudio", int32(0))
		a.Add("AudioColor", 0.0, 1.0, 0.0)
		a.Add("CameraOrthoZoom", 1.0)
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
			keys[i] = sceneexportfbx.FbxTime(t, fps)
		}
		tv := [][]float64{make([]float64, n), make([]float64, n), make([]float64, n)}
		rv := [][]float64{make([]float64, n), make([]float64, n), make([]float64, n)}
		focal, fov, focus := make([]float64, n), make([]float64, n), make([]float64, n)
		var prev [3]float64
		for i, k := range c.Keys {
			p := w.Point(k.Pos)
			tv[0][i], tv[1][i], tv[2][i] = p[0], p[1], p[2]
			e := sceneexportfbx.FbxEuler(fbxCameraRot(k.Rot))
			if i > 0 {
				e = sceneexportfbx.FbxEulerCompatible(e, prev)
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
				s.Line("%s = %s", decl, value(0))
				return
			}
			s.Line("%s.timeSamples = {", decl)
			s.depth++
			for k, t := range times {
				s.Line("%s: %s,", sceneexportusd.UsdTime(t), value(k))
			}
			s.depth--
			s.Line("}")
		}
		k0 := c.Keys[0]
		s.open("def Camera", scenecore.UniqueName(used, sceneexportusd.UsdIdent(c.Name), "Camera"))
		s.Line("float2 clippingRange = (%s, %s)", scenecore.UsdFloat(float32(k0.Near)), scenecore.UsdFloat(float32(k0.Far)))
		attr("float focalLength", func(k int) string { return scenecore.UsdFloat(float32(c.Keys[k].FocalLength / tenth)) })
		if c.Focus {
			attr("float focusDistance", func(k int) string { return scenecore.UsdFloat(float32(c.Keys[k].FocusDistance)) })
		}
		if c.FStop > 0 {
			s.Line("float fStop = %s", scenecore.UsdFloat(float32(c.FStop)))
		}
		s.Line("float horizontalAperture = %s", scenecore.UsdFloat(float32(c.FilmWidth/tenth)))
		s.Line(`token projection = "perspective"`)
		s.Line("float verticalAperture = %s", scenecore.UsdFloat(float32(c.FilmHeight/tenth)))
		attr("float3 xformOp:translate", func(k int) string { return sceneexportusd.UsdVec3(c.Keys[k].Pos) })
		attr("quatf xformOp:orient", func(k int) string { return sceneexportusd.UsdQuat(c.Keys[k].Rot.Norm()) })
		s.Line(`uniform token[] xformOpOrder = ["xformOp:translate", "xformOp:orient"]`)
		s.close()
	}
}

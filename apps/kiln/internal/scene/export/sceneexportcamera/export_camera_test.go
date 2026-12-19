package sceneexportcamera

import (
	"bytes"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// dollyCamera is a camera that dollies from 8 m out to 3 m looking at a rising point while its lens zooms from 35 mm to 85 mm on a 36 mm gate at 16:9, keyed at 10 fps for 1 s.
func dollyCamera() scenecore.ExportCamera {
	const n = 11
	c := scenecore.ExportCamera{Name: "shotcam", Clip: "shot", FilmWidth: 36, FilmHeight: 36 / (16.0 / 9), FStop: 2.8, Focus: true}
	for i := range n {
		u := float32(i) / (n - 1)
		cam := scene3d.Camera{Pos: math3d.Vec3{X: u, Y: 1.5 - 0.3*u, Z: 8 - 5*u}}
		look := math3d.Vec3{Y: 0.5 + 0.3*u}
		cam.LookAt(look, math3d.Vec3Up())
		focal := 35 + 50*float64(u)
		c.Times = append(c.Times, float32(i)/10)
		c.Keys = append(c.Keys, scenecore.CameraKey{
			Pos: cam.Pos, Rot: cam.Rot, FocalLength: focal, FOVY: 2 * math.Atan(c.FilmHeight/(2*focal)),
			Near: 0.1, Far: 500, FocusDistance: float64(look.Sub(cam.Pos).Dot(cam.Forward())),
		})
	}
	return c
}

// fbxCurve returns the key values of the curve on channel of the curve node connected to target's prop in stack's layer.
func (d *fbxDoc) Curve(t *testing.T, layer, target int64, prop, channel string) []float32 {
	t.Helper()
	for _, cn := range d.children(layer) {
		cid := cn.Props[0].(int64)
		linked := false
		for _, l := range d.parents[cid] {
			if l.parent == target && l.prop == prop {
				linked = true
			}
		}
		if !linked {
			continue
		}
		for _, c := range d.children(cid) {
			if d.parents[c.Props[0].(int64)][0].prop == "d|"+channel {
				return fbxChild(c, "KeyValueFloat").Props[0].([]float32)
			}
		}
	}
	t.Fatalf("no %s curve on %s of %d", channel, prop, target)
	return nil
}

// TestEncodeFBXCameras writes the dolly camera into an .fbx and reads it back: a Camera Model at the root whose keyed transform, after undoing the quarter turn that points an FBX camera down +X, is the camera's world matrix, and a Camera NodeAttribute whose film gate, focal length, field of view and focus agree with the keys.
func TestEncodeFBXCameras(t *testing.T) {
	cam := dollyCamera()
	b := fbxCubeScene(t)
	anims := []scenemodel.GLBAnimation{{Name: "shot", Times: cam.Times}}
	data, _, _, err := EncodeFBX(b, anims, sceneexportsolid.SolidOptions{Cameras: []scenecore.ExportCamera{cam}})
	if err != nil {
		t.Fatal(err)
	}
	d := parseFBXDoc(t, data)
	models := d.Of("Model", "Camera")
	if len(models) != 1 || objName0(models[0]) != "shotcam" {
		t.Fatalf("camera models %v, want shotcam", models)
	}
	model := models[0].Props[0].(int64)
	if p := d.parents[model]; len(p) != 1 || p[0].parent != 0 {
		t.Errorf("camera Model parents %v, want the root", p)
	}
	attrs := d.Of("NodeAttribute", "Camera")
	if len(attrs) != 1 || d.parents[attrs[0].Props[0].(int64)][0].parent != model {
		t.Fatalf("camera attributes %v, want one on the Model", attrs)
	}
	attr := attrs[0]
	aid := attr.Props[0].(int64)
	if tf := fbxChild(attr, "TypeFlags"); tf == nil || tf.Props[0] != "Camera" {
		t.Errorf("TypeFlags %v, want Camera", tf)
	}
	num := func(name string) float64 {
		v := fbxProp70(attr, name)
		if v == nil {
			t.Fatalf("no %s", name)
		}
		switch x := v[0].(type) {
		case float64:
			return x
		case int32:
			return float64(x)
		}
		t.Fatalf("%s is %T", name, v[0])
		return 0
	}
	filmW, filmH := num("FilmWidth")*fbxInch, num("FilmHeight")*fbxInch
	if !camNear(filmW, 36, 1e-9) || !camNear(filmH, 20.25, 1e-9) {
		t.Errorf("film gate %v x %v mm, want 36 x 20.25", filmW, filmH)
	}
	if num("ApertureMode") != 3 || !camNear(num("AspectWidth")/num("AspectHeight"), 16.0/9, 1e-9) || num("NearPlane") != 0.1 || num("FarPlane") != 500 {
		t.Errorf("ApertureMode %v, aspect %v, planes %v %v", num("ApertureMode"), num("AspectWidth")/num("AspectHeight"), num("NearPlane"), num("FarPlane"))
	}
	if !camNear(num("FocalLength"), 35, 1e-9) || !camNear(num("FocusDistance"), cam.Keys[0].FocusDistance, 1e-9) || num("FocusSource") != 1 {
		t.Errorf("static lens %v mm focus %v (source %v)", num("FocalLength"), num("FocusDistance"), num("FocusSource"))
	}

	stacks := d.Of("AnimationStack", "")
	if len(stacks) != 1 || objName0(stacks[0]) != "shot" {
		t.Fatalf("stacks %v, want shot", stacks)
	}
	layer := d.children(stacks[0].Props[0].(int64))[0].Props[0].(int64)
	tx, ty, tz := d.Curve(t, layer, model, "Lcl Translation", "X"), d.Curve(t, layer, model, "Lcl Translation", "Y"), d.Curve(t, layer, model, "Lcl Translation", "Z")
	rx, ry, rz := d.Curve(t, layer, model, "Lcl Rotation", "X"), d.Curve(t, layer, model, "Lcl Rotation", "Y"), d.Curve(t, layer, model, "Lcl Rotation", "Z")
	focal := d.Curve(t, layer, aid, "FocalLength", "FocalLength")
	fov := d.Curve(t, layer, aid, "FieldOfView", "FieldOfView")
	focus := d.Curve(t, layer, aid, "FocusDistance", "FocusDistance")
	rad := math.Pi / 180
	// Undoing the correction: an FBX camera's +X is the view direction, so turning back a quarter turn about Y gives NSGo Game's -Z-looking camera.
	undo := math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, -math.Pi/2)
	one := math3d.Vec3{X: 1, Y: 1, Z: 1}
	for i, k := range cam.Keys {
		qx := math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, float32(float64(rx[i])*rad))
		qy := math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, float32(float64(ry[i])*rad))
		qz := math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, float32(float64(rz[i])*rad))
		r := qz.Mul(qy).Mul(qx)
		model := math3d.TRS(math3d.Vec3{X: tx[i], Y: ty[i], Z: tz[i]}, r, one)
		if got, want := model.Mul(math3d.TRS(math3d.Vec3{}, undo, one)), math3d.TRS(k.Pos, k.Rot, one); !got.ApproxEqual(want, 1e-4) {
			t.Errorf("key %d: corrected world matrix %v, camera %v", i, got, want)
		}
		// The Model's +X and +Y axes are the camera's view and up directions.
		if !vecNear(r.RotateVec3(math3d.Vec3{X: 1}), k.Rot.RotateVec3(math3d.Vec3Forward()), 1e-4) || !vecNear(r.RotateVec3(math3d.Vec3{Y: 1}), k.Rot.RotateVec3(math3d.Vec3Up()), 1e-4) {
			t.Errorf("key %d: Model axes do not point the camera's way", i)
		}
		if !camNear(float64(focal[i]), k.FocalLength, 1e-4) {
			t.Errorf("key %d: focal length %v, want %v", i, focal[i], k.FocalLength)
		}
		// FieldOfView is the horizontal angle on the gate; the vertical one on the gate is the key's.
		if h := 2 * math.Atan(filmW/(2*float64(focal[i]))) / rad; !camNear(float64(fov[i]), h, 1e-3) {
			t.Errorf("key %d: field of view %v, the lens gives %v", i, fov[i], h)
		}
		if v := 2 * math.Atan(filmH/(2*float64(focal[i]))); !camNear(v, k.FOVY, 1e-5) {
			t.Errorf("key %d: vertical field of view %v, want %v", i, v, k.FOVY)
		}
		if !camNear(float64(focus[i]), k.FocusDistance, 1e-4) {
			t.Errorf("key %d: focus %v, want %v", i, focus[i], k.FocusDistance)
		}
	}

	again, _, _, err := EncodeFBX(fbxCubeScene(t), anims, sceneexportsolid.SolidOptions{Cameras: []scenecore.ExportCamera{cam}})
	if err != nil || !bytes.Equal(again, data) {
		t.Errorf("a second encode differs (%v)", err)
	}
	plain, _, _, _ := EncodeFBX(fbxCubeScene(t), anims, sceneexportsolid.SolidOptions{})
	if bytes.Contains(plain, []byte("FocalLength")) {
		t.Error("an export without cameras writes a camera")
	}
	// In centimetres the transform and distances scale; the lens does not.
	cm, _, _, err := EncodeFBX(fbxCubeScene(t), anims, sceneexportsolid.SolidOptions{Unit: "cm", Cameras: []scenecore.ExportCamera{cam}})
	if err != nil {
		t.Fatal(err)
	}
	dc := parseFBXDoc(t, cm)
	ca := dc.Of("NodeAttribute", "Camera")[0]
	if v := fbxProp70(ca, "FocusDistance")[0].(float64); !camNear(v, cam.Keys[0].FocusDistance*100, 1e-6) {
		t.Errorf("focus in cm %v", v)
	}
	if v := fbxProp70(ca, "FocalLength")[0].(float64); v != 35 {
		t.Errorf("focal length in a cm file %v, want 35 mm", v)
	}
}

// TestEncodeUSDACameras checks the Camera prim's UsdGeomCamera attributes: apertures and focal length in tenths of a metre, the f-stop, clipping range and a camera of another clip left out.
func TestEncodeUSDACameras(t *testing.T) {
	cam := dollyCamera()
	other := cam
	other.Name, other.Clip = "elsewhere", "other"
	a := scenemodel.GLBAnimation{Name: "shot", Times: cam.Times}
	data, _, _, err := EncodeUSDA(fbxCubeScene(t), sceneexportsolid.SolidOptions{Animation: &a, FPS: 10, Cameras: []scenecore.ExportCamera{cam, other}})
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if strings.Contains(text, "elsewhere") {
		t.Error("the camera of another clip was written")
	}
	for _, want := range []string{
		`def Camera "shotcam"`,
		"float2 clippingRange = (0.1, 500)",
		"float fStop = 2.8",
		"float horizontalAperture = 0.36",
		"float verticalAperture = 0.2025",
		`token projection = "perspective"`,
		"float focalLength.timeSamples = {",
		"0: 0.35,",
		"10: 0.85,",
		"float focusDistance.timeSamples = {",
		"float3 xformOp:translate.timeSamples = {",
		"10: (1, 1.2, 3),",
		`uniform token[] xformOpOrder = ["xformOp:translate", "xformOp:orient"]`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in the layer", want)
		}
	}
}

func camNear(a, b, eps float64) bool { return math.Abs(a-b) <= eps }

func vecNear(a, b math3d.Vec3, eps float64) bool {
	return camNear(float64(a.X), float64(b.X), eps) && camNear(float64(a.Y), float64(b.Y), eps) && camNear(float64(a.Z), float64(b.Z), eps)
}

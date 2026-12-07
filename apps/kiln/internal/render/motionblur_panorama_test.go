package render

import (
	"image"
	"image/color"
	"math"
	"testing"
	"testing/fstest"
	"time"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// TestSubFrameTimes checks sub-frame sampling placement, clamping for non-loop clips, and wrapping for loop clips (#23).
func TestSubFrameTimes(t *testing.T) {
	length := time.Second
	fps := 10 // frame interval = 100ms

	// Single sample returns clamped frame time.
	one := SubFrameTimes(500*time.Millisecond, length, fps, 1, 0.5, false)
	if len(one) != 1 || one[0] != 500*time.Millisecond {
		t.Fatalf("1 sample = %v, want [500ms]", one)
	}

	// Middle frame with 4 samples, shutter 1.0 (100ms window): offsets -37.5, -12.5, +12.5, +37.5 ms.
	mid := SubFrameTimes(500*time.Millisecond, length, fps, 4, 1.0, false)
	wantMid := []time.Duration{
		462500 * time.Microsecond,
		487500 * time.Microsecond,
		512500 * time.Microsecond,
		537500 * time.Microsecond,
	}
	for i := range wantMid {
		if mid[i] != wantMid[i] {
			t.Errorf("mid[%d] = %v, want %v", i, mid[i], wantMid[i])
		}
	}

	// First frame (t=0) non-loop clamps negative offsets to 0; loop wraps into [0, length).
	firstClamp := SubFrameTimes(0, length, fps, 4, 1.0, false)
	if firstClamp[0] != 0 || firstClamp[1] != 0 || firstClamp[2] != 12500*time.Microsecond || firstClamp[3] != 37500*time.Microsecond {
		t.Errorf("first non-loop = %v", firstClamp)
	}
	firstLoop := SubFrameTimes(0, length, fps, 4, 1.0, true)
	if firstLoop[0] != length-37500*time.Microsecond || firstLoop[1] != length-12500*time.Microsecond {
		t.Errorf("first loop = %v", firstLoop)
	}

	// Last frame (t=length) non-loop clamps past length; loop wraps.
	lastClamp := SubFrameTimes(length, length, fps, 4, 0.5, false)
	if lastClamp[2] != length || lastClamp[3] != length {
		t.Errorf("last non-loop = %v", lastClamp)
	}
	lastLoop := SubFrameTimes(length-5*time.Millisecond, length, fps, 2, 0.5, true)
	// Offsets: -12.5ms -> 982.5ms, +12.5ms -> 1007.5ms wrapped -> 7.5ms.
	if lastLoop[0] != 982500*time.Microsecond || lastLoop[1] != 7500*time.Microsecond {
		t.Errorf("last loop = %v", lastLoop)
	}
}

// TestAccumulatorStaticParity checks that averaging N identical frames produces exact equality for 8-bit and 16-bit images (#23).
func TestAccumulatorStaticParity(t *testing.T) {
	w, h := 8, 6
	src8 := image.NewRGBA(image.Rect(0, 0, w, h))
	src16 := image.NewRGBA64(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			src8.SetRGBA(x, y, color.RGBA{R: uint8(x * 31), G: uint8(y * 41), B: uint8((x + y) * 17), A: 255})
			src16.SetRGBA64(x, y, color.RGBA64{R: uint16(x * 8000), G: uint16(y * 10000), B: uint16((x + y) * 4000), A: 65535})
		}
	}
	acc8 := NewAccumulator(w, h, false)
	acc16 := NewAccumulator(w, h, true)
	for range 7 {
		acc8.Add(src8, src8)
		acc16.Add(src16, src8)
	}
	out8, prev8 := acc8.Resolve()
	if PixelHash(out8.(*image.RGBA)) != PixelHash(src8) || PixelHash(prev8) != PixelHash(src8) {
		t.Error("8-bit accumulator did not preserve identical frames bit-for-bit")
	}
	out16, prev16 := acc16.Resolve()
	if PixelHash64(out16.(*image.RGBA64)) != PixelHash64(src16) || PixelHash(prev16) != PixelHash(src8) {
		t.Error("16-bit accumulator did not preserve identical frames bit-for-bit")
	}
}

// TestPanoramaFaceAndDirectionMath verifies cube face orientations, camera rotation composition, and equirectangular mapping (#24).
func TestPanoramaFaceAndDirectionMath(t *testing.T) {
	if got := PanoramaFaceSize(64); got != 21 {
		t.Errorf("PanoramaFaceSize(64) = %d, want 21", got)
	}
	if got := PanoramaFaceSize(2048); got != 652 {
		t.Errorf("PanoramaFaceSize(2048) = %d, want 652", got)
	}

	// Verify each cube face quaternion rotates default camera axes (+X, +Y, -Z) to (right, up, forward).
	for i, f := range cubeFaces {
		gotR := f.rot.RotateVec3(math3d.Vec3{X: 1})
		gotU := f.rot.RotateVec3(math3d.Vec3{Y: 1})
		gotF := f.rot.RotateVec3(math3d.Vec3{Z: -1})
		if gotR.Sub(f.right).Len() > 1e-5 || gotU.Sub(f.up).Len() > 1e-5 || gotF.Sub(f.forward).Len() > 1e-5 {
			t.Errorf("face %d basis mismatch: got R=%v U=%v F=%v, want R=%v U=%v F=%v", i, gotR, gotU, gotF, f.right, f.up, f.forward)
		}
	}

	// Verify DirectionToCubeFace maps all 6 cardinal directions to their face center (u=0.5, v=0.5).
	cardinals := []struct {
		dir  math3d.Vec3
		face int
	}{
		{math3d.Vec3{Z: -1}, FaceFront},
		{math3d.Vec3{Z: 1}, FaceBack},
		{math3d.Vec3{X: 1}, FaceRight},
		{math3d.Vec3{X: -1}, FaceLeft},
		{math3d.Vec3{Y: 1}, FaceUp},
		{math3d.Vec3{Y: -1}, FaceDown},
	}
	for _, tc := range cardinals {
		face, u, v := DirectionToCubeFace(tc.dir)
		if face != tc.face || math.Abs(float64(u-0.5)) > 1e-5 || math.Abs(float64(v-0.5)) > 1e-5 {
			t.Errorf("dir %v -> face %d (%.3f, %.3f), want face %d (0.5, 0.5)", tc.dir, face, u, v, tc.face)
		}
	}

	// Verify rotated base camera (yaw + pitch + roll) keeps all 6 face cameras orthonormal and at the same eye.
	cam := scene3d.NewPerspectiveCamera(math3d.Vec3{X: 1, Y: 2, Z: 3}, math.Pi/3, 1.5, 0.1, 50)
	cam.Rot = math3d.QuatFromEuler(-0.3, 0.7, 0.25)
	faces := PanoramaFaceCameras(cam)
	for i, fc := range faces {
		if fc.Pos != cam.Pos {
			t.Errorf("face %d Pos = %v, want %v", i, fc.Pos, cam.Pos)
		}
		if math.Abs(float64(fc.Projection.FOVY-math.Pi/2)) > 1e-5 || fc.Projection.Aspect != 1 {
			t.Errorf("face %d projection = %+v, want 90deg 1:1", i, fc.Projection)
		}
		wantFwd := cam.Rot.RotateVec3(cubeFaces[i].forward)
		gotFwd := fc.Rot.RotateVec3(math3d.Vec3{Z: -1})
		if gotFwd.Sub(wantFwd).Len() > 1e-5 {
			t.Errorf("face %d forward = %v, want %v", i, gotFwd, wantFwd)
		}
	}
}

// TestPanoramaSeamWrap checks left/right wrap continuity and face-boundary resampling (#24).
func TestPanoramaSeamWrap(t *testing.T) {
	// Fill 6 cube faces with a smooth continuous function of the world direction so every seam has zero true discontinuity.
	fSize := 32
	var faces [6]*image.RGBA
	for fi := range 6 {
		img := image.NewRGBA(image.Rect(0, 0, fSize, fSize))
		f := cubeFaces[fi]
		for y := range fSize {
			for x := range fSize {
				ndcX := (float32(x)+0.5)/float32(fSize)*2 - 1
				ndcY := 1 - (float32(y)+0.5)/float32(fSize)*2
				dir := f.forward.Add(f.right.Scale(ndcX)).Add(f.up.Scale(ndcY)).Norm()
				img.SetRGBA(x, y, color.RGBA{
					R: uint8(math.Round(float64((dir.X*0.5 + 0.5) * 255))),
					G: uint8(math.Round(float64((dir.Y*0.5 + 0.5) * 255))),
					B: uint8(math.Round(float64((dir.Z*0.5 + 0.5) * 255))),
					A: 255,
				})
			}
		}
		faces[fi] = img
	}

	w, h := 64, 32
	eq := ResampleEquirectRGBA(faces, w, h)
	maxErr := 0
	for y := range h {
		for x := range w {
			dir := EquirectDirection(x, y, w, h)
			want := color.RGBA{
				R: uint8(math.Round(float64((dir.X*0.5 + 0.5) * 255))),
				G: uint8(math.Round(float64((dir.Y*0.5 + 0.5) * 255))),
				B: uint8(math.Round(float64((dir.Z*0.5 + 0.5) * 255))),
				A: 255,
			}
			got := eq.RGBAAt(x, y)
			for _, d := range []int{absInt(int(got.R) - int(want.R)), absInt(int(got.G) - int(want.G)), absInt(int(got.B) - int(want.B))} {
				if d > maxErr {
					maxErr = d
				}
			}
		}
		// Left and right wrap seam at x=0 vs x=w-1.
		left := eq.RGBAAt(0, y)
		right := eq.RGBAAt(w-1, y)
		if absInt(int(left.R)-int(right.R)) > 14 || absInt(int(left.G)-int(right.G)) > 4 || absInt(int(left.B)-int(right.B)) > 4 {
			t.Errorf("wrap discontinuity at y=%d: left=%v right=%v", y, left, right)
		}
	}
	// Smooth field resampled from 32x32 cube faces stays within a few LSBs across all 6 faces and seams.
	if maxErr > 6 {
		t.Errorf("max resampling error across cube seams = %d, want <= 6", maxErr)
	}
}

const panoramaSixMarkerScene = `version: 4
name: PanoramaSixMarkers
environment:
  ambientIntensity: 0.9
  sky:
    kind: gradient
layers:
  - name: main
    objects:
      - id: cam
        "y": 1.2
        camera:
          fov: 60
          current: true
      - id: sun
        "y": 6
        rotX: -1.1
        rotY: 0.4
        light:
          kind: directional
          intensity: 0.8
      - id: floor
        scaleX: 16
        scaleZ: 16
        mesh: plane
        material: floor.material.yaml
      - id: front_red
        "y": 1.2
        posZ: -3.5
        scaleX: 1.4
        scaleY: 1.4
        scaleZ: 1.4
        mesh: box
        material: red.material.yaml
      - id: back_blue
        "y": 1.2
        posZ: 3.5
        scaleX: 1.4
        scaleY: 1.4
        scaleZ: 1.4
        mesh: box
        material: blue.material.yaml
      - id: left_green
        x: -3.5
        "y": 1.2
        scaleX: 1.4
        scaleY: 1.4
        scaleZ: 1.4
        mesh: box
        material: green.material.yaml
      - id: right_yellow
        x: 3.5
        "y": 1.2
        scaleX: 1.4
        scaleY: 1.4
        scaleZ: 1.4
        mesh: box
        material: yellow.material.yaml
      - id: top_magenta
        "y": 4.2
        scaleX: 2.0
        scaleY: 0.6
        scaleZ: 2.0
        mesh: box
        material: magenta.material.yaml
`

// TestPanoramaSixMarkersGolden renders the 6-marker panorama scene, verifies every cardinal direction lands at its expected equirectangular coordinates, checks png16 support, and compares against golden/panorama.png (#24).
func TestPanoramaSixMarkersGolden(t *testing.T) {
	matYAML := func(hex string) *fstest.MapFile {
		return &fstest.MapFile{Data: []byte("type: material\nversion: 1\nbaseColor: '" + hex + "'\nroughness: 0.8\n")}
	}
	fsys := fstest.MapFS{
		"floor.material.yaml":   matYAML("#606870"),
		"red.material.yaml":     matYAML("#e63232"),
		"blue.material.yaml":    matYAML("#2864f0"),
		"green.material.yaml":   matYAML("#28c840"),
		"yellow.material.yaml":  matYAML("#f0d228"),
		"magenta.material.yaml": matYAML("#dc3cd2"),
	}
	doc, err := sceneformat.ParseWith([]byte(panoramaSixMarkerScene), sceneformat.ParseOptions{File: "pano.scene.yaml"})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	b, err := scenemodel.Build(doc, scene3d.NewScene().Root(), scenemodel.NewAssets(fsys))
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	w, h := 64, 32
	f := PanoramaFaceSize(w)
	s := newSession(t, b, Options{W: f, H: f})
	cam, ok := s.Camera()
	if !ok {
		t.Fatal("missing camera")
	}
	img, prev, st, err := s.PanoramaFrame(cam, w, h)
	if err != nil {
		t.Fatalf("PanoramaFrame: %v", err)
	}
	if st.Width != w || st.Height != h || prev.Bounds().Dx() != w || prev.Bounds().Dy() != h {
		t.Fatalf("unexpected size: stats=%dx%d bounds=%v", st.Width, st.Height, prev.Bounds())
	}
	assertGolden(t, "panorama", prev)

	// Front (-Z) at horizontal center (w/2, h/2) -> red dominant.
	cFront := prev.RGBAAt(w/2, h/2)
	if !(cFront.R > cFront.G+40 && cFront.R > cFront.B+40) {
		t.Errorf("front center pixel = %v, want red-dominant", cFront)
	}
	// Back (+Z) at left and right edges (0, h/2) and (w-1, h/2) -> blue dominant.
	for _, x := range []int{0, w - 1} {
		cBack := prev.RGBAAt(x, h/2)
		if !(cBack.B > cBack.R+40 && cBack.B > cBack.G+20) {
			t.Errorf("back edge x=%d pixel = %v, want blue-dominant", x, cBack)
		}
	}
	// Left (-X) at 1/4 width -> green dominant.
	cLeft := prev.RGBAAt(w/4, h/2)
	if !(cLeft.G > cLeft.R+40 && cLeft.G > cLeft.B+40) {
		t.Errorf("left 1/4 pixel = %v, want green-dominant", cLeft)
	}
	// Right (+X) at 3/4 width -> yellow (high R and G, low B).
	cRight := prev.RGBAAt(3*w/4, h/2)
	if !(cRight.R > cRight.B+40 && cRight.G > cRight.B+40) {
		t.Errorf("right 3/4 pixel = %v, want yellow-dominant", cRight)
	}
	// Above (+Y) near top center -> magenta (high R and B, lower G).
	cTop := prev.RGBAAt(w/2, 1)
	if !(cTop.R > cTop.G+30 && cTop.B > cTop.G+30) {
		t.Errorf("top pixel = %v, want magenta-dominant", cTop)
	}
	// Ground (-Y) near bottom center -> neutral grey floor (not dark sky #101828).
	cBot := prev.RGBAAt(w/2, h-2)
	if cBot.R < 50 || cBot.G < 50 || cBot.B < 50 {
		t.Errorf("bottom pixel = %v, want grey floor", cBot)
	}

	// Also confirm FormatPNG16 works through PanoramaFrame.
	s16 := newSession(t, b, Options{W: f, H: f, Format: FormatPNG16})
	img16, _, _, err := s16.PanoramaFrame(cam, w, h)
	if err != nil {
		t.Fatalf("PanoramaFrame png16: %v", err)
	}
	if _, ok := img16.(*image.RGBA64); !ok {
		t.Errorf("png16 PanoramaFrame returned %T, want *image.RGBA64", img16)
	}
	_ = img
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

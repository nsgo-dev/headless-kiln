package scenelighting

import (
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestCameraPresetsCatalog(t *testing.T) {
	presets := CameraPresets()
	if len(presets) != 8 {
		t.Fatalf("expected 8 camera presets, got %d", len(presets))
	}
	want := []string{
		CameraPresetThirdPerson,
		CameraPresetFirstPerson,
		CameraPresetIsometric,
		CameraPresetTopDown,
		CameraPresetSideScroller,
		CameraPresetDialogueOTS,
		CameraPresetBossArena,
		CameraPresetRacingChase,
	}
	gotNames := CameraPresetNames()
	if !reflect.DeepEqual(gotNames, want) {
		t.Fatalf("CameraPresetNames() = %v, want %v", gotNames, want)
	}

	// Case-insensitive lookup and empty default.
	p, err := LookupCameraPreset("ISOMETRIC")
	if err != nil || p.Name != CameraPresetIsometric {
		t.Fatalf("LookupCameraPreset(ISOMETRIC) = %+v, %v", p, err)
	}
	def, err := LookupCameraPreset("")
	if err != nil || def.Name != CameraPresetThirdPerson {
		t.Fatalf("LookupCameraPreset(\"\") = %+v, %v", def, err)
	}
	if _, err := LookupCameraPreset("nonexistent-camera"); err == nil {
		t.Fatalf("expected error for unknown preset")
	}
}

func TestComputeCameraRigAllPresets(t *testing.T) {
	humanoid := DefaultCharacterBounds()

	for _, name := range CameraPresetNames() {
		t.Run(name, func(t *testing.T) {
			spec, err := ComputeCameraRig(CameraRigOptions{
				Preset: name,
				Bounds: &humanoid,
			})
			if err != nil {
				t.Fatalf("ComputeCameraRig(%s): %v", name, err)
			}
			if spec.Preset != name {
				t.Errorf("Preset = %q, want %q", spec.Preset, name)
			}
			if spec.Near <= 0 || spec.Far <= spec.Near {
				t.Errorf("invalid clip planes: near=%v far=%v", spec.Near, spec.Far)
			}
			if spec.FOVDeg <= 0 || spec.FOVDeg >= 180 {
				t.Errorf("invalid vertical FOV: %v", spec.FOVDeg)
			}
			if spec.HorizontalFOVDeg <= 0 || spec.HorizontalFOVDeg >= 180 {
				t.Errorf("invalid horizontal FOV: %v", spec.HorizontalFOVDeg)
			}

			switch name {
			case CameraPresetThirdPerson:
				if spec.FOVDeg != 60 {
					t.Errorf("third-person FOV = %v, want 60", spec.FOVDeg)
				}
				if spec.Controller.PitchMinDeg != -35 || spec.Controller.PitchMaxDeg != 65 {
					t.Errorf("third-person pitch clamp = [%v, %v], want [-35, 65]", spec.Controller.PitchMinDeg, spec.Controller.PitchMaxDeg)
				}
				if spec.Controller.ShoulderOffset <= 0 {
					t.Errorf("third-person expected positive shoulder offset, got %v", spec.Controller.ShoulderOffset)
				}
				if spec.Controller.BoomLength <= 0 {
					t.Errorf("third-person expected positive boom length, got %v", spec.Controller.BoomLength)
				}
			case CameraPresetFirstPerson:
				wantEyeY := roundRig4(float64(humanoid.Min.Y) + 0.90*float64(humanoid.Size().Y))
				if math.Abs(spec.Position[1]-wantEyeY) > 1e-3 {
					t.Errorf("first-person eye Y = %v, want %v", spec.Position[1], wantEyeY)
				}
				if math.Abs(spec.HorizontalFOVDeg-90.0) > 0.05 {
					t.Errorf("first-person horizontal FOV = %v, want 90", spec.HorizontalFOVDeg)
				}
				if math.Abs(spec.Near-0.05) > 1e-4 {
					t.Errorf("first-person near clip = %v, want 0.05", spec.Near)
				}
				if spec.Controller.BoomLength != 0 {
					t.Errorf("first-person boom length = %v, want 0", spec.Controller.BoomLength)
				}
			case CameraPresetIsometric:
				if math.Abs(spec.PitchDeg-35.2644) > 0.01 {
					t.Errorf("isometric pitch = %v, want ~35.2644", spec.PitchDeg)
				}
				if spec.YawDeg != 45 {
					t.Errorf("isometric yaw = %v, want 45", spec.YawDeg)
				}
				if spec.FOVDeg != 28 {
					t.Errorf("isometric FOV = %v, want 28", spec.FOVDeg)
				}
			case CameraPresetTopDown:
				if spec.PitchDeg < 65 || spec.PitchDeg > 75 {
					t.Errorf("top-down pitch = %v, want in [65, 75]", spec.PitchDeg)
				}
			case CameraPresetSideScroller:
				if spec.YawDeg != 0 || spec.PitchDeg != 0 {
					t.Errorf("side-scroller yaw/pitch = %v/%v, want 0/0", spec.YawDeg, spec.PitchDeg)
				}
				if spec.FOVDeg != 35 {
					t.Errorf("side-scroller FOV = %v, want 35", spec.FOVDeg)
				}
				if spec.Position[2] <= 0 || spec.Forward[2] >= 0 {
					t.Errorf("side-scroller should stand on +Z looking toward -Z: pos=%v fwd=%v", spec.Position, spec.Forward)
				}
			case CameraPresetDialogueOTS:
				if spec.FOVDeg != 40 {
					t.Errorf("dialogue-ots FOV = %v, want 40", spec.FOVDeg)
				}
				if spec.Controller.ShoulderOffset <= 0 {
					t.Errorf("dialogue-ots expected positive rule-of-thirds shoulder offset, got %v", spec.Controller.ShoulderOffset)
				}
			case CameraPresetBossArena:
				if spec.FOVDeg != 70 {
					t.Errorf("boss-arena FOV = %v, want 70", spec.FOVDeg)
				}
				if spec.PitchDeg >= 0 {
					t.Errorf("boss-arena expected negative low-angle pitch, got %v", spec.PitchDeg)
				}
			case CameraPresetRacingChase:
				if spec.Controller.SpeedFOVMinDeg <= 0 || spec.Controller.SpeedFOVMaxDeg <= spec.Controller.SpeedFOVMinDeg {
					t.Errorf("racing-chase expected speed FOV range, got [%v, %v]", spec.Controller.SpeedFOVMinDeg, spec.Controller.SpeedFOVMaxDeg)
				}
			}

			if name != CameraPresetFirstPerson {
				if !spec.Framing.BoundsContained {
					t.Errorf("%s: expected BoundsContained=true for humanoid bounds (fill=%vx%v)", name, spec.Framing.ScreenFillWidth, spec.Framing.ScreenFillHeight)
				}
				if !spec.ContainsAABB(humanoid) {
					t.Errorf("%s: ContainsAABB returned false", name)
				}
				if spec.Framing.ScreenFillWidth <= 0 || spec.Framing.ScreenFillWidth > 1 ||
					spec.Framing.ScreenFillHeight <= 0 || spec.Framing.ScreenFillHeight > 1 {
					t.Errorf("%s: screen fill out of (0,1]: w=%v h=%v", name, spec.Framing.ScreenFillWidth, spec.Framing.ScreenFillHeight)
				}
			}
		})
	}
}

func TestCameraFrustumEightCornersAndContainment(t *testing.T) {
	pos := [3]float64{0, 2, 10}
	fwd := [3]float64{0, 0, -1}
	right := [3]float64{1, 0, 0}
	up := [3]float64{0, 1, 0}
	fovY := 60.0
	aspect := 16.0 / 9.0
	near := 0.5
	far := 50.0

	fr := ComputeFrustum(pos, fwd, right, up, fovY, aspect, near, far)

	// Verify named corners match the Corners array.
	wantNamed := [8][3]float64{
		fr.NearTopLeft, fr.NearTopRight, fr.NearBottomRight, fr.NearBottomLeft,
		fr.FarTopLeft, fr.FarTopRight, fr.FarBottomRight, fr.FarBottomLeft,
	}
	if fr.Corners != wantNamed {
		t.Fatalf("Frustum.Corners mismatch with named fields")
	}

	// Verify near and far plane dimensions analytically.
	tanHalf := math.Tan((fovY * math.Pi / 180.0) * 0.5)
	nearW := fr.NearTopRight[0] - fr.NearTopLeft[0]
	nearH := fr.NearTopLeft[1] - fr.NearBottomLeft[1]
	farW := fr.FarTopRight[0] - fr.FarTopLeft[0]
	farH := fr.FarTopLeft[1] - fr.FarBottomLeft[1]

	if math.Abs(nearH-2*near*tanHalf) > 1e-3 {
		t.Errorf("near plane height = %v, want %v", nearH, 2*near*tanHalf)
	}
	if math.Abs(nearW-2*near*tanHalf*aspect) > 1e-3 {
		t.Errorf("near plane width = %v, want %v", nearW, 2*near*tanHalf*aspect)
	}
	if math.Abs(farH-2*far*tanHalf) > 1e-2 {
		t.Errorf("far plane height = %v, want %v", farH, 2*far*tanHalf)
	}
	if math.Abs(farW-2*far*tanHalf*aspect) > 1e-2 {
		t.Errorf("far plane width = %v, want %v", farW, 2*far*tanHalf*aspect)
	}
	if math.Abs((pos[2]-fr.NearTopLeft[2])-near) > 1e-3 {
		t.Errorf("near plane Z distance = %v, want %v", pos[2]-fr.NearTopLeft[2], near)
	}
	if math.Abs((pos[2]-fr.FarTopLeft[2])-far) > 1e-3 {
		t.Errorf("far plane Z distance = %v, want %v", pos[2]-fr.FarTopLeft[2], far)
	}

	// Verify point containment across scale-diverse boxes on all exterior presets.
	boxes := []struct {
		name string
		box  math3d.AABB
	}{
		{"prop_small", math3d.AABB{Min: math3d.Vec3{X: -0.05, Y: 0, Z: -0.05}, Max: math3d.Vec3{X: 0.05, Y: 0.1, Z: 0.05}}},
		{"humanoid", DefaultCharacterBounds()},
		{"giant_boss", math3d.AABB{Min: math3d.Vec3{X: -3, Y: 0, Z: -2.5}, Max: math3d.Vec3{X: 3, Y: 12, Z: 2.5}}},
	}
	for _, tc := range boxes {
		for _, preset := range CameraPresetNames() {
			if preset == CameraPresetFirstPerson {
				continue
			}
			spec, err := ComputeCameraRig(CameraRigOptions{Preset: preset, Bounds: &tc.box})
			if err != nil {
				t.Fatalf("%s/%s: %v", tc.name, preset, err)
			}
			if !spec.ContainsAABB(tc.box) {
				t.Errorf("%s/%s: expected AABB to be contained in frustum", tc.name, preset)
			}
			// A point behind the camera must never be inside the frustum.
			behind := camSub3(spec.Position, camScale3(spec.Forward, 2.0))
			if spec.ContainsPoint(behind) {
				t.Errorf("%s/%s: point behind camera reported inside frustum", tc.name, preset)
			}
			// A point beyond far plane must never be inside the frustum.
			tooFar := camAdd3(spec.Position, camScale3(spec.Forward, spec.Far+50.0))
			if spec.ContainsPoint(tooFar) {
				t.Errorf("%s/%s: point beyond far plane reported inside frustum", tc.name, preset)
			}
		}
	}
}

func TestComputeCameraRigOverrides(t *testing.T) {
	b := DefaultCharacterBounds()
	spec, err := ComputeCameraRig(CameraRigOptions{
		Preset:      CameraPresetIsometric,
		Distance:    12.5,
		HasDistance: true,
		FOVDeg:      50,
		HasFOV:      true,
		Aspect:      21.0 / 9.0,
		YawDeg:      0,
		HasYaw:      true,
		PitchDeg:    0,
		HasPitch:    true,
		Shoulder:    -0.5,
		HasShoulder: true,
		Bounds:      &b,
	})
	if err != nil {
		t.Fatalf("ComputeCameraRig overrides: %v", err)
	}
	if spec.Controller.BoomLength != 12.5 {
		t.Errorf("BoomLength = %v, want 12.5", spec.Controller.BoomLength)
	}
	if spec.FOVDeg != 50 {
		t.Errorf("FOVDeg = %v, want 50", spec.FOVDeg)
	}
	if spec.YawDeg != 0 || spec.PitchDeg != 0 {
		t.Errorf("Yaw/Pitch = %v/%v, want 0/0", spec.YawDeg, spec.PitchDeg)
	}
	if spec.Controller.ShoulderOffset != -0.5 {
		t.Errorf("ShoulderOffset = %v, want -0.5", spec.Controller.ShoulderOffset)
	}
	if math.Abs(spec.Aspect-roundRig4(21.0/9.0)) > 1e-4 {
		t.Errorf("Aspect = %v, want ~2.3333", spec.Aspect)
	}
}

func TestApplyCameraRigPreservesSceneAndIdempotent(t *testing.T) {
	fov := float32(45)
	keyInt := float32(2.5)
	doc := &sceneformat.SceneDoc{
		Version: 3,
		Name:    "arena",
		Layers: []sceneformat.LayerDoc{
			{
				Name: "main",
				Objects: []sceneformat.ObjectDoc{
					{
						ID:   "user_cam",
						PosZ: 5,
						Camera: &sceneformat.Camera3DDoc{
							FOV:     &fov,
							Current: true,
						},
					},
					{
						ID: "sun",
						Light: &sceneformat.LightDoc{
							Kind:      sceneformat.LightDirectional,
							Color:     "#ffffff",
							Intensity: &keyInt,
						},
					},
					{
						ID:   "hero",
						Mesh: "capsule",
					},
				},
			},
		},
	}

	rep1, err := ApplyCameraRig(doc, CameraRigOptions{Preset: CameraPresetThirdPerson})
	if err != nil {
		t.Fatalf("ApplyCameraRig 1: %v", err)
	}
	if !rep1.VersionUpgraded || doc.Version != sceneformat.CurrentVersion {
		t.Errorf("expected version upgrade to %d, got %d (upgraded=%v)", sceneformat.CurrentVersion, doc.Version, rep1.VersionUpgraded)
	}
	if rep1.CamerasReplaced != 0 {
		t.Errorf("expected 0 cameras replaced on first run, got %d", rep1.CamerasReplaced)
	}
	if err := sceneformat.Validate(doc); err != nil {
		t.Fatalf("Validate after first ApplyCameraRig: %v", err)
	}

	// Verify user_cam, sun and hero are preserved, and only kiln_cam_third_person is current.
	var foundUserCam, foundSun, foundHero, currentCount int
	for _, o := range doc.Layers[0].Objects {
		if o.Camera != nil && o.Camera.Current {
			currentCount++
		}
		switch o.ID {
		case "user_cam":
			foundUserCam++
			if o.Camera.Current {
				t.Errorf("expected user_cam.Current to be false")
			}
		case "sun":
			foundSun++
		case "hero":
			foundHero++
		}
	}
	if foundUserCam != 1 || foundSun != 1 || foundHero != 1 || currentCount != 1 {
		t.Errorf("preservation check failed: userCam=%d sun=%d hero=%d currentCount=%d", foundUserCam, foundSun, foundHero, currentCount)
	}

	// Second call with a different preset replaces kiln_cam_* idempotently.
	rep2, err := ApplyCameraRig(doc, CameraRigOptions{Preset: CameraPresetBossArena})
	if err != nil {
		t.Fatalf("ApplyCameraRig 2: %v", err)
	}
	if rep2.CamerasReplaced != 1 {
		t.Errorf("expected 1 kiln camera replaced on second run, got %d", rep2.CamerasReplaced)
	}
	if err := sceneformat.Validate(doc); err != nil {
		t.Fatalf("Validate after second ApplyCameraRig: %v", err)
	}
}

func TestBuildCameraSceneFromGLBAndDeterminism(t *testing.T) {
	assetsDir := filepath.Join("../..", "..", "examples", "modelview", "assets")
	fsys := os.DirFS(assetsDir)

	doc1, rep1, _, err := BuildCameraScene(fsys, "goggles.glb", "goggles.glb", CameraRigOptions{Preset: CameraPresetIsometric})
	if err != nil {
		t.Fatalf("BuildCameraScene 1: %v", err)
	}
	doc2, rep2, _, err := BuildCameraScene(fsys, "goggles.glb", "goggles.glb", CameraRigOptions{Preset: CameraPresetIsometric})
	if err != nil {
		t.Fatalf("BuildCameraScene 2: %v", err)
	}

	if err := sceneformat.Validate(doc1); err != nil {
		t.Fatalf("Validate built camera scene: %v", err)
	}
	if !reflect.DeepEqual(rep1, rep2) {
		t.Errorf("BuildCameraScene reports differ across identical runs")
	}
	y1, err := sceneformat.Encode(doc1)
	if err != nil {
		t.Fatalf("Encode 1: %v", err)
	}
	y2, err := sceneformat.Encode(doc2)
	if err != nil {
		t.Fatalf("Encode 2: %v", err)
	}
	if string(y1) != string(y2) {
		t.Errorf("encoded YAML is not deterministic")
	}
}

package clitests4

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
)

// TestCamTrackLensAndExportCameras generates a dolly with a focal length and a lens sidecar, exports its camera into .fbx and .usda, and checks the flags each command refuses.
func TestCamTrackLensAndExportCameras(t *testing.T) {
	scenePath := clitest3.WriteShotScene(t)
	dir := filepath.Dir(scenePath)
	cut := filepath.Join(dir, "dolly.cutscene.yaml")
	code, stdout, stderr := clitest1.RunCapture(t, "camtrack", scenePath, "-preset", "dolly", "-focal-mm", "50", "-focus-target", "hero", "-fstop", "2.8", "-duration", "1", "-fps", "4", "-o", cut, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("camtrack: exit %d\n%s\n%s", code, stdout, stderr)
	}
	var ct cliuv.CamTrackResult
	clitest1.DecodeOne(t, stdout, &ct)
	if ct.FocalLength != 50 || ct.Lens != animimport.LensPath(cut) {
		t.Fatalf("camtrack result %+v, want focal length 50 and the lens sidecar", ct)
	}
	yaml, err := os.ReadFile(cut)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(yaml, []byte("focalLength: 50")) || bytes.Contains(yaml, []byte("fov:")) {
		t.Errorf("cutscene keys no 50 mm focalLength or still a fov:\n%s", yaml)
	}
	lens, err := animimport.ReadLens(cut)
	if err != nil || lens["cam"] != (animimport.Lens{FocusTarget: "hero", FStop: 2.8}) {
		t.Fatalf("lens sidecar %v %v", lens, err)
	}

	for _, ext := range []string{"fbx", "usda"} {
		out := filepath.Join(dir, "dolly."+ext)
		code, stdout, stderr := clitest1.RunCapture(t, "export", scenePath, "-anim", cut, "-fps", "4", "-cameras", "-o", out, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("export .%s -cameras: exit %d\n%s\n%s", ext, code, stdout, stderr)
		}
		var res clibakemaps.ExportResult
		clitest1.DecodeOne(t, stdout, &res)
		if !slices.Equal(res.Cameras, []string{"cam"}) {
			t.Errorf(".%s cameras %v, want cam", ext, res.Cameras)
		}
		for _, d := range res.Diagnostics {
			if strings.Contains(d.Message, "cutscene_camera") {
				t.Errorf(".%s: %q, though -cameras writes the camera", ext, d.Message)
			}
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		wants := []string{"FocalLength", "FocusDistance", "FieldOfView", "FilmWidth"}
		if ext == "usda" {
			wants = []string{`def Camera "cam"`, "float fStop = 2.8", "float focalLength.timeSamples", "float focusDistance.timeSamples", "float horizontalAperture = 0.36"}
		}
		for _, w := range wants {
			if !bytes.Contains(data, []byte(w)) {
				t.Errorf(".%s has no %s", ext, w)
			}
		}
		again := filepath.Join(dir, "again."+ext)
		if code, _, _ := clitest1.RunCapture(t, "export", scenePath, "-anim", cut, "-fps", "4", "-cameras", "-o", again); code != clicore.ExitOK {
			t.Fatalf("second export: exit %d", code)
		}
		if data2, _ := os.ReadFile(again); !bytes.Equal(data, data2) {
			t.Errorf(".%s differs between two exports", ext)
		}
	}

	if code, stdout, stderr := clitest1.RunCapture(t, "export", scenePath, "-anim", cut, "-cameras", "-focus-target", "nope", "-o", filepath.Join(dir, "x.fbx")); code != clicore.ExitUsage {
		t.Errorf("-focus-target nope: exit %d, want usage error\n%s\n%s", code, stdout, stderr)
	}
	for _, args := range [][]string{
		{"export", scenePath, "-cameras", "-o", filepath.Join(dir, "x.fbx")},
		{"export", scenePath, "-anim", cut, "-cameras", "-o", filepath.Join(dir, "x.glb")},
		{"export", scenePath, "-anim", cut, "-cameras", "-t", "0.5", "-o", filepath.Join(dir, "x.fbx")},
		{"export", scenePath, "-anim", cut, "-focus-target", "hero", "-o", filepath.Join(dir, "x.fbx")},
		{"camtrack", scenePath, "-fov", "40", "-focal-mm", "50", "-o", filepath.Join(dir, "x.cutscene.yaml")},
		{"camtrack", scenePath, "-focus-target", "nope", "-o", filepath.Join(dir, "x.cutscene.yaml")},
		{"camtrack", scenePath, "-fstop", "-1", "-o", filepath.Join(dir, "x.cutscene.yaml")},
	} {
		if code, _, _ := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want usage error", args, code)
		}
	}
}

// TestExportCamerasWithoutCameraTracks checks that -cameras adds nothing to an export whose cutscene has no camera track: the files are byte for byte those of the export without it.
func TestExportCamerasWithoutCameraTracks(t *testing.T) {
	scenePath, cutPath := clitest3.WriteUSDScene(t)
	dir := filepath.Dir(scenePath)
	for _, ext := range []string{"fbx", "usda"} {
		plain, cams := filepath.Join(dir, "plain."+ext), filepath.Join(dir, "cams."+ext)
		if code, stdout, stderr := clitest1.RunCapture(t, "export", scenePath, "-anim", cutPath, "-fps", "10", "-o", plain); code != clicore.ExitOK {
			t.Fatalf("export: exit %d\n%s\n%s", code, stdout, stderr)
		}
		if code, stdout, stderr := clitest1.RunCapture(t, "export", scenePath, "-anim", cutPath, "-fps", "10", "-cameras", "-o", cams); code != clicore.ExitOK {
			t.Fatalf("export -cameras: exit %d\n%s\n%s", code, stdout, stderr)
		}
		a, _ := os.ReadFile(plain)
		b, _ := os.ReadFile(cams)
		if len(a) == 0 || !bytes.Equal(a, b) {
			t.Errorf(".%s: -cameras without a camera track changes the file", ext)
		}
	}
}

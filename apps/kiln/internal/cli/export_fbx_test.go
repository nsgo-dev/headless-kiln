package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestExportFBXCLI exports the skinned hero with its IK cutscene as a clip to .fbx, and checks the flags an .fbx output takes and refuses.
func TestExportFBXCLI(t *testing.T) {
	dir := writeHero(t)
	scenePath := filepath.Join(dir, "hero.scene.yaml")
	out := filepath.Join(dir, "hero.fbx")
	code, stdout, stderr := runCapture(t, "export", scenePath, "-anim", filepath.Join(dir, "pose.cutscene.yaml"), "-fps", "10", "-o", out, "-json")
	if code != ExitOK {
		t.Fatalf("export: exit %d\n%s\n%s", code, stdout, stderr)
	}
	var res exportResult
	decodeOne(t, stdout, &res)
	if res.Format != "fbx" || res.Triangles == 0 || res.Animations == 0 || !slices.Contains(res.AnimationNames, "pose") {
		t.Fatalf("result %+v, want an fbx with triangles and the pose clip", res)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte("Kaydara FBX Binary  \x00")) || len(data) != res.Bytes {
		t.Errorf("file of %d bytes (JSON says %d) does not start with the binary FBX magic", len(data), res.Bytes)
	}
	for _, want := range []string{"LimbNode", "Cluster", "BindPose", "AnimStack", "pose", "LayerElementSmoothing", "ByPolygon"} {
		if !bytes.Contains(data, []byte(want)) {
			t.Errorf("file has no %s", want)
		}
	}
	for _, d := range res.Diagnostics {
		if strings.Contains(d.Message, "skin") {
			t.Errorf("diagnostic %q: an .fbx keeps the skin", d.Message)
		}
	}

	if code, stdout, stderr := runCapture(t, "export", scenePath, "-unit", "cm", "-o", filepath.Join(dir, "cm.fbx"), "-json"); code != ExitOK {
		t.Errorf("-unit cm: exit %d\n%s\n%s", code, stdout, stderr)
	}
	for mode, want := range map[string]string{"edge": "ByEdge", "off": ""} {
		path := filepath.Join(dir, mode+".fbx")
		if code, stdout, stderr := runCapture(t, "export", scenePath, "-fbx-smoothing", mode, "-o", path, "-json"); code != ExitOK {
			t.Fatalf("-fbx-smoothing %s: exit %d\n%s\n%s", mode, code, stdout, stderr)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if has := bytes.Contains(data, []byte("LayerElementSmoothing")); has != (want != "") || want != "" && !bytes.Contains(data, []byte(want)) {
			t.Errorf("-fbx-smoothing %s: smoothing written %v, want %q", mode, has, want)
		}
	}
	for _, args := range [][]string{{"-up", "z"}, {"-max-texture", "64"}, {"-fbx-smoothing", "groups"}} {
		full := append([]string{"export", scenePath, "-o", filepath.Join(dir, "bad.fbx")}, args...)
		if code, _, _ := runCapture(t, full...); code != ExitUsage {
			t.Errorf("%v: exit %d, want usage error", args, code)
		}
	}
}

package clitest4

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
)

// rigModel rigs the model at path with kiln rig and its extra flags into dir, and returns the output's path and the JSON report.
func RigModel(t *testing.T, dir, path string, flags ...string) (string, clitintmask.RigResult) {
	t.Helper()
	out := filepath.Join(dir, strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))+"-rigged.glb")
	args := append([]string{"rig", path, "-o", out, "-json"}, flags...)
	code, st, stderr := clitest1.RunCapture(t, args...)
	var rr clitintmask.RigResult
	clitest1.DecodeOne(t, st, &rr)
	if code != clicore.ExitOK {
		t.Fatalf("rig: exit %d\n%s\n%s", code, st, stderr)
	}
	return out, rr
}

// checkInScene runs kiln check on a scene holding the model at path, which runs the skin checks a bare model file does not get, and returns its findings.
func CheckInScene(t *testing.T, path string) []diag.Diagnostic {
	t.Helper()
	sc := clitest1.WriteTestFile(t, path+".scene.yaml", fmt.Sprintf("version: 4\nname: check\nlayers:\n  - name: main\n    objects:\n      - id: cam\n        \"y\": 1\n        posZ: 4\n        camera:\n          current: true\n      - id: sun\n        \"y\": 3\n        rotX: -0.9\n        light:\n          kind: directional\n      - id: m\n        model: %q\n", filepath.Base(path)))
	_, st, _ := clitest1.RunCapture(t, "check", sc, "-json")
	var r clicore.JSONResult
	clitest1.DecodeOne(t, st, &r)
	return r.Diagnostics
}

func PlainToonRigSource(t *testing.T, dir string) string {
	t.Helper()
	return ToonRigSource(t, dir, scenefbx.ToonLook{Part: "skin", Toon: scenefbx.ToonBands{Bands: 3}})
}

// toonRigSource writes rigHuman to dir with one material, skin, carrying look.
func ToonRigSource(t *testing.T, dir string, look scenefbx.ToonLook) string {
	t.Helper()
	sc := clitest2.LoadRestScene(t, clitest2.RigHuman)
	for _, d := range sc.Built.Drawables {
		for i := range d.Parts {
			d.Parts[i].Material.Name = "skin"
		}
	}
	data, err := sceneexportglb.EncodeGLBFull(sc.Built, nil)
	if err != nil {
		t.Fatal(err)
	}
	data, err = scenefbx.WriteGLBToon(data, map[string]scenefbx.ToonLook{"skin": look})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "plain.glb")
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

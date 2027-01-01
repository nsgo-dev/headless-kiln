package clitests15

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneautorig"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/skills"
)

// TestRigGarment takes the skill's badger from its sculpt to a walk with no landmark or binding: its waistcoat is one solid that follows the trunk, and nothing of it leaves the body.
func TestRigGarment(t *testing.T) {
	text, err := fs.ReadFile(skills.Kiln(), "recipes/character/badger.sculpt.yaml")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	src, model, rigged := filepath.Join(dir, "badger.sculpt.yaml"), filepath.Join(dir, "badger.glb"), filepath.Join(dir, "rigged.glb")
	if err := os.WriteFile(src, regexp.MustCompile(`\bresolution: \d+`).ReplaceAll(text, []byte("resolution: 128")), 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) string {
		t.Helper()
		code, stdout, stderr := clitest1.RunCapture(t, args...)
		if code != clicore.ExitOK {
			t.Fatalf("kiln %s: exit %d\n%s%s", strings.Join(args, " "), code, stdout, stderr)
		}
		return stdout
	}
	run("sculpt", src, "-o", model, "-color-texture", "512")
	var rep sceneautorig.AutoRigReport
	if err := json.Unmarshal([]byte(run("rig", model, "-o", rigged, "-json")), &rep); err != nil {
		t.Fatal(err)
	}
	vests := 0
	for _, p := range rep.Pieces {
		if !strings.Contains(p.Name, "garments") {
			continue
		}
		vests++
		for _, b := range p.Bones {
			if slices.Contains([]string{"LeftUpperArm", "RightUpperArm", "LeftLowerArm", "RightLowerArm", "Head"}, b) {
				t.Errorf("the waistcoat follows %v", p.Bones)
			}
		}
	}
	if vests != 1 {
		t.Errorf("the waistcoat is %d solids: %+v", vests, rep.Pieces)
	}
	run("clip", "idle,walk", rigged, "-o", rigged, "-in-place")
	var check struct {
		Issues []struct{ Severity, Code, Message string }
	}
	if err := json.Unmarshal([]byte(run("rigcheck", rigged, "-json")), &check); err != nil {
		t.Fatal(err)
	}
	for _, is := range check.Issues {
		if is.Severity == "error" {
			t.Errorf("rigcheck after the walk: %s: %s", is.Code, is.Message)
		}
	}
}

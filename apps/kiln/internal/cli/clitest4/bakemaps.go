package clitest4

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// writeAnimatedRigGLB exports the envelope-skinned scene of writeSkinnedPBRScene with a clip that bends its tip joint, as a glTF-skinned, animated dir/rig.glb.
func WriteAnimatedRigGLB(t *testing.T, dir string) string {
	t.Helper()
	src := filepath.Join(dir, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	scenePath := WriteSkinnedPBRScene(t, src)
	files := map[string]string{
		"bend.cutscene.yaml":  "version: 2\nkind: timeline\nscene: skinned.scene.yaml\nlength: 1s\ntracks:\n  - id: bend\n    kind: animation\n    target: j_tip\n    clips:\n      - {start: 0s, duration: 1s, animation: bend.animation.yaml}\n",
		"bend.animation.yaml": "type: animation\nversion: 1\nlength: 1\ntracks:\n  - property: rotZ\n    keys: [{time: 0, value: 0}, {time: 1, value: 0.8}]\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(src, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	glb := filepath.Join(dir, "rig.glb")
	if code, stdout, stderr := clitest1.RunCapture(t, "export", scenePath, "-anim", "bend="+filepath.Join(src, "bend.cutscene.yaml"), "-o", glb, "-json"); code != clicore.ExitOK {
		t.Fatalf("export rig: exit %d\n%s\n%s", code, stdout, stderr)
	}
	return glb
}

package clitest4

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
)

// writeRigGLB exports the envelope-skinned scene of TestSkinnedAndPBRGLBExportCLI to dir/rig.glb: a glTF skin whose joints are the nodes j_root, j_mid and j_tip, chained 0.5 m apart up from y = 0.1.
func writeRigGLB(t *testing.T, dir string) string {
	t.Helper()
	src := filepath.Join(dir, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	glb := filepath.Join(dir, "rig.glb")
	if code, stdout, stderr := clitest1.RunCapture(t, "export", WriteSkinnedPBRScene(t, src), "-o", glb, "-json"); code != clicore.ExitOK {
		t.Fatalf("export rig: exit %d\n%s\n%s", code, stdout, stderr)
	}
	return glb
}

func WriteHero(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeRigGLB(t, dir)
	files := map[string]string{
		"hero.scene.yaml":       clitest2.HeroScene,
		"pose.cutscene.yaml":    clitest2.HeroCutscene,
		"wiggle.animation.yaml": "type: animation\nversion: 1\nlength: 1\ntracks:\n  - property: rotZ\n    keys: [{time: 0, value: 0}, {time: 1, value: 0.3}]\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

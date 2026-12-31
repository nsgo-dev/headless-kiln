package clitests7

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// TestGenMeshTextureHint checks that only a model without images of its own is said to have flat colours.
func TestGenMeshTextureHint(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want bool
	}{{[]string{"tree"}, false}, {[]string{"tree", "-plain"}, true}} {
		args := append(append([]string{"gen", "mesh"}, tc.args...), "-o", filepath.Join(t.TempDir(), "x.glb"))
		code, _, stderr := clitest1.RunCapture(t, args...)
		if code != clicore.ExitOK {
			t.Fatalf("%v: %d %s", args, code, stderr)
		}
		if got := strings.Contains(stderr, "kiln texture -auto"); got != tc.want {
			t.Errorf("kiln %s: texture hint %v, want %v", strings.Join(args[:len(args)-1], " "), got, tc.want)
		}
	}
}

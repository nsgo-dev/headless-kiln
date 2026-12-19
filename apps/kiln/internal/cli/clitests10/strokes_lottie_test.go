package clitests10

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
)

func TestStrokesLottie(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "fx", "slash.json")
	code, stdout, stderr := clitest1.RunApp(t, nil, "strokes", "-preset", "slash", "-seed", "2", "-lottie", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d: %s %s", code, stderr, stdout)
	}
	var doc clitintmask.StrokesResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	// The slash's glow layer carries a changing noise modifier, which Lottie cannot express.
	if doc.Lottie != out || doc.LottieLayers == 0 || len(doc.LottieNotes) != 1 || !strings.Contains(doc.LottieNotes[0], `"glow"`) {
		t.Fatalf("result %+v", doc)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var anim struct {
		V      string            `json:"v"`
		FR     float64           `json:"fr"`
		OP     float64           `json:"op"`
		W      int               `json:"w"`
		Layers []json.RawMessage `json:"layers"`
	}
	if err := json.Unmarshal(raw, &anim); err != nil {
		t.Fatal(err)
	}
	if anim.V == "" || anim.FR != float64(doc.FPS) || anim.OP != float64(doc.Frames) || anim.W != 256 || len(anim.Layers) != doc.LottieLayers {
		t.Errorf("lottie v %q fr %v with %d layers; result %+v", anim.V, anim.FR, len(anim.Layers), doc)
	}
	if code, _, _ := clitest1.RunApp(t, nil, "strokes", "-preset", "slash", "-lottie", filepath.Join(dir, "slash.png")); code != clicore.ExitUsage {
		t.Errorf("-lottie with a .png name exits %d, want a usage error", code)
	}
}

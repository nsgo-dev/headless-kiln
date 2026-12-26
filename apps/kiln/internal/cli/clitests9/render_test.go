package clitests9

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
)

func TestRenderJSONPosed(t *testing.T) {
	code, doc := clitest4.RenderJSON(t, "-anim", clitest1.SpinAnim, "-t", "0.2")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d: %+v", code, doc)
	}
	if !doc.OK || doc.Command != "render" || doc.Version != 1 || doc.Diagnostics == nil || doc.Error != "" {
		t.Errorf("document = %+v", doc)
	}
	if doc.Scene != clitest1.SpinScene || doc.Anim != clitest1.SpinAnim || doc.T != 0.2 || doc.Frame != 0 || doc.Width != 32 || doc.Height != 18 || doc.SS != 1 || doc.GOARCH != runtime.GOARCH {
		t.Errorf("document = %+v", doc)
	}
	if doc.Render == nil || doc.Render.VisibleItems == 0 || doc.Render.Triangles == 0 || doc.MS < 0 {
		t.Errorf("render stats = %+v, ms %d", doc.Render, doc.MS)
	}
	if h := renderanime.PixelHash(clitest1.ReadPNG(t, doc.File)); h != doc.PixelSHA256 || len(h) != 64 {
		t.Errorf("PNG hashes to %s, document says %s", h, doc.PixelSHA256)
	}
}

// TestRenderPoses checks that -t and -frame pose the scene before rendering, and agree with kiln frames.
func TestRenderPoses(t *testing.T) {
	_, still := clitest4.RenderJSON(t)
	_, t0 := clitest4.RenderJSON(t, "-anim", clitest1.SpinAnim, "-t", "0")
	_, half := clitest4.RenderJSON(t, "-anim", clitest1.SpinAnim, "-t", "0.2")
	_, f2 := clitest4.RenderJSON(t, "-anim", clitest1.SpinAnim, "-frame", "2")
	if still.PixelSHA256 != t0.PixelSHA256 {
		t.Error("the pose at t=0 differs from the scene at rest")
	}
	if half.PixelSHA256 == t0.PixelSHA256 {
		t.Error("-t 0.2 rendered the rest pose")
	}
	if f2.Frame != 2 || math.Abs(f2.T-1.0/12) > 1e-9 || f2.CameraTrack != "" {
		t.Errorf("-frame 2: frame %d t %v", f2.Frame, f2.T)
	}
	_, m := clitest3.RenderFrames(t, "-only", "2", "-sheet=false")
	if got := clitest1.Hashes(m)[2]; got != f2.PixelSHA256 {
		t.Errorf("render -frame 2 hash %s, frames gives %s", f2.PixelSHA256, got)
	}
}

func TestRenderSSAndSize(t *testing.T) {
	code, doc := clitest4.RenderJSON(t, "-ss", "2", "-size", "20x10")
	if code != clicore.ExitOK || doc.Width != 20 || doc.Height != 10 || doc.SS != 2 {
		t.Fatalf("exit %d, document %+v", code, doc)
	}
	if b := clitest1.ReadPNG(t, doc.File).Bounds(); b.Dx() != 20 || b.Dy() != 10 {
		t.Errorf("PNG is %v, want 20x10", b)
	}
}

func TestRenderEmpty(t *testing.T) {
	code, doc := clitest4.RenderJSON(t, "-camera", "cam_up")
	if code != clicore.ExitFailed || doc.OK {
		t.Fatalf("exit %d, ok %v", code, doc.OK)
	}
	i := slices.IndexFunc(doc.Diagnostics, func(d diag.Diagnostic) bool { return d.Code == diag.CodeEmptyRender })
	if i < 0 || doc.Diagnostics[i].Severity != diag.Error || doc.Diagnostics[i].Frames != nil || doc.Diagnostics[i].File != clitest1.SpinScene {
		t.Fatalf("diagnostics = %+v", doc.Diagnostics)
	}
	if doc.File == "" || doc.Render == nil || doc.Render.VisibleItems != 0 || doc.Render.TotalItems == 0 {
		t.Errorf("document = %+v", doc)
	}
}

func TestRenderInputErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
		code string
	}{
		{"unknown camera", []string{"-camera", "nope"}, diag.CodeCameraUnknown},
		{"anim node missing", []string{"-anim", clitest1.BadAnim}, diag.CodeAnimNodeMissing},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, doc := clitest4.RenderJSON(t, tt.args...)
			if code != clicore.ExitFailed || doc.OK || doc.File != "" || doc.PixelSHA256 != "" {
				t.Fatalf("exit %d, document %+v", code, doc)
			}
			if !slices.ContainsFunc(doc.Diagnostics, func(d diag.Diagnostic) bool { return d.Code == tt.code && d.Severity == diag.Error }) {
				t.Errorf("no %s error in %+v", tt.code, doc.Diagnostics)
			}
		})
	}
	code, stdout, stderr := clitest1.RunCapture(t, "render", "testdata/missing.scene.yaml", "-o", filepath.Join(t.TempDir(), "r.png"))
	if code != clicore.ExitFailed || stdout != "" || !strings.HasPrefix(stderr, "kiln render: ") {
		t.Errorf("missing scene: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestRenderUsageErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"no scene", nil, "render takes one scene file, got 0 arguments"},
		{"two scenes", []string{clitest1.SpinScene, clitest1.SpinScene}, "got 2 arguments"},
		{"-t without -anim", []string{clitest1.SpinScene, "-t", "1"}, "-t needs -anim"},
		{"-frame past end", []string{clitest1.SpinScene, "-anim", clitest1.SpinAnim, "-frame", "4"}, "-frame 4 is past the last frame"},
		{"-t and -frame", []string{clitest1.SpinScene, "-anim", clitest1.SpinAnim, "-t", "1", "-frame", "1"}, "mutually exclusive"},
		{"-t past end", []string{clitest1.SpinScene, "-anim", clitest1.SpinAnim, "-t", "0.3"}, "-t 0.3 is past the end of testdata/spin.cutscene.yaml, which is 250ms long"},
		{"-t beyond time.Duration", []string{clitest1.SpinScene, "-anim", clitest1.SpinAnim, "-t", "1e10"}, "-t 1e+10 is past the end of testdata/spin.cutscene.yaml, which is 250ms long"},
		{"-fps without -anim", []string{clitest1.SpinScene, "-fps", "24"}, "-fps"},
		{"-loop without -anim", []string{clitest1.SpinScene, "-loop"}, "-loop"},
		{"bad size", []string{clitest1.SpinScene, "-size", "32x"}, "want N or WxH"},
		{"zero size", []string{clitest1.SpinScene, "-size", "0x18"}, "between 1 and"},
		{"too large with -ss", []string{clitest1.SpinScene, "-size", "4000x10", "-ss", "3"}, "larger than 8192x8192"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "r.png")
			code, stdout, stderr := clitest1.RunCapture(t, append([]string{"render", "-o", out}, tt.args...)...)
			if code != clicore.ExitUsage || stdout != "" || !strings.Contains(stderr, tt.want) {
				t.Errorf("exit %d, stdout %q, stderr:\n%s\nwant exit 2 and %q", code, stdout, stderr, tt.want)
			}
			if clitest1.Exists(out) {
				t.Error("a usage error wrote the PNG")
			}
		})
	}
	if code, _, _ := clitest1.RunCapture(t, "render", "-h"); code != clicore.ExitOK {
		t.Errorf("render -h = exit %d", code)
	}
	if code, _, _ := clitest1.RunCapture(t, "frames", "-h"); code != clicore.ExitOK {
		t.Errorf("frames -h = exit %d", code)
	}
}

func TestRenderDefaultOutput(t *testing.T) {
	scenePath, err := filepath.Abs(clitest1.SpinScene)
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	code, stdout, stderr := clitest1.RunCapture(t, "render", scenePath, "-size", clitest1.TinySize)
	want := filepath.Join("out", "spin.png")
	if code != clicore.ExitOK || stdout != want+"\n" {
		t.Fatalf("exit %d, stdout %q, stderr:\n%s", code, stdout, stderr)
	}
	if !clitest1.Exists(want) {
		t.Errorf("%s was not written", want)
	}
}

func TestSceneBase(t *testing.T) {
	for in, want := range map[string]string{
		"examples/pelican/pelican.scene.yaml": "pelican",
		"a/b.yaml":                            "b",
		"c.yml":                               "c",
		"d.scene.yml":                         "d",
		".scene.yaml":                         ".scene",
		"noext":                               "noext",
		"m/crate.glb":                         "crate",
		"hero.FBX":                            "hero",
		"column.dae":                          "column",
		"set.usdz":                            "set",
	} {
		if got := clicore.SceneBase(in); got != want {
			t.Errorf("sceneBase(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestAssetRoot(t *testing.T) {
	root := t.TempDir()
	nested := filepath.Join(root, "scenes", "town.scene.yaml")
	if err := os.MkdirAll(filepath.Dir(nested), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(filepath.Join(root, "materials"), os.DirFS("testdata/materials")); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(clitest1.SpinScene)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(nested, data, 0644); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := clitest1.RunCapture(t, "check", nested); code == clicore.ExitOK {
		t.Fatal("default lookup escaped the scene directory")
	}
	for _, cmd := range []string{"inspect", "check"} {
		if code, stdout, stderr := clitest1.RunCapture(t, cmd, nested, "-asset-root", root); code != clicore.ExitOK {
			t.Fatalf("%s: %d %s %s", cmd, code, stdout, stderr)
		}
	}
	var original []byte
	for i, path := range []string{clitest1.SpinScene, nested} {
		out := filepath.Join(root, filepath.Base(path)+".png")
		args := []string{"render", path, "-fast", "-size", clitest1.TinySize, "-o", out}
		if i == 1 {
			args = append(args, "-asset-root", root)
		}
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
			t.Fatalf("render: %d %s", code, stderr)
		}
		png, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		if i == 1 && !bytes.Equal(original, png) {
			t.Fatal("nested scene materials differ")
		}
		original = png
	}
	for bad, want := range map[string]int{nested: clicore.ExitUsage, filepath.Join(root, "missing"): clicore.ExitFailed, filepath.Join(root, "materials"): clicore.ExitUsage} {
		if code, _, stderr := clitest1.RunCapture(t, "inspect", nested, "-asset-root", bad); code != want || !strings.Contains(stderr, "-asset-root") {
			t.Fatalf("invalid root: %d %s", code, stderr)
		}
	}
}

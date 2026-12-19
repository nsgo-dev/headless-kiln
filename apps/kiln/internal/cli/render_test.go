package cli

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderanime"
)

// renderJSON runs kiln render -json on the fixture with extra flags into a new file and returns the exit code and the document.
func renderJSON(t *testing.T, extra ...string) (int, renderResult) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "r.png")
	args := append([]string{"render", spinScene, "-size", tinySize, "-o", out, "-json"}, extra...)
	code, stdout, stderr := runCapture(t, args...)
	var doc renderResult
	decodeOne(t, stdout, &doc)
	if code == ExitUsage {
		t.Fatalf("kiln %s: usage error; stderr:\n%s", strings.Join(args, " "), stderr)
	}
	return code, doc
}

func TestRenderJSONPosed(t *testing.T) {
	code, doc := renderJSON(t, "-anim", spinAnim, "-t", "0.2")
	if code != ExitOK {
		t.Fatalf("exit %d: %+v", code, doc)
	}
	if !doc.OK || doc.Command != "render" || doc.Version != 1 || doc.Diagnostics == nil || doc.Error != "" {
		t.Errorf("document = %+v", doc)
	}
	if doc.Scene != spinScene || doc.Anim != spinAnim || doc.T != 0.2 || doc.Frame != 0 || doc.Width != 32 || doc.Height != 18 || doc.SS != 1 || doc.GOARCH != runtime.GOARCH {
		t.Errorf("document = %+v", doc)
	}
	if doc.Render == nil || doc.Render.VisibleItems == 0 || doc.Render.Triangles == 0 || doc.MS < 0 {
		t.Errorf("render stats = %+v, ms %d", doc.Render, doc.MS)
	}
	if h := renderanime.PixelHash(readPNG(t, doc.File)); h != doc.PixelSHA256 || len(h) != 64 {
		t.Errorf("PNG hashes to %s, document says %s", h, doc.PixelSHA256)
	}
}

// TestRenderPoses checks that -t and -frame pose the scene before rendering, and agree with kiln frames.
func TestRenderPoses(t *testing.T) {
	_, still := renderJSON(t)
	_, t0 := renderJSON(t, "-anim", spinAnim, "-t", "0")
	_, half := renderJSON(t, "-anim", spinAnim, "-t", "0.2")
	_, f2 := renderJSON(t, "-anim", spinAnim, "-frame", "2")
	if still.PixelSHA256 != t0.PixelSHA256 {
		t.Error("the pose at t=0 differs from the scene at rest")
	}
	if half.PixelSHA256 == t0.PixelSHA256 {
		t.Error("-t 0.2 rendered the rest pose")
	}
	if f2.Frame != 2 || math.Abs(f2.T-1.0/12) > 1e-9 || f2.CameraTrack != "" {
		t.Errorf("-frame 2: frame %d t %v", f2.Frame, f2.T)
	}
	_, m := renderFrames(t, "-only", "2", "-sheet=false")
	if got := hashes(m)[2]; got != f2.PixelSHA256 {
		t.Errorf("render -frame 2 hash %s, frames gives %s", f2.PixelSHA256, got)
	}
}

func TestRenderSSAndSize(t *testing.T) {
	code, doc := renderJSON(t, "-ss", "2", "-size", "20x10")
	if code != ExitOK || doc.Width != 20 || doc.Height != 10 || doc.SS != 2 {
		t.Fatalf("exit %d, document %+v", code, doc)
	}
	if b := readPNG(t, doc.File).Bounds(); b.Dx() != 20 || b.Dy() != 10 {
		t.Errorf("PNG is %v, want 20x10", b)
	}
}

func TestRenderEmpty(t *testing.T) {
	code, doc := renderJSON(t, "-camera", "cam_up")
	if code != ExitFailed || doc.OK {
		t.Fatalf("exit %d, ok %v", code, doc.OK)
	}
	i := slices.IndexFunc(doc.Diagnostics, func(d diag.Diagnostic) bool { return d.Code == diag.CodeEmptyRender })
	if i < 0 || doc.Diagnostics[i].Severity != diag.Error || doc.Diagnostics[i].Frames != nil || doc.Diagnostics[i].File != spinScene {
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
		{"anim node missing", []string{"-anim", badAnim}, diag.CodeAnimNodeMissing},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, doc := renderJSON(t, tt.args...)
			if code != ExitFailed || doc.OK || doc.File != "" || doc.PixelSHA256 != "" {
				t.Fatalf("exit %d, document %+v", code, doc)
			}
			if !slices.ContainsFunc(doc.Diagnostics, func(d diag.Diagnostic) bool { return d.Code == tt.code && d.Severity == diag.Error }) {
				t.Errorf("no %s error in %+v", tt.code, doc.Diagnostics)
			}
		})
	}
	code, stdout, stderr := runCapture(t, "render", "testdata/missing.scene.yaml", "-o", filepath.Join(t.TempDir(), "r.png"))
	if code != ExitFailed || stdout != "" || !strings.HasPrefix(stderr, "kiln render: ") {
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
		{"two scenes", []string{spinScene, spinScene}, "got 2 arguments"},
		{"-t without -anim", []string{spinScene, "-t", "1"}, "-t needs -anim"},
		{"-frame past end", []string{spinScene, "-anim", spinAnim, "-frame", "4"}, "-frame 4 is past the last frame"},
		{"-t and -frame", []string{spinScene, "-anim", spinAnim, "-t", "1", "-frame", "1"}, "mutually exclusive"},
		{"-t past end", []string{spinScene, "-anim", spinAnim, "-t", "0.3"}, "-t 0.3 is past the end of testdata/spin.cutscene.yaml, which is 250ms long"},
		{"-t beyond time.Duration", []string{spinScene, "-anim", spinAnim, "-t", "1e10"}, "-t 1e+10 is past the end of testdata/spin.cutscene.yaml, which is 250ms long"},
		{"-fps without -anim", []string{spinScene, "-fps", "24"}, "-fps"},
		{"-loop without -anim", []string{spinScene, "-loop"}, "-loop"},
		{"bad size", []string{spinScene, "-size", "32"}, "want WxH"},
		{"zero size", []string{spinScene, "-size", "0x18"}, "between 1 and"},
		{"too large with -ss", []string{spinScene, "-size", "4000x10", "-ss", "3"}, "larger than 8192x8192"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "r.png")
			code, stdout, stderr := runCapture(t, append([]string{"render", "-o", out}, tt.args...)...)
			if code != ExitUsage || stdout != "" || !strings.Contains(stderr, tt.want) {
				t.Errorf("exit %d, stdout %q, stderr:\n%s\nwant exit 2 and %q", code, stdout, stderr, tt.want)
			}
			if exists(out) {
				t.Error("a usage error wrote the PNG")
			}
		})
	}
	if code, _, _ := runCapture(t, "render", "-h"); code != ExitOK {
		t.Errorf("render -h = exit %d", code)
	}
	if code, _, _ := runCapture(t, "frames", "-h"); code != ExitOK {
		t.Errorf("frames -h = exit %d", code)
	}
}

func TestRenderDefaultOutput(t *testing.T) {
	scenePath, err := filepath.Abs(spinScene)
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	code, stdout, stderr := runCapture(t, "render", scenePath, "-size", tinySize)
	want := filepath.Join("out", "spin.png")
	if code != ExitOK || stdout != want+"\n" {
		t.Fatalf("exit %d, stdout %q, stderr:\n%s", code, stdout, stderr)
	}
	if !exists(want) {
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
	} {
		if got := sceneBase(in); got != want {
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
	data, err := os.ReadFile(spinScene)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(nested, data, 0644); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := runCapture(t, "check", nested); code == ExitOK {
		t.Fatal("default lookup escaped the scene directory")
	}
	for _, cmd := range []string{"inspect", "check"} {
		if code, stdout, stderr := runCapture(t, cmd, nested, "-asset-root", root); code != ExitOK {
			t.Fatalf("%s: %d %s %s", cmd, code, stdout, stderr)
		}
	}
	var original []byte
	for i, path := range []string{spinScene, nested} {
		out := filepath.Join(root, filepath.Base(path)+".png")
		args := []string{"render", path, "-fast", "-size", tinySize, "-o", out}
		if i == 1 {
			args = append(args, "-asset-root", root)
		}
		if code, _, stderr := runCapture(t, args...); code != ExitOK {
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
	for _, bad := range []string{nested, filepath.Join(root, "missing"), filepath.Join(root, "materials")} {
		if code, _, stderr := runCapture(t, "inspect", nested, "-asset-root", bad); code != ExitUsage || !strings.Contains(stderr, "-asset-root") {
			t.Fatalf("invalid root: %d %s", code, stderr)
		}
	}
}

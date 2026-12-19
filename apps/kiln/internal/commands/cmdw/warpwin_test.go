package cmdw

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animwarp"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animwarp/animwarptest"
)

func runWarpwin(t *testing.T, want int, args ...string) (warpwinResult, string) {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := Run(append([]string{"warpwin"}, append(args, "-json")...), bytes.NewReader(nil), &out, &errBuf)
	if code != want {
		t.Fatalf("warpwin %v exited %d, want %d: %s %s", args, code, want, errBuf.String(), out.String())
	}
	var doc warpwinResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v\n%s", err, out.String())
	}
	return doc, errBuf.String()
}

func TestWarpwinEndToEnd(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "vault.glb")
	if err := os.WriteFile(in, animwarptest.GLB(animwarptest.Vault()), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "vault_warp.glb")
	side := filepath.Join(dir, "vault.warp.json")
	plot := filepath.Join(dir, "vault.png")
	doc, _ := runWarpwin(t, ExitOK, in, "-auto", "contact", "-window", "landing:57f:84f:translation", "-effector", "LeftFoot",
		"-o", out, "-sidecar", side, "-engine", "unity,unreal", "-plot", plot, "-target", "contact:-0.5,1,2.8", "-target", "contact:0.4,1,1.5,20")
	if !doc.OK || len(doc.Clips) != 1 {
		t.Fatalf("%+v", doc)
	}
	ws := doc.Clips[0].Windows
	if len(ws) != 2 || ws[0].Target != "contact" || ws[0].Source != animwarp.SourceContact || ws[1].Target != "landing" || ws[1].Start != 0.95 || ws[1].End != 1.4 {
		t.Fatalf("windows %+v", ws)
	}
	if strings.Join(ws[1].Warp, ",") != "xy,z" || strings.Join(ws[1].Effectors, ",") != "LeftFoot" {
		t.Errorf("landing %+v", ws[1])
	}
	wantFiles := []string{out, side, filepath.Join(dir, "vault.warp.unity.json"), filepath.Join(dir, "vault.warp.unreal.json"), plot}
	for _, f := range wantFiles {
		if _, err := os.Stat(f); err != nil {
			t.Error(err)
		}
	}
	if strings.Join(doc.Engine, ",") != strings.Join(wantFiles[2:4], ",") {
		t.Errorf("engine files %v", doc.Engine)
	}
	f, err := os.Open(plot)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(f)
	f.Close()
	if err != nil || img.Bounds().Dx() != 1280 || img.Bounds().Dy() != 720 {
		t.Fatalf("plot %v %v", img.Bounds(), err)
	}
	raw, err := os.ReadFile(side)
	if err != nil {
		t.Fatal(err)
	}
	sc, err := animwarp.DecodeSidecar(raw)
	if err != nil || sc.Model != "vault_warp.glb" || len(sc.Clips) != 1 || len(sc.Clips[0].Windows) != 2 {
		t.Fatalf("sidecar %+v %v", sc, err)
	}

	// The written file lists the same windows from its extras.
	listed, _ := runWarpwin(t, ExitOK, out)
	if got, _ := json.Marshal(listed.Clips[0].Windows); string(got) != string(mustJSON(t, ws)) {
		t.Errorf("listed windows\n%s\nwant\n%s", got, mustJSON(t, ws))
	}
	// The input has none.
	if plain, _ := runWarpwin(t, ExitOK, in); len(plain.Clips[0].Windows) != 0 {
		t.Errorf("input lists %+v", plain.Clips[0].Windows)
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestWarpwinErrors(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "lunge.glb")
	if err := os.WriteFile(in, animwarptest.GLB(animwarptest.Lunge()), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"-window", "a:0:2"}, ExitFailed, "outside the clip"},
		{[]string{"-window", "a:0:0.8:rotation", "-window", "b:0.5:1:both"}, ExitFailed, "overlap and both warp yaw"},
		{[]string{"-auto", "contact", "-effectors", "RightHand"}, ExitFailed, "found no windows"},
		{[]string{"-window", "a:0:1:twist"}, ExitUsage, "unknown warp mode"},
		{[]string{"-auto", "jump"}, ExitUsage, "-auto must be contact or lunge"},
		{[]string{"-engine", "unity"}, ExitUsage, "beside -sidecar or -o"},
		{[]string{"-o", filepath.Join(dir, "x.glb")}, ExitUsage, "give -window or -auto"},
		{[]string{"-clip", "walk", "-auto", "lunge"}, ExitFailed, `clip "walk" not found`},
	} {
		doc, stderr := runWarpwin(t, tc.code, append([]string{in}, tc.args...)...)
		if doc.OK || !strings.Contains(doc.Error+stderr, tc.want) {
			t.Errorf("%v: error %q stderr %q, want %q", tc.args, doc.Error, stderr, tc.want)
		}
	}
	doc, _ := runWarpwin(t, ExitOK, in, "-auto", "lunge", "-effector", "RightHand")
	if w := doc.Clips[0].Windows; len(w) != 1 || w[0].Target != "lunge" || w[0].TargetOffset[1] < 1.29 {
		t.Errorf("lunge %+v", w)
	}
}

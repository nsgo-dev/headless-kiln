package clitests11

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

// sunAtArgs are the angles -sun-at must resolve to, as explicit -sun-elevation and -sun-azimuth flags.
func sunAtArgs(t *testing.T, at string, lat, lon float64) []string {
	t.Helper()
	tm, err := time.Parse(time.RFC3339, at)
	if err != nil {
		t.Fatal(err)
	}
	pos, err := scenelighting.SunPosition(tm, lat, lon)
	if err != nil {
		t.Fatal(err)
	}
	f := func(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }
	return []string{"-sun-elevation", f(pos.ElevationDeg), "-sun-azimuth", f(climesh.NishitaAzimuth(pos.AzimuthDeg))}
}

// TestSkySunAt checks kiln sky -sun-at draws the same sky as the angles it resolves to, and puts a Tokyo morning sun in the east and its noon sun in the south.
func TestSkySunAt(t *testing.T) {
	dir := t.TempDir()
	sky := func(name string, extra ...string) cliuv.SkyResult {
		t.Helper()
		args := append([]string{"sky", "-size", "32x16", "-o", filepath.Join(dir, name+".hdr"), "-json"}, extra...)
		code, stdout, stderr := clitest1.RunCapture(t, args...)
		if code != clicore.ExitOK {
			t.Fatalf("kiln %v: exit %d: %s", args, code, stderr)
		}
		var doc cliuv.SkyResult
		if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
			t.Fatal(err)
		}
		return doc
	}
	const morning = "2026-06-21T08:00:00+09:00"
	placed := sky("placed", "-sun-at", "2026-06-21T08:00+09:00", "-geo", "35.68,139.69")
	explicit := sky("explicit", sunAtArgs(t, morning, 35.68, 139.69)...)
	if placed.PixelHash != explicit.PixelHash || placed.SunDirection != explicit.SunDirection {
		t.Fatalf("-sun-at sky %s sun %v, explicit angles %s sun %v", placed.PixelHash, placed.SunDirection, explicit.PixelHash, explicit.SunDirection)
	}
	if d := placed.SunDirection; d[0] <= 0.5 || d[1] <= 0 {
		t.Errorf("Tokyo morning sun direction %v, want up and toward +X (east)", d)
	}
	if d := sky("noon", "-sun-at", "2026-06-21T03:00:00Z", "-geo", "35.68,139.69").SunDirection; d[2] <= 0 || d[1] < 0.9 {
		t.Errorf("Tokyo noon sun direction %v, want high and toward +Z (south)", d)
	}

	for _, args := range [][]string{
		{"-sun-at", "2026-06-21T23:00+09:00", "-geo", "35.68,139.69"},
		{"-sun-at", "2026-06-21T08:00", "-geo", "35.68,139.69"},
		{"-sun-at", "2026-06-21T08:00+09:00"},
		{"-geo", "35.68,139.69"},
		{"-sun-at", "2026-06-21T08:00+09:00", "-geo", "35.68"},
		{"-sun-at", "2026-06-21T08:00+09:00", "-geo", "95,0"},
		{"-sun-at", "2026-06-21T08:00+09:00", "-geo", "35.68,139.69", "-sun-elevation", "30"},
		{"-sun-at", "2026-06-21T08:00+09:00", "-geo", "35.68,139.69", "-sun-azimuth", "30"},
	} {
		full := append([]string{"sky", "-o", filepath.Join(dir, "bad.hdr")}, args...)
		if code, _, _ := clitest1.RunCapture(t, full...); code != clicore.ExitUsage {
			t.Errorf("kiln %v exited %d, want %d", full, code, clicore.ExitUsage)
		}
	}
}

// TestRenderSunAt checks render -sky nishita -sun-at lights a scene exactly as the resolved angles do, against a small golden, and that it needs the Nishita sky.
func TestRenderSunAt(t *testing.T) {
	dir := t.TempDir()
	scenePath := filepath.Join(dir, "room.scene.yaml")
	if err := os.WriteFile(scenePath, []byte(clitest1.BakeRoomScene), 0o644); err != nil {
		t.Fatal(err)
	}
	render := func(name string, extra ...string) string {
		t.Helper()
		out := filepath.Join(dir, name+".png")
		args := append([]string{"render", scenePath, "-device", "cpu", "-size", "64x36", "-sky", "nishita", "-o", out}, extra...)
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
			t.Fatalf("kiln %v: exit %d: %s", args, code, stderr)
		}
		return out
	}
	const evening = "2026-06-21T18:00:00+02:00"
	placed := render("placed", "-sun-at", evening, "-geo", "48.86,2.35")
	explicit := render("explicit", sunAtArgs(t, evening, 48.86, 2.35)...)
	img := clitest1.ReadPNG(t, placed)
	if !bytes.Equal(img.Pix, clitest1.ReadPNG(t, explicit).Pix) {
		t.Fatal("-sun-at render differs from the render with its resolved angles")
	}
	if bytes.Equal(img.Pix, clitest1.ReadPNG(t, render("default")).Pix) {
		t.Fatal("-sun-at render matches the default Nishita sun")
	}
	golden := filepath.Join("testdata", "golden", "render-sun-at.png")
	if *clitest1.Update {
		if err := gametest.WritePNG(golden, img); err != nil {
			t.Fatal(err)
		}
	}
	gametest.AssertGoldenTolerant(t, golden, img, clitest1.PixelTolerance)

	if code, _, _ := clitest1.RunCapture(t, "render", scenePath, "-sun-at", evening, "-geo", "48.86,2.35", "-o", filepath.Join(dir, "x.png")); code != clicore.ExitUsage {
		t.Errorf("render -sun-at without -sky exited %d, want %d", code, clicore.ExitUsage)
	}
}

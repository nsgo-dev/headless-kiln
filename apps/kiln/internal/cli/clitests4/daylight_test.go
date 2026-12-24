package clitests4

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/nsgo-game/pkg/gametime"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestDaylightListTextAndJSON(t *testing.T) {
	code, stdout, stderr := clitest1.RunCapture(t, "daylight", "-list")
	if code != clicore.ExitOK {
		t.Fatalf("daylight -list exit %d: %s", code, stderr)
	}
	for _, biome := range []string{"temperate", "desert", "arctic", "tropical", "alien"} {
		if !strings.Contains(stdout, biome) {
			t.Errorf("daylight -list output missing %q:\n%s", biome, stdout)
		}
	}

	code, stdout, stderr = clitest1.RunCapture(t, "daylight", "-list", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("daylight -list -json exit %d: %s", code, stderr)
	}
	var doc clidraw.DaylightListResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("unmarshal daylight -list -json: %v\n%s", err, stdout)
	}
	if !doc.OK || doc.Command != "daylight" || len(doc.Biomes) != 5 {
		t.Errorf("unexpected daylight list json: ok=%v cmd=%q count=%d", doc.OK, doc.Command, len(doc.Biomes))
	}

	code, _, _ = clitest1.RunCapture(t, "daylight", "-list", "extra")
	if code != clicore.ExitUsage {
		t.Errorf("daylight -list with positional arg exited %d, want %d", code, clicore.ExitUsage)
	}
}

func TestDaylightCurveOutputAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "daynight1.json")
	out2 := filepath.Join(dir, "daynight2.json")

	code, stdout, stderr := clitest1.RunCapture(t, "daylight", "-lat", "35", "-day-of-year", "172", "-biome", "temperate", "-steps", "24", "-o", out1, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("daylight curve exit %d: %s", code, stderr)
	}
	var res clidraw.DaylightResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("unmarshal daylight json: %v\n%s", err, stdout)
	}
	if !res.OK || res.Command != "daylight" || res.Output != out1 {
		t.Fatalf("unexpected daylight result: ok=%v cmd=%q out=%q", res.OK, res.Command, res.Output)
	}
	if len(res.DaylightData.Keyframes) != 24 {
		t.Fatalf("expected 24 keyframes, got %d", len(res.DaylightData.Keyframes))
	}

	code, _, stderr = clitest1.RunCapture(t, "daylight", "-lat", "35", "-day-of-year", "172", "-biome", "temperate", "-steps", "24", "-o", out2)
	if code != clicore.ExitOK {
		t.Fatalf("daylight second run exit %d: %s", code, stderr)
	}
	raw1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatal(err)
	}
	raw2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw1) != string(raw2) {
		t.Fatalf("daynight.json output is not deterministic")
	}

	var parsed scenelighting.DaylightCycle
	if err := json.Unmarshal(raw1, &parsed); err != nil {
		t.Fatalf("unmarshal daynight.json: %v", err)
	}
	if parsed.Keyframes[12].SunElevationDeg <= 0 || parsed.Keyframes[0].SunElevationDeg >= 0 {
		t.Errorf("unexpected sun elevations: noon=%v midnight=%v", parsed.Keyframes[12].SunElevationDeg, parsed.Keyframes[0].SunElevationDeg)
	}
	if parsed.Keyframes[0].StarVisibility <= 0.8 || parsed.Keyframes[0].MoonIntensity <= 0 {
		t.Errorf("unexpected midnight state: stars=%v moon=%v", parsed.Keyframes[0].StarVisibility, parsed.Keyframes[0].MoonIntensity)
	}
}

func TestDaylightSceneStampAndMultiHourSnapshots(t *testing.T) {
	dir := t.TempDir()
	pelicanIn := filepath.Join("..", "..", "examples", "pelican", "pelican.scene.yaml")
	goldenOut := filepath.Join(dir, "golden.scene.yaml")

	code, stdout, stderr := clitest1.RunCapture(t, "daylight",
		"-scene-in", pelicanIn,
		"-hour", "17.5",
		"-biome", "desert",
		"-scene-out", goldenOut,
		"-json",
	)
	if code != clicore.ExitOK {
		t.Fatalf("daylight -scene-out exit %d: %s", code, stderr)
	}
	var res clidraw.DaylightResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("unmarshal daylight scene json: %v\n%s", err, stdout)
	}
	if !res.OK || res.SceneReport == nil || res.SceneReport.Phase != scenelighting.PhaseGoldenHour {
		t.Fatalf("expected golden-hour scene report, got %+v", res.SceneReport)
	}

	raw, err := os.ReadFile(goldenOut)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := sceneformat.Parse(raw)
	if err != nil {
		t.Fatalf("parse golden.scene.yaml: %v", err)
	}
	if err := sceneformat.Validate(doc); err != nil {
		t.Fatalf("validate golden.scene.yaml: %v", err)
	}

	// Multi-hour snapshots directory (6 steps -> 0h, 4h, 8h, 12h, 16h, 20h).
	snapsDir := filepath.Join(dir, "snapshots")
	code, stdout, stderr = clitest1.RunCapture(t, "daylight",
		"-scene-in", pelicanIn,
		"-steps", "6",
		"-biome", "arctic",
		"-scenes-dir", snapsDir,
		"-json",
	)
	if code != clicore.ExitOK {
		t.Fatalf("daylight -scenes-dir exit %d: %s", code, stderr)
	}
	var snapRes clidraw.DaylightResult
	if err := json.Unmarshal([]byte(stdout), &snapRes); err != nil {
		t.Fatalf("unmarshal snapshots json: %v\n%s", err, stdout)
	}
	if len(snapRes.Snapshots) != 6 {
		t.Fatalf("expected 6 snapshots, got %d", len(snapRes.Snapshots))
	}
	for _, snap := range snapRes.Snapshots {
		snapRaw, err := os.ReadFile(snap.Output)
		if err != nil {
			t.Fatalf("read snapshot %s: %v", snap.Output, err)
		}
		snapDoc, err := sceneformat.Parse(snapRaw)
		if err != nil {
			t.Fatalf("parse snapshot %s: %v", snap.Output, err)
		}
		if err := sceneformat.Validate(snapDoc); err != nil {
			t.Fatalf("validate snapshot %s: %v", snap.Output, err)
		}
	}
	if _, err := os.Stat(filepath.Join(snapsDir, "tod_00h.scene.yaml")); err != nil {
		t.Errorf("expected tod_00h.scene.yaml: %v", err)
	}
	if _, err := os.Stat(filepath.Join(snapsDir, "tod_12h.scene.yaml")); err != nil {
		t.Errorf("expected tod_12h.scene.yaml: %v", err)
	}
}

func TestDaylightUsageErrors(t *testing.T) {
	cases := [][]string{
		{"daylight", "-biome", "invalid"},
		{"daylight", "-lat", "100"},
		{"daylight", "-day-of-year", "0"},
		{"daylight", "-steps", "0"},
		{"daylight", "-hour", "-1"},
		{"daylight", "-scene-out", "out.scene.yaml"},
		{"daylight", "-scenes-dir", "snaps"},
		{"daylight", "-scene-in", "in.scene.yaml"},
		{"daylight", "-o", "-", "-json"},
		{"daylight", "-format", "unity"},
		{"daylight", "unexpected-arg"},
	}
	for _, args := range cases {
		code, _, _ := clitest1.RunCapture(t, args...)
		if code != clicore.ExitUsage {
			t.Errorf("kiln %v exited %d, want %d", args, code, clicore.ExitUsage)
		}
	}
}

func TestDaylightFormatNSGoWritesGameGradient(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "daynight1.yaml")
	out2 := filepath.Join(dir, "daynight2.yaml")

	code, stdout, stderr := clitest1.RunCapture(t, "daylight", "-format", "nsgo", "-biome", "desert", "-lat", "25", "-o", out1, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("daylight -format nsgo exit %d: %s", code, stderr)
	}
	var res clidraw.DaylightResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("unmarshal daylight json: %v\n%s", err, stdout)
	}
	if !res.OK || res.Format != "nsgo" || res.Output != out1 || res.Gradient == nil {
		t.Fatalf("unexpected daylight result: ok=%v format=%q out=%q gradient=%v", res.OK, res.Format, res.Output, res.Gradient)
	}
	raw1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatal(err)
	}
	dn, err := gametime.ParseDayNight(raw1)
	if err != nil {
		t.Fatalf("NSGo Game refuses the gradient: %v\n%s", err, raw1)
	}
	if len(dn.Stops) != res.Gradient.Stops {
		t.Errorf("gradient has %d stops, report says %d", len(dn.Stops), res.Gradient.Stops)
	}
	g := res.Gradient
	if !g.MaxError.Within(g.Tolerance) {
		t.Errorf("max error %+v over tolerance %+v", g.MaxError, g.Tolerance)
	}
	if dn.Sample(0).SunDirection.Y <= 0 || dn.Sample(12).SunDirection.Y >= 0 {
		t.Errorf("sun rays at midnight %+v and noon %+v, want the sun below the horizon at midnight and above at noon", dn.Sample(0).SunDirection, dn.Sample(12).SunDirection)
	}
	if noon, night := dn.Sample(12), dn.Sample(0); !noon.HasExposure || !noon.HasFogColor || !noon.HasFogDensity || !noon.HasSkyZenith || !noon.HasSkyHorizon || !noon.HasMoon || noon.Exposure <= night.Exposure || noon.SkyZenith == night.SkyZenith || night.MoonIntensity <= noon.MoonIntensity {
		t.Errorf("noon %+v and midnight %+v, want exposure, fog, sky and moon keyed and changing across the day", noon, night)
	}

	code, stdout, stderr = clitest1.RunCapture(t, "daylight", "-format", "nsgo", "-biome", "desert", "-lat", "25", "-o", out2)
	if code != clicore.ExitOK {
		t.Fatalf("daylight -format nsgo second run exit %d: %s", code, stderr)
	}
	if !strings.Contains(stdout, "stops=") || !strings.Contains(stdout, "max error") {
		t.Errorf("text output does not report the fit: %q", stdout)
	}
	raw2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw1) != string(raw2) {
		t.Fatalf("daynight.yaml output is not deterministic")
	}

	code, stdout, stderr = clitest1.RunCapture(t, "daylight", "-format", "nsgo", "-o", "-")
	if code != clicore.ExitOK {
		t.Fatalf("daylight -format nsgo -o - exit %d: %s", code, stderr)
	}
	if _, err := gametime.ParseDayNight([]byte(stdout)); err != nil {
		t.Fatalf("stdout gradient: %v\n%s", err, stdout)
	}
}

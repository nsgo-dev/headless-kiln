package cmdr

import (
	"bytes"
	"encoding/json"
	"errors"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/raceline"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenespline"
	"github.com/nsgo-dev/nsgo-game/pkg/vehicle3d"
)

func runRaceline(t *testing.T, args ...string) (RacelineResult, int, string) {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := Run(append([]string{"raceline"}, append(args, "-json")...), bytes.NewReader(nil), &out, &errBuf)
	var doc RacelineResult
	if code != ExitUsage {
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s\n%s", err, out.String(), errBuf.String())
		}
	}
	return doc, code, errBuf.String()
}

// TestRacelineFromLayoutWritesEveryOutput runs kiln raceline on a kiln gen mesh racetrack layout and reads back each file it writes.
func TestRacelineFromLayoutWritesEveryOutput(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "gp.raceline.json")
	ghost := filepath.Join(dir, "gp.ghost.yaml")
	wps := filepath.Join(dir, "line.json")
	preview := filepath.Join(dir, "gp.png")
	trackFile := filepath.Join(dir, "gp.track.yaml")
	doc, code, stderr := runRaceline(t, "-layout", "gp", "-o", out, "-ghost", ghost, "-interval", "3", "-waypoints", wps, "-track", trackFile, "-preview", preview, "-preview-size", "128")
	if code != ExitOK || !doc.OK {
		t.Fatalf("exit %d: %s %+v", code, stderr, doc)
	}
	if doc.Layout != "gp" || doc.Checkpoints != 8 || !(doc.LapTime > 0) || !(doc.Curvature.Energy < doc.CentrelineCurvature.Energy) {
		t.Fatalf("summary %+v", doc)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	line, err := raceline.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if line.LapTime != doc.LapTime || len(line.Stations) != doc.Stations {
		t.Fatalf("file lap %v with %d stations, summary %v with %d", line.LapTime, len(line.Stations), doc.LapTime, doc.Stations)
	}
	gdata, err := os.ReadFile(ghost)
	if err != nil {
		t.Fatal(err)
	}
	g, err := vehicle3d.ParseGhost(gdata)
	if err != nil {
		t.Fatal(err)
	}
	if g.Interval != 3 || g.Rate != 60 || g.LapSteps != doc.GhostLapSteps || len(g.Frames) != doc.GhostFrames || g.Name != "gp racing line" {
		t.Fatalf("ghost %q rate %d interval %d lap %d frames %d", g.Name, g.Rate, g.Interval, g.LapSteps, len(g.Frames))
	}
	tdata, err := os.ReadFile(trackFile)
	if err != nil {
		t.Fatal(err)
	}
	tr, err := vehicle3d.ParseTrack(tdata)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Track != trackFile || tr.Name != "gp racing line" || len(tr.Checkpoints) != doc.Checkpoints || len(tr.RacingLine) != doc.Stations || tr.Checkpoints[1].Rotation == ([4]float32{}) {
		t.Fatalf("vehicle3d track %q with %d gates and %d waypoints, gate 1 turned %v", tr.Name, len(tr.Checkpoints), len(tr.RacingLine), tr.Checkpoints[1].Rotation)
	}
	wdata, err := os.ReadFile(wps)
	if err != nil {
		t.Fatal(err)
	}
	var file scenespline.TrackWaypointsFile
	if err := json.Unmarshal(wdata, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Waypoints) != doc.Stations || !file.Closed || file.Layout != "gp" {
		t.Fatalf("waypoints %d closed %v layout %q", len(file.Waypoints), file.Closed, file.Layout)
	}
	f, err := os.Open(preview)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != 128 {
		t.Fatalf("preview %v", img.Bounds())
	}

	// The line's own waypoints are a closed track too, each point as wide as the road around it, and driving them again keeps to the same lap.
	again, code, stderr := runRaceline(t, wps, "-o", filepath.Join(dir, "again.json"), "-margin", "0")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if again.LapLength > doc.LapLength*1.01 {
		t.Fatalf("re-solving the line made it longer: %v m from %v m", again.LapLength, doc.LapLength)
	}
}

// TestRacelineFromWaypointsAndCar reads kiln gen mesh racetrack -waypoints and a vehicle3d car, whose limits set the defaults the flags leave.
func TestRacelineFromWaypointsAndCar(t *testing.T) {
	dir := t.TempDir()
	res, err := scenespline.BuildTrack(scenespline.TrackSpec{Layout: "kart"})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(res.Waypoints)
	wps := filepath.Join(dir, "kart.waypoints.json")
	if err := os.WriteFile(wps, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	car := vehicle3d.ReferenceConfig()
	car.EngineForce, car.MaxSpeed = 3600, 25
	cdata, err := vehicle3d.EncodeConfig(car)
	if err != nil {
		t.Fatal(err)
	}
	carPath := filepath.Join(dir, "kart.car.yaml")
	if err := os.WriteFile(carPath, cdata, 0o644); err != nil {
		t.Fatal(err)
	}
	doc, code, stderr := runRaceline(t, wps, "-car", carPath, "-brake", "8", "-o", filepath.Join(dir, "kart.raceline.json"))
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if doc.Limits.Accel != 3 || doc.Limits.MaxSpeed != 25 || doc.Limits.Brake != 8 || doc.Margin != 0.9 || doc.TopSpeed > 25 {
		t.Fatalf("limits %+v margin %v top %v", doc.Limits, doc.Margin, doc.TopSpeed)
	}
	if doc.Input != wps || doc.Car != carPath {
		t.Fatalf("input %q car %q", doc.Input, doc.Car)
	}
}

func TestRacelineNarrowWarns(t *testing.T) {
	dir := t.TempDir()
	doc, code, stderr := runRaceline(t, "-layout", "oval", "-width", "4", "-margin", "2", "-o", filepath.Join(dir, "o.json"))
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Code != diag.CodeRacelineNarrow || doc.Diagnostics[0].Severity != diag.Warning || doc.NarrowStations != doc.Stations {
		t.Fatalf("diagnostics %+v narrow %d of %d", doc.Diagnostics, doc.NarrowStations, doc.Stations)
	}
}

func TestRacelineErrors(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte(`{"closed": false, "waypoints": []}`), 0o644); err != nil {
		t.Fatal(err)
	}
	badCar := filepath.Join(dir, "bad.car.yaml")
	if err := os.WriteFile(badCar, []byte("version: 1\nmass: -1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	o := filepath.Join(dir, "o.json")
	for _, c := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"-o", o}, ExitUsage, "needs a kiln gen mesh racetrack"},
		{[]string{"-layout", "oval"}, ExitUsage, "needs -o"},
		{[]string{"-layout", "oval", bad, "-o", o}, ExitUsage, "not both"},
		{[]string{"-layout", "oval", "-o", filepath.Join(dir, "o.yaml")}, ExitUsage, "-o must end in .json"},
		{[]string{"-layout", "custom", "-o", o}, ExitUsage, "needs -points"},
		{[]string{"-layout", "oval", "-points", "0,0,0;1,0,0;1,0,1", "-o", o}, ExitUsage, "-points is for -layout custom"},
		{[]string{bad, "-width", "8", "-o", o}, ExitUsage, "-width is for -layout"},
		{[]string{"-layout", "oval", "-rate", "30", "-o", o}, ExitUsage, "-rate is for -ghost"},
		{[]string{"-layout", "oval", "-friction", "0", "-o", o}, ExitUsage, "friction"},
		{[]string{"-layout", "oval", "-checkpoints", "1", "-o", o}, ExitUsage, "checkpoints"},
		{[]string{"-layout", "oval", "-o", o, "-waypoints", o}, ExitUsage, "would overwrite the -o raceline"},
		{[]string{bad, "-o", o, "-waypoints", bad}, ExitUsage, "would overwrite the waypoints file"},
		{[]string{"-layout", "oval", "-o", o, "-ghost", filepath.Join(dir, "o.ghost.yaml"), "-rate", "30000000", "-interval", "1"}, ExitUsage, "ghost frames"},
		{[]string{"-layout", "oval", "-car", badCar, "-o", o, "-ghost", badCar}, ExitUsage, "would overwrite the -car file"},
		{[]string{"-layout", "oval", "-car", o, "-o", o}, ExitUsage, "would overwrite the -car file"},
		{[]string{"-layout", "nope", "-o", o}, ExitUsage, "nope"},
		{[]string{bad, "-o", o}, ExitFailed, "closed"},
		{[]string{"-layout", "oval", "-car", badCar, "-o", o}, ExitFailed, "mass"},
	} {
		var out, errBuf bytes.Buffer
		code := Run(append([]string{"raceline"}, c.args...), bytes.NewReader(nil), &out, &errBuf)
		if code != c.code || !strings.Contains(out.String()+errBuf.String(), c.want) {
			t.Errorf("%v: exit %d, want %d with %q\n%s%s", c.args, code, c.code, c.want, out.String(), errBuf.String())
		}
		// A refused or failed run writes nothing.
		if _, err := os.Stat(o); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%v: left %s behind: %v", c.args, o, err)
		}
	}
}

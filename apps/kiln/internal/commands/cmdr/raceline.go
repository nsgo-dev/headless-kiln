package cmdr

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/raceline"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenespline"
	"github.com/nsgo-dev/nsgo-game/pkg/vehicle3d"
)

// RacelineCommand computes a closed track's minimum-curvature racing line, its speed profile, lap time and checkpoint gates, and writes the lap as an NSGo Game vehicle3d ghost.
var RacelineCommand = &clikit.Command{
	Name:    "raceline",
	Args:    "[waypoints.json]",
	Summary: "Compute a closed track's minimum-curvature racing line within its width, the speed profile a car with friction, acceleration and braking limits drives along it, the lap time and checkpoint gates square across the track, from kiln gen mesh racetrack -waypoints or a kiln gen mesh racetrack layout, and write the lap as an NSGo Game vehicle3d ghost, as waypoints kiln pathexport reads and as a top-down preview",
	Define:  racelineDefine,
}

// RacelineResult is kiln raceline -json's document.
type RacelineResult struct {
	clikit.Result
	Input     string `json:"input,omitempty"`
	Layout    string `json:"layout,omitempty"`
	Car       string `json:"car,omitempty"`
	Output    string `json:"output,omitempty"`
	Ghost     string `json:"ghost,omitempty"`
	Waypoints string `json:"waypoints,omitempty"`
	Track     string `json:"track,omitempty"`
	Preview   string `json:"preview,omitempty"`
	// GhostFrames and GhostLapSteps describe the ghost: its frame count and lap in fixed steps.
	GhostFrames   int `json:"ghostFrames,omitempty"`
	GhostLapSteps int `json:"ghostLapSteps,omitempty"`
	Stations      int `json:"stations"`
	Checkpoints   int `json:"checkpoints"`
	// The rest repeat the raceline document's summary.
	Limits              raceline.Limits    `json:"limits"`
	Margin              float64            `json:"margin"`
	LapLength           float64            `json:"lapLength"`
	CentrelineLength    float64            `json:"centrelineLength"`
	LapTime             float64            `json:"lapTime"`
	MinSpeed            float64            `json:"minSpeed"`
	TopSpeed            float64            `json:"topSpeed"`
	AverageSpeed        float64            `json:"averageSpeed"`
	CentrelineCurvature raceline.Curvature `json:"centrelineCurvature"`
	Curvature           raceline.Curvature `json:"curvature"`
	NarrowStations      int                `json:"narrowStations,omitempty"`
}

func racelineDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	def := raceline.DefaultOptions()
	var (
		out, layout, points, carPath, ghostPath, waypointsPath, previewPath, trackPath string
		scale, width, bankDeg                                                          float64
		friction, accel, brake, maxSpeed, margin, rideHeight                           float64
		opt                                                                            = def
		rate, interval, previewSize                                                    int
		asJSON                                                                         bool
	)
	fs.StringVar(&out, "o", "", "output raceline `file` (.json): the line's stations with their speeds and times, the checkpoint gates and the lap's summary (required)")
	fs.StringVar(&layout, "layout", "", fmt.Sprintf("instead of a waypoints file, the kiln gen mesh racetrack `layout` whose centreline to drive: %s", strings.Join(scenespline.TrackLayouts(), ", ")))
	fs.StringVar(&points, "points", "", "with -layout custom, semicolon-separated `x,y,z` control points of the closed centreline, as kiln gen mesh racetrack takes them")
	fs.Float64Var(&scale, "scale", scenespline.DefaultTrackScale, "with -layout, the circuit's `scale` as kiln gen mesh racetrack takes it")
	fs.Float64Var(&width, "width", scenespline.DefaultTrackWidth, "with -layout, the track's width in `metres` as kiln gen mesh racetrack takes it")
	fs.Float64Var(&bankDeg, "bank", scenespline.DefaultTrackBankDeg, "with -layout, the corners' largest banking in `degrees` as kiln gen mesh racetrack takes it")
	fs.StringVar(&carPath, "car", "", "NSGo Game vehicle3d car `file` (*.yaml) whose wheel friction, engine and brake force over mass, top speed, half width and ride height set the defaults below (default the vehicle3d reference car)")
	fs.Float64Var(&friction, "friction", def.Friction, "tyre friction `coefficient` (> 0)")
	fs.Float64Var(&accel, "accel", def.Accel, "largest forward acceleration in `m/s²` (> 0), shared with cornering in a friction ellipse")
	fs.Float64Var(&brake, "brake", def.Brake, "largest deceleration in `m/s²` (> 0), shared with cornering in a friction ellipse")
	fs.Float64Var(&maxSpeed, "max-speed", def.MaxSpeed, "top speed in `m/s`")
	fs.Float64Var(&margin, "margin", def.Margin, "`metres` the line keeps from each edge of the track, such as the car's half width")
	fs.Float64Var(&opt.Spacing, "spacing", def.Spacing, "`metres` between the line's stations")
	fs.IntVar(&opt.Checkpoints, "checkpoints", def.Checkpoints, "checkpoint gates evenly spaced along the centreline, the first on the start/finish line (`count` >= 2)")
	fs.Float64Var(&opt.GateHeight, "gate-height", def.GateHeight, "height of each gate's trigger box in `metres`")
	fs.Float64Var(&opt.GateDepth, "gate-depth", def.GateDepth, "depth of each gate's trigger box along the track in `metres`")
	fs.StringVar(&ghostPath, "ghost", "", "also write the lap as an NSGo Game vehicle3d ghost `file` (*.ghost.yaml) a game plays as a rival")
	fs.IntVar(&rate, "rate", 60, "with -ghost, the game's fixed step `rate` in steps per second")
	fs.IntVar(&interval, "interval", 2, "with -ghost, the `steps` between the ghost's frames")
	fs.Float64Var(&rideHeight, "ride-height", raceline.CarRideHeight(vehicle3d.ReferenceConfig()), "with -ghost, the chassis' centre of mass above the road in `metres`")
	fs.StringVar(&trackPath, "track", "", "also write the gates and the racing line as an NSGo Game vehicle3d track `file` (*.yaml), which vehicle3d.NewRaceFromTrack builds a race from")
	fs.StringVar(&waypointsPath, "waypoints", "", "also write the line in kiln gen mesh racetrack -waypoints' format, a `file` (.json) kiln pathexport turns into engine splines")
	fs.StringVar(&previewPath, "preview", "", "also draw the track from above with the line coloured by speed and the gates as a PNG `file`")
	fs.IntVar(&previewSize, "preview-size", 640, "with -preview, the image's width and height in `pixels` (64-4096)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		input := ""
		switch {
		case len(args) > 1:
			return clikit.Usagef("raceline takes at most one waypoints file, got %d arguments", len(args))
		case len(args) == 1:
			input = args[0]
		}
		layoutNorm := strings.ToLower(strings.TrimSpace(layout))
		switch {
		case input == "" && layoutNorm == "":
			return clikit.Usagef("raceline needs a kiln gen mesh racetrack -waypoints file or -layout")
		case input != "" && layoutNorm != "":
			return clikit.Usagef("raceline takes a waypoints file or -layout, not both")
		case input != "" && !strings.EqualFold(filepath.Ext(input), ".json"):
			return clikit.Usagef("%q must be a kiln gen mesh racetrack -waypoints .json file", input)
		case out == "":
			return clikit.Usagef("raceline needs -o <out.raceline.json>")
		case !strings.EqualFold(filepath.Ext(out), ".json"):
			return clikit.Usagef("-o must end in .json, got %q", out)
		case input != "" && filepath.Clean(out) == filepath.Clean(input):
			return clikit.Usagef("-o %q would overwrite the waypoints file", out)
		case ghostPath != "" && !strings.EqualFold(filepath.Ext(ghostPath), ".yaml"):
			return clikit.Usagef("-ghost must end in .yaml, got %q", ghostPath)
		case trackPath != "" && !strings.EqualFold(filepath.Ext(trackPath), ".yaml"):
			return clikit.Usagef("-track must end in .yaml, got %q", trackPath)
		case trackPath != "" && (filepath.Clean(trackPath) == filepath.Clean(ghostPath) || filepath.Clean(trackPath) == filepath.Clean(carPath)):
			return clikit.Usagef("-track %q would overwrite the -ghost or -car file", trackPath)
		case waypointsPath != "" && !strings.EqualFold(filepath.Ext(waypointsPath), ".json"):
			return clikit.Usagef("-waypoints must end in .json, got %q", waypointsPath)
		case waypointsPath != "" && filepath.Clean(waypointsPath) == filepath.Clean(out):
			return clikit.Usagef("-waypoints %q would overwrite the -o raceline", waypointsPath)
		case waypointsPath != "" && input != "" && filepath.Clean(waypointsPath) == filepath.Clean(input):
			return clikit.Usagef("-waypoints %q would overwrite the waypoints file", waypointsPath)
		case ghostPath != "" && carPath != "" && filepath.Clean(ghostPath) == filepath.Clean(carPath):
			return clikit.Usagef("-ghost %q would overwrite the -car file", ghostPath)
		case carPath != "" && filepath.Clean(out) == filepath.Clean(carPath):
			return clikit.Usagef("-o %q would overwrite the -car file", out)
		case waypointsPath != "" && carPath != "" && filepath.Clean(waypointsPath) == filepath.Clean(carPath):
			return clikit.Usagef("-waypoints %q would overwrite the -car file", waypointsPath)
		case previewPath != "" && !strings.EqualFold(filepath.Ext(previewPath), ".png"):
			return clikit.Usagef("-preview must end in .png, got %q", previewPath)
		case previewSize < 64 || previewSize > 4096:
			return clikit.Usagef("-preview-size must lie in 64..4096, got %d", previewSize)
		case rate <= 0 || interval < 1:
			return clikit.Usagef("-rate must be > 0 and -interval >= 1, got %d and %d", rate, interval)
		case math.IsNaN(rideHeight) || math.IsInf(rideHeight, 0):
			return clikit.Usagef("-ride-height must be finite, got %v", rideHeight)
		}
		for _, f := range []string{"points", "scale", "width", "bank"} {
			if set[f] && layoutNorm == "" {
				return clikit.Usagef("-%s is for -layout", f)
			}
		}
		for _, f := range []string{"rate", "interval", "ride-height"} {
			if set[f] && ghostPath == "" {
				return clikit.Usagef("-%s is for -ghost", f)
			}
		}
		if set["preview-size"] && previewPath == "" {
			return clikit.Usagef("-preview-size is for -preview")
		}
		if layoutNorm == scenespline.TrackLayoutCustom && strings.TrimSpace(points) == "" {
			return clikit.Usagef("-layout custom needs -points \"x0,y0,z0;...\"")
		}
		if set["points"] && layoutNorm != scenespline.TrackLayoutCustom {
			return clikit.Usagef("-points is for -layout custom")
		}

		doc := RacelineResult{Result: clikit.Result{Version: clikit.JSONVersion, Command: "raceline", Diagnostics: []diag.Diagnostic{}}, Input: input, Car: carPath}
		finish := func() error { return finishRaceline(a, asJSON, &doc) }
		fail := func(err error, file string, src []byte) error {
			d, ok := diag.FromLoadErr(err, diag.StageParse)
			if !ok {
				d = diag.Diagnostic{Severity: diag.Error, Code: diag.CodeParse, Stage: diag.StageParse, Message: err.Error()}
			}
			d.File = file
			d.Locate(src)
			doc.Diagnostics = append(doc.Diagnostics, d)
			return finish()
		}

		// A car sets the defaults of the limits, margin and ride height the flags did not set.
		if carPath != "" {
			data, err := os.ReadFile(carPath)
			if err != nil {
				return err
			}
			car, err := vehicle3d.ParseConfig(data)
			if err != nil {
				return fail(err, carPath, data)
			}
			lim := raceline.CarLimits(car)
			for _, d := range []struct {
				flag string
				dst  *float64
				v    float64
			}{
				{"friction", &friction, lim.Friction},
				{"accel", &accel, lim.Accel},
				{"brake", &brake, lim.Brake},
				{"max-speed", &maxSpeed, lim.MaxSpeed},
				{"margin", &margin, raceline.CarHalfWidth(car)},
				{"ride-height", &rideHeight, raceline.CarRideHeight(car)},
			} {
				if !set[d.flag] {
					*d.dst = d.v
				}
			}
		}
		opt.Limits = raceline.Limits{Friction: friction, Accel: accel, Brake: brake, MaxSpeed: maxSpeed}
		opt.Margin = margin
		if err := opt.Validate(); err != nil {
			return clikit.Usagef("%v", err)
		}

		var track raceline.Track
		if input != "" {
			data, err := os.ReadFile(input)
			if err != nil {
				return err
			}
			var wp scenespline.TrackWaypointsFile
			if err := json.Unmarshal(data, &wp); err != nil {
				return fail(fmt.Errorf("%s is not a kiln gen mesh racetrack -waypoints file: %w", input, err), input, data)
			}
			if track, err = raceline.FromWaypoints(wp); err != nil {
				return fail(err, input, data)
			}
		} else {
			spec := scenespline.TrackSpec{Layout: layoutNorm, Scale: scale, Width: width, BankDeg: bankDeg, BankSet: set["bank"]}
			if layoutNorm == scenespline.TrackLayoutCustom {
				pts, err := scenespline.ParseTrackPointsFlag(points)
				if err != nil {
					return clikit.Usagef("-points: %v", err)
				}
				spec.Points = pts
			}
			res, err := scenespline.BuildTrack(spec)
			if err != nil {
				return clikit.Usagef("%v", err)
			}
			if track, err = raceline.FromWaypoints(res.Waypoints); err != nil {
				return err
			}
			doc.Layout = layoutNorm
		}

		line, err := raceline.Solve(track, opt)
		if err != nil {
			doc.Error = err.Error()
			return finish()
		}
		if line.NarrowStations > 0 {
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
				Severity: diag.Warning,
				Code:     diag.CodeRacelineNarrow,
				Stage:    diag.StageInspect,
				File:     input,
				Message:  fmt.Sprintf("%d of %d stations are no wider than twice the %.2f m margin, so the line keeps to the centreline there", line.NarrowStations, len(line.Stations), opt.Margin),
				Fix:      "widen the track there, or lower -margin to the car's half width",
			})
		}

		data, err := line.Encode()
		if err != nil {
			return err
		}
		if _, err := raceline.Parse(data); err != nil {
			return fmt.Errorf("the raceline does not read back: %w", err)
		}
		// Every output is built and checked before any is written, so a refused -ghost leaves no -o behind.
		var ghost, wpData, trackData []byte
		var ghostFrames, ghostLapSteps int
		name := strings.TrimSpace(strings.TrimSuffix(strings.TrimSuffix(filepath.Base(out), filepath.Ext(out)), ".raceline") + " racing line")
		if ghostPath != "" {
			g, err := line.Ghost(raceline.GhostOptions{Name: name, Rate: rate, Interval: interval, RideHeight: rideHeight})
			if err != nil {
				return clikit.Usagef("-ghost: %v", err)
			}
			if ghost, err = vehicle3d.EncodeGhost(g); err != nil {
				return err
			}
			if _, err := vehicle3d.ParseGhost(ghost); err != nil {
				return fmt.Errorf("the ghost does not read back: %w", err)
			}
			ghostFrames, ghostLapSteps = len(g.Frames), g.LapSteps
		}
		if waypointsPath != "" {
			raw, err := json.MarshalIndent(line.Waypoints(), "", "  ")
			if err != nil {
				return err
			}
			wpData = append(raw, '\n')
		}

		if trackPath != "" {
			tr, err := line.VehicleTrack(name)
			if err != nil {
				return clikit.Usagef("-track: %v", err)
			}
			if trackData, err = tr.Encode(); err != nil {
				return err
			}
			if _, err := vehicle3d.ParseTrack(trackData); err != nil {
				return fmt.Errorf("the track does not read back: %w", err)
			}
		}

		if err := writeRacelineFile(out, data); err != nil {
			return err
		}
		doc.Output = out
		if trackPath != "" {
			if err := writeRacelineFile(trackPath, trackData); err != nil {
				return err
			}
			doc.Track = trackPath
		}
		if ghostPath != "" {
			if err := writeRacelineFile(ghostPath, ghost); err != nil {
				return err
			}
			doc.Ghost, doc.GhostFrames, doc.GhostLapSteps = ghostPath, ghostFrames, ghostLapSteps
		}
		if waypointsPath != "" {
			if err := writeRacelineFile(waypointsPath, wpData); err != nil {
				return err
			}
			doc.Waypoints = waypointsPath
		}
		if previewPath != "" {
			if dir := filepath.Dir(previewPath); dir != "." {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					return err
				}
			}
			if err := mediaexr.WritePNG(previewPath, line.Preview(previewSize)); err != nil {
				return err
			}
			doc.Preview = previewPath
		}

		doc.Stations, doc.Checkpoints = len(line.Stations), len(line.Checkpoints)
		doc.Limits, doc.Margin = line.Limits, line.Margin
		doc.LapLength, doc.CentrelineLength, doc.LapTime = line.LapLength, line.CentrelineLength, line.LapTime
		doc.MinSpeed, doc.TopSpeed, doc.AverageSpeed = line.MinSpeed, line.TopSpeed, line.AverageSpeed
		doc.CentrelineCurvature, doc.Curvature, doc.NarrowStations = line.CentrelineCurvature, line.Curvature, line.NarrowStations
		return finish()
	}
}

func writeRacelineFile(path string, data []byte) error {
	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return mediaexr.WriteFile(path, data)
}

func finishRaceline(a *clikit.IO, asJSON bool, doc *RacelineResult) error {
	diag.Sort(doc.Diagnostics)
	return a.FinishReport(asJSON, doc, &doc.Result, func(w io.Writer) {
		if doc.Output == "" {
			return
		}
		fmt.Fprintf(w, "racing line %.1f m (centreline %.1f m), lap %.2f s at %.1f-%.1f m/s, %d checkpoints -> %s\n", doc.LapLength, doc.CentrelineLength, doc.LapTime, doc.MinSpeed, doc.TopSpeed, doc.Checkpoints, doc.Output)
		fmt.Fprintf(w, "  curvature: peak %.4g 1/m, bending energy %.4g 1/m (centreline %.4g and %.4g)\n", doc.Curvature.Max, doc.Curvature.Energy, doc.CentrelineCurvature.Max, doc.CentrelineCurvature.Energy)
		if doc.Ghost != "" {
			fmt.Fprintf(w, "  ghost (%d frames, %d steps) -> %s\n", doc.GhostFrames, doc.GhostLapSteps, doc.Ghost)
		}
		if doc.Waypoints != "" {
			fmt.Fprintf(w, "  waypoints (%d points) -> %s\n", doc.Stations, doc.Waypoints)
		}
		if doc.Track != "" {
			fmt.Fprintf(w, "  vehicle3d track (%d gates, %d waypoints) -> %s\n", doc.Checkpoints, doc.Stations, doc.Track)
		}
		if doc.Preview != "" {
			fmt.Fprintf(w, "  preview -> %s\n", doc.Preview)
		}
	})
}

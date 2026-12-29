package clidraw

import (
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/nsgo-game/pkg/gametime"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// Curve file formats written by kiln daylight.
const (
	daylightFormatKiln = "kiln"
	daylightFormatNSGo = "nsgo"
)

// daylightCommand generates 24-hour solar ephemeris, lighting and sky keyframe curves and optional scene snapshots.
var DaylightCommand = &cliassemble2.Command{
	Name:    "daylight",
	OutExts: []string{".json", ".yaml"},
	Summary: "Generate 24-hour solar ephemeris, sky, fog and exposure keyframe curves and optional time-of-day scene snapshots",
	Define:  defineDaylight,
}

type DaylightListResult struct {
	clicore.JSONResult
	Biomes []scenelighting.DaylightBiomeInfo `json:"biomes"`
}

type daylightSnapshotEntry struct {
	Hour   float64                     `json:"hour"`
	Phase  scenelighting.DaylightPhase `json:"phase"`
	Output string                      `json:"output"`
}

type DaylightResult struct {
	clicore.JSONResult
	Output       string                                `json:"output,omitempty"`
	Format       string                                `json:"format"`
	Gradient     *scenelighting.DaylightGradientReport `json:"gradient,omitempty"`
	SceneIn      string                                `json:"sceneIn,omitempty"`
	SceneOut     string                                `json:"sceneOut,omitempty"`
	ScenesDir    string                                `json:"scenesDir,omitempty"`
	SceneReport  *scenelighting.DaylightSceneReport    `json:"sceneReport,omitempty"`
	Snapshots    []daylightSnapshotEntry               `json:"snapshots,omitempty"`
	DaylightData scenelighting.DaylightCycle           `json:"daylight"`
}

func defineDaylight(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		lat       = scenelighting.DefaultDaylightLatDeg
		dayOfYear = scenelighting.DefaultDaylightDayOfYear
		biome     = scenelighting.DaylightBiomeTemperate
		steps     = scenelighting.DefaultDaylightSteps
		hour      = 12.0
		out       string
		format    = daylightFormatKiln
		sceneIn   string
		sceneOut  string
		scenesDir string
		list      bool
		asJSON    bool
	)

	biomeNames := strings.Join(scenelighting.DaylightBiomeNames(), ", ")
	fs.Float64Var(&lat, "lat", scenelighting.DefaultDaylightLatDeg, "observer latitude in `degrees` (-90 to 90)")
	fs.IntVar(&dayOfYear, "day-of-year", scenelighting.DefaultDaylightDayOfYear, "ordinal day of the year `N` (1-365; 172 is summer solstice)")
	fs.StringVar(&biome, "biome", scenelighting.DaylightBiomeTemperate, "atmospheric `biome`: "+biomeNames)
	fs.IntVar(&steps, "steps", scenelighting.DefaultDaylightSteps, fmt.Sprintf("number of evenly spaced keyframes `N` across 0-24h (1-%d)", scenelighting.MaxDaylightSteps))
	fs.Float64Var(&hour, "hour", 12.0, "single local solar `hour` (0-24) to evaluate instead of a full cycle")
	fs.StringVar(&out, "o", "", "output curve `file` (default out/daynight.json, or out/daynight.yaml for -format nsgo, when no scene output or -json is set; '-' writes the curve to stdout)")
	fs.StringVar(&format, "format", daylightFormatKiln, "curve file `format`: kiln (keyframe JSON) or nsgo (NSGo Game daynight.v1 YAML gradient)")
	fs.StringVar(&sceneIn, "scene-in", "", "input scene YAML `file` to stamp with time-of-day sun, moon, sky, fog and exposure")
	fs.StringVar(&sceneOut, "scene-out", "", "output scene YAML `file` for a single time-of-day snapshot (requires -scene-in)")
	fs.StringVar(&scenesDir, "scenes-dir", "", "output `directory` for multi-hour tod_XXh.scene.yaml snapshots (requires -scene-in)")
	fs.BoolVar(&list, "list", false, "list available daylight biomes and exit")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if list {
			if len(args) > 0 {
				return clicore.Usagef("daylight -list takes no positional arguments, got %d", len(args))
			}
			biomes := scenelighting.DaylightBiomes()
			doc := DaylightListResult{
				JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "daylight"},
				Biomes:     biomes,
			}
			if !asJSON {
				tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
				for _, b := range biomes {
					fmt.Fprintf(tw, "%s\t%s\n", b.Name, b.Summary)
				}
				_ = tw.Flush()
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		if len(args) > 0 {
			return clicore.Usagef("daylight takes no positional arguments, got %d (use flags like -biome, -o, -scene-in)", len(args))
		}

		var hourSet bool
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "hour" {
				hourSet = true
			}
		})

		resolvedBiome, err := scenelighting.LookupDaylightBiome(biome)
		if err != nil {
			return clicore.Usagef("-biome: %v", err)
		}
		if math.IsNaN(lat) || math.IsInf(lat, 0) || lat < -90 || lat > 90 {
			return clicore.Usagef("-lat must be finite and between -90 and 90 degrees, got %v", lat)
		}
		if dayOfYear < 1 || dayOfYear > 365 {
			return clicore.Usagef("-day-of-year must be between 1 and 365, got %d", dayOfYear)
		}
		if steps < 1 || steps > scenelighting.MaxDaylightSteps {
			return clicore.Usagef("-steps must be between 1 and %d, got %d", scenelighting.MaxDaylightSteps, steps)
		}
		if hourSet && (math.IsNaN(hour) || math.IsInf(hour, 0) || hour < 0 || hour > 24) {
			return clicore.Usagef("-hour must be finite and between 0 and 24, got %v", hour)
		}

		format = strings.ToLower(strings.TrimSpace(format))
		if format != daylightFormatKiln && format != daylightFormatNSGo {
			return clicore.Usagef("-format must be kiln or nsgo, got %q", format)
		}
		out = strings.TrimSpace(out)
		sceneIn = strings.TrimSpace(sceneIn)
		sceneOut = strings.TrimSpace(sceneOut)
		scenesDir = strings.TrimSpace(scenesDir)

		if out == "-" && asJSON {
			return clicore.Usagef("-o - cannot be combined with -json")
		}
		if (sceneOut != "" || scenesDir != "") && sceneIn == "" {
			return clicore.Usagef("-scene-out and -scenes-dir require -scene-in")
		}
		if sceneIn != "" && sceneOut == "" && scenesDir == "" {
			return clicore.Usagef("-scene-in requires -scene-out or -scenes-dir")
		}

		opts := scenelighting.DaylightOptions{
			LatitudeDeg: lat,
			DayOfYear:   dayOfYear,
			Biome:       resolvedBiome.Name,
			Steps:       steps,
		}
		if hourSet {
			h := hour
			opts.SingleHour = &h
		}

		cycle, err := scenelighting.GenerateDaylightCycle(opts)
		if err != nil {
			return err
		}

		// Write curve JSON when -o is given, or by default when neither -json nor scene outputs are requested.
		writeCurve := out != "" || (!asJSON && sceneOut == "" && scenesDir == "")
		curvePath := out
		if writeCurve && curvePath == "" {
			curvePath = filepath.Join("out", "daynight.json")
			if format == daylightFormatNSGo {
				curvePath = filepath.Join("out", "daynight.yaml")
			}
		}

		var gradient *scenelighting.DaylightGradientReport
		if writeCurve {
			var encodedCurve []byte
			if format == daylightFormatNSGo {
				dn, report, err := scenelighting.GenerateDaylightGradient(opts)
				if err != nil {
					return err
				}
				if encodedCurve, err = gametime.EncodeDayNight(dn); err != nil {
					return fmt.Errorf("encode daylight gradient: %w", err)
				}
				gradient = &report
			} else {
				encodedCurve, err = json.MarshalIndent(cycle, "", "  ")
				if err != nil {
					return fmt.Errorf("encode daylight curve: %w", err)
				}
				encodedCurve = append(encodedCurve, '\n')
			}
			if curvePath == "-" {
				_, err := a.Stdout.Write(encodedCurve)
				return err
			}
			if err := os.MkdirAll(filepath.Dir(curvePath), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(curvePath, encodedCurve); err != nil {
				return err
			}
		}

		res := DaylightResult{
			JSONResult:   clicore.JSONResult{Version: clicore.JsonVersion, Command: "daylight"},
			SceneIn:      sceneIn,
			SceneOut:     sceneOut,
			ScenesDir:    scenesDir,
			Format:       format,
			Gradient:     gradient,
			DaylightData: cycle,
		}
		if writeCurve {
			res.Output = curvePath
		}

		if sceneIn != "" {
			rawScene, err := os.ReadFile(sceneIn)
			if err != nil {
				return err
			}

			if sceneOut != "" {
				var targetKF scenelighting.DaylightKeyframe
				if len(cycle.Keyframes) == 1 {
					targetKF = cycle.Keyframes[0]
				} else {
					singleHour := hour
					singleCycle, err := scenelighting.GenerateDaylightCycle(scenelighting.DaylightOptions{
						LatitudeDeg: lat,
						DayOfYear:   dayOfYear,
						Biome:       resolvedBiome.Name,
						SingleHour:  &singleHour,
					})
					if err != nil {
						return err
					}
					targetKF = singleCycle.Keyframes[0]
				}

				doc, err := sceneformat.ParseWith(rawScene, sceneformat.ParseOptions{File: sceneIn})
				if err != nil {
					return fmt.Errorf("parse scene %s: %w", sceneIn, err)
				}
				if err := climesh.MoveSceneRefs(doc, sceneIn, sceneOut); err != nil {
					return err
				}
				report, err := scenelighting.StampDaylightScene(doc, targetKF)
				if err != nil {
					return err
				}
				report.Biome = resolvedBiome.Name

				encodedScene, err := sceneformat.Encode(doc)
				if err != nil {
					return fmt.Errorf("encode scene: %w", err)
				}
				if err := os.MkdirAll(filepath.Dir(sceneOut), 0o755); err != nil {
					return err
				}
				if err := mediaexr.WriteFile(sceneOut, encodedScene); err != nil {
					return err
				}
				res.SceneReport = &report
			}

			if scenesDir != "" {
				if err := os.MkdirAll(scenesDir, 0o755); err != nil {
					return err
				}
				snapshots := make([]daylightSnapshotEntry, 0, len(cycle.Keyframes))
				for _, kf := range cycle.Keyframes {
					doc, err := sceneformat.ParseWith(rawScene, sceneformat.ParseOptions{File: sceneIn})
					if err != nil {
						return fmt.Errorf("parse scene %s: %w", sceneIn, err)
					}
					snapPath := filepath.Join(scenesDir, daylightSnapshotFilename(kf.Hour))
					if err := climesh.MoveSceneRefs(doc, sceneIn, snapPath); err != nil {
						return err
					}
					if _, err := scenelighting.StampDaylightScene(doc, kf); err != nil {
						return err
					}
					encodedScene, err := sceneformat.Encode(doc)
					if err != nil {
						return fmt.Errorf("encode scene snapshot: %w", err)
					}
					if err := mediaexr.WriteFile(snapPath, encodedScene); err != nil {
						return err
					}
					snapshots = append(snapshots, daylightSnapshotEntry{
						Hour:   kf.Hour,
						Phase:  kf.Phase,
						Output: snapPath,
					})
				}
				res.Snapshots = snapshots
			}
		}

		if !asJSON {
			var parts []string
			if res.Output != "" {
				parts = append(parts, res.Output)
			}
			if g := res.Gradient; g != nil {
				parts = append(parts, fmt.Sprintf("stops=%d, max error: sun %.2f deg, sun colour %.4f, ambient %.4f, alpha %.4f, intensity %.4f, ambient intensity %.4f", g.Stops, g.MaxError.SunDirectionDeg, g.MaxError.SunColor, g.MaxError.Ambient, g.MaxError.AmbientAlpha, g.MaxError.Intensity, g.MaxError.AmbientIntensity))
			}
			if res.SceneOut != "" {
				parts = append(parts, "scene="+res.SceneOut)
			}
			if res.ScenesDir != "" {
				parts = append(parts, fmt.Sprintf("snapshots=%d in %s", len(res.Snapshots), res.ScenesDir))
			}
			fmt.Fprintf(a.Stdout, "%s (biome=%s, lat=%.2f, day=%d, steps=%d)\n",
				strings.Join(parts, ", "), cycle.Biome, cycle.LatitudeDeg, cycle.DayOfYear, cycle.Steps)
		}
		return a.Finish(asJSON, &res, &res.JSONResult)
	}
}

func daylightSnapshotFilename(hour float64) string {
	rounded := math.Round(hour)
	if math.Abs(hour-rounded) < 1e-6 {
		return fmt.Sprintf("tod_%02dh.scene.yaml", int(rounded))
	}
	h := int(math.Floor(hour))
	m := int(math.Round((hour - float64(h)) * 60.0))
	if m >= 60 {
		h++
		m = 0
	}
	if m == 0 {
		return fmt.Sprintf("tod_%02dh.scene.yaml", h)
	}
	return fmt.Sprintf("tod_%02dh%02dm.scene.yaml", h, m)
}

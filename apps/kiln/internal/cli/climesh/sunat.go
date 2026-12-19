package climesh

import (
	"flag"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderpasses"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
)

// sunAtFlags places a Nishita sky's sun from a clock time and a location, as Blender's Sun Position add-on does, for kiln sky, render and frames.
type SunAtFlags struct {
	at  string
	geo string
}

func (s *SunAtFlags) Define(fs *flag.FlagSet) {
	fs.StringVar(&s.at, "sun-at", "", "place the sun at a local date and time with its UTC offset, `YYYY-MM-DDThh:mm±hh:mm` (or Z), seen from -geo; north is -Z and east +X; excludes -sun-elevation and -sun-azimuth")
	fs.StringVar(&s.geo, "geo", "", "observer `lat,lon` in degrees, north and east positive, for -sun-at")
}

func (s *SunAtFlags) active() bool { return s.at != "" || s.geo != "" }

// sunAtLayouts are the -sun-at forms accepted: RFC 3339 with or without seconds. Each needs an offset, so a time never depends on the machine's zone.
var sunAtLayouts = []string{time.RFC3339Nano, "2006-01-02T15:04Z07:00"}

// position checks the flags against the explicitly set ones in set and returns the sun's position, or false when -sun-at is not used.
func (s *SunAtFlags) Position(set map[string]bool) (scenelighting.SolarPosition, bool, error) {
	s.at, s.geo = strings.TrimSpace(s.at), strings.TrimSpace(s.geo)
	if !s.active() {
		return scenelighting.SolarPosition{}, false, nil
	}
	switch {
	case s.at == "":
		return scenelighting.SolarPosition{}, false, clicore.Usagef("-geo needs -sun-at")
	case s.geo == "":
		return scenelighting.SolarPosition{}, false, clicore.Usagef("-sun-at needs -geo lat,lon")
	case set["sun-elevation"]:
		return scenelighting.SolarPosition{}, false, clicore.Usagef("-sun-at and -sun-elevation cannot be used together")
	case set["sun-azimuth"]:
		return scenelighting.SolarPosition{}, false, clicore.Usagef("-sun-at and -sun-azimuth cannot be used together")
	}
	var (
		t   time.Time
		err error
	)
	for _, layout := range sunAtLayouts {
		if t, err = time.Parse(layout, s.at); err == nil {
			break
		}
	}
	if err != nil {
		return scenelighting.SolarPosition{}, false, clicore.Usagef("-sun-at %q must be a date and time with a UTC offset, such as 2026-06-21T14:30+09:00 or 2026-06-21T05:30Z", s.at)
	}
	parts := strings.Split(s.geo, ",")
	if len(parts) != 2 {
		return scenelighting.SolarPosition{}, false, clicore.Usagef("-geo must be lat,lon in degrees, got %q", s.geo)
	}
	var ll [2]float64
	for i, p := range parts {
		if ll[i], err = strconv.ParseFloat(strings.TrimSpace(p), 64); err != nil {
			return scenelighting.SolarPosition{}, false, clicore.Usagef("-geo must be lat,lon in degrees, got %q", s.geo)
		}
	}
	pos, err := scenelighting.SunPosition(t, ll[0], ll[1])
	if err != nil {
		return scenelighting.SolarPosition{}, false, clicore.Usagef("-geo: %v", err)
	}
	return pos, true, nil
}

// applySunAt sets opts' sun from pos, refusing a sun too far below the horizon for the Nishita sky.
func ApplySunAt(opts *renderpasses.NishitaOptions, pos scenelighting.SolarPosition) error {
	if pos.ElevationDeg < minNishitaSunElevation {
		return fmt.Errorf("the sun is %.1f degrees below the horizon at -sun-at; the Nishita sky needs it at %v degrees or higher", -pos.ElevationDeg, minNishitaSunElevation)
	}
	opts.SunElevationDeg = math.Min(pos.ElevationDeg, 90)
	opts.SunAzimuthDeg = NishitaAzimuth(pos.AzimuthDeg)
	return nil
}

// minNishitaSunElevation is the lowest sun elevation render.NishitaOptions.Validate accepts.
const minNishitaSunElevation = -5

// nishitaAzimuth turns a compass bearing (0 north, 90 east) into the Nishita sky's azimuth (0 +X, 90 +Z), with east on +X and north on -Z as kiln daylight places them.
func NishitaAzimuth(compassDeg float64) float64 {
	return math.Mod(compassDeg-90+360, 360)
}

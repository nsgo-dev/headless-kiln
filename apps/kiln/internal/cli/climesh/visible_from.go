package climesh

import (
	"flag"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/vantage"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshvisible"
)

// VisibleFrom holds the -visible-from flags kiln mesh, hlod and lodgen share.
type VisibleFrom struct {
	sources   []vantage.Source
	res       int
	minPixels int
	grow      int
	spacing   float64
	eyes      string
	heights   []float64
}

type visibleSources struct{ v *VisibleFrom }

func (s visibleSources) String() string {
	if s.v == nil {
		return ""
	}
	parts := make([]string, len(s.v.sources))
	for i, src := range s.v.sources {
		parts[i] = src.Kind
	}
	return strings.Join(parts, " ")
}

func (s visibleSources) Set(v string) error {
	src, err := vantage.ParseSource(v)
	if err != nil {
		return err
	}
	s.v.sources = append(s.v.sources, src)
	return nil
}

// DefineVisibleFrom declares the -visible-from flags on fs; what names the triangles they remove.
func DefineVisibleFrom(fs *flag.FlagSet, what string) *VisibleFrom {
	v := &VisibleFrom{}
	fs.Var(visibleSources{v}, "visible-from", "remove "+what+" no viewpoint of `source` sees, rendering a triangle-ID cube map from each on the CPU (repeatable, a triangle is kept when any source keeps it): cameras (the scene's cameras at rest), playbounds (the floors kiln playbounds finds the player reaches from the largest walkable region), navmesh or navmesh:<file.json> (every floor of the navigation mesh kiln navmesh builds or wrote; the built one leaves out liquids and the beds too deep under them, so to count a liquid as floor pass the file of kiln navmesh -area-map), both sampled every -visible-spacing at -visible-eyes; x,y,z;x,y,z;... or a file of points (JSON [[x,y,z],...] or one x,y,z per line); or ground or ground:<y>, a plane no viewpoint goes below (default the model's lowest point), which removes the faces turned down at or below it")
	fs.IntVar(&v.res, "visible-res", scenemeshvisible.DefaultResolution, fmt.Sprintf("with -visible-from, the side in `pixels` of each cube face a viewpoint renders (1-%d)", scenemeshvisible.MaxResolution))
	fs.IntVar(&v.minPixels, "visible-min-pixels", 1, "with -visible-from, the `pixels` a triangle must cover from one viewpoint to stay; a triangle smaller than a pixel counts one where its centre is not hidden")
	fs.IntVar(&v.grow, "visible-grow", 0, fmt.Sprintf("with -visible-from, also keep the triangles within `rings` of shared corners of a kept one (0-%d), so faces seen only between viewpoints or pixels do not open holes", scenemeshvisible.MaxGrow))
	fs.Float64Var(&v.spacing, "visible-spacing", vantage.DefaultSpacing, "with -visible-from playbounds or navmesh, the grid `metres` between viewpoints on the floors")
	fs.StringVar(&v.eyes, "visible-eyes", strconv.FormatFloat(vantage.DefaultEye, 'g', -1, 64), "with -visible-from playbounds or navmesh, the comma-separated eye `heights` in metres above the floor viewpoints stand at")
	return v
}

// Active reports whether -visible-from was given.
func (v *VisibleFrom) Active() bool { return len(v.sources) > 0 }

// Validate checks the flags once fs is parsed.
func (v *VisibleFrom) Validate(fs *flag.FlagSet) error {
	var stray, floorStray []string
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "visible-res", "visible-min-pixels", "visible-grow":
			stray = append(stray, "-"+f.Name)
		case "visible-spacing", "visible-eyes":
			floorStray = append(floorStray, "-"+f.Name)
		}
	})
	if !v.Active() {
		if all := append(stray, floorStray...); len(all) > 0 {
			return clicore.Usagef("%s needs -visible-from", strings.Join(all, " and "))
		}
		return nil
	}
	floors := false
	for _, s := range v.sources {
		floors = floors || s.Floors()
	}
	if !floors && len(floorStray) > 0 {
		return clicore.Usagef("%s needs -visible-from playbounds or navmesh", strings.Join(floorStray, " and "))
	}
	switch {
	case v.res < 1 || v.res > scenemeshvisible.MaxResolution:
		return clicore.Usagef("-visible-res must be between 1 and %d, got %d", scenemeshvisible.MaxResolution, v.res)
	case v.minPixels < 1:
		return clicore.Usagef("-visible-min-pixels must be at least 1, got %d", v.minPixels)
	case v.grow < 0 || v.grow > scenemeshvisible.MaxGrow:
		return clicore.Usagef("-visible-grow must be between 0 and %d, got %d", scenemeshvisible.MaxGrow, v.grow)
	case !(v.spacing > 0) || math.IsInf(v.spacing, 0):
		return clicore.Usagef("-visible-spacing must be positive and finite, got %v", v.spacing)
	}
	v.heights = nil
	for _, raw := range strings.Split(v.eyes, ",") {
		h, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
		if err != nil || math.IsNaN(h) || math.IsInf(h, 0) || h < 0 {
			return clicore.Usagef("-visible-eyes takes comma-separated heights of at least 0 metres, got %q", v.eyes)
		}
		v.heights = append(v.heights, h)
	}
	return nil
}

// Options resolves the sources against sc into the options of the cleanup pass, nil without -visible-from.
func (v *VisibleFrom) Options(sc *sceneclothedit1.Scene) (*scenemeshvisible.Options, error) {
	if !v.Active() {
		return nil, nil
	}
	r, err := vantage.Resolve(sc, v.sources, vantage.Sampling{Spacing: v.spacing, Eyes: v.heights})
	if err != nil {
		return nil, clicore.Usagef("-visible-from %v", err)
	}
	if len(r.Eyes) > scenemeshvisible.MaxViewpoints {
		return nil, clicore.Usagef("-visible-from gives %d viewpoints, more than %d; raise -visible-spacing", len(r.Eyes), scenemeshvisible.MaxViewpoints)
	}
	return &scenemeshvisible.Options{Eyes: r.Eyes, Ground: r.Ground, GroundAtBottom: r.GroundAtBottom, Resolution: v.res, MinPixels: v.minPixels, Grow: v.grow}, nil
}

// VisibleDiagnostics warns, for file, when the -visible-from pass whose report r is saw no triangle, and so kept them all, or saw every one.
func VisibleDiagnostics(file, what string, r *scenemeshvisible.Report) []diag.Diagnostic {
	switch {
	case r == nil || r.KeptTriangles+r.RemovedTriangles == 0:
		return nil
	case r.Unseen:
		return []diag.Diagnostic{{Severity: diag.Warning, Code: diag.CodeVisibleNoneSeen, Stage: diag.StageMesh, File: file,
			Message: fmt.Sprintf("-visible-from would remove every triangle of %s, so it kept them all: none of its %d viewpoints sees it", what, r.Viewpoints),
			Fix:     "check that the viewpoints lie in the model's space where the player can be, not inside walls"}}
	case r.RemovedTriangles == 0:
		return []diag.Diagnostic{{Severity: diag.Warning, Code: diag.CodeVisibleAllSeen, Stage: diag.StageMesh, File: file,
			Message: fmt.Sprintf("-visible-from removed no triangle of %s: its %d viewpoints see all of it", what, r.Viewpoints)}}
	}
	return nil
}

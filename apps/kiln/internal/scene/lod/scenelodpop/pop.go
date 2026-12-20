// Package scenelodpop measures how far a LOD chain's levels pop when they switch, by rendering each level against the level before it, as Simplygon's pixel-error screen sizes and Unreal's auto LOD distances do: the switch screen size of a level is the largest screen height at which fewer than a budget of pixels change. kiln lodgen -pixel-pop uses it.
package scenelodpop

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultViews and DefaultSteps keep a measurement cheap: three turntable views and seven screen sizes, halving from the full screen height to MinScreenSize.
	DefaultViews = 3
	DefaultSteps = 7
	// MaxViews and MaxSteps bound the cost of a measurement.
	MaxViews = 16
	MaxSteps = 16
	// MinScreenSize is the smallest screen height, as a share of the reference height, measured.
	MinScreenSize = 1.0 / 64
	// Elevation is the turntable views' elevation in degrees, the turntable command's default.
	Elevation = 20
	// ShadeTolerance is the per-channel difference, out of 255, above which a pixel counts as changed, so shading that moves less than that does not count as a pop.
	ShadeTolerance = 16
	// Shading is how the levels are drawn: clay, so a pixel changes with the silhouette (alpha) and the surface's shading, and materials, which every level shares, do not count.
	Shading = rendercore.ShadingClay
)

// Options configures Measure.
type Options struct {
	// Pixels is the pop budget: a level may switch at a screen size where fewer than this many pixels change in every view.
	Pixels int
	// Views is the number of turntable views, evenly spaced around the model at Elevation (default DefaultViews).
	Views int
	// Steps is the number of screen sizes measured, spaced evenly in log scale from MinScreenSize to the full screen height (default DefaultSteps).
	Steps int
	// ReferenceHeight is the viewport height in pixels a screen size of 1 fills (default scenelod.DefaultLODReferenceHeight).
	ReferenceHeight float64
}

// Settings is what a measurement used, as -json reports it.
type Settings struct {
	Pixels          int     `json:"pixels"`
	Views           int     `json:"views"`
	Steps           int     `json:"steps"`
	ReferenceHeight float64 `json:"referenceHeight"`
	Shading         string  `json:"shading"`
	ShadeTolerance  int     `json:"shadeTolerance"`
}

// Validate reports a budget below 1 or a view or step count out of range.
func (o Options) Validate() error {
	switch {
	case o.Pixels < 1:
		return fmt.Errorf("pixel pop budget must be at least 1, got %d", o.Pixels)
	case o.Views < 0 || o.Views > MaxViews:
		return fmt.Errorf("pixel pop views must be between 1 and %d, got %d", MaxViews, o.Views)
	case o.Steps != 0 && (o.Steps < 2 || o.Steps > MaxSteps):
		return fmt.Errorf("pixel pop steps must be between 2 and %d, got %d", MaxSteps, o.Steps)
	case math.IsNaN(o.ReferenceHeight) || math.IsInf(o.ReferenceHeight, 0) || o.ReferenceHeight < 0:
		return fmt.Errorf("pixel pop reference height must be positive, got %v", o.ReferenceHeight)
	}
	return nil
}

func (o Options) normalized() Options {
	if o.Views == 0 {
		o.Views = DefaultViews
	}
	if o.Steps == 0 {
		o.Steps = DefaultSteps
	}
	if o.ReferenceHeight == 0 {
		o.ReferenceHeight = scenelod.DefaultLODReferenceHeight
	}
	return o
}

// Settings returns the settings o measures with, defaults applied.
func (o Options) Settings() Settings {
	o = o.normalized()
	return Settings{Pixels: o.Pixels, Views: o.Views, Steps: o.Steps, ReferenceHeight: o.ReferenceHeight, Shading: Shading, ShadeTolerance: ShadeTolerance}
}

// ScreenSizes returns the steps screen sizes measured, smallest first, rounded to four decimals, the last 1.
func ScreenSizes(steps int) []float64 {
	out := make([]float64, steps)
	for j := range steps {
		t := float64(steps-1-j) / float64(steps-1)
		out[j] = scenelod.RoundTo(math.Pow(MinScreenSize, t), 4)
	}
	return out
}

// Level is the measurement of one level of a chain against the level before it.
type Level struct {
	Level int
	// ScreenSize is the largest measured screen size at or below which the level pops fewer than the budget of pixels at every measured size, the smallest measured size when it pops more even there (Limited).
	ScreenSize float64
	Limited    bool
	// Samples are the measured sizes, smallest first, up to the first that popped the budget or more.
	Samples []scenelod.LODPixelSample
}

// Rig frames a model's bounding sphere for rendering at a screen size.
type Rig struct {
	Center math3d.Vec3
	Radius float64
	Dirs   []math3d.Vec3
	RefH   float64
}

// NewRig frames the triangles b draws now, in world space, from views turntable directions.
func NewRig(b *scenemodel.Built, views int, refH float64) (Rig, error) {
	tris := scenemesh.CaptureSurface(b).Tris
	if len(tris) == 0 {
		return Rig{}, errors.New("lodgen: model has no visible triangles to render")
	}
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, t := range tris {
		for _, p := range t {
			for a := range 3 {
				lo[a], hi[a] = math.Min(lo[a], p[a]), math.Max(hi[a], p[a])
			}
		}
	}
	radius, _ := scenelod.BoundingSphereMetrics(tris)
	if radius <= 0 {
		return Rig{}, errors.New("lodgen: model has no extent to render")
	}
	r := Rig{
		Center: math3d.Vec3{X: float32(0.5 * (lo[0] + hi[0])), Y: float32(0.5 * (lo[1] + hi[1])), Z: float32(0.5 * (lo[2] + hi[2]))},
		Radius: radius,
		RefH:   refH,
	}
	elev := math3d.DegToRad(Elevation)
	for v := range views {
		r.Dirs = append(r.Dirs, scenecore4.TurntableDir(float32(2*math.Pi*float64(v)/float64(views)), elev))
	}
	return r, nil
}

// Edge is the width and height in pixels of a frame at screen size s: the bounding sphere's diameter spans s of the reference height, with a pixel to spare on every side.
func (r Rig) Edge(s float64) int {
	return int(math.Ceil(s*r.RefH)) + 2
}

// Camera is an orthographic camera looking at the bounding sphere along view v, sized so its diameter spans s of the reference height in a frame Edge(s) wide.
func (r Rig) Camera(v int, s float64) *scene3d.Camera {
	pxPerM := s * r.RefH / (2 * r.Radius)
	height := float32(float64(r.Edge(s)) / pxPerM)
	dist := float32(3*r.Radius + 1)
	cam := scene3d.NewOrthographicCamera(r.Center.Add(r.Dirs[v].Scale(dist)), height, 1, 0.5, float32(6*r.Radius+2))
	cam.LookAt(r.Center, math3d.Vec3{Y: 1})
	return cam
}

// Render draws b as it is now, clay-shaded on a transparent background, through view v at screen size s.
func (r Rig) Render(b *scenemodel.Built, v int, s float64) (*image.RGBA, error) {
	noCavity := false
	edge := r.Edge(s)
	img, _, err := renderanime.FastPreview(b, r.Camera(v, s), renderlookdev.FastPreviewOptions{W: edge, H: edge, Shading: Shading, Transparent: true, Cavity: &noCavity})
	if err != nil && !errors.Is(err, rendercore.ErrEmptyRender) {
		return nil, err
	}
	return img, nil
}

// ChangedPixels counts the pixels of a and b, the same size, that differ by more than ShadeTolerance on a channel.
func ChangedPixels(a, b *image.RGBA) (int, error) {
	m, _, err := mediacore.CompareImages(a, b, ShadeTolerance, false)
	if err != nil {
		return 0, err
	}
	return m.DiffPixels, nil
}

// Measure renders every geometry level of chain, as built from b, against the level before it at o's screen sizes, smallest first, until it pops o.Pixels or more, and returns the measurement of levels 1 on. b draws its own meshes again on return.
func Measure(ctx context.Context, b *scenemodel.Built, chain *scenelod.LODGenChain, o Options) ([]Level, error) {
	if err := o.Validate(); err != nil {
		return nil, err
	}
	o = o.normalized()
	if b == nil || chain == nil || len(chain.Levels) == 0 {
		return nil, errors.New("lodgen: empty LOD chain")
	}
	if len(chain.Levels) < 2 {
		return nil, nil
	}
	restore := scenemesh.SnapshotDrawableMeshes(b)
	defer restore()

	scenelod.RestoreLODParts(chain.Levels[0].Parts)
	rig, err := NewRig(b, o.Views, o.ReferenceHeight)
	if err != nil {
		return nil, err
	}

	n := len(chain.Levels)
	out := make([]Level, n-1)
	done := make([]bool, n-1)
	for k := range out {
		out[k].Level = k + 1
	}
	sizes := ScreenSizes(o.Steps)
	for j, s := range sizes {
		// A level is drawn at this size while it or the next one is still measured.
		need := make([]bool, n)
		active := false
		for k := range done {
			if !done[k] {
				need[k], need[k+1], active = true, true, true
			}
		}
		if !active {
			break
		}
		worst := make([]int, n-1)
		for v := range rig.Dirs {
			imgs := make([]*image.RGBA, n)
			for i := range n {
				if !need[i] {
					continue
				}
				if err := ctx.Err(); err != nil {
					return nil, err
				}
				scenelod.RestoreLODParts(chain.Levels[i].Parts)
				if imgs[i], err = rig.Render(b, v, s); err != nil {
					return nil, fmt.Errorf("lodgen: render LOD%d at screen size %g: %w", i, s, err)
				}
			}
			for k := range done {
				if done[k] {
					continue
				}
				px, err := ChangedPixels(imgs[k], imgs[k+1])
				if err != nil {
					return nil, err
				}
				worst[k] = max(worst[k], px)
			}
		}
		for k := range done {
			if done[k] {
				continue
			}
			out[k].Samples = append(out[k].Samples, scenelod.LODPixelSample{ScreenSize: s, Pixels: worst[k]})
			if worst[k] >= o.Pixels {
				done[k] = true
				if j == 0 {
					out[k].ScreenSize, out[k].Limited = s, true
				}
				continue
			}
			out[k].ScreenSize = s
		}
	}
	return out, nil
}

// Apply makes the measured screen sizes the switch thresholds of chain's geometry levels, keeping the deviation-based ones in DeviationScreenSize. Each level switches below the one before it: a measured size at or above the previous level's threshold drops to the largest of sizes below it, or half of it. A far card's threshold, which comes after, is left as it was.
func Apply(chain *scenelod.LODGenChain, levels []Level, sizes []float64) {
	prev := chain.Reports[0].ScreenSize
	for _, m := range levels {
		i := m.Level
		s := m.ScreenSize
		if s >= prev {
			s = 0
			for _, c := range sizes {
				if c < prev && c > s {
					s = c
				}
			}
			if s == 0 {
				s = scenelod.RoundTo(prev*0.5, 4)
			}
		}
		for _, rep := range []*scenelod.LODGenLevelReport{&chain.Reports[i], &chain.Levels[i].Report} {
			rep.DeviationScreenSize = rep.ScreenSize
			rep.PixelScreenSize = m.ScreenSize
			rep.PixelErrors = m.Samples
			rep.PixelLimited = m.Limited
			rep.ScreenSize = s
		}
		prev = s
	}
}

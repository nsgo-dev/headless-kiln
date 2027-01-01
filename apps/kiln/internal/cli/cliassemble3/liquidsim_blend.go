package cliassemble3

import (
	"flag"
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendsim"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneboids"
)

// blendLiquidFlags are the liquidsim flags a .blend file's liquid simulation stands for when they are not given.
type blendLiquidFlags struct {
	roles                   map[string]string
	resolution, frames, fps *int
	gravity, velocity       *string
	viscosity               *float64
	// actions move the effectors, from start seconds into them (blendsim.LiquidScene).
	actions []string
	start   float64
}

// apply reads the liquid simulation of the .blend file at path and sets the flags fs was not given from it, returning what kiln liquidsim approximates or leaves out; it changes nothing when the file has no liquid domain.
func (b *blendLiquidFlags) apply(path string, fs *flag.FlagSet) ([]string, error) {
	sc, err := blendsim.ReadFile(path)
	if err != nil {
		return nil, err
	}
	ls, notes := blendsim.ReadLiquid(sc)
	if ls == nil {
		return notes, nil
	}
	given := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { given[f.Name] = true })
	b.roles, b.actions = ls.Roles, ls.Actions
	b.start = float64(ls.Start) / ls.FPS
	clamp := func(name string, v, lo, hi int) int {
		if v < lo || v > hi {
			c := min(max(v, lo), hi)
			notes = append(notes, fmt.Sprintf("the domain's %s, %d, is outside kiln liquidsim's %d to %d and is clamped to %d", name, v, lo, hi, c))
			return c
		}
		return v
	}
	if !given["resolution"] {
		*b.resolution = clamp("resolution", ls.Resolution, sceneboids.MinLiquidResolution, sceneboids.MaxLiquidResolution)
	}
	if !given["frames"] {
		*b.frames = clamp("frame range", ls.Frames, 1, sceneboids.MaxLiquidFrames)
	}
	if !given["fps"] {
		fps := int(math.Round(ls.FPS))
		if float64(fps) != ls.FPS {
			notes = append(notes, fmt.Sprintf("the scene's frame rate, %.6g, is rounded to %d", ls.FPS, fps))
		}
		*b.fps = clamp("frame rate", fps, 1, sceneboids.MaxLiquidFPS)
	}
	if !given["gravity"] {
		*b.gravity = vecFlag(ls.Gravity)
	}
	if !given["viscosity"] {
		*b.viscosity = ls.Viscosity
	}
	if !given["velocity"] && ls.Velocity != nil {
		*b.velocity = vecFlag(*ls.Velocity)
	}
	return notes, nil
}

// vecFlag formats v as an x,y,z flag value that parses back to v exactly.
func vecFlag(v [3]float64) string { return fmt.Sprintf("%g,%g,%g", v[0], v[1], v[2]) }

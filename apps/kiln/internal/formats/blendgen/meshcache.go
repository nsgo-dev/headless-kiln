package blendgen

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// Mesh Cache modifier settings.
const (
	cacheMDD          = 1
	cachePC2          = 2
	cacheTimeFrame    = 0
	cacheTimeSeconds  = 1
	cacheTimeFactor   = 2
	cachePlayCustom   = 1
	cacheInterpNone   = 0
	cacheIntegrate    = 1
	cacheInvertGroup  = 1
	cacheAxisNegative = 3
)

// MeshCache is Blender's Mesh Cache modifier: it moves the vertices to a frame of an MDD or PC2 point cache the file names, read through md.Open.
//
// The frame read is, playing with the scene, the scene frame (Frame mode) or its time in seconds (Time and Factor modes) times Frame Scale less Frame Start, and in Custom play the evaluation frame, time or factor as it is. A frame is the cache frame of that index; a time is found among an MDD's frame times, and for a PC2 the frame of the time divided by the frame rate, less the file's start, over its sampling rate; a factor is the fraction of the cache's frame count. Linear interpolation blends the two frames around the index and None takes the nearest; either holds at the cache's first and last frames. The cache's positions are turned from its forward and up axes into Blender's (Y forward, Z up), the flipped axes are negated, and the vertices move from where the modifiers before put them towards the result by the factor times the vertex group's weight. Integrate adds the cache's offset from the mesh's own positions to where the modifiers before put them, which kiln evaluates only when they have not moved them.
func MeshCache(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	v := md.Value
	var format string
	switch v.Int("type") {
	case cacheMDD:
		format = authorbuild.MeshCacheMDD
	case cachePC2:
		format = authorbuild.MeshCachePC2
	default:
		return nil, fmt.Errorf("cache format %d is not evaluated", v.Int("type"))
	}
	path := v.String("filepath")
	if md.Open == nil {
		return nil, fmt.Errorf("the cache %s is not read: files beside the .blend are not open to the import", path)
	}
	data, err := md.Open(path)
	if err != nil {
		return nil, fmt.Errorf("the cache %s cannot be read: %w", path, err)
	}
	c, err := authorbuild.ParseMeshCache(data, format)
	if err != nil {
		return nil, err
	}
	if c.Points != len(m.Positions) || len(c.Frames) == 0 {
		return nil, fmt.Errorf("the cache %s holds %d points in %d frames for a mesh of %d vertices", path, c.Points, len(c.Frames), len(m.Positions))
	}
	idx, err := cacheIndex(v, c, md)
	if err != nil {
		return nil, err
	}
	n := len(c.Frames)
	idx = min(max(idx, 0), float64(n-1))
	lo, hi, t := int(math.Floor(idx)), int(math.Ceil(idx)), idx-math.Floor(idx)
	if v.Int("interp") == cacheInterpNone {
		lo = int(math.Floor(idx + 0.5))
		hi, t = lo, 0
	}
	fw, up := cacheAxis(v.Int("forward_axis")), cacheAxis(v.Int("up_axis"))
	if fw == nil || up == nil || dot(fw, up) != 0 {
		return nil, errors.New("the cache's forward and up axes are not two different axes")
	}
	right := cross(fw, up)
	flip := v.Int("flip_axis")
	integrate := v.Int("deform_mode") == cacheIntegrate
	if integrate && !slices.Equal(m.Positions, o.Mesh.Positions) {
		return nil, errors.New("integrate after modifiers that move the vertices is not evaluated")
	}
	factor := v.Float("factor")
	ws := groupWeights(o, m, v.String("defgrp_name"), v.Int("flag")&cacheInvertGroup != 0)
	out := *m
	// The cache sets the positions, so shape keys made against the mesh's own no longer apply.
	out.ShapeKeys = nil
	out.Positions = make([][3]float32, len(m.Positions))
	for i, p := range m.Positions {
		a, b := c.Frames[lo][i], c.Frames[hi][i]
		x := float64(a[0])*(1-t) + float64(b[0])*t
		y := float64(a[1])*(1-t) + float64(b[1])*t
		z := float64(a[2])*(1-t) + float64(b[2])*t
		var q [3]float64
		for k := range 3 {
			q[k] = x*right[k] + y*fw[k] + z*up[k]
		}
		for k := range 3 {
			if flip&(1<<k) != 0 {
				q[k] = -q[k]
			}
		}
		w := factor
		if ws != nil {
			w *= ws[i]
		}
		from := f64(p)
		for k := range 3 {
			out.Positions[i][k] = float32(from[k] + (q[k]-from[k])*w)
		}
	}
	return &out, nil
}

// cacheIndex is the cache frame, fractional, that v reads at the scene's frame.
func cacheIndex(v blend.Value, c *authorbuild.MeshCache, md blend.Modifier) (float64, error) {
	custom := v.Int("play_mode") == cachePlayCustom
	n := float64(len(c.Frames))
	value := func(scene, eval float64) float64 {
		if custom {
			return eval
		}
		return scene*v.Float("frame_scale") - v.Float("frame_start")
	}
	switch v.Int("time_mode") {
	case cacheTimeFrame:
		return value(frame(md), v.Float("eval_frame")), nil
	case cacheTimeFactor:
		return value(frame(md)/fps(md), v.Float("eval_factor")) * n, nil
	case cacheTimeSeconds:
		t := value(frame(md)/fps(md), v.Float("eval_time"))
		if c.Format == authorbuild.MeshCachePC2 {
			if c.SampleRate == 0 {
				return 0, errors.New("the PC2 cache's sampling rate is 0")
			}
			return (t/fps(md) - c.StartFrame) / c.SampleRate, nil
		}
		return timeIndex(c.Times, t), nil
	}
	return 0, fmt.Errorf("time mode %d is not evaluated", v.Int("time_mode"))
}

// timeIndex is where t falls among increasing times, as a fractional index, held at the first and last.
func timeIndex(times []float64, t float64) float64 {
	i := sort.SearchFloat64s(times, t)
	switch {
	case i == 0:
		return 0
	case i >= len(times):
		return float64(len(times) - 1)
	}
	a, b := times[i-1], times[i]
	if b <= a {
		return float64(i)
	}
	return float64(i-1) + (t-a)/(b-a)
}

// cacheAxis is the unit vector of a Mesh Cache axis setting: X, Y or Z, then -X, -Y or -Z.
func cacheAxis(a int64) []float64 {
	if a < 0 || a > 5 {
		return nil
	}
	out := make([]float64, 3)
	out[a%3] = 1
	if a >= cacheAxisNegative {
		out[a%3] = -1
	}
	return out
}

func dot(a, b []float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func cross(a, b []float64) []float64 {
	return []float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

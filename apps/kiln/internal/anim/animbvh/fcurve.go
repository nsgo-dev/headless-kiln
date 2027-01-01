package animbvh

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// EnvelopePoint is one control point (Time in seconds, Weight multiplier) of a weight over time.
type EnvelopePoint struct {
	Time   float64 `json:"time"`
	Weight float64 `json:"weight"`
}

// ParseEnvelope parses "t0:w0,t1:w1,..." into piecewise-linear EnvelopePoint control points.
func ParseEnvelope(s string) ([]EnvelopePoint, error) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return nil, errors.New("envelope must be a comma-separated list of time:weight pairs, e.g. 0:0,0.2:1,0.8:1,1:0")
	}
	parts := strings.Split(trimmed, ",")
	pts := make([]EnvelopePoint, 0, len(parts))
	for _, raw := range parts {
		tok := strings.TrimSpace(raw)
		tStr, wStr, ok := strings.Cut(tok, ":")
		if !ok {
			return nil, fmt.Errorf("envelope: expected time:weight pair, got %q", tok)
		}
		tv, err := strconv.ParseFloat(strings.TrimSpace(tStr), 64)
		if err != nil || math.IsNaN(tv) || math.IsInf(tv, 0) || tv < 0 {
			return nil, fmt.Errorf("envelope: invalid time %q (must be finite and >= 0)", strings.TrimSpace(tStr))
		}
		wv, err := strconv.ParseFloat(strings.TrimSpace(wStr), 64)
		if err != nil || math.IsNaN(wv) || math.IsInf(wv, 0) {
			return nil, fmt.Errorf("envelope: invalid weight %q (must be finite)", strings.TrimSpace(wStr))
		}
		if len(pts) > 0 && tv < pts[len(pts)-1].Time {
			return nil, fmt.Errorf("envelope: times must be non-decreasing (%g after %g)", tv, pts[len(pts)-1].Time)
		}
		pts = append(pts, EnvelopePoint{Time: tv, Weight: wv})
	}
	return pts, nil
}

// ParseRotLimits parses "minX,maxX,minY,maxY,minZ,maxZ" in degrees.
func ParseRotLimits(s string) ([6]float64, error) {
	var lim [6]float64
	parts := strings.Split(s, ",")
	if len(parts) != 6 {
		return lim, fmt.Errorf("limit-rot must be minX,maxX,minY,maxY,minZ,maxZ in degrees, got %q", s)
	}
	for i, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return lim, fmt.Errorf("limit-rot: invalid angle %q", strings.TrimSpace(p))
		}
		lim[i] = v
	}
	if lim[0] > lim[1] || lim[2] > lim[3] || lim[4] > lim[5] {
		return lim, fmt.Errorf("limit-rot: min must be <= max on each axis, got %v", lim)
	}
	return lim, nil
}

// gaussianWeights returns a normalized symmetric Gaussian kernel of length 2*radius+1.
func gaussianWeights(radius int) []float64 {
	sigma := max(1.0, float64(radius)/2.0)
	w := make([]float64, 2*radius+1)
	var sum float64
	for d := -radius; d <= radius; d++ {
		v := math.Exp(-0.5 * float64(d*d) / (sigma * sigma))
		w[d+radius] = v
		sum += v
	}
	for i := range w {
		w[i] /= sum
	}
	return w
}

// smoothSampledClip applies Gaussian smoothing to masked joints over iterations passes, preserving the first and last frames.
func SmoothSampledClip(c *animcore.SampledClip, masked []bool, iterations, window int) {
	n := len(c.Frames)
	if n < 3 {
		return
	}
	radius := window / 2
	kernel := gaussianWeights(radius)
	joints := len(c.Frames[0])

	for range iterations {
		next := make([][]math3d.Transform, n)
		next[0] = slices.Clone(c.Frames[0])
		next[n-1] = slices.Clone(c.Frames[n-1])
		for k := 1; k < n-1; k++ {
			row := slices.Clone(c.Frames[k])
			for j := range joints {
				if !masked[j] {
					continue
				}
				var px, py, pz float64
				var sx, sy, sz float64
				var qx, qy, qz, qw float64
				ref := c.Frames[k][j].Rot.Norm()
				var wsum float64
				for d := -radius; d <= radius; d++ {
					idx := min(n-1, max(0, k+d))
					w := kernel[d+radius]
					wsum += w
					tr := c.Frames[idx][j]
					px += w * float64(tr.Pos.X)
					py += w * float64(tr.Pos.Y)
					pz += w * float64(tr.Pos.Z)
					sx += w * float64(tr.Scale.X)
					sy += w * float64(tr.Scale.Y)
					sz += w * float64(tr.Scale.Z)
					q := tr.Rot.Norm()
					if ref.Dot(q) < 0 {
						q = math3d.Quat{X: -q.X, Y: -q.Y, Z: -q.Z, W: -q.W}
					}
					qx += w * float64(q.X)
					qy += w * float64(q.Y)
					qz += w * float64(q.Z)
					qw += w * float64(q.W)
				}
				inv := 1.0 / wsum
				row[j].Pos = math3d.Vec3{X: float32(px * inv), Y: float32(py * inv), Z: float32(pz * inv)}
				row[j].Scale = math3d.Vec3{X: float32(sx * inv), Y: float32(sy * inv), Z: float32(sz * inv)}
				avg := math3d.Quat{X: float32(qx), Y: float32(qy), Z: float32(qz), W: float32(qw)}.Norm()
				// Geodesic refinement step on SO(3) via weighted tangent-space log/exp around avg.
				var tx, ty, tz float64
				for d := -radius; d <= radius; d++ {
					idx := min(n-1, max(0, k+d))
					w := kernel[d+radius] * inv
					q := c.Frames[idx][j].Rot.Norm()
					rel := avg.Inverse().Mul(q).Norm()
					if rel.W < 0 {
						rel = math3d.Quat{X: -rel.X, Y: -rel.Y, Z: -rel.Z, W: -rel.W}
					}
					vlen := math.Sqrt(float64(rel.X)*float64(rel.X) + float64(rel.Y)*float64(rel.Y) + float64(rel.Z)*float64(rel.Z))
					if vlen > 1e-7 {
						angle := 2.0 * math.Atan2(vlen, float64(rel.W))
						scale := w * angle / vlen
						tx += scale * float64(rel.X)
						ty += scale * float64(rel.Y)
						tz += scale * float64(rel.Z)
					}
				}
				tlen := math.Sqrt(tx*tx + ty*ty + tz*tz)
				if tlen > 1e-7 {
					axis := math3d.Vec3{X: float32(tx / tlen), Y: float32(ty / tlen), Z: float32(tz / tlen)}
					avg = avg.Mul(math3d.QuatFromAxisAngle(axis, float32(tlen))).Norm()
				}
				row[j].Rot = avg
			}
			next[k] = row
		}
		c.Frames = next
	}
}

// SampleMorphsForCurve adds the morph weights of animation ai to out, sampled at times.
func SampleMorphsForCurve(out *scenecore4.GLBNodeAnimation, doc *gltf.Document, ai int, times []float64) {
	src := &doc.Animations[ai]
	var nodes []int
	for _, ch := range src.Channels {
		if ch.Path == gltf.PathWeights && !slices.Contains(nodes, ch.TargetNode) {
			nodes = append(nodes, ch.TargetNode)
		}
	}
	for _, node := range nodes {
		rest := gltf.ResolveWeights(doc, node)
		width := len(rest)
		if width == 0 {
			continue
		}
		ch := scenecore2.GLBNodeChannel{Node: node, Path: "weights", Values: make([]float32, 0, width*len(times))}
		var buf []float32
		for _, t := range times {
			var ok bool
			buf, ok = gltf.SampleMorphWeights(*src, node, float32(t), buf)
			if !ok {
				buf = append(buf[:0], rest...)
			}
			ch.Values = append(ch.Values, buf...)
		}
		out.Channels = append(out.Channels, ch)
	}
}

func ReadQuat(values []float32, k int) math3d.Quat {
	o := k * 4
	return math3d.Quat{X: values[o], Y: values[o+1], Z: values[o+2], W: values[o+3]}
}

func ReadVec3(values []float32, k int) math3d.Vec3 {
	o := k * 3
	return math3d.Vec3{X: values[o], Y: values[o+1], Z: values[o+2]}
}

// ParseNLAInfluence parses influence keys written as ParseEnvelope's "time:value,time:value,..." (";" also separates keys) with values in [0, 1].
func ParseNLAInfluence(spec string) ([]animcore.NLAInfluenceKey, error) {
	pts, err := ParseEnvelope(strings.ReplaceAll(spec, ";", ","))
	if err != nil {
		return nil, err
	}
	keys := make([]animcore.NLAInfluenceKey, len(pts))
	for i, p := range pts {
		if p.Weight < 0 || p.Weight > 1 {
			return nil, fmt.Errorf("influence key %g:%g: value must be in [0, 1]", p.Time, p.Weight)
		}
		keys[i] = animcore.NLAInfluenceKey{Time: p.Time, Value: p.Weight}
	}
	return keys, nil
}

// Package vantage lists the places a player sees a level from, the viewpoints -visible-from culls by: given points, the scene's cameras, the floors of a navigation mesh or those kiln playbounds finds the player reaches, sampled on a grid at eye heights, and a ground plane the player never goes below.
package vantage

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/navarea"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/playbounds"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Source kinds.
const (
	Points     = "points"
	Cameras    = "cameras"
	NavMesh    = "navmesh"
	Playbounds = "playbounds"
	Ground     = "ground"
)

// Defaults for Sampling.
const (
	DefaultSpacing = 2.0
	DefaultEye     = 1.7
)

// Source is one -visible-from value.
type Source struct {
	Kind string
	// Points are the inline points of a Points source.
	Points [][3]float64
	// File is the points file of a Points source, or the kiln navmesh -o file of a NavMesh one, read by Resolve.
	File string
	// Height is a Ground source's plane height; nil puts it at the model's lowest point.
	Height *float64
}

// Floors reports whether s samples floors, so Sampling applies to it.
func (s Source) Floors() bool { return s.Kind == NavMesh || s.Kind == Playbounds }

// ParseSource reads one -visible-from value: cameras, playbounds, navmesh or navmesh:<file.json>, ground or ground:<height>, x,y,z;x,y,z;... or a points file.
func ParseSource(s string) (Source, error) {
	v := strings.TrimSpace(s)
	kind, arg, hasArg := strings.Cut(v, ":")
	switch strings.ToLower(kind) {
	case Cameras, Playbounds:
		if hasArg {
			return Source{}, fmt.Errorf("%s takes no argument, got %q", kind, v)
		}
		return Source{Kind: strings.ToLower(kind)}, nil
	case NavMesh:
		if hasArg && strings.TrimSpace(arg) == "" {
			return Source{}, fmt.Errorf("navmesh: wants a kiln navmesh -o file after the colon")
		}
		return Source{Kind: NavMesh, File: strings.TrimSpace(arg)}, nil
	case Ground:
		if !hasArg {
			return Source{Kind: Ground}, nil
		}
		h, err := strconv.ParseFloat(strings.TrimSpace(arg), 64)
		if err != nil || math.IsNaN(h) || math.IsInf(h, 0) {
			return Source{}, fmt.Errorf("ground:%s wants a finite plane height", arg)
		}
		return Source{Kind: Ground, Height: &h}, nil
	case "":
		return Source{}, errors.New("wants cameras, playbounds, navmesh, ground, points x,y,z;... or a points file")
	}
	if pts, err := parsePoints(v, ";"); err == nil {
		return Source{Kind: Points, Points: pts}, nil
	}
	return Source{Kind: Points, File: v}, nil
}

// parsePoints reads x,y,z points separated by sep (or whitespace-separated coordinates), skipping empty entries.
func parsePoints(s, sep string) ([][3]float64, error) {
	var out [][3]float64
	for _, raw := range strings.Split(s, sep) {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		fields := strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' })
		if len(fields) != 3 {
			return nil, fmt.Errorf("want x,y,z, got %q", raw)
		}
		var p [3]float64
		for i, f := range fields {
			v, err := strconv.ParseFloat(f, 64)
			if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
				return nil, fmt.Errorf("invalid coordinate %q", f)
			}
			p[i] = v
		}
		out = append(out, p)
	}
	if len(out) == 0 {
		return nil, errors.New("no points")
	}
	return out, nil
}

// readPoints reads a points file: JSON, an array of [x,y,z] or an object whose "points" holds one, or text with one x,y,z per line and # comments.
func readPoints(path string) ([][3]float64, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if t := bytes.TrimSpace(data); len(t) > 0 && (t[0] == '[' || t[0] == '{') {
		var pts [][3]float64
		if t[0] == '{' {
			var doc struct {
				Points [][3]float64 `json:"points"`
			}
			err = json.Unmarshal(t, &doc)
			pts = doc.Points
		} else {
			err = json.Unmarshal(t, &pts)
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if len(pts) == 0 {
			return nil, fmt.Errorf("%s: no points", path)
		}
		return pts, nil
	}
	var lines []string
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line, _, _ := strings.Cut(sc.Text(), "#")
		lines = append(lines, line)
	}
	pts, err := parsePoints(strings.Join(lines, "\n"), "\n")
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return pts, nil
}

// Sampling says where on a floor a player's eyes are: a grid of Spacing metres, at each of Eyes metres above the floor.
type Sampling struct {
	Spacing float64
	Eyes    []float64
}

// Resolved are the viewpoints of every source and the ground plane, as scenemeshvisible.Options take them.
type Resolved struct {
	Eyes           [][3]float64
	Ground         *float64
	GroundAtBottom bool
}

// Resolve turns srcs into viewpoints in sc's world space. The floors of a navigation mesh are sampled at the grid points of smp.Spacing inside each polygon and at its centroid, so a small polygon still has one, each lifted by every eye height; playbounds keeps the polygons of the regions the player reaches from the largest one with playbounds' default abilities, so a room without a way in, or a roof too high to climb, is never seen from.
func Resolve(sc *sceneclothedit1.Scene, srcs []Source, smp Sampling) (Resolved, error) {
	var out Resolved
	seen := map[[3]int64]bool{}
	add := func(p [3]float64) {
		k := [3]int64{int64(math.Round(p[0] * 1e6)), int64(math.Round(p[1] * 1e6)), int64(math.Round(p[2] * 1e6))}
		if !seen[k] {
			seen[k] = true
			out.Eyes = append(out.Eyes, p)
		}
	}
	for _, s := range srcs {
		switch s.Kind {
		case Points:
			pts := s.Points
			if s.File != "" {
				var err error
				if pts, err = readPoints(s.File); err != nil {
					return out, err
				}
			}
			for _, p := range pts {
				add(p)
			}
		case Cameras:
			n := 0
			if sc != nil && sc.Built != nil {
				for _, c := range sc.Built.Cameras {
					if c == nil || c.Node == nil {
						continue
					}
					p := c.Node.WorldMatrix().TransformPoint(math3d.Vec3{})
					add([3]float64{float64(p.X), float64(p.Y), float64(p.Z)})
					n++
				}
			}
			if n == 0 {
				return out, errors.New("cameras: the input has no camera")
			}
		case Ground:
			if out.Ground != nil || out.GroundAtBottom {
				return out, errors.New("ground: given twice")
			}
			if s.Height == nil {
				out.GroundAtBottom = true
			} else {
				h := *s.Height
				out.Ground = &h
			}
		case NavMesh, Playbounds:
			nm, keep, err := floors(sc, s)
			if err != nil {
				return out, err
			}
			n := len(out.Eyes)
			for _, p := range sampleFloors(nm, keep, smp) {
				add(p)
			}
			if len(out.Eyes) == n {
				return out, fmt.Errorf("%s: no walkable floor to stand on", s.Kind)
			}
		default:
			return out, fmt.Errorf("unknown source %q", s.Kind)
		}
	}
	return out, nil
}

// floors returns the navigation mesh of a NavMesh or Playbounds source and which of its regions to stand on. The one it builds leaves out liquids and what lies too deep under them.
func floors(sc *sceneclothedit1.Scene, s Source) (*scenescatter.NavMeshData, func(region int) bool, error) {
	all := func(int) bool { return true }
	if s.Kind == NavMesh && s.File != "" {
		data, err := os.ReadFile(s.File)
		if err != nil {
			return nil, nil, err
		}
		nm := &scenescatter.NavMeshData{}
		if err := json.Unmarshal(data, nm); err != nil {
			return nil, nil, fmt.Errorf("navmesh:%s: %w", s.File, err)
		}
		return nm, all, nil
	}
	in, err := sceneobject.NavMeshInputOf(sc)
	if err != nil {
		return nil, nil, err
	}
	o := playbounds.DefaultOptions()
	nav := o.Nav
	nav.MaxPolyVerts = scenescatter.DefaultNavMaxPolyVerts
	nav.MergeMaxAngleDeg = scenescatter.DefaultNavMergeMaxAngleDeg
	nav.AgentRadius = o.AgentRadius
	kinds, _ := navarea.Ground(in, nil)
	nm, err := sceneobject.BuildNavMeshGround(in.Tris, kinds, nav)
	if err != nil {
		return nil, nil, err
	}
	if s.Kind == NavMesh || len(nm.Polys) == 0 {
		return nm, all, nil
	}
	res, err := playbounds.Analyze(in.Tris, nm, o)
	if err != nil {
		return nil, nil, err
	}
	reach := map[int]bool{}
	for _, r := range res.Regions {
		reach[r.ID] = r.Reachable
	}
	return nm, func(region int) bool { return reach[region] }, nil
}

// sampleFloors returns the viewpoints over the polygons of nm in the regions keep accepts: the centroid and the points of the world-aligned grid of smp.Spacing inside each polygon, raised onto its plane and then by each eye height.
func sampleFloors(nm *scenescatter.NavMeshData, keep func(region int) bool, smp Sampling) [][3]float64 {
	spacing := smp.Spacing
	if !(spacing > 0) {
		spacing = DefaultSpacing
	}
	eyes := smp.Eyes
	if len(eyes) == 0 {
		eyes = []float64{DefaultEye}
	}
	var out [][3]float64
	for _, p := range nm.Polys {
		if !keep(p.RegionID) || len(p.Vertices) < 3 || math.Abs(p.Normal[1]) < 1e-6 {
			continue
		}
		vs := make([][3]float64, 0, len(p.Vertices))
		for _, vi := range p.Vertices {
			if vi >= 0 && vi < len(nm.Vertices) {
				vs = append(vs, nm.Vertices[vi])
			}
		}
		if len(vs) < 3 {
			continue
		}
		planeY := func(x, z float64) float64 {
			c, n := p.Centroid, p.Normal
			return c[1] - (n[0]*(x-c[0])+n[2]*(z-c[2]))/n[1]
		}
		floor := [][2]float64{{p.Centroid[0], p.Centroid[2]}}
		lo, hi := [2]float64{math.Inf(1), math.Inf(1)}, [2]float64{math.Inf(-1), math.Inf(-1)}
		for _, v := range vs {
			lo = [2]float64{math.Min(lo[0], v[0]), math.Min(lo[1], v[2])}
			hi = [2]float64{math.Max(hi[0], v[0]), math.Max(hi[1], v[2])}
		}
		for ix := math.Ceil(lo[0] / spacing); ix*spacing <= hi[0]; ix++ {
			for iz := math.Ceil(lo[1] / spacing); iz*spacing <= hi[1]; iz++ {
				if x, z := ix*spacing, iz*spacing; insideXZ(vs, x, z) {
					floor = append(floor, [2]float64{x, z})
				}
			}
		}
		for _, f := range floor {
			y := planeY(f[0], f[1])
			for _, h := range eyes {
				out = append(out, [3]float64{f[0], y + h, f[1]})
			}
		}
	}
	return out
}

// insideXZ reports whether (x, z) lies in the convex polygon vs seen from above, either winding, its edges included.
func insideXZ(vs [][3]float64, x, z float64) bool {
	sign := 0.0
	for i := range vs {
		a, b := vs[i], vs[(i+1)%len(vs)]
		c := (b[0]-a[0])*(z-a[2]) - (b[2]-a[2])*(x-a[0])
		if c == 0 {
			continue
		}
		if sign == 0 {
			sign = c
		} else if (c > 0) != (sign > 0) {
			return false
		}
	}
	return true
}

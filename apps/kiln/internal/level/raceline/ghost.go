package raceline

import (
	"fmt"
	"math"
	"sort"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenespline"
	"github.com/nsgo-dev/nsgo-game/pkg/vehicle3d"
)

// maxGhostFrames is the most frames vehicle3d reads in a ghost, an hour at 60 Hz. vehicle3d keeps its own limit unexported (https://github.com/nsgo-dev/nsgo-game/issues/4456), so Ghost mirrors it to refuse a lap with too many frames before building it.
const maxGhostFrames = 60 * 60 * 60

// GhostOptions shape the vehicle3d ghost lap Ghost writes.
type GhostOptions struct {
	// Name labels the ghost.
	Name string
	// Rate is the game's fixed step rate in steps per second and Interval the steps between frames.
	Rate, Interval int
	// RideHeight raises the chassis' centre of mass above the road along its normal, in metres.
	RideHeight float64
}

// Ghost drives the line's speed profile as an NSGo Game vehicle3d ghost: the chassis pose every Interval steps, facing -Z along the line with +Y on the road's normal, and a last frame on the finish line at LapSteps, the lap time in whole steps. The profile's time is stretched by under half a step so the lap ends on a step.
func (l *Line) Ghost(opt GhostOptions) (*vehicle3d.Ghost, error) {
	if opt.Rate <= 0 || opt.Interval < 1 {
		return nil, fmt.Errorf("ghost rate %d and interval %d must be > 0", opt.Rate, opt.Interval)
	}
	if !finite(opt.RideHeight) {
		return nil, fmt.Errorf("ride height %v is not finite", opt.RideHeight)
	}
	steps := math.Round(l.LapTime * float64(opt.Rate))
	if !(steps <= math.MaxInt32) {
		return nil, fmt.Errorf("a %.0f s lap at %d steps per second overflows the ghost's step count", l.LapTime, opt.Rate)
	}
	lapSteps := max(2, int(steps))
	frames := (lapSteps+opt.Interval-1)/opt.Interval + 1
	if frames > maxGhostFrames {
		return nil, fmt.Errorf("a %.1f s lap at %d steps per second, a frame every %d steps, needs %d ghost frames, more than vehicle3d's %d; raise the interval or lower the rate", l.LapTime, opt.Rate, opt.Interval, frames, maxGhostFrames)
	}
	g := &vehicle3d.Ghost{Version: vehicle3d.GhostVersion, Name: opt.Name, Rate: opt.Rate, Interval: opt.Interval, LapSteps: lapSteps, Frames: make([]vehicle3d.GhostFrame, 0, frames)}
	var prev [4]float64
	for f := range frames {
		step := min(f*opt.Interval, lapSteps)
		pos, rot := l.pose(float64(step) / float64(lapSteps) * l.LapTime)
		pos = pos.add(vec(rot[1]).scale(opt.RideHeight))
		q := frameQuat(rot[0], rot[1], rot[2])
		// Keep neighbouring frames in one hemisphere so playback slerps the short way round.
		if f > 0 && q[0]*prev[0]+q[1]*prev[1]+q[2]*prev[2]+q[3]*prev[3] < 0 {
			q = [4]float64{-q[0], -q[1], -q[2], -q[3]}
		}
		prev = q
		g.Frames = append(g.Frames, vehicle3d.GhostFrame{
			P: [3]float32{float32(pos[0]), float32(pos[1]), float32(pos[2])},
			R: [4]float32{float32(q[0]), float32(q[1]), float32(q[2]), float32(q[3])},
		})
	}
	if err := g.Validate(); err != nil {
		return nil, err
	}
	return g, nil
}

// pose returns the line's point at time t into the lap and the car's axes there: right, up and backward (+Z), as vehicle3d cars face -Z.
func (l *Line) pose(t float64) (vec, [3]vec) {
	st := l.Stations
	n := len(st)
	i := sort.Search(n, func(i int) bool { return st[i].Time > t }) - 1
	i = max(i, 0)
	j := (i + 1) % n
	t1 := l.LapTime
	if j != 0 {
		t1 = st[j].Time
	}
	u := 0.0
	if t1 > st[i].Time {
		u = min(max((t-st[i].Time)/(t1-st[i].Time), 0), 1)
	}
	pos := lerp(st[i].Position, st[j].Position, u)
	fwd := lerp(st[i].Tangent, st[j].Tangent, u).norm()
	up := lerp(st[i].Up, st[j].Up, u)
	up = up.sub(fwd.scale(up.dot(fwd))).norm()
	right := fwd.cross(up)
	return pos, [3]vec{right, up, fwd.scale(-1)}
}

// Waypoints writes the line in kiln track -waypoints' format, so kiln pathexport turns it into an engine spline: each station's point, direction, the road's right and up, the line's curvature, the track's banking, the width of road centred on the point, the speed as a fraction of the top speed, and the stations the gates pass through as checkpoints, counting those stations rather than the gates, since gates the line crosses on one segment share its first station.
func (l *Line) Waypoints() scenespline.TrackWaypointsFile {
	cp := map[int]bool{}
	for _, c := range l.Checkpoints {
		cp[c.Station] = true
	}
	out := scenespline.TrackWaypointsFile{
		Version:         1,
		Layout:          l.Layout,
		Theme:           l.Theme,
		Closed:          true,
		LapLength:       l.LapLength,
		CheckpointCount: len(cp),
		Waypoints:       make([]scenespline.TrackWaypoint, len(l.Stations)),
	}
	for i, st := range l.Stations {
		fwd, up := vec(st.Tangent), vec(st.Up)
		frac := 0.0
		if l.TopSpeed > 0 {
			frac = round6(st.Speed / l.TopSpeed)
		}
		// The width is the road centred on the line's point, twice its distance to the nearer edge, so a track read back from the file stays on the real road. A line touching an edge keeps the format's smallest width, since FromWaypoints reads a width of 0 as unset.
		width := max(1e-6, round6(2*(st.HalfWidth-math.Abs(st.Offset))))
		out.TrackWidth = max(out.TrackWidth, width)
		out.MaxBankDeg = max(out.MaxBankDeg, math.Abs(st.BankDeg))
		out.Waypoints[i] = scenespline.TrackWaypoint{
			Index:                  i,
			S:                      st.S,
			Position:               st.Position,
			Tangent:                st.Tangent,
			Right:                  round6v(fwd.cross(up).norm()),
			Up:                     st.Up,
			Curvature:              st.Curvature,
			BankDeg:                st.BankDeg,
			SuggestedSpeedFraction: frac,
			Width:                  width,
			IsCheckpoint:           cp[i],
		}
	}
	return out
}

// FromWaypoints reads a closed track's centreline from kiln track -waypoints' file; a waypoint without a width takes the file's track width.
func FromWaypoints(f scenespline.TrackWaypointsFile) (Track, error) {
	if !f.Closed {
		return Track{}, fmt.Errorf("the waypoints are not a closed circuit")
	}
	t := Track{Layout: f.Layout, Theme: f.Theme, Points: make([]TrackPoint, len(f.Waypoints))}
	for i, w := range f.Waypoints {
		width := w.Width
		if width == 0 {
			width = f.TrackWidth
		}
		t.Points[i] = TrackPoint{Pos: w.Position, Right: w.Right, Up: w.Up, Width: width, BankDeg: w.BankDeg}
	}
	return t, nil
}

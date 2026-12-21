// Package raceline is kiln raceline's engine: the minimum-curvature racing line of a closed track within its width, the speed profile a car with friction, acceleration and braking limits drives along it, the lap time, checkpoint gates across the track, and the lap as an NSGo Game vehicle3d ghost.
package raceline

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/vehicle3d"
)

// Version is the raceline document's schema version.
const Version = 1

// Gravity is the gravitational acceleration the speed profile uses, in m/s².
const Gravity = 9.81

// MinSpeed floors every station's speed limit in m/s, so a station no grip can hold, such as a bank too steep to stand on, still has a finite lap time.
const MinSpeed = 0.5

// MaxStations bounds the stations a lap is resampled to.
const MaxStations = 10000

// TrackPoint is one sample of a closed track's centreline.
type TrackPoint struct {
	// Pos is the centreline point on the road surface.
	Pos [3]float64
	// Right points across the road to the driver's right, along the surface.
	Right [3]float64
	// Up is the road surface normal.
	Up [3]float64
	// Width is the drivable width, edge to edge, in metres.
	Width float64
	// BankDeg is the road's banking in degrees, carried to the line's waypoints.
	BankDeg float64
}

// Track is a closed circuit's centreline in driving order; the first point is not repeated at the end.
type Track struct {
	// Layout and Theme label the source, such as kiln track's layout and theme.
	Layout, Theme string
	Points        []TrackPoint
}

// Limits are the car limits the speed profile respects.
type Limits struct {
	// Friction is the tyre friction coefficient: grip is Friction times the load.
	Friction float64 `json:"friction"`
	// Accel is the largest forward acceleration in m/s², reached when no grip goes to cornering.
	Accel float64 `json:"accel"`
	// Brake is the largest deceleration in m/s², reached when no grip goes to cornering.
	Brake float64 `json:"brake"`
	// MaxSpeed is the top speed in m/s.
	MaxSpeed float64 `json:"maxSpeed"`
}

// CarLimits reads a vehicle3d car's limits: the mean wheel friction, engine and brake force over mass, and its maximum speed, each rounded to 6 decimals so a value the YAML gives as 1.2 is not 1.2000000476837158 after its float32.
func CarLimits(cfg vehicle3d.Config) Limits {
	mu := 0.0
	for _, w := range cfg.Wheels {
		mu += float64(w.Friction)
	}
	if len(cfg.Wheels) > 0 {
		mu /= float64(len(cfg.Wheels))
	}
	return Limits{
		Friction: round6(mu),
		Accel:    round6(float64(cfg.EngineForce) / float64(cfg.Mass)),
		Brake:    round6(float64(cfg.BrakeForce) / float64(cfg.Mass)),
		MaxSpeed: round6(float64(cfg.MaxSpeed)),
	}
}

// CarHalfWidth is half a vehicle3d car's width, to 6 decimals: its chassis box or its widest wheel anchor, whichever reaches further.
func CarHalfWidth(cfg vehicle3d.Config) float64 {
	w := float64(cfg.ChassisHalfExtents[0])
	for _, wh := range cfg.Wheels {
		w = max(w, math.Abs(float64(wh.Anchor[0])))
	}
	return round6(w)
}

// CarRideHeight is the height of a vehicle3d car's centre of mass above flat ground at rest, to 6 decimals: each wheel's anchor depth, rest length and radius, less the suspension's static compression under an even share of the weight, averaged over the wheels.
func CarRideHeight(cfg vehicle3d.Config) float64 {
	if len(cfg.Wheels) == 0 {
		return 0
	}
	load := float64(cfg.Mass) * Gravity / float64(len(cfg.Wheels))
	h := 0.0
	for _, w := range cfg.Wheels {
		sag := min(float64(w.RestLength), load/float64(w.Stiffness))
		h += -float64(w.Anchor[1]) + float64(w.RestLength) + float64(w.Radius) - sag
	}
	return round6(h / float64(len(cfg.Wheels)))
}

// Options configure Solve.
type Options struct {
	Limits
	// Margin is the distance the line keeps from each edge of the track, in metres, such as the car's half width.
	Margin float64
	// Spacing is the distance between stations along the centreline, in metres.
	Spacing float64
	// Checkpoints is the number of gates, the first at the start/finish line.
	Checkpoints int
	// GateHeight and GateDepth size the gates' trigger boxes in metres.
	GateHeight, GateDepth float64
}

// DefaultOptions are kiln raceline's defaults: NSGo Game's vehicle3d reference car, 2 m stations and 8 gates 4 m high and 1 m deep.
func DefaultOptions() Options {
	car := vehicle3d.ReferenceConfig()
	return Options{Limits: CarLimits(car), Margin: CarHalfWidth(car), Spacing: 2, Checkpoints: 8, GateHeight: 4, GateDepth: 1}
}

// Curvature summarizes a closed path's lateral curvature, its turning along the road surface; dips and crests the road itself makes are left out.
type Curvature struct {
	// Max is the largest curvature, in 1/m.
	Max float64 `json:"max"`
	// Mean is the mean absolute curvature over the path's length, in 1/m.
	Mean float64 `json:"mean"`
	// Energy is the integral of squared curvature over the path's length, in 1/m: the bending energy the line minimizes.
	Energy float64 `json:"energy"`
}

// Station is one point of the racing line.
type Station struct {
	// S is the distance along the line from the start/finish line, in metres.
	S float64 `json:"s"`
	// CentreS is the distance along the centreline of the centreline point the station lies across from.
	CentreS float64 `json:"centreS"`
	// Position is the line's point on the road surface.
	Position [3]float64 `json:"position"`
	// Tangent is the direction of travel and Up the road's normal, orthogonal to it.
	Tangent [3]float64 `json:"tangent"`
	Up      [3]float64 `json:"up"`
	// Offset is the line's distance from the centreline toward the driver's right; HalfWidth is the track's half width there.
	Offset    float64 `json:"offset"`
	HalfWidth float64 `json:"halfWidth"`
	// BankDeg is the track's banking there, in degrees.
	BankDeg float64 `json:"bankDeg"`
	// Curvature is the line's signed lateral curvature in 1/m, positive turning right.
	Curvature float64 `json:"curvature"`
	// SpeedLimit is the fastest the car can take the station: its cornering grip limit, capped at MaxSpeed.
	SpeedLimit float64 `json:"speedLimit"`
	// Speed is the profile's speed in m/s.
	Speed float64 `json:"speed"`
	// Accel is the longitudinal acceleration in m/s² on the way to the next station, negative when braking.
	Accel float64 `json:"accel"`
	// Time is the time since the start/finish line, in seconds.
	Time float64 `json:"time"`
}

// Checkpoint is a gate across the track, ready for vehicle3d.AddCheckpoint as a box trigger. vehicle3d has no file format for a track's checkpoints, so the raceline document carries them (https://github.com/nsgo-dev/nsgo-game/issues/4457).
type Checkpoint struct {
	Index int `json:"index"`
	// CentreS is the gate's distance along the centreline.
	CentreS float64 `json:"centreS"`
	// Position is the centre of the gate's box: the centreline point raised by half the gate's height.
	Position [3]float64 `json:"position"`
	// Normal is the direction of travel through the gate, the centreline's tangent; Right spans the gate across the track and Up is the road's normal.
	Normal [3]float64 `json:"normal"`
	Right  [3]float64 `json:"right"`
	Up     [3]float64 `json:"up"`
	// HalfExtents are the box's half width across the track, half height and half depth along it, in the box's own axes.
	HalfExtents [3]float64 `json:"halfExtents"`
	// Rotation is the box's orientation quaternion (x, y, z, w): local +X along Right, +Y along Up and -Z along Normal, as vehicle3d cars face.
	Rotation [4]float64 `json:"rotation"`
	// Station is the index of the line's station at or just before the gate; the line passes through the gate LineS metres and LineTime seconds into the lap, LineOffset to the right of the gate's centre.
	Station    int     `json:"station"`
	LineS      float64 `json:"lineS"`
	LineTime   float64 `json:"lineTime"`
	LineOffset float64 `json:"lineOffset"`
}

// Line is kiln raceline's document: the racing line, its speed profile and the checkpoint gates.
type Line struct {
	Version int    `json:"version"`
	Layout  string `json:"layout,omitempty"`
	Theme   string `json:"theme,omitempty"`
	// Limits are the car limits the profile respects; Margin the distance kept from the track's edges.
	Limits Limits  `json:"limits"`
	Margin float64 `json:"margin"`
	// LapLength is the line's length and CentrelineLength the centreline's, in metres; LapTime the profile's lap in seconds.
	LapLength        float64 `json:"lapLength"`
	CentrelineLength float64 `json:"centrelineLength"`
	LapTime          float64 `json:"lapTime"`
	// MinSpeed, TopSpeed and AverageSpeed summarize the profile in m/s.
	MinSpeed     float64 `json:"minSpeed"`
	TopSpeed     float64 `json:"topSpeed"`
	AverageSpeed float64 `json:"averageSpeed"`
	// CentrelineCurvature and Curvature compare the centreline with the racing line.
	CentrelineCurvature Curvature `json:"centrelineCurvature"`
	Curvature           Curvature `json:"curvature"`
	// NarrowStations counts the stations where the track is no wider than twice the margin, so the line keeps to the centre.
	NarrowStations int          `json:"narrowStations,omitempty"`
	Stations       []Station    `json:"stations"`
	Checkpoints    []Checkpoint `json:"checkpoints"`
}

// Validate checks the options.
func (o Options) Validate() error {
	switch {
	case !(o.Friction > 0) || !finite(o.Friction):
		return fmt.Errorf("friction must be > 0, got %v", o.Friction)
	case !(o.Accel > 0) || !finite(o.Accel):
		return fmt.Errorf("accel must be > 0 m/s², got %v", o.Accel)
	case !(o.Brake > 0) || !finite(o.Brake):
		return fmt.Errorf("brake must be > 0 m/s², got %v", o.Brake)
	case !(o.MaxSpeed > MinSpeed) || !finite(o.MaxSpeed):
		return fmt.Errorf("max speed must be > %v m/s, got %v", MinSpeed, o.MaxSpeed)
	case !(o.Margin >= 0) || !finite(o.Margin):
		return fmt.Errorf("margin must be >= 0 m, got %v", o.Margin)
	case !(o.Spacing > 0) || !finite(o.Spacing):
		return fmt.Errorf("spacing must be > 0 m, got %v", o.Spacing)
	case o.Checkpoints < 2:
		return fmt.Errorf("checkpoints must be >= 2 (the start/finish line and one more), got %d", o.Checkpoints)
	case !(o.GateHeight > 0) || !finite(o.GateHeight):
		return fmt.Errorf("gate height must be > 0 m, got %v", o.GateHeight)
	case !(o.GateDepth > 0) || !finite(o.GateDepth):
		return fmt.Errorf("gate depth must be > 0 m, got %v", o.GateDepth)
	}
	return nil
}

// frame is a centreline station after resampling: its point, orthonormal tangent, right and up, width and banking.
type frame struct {
	pos, tan, right, up vec
	width, bank, s      float64
}

// resample spaces n stations evenly by arc length around the closed track, interpolating each sample's frame, width and banking linearly, then makes each frame orthonormal about the resampled centreline's tangent.
func resample(t Track, spacing float64) ([]frame, float64, error) {
	pts := t.Points
	m := len(pts)
	if m < 4 {
		return nil, 0, fmt.Errorf("a closed track needs at least 4 centreline points, got %d", m)
	}
	cum := make([]float64, m+1)
	for i, p := range pts {
		if !finiteVec(p.Pos) || !finiteVec(p.Right) || !finiteVec(p.Up) || !finite(p.Width) || !finite(p.BankDeg) {
			return nil, 0, fmt.Errorf("centreline point %d is not finite", i)
		}
		if !(p.Width > 0) {
			return nil, 0, fmt.Errorf("centreline point %d has width %v; it must be > 0", i, p.Width)
		}
		cum[i+1] = cum[i] + vec(pts[(i+1)%m].Pos).sub(vec(p.Pos)).length()
	}
	lap := cum[m]
	if !(lap > 0) {
		return nil, 0, errors.New("the centreline has no length")
	}
	// Compare in float before converting, since converting a float past int's range gives a different int on each architecture.
	ns := math.Round(lap / spacing)
	if ns > MaxStations {
		return nil, 0, fmt.Errorf("a %.0f m lap at %v m spacing needs %.0f stations, more than %d; raise the spacing", lap, spacing, ns, MaxStations)
	}
	n := max(16, int(ns))
	fs := make([]frame, n)
	seg := 0
	for k := range n {
		s := lap * float64(k) / float64(n)
		for seg < m-1 && cum[seg+1] <= s {
			seg++
		}
		a, b := pts[seg], pts[(seg+1)%m]
		u := 0.0
		if l := cum[seg+1] - cum[seg]; l > 0 {
			u = (s - cum[seg]) / l
		}
		fs[k] = frame{
			pos:   lerp(a.Pos, b.Pos, u),
			right: lerp(a.Right, b.Right, u),
			up:    lerp(a.Up, b.Up, u),
			width: a.Width + (b.Width-a.Width)*u,
			bank:  a.BankDeg + (b.BankDeg-a.BankDeg)*u,
			s:     s,
		}
	}
	for k := range fs {
		f := &fs[k]
		f.tan = fs[(k+1)%n].pos.sub(fs[(k+n-1)%n].pos).norm()
		r := f.right.sub(f.tan.scale(f.right.dot(f.tan)))
		if r.length() < 1e-6 {
			return nil, 0, fmt.Errorf("the centreline's right vector runs along the track %.1f m from the start", f.s)
		}
		f.right = r.norm()
		given := f.up
		f.up = f.right.cross(f.tan)
		if f.up.dot(given) <= 0 {
			return nil, 0, fmt.Errorf("the centreline's right vector points to the driver's left %.1f m from the start, against its up vector", f.s)
		}
	}
	return fs, lap, nil
}

// curvatureVectors returns each station's discrete curvature vector of the closed polyline p, pointing to the centre of its turn with length 1/radius, exact for points spaced evenly on a circle, and the length each station stands for.
func curvatureVectors(p []vec) ([]vec, []float64) {
	n := len(p)
	k := make([]vec, n)
	w := make([]float64, n)
	for i := range n {
		a := p[i].sub(p[(i+n-1)%n])
		b := p[(i+1)%n].sub(p[i])
		la, lb := a.length(), b.length()
		w[i] = (la + lb) / 2
		if la == 0 || lb == 0 {
			continue
		}
		k[i] = b.scale(1 / lb).sub(a.scale(1 / la)).scale(2 / (la + lb))
	}
	return k, w
}

// summarize measures signed lateral curvatures kap, each standing for w of the path's length.
func summarize(kap, w []float64) Curvature {
	var c Curvature
	total := 0.0
	for i, v := range kap {
		v = math.Abs(v)
		c.Max = max(c.Max, v)
		c.Mean += v * w[i]
		c.Energy += v * v * w[i]
		total += w[i]
	}
	if total > 0 {
		c.Mean /= total
	}
	c.Max, c.Mean, c.Energy = round6(c.Max), round6(c.Mean), round6(c.Energy)
	return c
}

// cornerLimit is the fastest speed at which tyres with friction mu hold a car on a road with normal up along a path curving by k: the specific force the road must supply, v²·k plus gravity's reaction, may lean from the normal by at most atan(mu) and must press into the road. Banking toward the turn raises the limit and a crest lowers it. It returns +Inf when no speed slides.
func cornerLimit(k, up vec, mu float64) float64 {
	a := k.dot(up)
	b := up[1]
	kt := k.sub(up.scale(a))
	gt := vec{0, 1, 0}.sub(up.scale(b)).scale(Gravity)
	mu2 := mu * mu
	qa := kt.dot(kt) - mu2*a*a
	qb := 2 * (kt.dot(gt) - mu2*a*Gravity*b)
	qc := gt.dot(gt) - mu2*Gravity*Gravity*b*b
	x := math.Inf(1)
	const tiny = 1e-12
	switch {
	case qa > tiny:
		disc := qb*qb - 4*qa*qc
		if disc < 0 {
			return 0
		}
		x = (-qb + math.Sqrt(disc)) / (2 * qa)
	case qa < -tiny:
		// Grip grows faster than demand: no speed slides.
	case qb > 0:
		x = -qc / qb
	}
	if a < 0 {
		// Over a crest the road presses less the faster the car goes and lets go at v² = g·b/(-a).
		x = min(x, Gravity*b/-a)
	}
	if x <= 0 {
		return 0
	}
	return math.Sqrt(x)
}

// gripLeft is the share of the friction ellipse's longitudinal grip left at speed v on a station whose cornering limit is vc: with cornering using (v/vc)² of the grip, sqrt(1 - (v/vc)⁴) remains.
func gripLeft(v, vc float64) float64 {
	if math.IsInf(vc, 1) || vc <= 0 {
		return 1
	}
	r := v / vc
	return math.Sqrt(max(0, 1-r*r*r*r))
}

// speedProfile returns the fastest speeds around the closed loop whose segments are ds long that never pass limit, accelerate faster than accel or brake harder than brake, each scaled by the grip cornering leaves at the speed and cornering limit vc of the station the pass knows: a segment's first station accelerating forward and its last braking backward, which is the slower end either way. It starts at the slowest station, where the car must be at its limit, and runs forward with acceleration and backward with braking once each, which is periodic because no speed falls below that station's.
func speedProfile(limit, vc, ds []float64, accel, brake float64) []float64 {
	n := len(limit)
	start := 0
	for i, v := range limit {
		if v < limit[start] {
			start = i
		}
	}
	fwd := make([]float64, n)
	fwd[start] = limit[start]
	for k := range n - 1 {
		i := (start + k) % n
		j := (i + 1) % n
		a := accel * gripLeft(fwd[i], vc[i])
		fwd[j] = min(limit[j], math.Sqrt(fwd[i]*fwd[i]+2*a*ds[i]))
	}
	bwd := make([]float64, n)
	bwd[start] = limit[start]
	for k := range n - 1 {
		i := (start - k + n) % n
		j := (i - 1 + n) % n
		a := brake * gripLeft(bwd[i], vc[i])
		bwd[j] = min(limit[j], math.Sqrt(bwd[i]*bwd[i]+2*a*ds[j]))
	}
	v := make([]float64, n)
	for i := range n {
		v[i] = min(fwd[i], bwd[i])
	}
	return v
}

// reparametrizations is how many times Solve lays fresh stations along the line it found, each with a ray across the line rather than the centreline, and solves again. A centreline's rays converge on the inside of a corner that is tight for the track's width, bunching the stations there and leaving the line few points to bend through the apex; rays across the line itself stay apart, and the stations end up evenly spaced along the line.
const reparametrizations = 3

// Solve computes the racing line of t: the minimum-curvature line within the track's width less opt.Margin, its speed profile under opt.Limits, the lap time and opt.Checkpoints gates.
func Solve(t Track, opt Options) (*Line, error) {
	if err := opt.Validate(); err != nil {
		return nil, err
	}
	fs, centreLap, err := resample(t, opt.Spacing)
	if err != nil {
		return nil, err
	}
	n := len(fs)
	if opt.Checkpoints > n/2 {
		return nil, fmt.Errorf("%d checkpoints need at least %d stations, but the lap has %d; lower the checkpoints or the spacing", opt.Checkpoints, 2*opt.Checkpoints, n)
	}
	cl := newCentreline(fs, centreLap, opt.Margin, opt.Spacing)
	c, r, ups := make([]vec, n), make([]vec, n), make([]vec, n)
	lo, hi := make([]float64, n), make([]float64, n)
	narrow := 0
	for i, f := range fs {
		c[i], r[i], ups[i] = f.pos, f.right, f.up
		lo[i], hi[i] = -cl.bound[i], cl.bound[i]
		if cl.bound[i] == 0 {
			narrow++
		}
	}
	p := make([]vec, n)
	for it := 0; ; it++ {
		alpha, err := minimizeCurvature(c, r, ups, lo, hi)
		if err != nil {
			return nil, err
		}
		for i := range n {
			p[i] = c[i].add(r[i].scale(alpha[i]))
		}
		if it == reparametrizations {
			break
		}
		c, r, ups, lo, hi = cl.rays(p)
	}

	// Each station lies across from a point of the centreline, which gives its offset, the track's width, banking and up there.
	at := make([]frame, n)
	offset := make([]float64, n)
	hint := 0
	for i := range n {
		j, u := cl.project(p[i], hint)
		hint = j
		at[i] = cl.at(j, u)
		offset[i] = p[i].sub(at[i].pos).dot(at[i].right)
		// Count distance along the centreline on from the start line, so a station just before it at the end of the lap is not 0 m along and one just after it at the start is not a lap along.
		switch {
		case i < n/4 && at[i].s > centreLap*3/4:
			at[i].s -= centreLap
		case i > n*3/4 && at[i].s < centreLap/4:
			at[i].s += centreLap
		}
	}

	ck, cw := curvatureVectors(cl.positions())
	cLat := make([]float64, n)
	for i, f := range fs {
		cLat[i] = ck[i].dot(f.right)
	}
	k, w := curvatureVectors(p)
	lat := make([]float64, n)
	ds := make([]float64, n)
	lap := 0.0
	for i := range n {
		ds[i] = p[(i+1)%n].sub(p[i]).length()
		lap += ds[i]
	}
	vc, limit := make([]float64, n), make([]float64, n)
	tan, up := make([]vec, n), make([]vec, n)
	for i := range n {
		tan[i] = p[(i+1)%n].sub(p[(i+n-1)%n]).norm()
		up[i] = at[i].up.sub(tan[i].scale(at[i].up.dot(tan[i]))).norm()
		lat[i] = k[i].dot(tan[i].cross(up[i]))
		vc[i] = cornerLimit(k[i], up[i], opt.Friction)
		limit[i] = max(MinSpeed, min(vc[i], opt.MaxSpeed))
	}
	v := speedProfile(limit, vc, ds, opt.Accel, opt.Brake)

	line := &Line{
		Version:             Version,
		Layout:              t.Layout,
		Theme:               t.Theme,
		Limits:              Limits{Friction: round6(opt.Friction), Accel: round6(opt.Accel), Brake: round6(opt.Brake), MaxSpeed: round6(opt.MaxSpeed)},
		Margin:              round6(opt.Margin),
		CentrelineLength:    round6(centreLap),
		CentrelineCurvature: summarize(cLat, cw),
		Curvature:           summarize(lat, w),
		NarrowStations:      narrow,
		Stations:            make([]Station, n),
		MinSpeed:            math.Inf(1),
	}
	sAt, tAt := make([]float64, n+1), make([]float64, n+1)
	for i := range n {
		j := (i + 1) % n
		line.Stations[i] = Station{
			S:          round6(sAt[i]),
			CentreS:    round6(at[i].s),
			Position:   round6v(p[i]),
			Tangent:    round6v(tan[i]),
			Up:         round6v(up[i]),
			Offset:     round6(offset[i]),
			HalfWidth:  round6(at[i].width / 2),
			BankDeg:    round6(at[i].bank),
			Curvature:  round6(lat[i]),
			SpeedLimit: round6(limit[i]),
			Speed:      round6(v[i]),
			Accel:      round6((v[j]*v[j] - v[i]*v[i]) / (2 * ds[i])),
			Time:       round6(tAt[i]),
		}
		line.MinSpeed = min(line.MinSpeed, v[i])
		line.TopSpeed = max(line.TopSpeed, v[i])
		sAt[i+1] = sAt[i] + ds[i]
		tAt[i+1] = tAt[i] + 2*ds[i]/(v[i]+v[j])
	}
	line.LapLength = round6(lap)
	line.LapTime = round6(tAt[n])
	line.MinSpeed, line.TopSpeed = round6(line.MinSpeed), round6(line.TopSpeed)
	line.AverageSpeed = round6(lap / tAt[n])

	cps := opt.Checkpoints
	line.Checkpoints = make([]Checkpoint, cps)
	from, prevS := 0, 0.0
	for g := range cps {
		f := fs[(g*n+cps/2)/cps]
		if g == 0 {
			f = fs[0]
		}
		cp := Checkpoint{
			Index:       g,
			CentreS:     round6(f.s),
			Position:    round6v(f.pos.add(f.up.scale(opt.GateHeight / 2))),
			Normal:      round6v(f.tan),
			Right:       round6v(f.right),
			Up:          round6v(f.up),
			HalfExtents: [3]float64{round6(f.width / 2), round6(opt.GateHeight / 2), round6(opt.GateDepth / 2)},
			Rotation:    round4(frameQuat(f.right, f.up, f.tan.scale(-1))),
		}
		if g > 0 {
			// The line crosses the gate's plane, forward, on the first segment from the previous gate's on whose far station is past the gate along the centreline, at least a gate's depth after the previous gate, so a car enters the gates' trigger boxes in order.
			prev := line.Checkpoints[g-1]
			a, u, ok := crossGate(p, at, sAt, f, from, prevS+opt.GateDepth)
			if !ok {
				if _, _, crossed := crossGate(p, at, sAt, f, 0, math.Inf(-1)); crossed {
					return nil, fmt.Errorf("the racing line crosses checkpoint %d, %.1f m along the centreline, less than the %v m gate depth after checkpoint %d or before it; lower -checkpoints or -gate-depth so the gates lie further apart", g, f.s, opt.GateDepth, g-1)
				}
				return nil, fmt.Errorf("the racing line misses checkpoint %d, %.1f m along the centreline", g, f.s)
			}
			from = a
			prevS = sAt[a] + u*ds[a]
			x := lerp(p[a], p[(a+1)%n], u)
			cp.Station = a
			cp.LineS = round6(prevS)
			cp.LineTime = round6(tAt[a] + u*(tAt[a+1]-tAt[a]))
			cp.LineOffset = round6(x.sub(f.pos).dot(f.right))
			if !(cp.LineS > prev.LineS && cp.LineTime > prev.LineTime) {
				return nil, fmt.Errorf("the racing line crosses checkpoint %d, %.1f m along the centreline, too close after checkpoint %d to tell them apart; lower -checkpoints", g, f.s, g-1)
			}
			if g == cps-1 && lap-prevS < opt.GateDepth {
				return nil, fmt.Errorf("the racing line crosses checkpoint %d less than the %v m gate depth before the finish line; lower -checkpoints or -gate-depth", g, opt.GateDepth)
			}
		} else {
			// Station 0 starts the line on the start/finish line's plane.
			cp.LineOffset = round6(p[0].sub(f.pos).dot(f.right))
		}
		line.Checkpoints[g] = cp
	}
	return line, nil
}

// crossGate returns the first segment of the line p from station from on that crosses gate f's plane forward near the gate at least minS metres into the lap, by the distances sAt along the line to each station, and how far along the segment it crosses.
func crossGate(p []vec, at []frame, sAt []float64, f frame, from int, minS float64) (int, float64, bool) {
	n := len(p)
	for a := from; a < n; a++ {
		b := (a + 1) % n
		if b == 0 || at[b].s < f.s-f.width {
			continue
		}
		fa, fb := p[a].sub(f.pos).dot(f.tan), p[b].sub(f.pos).dot(f.tan)
		if fa < 0 && fb >= 0 {
			u := fa / (fa - fb)
			// A line on the edge of the track cuts the inside of a corner between its stations, so the crossing may lie past the gate's end by a fraction of the segment; half the segment's length still tells this crossing from one of the gate's plane elsewhere on the track.
			slack := 1e-6 + p[b].sub(p[a]).length()/2
			if x := lerp(p[a], p[b], u); sAt[a]+u*(sAt[a+1]-sAt[a]) >= minS && math.Abs(x.sub(f.pos).dot(f.right)) <= f.width/2+slack {
				return a, u, true
			}
		}
		if at[a].s > f.s+f.width {
			break
		}
	}
	return 0, 0, false
}

func round4(q [4]float64) [4]float64 {
	return [4]float64{round6(q[0]), round6(q[1]), round6(q[2]), round6(q[3])}
}

// Encode writes the line as indented JSON with a trailing newline.
func (l *Line) Encode() ([]byte, error) {
	data, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// Parse reads a raceline document strictly, refusing unknown fields, and validates it.
func Parse(data []byte) (*Line, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var l Line
	if err := dec.Decode(&l); err != nil {
		return nil, fmt.Errorf("raceline: %w", err)
	}
	if dec.More() {
		return nil, errors.New("raceline: trailing data after the document")
	}
	if err := l.Validate(); err != nil {
		return nil, err
	}
	return &l, nil
}

// offsetTolerance is how far Validate lets a station's offset pass the track's half width, in metres. The line keeps within the track's edges, which run straight from station to station, while a station's offset and half width are measured across the centreline with the width interpolated along it; where the width changes from station to station the two differ by a few millimetres.
const offsetTolerance = 0.01

// Validate checks the document's version, that its stations run forward in distance and time at speeds within their limits, and that the line crosses its checkpoints in order: forward in distance and time, on the same station as the previous gate or a later one.
func (l *Line) Validate() error {
	if l.Version != Version {
		return fmt.Errorf("raceline: unsupported version %d (want %d)", l.Version, Version)
	}
	if len(l.Stations) < 16 {
		return fmt.Errorf("raceline: %d stations; a line has at least 16", len(l.Stations))
	}
	for i, st := range l.Stations {
		if i > 0 && (st.S <= l.Stations[i-1].S || st.Time <= l.Stations[i-1].Time) {
			return fmt.Errorf("raceline: station %d does not follow station %d in distance and time", i, i-1)
		}
		if !(st.Speed > 0) || st.Speed > st.SpeedLimit+1e-6 {
			return fmt.Errorf("raceline: station %d's speed %v lies outside (0, %v]", i, st.Speed, st.SpeedLimit)
		}
		if math.Abs(st.Offset) > st.HalfWidth+offsetTolerance {
			return fmt.Errorf("raceline: station %d's offset %v leaves the track's half width %v", i, st.Offset, st.HalfWidth)
		}
	}
	if len(l.Checkpoints) < 2 {
		return fmt.Errorf("raceline: %d checkpoints; a lap needs at least 2", len(l.Checkpoints))
	}
	for i, cp := range l.Checkpoints {
		if cp.Index != i || cp.Station < 0 || cp.Station >= len(l.Stations) || (i > 0 && (cp.Station < l.Checkpoints[i-1].Station || cp.LineS <= l.Checkpoints[i-1].LineS || cp.LineTime <= l.Checkpoints[i-1].LineTime)) {
			return fmt.Errorf("raceline: checkpoint %d is out of order", i)
		}
	}
	return nil
}

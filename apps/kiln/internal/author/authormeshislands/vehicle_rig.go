package authormeshislands

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo-game/pkg/vehicle3d"
)

// Vehicle rig naming conventions.
const (
	VehicleRigUnreal = "unreal"
	VehicleRigUnity  = "unity"
	VehicleRigNSGo   = "nsgo"
)

// Drive layouts for the vehicle3d config.
const (
	VehicleRigFWD = "fwd"
	VehicleRigRWD = "rwd"
	VehicleRigAWD = "awd"
)

const (
	// vrigBins is how many angular sectors a wheel's outline is sampled in; every sector must hold a vertex, so 8 still accepts an octagonal wheel.
	vrigBins = 8
	// vrigMaxDeviation is the largest relative spread of the sector radii a shell may have and still count as a wheel.
	vrigMaxDeviation = 0.05
	// vrigOuterBand is the relative band below the radius whose vertices make the tread, the part whose axial extent gives the width and hub.
	vrigOuterBand = 0.03
	// vrigContainSlack is how far past the radius another shell may reach and still belong to a wheel (tread lugs, rims).
	vrigContainSlack = 0.03
)

// VehicleRigOptions configures BuildVehicleRig.
type VehicleRigOptions struct {
	// Convention picks the node and bone names: unreal, unity or nsgo.
	Convention string
	// Wheels maps wheel codes (FL, FR, RL, RR, ML, M1L, ...) to input node names; empty finds the wheels from the geometry.
	Wheels map[string]string
	// Forward is the axis the vehicle faces: +z, -z, +x or -x; empty takes the longer horizontal extent, positive.
	Forward string
	// Skeleton writes one skinned mesh with a Root bone and a bone per wheel (unreal only).
	Skeleton bool
	// Drive picks the driven wheels of the config: fwd, rwd or awd.
	Drive string
	// Name labels the config.
	Name string
}

// VehicleRigWheel is one wheel that BuildVehicleRig extracted.
type VehicleRigWheel struct {
	Code string `json:"code"`
	Name string `json:"name"`
	Axle string `json:"axle"`
	Side string `json:"side"`
	// Source is the input node an explicit -wheels mapping named.
	Source    string     `json:"source,omitempty"`
	Hub       [3]float64 `json:"hub"`
	Radius    float64    `json:"radius"`
	Width     float64    `json:"width"`
	Deviation float64    `json:"deviation"`
	Triangles int        `json:"triangles"`
	// Clearance is the free space above the tyre up to the body, 0 when nothing covers the wheel.
	Clearance  float64 `json:"clearance,omitempty"`
	RestLength float64 `json:"restLength"`
	// Collider is the empty WheelCollider anchor written for the unity convention.
	Collider string `json:"collider,omitempty"`
}

// VehicleRigReport describes a rig BuildVehicleRig made.
type VehicleRigReport struct {
	Convention    string            `json:"convention"`
	Forward       string            `json:"forward"`
	Body          string            `json:"body"`
	BodyTriangles int               `json:"bodyTriangles"`
	Root          string            `json:"root,omitempty"`
	Wheels        []VehicleRigWheel `json:"wheels"`
}

// VehicleRig is the rigged vehicle: the model to export, the empty anchors to add to it, and the vehicle3d config.
type VehicleRig struct {
	VehicleRigReport
	Built   *scenemodel.Built
	Anchors []SocketSpec
	Config  vehicle3d.Config
}

// vrigFrame holds the vehicle's axes: forward and left are unit vectors along X or Z, up is +Y.
type vrigFrame struct {
	fwd, left [3]float64
	name      string
}

func (f vrigFrame) axial(p [3]float64) float64 { return vrigDot(p, f.left) }

func (f vrigFrame) along(p [3]float64) float64 { return vrigDot(p, f.fwd) }

func vrigDot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

// vrigFit is a cylinder fitted about the lateral axis.
type vrigFit struct {
	ok          bool
	hub         [3]float64
	radius      float64
	width       float64
	deviation   float64
	aMin, aMax  float64 // axial extent of the tread
	allMin      float64 // axial extent of every point
	allMax      float64
	bottomAbove float64 // how far the tyre's bottom sits above the model's lowest point
}

// ParseVehicleRigWheels parses "FL=node,FR=node,...".
func ParseVehicleRigWheels(s string) (map[string]string, error) {
	out := map[string]string{}
	nodes := map[string]string{}
	for _, item := range strings.Split(s, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		code, node, ok := strings.Cut(item, "=")
		code, node = strings.ToUpper(strings.TrimSpace(code)), strings.TrimSpace(node)
		if !ok || node == "" {
			return nil, fmt.Errorf("want CODE=node, got %q", item)
		}
		if _, _, err := vrigParseCode(code); err != nil {
			return nil, err
		}
		if _, dup := out[code]; dup {
			return nil, fmt.Errorf("wheel %s is mapped twice", code)
		}
		if other, dup := nodes[node]; dup {
			return nil, fmt.Errorf("node %q is mapped to both %s and %s", node, other, code)
		}
		out[code], nodes[node] = node, code
	}
	if len(out) == 0 {
		return nil, errors.New("no wheels given")
	}
	return out, nil
}

// vrigParseCode splits a wheel code into its axle (front, rear, mid, mid1, ...) and side.
func vrigParseCode(code string) (axle, side string, err error) {
	if len(code) < 2 {
		return "", "", fmt.Errorf("wheel code %q: want an axle (F, R, M, M1, ...) and a side (L or R), such as FL", code)
	}
	switch code[len(code)-1] {
	case 'L':
		side = "left"
	case 'R':
		side = "right"
	default:
		return "", "", fmt.Errorf("wheel code %q must end in L or R", code)
	}
	switch a := code[:len(code)-1]; {
	case a == "F":
		axle = "front"
	case a == "R":
		axle = "rear"
	case a == "M":
		axle = "mid"
	case strings.HasPrefix(a, "M"):
		n, err := strconv.Atoi(a[1:])
		if err != nil || n < 1 {
			return "", "", fmt.Errorf("wheel code %q: unknown axle %q", code, a)
		}
		axle = "mid" + a[1:]
	default:
		return "", "", fmt.Errorf("wheel code %q: unknown axle %q (want F, R, M or M1, M2, ...)", code, a)
	}
	return axle, side, nil
}

func vrigCode(axle, side string) string {
	a := "F"
	switch {
	case axle == "rear":
		a = "R"
	case strings.HasPrefix(axle, "mid"):
		a = "M" + strings.TrimPrefix(axle, "mid")
	}
	return a + strings.ToUpper(side[:1])
}

// vrigAxleRank orders axles front to rear.
func vrigAxleRank(axle string) int {
	switch {
	case axle == "front":
		return 0
	case axle == "rear":
		return 1 << 20
	case axle == "mid":
		return 1
	default:
		n, _ := strconv.Atoi(strings.TrimPrefix(axle, "mid"))
		return n
	}
}

func vrigNames(convention, axle, side string) (node, collider string) {
	code := vrigCode(axle, side)
	switch convention {
	case VehicleRigUnreal:
		return "wheel_" + axle + "_" + side, ""
	case VehicleRigUnity:
		return "Wheel_" + code, "WheelCollider_" + code
	default:
		return axle + "-" + side, ""
	}
}

func vrigFrameFor(forward string, lo, hi [3]float64) (vrigFrame, error) {
	f := strings.ToLower(strings.TrimSpace(forward))
	if f == "" {
		f = "+z"
		if hi[0]-lo[0] > hi[2]-lo[2] {
			f = "+x"
		}
	}
	var fw [3]float64
	switch f {
	case "+z", "z":
		f, fw = "+z", [3]float64{0, 0, 1}
	case "-z":
		fw = [3]float64{0, 0, -1}
	case "+x", "x":
		f, fw = "+x", [3]float64{1, 0, 0}
	case "-x":
		fw = [3]float64{-1, 0, 0}
	default:
		return vrigFrame{}, fmt.Errorf("forward must be +z, -z, +x or -x, got %q", forward)
	}
	// Left is up x forward: with +Y up and +Z forward, +X is the vehicle's left, as glTF orients a model.
	left := [3]float64{fw[2], 0, -fw[0]}
	return vrigFrame{fwd: fw, left: left, name: f}, nil
}

// BuildVehicleRig splits the wheels of a vehicle model into their own nodes pivoted at their hubs, names them for an engine and derives a vehicle3d config.
func BuildVehicleRig(b *scenemodel.Built, opts VehicleRigOptions) (*VehicleRig, error) {
	switch opts.Convention {
	case VehicleRigUnreal, VehicleRigUnity, VehicleRigNSGo:
	default:
		return nil, fmt.Errorf("vehiclerig: convention must be unreal, unity or nsgo, got %q", opts.Convention)
	}
	if opts.Skeleton && opts.Convention != VehicleRigUnreal {
		return nil, errors.New("vehiclerig: -skeleton needs the unreal convention")
	}
	if opts.Drive == "" {
		opts.Drive = VehicleRigRWD
	}
	switch opts.Drive {
	case VehicleRigFWD, VehicleRigRWD, VehicleRigAWD:
	default:
		return nil, fmt.Errorf("vehiclerig: drive must be fwd, rwd or awd, got %q", opts.Drive)
	}
	if b == nil {
		return nil, errors.New("vehiclerig: nothing was built")
	}
	parts, totalVerts, tris := mislExtractParts(b)
	if tris == 0 {
		return nil, errors.New("vehiclerig: the model has no triangles")
	}
	for _, pd := range parts {
		if pd.drawable.Skin != nil || pd.part.Skin != nil {
			return nil, errors.New("vehiclerig: the model is already skinned")
		}
	}
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, pd := range parts {
		for _, p := range pd.wPos {
			for k, v := range [3]float64{float64(p.X), float64(p.Y), float64(p.Z)} {
				lo[k], hi[k] = min(lo[k], v), max(hi[k], v)
			}
		}
	}
	frame, err := vrigFrameFor(opts.Forward, lo, hi)
	if err != nil {
		return nil, fmt.Errorf("vehiclerig: %w", err)
	}

	// owner[pdi][tri] is the wheel a triangle belongs to, or -1 for the body.
	owner := make([][]int, len(parts))
	for i, pd := range parts {
		owner[i] = make([]int, len(pd.tris))
		for t := range owner[i] {
			owner[i][t] = -1
		}
	}
	var wheels []VehicleRigWheel
	var fits []vrigFit
	if len(opts.Wheels) == 0 {
		wheels, fits, err = vrigAutoWheels(parts, totalVerts, frame, lo, hi, owner)
	} else {
		wheels, fits, err = vrigNamedWheels(parts, frame, lo, opts.Wheels, owner)
	}
	if err != nil {
		return nil, err
	}

	order := make([]int, len(wheels))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool {
		a, c := wheels[order[i]], wheels[order[j]]
		if ra, rc := vrigAxleRank(a.Axle), vrigAxleRank(c.Axle); ra != rc {
			return ra < rc
		}
		return a.Side == "left" && c.Side == "right"
	})
	// remap[old] is a wheel's index after sorting.
	remap := make([]int, len(wheels))
	sorted := make([]VehicleRigWheel, len(wheels))
	sortedFits := make([]vrigFit, len(wheels))
	for ni, oi := range order {
		remap[oi] = ni
		sorted[ni], sortedFits[ni] = wheels[oi], fits[oi]
	}
	wheels, fits = sorted, sortedFits
	for i := range owner {
		for t, o := range owner[i] {
			if o >= 0 {
				owner[i][t] = remap[o]
			}
		}
	}
	seen := map[string]bool{}
	for i := range wheels {
		w := &wheels[i]
		w.Code = vrigCode(w.Axle, w.Side)
		if seen[w.Code] {
			return nil, fmt.Errorf("vehiclerig: two wheels classify as %s; map them with -wheels", w.Code)
		}
		seen[w.Code] = true
		w.Name, w.Collider = vrigNames(opts.Convention, w.Axle, w.Side)
	}

	// Body triangles in world space, for the wheel-well rays.
	var bodyTris [][3][3]float64
	bodyCount := 0
	blo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bhi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for pdi, pd := range parts {
		for t, tri := range pd.tris {
			if owner[pdi][t] >= 0 {
				wheels[owner[pdi][t]].Triangles++
				continue
			}
			bodyCount++
			var wt [3][3]float64
			for k, vi := range tri {
				p := pd.wPos[vi]
				wt[k] = [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
				for a := range 3 {
					blo[a], bhi[a] = min(blo[a], wt[k][a]), max(bhi[a], wt[k][a])
				}
			}
			bodyTris = append(bodyTris, wt)
		}
	}
	if bodyCount == 0 {
		return nil, errors.New("vehiclerig: every triangle belongs to a wheel; nothing is left for the body")
	}
	ref := vehicle3d.ReferenceConfig()
	defaultRest := float64(ref.Wheels[0].RestLength / ref.Wheels[0].Radius)
	for i := range wheels {
		w := &wheels[i]
		w.Clearance = vrigClearance(bodyTris, fits[i], frame)
		w.RestLength = defaultRest * w.Radius
		if w.Clearance > 0 {
			w.RestLength = min(w.Clearance, 2*w.Radius)
		}
		w.RestLength = vrigRound(w.RestLength)
		w.Clearance = vrigRound(w.Clearance)
	}

	rig := &VehicleRig{VehicleRigReport: VehicleRigReport{
		Convention:    opts.Convention,
		Forward:       frame.name,
		BodyTriangles: bodyCount,
		Wheels:        wheels,
	}}
	rig.Body = "body"
	if opts.Convention == VehicleRigUnity {
		rig.Body = "Body"
	}
	rig.Built, err = vrigBuild(parts, owner, wheels, rig.Body, opts.Skeleton)
	if err != nil {
		return nil, err
	}
	if opts.Skeleton {
		rig.Root = "Root"
	}
	for _, w := range wheels {
		if w.Collider != "" {
			rig.Anchors = append(rig.Anchors, SocketSpec{Name: w.Collider, LocalPosition: w.Hub})
		}
	}
	rig.Config, err = vrigConfig(ref, opts, frame, wheels, blo, bhi)
	if err != nil {
		return nil, err
	}
	return rig, nil
}

// vrigPoints returns the world positions of the given triangles' vertices, each once, in triangle order.
func vrigPoints(parts []*mislPartData, tris map[int][][3]uint32) [][3]float64 {
	var out [][3]float64
	for pdi, pd := range parts {
		ts := tris[pdi]
		if len(ts) == 0 {
			continue
		}
		seen := make(map[uint32]bool, len(ts))
		for _, tri := range ts {
			for _, vi := range tri {
				if seen[vi] {
					continue
				}
				seen[vi] = true
				p := pd.wPos[vi]
				out = append(out, [3]float64{float64(p.X), float64(p.Y), float64(p.Z)})
			}
		}
	}
	return out
}

func vrigAutoWheels(parts []*mislPartData, totalVerts int, frame vrigFrame, lo, hi [3]float64, owner [][]int) ([]VehicleRigWheel, []vrigFit, error) {
	comps := mislFindComponents(parts, totalVerts, DefaultIslandsWeldTol)
	mislSortComponents(comps)
	points := make([][][3]float64, len(comps))
	for i, c := range comps {
		points[i] = vrigPoints(parts, c.partTris)
	}
	height := hi[1] - lo[1]
	centre := frame.axial([3]float64{(lo[0] + hi[0]) / 2, 0, (lo[2] + hi[2]) / 2})

	type seed struct {
		comp int
		fit  vrigFit
	}
	var seeds []seed
	for i := range comps {
		f := vrigFitCylinder(points[i], frame, lo[1])
		if !f.ok || f.deviation > vrigMaxDeviation || f.width <= 0 || f.width > 2.4*f.radius {
			continue
		}
		// A wheel stays on one side of the vehicle and rests on the ground.
		if f.allMin < centre && f.allMax > centre {
			continue
		}
		if f.bottomAbove > 0.1*f.radius+0.02*height {
			continue
		}
		seeds = append(seeds, seed{i, f})
	}
	sort.SliceStable(seeds, func(i, j int) bool { return seeds[i].fit.radius > seeds[j].fit.radius })

	var fits []vrigFit
	compOwner := make([]int, len(comps))
	for i := range compOwner {
		compOwner[i] = -1
	}
	inside := func(f vrigFit, pts [][3]float64) bool {
		margin := max(0.5*f.width, 0.1*f.radius)
		for _, p := range pts {
			a := frame.axial(p)
			if a < f.aMin-margin || a > f.aMax+margin {
				return false
			}
			du, dv := frame.along(p)-frame.along(f.hub), p[1]-f.hub[1]
			if math.Hypot(du, dv) > f.radius*(1+vrigContainSlack) {
				return false
			}
		}
		return true
	}
	for _, s := range seeds {
		taken := false
		for _, f := range fits {
			if inside(f, points[s.comp]) {
				taken = true
				break
			}
		}
		if taken {
			continue
		}
		compOwner[s.comp] = len(fits)
		fits = append(fits, s.fit)
	}
	if len(fits) == 0 {
		return nil, nil, errors.New("vehiclerig: found no wheels (round shells about the lateral axis resting on the ground); map them with -wheels")
	}
	for i := range comps {
		if compOwner[i] >= 0 {
			continue
		}
		for wi, f := range fits {
			if inside(f, points[i]) {
				compOwner[i] = wi
				break
			}
		}
	}
	// Mark each triangle with its component's wheel.
	vertOwner := make(map[[2]int]int)
	for i, c := range comps {
		if compOwner[i] < 0 {
			continue
		}
		for pdi, ts := range c.partTris {
			for _, tri := range ts {
				vertOwner[[2]int{pdi, int(tri[0])}] = compOwner[i]
			}
		}
	}
	for pdi, pd := range parts {
		for t, tri := range pd.tris {
			if o, ok := vertOwner[[2]int{pdi, int(tri[0])}]; ok {
				owner[pdi][t] = o
			}
		}
	}

	wheels := make([]VehicleRigWheel, len(fits))
	vrigClassify(wheels, fits, frame, centre)
	return wheels, fits, nil
}

// vrigClassify names each wheel's side by its hub and its axle by grouping hubs along the forward axis, front first.
func vrigClassify(wheels []VehicleRigWheel, fits []vrigFit, frame vrigFrame, centre float64) {
	idx := make([]int, len(fits))
	maxR := 0.0
	for i := range idx {
		idx[i] = i
		maxR = max(maxR, fits[i].radius)
	}
	sort.SliceStable(idx, func(i, j int) bool { return frame.along(fits[idx[i]].hub) > frame.along(fits[idx[j]].hub) })
	axleOf := make([]int, len(fits))
	axles := 0
	for k, i := range idx {
		if k > 0 && frame.along(fits[idx[k-1]].hub)-frame.along(fits[i].hub) > 0.5*maxR {
			axles++
		}
		axleOf[i] = axles
	}
	axles++
	for i, f := range fits {
		axle := "front"
		switch {
		case axleOf[i] == axles-1 && axles > 1:
			axle = "rear"
		case axleOf[i] > 0 && axles == 3:
			axle = "mid"
		case axleOf[i] > 0:
			axle = "mid" + strconv.Itoa(axleOf[i])
		}
		side := "right"
		if frame.axial(f.hub) > centre {
			side = "left"
		}
		wheels[i] = vrigWheelFromFit(f, axle, side)
	}
}

func vrigWheelFromFit(f vrigFit, axle, side string) VehicleRigWheel {
	return VehicleRigWheel{
		Axle:      axle,
		Side:      side,
		Hub:       [3]float64{vrigRound(f.hub[0]), vrigRound(f.hub[1]), vrigRound(f.hub[2])},
		Radius:    vrigRound(f.radius),
		Width:     vrigRound(f.width),
		Deviation: vrigRound(f.deviation),
	}
}

func vrigNamedWheels(parts []*mislPartData, frame vrigFrame, lo [3]float64, mapping map[string]string, owner [][]int) ([]VehicleRigWheel, []vrigFit, error) {
	codes := make([]string, 0, len(mapping))
	for c := range mapping {
		codes = append(codes, c)
	}
	sort.Strings(codes)
	var wheels []VehicleRigWheel
	var fits []vrigFit
	for _, code := range codes {
		node := mapping[code]
		axle, side, err := vrigParseCode(code)
		if err != nil {
			return nil, nil, fmt.Errorf("vehiclerig: %w", err)
		}
		wi := len(fits)
		tris := map[int][][3]uint32{}
		for pdi, pd := range parts {
			if !vrigUnder(pd.drawable.Node, node) {
				continue
			}
			for t := range pd.tris {
				if owner[pdi][t] >= 0 {
					return nil, nil, fmt.Errorf("vehiclerig: node %q is inside the node of wheel %s", node, wheels[owner[pdi][t]].Code)
				}
				owner[pdi][t] = wi
			}
			tris[pdi] = pd.tris
		}
		if len(tris) == 0 {
			return nil, nil, fmt.Errorf("vehiclerig: wheel %s: no node named %q draws anything", code, node)
		}
		f := vrigFitCylinder(vrigPoints(parts, tris), frame, lo[1])
		w := vrigWheelFromFit(f, axle, side)
		w.Source = node
		wheels = append(wheels, w)
		fits = append(fits, f)
	}
	return wheels, fits, nil
}

func vrigUnder(n *scene3d.Node, name string) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if cur.Name == name {
			return true
		}
	}
	return false
}

// vrigFitCylinder fits a circle to a shell's outline about the lateral axis: the farthest vertex in each angular sector, refined once about the fitted centre. The tread, the vertices within vrigOuterBand of the radius, gives the width and the hub's axial position.
func vrigFitCylinder(pts [][3]float64, frame vrigFrame, ground float64) vrigFit {
	var f vrigFit
	if len(pts) == 0 {
		return f
	}
	uLo, uHi, vLo, vHi := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	f.allMin, f.allMax = math.Inf(1), math.Inf(-1)
	for _, p := range pts {
		u := frame.along(p)
		uLo, uHi = min(uLo, u), max(uHi, u)
		vLo, vHi = min(vLo, p[1]), max(vHi, p[1])
		a := frame.axial(p)
		f.allMin, f.allMax = min(f.allMin, a), max(f.allMax, a)
	}
	cu, cv := (uLo+uHi)/2, (vLo+vHi)/2
	r := max(uHi-uLo, vHi-vLo) / 2
	f.ok = true
	for range 2 {
		var bin [vrigBins][2]float64
		var binR [vrigBins]float64
		for k := range binR {
			binR[k] = -1
		}
		for _, p := range pts {
			du, dv := frame.along(p)-cu, p[1]-cv
			d := math.Hypot(du, dv)
			k := int(math.Floor((math.Atan2(dv, du) + math.Pi) / (2 * math.Pi) * vrigBins))
			k = min(max(k, 0), vrigBins-1)
			if d > binR[k] {
				binR[k], bin[k] = d, [2]float64{du + cu, dv + cv}
			}
		}
		var pick [][2]float64
		for k := range bin {
			if binR[k] < 0 {
				f.ok = false
				continue
			}
			pick = append(pick, bin[k])
		}
		if !f.ok || len(pick) < 3 {
			f.ok = false
			break
		}
		nu, nv, nr, ok := vrigKasa(pick)
		if !ok {
			f.ok = false
			break
		}
		cu, cv, r = nu, nv, nr
		f.deviation = 0
		for _, q := range pick {
			f.deviation = max(f.deviation, math.Abs(math.Hypot(q[0]-cu, q[1]-cv)-r)/r)
		}
	}
	f.radius = r
	f.aMin, f.aMax = math.Inf(1), math.Inf(-1)
	for _, p := range pts {
		if math.Hypot(frame.along(p)-cu, p[1]-cv) >= r*(1-vrigOuterBand) {
			a := frame.axial(p)
			f.aMin, f.aMax = min(f.aMin, a), max(f.aMax, a)
		}
	}
	if f.aMin > f.aMax {
		f.aMin, f.aMax = f.allMin, f.allMax
	}
	f.width = f.aMax - f.aMin
	a := (f.aMin + f.aMax) / 2
	for k := range 3 {
		f.hub[k] = frame.fwd[k]*cu + frame.left[k]*a
	}
	f.hub[1] = cv
	f.bottomAbove = cv - r - ground
	return f
}

// vrigKasa is the algebraic least-squares circle through pts: it solves x² + y² + D x + E y + F = 0.
func vrigKasa(pts [][2]float64) (cu, cv, r float64, ok bool) {
	var m [3][4]float64
	for _, p := range pts {
		row := [3]float64{p[0], p[1], 1}
		rhs := -(p[0]*p[0] + p[1]*p[1])
		for i := range 3 {
			for j := range 3 {
				m[i][j] += row[i] * row[j]
			}
			m[i][3] += row[i] * rhs
		}
	}
	for c := range 3 {
		piv := c
		for i := c + 1; i < 3; i++ {
			if math.Abs(m[i][c]) > math.Abs(m[piv][c]) {
				piv = i
			}
		}
		if math.Abs(m[piv][c]) < 1e-18 {
			return 0, 0, 0, false
		}
		m[c], m[piv] = m[piv], m[c]
		for i := range 3 {
			if i == c {
				continue
			}
			k := m[i][c] / m[c][c]
			for j := c; j < 4; j++ {
				m[i][j] -= k * m[c][j]
			}
		}
	}
	d, e, fc := m[0][3]/m[0][0], m[1][3]/m[1][1], m[2][3]/m[2][2]
	cu, cv = -d/2, -e/2
	r2 := cu*cu + cv*cv - fc
	if r2 <= 0 {
		return 0, 0, 0, false
	}
	return cu, cv, math.Sqrt(r2), true
}

// vrigClearance casts nine rays up from the top of the tyre, across its tread and a half radius fore and aft, and returns the nearest body hit, or 0 when nothing covers the wheel.
func vrigClearance(body [][3][3]float64, f vrigFit, frame vrigFrame) float64 {
	best := math.Inf(1)
	for _, da := range []float64{-0.4, 0, 0.4} {
		for _, du := range []float64{-0.5, 0, 0.5} {
			var o [3]float64
			for k := range 3 {
				o[k] = f.hub[k] + frame.left[k]*da*f.width + frame.fwd[k]*du*f.radius
			}
			o[1] = f.hub[1] + f.radius
			for _, t := range body {
				if d, ok := vrigRayUp(o, t); ok && d > 1e-6 {
					best = min(best, d)
				}
			}
		}
	}
	if math.IsInf(best, 1) {
		return 0
	}
	return best
}

// vrigRayUp intersects the ray from o along +Y with triangle t.
func vrigRayUp(o [3]float64, t [3][3]float64) (float64, bool) {
	// Barycentric test in the XZ plane, then the height of the plane at o.
	ax, az := t[0][0], t[0][2]
	e1x, e1z := t[1][0]-ax, t[1][2]-az
	e2x, e2z := t[2][0]-ax, t[2][2]-az
	den := e1x*e2z - e2x*e1z
	if math.Abs(den) < 1e-14 {
		return 0, false
	}
	px, pz := o[0]-ax, o[2]-az
	u := (px*e2z - e2x*pz) / den
	v := (e1x*pz - px*e1z) / den
	if u < 0 || v < 0 || u+v > 1 {
		return 0, false
	}
	y := t[0][1] + u*(t[1][1]-t[0][1]) + v*(t[2][1]-t[0][1])
	return y - o[1], y > o[1]
}

// vrigBuild writes the body and wheels: as separate nodes, each wheel's vertices relative to its hub, or with skeleton as one mesh skinned to a Root bone and a bone per wheel at its hub.
func vrigBuild(parts []*mislPartData, owner [][]int, wheels []VehicleRigWheel, bodyName string, skeleton bool) (*scenemodel.Built, error) {
	root := scene3d.NewNode("main")
	b := &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{}}
	var nextID uint32 = 1
	collect := func(o int, shift [3]float32) ([]scenemodel.Part, math3d.AABB) {
		aabb := math3d.AABBEmpty()
		var out []scenemodel.Part
		for pdi, pd := range parts {
			var ts [][3]uint32
			for t, tri := range pd.tris {
				if owner[pdi][t] == o {
					ts = append(ts, tri)
				}
			}
			if len(ts) == 0 {
				continue
			}
			cp := mislCompactWorldPart(pd, ts, shift)
			cp.MeshID, cp.MaterialID = nextID, nextID
			nextID++
			for _, p := range cp.Mesh.Positions {
				aabb = aabb.ExpandPoint(p)
			}
			out = append(out, cp)
		}
		return out, aabb
	}
	hubOf := func(w VehicleRigWheel) [3]float32 {
		return [3]float32{float32(w.Hub[0]), float32(w.Hub[1]), float32(w.Hub[2])}
	}
	add := func(parent *scene3d.Node, name string) (*scene3d.Node, error) {
		n := scene3d.NewNode(name)
		if err := parent.AddChild(n); err != nil {
			return nil, err
		}
		b.Objects[name] = n
		return n, nil
	}

	if !skeleton {
		body, err := add(root, bodyName)
		if err != nil {
			return nil, err
		}
		ps, aabb := collect(-1, [3]float32{})
		body.SetLocalBounds(aabb)
		b.Drawables = append(b.Drawables, &scenemodel.Drawable{Node: body, Object: bodyName, Parts: ps})
		for i, w := range wheels {
			n, err := add(root, w.Name)
			if err != nil {
				return nil, err
			}
			h := hubOf(w)
			n.SetPosition(math3d.Vec3{X: h[0], Y: h[1], Z: h[2]})
			ps, aabb := collect(i, h)
			n.SetLocalBounds(aabb)
			b.Drawables = append(b.Drawables, &scenemodel.Drawable{Node: n, Object: w.Name, Parts: ps})
		}
	} else {
		// Epic's vehicle art guide (https://dev.epicgames.com/documentation/unreal-engine/vehicle-art-setup-in-unreal-engine) asks for at least a root joint and one joint per wheel, each wheel joint centred on its wheel and every wheel vertex weighted to that one joint; it names no bones, so the names here are Kiln's. Chaos finds wheels through the Bone Name set on each wheel in the Vehicle Movement Component, and its wheels collide only when their bones are direct children of the root. The joints carry no rotation, so their axes are the model's: the guide wants X forward and Z up after import, which the glTF importer's axis conversion decides.
		skelRoot, err := add(root, "Root")
		if err != nil {
			return nil, err
		}
		joints := []*scene3d.Node{skelRoot}
		for _, w := range wheels {
			n, err := add(skelRoot, w.Name)
			if err != nil {
				return nil, err
			}
			h := hubOf(w)
			n.SetPosition(math3d.Vec3{X: h[0], Y: h[1], Z: h[2]})
			joints = append(joints, n)
		}
		ibm := make([]math3d.Mat4, len(joints))
		for i, j := range joints {
			m, ok := j.WorldMatrix().Inverse()
			if !ok {
				return nil, errors.New("vehiclerig: a joint's rest matrix is not invertible")
			}
			ibm[i] = m
		}
		skin := &scenemodel.Skin{Name: "Root", Joints: joints, InverseBind: ibm}
		mesh, err := add(root, bodyName)
		if err != nil {
			return nil, err
		}
		aabb := math3d.AABBEmpty()
		var all []scenemodel.Part
		for o := -1; o < len(wheels); o++ {
			ps, bb := collect(o, [3]float32{})
			for i := range ps {
				n := len(ps[i].Mesh.Positions)
				sk := &scenemodel.PartSkin{Joints: make([][4]uint16, n), Weights: make([]math3d.Vec4, n)}
				for v := range n {
					sk.Joints[v] = [4]uint16{uint16(o + 1)}
					sk.Weights[v] = math3d.Vec4{X: 1}
				}
				ps[i].Skin = sk
			}
			if len(ps) > 0 {
				aabb = aabb.Union(bb)
			}
			all = append(all, ps...)
		}
		mesh.SetLocalBounds(aabb)
		b.Drawables = append(b.Drawables, &scenemodel.Drawable{Node: mesh, Object: bodyName, Parts: all, Skin: skin})
		b.Skins = append(b.Skins, skin)
	}
	b.Meshes, b.Materials = int(nextID-1), int(nextID-1)
	return b, nil
}

// vrigConfig derives a vehicle3d config from the reference car's tuning: the chassis box spans the body, the centre of mass sits at hub height and every anchor is its hub raised by the rest length. Chassis space faces -Z with +X right.
func vrigConfig(ref vehicle3d.Config, opts VehicleRigOptions, frame vrigFrame, wheels []VehicleRigWheel, blo, bhi [3]float64) (vehicle3d.Config, error) {
	bc := [3]float64{(blo[0] + bhi[0]) / 2, (blo[1] + bhi[1]) / 2, (blo[2] + bhi[2]) / 2}
	hubY := 0.0
	for _, w := range wheels {
		hubY += w.Hub[1]
	}
	com := [3]float64{bc[0], hubY / float64(len(wheels)), bc[2]}
	chassis := func(p [3]float64) [3]float32 {
		rel := [3]float64{p[0] - com[0], p[1] - com[1], p[2] - com[2]}
		return [3]float32{
			float32(vrigRound(-frame.axial(rel))),
			float32(vrigRound(rel[1])),
			float32(vrigRound(-frame.along(rel))),
		}
	}
	size := [3]float64{bhi[0] - blo[0], bhi[1] - blo[1], bhi[2] - blo[2]}
	cfg := ref
	cfg.Name = opts.Name
	cfg.ChassisHalfExtents = [3]float32{
		float32(vrigRound(math.Abs(vrigDot(size, frame.left)) / 2)),
		float32(vrigRound(size[1] / 2)),
		float32(vrigRound(math.Abs(vrigDot(size, frame.fwd)) / 2)),
	}
	cfg.ChassisOffset = chassis(bc)
	front, rear := wheels[0].Axle, wheels[len(wheels)-1].Axle
	tmpl := ref.Wheels[0]
	// Each wheel carries mass/n; the spring keeps the reference car's sag as a fraction of the rest length and the damper its damping ratio.
	load := float64(len(ref.Wheels)) / float64(len(wheels))
	cfg.Wheels = make([]vehicle3d.WheelConfig, len(wheels))
	for i, w := range wheels {
		wc := tmpl
		wc.Name = w.Name
		wc.Anchor = chassis([3]float64{w.Hub[0], w.Hub[1] + w.RestLength, w.Hub[2]})
		wc.Radius = float32(w.Radius)
		wc.RestLength = float32(w.RestLength)
		k := load * float64(tmpl.RestLength) / w.RestLength
		wc.Stiffness = float32(math.Round(float64(tmpl.Stiffness) * k))
		wc.Damping = float32(math.Round(float64(tmpl.Damping) * math.Sqrt(k*load)))
		wc.MaxForce = float32(math.Round(float64(tmpl.MaxForce) * load))
		wc.Steer = w.Axle == front
		wc.Drive = opts.Drive == VehicleRigAWD || (opts.Drive == VehicleRigFWD && w.Axle == front) || (opts.Drive == VehicleRigRWD && w.Axle == rear)
		wc.Brake = true
		wc.Handbrake = w.Axle == rear
		cfg.Wheels[i] = wc
	}
	data, err := vehicle3d.EncodeConfig(cfg)
	if err != nil {
		return cfg, fmt.Errorf("vehiclerig: config: %w", err)
	}
	back, err := vehicle3d.ParseConfig(data)
	if err != nil {
		return cfg, fmt.Errorf("vehiclerig: config does not parse back: %w", err)
	}
	if !reflect.DeepEqual(back, cfg) {
		return cfg, errors.New("vehiclerig: config does not round-trip")
	}
	return cfg, nil
}

func vrigRound(v float64) float64 { return math.Round(v*1e6) / 1e6 }

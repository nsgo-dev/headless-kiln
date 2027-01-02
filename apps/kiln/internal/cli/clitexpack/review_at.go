package clitexpack

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/partnodes"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/review"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// reviewPlaces is how many -at a sheet has room for.
const reviewPlaces = 8

// reviewAt is one -at of kiln review: what to show from close by.
type reviewAt struct {
	label string
	// posed says to show it at a moment of clip, or of the only one there is without a name: t seconds into it, or with share that part of its length, or the pose furthest from its first for a t below 0. said is the -at as it was given.
	posed, share bool
	clip, said   string
	t            float64
	// name is the part, node or material to show, empty for a place.
	name string
	// at and radius are a place and how far around it to show, 0 for a tenth of the model, or with fit for as much as the model or the part called name takes.
	at     *math3d.Vec3
	radius float32
	fit    bool
	// from is the direction to look from, or zero to pick the side that shows most, and zoom how much closer than a fit to stand.
	from math3d.Vec3
	zoom float32
}

type reviewAts []reviewAt

func (l *reviewAts) String() string {
	if l == nil {
		return ""
	}
	names := make([]string, len(*l))
	for i, a := range *l {
		names[i] = a.said
	}
	return strings.Join(names, ", ")
}

// Set reads a name, a place x,y,z or x,y,z,radius, or a camera as -views of kiln views takes it.
func (l *reviewAts) Set(s string) error {
	s = strings.TrimSpace(s)
	a := reviewAt{said: s, zoom: 1, t: -1}
	s, err := a.moment(s)
	if err != nil {
		return err
	}
	a.label = s
	fields := strings.Split(s, ",")
	nums := make([]float32, 0, len(fields))
	for _, f := range fields {
		n, err := strconv.ParseFloat(strings.TrimSpace(f), 32)
		if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
			break
		}
		nums = append(nums, float32(n))
	}
	switch {
	case s == "" && a.posed:
		a.fit = true
	case s == "":
		return fmt.Errorf("want the name of a part, node or material, or a place x,y,z or x,y,z,radius in metres")
	case len(nums) == len(fields) && (len(nums) == 3 || len(nums) == 4):
		a.at = &math3d.Vec3{X: nums[0], Y: nums[1], Z: nums[2]}
		if len(nums) == 4 {
			if a.radius = nums[3]; a.radius <= 0 {
				return fmt.Errorf("the radius of a place must be more than 0, got %v", a.radius)
			}
		}
	case len(nums) == len(fields):
		return fmt.Errorf("a place is x,y,z or x,y,z,radius in metres, got %d numbers", len(nums))
	case strings.Contains(s, "="):
		label, v, err := parseTileView(s)
		if err != nil {
			return fmt.Errorf("%s", strings.ReplaceAll(err.Error(), "-views", "-at"))
		}
		a.label, a.name, a.at, a.zoom, a.fit = label, v.on, v.look, v.zoom, true
		if strings.Contains(s, "orbit=") {
			sinA, cosA := math.Sincos(float64(v.az) * math.Pi / 180)
			sinE, cosE := math.Sincos(float64(v.el) * math.Pi / 180)
			a.from = math3d.Vec3{X: float32(sinA * cosE), Y: float32(sinE), Z: float32(cosA * cosE)}
		}
		if v.radius > 0 {
			a.radius = v.radius
		} else if v.dist > 0 {
			a.radius = v.dist * float32(math.Sin(float64(math3d.DegToRad(spotFOV))/2))
		}
	default:
		a.name = s
	}
	*l = append(*l, a)
	return nil
}

// moment takes the moment of a clip, clip=walk and t=0.3 or t=30%, out of s and returns what is left.
func (a *reviewAt) moment(s string) (string, error) {
	fields := strings.Fields(s)
	rest := fields[:0:0]
	for _, f := range fields {
		key, value, _ := strings.Cut(f, "=")
		switch strings.ToLower(key) {
		case "clip":
			if a.clip = value; value == "" {
				return s, fmt.Errorf("clip needs the name of a clip, such as 'clip=walk t=0.3 on=knee'")
			}
		case "t":
			num, share := strings.CutSuffix(strings.TrimSuffix(value, "s"), "%")
			t, err := strconv.ParseFloat(num, 64)
			if share {
				t /= 100
			}
			if err != nil || !(t >= 0) || math.IsInf(t, 0) || share && t > 1 {
				return s, fmt.Errorf("t is a time in seconds such as t=0.3, or a part of the clip such as t=30%%, got %q", value)
			}
			a.t, a.share = t, share
		default:
			rest = append(rest, f)
			continue
		}
		a.posed = true
	}
	if !a.posed {
		return s, nil
	}
	return strings.Join(rest, " "), nil
}

// reviewPart is the box around what one part of a model draws, with the names it goes by.
type reviewPart struct {
	names []string
	box   math3d.AABB
}

// modelParts are the parts b draws, also those that kiln cad drew together in one node and the materials that review made one of.
func modelParts(b *scenemodel.Built) []reviewPart {
	var out []reviewPart
	seen := map[*scene3d.Node]bool{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || d.LODLevel() > 0 || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		var jm []math3d.Mat4
		for pi := range d.Parts {
			p := reviewPart{box: math3d.AABBEmpty()}
			for _, n := range []string{d.Object, d.Node.Name, d.Parts[pi].SourceMaterialName()} {
				if n != "" && !slices.Contains(p.names, n) {
					p.names = append(p.names, n)
				}
			}
			for _, q := range scenecore6.PartWorldPositions(d, pi, &jm) {
				p.box = p.box.ExpandPoint(q)
			}
			if !p.box.Empty() {
				out = append(out, p)
			}
		}
		if !seen[d.Node] {
			seen[d.Node] = true
			for _, in := range slices.Concat(partnodes.Inside(d.Node), partnodes.Covered(d.Node)) {
				out = append(out, reviewPart{names: []string{in.Name}, box: in.Box})
			}
		}
	}
	return out
}

// partsOf is the box around the parts called name, or whose name holds it when none is called so, whatever the case.
func partsOf(parts []reviewPart, name string) (math3d.AABB, bool) {
	name = strings.ToLower(name)
	for _, like := range []func(string) bool{
		func(s string) bool { return s == name },
		func(s string) bool { return strings.Contains(s, name) },
	} {
		box := math3d.AABBEmpty()
		for _, p := range parts {
			if slices.ContainsFunc(p.names, func(n string) bool { return like(strings.ToLower(n)) }) {
				box = box.Union(p.box)
			}
		}
		if !box.Empty() {
			return box, true
		}
	}
	return math3d.AABB{}, false
}

// places turns the -at list, without those of a clip, into what to show of a model within bounds, with the labels of their tiles, and warns of the names that nothing has: the rest of the sheet is still worth looking at. Written, unless it is nil, gives the parts that the source files name, which are asked for only when the model has none of a name.
func (l reviewAts) places(file string, parts []reviewPart, bones []reviewBone, written func() []reviewPart, bounds math3d.AABB) ([]review.Place, []string, []diag.Diagnostic) {
	var out []review.Place
	var labels []string
	var ds []diag.Diagnostic
	size := bounds.Size().Len()
	var source []reviewPart
	for _, a := range l {
		p := review.Place{Box: bounds, From: a.from, Radius: a.radius}
		if a.name != "" {
			box, ok := partsOf(parts, a.name)
			if !ok {
				box, ok = boneBox(bones, a.name)
			}
			if !ok && written != nil {
				if source == nil {
					source = written()
				}
				box, ok = partsOf(source, a.name)
			}
			if !ok {
				var names []string
				for _, q := range parts {
					for _, n := range q.names {
						if !slices.Contains(names, n) {
							names = append(names, n)
						}
					}
				}
				// What a sculpt calls its groups and primitives says more than the one part it becomes.
				for _, q := range source {
					for i := len(q.names) - 1; i >= 0; i-- {
						if !slices.Contains(names, q.names[i]) {
							names = append(names, q.names[i])
						}
					}
				}
				const most = 24
				if len(names) > most {
					names = append(names[:most], "...")
				}
				if len(bones) > 0 {
					names = append(names, "and the bones "+bones[0].name+" to "+bones[len(bones)-1].name+", or words such as knee and left hand")
				}
				ds = append(ds, diag.Diagnostic{
					Severity: diag.Warning, Code: diag.CodeReviewAtUnknown, Stage: diag.StageLint, File: file, Field: "at",
					Message: fmt.Sprintf("-at %s: no part, node or material is called that; there are %s", a.name, strings.Join(names, ", ")),
					Fix:     "give one of these names, or a place as -at x,y,z,radius in metres",
				})
				continue
			}
			p.Box = box
		}
		if a.at != nil {
			r := size / 10
			if a.fit {
				r = max(p.Box.Size().Len()/2, size*0.02)
			}
			if a.radius > 0 {
				r = a.radius
			}
			half := math3d.Vec3{X: r, Y: r, Z: r}
			p.Box, p.Radius = math3d.AABB{Min: a.at.Sub(half), Max: a.at.Add(half)}, r
		}
		if p.Radius <= 0 {
			p.Radius = max(p.Box.Size().Len()/2, size*0.02)
		}
		p.Radius /= a.zoom
		out, labels = append(out, p), append(labels, strings.ToUpper(a.label))
	}
	return out, labels, ds
}

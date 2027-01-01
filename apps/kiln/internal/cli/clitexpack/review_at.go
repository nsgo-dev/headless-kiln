package clitexpack

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/review"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// reviewPlaces is how many -at a sheet has room for.
	reviewPlaces = 8
	// reviewClips is how many clips get a row of reviewCols moments.
	reviewClips = 3
)

// reviewAt is one -at of kiln review: what to show from close by.
type reviewAt struct {
	label string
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
		names[i] = a.label
	}
	return strings.Join(names, ", ")
}

// Set reads a name, a place x,y,z or x,y,z,radius, or a camera as -views of kiln views takes it.
func (l *reviewAts) Set(s string) error {
	s = strings.TrimSpace(s)
	a := reviewAt{label: s, zoom: 1}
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
		if v.dist > 0 {
			a.radius = v.dist * float32(math.Sin(float64(math3d.DegToRad(spotFOV))/2))
		}
	default:
		a.name = s
	}
	*l = append(*l, a)
	return nil
}

// reviewPart is the box around what one part of a model draws, with the names it goes by.
type reviewPart struct {
	names []string
	box   math3d.AABB
}

// modelParts are the parts b draws.
func modelParts(b *scenemodel.Built) []reviewPart {
	var out []reviewPart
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

// places turns the -at list into what to show of a model within bounds, with the labels of their tiles, and warns of the names that nothing has: the rest of the sheet is still worth looking at.
func (l reviewAts) places(file string, parts []reviewPart, bounds math3d.AABB) ([]review.Place, []string, []diag.Diagnostic) {
	var out []review.Place
	var labels []string
	var ds []diag.Diagnostic
	size := bounds.Size().Len()
	for _, a := range l {
		p := review.Place{Box: bounds, From: a.from, Radius: a.radius}
		if a.name != "" {
			box, ok := partsOf(parts, a.name)
			if !ok {
				var names []string
				for _, q := range parts {
					for _, n := range q.names {
						if !slices.Contains(names, n) {
							names = append(names, n)
						}
					}
				}
				const most = 24
				if len(names) > most {
					names = append(names[:most], "...")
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

// reviewClip is a clip to show: its name and the model bound to it.
type reviewClip struct {
	name string
	clip *animimport.Clip
}

// reviewModelClips are the first clips of the model at path that move, and the names of the ones left out.
func reviewModelClips(path string, in *climesh.RenderInputs, c *clicore.Common) (shown []reviewClip, rest []string) {
	for _, cl := range scenefbx.ModelRig(in.Sc.Built).Clips {
		if len(shown) == reviewClips {
			rest = append(rest, cl)
			continue
		}
		_, clip, ds, err := cliassemble2.LoadModelClip(path, in.Sc, cl, animimport.Options{FPS: c.Fps, Aspect: 1})
		if err != nil || clip == nil || diag.HasErrors(ds) {
			rest = append(rest, cl)
			continue
		}
		shown = append(shown, reviewClip{cl, clip})
	}
	return shown, rest
}

// camera holds all the moments of the row, so that the tiles can be compared. It looks from further round than the large picture, where a step shows its length.
func (r reviewClip) camera(b *scenemodel.Built, aspect float32) (*scene3d.Camera, error) {
	box := math3d.AABBEmpty()
	for i := range reviewCols {
		r.pose(i)
		at, ok, err := scenecore8.TargetBounds(b, "")
		if err != nil {
			return nil, err
		}
		if ok {
			box = box.Union(at)
		}
	}
	if box.Empty() {
		return nil, fmt.Errorf("clip %s shows nothing", r.name)
	}
	return scenecore6.FitCamera(scenecore7.OrbitCamera(box, 50, 12, 0, 38, aspect), aspect, scenecore8.FitMargin, func(fn func(math3d.Vec3)) {
		for _, c := range scenecore4.BoxCorners(box) {
			fn(c)
		}
	}), nil
}

// pose moves the model to moment i of the row. The last one stands before the end, which a loop shares with its start.
func (r reviewClip) pose(i int) {
	tileView{at: float64(i) / reviewCols}.pose(r.clip)
}

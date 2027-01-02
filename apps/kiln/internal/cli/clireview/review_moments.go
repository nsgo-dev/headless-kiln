package clireview

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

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
	// reviewClips is how many clips a sheet shows.
	reviewClips = 6
	// reviewMomentSteps is at how many even steps of a clip its telling moments are looked for.
	reviewMomentSteps = 24
)

// reviewClip is a clip to show: its name and the model bound to it.
type reviewClip struct {
	name string
	clip *animimport.Clip
}

// reviewMoment is a tile of the model posed by a clip, below the close-ups: its column and row there, and the camera, which is asked for once the model is posed.
type reviewMoment struct {
	// name is the clip's, by which another copy of the model has it too.
	name     string
	clip     *animimport.Clip
	at       time.Duration
	label    string
	col, row int
	camera   func(aspect float32) (*scene3d.Camera, error)
}

// reviewModelClips are the first clips of the model at path that move, and the names of the ones left out.
func reviewModelClips(path string, in *climesh.RenderInputs, c *clicore.Common) (shown []reviewClip, rest []string) {
	for _, name := range scenefbx.ModelRig(in.Sc.Built).Clips {
		if len(shown) < reviewClips {
			if cl, ok := reviewModelClip(path, in, c, name); ok {
				shown = append(shown, cl)
				continue
			}
		}
		rest = append(rest, name)
	}
	return shown, rest
}

// reviewModelClip is the clip called name of the model at path.
func reviewModelClip(path string, in *climesh.RenderInputs, c *clicore.Common, name string) (reviewClip, bool) {
	_, clip, ds, err := cliassemble2.LoadModelClip(path, in.Sc, name, animimport.Options{FPS: c.Fps, Aspect: 1})
	return reviewClip{name, clip}, err == nil && clip != nil && !diag.HasErrors(ds)
}

// clipMoments are the tiles of clips. Up to three get a row of four moments each, four a column of three, and more two moments side by side, so that the sheet stays small.
func clipMoments(b *scenemodel.Built, clips []reviewClip) []reviewMoment {
	each, place := reviewCols, func(i, k int) (int, int) { return k, i }
	switch {
	case len(clips) == 4:
		each, place = 3, func(i, k int) (int, int) { return i, k }
	case len(clips) > 4:
		each, place = 2, func(i, k int) (int, int) { return i%2*2 + k, i / 2 }
	}
	var out []reviewMoment
	for i, cl := range clips {
		times := cl.telling(b, each)
		cam := cl.camera(b, times)
		for k, at := range times {
			col, row := place(i, k)
			out = append(out, reviewMoment{name: cl.name, clip: cl.clip, at: at, label: momentLabel(cl.name, at), col: col, row: row, camera: cam})
		}
		cl.clip.Reset()
	}
	return out
}

// momentLabel names a moment as -at takes it.
func momentLabel(clip string, at time.Duration) string {
	return strings.ToUpper(clip) + " T=" + strconv.FormatFloat(at.Seconds(), 'f', -1, 64)
}

// telling are the n moments of the clip, in order, in which the model differs most, wherever it has gone by then: the two poses furthest apart, and then each time the one furthest from those there are and not right beside one in time. They fall on hundredths of a second, which their labels give.
func (r reviewClip) telling(b *scenemodel.Built, n int) []time.Duration {
	var times []time.Duration
	var poses [][]math3d.Vec3
	nodes, reach := movingNodes(b)
	for i := range reviewMomentSteps {
		at := (r.clip.Length() * time.Duration(i) / reviewMomentSteps).Round(10 * time.Millisecond)
		if at >= r.clip.Length() || len(times) > 0 && at <= times[len(times)-1] {
			continue
		}
		r.clip.Pose(at)
		pose := make([]math3d.Vec3, 0, 2*len(nodes))
		gone := whereabouts(nodes)
		for _, d := range nodes {
			m := d.WorldMatrix()
			pose = append(pose, m.TransformPoint(math3d.Vec3{}).Sub(gone), m.TransformPoint(math3d.Vec3{X: reach, Y: reach}).Sub(gone))
		}
		times, poses = append(times, at), append(poses, pose)
	}
	if len(times) <= n {
		return times
	}
	apart := func(i, j int) float64 {
		sum := 0.0
		for k, p := range poses[i] {
			d := p.Sub(poses[j][k])
			sum += float64(d.Dot(d))
		}
		return sum
	}
	best, picked := 0.0, []int(nil)
	for i := range poses {
		for j := range i {
			if d := apart(i, j); d > best && (n > 1 || j == 0) {
				best, picked = d, []int{j, i}[max(0, 2-n):]
			}
		}
	}
	for len(picked) < n {
		most, next := 0.0, -1
		for i := range poses {
			near := math.Inf(1)
			for _, j := range picked {
				if steps := max(i-j, j-i); min(steps, len(times)-steps) > len(times)/(2*n) {
					near = min(near, apart(i, j))
				} else {
					near = 0
				}
			}
			if len(picked) > 0 && near > most {
				most, next = near, i
			}
		}
		if next < 0 {
			// Nothing that is seen here tells the moments apart, such as where only a shape key moves.
			picked = nil
			for k := range n {
				picked = append(picked, k*len(times)/n)
			}
			break
		}
		picked = append(picked, next)
	}
	slices.Sort(picked)
	out := make([]time.Duration, n)
	for k, i := range picked {
		out[k] = times[i]
	}
	return out
}

// whereabouts is where on the ground nodes are on average, so that what a clip does is told from how far it goes.
func whereabouts(nodes []*scene3d.Node) math3d.Vec3 {
	var sum math3d.Vec3
	for _, n := range nodes {
		sum = sum.Add(n.WorldMatrix().TransformPoint(math3d.Vec3{}))
	}
	if len(nodes) == 0 {
		return sum
	}
	sum = sum.Scale(1 / float32(len(nodes)))
	return math3d.Vec3{X: sum.X, Z: sum.Z}
}

// movingNodes are the joints, and the nodes that carry what b draws without any, and a tenth of its size, how far from a node its turning is measured.
func movingNodes(b *scenemodel.Built) ([]*scene3d.Node, float32) {
	var nodes []*scene3d.Node
	seen := map[*scene3d.Node]bool{}
	add := func(n *scene3d.Node) {
		if n != nil && !seen[n] {
			seen[n] = true
			nodes = append(nodes, n)
		}
	}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Skin == nil {
			add(d.Node)
			continue
		}
		// A skin goes where its joints go, and the node it hangs from stays behind when a clip walks off.
		for _, j := range d.Skin.Joints {
			add(j)
		}
	}
	box, _, _ := scenecore8.TargetBounds(b, "")
	return nodes, box.Size().Len() / 10
}

// camera holds the moments at times at one size, so that the tiles can be compared, and goes along with a model that travels. It looks from further round than the large picture, where a step shows its length, and from the side of what moves furthest, which the body would hide from the other.
func (r reviewClip) camera(b *scenemodel.Built, times []time.Duration) func(aspect float32) (*scene3d.Camera, error) {
	box := math3d.AABBEmpty()
	nodes, _ := movingNodes(b)
	var failed error
	around := float32(50)
	if r.fromRight(nodes) {
		around = -around
	}
	for _, at := range times {
		r.clip.Pose(at)
		now, ok, err := scenecore8.TargetBounds(b, "")
		failed = cmp.Or(failed, err)
		if ok {
			gone := whereabouts(nodes)
			box = box.Union(math3d.AABB{Min: now.Min.Sub(gone), Max: now.Max.Sub(gone)})
		}
	}
	return func(aspect float32) (*scene3d.Camera, error) {
		if failed != nil {
			return nil, failed
		}
		if box.Empty() {
			return nil, fmt.Errorf("clip %s shows nothing", r.name)
		}
		gone := whereabouts(nodes)
		here := math3d.AABB{Min: box.Min.Add(gone), Max: box.Max.Add(gone)}
		return scenecore6.FitCamera(scenecore7.OrbitCamera(here, around, 12, 0, 38, aspect), aspect, scenecore8.FitMargin, func(fn func(math3d.Vec3)) {
			for _, c := range scenecore4.BoxCorners(here) {
				fn(c)
			}
		}), nil
	}
}

// fromRight reports whether what moves furthest from its rest in the clip is on the model's right, as rightMoves tells it.
func (r reviewClip) fromRight(nodes []*scene3d.Node) bool {
	where := func() []math3d.Vec3 {
		gone := whereabouts(nodes)
		out := make([]math3d.Vec3, len(nodes))
		for i, n := range nodes {
			out[i] = n.WorldMatrix().TransformPoint(math3d.Vec3{}).Sub(gone)
		}
		return out
	}
	// Over the whole clip, since the moments of a walk that are shown may hold the long stride of one side alone.
	var poses [][]math3d.Vec3
	for i := range reviewMomentSteps {
		r.clip.Pose(r.clip.Length() * time.Duration(i) / reviewMomentSteps)
		poses = append(poses, where())
	}
	r.clip.Reset()
	return rightMoves(where(), poses)
}

// rightMoves reports whether what goes furthest from rest in poses is on the right, at -X, and nothing on the left goes nearly as far, as in a wave but not in a walk.
func rightMoves(rest []math3d.Vec3, poses [][]math3d.Vec3) bool {
	var left, right float32
	for _, pose := range poses {
		for i, p := range pose {
			if far := p.Sub(rest[i]).Len(); rest[i].X < 0 {
				right = max(right, far)
			} else {
				left = max(left, far)
			}
		}
	}
	return left < right*0.7
}

// posed are the -at that name a moment of a clip, and rest the others.
func (l reviewAts) posed() (posed, rest reviewAts) {
	for _, a := range l {
		if a.posed {
			posed = append(posed, a)
		} else {
			rest = append(rest, a)
		}
	}
	return posed, rest
}

// moments are the tiles of the posed -at l of the model at path, called name in what is said, with a warning for each that names no clip.
func (l reviewAts) moments(path, name string, in *climesh.RenderInputs, c *clicore.Common) ([]reviewMoment, []diag.Diagnostic) {
	var out []reviewMoment
	var ds []diag.Diagnostic
	b := in.Sc.Built
	clips := scenefbx.ModelRig(b).Clips
	loaded := map[string]reviewClip{}
	for _, a := range l {
		want := a.clip
		if want == "" && len(clips) == 1 {
			want = clips[0]
		}
		i := slices.IndexFunc(clips, func(s string) bool { return strings.EqualFold(s, want) })
		var cl reviewClip
		ok := i >= 0
		if ok {
			if cl, ok = loaded[clips[i]]; !ok {
				cl, ok = reviewModelClip(path, in, c, clips[i])
				loaded[clips[i]] = cl
			}
		}
		if !ok {
			there := "it has no clips"
			if len(clips) > 0 {
				there = "it has the clips " + strings.Join(clips, ", ")
			}
			ds = append(ds, diag.Diagnostic{
				Severity: diag.Warning, Code: diag.CodeReviewAtUnknown, Stage: diag.StageLint, File: name, Field: "at",
				Message: fmt.Sprintf("-at %s: %s", a.said, there),
				Fix:     "name one of its clips, such as -at 'clip=walk t=0.3 on=knee'",
			})
			continue
		}
		at := time.Duration(a.t * float64(time.Second))
		switch {
		case a.share:
			at = time.Duration(a.t * float64(cl.clip.Length()))
		case a.t < 0:
			at = cl.telling(b, 1)[0]
		}
		at = min(at, cl.clip.Length()).Round(time.Millisecond)
		label := momentLabel(cl.name, at)
		if a.label != "" {
			label += " " + strings.ToUpper(a.label)
		}
		cl.clip.Reset()
		_, _, unknown := reviewAts{a}.places(name, modelParts(b), bonesOf(b), nil, math3d.AABB{})
		if ds = append(ds, unknown...); len(unknown) > 0 {
			continue
		}
		k := len(out)
		out = append(out, reviewMoment{name: cl.name, clip: cl.clip, at: at, label: label, col: k % reviewCols, row: k / reviewCols, camera: func(aspect float32) (*scene3d.Camera, error) {
			bounds, _, err := scenecore8.TargetBounds(b, "")
			if err != nil {
				return nil, err
			}
			places, _, _ := reviewAts{a}.places(name, modelParts(b), bonesOf(b), nil, bounds)
			p := places[0]
			if p.From.Len() == 0 {
				p.From = math3d.Vec3{X: 0.75, Y: 0.2, Z: 0.63}
			}
			return spotCamera(review.Spot{At: p.Box.Center(), From: p.From.Norm(), Radius: p.Radius}, aspect), nil
		}})
	}
	return out, ds
}

// inPoseOrder are the indices of ms such that the tiles of one pose come together, so that the model is posed once for all of them.
func inPoseOrder(ms []reviewMoment) []int {
	first := map[*animimport.Clip]int{}
	order := make([]int, len(ms))
	for i := range ms {
		order[i] = i
		if _, ok := first[ms[i].clip]; !ok {
			first[ms[i].clip] = i
		}
	}
	slices.SortStableFunc(order, func(i, j int) int {
		return cmp.Or(cmp.Compare(first[ms[i].clip], first[ms[j].clip]), cmp.Compare(ms[i].at, ms[j].at))
	})
	return order
}

package animrootmotion

import (
	"fmt"
	"math"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// Object-space decimation follows the ACL idea of measuring error where it is seen: at virtual vertices a shell distance away from each joint, carried through the whole hierarchy, so a parent key is judged by how far it moves every descendant. Error is sampled at every key time of the source clip.

const (
	adecErrorSpaceLocal  = "local"
	adecErrorSpaceObject = "object"
	adecDefaultShell     = 0.03
	adecDefaultObjTol    = 5e-4
)

// AnimDecimateBoneTol overrides the object-space tolerance, in meters, for the bones whose names match Pattern (a case-insensitive glob).
type AnimDecimateBoneTol struct {
	Pattern string  `json:"pattern"`
	Tol     float64 `json:"tol"`
}

// ParseAnimDecimateBoneTols parses a comma-separated list of pattern=meters pairs, such as "Head=0.0003,*Finger*=0.002".
func ParseAnimDecimateBoneTols(s string) ([]AnimDecimateBoneTol, error) {
	var out []AnimDecimateBoneTol
	for part := range strings.SplitSeq(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		pat, val, ok := strings.Cut(part, "=")
		pat = strings.TrimSpace(pat)
		if !ok || pat == "" {
			return nil, fmt.Errorf("bone tolerance %q must be pattern=meters", part)
		}
		if _, err := path.Match(strings.ToLower(pat), ""); err != nil {
			return nil, fmt.Errorf("bone tolerance pattern %q: %w", pat, err)
		}
		tol, err := strconv.ParseFloat(strings.TrimSpace(val), 64)
		if err != nil || math.IsNaN(tol) || math.IsInf(tol, 0) || tol < 0 {
			return nil, fmt.Errorf("bone tolerance %q must be a finite number of meters >= 0", part)
		}
		out = append(out, AnimDecimateBoneTol{Pattern: pat, Tol: tol})
	}
	return out, nil
}

// adecBoneTol returns the tolerance of the first pattern matching name, or def.
func adecBoneTol(name string, boneTols []AnimDecimateBoneTol, def float64) float64 {
	lower := strings.ToLower(name)
	for _, bt := range boneTols {
		if ok, _ := path.Match(strings.ToLower(bt.Pattern), lower); ok {
			return bt.Tol
		}
	}
	return def
}

type adecVec [3]float64

// adecMat is an affine 3x4 matrix: the upper 3x3 block followed by a translation column.
type adecMat [3][4]float64

func adecIdentity() adecMat {
	return adecMat{{1, 0, 0, 0}, {0, 1, 0, 0}, {0, 0, 1, 0}}
}

func (a adecMat) Mul(b adecMat) adecMat {
	var r adecMat
	for i := range 3 {
		for j := range 4 {
			v := a[i][0]*b[0][j] + a[i][1]*b[1][j] + a[i][2]*b[2][j]
			if j == 3 {
				v += a[i][3]
			}
			r[i][j] = v
		}
	}
	return r
}

// shell returns the world position of the virtual vertex at distance s along local axis ax.
func (a adecMat) shell(ax int, s float64) adecVec {
	return adecVec{a[0][ax]*s + a[0][3], a[1][ax]*s + a[1][3], a[2][ax]*s + a[2][3]}
}

func adecTRS(t adecVec, q adecQuat, s adecVec) adecMat {
	xx, yy, zz := q.X*q.X, q.Y*q.Y, q.Z*q.Z
	xy, xz, yz := q.X*q.Y, q.X*q.Z, q.Y*q.Z
	wx, wy, wz := q.W*q.X, q.W*q.Y, q.W*q.Z
	return adecMat{
		{(1 - 2*(yy+zz)) * s[0], 2 * (xy - wz) * s[1], 2 * (xz + wy) * s[2], t[0]},
		{2 * (xy + wz) * s[0], (1 - 2*(xx+zz)) * s[1], 2 * (yz - wx) * s[2], t[1]},
		{2 * (xz - wy) * s[0], 2 * (yz + wx) * s[1], (1 - 2*(xx+yy)) * s[2], t[2]},
	}
}

func adecDist(a, b adecVec) float64 {
	dx, dy, dz := a[0]-b[0], a[1]-b[1], a[2]-b[2]
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}

// adecObjChan is one translation, rotation or scale channel as the hierarchy evaluator sees it; kept lists the key indices still in the curve.
type adecObjChan struct {
	src    gltf.AnimationChannel
	srcIdx int
	kept   []int
	active bool
}

// adecSeg overrides a channel between two of its keys while a removal is tested; constant holds key lo for every time.
type adecSeg struct {
	ci       int
	lo, hi   int
	constant bool
}

func (c *adecObjChan) Time(k int) float64 { return float64(c.src.Times[k]) }

func (c *adecObjChan) Key(k int) [4]float64 {
	s := c.src.Stride
	v := c.src.Values[k*s : (k+1)*s]
	if c.src.Path == gltf.PathRotation {
		q := adecReadQuat(v)
		return [4]float64{q.X, q.Y, q.Z, q.W}
	}
	return [4]float64{float64(v[0]), float64(v[1]), float64(v[2])}
}

func (c *adecObjChan) interp(lo, hi int, t float64) [4]float64 {
	tLo, tHi := c.Time(lo), c.Time(hi)
	if c.src.Interpolation == gltf.InterpolationStep {
		if t >= tHi {
			return c.Key(hi)
		}
		return c.Key(lo)
	}
	alpha := 0.0
	if dt := tHi - tLo; dt > adecTimeEps {
		alpha = min(max((t-tLo)/dt, 0), 1)
	}
	a, b := c.Key(lo), c.Key(hi)
	if c.src.Path == gltf.PathRotation {
		q := adecSlerp(adecQuat{a[0], a[1], a[2], a[3]}, adecQuat{b[0], b[1], b[2], b[3]}, alpha)
		return [4]float64{q.X, q.Y, q.Z, q.W}
	}
	return [4]float64{a[0] + alpha*(b[0]-a[0]), a[1] + alpha*(b[1]-a[1]), a[2] + alpha*(b[2]-a[2])}
}

func (c *adecObjChan) Sample(t float64, ci int, seg *adecSeg) [4]float64 {
	if c.src.Interpolation == gltf.InterpolationCubicSpline {
		v := animcore.SampleOrigChannelFlat(c.src, float32(t))
		if c.src.Path == gltf.PathRotation {
			q := adecReadQuat(v)
			return [4]float64{q.X, q.Y, q.Z, q.W}
		}
		return [4]float64{float64(v[0]), float64(v[1]), float64(v[2])}
	}
	if seg != nil && seg.ci == ci {
		if seg.constant {
			return c.Key(seg.lo)
		}
		return c.interp(seg.lo, seg.hi, t)
	}
	kept := c.kept
	if t <= c.Time(kept[0]) || len(kept) == 1 {
		return c.Key(kept[0])
	}
	last := kept[len(kept)-1]
	if t >= c.Time(last) {
		return c.Key(last)
	}
	j := sort.Search(len(kept), func(i int) bool { return c.Time(kept[i]) > t })
	return c.interp(kept[j-1], kept[j], t)
}

// adecObjCtx evaluates one clip through the node hierarchy against its source poses.
type adecObjCtx struct {
	doc      *gltf.Document
	parent   []int
	depth    []int
	slot     []int // node -> index into order, or -1 for nodes no channel moves
	order    []int // moving nodes, parents first
	subtree  map[int][]int
	tol      []float64
	shell    float64
	times    []float64
	chans    []adecObjChan
	nodeChan [][3]int // slot -> channel index for translation, rotation, scale, or -1
	static   map[int]adecMat
	restT    []adecVec
	restR    []adecQuat
	restS    []adecVec
	rawWorld [][]adecMat
	rawVert  [][][3]adecVec
	scratch  []adecMat
}

func adecPathSlot(p gltf.TargetPath) int {
	switch p {
	case gltf.PathTranslation:
		return 0
	case gltf.PathRotation:
		return 1
	case gltf.PathScale:
		return 2
	}
	return -1
}

// adecEvaluable reports whether the hierarchy evaluator can sample ch.
func adecEvaluable(doc *gltf.Document, ch gltf.AnimationChannel) bool {
	if adecPathSlot(ch.Path) < 0 || ch.TargetNode < 0 || ch.TargetNode >= len(doc.Nodes) || doc.Nodes[ch.TargetNode].HasMatrix {
		return false
	}
	n := len(ch.Times)
	if n == 0 || ch.Stride < 3 || (ch.Path == gltf.PathRotation && ch.Stride < 4) {
		return false
	}
	if ch.Interpolation == gltf.InterpolationCubicSpline {
		return len(ch.Values) == 3*ch.Stride*n
	}
	return len(ch.Values) >= n*ch.Stride
}

func newAdecObjCtx(doc *gltf.Document, src gltf.Animation, tols adecTolerances) *adecObjCtx {
	nn := len(doc.Nodes)
	x := &adecObjCtx{
		doc:     doc,
		parent:  make([]int, nn),
		depth:   make([]int, nn),
		slot:    make([]int, nn),
		subtree: map[int][]int{},
		tol:     make([]float64, nn),
		shell:   tols.shell,
		static:  map[int]adecMat{},
		scratch: make([]adecMat, nn),
	}
	for i, nd := range doc.Nodes {
		x.parent[i] = nd.Parent
		if nd.Parent < -1 || nd.Parent >= nn {
			x.parent[i] = -1
		}
		x.tol[i] = adecBoneTol(nd.Name, tols.boneTols, tols.objTol)
		rt := animcore.NodeRestValue(doc, i, "translation", 3)
		rs := animcore.NodeRestValue(doc, i, "scale", 3)
		x.restT = append(x.restT, adecVec{float64(rt[0]), float64(rt[1]), float64(rt[2])})
		x.restR = append(x.restR, adecReadQuat(animcore.NodeRestValue(doc, i, "rotation", 4)))
		x.restS = append(x.restS, adecVec{float64(rs[0]), float64(rs[1]), float64(rs[2])})
	}
	for i := range nn {
		d := 0
		for p := x.parent[i]; p >= 0 && d <= nn; p = x.parent[p] {
			d++
		}
		x.depth[i] = d
	}

	moving := make([]bool, nn)
	timeSet := map[float32]struct{}{}
	for _, ch := range src.Channels {
		for _, t := range ch.Times {
			timeSet[t] = struct{}{}
		}
		if adecEvaluable(doc, ch) {
			moving[ch.TargetNode] = true
		}
	}
	for t := range timeSet {
		x.times = append(x.times, float64(t))
	}
	slices.Sort(x.times)

	byDepth := make([]int, nn)
	for i := range byDepth {
		byDepth[i] = i
	}
	slices.SortStableFunc(byDepth, func(a, b int) int { return x.depth[a] - x.depth[b] })
	for _, i := range byDepth {
		if p := x.parent[i]; p >= 0 && moving[p] {
			moving[i] = true
		}
	}
	for i := range x.slot {
		x.slot[i] = -1
	}
	for _, i := range byDepth {
		if moving[i] {
			x.slot[i] = len(x.order)
			x.order = append(x.order, i)
		}
	}
	x.setChannels(src.Channels)

	x.rawWorld = make([][]adecMat, len(x.order))
	x.rawVert = make([][][3]adecVec, len(x.order))
	for s := range x.order {
		x.rawWorld[s] = make([]adecMat, len(x.times))
		x.rawVert[s] = make([][3]adecVec, len(x.times))
	}
	for ti, t := range x.times {
		for s, n := range x.order {
			w := x.parentWorld(n, ti).Mul(x.Local(n, t, nil))
			x.rawWorld[s][ti] = w
			for ax := range 3 {
				x.rawVert[s][ti][ax] = w.shell(ax, x.shell)
			}
		}
	}
	return x
}

// setChannels rebuilds the evaluator from chs; a later channel on the same node and path wins, as when a player applies them in order.
func (x *adecObjCtx) setChannels(chs []gltf.AnimationChannel) {
	x.chans = x.chans[:0]
	x.nodeChan = make([][3]int, len(x.order))
	for s := range x.nodeChan {
		x.nodeChan[s] = [3]int{-1, -1, -1}
	}
	for si, ch := range chs {
		if !adecEvaluable(x.doc, ch) || x.slot[ch.TargetNode] < 0 {
			continue
		}
		kept := make([]int, len(ch.Times))
		for i := range kept {
			kept[i] = i
		}
		x.nodeChan[x.slot[ch.TargetNode]][adecPathSlot(ch.Path)] = len(x.chans)
		x.chans = append(x.chans, adecObjChan{src: ch, srcIdx: si, kept: kept})
	}
	for _, nc := range x.nodeChan {
		for _, ci := range nc {
			if ci >= 0 {
				x.chans[ci].active = true
			}
		}
	}
}

func (x *adecObjCtx) staticWorld(n int) adecMat {
	if n < 0 {
		return adecIdentity()
	}
	if m, ok := x.static[n]; ok {
		return m
	}
	x.static[n] = adecIdentity() // guards against parent cycles
	m := x.staticWorld(x.parent[n]).Mul(x.restLocal(n))
	x.static[n] = m
	return m
}

func (x *adecObjCtx) restLocal(n int) adecMat {
	nd := x.doc.Nodes[n]
	if nd.HasMatrix {
		var m adecMat
		for r := range 3 {
			for c := range 4 {
				m[r][c] = float64(nd.LocalMatrix[c*4+r])
			}
		}
		return m
	}
	return adecTRS(x.restT[n], x.restR[n], x.restS[n])
}

func (x *adecObjCtx) parentWorld(n, ti int) adecMat {
	p := x.parent[n]
	if p >= 0 && x.slot[p] >= 0 {
		return x.rawWorld[x.slot[p]][ti]
	}
	return x.staticWorld(p)
}

func (x *adecObjCtx) Local(n int, t float64, seg *adecSeg) adecMat {
	nd := x.doc.Nodes[n]
	if nd.HasMatrix {
		return x.restLocal(n)
	}
	tr, q, sc := x.restT[n], x.restR[n], x.restS[n]
	if s := x.slot[n]; s >= 0 {
		if ci := x.nodeChan[s][0]; ci >= 0 {
			v := x.chans[ci].Sample(t, ci, seg)
			tr = adecVec{v[0], v[1], v[2]}
		}
		if ci := x.nodeChan[s][1]; ci >= 0 {
			v := x.chans[ci].Sample(t, ci, seg)
			q = adecQuat{v[0], v[1], v[2], v[3]}
		}
		if ci := x.nodeChan[s][2]; ci >= 0 {
			v := x.chans[ci].Sample(t, ci, seg)
			sc = adecVec{v[0], v[1], v[2]}
		}
	}
	return adecTRS(tr, q, sc)
}

// descendants returns n and every node below it, parents first.
func (x *adecObjCtx) descendants(n int) []int {
	if d, ok := x.subtree[n]; ok {
		return d
	}
	out := []int{n}
	for i := 0; i < len(out); i++ {
		for _, c := range x.doc.Nodes[out[i]].Children {
			if c >= 0 && c < len(x.doc.Nodes) && x.parent[c] == out[i] {
				out = append(out, c)
			}
		}
	}
	x.subtree[n] = out
	return out
}

// within reports whether every virtual vertex under the node of seg's channel stays within its bone tolerance at the sample times strictly between tLo and tHi.
func (x *adecObjCtx) within(n int, seg *adecSeg, tLo, tHi float64) bool {
	sub := x.descendants(n)
	start := sort.SearchFloat64s(x.times, tLo)
	for ti := start; ti < len(x.times); ti++ {
		t := x.times[ti]
		if t <= tLo {
			continue
		}
		if t >= tHi {
			break
		}
		for _, d := range sub {
			var pw adecMat
			if d == n {
				pw = x.parentWorld(n, ti)
			} else {
				pw = x.scratch[x.parent[d]]
			}
			w := pw.Mul(x.Local(d, t, seg))
			x.scratch[d] = w
			raw := x.rawVert[x.slot[d]][ti]
			for ax := range 3 {
				if adecDist(w.shell(ax, x.shell), raw[ax]) > x.tol[d] {
					return false
				}
			}
		}
	}
	return true
}

// maxError returns the largest vertex error of the current channels over every sample time, and the node it occurs on (-1 when nothing moves).
func (x *adecObjCtx) maxError() (float64, int) {
	maxErr, maxNode := 0.0, -1
	for ti, t := range x.times {
		for _, n := range x.order {
			var pw adecMat
			if p := x.parent[n]; p >= 0 && x.slot[p] >= 0 {
				pw = x.scratch[p]
			} else {
				pw = x.staticWorld(p)
			}
			w := pw.Mul(x.Local(n, t, nil))
			x.scratch[n] = w
			raw := x.rawVert[x.slot[n]][ti]
			for ax := range 3 {
				if e := adecDist(w.shell(ax, x.shell), raw[ax]); e > maxErr {
					maxErr, maxNode = e, n
				}
			}
		}
	}
	return maxErr, maxNode
}

// greedy removes interior keys of channel ci from first to last, dropping each one whose removal keeps the node's subtree within tolerance against the source clip; the kept neighbours on either side are the previous survivor and the next untested key.
func (x *adecObjCtx) greedy(ci int, collapse bool) {
	c := &x.chans[ci]
	n := len(c.src.Times)
	node := c.src.TargetNode
	if n < 2 || c.src.Interpolation == gltf.InterpolationCubicSpline {
		return
	}
	kept := []int{0}
	for k := 1; k < n-1; k++ {
		lo := kept[len(kept)-1]
		seg := adecSeg{ci: ci, lo: lo, hi: k + 1}
		ok := true
		if c.src.Path == gltf.PathRotation {
			a, b := c.Key(lo), c.Key(k+1)
			ok = adecQuatAngleDeg(adecQuat{a[0], a[1], a[2], a[3]}, adecQuat{b[0], b[1], b[2], b[3]}) <= adecMaxRotSpanDeg
		}
		if !ok || !x.within(node, &seg, c.Time(lo), c.Time(k+1)) {
			kept = append(kept, k)
		}
	}
	kept = append(kept, n-1)
	if collapse && len(kept) == 2 {
		seg := adecSeg{ci: ci, lo: 0, constant: true}
		if x.within(node, &seg, c.Time(0), math.Inf(1)) {
			kept = kept[:1]
		}
	}
	c.kept = kept
}

// adecLocalError measures the dropped keys of a decimated channel in its own space, as local mode reports it.
func adecLocalError(ch gltf.AnimationChannel, kept []int) float64 {
	s := ch.Stride
	val := func(k int) []float32 { return ch.Values[k*s : (k+1)*s] }
	maxErr := 0.0
	for j := 0; j+1 < len(kept); j++ {
		lo, hi := kept[j], kept[j+1]
		dt := float64(ch.Times[hi]) - float64(ch.Times[lo])
		for k := lo + 1; k < hi; k++ {
			if ch.Interpolation == gltf.InterpolationStep {
				maxErr = max(maxErr, adecKeyDistance(ch.Path, val(lo), val(k)))
				continue
			}
			alpha := 0.0
			if dt > adecTimeEps {
				alpha = (float64(ch.Times[k]) - float64(ch.Times[lo])) / dt
			}
			maxErr = max(maxErr, adecInterpError(ch.Path, val(lo), val(hi), alpha, val(k)))
		}
	}
	for k := kept[len(kept)-1] + 1; k < len(ch.Times); k++ {
		maxErr = max(maxErr, adecKeyDistance(ch.Path, val(kept[len(kept)-1]), val(k)))
	}
	return maxErr
}

func adecKeptChannel(ch gltf.AnimationChannel, kept []int) animcore.AsliceChannel {
	interp := "LINEAR"
	if ch.Interpolation == gltf.InterpolationStep {
		interp = "STEP"
	}
	outTimes := make([]float32, len(kept))
	outVals := make([]float32, 0, len(kept)*ch.Stride)
	for i, k := range kept {
		outTimes[i] = adecCleanZero(ch.Times[k])
		for d := range ch.Stride {
			outVals = append(outVals, adecCleanZero(ch.Values[k*ch.Stride+d]))
		}
	}
	if ch.Path == gltf.PathRotation {
		adecUnwrapQuats(outVals)
	}
	return animcore.AsliceChannel{Node: ch.TargetNode, Path: string(ch.Path), Interpolation: interp, Times: outTimes, Values: outVals, Stride: ch.Stride}
}

// adecDecimateObject decimates the translation, rotation and scale channels of src in object space, deepest joints first so a parent is judged with its children's curves already final; weights and channels the evaluator cannot replace fall back to local tolerances.
func adecDecimateObject(doc *gltf.Document, src gltf.Animation, tols adecTolerances) ([]adecChannelOutcome, *adecObjCtx) {
	x := newAdecObjCtx(doc, src, tols)
	byChan := make(map[int]int, len(x.chans)) // source channel index -> evaluator channel
	order := make([]int, 0, len(x.chans))
	for ci, c := range x.chans {
		if c.active && c.src.Interpolation != gltf.InterpolationCubicSpline {
			byChan[c.srcIdx] = ci
			order = append(order, ci)
		}
	}
	slices.SortStableFunc(order, func(a, b int) int {
		na, nb := x.chans[a].src.TargetNode, x.chans[b].src.TargetNode
		if x.depth[na] != x.depth[nb] {
			return x.depth[nb] - x.depth[na]
		}
		return na - nb
	})
	for _, ci := range order {
		x.greedy(ci, tols.collapseConstant)
	}

	outs := make([]adecChannelOutcome, 0, len(src.Channels))
	for si, ch := range src.Channels {
		if len(ch.Times) == 0 || ch.Stride <= 0 {
			continue
		}
		ci, ok := byChan[si]
		if !ok {
			outs = append(outs, adecDecimateChannel(ch, tols))
			continue
		}
		kept := x.chans[ci].kept
		outs = append(outs, adecChannelOutcome{
			ch:                adecKeptChannel(ch, kept),
			origKeys:          len(ch.Times),
			outKeys:           len(kept),
			maxErr:            adecLocalError(ch, kept),
			constantCollapsed: len(kept) == 1 && len(ch.Times) > 1,
		})
	}
	return outs, x
}

// adecMeasure fills the object-space fields of rep by evaluating the decimated channels through the hierarchy; x is reused when object mode already built it.
func adecMeasure(doc *gltf.Document, src gltf.Animation, out []animcore.AsliceChannel, x *adecObjCtx, tols adecTolerances, rep *AnimDecimateClipReport) {
	for _, ch := range src.Channels {
		rep.EstimatedBytesBefore += 4 * (len(ch.Times) + len(ch.Values))
	}
	chs := make([]gltf.AnimationChannel, 0, len(out))
	for _, ch := range out {
		rep.EstimatedBytesAfter += 4 * (len(ch.Times) + len(ch.Values))
		chs = append(chs, gltf.AnimationChannel{
			TargetNode:    ch.Node,
			Path:          gltf.TargetPath(ch.Path),
			Interpolation: gltf.Interpolation(ch.Interpolation),
			Times:         ch.Times,
			Values:        ch.Values,
			Stride:        ch.Stride,
		})
	}
	if x == nil {
		x = newAdecObjCtx(doc, src, tols)
	}
	x.setChannels(chs)
	maxErr, node := x.maxError()
	rep.MaxObjectError = animcore.R6(maxErr)
	if node >= 0 {
		rep.MaxObjectErrorBone = adecNodeName(doc, node)
	}
}

func adecNodeName(doc *gltf.Document, n int) string {
	if name := doc.Nodes[n].Name; name != "" {
		return name
	}
	return fmt.Sprintf("#%d", n)
}

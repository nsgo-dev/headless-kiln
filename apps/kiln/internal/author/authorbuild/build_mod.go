package authorbuild

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"sort"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Build modifier defaults follow Blender's Build modifier where it has one; the start frame is 0 because Kiln clips start at time 0.
const (
	DefaultBuildModLength     = 100.0
	DefaultBuildModFPS        = 24.0
	DefaultBuildModMaxTargets = 32
	DefaultBuildModDropHeight = 1.0
	DefaultBuildModClip       = "build"
	MaxBuildModTargets        = 256

	buildModTargetPrefix = "build_"
)

// BuildModOptions configures BuildModGLB, Kiln's version of Blender's Build modifier.
type BuildModOptions struct {
	// Start and Length are the build span in frames at FPS.
	Start, Length float64
	// Reverse removes the pieces over the span instead of adding them, last built first.
	Reverse bool
	// Order is index, random, distance or axis.
	Order string
	Seed  int64
	// From is the distance order's origin in world space; nil uses the centre of the model's bounds.
	From *[3]float64
	// Axis is the axis order's sweep direction: x, y or z, optionally signed (-y sweeps top to bottom).
	Axis string
	// Per is face or island: an island builds all its faces at once.
	Per string
	// Attr writes each face's normalized build time into uv1 (TEXCOORD_1.x) or alpha (COLOR_0 alpha); empty writes none.
	Attr string
	// Anim bakes the build into morph targets and a weights clip named Clip.
	Anim bool
	Clip string
	// Grow is how an unbuilt piece hides: collapse (each face to its centroid), scale (each piece from zero about its centre) or drop (each piece raised by DropHeight).
	Grow       string
	DropHeight float64
	FPS        float64
	// MaxTargets bounds the morph targets; each covers a contiguous slice of the build order.
	MaxTargets int
}

// DefaultBuildModOptions returns Blender's Build modifier defaults with a baked animation.
func DefaultBuildModOptions() BuildModOptions {
	return BuildModOptions{
		Length:     DefaultBuildModLength,
		Order:      "index",
		Axis:       "y",
		Per:        "face",
		Anim:       true,
		Clip:       DefaultBuildModClip,
		Grow:       "collapse",
		DropHeight: DefaultBuildModDropHeight,
		FPS:        DefaultBuildModFPS,
		MaxTargets: DefaultBuildModMaxTargets,
	}
}

// BuildModReport summarizes a BuildModGLB run.
type BuildModReport struct {
	Order        string      `json:"order"`
	Per          string      `json:"per"`
	Reverse      bool        `json:"reverse"`
	Seed         int64       `json:"seed,omitempty"`
	From         *[3]float64 `json:"from,omitempty"`
	Axis         string      `json:"axis,omitempty"`
	Faces        int         `json:"faces"`
	Islands      int         `json:"islands"`
	Pieces       int         `json:"pieces"`
	Vertices     int         `json:"vertices"`
	Attr         string      `json:"attr,omitempty"`
	Anim         bool        `json:"anim"`
	Clip         string      `json:"clip,omitempty"`
	Grow         string      `json:"grow,omitempty"`
	MorphTargets int         `json:"morphTargets,omitempty"`
	Keys         int         `json:"keys,omitempty"`
	StartFrame   float64     `json:"startFrame"`
	EndFrame     float64     `json:"endFrame"`
	FPS          float64     `json:"fps"`
	StartTime    float64     `json:"startTime"`
	EndTime      float64     `json:"endTime"`
}

func parseBuildModChoice(name, s string, choices ...string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	for _, c := range choices {
		if v == c {
			return v, nil
		}
	}
	return "", fmt.Errorf("unknown %s %q (want %s)", name, s, strings.Join(choices, ", "))
}

// ParseBuildModAxis returns the axis index and sign of x, y or z with an optional + or - prefix.
func ParseBuildModAxis(s string) (int, float64, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	sign := 1.0
	switch {
	case strings.HasPrefix(v, "-"):
		sign, v = -1, v[1:]
	case strings.HasPrefix(v, "+"):
		v = v[1:]
	}
	switch v {
	case "x":
		return 0, sign, nil
	case "y":
		return 1, sign, nil
	case "z":
		return 2, sign, nil
	}
	return 0, 0, fmt.Errorf("unknown axis %q (want x, y or z, optionally signed)", s)
}

// NormalizeBuildModOptions canonicalizes o's choices in place and reports the first invalid option.
func NormalizeBuildModOptions(o *BuildModOptions) error {
	var err error
	if o.Order, err = parseBuildModChoice("order", o.Order, "index", "random", "distance", "axis"); err != nil {
		return err
	}
	if o.Per, err = parseBuildModChoice("per", o.Per, "face", "island"); err != nil {
		return err
	}
	if strings.TrimSpace(o.Attr) != "" {
		if o.Attr, err = parseBuildModChoice("attr", o.Attr, "uv1", "alpha"); err != nil {
			return err
		}
	}
	if o.Grow, err = parseBuildModChoice("grow", o.Grow, "collapse", "scale", "drop"); err != nil {
		return err
	}
	if _, _, err := ParseBuildModAxis(o.Axis); err != nil {
		return err
	}
	if o.Attr == "" && !o.Anim {
		return errors.New("nothing to write: set Attr, Anim or both")
	}
	finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
	if !finite(o.Start) || o.Start < 0 {
		return fmt.Errorf("start must be a finite frame >= 0, got %v", o.Start)
	}
	if !finite(o.Length) || o.Length <= 0 {
		return fmt.Errorf("length must be finite and > 0 frames, got %v", o.Length)
	}
	if !finite(o.FPS) || o.FPS <= 0 {
		return fmt.Errorf("fps must be finite and > 0, got %v", o.FPS)
	}
	if o.MaxTargets < 1 || o.MaxTargets > MaxBuildModTargets {
		return fmt.Errorf("max targets must be in [1, %d], got %d", MaxBuildModTargets, o.MaxTargets)
	}
	if !finite(o.DropHeight) || (o.Grow == "drop" && o.DropHeight == 0) {
		return fmt.Errorf("drop height must be finite and non-zero for grow drop, got %v", o.DropHeight)
	}
	if o.From != nil && !authorcore.MexpModIsFinite(*o.From) {
		return fmt.Errorf("from must be finite, got %v", *o.From)
	}
	if strings.TrimSpace(o.Clip) == "" {
		o.Clip = DefaultBuildModClip
	}
	return nil
}

// buildModPrim is one drawable part with its triangles in world space.
type buildModPrim struct {
	authorcore.MexpModPrimRef
	drawable *scenemodel.Drawable
	index    int
}

// buildModSchedule is the baked weights clip: Weights[key][group] at Times[key] seconds, linear between keys.
type buildModSchedule struct {
	Times   []float64
	Weights [][]float32
}

// buildModResult is BuildModGLB's in-memory outcome, exposed to tests before export.
type buildModResult struct {
	report BuildModReport
	// faceTime is each face's normalized build time in global face order.
	faceTime []float64
	// faceGroup is each face's morph target group, -1 without Anim.
	faceGroup []int
	// facePiece is each face's piece (itself or its island).
	facePiece []int
	schedule  *buildModSchedule
	prims     []buildModPrim
}

// BuildModGLB applies a Blender-style Build modifier to b in place and returns it as a GLB with b's model clips kept: faces split so each has its own corners, the build time written as a vertex attribute and/or morph targets with a weights clip that assemble the pieces over the span.
func BuildModGLB(b *scenemodel.Built, opts BuildModOptions) ([]byte, BuildModReport, error) {
	if b == nil {
		return nil, BuildModReport{}, errors.New("buildmod: nil built scene")
	}
	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(b, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}
	res, err := applyBuildMod(b, opts)
	if err != nil {
		return nil, BuildModReport{}, err
	}
	glb, _, err := sceneexportglb.ExportGLB(b, modelAnims)
	if err != nil {
		return nil, BuildModReport{}, fmt.Errorf("buildmod: export glb: %w", err)
	}
	if res.schedule != nil {
		channels, err := buildModWeightChannels(glb, res.schedule)
		if err != nil {
			return nil, BuildModReport{}, fmt.Errorf("buildmod: %w", err)
		}
		times := make([]float32, len(res.schedule.Times))
		for i, t := range res.schedule.Times {
			times[i] = float32(t)
		}
		glb, _, err = scenecore6.AppendGLBAnimations(glb, []scenecore4.GLBNodeAnimation{{Name: res.report.Clip, Times: times, Channels: channels}})
		if err != nil {
			return nil, BuildModReport{}, fmt.Errorf("buildmod: append clip: %w", err)
		}
	}
	return glb, res.report, nil
}

func applyBuildMod(b *scenemodel.Built, opts BuildModOptions) (*buildModResult, error) {
	if err := NormalizeBuildModOptions(&opts); err != nil {
		return nil, fmt.Errorf("buildmod: %w", err)
	}
	prims, totalTris := collectBuildModPrims(b)
	if totalTris == 0 {
		return nil, errors.New("buildmod: model has no triangles to build")
	}
	if opts.Anim {
		for _, pr := range prims {
			if len(pr.drawable.MorphTargetNames()) > 0 {
				return nil, fmt.Errorf("buildmod: object %q already has morph targets; bake the animation from a model without them, or write only the attribute", pr.drawable.Object)
			}
		}
	}

	refs := make([]authorcore.MexpModPrimRef, len(prims))
	for i := range prims {
		refs[i] = prims[i].MexpModPrimRef
	}
	islands, vertIsland := mexpModGroupLoose(refs, totalTris, DefaultMeshExplodeWeldTol)

	// Per-face world centroids and island ids in global face order.
	faceCenter := make([][3]float64, totalTris)
	faceIsland := make([]int, totalTris)
	var bMin, bMax [3]float64
	hasBounds := false
	fi := 0
	for pi, pr := range prims {
		for _, tri := range pr.Tris {
			var c [3]float64
			for _, vi := range tri {
				p := pr.WorldPos[vi]
				for k := range 3 {
					c[k] += p[k] / 3
				}
				if authorcore.MexpModIsFinite(p) {
					mexpModIncludeBounds(p, &bMin, &bMax, &hasBounds)
				}
			}
			faceCenter[fi] = c
			faceIsland[fi] = vertIsland[pi][tri[0]]
			fi++
		}
	}

	// Pieces: faces or islands, each with an index key, a centre and its faces.
	facePiece := make([]int, totalTris)
	var pieceFirst []int
	var pieceCenter [][3]float64
	if opts.Per == "island" {
		pieceFirst = make([]int, len(islands))
		pieceCenter = make([][3]float64, len(islands))
		for i, is := range islands {
			pieceFirst[i] = is.firstTri
			pieceCenter[i] = is.center
		}
		copy(facePiece, faceIsland)
	} else {
		pieceFirst = make([]int, totalTris)
		pieceCenter = faceCenter
		for i := range facePiece {
			facePiece[i] = i
			pieceFirst[i] = i
		}
	}
	nPieces := len(pieceFirst)

	rep := BuildModReport{
		Order:      opts.Order,
		Per:        opts.Per,
		Reverse:    opts.Reverse,
		Faces:      totalTris,
		Islands:    len(islands),
		Pieces:     nPieces,
		Vertices:   totalTris * 3,
		Attr:       opts.Attr,
		Anim:       opts.Anim,
		StartFrame: opts.Start,
		EndFrame:   opts.Start + opts.Length,
		FPS:        opts.FPS,
		StartTime:  opts.Start / opts.FPS,
		EndTime:    (opts.Start + opts.Length) / opts.FPS,
	}
	if opts.Order == "random" {
		rep.Seed = opts.Seed
	}
	var from [3]float64
	if opts.Order == "distance" {
		if opts.From != nil {
			from = *opts.From
		} else {
			for k := range 3 {
				from[k] = (bMin[k] + bMax[k]) / 2
			}
		}
		f := from
		rep.From = &f
	}
	if opts.Order == "axis" {
		rep.Axis = strings.ToLower(strings.TrimSpace(opts.Axis))
	}
	if opts.Anim {
		rep.Clip, rep.Grow = opts.Clip, opts.Grow
	}

	order := buildModOrder(opts, pieceFirst, pieceCenter, from)
	// rank[piece] is when the piece changes state: 0 first, nPieces-1 last.
	rank := make([]int, nPieces)
	for r, p := range order {
		if opts.Reverse {
			r = nPieces - 1 - r
		}
		rank[p] = r
	}

	res := &buildModResult{report: rep, faceTime: make([]float64, totalTris), facePiece: facePiece, prims: prims}
	for f := range totalTris {
		if nPieces > 1 {
			res.faceTime[f] = float64(rank[facePiece[f]]) / float64(nPieces-1)
		}
	}

	groups := 0
	if opts.Anim {
		groups = min(opts.MaxTargets, nPieces)
		res.faceGroup = make([]int, totalTris)
		for f := range totalTris {
			res.faceGroup[f] = rank[facePiece[f]] * groups / nPieces
		}
		res.schedule = buildModMakeSchedule(opts, groups, nPieces)
		res.report.MorphTargets = groups
		res.report.Keys = len(res.schedule.Times)
	}

	if err := buildModSplit(b, res, opts, pieceCenter, groups); err != nil {
		return nil, err
	}
	return res, nil
}

func collectBuildModPrims(b *scenemodel.Built) ([]buildModPrim, int) {
	ident := math3d.Mat4Identity()
	var prims []buildModPrim
	total := 0
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		var ref authorcore.MexpModPrimRef
		if d.Node != nil {
			if m := d.Node.WorldMatrix(); m != ident {
				ref.Wm, ref.HasWM = m, true
				if inv, ok := m.Inverse(); ok {
					ref.InvWM, ref.HasInvWM = inv, true
				}
				ref.DetNeg = mexpModMat3Det(m) < 0
			}
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			tris := mexpModExtractTriangles(&p.Mesh)
			if len(tris) == 0 {
				continue
			}
			r := ref
			r.Part, r.Tris = p, tris
			r.WorldPos = make([][3]float64, len(p.Mesh.Positions))
			for i, pos := range p.Mesh.Positions {
				if r.HasWM {
					pos = r.Wm.TransformPoint(pos)
				}
				r.WorldPos[i] = [3]float64{float64(pos.X), float64(pos.Y), float64(pos.Z)}
			}
			prims = append(prims, buildModPrim{MexpModPrimRef: r, drawable: d, index: pi})
			total += len(tris)
		}
	}
	return prims, total
}

// buildModOrder returns the pieces in build order; ties keep index order so every order is deterministic.
func buildModOrder(opts BuildModOptions, first []int, center [][3]float64, from [3]float64) []int {
	n := len(first)
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	byIndex := func(a, b int) bool { return first[a] < first[b] }
	sort.SliceStable(order, func(i, j int) bool { return byIndex(order[i], order[j]) })
	switch opts.Order {
	case "random":
		rng := rand.New(rand.NewPCG(uint64(opts.Seed), 0x6b696c6e4255494c))
		rng.Shuffle(n, func(i, j int) { order[i], order[j] = order[j], order[i] })
	case "distance":
		key := make([]float64, n)
		for i := range key {
			key[i] = math.Sqrt(mexpModDistSq(center[i], from))
		}
		sort.SliceStable(order, func(i, j int) bool { return key[order[i]] < key[order[j]] })
	case "axis":
		ax, sign, _ := ParseBuildModAxis(opts.Axis)
		sort.SliceStable(order, func(i, j int) bool { return sign*center[order[i]][ax] < sign*center[order[j]][ax] })
	}
	return order
}

// buildModMakeSchedule keys each group's weight from hidden to shown across its slice of the span: group g covers ranks [g*n/groups, (g+1)*n/groups).
func buildModMakeSchedule(opts BuildModOptions, groups, n int) *buildModSchedule {
	s := &buildModSchedule{}
	hidden, shown := float32(1), float32(0)
	if opts.Reverse {
		hidden, shown = 0, 1
	}
	key := func(frame float64, j int) {
		w := make([]float32, groups)
		for g := range w {
			if j <= g {
				w[g] = hidden
			} else {
				w[g] = shown
			}
		}
		s.Times = append(s.Times, frame/opts.FPS)
		s.Weights = append(s.Weights, w)
	}
	if opts.Start > 0 {
		key(0, 0)
	}
	for j := 0; j <= groups; j++ {
		r0 := j * n / groups
		key(opts.Start+opts.Length*float64(r0)/float64(n), j)
	}
	return s
}

// weightsAt evaluates the schedule at t seconds, clamped to its first and last keys as glTF does.
func (s *buildModSchedule) weightsAt(t float64) []float32 {
	last := len(s.Times) - 1
	if t <= s.Times[0] {
		return s.Weights[0]
	}
	if t >= s.Times[last] {
		return s.Weights[last]
	}
	k := sort.SearchFloat64s(s.Times, t)
	if s.Times[k] == t {
		return s.Weights[k]
	}
	a := (t - s.Times[k-1]) / (s.Times[k] - s.Times[k-1])
	out := make([]float32, len(s.Weights[k]))
	for g := range out {
		out[g] = float32(float64(s.Weights[k-1][g])*(1-a) + float64(s.Weights[k][g])*a)
	}
	return out
}

func buildModSplitSlice[T any](src []T, tris [][3]uint32, n int) []T {
	if len(src) != n {
		return nil
	}
	out := make([]T, 0, len(tris)*3)
	for _, tri := range tris {
		out = append(out, src[tri[0]], src[tri[1]], src[tri[2]])
	}
	return out
}

// buildModSplit gives every face its own three vertices, writes the build attribute and sets the build morph targets.
func buildModSplit(b *scenemodel.Built, res *buildModResult, opts BuildModOptions, pieceCenter [][3]float64, groups int) error {
	nextMeshID := uint32(0)
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for _, p := range d.Parts {
			nextMeshID = max(nextMeshID, p.MeshID+1)
		}
	}

	// Keep the drawables' existing morph targets and weights through the split.
	type kept struct {
		targets [][]scenemodel.MorphTarget
		weights []float32
	}
	keptBy := map[*scenemodel.Drawable]*kept{}
	for _, pr := range res.prims {
		d := pr.drawable
		if _, ok := keptBy[d]; ok || len(d.MorphTargetNames()) == 0 {
			continue
		}
		k := &kept{targets: make([][]scenemodel.MorphTarget, len(d.Parts)), weights: d.MorphWeights()}
		for pi := range d.Parts {
			k.targets[pi] = d.MorphTargets(pi)
		}
		keptBy[d] = k
	}

	// groupsOf lists the groups that have faces in each drawable, so a drawable carries only the targets it moves.
	groupsOf := map[*scenemodel.Drawable][]bool{}
	fi := 0
	faceBase := make([]int, len(res.prims))
	for i, pr := range res.prims {
		faceBase[i] = fi
		if groups > 0 {
			used := groupsOf[pr.drawable]
			if used == nil {
				used = make([]bool, groups)
				groupsOf[pr.drawable] = used
			}
			for t := range pr.Tris {
				used[res.faceGroup[fi+t]] = true
			}
		}
		fi += len(pr.Tris)
	}

	var drop [3]float64
	if opts.Grow == "drop" {
		drop[1] = opts.DropHeight
	}

	for i := range res.prims {
		pr := &res.prims[i]
		p := pr.Part
		src := p.Mesh
		n := len(src.Positions)
		tris := pr.Tris

		p.Mesh.Positions = buildModSplitSlice(src.Positions, tris, n)
		p.Mesh.Normals = buildModSplitSlice(src.Normals, tris, n)
		p.Mesh.UVs = buildModSplitSlice(src.UVs, tris, n)
		p.Mesh.UV2s = buildModSplitSlice(src.UV2s, tris, n)
		p.Mesh.Tangents = buildModSplitSlice(src.Tangents, tris, n)
		p.Mesh.Colors = buildModSplitSlice(src.Colors, tris, n)
		p.Mesh.LinearColors = buildModSplitSlice(src.LinearColors, tris, n)
		p.VertexColors = buildModSplitSlice(p.VertexColors, tris, n)
		if len(tris) != meshfaces.Triangles(&src) {
			p.Mesh.Faces = nil
		}
		p.Mesh.Indices = make([]uint32, len(tris)*3)
		for v := range p.Mesh.Indices {
			p.Mesh.Indices[v] = uint32(v)
		}
		if p.Skin != nil {
			p.Skin = &scenemodel.PartSkin{
				Joints:  buildModSplitSlice(p.Skin.Joints, tris, n),
				Weights: buildModSplitSlice(p.Skin.Weights, tris, n),
			}
		}
		p.LODs = nil
		p.MeshID = nextMeshID
		nextMeshID++
		worldPos := buildModSplitSlice(pr.WorldPos, tris, n)
		pr.WorldPos = worldPos

		nv := len(p.Mesh.Positions)
		base := faceBase[i]
		switch opts.Attr {
		case "uv1":
			if len(p.Mesh.UVs) != nv {
				// glTF writes TEXCOORD_1 only beside TEXCOORD_0.
				p.Mesh.UVs = make([]math3d.Vec2, nv)
			}
			p.Mesh.UV2s = make([]math3d.Vec2, nv)
			for v := range nv {
				p.Mesh.UV2s[v] = math3d.Vec2{X: float32(res.faceTime[base+v/3])}
			}
		case "alpha":
			cols := p.VertexColors
			if len(cols) != nv {
				cols = p.Mesh.LinearColors
			}
			if len(cols) != nv {
				cols = make([]math3d.Vec4, nv)
				for v := range cols {
					cols[v] = math3d.Vec4{X: 1, Y: 1, Z: 1}
				}
			}
			for v := range nv {
				cols[v].W = float32(res.faceTime[base+v/3])
			}
			p.VertexColors, p.Mesh.LinearColors = cols, cols
		}

		var targets []scenemodel.MorphTarget
		if k := keptBy[pr.drawable]; k != nil {
			for _, t := range k.targets[pr.index] {
				t.Positions = buildModSplitSlice(t.Positions, tris, n)
				t.Normals = buildModSplitSlice(t.Normals, tris, n)
				targets = append(targets, t)
			}
		}
		if used := groupsOf[pr.drawable]; used != nil {
			for g, ok := range used {
				if !ok {
					continue
				}
				dp := make([]math3d.Vec3, nv)
				for v := range nv {
					f := base + v/3
					if res.faceGroup[f] != g {
						continue
					}
					dp[v] = buildModDelta(pr, opts.Grow, v, pieceCenter[res.facePiece[f]], drop)
				}
				targets = append(targets, scenemodel.MorphTarget{Name: fmt.Sprintf("%s%03d", buildModTargetPrefix, g), Positions: dp})
			}
		}
		if len(targets) > 0 || keptBy[pr.drawable] != nil {
			if err := pr.drawable.SetMorphTargets(pr.index, targets); err != nil {
				return fmt.Errorf("buildmod: %w", err)
			}
		}
	}
	b.Meshes = max(b.Meshes, int(nextMeshID))
	for d, k := range keptBy {
		if len(k.weights) > 0 {
			if err := d.SetMorphWeights(k.weights); err != nil {
				return fmt.Errorf("buildmod: %w", err)
			}
		}
	}
	return nil
}

// buildModDelta is the local-space offset that hides split vertex v of pr: to its face's centroid, to its piece's centre, or raised by drop.
func buildModDelta(pr *buildModPrim, grow string, v int, pieceCenter, drop [3]float64) math3d.Vec3 {
	pos := pr.Part.Mesh.Positions
	p := pos[v]
	switch grow {
	case "collapse":
		f := v - v%3
		c := pos[f].Add(pos[f+1]).Add(pos[f+2]).Scale(1.0 / 3)
		return c.Sub(p)
	case "scale":
		c := math3d.Vec3{X: float32(pieceCenter[0]), Y: float32(pieceCenter[1]), Z: float32(pieceCenter[2])}
		if pr.HasWM && pr.HasInvWM {
			c = pr.InvWM.TransformPoint(c)
		}
		return c.Sub(p)
	default:
		return mexpModShiftVertex(&pr.MexpModPrimRef, p, pr.WorldPos[v], drop).Sub(p)
	}
}

// buildModWeightChannels keys the weights of every exported mesh node that carries build targets, read back from mesh.extras.targetNames so the channels follow the exporter's node layout.
func buildModWeightChannels(glb []byte, s *buildModSchedule) ([]scenecore2.GLBNodeChannel, error) {
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb[16:20]) != 0x4E4F534A {
		return nil, errors.New("exported GLB has no JSON chunk")
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	if 20+jLen > len(glb) {
		return nil, errors.New("truncated GLB JSON chunk")
	}
	var doc struct {
		Nodes []struct {
			Mesh *int `json:"mesh"`
		} `json:"nodes"`
		Meshes []struct {
			Extras struct {
				TargetNames []string `json:"targetNames"`
			} `json:"extras"`
		} `json:"meshes"`
	}
	if err := json.Unmarshal(glb[20:20+jLen], &doc); err != nil {
		return nil, err
	}
	var channels []scenecore2.GLBNodeChannel
	for ni, n := range doc.Nodes {
		if n.Mesh == nil || *n.Mesh < 0 || *n.Mesh >= len(doc.Meshes) {
			continue
		}
		names := doc.Meshes[*n.Mesh].Extras.TargetNames
		groups := make([]int, len(names))
		found := false
		for ti, name := range names {
			groups[ti] = -1
			if g, err := strconv.Atoi(strings.TrimPrefix(name, buildModTargetPrefix)); err == nil && strings.HasPrefix(name, buildModTargetPrefix) {
				groups[ti], found = g, true
			}
		}
		if !found {
			continue
		}
		values := make([]float32, 0, len(s.Times)*len(names))
		for _, w := range s.Weights {
			for _, g := range groups {
				if g >= 0 && g < len(w) {
					values = append(values, w[g])
				} else {
					values = append(values, 0)
				}
			}
		}
		channels = append(channels, scenecore2.GLBNodeChannel{Node: ni, Path: "weights", Values: values, Interpolation: "LINEAR"})
	}
	if len(channels) == 0 {
		return nil, errors.New("exported GLB has no mesh node with build targets")
	}
	return channels, nil
}

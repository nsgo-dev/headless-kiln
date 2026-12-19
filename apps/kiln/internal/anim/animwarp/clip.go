package animwarp

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// Clip is one animation of a model sampled for warping.
type Clip struct {
	Index    int
	Name     string
	Duration float64
	// Root is the node whose motion is the clip's root motion.
	Root  string
	Track *Track

	doc   *gltf.Document
	times []float64
}

// LoadClip samples animation ai of doc at fps. The root is rootNode, or when empty the node animrootmotion picks: the highest animated node with a translation channel, preferring root, then hips or pelvis.
func LoadClip(doc *gltf.Document, ai int, rootNode string, fps float64) (*Clip, error) {
	if ai < 0 || ai >= len(doc.Animations) {
		return nil, fmt.Errorf("animation %d out of range", ai)
	}
	if fps <= 0 {
		return nil, errors.New("the sampling rate must be positive")
	}
	a := doc.Animations[ai]
	root, err := animslice.RootMotionNode(doc, a, rootNode)
	if err != nil {
		return nil, err
	}
	dur := animcore.AtrmAnimDuration(a)
	if dur <= 0 {
		return nil, fmt.Errorf("clip %q has no length", a.Name)
	}
	times := animcore.AtrjSampleTimes(dur, fps)
	dur = r6(dur)
	c := &Clip{Index: ai, Name: a.Name, Duration: dur, Root: animcore.AtrjNodeName(doc, root), doc: doc, times: times}
	if c.Name == "" {
		c.Name = fmt.Sprintf("animation_%d", ai)
	}
	tr := &Track{Times: times, Pos: make([][3]float64, len(times)), Yaw: make([]float64, len(times))}
	var calib float64
	err = c.sample(func(k int) {
		m := doc.Nodes[root].WorldMatrix
		tr.Pos[k] = [3]float64{float64(m[12]), float64(m[13]), float64(m[14])}
		// The heading of the root's x axis, which a vault's or flip's pitch leaves level; its z axis stands in when x points up or down.
		hx, lx := math.Atan2(-float64(m[2]), float64(m[0])), math.Hypot(float64(m[0]), float64(m[2]))
		hz, lz := math.Atan2(float64(m[8]), float64(m[10])), math.Hypot(float64(m[8]), float64(m[10]))
		if k == 0 && lx > 1e-6 && lz > 1e-6 {
			calib = wrapPi(hx - hz)
		}
		raw := hx
		if lx < 0.3 && lz > lx {
			raw = hz + calib
		}
		tr.Yaw[k] = raw
	})
	if err != nil {
		return nil, err
	}
	h0 := tr.Yaw[0]
	tr.Yaw[0] = 0
	for k := 1; k < len(times); k++ {
		raw := tr.Yaw[k]
		tr.Yaw[k] = tr.Yaw[k-1] + wrapPi(raw-h0-tr.Yaw[k-1])
	}
	for k := range tr.Pos {
		for i := range tr.Pos[k] {
			tr.Pos[k][i] = r6(tr.Pos[k][i])
		}
		tr.Yaw[k] = r6(tr.Yaw[k])
	}
	c.Track = tr
	return c, nil
}

// sample poses the clip at each track time and calls at with the frame's index once world matrices are current.
func (c *Clip) sample(at func(k int)) error {
	a := &c.doc.Animations[c.Index]
	rest := animcore.AtrjSnapshotRest(c.doc)
	defer animcore.AtrjRestoreRest(c.doc, rest)
	for k, t := range c.times {
		animcore.AtrjRestoreRest(c.doc, rest)
		a.Apply(c.doc, float32(t))
		if err := c.doc.ComputeWorldMatrices(); err != nil {
			return fmt.Errorf("pose at %gs: %w", r6(t), err)
		}
		at(k)
	}
	return nil
}

// JointPositions samples the world positions of the named nodes at the track's times.
func (c *Clip) JointPositions(names []string) ([][][3]float64, error) {
	nodes, err := animcore.AtrjResolveTrackedNodes(c.doc, &c.doc.Animations[c.Index], names)
	if err != nil {
		return nil, err
	}
	pos := make([][][3]float64, len(nodes))
	for i := range pos {
		pos[i] = make([][3]float64, len(c.Track.Times))
	}
	err = c.sample(func(k int) {
		for i, n := range nodes {
			m := c.doc.Nodes[n].WorldMatrix
			pos[i][k] = [3]float64{float64(m[12]), float64(m[13]), float64(m[14])}
		}
	})
	return pos, err
}

// localOffset is p relative to the root at time t, in the root's frame.
func (c *Clip) localOffset(p [3]float64, t float64) [3]float64 {
	at := c.Track.At(t)
	o := rotY(sub(p, at.Pos), -at.Yaw)
	return [3]float64{r6(o[0]), r6(o[1]), r6(o[2])}
}

// Measure fills in w's root delta and, from effectors' positions at its end (their mean, none for the root itself), its target offset.
func (c *Clip) Measure(w *Window, effectors []string) error {
	d := c.Track.Delta(w.Start, w.End)
	w.RootDelta = Delta{Translation: [3]float64{r6(d.Translation[0]), r6(d.Translation[1]), r6(d.Translation[2])}, YawDegrees: r6(deg(d.Yaw))}
	w.TargetOffset = [3]float64{}
	w.Effectors = nil
	if len(effectors) == 0 {
		return nil
	}
	pos, err := c.JointPositions(effectors)
	if err != nil {
		return err
	}
	var mean [3]float64
	for _, p := range pos {
		q := c.interp(p, w.End)
		for i := range mean {
			mean[i] += q[i] / float64(len(pos))
		}
	}
	w.TargetOffset = c.localOffset(mean, w.End)
	w.Effectors = effectors
	return nil
}

// interp is the sampled series p at time t, linear between the track's times.
func (c *Clip) interp(p [][3]float64, t float64) [3]float64 {
	tr := c.Track
	n := len(tr.Times)
	if t <= tr.Times[0] {
		return p[0]
	}
	for k := 1; k < n; k++ {
		if t <= tr.Times[k] {
			u := (t - tr.Times[k-1]) / (tr.Times[k] - tr.Times[k-1])
			return [3]float64{p[k-1][0] + u*(p[k][0]-p[k-1][0]), p[k-1][1] + u*(p[k][1]-p[k-1][1]), p[k-1][2] + u*(p[k][2]-p[k-1][2])}
		}
	}
	return p[n-1]
}

// WindowFromSpec measures a -window spec on the clip.
func (c *Clip) WindowFromSpec(sp Spec, effectors []string) (Window, error) {
	w := Window{Target: sp.Target, Start: r6(sp.Start), End: r6(sp.End), Warp: sp.Mode.Components(), Source: SourceManual}
	if sp.Start < 0 || sp.End > c.Duration+1e-6 || sp.End <= sp.Start {
		// Validate reports it with the other windows' problems.
		return w, nil
	}
	err := c.Measure(&w, effectors)
	return w, err
}

// DefaultEffectors are the hands and feet of the model's humanoid rig, the joints a vault or climb plants, as the inferred bone map names them; nodes named like hands or feet stand in on a model without a skin.
func DefaultEffectors(doc *gltf.Document) []string {
	var out []string
	if rig, err := anim3d.NewRigAllSkins(doc); err == nil {
		bm := animcore.InferredBoneMap(doc, rig)
		for _, role := range []string{"LeftHand", "RightHand", "LeftFoot", "RightFoot"} {
			if name := bm.Bones[role]; name != "" {
				out = append(out, name)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	for _, n := range doc.Nodes {
		low := strings.ToLower(n.Name)
		if strings.HasSuffix(low, "hand") || strings.HasSuffix(low, "foot") || strings.HasPrefix(low, "hand") || strings.HasPrefix(low, "foot") {
			out = append(out, n.Name)
		}
	}
	return out
}

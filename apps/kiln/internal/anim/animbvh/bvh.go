package animbvh

import (
	"bufio"
	"bytes"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// BVH is a Biovision hierarchy motion capture file: a joint tree with rest offsets and per-joint channels, and one value per channel per frame.
type BVH struct {
	Joints    []BVHJoint
	FrameTime float64
	// Motion holds each frame's channel values in joint order.
	Motion [][]float64
	// lowest is the lowest point of the rest skeleton, end sites included, relative to the root: the root stands this far above the floor.
	lowest float64
}

// BVHJoint is one joint of a BVH hierarchy. Channels name its motion values in order, from Xposition, Yposition, Zposition, Xrotation, Yrotation and Zrotation, and first is the index of its first one in a frame.
type BVHJoint struct {
	Name     string
	Parent   int
	Offset   [3]float64
	Channels []string
	first    int
}

// bvhError is a BVH parse error at a line.
type bvhError struct {
	line int
	msg  string
}

func (e *bvhError) Error() string { return fmt.Sprintf("line %d: %s", e.line, e.msg) }

// ParseBVH reads a BVH file: the HIERARCHY of ROOT and JOINT blocks with OFFSET, CHANNELS and End Site, then the MOTION section's Frames, Frame Time and one line of channel values per frame (values may wrap across lines). Errors name the line at fault.
func ParseBVH(data []byte) (*BVH, error) {
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 1<<20), 1<<26)
	var toks []string
	var lines []int
	for ln := 1; sc.Scan(); ln++ {
		for _, f := range strings.Fields(sc.Text()) {
			toks = append(toks, f)
			lines = append(lines, ln)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	b := &BVH{}
	i := 0
	errAt := func(format string, args ...any) error {
		ln := 0
		if i < len(lines) {
			ln = lines[i]
		} else if len(lines) > 0 {
			ln = lines[len(lines)-1]
		}
		return &bvhError{line: ln, msg: fmt.Sprintf(format, args...)}
	}
	next := func() (string, error) {
		if i >= len(toks) {
			return "", errAt("unexpected end of file")
		}
		i++
		return toks[i-1], nil
	}
	expect := func(want string) error {
		got, err := next()
		if err != nil {
			return err
		}
		if !strings.EqualFold(got, want) {
			i--
			return errAt("want %s, got %q", want, got)
		}
		return nil
	}
	number := func() (float64, error) {
		s, err := next()
		if err != nil {
			return 0, err
		}
		v, err := strconv.ParseFloat(s, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			i--
			return 0, errAt("want a number, got %q", s)
		}
		return v, nil
	}
	offset := func() ([3]float64, error) {
		var o [3]float64
		if err := expect("OFFSET"); err != nil {
			return o, err
		}
		for k := range o {
			v, err := number()
			if err != nil {
				return o, err
			}
			o[k] = v
		}
		return o, nil
	}
	if err := expect("HIERARCHY"); err != nil {
		return nil, err
	}
	nch := 0
	lowest := 0.0
	// joint reads a ROOT or JOINT block whose keyword has been read; base is its parent's rest position.
	var joint func(parent int, base [3]float64) error
	joint = func(parent int, base [3]float64) error {
		name, err := next()
		if err != nil {
			return err
		}
		if err := expect("{"); err != nil {
			return err
		}
		off, err := offset()
		if err != nil {
			return err
		}
		j := BVHJoint{Name: name, Parent: parent, Offset: off, first: nch}
		// Positions are relative to the root's, which stands at the origin.
		var pos [3]float64
		if parent >= 0 {
			pos = [3]float64{base[0] + off[0], base[1] + off[1], base[2] + off[2]}
			lowest = min(lowest, pos[1])
		}
		if err := expect("CHANNELS"); err != nil {
			return err
		}
		n, err := number()
		if err != nil {
			return err
		}
		if n < 0 || n > 6 || n != math.Trunc(n) {
			i--
			return errAt("want 0 to 6 channels, got %v", n)
		}
		for range int(n) {
			c, err := next()
			if err != nil {
				return err
			}
			switch c {
			case "Xposition", "Yposition", "Zposition", "Xrotation", "Yrotation", "Zrotation":
			default:
				i--
				return errAt("unknown channel %q (want Xposition, Yposition, Zposition, Xrotation, Yrotation or Zrotation)", c)
			}
			j.Channels = append(j.Channels, c)
		}
		nch += len(j.Channels)
		self := len(b.Joints)
		b.Joints = append(b.Joints, j)
		for {
			kw, err := next()
			if err != nil {
				return err
			}
			switch strings.ToUpper(kw) {
			case "JOINT":
				if err := joint(self, pos); err != nil {
					return err
				}
			case "END":
				if err := expect("Site"); err != nil {
					return err
				}
				if err := expect("{"); err != nil {
					return err
				}
				eo, err := offset()
				if err != nil {
					return err
				}
				lowest = min(lowest, pos[1]+eo[1])
				if err := expect("}"); err != nil {
					return err
				}
			case "}":
				return nil
			default:
				i--
				return errAt("want JOINT, End Site or }, got %q", kw)
			}
		}
	}
	if err := expect("ROOT"); err != nil {
		return nil, err
	}
	if err := joint(-1, [3]float64{}); err != nil {
		return nil, err
	}
	b.lowest = lowest
	if err := expect("MOTION"); err != nil {
		return nil, err
	}
	if err := expect("Frames:"); err != nil {
		return nil, err
	}
	nf, err := number()
	if err != nil {
		return nil, err
	}
	if nf < 1 || nf != math.Trunc(nf) {
		i--
		return nil, errAt("want a whole number of frames, at least 1, got %v", nf)
	}
	if err := expect("Frame"); err != nil {
		return nil, err
	}
	if err := expect("Time:"); err != nil {
		return nil, err
	}
	if b.FrameTime, err = number(); err != nil {
		return nil, err
	}
	if b.FrameTime <= 0 {
		i--
		return nil, errAt("want a positive frame time, got %v", b.FrameTime)
	}
	if d := nf * b.FrameTime; d > maxDuration.Seconds() {
		i--
		return nil, errAt("%v frames of %v seconds last %.0f hours: want at most %.0f", nf, b.FrameTime, d/3600, maxDuration.Hours())
	}
	for f := range int(nf) {
		row := make([]float64, nch)
		for k := range row {
			if i >= len(toks) {
				return nil, errAt("frame %d of %d has %d of its %d channel values", f+1, int(nf), k, nch)
			}
			if row[k], err = number(); err != nil {
				return nil, err
			}
		}
		b.Motion = append(b.Motion, row)
	}
	if i < len(toks) {
		return nil, errAt("unexpected %q after the last of %d frames", toks[i], int(nf))
	}
	return b, nil
}

// maxDuration is the longest motion Parse reads, a whole day's recording.
const maxDuration = 24 * time.Hour

// Duration is the motion's length: the time from its first frame to its last.
func (b *BVH) Duration() time.Duration {
	return time.Duration(math.Round(float64(len(b.Motion)-1) * b.FrameTime * float64(time.Second)))
}

// local returns joint j's local transform in frame f. A joint's rotation channels compose in their listed order (Zrotation Xrotation Yrotation is Rz·Rx·Ry), in degrees; its position channels set its translation, as Blender reads them, and otherwise its offset does.
func (b *BVH) Local(j, f int) math3d.Transform {
	jt := b.Joints[j]
	t := math3d.TransformIdentity()
	t.Pos = math3d.Vec3{X: float32(jt.Offset[0]), Y: float32(jt.Offset[1]), Z: float32(jt.Offset[2])}
	vals := b.Motion[f][jt.first : jt.first+len(jt.Channels)]
	for k, c := range jt.Channels {
		v := vals[k]
		switch c {
		case "Xposition":
			t.Pos.X = float32(v)
		case "Yposition":
			t.Pos.Y = float32(v)
		case "Zposition":
			t.Pos.Z = float32(v)
		case "Xrotation":
			t.Rot = t.Rot.Mul(animcore.RotX(v * math.Pi / 180))
		case "Yrotation":
			t.Rot = t.Rot.Mul(animcore.RotY(v * math.Pi / 180))
		case "Zrotation":
			t.Rot = t.Rot.Mul(animcore.RotZ(v * math.Pi / 180))
		}
	}
	t.Rot = t.Rot.Norm()
	return t
}

// Rig returns the BVH skeleton as a rig in its rest pose, every joint unturned at its offset, the root standing with the lowest rest joint or end site on Y = 0 above where it starts the motion, so a retarget measures hip height and travel from there.
func (b *BVH) Rig() (*anim3d.Rig, error) {
	bones := make([]anim3d.BoneDesc, len(b.Joints))
	for j, jt := range b.Joints {
		rest := math3d.TransformIdentity()
		rest.Pos = math3d.Vec3{X: float32(jt.Offset[0]), Y: float32(jt.Offset[1]), Z: float32(jt.Offset[2])}
		if jt.Parent < 0 {
			start := b.Local(j, 0).Pos
			rest.Pos = math3d.Vec3{X: start.X, Y: float32(-b.lowest), Z: start.Z}
		}
		bones[j] = anim3d.BoneDesc{Name: jt.Name, Parent: jt.Parent, Rest: rest}
	}
	return anim3d.NewRigFromBones(bones)
}

// Clip returns the motion as a clip of the Rig named name, a LINEAR key per frame for every joint's rotation and for the translation of joints with position channels.
func (b *BVH) Clip(name string, rig *anim3d.Rig) *anim3d.Clip {
	c := &anim3d.Clip{Name: name, Duration: b.Duration(), JointCount: len(b.Joints)}
	for j, jt := range b.Joints {
		rest := rig.RestTransform(j)
		tr := anim3d.JointTrack{JointIndex: j, Translations: []anim3d.Vec3Keyframe{{Value: rest.Pos}}, Scales: []anim3d.Vec3Keyframe{{Value: rest.Scale}}}
		moves := false
		for _, ch := range jt.Channels {
			moves = moves || strings.HasSuffix(ch, "position")
		}
		if moves {
			tr.Translations = tr.Translations[:0]
		}
		var prev math3d.Quat
		for f := range b.Motion {
			at := time.Duration(math.Round(float64(f) * b.FrameTime * float64(time.Second)))
			l := b.Local(j, f)
			if f > 0 && prev.Dot(l.Rot) < 0 {
				l.Rot = math3d.Quat{X: -l.Rot.X, Y: -l.Rot.Y, Z: -l.Rot.Z, W: -l.Rot.W}
			}
			prev = l.Rot
			tr.Rotations = append(tr.Rotations, anim3d.QuatKeyframe{Time: at, Value: l.Rot})
			if moves {
				tr.Translations = append(tr.Translations, anim3d.Vec3Keyframe{Time: at, Value: l.Pos})
			}
		}
		c.Tracks = append(c.Tracks, tr)
	}
	return c
}

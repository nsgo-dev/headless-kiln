package authormorph

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// The jaw modes LipSyncOptions.Jaw takes: auto drives a jaw joint when the rig has one, on requires one and off leaves the jaw alone.
const (
	LipJawAuto = "auto"
	LipJawOn   = "on"
	LipJawOff  = "off"
)

// LipJawModes are the values LipSyncOptions.Jaw accepts.
var LipJawModes = []string{LipJawAuto, LipJawOn, LipJawOff}

// LipJawAxes are the values LipSyncOptions.JawAxis accepts; auto picks the joint's local axis whose rotation moves the chin down most.
var LipJawAxes = []string{"auto", "x", "y", "z"}

const (
	// DefaultLipJawMax is the widest jaw opening in degrees, on an open "aa", when no viseme shapes also open the mouth.
	DefaultLipJawMax = 18.0
	// LipJawShapeFactor scales DefaultLipJawMax when viseme shapes are driven too: their mouth shapes already open the lips, so the jaw opens half as far and the two together do not open the mouth twice.
	LipJawShapeFactor = 0.5
	// MaxLipJawMax bounds LipSyncOptions.JawMax; a jaw opened further than this dislocates.
	MaxLipJawMax = 45.0
)

// lipJawOpen is how far each viseme opens the jaw, as a fraction of the widest opening: open vowels widest, rounded vowels medium, spread vowels and most consonants small, and the lips' closures (m, b, p and f, v) and silence shut.
var lipJawOpen = map[Viseme]float64{
	VisemeSIL: 0,
	VisemePP:  0,
	VisemeFF:  0,
	VisemeTH:  0.25,
	VisemeDD:  0.3,
	VisemeKK:  0.4,
	VisemeCH:  0.3,
	VisemeSS:  0.15,
	VisemeNN:  0.25,
	VisemeRR:  0.35,
	VisemeAA:  1,
	VisemeE:   0.45,
	VisemeIH:  0.3,
	VisemeOH:  0.7,
	VisemeOU:  0.45,
}

// lipJawFraction is the jaw opening at t, 0 to 1, from the same co-articulated viseme weights the morph targets follow. Once silence or a lip closure (m/b/p, f/v) carries most of the weight the jaw shuts fully, rather than holding the small opening the next viseme's anticipation would leave: the lips cannot meet with the jaw open, and a resting jaw does not creep open before a line.
func lipJawFraction(cues []VisemeCue, t float64) float64 {
	w := evalCoarticulatedVisemes(cues, t)
	open, voiced := 0.0, 0.0
	for _, v := range AllVisemes {
		open += w[v] * lipJawOpen[v]
		voiced += w[v]
	}
	closure := w[VisemePP] + w[VisemeFF] + max(0, 1-voiced)
	open *= 1 - smoothstep((closure-0.5)/0.35)
	return Clamp01(open)
}

// lipJaw is the jaw joint a lip-sync clip turns.
type lipJaw struct {
	node int
	name string
	rest math3d.Quat
	// axis is the joint-local axis turning it by a positive angle opens the mouth; label names it, signed, as "-x".
	axis  math3d.Vec3
	label string
}

// findLipJaw finds the rig's jaw joint through the shared humanoid bone map, under any naming the map knows, and the local axis that opens it; nil when the rig has none.
func findLipJaw(doc *gltf.Document, axisOpt string) *lipJaw {
	bm, err := animcore.DetectRigBoneMap(doc)
	if err != nil {
		return nil
	}
	name := bm.Bones["jaw"]
	if name == "" {
		return nil
	}
	node := -1
	for _, sk := range doc.Skins {
		if i := slices.IndexFunc(sk.Joints, func(j int) bool { return j >= 0 && j < len(doc.Nodes) && doc.Nodes[j].Name == name }); i >= 0 {
			node = sk.Joints[i]
			break
		}
	}
	if node < 0 {
		return nil
	}
	n := doc.Nodes[node]
	_, worldRot, _, ok := n.WorldMatrix.Decompose()
	if !ok {
		worldRot = math3d.QuatIdentity()
	}
	down := worldRot.Inverse().RotateVec3(math3d.Vec3{Y: -1})
	chin := lipJawChin(doc, node, worldRot)

	axes := []math3d.Vec3{{X: 1}, {Y: 1}, {Z: 1}}
	names := []string{"x", "y", "z"}
	best, bestScore := 0, 0.0
	for i, a := range axes {
		if axisOpt != "" && axisOpt != "auto" && axisOpt != names[i] {
			continue
		}
		// A positive turn about a moves the chin along a × chin.
		s := float64(a.Cross(chin).Dot(down))
		if math.Abs(s) > math.Abs(bestScore) || (axisOpt != "" && axisOpt != "auto") {
			best, bestScore = i, s
		}
	}
	axis, label := axes[best], "+"+names[best]
	if bestScore < 0 {
		axis, label = axis.Scale(-1), "-"+names[best]
	}
	return &lipJaw{node: node, name: name, rest: n.Rotation.Norm(), axis: axis, label: label}
}

// lipJawChin is the chin in the jaw joint's frame at rest: the centre of the skin it carries, weighted by its weights, else the centre of its child joints, else a point below and in front of it, as a rig facing +Z has it.
func lipJawChin(doc *gltf.Document, jaw int, worldRot math3d.Quat) math3d.Vec3 {
	var sum [3]float64
	var total float64
	for _, n := range doc.Nodes {
		if n.Mesh < 0 || n.Mesh >= len(doc.Meshes) || n.Skin < 0 || n.Skin >= len(doc.Skins) {
			continue
		}
		sk := doc.Skins[n.Skin]
		ji := slices.Index(sk.Joints, jaw)
		if ji < 0 {
			continue
		}
		ibm := math3d.Mat4Identity()
		if ji < len(sk.InverseBindMatrices) {
			ibm = sk.InverseBindMatrices[ji]
		}
		for _, p := range doc.Meshes[n.Mesh].Primitives {
			for set, joints := range p.Joints {
				if set >= len(p.Weights) || len(joints) != len(p.Positions) || len(p.Weights[set]) != len(p.Positions) {
					continue
				}
				for v, js := range joints {
					ws := p.Weights[set][v]
					for k, w := range [4]float32{ws.X, ws.Y, ws.Z, ws.W} {
						if int(js[k]) != ji || w <= 0 {
							continue
						}
						q := ibm.TransformPoint(p.Positions[v])
						sum[0] += float64(w) * float64(q.X)
						sum[1] += float64(w) * float64(q.Y)
						sum[2] += float64(w) * float64(q.Z)
						total += float64(w)
					}
				}
			}
		}
	}
	if total > 1e-9 {
		return math3d.Vec3{X: float32(sum[0] / total), Y: float32(sum[1] / total), Z: float32(sum[2] / total)}
	}
	if kids := doc.Nodes[jaw].Children; len(kids) > 0 {
		var c math3d.Vec3
		for _, k := range kids {
			c = c.Add(doc.Nodes[k].Translation)
		}
		if c = c.Scale(1 / float32(len(kids))); c.Len() > 1e-6 {
			return c
		}
	}
	return worldRot.Inverse().RotateVec3(math3d.Vec3{Y: -1, Z: 1})
}

// lipJawChannel turns the jaw by frac × maxDeg degrees at each of times, returning the rotation channel and the angles in degrees.
func lipJawChannel(j *lipJaw, cues []VisemeCue, times []float64, maxDeg float64) (rot []float32, deg []float64) {
	rot = make([]float32, 0, 4*len(times))
	deg = make([]float64, len(times))
	for i, t := range times {
		d := Round6(min(maxDeg, lipJawFraction(cues, t)*maxDeg))
		deg[i] = d
		q := j.rest.Mul(math3d.QuatFromAxisAngle(j.axis, float32(d*math.Pi/180))).Norm()
		rot = append(rot, q.X, q.Y, q.Z, q.W)
	}
	return rot, deg
}

// lipJawAnimated reports whether doc's animation named clip already has a track on node.
func lipJawAnimated(doc *gltf.Document, clip string, node int) bool {
	for _, a := range doc.Animations {
		if a.Name == clip && slices.ContainsFunc(a.Channels, func(c gltf.AnimationChannel) bool { return c.TargetNode == node }) {
			return true
		}
	}
	return false
}

// checkLipJawOptions validates the jaw fields of LipSyncOptions.
func checkLipJawOptions(o LipSyncOptions) error {
	if o.Jaw != "" && !slices.Contains(LipJawModes, o.Jaw) {
		return fmt.Errorf("unknown jaw mode %q (want auto, on or off)", o.Jaw)
	}
	if o.JawAxis != "" && !slices.Contains(LipJawAxes, o.JawAxis) {
		return fmt.Errorf("unknown jaw axis %q (want auto, x, y or z)", o.JawAxis)
	}
	if o.JawMax != 0 && (math.IsNaN(o.JawMax) || o.JawMax <= 0 || o.JawMax > MaxLipJawMax) {
		return fmt.Errorf("jaw-max must be > 0 and at most %g degrees, got %v", MaxLipJawMax, o.JawMax)
	}
	return nil
}

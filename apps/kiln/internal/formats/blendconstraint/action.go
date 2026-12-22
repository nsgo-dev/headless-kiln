package blendconstraint

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"math"
)

// Action constraint fields: the target channel it reads (bActionConstraint.type), its flag bits and its mix modes, as the Python API sets them in the saved file.
const (
	actionRotX   = 0
	actionScaleX = 10
	actionLocX   = 20

	actionObjectAction = 1
	actionEvalTime     = 2
)

// actionMix turns an Action constraint's mix mode into Copy Transforms' that combines the same way.
var actionMix = map[int64]int64{0: mixAfterFull, 1: mixAfter, 2: mixBefore, 3: mixBeforeFull, 4: mixAfterSplit, 5: mixBeforeSplit, 6: mixReplace}

func action(x *solveCtx) (blend.Mat4, bool) {
	d := x.c.Data
	act := x.sv.s.sc.ConstraintActions[d.Deref("act")]
	if act == nil {
		return x.own, false
	}
	slot := act.SlotFor(int(d.Int("action_slot_handle")), "OB")
	if slot == nil {
		return x.own, false
	}
	start, end := d.Float("start"), d.Float("end")
	var t float64
	if d.Int("flag")&actionEvalTime != 0 {
		t = d.Float("eval_time")
	} else {
		if len(x.tars) == 0 || !x.valid[0] {
			return x.own, false
		}
		lo, hi := d.Float("min"), d.Float("max")
		if lo == hi {
			return x.own, false
		}
		t = (actionValue(x.tars[0], d.Int("type")) - lo) / (hi - lo)
	}
	frame := start + min(max(t, 0), 1)*(end-start)
	ch := slot.Channels()
	curves := ch.Object
	if x.owner.b != nil && d.Int("flag")&actionObjectAction == 0 {
		curves = ch.Bones[x.owner.b.Name]
	}
	tr := blend.Transform{Scale: [3]float64{1, 1, 1}, DScale: [3]float64{1, 1, 1}, Quat: [4]float64{1}, DQuat: [4]float64{1}, AxisAngle: [4]float64{0, 0, 1}, DAxisAngle: [4]float64{0, 0, 1}, RotMode: x.ownerRotMode()}
	blend.Apply(curves, frame, &tr)
	return mixMatrix(actionMix[d.Int("mix_mode")], x.own, tr.Matrix()), true
}

// actionValue reads the channel an Action constraint maps to the action's frames off the target matrix m: a location, an XYZ Euler angle or an axis's scale.
func actionValue(m blend.Mat4, channel int64) float64 {
	switch {
	case channel >= actionLocX:
		return translation(m)[min(channel-actionLocX, 2)]
	case channel >= actionScaleX:
		return axisLengths(m)[min(channel-actionScaleX, 2)]
	}
	// The angle is compared with the constraint's range in degrees.
	e := matEuler(normalized3(m), 1)
	return e[min(max(channel-actionRotX, 0), 2)] * 180 / math.Pi
}

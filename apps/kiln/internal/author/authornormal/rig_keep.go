package authornormal

import (
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// RigInput is a .glb whose skins or clips a transform-baking command must keep.
type RigInput struct {
	GLB        []byte
	Skins      int
	Animations int
}

// LoadRigInput reads path when it is a .glb that carries a skin or an animation, and returns nil for every other input, which the baking path handles unchanged.
func LoadRigInput(path string) (*RigInput, error) {
	if !strings.EqualFold(filepath.Ext(path), ".glb") {
		return nil, nil
	}
	glb, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	skins, anims, err := scenecore5.GLBRigCounts(glb)
	if err != nil || skins+anims == 0 {
		// An unreadable header is left to the loader, which reports it with its own context.
		return nil, nil
	}
	return &RigInput{GLB: glb, Skins: skins, Animations: anims}, nil
}

// Transform applies p' = shift + s*R*p to the rig without baking it into vertices, where R is the Z-up to Y-up turn (when zUp) followed by yawDeg about Y, the same order PivotBuilt and FitScaleBuilt use.
func (r *RigInput) Transform(s float64, zUp bool, yawDeg float64, shift [3]float64) ([]byte, error) {
	q := [4]float64{0, 0, 0, 1}
	if zUp {
		h := math.Sqrt(0.5)
		q = [4]float64{-h, 0, 0, h}
	}
	return r.TransformQuat(s, rigYaw(q, yawDeg), shift)
}

// TransformAxis is Transform with the turn before the yaw given as a row-major rotation matrix, such as one of authorcore.AxisConvertPresets. It fails on a matrix that mirrors, which a rig's node rotations cannot hold.
func (r *RigInput) TransformAxis(s float64, axis [3][3]float64, yawDeg float64, shift [3]float64) ([]byte, error) {
	q, ok := rigMatrixQuat(axis)
	if !ok {
		return nil, fmt.Errorf("keep rig: the axis conversion mirrors the model, which the rig's node rotations cannot hold")
	}
	return r.TransformQuat(s, rigYaw(q, yawDeg), shift)
}

// rigMatrixQuat returns the unit quaternion (x, y, z, w) of the row-major rotation m, and false when m mirrors.
func rigMatrixQuat(m [3][3]float64) ([4]float64, bool) {
	det := m[0][0]*(m[1][1]*m[2][2]-m[1][2]*m[2][1]) - m[0][1]*(m[1][0]*m[2][2]-m[1][2]*m[2][0]) + m[0][2]*(m[1][0]*m[2][1]-m[1][1]*m[2][0])
	if det < 0 {
		return [4]float64{}, false
	}
	tr := m[0][0] + m[1][1] + m[2][2]
	var q [4]float64
	switch {
	case tr > 0:
		k := 0.5 / math.Sqrt(tr+1)
		q = [4]float64{(m[2][1] - m[1][2]) * k, (m[0][2] - m[2][0]) * k, (m[1][0] - m[0][1]) * k, 0.25 / k}
	case m[0][0] > m[1][1] && m[0][0] > m[2][2]:
		k := 2 * math.Sqrt(1+m[0][0]-m[1][1]-m[2][2])
		q = [4]float64{0.25 * k, (m[0][1] + m[1][0]) / k, (m[0][2] + m[2][0]) / k, (m[2][1] - m[1][2]) / k}
	case m[1][1] > m[2][2]:
		k := 2 * math.Sqrt(1+m[1][1]-m[0][0]-m[2][2])
		q = [4]float64{(m[0][1] + m[1][0]) / k, 0.25 * k, (m[1][2] + m[2][1]) / k, (m[0][2] - m[2][0]) / k}
	default:
		k := 2 * math.Sqrt(1+m[2][2]-m[0][0]-m[1][1])
		q = [4]float64{(m[0][2] + m[2][0]) / k, (m[1][2] + m[2][1]) / k, 0.25 * k, (m[1][0] - m[0][1]) / k}
	}
	return q, true
}

// rigYaw returns q followed by yawDeg about Y.
func rigYaw(q [4]float64, yawDeg float64) [4]float64 {
	if yawDeg != 0 {
		half := yawDeg * math.Pi / 360
		y := [4]float64{0, math.Sin(half), 0, math.Cos(half)}
		q = [4]float64{
			y[3]*q[0] + y[0]*q[3] + y[1]*q[2] - y[2]*q[1],
			y[3]*q[1] - y[0]*q[2] + y[1]*q[3] + y[2]*q[0],
			y[3]*q[2] + y[0]*q[1] - y[1]*q[0] + y[2]*q[3],
			y[3]*q[3] - y[0]*q[0] - y[1]*q[1] - y[2]*q[2],
		}
	}
	return q
}

// TransformQuat applies p' = shift + s*R*p to the rig without baking it into vertices, where R is the unit quaternion q (x, y, z, w).
func (r *RigInput) TransformQuat(s float64, q [4]float64, shift [3]float64) ([]byte, error) {
	out, _, err := scenecore8.TransformRig(r.GLB, scenecore3.RigTransform{Scale: s, Rotation: q, Shift: shift})
	if err != nil {
		return nil, fmt.Errorf("keep rig: %w", err)
	}
	return out, nil
}

// Describe names what the input carries, for messages.
func (r *RigInput) Describe() string {
	switch {
	case r.Skins > 0 && r.Animations > 0:
		return "a skinned model with " + rigPlural(r.Animations, "clip")
	case r.Skins > 0:
		return "a skinned model"
	default:
		return "a model with " + rigPlural(r.Animations, "clip")
	}
}

func rigPlural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

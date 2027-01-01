package clispatial

import (
	"cmp"
	"errors"
	"fmt"
	"image"
	"math"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

// ClipSheetFrames is how many moments of a clip without named ones its sheet shows.
const ClipSheetFrames = 8

// Tile size of a clip sheet in pixels.
const (
	clipSheetW = 240
	clipSheetH = 280
)

// ClipSheetMoments are the moments a clip's sheet shows: an attack's own, else ClipSheetFrames spread over its seconds, the last one a loop's repeat of the first left out.
func ClipSheetMoments(rep *animcore.GaitReport, seconds float64, loop bool) []animcore.StrikeMoment {
	if rep != nil && rep.Strike != nil && len(rep.Strike.Moments) > 0 {
		return rep.Strike.Moments
	}
	spans := float64(ClipSheetFrames - 1)
	if loop {
		spans++
	}
	var out []animcore.StrikeMoment
	for i := range ClipSheetFrames {
		out = append(out, animcore.StrikeMoment{Time: float64(i) / spans * seconds})
	}
	return out
}

// ClipSheet renders clip, bound to sc, at each of moments from the side, the front and three quarters, one row each, every tile of a row through the same camera unless the clip travels farther than the character is long, which the camera then follows. left looks from the character's left, else from its right, where a right hand strikes.
func ClipSheet(sc *sceneclothedit1.Scene, clip *animimport.Clip, moments []animcore.StrikeMoment, left bool) (*image.RGBA, error) {
	pose := func(m animcore.StrikeMoment) { clip.Pose(time.Duration(m.Time * float64(time.Second))) }
	boxes := make([]math3d.AABB, len(moments))
	var all math3d.AABB
	var own math3d.Vec3
	for i, m := range moments {
		pose(m)
		b, ok, err := scenecore8.TargetBounds(sc.Built, "")
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, errors.New("clip: -sheet: the model has nothing to render")
		}
		boxes[i] = b
		if i == 0 {
			all = b
		} else {
			all = all.Union(b)
		}
		own = own.Max(b.Size())
	}
	if s := all.Size(); s.X > 1.6*own.X || s.Z > 1.6*own.Z {
		for i, b := range boxes {
			c := b.Center()
			c.Y = all.Center().Y
			h := own.Scale(0.5)
			h.Y = s.Y / 2
			boxes[i] = math3d.AABB{Min: c.Sub(h), Max: c.Add(h)}
		}
	} else {
		for i := range boxes {
			boxes[i] = all
		}
	}
	side := float32(-1)
	name := "right"
	if left {
		side, name = 1, "left"
	}
	views := []struct {
		name   string
		az, el float32
	}{{name, 90 * side, 4}, {"front", 0, 4}, {"3/4", 38 * side, 12}}
	sess, err := renderanime.NewSession(sc.Built, rendercore.Options{W: clipSheetW, H: clipSheetH, MSAA: 4, Device: rendercore.DeviceAuto})
	if err != nil {
		return nil, err
	}
	defer sess.Close()
	var tiles []*image.RGBA
	var labels []string
	for _, v := range views {
		for i, m := range moments {
			pose(m)
			cam := sheetCamera(boxes[i], v.az, v.el)
			img, _, err := sess.Frame(cam)
			if err != nil && !errors.Is(err, rendercore.ErrEmptyRender) {
				return nil, fmt.Errorf("clip: -sheet: %w", err)
			}
			cp := image.NewRGBA(img.Bounds())
			copy(cp.Pix, img.Pix)
			tiles = append(tiles, cp)
			label := fmt.Sprintf("%.4gS", math.Round(m.Time*1000)/1000)
			if m.Name != "" {
				label = m.Name + " " + label
			}
			if i == 0 {
				label = v.name + ": " + label
			}
			labels = append(labels, label)
		}
	}
	return mediacore.LabeledSheet(tiles, labels, len(moments)), nil
}

// sheetCamera looks at box from az degrees round from the front and el above it, without perspective, so poses compare across tiles.
func sheetCamera(box math3d.AABB, az, el float32) *scene3d.Camera {
	const aspect = float32(clipSheetW) / clipSheetH
	a, e := math3d.DegToRad(az), math3d.DegToRad(el)
	dir := math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, a).Mul(math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, -e)).RotateVec3(math3d.Vec3{Z: 1})
	dist := 2*box.Size().Len() + 1
	cam := scene3d.NewOrthographicCamera(box.Center().Add(dir.Scale(dist)), 2, aspect, 0.05, 2*dist)
	cam.LookAt(box.Center(), math3d.Vec3{Y: 1})
	cam.Projection.OrthoHeight = scenecore5.FramedOrthoHeight(box, cam.Right(), cam.Up(), aspect, 1.04)
	return cam
}

// RunPushKnee is the knee angle in degrees a run's leg reaches at push-off when it straightens; under it the runner crouches along.
const RunPushKnee = 160

// BentRunDiag warns that a run of the rig at in never straightens a leg past knee degrees.
func BentRunDiag(in string, knee float64) diag.Diagnostic {
	return diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeRunBentLegs, Stage: diag.StageAnim, File: in,
		Message: fmt.Sprintf("the run never straightens a leg: the knee opens to %.0f degrees at push-off, under %d, so the character crouches along", knee, RunPushKnee),
		Fix:     "run over a gentler slope or give a shorter -stride: the hips ride as low as the ground's steepest step needs; a fast -cadence needs a higher -fps to key its push-off"}
}

// WeaponClipsDiag warns that the weapon of an attack or guard of the rig at in passes into the body or the ground, ok false when it stays out of both.
func WeaponClipsDiag(in string, r *animcore.StrikeReport) (diag.Diagnostic, bool) {
	var where string
	switch {
	case r.BodyGap < 0:
		where = fmt.Sprintf("%.2g m into the body", -r.BodyGap)
	case r.GroundGap < 0:
		where = fmt.Sprintf("%.2g m into the ground", -r.GroundGap)
	default:
		return diag.Diagnostic{}, false
	}
	return diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeWeaponClips, Stage: diag.StageAnim, File: in,
		Message: fmt.Sprintf("the %s goes %s in the %s", cmp.Or(r.Held, r.Weapon+" weapon"), where, cmp.Or(r.Style, "guard")),
		Fix:     "choose another -style or -weapon, or attach a shorter or slimmer weapon, or one held nearer its end, with kiln socket"}, true
}

// StrikeSummary is what the clip command prints of an attack.
func StrikeSummary(r *animcore.StrikeReport) string {
	s := ", " + r.Weapon
	if r.Style != "" {
		s += " " + r.Style
	}
	if r.Held != "" {
		s += " with " + r.Held
	}
	if r.Style != "" {
		s += fmt.Sprintf(", %.2g m lunge", r.Lunge)
		if r.Elbow > 0 {
			s += fmt.Sprintf(", %.3g m reach, elbow %.0f deg at the hit", r.Reach, r.Elbow)
		}
		if r.TipSpeed > 0 {
			s += fmt.Sprintf(", %.2g m/s", r.TipSpeed)
		}
	}
	if r.BodyGap > 0 && r.GroundGap > 0 {
		s += fmt.Sprintf(", blade %.2g m clear of the body and %.2g m of the ground", r.BodyGap, r.GroundGap)
	}
	if r.EdgeOff >= 20 {
		s += fmt.Sprintf(", its edge %.0f deg off the cut", r.EdgeOff)
	}
	return s
}

// CarryClipsDiag warns that what a hand carries through the clip op of the rig at in passes into the body or the ground, ok false when it stays out of both.
func CarryClipsDiag(in, op string, c animcore.CarryReport) (diag.Diagnostic, bool) {
	var where string
	switch {
	case c.BodyGap < 0:
		where = fmt.Sprintf("%.2g m into the body", -c.BodyGap)
	case c.GroundGap < 0:
		where = fmt.Sprintf("%.2g m into the ground", -c.GroundGap)
	default:
		return diag.Diagnostic{}, false
	}
	return diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeWeaponClips, Stage: diag.StageAnim, File: in,
		Message: fmt.Sprintf("the %s goes %s in the %s, whichever way the %s hand carries it", cmp.Or(c.Held, c.Weapon+" weapon"), where, op, c.Hand),
		Fix:     "attach a shorter or slimmer weapon, or one held nearer its end, with kiln socket"}, true
}

// CarrySummary is what the clip command prints of a weapon a hand carries.
func CarrySummary(c animcore.CarryReport) string {
	s := fmt.Sprintf(", %s %s in the %s hand", c.Weapon, cmp.Or(c.Held, "weapon"), c.Hand)
	if c.BodyGap > 0 && c.GroundGap > 0 {
		s += fmt.Sprintf(" %.2g m clear of the body and %.2g m of the ground", c.BodyGap, c.GroundGap)
	}
	return s
}

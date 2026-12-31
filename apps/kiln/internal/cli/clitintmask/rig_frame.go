package clitintmask

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/autorig"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneautorig"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// rigMostSize and rigLeastSize are the longest extents, in metres, past which a model is not in metres: a person in centimetres is over a hundred across, one in metres read as millimetres under two millimetres. The largest creatures and the smallest miniatures lie between.
	rigMostSize  = 50
	rigLeastSize = 0.015
	// rigPerson is about how tall a character stands, in metres, by which a model's unit is guessed.
	rigPerson = 1.6
	// rigLying is how many times deeper than tall a humanoid must be to be lying down.
	rigLying = 2
)

// rigFrame reports the model at path as rig-fit-failed when it is not in metres or, for a humanoid, lies on its back or front as it stands along up facing front, with the command that puts it right: its landmarks are looked for by height, so the fit would find some anywhere and the springs' and clips' lengths, which are in metres, would be off.
func rigFrame(b *scenemodel.Built, path, template, up, front string) (diag.Diagnostic, bool) {
	d := diag.Diagnostic{Severity: diag.Error, Code: diag.CodeRigFitFailed, Stage: diag.StageMesh, File: path}
	box, ok, err := scenecore8.TargetBounds(b, "")
	if err != nil || !ok {
		return d, false
	}
	turn, err := sceneautorig.RigTurn(up, front)
	if err != nil {
		return d, false
	}
	raw := [3]float64{float64(box.Max.X - box.Min.X), float64(box.Max.Y - box.Min.Y), float64(box.Max.Z - box.Min.Z)}
	size := sceneautorig.Turn(turn, raw)
	for a := range size {
		size[a] = math.Abs(size[a])
	}
	tall, longest := size[1], max(size[0], size[1], size[2])
	lying := template == autorig.TemplateHumanoid && size[2] > rigLying*tall
	standUp, standFront := front, oppositeAxis(up)
	stem := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if longest > rigMostSize || longest < rigLeastSize {
		if lying {
			tall = size[2]
		}
		unit, name, how := rigUnit(tall)
		fixed := filepath.Join("out", stem+"-m.glb")
		again := ""
		if lying {
			again = fmt.Sprintf(" -up %s -front %s", standUp, standFront)
		}
		d.Message = fmt.Sprintf("the model stands %.4g m tall, as one drawn in %s does; a character is rigged in metres", tall, name)
		d.Fix = fmt.Sprintf("kiln pivot %s %s -o %s && kiln rig %[3]s%[4]s; a model that is really that size is rigged near a person's size and scaled back with kiln pivot -scale", clibakemaps.ShellQuote(path), fmt.Sprintf(how, unit), clibakemaps.ShellQuote(fixed), again)
		return d, true
	}
	if lying {
		d.Message = fmt.Sprintf("the model lies down: along %s it is %.3g m tall and along %s %.3g m deep, as one modelled with another up axis does", up, tall, front, size[2])
		d.Fix = fmt.Sprintf("kiln rig %s -up %s -front %s, or with -up %s and the side it faces when its head is at the other end", clibakemaps.ShellQuote(path), standUp, standFront, oppositeAxis(standUp))
		return d, true
	}
	return d, false
}

// rigUnit is the unit a character tall metres high was drawn in, going by how near it then comes to a person's height, as the kiln pivot flag how, formatted with unit, that puts it in metres.
func rigUnit(tall float64) (unit, name, how string) {
	best := math.Inf(1)
	for _, u := range []struct {
		factor          float64
		unit, name, how string
	}{
		{0.01, "cm-to-m", "centimetres", "-units %s"},
		{0.001, "mm-to-m", "millimetres", "-units %s"},
		{100, "100", "metres but read as centimetres", "-scale %s"},
		{1000, "1000", "metres but read as millimetres", "-scale %s"},
	} {
		if off := math.Abs(math.Log(tall * u.factor / rigPerson)); off < best {
			best, unit, name, how = off, u.unit, u.name, u.how
		}
	}
	return unit, name, how
}

func oppositeAxis(a string) string {
	if strings.HasPrefix(a, "-") {
		return "+" + strings.ToLower(a[1:])
	}
	return "-" + strings.ToLower(strings.TrimPrefix(a, "+"))
}

package authorbuild

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcompile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenesurface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
)

// glazeMark is how a compiled material carries its glaze from the CAD file to GlazeCAD, in its extras behind glazePrefix: the glaze follows the form of the whole pot, which only the built model has.
type glazeMark struct {
	Material string
	Surface  scenesurface.Surface
	Size     int
	scenesurface.Glazing
}

const glazePrefix = `{"kilnGlaze":`

// glazeRoughness is that of a glaze whose material does not say.
const glazeRoughness = 0.14

// markGlaze marks the material called name, which spec makes glazed or crystal, for GlazeCAD.
func markGlaze(name string, base scenemodel.Material, spec cadcompile.TextureSpec) (scenemodel.Material, error) {
	worn := spec.EdgeWear != nil || spec.CreviceGrime != nil || spec.GrimeColor != ""
	if spec.Preset == string(scenesurface.Crystal) {
		if worn || spec.WearColor != "" || spec.Scale != 0 && spec.Scale != 1 {
			return base, errors.New("crystal takes size, seed and bump: its pattern follows the size of each piece")
		}
	} else if worn {
		return base, errors.New("glaze takes wearColor (the clay it leaves bare), scale, size, seed and bump; kiln texture -auto -wear wears a glazed model")
	}
	m := glazeMark{Material: name, Surface: scenesurface.Surface(spec.Preset), Size: spec.Size, Glazing: scenesurface.Glazing{Runs: spec.Scale, Strength: 1, Seed: spec.Seed}}
	if spec.Bump != nil {
		m.Strength = *spec.Bump
	}
	if spec.WearColor != "" {
		c, err := sceneproctex.ParseHexColorRGB(spec.WearColor)
		if err != nil {
			return base, err
		}
		m.Clay = scenesurface.Linear(c)
	}
	if spec.Roughness == nil {
		base.Roughness = glazeRoughness
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return base, err
	}
	base.Extras = glazePrefix + string(raw) + "}"
	return base, nil
}

// GlazeCAD draws the surface of the parts of b, a built CAD model, whose materials have the texture glaze or crystal, on maps and UVs of their own. most is the maps' side in texels, 0 for the largest the materials ask for or, where they do not, one that suits the model.
func GlazeCAD(b *scenemodel.Built, most int) error {
	marks := map[string]glazeMark{}
	o := scenesurface.Options{Strength: 1, Size: most, Glazes: map[string]scenesurface.Glazing{}}
	of := map[*scenemodel.Part]string{}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for i := range d.Parts {
			p := &d.Parts[i]
			raw, ok := strings.CutPrefix(strings.TrimSuffix(p.Material.Extras, "}"), glazePrefix)
			if !ok {
				continue
			}
			p.Material.Extras = ""
			m, seen := marks[raw]
			if !seen {
				if err := json.Unmarshal([]byte(raw), &m); err != nil {
					return err
				}
				marks[raw] = m
				o.Glazes[m.Material] = m.Glazing
				o.Only = append(o.Only, m.Material)
				o.As = append(o.As, scenesurface.As{Material: m.Material, Surface: m.Surface})
				if most == 0 {
					o.Size = max(o.Size, m.Size)
				}
			}
			of[p] = m.Material
		}
	}
	if len(of) == 0 {
		return nil
	}
	_, err := scenesurface.Dress(context.Background(), b, o, func(p *scenemodel.Part) string { return of[p] })
	return err
}

package authorbuild

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcompile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadjoin"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenesurface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// coatMark is how a compiled material carries its coats from the CAD file to SurfaceCAD, in its extras behind coatPrefix: where they settle follows the whole built model.
type coatMark struct {
	Size  int
	Coats []scenelook.Coat
}

const coatPrefix = `{"kilnCoats":`

// markCoats marks the material called name, drawn by texture when it has one, for SurfaceCAD.
func markCoats(ctx context.Context, name string, base scenemodel.Material, spec cadcompile.TextureSpec, texture cadcompile.TextureSynthesizer) (scenemodel.Material, error) {
	if spec.Preset == string(scenesurface.Glaze) {
		return base, errors.New("a glaze takes no coats; give the part another texture, or drop its coats")
	}
	in := make([]scenesculpt.SculptCoat, len(spec.Coats))
	for i, c := range spec.Coats {
		switch where := strings.ToLower(strings.TrimSpace(c.Where)); where {
		case "low", "high":
			return base, errors.New("coats: where: " + where + " follows the detail of a sculpt, which a cad part has not; use where: cavity or where: edge")
		}
		in[i] = scenesculpt.SculptCoat{Name: c.Name, Color: c.Color, Roughness: c.Roughness, Metallic: c.Metallic, Where: c.Where, Amount: c.Amount, Reach: c.Reach, Film: c.Film, From: c.From}
	}
	m := coatMark{Size: spec.Size}
	var err error
	if m.Coats, err = scenesculpt.CompileCoats(func(key string) string { return loaderr.Join(loaderr.Join("materials", name), key) }, in); err != nil {
		return base, err
	}
	if spec.Preset != "" {
		spec.Coats = nil
		if base, err = texture(ctx, name, base, spec); err != nil {
			return base, err
		}
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return base, err
	}
	base.Extras = coatPrefix + string(raw) + "}"
	return base, nil
}

// SurfaceCAD draws on the built CAD model sc what follows from its whole form: its glazes (GlazeCAD) and its materials' coats. most is the maps' side in texels, 0 for the largest the materials ask for or, where they do not, one that suits the model.
func SurfaceCAD(sc *sceneclothedit1.Scene, most int) error {
	if err := GlazeCAD(sc.Built, most); err != nil {
		return err
	}
	coats := map[string][]scenelook.Coat{}
	names, parts := map[*scenemodel.Part]string{}, map[*scenemodel.Part]string{}
	size := most
	for _, d := range sc.Built.Drawables {
		if d == nil {
			continue
		}
		for i := range d.Parts {
			p := &d.Parts[i]
			names[p], parts[p] = sc.MaterialNames[p.MaterialID], d.Object
			raw, ok := strings.CutPrefix(strings.TrimSuffix(p.Material.Extras, "}"), coatPrefix)
			if !ok {
				continue
			}
			p.Material.Extras = ""
			if coats[names[p]] != nil {
				continue
			}
			var m coatMark
			if err := json.Unmarshal([]byte(raw), &m); err != nil {
				return err
			}
			coats[names[p]] = m.Coats
			if most == 0 {
				size = max(size, m.Size)
			}
		}
	}
	if len(coats) == 0 {
		return nil
	}
	return scenesurface.Coat(context.Background(), sc.Built, coats, size, func(p *scenemodel.Part) string { return names[p] }, func(p *scenemodel.Part) string { return parts[p] })
}

// JointPlanks are the boards that a piece of a CAD model is drawn as by the detail of its material.
func JointPlanks(m *scenemodel.Material, tri []cadcore.Vec3, extent float64) *cadjoin.Planks {
	if scenesurface.Classify(m) != scenesurface.Wood {
		return nil
	}
	pos := make([][3]float64, len(tri))
	for i, p := range tri {
		pos[i] = [3]float64{p.X, p.Y, p.Z}
	}
	across, at, width, ok := scenesurface.Seams(pos, extent)
	if !ok {
		return nil
	}
	return &cadjoin.Planks{Across: cadcore.Vec3{X: across[0], Y: across[1], Z: across[2]}, At: at, Width: width}
}

// JointStuff is what a CAD material is made of, as far as it decides what holds a part of it: the surface that the detail of a material goes by, told from its name and its parameters.
func JointStuff(m *scenemodel.Material) cadjoin.Stuff {
	switch scenesurface.Classify(m) {
	case scenesurface.Metal:
		if scenesurface.Finish(m) == scenesurface.Polished {
			return cadjoin.Brass
		}
		return cadjoin.Steel
	case scenesurface.Wood, scenesurface.PolishedWood, scenesurface.PaintedWood, scenesurface.Shingle:
		return cadjoin.Wood
	case scenesurface.Bark:
		return cadjoin.Living
	case scenesurface.Stone, scenesurface.Marble, scenesurface.Concrete, scenesurface.Plaster, scenesurface.Terracotta, scenesurface.Brick, scenesurface.Masonry, scenesurface.Tiles, scenesurface.Roof, scenesurface.Slate:
		return cadjoin.Stone
	case scenesurface.Leather:
		return cadjoin.Soft
	case scenesurface.Paint:
		if m.Metallic >= .3 {
			return cadjoin.Steel
		}
		return cadjoin.Hard
	}
	return cadjoin.Loose
}

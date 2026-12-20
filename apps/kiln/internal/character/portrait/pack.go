package portrait

import (
	"fmt"
	"image"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaachieve"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"github.com/nsgo-dev/nsgo-game/pkg/vn"
)

// Portrait is one rendered expression of one character.
type Portrait struct {
	Character  string
	Expression string
	Image      *image.RGBA
}

// FrameName is the atlas frame of character id's expression, which the cast's Expression.Frame names.
func FrameName(id, expression string) string { return id + "/" + expression }

// Member is one character of the cast: the vn.Character fields and its expressions in order.
type Member struct {
	ID, Name, Color, Slot, Default string
	Expressions                    []string
}

// BuildCast returns the cast of members over slots (nil for vn.DefaultSlots), each expression's frame named by FrameName, checked by vn's own validation, and its YAML as vn.EncodeCast writes it.
func BuildCast(slots []vn.Slot, members []Member) (*vn.Cast, []byte, error) {
	c := &vn.Cast{Version: vn.CastVersion, Slots: slots}
	for _, m := range members {
		ch := vn.Character{ID: m.ID, Name: m.Name, Color: m.Color, Slot: m.Slot, DefaultExpression: m.Default}
		for _, e := range m.Expressions {
			ch.Expressions = append(ch.Expressions, vn.Expression{Name: e, Frame: FrameName(m.ID, e)})
		}
		c.Characters = append(c.Characters, ch)
	}
	data, err := vn.EncodeCast(c)
	if err != nil {
		return nil, nil, err
	}
	return c, data, nil
}

// AtlasOptions are the packing the portrait atlas uses: trimmed, so each frame keeps its place in the untrimmed portrait and every expression stands where the others do, padded and extruded, never rotated, since vn draws frames upright.
func AtlasOptions() mediasprite.SpriteAtlasOptions {
	o := mediasprite.DefaultSpriteAtlasOptions()
	o.Rotate = mediasprite.SpriteRotateNone
	o.Trim = true
	return o
}

// PackAtlas packs ps into one atlas page and returns it with its TexturePacker JSON (hash) sidecar, which sprite.LoadAtlas reads, naming imageFile.
func PackAtlas(ps []Portrait, imageFile string) (*mediasprite.SpriteAtlasResult, []byte, error) {
	inputs := make([]mediasprite.SpriteAtlasInput, len(ps))
	for i, p := range ps {
		inputs[i] = mediasprite.SpriteAtlasInput{Name: FrameName(p.Character, p.Expression), Image: p.Image}
	}
	res, err := mediasprite.PackSpriteAtlas(inputs, AtlasOptions())
	if err != nil {
		return nil, nil, fmt.Errorf("pack the portrait atlas: %w; lower -size or draw fewer expressions", err)
	}
	data, _, err := mediasprite.EncodeSpriteAtlasMetadata(res, mediasprite.SpriteAtlasFormatPhaser, imageFile)
	if err != nil {
		return nil, nil, err
	}
	return res, data, nil
}

// Sheet is the contact sheet of ps: a row per character in the order they first appear, its expressions left to right, each labelled with its frame name.
func Sheet(ps []Portrait) *image.RGBA {
	var order []string
	rows := map[string][]Portrait{}
	cols := 0
	for _, p := range ps {
		if _, ok := rows[p.Character]; !ok {
			order = append(order, p.Character)
		}
		rows[p.Character] = append(rows[p.Character], p)
		cols = max(cols, len(rows[p.Character]))
	}
	if cols == 0 {
		return mediaachieve.Sheet(nil, 1)
	}
	blank := image.NewRGBA(ps[0].Image.Bounds())
	var tiles []mediaachieve.SheetTile
	for _, id := range order {
		row := rows[id]
		for i := range cols {
			if i < len(row) {
				tiles = append(tiles, mediaachieve.SheetTile{Img: row[i].Image, Label: FrameName(id, row[i].Expression)})
			} else {
				tiles = append(tiles, mediaachieve.SheetTile{Img: blank})
			}
		}
	}
	return mediaachieve.Sheet(tiles, cols)
}

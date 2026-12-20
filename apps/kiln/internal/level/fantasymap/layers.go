package fantasymap

import (
	"fmt"
	"image"
	"math"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/worldmap"
)

// LandLayer is the anti-aliased land mask of r: 255 on land, 0 at sea.
func (r *Rendering) LandLayer() *image.Gray { return r.land }

// landCellAt returns the land cell nearest pixel (x, y), searching outward from its nearest cell, or -1 when no land is near.
func (m *Map) landCellAt(x, y float64) int {
	c := m.cellAt(x, y)
	if !m.Water[c] {
		return c
	}
	cx, cy := c%m.GridW, c/m.GridW
	best, bestD := -1, math.Inf(1)
	for rad := 1; rad <= 4 && best < 0; rad++ {
		for j := cy - rad; j <= cy+rad; j++ {
			for i := cx - rad; i <= cx+rad; i++ {
				if i < 0 || j < 0 || i >= m.GridW || j >= m.GridH || m.Water[j*m.GridW+i] {
					continue
				}
				if d := math.Hypot(float64(i)*m.CellX-x, float64(j)*m.CellY-y); d < bestD {
					best, bestD = j*m.GridW+i, d
				}
			}
		}
	}
	return best
}

// Layers are the data layers of a drawn map, all the size of its image.
type Layers struct {
	Land   *image.Gray   // 255 on land
	Biome  *image.NRGBA  // each pixel in its biome's colour (Biomes)
	Region *image.Gray16 // kingdom ID + 1 on land, 0 at sea
	Height *image.Gray16 // depression-filled height
	Labels *image.NRGBA  // the labels alone
}

// Layers returns the map's data layers aligned with r's pixels: a pixel counts as land where the drawing shows land, and takes the biome and kingdom of the nearest land cell.
func (m *Map) Layers(r *Rendering) Layers {
	w, h := m.Width, m.Height
	l := Layers{Land: r.land, Biome: image.NewNRGBA(image.Rect(0, 0, w, h)), Region: image.NewGray16(image.Rect(0, 0, w, h)), Height: image.NewGray16(image.Rect(0, 0, w, h)), Labels: r.Labels}
	for y := range h {
		for x := range w {
			i := y*w + x
			fx, fy := float64(x), float64(y)
			hv := uint16(math.Round(clamp01(m.heightAt(fx, fy)) * 65535))
			l.Height.Pix[2*i], l.Height.Pix[2*i+1] = byte(hv>>8), byte(hv)
			b := Biomes[BiomeOcean].Color
			var reg uint16
			if r.land.Pix[i] >= 128 {
				if c := m.landCellAt(fx, fy); c >= 0 {
					b = Biomes[m.Biome[c]].Color
					reg = uint16(m.Region[c] + 1)
				}
			} else if c := m.cellAt(fx, fy); m.Water[c] && !m.Ocean[c] {
				b = Biomes[BiomeLake].Color
			}
			l.Biome.Pix[4*i], l.Biome.Pix[4*i+1], l.Biome.Pix[4*i+2], l.Biome.Pix[4*i+3] = b[0], b[1], b[2], 255
			l.Region.Pix[2*i], l.Region.Pix[2*i+1] = byte(reg>>8), byte(reg)
		}
	}
	return l
}

// slug is s lower-cased with spaces as dashes.
func slug(s string) string { return strings.ReplaceAll(strings.ToLower(s), " ", "-") }

// WorldMap returns the settlements as an NSGo Game worldmap document: each a square room in the world area, at most half the settlement spacing across so no two overlap, holding a marker of its kind labelled with its name. Coordinates are the image's pixels.
func (m *Map) WorldMap() (*worldmap.Doc, error) {
	doc := &worldmap.Doc{Version: worldmap.Version}
	side := math.Max(1, math.Floor(m.MinSpacing*0.5))
	used := map[string]bool{}
	for _, st := range m.Settlements {
		id := slug(st.Name)
		if used[id] {
			id = fmt.Sprintf("%s-%d", id, st.ID)
		}
		used[id] = true
		x, y := m.Pos(st.Cell)
		doc.Rooms = append(doc.Rooms, worldmap.RoomDoc{ID: id, Name: st.Name, Area: "world", X: float32(x - side/2), Y: float32(y - side/2), Width: float32(side), Height: float32(side)})
		doc.Markers = append(doc.Markers, worldmap.Marker{ID: id, Kind: st.Kind, Room: id, X: float32(x), Y: float32(y), Label: st.Name})
	}
	if len(doc.Rooms) == 0 {
		return nil, fmt.Errorf("the map has no settlements to write as worldmap rooms")
	}
	if err := worldmap.Validate(doc); err != nil {
		return nil, err
	}
	return doc, nil
}

package tilemap

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"math/rand/v2"
	"reflect"
	"strconv"
	"strings"
	"testing"

	gametilemap "github.com/nsgo-dev/nsgo-game/pkg/tilemap"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/tileset"
)

// tiledContent is a Tiled map as both formats spell it, so a TMX and a TMJ decode to values that compare equal.
type tiledContent struct {
	Version, Orientation, RenderOrder          string
	Width, Height, TileWidth, TileHeight       int
	HexSide                                    int
	StaggerAxis, StaggerIndex                  string
	Infinite                                   bool
	NextLayerID, NextObjectID                  int
	FirstGID                                   int
	Source, Name                               string
	TsTileWidth, TsTileHeight, TileCount, Cols int
	Image                                      string
	ImageWidth, ImageHeight                    int
	Grid                                       string
	Layers                                     []tiledLayerContent
}

type tiledLayerContent struct {
	ID            int
	Name, Kind    string
	Width, Height int
	GIDs          []uint32
	Objects       []tiledObjectContent
}

type tiledObjectContent struct {
	ID                  int
	Name, Type          string
	X, Y, Width, Height float64
	Point               bool
	Polygon             [][2]float64
}

// tmxContent decodes a TMX with encoding/xml.
func tmxContent(t *testing.T, data []byte) tiledContent {
	t.Helper()
	var doc struct {
		Version      string `xml:"version,attr"`
		Orientation  string `xml:"orientation,attr"`
		RenderOrder  string `xml:"renderorder,attr"`
		Width        int    `xml:"width,attr"`
		Height       int    `xml:"height,attr"`
		TileWidth    int    `xml:"tilewidth,attr"`
		TileHeight   int    `xml:"tileheight,attr"`
		HexSide      int    `xml:"hexsidelength,attr"`
		StaggerAxis  string `xml:"staggeraxis,attr"`
		StaggerIndex string `xml:"staggerindex,attr"`
		Infinite     int    `xml:"infinite,attr"`
		NextLayerID  int    `xml:"nextlayerid,attr"`
		NextObjectID int    `xml:"nextobjectid,attr"`
		Tileset      struct {
			FirstGID   int    `xml:"firstgid,attr"`
			Source     string `xml:"source,attr"`
			Name       string `xml:"name,attr"`
			TileWidth  int    `xml:"tilewidth,attr"`
			TileHeight int    `xml:"tileheight,attr"`
			TileCount  int    `xml:"tilecount,attr"`
			Columns    int    `xml:"columns,attr"`
			Grid       *struct {
				Orientation string `xml:"orientation,attr"`
				Width       int    `xml:"width,attr"`
				Height      int    `xml:"height,attr"`
			} `xml:"grid"`
			Image struct {
				Source string `xml:"source,attr"`
				Width  int    `xml:"width,attr"`
				Height int    `xml:"height,attr"`
			} `xml:"image"`
		} `xml:"tileset"`
		Layers []struct {
			ID     int    `xml:"id,attr"`
			Name   string `xml:"name,attr"`
			Width  int    `xml:"width,attr"`
			Height int    `xml:"height,attr"`
			Data   struct {
				Encoding string `xml:"encoding,attr"`
				Text     string `xml:",chardata"`
			} `xml:"data"`
		} `xml:"layer"`
		Groups []struct {
			ID      int    `xml:"id,attr"`
			Name    string `xml:"name,attr"`
			Objects []struct {
				ID      int       `xml:"id,attr"`
				Name    string    `xml:"name,attr"`
				Type    string    `xml:"type,attr"`
				X       float64   `xml:"x,attr"`
				Y       float64   `xml:"y,attr"`
				Width   float64   `xml:"width,attr"`
				Height  float64   `xml:"height,attr"`
				Point   *struct{} `xml:"point"`
				Polygon *struct {
					Points string `xml:"points,attr"`
				} `xml:"polygon"`
			} `xml:"object"`
		} `xml:"objectgroup"`
	}
	if err := xml.Unmarshal(data, &doc); err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	ts := doc.Tileset
	c := tiledContent{
		Version: doc.Version, Orientation: doc.Orientation, RenderOrder: doc.RenderOrder,
		Width: doc.Width, Height: doc.Height, TileWidth: doc.TileWidth, TileHeight: doc.TileHeight,
		HexSide: doc.HexSide, StaggerAxis: doc.StaggerAxis, StaggerIndex: doc.StaggerIndex, Infinite: doc.Infinite != 0,
		NextLayerID: doc.NextLayerID, NextObjectID: doc.NextObjectID,
		FirstGID: ts.FirstGID, Source: ts.Source, Name: ts.Name,
		TsTileWidth: ts.TileWidth, TsTileHeight: ts.TileHeight, TileCount: ts.TileCount, Cols: ts.Columns,
		Image: ts.Image.Source, ImageWidth: ts.Image.Width, ImageHeight: ts.Image.Height,
	}
	if g := ts.Grid; g != nil {
		c.Grid = fmt.Sprintf("%s %dx%d", g.Orientation, g.Width, g.Height)
	}
	for _, l := range doc.Layers {
		if l.Data.Encoding != "csv" {
			t.Fatalf("layer %s is encoded %q", l.Name, l.Data.Encoding)
		}
		lc := tiledLayerContent{ID: l.ID, Name: l.Name, Kind: "tilelayer", Width: l.Width, Height: l.Height}
		for _, f := range strings.Split(strings.ReplaceAll(strings.TrimSpace(l.Data.Text), "\n", ""), ",") {
			g, err := strconv.ParseUint(f, 10, 32)
			if err != nil {
				t.Fatal(err)
			}
			lc.GIDs = append(lc.GIDs, uint32(g))
		}
		c.Layers = append(c.Layers, lc)
	}
	for _, g := range doc.Groups {
		lc := tiledLayerContent{ID: g.ID, Name: g.Name, Kind: "objectgroup", Objects: []tiledObjectContent{}}
		for _, o := range g.Objects {
			oc := tiledObjectContent{ID: o.ID, Name: o.Name, Type: o.Type, X: o.X, Y: o.Y, Width: o.Width, Height: o.Height, Point: o.Point != nil}
			if o.Polygon != nil {
				for _, pt := range strings.Fields(o.Polygon.Points) {
					x, y, _ := strings.Cut(pt, ",")
					fx, err1 := strconv.ParseFloat(x, 64)
					fy, err2 := strconv.ParseFloat(y, 64)
					if err1 != nil || err2 != nil {
						t.Fatalf("polygon point %q", pt)
					}
					oc.Polygon = append(oc.Polygon, [2]float64{fx, fy})
				}
			}
			lc.Objects = append(lc.Objects, oc)
		}
		c.Layers = append(c.Layers, lc)
	}
	return c
}

// tmjContent decodes a TMJ with encoding/json, checking the fields Tiled's JSON format types as it documents them.
func tmjContent(t *testing.T, data []byte) tiledContent {
	t.Helper()
	var doc struct {
		Type             string `json:"type"`
		Version          string `json:"version"`
		Orientation      string `json:"orientation"`
		RenderOrder      string `json:"renderorder"`
		Width            int    `json:"width"`
		Height           int    `json:"height"`
		TileWidth        int    `json:"tilewidth"`
		TileHeight       int    `json:"tileheight"`
		HexSide          int    `json:"hexsidelength"`
		StaggerAxis      string `json:"staggeraxis"`
		StaggerIndex     string `json:"staggerindex"`
		Infinite         bool   `json:"infinite"`
		CompressionLevel int    `json:"compressionlevel"`
		NextLayerID      int    `json:"nextlayerid"`
		NextObjectID     int    `json:"nextobjectid"`
		Tilesets         []struct {
			FirstGID    int    `json:"firstgid"`
			Source      string `json:"source"`
			Name        string `json:"name"`
			TileWidth   int    `json:"tilewidth"`
			TileHeight  int    `json:"tileheight"`
			TileCount   int    `json:"tilecount"`
			Columns     int    `json:"columns"`
			Image       string `json:"image"`
			ImageWidth  int    `json:"imagewidth"`
			ImageHeight int    `json:"imageheight"`
			Grid        *struct {
				Orientation string `json:"orientation"`
				Width       int    `json:"width"`
				Height      int    `json:"height"`
			} `json:"grid"`
		} `json:"tilesets"`
		Layers []struct {
			ID        int      `json:"id"`
			Name      string   `json:"name"`
			Type      string   `json:"type"`
			Width     int      `json:"width"`
			Height    int      `json:"height"`
			Data      []uint32 `json:"data"`
			DrawOrder string   `json:"draworder"`
			Opacity   float64  `json:"opacity"`
			Visible   bool     `json:"visible"`
			X         int      `json:"x"`
			Y         int      `json:"y"`
			Objects   []struct {
				ID       int     `json:"id"`
				Name     string  `json:"name"`
				Type     string  `json:"type"`
				X        float64 `json:"x"`
				Y        float64 `json:"y"`
				Width    float64 `json:"width"`
				Height   float64 `json:"height"`
				Rotation float64 `json:"rotation"`
				Visible  bool    `json:"visible"`
				Point    bool    `json:"point"`
				Polygon  []struct {
					X float64 `json:"x"`
					Y float64 `json:"y"`
				} `json:"polygon"`
			} `json:"objects"`
		} `json:"layers"`
	}
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&doc); err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	if doc.Type != "map" || doc.CompressionLevel != -1 || len(doc.Tilesets) != 1 {
		t.Fatalf("map header: type %q, compressionlevel %d, %d tilesets", doc.Type, doc.CompressionLevel, len(doc.Tilesets))
	}
	ts := doc.Tilesets[0]
	c := tiledContent{
		Version: doc.Version, Orientation: doc.Orientation, RenderOrder: doc.RenderOrder,
		Width: doc.Width, Height: doc.Height, TileWidth: doc.TileWidth, TileHeight: doc.TileHeight,
		HexSide: doc.HexSide, StaggerAxis: doc.StaggerAxis, StaggerIndex: doc.StaggerIndex, Infinite: doc.Infinite,
		NextLayerID: doc.NextLayerID, NextObjectID: doc.NextObjectID,
		FirstGID: ts.FirstGID, Source: ts.Source, Name: ts.Name,
		TsTileWidth: ts.TileWidth, TsTileHeight: ts.TileHeight, TileCount: ts.TileCount, Cols: ts.Columns,
		Image: ts.Image, ImageWidth: ts.ImageWidth, ImageHeight: ts.ImageHeight,
	}
	if g := ts.Grid; g != nil {
		c.Grid = fmt.Sprintf("%s %dx%d", g.Orientation, g.Width, g.Height)
	}
	for _, l := range doc.Layers {
		if l.Opacity != 1 || !l.Visible || l.X != 0 || l.Y != 0 {
			t.Errorf("layer %s: opacity %v visible %v at %d,%d", l.Name, l.Opacity, l.Visible, l.X, l.Y)
		}
		lc := tiledLayerContent{ID: l.ID, Name: l.Name, Kind: l.Type, Width: l.Width, Height: l.Height, GIDs: l.Data}
		switch l.Type {
		case "tilelayer":
			if l.Objects != nil {
				t.Errorf("tile layer %s has objects", l.Name)
			}
		case "objectgroup":
			if l.Data != nil || l.Objects == nil || l.DrawOrder != "topdown" {
				t.Errorf("object group %s: data %v, objects %v, draworder %q", l.Name, l.Data, l.Objects, l.DrawOrder)
			}
			lc.Objects = []tiledObjectContent{}
		default:
			t.Fatalf("layer %s has type %q", l.Name, l.Type)
		}
		for _, o := range l.Objects {
			if !o.Visible || o.Rotation != 0 {
				t.Errorf("object %d: visible %v, rotation %v", o.ID, o.Visible, o.Rotation)
			}
			oc := tiledObjectContent{ID: o.ID, Name: o.Name, Type: o.Type, X: o.X, Y: o.Y, Width: o.Width, Height: o.Height, Point: o.Point}
			for _, p := range o.Polygon {
				oc.Polygon = append(oc.Polygon, [2]float64{p.X, p.Y})
			}
			lc.Objects = append(lc.Objects, oc)
		}
		c.Layers = append(c.Layers, lc)
	}
	return c
}

// tmjCases are maps on every grid with flipped tiles, all three layers and, where they have walls, occluders.
func tmjCases(t *testing.T) map[string]*Map {
	t.Helper()
	out := map[string]*Map{}
	p, err := ASCIIPlan(asciiMap)
	if err != nil {
		t.Fatal(err)
	}
	out["orthogonal decor"] = build(t, fullTileset(tileset.Blob), p, Options{Layers: []string{Ground, Walls, Decor}, Flip: true, Seed: 3})
	rng := rand.New(rand.NewPCG(11, 12))
	for _, tc := range grids() {
		m := build(t, tc.ts, randomPlan(rng, 7, 6), Options{Grid: tc.g, Layers: []string{Ground, Walls}, Flip: true, Seed: 2})
		if err := m.TraceOccluders(wallSheet(tc.ts)); err != nil {
			t.Fatal(err)
		}
		out[fmt.Sprintf("%s %s %s", tc.g.Orientation, tc.g.StaggerAxis, tc.g.StaggerIndex)] = m
	}
	return out
}

// TestTMJMatchesTMX writes every case as a TMX and as a TMJ, embedding the sheet and naming a .tsx: both decode to the same map, header, tileset, GIDs with their flip bits, collision, occluder and decor objects alike, and NSGo Game's Tiled loader reads both to the same grid and objects.
func TestTMJMatchesTMX(t *testing.T) {
	for name, m := range tmjCases(t) {
		for _, ref := range [][2]string{{"", "sheet.png"}, {"tiles/ground.tsx", ""}} {
			x, err := m.TMX(ref[0], ref[1])
			if err != nil {
				t.Fatal(err)
			}
			j, err := m.TMJ(ref[0], ref[1])
			if err != nil {
				t.Fatal(err)
			}
			xc, jc := tmxContent(t, x), tmjContent(t, j)
			if !reflect.DeepEqual(xc, jc) {
				t.Fatalf("%s %v: the TMJ differs from the TMX\nTMX %+v\nTMJ %+v", name, ref, xc, jc)
			}
			if ref[0] != "" {
				continue
			}
			groups := 0
			for _, l := range jc.Layers {
				if l.Kind == "objectgroup" {
					groups++
				}
			}
			if want := 1 + btoi(m.Occluders != nil) + btoi(m.Decor); groups != want {
				t.Errorf("%s: %d object groups, want %d", name, groups, want)
			}

			gx, err := gametilemap.LoadTiled(x, gametilemap.TilesetLoader{})
			if err != nil {
				t.Fatalf("%s: NSGo Game cannot load the TMX: %v", name, err)
			}
			gj, err := gametilemap.LoadTiled(j, gametilemap.TilesetLoader{})
			if err != nil {
				t.Fatalf("%s: NSGo Game cannot load the TMJ: %v\n%s", name, err, j)
			}
			if gj.Width != m.Width || gj.Height != m.Height || gj.TileWidth != gx.TileWidth || gj.TileHeight != gx.TileHeight || gj.Orientation != gx.Orientation || gj.StaggerAxis != gx.StaggerAxis || gj.StaggerIndex != gx.StaggerIndex || gj.HexSideLength != gx.HexSideLength {
				t.Fatalf("%s: NSGo Game reads the TMJ as %dx%d %v (%vx%v, %v %v, side %v), the TMX as %v (%vx%v, %v %v, side %v)", name, gj.Width, gj.Height, gj.Orientation, gj.TileWidth, gj.TileHeight, gj.StaggerAxis, gj.StaggerIndex, gj.HexSideLength, gx.Orientation, gx.TileWidth, gx.TileHeight, gx.StaggerAxis, gx.StaggerIndex, gx.HexSideLength)
			}
			for _, l := range m.Layers {
				lj, lx := gj.Layer(l.Name), gx.Layer(l.Name)
				if lj == nil || lx == nil {
					t.Fatalf("%s: NSGo Game finds no layer %s", name, l.Name)
				}
				for i, c := range l.Cells {
					if lj.Data[i] != c.GID() || lx.Data[i] != c.GID() {
						t.Fatalf("%s: NSGo Game reads layer %s cell %d as %#x from the TMJ and %#x from the TMX, want %#x", name, l.Name, i, lj.Data[i], lx.Data[i], c.GID())
					}
				}
			}
			if !reflect.DeepEqual(gj.Objects, gx.Objects) {
				t.Errorf("%s: NSGo Game reads different objects\nTMJ %+v\nTMX %+v", name, gj.Objects, gx.Objects)
			}
			if len(gj.Tilesets) != 1 || gj.Tilesets[0].FirstGID != 1 || gj.Tilesets[0].Image.URI != "sheet.png" || gj.Tilesets[0].Columns != gx.Tilesets[0].Columns || gj.Tilesets[0].TileCount != gx.Tilesets[0].TileCount {
				t.Errorf("%s: NSGo Game reads the TMJ's tileset as %+v", name, gj.Tilesets)
			}
		}
	}
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

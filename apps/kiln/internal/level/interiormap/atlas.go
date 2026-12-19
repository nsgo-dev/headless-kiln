package interiormap

import (
	"context"
	"fmt"
	"image"
	"image/draw"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

// Atlas limits and defaults.
const (
	MinCell      = 16
	MaxCell      = 1024
	MaxRooms     = 16
	MaxVariants  = 16
	MinDepth     = 0.1
	MaxDepth     = 4.0
	DefaultCell  = 256
	DefaultRooms = 4
	DefaultDepth = 1.0
	DefaultStyle = sceneobject.FurnitureStyleModern
)

// AtlasOptions configures BakeAtlas.
type AtlasOptions struct {
	Rooms    int
	Variants []Variant
	// Cell is each room image's width and height in pixels.
	Cell int
	// Depth is the room's depth over its width, the shader's room depth.
	Depth float64
	// Style is the furniture style.
	Style string
	Seed  int64
	// Device is the render device; render.DeviceCPU is bit-exact within one GOARCH.
	Device string
	// rooms replaces the planned rooms, for tests.
	rooms []Room
}

// AtlasReport describes a baked atlas: Cols rooms across, Rows variants down, so the cell of room r in variant v is v*Cols + r.
type AtlasReport struct {
	Cols   int `json:"cols"`
	Rows   int `json:"rows"`
	Cell   int `json:"cell"`
	Width  int `json:"width"`
	Height int `json:"height"`
	// Depth is the room depth over width the rooms were baked at, which the shader must use.
	Depth float64 `json:"depth"`
	// BackWall is the share of a cell's width and height the back wall covers, centred.
	BackWall float64   `json:"backWall"`
	Variants []Variant `json:"variants"`
	Rooms    []Room    `json:"rooms"`
	Device   string    `json:"device"`
}

// validateGrid checks the atlas grid BakeAtlas and TagFacade share.
func validateGrid(rooms int, variants []Variant) error {
	if rooms < 1 || rooms > MaxRooms {
		return fmt.Errorf("rooms must be in 1..%d, got %d", MaxRooms, rooms)
	}
	if len(variants) < 1 || len(variants) > MaxVariants {
		return fmt.Errorf("variants must number 1..%d, got %d", MaxVariants, len(variants))
	}
	return nil
}

// BakeAtlas renders every room in every variant from inside its open front and packs the images into one atlas, rooms across and variants down.
func BakeAtlas(ctx context.Context, opts AtlasOptions) (*image.RGBA, AtlasReport, error) {
	if err := validateGrid(opts.Rooms, opts.Variants); err != nil {
		return nil, AtlasReport{}, err
	}
	if opts.Cell < MinCell || opts.Cell > MaxCell {
		return nil, AtlasReport{}, fmt.Errorf("cell must be in %d..%d pixels, got %d", MinCell, MaxCell, opts.Cell)
	}
	if math.IsNaN(opts.Depth) || opts.Depth < MinDepth || opts.Depth > MaxDepth {
		return nil, AtlasReport{}, fmt.Errorf("depth must be in %g..%g, got %g", MinDepth, MaxDepth, opts.Depth)
	}
	style := opts.Style
	if style == "" {
		style = DefaultStyle
	}
	rooms := opts.rooms
	if rooms == nil {
		rooms = PlanRooms(opts.Rooms, opts.Seed, style)
	}
	cols, rows, cell := len(rooms), len(opts.Variants), opts.Cell
	atlas := image.NewRGBA(image.Rect(0, 0, cols*cell, rows*cell))
	device := opts.Device
	if device == "" {
		device = rendercore.DeviceCPU
	}
	cam := roomCamera()
	for vi, v := range opts.Variants {
		for ri, room := range rooms {
			if err := ctx.Err(); err != nil {
				return nil, AtlasReport{}, err
			}
			built, err := BuildRoom(room, v, opts.Depth)
			if err != nil {
				return nil, AtlasReport{}, fmt.Errorf("room %d %s: %w", ri, v.Name, err)
			}
			sess, err := renderanime.NewSession(built, rendercore.Options{W: cell, H: cell, MSAA: 4, FXAA: rendercore.FXAAOff, Device: device})
			if err != nil {
				return nil, AtlasReport{}, err
			}
			// Every later cell renders on the device the first one chose, so one atlas never mixes devices.
			device = sess.DeviceInfo().Device
			img, _, err := sess.Frame(cam)
			sess.Close()
			if err != nil {
				return nil, AtlasReport{}, fmt.Errorf("room %d %s: %w", ri, v.Name, err)
			}
			dst := image.Rect(ri*cell, vi*cell, (ri+1)*cell, (vi+1)*cell)
			draw.Draw(atlas, dst, img, img.Bounds().Min, draw.Src)
		}
	}
	// Room colours are opaque; the sky never shows, so alpha is 255 everywhere.
	for i := 3; i < len(atlas.Pix); i += 4 {
		atlas.Pix[i] = 255
	}
	rep := AtlasReport{
		Cols: cols, Rows: rows, Cell: cell,
		Width: cols * cell, Height: rows * cell,
		Depth:    opts.Depth,
		BackWall: BackWallRatio(opts.Depth),
		Variants: opts.Variants,
		Rooms:    rooms,
		Device:   device,
	}
	return atlas, rep, nil
}

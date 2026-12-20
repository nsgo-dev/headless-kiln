// Package spritephysics derives 2D physics collision shapes from a sprite's alpha, as CodeAndWeb's PhysicsEditor does: the opaque pixels' outlines with their holes, simplified within a pixel tolerance, cut into convex pieces small enough for Box2D, and written for Godot, Unity, Phaser's Matter.js, Box2D (RUBE) and NSGo Game.
package spritephysics

import (
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"image"
	"math"
)

// Defaults of Options.
const (
	DefaultThreshold = 0.5
	DefaultTolerance = 1.0
	DefaultMinArea   = 4.0
)

// Options configures Trace.
type Options struct {
	// Threshold is the alpha, as a fraction of full, a pixel must exceed to be solid.
	Threshold float64
	// Dilate grows the solid pixels by this many pixels before tracing.
	Dilate float64
	// MinArea drops islands and holes of less than this many square pixels.
	MinArea float64
	// Tolerance is the farthest, in pixels, a simplified outline may stray from the traced one; MaxVerts, when above 0, caps each outline's vertices, outweighing Tolerance.
	Tolerance float64
	MaxVerts  int
	// PieceVerts is the most vertices of a convex piece, from 3 to MaxPieceVerts.
	PieceVerts int
}

// DefaultOptions returns the defaults kiln spritephysics uses.
func DefaultOptions() Options {
	return Options{Threshold: DefaultThreshold, MinArea: DefaultMinArea, Tolerance: DefaultTolerance, PieceVerts: MaxPieceVerts}
}

// Frame is one sprite of a sheet: its rectangle on the image, where that rectangle sits in the untrimmed sprite (OffsetX, OffsetY in SourceW x SourceH), and its pivot in pixels of the untrimmed sprite from its top left, y down.
type Frame struct {
	Name             string
	Rect             image.Rectangle
	OffsetX, OffsetY int
	SourceW, SourceH int
	Pivot            Vec
}

// Polygon is one island: its outline and the outlines of its holes, in pixels of the untrimmed sprite from its top left, y down, and its convex pieces. The outline runs clockwise on screen and the holes counter-clockwise; the pieces run clockwise, have at most Options.PieceVerts vertices each, never overlap and cover the island exactly.
type Polygon struct {
	Outer  [][2]float64   `json:"outer"`
	Holes  [][][2]float64 `json:"holes,omitempty"`
	Pieces [][][2]float64 `json:"pieces"`
}

// FrameShapes is the shape traced for one frame.
type FrameShapes struct {
	Name     string           `json:"name"`
	X        int              `json:"x"`
	Y        int              `json:"y"`
	W        int              `json:"w"`
	H        int              `json:"h"`
	OffsetX  int              `json:"offsetX,omitempty"`
	OffsetY  int              `json:"offsetY,omitempty"`
	SourceW  int              `json:"sourceW"`
	SourceH  int              `json:"sourceH"`
	Pivot    [2]float64       `json:"pivot"`
	Empty    bool             `json:"empty,omitempty"`
	Polygons []Polygon        `json:"polygons"`
	Stats    FrameShapesStats `json:"stats"`
	// Specks are the islands MinArea dropped, for callers that report them.
	Specks []Speck `json:"-"`
}

// Speck is an island dropped for having less than Options.MinArea square pixels: its traced area and the centre of its bounds, in pixels of the untrimmed sprite from its top left, y down.
type Speck struct {
	Area   float64
	Center [2]float64
}

// FrameShapesStats measures a frame's shape: SolidPixels counts the pixels above the threshold (after dilation); Area is the polygons' area in square pixels; MaxError the farthest any traced outline point lies from its simplified outline.
type FrameShapesStats struct {
	Islands     int     `json:"islands"`
	Holes       int     `json:"holes"`
	Vertices    int     `json:"vertices"`
	Pieces      int     `json:"pieces"`
	SolidPixels int     `json:"solidPixels"`
	Area        float64 `json:"area"`
	MaxError    float64 `json:"maxError"`
}

// Sheet is every frame's shape, the shapes JSON kiln spritephysics writes.
type Sheet struct {
	Version    int           `json:"version"`
	Image      string        `json:"image"`
	Width      int           `json:"width"`
	Height     int           `json:"height"`
	Threshold  float64       `json:"threshold"`
	Dilate     float64       `json:"dilate,omitempty"`
	MinArea    float64       `json:"minArea"`
	Tolerance  float64       `json:"tolerance"`
	MaxVerts   int           `json:"maxVertices,omitempty"`
	PieceVerts int           `json:"pieceVertices"`
	Frames     []FrameShapes `json:"frames"`
}

// Validate reports the first option out of range.
func (o Options) Validate() error {
	switch {
	case !(o.Threshold >= 0 && o.Threshold < 1):
		return fmt.Errorf("threshold must be from 0 up to 1, got %v", o.Threshold)
	case !(o.Dilate >= 0 && o.Dilate <= 64):
		return fmt.Errorf("dilate must be from 0 to 64 pixels, got %v", o.Dilate)
	case !(o.MinArea >= 0) || math.IsInf(o.MinArea, 0):
		return fmt.Errorf("min-area must be 0 or more square pixels, got %v", o.MinArea)
	case !(o.Tolerance >= 0) || math.IsInf(o.Tolerance, 0):
		return fmt.Errorf("tolerance must be 0 or more pixels, got %v", o.Tolerance)
	case o.MaxVerts != 0 && o.MaxVerts < 3:
		return fmt.Errorf("max-verts must be 0 (no cap) or at least 3, got %d", o.MaxVerts)
	case o.PieceVerts < 3 || o.PieceVerts > MaxPieceVerts:
		return fmt.Errorf("piece-verts must be from 3 to %d, got %d", MaxPieceVerts, o.PieceVerts)
	}
	return nil
}

// Trace traces every frame of img on its own: nothing outside a frame's rectangle reaches its shape.
func Trace(img image.Image, imageName string, frames []Frame, opts Options) (*Sheet, error) {
	if err := opts.Validate(); err != nil {
		return nil, err
	}
	nrgba := mediasprite.ToNRGBA(img)
	b := nrgba.Bounds()
	sheet := &Sheet{Version: 1, Image: imageName, Width: b.Dx(), Height: b.Dy(), Threshold: opts.Threshold, Dilate: opts.Dilate, MinArea: opts.MinArea, Tolerance: opts.Tolerance, MaxVerts: opts.MaxVerts, PieceVerts: opts.PieceVerts}
	for _, f := range frames {
		if f.Rect.Empty() || !f.Rect.In(b) {
			return nil, fmt.Errorf("frame %q %v is empty or outside the %dx%d image", f.Name, f.Rect, b.Dx(), b.Dy())
		}
		sheet.Frames = append(sheet.Frames, traceFrame(nrgba, f, opts))
	}
	return sheet, nil
}

func round4(v float64) float64 { return math.Round(v*1e4) / 1e4 }

func traceFrame(img *image.NRGBA, f Frame, opts Options) FrameShapes {
	w, h := f.Rect.Dx(), f.Rect.Dy()
	mask := make([]bool, w*h)
	cut := opts.Threshold * 255
	for y := range h {
		row := img.Pix[img.PixOffset(f.Rect.Min.X, f.Rect.Min.Y+y):]
		for x := range w {
			mask[y*w+x] = float64(row[x*4+3]) > cut
		}
	}
	mask = dilateMask(mask, w, h, opts.Dilate)
	fs := FrameShapes{Name: f.Name, X: f.Rect.Min.X, Y: f.Rect.Min.Y, W: w, H: h, OffsetX: f.OffsetX, OffsetY: f.OffsetY, SourceW: f.SourceW, SourceH: f.SourceH, Pivot: [2]float64{round4(f.Pivot[0]), round4(f.Pivot[1])}, Polygons: []Polygon{}}
	for _, s := range mask {
		if s {
			fs.Stats.SolidPixels++
		}
	}
	isl, specks := islands(mask, w, h, opts.MinArea)
	for _, sp := range specks {
		sp.Center[0] += float64(f.OffsetX)
		sp.Center[1] += float64(f.OffsetY)
		fs.Specks = append(fs.Specks, sp)
	}
	if len(isl) == 0 {
		fs.Empty = true
		return fs
	}
	var refs []loopRef
	for i, is := range isl {
		refs = append(refs, loopRef{s: simplifyLoop(is.outer, opts.Tolerance, opts.MaxVerts), island: i, outer: true})
		for _, hole := range is.holes {
			refs = append(refs, loopRef{s: simplifyLoop(hole, opts.Tolerance, opts.MaxVerts), island: i})
		}
	}
	repairLoops(refs)
	off := Vec{float64(f.OffsetX), float64(f.OffsetY)}
	shift := func(loop []Vec) [][2]float64 {
		out := make([][2]float64, len(loop))
		for i, p := range loop {
			out[i] = [2]float64{p[0] + off[0], p[1] + off[1]}
		}
		return out
	}
	for i := range isl {
		var outer []Vec
		var holes [][]Vec
		for _, r := range refs {
			if r.island != i {
				continue
			}
			fs.Stats.MaxError = max(fs.Stats.MaxError, r.s.maxError())
			if r.outer {
				outer = r.s.points()
			} else {
				holes = append(holes, r.s.points())
			}
		}
		poly := Polygon{Outer: shift(outer)}
		area := signedArea(outer)
		fs.Stats.Vertices += len(outer)
		for _, hole := range holes {
			poly.Holes = append(poly.Holes, shift(hole))
			area += signedArea(hole)
			fs.Stats.Vertices += len(hole)
		}
		joined := bridgeHoles(outer, holes)
		poly.Pieces = [][][2]float64{}
		for _, piece := range convexPieces(joined, earClip(joined), opts.PieceVerts) {
			poly.Pieces = append(poly.Pieces, shift(piece))
		}
		fs.Polygons = append(fs.Polygons, poly)
		fs.Stats.Area += area
		fs.Stats.Holes += len(holes)
		fs.Stats.Pieces += len(poly.Pieces)
	}
	fs.Stats.Islands = len(fs.Polygons)
	fs.Stats.Area = round4(fs.Stats.Area)
	fs.Stats.MaxError = round4(fs.Stats.MaxError)
	return fs
}

// AtlasFrames turns the frames media.SpriteAtlasFrames read into Frames, naming unnamed ones <stem>_<index>. pivot, a fraction of the untrimmed sprite from its top left with y down, overrides every frame's pivot when not nil; otherwise a frame takes the atlas's pivot, or its centre when the atlas gives none.
func AtlasFrames(af []mediasprite.SpriteAtlasFrame, stem string, pivot *Vec) []Frame {
	out := make([]Frame, len(af))
	for i, a := range af {
		f := Frame{Name: a.Name, Rect: a.Rect, OffsetX: a.OffsetX, OffsetY: a.OffsetY, SourceW: a.SourceW, SourceH: a.SourceH}
		if f.Name == "" {
			f.Name = fmt.Sprintf("%s_%d", stem, i)
		}
		px, py := 0.5, 0.5
		switch {
		case pivot != nil:
			px, py = pivot[0], pivot[1]
		case a.HasPivot:
			px, py = a.PivotX, a.PivotY
		}
		f.Pivot = Vec{px * float64(f.SourceW), py * float64(f.SourceH)}
		out[i] = f
	}
	return out
}

// WholeImage is the one frame of a w x h sprite without an atlas, named name, with its pivot as AtlasFrames sets it.
func WholeImage(name string, w, h int, pivot *Vec) []Frame {
	return AtlasFrames([]mediasprite.SpriteAtlasFrame{{Name: name, Rect: image.Rect(0, 0, w, h), SourceW: w, SourceH: h}}, name, pivot)
}

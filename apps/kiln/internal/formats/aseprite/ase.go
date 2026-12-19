// Package aseprite reads and writes Aseprite's .ase and .aseprite files as the format specification (aseprite/aseprite docs/ase-file-specs.md) describes them, and composites their frames as Aseprite draws them, with the standard library only.
package aseprite

import (
	"image"
	"image/color"
)

// Mode is a sprite's colour depth in bits per pixel, which is also how its cels store pixels.
type Mode int

// Colour modes.
const (
	ModeRGBA      Mode = 32
	ModeGrayscale Mode = 16
	ModeIndexed   Mode = 8
)

// bytesPerPixel is how many bytes one pixel of a cel takes in mode m.
func (m Mode) bytesPerPixel() int { return int(m) / 8 }

func (m Mode) String() string {
	switch m {
	case ModeRGBA:
		return "rgba"
	case ModeGrayscale:
		return "grayscale"
	case ModeIndexed:
		return "indexed"
	}
	return "unknown"
}

// Header flags.
const (
	// FlagLayerOpacity says the layers' opacity fields hold their opacity; without it every layer is opaque.
	FlagLayerOpacity uint32 = 1
	// FlagGroupBlend says groups have a blend mode and opacity of their own, so their children are composited together first.
	FlagGroupBlend uint32 = 2
	// FlagLayerUUID says every layer chunk ends with a UUID.
	FlagLayerUUID uint32 = 4
)

// Layer flags.
const (
	LayerVisible     uint16 = 1
	LayerEditable    uint16 = 2
	LayerLocked      uint16 = 4
	LayerBackground  uint16 = 8
	LayerPreferLinks uint16 = 16
	LayerCollapsed   uint16 = 32
	LayerReference   uint16 = 64
)

// LayerType is what a layer holds.
type LayerType int

// Layer types.
const (
	LayerImage   LayerType = 0
	LayerGroup   LayerType = 1
	LayerTilemap LayerType = 2
)

// BlendMode is how a layer's pixels combine with those below it.
type BlendMode int

// Blend modes, numbered as the file stores them.
const (
	BlendNormal BlendMode = iota
	BlendMultiply
	BlendScreen
	BlendOverlay
	BlendDarken
	BlendLighten
	BlendColorDodge
	BlendColorBurn
	BlendHardLight
	BlendSoftLight
	BlendDifference
	BlendExclusion
	BlendHue
	BlendSaturation
	BlendColor
	BlendLuminosity
	BlendAddition
	BlendSubtract
	BlendDivide
)

var blendNames = [...]string{"normal", "multiply", "screen", "overlay", "darken", "lighten", "color_dodge", "color_burn", "hard_light", "soft_light", "difference", "exclusion", "hsl_hue", "hsl_saturation", "hsl_color", "hsl_luminosity", "addition", "subtract", "divide"}

// String names the mode as Aseprite's JSON export does (meta.layers[].blendMode).
func (b BlendMode) String() string {
	if b >= 0 && int(b) < len(blendNames) {
		return blendNames[b]
	}
	return "unknown"
}

// ParseBlendMode returns the mode String names.
func ParseBlendMode(s string) (BlendMode, bool) {
	for i, n := range blendNames {
		if n == s {
			return BlendMode(i), true
		}
	}
	return 0, false
}

// Direction is how a tag plays its frames.
type Direction int

// Tag directions.
const (
	Forward Direction = iota
	Reverse
	PingPong
	PingPongReverse
)

var directionNames = [...]string{"forward", "reverse", "pingpong", "pingpong_reverse"}

// String names the direction as Aseprite's JSON export does (meta.frameTags[].direction).
func (d Direction) String() string {
	if d >= 0 && int(d) < len(directionNames) {
		return directionNames[d]
	}
	return "unknown"
}

// ParseDirection returns the direction String names.
func ParseDirection(s string) (Direction, bool) {
	for i, n := range directionNames {
		if n == s {
			return Direction(i), true
		}
	}
	return 0, false
}

// File is a decoded sprite.
type File struct {
	Width, Height int
	Mode          Mode
	// Flags are the header's flags (FlagLayerOpacity, FlagGroupBlend, FlagLayerUUID).
	Flags uint32
	// TransparentIndex is the palette entry that is transparent in the non-background layers of an indexed sprite.
	TransparentIndex uint8
	// PixelWidth and PixelHeight are the pixel aspect ratio, 0 for square pixels.
	PixelWidth, PixelHeight uint8
	GridX, GridY            int
	GridWidth, GridHeight   int
	// Palette is the sprite's palette, which an indexed sprite's pixels index; optional for the other modes.
	Palette []color.NRGBA
	// UserData is the sprite's own user data.
	UserData UserData
	// Layers are listed in file order, bottom to top, each group before its children (NOTE.1 and NOTE.2 of the specification).
	Layers   []Layer
	Frames   []Frame
	Tags     []Tag
	Slices   []Slice
	Tilesets []Tileset
}

// Layer is one layer or group.
type Layer struct {
	Name  string
	Flags uint16
	Type  LayerType
	// ChildLevel is the layer's depth in the group tree, 0 at the top.
	ChildLevel int
	BlendMode  BlendMode
	Opacity    uint8
	// Tileset is the index of a tilemap layer's tileset.
	Tileset  int
	UUID     [16]byte
	UserData UserData
}

// Visible reports whether the layer's own visibility flag is set.
func (l *Layer) Visible() bool { return l.Flags&LayerVisible != 0 }

// Frame is one frame: how long it shows and its cels.
type Frame struct {
	// Duration is in milliseconds.
	Duration int
	Cels     []Cel
}

// Cel is one layer's picture in one frame.
type Cel struct {
	Layer   int
	X, Y    int
	Opacity uint8
	ZIndex  int
	// Link is the frame whose cel on the same layer this one shows, -1 for a cel with pixels of its own.
	Link int
	// W and H are the image's size in pixels, or a tilemap's in tiles.
	W, H int
	// Pix holds an image cel's pixels row by row in the sprite's mode: RGBA, value and alpha, or palette indices.
	Pix []byte
	// Tilemap is set for a tilemap cel.
	Tilemap  *Tilemap
	UserData UserData
}

// Tilemap is a tilemap cel's tiles, row by row, with the masks that split each into a tile id and its flips.
type Tilemap struct {
	BitsPerTile                    int
	IDMask, XFlip, YFlip, DiagFlip uint32
	Tiles                          []uint32
}

// Tileset is the tiles tilemap layers place.
type Tileset struct {
	ID    int
	Flags uint32
	// Tiles is how many tiles the tileset has; tile 0 is the empty tile when Flags has TilesetEmptyZero.
	Tiles        int
	TileW, TileH int
	BaseIndex    int
	Name         string
	ExternalFile int
	ExternalID   int
	HasExternal  bool
	// Pix holds the tiles' pixels in the sprite's mode, TileW wide and TileH*Tiles tall, nil when the tiles live in an external file.
	Pix      []byte
	UserData UserData
}

// TilesetEmptyZero says tile id 0 is the empty tile.
const TilesetEmptyZero uint32 = 4

// Tag is a named range of frames that plays as an animation.
type Tag struct {
	Name     string
	From, To int
	Dir      Direction
	// Repeat is how many times the tag plays, 0 when unspecified (forever in Aseprite's editor, once on export).
	Repeat   int
	UserData UserData
}

// Slice is a named rectangle that may change from frame to frame.
type Slice struct {
	Name     string
	Keys     []SliceKey
	UserData UserData
}

// SliceKey is a slice's rectangle from Frame to the next key.
type SliceKey struct {
	Frame  int
	Bounds image.Rectangle
	// Center is the 9-slice centre relative to Bounds.Min, nil when the slice has none.
	Center *image.Rectangle
	// Pivot is relative to Bounds.Min, nil when the slice has none.
	Pivot *image.Point
}

// UserData is the text, colour and properties a sprite, layer, cel, tag or slice may carry.
type UserData struct {
	Text  string
	Color *color.NRGBA
	// Properties are the raw property maps as stored after their size field; Kiln keeps them so a file written back carries them, without interpreting them.
	Properties []byte
}

// Empty reports whether u carries nothing.
func (u UserData) Empty() bool { return u.Text == "" && u.Color == nil && len(u.Properties) == 0 }

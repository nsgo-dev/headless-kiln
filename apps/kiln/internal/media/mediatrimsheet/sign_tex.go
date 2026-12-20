package mediatrimsheet

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
)

// Supported sign emblem icons for RenderSignTexture.
const (
	SignIconNone       = "none"
	SignIconArrowLeft  = "arrow-left"
	SignIconArrowRight = "arrow-right"
	SignIconArrowUp    = "arrow-up"
	SignIconSkull      = "skull"
	SignIconSword      = "sword"
	SignIconShield     = "shield"
	SignIconPotion     = "potion"
	SignIconStar       = "star"
	SignIconHazard     = "hazard"
)

// Default sign texture pixel dimensions.
const (
	DefaultSignTexWidth  = 256
	DefaultSignTexHeight = 128
	minSignTexDim        = 32
	maxSignTexDim        = 1024
)

// SignIcons returns all supported sign emblem icon names in canonical order.
func SignIcons() []string {
	return []string{
		SignIconNone,
		SignIconArrowLeft,
		SignIconArrowRight,
		SignIconArrowUp,
		SignIconSkull,
		SignIconSword,
		SignIconShield,
		SignIconPotion,
		SignIconStar,
		SignIconHazard,
	}
}

// ValidSignIcon reports whether name (case-insensitive) is a supported sign icon.
func ValidSignIcon(name string) bool {
	norm := strings.ToLower(strings.TrimSpace(name))
	if norm == "" {
		return true
	}
	for _, ic := range SignIcons() {
		if norm == ic {
			return true
		}
	}
	return false
}

// SignTextureOptions configures procedural bitmap sign texture synthesis.
type SignTextureOptions struct {
	Text     string
	Icon     string
	Style    string // optional style hint: road-sign, tavern-sign, neon-sign, war-banner, notice-board, holo-kiosk, milestone
	Width    int
	Height   int
	BgColor  color.NRGBA
	FgColor  color.NRGBA
	Emissive float64
	Seed     int64
	// DrawText, when set, draws the text in place of the built-in bitmap font: onto base and, when it is not nil, onto emis, inside rect.
	DrawText func(base, emis *image.NRGBA, rect image.Rectangle, fg, shadow color.NRGBA)
}

// SignTextureSet holds synthesized display maps for a sign's front face.
type SignTextureSet struct {
	BaseColor *image.NRGBA
	Emissive  *image.NRGBA // non-nil when Emissive > 0
	Width     int
	Height    int
	TextRect  image.Rectangle // the box, in texture pixels, the text is laid out in; empty without text
}

// 5x7 bitmap font metrics (bit 4 is leftmost column, bit 0 is rightmost).
const (
	signFontW   = 5
	signFontH   = 7
	signFontGap = 1
	signLineGap = 2
)

var signFont5x7 = map[byte][signFontH]uint8{
	' ':  {0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00},
	'A':  {0b01110, 0b10001, 0b10001, 0b11111, 0b10001, 0b10001, 0b10001},
	'B':  {0b11110, 0b10001, 0b10001, 0b11110, 0b10001, 0b10001, 0b11110},
	'C':  {0b01110, 0b10001, 0b10000, 0b10000, 0b10000, 0b10001, 0b01110},
	'D':  {0b11100, 0b10010, 0b10001, 0b10001, 0b10001, 0b10010, 0b11100},
	'E':  {0b11111, 0b10000, 0b10000, 0b11110, 0b10000, 0b10000, 0b11111},
	'F':  {0b11111, 0b10000, 0b10000, 0b11110, 0b10000, 0b10000, 0b10000},
	'G':  {0b01110, 0b10001, 0b10000, 0b10111, 0b10001, 0b10001, 0b01110},
	'H':  {0b10001, 0b10001, 0b10001, 0b11111, 0b10001, 0b10001, 0b10001},
	'I':  {0b01110, 0b00100, 0b00100, 0b00100, 0b00100, 0b00100, 0b01110},
	'J':  {0b00111, 0b00010, 0b00010, 0b00010, 0b10010, 0b10010, 0b01100},
	'K':  {0b10001, 0b10010, 0b10100, 0b11000, 0b10100, 0b10010, 0b10001},
	'L':  {0b10000, 0b10000, 0b10000, 0b10000, 0b10000, 0b10000, 0b11111},
	'M':  {0b10001, 0b11011, 0b10101, 0b10101, 0b10001, 0b10001, 0b10001},
	'N':  {0b10001, 0b11001, 0b10101, 0b10011, 0b10001, 0b10001, 0b10001},
	'O':  {0b01110, 0b10001, 0b10001, 0b10001, 0b10001, 0b10001, 0b01110},
	'P':  {0b11110, 0b10001, 0b10001, 0b11110, 0b10000, 0b10000, 0b10000},
	'Q':  {0b01110, 0b10001, 0b10001, 0b10001, 0b10101, 0b10010, 0b01101},
	'R':  {0b11110, 0b10001, 0b10001, 0b11110, 0b10100, 0b10010, 0b10001},
	'S':  {0b01111, 0b10000, 0b10000, 0b01110, 0b00001, 0b00001, 0b11110},
	'T':  {0b11111, 0b00100, 0b00100, 0b00100, 0b00100, 0b00100, 0b00100},
	'U':  {0b10001, 0b10001, 0b10001, 0b10001, 0b10001, 0b10001, 0b01110},
	'V':  {0b10001, 0b10001, 0b10001, 0b10001, 0b10001, 0b01010, 0b00100},
	'W':  {0b10001, 0b10001, 0b10001, 0b10101, 0b10101, 0b11011, 0b10001},
	'X':  {0b10001, 0b10001, 0b01010, 0b00100, 0b01010, 0b10001, 0b10001},
	'Y':  {0b10001, 0b10001, 0b01010, 0b00100, 0b00100, 0b00100, 0b00100},
	'Z':  {0b11111, 0b00001, 0b00010, 0b00100, 0b01000, 0b10000, 0b11111},
	'0':  {0b01110, 0b10001, 0b10011, 0b10101, 0b11001, 0b10001, 0b01110},
	'1':  {0b00100, 0b01100, 0b00100, 0b00100, 0b00100, 0b00100, 0b01110},
	'2':  {0b01110, 0b10001, 0b00001, 0b00110, 0b01000, 0b10000, 0b11111},
	'3':  {0b11110, 0b00001, 0b00001, 0b01110, 0b00001, 0b00001, 0b11110},
	'4':  {0b00010, 0b00110, 0b01010, 0b10010, 0b11111, 0b00010, 0b00010},
	'5':  {0b11111, 0b10000, 0b11110, 0b00001, 0b00001, 0b10001, 0b01110},
	'6':  {0b01110, 0b10000, 0b10000, 0b11110, 0b10001, 0b10001, 0b01110},
	'7':  {0b11111, 0b00001, 0b00010, 0b00100, 0b01000, 0b01000, 0b01000},
	'8':  {0b01110, 0b10001, 0b10001, 0b01110, 0b10001, 0b10001, 0b01110},
	'9':  {0b01110, 0b10001, 0b10001, 0b01111, 0b00001, 0b00001, 0b01110},
	'!':  {0b00100, 0b00100, 0b00100, 0b00100, 0b00100, 0b00000, 0b00100},
	'?':  {0b01110, 0b10001, 0b00001, 0b00110, 0b00100, 0b00000, 0b00100},
	'.':  {0b00000, 0b00000, 0b00000, 0b00000, 0b00000, 0b01100, 0b01100},
	',':  {0b00000, 0b00000, 0b00000, 0b00000, 0b00100, 0b00100, 0b01000},
	':':  {0b00000, 0b00100, 0b00100, 0b00000, 0b00100, 0b00100, 0b00000},
	';':  {0b00000, 0b00100, 0b00100, 0b00000, 0b00100, 0b00100, 0b01000},
	'-':  {0b00000, 0b00000, 0b00000, 0b11111, 0b00000, 0b00000, 0b00000},
	'_':  {0b00000, 0b00000, 0b00000, 0b00000, 0b00000, 0b00000, 0b11111},
	'+':  {0b00000, 0b00100, 0b00100, 0b11111, 0b00100, 0b00100, 0b00000},
	'=':  {0b00000, 0b00000, 0b11111, 0b00000, 0b11111, 0b00000, 0b00000},
	'/':  {0b00001, 0b00010, 0b00010, 0b00100, 0b01000, 0b01000, 0b10000},
	'\\': {0b10000, 0b01000, 0b01000, 0b00100, 0b00010, 0b00010, 0b00001},
	'(':  {0b00010, 0b00100, 0b01000, 0b01000, 0b01000, 0b00100, 0b00010},
	')':  {0b01000, 0b00100, 0b00010, 0b00010, 0b00010, 0b00100, 0b01000},
	'[':  {0b01110, 0b01000, 0b01000, 0b01000, 0b01000, 0b01000, 0b01110},
	']':  {0b01110, 0b00010, 0b00010, 0b00010, 0b00010, 0b00010, 0b01110},
	'\'': {0b00100, 0b00100, 0b01000, 0b00000, 0b00000, 0b00000, 0b00000},
	'"':  {0b01010, 0b01010, 0b01010, 0b00000, 0b00000, 0b00000, 0b00000},
	'&':  {0b01100, 0b10010, 0b10100, 0b01000, 0b10101, 0b10010, 0b01101},
	'#':  {0b01010, 0b01010, 0b11111, 0b01010, 0b11111, 0b01010, 0b01010},
	'%':  {0b11001, 0b11010, 0b00010, 0b00100, 0b01000, 0b01011, 0b10011},
	'*':  {0b00000, 0b10101, 0b01110, 0b11111, 0b01110, 0b10101, 0b00000},
	'@':  {0b01110, 0b10001, 0b10111, 0b10101, 0b10111, 0b10000, 0b01110},
	'$':  {0b00100, 0b01111, 0b10100, 0b01110, 0b00101, 0b11110, 0b00100},
	'<':  {0b00010, 0b00100, 0b01000, 0b10000, 0b01000, 0b00100, 0b00010},
	'>':  {0b01000, 0b00100, 0b00010, 0b00001, 0b00010, 0b00100, 0b01000},
}

// 16x16 crisp pixel-art emblems (bit 15 is leftmost column, bit 0 is rightmost).
const signIconSize = 16

var signIconBitmaps = map[string][signIconSize]uint16{
	SignIconArrowLeft: {
		0b0000000000000000,
		0b0000000100000000,
		0b0000001100000000,
		0b0000011100000000,
		0b0000111100000000,
		0b0001111111111110,
		0b0011111111111110,
		0b0111111111111110,
		0b0111111111111110,
		0b0011111111111110,
		0b0001111111111110,
		0b0000111100000000,
		0b0000011100000000,
		0b0000001100000000,
		0b0000000100000000,
		0b0000000000000000,
	},
	SignIconArrowRight: {
		0b0000000000000000,
		0b0000000010000000,
		0b0000000011000000,
		0b0000000011100000,
		0b0000000011110000,
		0b0111111111111000,
		0b0111111111111100,
		0b0111111111111110,
		0b0111111111111110,
		0b0111111111111100,
		0b0111111111111000,
		0b0000000011110000,
		0b0000000011100000,
		0b0000000011000000,
		0b0000000010000000,
		0b0000000000000000,
	},
	SignIconArrowUp: {
		0b0000000000000000,
		0b0000000110000000,
		0b0000001111000000,
		0b0000011111100000,
		0b0000111111110000,
		0b0001111111111000,
		0b0011111111111100,
		0b0111111111111110,
		0b0000011111100000,
		0b0000011111100000,
		0b0000011111100000,
		0b0000011111100000,
		0b0000011111100000,
		0b0000011111100000,
		0b0000011111100000,
		0b0000000000000000,
	},
	SignIconSkull: {
		0b0000011111100000,
		0b0001111111111000,
		0b0011111111111100,
		0b0111111111111110,
		0b0111111111111110,
		0b0110001111000110,
		0b0110001111000110,
		0b0110001111000110,
		0b0111111001111110,
		0b0011111001111100,
		0b0001111111111000,
		0b0000111111110000,
		0b0000101010100000,
		0b0000101010100000,
		0b0000111111100000,
		0b0000000000000000,
	},
	SignIconSword: {
		0b0000000000000110,
		0b0000000000001110,
		0b0000000000011100,
		0b0000000000111000,
		0b0000000001110000,
		0b0000000011100000,
		0b0000000111000000,
		0b0000001110000000,
		0b0010011100000000,
		0b0011111000000000,
		0b0001110000000000,
		0b0001111000000000,
		0b0011001100000000,
		0b0110000100000000,
		0b1100000000000000,
		0b1100000000000000,
	},
	SignIconShield: {
		0b0000000000000000,
		0b0011111111111100,
		0b0111111111111110,
		0b0111000110001110,
		0b0111000110001110,
		0b0111000110001110,
		0b0111111111111110,
		0b0111111111111110,
		0b0111000110001110,
		0b0011000110001100,
		0b0011100110011100,
		0b0001111111111000,
		0b0000111111110000,
		0b0000011111100000,
		0b0000001111000000,
		0b0000000110000000,
	},
	SignIconPotion: {
		0b0000001111000000,
		0b0000001111000000,
		0b0000011111100000,
		0b0000001111000000,
		0b0000001001000000,
		0b0000011001100000,
		0b0000110000110000,
		0b0001100000011000,
		0b0011011111101100,
		0b0011111111111100,
		0b0011110111111100,
		0b0011111111111100,
		0b0011111110111100,
		0b0001111111111000,
		0b0000111111110000,
		0b0000000000000000,
	},
	SignIconStar: {
		0b0000000110000000,
		0b0000000110000000,
		0b0000001111000000,
		0b0000001111000000,
		0b0000011111100000,
		0b1111111111111111,
		0b0111111111111110,
		0b0011111111111100,
		0b0001111111111000,
		0b0000111111110000,
		0b0001111111111000,
		0b0001111001111000,
		0b0011110000111100,
		0b0011100000011100,
		0b0110000000000110,
		0b0100000000000010,
	},
	SignIconHazard: {
		0b0000000110000000,
		0b0000001111000000,
		0b0000001111000000,
		0b0000011001100000,
		0b0000011001100000,
		0b0000110110110000,
		0b0000110110110000,
		0b0001100110011000,
		0b0001100110011000,
		0b0011000110001100,
		0b0011000000001100,
		0b0110000110000110,
		0b0110000110000110,
		0b1111111111111111,
		0b1111111111111111,
		0b0000000000000000,
	},
}

// RenderSignTexture synthesizes a deterministic baseColor (and optional emissive)
// texture for a procedural game sign face using a built-in 5x7 bitmap font and 16x16 emblems.
func RenderSignTexture(opts SignTextureOptions) (SignTextureSet, error) {
	icon := strings.ToLower(strings.TrimSpace(opts.Icon))
	if icon == "" {
		icon = SignIconNone
	}
	if !ValidSignIcon(icon) {
		return SignTextureSet{}, fmt.Errorf("media: unsupported sign icon %q (want one of: %s)", opts.Icon, strings.Join(SignIcons(), ", "))
	}

	w := opts.Width
	if w <= 0 {
		w = DefaultSignTexWidth
	}
	h := opts.Height
	if h <= 0 {
		h = DefaultSignTexHeight
	}
	w = max(minSignTexDim, min(maxSignTexDim, w))
	h = max(minSignTexDim, min(maxSignTexDim, h))

	bg := opts.BgColor
	if bg.A == 0 {
		bg = color.NRGBA{R: 48, G: 38, B: 30, A: 255}
	}
	fg := opts.FgColor
	if fg.A == 0 {
		fg = color.NRGBA{R: 245, G: 240, B: 225, A: 255}
	}

	style := strings.ToLower(strings.TrimSpace(opts.Style))
	isEmissive := opts.Emissive > 0

	base := image.NewNRGBA(image.Rect(0, 0, w, h))
	var emis *image.NRGBA
	if isEmissive {
		emis = image.NewNRGBA(image.Rect(0, 0, w, h))
		fillNRGBA(emis, emis.Rect, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
	}

	// 1. Fill styled background with deterministic subtle surface texture.
	paintSignBackground(base, bg, fg, style, opts.Seed)

	// 2. Draw decorative border frame appropriate to the sign style.
	pad := max(4, min(w, h)/14)
	borderThick := max(2, min(w, h)/48)
	borderCol := blendNRGBA(fg, bg, 0.25)
	if style == "neon-sign" || style == "holo-kiosk" {
		borderCol = fg
	}
	drawSignBorder(base, pad, borderThick, borderCol)
	if emis != nil {
		glowBorder := scaleNRGBA(fg, 0.85)
		drawSignBorder(emis, pad, borderThick, glowBorder)
	}

	// 3. Layout icon and text inside the inner content rectangle.
	innerPad := pad + borderThick + max(4, min(w, h)/16)
	inner := image.Rect(innerPad, innerPad, w-innerPad, h-innerPad)
	if inner.Dx() < 8 || inner.Dy() < 8 {
		inner = image.Rect(2, 2, w-2, h-2)
	}

	text := strings.TrimSpace(opts.Text)
	hasIcon := icon != SignIconNone
	hasText := text != "" || opts.DrawText != nil

	var iconRect, textRect image.Rectangle
	switch {
	case hasIcon && hasText:
		if inner.Dx() >= inner.Dy()*4/3 {
			// Landscape layout: icon on the left, text on the right.
			iconBoxW := min(inner.Dy(), inner.Dx()*36/100)
			gap := max(4, inner.Dx()/24)
			iconRect = image.Rect(inner.Min.X, inner.Min.Y, inner.Min.X+iconBoxW, inner.Max.Y)
			textRect = image.Rect(iconRect.Max.X+gap, inner.Min.Y, inner.Max.X, inner.Max.Y)
		} else {
			// Portrait or square layout: icon on top, text below.
			iconBoxH := min(inner.Dx(), inner.Dy()*44/100)
			gap := max(4, inner.Dy()/20)
			iconRect = image.Rect(inner.Min.X, inner.Min.Y, inner.Max.X, inner.Min.Y+iconBoxH)
			textRect = image.Rect(inner.Min.X, iconRect.Max.Y+gap, inner.Max.X, inner.Max.Y)
		}
	case hasIcon:
		iconRect = inner
	case hasText:
		textRect = inner
	}

	shadowCol := scaleNRGBA(bg, 0.45)
	if style == "neon-sign" || style == "holo-kiosk" {
		shadowCol = blendNRGBA(fg, bg, 0.65)
	}

	if hasIcon {
		drawSignIcon(base, emis, iconRect, icon, fg, shadowCol)
	}
	switch {
	case opts.DrawText != nil:
		opts.DrawText(base, emis, textRect, fg, shadowCol)
	case hasText:
		drawSignText(base, emis, textRect, text, fg, shadowCol)
	}

	return SignTextureSet{
		BaseColor: base,
		Emissive:  emis,
		Width:     w,
		Height:    h,
		TextRect:  textRect,
	}, nil
}

func paintSignBackground(dst *image.NRGBA, bg, fg color.NRGBA, style string, seed int64) {
	w, h := dst.Rect.Dx(), dst.Rect.Dy()
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			n := signHash01(x, y, seed)
			delta := (n - 0.5) * 8.0

			switch style {
			case "tavern-sign", "notice-board":
				// Subtle horizontal wood/parchment grain.
				grain := math.Sin(float64(y)*0.35+math.Sin(float64(x)*0.05)*2.0) * 6.0
				delta = grain + (n-0.5)*6.0
			case "milestone":
				// Carved stone speckle.
				delta = (n - 0.5) * 18.0
			case "war-banner":
				// Subtle woven cloth crosshatch.
				weave := 0.0
				if (x+y)%4 == 0 {
					weave = 5.0
				} else if (x-y)&3 == 0 {
					weave = -4.0
				}
				delta = weave + (n-0.5)*5.0
			case "holo-kiosk":
				// Scanline + subtle tech grid.
				if y%4 == 0 {
					delta += 10.0
				}
				if x%16 == 0 || y%16 == 0 {
					delta += 8.0
				}
			case "neon-sign":
				// Subtle dark radial vignette.
				nx := (float64(x)/float64(max(1, w-1)) - 0.5) * 2.0
				ny := (float64(y)/float64(max(1, h-1)) - 0.5) * 2.0
				vig := (1.0 - min(1.0, math.Hypot(nx, ny))) * 10.0
				delta = vig + (n-0.5)*4.0
			}

			r := signClampU8(float64(bg.R) + delta)
			g := signClampU8(float64(bg.G) + delta)
			b := signClampU8(float64(bg.B) + delta)
			if style == "holo-kiosk" && (x%16 == 0 || y%16 == 0) {
				c := blendNRGBA(fg, color.NRGBA{R: r, G: g, B: b, A: 255}, 0.85)
				r, g, b = c.R, c.G, c.B
			}
			o := dst.PixOffset(x, y)
			dst.Pix[o] = r
			dst.Pix[o+1] = g
			dst.Pix[o+2] = b
			dst.Pix[o+3] = 255
		}
	}
}

func drawSignBorder(dst *image.NRGBA, pad, thick int, col color.NRGBA) {
	w, h := dst.Rect.Dx(), dst.Rect.Dy()
	// Top and bottom bars.
	fillNRGBA(dst, image.Rect(pad, pad, w-pad, pad+thick), col)
	fillNRGBA(dst, image.Rect(pad, h-pad-thick, w-pad, h-pad), col)
	// Left and right bars.
	fillNRGBA(dst, image.Rect(pad, pad, pad+thick, h-pad), col)
	fillNRGBA(dst, image.Rect(w-pad-thick, pad, w-pad, h-pad), col)
}

func drawSignIcon(base, emis *image.NRGBA, rect image.Rectangle, icon string, fg, shadow color.NRGBA) {
	bm, ok := signIconBitmaps[icon]
	if !ok {
		return
	}
	avail := min(rect.Dx(), rect.Dy())
	scale := max(1, (avail*85/100)/signIconSize)
	iconPx := signIconSize * scale
	ox := rect.Min.X + (rect.Dx()-iconPx)/2
	oy := rect.Min.Y + (rect.Dy()-iconPx)/2
	shadowOff := max(1, scale/2)

	for row := range signIconSize {
		bits := bm[row]
		for col := range signIconSize {
			if bits&(1<<(signIconSize-1-col)) == 0 {
				continue
			}
			px := ox + col*scale
			py := oy + row*scale
			fillNRGBA(base, image.Rect(px+shadowOff, py+shadowOff, px+scale+shadowOff, py+scale+shadowOff), shadow)
		}
	}
	for row := range signIconSize {
		bits := bm[row]
		for col := range signIconSize {
			if bits&(1<<(signIconSize-1-col)) == 0 {
				continue
			}
			px := ox + col*scale
			py := oy + row*scale
			r := image.Rect(px, py, px+scale, py+scale)
			fillNRGBA(base, r, fg)
			if emis != nil {
				fillNRGBA(emis, r, fg)
			}
		}
	}
}

func drawSignText(base, emis *image.NRGBA, rect image.Rectangle, text string, fg, shadow color.NRGBA) {
	lines := strings.Split(strings.ToUpper(text), "\n")
	maxLineChars := 0
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
		if len(lines[i]) > maxLineChars {
			maxLineChars = len(lines[i])
		}
	}
	if maxLineChars == 0 {
		return
	}

	gridW := maxLineChars*signFontW + (maxLineChars-1)*signFontGap
	gridH := len(lines)*signFontH + (len(lines)-1)*signLineGap

	scaleX := rect.Dx() / max(1, gridW)
	scaleY := rect.Dy() / max(1, gridH)
	scale := max(1, min(scaleX, scaleY))
	// Cap scale slightly so short words don't touch the border awkwardly.
	maxNiceScale := max(1, min(rect.Dx()*85/100/max(1, gridW), rect.Dy()*82/100/max(1, gridH)))
	if maxNiceScale >= 1 {
		scale = min(scale, maxNiceScale)
	}

	totalH := gridH * scale
	startY := rect.Min.Y + (rect.Dy()-totalH)/2
	shadowOff := max(1, scale/2)

	for li, line := range lines {
		if len(line) == 0 {
			continue
		}
		lineW := (len(line)*signFontW + (len(line)-1)*signFontGap) * scale
		startX := rect.Min.X + (rect.Dx()-lineW)/2
		y := startY + li*(signFontH+signLineGap)*scale

		// Shadow pass.
		x := startX
		for ci := range len(line) {
			g := lookupSignGlyph(line[ci])
			for row := range signFontH {
				for col := range signFontW {
					if g[row]&(1<<(signFontW-1-col)) != 0 {
						px := x + col*scale + shadowOff
						py := y + row*scale + shadowOff
						fillNRGBA(base, image.Rect(px, py, px+scale, py+scale), shadow)
					}
				}
			}
			x += (signFontW + signFontGap) * scale
		}

		// Foreground pass.
		x = startX
		for ci := range len(line) {
			g := lookupSignGlyph(line[ci])
			for row := range signFontH {
				for col := range signFontW {
					if g[row]&(1<<(signFontW-1-col)) != 0 {
						px := x + col*scale
						py := y + row*scale
						r := image.Rect(px, py, px+scale, py+scale)
						fillNRGBA(base, r, fg)
						if emis != nil {
							fillNRGBA(emis, r, fg)
						}
					}
				}
			}
			x += (signFontW + signFontGap) * scale
		}
	}
}

func lookupSignGlyph(ch byte) [signFontH]uint8 {
	if g, ok := signFont5x7[ch]; ok {
		return g
	}
	return signFont5x7['?']
}

func fillNRGBA(dst *image.NRGBA, r image.Rectangle, c color.NRGBA) {
	r = r.Intersect(dst.Rect)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		o := dst.PixOffset(r.Min.X, y)
		for x := 0; x < r.Dx(); x++ {
			dst.Pix[o+4*x] = c.R
			dst.Pix[o+4*x+1] = c.G
			dst.Pix[o+4*x+2] = c.B
			dst.Pix[o+4*x+3] = c.A
		}
	}
}

func blendNRGBA(a, b color.NRGBA, t float64) color.NRGBA {
	return color.NRGBA{
		R: signClampU8(float64(a.R)*(1-t) + float64(b.R)*t),
		G: signClampU8(float64(a.G)*(1-t) + float64(b.G)*t),
		B: signClampU8(float64(a.B)*(1-t) + float64(b.B)*t),
		A: 255,
	}
}

func scaleNRGBA(c color.NRGBA, s float64) color.NRGBA {
	return color.NRGBA{
		R: signClampU8(float64(c.R) * s),
		G: signClampU8(float64(c.G) * s),
		B: signClampU8(float64(c.B) * s),
		A: 255,
	}
}

func signClampU8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}

func signHash01(x, y int, seed int64) float64 {
	h := uint64(x)*0x9e3779b185ebca87 ^ uint64(y)*0xc2b2ae3d27d4eb4f ^ uint64(seed)*0x165667b19e3779f9
	h ^= h >> 33
	h *= 0xff51afd7ed558ccd
	h ^= h >> 33
	h *= 0xc4ceb9fe1a85ec53
	h ^= h >> 33
	return float64(h>>11) / float64(uint64(1)<<53)
}

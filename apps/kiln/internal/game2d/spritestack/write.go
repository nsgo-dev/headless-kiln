package spritestack

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/voxwrite"
	"github.com/nsgo-dev/nsgo-game/pkg/softraster"
	"github.com/nsgo-dev/nsgo/core"
)

// SidecarVersion is the version of the sidecar JSON's layout.
const SidecarVersion = 1

// OrderBottomToTop is the only layer order: frame 0 is the bottom layer, drawn first.
const OrderBottomToTop = "bottom-to-top"

// Sheet lays the layers out left to right, then top to bottom, columns to a row (every layer in one strip when columns is 0).
func (st *Stack) Sheet(columns int) *image.NRGBA {
	cols, rows := st.Grid(columns)
	img := image.NewNRGBA(image.Rect(0, 0, cols*st.W, rows*st.H))
	for i, l := range st.Layers {
		x, y := (i%cols)*st.W, (i/cols)*st.H
		draw.Draw(img, image.Rect(x, y, x+st.W, y+st.H), l, image.Point{}, draw.Src)
	}
	return img
}

// Grid is the sheet's columns and rows for columns layers to a row (0 for one strip).
func (st *Stack) Grid(columns int) (cols, rows int) {
	n := len(st.Layers)
	cols = columns
	if cols <= 0 || cols > n {
		cols = n
	}
	return cols, (n + cols - 1) / cols
}

// Pivot is the point of a layer, in pixels from its top-left corner, that the layers turn about and that stands at the object's position: the layer's centre.
func (st *Stack) Pivot() [2]float64 { return [2]float64{float64(st.W) / 2, float64(st.H) / 2} }

// Frame is one layer's rectangle on the sheet and where it is drawn relative to the bottom layer.
type Frame struct {
	Layer int `json:"layer"`
	X     int `json:"x"`
	Y     int `json:"y"`
	W     int `json:"w"`
	H     int `json:"h"`
	// Offset is the screen offset in pixels the layer is drawn at, before turning, from the object's position: up by step per layer.
	Offset [2]float64 `json:"offset"`
}

// Manual holds how to draw the stack in an engine: Godot names the files Kiln wrote for it, GameMaker is a Draw event.
type Manual struct {
	Godot     []string `json:"godot"`
	GameMaker []string `json:"gameMaker"`
}

// Sidecar describes the sheet for a game that draws the stack.
type Sidecar struct {
	Version int    `json:"version"`
	Image   string `json:"image"`
	// Order is the order of the sheet's frames, which is the order they are drawn in.
	Order     string `json:"order"`
	Layers    int    `json:"layers"`
	LayerSize [2]int `json:"layerSize"`
	Columns   int    `json:"columns"`
	Rows      int    `json:"rows"`
	// Step is how many pixels each layer is drawn above the one below.
	Step  float64    `json:"step"`
	Pivot [2]float64 `json:"pivot"`
	// PixelsPerMetre is the layers' horizontal scale and SliceHeight the height in metres each layer stands for.
	PixelsPerMetre float64 `json:"pixelsPerMetre"`
	SliceHeight    float64 `json:"sliceHeight"`
	Frames         []Frame `json:"frames"`
	Manual         Manual  `json:"manual"`
}

// Files names what a game needs beside the sheet: the sheet's file name, the Godot script and scene file names and the Godot directory they sit in.
type Files struct {
	Image, GodotScript, GodotScene, ResPath string
}

// Sidecar returns the sidecar for the sheet laid out columns to a row, drawn step pixels up per layer.
func (st *Stack) Sidecar(columns int, step float64, f Files) Sidecar {
	cols, rows := st.Grid(columns)
	sc := Sidecar{Version: SidecarVersion, Image: f.Image, Order: OrderBottomToTop, Layers: len(st.Layers), LayerSize: [2]int{st.W, st.H}, Columns: cols, Rows: rows, Step: step, Pivot: st.Pivot(), PixelsPerMetre: round6(st.PPM), SliceHeight: round6(st.SliceHeight)}
	for i := range st.Layers {
		sc.Frames = append(sc.Frames, Frame{Layer: i, X: (i % cols) * st.W, Y: (i / cols) * st.H, W: st.W, H: st.H, Offset: [2]float64{0, 0 - round6(step*float64(i))}})
	}
	sc.Manual.Godot = []string{
		fmt.Sprintf("Copy %s, %s and %s into %s and instance %s: its angle property, in radians, turns the stack; leave the node's own rotation at 0, since the layers must step straight up the screen.", f.Image, f.GodotScript, f.GodotScene, f.ResPath, f.GodotScene),
	}
	p := st.Pivot()
	sc.Manual.GameMaker = []string{
		fmt.Sprintf("Import %s as a sprite strip of %d frames of %dx%d (%d columns), origin %s, %s, and draw it from the object's Draw event:", f.Image, len(st.Layers), st.W, st.H, cols, num(p[0]), num(p[1])),
		"var n = sprite_get_number(sprite_index);",
		"for (var i = 0; i < n; i++) {",
		fmt.Sprintf("    draw_sprite_ext(sprite_index, i, x, y - i * %s, image_xscale, image_yscale, image_angle, image_blend, image_alpha);", num(step)),
		"}",
	}
	return sc
}

// Encode is the sidecar as indented JSON.
func (sc Sidecar) Encode() ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(sc); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// GodotScript is a Godot 4 Node2D script drawing the sheet's layers as the sidecar describes them.
func GodotScript(sc Sidecar) []byte {
	var b strings.Builder
	b.WriteString("extends Node2D\n")
	b.WriteString("## Draws a Kiln sprite stack: its layers bottom to top, each turned by angle about the pivot and drawn step pixels above the one below.\n\n")
	b.WriteString("@export var texture: Texture2D\n")
	fmt.Fprintf(&b, "@export var layers := %d\n", sc.Layers)
	fmt.Fprintf(&b, "@export var columns := %d\n", sc.Columns)
	fmt.Fprintf(&b, "@export var layer_size := Vector2i(%d, %d)\n", sc.LayerSize[0], sc.LayerSize[1])
	fmt.Fprintf(&b, "@export var pivot := Vector2(%s, %s)\n", godotFloat(sc.Pivot[0]), godotFloat(sc.Pivot[1]))
	fmt.Fprintf(&b, "@export var step := %s\n", godotFloat(sc.Step))
	b.WriteString("@export var angle := 0.0:\n\tset(value):\n\t\tangle = value\n\t\tqueue_redraw()\n\n\n")
	b.WriteString("func _draw() -> void:\n")
	b.WriteString("\tif texture == null:\n\t\treturn\n")
	b.WriteString("\tvar size := Vector2(layer_size)\n")
	b.WriteString("\tfor i in layers:\n")
	b.WriteString("\t\tvar cell := Vector2(i % columns, floori(float(i) / columns)) * size\n")
	b.WriteString("\t\tdraw_set_transform(Vector2(0, -i * step), angle)\n")
	b.WriteString("\t\tdraw_texture_rect_region(texture, Rect2(-pivot, size), Rect2(cell, size))\n")
	b.WriteString("\tdraw_set_transform(Vector2.ZERO)\n")
	return []byte(b.String())
}

// GodotScene is a Godot 4 scene of one Node2D running the script at resPath/script with the sheet at resPath/image, filtered nearest.
func GodotScene(name, resPath, script, image string) []byte {
	resPath = strings.TrimSuffix(resPath, "/")
	if strings.HasSuffix(resPath, ":/") {
		resPath += "/"
	}
	join := func(f string) string {
		if strings.HasSuffix(resPath, "/") {
			return resPath + f
		}
		return resPath + "/" + f
	}
	var b strings.Builder
	b.WriteString("[gd_scene load_steps=3 format=3]\n\n")
	fmt.Fprintf(&b, "[ext_resource type=\"Script\" path=%q id=\"1_script\"]\n", join(script))
	fmt.Fprintf(&b, "[ext_resource type=\"Texture2D\" path=%q id=\"2_texture\"]\n\n", join(image))
	fmt.Fprintf(&b, "[node name=%q type=\"Node2D\"]\n", name)
	b.WriteString("texture_filter = 1\n")
	b.WriteString("script = ExtResource(\"1_script\")\n")
	b.WriteString("texture = ExtResource(\"2_texture\")\n")
	return []byte(b.String())
}

// PreviewBackground is the colour behind the preview's stacks.
var PreviewBackground = color.RGBA{R: 0x3a, G: 0x3f, B: 0x47, A: 0xff}

// Preview draws the stack once per angle (degrees, clockwise on screen) side by side, scale screen pixels to a layer pixel, as a game draws it: each layer turned about the pivot and drawn step pixels above the one below, through NSGo Game's software canvas rasterizer, which samples images nearest.
func (st *Stack) Preview(angles []float64, step float64, scale int) *image.RGBA {
	s := float64(max(scale, 1))
	diag := math.Ceil(math.Hypot(float64(st.W), float64(st.H)))
	rise := math.Ceil(step * float64(max(len(st.Layers)-1, 0)))
	const margin = 1
	cellW := int((diag + 2*margin) * s)
	cellH := int((diag + rise + 2*margin) * s)
	srcs := make([]core.ImageSource, len(st.Layers))
	for i, l := range st.Layers {
		rgba := image.NewRGBA(l.Bounds())
		draw.Draw(rgba, rgba.Bounds(), l, image.Point{}, draw.Src)
		srcs[i] = core.ImageSource{Pixels: rgba}
	}
	p := st.Pivot()
	var d core.Drawing
	for ai, a := range angles {
		cx := float64(ai*cellW) + float64(cellW)/2
		cy := (margin + rise + diag/2) * s
		for i, src := range srcs {
			d.Save().Translate(float32(cx), float32(cy-float64(i)*step*s)).Rotate(float32(a*math.Pi/180)).Scale(float32(s), float32(s))
			d.DrawImageIn(src, float32(-p[0]), float32(-p[1]), float32(st.W), float32(st.H))
			d.Restore()
		}
	}
	return softraster.RenderOps(max(1, cellW*len(angles)), max(1, cellH), &d, softraster.Options{Background: PreviewBackground})
}

func round6(v float64) float64 { return math.Round(v*1e6) / 1e6 }

func num(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

func godotFloat(v float64) string {
	s := num(v)
	if !strings.ContainsAny(s, ".e") {
		s += ".0"
	}
	return s
}

// VoxGrid returns the stack's filled pixels as .vox voxels: layer y, pixel (x, z) is cell (x, y, z), each in its pixel's colour.
func (st *Stack) VoxGrid() *voxwrite.Grid {
	g := &voxwrite.Grid{Size: [3]int{st.W, len(st.Layers), st.H}, Cells: make([]int32, st.W*st.H*len(st.Layers))}
	index := map[color.NRGBA]int32{}
	for y, l := range st.Layers {
		for z := range st.H {
			for x := range st.W {
				c := l.NRGBAAt(l.Rect.Min.X+x, l.Rect.Min.Y+z)
				if c.A == 0 {
					continue
				}
				c.A = 255
				i, ok := index[c]
				if !ok {
					g.Swatches = append(g.Swatches, voxwrite.Swatch{R: c.R, G: c.G, B: c.B})
					i = int32(len(g.Swatches))
					index[c] = i
				}
				g.Cells[(z*len(st.Layers)+y)*st.W+x] = i
			}
		}
	}
	return g
}

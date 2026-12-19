package clispatial

import (
	"encoding/json"
	"fmt"
	"image"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/smokesim"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritesheet"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// smokeSixWayPaths are the positive and negative axes lightmaps and their sidecar written beside the sheet at png.
func SmokeSixWayPaths(png string) (positive, negative, meta string) {
	base := strings.TrimSuffix(png, filepath.Ext(png)) + "_sixway"
	return base + "_positive.png", base + "_negative.png", base + ".json"
}

// smokeSixWayMeta is <out>_sixway.json: what each channel of the two lightmaps holds, the flipbook they share, the axes the lights are on and how each engine imports them.
type SmokeSixWayMeta struct {
	Version  int    `json:"version"`
	Positive string `json:"positive"`
	Negative string `json:"negative"`
	// Channels name each map's R, G, B and A.
	Channels map[string][4]string `json:"channels"`
	Axes     string               `json:"axes"`
	// Lights are the directions toward each light in Kiln's frame (glTF's right-handed Y up), for the sheet's view.
	Lights   map[string][3]float64 `json:"lights"`
	Encoding string                `json:"encoding"`
	Flipbook smokeSixWayFlipbook   `json:"flipbook"`
	Engines  []smokeSixWayEngine   `json:"engines"`
}

type smokeSixWayFlipbook struct {
	Frames     int    `json:"frames"`
	Cols       int    `json:"cols"`
	Rows       int    `json:"rows"`
	CellWidth  int    `json:"cellWidth"`
	CellHeight int    `json:"cellHeight"`
	FPS        int    `json:"fps"`
	Loop       bool   `json:"loop"`
	Order      string `json:"order"`
}

type smokeSixWayEngine struct {
	Name   string `json:"name"`
	Import string `json:"import"`
	Setup  string `json:"setup"`
}

// smokeSixWayEngines tells each engine how to import and shade the maps. Both read them in view space, +X right, +Y up and +Z away from the camera, which is the order the positive map's RGB holds.
var smokeSixWayEngines = []smokeSixWayEngine{
	{
		Name:   "unity",
		Import: "Texture Type Default, sRGB (Color Texture) on, Alpha Is Transparency off, Wrap Mode Clamp, Compression High Quality (BC7)",
		Setup:  "VFX Graph: an Output Particle Lit Quad (URP or HDRP) with Material Type Six-way Smoke Lit, Orient Face Camera Plane, the _positive map as Positive Axes Lightmap and the _negative map as Negative Axes Lightmap, UV Mode Flipbook with Flip Book Size cols x rows and Tex Index running 0 to frames - 1, and Blend Mode Alpha; for fire, Emissive Mode Single Channel, whose gradient the negative map's A indexes",
	},
	{
		Name:   "unreal",
		Import: "sRGB on, Compression Settings BC7, Texture Group Effects, Address X and Y Clamp",
		Setup:  "Niagara sprite renderer facing the camera, with Sub Image Size cols x rows; a Translucent material samples both maps at the same SubUV coordinates, transforms the direction toward the light from World to View space as L, and lights with dot(positive.rgb, max(L, 0)) + dot(negative.rgb, max(-L, 0)) times the light colour, opacity positive.a, and for fire emission from a gradient indexed by negative.a times positive.a",
	},
}

// writeSmokeSixWay packs the six-way frames of baked into the two lightmap sheets beside out and writes their sidecar, returning the three paths.
func WriteSmokeSixWay(out string, baked *smokesim.BakeResult, view string, cols, fps int, loop bool) (positive, negative, meta string, err error) {
	// The maps are straight, not premultiplied, so they are packed as raw bytes and written as NRGBA, which the PNG holds unchanged.
	var pos, neg []*image.RGBA
	for _, fr := range baked.Frames {
		pos = append(pos, &image.RGBA{Pix: fr.SixWayPositive.Pix, Stride: fr.SixWayPositive.Stride, Rect: fr.SixWayPositive.Rect})
		neg = append(neg, &image.RGBA{Pix: fr.SixWayNegative.Pix, Stride: fr.SixWayNegative.Stride, Rect: fr.SixWayNegative.Rect})
	}
	positive, negative, meta = SmokeSixWayPaths(out)
	for _, m := range []struct {
		path  string
		cells []*image.RGBA
	}{{positive, pos}, {negative, neg}} {
		g := spritesheet.FlipbookGrid(m.cells, cols)
		if err := mediaexr.WritePNG(m.path, &image.NRGBA{Pix: g.Pix, Stride: g.Stride, Rect: g.Rect}); err != nil {
			return "", "", "", err
		}
	}
	lights, err := smokesim.SixWayLights(view)
	if err != nil {
		return "", "", "", err
	}
	n := len(baked.Frames)
	c := max(1, min(cols, n))
	doc := SmokeSixWayMeta{
		Version: 1, Positive: filepath.Base(positive), Negative: filepath.Base(negative),
		Channels: map[string][4]string{"positive": {"right", "top", "back", "opacity"}, "negative": {"left", "bottom", "front", "emission"}},
		Axes:     "camera-relative, Unity VFX Graph's Six-way Smoke Lit convention: right and top run across and up the frame, back points away from the camera (a light behind the smoke) and front toward it, so the positive map holds +X, +Y and +Z of Unity's and Unreal's view space",
		Lights:   map[string][3]float64{},
		Encoding: "RGB is the light a unit directional light scatters toward the camera, self-shadowed, without ambient light or albedo, divided by opacity (straight, not premultiplied) and sRGB-encoded; A is linear: opacity is the colour sheet's alpha and emission the flame's glow along the ray from 0 to 1 (0 for smoke)",
		Flipbook: smokeSixWayFlipbook{Frames: n, Cols: c, Rows: (n + c - 1) / c, CellWidth: baked.Frames[0].Color.Rect.Dx(), CellHeight: baked.Frames[0].Color.Rect.Dy(), FPS: fps, Loop: loop, Order: "row by row from the top left, as the colour sheet"},
		Engines:  smokeSixWayEngines,
	}
	for i, name := range smokesim.SixWayNames {
		doc.Lights[name] = lights[i]
	}
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return "", "", "", err
	}
	if err := mediaexr.WriteFile(meta, append(b, '\n')); err != nil {
		return "", "", "", fmt.Errorf("smokesim: %w", err)
	}
	return positive, negative, meta, nil
}

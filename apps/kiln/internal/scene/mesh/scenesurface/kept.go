package scenesurface

import (
	"bytes"
	"context"
	"encoding/gob"
	"fmt"
	"image"
	"image/png"
	"sync"

	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// keptTile is a tile as Options.Kept holds it: the base colour, normal and packed maps as the PNG files a model holds them in, empty ones for none.
type keptTile struct {
	Names     [3]string
	Maps      [3][]byte
	Mean      [3]float64
	Roughness float64
	Strength  float32
	Own       bool
	Dim       float64
}

// tileOf is the tile of key, from o.Kept where a run before drew it. Nothing of the model is in a tile but what key names.
func tileOf(ctx context.Context, key tileKey, o Options) (*tile, error) {
	if o.Kept == nil {
		return drawTile(ctx, key, o)
	}
	name := fmt.Sprintf("%s %v %d %d %v", key.surface, key.base, o.Size, o.Seed, o.Strength)
	if raw, ok := o.Kept.Kept(name); ok {
		if t, ok := unpackTile(raw); ok {
			return t, nil
		}
	}
	t, err := drawTile(ctx, key, o)
	if err != nil {
		return nil, err
	}
	raw, err := t.pack()
	if err != nil {
		return nil, err
	}
	o.Kept.Keep(name, raw)
	return t, nil
}

func (t *tile) maps() [3]*scenemodel.Texture { return [3]*scenemodel.Texture{t.color, t.normal, t.orm} }

// pack writes t down. Its maps keep the files made for it, so that the model's export need not make them again.
func (t *tile) pack() ([]byte, error) {
	k := keptTile{Mean: t.mean, Roughness: t.roughness, Strength: t.strength, Own: t.own, Dim: t.dim}
	var errs [3]error
	var wg sync.WaitGroup
	for i, m := range t.maps() {
		if m == nil {
			continue
		}
		wg.Go(func() {
			var buf bytes.Buffer
			// What NSGo Game writes into a .glb for a picture without a file.
			if errs[i] = (&png.Encoder{CompressionLevel: png.DefaultCompression}).Encode(&buf, m.Image); errs[i] == nil {
				k.Names[i], k.Maps[i] = m.Name, buf.Bytes()
				m.Encoded = &scenemodel.EncodedImage{Bytes: buf.Bytes(), MimeType: "image/png"}
			}
		})
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	var buf bytes.Buffer
	err := gob.NewEncoder(&buf).Encode(k)
	return buf.Bytes(), err
}

// unpackTile reads what pack wrote, and leaves the maps packed.
func unpackTile(raw []byte) (*tile, bool) {
	var k keptTile
	if gob.NewDecoder(bytes.NewReader(raw)).Decode(&k) != nil || len(k.Maps[2]) == 0 {
		return nil, false
	}
	t := &tile{mean: k.Mean, roughness: k.Roughness, strength: k.Strength, own: k.Own, dim: k.Dim}
	for i, to := range []**scenemodel.Texture{&t.color, &t.normal, &t.orm} {
		if len(k.Maps[i]) == 0 {
			continue
		}
		img, err := render3d.NewEncodedImage(k.Maps[i])
		if err != nil {
			return nil, false
		}
		*to = tileMap(k.Names[i], img)
		(*to).Encoded = &scenemodel.EncodedImage{Bytes: k.Maps[i], MimeType: "image/png"}
	}
	return t, true
}

func tileMap(name string, img image.Image) *scenemodel.Texture {
	return &scenemodel.Texture{Name: name, Image: img, Sampler: render3d.SamplerLinearRepeat(), Mipmaps: true}
}

// pixels are those of a tile's map, unpacked where it came from Options.Kept.
func pixels(t *scenemodel.Texture) (*image.NRGBA, error) {
	e, ok := t.Image.(*render3d.EncodedImage)
	if !ok {
		return t.Image.(*image.NRGBA), nil
	}
	img, err := e.Decode()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", t.Name, err)
	}
	switch p := img.(type) {
	case *image.NRGBA:
		return p, nil
	case *image.RGBA:
		// A PNG of an opaque picture has no alpha, so its bytes are the same either way.
		return &image.NRGBA{Pix: p.Pix, Stride: p.Stride, Rect: p.Rect}, nil
	}
	return nil, fmt.Errorf("%s: kept as %T", t.Name, img)
}

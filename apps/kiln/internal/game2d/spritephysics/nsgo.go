package spritephysics

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/physics"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// EngineNSGo writes an NSGo Game atlas whose frames carry their convex pieces as shapes, and a 2D scene that gives each frame a body whose collider follows them.
const EngineNSGo = "nsgo"

// NSGo Game's physics.NewPolygon silently refuses a piece of more than physics.MaxPolygonVertices vertices, and the sprite collider builder then drops it (nsgo-game v0.7.0 pkg/sceneformat/physics_sprite.go:159), so -piece-verts may never exceed it; this constant fails to compile if MaxPieceVerts ever grows past it (https://github.com/nsgo-dev/nsgo-game/issues/4231).
const _ = uint(physics.MaxPolygonVertices - MaxPieceVerts)

// nsgoSceneVersion is the NSGo Game scene format version EncodeNSGoScene writes; version 1 already has sprites and the 2D physics components.
const nsgoSceneVersion = 3

// nsgoGap is the room in pixels EncodeNSGoScene leaves between two frames' objects.
const nsgoGap = 8

// EncodeNSGoAtlas writes the frames as TexturePacker's JSON (Hash), which NSGo Game's sprite.LoadAtlas reads, with each frame's convex pieces as its shapes: polygons in pixels of the untrimmed frame from its top left, y down, clockwise on screen, as sprite.Frame.Shapes holds them and a collider2d of shape sprite builds them. image is meta.image, the sheet's path from the atlas file; the pivot is a fraction of the untrimmed frame.
func EncodeNSGoAtlas(s *Sheet, image string) ([]byte, error) {
	type xy struct {
		X float64 `json:"x"`
		Y float64 `json:"y"`
	}
	type rect struct {
		X int `json:"x"`
		Y int `json:"y"`
		W int `json:"w"`
		H int `json:"h"`
	}
	type size struct {
		W int `json:"w"`
		H int `json:"h"`
	}
	type frame struct {
		Frame            rect   `json:"frame"`
		Rotated          bool   `json:"rotated"`
		Trimmed          bool   `json:"trimmed"`
		SpriteSourceSize rect   `json:"spriteSourceSize"`
		SourceSize       size   `json:"sourceSize"`
		Pivot            xy     `json:"pivot"`
		Shapes           [][]xy `json:"shapes,omitempty"`
	}
	var buf bytes.Buffer
	buf.WriteString("{\n  \"frames\": {")
	seen := map[string]bool{}
	for i, f := range s.Frames {
		if seen[f.Name] {
			return nil, fmt.Errorf("nsgo: two frames are named %q, and an NSGo Game atlas names each frame once", f.Name)
		}
		seen[f.Name] = true
		fr := frame{
			Frame:            rect{f.X, f.Y, f.W, f.H},
			Trimmed:          f.OffsetX != 0 || f.OffsetY != 0 || f.SourceW != f.W || f.SourceH != f.H,
			SpriteSourceSize: rect{f.OffsetX, f.OffsetY, f.W, f.H},
			SourceSize:       size{f.SourceW, f.SourceH},
			Pivot:            xy{round4(f.Pivot[0] / float64(f.SourceW)), round4(f.Pivot[1] / float64(f.SourceH))},
		}
		for _, p := range f.Polygons {
			for _, piece := range p.Pieces {
				poly := make([]xy, len(piece))
				for k, v := range piece {
					poly[k] = xy{round4(v[0]), round4(v[1])}
				}
				fr.Shapes = append(fr.Shapes, poly)
			}
		}
		name, _ := json.Marshal(f.Name)
		data, err := json.MarshalIndent(fr, "    ", "  ")
		if err != nil {
			return nil, err
		}
		if i > 0 {
			buf.WriteByte(',')
		}
		buf.WriteString("\n    ")
		buf.Write(name)
		buf.WriteString(": ")
		buf.Write(data)
	}
	meta, err := json.Marshal(struct {
		App   string `json:"app"`
		Image string `json:"image"`
		Size  size   `json:"size"`
		Scale string `json:"scale"`
	}{"kiln spritephysics", image, size{s.Width, s.Height}, "1"})
	if err != nil {
		return nil, err
	}
	buf.WriteString("\n  },\n  \"meta\": ")
	buf.Write(meta)
	buf.WriteString("\n}\n")
	return buf.Bytes(), nil
}

// NSGoLayout places the scene's objects: the frames that have shapes, in order, side by side, each object at its frame's pivot with the untrimmed frame's top edge at y 0.
func NSGoLayout(s *Sheet) (frames []FrameShapes, x, y []float64, width, height float64) {
	cursor := 0.0
	for _, f := range s.Frames {
		if f.Empty {
			continue
		}
		if len(frames) > 0 {
			cursor += nsgoGap
		}
		frames = append(frames, f)
		x = append(x, cursor+f.Pivot[0])
		y = append(y, f.Pivot[1])
		cursor += float64(f.SourceW)
		height = max(height, float64(f.SourceH))
	}
	return frames, x, y, cursor, height
}

// EncodeNSGoScene writes an NSGo Game 2D scene named name with one object per frame that has shapes, laid out as NSGoLayout says, each NSGoObject's with a body2d of o.Body. NSGo Game gives a dynamic body only the convex hull of its pieces (nsgo-game v0.7.0 pkg/sceneformat/physics.go:1272 and physics_sprite.go:168); static and kinematic bodies collide with every piece (https://github.com/nsgo-dev/nsgo-game/issues/4231).
func EncodeNSGoScene(s *Sheet, name, atlas string, o EngineOptions) ([]byte, error) {
	kind := o.Body
	if kind == "" {
		kind = BodyDynamic
	}
	frames, xs, ys, w, h := NSGoLayout(s)
	var objects []sceneformat.ObjectDoc
	for i, f := range frames {
		objects = append(objects, NSGoObject(f, xs[i], ys[i], atlas, map[string]any{"kind": kind}))
	}
	return EncodeNSGoObjects(name, w, h, objects)
}

// NSGoObject is the scene object of frame f of atlas with its origin, the frame's pivot, at x, y: its sprite and, when body is not nil, a body2d of body's fields and a collider2d of shape sprite, which builds a body part per convex piece.
func NSGoObject(f FrameShapes, x, y float64, atlas string, body map[string]any) sceneformat.ObjectDoc {
	obj := sceneformat.ObjectDoc{
		ID: f.Name, X: float32(round4(x)), Y: float32(round4(y)),
		OriginX: float32(f.Pivot[0]), OriginY: float32(f.Pivot[1]),
		Sprite: &sceneformat.SpriteRef{Atlas: atlas, Frame: f.Name},
	}
	if body != nil {
		b := map[string]any{"version": 1}
		maps.Copy(b, body)
		obj.Components = map[string]any{
			sceneformat.Body2DComponentName:     b,
			sceneformat.Collider2DComponentName: map[string]any{"version": 1, "shape": "sprite"},
		}
	}
	return obj
}

// EncodeNSGoObjects writes an NSGo Game 2D scene named name, w x h pixels, holding objects on one world layer.
func EncodeNSGoObjects(name string, w, h float64, objects []sceneformat.ObjectDoc) ([]byte, error) {
	doc := &sceneformat.SceneDoc{
		Version: nsgoSceneVersion, Name: name,
		VirtualWidth: float32(math.Ceil(max(w, 1))), VirtualHeight: float32(math.Ceil(max(h, 1))),
		Layers: []sceneformat.LayerDoc{{Name: "sprites", Space: sceneformat.SpaceWorld, Objects: objects}},
	}
	return sceneformat.Encode(doc)
}

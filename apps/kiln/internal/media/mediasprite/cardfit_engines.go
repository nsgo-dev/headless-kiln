package mediasprite

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// Engines kiln cardfit writes sidecars for.
const (
	CardfitEngineUnreal        = "unreal"
	CardfitEngineUnity         = "unity"
	CardfitEngineGodot         = "godot"
	CardfitEngineTexturePacker = "texturepacker"
	CardfitEngineNSGo          = "nsgo"
)

// CardfitEngines lists the -engine values.
func CardfitEngines() []string {
	return []string{CardfitEngineUnreal, CardfitEngineUnity, CardfitEngineGodot, CardfitEngineTexturePacker, CardfitEngineNSGo}
}

// EncodeCardfitTexturePacker writes the sheet as TexturePacker's JSON Hash with its polygon fields, as PixiJS and Phaser read polygon-packed sheets: vertices in pixels of the untrimmed source sprite, verticesUV in pixels of the sheet, and triangles indexing them.
func EncodeCardfitTexturePacker(s *CardfitSheet) ([]byte, error) {
	type rect struct {
		X int `json:"x"`
		Y int `json:"y"`
		W int `json:"w"`
		H int `json:"h"`
	}
	type wh struct {
		W int `json:"w"`
		H int `json:"h"`
	}
	type frame struct {
		Frame            rect         `json:"frame"`
		Rotated          bool         `json:"rotated"`
		Trimmed          bool         `json:"trimmed"`
		SpriteSourceSize rect         `json:"spriteSourceSize"`
		SourceSize       wh           `json:"sourceSize"`
		Vertices         [][2]float64 `json:"vertices"`
		VerticesUV       [][2]float64 `json:"verticesUV"`
		Triangles        [][3]int     `json:"triangles"`
	}
	var buf bytes.Buffer
	buf.WriteString("{\n  \"frames\": {")
	for i, f := range s.Frames {
		tf := frame{
			Frame:            rect{f.X, f.Y, f.W, f.H},
			Trimmed:          f.OffsetX != 0 || f.OffsetY != 0 || f.SourceW != f.W || f.SourceH != f.H,
			SpriteSourceSize: rect{f.OffsetX, f.OffsetY, f.W, f.H},
			SourceSize:       wh{f.SourceW, f.SourceH},
			Vertices:         [][2]float64{},
			VerticesUV:       [][2]float64{},
			Triangles:        f.Triangles,
		}
		for _, p := range f.Pixels {
			tf.Vertices = append(tf.Vertices, [2]float64{round4(p[0] + float64(f.OffsetX)), round4(p[1] + float64(f.OffsetY))})
			tf.VerticesUV = append(tf.VerticesUV, [2]float64{round4(p[0] + float64(f.X)), round4(p[1] + float64(f.Y))})
		}
		name, _ := json.Marshal(f.Name)
		body, err := json.Marshal(tf)
		if err != nil {
			return nil, err
		}
		if i > 0 {
			buf.WriteByte(',')
		}
		buf.WriteString("\n    ")
		buf.Write(name)
		buf.WriteString(": ")
		buf.Write(body)
	}
	buf.WriteString("\n  },\n  \"meta\": ")
	meta := map[string]any{"app": "kiln", "version": "1", "image": s.Image, "format": "RGBA8888", "size": wh{s.Width, s.Height}, "scale": "1"}
	m, err := json.MarshalIndent(meta, "  ", "  ")
	if err != nil {
		return nil, err
	}
	buf.Write(m)
	buf.WriteString("\n}\n")
	return buf.Bytes(), nil
}

// EncodeCardfitUnity writes the polygons for KilnCardfit.cs: per frame, flat vertex pairs in Sprite.rect space (from Rect.zero to Rect.size, y up), which Sprite.OverrideGeometry takes, and fan triangle indices, flat because JsonUtility reads no nested arrays.
func EncodeCardfitUnity(s *CardfitSheet) ([]byte, error) {
	type frame struct {
		Name      string    `json:"name"`
		Vertices  []float64 `json:"vertices"`
		Triangles []int     `json:"triangles"`
	}
	doc := struct {
		Image  string  `json:"image"`
		Frames []frame `json:"frames"`
	}{Image: s.Image, Frames: []frame{}}
	for _, f := range s.Frames {
		uf := frame{Name: f.Name, Vertices: []float64{}, Triangles: []int{}}
		for _, p := range f.Pixels {
			uf.Vertices = append(uf.Vertices, p[0], round4(float64(f.H)-p[1]))
		}
		for _, t := range f.Triangles {
			// Flipping y reverses the winding; keep the triangles counter-clockwise as Unity's sprite meshes are.
			uf.Triangles = append(uf.Triangles, t[0], t[2], t[1])
		}
		doc.Frames = append(doc.Frames, uf)
	}
	return marshalIndentedJSON(doc)
}

// CardfitUnityScriptName is the file name of CardfitUnityScript.
const CardfitUnityScriptName = "KilnCardfit.cs"

// CardfitUnityScript is KilnCardfit.cs, which applies EncodeCardfitUnity's JSON to the sprites of the same names with Sprite.OverrideGeometry, on Awake or from an editor call to Apply. The override lives in memory, so the component reapplies it each time the scene loads.
const CardfitUnityScript = `using System;
using System.Collections.Generic;
using UnityEngine;

// Applies a kiln cardfit cutout (<sheet>.unity.json) to sprites with Sprite.OverrideGeometry, matching sprites to frames by name.
public class KilnCardfit : MonoBehaviour
{
    public TextAsset cutout;
    public Sprite[] sprites;

    [Serializable] class Frame { public string name; public float[] vertices; public int[] triangles; }
    [Serializable] class Doc { public Frame[] frames; }

    void Awake()
    {
        Apply(cutout, sprites);
    }

    // Apply overrides the geometry of each sprite named in the cutout and returns how many it changed.
    public static int Apply(TextAsset cutout, Sprite[] sprites)
    {
        if (cutout == null || sprites == null) return 0;
        var doc = JsonUtility.FromJson<Doc>(cutout.text);
        var byName = new Dictionary<string, Frame>();
        foreach (var f in doc.frames) byName[f.name] = f;
        int applied = 0;
        foreach (var s in sprites)
        {
            if (s == null || !byName.TryGetValue(s.name, out var f) || f.vertices.Length < 6) continue;
            var v = new Vector2[f.vertices.Length / 2];
            for (int i = 0; i < v.Length; i++) v[i] = new Vector2(f.vertices[2 * i], f.vertices[2 * i + 1]);
            var t = new ushort[f.triangles.Length];
            for (int i = 0; i < t.Length; i++) t[i] = (ushort)f.triangles[i];
            s.OverrideGeometry(v, t);
            applied++;
        }
        return applied;
    }
}
`

// EncodeCardfitGodot writes a Godot 4 scene with one textured Polygon2D per frame, all but the first hidden: polygon in pixels about the frame's centre and uv in pixels of the sheet, which Polygon2D divides by the texture's size. It expects the sheet beside it at res://<image>.
func EncodeCardfitGodot(s *CardfitSheet) []byte {
	var buf bytes.Buffer
	buf.WriteString("[gd_scene load_steps=2 format=3]\n\n")
	fmt.Fprintf(&buf, "[ext_resource type=\"Texture2D\" path=\"res://%s\" id=\"1_sheet\"]\n\n", s.Image)
	buf.WriteString("[node name=\"Cardfit\" type=\"Node2D\"]\n")
	vec := func(ps [][2]float64, ox, oy float64) string {
		parts := make([]string, 0, 2*len(ps))
		for _, p := range ps {
			parts = append(parts, fmtFloat(round4(p[0]+ox)), fmtFloat(round4(p[1]+oy)))
		}
		return "PackedVector2Array(" + strings.Join(parts, ", ") + ")"
	}
	seen := map[string]int{}
	for i, f := range s.Frames {
		name := sanitizeGodotID(f.Name)
		if n := seen[name]; n > 0 {
			name = fmt.Sprintf("%s_%d", name, n+1)
		}
		seen[name]++
		fmt.Fprintf(&buf, "\n[node name=\"%s\" type=\"Polygon2D\" parent=\".\"]\n", name)
		if i > 0 {
			buf.WriteString("visible = false\n")
		}
		buf.WriteString("texture = ExtResource(\"1_sheet\")\n")
		fmt.Fprintf(&buf, "polygon = %s\n", vec(f.Pixels, -float64(f.W)/2, -float64(f.H)/2))
		fmt.Fprintf(&buf, "uv = %s\n", vec(f.Pixels, float64(f.X), float64(f.Y)))
	}
	return buf.Bytes()
}

// cardfitNSGoSceneVersion is the NSGo Game scene format version EncodeCardfitNSGo writes.
const cardfitNSGoSceneVersion = 3

// EncodeCardfitNSGo writes an NSGo Game 2D scene named name with one polygon2d object per fitted frame, laid out in a grid of ceil(sqrt(frames)) columns whose cells are the largest untrimmed frame, each frame's top left on a whole pixel so the cards draw texel for texel. A card's points are in pixels about its object's origin, the centre of the untrimmed source frame (as a sprite with originX, originY at half its source size is pivoted), and its uv are the same corners in pixels of the sheet, since polygon2d takes a plain texture path rather than an atlas frame and reads explicit uv in image points (nsgo-game v0.7.0 pkg/sceneformat/mesh2d.go:89). It expects the sheet beside the scene at the project root, at <image>. Empty frames get no object but keep their cell.
func EncodeCardfitNSGo(s *CardfitSheet, name string) ([]byte, error) {
	n := len(s.Frames)
	cols := max(int(math.Ceil(math.Sqrt(float64(n)))), 1)
	rows := max((n+cols-1)/cols, 1)
	cw, ch := 1, 1
	for _, f := range s.Frames {
		cw, ch = max(cw, f.SourceW), max(ch, f.SourceH)
	}
	layer := sceneformat.LayerDoc{Name: "cards", Space: sceneformat.SpaceWorld}
	seen := map[string]int{}
	for i, f := range s.Frames {
		if f.Empty || len(f.Pixels) < 3 {
			continue
		}
		id := f.Name
		if id == "" {
			id = fmt.Sprintf("frame_%d", i)
		}
		if k := seen[id]; k > 0 {
			id = fmt.Sprintf("%s_%d", id, k+1)
		}
		seen[id]++
		hw, hh := float64(f.SourceW)/2, float64(f.SourceH)/2
		x := float64((i%cols)*cw+(cw-f.SourceW)/2) + hw
		y := float64((i/cols)*ch+(ch-f.SourceH)/2) + hh
		points := make([][2]float64, len(f.Pixels))
		uv := make([][2]float64, len(f.Pixels))
		for j, p := range f.Pixels {
			points[j] = [2]float64{round4(p[0] + float64(f.OffsetX) - hw), round4(p[1] + float64(f.OffsetY) - hh)}
			uv[j] = [2]float64{round4(p[0] + float64(f.X)), round4(p[1] + float64(f.Y))}
		}
		layer.Objects = append(layer.Objects, sceneformat.ObjectDoc{
			ID: id, X: float32(x), Y: float32(y),
			Components: map[string]any{sceneformat.Polygon2DComponentName: map[string]any{"version": 1, "points": points, "texture": s.Image, "uv": uv}},
		})
	}
	doc := &sceneformat.SceneDoc{
		Version: cardfitNSGoSceneVersion, Name: name,
		VirtualWidth: float32(cols * cw), VirtualHeight: float32(rows * ch),
		Layers: []sceneformat.LayerDoc{layer},
	}
	data, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("cardfit: nsgo scene: %w", err)
	}
	return data, nil
}

func fmtFloat(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// EncodeCardfitUnreal writes an editor Python script that imports the sheet and sets up a SubUV Animation asset with the same grid, vertex count and alpha threshold. Unreal computes the cutout itself from the texture when these change (Cascade's Required module and Niagara's sprite renderer read the asset, and the renderer has the same settings as cutout_texture, sub_image_size, bounding_mode, opacity_source_mode and alpha_threshold); the JSON's polygons are what Kiln expects it to find. Property and enum names follow the Unreal Python API: unreal.SubUVAnimation's sub_uv_texture, sub_images_horizontal, sub_images_vertical, bounding_mode (SubUVBoundingVertexCount BVC_FOUR_VERTICES or BVC_EIGHT_VERTICES), opacity_source_mode (OpacitySourceMode OSM_ALPHA) and alpha_threshold, created with unreal.SubUVAnimationFactory.
func EncodeCardfitUnreal(s *CardfitSheet, cols, rows int) ([]byte, error) {
	if s.MaxVerts != 4 && s.MaxVerts != 8 {
		return nil, fmt.Errorf("unreal SubUV cutouts have 4 or 8 vertices, got -verts %d", s.MaxVerts)
	}
	if cols <= 0 || rows <= 0 {
		return nil, fmt.Errorf("unreal SubUV cutouts need the sheet's grid; pass -grid")
	}
	bounding := "BVC_FOUR_VERTICES"
	if s.MaxVerts == 8 {
		bounding = "BVC_EIGHT_VERTICES"
	}
	stem := strings.TrimSuffix(s.Image, ".png")
	stem = strings.TrimSuffix(stem, ".PNG")
	var buf bytes.Buffer
	fmt.Fprintf(&buf, `# Written by kiln cardfit: imports %[1]s and makes a SubUV Animation asset whose cutout Unreal computes from the texture with Kiln's settings.
# Run in the Unreal Editor (Tools > Execute Python Script) with this file beside %[1]s, or change the paths below.
# Assign the asset to Cascade's Required module (SubUV > Cutout), or set the same values on a Niagara sprite renderer (Cutout Texture, Sub Image Size, Bounding Mode, Opacity Source Mode, Alpha Threshold).
import os
import unreal

SOURCE = os.path.join(os.path.dirname(os.path.abspath(__file__)), %[2]q)
DEST = "/Game/Cardfit"
TEXTURE = %[3]q
ASSET = %[4]q

task = unreal.AssetImportTask()
task.set_editor_property("filename", SOURCE)
task.set_editor_property("destination_path", DEST)
task.set_editor_property("destination_name", TEXTURE)
task.set_editor_property("automated", True)
task.set_editor_property("replace_existing", True)
task.set_editor_property("save", True)
unreal.AssetToolsHelpers.get_asset_tools().import_asset_tasks([task])
texture = unreal.EditorAssetLibrary.load_asset(DEST + "/" + TEXTURE)

path = DEST + "/" + ASSET
if unreal.EditorAssetLibrary.does_asset_exist(path):
    subuv = unreal.EditorAssetLibrary.load_asset(path)
else:
    subuv = unreal.AssetToolsHelpers.get_asset_tools().create_asset(ASSET, DEST, unreal.SubUVAnimation, unreal.SubUVAnimationFactory())
subuv.set_editor_property("sub_uv_texture", texture)
subuv.set_editor_property("sub_images_horizontal", %[5]d)
subuv.set_editor_property("sub_images_vertical", %[6]d)
subuv.set_editor_property("bounding_mode", unreal.SubUVBoundingVertexCount.%[7]s)
subuv.set_editor_property("opacity_source_mode", unreal.OpacitySourceMode.OSM_ALPHA)
subuv.set_editor_property("alpha_threshold", %[8]s)
unreal.EditorAssetLibrary.save_asset(path)
unreal.log("kiln cardfit: %%s, %[5]dx%[6]d sub-images, %[9]d vertices, Kiln's polygons cover %[10]s of the frames' area" %% path)
`, s.Image, s.Image, "T_"+sanitizeGodotID(stem), "SUBUV_"+sanitizeGodotID(stem), cols, rows, bounding, fmtFloat(s.Threshold), s.MaxVerts, fmtFloat(round4(s.AreaVsFrame*100))+"%%")
	return buf.Bytes(), nil
}

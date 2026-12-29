package uikit

import (
	"bytes"
	"crypto/md5"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"math"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/importsettings"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
)

// Engines are the engines Files can write for.
var Engines = []string{"godot", "unity", "unreal", "nsgo"}

// File is one output file, named relative to the output directory with forward slashes.
type File struct {
	Name string
	Data []byte
}

// Stem names the files of the atlas at scale: name at 1x, name@<scale>x otherwise.
func Stem(name string, scale int) string {
	if scale == 1 {
		return name
	}
	return fmt.Sprintf("%s@%dx", name, scale)
}

func encodeJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func encodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := mediaexr.EncodePNG(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ---- Atlas ----
//
// The atlas JSON is TexturePacker's JSON (Array), which NSGo Game's sprite.LoadAtlas, Phaser and most 2D engines read, with each 9-slice sprite's insets as an Aseprite nine-slice entry in meta.slices: bounds the whole frame, center the part that stretches. sprite.LoadAtlas divides both by meta.scale, so a @2x atlas measures its frames in the same points as the 1x one, and loads the slices into Atlas.Slices by sprite name.

type tpRect struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

type tpFrame struct {
	Filename         string `json:"filename"`
	Frame            tpRect `json:"frame"`
	Rotated          bool   `json:"rotated"`
	Trimmed          bool   `json:"trimmed"`
	SpriteSourceSize tpRect `json:"spriteSourceSize"`
	SourceSize       struct {
		W int `json:"w"`
		H int `json:"h"`
	} `json:"sourceSize"`
	Pivot struct {
		X float64 `json:"x"`
		Y float64 `json:"y"`
	} `json:"pivot"`
}

type tpSliceKey struct {
	Frame  int    `json:"frame"`
	Bounds tpRect `json:"bounds"`
	Center tpRect `json:"center"`
}

type tpSlice struct {
	Name  string       `json:"name"`
	Color string       `json:"color"`
	Keys  []tpSliceKey `json:"keys"`
}

type tpAtlas struct {
	Frames []tpFrame `json:"frames"`
	Meta   struct {
		App     string    `json:"app"`
		Version string    `json:"version"`
		Image   string    `json:"image"`
		Format  string    `json:"format"`
		Size    tpRect    `json:"size"`
		Scale   string    `json:"scale"`
		Style   string    `json:"style"`
		Colors  Colors    `json:"colors"`
		Sprites []Sprite  `json:"sprites"`
		Slices  []tpSlice `json:"slices"`
	} `json:"meta"`
}

// AtlasJSON writes the atlas metadata of a, whose image is imageFile: the TexturePacker frames, the nine-slice entries and, in meta.sprites, every sprite's description in units.
func (k *Kit) AtlasJSON(a *Atlas, imageFile string) ([]byte, error) {
	var doc tpAtlas
	for i, s := range k.Sprites {
		r := a.Frames[s.Name]
		f := tpFrame{Filename: s.Name, Frame: tpRect{r.X, r.Y, r.W, r.H}, SpriteSourceSize: tpRect{0, 0, r.W, r.H}}
		f.SourceSize.W, f.SourceSize.H = r.W, r.H
		f.Pivot.X, f.Pivot.Y = 0.5, 0.5
		doc.Frames = append(doc.Frames, f)
		if s.Icon {
			continue
		}
		bd := s.scaledBorder(a.Scale)
		doc.Meta.Slices = append(doc.Meta.Slices, tpSlice{Name: s.Name, Color: "#0000ffff", Keys: []tpSliceKey{{
			Frame:  i,
			Bounds: tpRect{0, 0, r.W, r.H},
			Center: tpRect{bd[0], bd[1], r.W - bd[0] - bd[2], r.H - bd[1] - bd[3]},
		}}})
	}
	doc.Meta.App = "kiln uikit"
	doc.Meta.Version = "1"
	doc.Meta.Image = imageFile
	doc.Meta.Format = "RGBA8888"
	doc.Meta.Size = tpRect{W: a.Image.Bounds().Dx(), H: a.Image.Bounds().Dy()}
	doc.Meta.Scale = strconv.Itoa(a.Scale)
	doc.Meta.Style = k.Style
	doc.Meta.Colors = k.Colors
	doc.Meta.Sprites = k.Sprites
	return encodeJSON(doc)
}

func (s Sprite) scaledBorder(scale int) [4]int {
	return [4]int{s.Border[0] * scale, s.Border[1] * scale, s.Border[2] * scale, s.Border[3] * scale}
}

// Files returns every file of the kit named name: each scale's atlas PNG and JSON, the preview and the files of engines. nsgoPrefix is the slash-separated path from the NSGo Game project's root to the output directory, which theme image paths start with. unityGUID gives the asset GUID of an atlas image, named relative to the output directory, from its bytes.
func (k *Kit) Files(name string, engines []string, nsgoPrefix string, unityGUID func(file string, data []byte) (string, error)) ([]File, error) {
	var out []File
	for i := range k.Atlases {
		a := &k.Atlases[i]
		stem := Stem(name, a.Scale)
		img, err := encodePNG(a.Image)
		if err != nil {
			return nil, err
		}
		meta, err := k.AtlasJSON(a, stem+".png")
		if err != nil {
			return nil, err
		}
		out = append(out, File{Name: stem + ".png", Data: img}, File{Name: stem + ".json", Data: meta})
		if slices.Contains(engines, "unity") {
			guid, err := unityGUID(stem+".png", img)
			if err != nil {
				return nil, err
			}
			out = append(out, File{Name: stem + ".png.meta", Data: k.UnityMeta(a, guid)})
		}
		if slices.Contains(engines, "godot") {
			out = append(out, File{Name: stem + ".theme.tres", Data: k.godotTheme(a, stem+".png")})
		}
	}
	preview, err := encodePNG(k.Preview())
	if err != nil {
		return nil, err
	}
	out = append(out, File{Name: name + "-preview.png", Data: preview})
	if slices.Contains(engines, "unreal") {
		files, err := k.unrealFiles(name)
		if err != nil {
			return nil, err
		}
		out = append(out, files...)
	}
	if slices.Contains(engines, "nsgo") {
		files, err := k.nsgoFiles(name, nsgoPrefix)
		if err != nil {
			return nil, err
		}
		out = append(out, files...)
	}
	return out, nil
}

// ---- Godot ----
//
// A Theme resource of StyleBoxTexture boxes, one per 9-slice sprite, cut from the atlas by region_rect, with texture_margin_* the 9-slice borders, expand_margin_* the shadow and focus ring room past the control's rectangle and content_margin_* the text padding; icons are AtlasTextures. Property names are verified in Godot 4.3's scene/resources/style_box_texture.cpp and style_box.cpp, and the theme item names in scene/theme/default_theme.cpp. The texture path is relative to the .tres, which Godot resolves against the file's directory (ResourceLoaderText::_parse_ext_resource in scene/resources/resource_format_text.cpp). Godot's CheckBox and CheckButton icons and HSlider's grabber have no hover or pressed variants, and LineEdit no hover style, so those sprites are left to Unity and NSGo Game.

type godotItem struct {
	class, kind, item, sprite string
}

// godotItems maps theme items to sprites; items whose sprite the kit lacks are left out.
var godotItems = []godotItem{
	{"Button", "styles", "normal", "button_normal"},
	{"Button", "styles", "hover", "button_hover"},
	{"Button", "styles", "pressed", "button_pressed"},
	{"Button", "styles", "disabled", "button_disabled"},
	{"Button", "styles", "focus", "button_focusring"},
	{"Panel", "styles", "panel", "panel_normal"},
	{"PanelContainer", "styles", "panel", "panel_normal"},
	{"TabContainer", "styles", "panel", "panel_normal"},
	{"HSlider", "styles", "slider", "slider_track_normal"},
	{"HSlider", "styles", "grabber_area", "slider_fill_normal"},
	{"HSlider", "styles", "grabber_area_highlight", "slider_fill_normal"},
	{"HSlider", "icons", "grabber", "slider_thumb_normal"},
	{"HSlider", "icons", "grabber_highlight", "slider_thumb_hover"},
	{"HSlider", "icons", "grabber_disabled", "slider_thumb_disabled"},
	{"VSlider", "styles", "slider", "slider_track_normal"},
	{"VSlider", "styles", "grabber_area", "slider_fill_normal"},
	{"VSlider", "styles", "grabber_area_highlight", "slider_fill_normal"},
	{"VSlider", "icons", "grabber", "slider_thumb_normal"},
	{"VSlider", "icons", "grabber_highlight", "slider_thumb_hover"},
	{"VSlider", "icons", "grabber_disabled", "slider_thumb_disabled"},
	{"CheckBox", "icons", "unchecked", "checkbox_off_normal"},
	{"CheckBox", "icons", "checked", "checkbox_on_normal"},
	{"CheckBox", "icons", "unchecked_disabled", "checkbox_off_disabled"},
	{"CheckBox", "icons", "checked_disabled", "checkbox_on_disabled"},
	{"CheckButton", "icons", "unchecked", "toggle_off_normal"},
	{"CheckButton", "icons", "checked", "toggle_on_normal"},
	{"CheckButton", "icons", "unchecked_disabled", "toggle_off_disabled"},
	{"CheckButton", "icons", "checked_disabled", "toggle_on_disabled"},
	{"ProgressBar", "styles", "background", "progress_bg_normal"},
	{"ProgressBar", "styles", "fill", "progress_fill_normal"},
	{"HScrollBar", "styles", "scroll", "scrollbar_track_normal"},
	{"HScrollBar", "styles", "grabber", "scrollbar_thumb_normal"},
	{"HScrollBar", "styles", "grabber_highlight", "scrollbar_thumb_hover"},
	{"HScrollBar", "styles", "grabber_pressed", "scrollbar_thumb_pressed"},
	{"VScrollBar", "styles", "scroll", "scrollbar_track_normal"},
	{"VScrollBar", "styles", "grabber", "scrollbar_thumb_normal"},
	{"VScrollBar", "styles", "grabber_highlight", "scrollbar_thumb_hover"},
	{"VScrollBar", "styles", "grabber_pressed", "scrollbar_thumb_pressed"},
	{"TabBar", "styles", "tab_unselected", "tab_normal"},
	{"TabBar", "styles", "tab_hovered", "tab_hover"},
	{"TabBar", "styles", "tab_selected", "tab_pressed"},
	{"TabBar", "styles", "tab_disabled", "tab_disabled"},
	{"TabBar", "styles", "tab_focus", "tab_focusring"},
	{"TabContainer", "styles", "tab_unselected", "tab_normal"},
	{"TabContainer", "styles", "tab_hovered", "tab_hover"},
	{"TabContainer", "styles", "tab_selected", "tab_pressed"},
	{"TabContainer", "styles", "tab_disabled", "tab_disabled"},
	{"TabContainer", "styles", "tab_focus", "tab_focusring"},
	{"TooltipPanel", "styles", "panel", "tooltip_normal"},
	{"LineEdit", "styles", "normal", "textfield_normal"},
	{"LineEdit", "styles", "focus", "textfield_focusring"},
	{"LineEdit", "styles", "read_only", "textfield_disabled"},
	{"TextEdit", "styles", "normal", "textfield_normal"},
	{"TextEdit", "styles", "focus", "textfield_focusring"},
	{"TextEdit", "styles", "read_only", "textfield_disabled"},
}

// godotColors maps font colour items to the sprite whose text colour they take.
var godotColors = []godotItem{
	{"Button", "colors", "font_color", "button_normal"},
	{"Button", "colors", "font_hover_color", "button_hover"},
	{"Button", "colors", "font_focus_color", "button_normal"},
	{"Button", "colors", "font_pressed_color", "button_pressed"},
	{"Button", "colors", "font_hover_pressed_color", "button_pressed"},
	{"Button", "colors", "font_disabled_color", "button_disabled"},
	{"Label", "colors", "font_color", "panel_normal"},
	{"CheckBox", "colors", "font_color", "panel_normal"},
	{"CheckButton", "colors", "font_color", "panel_normal"},
	{"ProgressBar", "colors", "font_color", "progress_bg_normal"},
	{"TabBar", "colors", "font_unselected_color", "tab_normal"},
	{"TabBar", "colors", "font_hovered_color", "tab_hover"},
	{"TabBar", "colors", "font_selected_color", "tab_pressed"},
	{"TabBar", "colors", "font_disabled_color", "tab_disabled"},
	{"TabContainer", "colors", "font_unselected_color", "tab_normal"},
	{"TabContainer", "colors", "font_hovered_color", "tab_hover"},
	{"TabContainer", "colors", "font_selected_color", "tab_pressed"},
	{"TabContainer", "colors", "font_disabled_color", "tab_disabled"},
	{"TooltipLabel", "colors", "font_color", "tooltip_normal"},
	{"LineEdit", "colors", "font_color", "textfield_normal"},
	{"LineEdit", "colors", "font_uneditable_color", "textfield_disabled"},
	{"TextEdit", "colors", "font_color", "textfield_normal"},
	{"TextEdit", "colors", "font_readonly_color", "textfield_disabled"},
}

func godotID(kind, sprite string) string { return kind + "_" + sprite }

func godotFloat(v float64) string {
	s := strconv.FormatFloat(v, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

func godotColor(hexStr string) string {
	c := parseHex(hexStr)
	r := func(v float64) string { return strconv.FormatFloat(math.Round(v*10000)/10000, 'f', -1, 64) }
	return fmt.Sprintf("Color(%s, %s, %s, %s)", r(c.r), r(c.g), r(c.b), r(c.a))
}

// parseHex reads a colour written by Hex.
func parseHex(s string) rgba {
	s = strings.TrimPrefix(s, "#")
	v, _ := strconv.ParseUint(s, 16, 32)
	if len(s) == 6 {
		v = v<<8 | 0xff
	}
	return rgba{float64(v>>24&0xff) / 255, float64(v>>16&0xff) / 255, float64(v>>8&0xff) / 255, float64(v&0xff) / 255}
}

func (k *Kit) godotTheme(a *Atlas, imageFile string) []byte {
	s := float64(a.Scale)
	used := map[string]bool{}
	var items []godotItem
	for _, it := range godotItems {
		if _, ok := k.Sprite(it.sprite); ok {
			items = append(items, it)
			used[it.sprite] = true
		}
	}
	var sub bytes.Buffer
	n := 0
	for _, sp := range k.Sprites {
		if !used[sp.Name] {
			continue
		}
		n++
		r := a.Frames[sp.Name]
		if sp.Icon {
			fmt.Fprintf(&sub, "[sub_resource type=\"AtlasTexture\" id=\"%s\"]\natlas = ExtResource(\"1_atlas\")\nregion = Rect2(%d, %d, %d, %d)\n\n", godotID("AtlasTexture", sp.Name), r.X, r.Y, r.W, r.H)
			continue
		}
		fmt.Fprintf(&sub, "[sub_resource type=\"StyleBoxTexture\" id=\"%s\"]\n", godotID("StyleBoxTexture", sp.Name))
		content := sp.Content
		if sp.TextOffset != 0 {
			content[1] += sp.TextOffset
			content[3] -= sp.TextOffset
		}
		for i, side := range []string{"left", "top", "right", "bottom"} {
			fmt.Fprintf(&sub, "content_margin_%s = %s\n", side, godotFloat(max(content[i], 0)*s))
		}
		sub.WriteString("texture = ExtResource(\"1_atlas\")\n")
		bd := sp.scaledBorder(a.Scale)
		for i, side := range []string{"left", "top", "right", "bottom"} {
			fmt.Fprintf(&sub, "texture_margin_%s = %s\n", side, godotFloat(float64(bd[i])))
		}
		for i, side := range []string{"left", "top", "right", "bottom"} {
			if sp.Pad[i] != 0 {
				fmt.Fprintf(&sub, "expand_margin_%s = %s\n", side, godotFloat(sp.Pad[i]*s))
			}
		}
		fmt.Fprintf(&sub, "region_rect = Rect2(%d, %d, %d, %d)\n\n", r.X, r.Y, r.W, r.H)
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, "[gd_resource type=\"Theme\" load_steps=%d format=3]\n\n", n+2)
	fmt.Fprintf(&b, "[ext_resource type=\"Texture2D\" path=%q id=\"1_atlas\"]\n\n", imageFile)
	b.Write(sub.Bytes())
	b.WriteString("[resource]\n")
	for _, it := range godotColors {
		if sp, ok := k.Sprite(it.sprite); ok && sp.Text != "" {
			fmt.Fprintf(&b, "%s/%s/%s = %s\n", it.class, it.kind, it.item, godotColor(sp.Text))
		}
	}
	for _, it := range items {
		sp, _ := k.Sprite(it.sprite)
		kind := "StyleBoxTexture"
		if sp.Icon {
			kind = "AtlasTexture"
		}
		fmt.Fprintf(&b, "%s/%s/%s = SubResource(\"%s\")\n", it.class, it.kind, it.item, godotID(kind, it.sprite))
	}
	return b.Bytes()
}

// ---- Unity ----
//
// A TextureImporter .meta for each atlas that imports it as a Sprite (textureType 8) in Multiple mode (spriteMode 2), one spriteSheet entry per sprite: rect from the texture's bottom left, as Unity measures it, pivot at the centre, and border, the 9-slice insets in Vector4 order x left, y bottom, z right, w top (Sprite.border, https://docs.unity3d.com/ScriptReference/Sprite-border.html), which an Image of type Sliced stretches by. Pixels Per Unit is 100 times the scale, so a @2x atlas lays out at the 1x size. Mipmaps are off, wrapping clamps and the atlas is uncompressed, as UI wants. Field names follow the .meta files Unity writes (TextureImporter serializedVersion 12, SpriteMetaData serializedVersion 2); each sprite's internalID and spriteID are derived from its name, so reimporting keeps references, and nameFileIdTable maps names to internalIDs as Unity 2021 and later expect. The guid comes from the caller, which keeps that of an existing .meta.

// UnityMeta writes the .meta of a's atlas image, guid its asset GUID.
func (k *Kit) UnityMeta(a *Atlas, guid string) []byte {
	var b strings.Builder
	texW, texH := a.Image.Bounds().Dx(), a.Image.Bounds().Dy()
	size := 32
	for size < max(texW, texH) && size < 16384 {
		size *= 2
	}
	fmt.Fprintf(&b, "fileFormatVersion: 2\nguid: %s\nTextureImporter:\n  internalIDToNameTable: []\n  externalObjects: {}\n  serializedVersion: 12\n", guid)
	b.WriteString("  mipmaps:\n    mipMapMode: 0\n    enableMipMap: 0\n    sRGBTexture: 1\n    linearTexture: 0\n")
	b.WriteString("  isReadable: 0\n  grayScaleToAlpha: 0\n  generateCubemap: 6\n  textureFormat: 1\n")
	fmt.Fprintf(&b, "  maxTextureSize: %d\n", size)
	b.WriteString("  textureSettings:\n    serializedVersion: 2\n    filterMode: 1\n    aniso: 1\n    mipBias: 0\n    wrapU: 1\n    wrapV: 1\n    wrapW: 1\n")
	b.WriteString("  nPOTScale: 0\n  lightmap: 0\n  compressionQuality: 50\n  spriteMode: 2\n  spriteExtrude: 1\n  spriteMeshType: 0\n  alignment: 0\n  spritePivot: {x: 0.5, y: 0.5}\n")
	fmt.Fprintf(&b, "  spritePixelsToUnits: %d\n", 100*a.Scale)
	b.WriteString("  spriteBorder: {x: 0, y: 0, z: 0, w: 0}\n  spriteGenerateFallbackPhysicsShape: 0\n  alphaUsage: 1\n  alphaIsTransparency: 1\n  spriteTessellationDetail: -1\n  textureType: 8\n  textureShape: 1\n")
	b.WriteString("  platformSettings:\n")
	fmt.Fprintf(&b, "  - serializedVersion: 3\n    buildTarget: DefaultTexturePlatform\n    maxTextureSize: %d\n    resizeAlgorithm: 0\n    textureFormat: -1\n    textureCompression: 0\n    compressionQuality: 50\n    crunchedCompression: 0\n    allowsAlphaSplitting: 0\n    overridden: 0\n", size)
	b.WriteString("  spriteSheet:\n    serializedVersion: 2\n    sprites:\n")
	ids := make([]int64, len(k.Sprites))
	for i, s := range k.Sprites {
		r := a.Frames[s.Name]
		ids[i] = unityInternalID(s.Name)
		bd := s.scaledBorder(a.Scale)
		fmt.Fprintf(&b, "    - serializedVersion: 2\n      name: %s\n      rect:\n        serializedVersion: 2\n        x: %d\n        y: %d\n        width: %d\n        height: %d\n", s.Name, r.X, texH-r.Y-r.H, r.W, r.H)
		fmt.Fprintf(&b, "      alignment: 0\n      pivot: {x: 0.5, y: 0.5}\n      border: {x: %d, y: %d, z: %d, w: %d}\n", bd[0], bd[3], bd[2], bd[1])
		fmt.Fprintf(&b, "      outline: []\n      physicsShape: []\n      tessellationDetail: 0\n      bones: []\n      spriteID: %s\n      internalID: %d\n      vertices: []\n      indices: \n      edges: []\n      weights: []\n", unitySpriteID(s.Name), ids[i])
	}
	b.WriteString("    outline: []\n    physicsShape: []\n    bones: []\n    spriteID: \n    internalID: 0\n    vertices: []\n    indices: \n    edges: []\n    weights: []\n    secondaryTextures: []\n    nameFileIdTable:\n")
	for i, s := range k.Sprites {
		fmt.Fprintf(&b, "      %s: %d\n", s.Name, ids[i])
	}
	b.WriteString("  spritePackingTag: \n  pSDRemoveMatte: 0\n  userData: \n  assetBundleName: \n  assetBundleVariant: \n")
	return []byte(b.String())
}

// unityInternalID is a positive 63-bit id from a sprite's name, which stays the same across reimports.
func unityInternalID(name string) int64 {
	sum := md5.Sum([]byte("kiln-uikit-sprite\x00" + name))
	return int64(binary.BigEndian.Uint64(sum[:8])>>1) | 1
}

func unitySpriteID(name string) string {
	sum := md5.Sum([]byte("kiln-uikit-spriteid\x00" + name))
	return hex.EncodeToString(sum[:])
}

// ---- Unreal ----
//
// Slate draws a brush from a whole texture, so every sprite is written as its own PNG under unreal/, at the kit's largest scale. The brush JSON gives each one's image size in Slate units (its 1x size, so larger scales stay sharp on high-DPI screens) and its margin, the 9-slice insets as fractions of the image in FMargin order left, top, right, bottom, which Slate's Box draw type stretches by. The editor script imports the PNGs as UI textures and creates or updates a SlateBrushAsset per sprite through unreal.AssetImportTask, AssetTools.import_asset_tasks and create_asset with SlateBrushAssetFactory, setting SlateBrush's resource_object, image_size, draw_as (SlateBrushDrawType BOX or IMAGE) and margin (unreal.Margin), and the textures' compression_settings TC_EDITOR_ICON (UserInterface2D), lod_group TEXTUREGROUP_UI and mip_gen_settings TMGS_NO_MIPMAPS, names taken from the Unreal 5.4 Python API reference; it has not been run in an editor.

type slateBrush struct {
	Name      string     `json:"name"`
	Texture   string     `json:"texture"`
	ImageSize [2]int     `json:"imageSize"`
	Margin    [4]float64 `json:"margin"`
	DrawAs    string     `json:"drawAs"`
}

type slateDoc struct {
	Style   string       `json:"style"`
	Scale   int          `json:"scale"`
	Brushes []slateBrush `json:"brushes"`
}

func (k *Kit) unrealFiles(name string) ([]File, error) {
	a := &k.Atlases[len(k.Atlases)-1]
	doc := slateDoc{Style: k.Style, Scale: a.Scale}
	var out []File
	var rows strings.Builder
	for _, s := range k.Sprites {
		data, err := encodePNG(a.Sprites[s.Name])
		if err != nil {
			return nil, err
		}
		file := "unreal/" + s.Name + ".png"
		out = append(out, File{Name: file, Data: data})
		br := slateBrush{Name: s.Name, Texture: file, ImageSize: [2]int{s.Width, s.Height}, DrawAs: "Box"}
		if s.Icon {
			br.DrawAs = "Image"
		} else {
			br.Margin = [4]float64{frac(s.Border[0], s.Width), frac(s.Border[1], s.Height), frac(s.Border[2], s.Width), frac(s.Border[3], s.Height)}
		}
		doc.Brushes = append(doc.Brushes, br)
		fmt.Fprintf(&rows, "    (%q, %q, (%d, %d), (%s, %s, %s, %s), %s),\n", s.Name, file, s.Width, s.Height,
			pyFloat(br.Margin[0]), pyFloat(br.Margin[1]), pyFloat(br.Margin[2]), pyFloat(br.Margin[3]), map[bool]string{true: "False", false: "True"}[s.Icon])
	}
	data, err := encodeJSON(doc)
	if err != nil {
		return nil, err
	}
	out = append(out, File{Name: name + ".slate.json", Data: data})
	script := strings.NewReplacer("{{NAME}}", name, "{{ROWS}}", rows.String()).Replace(unrealScript)
	out = append(out, File{Name: name + "_slate.py", Data: []byte(script)})
	return out, nil
}

func frac(n, size int) float64 { return math.Round(float64(n)/float64(size)*1e6) / 1e6 }

func pyFloat(v float64) string {
	s := strconv.FormatFloat(v, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

const unrealScript = `# Slate brushes for the {{NAME}} UI kit, written by kiln uikit.
# Run in the Unreal Editor (Tools > Execute Python Script): it imports each PNG under unreal/ beside this script as a UI texture under ROOT/Textures and creates or updates a SlateBrushAsset SB_<sprite> under ROOT, a 9-slice box with its margin, or an image for icons. Widgets take the brushes through Set Brush from Asset or by copying their brush into a style.
import os

import unreal

ROOT = "/Game/UI/{{NAME}}"
HERE = os.path.dirname(os.path.abspath(__file__))

# name, file, image size in Slate units, margin (left, top, right, bottom) as fractions of the image, 9-slice box
BRUSHES = [
{{ROWS}}]


def import_textures():
    tasks = []
    for name, file, _, _, _ in BRUSHES:
        task = unreal.AssetImportTask()
        task.filename = os.path.join(HERE, file)
        task.destination_path = ROOT + "/Textures"
        task.destination_name = "T_" + name
        task.automated = True
        task.replace_existing = True
        task.save = True
        tasks.append(task)
    unreal.AssetToolsHelpers.get_asset_tools().import_asset_tasks(tasks)


def make_brushes():
    tools = unreal.AssetToolsHelpers.get_asset_tools()
    for name, _, size, margin, box in BRUSHES:
        texture = unreal.EditorAssetLibrary.load_asset(ROOT + "/Textures/T_" + name)
        if not isinstance(texture, unreal.Texture2D):
            unreal.log_error("kiln uikit: %s did not import" % name)
            continue
        texture.set_editor_property("compression_settings", unreal.TextureCompressionSettings.TC_EDITOR_ICON)
        texture.set_editor_property("lod_group", unreal.TextureGroup.TEXTUREGROUP_UI)
        texture.set_editor_property("mip_gen_settings", unreal.TextureMipGenSettings.TMGS_NO_MIPMAPS)
        unreal.EditorAssetLibrary.save_loaded_asset(texture)
        path = ROOT + "/SB_" + name
        if unreal.EditorAssetLibrary.does_asset_exist(path):
            asset = unreal.EditorAssetLibrary.load_asset(path)
        else:
            asset = tools.create_asset("SB_" + name, ROOT, unreal.SlateBrushAsset, unreal.SlateBrushAssetFactory())
        brush = unreal.SlateBrush()
        brush.set_editor_property("resource_object", texture)
        brush.set_editor_property("image_size", unreal.Vector2D(size[0], size[1]))
        brush.set_editor_property("draw_as", unreal.SlateBrushDrawType.BOX if box else unreal.SlateBrushDrawType.IMAGE)
        brush.set_editor_property("margin", unreal.Margin(*margin))
        asset.set_editor_property("brush", brush)
        unreal.EditorAssetLibrary.save_loaded_asset(asset)
    unreal.log("kiln uikit: %d brush(es) under %s" % (len(BRUSHES), ROOT))


import_textures()
make_brushes()
`

// ---- NSGo Game ----
//
// NSGo Game's theme (resource.Theme, gameui) names each image style box by the project-relative path of one image whose import sidecar gives its nine-slice insets (importsettings Image.NineSlice), and the game's atlas target packs those images. So every sprite is written as its own PNG under nsgo/ with a sidecar, at the kit's smallest scale, whose pixels the insets count, and <name>.theme.yaml styles the button, panel, text_field, progress_bar, slider, toggle and scrollbar types, with tab and tooltip variations of button and panel, a danger_bar variation of progress_bar and a switch variation of toggle. Sliders, toggles, progress fills and scrollbars take their sprites as theme parts: a slider's track, fill and thumb, a progress bar's fill, a scrollbar's track and thumb, and a toggle's off picture as its track and on picture as its check, which gameui draws over the track while checked. The toggle type takes the checkbox sprites and its switch variation the toggle sprites, whose pictures hold their knob, so the switch's knob part is an empty box.

func (k *Kit) nsgoFiles(name, prefix string) ([]File, error) {
	a := &k.Atlases[0]
	var out []File
	noMips := false
	for _, s := range k.Sprites {
		data, err := encodePNG(a.Sprites[s.Name])
		if err != nil {
			return nil, err
		}
		file := "nsgo/" + s.Name + ".png"
		img := &importsettings.Image{Filter: "linear", Mipmaps: &noMips}
		if !s.Icon {
			bd := s.scaledBorder(a.Scale)
			img.NineSlice = &importsettings.NineSlice{Left: bd[0], Top: bd[1], Right: bd[2], Bottom: bd[3]}
		}
		side, err := importsettings.Encode(&importsettings.File{Version: importsettings.MinVersion, Image: img})
		if err != nil {
			return nil, fmt.Errorf("uikit: %s sidecar: %w", s.Name, err)
		}
		out = append(out, File{Name: file, Data: data}, File{Name: file + importsettings.Suffix, Data: side})
	}
	theme, err := k.nsgoTheme(name, prefix)
	if err != nil {
		return nil, err
	}
	return append(out, File{Name: name + ".theme.yaml", Data: theme}), nil
}

// noKnob names the empty style box of the switch variation's knob, which the toggle sprites draw themselves.
const noKnob = "switch_knob_none"

func (k *Kit) nsgoTheme(name, prefix string) ([]byte, error) {
	c := k.c
	t := &resource.Theme{Header: resource.NewHeader(resource.KindTheme), Name: name, StyleBoxes: map[string]resource.StyleBox{}}
	t.Colors = resource.ThemeColors{
		PanelBackground: c.surface.Hex(),
		PanelBorder:     c.trim.Hex(),
		Background:      c.field.Hex(),
		Hover:           c.state(c.field, "hover").Hex(),
		Active:          c.state(c.field, "pressed").Hex(),
		FocusedBorder:   c.accent.Hex(),
		Disabled:        c.disabled(c.field).Hex(),
		Border:          c.trim.Hex(),
		Text:            c.text.Hex(),
		DisabledText:    c.stateText(c.text, "disabled").Hex(),
		MutedText:       c.text.mix(c.surface, 0.35).Hex(),
		Accent:          c.accent.Hex(),
		AccentHover:     c.state(c.accent, "hover").Hex(),
		AccentActive:    c.state(c.accent, "pressed").Hex(),
		Track:           c.field.Hex(),
	}
	box := func(sprite string) string {
		if _, ok := k.Sprite(sprite); !ok {
			return ""
		}
		t.StyleBoxes[sprite] = resource.StyleBox{Kind: "image", Image: path.Join(prefix, "nsgo", sprite+".png")}
		return sprite
	}
	state := func(sprite string, withText bool) *resource.ThemeStateStyle {
		s, ok := k.Sprite(sprite)
		if !ok {
			return nil
		}
		st := &resource.ThemeStateStyle{Box: box(sprite)}
		if withText && s.Text != "" {
			st.TextColor = s.Text
		}
		if withText && s.TextOffset != 0 {
			st.Offset = &resource.TextOffset{Y: float32(s.TextOffset)}
		}
		return st
	}
	styled := func(w string) resource.WidgetStyle {
		return resource.WidgetStyle{
			Normal:   state(w+"_normal", true),
			Hover:    state(w+"_hover", true),
			Pressed:  state(w+"_pressed", true),
			Disabled: state(w+"_disabled", true),
			Focus:    state(w+"_"+ringPart, false),
		}
	}
	t.Types = map[string]resource.WidgetStyle{"label": {Normal: &resource.ThemeStateStyle{TextColor: c.text.Hex()}}}
	if st := styled("button"); st.Normal != nil {
		t.Types["button"] = st
	}
	if st := styled("textfield"); st.Normal != nil {
		t.Types["text_field"] = st
	}
	if st := state("panel_normal", true); st != nil {
		t.Types["panel"] = resource.WidgetStyle{Normal: st}
	}
	parts := func(named map[string]string) map[string]resource.ThemePartStyle {
		out := map[string]resource.ThemePartStyle{}
		for part, sprite := range named {
			p := resource.ThemePartStyle{Normal: box(sprite + "_normal"), Hover: box(sprite + "_hover"), Pressed: box(sprite + "_pressed"), Disabled: box(sprite + "_disabled")}
			if p != (resource.ThemePartStyle{}) {
				out[part] = p
			}
		}
		if len(out) == 0 {
			return nil
		}
		return out
	}
	if st := state("progress_bg_normal", true); st != nil {
		t.Types["progress_bar"] = resource.WidgetStyle{Normal: st, Parts: parts(map[string]string{"fill": "progress_fill"})}
	}
	if p := parts(map[string]string{"track": "slider_track", "fill": "slider_fill", "thumb": "slider_thumb"}); p != nil {
		t.Types["slider"] = resource.WidgetStyle{Parts: p}
	}
	if p := parts(map[string]string{"track": "scrollbar_track", "thumb": "scrollbar_thumb"}); p != nil {
		t.Types["scrollbar"] = resource.WidgetStyle{Parts: p}
	}
	if p := parts(map[string]string{"track": "checkbox_off", "check": "checkbox_on"}); p != nil {
		t.Types["toggle"] = resource.WidgetStyle{Parts: p}
	}
	t.Variations = map[string]resource.ThemeVariation{}
	if st := styled("tab"); st.Normal != nil && t.Types["button"].Normal != nil {
		t.Variations["tab"] = resource.ThemeVariation{Base: "button", WidgetStyle: st}
	}
	if st := state("tooltip_normal", true); st != nil && t.Types["panel"].Normal != nil {
		t.Variations["tooltip"] = resource.ThemeVariation{Base: "panel", WidgetStyle: resource.WidgetStyle{Normal: st}}
	}
	if p := parts(map[string]string{"fill": "progress_fill_danger"}); p != nil && t.Types["progress_bar"].Normal != nil {
		t.Variations["danger_bar"] = resource.ThemeVariation{Base: "progress_bar", WidgetStyle: resource.WidgetStyle{Parts: p}}
	}
	if p := parts(map[string]string{"track": "toggle_off", "check": "toggle_on"}); p != nil && t.Types["toggle"].Parts != nil {
		t.StyleBoxes[noKnob] = resource.StyleBox{Kind: "flat"}
		p["knob"] = resource.ThemePartStyle{Normal: noKnob}
		t.Variations["switch"] = resource.ThemeVariation{Base: "toggle", WidgetStyle: resource.WidgetStyle{Parts: p}}
	}
	if len(t.Variations) == 0 {
		t.Variations = nil
	}
	return resource.Encode(t)
}

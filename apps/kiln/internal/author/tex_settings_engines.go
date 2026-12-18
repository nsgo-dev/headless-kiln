package author

import (
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// ---- Unity ----
//
// Field names are the serialized names of TextureImporter's properties (m_sRGBTexture, m_EnableMipMap, m_TextureType, m_AlphaUsage, m_AlphaIsTransparency, m_PlatformSettings and, per platform, m_BuildTarget, m_MaxTextureSize, m_TextureFormat, m_TextureCompression, m_Overridden), verified in UnityCsReference's Editor/Mono/ImportSettings/TextureImporterInspector.cs and TextureImportPlatformSettings.cs. The enum values are verified there too: TextureImporterType (Default 0, NormalMap 1) and TextureImporterFormat (Automatic -1, RGBA32 4, DXT1 10, DXT5 12, BC7 25, BC5 27, ETC2_RGB4 45, ETC2_RGBA8 47, ASTC_4x4 48) in Editor/Mono/AssetPipeline/TextureImporterEnums.cs, and the build target names Standalone, Android and iPhone in Editor/Mono/BuildPipeline/NamedBuildTarget.cs, with DefaultTexturePlatform in TextureImporterInspector.cs. The nesting (enableMipMap and sRGBTexture under mipmaps, platformSettings as a list) follows .meta files Unity writes; the serializedVersion numbers 12 and 3 are inferred from recent editors, which fill in fields left out with their defaults. See https://docs.unity3d.com/ScriptReference/TextureImporter.html and https://docs.unity3d.com/ScriptReference/TextureImporterFormat.html.

var unityTexFormats = map[string]struct {
	value int
	name  string
}{
	"rgba8":     {4, "RGBA32"},
	"bc1":       {10, "DXT1"},
	"bc3":       {12, "DXT5"},
	"bc7":       {25, "BC7"},
	"etc2":      {45, "ETC2_RGB4"},
	"etc2-rgba": {47, "ETC2_RGBA8"},
	"astc4x4":   {48, "ASTC_4x4"},
}

// unityTexPlatforms are the Unity build targets of each target group.
var unityTexPlatforms = map[string][]string{
	"desktop": {"Standalone"},
	"mobile":  {"Android", "iPhone"},
}

// unityTexFormat is the TextureImporterFormat for an NSGo Game format: a normal map that asks for a BC format gets BC5, Unity's two-channel normal format, and UASTC, which Unity cannot import, is Automatic.
func unityTexFormat(role, format string) (int, string) {
	if role == TexRoleNormal && (format == "bc1" || format == "bc3" || format == "bc7") {
		return 27, "BC5"
	}
	if f, ok := unityTexFormats[format]; ok {
		return f.value, f.name
	}
	return -1, "Automatic"
}

// unityTexSize rounds a target size to the power of two from 32 to 16384 the importer accepts, at most n; 0 takes the smallest that holds the whole image.
func unityTexSize(n, w, h int) int {
	size := 32
	if n == 0 {
		for size < max(w, h) && size < 16384 {
			size *= 2
		}
		return size
	}
	for size*2 <= n && size < 16384 {
		size *= 2
	}
	return size
}

var unityGUID = regexp.MustCompile(`(?m)^guid:\s*([0-9a-fA-F]{32})\s*$`)

// unityTexMeta writes the .meta of a texture. It keeps the guid of an existing .meta, which references to the texture go by; a new one is derived from the file's name and bytes so the output is deterministic.
func unityTexMeta(metaPath string, t TexSettingsTexture, targets []TexTarget) ([]byte, error) {
	guid := ""
	old, err := os.ReadFile(metaPath)
	switch {
	case err == nil:
		if m := unityGUID.FindSubmatch(old); m != nil {
			guid = strings.ToLower(string(m[1]))
		}
	case !errors.Is(err, fs.ErrNotExist):
		return nil, err
	}
	if guid == "" {
		src, err := os.ReadFile(t.File)
		if err != nil {
			return nil, err
		}
		sum := md5.Sum(append([]byte(filepath.Base(t.File)+"\x00"), src...))
		guid = hex.EncodeToString(sum[:])
	}
	textureType := 0
	if t.Role == TexRoleNormal {
		textureType = 1
	}
	alphaUsage := 0
	if t.Alpha {
		alphaUsage = 1
	}
	defaultSize := 32
	for _, s := range t.Targets {
		defaultSize = max(defaultSize, unityTexSize(s.MaxSize, t.Width, t.Height))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "fileFormatVersion: 2\nguid: %s\nTextureImporter:\n  serializedVersion: 12\n", guid)
	fmt.Fprintf(&b, "  mipmaps:\n    enableMipMap: 1\n    sRGBTexture: %d\n", unityBool(t.SRGB))
	fmt.Fprintf(&b, "  maxTextureSize: %d\n", defaultSize)
	fmt.Fprintf(&b, "  alphaUsage: %d\n  alphaIsTransparency: %d\n", alphaUsage, unityBool(t.Alpha))
	fmt.Fprintf(&b, "  textureType: %d\n  textureShape: 1\n", textureType)
	b.WriteString("  platformSettings:\n")
	unityPlatform(&b, "DefaultTexturePlatform", defaultSize, -1, false)
	for _, s := range t.Targets {
		format, _ := unityTexFormat(t.Role, s.Format)
		for _, p := range unityTexPlatforms[s.Name] {
			unityPlatform(&b, p, unityTexSize(s.MaxSize, t.Width, t.Height), format, true)
		}
	}
	return []byte(b.String()), nil
}

func unityPlatform(b *strings.Builder, target string, size, format int, overridden bool) {
	fmt.Fprintf(b, "  - serializedVersion: 3\n    buildTarget: %s\n    maxTextureSize: %d\n    textureFormat: %d\n    textureCompression: 1\n    overridden: %d\n", target, size, format, unityBool(overridden))
}

func unityBool(v bool) int {
	if v {
		return 1
	}
	return 0
}

// ---- Unreal ----
//
// The script sets unreal.Texture2D's editor properties compression_settings, srgb, lod_group, max_texture_size and mip_gen_settings, with members of TextureCompressionSettings (TC_DEFAULT, TC_NORMALMAP, TC_MASKS, TC_BC7), TextureGroup (TEXTUREGROUP_WORLD, TEXTUREGROUP_WORLD_NORMAL_MAP, TEXTUREGROUP_WORLD_SPECULAR) and TextureMipGenSettings (TMGS_FROM_TEXTURE_GROUP), and finds the textures with EditorAssetLibrary.list_assets, load_asset and save_loaded_asset; all verified against https://dev.epicgames.com/documentation/en-us/unreal-engine/python-api/class/Texture2D, .../class/TextureCompressionSettings, .../class/TextureGroup, .../class/TextureMipGenSettings and .../class/EditorAssetLibrary (5.4). Texture2D has no per-platform format or size besides downscale, which applies only to textures without mips: Unreal derives each platform's format from compression_settings, so a mobile size is left to device profiles and written as a comment.

// unrealTexCompression is the TextureCompressionSettings member for the texture: TC_NORMALMAP for normals (BC5 on desktop), TC_MASKS for linear data, and for color TC_BC7 when the desktop target asks for BC7, else TC_DEFAULT (BC1, or BC3 with alpha).
func unrealTexCompression(t TexSettingsTexture, targets []TexTarget) string {
	switch t.Role {
	case TexRoleNormal:
		return "TC_NORMALMAP"
	case TexRoleData:
		return "TC_MASKS"
	}
	for _, tg := range targets {
		if tg.Name == "desktop" && tg.Format == "bc7" {
			return "TC_BC7"
		}
	}
	return "TC_DEFAULT"
}

var unrealTexGroups = map[string]string{
	TexRoleColor:  "TEXTUREGROUP_WORLD",
	TexRoleNormal: "TEXTUREGROUP_WORLD_NORMAL_MAP",
	TexRoleData:   "TEXTUREGROUP_WORLD_SPECULAR",
}

// unrealTexScript writes an editor Python script that applies the settings to the imported textures of one model, matched by asset name.
func unrealTexScript(model string, texs []TexSettingsTexture, targets []TexTarget) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "# Texture import settings for %s, written by kiln texsettings.\n", filepath.Base(model))
	b.WriteString("# Run in the Unreal Editor (Tools > Execute Python Script) after importing the textures: it updates every Texture2D under ROOT whose asset name is listed.\n")
	b.WriteString("# Unreal derives each platform's compressed format from compression_settings; a smaller size on one platform belongs in that platform's device profile (TextureLODGroups).\n")
	b.WriteString("import unreal\n\nROOT = \"/Game\"\n\nTEXTURES = {\n")
	for _, t := range texs {
		size := 0
		for _, s := range t.Targets {
			if s.MaxSize == 0 {
				size = 0
				break
			}
			size = max(size, s.MaxSize)
		}
		for _, s := range t.Targets {
			if s.MaxSize != size {
				fmt.Fprintf(&b, "    # %s: %d px\n", s.Name, s.MaxSize)
			}
		}
		fmt.Fprintf(&b, "    %s: {\n", texJSONString(unrealTexName(t.File)))
		fmt.Fprintf(&b, "        \"compression_settings\": unreal.TextureCompressionSettings.%s,\n", unrealTexCompression(t, targets))
		fmt.Fprintf(&b, "        \"srgb\": %s,\n", map[bool]string{true: "True", false: "False"}[t.SRGB])
		fmt.Fprintf(&b, "        \"lod_group\": unreal.TextureGroup.%s,\n", unrealTexGroups[t.Role])
		fmt.Fprintf(&b, "        \"max_texture_size\": %d,\n", size)
		b.WriteString("        \"mip_gen_settings\": unreal.TextureMipGenSettings.TMGS_FROM_TEXTURE_GROUP,\n    },\n")
	}
	b.WriteString("}\n")
	var composites []TexSettingsTexture
	for _, t := range texs {
		if t.SpecularAANormal != "" && t.specAANormalSize[0] >= t.Width && t.specAANormalSize[1] >= t.Height {
			composites = append(composites, t)
		}
	}
	if len(composites) > 0 {
		b.WriteString("\n# Roughness textures whose mips fold in the variance of a normal map (specular anti-aliasing), by asset name: CompositeTexture is the normal map and CompositeTextureMode writes into green, glTF's roughness channel.\nCOMPOSITES = {\n")
		for _, t := range composites {
			fmt.Fprintf(&b, "    %s: %s,\n", texJSONString(unrealTexName(t.File)), texJSONString(unrealTexName(t.SpecularAANormal)))
		}
		b.WriteString("}\n")
	}
	b.WriteString(`

def apply(root=ROOT):
    changed = 0
    for path in unreal.EditorAssetLibrary.list_assets(root, recursive=True):
        props = TEXTURES.get(path.rsplit("/", 1)[-1].split(".")[0])
        if props is None:
            continue
        asset = unreal.EditorAssetLibrary.load_asset(path)
        if not isinstance(asset, unreal.Texture2D):
            continue
        for key, value in props.items():
            asset.set_editor_property(key, value)
        unreal.EditorAssetLibrary.save_loaded_asset(asset)
        changed += 1
    unreal.log("kiln texsettings: updated %d texture(s)" % changed)


apply()
`)
	if len(composites) > 0 {
		b.WriteString(`

def apply_composites(root=ROOT):
    paths = {p.rsplit("/", 1)[-1].split(".")[0]: p for p in unreal.EditorAssetLibrary.list_assets(root, recursive=True)}
    changed = 0
    for name, normal in COMPOSITES.items():
        if name not in paths or normal not in paths:
            unreal.log_warning("kiln texsettings: %s or %s is not under %s" % (name, normal, root))
            continue
        asset = unreal.EditorAssetLibrary.load_asset(paths[name])
        normal_asset = unreal.EditorAssetLibrary.load_asset(paths[normal])
        if not isinstance(asset, unreal.Texture2D) or not isinstance(normal_asset, unreal.Texture2D):
            continue
        asset.set_editor_property("composite_texture", normal_asset)
        asset.set_editor_property("composite_texture_mode", unreal.CompositeTextureMode.CTM_NORMAL_ROUGHNESS_TO_GREEN)
        asset.set_editor_property("composite_power", 1.0)
        unreal.EditorAssetLibrary.save_loaded_asset(asset)
        changed += 1
    unreal.log("kiln texsettings: set the composite texture of %d roughness texture(s)" % changed)


apply_composites()
`)
	}
	return []byte(b.String())
}

// unrealTexName is the asset name the texsettings script matches a texture file by.
func unrealTexName(file string) string {
	return strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
}

// ---- Godot ----
//
// Option names, their enum orders and the importer and resource names are verified in Godot 4.3's editor/import/resource_importer_texture.cpp: compress/mode (Lossless, Lossy, VRAM Compressed, VRAM Uncompressed, Basis Universal), compress/high_quality (BPTC on desktop, ASTC on mobile, else S3TC and ETC2), compress/normal_map (Detect, Enable, Disabled; Enable forces RGTC), compress/channel_pack (sRGB Friendly, Optimized), mipmaps/generate, process/size_limit and detect_3d/compress_to (Disabled first), importer "texture" and type "CompressedTexture2D"; see https://docs.godotengine.org/en/stable/tutorials/assets_pipeline/importing_images.html. Godot has no sRGB import flag (materials mark color samplers source_color) and no per-platform size, and that it reimports a .import without uid, path and deps sections from its params is inferred from how the editor treats a missing import record.

// godotHighQuality reports whether to set compress/high_quality: when the desktop target, or with none the mobile one, asks for BC7, ASTC or UASTC.
func godotHighQuality(targets []TexTarget) bool {
	for _, tg := range targets {
		if tg.Name == "desktop" {
			return tg.Format == "bc7"
		}
	}
	return targets[0].Format == "astc4x4" || targets[0].Format == "uastc"
}

// godotTexFormat names the format Godot compresses the texture to on a target.
func godotTexFormat(role, target string, hq bool) string {
	switch {
	case role == TexRoleNormal && target == "desktop":
		return "RGTC"
	case target == "desktop" && hq:
		return "BPTC"
	case target == "desktop":
		return "S3TC"
	case hq:
		return "ASTC"
	default:
		return "ETC2"
	}
}

// godotTexImport writes a texture's .import file.
func godotTexImport(t TexSettingsTexture, targets []TexTarget) []byte {
	normal, pack := 2, 1
	if t.Role == TexRoleNormal {
		normal = 1
	}
	if t.SRGB {
		pack = 0
	}
	size := t.Targets[0].MaxSize
	var b strings.Builder
	b.WriteString("[remap]\n\nimporter=\"texture\"\ntype=\"CompressedTexture2D\"\n\n[params]\n\n")
	fmt.Fprintf(&b, "compress/mode=2\ncompress/high_quality=%t\ncompress/normal_map=%d\ncompress/channel_pack=%d\n", godotHighQuality(targets), normal, pack)
	fmt.Fprintf(&b, "mipmaps/generate=true\nprocess/size_limit=%d\ndetect_3d/compress_to=0\n", size)
	if t.SpecularAANormal != "" {
		if res, ok := godotResPath(t.SpecularAANormal); ok {
			// roughness/mode 3 is Green, glTF's roughness channel.
			fmt.Fprintf(&b, "roughness/mode=3\nroughness/src_normal=%s\n", texJSONString(res))
		}
	}
	return []byte(b.String())
}

// godotResPath is the res:// path of file in the Godot project whose project.godot is in a directory above it, which roughness/src_normal needs: the importer looks the normal map up with FileAccess::exists, which resolves a relative path against the editor's working directory rather than the texture.
func godotResPath(file string) (string, bool) {
	abs, err := filepath.Abs(file)
	if err != nil {
		return "", false
	}
	for dir := filepath.Dir(abs); ; dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, "project.godot")); err == nil {
			rel, err := filepath.Rel(dir, abs)
			if err != nil {
				return "", false
			}
			return "res://" + filepath.ToSlash(rel), true
		}
		if filepath.Dir(dir) == dir {
			return "", false
		}
	}
}

// texSpecularAANotes says, for -specular-aa, what the engine does natively and which pairs it could not express.
func texSpecularAANotes(engine string, texs []TexSettingsTexture) []string {
	var paired []TexSettingsTexture
	for _, t := range texs {
		if t.SpecularAANormal != "" {
			paired = append(paired, t)
		}
	}
	if len(paired) == 0 {
		return []string{"specular AA: no metallic-roughness texture has a normal map to pair"}
	}
	var notes []string
	switch engine {
	case TexEngineNSGo:
		notes = append(notes, "specular AA: NSGo Game's image import settings have no roughness-from-normal option; bake it with kiln texmip -roughness-from-normal or kiln export -texture-format ktx2 -specular-aa")
	case TexEngineUnity:
		notes = append(notes, "specular AA: Unity's TextureImporter cannot fold a normal map's variance into roughness mips; bake it with kiln texmip -roughness-from-normal, or use HDRP Lit's Geometric Specular AA, a per-material screen-space filter")
	case TexEngineUnreal:
		for _, t := range paired {
			if t.specAANormalSize[0] < t.Width || t.specAANormalSize[1] < t.Height {
				notes = append(notes, fmt.Sprintf("specular AA: %s is smaller than %s, and Unreal's composite texture needs a normal map at least as large, so it is left out", t.SpecularAANormal, t.File))
			}
		}
	case TexEngineGodot:
		for _, t := range paired {
			if _, ok := godotResPath(t.SpecularAANormal); !ok {
				notes = append(notes, fmt.Sprintf("specular AA: no project.godot above %s, so roughness/src_normal cannot name it and %s keeps roughness/mode Detect, which Godot switches on itself when a 3D material samples the texture with a normal map", t.SpecularAANormal, t.File))
			}
		}
	}
	return notes
}

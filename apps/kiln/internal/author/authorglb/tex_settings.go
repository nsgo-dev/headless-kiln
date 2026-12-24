package authorglb

import (
	"encoding/json"
	"fmt"
	"image"
	"io/fs"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/importsidecar"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/nsgo-game/pkg/importsettings"
	"github.com/nsgo-dev/nsgo-game/pkg/ktx2"
	"github.com/nsgo-dev/nsgo-game/pkg/project"
)

// Engines TexSettings writes import settings for.
const (
	TexEngineNSGo   = "nsgo"
	TexEngineUnity  = "unity"
	TexEngineUnreal = "unreal"
	TexEngineGodot  = "godot"
)

// TexEngines lists the engines TexSettings writes for.
var TexEngines = []string{TexEngineNSGo, TexEngineUnity, TexEngineUnreal, TexEngineGodot}

// Texture roles, from the material slots that sample a texture.
const (
	// TexRoleColor is base color, emissive and the *ColorTexture maps of material extensions: sRGB.
	TexRoleColor = "color"
	// TexRoleNormal is a tangent-space normal map: linear, in each engine's two-channel normal format where it has one.
	TexRoleNormal = "normal"
	// TexRoleData is any other map (ORM, metallic-roughness, occlusion, masks): linear.
	TexRoleData = "data"
)

// Target groups -targets names, and the NSGo Game export platforms each covers.
var texTargetPlatforms = map[string][]string{
	"desktop": {"linux", "macos", "windows"},
	"mobile":  {"android", "ios"},
}

// DefaultTexTargets is the -targets of TexSettings when none are given.
const DefaultTexTargets = "desktop=bc7,mobile=astc4x4"

// TexTarget is the compression one group of platforms asks for.
type TexTarget struct {
	// Name is desktop or mobile.
	Name string `json:"name"`
	// Format is an NSGo Game texture format (project.TextureFormats); TexSettings swaps in a format with alpha for textures that blend or mask by alpha.
	Format string `json:"format"`
	// MaxSize caps the longest side in pixels; 0 keeps the size.
	MaxSize int `json:"maxSize,omitempty"`
}

// ParseTexTargets parses name=format[:maxSize] pairs separated by commas, such as mobile=astc4x4:1024,desktop=bc7:2048, sorted by name.
func ParseTexTargets(s string) ([]TexTarget, error) {
	var out []TexTarget
	for part := range strings.SplitSeq(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		name, spec, ok := strings.Cut(part, "=")
		name = strings.ToLower(strings.TrimSpace(name))
		if !ok {
			return nil, fmt.Errorf("target %q: want name=format[:maxSize]", part)
		}
		if _, known := texTargetPlatforms[name]; !known {
			return nil, fmt.Errorf("target %q: name must be desktop or mobile", part)
		}
		if slices.ContainsFunc(out, func(t TexTarget) bool { return t.Name == name }) {
			return nil, fmt.Errorf("target %s given twice", name)
		}
		format, sizeStr, hasSize := strings.Cut(strings.TrimSpace(spec), ":")
		format = strings.ToLower(strings.TrimSpace(format))
		if !slices.Contains(project.TextureFormats, format) {
			return nil, fmt.Errorf("target %s: format %q must be one of %s", name, format, strings.Join(project.TextureFormats, ", "))
		}
		t := TexTarget{Name: name, Format: format}
		if hasSize {
			n, err := strconv.Atoi(strings.TrimSpace(sizeStr))
			if err != nil || n < 0 || n > importsettings.MaxImageSize {
				return nil, fmt.Errorf("target %s: maxSize %q must be a pixel count from 0 to %d", name, sizeStr, importsettings.MaxImageSize)
			}
			t.MaxSize = n
		}
		out = append(out, t)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no targets in %q", s)
	}
	slices.SortFunc(out, func(a, b TexTarget) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

// TexSettingsOptions configures TexSettings.
type TexSettingsOptions struct {
	// Engine is one of TexEngines; empty is nsgo.
	Engine string
	// Targets are the per-platform formats and sizes; empty is DefaultTexTargets.
	Targets []TexTarget
	// Preview encodes each texture in each target's format with NSGo Game's KTX2 encoder, decodes it back and records the PSNR.
	Preview bool
	// SpecularAA turns on each engine's import-time equivalent of kiln texmip -roughness-from-normal for every metallic-roughness texture with a normal map to pair (scene.GLBSpecularAAPairs), where the engine has one.
	SpecularAA bool
	// Array makes the paths PNG or JPEG sheets that each engine imports as a 2D texture array, instead of models.
	Array *TexArray
	// Role is the role of an array sheet: TexRoleColor when empty.
	Role string
	// NoMipmaps turns mipmap generation off; array sheets only.
	NoMipmaps bool
}

// TexArray is the grid of slices in a texture array sheet, cut row by row from the top left.
type TexArray struct {
	Columns int `json:"columns"`
	Rows    int `json:"rows"`
	// LayerFiles are the image of each slice in order, the source textures Unreal builds a Texture2DArray from; without them no Unreal script is written.
	LayerFiles []string `json:"layerFiles,omitempty"`
}

// TexSettingsReport is what TexSettings found and wrote.
type TexSettingsReport struct {
	Engine   string               `json:"engine"`
	Targets  []TexTarget          `json:"targets"`
	Models   []string             `json:"models"`
	Textures []TexSettingsTexture `json:"textures"`
	// Conflicts counts textures sampled in more than one role.
	Conflicts int               `json:"conflicts"`
	Skipped   []TexSettingsSkip `json:"skipped,omitempty"`
	// Written lists every file written, sorted.
	Written []string `json:"written"`
	// Notes are what the engine cannot express of the requested settings.
	Notes []string `json:"notes,omitempty"`
}

// TexSettingsTexture is one texture of a model and the settings chosen for it.
type TexSettingsTexture struct {
	Model  string `json:"model"`
	Image  int    `json:"image"`
	Name   string `json:"name,omitempty"`
	File   string `json:"file"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	// Slots are the material slots that sample the texture (scene.GLBImageUse).
	Slots []string `json:"slots,omitempty"`
	Role  string   `json:"role"`
	SRGB  bool     `json:"srgb"`
	// Alpha reports that a material blends or masks by the texture's alpha, so every target keeps an alpha channel.
	Alpha bool `json:"alpha"`
	// Conflict says which roles the slots disagree on; the settings follow the color role when one slot is color, as NSGo Game's model packer does, else the normal role.
	Conflict string             `json:"conflict,omitempty"`
	Targets  []TexTargetSetting `json:"targets"`
	// SpecularAANormal is the normal map file whose variance the engine is set to fold into this texture's roughness mips, with -specular-aa.
	SpecularAANormal string `json:"specularAANormal,omitempty"`
	specAANormalSize [2]int
	// Array is the slice grid when the texture is a texture array sheet.
	Array  *TexArray `json:"array,omitempty"`
	noMips bool
}

// TexTargetSetting is a texture's format and size on one target.
type TexTargetSetting struct {
	Name string `json:"name"`
	// Format is the NSGo Game format, which -preview encodes.
	Format string `json:"format"`
	// EngineFormat is the engine's own name for what it is set to, when the engine is not nsgo.
	EngineFormat string `json:"engineFormat,omitempty"`
	MaxSize      int    `json:"maxSize,omitempty"`
	// PSNR is the peak signal-to-noise ratio in dB of Format against the source at MaxSize, over RGB, and alpha when Alpha is set; 99.99 when lossless.
	PSNR *float64 `json:"psnr,omitempty"`
}

// TexSettingsSkip is an image TexSettings wrote nothing for.
type TexSettingsSkip struct {
	Model  string `json:"model"`
	Image  int    `json:"image"`
	Reason string `json:"reason"`
}

// TexSettings writes import settings for the textures of each binary glTF in paths (a directory stands for every .glb under it), with the color space, compression and mipmaps each texture's material slots call for. Embedded images are unpacked first to <stem>_textures, as glbtex does, since engines import textures as files.
func TexSettings(paths []string, opts TexSettingsOptions) (TexSettingsReport, error) {
	engine := opts.Engine
	if engine == "" {
		engine = TexEngineNSGo
	}
	if !slices.Contains(TexEngines, engine) {
		return TexSettingsReport{}, fmt.Errorf("texsettings: engine %q must be one of %s", engine, strings.Join(TexEngines, ", "))
	}
	targets := opts.Targets
	if len(targets) == 0 {
		var err error
		if targets, err = ParseTexTargets(DefaultTexTargets); err != nil {
			return TexSettingsReport{}, err
		}
	}
	if opts.Array != nil {
		return texArraySettings(paths, engine, targets, opts)
	}
	models, err := texSettingsModels(paths)
	if err != nil {
		return TexSettingsReport{}, err
	}
	rep := TexSettingsReport{Engine: engine, Targets: targets, Models: models, Textures: []TexSettingsTexture{}, Written: []string{}}
	var specAANotes []string
	for _, model := range models {
		texs, skips, aaNotes, err := texSettingsCollect(model, targets, engine, opts.SpecularAA)
		if err != nil {
			return rep, err
		}
		specAANotes = append(specAANotes, aaNotes...)
		rep.Skipped = append(rep.Skipped, skips...)
		if opts.Preview {
			for i := range texs {
				if err := texSettingsPreview(&texs[i]); err != nil {
					return rep, err
				}
			}
		}
		written, err := texSettingsWrite(engine, model, texs, targets)
		if err != nil {
			return rep, err
		}
		rep.Written = append(rep.Written, written...)
		rep.Textures = append(rep.Textures, texs...)
	}
	for _, t := range rep.Textures {
		if t.Conflict != "" {
			rep.Conflicts++
		}
	}
	slices.Sort(rep.Written)
	rep.Notes = append(texSettingsNotes(engine, rep.Textures, targets), specAANotes...)
	if opts.SpecularAA {
		rep.Notes = append(rep.Notes, texSpecularAANotes(engine, rep.Textures)...)
	}
	return rep, nil
}

// texSettingsModels expands directories to the .glb files under them, in lexical order.
func texSettingsModels(paths []string) ([]string, error) {
	var out []string
	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			if !strings.EqualFold(filepath.Ext(p), ".glb") {
				return nil, fmt.Errorf("texsettings: %s is not a .glb file", p)
			}
			out = append(out, p)
			continue
		}
		err = filepath.WalkDir(p, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() && strings.EqualFold(filepath.Ext(path), ".glb") {
				out = append(out, path)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("texsettings: no .glb files in %s", strings.Join(paths, ", "))
	}
	return out, nil
}

// texSettingsCollect finds the image files of the model and chooses each one's role and target settings. With specAA it pairs metallic-roughness textures with their normal maps and returns a note for each material it could not pair.
func texSettingsCollect(model string, targets []TexTarget, engine string, specAA bool) ([]TexSettingsTexture, []TexSettingsSkip, []string, error) {
	glb, err := os.ReadFile(model)
	if err != nil {
		return nil, nil, nil, err
	}
	c, err := GtexUnpackGLB(glb)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("texsettings: %s: %w", model, err)
	}
	images, err := GtexParseObjectArray(c.Doc, "images")
	if err != nil {
		return nil, nil, nil, fmt.Errorf("texsettings: %s: images: %w", model, err)
	}
	uses := scenecore4.GLBImageUses(c.Doc, len(images))
	files := make([]string, len(images))
	var skips []TexSettingsSkip
	embedded := false
	for i, im := range images {
		uri := RawString(im, "uri")
		switch {
		case uri == "" || strings.HasPrefix(uri, "data:"):
			embedded = true
		case strings.Contains(uri, "://") || strings.HasPrefix(uri, "/"):
			skips = append(skips, TexSettingsSkip{Model: model, Image: i, Reason: "the image is not a file beside the model"})
		default:
			if u, err := url.PathUnescape(uri); err == nil {
				uri = u
			}
			files[i] = filepath.Join(filepath.Dir(model), filepath.FromSlash(uri))
		}
	}
	if embedded {
		dir := strings.TrimSuffix(model, filepath.Ext(model)) + "_textures"
		manifest, err := UnpackGLBTextures(model, dir)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("texsettings: %w", err)
		}
		for _, e := range manifest.Textures {
			files[e.Index] = filepath.Join(dir, e.File)
		}
	}
	var out []TexSettingsTexture
	for i, file := range files {
		if file == "" {
			continue
		}
		f, err := os.Open(file)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("texsettings: %s image %d: %w", model, i, err)
		}
		cfg, format, err := image.DecodeConfig(f)
		f.Close()
		if err != nil {
			skips = append(skips, TexSettingsSkip{Model: model, Image: i, Reason: "the image is not PNG or JPEG"})
			continue
		}
		if format != "png" && format != "jpeg" {
			skips = append(skips, TexSettingsSkip{Model: model, Image: i, Reason: "the image is not PNG or JPEG"})
			continue
		}
		t := TexSettingsTexture{Model: model, Image: i, Name: RawString(images[i], "name"), File: file, Width: cfg.Width, Height: cfg.Height, Slots: uses[i].Slots, Alpha: uses[i].Alpha}
		t.Role, t.Conflict = TexRole(uses[i].Slots)
		t.SRGB = t.Role == TexRoleColor
		for _, tg := range targets {
			format := TexTargetFormat(tg.Format, t.Alpha)
			t.Targets = append(t.Targets, TexTargetSetting{Name: tg.Name, Format: format, EngineFormat: TexEngineFormat(engine, t, tg.Name, format, targets), MaxSize: tg.MaxSize})
		}
		out = append(out, t)
	}
	if !specAA {
		return out, skips, nil, nil
	}
	pairs, mats := scenecore6.GLBSpecularAAPairs(c.Doc, len(images))
	byImage := map[int]int{}
	for i, t := range out {
		byImage[t.Image] = i
	}
	var notes []string
	for _, m := range mats {
		reason := m.Reason
		if reason == "" {
			if _, ok := byImage[m.Normal]; !ok {
				reason = "its normal image is not a PNG or JPEG file"
			} else if _, ok := byImage[m.Roughness]; !ok {
				reason = "its metallic-roughness image is not a PNG or JPEG file"
			}
		}
		if reason != "" {
			name := fmt.Sprintf("material %d", m.Material)
			if m.Name != "" {
				name += " (" + m.Name + ")"
			}
			notes = append(notes, fmt.Sprintf("specular AA: %s %s skipped: %s", model, name, reason))
		}
	}
	for img, p := range pairs {
		ri, rok := byImage[img]
		ni, nok := byImage[p.Normal]
		if rok && nok {
			out[ri].SpecularAANormal = out[ni].File
			out[ri].specAANormalSize = [2]int{out[ni].Width, out[ni].Height}
		}
	}
	return out, skips, notes, nil
}

// texSlotRole is the role of one material slot named as in scene.GLBImageUse.Slots.
func texSlotRole(slot string) string {
	switch {
	case scenecore2.GLBColorSlot(slot):
		return TexRoleColor
	case slot == "normalTexture" || strings.HasSuffix(slot, "NormalTexture"):
		return TexRoleNormal
	default:
		return TexRoleData
	}
}

// texRole picks the role of a texture from its slots and describes any disagreement among them. A texture no slot samples is color, as scene.GLBImageSRGB treats it.
func TexRole(slots []string) (role, conflict string) {
	bySlot := map[string][]string{}
	for _, s := range slots {
		r := texSlotRole(s)
		bySlot[r] = append(bySlot[r], s)
	}
	switch {
	case len(bySlot[TexRoleColor]) > 0 || len(slots) == 0:
		role = TexRoleColor
	case len(bySlot[TexRoleNormal]) > 0:
		role = TexRoleNormal
	default:
		role = TexRoleData
	}
	if len(bySlot) > 1 {
		var parts []string
		for _, r := range []string{TexRoleColor, TexRoleNormal, TexRoleData} {
			if s := bySlot[r]; len(s) > 0 {
				parts = append(parts, fmt.Sprintf("%s (%s)", r, strings.Join(s, ", ")))
			}
		}
		conflict = "sampled as " + strings.Join(parts, " and ")
	}
	return role, conflict
}

// texTargetFormat swaps a format without alpha for its counterpart with alpha when the texture blends or masks by alpha.
func TexTargetFormat(format string, alpha bool) string {
	if alpha {
		switch format {
		case "bc1":
			return "bc3"
		case "etc2":
			return "etc2-rgba"
		}
	}
	return format
}

// texSettingsPreview encodes the texture in each target format and records the PSNR of the decoded result against the source scaled to the target size.
func texSettingsPreview(t *TexSettingsTexture) error {
	f, err := os.Open(t.File)
	if err != nil {
		return err
	}
	src, _, err := image.Decode(f)
	f.Close()
	if err != nil {
		return fmt.Errorf("texsettings: decode %s: %w", t.File, err)
	}
	for i := range t.Targets {
		tg := &t.Targets[i]
		img := src
		if w, h := src.Bounds().Dx(), src.Bounds().Dy(); tg.MaxSize > 0 && max(w, h) > tg.MaxSize {
			s := float64(tg.MaxSize) / float64(max(w, h))
			img = mediatexpack.ResizeBilinearNRGBA(src, max(1, int(math.Round(float64(w)*s))), max(1, int(math.Round(float64(h)*s))))
		}
		data, err := ktx2.Encode(img, ktx2.Options{Format: ktx2.Format(tg.Format), SRGB: t.SRGB})
		if err != nil {
			return fmt.Errorf("texsettings: preview %s as %s: %w", t.File, tg.Format, err)
		}
		back, err := ktx2.DecodeRGBA(data, 0)
		if err != nil {
			return fmt.Errorf("texsettings: preview %s as %s: %w", t.File, tg.Format, err)
		}
		opts := mediacore.DefaultTexDiffOptions()
		opts.CompareAlpha = t.Alpha
		_, d, err := mediacore.DiffTextureImages(img, back, opts)
		if err != nil {
			return fmt.Errorf("texsettings: preview %s as %s: %w", t.File, tg.Format, err)
		}
		psnr := d.PSNR
		tg.PSNR = &psnr
	}
	return nil
}

// texSettingsWrite writes the engine's settings files for the textures of one model and returns their paths.
func texSettingsWrite(engine, model string, texs []TexSettingsTexture, targets []TexTarget) ([]string, error) {
	var written []string
	if engine == TexEngineUnreal && len(texs) > 0 && texs[0].Array != nil {
		for _, t := range texs {
			if len(t.Array.LayerFiles) == 0 {
				continue
			}
			p := strings.TrimSuffix(t.File, filepath.Ext(t.File)) + "_texarray.py"
			if err := mediaexr.WriteFile(p, unrealTexArrayScript(t, targets)); err != nil {
				return nil, err
			}
			written = append(written, p)
		}
		return written, nil
	}
	if engine == TexEngineUnreal {
		if len(texs) == 0 {
			return nil, nil
		}
		p := strings.TrimSuffix(model, filepath.Ext(model)) + "_texsettings.py"
		if err := mediaexr.WriteFile(p, unrealTexScript(model, texs, targets)); err != nil {
			return nil, err
		}
		return []string{p}, nil
	}
	for _, t := range texs {
		var (
			p   string
			err error
		)
		switch engine {
		case TexEngineNSGo:
			p, err = importsidecar.Update(t.File, func(f *importsettings.File) { nsgoTexImage(f, t, targets) })
		case TexEngineUnity:
			p = t.File + ".meta"
			var data []byte
			if data, err = UnityTexMeta(p, t, targets); err == nil {
				err = mediaexr.WriteFile(p, data)
			}
		case TexEngineGodot:
			p = t.File + ".import"
			err = mediaexr.WriteFile(p, GodotTexImport(t, targets))
		}
		if err != nil {
			return nil, err
		}
		written = append(written, p)
	}
	return written, nil
}

// nsgoTexImage sets the image section of a texture's NSGo Game sidecar: the first target's format and size apply everywhere, each other target overrides them on its platforms, and an array sheet is cut into its texture array's layers. Settings a person put in the sidecar for other platforms or atlases stay.
func nsgoTexImage(f *importsettings.File, t TexSettingsTexture, targets []TexTarget) {
	if f.Image == nil {
		f.Image = &importsettings.Image{}
	}
	im := f.Image
	srgb, mips := t.SRGB, !t.noMips
	base := t.Targets[0]
	im.Format, im.MaxSize, im.SRGB, im.Mipmaps = base.Format, base.MaxSize, &srgb, &mips
	if t.Array != nil {
		im.Array = &importsettings.TextureArray{Columns: t.Array.Columns, Rows: t.Array.Rows}
	}
	for _, tg := range texTargetPlatforms {
		for _, p := range tg {
			delete(im.Targets, p)
		}
	}
	for _, s := range t.Targets[1:] {
		o := importsettings.ImageOverride{}
		if s.Format != base.Format {
			o.Format = s.Format
		}
		if s.MaxSize != base.MaxSize {
			o.MaxSize = s.MaxSize
		}
		if o == (importsettings.ImageOverride{}) {
			continue
		}
		if im.Targets == nil {
			im.Targets = map[string]importsettings.ImageOverride{}
		}
		for _, p := range texTargetPlatforms[s.Name] {
			im.Targets[p] = o
		}
	}
	if len(im.Targets) == 0 {
		im.Targets = nil
	}
}

// texSettingsNotes lists what the engine cannot express of the chosen settings.
func texSettingsNotes(engine string, texs []TexSettingsTexture, targets []TexTarget) []string {
	if len(texs) == 0 {
		return nil
	}
	var notes []string
	normal := slices.ContainsFunc(texs, func(t TexSettingsTexture) bool { return t.Role == TexRoleNormal })
	sized := slices.ContainsFunc(targets, func(t TexTarget) bool { return t.MaxSize > 0 })
	switch engine {
	case TexEngineNSGo:
		if normal {
			notes = append(notes, "NSGo Game has no two-channel BC5 or ASTC normal format, so normal maps keep each target's format")
		}
		if sized || len(targets) > 1 {
			notes = append(notes, "NSGo Game records image.maxSize and image.targets but game assets does not apply them yet")
		}
	case TexEngineUnity:
		if slices.ContainsFunc(texs, func(t TexSettingsTexture) bool {
			return slices.ContainsFunc(t.Targets, func(s TexTargetSetting) bool { return s.Format == "uastc" })
		}) {
			notes = append(notes, "Unity's TextureImporter has no UASTC format, so uastc targets are left Automatic")
		}
	case TexEngineUnreal:
		notes = append(notes, "Unreal picks each platform's compressed format from compression_settings; a smaller size on one platform belongs in that platform's device profile TextureLODGroups")
	case TexEngineGodot:
		notes = append(notes, "Godot imports one size and one quality for every platform: high_quality and size_limit follow the desktop target")
	}
	return notes
}

// texEngineFormat names what the engine is set to for the texture on a target.
func TexEngineFormat(engine string, t TexSettingsTexture, target, format string, targets []TexTarget) string {
	switch engine {
	case TexEngineUnity:
		_, name := unityTexFormat(t.Role, format)
		return name
	case TexEngineUnreal:
		return UnrealTexCompression(t, targets)
	case TexEngineGodot:
		return godotTexFormat(t.Role, target, godotHighQuality(targets))
	}
	return ""
}

// texJSONString quotes s for the Python and Godot files, whose string literals accept JSON's escapes.
func TexJSONString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

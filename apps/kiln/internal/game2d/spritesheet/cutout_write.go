package spritesheet

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"github.com/nsgo-dev/nsgo-game/pkg/skeletal"
)

// SpineVersion is the Spine editor version the skeleton JSON declares; Spine 4.x runtimes read it.
const SpineVersion = "4.2.0"

// CutoutFiles are the files Write writes beside the atlas page.
type CutoutFiles struct {
	// Image is the atlas page PNG.
	Image string `json:"image"`
	// Spine and SpineAtlas are the Spine skeleton JSON and its libGDX text atlas.
	Spine      string `json:"spine"`
	SpineAtlas string `json:"spineAtlas"`
	// Skel is the NSGo Game skeletal rig (.skel.yaml) and Atlas the TexturePacker JSON Hash whose frames it names, which sprite.LoadAtlas reads.
	Skel  string `json:"skel"`
	Atlas string `json:"atlas"`
}

// CutoutPaths names the files of a cutout whose atlas page is png.
func CutoutPaths(png string) CutoutFiles {
	base := strings.TrimSuffix(png, filepath.Ext(png))
	return CutoutFiles{Image: png, Spine: base + ".spine.json", SpineAtlas: base + ".atlas", Skel: base + ".skel.yaml", Atlas: base + ".json"}
}

// Write writes the atlas page to png and the Spine and NSGo Game skeletons and atlases beside it (CutoutPaths).
func (r *CutoutResult) Write(png string) (CutoutFiles, error) {
	f := CutoutPaths(png)
	if err := os.MkdirAll(filepath.Dir(png), 0o755); err != nil {
		return f, err
	}
	if err := mediaexr.WritePNG(png, r.Sheet); err != nil {
		return f, err
	}
	spine, err := r.Rig.SpineJSON()
	if err != nil {
		return f, err
	}
	skel, err := r.Rig.Skel()
	if err != nil {
		return f, err
	}
	tp, err := r.Rig.TexturePackerJSON()
	if err != nil {
		return f, err
	}
	for _, out := range []struct {
		path string
		data []byte
	}{{f.Spine, spine}, {f.SpineAtlas, r.Rig.SpineAtlas()}, {f.Skel, skel}, {f.Atlas, tp}} {
		if err := mediaexr.WriteFile(out.path, out.data); err != nil {
			return f, err
		}
	}
	return f, nil
}

// SpineAtlas returns the libGDX text atlas Spine 4 runtimes read: the page, then each part's region by its bounds on the page.
func (r *CutoutRig) SpineAtlas() []byte {
	page := mediasprite.LibGDXAtlasPage{Image: r.Image, Width: r.Width, Height: r.Height}
	for _, p := range r.Parts {
		page.Regions = append(page.Regions, mediasprite.LibGDXAtlasRegion{Name: p.Name, Bounds: p.Region})
	}
	return mediasprite.EncodeLibGDXAtlas([]mediasprite.LibGDXAtlasPage{page})
}

// SpineJSON returns the Spine 4 skeleton: bones in setup pose, one slot per part in draw order with its region attachment, and each clip's rotate and translate timelines.
func (r *CutoutRig) SpineJSON() ([]byte, error) {
	type bone struct {
		Name     string  `json:"name"`
		Parent   string  `json:"parent,omitempty"`
		Length   float64 `json:"length,omitempty"`
		Rotation float64 `json:"rotation,omitempty"`
		X        float64 `json:"x,omitempty"`
		Y        float64 `json:"y,omitempty"`
	}
	type slot struct {
		Name       string `json:"name"`
		Bone       string `json:"bone"`
		Attachment string `json:"attachment"`
	}
	type region struct {
		X        float64 `json:"x,omitempty"`
		Y        float64 `json:"y,omitempty"`
		Rotation float64 `json:"rotation,omitempty"`
		Width    int     `json:"width"`
		Height   int     `json:"height"`
	}
	type skin struct {
		Name        string                       `json:"name"`
		Attachments map[string]map[string]region `json:"attachments"`
	}
	type rotKey struct {
		Time  float64 `json:"time,omitempty"`
		Value float64 `json:"value"`
	}
	type moveKey struct {
		Time float64 `json:"time,omitempty"`
		X    float64 `json:"x"`
		Y    float64 `json:"y"`
	}
	type timeline struct {
		Rotate    []rotKey  `json:"rotate,omitempty"`
		Translate []moveKey `json:"translate,omitempty"`
	}
	type animation struct {
		Bones map[string]timeline `json:"bones,omitempty"`
	}
	type skeleton struct {
		Hash   string  `json:"hash"`
		Spine  string  `json:"spine"`
		X      float64 `json:"x"`
		Y      float64 `json:"y"`
		Width  float64 `json:"width"`
		Height float64 `json:"height"`
		Images string  `json:"images"`
	}
	type doc struct {
		Skeleton   skeleton             `json:"skeleton"`
		Bones      []bone               `json:"bones"`
		Slots      []slot               `json:"slots"`
		Skins      []skin               `json:"skins"`
		Animations map[string]animation `json:"animations,omitempty"`
	}
	d := doc{
		Skeleton: skeleton{Spine: SpineVersion, X: r.Bounds[0], Y: r.Bounds[1], Width: r.Bounds[2], Height: r.Bounds[3], Images: "./"},
		Skins:    []skin{{Name: "default", Attachments: map[string]map[string]region{}}},
	}
	for _, b := range r.Bones {
		d.Bones = append(d.Bones, bone{Name: b.Name, Parent: b.Parent, Length: b.Length, Rotation: b.Rotation, X: b.X, Y: b.Y})
	}
	for _, p := range r.Parts {
		d.Slots = append(d.Slots, slot{Name: p.Name, Bone: p.Bone, Attachment: p.Name})
		d.Skins[0].Attachments[p.Name] = map[string]region{p.Name: {X: p.attach[0], Y: p.attach[1], Rotation: p.attach[2], Width: p.Region[2], Height: p.Region[3]}}
	}
	if len(r.Animations) > 0 {
		d.Animations = map[string]animation{}
	}
	for _, a := range r.Animations {
		an := animation{Bones: map[string]timeline{}}
		for name, tl := range a.Bones {
			var t timeline
			for _, k := range tl.Rotate {
				t.Rotate = append(t.Rotate, rotKey{Time: k.Time, Value: k.Rotation})
			}
			for _, k := range tl.Translate {
				t.Translate = append(t.Translate, moveKey{Time: k.Time, X: k.X, Y: k.Y})
			}
			an.Bones[name] = t
		}
		d.Animations[a.Name] = an
	}
	body, err := json.Marshal(d)
	if err != nil {
		return nil, err
	}
	// The hash identifies the skeleton's content, as the Spine editor's does.
	d.Skeleton.Hash = fmt.Sprintf("%016x", fnv64(body))
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	if err := enc.Encode(d); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func fnv64(b []byte) uint64 {
	h := uint64(14695981039346656037)
	for _, c := range b {
		h ^= uint64(c)
		h *= 1099511628211
	}
	return h
}

// Skel returns the NSGo Game skeletal rig: Spine's skeleton in NSGo's screen convention (+Y down, radians clockwise), each part's frame pinned to its bone at the joint by its origin.
func (r *CutoutRig) Skel() ([]byte, error) {
	rad := func(deg float64) float32 { return float32(-deg * math.Pi / 180) }
	sd := &skeletal.SkeletonData{Version: skeletal.FormatVersion, Skins: map[string]skeletal.Skin{"default": {}}}
	for _, b := range r.Bones {
		sd.Bones = append(sd.Bones, skeletal.BoneData{Name: b.Name, Parent: b.Parent, X: float32(b.X), Y: float32(-b.Y), Rotation: rad(b.Rotation), ScaleX: 1, ScaleY: 1, Length: float32(b.Length)})
	}
	byName := map[string]CutoutBone{}
	for _, b := range r.Bones {
		byName[b.Name] = b
	}
	for _, p := range r.Parts {
		sd.Slots = append(sd.Slots, skeletal.SlotData{Name: p.Name, Bone: p.Bone, Alpha: 1})
		sd.Skins["default"][p.Name] = skeletal.Attachment{Frame: p.Name, Rotation: -rad(byName[p.Bone].WorldRotation), ScaleX: 1, ScaleY: 1, OriginX: float32(p.Pivot[0]), OriginY: float32(p.Pivot[1])}
	}
	if len(r.Animations) > 0 {
		sd.Animations = map[string]*skeletal.Animation{}
	}
	secs := func(s float64) time.Duration { return time.Duration(math.Round(s * float64(time.Second))) }
	for _, a := range r.Animations {
		an := &skeletal.Animation{Name: a.Name, Duration: secs(a.Duration), Loop: a.Loop, Bones: map[string]skeletal.BoneTimeline{}}
		for name, tl := range a.Bones {
			var t skeletal.BoneTimeline
			for _, k := range tl.Rotate {
				t.Rotate = append(t.Rotate, skeletal.FloatKeyframe{Time: secs(k.Time), Value: rad(k.Rotation)})
			}
			for _, k := range tl.Translate {
				t.Translate = append(t.Translate, skeletal.Vec2Keyframe{Time: secs(k.Time), X: float32(k.X), Y: float32(-k.Y)})
			}
			an.Bones[name] = t
		}
		sd.Animations[a.Name] = an
	}
	return skeletal.Encode(sd)
}

// TexturePackerJSON returns the parts as frames of a TexturePacker JSON Hash, each pivoted at its joint, for sprite.LoadAtlas.
func (r *CutoutRig) TexturePackerJSON() ([]byte, error) {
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
	type xy struct {
		X float64 `json:"x"`
		Y float64 `json:"y"`
	}
	type frame struct {
		Frame            rect `json:"frame"`
		Rotated          bool `json:"rotated"`
		Trimmed          bool `json:"trimmed"`
		SpriteSourceSize rect `json:"spriteSourceSize"`
		SourceSize       wh   `json:"sourceSize"`
		Pivot            xy   `json:"pivot"`
	}
	type meta struct {
		App     string `json:"app"`
		Version string `json:"version"`
		Image   string `json:"image"`
		Format  string `json:"format"`
		Size    wh     `json:"size"`
		Scale   string `json:"scale"`
	}
	var buf bytes.Buffer
	buf.WriteString("{\n  \"frames\": {")
	parts := slices.Clone(r.Parts)
	slices.SortFunc(parts, func(a, b CutoutPart) int { return strings.Compare(a.Name, b.Name) })
	for i, p := range parts {
		w, h := p.Region[2], p.Region[3]
		body, err := json.Marshal(frame{Frame: rect{p.Region[0], p.Region[1], w, h}, SpriteSourceSize: rect{0, 0, w, h}, SourceSize: wh{w, h}, Pivot: xy{round4(p.Pivot[0] / float64(w)), round4(p.Pivot[1] / float64(h))}})
		if err != nil {
			return nil, err
		}
		name, _ := json.Marshal(p.Name)
		if i > 0 {
			buf.WriteByte(',')
		}
		buf.WriteString("\n    ")
		buf.Write(name)
		buf.WriteString(": ")
		buf.Write(body)
	}
	buf.WriteString("\n  },\n  \"meta\": ")
	m, err := json.MarshalIndent(meta{App: "kiln", Version: "1", Image: r.Image, Format: "RGBA8888", Size: wh{r.Width, r.Height}, Scale: "1"}, "  ", "  ")
	if err != nil {
		return nil, err
	}
	buf.Write(m)
	buf.WriteString("\n}\n")
	return buf.Bytes(), nil
}

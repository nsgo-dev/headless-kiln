package clicore

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/gen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenegarments"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// joinNotes joins the notes that are not empty.
func JoinNotes(notes ...string) string {
	return strings.Join(slices.DeleteFunc(notes, func(s string) bool { return s == "" }), "; ")
}

// projectViews are the views kiln project paints: the orthographic ones.
var ProjectViews = []string{"front", "back", "left", "right"}

// toonParts are the parts kiln mesh -toon splits a model into.
var ToonParts = []string{"cloth", "skin", "face", "hair"}

// toonFlatKeep is the toon parts whose base colour the toon step leaves as painted when game.toonFlat is left out. The delit albedo is for light a generator baked into its own texture; the concept views projected over it are the design's painting, already flattened by kiln project, whose highlights, sheen and gradients delighting would wipe out. So with the views projected, every part the character shows keeps them, and only the parts the parts pipeline rebuilds, which read their colours off the model, are delit, as their flat colours then come out cleaner.
func ToonFlatKeep(c *gen.Character, projected bool) []string {
	if !projected {
		return nil
	}
	rebuilt := map[string]bool{}
	if pt := c.Parts; !c.KeepsSurface() {
		rebuilt["cloth"] = pt.ClothFrom != "" || len(pt.Outfit) > 0 && !slices.Contains(pt.Outfit, scenegarments.PieceGenerated)
		rebuilt["skin"] = pt.Body != nil
		rebuilt["face"] = pt.Face != nil
		rebuilt["hair"] = len(pt.Hair) > 0
	}
	var keep []string
	for _, k := range ToonParts {
		if !rebuilt[k] {
			keep = append(keep, k)
		}
	}
	return keep
}

// characterClip is one clip in the clips file.
type CharacterClip struct {
	Name     string  `json:"name"`
	Duration float64 `json:"duration"`
	// Travel is how far forward (+Z) the hips move over the clip, and Lift how high a jump rises, in metres; the review frames them.
	Travel float64 `json:"travel,omitempty"`
	Lift   float64 `json:"lift,omitempty"`
	// SpringSeam, HairHits and SkirtHits are what kiln clip's spring bake reported: a cycle's largest chain turn across its loop before closing it, in degrees, and the keys a hair or skirt chain passes into its colliders.
	SpringSeam float64 `json:"springSeam,omitempty"`
	HairHits   int     `json:"hairHits,omitempty"`
	SkirtHits  int     `json:"skirtHits,omitempty"`
}

// lodSlack is how far past its ratio a LOD level may land before the export step warns: UV seams and borders hold back the decimator a little on every model.
const LodSlack = clikit.TargetSlack

// usdIssues lists what in a .glb Apple's USDZ converter cannot carry over: required or compression extensions, textures other than PNG and JPEG, more than four joint influences a vertex, and primitives other than triangle lists.
func UsdIssues(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(data) < 20 || binary.LittleEndian.Uint32(data[0:4]) != 0x46546C67 || binary.LittleEndian.Uint32(data[16:20]) != 0x4E4F534A {
		return nil, errors.New(path + " is not a binary glTF")
	}
	n := int(binary.LittleEndian.Uint32(data[12:16]))
	if 20+n > len(data) {
		return nil, errors.New(path + ": truncated JSON chunk")
	}
	var doc struct {
		ExtensionsUsed     []string `json:"extensionsUsed"`
		ExtensionsRequired []string `json:"extensionsRequired"`
		Images             []struct {
			MIMEType string `json:"mimeType"`
			URI      string `json:"uri"`
		} `json:"images"`
		Meshes []struct {
			Name       string `json:"name"`
			Primitives []struct {
				Mode       *int           `json:"mode"`
				Attributes map[string]int `json:"attributes"`
			} `json:"primitives"`
		} `json:"meshes"`
	}
	if err := json.Unmarshal(data[20:20+n], &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	var issues []string
	if len(doc.ExtensionsRequired) > 0 {
		issues = append(issues, "it requires "+strings.Join(doc.ExtensionsRequired, ", "))
	}
	for _, e := range doc.ExtensionsUsed {
		if slices.Contains([]string{"KHR_draco_mesh_compression", "EXT_meshopt_compression", "KHR_mesh_quantization", "KHR_texture_basisu", "EXT_texture_webp", "EXT_texture_avif"}, e) && !slices.Contains(doc.ExtensionsRequired, e) {
			issues = append(issues, "it uses "+e)
		}
	}
	for i, im := range doc.Images {
		if im.MIMEType != "" && im.MIMEType != "image/png" && im.MIMEType != "image/jpeg" {
			issues = append(issues, fmt.Sprintf("image %d is %s, not PNG or JPEG", i, im.MIMEType))
		}
	}
	for _, m := range doc.Meshes {
		for _, pr := range m.Primitives {
			if _, ok := pr.Attributes["JOINTS_1"]; ok {
				issues = append(issues, "mesh "+m.Name+" weighs a vertex to more than four joints")
				break
			}
			if pr.Mode != nil && *pr.Mode != 4 {
				issues = append(issues, fmt.Sprintf("mesh %s draws mode %d, not triangles", m.Name, *pr.Mode))
				break
			}
		}
	}
	return issues, nil
}

// turntableMargin leaves a thin border around the bounding box's corners at the angle where they reach furthest.
const TurntableMargin = "1.05"

// reviewFPS is the frame rate of the clips' contact sheets: enough frames to read a step or a swing.
const ReviewFPS = 8

// clipBlink returns the keys, as time and weight, of the blink morph target in the clip named name of the model glb, nil when the clip keys no blink.
func ClipBlink(glb, name string) ([][2]float64, error) {
	data, err := os.ReadFile(glb)
	if err != nil {
		return nil, err
	}
	doc, err := modelfile.Load(data, nil)
	if err != nil {
		return nil, fmt.Errorf("load %s: %w", glb, err)
	}
	for _, an := range doc.Animations {
		if an.Name != name {
			continue
		}
		for _, ch := range an.Channels {
			if ch.Path != gltf.PathWeights || ch.TargetNode < 0 || ch.TargetNode >= len(doc.Nodes) || ch.Stride <= 0 || ch.Interpolation == gltf.InterpolationCubicSpline {
				continue
			}
			m := doc.Nodes[ch.TargetNode].Mesh
			if m < 0 || m >= len(doc.Meshes) {
				continue
			}
			bi := slices.Index(doc.Meshes[m].MorphTargetNames(), "blink")
			if bi < 0 || bi >= ch.Stride || len(ch.Values) < len(ch.Times)*ch.Stride {
				continue
			}
			var keys [][2]float64
			for k, t := range ch.Times {
				keys = append(keys, [2]float64{float64(t), float64(ch.Values[k*ch.Stride+bi])})
			}
			if slices.ContainsFunc(keys, func(k [2]float64) bool { return k[1] > 0 }) {
				return keys, nil
			}
		}
	}
	return nil, nil
}

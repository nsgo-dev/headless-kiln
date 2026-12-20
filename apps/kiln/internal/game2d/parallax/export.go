package parallax

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"path"
	"strings"
)

// ManifestVersion is the version of the parallax.json layout.
const ManifestVersion = 1

// ScrollFormula states how scroll factors are derived, written into the manifest for readers who did not run kiln.
const ScrollFormula = "scrollFactor = planeDepth / meanDepth, meanDepth the coverage-weighted harmonic mean of the layer's camera distances"

// Manifest describes a layer set; Layers are nearest first.
type Manifest struct {
	Version int    `json:"version"`
	Source  string `json:"source"`
	// Mode is scene (rendered from a 3D scene) or image (sliced from a backdrop).
	Mode       string  `json:"mode"`
	Width      int     `json:"width"`
	Height     int     `json:"height"`
	Projection string  `json:"projection,omitempty"`
	View       string  `json:"view,omitempty"`
	Split      string  `json:"split,omitempty"`
	Spacing    string  `json:"spacing"`
	PlaneDepth float64 `json:"planeDepth"`
	// Tile is blend when every layer wraps horizontally with period Width, else none.
	Tile          string  `json:"tile"`
	Overlap       int     `json:"overlap,omitempty"`
	HazeColor     string  `json:"hazeColor"`
	HazeMax       float64 `json:"hazeMax"`
	ScrollFormula string  `json:"scrollFormula"`
	Layers        []Layer `json:"layers"`
	Godot         string  `json:"godot,omitempty"`
	Unity         string  `json:"unity,omitempty"`
	Unreal        string  `json:"unreal,omitempty"`
	NSGo          string  `json:"nsgo,omitempty"`
	Preview       string  `json:"preview,omitempty"`
}

// Layer is one layer of a Manifest.
type Layer struct {
	Index        int      `json:"index"`
	File         string   `json:"file"`
	Near         float64  `json:"near"`
	Far          float64  `json:"far"`
	MeanDepth    float64  `json:"meanDepth"`
	ScrollFactor float64  `json:"scrollFactor"`
	Haze         float64  `json:"haze"`
	Coverage     float64  `json:"coverage"`
	SeamError    *float64 `json:"seamError,omitempty"`
	Objects      []string `json:"objects,omitempty"`
}

// Round6 rounds v to 6 decimals, so manifests stay readable and diff cleanly.
func Round6(v float64) float64 {
	if math.IsInf(v, 0) || math.IsNaN(v) {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}

// JSON encodes m indented, without HTML escaping and with a trailing newline.
func (m Manifest) JSON() ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(m); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// GodotScene writes a Godot 4.3+ scene: a Node2D holding one Parallax2D per layer, farthest first so nearer layers draw on top, each with scroll_scale set to the layer's factor on both axes (perspective-correct for vertical camera motion too), and, for wrapping layers, repeat_size of the layer width and repeat_times 3 so a screen-wide view never runs out. resPath is the directory the layer PNGs sit in inside the Godot project, such as res://parallax.
func GodotScene(m Manifest, resPath string) []byte {
	resPath = strings.TrimSuffix(resPath, "/")
	var b strings.Builder
	fmt.Fprintf(&b, "[gd_scene load_steps=%d format=3]\n\n", len(m.Layers)+1)
	for i := len(m.Layers) - 1; i >= 0; i-- {
		l := m.Layers[i]
		fmt.Fprintf(&b, "[ext_resource type=\"Texture2D\" path=%q id=\"%d_layer\"]\n", resPath+"/"+path.Base(l.File), l.Index+1)
	}
	b.WriteString("\n[node name=\"Parallax\" type=\"Node2D\"]\n")
	for i := len(m.Layers) - 1; i >= 0; i-- {
		l := m.Layers[i]
		name := fmt.Sprintf("Layer%d", l.Index)
		fmt.Fprintf(&b, "\n[node name=%q type=\"Parallax2D\" parent=\".\"]\n", name)
		fmt.Fprintf(&b, "scroll_scale = Vector2(%s, %s)\n", godotFloat(l.ScrollFactor), godotFloat(l.ScrollFactor))
		if m.Tile != "none" {
			fmt.Fprintf(&b, "repeat_size = Vector2(%d, 0)\n", m.Width)
			b.WriteString("repeat_times = 3\n")
		}
		fmt.Fprintf(&b, "\n[node name=\"Sprite2D\" type=\"Sprite2D\" parent=%q]\n", name)
		fmt.Fprintf(&b, "texture = ExtResource(\"%d_layer\")\n", l.Index+1)
		b.WriteString("centered = false\n")
	}
	return []byte(b.String())
}

func godotFloat(v float64) string {
	s := fmt.Sprintf("%.6f", v)
	s = strings.TrimRight(s, "0")
	if strings.HasSuffix(s, ".") {
		s += "0"
	}
	return s
}

// UnityLayer is one entry of the Unity setup JSON, in Unity terms: world units and sorting orders.
type UnityLayer struct {
	Sprite       string  `json:"sprite"`
	SortingOrder int     `json:"sortingOrder"`
	ScrollFactor float64 `json:"scrollFactor"`
	// ParallaxEffect is 1-scrollFactor: the fraction of the camera's motion the layer follows, the value common Unity parallax scripts take.
	ParallaxEffect float64 `json:"parallaxEffect"`
	TileWidth      float64 `json:"tileWidth,omitempty"`
}

// UnitySetup is the Unity setup JSON: the layer sprites farthest first with what a parallax script needs.
type UnitySetup struct {
	PixelsPerUnit float64      `json:"pixelsPerUnit"`
	Wrap          bool         `json:"wrap"`
	Layers        []UnityLayer `json:"layers"`
}

// Unity returns the Unity setup JSON for m at pixelsPerUnit.
func Unity(m Manifest, pixelsPerUnit float64) ([]byte, error) {
	s := UnitySetup{PixelsPerUnit: pixelsPerUnit, Wrap: m.Tile != "none"}
	for i := len(m.Layers) - 1; i >= 0; i-- {
		l := m.Layers[i]
		u := UnityLayer{
			Sprite:         path.Base(l.File),
			SortingOrder:   len(m.Layers) - 1 - i,
			ScrollFactor:   l.ScrollFactor,
			ParallaxEffect: Round6(1 - l.ScrollFactor),
		}
		if s.Wrap {
			u.TileWidth = Round6(float64(m.Width) / pixelsPerUnit)
		}
		s.Layers = append(s.Layers, u)
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(s); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// UnityScript is a prefab-free MonoBehaviour that builds the layers from the Unity setup JSON at runtime and moves them with the camera.
const UnityScript = `// Kiln parallax layers for Unity. Import the layer PNGs as Sprites (Pixels Per Unit as in parallax-unity.json, Wrap Mode Clamp), put this on an empty GameObject, assign parallax-unity.json to Setup, the sprites in the JSON's order to Sprites and the gameplay camera to Cam.
using UnityEngine;

public class KilnParallax : MonoBehaviour
{
    [System.Serializable] public class Layer { public string sprite; public int sortingOrder; public float scrollFactor; public float parallaxEffect; public float tileWidth; }
    [System.Serializable] public class Setup { public float pixelsPerUnit; public bool wrap; public Layer[] layers; }

    public TextAsset setup;
    public Sprite[] sprites;
    public Camera cam;

    Setup s;
    Transform[] roots;
    Vector3 camStart;

    void Start()
    {
        s = JsonUtility.FromJson<Setup>(setup.text);
        if (cam == null) cam = Camera.main;
        camStart = cam.transform.position;
        roots = new Transform[s.layers.Length];
        for (int i = 0; i < s.layers.Length; i++)
        {
            var root = new GameObject(s.layers[i].sprite).transform;
            root.SetParent(transform, false);
            int copies = s.wrap ? 3 : 1;
            for (int c = 0; c < copies; c++)
            {
                var r = new GameObject("tile").AddComponent<SpriteRenderer>();
                r.sprite = sprites[i];
                r.sortingOrder = s.layers[i].sortingOrder;
                r.transform.SetParent(root, false);
                r.transform.localPosition = new Vector3((c - (copies - 1) / 2f) * s.layers[i].tileWidth, 0, 0);
            }
            roots[i] = root;
        }
    }

    void LateUpdate()
    {
        Vector3 d = cam.transform.position - camStart;
        for (int i = 0; i < roots.Length; i++)
        {
            var l = s.layers[i];
            float x = d.x * l.parallaxEffect;
            if (s.wrap && l.tileWidth > 0)
            {
                // Keep the middle copy under the camera: shift whole tiles once the view has moved past one.
                float rel = d.x - x;
                x += Mathf.Floor(rel / l.tileWidth + 0.5f) * l.tileWidth;
            }
            roots[i].localPosition = new Vector3(x, d.y * l.parallaxEffect, 0);
        }
    }
}
`

// UnrealNotes is the Paper2D setup for m as Markdown.
func UnrealNotes(m Manifest) []byte {
	var b strings.Builder
	b.WriteString("# Parallax layers in Unreal Engine (Paper2D)\n\n")
	b.WriteString("Paper2D has no parallax component, so each layer is a Paper Sprite actor that a Blueprint moves with the camera.\n\n")
	b.WriteString("1. Import the layer PNGs, right-click them and choose Sprite Actions > Apply Paper2D Texture Settings, then Create Sprite.\n")
	b.WriteString("2. Place one Paper Sprite actor per layer on the same X/Z plane, ordered by the Translucency Sort Priority below (higher draws on top).\n")
	b.WriteString("3. In a Blueprint's Event Tick, set each actor's location to its start location plus the camera's offset from its start multiplied by (1 - Scroll factor), on X and Z.\n")
	if m.Tile != "none" {
		fmt.Fprintf(&b, "4. The layers wrap every %d pixels: place three copies of each sprite side by side and, when the camera has moved more than one tile width past the middle copy, move the layer by a whole tile width.\n", m.Width)
	}
	b.WriteString("\n| Sprite | Translucency Sort Priority | Scroll factor | 1 - Scroll factor |\n| --- | --- | --- | --- |\n")
	for i := len(m.Layers) - 1; i >= 0; i-- {
		l := m.Layers[i]
		fmt.Fprintf(&b, "| %s | %d | %s | %s |\n", path.Base(l.File), len(m.Layers)-1-i, godotFloat(l.ScrollFactor), godotFloat(Round6(1-l.ScrollFactor)))
	}
	return []byte(b.String())
}

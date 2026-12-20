package spritephysics

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Engines kiln spritephysics writes shapes for.
const (
	EngineGodot  = "godot"
	EngineUnity  = "unity"
	EnginePhaser = "phaser"
	EngineBox2D  = "box2d"
)

// Engines lists the -engine values.
func Engines() []string {
	return []string{EngineGodot, EngineUnity, EnginePhaser, EngineBox2D, EngineNSGo}
}

// Body types of -body.
const (
	BodyDynamic   = "dynamic"
	BodyStatic    = "static"
	BodyKinematic = "kinematic"
)

// Bodies lists the -body values.
func Bodies() []string { return []string{BodyDynamic, BodyStatic, BodyKinematic} }

// EngineOptions configures the engine encoders.
type EngineOptions struct {
	// Convex gives Godot and Unity the convex pieces instead of the outlines.
	Convex bool
	// Body is the body type Godot's root node, Box2D's bodies and Phaser's isStatic take.
	Body string
	// PPU is the pixels per Box2D metre.
	PPU float64
}

func fmtFloat(v float64) string {
	if v == 0 {
		v = 0 // no negative zero
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// godotName makes a frame name a Godot node name, which may not hold . : @ / " or %.
func godotName(s string) string {
	s = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`.:@/"%`, r) || r < ' ' {
			return '_'
		}
		return r
	}, s)
	if s == "" {
		return "shape"
	}
	return s
}

// godotShapes is what Godot gets of an island: its outline, which CollisionPolygon2D's solid build mode cuts into convex parts itself, or its pieces when it has holes, which that mode cannot take, or when convex is set.
func godotShapes(p Polygon, convex bool) [][][2]float64 {
	if convex || len(p.Holes) > 0 {
		return p.Pieces
	}
	return [][][2]float64{p.Outer}
}

// EncodeGodot writes a Godot 4 scene whose root is a physics body named root with one CollisionPolygon2D per shape: polygon in pixels from the frame's pivot, y down, so a Sprite2D drawn centred (the default pivot) at the body's origin lines up. Frames after the first are disabled, for an AnimationPlayer to switch with the sprite's frame.
func EncodeGodot(s *Sheet, root string, o EngineOptions) []byte {
	bodyType := map[string]string{BodyDynamic: "RigidBody2D", BodyStatic: "StaticBody2D", BodyKinematic: "CharacterBody2D"}[o.Body]
	if bodyType == "" {
		bodyType = "RigidBody2D"
	}
	var buf bytes.Buffer
	buf.WriteString("[gd_scene format=3]\n\n")
	fmt.Fprintf(&buf, "[node name=%q type=%q]\n", godotName(root), bodyType)
	seen := map[string]int{}
	first := true
	for _, f := range s.Frames {
		var shapes [][][2]float64
		for _, p := range f.Polygons {
			shapes = append(shapes, godotShapes(p, o.Convex)...)
		}
		if len(shapes) == 0 {
			continue
		}
		for i, sh := range shapes {
			name := godotName(f.Name)
			if len(shapes) > 1 {
				name = fmt.Sprintf("%s_%d", name, i+1)
			}
			if n := seen[name]; n > 0 {
				name = fmt.Sprintf("%s_%d", name, n+1)
			}
			seen[name]++
			fmt.Fprintf(&buf, "\n[node name=%q type=\"CollisionPolygon2D\" parent=\".\"]\n", name)
			parts := make([]string, 0, 2*len(sh))
			for _, p := range sh {
				parts = append(parts, fmtFloat(round4(p[0]-f.Pivot[0])), fmtFloat(round4(p[1]-f.Pivot[1])))
			}
			fmt.Fprintf(&buf, "polygon = PackedVector2Array(%s)\n", strings.Join(parts, ", "))
			if !first {
				buf.WriteString("disabled = true\n")
			}
		}
		first = false
	}
	return buf.Bytes()
}

func marshalIndented(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// EncodeUnity writes the shapes for KilnSpritePhysics.cs: per frame, the paths of its Custom Physics Shape as flat x, y pairs in pixels of Sprite.rect (from its bottom left, y up), flat because JsonUtility reads no nested arrays. An island's holes are paths of their own, which PolygonCollider2D cuts out of the path around them.
func EncodeUnity(s *Sheet, o EngineOptions) ([]byte, error) {
	type path struct {
		Points []float64 `json:"points"`
	}
	type frame struct {
		Name  string `json:"name"`
		Paths []path `json:"paths"`
	}
	doc := struct {
		Image  string  `json:"image"`
		Frames []frame `json:"frames"`
	}{Image: s.Image, Frames: []frame{}}
	for _, f := range s.Frames {
		if f.Empty {
			continue
		}
		uf := frame{Name: f.Name}
		add := func(loop [][2]float64) {
			p := path{Points: make([]float64, 0, 2*len(loop))}
			for _, v := range loop {
				p.Points = append(p.Points, round4(v[0]-float64(f.OffsetX)), round4(float64(f.H)-(v[1]-float64(f.OffsetY))))
			}
			uf.Paths = append(uf.Paths, p)
		}
		for _, p := range f.Polygons {
			if o.Convex {
				for _, piece := range p.Pieces {
					add(piece)
				}
				continue
			}
			add(p.Outer)
			for _, h := range p.Holes {
				add(h)
			}
		}
		doc.Frames = append(doc.Frames, uf)
	}
	return marshalIndented(doc)
}

// UnityScriptName is the file name of UnityScript.
const UnityScriptName = "KilnSpritePhysics.cs"

// UnityScript is KilnSpritePhysics.cs, an editor script that sets EncodeUnity's paths as the Custom Physics Shape of the sprites of the same names, through the Sprite Editor's data provider (package com.unity.2d.sprite), so a PolygonCollider2D added to the sprite takes them. That provider keeps outlines in pixels from the centre of the sprite's rectangle.
const UnityScript = `#if UNITY_EDITOR
using System;
using System.Collections.Generic;
using System.IO;
using UnityEditor;
using UnityEditor.U2D.Sprites;
using UnityEngine;

// Applies a kiln spritephysics sidecar (<name>.unity.json) as the Custom Physics Shape of the sprites of the same names: select the sidecar and the texture together and run Assets > Kiln > Apply Sprite Physics, or call Apply from your own import step.
public static class KilnSpritePhysics
{
    [Serializable] class Path { public float[] points; }
    [Serializable] class Frame { public string name; public Path[] paths; }
    [Serializable] class Doc { public string image; public Frame[] frames; }

    [MenuItem("Assets/Kiln/Apply Sprite Physics")]
    static void ApplySelected()
    {
        string sidecar = null, texture = null;
        foreach (var o in Selection.objects)
        {
            var path = AssetDatabase.GetAssetPath(o);
            if (o is TextAsset) sidecar = path;
            else if (o is Texture2D) texture = path;
        }
        if (sidecar == null || texture == null)
        {
            Debug.LogError("Kiln: select the .unity.json sidecar and its texture");
            return;
        }
        Debug.Log("Kiln: set the physics shape of " + Apply(sidecar, texture) + " sprites in " + texture);
    }

    // Apply sets the physics shapes of the texture's sprites named in the sidecar, reimports the texture and returns how many sprites it changed.
    public static int Apply(string sidecarPath, string texturePath)
    {
        var doc = JsonUtility.FromJson<Doc>(File.ReadAllText(sidecarPath));
        var byName = new Dictionary<string, Frame>();
        foreach (var f in doc.frames) byName[f.name] = f;
        var factory = new SpriteDataProviderFactories();
        factory.Init();
        var importer = AssetImporter.GetAtPath(texturePath);
        var provider = factory.GetSpriteEditorDataProviderFromObject(importer);
        provider.InitSpriteEditorDataProvider();
        var outlines = provider.GetDataProvider<ISpritePhysicsOutlineDataProvider>();
        int applied = 0;
        foreach (var rect in provider.GetSpriteRects())
        {
            if (!byName.TryGetValue(rect.name, out var f)) continue;
            var half = rect.rect.size * 0.5f;
            var shapes = new List<Vector2[]>();
            foreach (var p in f.paths)
            {
                var v = new Vector2[p.points.Length / 2];
                for (int i = 0; i < v.Length; i++) v[i] = new Vector2(p.points[2 * i], p.points[2 * i + 1]) - half;
                shapes.Add(v);
            }
            outlines.SetOutlines(rect.spriteID, shapes);
            outlines.SetTolerance(rect.spriteID, 0f);
            applied++;
        }
        provider.Apply();
        importer.SaveAndReimport();
        return applied;
    }
}
#endif
`

// EncodePhaser writes PhysicsEditor's "Phaser (Matter.js)" JSON, which Phaser 3's Matter physics reads with this.matter.add.sprite(x, y, key, frame, { shape: shapes[frame] }): per frame a fromPhysicsEditor body whose fixture lists the convex pieces as vertex sets in pixels of the untrimmed sprite from its top left, y down, clockwise on screen. Phaser places the body by its centre of mass, so no pivot is written.
func EncodePhaser(s *Sheet, o EngineOptions) ([]byte, error) {
	type xy struct {
		X float64 `json:"x"`
		Y float64 `json:"y"`
	}
	type fixture struct {
		Label    string `json:"label"`
		IsSensor bool   `json:"isSensor"`
		Vertices [][]xy `json:"vertices"`
	}
	type filter struct {
		Group    int    `json:"group"`
		Category uint32 `json:"category"`
		Mask     uint32 `json:"mask"`
	}
	type body struct {
		Type            string    `json:"type"`
		Label           string    `json:"label"`
		IsStatic        bool      `json:"isStatic"`
		Density         float64   `json:"density"`
		Restitution     float64   `json:"restitution"`
		Friction        float64   `json:"friction"`
		FrictionAir     float64   `json:"frictionAir"`
		FrictionStatic  float64   `json:"frictionStatic"`
		CollisionFilter filter    `json:"collisionFilter"`
		Fixtures        []fixture `json:"fixtures"`
	}
	var buf bytes.Buffer
	buf.WriteString("{\n  \"generator_info\": \"kiln spritephysics\"")
	for _, f := range s.Frames {
		if f.Empty {
			continue
		}
		fx := fixture{Vertices: [][]xy{}}
		for _, p := range f.Polygons {
			for _, piece := range p.Pieces {
				set := make([]xy, len(piece))
				for i, v := range piece {
					set[i] = xy{round4(v[0]), round4(v[1])}
				}
				fx.Vertices = append(fx.Vertices, set)
			}
		}
		b := body{Type: "fromPhysicsEditor", Label: f.Name, IsStatic: o.Body == BodyStatic, Density: 0.001, Friction: 0.1, FrictionAir: 0.01, FrictionStatic: 0.5, CollisionFilter: filter{0, 1, 0xffffffff}, Fixtures: []fixture{fx}}
		name, _ := json.Marshal(f.Name)
		data, err := json.MarshalIndent(b, "  ", "  ")
		if err != nil {
			return nil, err
		}
		buf.WriteString(",\n  ")
		buf.Write(name)
		buf.WriteString(": ")
		buf.Write(data)
	}
	buf.WriteString("\n}\n")
	return buf.Bytes(), nil
}

// EncodeBox2D writes a RUBE scene (b2dJson), one body per frame at the origin, each convex piece a polygon fixture: vertices in metres (pixels / PPU) from the frame's pivot, y up, counter-clockwise as b2PolygonShape wants them.
func EncodeBox2D(s *Sheet, o EngineOptions) ([]byte, error) {
	if !(o.PPU > 0) || math.IsInf(o.PPU, 0) {
		return nil, fmt.Errorf("box2d: pixels per metre must be above 0, got %v", o.PPU)
	}
	type xs struct {
		X []float64 `json:"x"`
		Y []float64 `json:"y"`
	}
	type polygon struct {
		Vertices xs `json:"vertices"`
	}
	type fixture struct {
		Name        string  `json:"name"`
		Density     float64 `json:"density"`
		Friction    float64 `json:"friction"`
		Restitution float64 `json:"restitution"`
		Category    int     `json:"filter-categoryBits"`
		Mask        int     `json:"filter-maskBits"`
		Polygon     polygon `json:"polygon"`
	}
	type vec struct {
		X float64 `json:"x"`
		Y float64 `json:"y"`
	}
	type body struct {
		Name     string    `json:"name"`
		Type     int       `json:"type"`
		Position vec       `json:"position"`
		Angle    float64   `json:"angle"`
		Awake    bool      `json:"awake"`
		Fixture  []fixture `json:"fixture"`
	}
	bodyType := map[string]int{BodyStatic: 0, BodyKinematic: 1, BodyDynamic: 2}[o.Body]
	if o.Body == "" {
		bodyType = 2
	}
	doc := struct {
		Gravity            vec    `json:"gravity"`
		AllowSleep         bool   `json:"allowSleep"`
		AutoClearForces    bool   `json:"autoClearForces"`
		ContinuousPhysics  bool   `json:"continuousPhysics"`
		WarmStarting       bool   `json:"warmStarting"`
		SubStepping        bool   `json:"subStepping"`
		PositionIterations int    `json:"positionIterations"`
		VelocityIterations int    `json:"velocityIterations"`
		StepsPerSecond     int    `json:"stepsPerSecond"`
		Body               []body `json:"body"`
	}{Gravity: vec{0, -10}, AllowSleep: true, AutoClearForces: true, ContinuousPhysics: true, WarmStarting: true, PositionIterations: 3, VelocityIterations: 8, StepsPerSecond: 60, Body: []body{}}
	r6 := func(v float64) float64 { return math.Round(v*1e6) / 1e6 }
	for _, f := range s.Frames {
		if f.Empty {
			continue
		}
		b := body{Name: f.Name, Type: bodyType, Awake: true, Fixture: []fixture{}}
		n := 0
		for _, p := range f.Polygons {
			for _, piece := range p.Pieces {
				n++
				var v xs
				// Flipping y turns the screen-clockwise pieces clockwise in Box2D's frame; walk them backwards.
				for k := len(piece) - 1; k >= 0; k-- {
					q := piece[k]
					v.X = append(v.X, r6((q[0]-f.Pivot[0])/o.PPU)+0)
					v.Y = append(v.Y, r6((f.Pivot[1]-q[1])/o.PPU)+0)
				}
				b.Fixture = append(b.Fixture, fixture{Name: fmt.Sprintf("%s_%d", f.Name, n), Density: 1, Friction: 0.2, Category: 1, Mask: 0xffff, Polygon: polygon{v}})
			}
		}
		doc.Body = append(doc.Body, b)
	}
	return marshalIndented(doc)
}

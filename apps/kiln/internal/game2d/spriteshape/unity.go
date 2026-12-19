package spriteshape

import (
	"bytes"
	"encoding/json"
)

// unityPart is one mesh of a spline in the Unity sidecar: flat x, y pairs, because JsonUtility reads no nested arrays.
type unityPart struct {
	Name      string    `json:"name"`
	Texture   int       `json:"texture"`
	Order     int       `json:"order"`
	Vertices  []float64 `json:"vertices"`
	UVs       []float64 `json:"uvs"`
	Triangles []int     `json:"triangles"`
}

type unitySpline struct {
	Name     string      `json:"name"`
	Closed   bool        `json:"closed"`
	Parts    []unityPart `json:"parts"`
	Collider []float64   `json:"collider"`
}

type unityTexture struct {
	File   string `json:"file"`
	Repeat bool   `json:"repeat"`
}

type unityDoc struct {
	Name     string         `json:"name"`
	Textures []unityTexture `json:"textures"`
	Splines  []unitySpline  `json:"splines"`
}

// Unity writes the sidecar KilnSpriteShape.cs builds the shape from: textures by file name beside it, and per spline its meshes in world units, y up (the fill with UVs tiled in world space, an edge mesh per sprite and a corner mesh per corner sprite, sorted fill, edges, corners) and its collider points.
func (r *Result) Unity(name string, texture func(int) string) ([]byte, error) {
	doc := unityDoc{Name: name, Textures: []unityTexture{}, Splines: []unitySpline{}}
	for i, t := range r.Textures {
		doc.Textures = append(doc.Textures, unityTexture{File: texture(i), Repeat: t.Repeat})
	}
	for _, b := range r.Splines {
		us := unitySpline{Name: b.Name, Closed: b.Closed, Parts: []unityPart{}, Collider: flat(b.Collider)}
		if f := b.Fill; f != nil {
			t := r.Textures[f.Texture]
			p := unityPart{Name: "Fill", Texture: f.Texture, Vertices: flat(f.Points)}
			for _, v := range f.Points {
				p.UVs = append(p.UVs, round4(v[0]*r.PixelsPerUnit/(f.Scale*float64(t.W))), round4(v[1]*r.PixelsPerUnit/(f.Scale*float64(t.H))))
			}
			for _, tri := range f.Triangles {
				p.Triangles = append(p.Triangles, tri[0], tri[1], tri[2])
			}
			us.Parts = append(us.Parts, p)
		}
		var tiles []Tile
		for _, sg := range b.Segments {
			tiles = append(tiles, sg.Tiles...)
		}
		for _, tex := range textureOrder(len(r.Textures), func(yield func(int)) {
			for _, t := range tiles {
				yield(t.Texture)
			}
		}) {
			p := unityPart{Name: "Edge_" + stem(texture(tex)), Texture: tex, Order: 1}
			for _, t := range tiles {
				if t.Texture != tex {
					continue
				}
				base := len(p.Vertices) / 2
				for i := range t.Outer {
					p.Vertices = append(p.Vertices, round4(t.Outer[i][0]), round4(t.Outer[i][1]), round4(t.Inner[i][0]), round4(t.Inner[i][1]))
					p.UVs = append(p.UVs, round4(t.U[i]), 1, round4(t.U[i]), 0)
				}
				for i := 0; i+1 < len(t.Outer); i++ {
					o0, i0, o1, i1 := base+2*i, base+2*i+1, base+2*i+2, base+2*i+3
					p.Triangles = append(p.Triangles, o0, o1, i1, o0, i1, i0)
				}
			}
			us.Parts = append(us.Parts, p)
		}
		for _, tex := range textureOrder(len(r.Textures), func(yield func(int)) {
			for _, q := range b.Corners {
				yield(q.Texture)
			}
		}) {
			p := unityPart{Name: "Corner_" + stem(texture(tex)), Texture: tex, Order: 2}
			for _, q := range b.Corners {
				if q.Texture != tex {
					continue
				}
				base := len(p.Vertices) / 2
				p.Vertices = append(p.Vertices, flat(q.P[:])...)
				p.UVs = append(p.UVs, 0, 1, 1, 1, 1, 0, 0, 0)
				p.Triangles = append(p.Triangles, base, base+1, base+2, base, base+2, base+3)
			}
			us.Parts = append(us.Parts, p)
		}
		doc.Splines = append(doc.Splines, us)
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func flat(pts []Vec) []float64 {
	out := make([]float64, 0, 2*len(pts))
	for _, p := range pts {
		out = append(out, round4(p[0]), round4(p[1]))
	}
	return out
}

// UnityScriptName is the file name of UnityScript.
const UnityScriptName = "KilnSpriteShape.cs"

// UnityScript is KilnSpriteShape.cs, an editor script that builds a Unity sidecar into a prefab beside it: per spline a GameObject with a MeshFilter and MeshRenderer per mesh, saved as mesh and material assets, and a PolygonCollider2D when closed or an EdgeCollider2D when open; the fill's texture is set to repeat.
const UnityScript = `#if UNITY_EDITOR
using System;
using System.IO;
using UnityEditor;
using UnityEngine;

// Builds a kiln spriteshape sidecar (<name>.spriteshape.json) into <name>.prefab beside it and places it in the open scene: select the sidecar and run Assets > Kiln > Build Sprite Shape, or call Build from your own import step. The textures must sit beside the sidecar.
public static class KilnSpriteShape
{
    [Serializable] class Part { public string name; public int texture; public int order; public float[] vertices; public float[] uvs; public int[] triangles; }
    [Serializable] class Spline { public string name; public bool closed; public Part[] parts; public float[] collider; }
    [Serializable] class Tex { public string file; public bool repeat; }
    [Serializable] class Doc { public string name; public Tex[] textures; public Spline[] splines; }

    [MenuItem("Assets/Kiln/Build Sprite Shape")]
    static void BuildSelected()
    {
        foreach (var o in Selection.objects)
        {
            var path = AssetDatabase.GetAssetPath(o);
            if (o is TextAsset && path.EndsWith(".spriteshape.json")) Debug.Log("Kiln: built " + Build(path).name);
        }
    }

    // Build makes the prefab of the sidecar at sidecarPath, places an instance in the open scene and returns it.
    public static GameObject Build(string sidecarPath)
    {
        var dir = Path.GetDirectoryName(sidecarPath).Replace('\\', '/');
        var doc = JsonUtility.FromJson<Doc>(File.ReadAllText(sidecarPath));
        var shader = Shader.Find("Universal Render Pipeline/2D/Sprite-Unlit-Default");
        if (shader == null) shader = Shader.Find("Sprites/Default");
        var materials = new Material[doc.textures.Length];
        for (int i = 0; i < doc.textures.Length; i++)
        {
            var texPath = dir + "/" + doc.textures[i].file;
            if (AssetImporter.GetAtPath(texPath) is TextureImporter importer)
            {
                importer.wrapMode = doc.textures[i].repeat ? TextureWrapMode.Repeat : TextureWrapMode.Clamp;
                importer.alphaIsTransparency = true;
                importer.mipmapEnabled = false;
                importer.npotScale = TextureImporterNPOTScale.None;
                importer.SaveAndReimport();
            }
            var mat = new Material(shader) { mainTexture = AssetDatabase.LoadAssetAtPath<Texture2D>(texPath) };
            materials[i] = Save(mat, dir + "/" + doc.name + "_" + Path.GetFileNameWithoutExtension(doc.textures[i].file) + ".mat");
        }
        var root = new GameObject(doc.name);
        foreach (var s in doc.splines)
        {
            var go = new GameObject(s.name);
            go.transform.SetParent(root.transform, false);
            foreach (var p in s.parts)
            {
                var n = p.vertices.Length / 2;
                var verts = new Vector3[n];
                var uvs = new Vector2[n];
                for (int i = 0; i < n; i++)
                {
                    verts[i] = new Vector3(p.vertices[2 * i], p.vertices[2 * i + 1], 0);
                    uvs[i] = new Vector2(p.uvs[2 * i], p.uvs[2 * i + 1]);
                }
                var mesh = new Mesh { name = s.name + "_" + p.name, vertices = verts, uv = uvs, triangles = p.triangles };
                mesh.RecalculateBounds();
                mesh = Save(mesh, dir + "/" + doc.name + "_" + s.name + "_" + p.name + ".asset");
                var child = new GameObject(p.name);
                child.transform.SetParent(go.transform, false);
                child.AddComponent<MeshFilter>().sharedMesh = mesh;
                var renderer = child.AddComponent<MeshRenderer>();
                renderer.sharedMaterial = materials[p.texture];
                renderer.sortingOrder = p.order;
            }
            var pts = new Vector2[s.collider.Length / 2];
            for (int i = 0; i < pts.Length; i++) pts[i] = new Vector2(s.collider[2 * i], s.collider[2 * i + 1]);
            if (s.closed)
            {
                var poly = go.AddComponent<PolygonCollider2D>();
                poly.pathCount = 1;
                poly.SetPath(0, pts);
            }
            else go.AddComponent<EdgeCollider2D>().points = pts;
        }
        PrefabUtility.SaveAsPrefabAssetAndConnect(root, dir + "/" + doc.name + ".prefab", InteractionMode.AutomatedAction);
        AssetDatabase.SaveAssets();
        return root;
    }

    // Save writes asset to path, replacing what an earlier build wrote there.
    static T Save<T>(T asset, string path) where T : UnityEngine.Object
    {
        AssetDatabase.DeleteAsset(path);
        AssetDatabase.CreateAsset(asset, path);
        return asset;
    }
}
#endif
`

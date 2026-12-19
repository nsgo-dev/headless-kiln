package rig2d

import (
	"bytes"
	"encoding/json"
)

// UnityJSON returns the sidecar UnityScript applies: per part, its sprite rectangle on the page (pixels from the page's bottom left) and pivot at the root bone's head, the bones in that sprite's space (the root at pixels from the rectangle's bottom left, the others in their parent's space, y up, degrees counter-clockwise), and its mesh: vertices in pixels from the rectangle's bottom left, triangle indices, each region's outline as edges and, per vertex, four bone indices and weights.
func (r *Rig) UnityJSON(p Page, image string) ([]byte, error) {
	type bone struct {
		Name     string     `json:"name"`
		Parent   int        `json:"parent"`
		Position [2]float64 `json:"position"`
		Rotation float64    `json:"rotation"`
		Length   float64    `json:"length"`
	}
	type sprite struct {
		Name     string     `json:"name"`
		Rect     [4]int     `json:"rect"`
		Pivot    [2]float64 `json:"pivot"`
		Bones    []bone     `json:"bones"`
		Vertices []float64  `json:"vertices"`
		Indices  []int      `json:"indices"`
		Edges    []int      `json:"edges"`
		Weights  []float64  `json:"weights"`
	}
	type doc struct {
		Image   string   `json:"image"`
		Sprites []sprite `json:"sprites"`
	}
	fr := r.frames(true)
	o := r.Origin()
	ph := p.Image.Bounds().Dy()
	d := doc{Image: image, Sprites: []sprite{}}
	for mi, m := range r.Meshes {
		reg := p.Regions[mi]
		top := float64(m.Rect[1] + m.Rect[3])
		local := func(v Vec) (float64, float64) { return v[0] - float64(m.Rect[0]), top - v[1] }
		px, py := local(o)
		s := sprite{Name: m.Name, Rect: [4]int{reg[0], ph - reg[1] - reg[3], reg[2], reg[3]}, Pivot: [2]float64{round4(px / float64(m.Rect[2])), round4(py / float64(m.Rect[3]))}}
		for i, b := range r.Bones {
			x, y := fr[i].lx, fr[i].ly
			if b.Parent < 0 {
				x, y = local(b.Head)
			}
			s.Bones = append(s.Bones, bone{Name: b.Name, Parent: b.Parent, Position: [2]float64{round4(x), round4(y)}, Rotation: deg(fr[i].la), Length: round4(b.Length())})
		}
		for vi, v := range m.Vertices {
			x, y := local(v)
			s.Vertices = append(s.Vertices, round4(x), round4(y))
			var w [8]float64
			for k, inf := range m.Weights[vi] {
				w[2*k], w[2*k+1] = float64(inf.Bone), inf.Weight
			}
			s.Weights = append(s.Weights, w[:]...)
		}
		for _, t := range m.Triangles {
			// Reversed so the triangles run clockwise with y up, Unity's front-face winding.
			s.Indices = append(s.Indices, t[0], t[2], t[1])
		}
		// One sprite holds every region: Unity's sprite mesh takes any number of outline loops as edges, as its own geometry tools trace a sprite of several islands.
		for _, rg := range m.Regions {
			for i := range rg.Hull {
				s.Edges = append(s.Edges, rg.First+i, rg.First+(i+1)%rg.Hull)
			}
		}
		d.Sprites = append(d.Sprites, s)
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(d); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// UnityScriptName is the file name of UnityScript.
const UnityScriptName = "KilnRig2D.cs"

// UnityScript is KilnRig2D.cs, an editor script that applies UnityJSON to the page texture through the Sprite Editor's data providers: one sprite per part (Sprite Mode Multiple) pivoted at the root bone's head, its bones (ISpriteBoneDataProvider) and its weighted mesh (ISpriteMeshDataProvider), which the 2D Animation package (com.unity.2d.animation) provides. A SpriteSkin on a sprite's renderer then creates the bone transforms (Create Bones) and deforms it.
const UnityScript = `#if UNITY_EDITOR
using System;
using System.Collections.Generic;
using System.IO;
using System.Linq;
using UnityEditor;
using UnityEditor.U2D.Sprites;
using UnityEngine;
using UnityEngine.U2D;

// Applies a kiln rig2d sidecar (<name>.unity.json) to its atlas page: select the sidecar and the texture together and run Assets > Kiln > Apply Rig 2D, or call Apply from your own import step. Needs the 2D Animation package.
public static class KilnRig2D
{
    [Serializable] class Bone { public string name; public int parent; public float[] position; public float rotation; public float length; }
    [Serializable] class Sprite { public string name; public int[] rect; public float[] pivot; public Bone[] bones; public float[] vertices; public int[] indices; public int[] edges; public float[] weights; }
    [Serializable] class Doc { public string image; public Sprite[] sprites; }

    [MenuItem("Assets/Kiln/Apply Rig 2D")]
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
        Debug.Log("Kiln: rigged " + Apply(sidecar, texture) + " sprites in " + texture);
    }

    // Apply makes the texture's sprites the sidecar's parts, with their bones and weighted meshes, reimports it and returns how many sprites it rigged. Sprites of the same name keep their ids, so references to them survive.
    public static int Apply(string sidecarPath, string texturePath)
    {
        var doc = JsonUtility.FromJson<Doc>(File.ReadAllText(sidecarPath));
        var importer = (TextureImporter)AssetImporter.GetAtPath(texturePath);
        if (importer.spriteImportMode != SpriteImportMode.Multiple)
        {
            importer.textureType = TextureImporterType.Sprite;
            importer.spriteImportMode = SpriteImportMode.Multiple;
            importer.SaveAndReimport();
        }
        var factory = new SpriteDataProviderFactories();
        factory.Init();
        var provider = factory.GetSpriteEditorDataProviderFromObject(importer);
        provider.InitSpriteEditorDataProvider();
        var boneProvider = provider.GetDataProvider<ISpriteBoneDataProvider>();
        var meshProvider = provider.GetDataProvider<ISpriteMeshDataProvider>();
        if (boneProvider == null || meshProvider == null)
        {
            Debug.LogError("Kiln: rigging sprites needs the 2D Animation package (com.unity.2d.animation)");
            return 0;
        }
        var existing = provider.GetSpriteRects().ToDictionary(r => r.name);
        var rects = new List<SpriteRect>();
        foreach (var s in doc.sprites)
        {
            if (!existing.TryGetValue(s.name, out var rect)) rect = new SpriteRect { name = s.name, spriteID = GUID.Generate() };
            rect.rect = new Rect(s.rect[0], s.rect[1], s.rect[2], s.rect[3]);
            rect.alignment = SpriteAlignment.Custom;
            rect.pivot = new Vector2(s.pivot[0], s.pivot[1]);
            rects.Add(rect);
        }
        provider.SetSpriteRects(rects.ToArray());
        var names = provider.GetDataProvider<ISpriteNameFileIdDataProvider>();
        if (names != null) names.SetNameFileIdPairs(rects.Select(r => new SpriteNameFileIdPair(r.name, r.spriteID)));
        for (int i = 0; i < doc.sprites.Length; i++)
        {
            var s = doc.sprites[i];
            var id = rects[i].spriteID;
            var bones = new List<SpriteBone>();
            foreach (var b in s.bones)
            {
                bones.Add(new SpriteBone
                {
                    name = b.name,
                    guid = Hash128.Compute(b.name).ToString(),
                    parentId = b.parent,
                    position = new Vector3(b.position[0], b.position[1], 0f),
                    rotation = Quaternion.Euler(0f, 0f, b.rotation),
                    length = b.length,
                });
            }
            boneProvider.SetBones(id, bones);
            var verts = new Vertex2DMetaData[s.vertices.Length / 2];
            for (int v = 0; v < verts.Length; v++)
            {
                var w = s.weights;
                int k = 8 * v;
                verts[v] = new Vertex2DMetaData
                {
                    position = new Vector2(s.vertices[2 * v], s.vertices[2 * v + 1]),
                    boneWeight = new BoneWeight
                    {
                        boneIndex0 = (int)w[k], weight0 = w[k + 1],
                        boneIndex1 = (int)w[k + 2], weight1 = w[k + 3],
                        boneIndex2 = (int)w[k + 4], weight2 = w[k + 5],
                        boneIndex3 = (int)w[k + 6], weight3 = w[k + 7],
                    },
                };
            }
            meshProvider.SetVertices(id, verts);
            meshProvider.SetIndices(id, s.indices);
            var edges = new Vector2Int[s.edges.Length / 2];
            for (int e = 0; e < edges.Length; e++) edges[e] = new Vector2Int(s.edges[2 * e], s.edges[2 * e + 1]);
            meshProvider.SetEdges(id, edges);
        }
        provider.Apply();
        importer.SaveAndReimport();
        return doc.sprites.Length;
    }
}
#endif
`

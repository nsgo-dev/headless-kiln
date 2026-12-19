#if UNITY_EDITOR
// Builds the Kiln paths of level in the open scene from level.paths.unity.json beside this file: Tools > Kiln > Import Paths > level.
// Needs the Splines package (com.unity.splines 2.3 or later). Positions assume models from the same source were imported with a glTF importer that mirrors X (glTFast, UnityGLTF).
using System;
using System.IO;
using System.Runtime.CompilerServices;
using Unity.Mathematics;
using UnityEditor;
using UnityEditor.SceneManagement;
using UnityEngine;
using UnityEngine.Splines;

namespace Kiln
{
    public static class KilnPaths_level
    {
        [Serializable]
        public class Knot
        {
            public float[] position;
            public float[] tangentIn;
            public float[] tangentOut;
            public float[] rotation;
            public string mode;
        }

        [Serializable]
        public class Values
        {
            public string key;
            public float[] values;
        }

        [Serializable]
        public class Path
        {
            public string name;
            public bool closed;
            public Knot[] knots;
            public Values[] data;
            public float[] targets;
        }

        [Serializable]
        public class Paths
        {
            public string name;
            public Path[] splines;
        }

        [MenuItem("Tools/Kiln/Import Paths/level")]
        static void Import()
        {
            Paths data = JsonUtility.FromJson<Paths>(File.ReadAllText(System.IO.Path.Combine(Folder(), "level.paths.unity.json")));
            var root = new GameObject(data.name + "_paths");
            Undo.RegisterCreatedObjectUndo(root, "Import Kiln paths");
            foreach (Path p in data.splines)
            {
                var go = new GameObject(p.name);
                go.transform.SetParent(root.transform, false);
                var spline = new Spline();
                foreach (Knot k in p.knots)
                {
                    var knot = new BezierKnot(
                        F3(k.position),
                        F3(k.tangentIn),
                        F3(k.tangentOut),
                        new quaternion(k.rotation[0], k.rotation[1], k.rotation[2], k.rotation[3]));
                    spline.Add(knot, (TangentMode)Enum.Parse(typeof(TangentMode), k.mode));
                }
                spline.Closed = p.closed;
                foreach (Values v in p.data)
                {
                    SplineData<float> d = spline.GetOrCreateFloatData(v.key);
                    d.PathIndexUnit = PathIndexUnit.Knot;
                    for (int i = 0; i < v.values.Length; i++)
                    {
                        d.Add(new DataPoint<float>(i, v.values[i]));
                    }
                }
                if (p.targets != null && p.targets.Length > 0)
                {
                    // A camera rail's look-at point at each knot.
                    SplineData<float4> d = spline.GetOrCreateFloat4Data("target");
                    d.PathIndexUnit = PathIndexUnit.Knot;
                    for (int i = 0; i + 2 < p.targets.Length; i += 3)
                    {
                        d.Add(new DataPoint<float4>(i / 3, new float4(p.targets[i], p.targets[i + 1], p.targets[i + 2], 0f)));
                    }
                }
                go.AddComponent<SplineContainer>().Spline = spline;
            }
            Selection.activeGameObject = root;
            EditorSceneManager.MarkSceneDirty(root.scene);
            Debug.Log("Kiln paths: built " + data.splines.Length + " splines");
        }

        static float3 F3(float[] v)
        {
            return new float3(v[0], v[1], v[2]);
        }

        static string Folder([CallerFilePath] string source = "")
        {
            return System.IO.Path.GetDirectoryName(source);
        }
    }
}
#endif

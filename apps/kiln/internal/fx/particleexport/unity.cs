#if UNITY_EDITOR
// Builds the Kiln particle effects of __NAME__ from __JSON__ beside this file, each as a ParticleSystem prefab and its material in this folder: Tools > Kiln > Build Particles > __NAME__.
// Positions and directions assume models imported with a glTF importer that mirrors X (glTFast, UnityGLTF). The material uses URP's Particles/Unlit shader when the project has it, else the built-in pipeline's legacy particle shaders.
using System;
using System.IO;
using System.Runtime.CompilerServices;
using UnityEditor;
using UnityEngine;
using UnityEngine.Rendering;

namespace Kiln
{
    public static class __CLASS__
    {
        [Serializable]
        public class ShapeSpec
        {
            public string type;
            public float radius;
            public float radiusThickness;
            public float angle;
            public float randomDirection;
            public float[] position;
            public float[] direction;
            public float[] size;
        }

        [Serializable]
        public class CurveSpec
        {
            public float multiplier;
            public float[] keys;
        }

        [Serializable]
        public class FlipbookSpec
        {
            public int columns;
            public int rows;
            public float fps;
            public float startFrame;
            public bool randomStart;
        }

        [Serializable]
        public class Effect
        {
            public string name;
            public float duration;
            public bool loop;
            public bool playOnAwake;
            public int maxParticles;
            public float[] lifetime;
            public float[] speed;
            public float[] size;
            public float aspect;
            public float[] rotation;
            public float[] rotationSpeed;
            public float rate;
            public int burst;
            public string space;
            public ShapeSpec shape;
            public float[] gravity;
            public float drag;
            public float[] noise;
            public float orbital;
            public CurveSpec sizeCurve;
            public float[] colorKeys;
            public float[] alphaKeys;
            public string renderMode;
            public float lengthScale;
            public string blend;
            public float intensity;
            public string texture;
            public FlipbookSpec flipbook;
        }

        [Serializable]
        public class Effects
        {
            public string name;
            public Effect[] effects;
        }

        [MenuItem("Tools/Kiln/Build Particles/__NAME__")]
        static void Build()
        {
            string dir = Folder();
            Effects data = JsonUtility.FromJson<Effects>(File.ReadAllText(Path.Combine(dir, "__JSON__")));
            foreach (Effect e in data.effects)
            {
                BuildEffect(dir, e);
            }
            AssetDatabase.SaveAssets();
            Debug.Log("Kiln particles: built " + data.effects.Length + " prefab(s) in " + dir);
        }

        static void BuildEffect(string dir, Effect e)
        {
            Material mat = MakeMaterial(dir, e);
            var root = new GameObject(e.name);
            try
            {
                bool burstChild = e.rate > 0f && e.burst > 0;
                Configure(root, e, mat, e.rate, burstChild ? 0 : e.burst, e.loop);
                if (burstChild)
                {
                    // A burst beside a rate fires once when the effect starts, as Godot's one-shot Burst node does.
                    var child = new GameObject("Burst");
                    child.transform.SetParent(root.transform, false);
                    Configure(child, e, mat, 0f, e.burst, false);
                }
                PrefabUtility.SaveAsPrefabAsset(root, dir + "/" + e.name + ".prefab");
            }
            finally
            {
                UnityEngine.Object.DestroyImmediate(root);
            }
        }

        static void Configure(GameObject go, Effect e, Material mat, float rate, int burst, bool loop)
        {
            ParticleSystem ps = go.AddComponent<ParticleSystem>();
            ps.Stop(true, ParticleSystemStopBehavior.StopEmittingAndClear);

            ParticleSystem.MainModule main = ps.main;
            main.duration = e.duration;
            main.loop = loop;
            main.playOnAwake = e.playOnAwake;
            main.maxParticles = e.maxParticles;
            main.simulationSpace = e.space == "local" ? ParticleSystemSimulationSpace.Local : ParticleSystemSimulationSpace.World;
            main.scalingMode = ParticleSystemScalingMode.Hierarchy;
            main.startLifetime = new ParticleSystem.MinMaxCurve(e.lifetime[0], e.lifetime[1]);
            main.startSpeed = new ParticleSystem.MinMaxCurve(e.speed[0], e.speed[1]);
            if (e.aspect != 1f && e.renderMode != "stretch")
            {
                main.startSize3D = true;
                main.startSizeX = new ParticleSystem.MinMaxCurve(e.size[0], e.size[1]);
                main.startSizeY = new ParticleSystem.MinMaxCurve(e.size[0] * e.aspect, e.size[1] * e.aspect);
                main.startSizeZ = new ParticleSystem.MinMaxCurve(e.size[0], e.size[1]);
            }
            else
            {
                main.startSize = new ParticleSystem.MinMaxCurve(e.size[0], e.size[1]);
            }
            main.startRotation = new ParticleSystem.MinMaxCurve(e.rotation[0], e.rotation[1]);
            main.startColor = Color.white;
            main.gravityModifier = 0f;

            ParticleSystem.EmissionModule emission = ps.emission;
            emission.rateOverTime = rate;
            if (burst > 0)
            {
                emission.SetBursts(new[] { new ParticleSystem.Burst(0f, (short)burst) });
            }

            ParticleSystem.ShapeModule shape = ps.shape;
            shape.enabled = true;
            switch (e.shape.type)
            {
                case "sphere": shape.shapeType = ParticleSystemShapeType.Sphere; break;
                case "hemisphere": shape.shapeType = ParticleSystemShapeType.Hemisphere; break;
                case "box": shape.shapeType = ParticleSystemShapeType.Box; break;
                default: shape.shapeType = ParticleSystemShapeType.Cone; break;
            }
            shape.radius = e.shape.radius;
            shape.radiusThickness = e.shape.radiusThickness;
            shape.angle = e.shape.angle;
            shape.randomDirectionAmount = e.shape.randomDirection;
            shape.position = V(e.shape.position);
            // The shape emits along its local +Z: turn that onto the emission direction, and the box's world-axis size into the turned frame.
            Quaternion turn = Quaternion.FromToRotation(Vector3.forward, V(e.shape.direction));
            shape.rotation = turn.eulerAngles;
            if (e.shape.type == "box")
            {
                Matrix4x4 m = Matrix4x4.Rotate(Quaternion.Inverse(turn));
                Vector3 world = V(e.shape.size);
                var local = new Vector3();
                for (int i = 0; i < 3; i++)
                {
                    local[i] = Mathf.Abs(m[i, 0]) * world.x + Mathf.Abs(m[i, 1]) * world.y + Mathf.Abs(m[i, 2]) * world.z;
                }
                shape.scale = local;
            }

            if (e.gravity[0] != 0f || e.gravity[1] != 0f || e.gravity[2] != 0f)
            {
                ParticleSystem.ForceOverLifetimeModule force = ps.forceOverLifetime;
                force.enabled = true;
                force.space = ParticleSystemSimulationSpace.World;
                force.x = e.gravity[0];
                force.y = e.gravity[1];
                force.z = e.gravity[2];
            }

            if (e.drag > 0f)
            {
                ParticleSystem.LimitVelocityOverLifetimeModule limit = ps.limitVelocityOverLifetime;
                limit.enabled = true;
                limit.limit = 100000f;
                limit.dampen = 0f;
                limit.drag = e.drag;
                limit.multiplyDragByParticleSize = false;
                limit.multiplyDragByParticleVelocity = false;
            }

            if (e.noise[0] > 0f)
            {
                ParticleSystem.NoiseModule noise = ps.noise;
                noise.enabled = true;
                noise.strength = e.noise[0];
                noise.frequency = e.noise[1];
                noise.scrollSpeed = e.noise[2];
                noise.quality = ParticleSystemNoiseQuality.High;
            }

            if (e.orbital != 0f)
            {
                ParticleSystem.VelocityOverLifetimeModule velocity = ps.velocityOverLifetime;
                velocity.enabled = true;
                velocity.space = ParticleSystemSimulationSpace.Local;
                velocity.x = 0f;
                velocity.y = 0f;
                velocity.z = 0f;
                velocity.orbitalX = 0f;
                velocity.orbitalY = e.orbital;
                velocity.orbitalZ = 0f;
            }

            if (e.rotationSpeed[0] != 0f || e.rotationSpeed[1] != 0f)
            {
                ParticleSystem.RotationOverLifetimeModule spin = ps.rotationOverLifetime;
                spin.enabled = true;
                spin.z = new ParticleSystem.MinMaxCurve(e.rotationSpeed[0], e.rotationSpeed[1]);
            }

            ParticleSystem.SizeOverLifetimeModule sizeOverLife = ps.sizeOverLifetime;
            sizeOverLife.enabled = true;
            sizeOverLife.size = new ParticleSystem.MinMaxCurve(e.sizeCurve.multiplier, MakeCurve(e.sizeCurve.keys));

            ParticleSystem.ColorOverLifetimeModule colorOverLife = ps.colorOverLifetime;
            colorOverLife.enabled = true;
            colorOverLife.color = MakeGradient(e.colorKeys, e.alphaKeys);

            if (e.flipbook != null && (e.flipbook.columns > 1 || e.flipbook.rows > 1))
            {
                ParticleSystem.TextureSheetAnimationModule sheet = ps.textureSheetAnimation;
                sheet.enabled = true;
                sheet.mode = ParticleSystemAnimationMode.Grid;
                sheet.numTilesX = e.flipbook.columns;
                sheet.numTilesY = e.flipbook.rows;
                sheet.animation = ParticleSystemAnimationType.WholeSheet;
                if (e.flipbook.fps > 0f)
                {
                    sheet.timeMode = ParticleSystemAnimationTimeMode.FPS;
                    sheet.fps = e.flipbook.fps;
                }
                else
                {
                    sheet.timeMode = ParticleSystemAnimationTimeMode.Lifetime;
                    sheet.frameOverTime = new ParticleSystem.MinMaxCurve(1f, AnimationCurve.Linear(0f, 0f, 1f, 1f));
                    sheet.cycleCount = 1;
                }
                int frames = e.flipbook.columns * e.flipbook.rows;
                sheet.startFrame = e.flipbook.randomStart ? new ParticleSystem.MinMaxCurve(0f, frames - 1) : new ParticleSystem.MinMaxCurve(e.flipbook.startFrame);
            }

            ParticleSystemRenderer renderer = go.GetComponent<ParticleSystemRenderer>();
            switch (e.renderMode)
            {
                case "stretch":
                    renderer.renderMode = ParticleSystemRenderMode.Stretch;
                    renderer.lengthScale = e.lengthScale;
                    renderer.velocityScale = 0f;
                    break;
                case "vertical":
                    renderer.renderMode = ParticleSystemRenderMode.VerticalBillboard;
                    break;
                default:
                    renderer.renderMode = ParticleSystemRenderMode.Billboard;
                    break;
            }
            renderer.sortMode = e.blend == "alpha" ? ParticleSystemSortMode.Distance : ParticleSystemSortMode.None;
            renderer.sharedMaterial = mat;
        }

        // MakeMaterial saves the effect's unlit particle material beside the prefab, its blend set as URP's material inspector sets it.
        static Material MakeMaterial(string dir, Effect e)
        {
            Texture2D tex = string.IsNullOrEmpty(e.texture) ? null : AssetDatabase.LoadAssetAtPath<Texture2D>(dir + "/" + e.texture);
            if (!string.IsNullOrEmpty(e.texture) && tex == null)
            {
                Debug.LogWarning("Kiln particles: " + e.texture + " is not imported as a texture beside " + e.name);
            }
            Material mat;
            Shader urp = Shader.Find("Universal Render Pipeline/Particles/Unlit");
            if (urp != null)
            {
                mat = new Material(urp);
                bool additive = e.blend == "additive";
                bool premultiplied = e.blend == "premultiplied";
                mat.SetFloat("_Surface", 1f);
                mat.SetFloat("_Blend", additive ? 2f : premultiplied ? 1f : 0f);
                mat.SetFloat("_SrcBlend", (float)(premultiplied ? BlendMode.One : BlendMode.SrcAlpha));
                mat.SetFloat("_DstBlend", (float)(additive ? BlendMode.One : BlendMode.OneMinusSrcAlpha));
                mat.SetFloat("_ZWrite", 0f);
                mat.SetFloat("_Cull", (float)CullMode.Off);
                mat.SetOverrideTag("RenderType", "Transparent");
                mat.EnableKeyword("_SURFACE_TYPE_TRANSPARENT");
                if (premultiplied)
                {
                    mat.EnableKeyword("_ALPHAPREMULTIPLY_ON");
                }
                mat.renderQueue = (int)RenderQueue.Transparent;
                mat.SetColor("_BaseColor", new Color(e.intensity, e.intensity, e.intensity, 1f));
                if (tex != null)
                {
                    mat.SetTexture("_BaseMap", tex);
                }
            }
            else
            {
                mat = new Material(Shader.Find(e.blend == "additive" ? "Legacy Shaders/Particles/Additive" : "Legacy Shaders/Particles/Alpha Blended"));
                if (tex != null)
                {
                    mat.SetTexture("_MainTex", tex);
                }
            }
            mat.name = e.name;
            string path = dir + "/" + e.name + ".mat";
            AssetDatabase.DeleteAsset(path);
            AssetDatabase.CreateAsset(mat, path);
            return mat;
        }

        // MakeCurve is a piecewise-linear AnimationCurve from flat time, value, in and out tangent quadruples.
        static AnimationCurve MakeCurve(float[] k)
        {
            var keys = new Keyframe[k.Length / 4];
            for (int i = 0; i < keys.Length; i++)
            {
                keys[i] = new Keyframe(k[4 * i], k[4 * i + 1], k[4 * i + 2], k[4 * i + 3]);
            }
            return new AnimationCurve(keys);
        }

        // MakeGradient is a blended gradient from flat time, r, g, b and time, alpha keys, colours in sRGB.
        static Gradient MakeGradient(float[] c, float[] a)
        {
            var colors = new GradientColorKey[c.Length / 4];
            for (int i = 0; i < colors.Length; i++)
            {
                colors[i] = new GradientColorKey(new Color(c[4 * i + 1], c[4 * i + 2], c[4 * i + 3]), c[4 * i]);
            }
            var alphas = new GradientAlphaKey[a.Length / 2];
            for (int i = 0; i < alphas.Length; i++)
            {
                alphas[i] = new GradientAlphaKey(a[2 * i + 1], a[2 * i]);
            }
            var g = new Gradient();
            g.SetKeys(colors, alphas);
            return g;
        }

        // Folder is this file's folder relative to the project, where the settings file sits and the prefabs go.
        static string Folder([CallerFilePath] string source = "")
        {
            string dir = Path.GetDirectoryName(source).Replace('\\', '/');
            string project = Path.GetDirectoryName(Application.dataPath).Replace('\\', '/');
            return dir.StartsWith(project + "/") ? dir.Substring(project.Length + 1) : dir;
        }

        static Vector3 V(float[] v) { return new Vector3(v[0], v[1], v[2]); }
    }
}
#endif

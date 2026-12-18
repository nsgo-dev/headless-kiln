#if UNITY_EDITOR
// Builds the Kiln cutscene sequence __NAME__ in the open scene from __ANIM__ and __JSON__ beside this file: Tools > Kiln > Build Sequence > __NAME__.
// Keep this file, the clip, the description and the model in one folder under Assets. The camera keys assume the model is imported with an importer that mirrors X (Unity's FBX importer, glTFast, UnityGLTF) and placed at the origin, unrotated and unscaled.
using System;
using System.IO;
using System.Runtime.CompilerServices;
using UnityEditor;
using UnityEditor.Animations;
using UnityEditor.SceneManagement;
using UnityEngine;

namespace Kiln
{
    public static class __CLASS__
    {
        [Serializable]
        public class SequenceCamera
        {
            public string name;
            public string track;
            public float[] sensor;
            public float fstop;
        }

        [Serializable]
        public class Sequence
        {
            public string sequence;
            public string model;
            public string clip;
            public string anim;
            public SequenceCamera[] cameras;
        }

        [MenuItem("Tools/Kiln/Build Sequence/__NAME__")]
        static void Build()
        {
            string folder = AssetFolder();
            Sequence data = JsonUtility.FromJson<Sequence>(File.ReadAllText(Path.Combine(Folder(), "__JSON__")));
            var clip = AssetDatabase.LoadAssetAtPath<AnimationClip>(folder + "/" + data.anim);
            if (clip == null)
            {
                Debug.LogError("Kiln sequence: no AnimationClip at " + folder + "/" + data.anim);
                return;
            }

            var root = new GameObject(data.sequence + "_sequence");
            Undo.RegisterCreatedObjectUndo(root, "Build Kiln sequence");
            foreach (SequenceCamera c in data.cameras)
            {
                var go = new GameObject(c.name);
                go.transform.SetParent(root.transform, false);
                var cam = go.AddComponent<Camera>();
                cam.enabled = false;
                cam.usePhysicalProperties = true;
                cam.sensorSize = new Vector2(c.sensor[0], c.sensor[1]);
                cam.gateFit = Camera.GateFitMode.Vertical;
#if UNITY_2022_2_OR_NEWER
                if (c.fstop > 0f)
                {
                    cam.aperture = c.fstop;
                }
#endif
            }
            var controller = AnimatorController.CreateAnimatorControllerAtPathWithClip(folder + "/" + data.sequence + ".sequence.controller", clip);
            root.AddComponent<Animator>().runtimeAnimatorController = controller;

            if (!string.IsNullOrEmpty(data.model))
            {
                PlaceModel(folder, data);
            }
            Selection.activeGameObject = root;
            EditorSceneManager.MarkSceneDirty(root.scene);
            Debug.Log("Kiln sequence: built " + root.name + " with " + data.cameras.Length + " cameras");
        }

        // PlaceModel instantiates the model at the origin and plays its own clip of the sequence's name, which holds the cutscene's object animation, through an Animator Controller of its own.
        static void PlaceModel(string folder, Sequence data)
        {
            string path = folder + "/" + data.model;
            var model = AssetDatabase.LoadAssetAtPath<GameObject>(path);
            if (model == null)
            {
                Debug.LogWarning("Kiln sequence: no model at " + path + "; place it at the origin and give it an Animator playing its " + data.clip + " clip");
                return;
            }
            var instance = (GameObject)PrefabUtility.InstantiatePrefab(model);
            Undo.RegisterCreatedObjectUndo(instance, "Build Kiln sequence");
            AnimationClip modelClip = null;
            foreach (UnityEngine.Object o in AssetDatabase.LoadAllAssetsAtPath(path))
            {
                var ac = o as AnimationClip;
                if (ac != null && !ac.name.StartsWith("__preview__") && (ac.name == data.clip || ac.name.EndsWith("|" + data.clip)))
                {
                    modelClip = ac;
                    break;
                }
            }
            if (modelClip == null)
            {
                Debug.LogWarning("Kiln sequence: " + path + " has no clip named " + data.clip + "; import its animation to play the object animation");
                return;
            }
            var controller = AnimatorController.CreateAnimatorControllerAtPathWithClip(folder + "/" + data.sequence + ".model.controller", modelClip);
            var animator = instance.GetComponent<Animator>();
            if (animator == null)
            {
                animator = instance.AddComponent<Animator>();
            }
            animator.runtimeAnimatorController = controller;
        }

        static string Folder([CallerFilePath] string source = "")
        {
            return Path.GetDirectoryName(source);
        }

        // AssetFolder is this file's folder as an AssetDatabase path, Assets/...
        static string AssetFolder()
        {
            string full = Path.GetFullPath(Folder()).Replace('\\', '/');
            string assets = Path.GetFullPath(Application.dataPath).Replace('\\', '/');
            if (!full.StartsWith(assets))
            {
                throw new InvalidOperationException("Kiln sequence: keep " + full + " under " + assets);
            }
            return "Assets" + full.Substring(assets.Length);
        }
    }
}
#endif

#if UNITY_EDITOR
// Adds the Kiln reverb zones of level from level.acoustics.unity.json beside this file: Tools > Kiln > Add Reverb Zones > level.
// Positions assume the level model was imported with a glTF importer that mirrors X (glTFast, UnityGLTF). The file must sit under Assets.
// AudioReverbZone has no impulse response input: a zone's impulseResponse in level.acoustics.unity.json, written by kiln acoustics -ir, is for a convolution reverb plugin.
using System;
using System.IO;
using System.Runtime.CompilerServices;
using UnityEditor;
using UnityEditor.SceneManagement;
using UnityEngine;

namespace Kiln
{
    public static class AcousticZones_level
    {
        [Serializable]
        public class Zone
        {
            public string name;
            public float[] position;
            public float minDistance;
            public float maxDistance;
            public float decayTime;
            public float decayHFRatio;
            public float reflectionsDelay;
            public float lateDelay;
        }

        [Serializable]
        public class Data
        {
            public string level;
            public Zone[] zones;
        }

        [MenuItem("Tools/Kiln/Add Reverb Zones/level")]
        static void Add()
        {
            Data data = JsonUtility.FromJson<Data>(File.ReadAllText(Path.Combine(Folder(), "level.acoustics.unity.json")));
            var root = new GameObject(data.level + "_acoustics");
            Undo.RegisterCreatedObjectUndo(root, "Add Kiln reverb zones");
            foreach (Zone z in data.zones)
            {
                var go = new GameObject(z.name);
                go.transform.SetParent(root.transform, false);
                go.transform.localPosition = new Vector3(z.position[0], z.position[1], z.position[2]);
                var zone = go.AddComponent<AudioReverbZone>();
                zone.reverbPreset = AudioReverbPreset.User;
                zone.minDistance = z.minDistance;
                zone.maxDistance = Mathf.Max(z.maxDistance, z.minDistance);
                zone.decayTime = z.decayTime;
                zone.decayHFRatio = z.decayHFRatio;
                zone.reflectionsDelay = z.reflectionsDelay;
                zone.reverbDelay = z.lateDelay;
            }
            Selection.activeGameObject = root;
            EditorSceneManager.MarkSceneDirty(root.scene);
            Debug.Log("Kiln acoustics: added " + data.zones.Length + " reverb zones");
        }

        static string Folder([CallerFilePath] string source = "")
        {
            return Path.GetDirectoryName(source);
        }
    }
}
#endif

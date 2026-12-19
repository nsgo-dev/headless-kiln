package authormeshislands

// levelUnityScript is the editor script written beside the Unity placement file. It finds its own folder through CallerFilePath, which the C# compiler fills with the source file's path, loads each prototype as the model asset its glTF importer made (AssetDatabase.LoadAssetAtPath, https://docs.unity3d.com/ScriptReference/AssetDatabase.LoadAssetAtPath.html) and places it with PrefabUtility.InstantiatePrefab (https://docs.unity3d.com/ScriptReference/PrefabUtility.InstantiatePrefab.html), so the placements stay linked to the model. A light sits on a child turned half a turn about Y, since Unity lights shine down +Z and the scene's down -Z, as glTFast and UnityGLTF turn glTF lights. #if UNITY_EDITOR lets the file sit outside an Editor folder, beside the files it reads.
const levelUnityScript = `#if UNITY_EDITOR
// Builds the Kiln level __LEVEL__ in the open scene from __JSON__ beside this file: Tools > Kiln > Build Level > __LEVEL__.
// Import the prototype .glb files beside it with glTFast or UnityGLTF first: the placements assume a glTF importer that mirrors X.
using System;
using System.IO;
using System.Runtime.CompilerServices;
using UnityEditor;
using UnityEditor.SceneManagement;
using UnityEngine;

namespace Kiln
{
    public static class __CLASS__
    {
        [Serializable]
        public class Prototype
        {
            public string name;
            public string file;
            public int instances;
        }

        [Serializable]
        public class LightSpec
        {
            public string type;
            public float[] color;
            public float intensity;
            public float range;
            public float spotAngle;
            public float innerSpotAngle;
            public float[] areaSize;
            public bool shadows;
        }

        [Serializable]
        public class ColliderSpec
        {
            public string shape;
            public float[] center;
            public float[] rotation;
            public float[] size;
            public float radius;
            public float height;
            public string body;
            public float mass;
        }

        [Serializable]
        public class Node
        {
            public string name;
            public int parent;
            public int prototype;
            public float[] position;
            public float[] rotation;
            public float[] scale;
            public LightSpec light;
            public ColliderSpec collider;
            public string particles;
        }

        [Serializable]
        public class Level
        {
            public string level;
            public Prototype[] prototypes;
            public Node[] nodes;
        }

        [MenuItem("Tools/Kiln/Build Level/__LEVEL__")]
        static void Build()
        {
            string dir = Folder();
            Level data = JsonUtility.FromJson<Level>(File.ReadAllText(Path.Combine(dir, "__JSON__")));
            var prefabs = new GameObject[data.prototypes.Length];
            for (int i = 0; i < prefabs.Length; i++)
            {
                prefabs[i] = AssetDatabase.LoadAssetAtPath<GameObject>(dir + "/" + data.prototypes[i].file);
                if (prefabs[i] == null)
                {
                    Debug.LogError("Kiln level: " + data.prototypes[i].file + " is not imported as a model; install glTFast or UnityGLTF");
                    return;
                }
            }
            var root = new GameObject(data.level);
            Undo.RegisterCreatedObjectUndo(root, "Build Kiln level");
            var made = new Transform[data.nodes.Length];
            for (int i = 0; i < data.nodes.Length; i++)
            {
                Node n = data.nodes[i];
                GameObject go = n.prototype >= 0 ? (GameObject)PrefabUtility.InstantiatePrefab(prefabs[n.prototype]) : new GameObject();
                go.name = n.name;
                go.transform.SetParent(n.parent >= 0 ? made[n.parent] : root.transform, false);
                go.transform.localPosition = V(n.position);
                go.transform.localRotation = Q(n.rotation);
                go.transform.localScale = V(n.scale);
                if (n.light != null && !string.IsNullOrEmpty(n.light.type))
                {
                    AddLight(go, n.light);
                }
                if (n.collider != null && !string.IsNullOrEmpty(n.collider.shape))
                {
                    AddCollider(go, n.collider);
                }
                if (!string.IsNullOrEmpty(n.particles))
                {
                    AddParticles(go, dir, n.particles);
                }
                made[i] = go.transform;
            }
            Selection.activeGameObject = root;
            EditorSceneManager.MarkSceneDirty(root.scene);
            Debug.Log("Kiln level: placed " + data.nodes.Length + " objects of " + data.prototypes.Length + " prototypes");
        }

        // Folder is this file's folder relative to the project, where the placement file and the prototypes sit.
        static string Folder([CallerFilePath] string source = "")
        {
            string dir = Path.GetDirectoryName(source).Replace('\\', '/');
            string project = Path.GetDirectoryName(Application.dataPath).Replace('\\', '/');
            return dir.StartsWith(project + "/") ? dir.Substring(project.Length + 1) : dir;
        }

        static Vector3 V(float[] v) { return new Vector3(v[0], v[1], v[2]); }

        static Quaternion Q(float[] q) { return new Quaternion(q[0], q[1], q[2], q[3]); }

        static void AddLight(GameObject go, LightSpec s)
        {
            var holder = new GameObject("Light");
            holder.transform.SetParent(go.transform, false);
            holder.transform.localRotation = Quaternion.Euler(0f, 180f, 0f);
            Light light = holder.AddComponent<Light>();
            switch (s.type)
            {
                case "directional": light.type = LightType.Directional; break;
                case "spot": light.type = LightType.Spot; break;
                case "rect": light.type = LightType.Rectangle; break;
                case "disk": light.type = LightType.Disc; break;
                default: light.type = LightType.Point; break;
            }
            light.color = new Color(s.color[0], s.color[1], s.color[2]);
            light.intensity = s.intensity;
            if (s.range > 0f)
            {
                light.range = s.range;
            }
            if (s.type == "spot")
            {
                light.spotAngle = s.spotAngle;
                light.innerSpotAngle = s.innerSpotAngle;
            }
            if (s.type == "rect" || s.type == "disk")
            {
                light.areaSize = new Vector2(s.areaSize[0], s.areaSize[1]);
            }
            light.shadows = s.shadows ? LightShadows.Soft : LightShadows.None;
        }

        // AddParticles places the prefab Tools > Kiln > Build Particles > __LEVEL__ built for the object's particle emitter.
        static void AddParticles(GameObject go, string dir, string prefab)
        {
            var p = AssetDatabase.LoadAssetAtPath<GameObject>(dir + "/" + prefab);
            if (p == null)
            {
                Debug.LogWarning("Kiln level: " + prefab + " is not built; run Tools > Kiln > Build Particles > __LEVEL__ first");
                return;
            }
            var particles = (GameObject)PrefabUtility.InstantiatePrefab(p);
            particles.transform.SetParent(go.transform, false);
        }

        static void AddCollider(GameObject go, ColliderSpec s)
        {
            var holder = new GameObject("Collider");
            holder.transform.SetParent(go.transform, false);
            holder.transform.localPosition = V(s.center);
            holder.transform.localRotation = Q(s.rotation);
            Collider c;
            switch (s.shape)
            {
                case "box":
                    var box = holder.AddComponent<BoxCollider>();
                    box.size = V(s.size);
                    c = box;
                    break;
                case "sphere":
                    var sphere = holder.AddComponent<SphereCollider>();
                    sphere.radius = s.radius;
                    c = sphere;
                    break;
                default:
                    var capsule = holder.AddComponent<CapsuleCollider>();
                    capsule.radius = s.radius;
                    capsule.height = s.height;
                    capsule.direction = 1;
                    c = capsule;
                    break;
            }
            c.isTrigger = s.body == "trigger";
            if (s.body == "dynamic" || s.body == "kinematic")
            {
                Rigidbody rb = go.AddComponent<Rigidbody>();
                rb.mass = s.mass;
                rb.isKinematic = s.body == "kinematic";
            }
        }
    }
}
#endif
`

// levelUnrealScript is the editor script written beside the Unreal placement file. It imports each prototype with AssetImportTask, which picks Unreal's glTF importer for a .glb, places a Static Mesh actor with EditorActorSubsystem.spawn_actor_from_object (https://dev.epicgames.com/documentation/en-us/unreal-engine/python-api/class/EditorActorSubsystem) or, for a prototype placed past the threshold, adds a HierarchicalInstancedStaticMeshComponent to an empty actor through SubobjectDataSubsystem.add_new_subobject (https://dev.epicgames.com/documentation/en-us/unreal-engine/python-api/class/SubobjectDataSubsystem) and fills it with add_instances in world space (https://dev.epicgames.com/documentation/en-us/unreal-engine/python-api/class/InstancedStaticMeshComponent). Lights are light actors set through their light_component; groups become folders (Actor.set_folder_path), since an actor attaches only under one with a root component.
const levelUnrealScript = `"""Build the Kiln level __LEVEL__ in the open Unreal Engine 5 level.

Run with Tools > Execute Python Script, with this file beside __JSON__ and the prototype .glb files.
It imports each prototype under the content folder the placement file names, places a Static Mesh actor per placement, or draws a prototype placed more than instanceThreshold times from one Hierarchical Instanced Static Mesh component, spawns the lights and files every actor in a World Outliner folder after its groups.
"""
import json
import os

import unreal

HERE = os.path.dirname(os.path.abspath(__file__))
with open(os.path.join(HERE, "__JSON__"), encoding="utf-8") as f:
    DATA = json.load(f)
ACTORS = unreal.get_editor_subsystem(unreal.EditorActorSubsystem)
LIGHTS = {
    "directional": unreal.DirectionalLight,
    "point": unreal.PointLight,
    "spot": unreal.SpotLight,
    "rect": unreal.RectLight,
}


def transform(t):
    return unreal.Transform(
        location=unreal.Vector(*t["location"]),
        rotation=unreal.Quat(*t["rotation"]).rotator(),
        scale=unreal.Vector(*t["scale"]),
    )


def import_mesh(proto):
    task = unreal.AssetImportTask()
    task.filename = os.path.join(HERE, proto["file"])
    task.destination_path = DATA["content"] + "/" + proto["name"]
    task.automated = True
    task.replace_existing = True
    task.save = True
    unreal.AssetToolsHelpers.get_asset_tools().import_asset_tasks([task])
    meshes = [a for a in (unreal.load_asset(p) for p in task.imported_object_paths) if isinstance(a, unreal.StaticMesh)]
    if not meshes:
        raise RuntimeError("kiln level: %s imported no static mesh" % proto["file"])
    if len(meshes) > 1:
        unreal.log_warning("kiln level: %s imported %d static meshes; placing %s" % (proto["file"], len(meshes), meshes[0].get_name()))
    return meshes[0]


def file_actor(actor, name, folder):
    actor.set_actor_label(name)
    actor.set_folder_path(folder)


def spawn_instanced(mesh, proto):
    actor = ACTORS.spawn_actor_from_class(unreal.Actor, unreal.Vector(0.0, 0.0, 0.0))
    subobjects = unreal.get_engine_subsystem(unreal.SubobjectDataSubsystem)
    root = subobjects.k2_gather_subobject_data_for_instance(actor)[0]
    handle, fail = subobjects.add_new_subobject(
        unreal.AddNewSubobjectParams(parent_handle=root, new_class=unreal.HierarchicalInstancedStaticMeshComponent)
    )
    if str(fail):
        raise RuntimeError("kiln level: %s: %s" % (proto["name"], fail))
    lib = unreal.SubobjectDataBlueprintFunctionLibrary
    component = lib.get_object(lib.get_data(handle))
    component.set_static_mesh(mesh)
    component.add_instances([transform(t) for t in proto["transforms"]], False, True)
    file_actor(actor, proto["name"] + "_instances", DATA["folder"])


def spawn_light(spec):
    light = spec["light"]
    actor = ACTORS.spawn_actor_from_class(LIGHTS[light["type"]], unreal.Vector(*spec["location"]), unreal.Quat(*spec["rotation"]).rotator())
    component = actor.get_editor_property("light_component")
    component.set_light_color(unreal.LinearColor(light["color"][0], light["color"][1], light["color"][2], 1.0))
    component.set_intensity(light["intensity"])
    component.set_cast_shadows(light["shadows"])
    if light.get("range"):
        component.set_attenuation_radius(light["range"])
    if light["type"] == "spot":
        component.set_outer_cone_angle(light.get("spotAngle", 45.0))
        component.set_inner_cone_angle(light.get("innerSpotAngle", 0.0))
    if light["type"] == "rect":
        component.set_source_width(light["areaSize"][0])
        component.set_source_height(light["areaSize"][1])
    file_actor(actor, spec["name"], spec["folder"])


def build():
    meshes = [import_mesh(p) for p in DATA["prototypes"]]
    for proto, mesh in zip(DATA["prototypes"], meshes):
        if proto["instanced"]:
            spawn_instanced(mesh, proto)
    for spec in DATA["actors"]:
        if "light" in spec:
            spawn_light(spec)
            continue
        actor = ACTORS.spawn_actor_from_object(meshes[spec["prototype"]], unreal.Vector(*spec["location"]))
        actor.set_actor_transform(transform(spec), False, True)
        file_actor(actor, spec["name"], spec["folder"])
    unreal.log("kiln level: built %s from %d prototypes" % (DATA["level"], len(meshes)))


if __name__ == "__main__":
    build()
`

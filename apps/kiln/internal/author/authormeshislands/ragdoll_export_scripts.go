package authormeshislands

var ragdollUnrealManual = []string{
	"Import the model with Unreal's glTF importer as a Skeletal Mesh, select it in the Content Browser and run the script (Tools > Execute Python Script): it creates and assigns a Physics Asset with SkeletalMeshEditorSubsystem.create_physics_asset, then sets every body and constraint from this sidecar.",
	"The Python API cannot move a constraint's frame, so each joint limits the frame Unreal generates at the child bone, every Kiln range going to the bone axis nearest its own (unreal.alignment); Unreal's twist and swing limits are symmetric, so where unreal.centerDeg is not zero set the constraint's Angular Rotation Offset to it in the Physics Asset Editor.",
	"UPhysicsAsset's body setups are not in the documented Python API: when the script cannot reach them it logs each body's capsule, sphere or box and mass, to enter in the Physics Asset Editor (Body Setup > Primitives, Mass in Kg override).",
	"Bones the log lists without a body or constraint need one added in the Physics Asset Editor (Add Bodies); run the script again afterwards.",
	"Select each ignorePairs pair of bodies in the Physics Asset Editor and Disable Collision between them: they touch at rest.",
}

var ragdollUnityManual = []string{
	"The sidecar assumes a glTF importer that mirrors X (glTFast, UnityGLTF) and keeps the node names; an FBX import turns the axes differently.",
	"Put KilnRagdollImporter.cs in an Editor folder, place the model in a scene, select its root and run Tools > Kiln > Build Ragdoll, choosing this sidecar.",
	"A capsule that lies along no bone axis, or a turned box, sits on a child object named <bone>_KilnCollider, since a CapsuleCollider runs only along X, Y or Z of its own object.",
	"Bodies in ignorePairs touch at rest: call Physics.IgnoreCollision on their colliders when the ragdoll spawns, since Unity keeps no ignored pairs in a scene.",
}

var ragdollGodotManual = []string{
	"Copy this sidecar and the script into the project side by side, select the model in the FileSystem dock, set Import > Import Script to the script and reimport (Godot 4.4 or later, for PhysicalBoneSimulator3D).",
	"Call physical_bones_start_simulation() on the KilnRagdoll PhysicalBoneSimulator3D under the Skeleton3D to let the ragdoll fall.",
	"Bodies in ignorePairs touch at rest: call add_collision_exception_with between their PhysicalBone3D nodes when the scene starts, since Godot keeps no collision exceptions in a scene.",
	"Every joint is a 6DOF joint: Godot's cone joint has one symmetric swing span and a symmetric twist span, which would lose the swing ellipse and an asymmetric twist.",
}

// ragdollUnrealScript is the editor script written beside the Unreal sidecar. SkeletalMeshEditorSubsystem.create_physics_asset makes a Physics Asset as the FBX importer would (https://dev.epicgames.com/documentation/en-us/unreal-engine/python-api/class/SkeletalMeshEditorSubsystem); PhysicsAsset exposes its constraints through get_constraint_by_bone_names (https://dev.epicgames.com/documentation/en-us/unreal-engine/python-api/class/PhysicsAsset), which ConstraintInstanceBlueprintLibrary limits with set_angular_limits and set_disable_collision but cannot turn (https://dev.epicgames.com/documentation/en-us/unreal-engine/python-api/class/ConstraintInstanceBlueprintLibrary). PhysicsAsset lists no body setups in its Python API, so the script reads skeletal_body_setups as an undocumented editor property and logs the bodies for the Physics Asset Editor when it cannot; a body's agg_geom and default_instance are documented (https://dev.epicgames.com/documentation/en-us/unreal-engine/python-api/class/BodySetup), as are KSphylElem, whose Z axis is the capsule's (https://dev.epicgames.com/documentation/en-us/unreal-engine/python-api/class/KSphylElem), and BodyInstance's override_mass and mass_in_kg_override (https://dev.epicgames.com/documentation/en-us/unreal-engine/python-api/class/BodyInstance).
const ragdollUnrealScript = `"""Build an Unreal Engine 5 Physics Asset from a Kiln ragdoll.

Select the Skeletal Mesh imported from the Kiln model in the Content Browser and run with Tools > Execute Python Script, with this file beside __SIDECAR__.
It creates and assigns a Physics Asset, sets every body's primitive and mass where the Python API reaches the body setups, and limits every constraint; the Output Log lists what is left to do by hand.
"""
import json
import os

import unreal

HERE = os.path.dirname(os.path.abspath(__file__))
SIDECAR = os.path.join(HERE, "__SIDECAR__")
LIB = unreal.ConstraintInstanceBlueprintLibrary


def vec(v):
    return unreal.Vector(v[0], v[1], v[2])


def rotator(q):
    return unreal.Quat(q[0], q[1], q[2], q[3]).rotator()


def selected_mesh():
    for asset in unreal.EditorUtilityLibrary.get_selected_assets():
        if isinstance(asset, unreal.SkeletalMesh):
            return asset
    raise RuntimeError("select the Skeletal Mesh imported from the Kiln model")


def geometry(body):
    geom = unreal.KAggregateGeom()
    if body["shape"] == "capsule":
        e = unreal.KSphylElem()
        e.set_editor_property("center", vec(body["center"]))
        e.set_editor_property("rotation", rotator(body["rotation"]))
        e.set_editor_property("radius", body["radius"])
        e.set_editor_property("length", body.get("length", 0.0))
        geom.set_editor_property("sphyl_elems", [e])
    elif body["shape"] == "sphere":
        e = unreal.KSphereElem()
        e.set_editor_property("center", vec(body["center"]))
        e.set_editor_property("radius", body["radius"])
        geom.set_editor_property("sphere_elems", [e])
    else:
        e = unreal.KBoxElem()
        e.set_editor_property("center", vec(body["center"]))
        e.set_editor_property("rotation", rotator(body["rotation"]))
        e.set_editor_property("x", body["size"][0])
        e.set_editor_property("y", body["size"][1])
        e.set_editor_property("z", body["size"][2])
        geom.set_editor_property("box_elems", [e])
    return geom


def apply_bodies(asset, data):
    try:
        setups = asset.get_editor_property("skeletal_body_setups")
    except Exception as err:  # not in the documented Python API
        unreal.log_warning("Kiln ragdoll: cannot reach the body setups (%s); enter these in the Physics Asset Editor:" % err)
        for b in data["bodies"]:
            unreal.log("Kiln ragdoll: %s %s center %s rotation %s radius %s length %s size %s mass %.3f kg" % (b["bone"], b["shape"], b["center"], rotator(b["rotation"]), b.get("radius"), b.get("length"), b.get("size"), b["mass"]))
        return
    by_bone = {str(s.get_editor_property("bone_name")): s for s in setups}
    for b in data["bodies"]:
        setup = by_bone.get(b["bone"])
        if setup is None:
            unreal.log_warning("Kiln ragdoll: no body for bone %s; add one and run again" % b["bone"])
            continue
        setup.set_editor_property("agg_geom", geometry(b))
        inst = setup.get_editor_property("default_instance")
        inst.set_editor_property("override_mass", True)
        inst.set_editor_property("mass_in_kg_override", b["mass"])
        setup.set_editor_property("default_instance", inst)


def find_constraint(asset, a, b):
    for x, y in ((a, b), (b, a)):
        acc = asset.get_constraint_by_bone_names(x, y)
        parent, child = LIB.get_attached_body_names(acc)
        if str(parent) not in ("", "None") and str(child) not in ("", "None"):
            return acc
    return None


def motion(deg):
    if deg <= 0:
        return unreal.AngularConstraintMotion.ACM_LOCKED
    return unreal.AngularConstraintMotion.ACM_LIMITED


def apply_constraints(asset, data):
    for j in data["joints"]:
        acc = find_constraint(asset, j["child"], j["parent"])
        if acc is None:
            unreal.log_warning("Kiln ragdoll: no constraint between %s and %s; add one and run again" % (j["parent"], j["child"]))
            continue
        u = j["unreal"]
        LIB.set_angular_limits(acc, motion(u["swing1Deg"]), u["swing1Deg"], motion(u["swing2Deg"]), u["swing2Deg"], motion(u["twistDeg"]), u["twistDeg"])
        LIB.set_disable_collision(acc, True)
        if any(abs(c) > 1e-6 for c in u["centerDeg"]):
            unreal.log("Kiln ragdoll: %s-%s Angular Rotation Offset (twist, swing1, swing2) = %s degrees" % (j["parent"], j["child"], u["centerDeg"]))


def build():
    with open(SIDECAR, encoding="utf-8") as f:
        data = json.load(f)
    mesh = selected_mesh()
    subsystem = unreal.get_editor_subsystem(unreal.SkeletalMeshEditorSubsystem)
    asset = subsystem.create_physics_asset(mesh, True)
    apply_bodies(asset, data)
    apply_constraints(asset, data)
    unreal.EditorAssetLibrary.save_loaded_asset(asset)
    unreal.log("Kiln ragdoll: built %s from %d bodies and %d joints" % (asset.get_path_name(), len(data["bodies"]), len(data["joints"])))


if __name__ == "__main__":
    build()
`

// ragdollUnityScript is the editor script written beside the Unity sidecar. It adds a Rigidbody per body, a CapsuleCollider (center, radius, height and direction 0, 1, 2 for X, Y, Z, https://docs.unity.com/en-us/engine/current/script-reference/unityengine/capsulecollider), SphereCollider or BoxCollider, and a CharacterJoint per joint: axis is the twist axis, low and high twist limits bound it, and swing1 and swing2 limit symmetric angles about swingAxis and the axis orthogonal to both (https://docs.unity.com/en-us/engine/current/manual/physics-section/physics-overview/joints-section/class-character-joint).
const ragdollUnityScript = `#if UNITY_EDITOR
// Builds a ragdoll from a Kiln sidecar (*.ragdoll.unity.json). Put this file in an Editor folder, select the model's root in the scene and run Tools > Kiln > Build Ragdoll.
using System;
using System.Collections.Generic;
using System.IO;
using UnityEditor;
using UnityEngine;

public static class KilnRagdollImporter
{
    [Serializable]
    public class Sidecar
    {
        public int version;
        public string engine;
        public float totalMass;
        public Body[] bodies;
        public Joint[] joints;
    }

    [Serializable]
    public class Body
    {
        public string bone;
        public string shape;
        public float[] center;
        public float[] rotation;
        public float radius;
        public float height;
        public float[] size;
        public int direction;
        public float mass;
    }

    [Serializable]
    public class Joint
    {
        public string parent;
        public string child;
        public string type;
        public float[] anchor;
        public float[] twistAxis;
        public float[] swingAxis;
        public float twistMinDeg;
        public float twistMaxDeg;
        public float swing1Deg;
        public float swing2Deg;
    }

    [MenuItem("Tools/Kiln/Build Ragdoll")]
    static void Build()
    {
        GameObject root = Selection.activeGameObject;
        if (root == null)
        {
            Debug.LogError("Kiln ragdoll: select the model's root in the scene first");
            return;
        }
        string path = EditorUtility.OpenFilePanel("Kiln ragdoll sidecar", Application.dataPath, "json");
        if (string.IsNullOrEmpty(path))
        {
            return;
        }
        Apply(root, JsonUtility.FromJson<Sidecar>(File.ReadAllText(path)));
    }

    static Vector3 V(float[] v) { return new Vector3(v[0], v[1], v[2]); }

    static Quaternion Q(float[] q) { return new Quaternion(q[0], q[1], q[2], q[3]); }

    static Transform Find(Transform t, string name)
    {
        if (t.name == name)
        {
            return t;
        }
        foreach (Transform c in t)
        {
            Transform f = Find(c, name);
            if (f != null)
            {
                return f;
            }
        }
        return null;
    }

    static T Add<T>(GameObject go) where T : Component
    {
        T c = go.GetComponent<T>();
        return c != null ? c : Undo.AddComponent<T>(go);
    }

    public static void Apply(GameObject root, Sidecar data)
    {
        var bodies = new Dictionary<string, Rigidbody>();
        foreach (Body b in data.bodies)
        {
            Transform bone = Find(root.transform, b.bone);
            if (bone == null)
            {
                Debug.LogWarning("Kiln ragdoll: no bone named " + b.bone);
                continue;
            }
            Rigidbody rb = Add<Rigidbody>(bone.gameObject);
            rb.mass = b.mass;
            GameObject host = bone.gameObject;
            Vector3 center = V(b.center);
            bool onBone = b.shape == "sphere" || (b.shape == "capsule" && b.direction >= 0) || (b.shape == "box" && Quaternion.Angle(Q(b.rotation), Quaternion.identity) < 0.5f);
            if (!onBone)
            {
                host = new GameObject(b.bone + "_KilnCollider");
                Undo.RegisterCreatedObjectUndo(host, "Kiln ragdoll collider");
                host.transform.SetParent(bone, false);
                host.transform.localPosition = center;
                host.transform.localRotation = Q(b.rotation);
                center = Vector3.zero;
            }
            switch (b.shape)
            {
                case "capsule":
                    CapsuleCollider capsule = Undo.AddComponent<CapsuleCollider>(host);
                    capsule.center = center;
                    capsule.radius = b.radius;
                    capsule.height = b.height;
                    capsule.direction = onBone ? b.direction : 1;
                    break;
                case "sphere":
                    SphereCollider sphere = Undo.AddComponent<SphereCollider>(host);
                    sphere.center = center;
                    sphere.radius = b.radius;
                    break;
                default:
                    BoxCollider box = Undo.AddComponent<BoxCollider>(host);
                    box.center = center;
                    box.size = V(b.size);
                    break;
            }
            bodies[b.bone] = rb;
        }
        foreach (Joint j in data.joints)
        {
            Rigidbody child, parent;
            if (!bodies.TryGetValue(j.child, out child) || !bodies.TryGetValue(j.parent, out parent))
            {
                Debug.LogWarning("Kiln ragdoll: skipped joint " + j.parent + "-" + j.child);
                continue;
            }
            CharacterJoint cj = Add<CharacterJoint>(child.gameObject);
            cj.connectedBody = parent;
            cj.autoConfigureConnectedAnchor = true;
            cj.anchor = V(j.anchor);
            cj.axis = V(j.twistAxis);
            cj.swingAxis = V(j.swingAxis);
            cj.lowTwistLimit = new SoftJointLimit { limit = j.twistMinDeg };
            cj.highTwistLimit = new SoftJointLimit { limit = j.twistMaxDeg };
            cj.swing1Limit = new SoftJointLimit { limit = j.swing1Deg };
            cj.swing2Limit = new SoftJointLimit { limit = j.swing2Deg };
        }
        Debug.Log("Kiln ragdoll: " + bodies.Count + " bodies, " + data.joints.Length + " joints on " + root.name);
    }
}
#endif
`

// ragdollGodotScript is the post-import script written beside the Godot sidecar. It adds a PhysicalBoneSimulator3D under the Skeleton3D (https://docs.godotengine.org/en/stable/classes/class_physicalbonesimulator3d.html) with a PhysicalBone3D per body (https://docs.godotengine.org/en/stable/classes/class_physicalbone3d.html): body_offset places the body in its bone's frame (the body sits at the bone's pose times body_offset), and joint_offset turns the joint frame relative to the body, Godot keeping its origin at the bone. Each joint is a 6DOF joint whose X axis twists and whose Y and Z swing.
const ragdollGodotScript = `@tool
extends EditorScenePostImport
## Builds a ragdoll from a Kiln sidecar (__SIDECAR__ beside this script) when set as the model's Import Script.

const SIDECAR := "__SIDECAR__"


func _post_import(scene: Node) -> Object:
	var path: String = get_script().resource_path.get_base_dir().path_join(SIDECAR)
	var data: Dictionary = JSON.parse_string(FileAccess.get_file_as_string(path))
	var skeleton := _find_skeleton(scene)
	if skeleton == null:
		push_error("Kiln ragdoll: no Skeleton3D in the imported scene")
		return scene
	var sim := PhysicalBoneSimulator3D.new()
	sim.name = "KilnRagdoll"
	skeleton.add_child(sim)
	sim.owner = scene
	var bodies := {}
	for b in data["bodies"]:
		if skeleton.find_bone(b["bone"]) < 0:
			push_warning("Kiln ragdoll: no bone named " + b["bone"])
			continue
		var pb := PhysicalBone3D.new()
		pb.name = "Physical Bone " + b["bone"]
		pb.bone_name = b["bone"]
		pb.mass = b["mass"]
		pb.body_offset = Transform3D(Basis(_quat(b["rotation"])), _vec(b["center"]))
		var col := CollisionShape3D.new()
		match b["shape"]:
			"capsule":
				var c := CapsuleShape3D.new()
				c.radius = b["radius"]
				c.height = b["height"]
				col.shape = c
			"sphere":
				var s := SphereShape3D.new()
				s.radius = b["radius"]
				col.shape = s
			_:
				var x := BoxShape3D.new()
				x.size = _vec(b["size"])
				col.shape = x
		sim.add_child(pb)
		pb.owner = scene
		pb.add_child(col)
		col.owner = scene
		bodies[b["bone"]] = pb
	for j in data["joints"]:
		var pb: PhysicalBone3D = bodies.get(j["child"])
		if pb == null or not bodies.has(j["parent"]):
			continue
		pb.joint_type = PhysicalBone3D.JOINT_TYPE_6DOF
		var t := _vec(j["twistAxis"])
		var s1 := _vec(j["swingAxis"])
		var frame := Basis(t, s1, t.cross(s1))
		pb.joint_offset = Transform3D(pb.body_offset.basis.inverse() * frame, Vector3.ZERO)
		_limit(pb, "x", j["twistMinDeg"], j["twistMaxDeg"])
		_limit(pb, "y", -j["swing1Deg"], j["swing1Deg"])
		_limit(pb, "z", -j["swing2Deg"], j["swing2Deg"])
	return scene


func _limit(pb: PhysicalBone3D, axis: String, lower: float, upper: float) -> void:
	pb.set("joint_constraints/%s/angular_limit_enabled" % axis, true)
	pb.set("joint_constraints/%s/angular_limit_lower" % axis, lower)
	pb.set("joint_constraints/%s/angular_limit_upper" % axis, upper)


func _find_skeleton(n: Node) -> Skeleton3D:
	if n is Skeleton3D:
		return n
	for c in n.get_children():
		var s := _find_skeleton(c)
		if s != null:
			return s
	return null


func _vec(v: Array) -> Vector3:
	return Vector3(v[0], v[1], v[2])


func _quat(q: Array) -> Quaternion:
	return Quaternion(q[0], q[1], q[2], q[3])
`

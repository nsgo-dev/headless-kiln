package physprop

// buoyancyManuals are the steps that carry a body's buoyancy into each engine, whose files add none.
var buoyancyManuals = map[string]string{
	"unity":  "Each floating body's buoyancy.pontoons are float points: apply at each, every FixedUpdate, its forceShare of the displaced water's weight (force, newtons, at the waterline) scaled by how deep it sits against its radius, as a water system's float-point script does.",
	"unreal": "Add a BuoyancyComponent (Water plugin) to each floating body with one pontoon per buoyancy.pontoons entry, at its position relative to the body and with its radius; Unreal derives the force from each pontoon's immersion.",
	"godot":  "Each floating body's buoyancy.pontoons are probe points: apply at each, in _physics_process, its forceShare of the displaced water's weight scaled by how deep it sits against its radius.",
}

// breakManuals are the steps that make a joint with breakForce or breakTorque breakable in each engine whose files leave it out.
var breakManuals = map[string]string{
	"unreal": "A joint's breakForce and breakTorque (SI) are not applied: tick Linear Breakable and Angular Breakable on its constraint and set the thresholds, which Unreal takes in its own units.",
	"godot":  "Godot's joints do not break: watch the joint's load in a script and free the joint node past breakForce or breakTorque.",
}

// manuals are the steps each engine's files cannot take themselves, written into its sidecar.
var manuals = map[string][]string{
	"unity": {
		"The sidecar assumes a glTF importer that mirrors X (glTFast, UnityGLTF) and keeps the node names; an FBX import turns the axes differently.",
		"Put KilnPhysPropImporter.cs in an Editor folder, place the model in a scene, select its root and run Tools > Kiln > Apply Physics Props, choosing this sidecar: each body gets a Rigidbody with its mass, centre of mass and inertia and convex MeshColliders, each static node a MeshCollider, and each joint a HingeJoint, a ConfigurableJoint (sliders) or a FixedJoint.",
		"Spring stiffness and damping are SI per radian or metre; Unity's hinge spring is per degree, so check a sprung hinge's feel in play mode.",
	},
	"unreal": {
		"Import the model into a level at its origin with Unreal's glTF importer, so each node becomes an actor labelled with its name, and run the script (Tools > Execute Python Script): the sidecar's positions are the model's own.",
		"Each body's static mesh component simulates physics with the sidecar's mass; Unreal computes the centre of mass and inertia from the simple collision, so the script moves the centre of mass by the difference and logs the inertia, which Unreal only scales (Inertia Tensor Scale).",
		"Each joint becomes a PhysicsConstraintActor at its pivot with its X axis along the joint axis; Unreal's twist and linear limits are symmetric, so the script sets the half range and an Angular Rotation Offset or a moved second frame for the middle.",
		"Forces and spring constants are SI; Unreal's constraint drives take its own units, so tune strong drives in the editor.",
	},
	"godot": {
		"Open the .physprop.tscn written beside this sidecar; it instances the model, which must sit at the path its ext_resource names, and gives each body a RigidBody3D whose RemoteTransform3D moves the imported node.",
		"Godot takes inertia along the body's own axes only, so a body whose principal axes are turned keeps the diagonal of its tensor in them.",
		"HingeJoint3D has no spring and SliderJoint3D no motor or spring; static nodes get no collider, so give the frame one with the importer's Physics options or a -col suffix.",
		"Check a limited hinge swings the way the limits expect: Godot measures the angle of node_a, the body, against node_b or the world.",
	},
}

// unityScript reads the Unity sidecar and adds Rigidbody (mass, centerOfMass, inertiaTensor, inertiaTensorRotation; https://docs.unity3d.com/ScriptReference/Rigidbody.html), MeshCollider, HingeJoint (limits, motor, spring; https://docs.unity3d.com/ScriptReference/HingeJoint.html), ConfigurableJoint (https://docs.unity3d.com/ScriptReference/ConfigurableJoint.html) and FixedJoint components, with the joints' breakForce and breakTorque. ConfigurableJoint's linear limit is symmetric about its connected anchor, so the script moves the connected anchor to the middle of the range; it drives toward the negated targetPosition and targetVelocity, so it negates them.
const unityScript = `#if UNITY_EDITOR
// Applies Kiln physics props (*.physprop.unity.json). Put this file in an Editor folder, select the model's root in the scene and run Tools > Kiln > Apply Physics Props.
using System;
using System.IO;
using UnityEditor;
using UnityEngine;

public static class KilnPhysPropImporter
{
    [Serializable]
    public class Sidecar
    {
        public int version;
        public string engine;
        public Body[] bodies;
        public Joint[] joints;
        public string[] statics;
    }

    [Serializable]
    public class Body
    {
        public string node;
        public float mass;
        public float[] centerOfMass;
        public float[] inertiaDiagonal;
        public float[] inertiaRotation;
        public string[] colliders;
    }

    [Serializable]
    public class Drive
    {
        public float velocity;
        public float maxForce;
        public float damping;
        public float stiffness;
        public float target;
    }

    [Serializable]
    public class Joint
    {
        public string name;
        public string type;
        public string node;
        public string to;
        public float[] pivot;
        public float[] axis;
        public float[] limits;
        public float center;
        public float half;
        public Drive motor;
        public Drive spring;
        public float breakForce;
        public float breakTorque;
    }

    static Vector3 V(float[] a) { return new Vector3(a[0], a[1], a[2]); }

    static Transform Find(Transform root, string name)
    {
        if (root.name == name) return root;
        foreach (Transform child in root)
        {
            Transform t = Find(child, name);
            if (t != null) return t;
        }
        return null;
    }

    static Transform Need(Transform root, string name)
    {
        Transform t = Find(root, name);
        if (t == null) throw new Exception("Kiln physics props: no node named " + name + " under " + root.name);
        return t;
    }

    static void AddMeshCollider(Transform t, bool convex)
    {
        MeshFilter mf = t.GetComponent<MeshFilter>();
        if (mf == null) return;
        MeshCollider mc = Undo.AddComponent<MeshCollider>(t.gameObject);
        mc.sharedMesh = mf.sharedMesh;
        mc.convex = convex;
    }

    [MenuItem("Tools/Kiln/Apply Physics Props")]
    static void Apply()
    {
        GameObject sel = Selection.activeGameObject;
        if (sel == null)
        {
            Debug.LogError("Kiln physics props: select the model's root in the scene first");
            return;
        }
        string path = EditorUtility.OpenFilePanel("Kiln physics props sidecar", Application.dataPath, "json");
        if (string.IsNullOrEmpty(path)) return;
        Sidecar sc = JsonUtility.FromJson<Sidecar>(File.ReadAllText(path));
        Transform root = sel.transform;
        // Values are in the model's space: the root's transform places them in the scene.
        foreach (Body b in sc.bodies)
        {
            Transform t = Need(root, b.node);
            Rigidbody rb = t.GetComponent<Rigidbody>();
            if (rb == null) rb = Undo.AddComponent<Rigidbody>(t.gameObject);
            foreach (string c in b.colliders) AddMeshCollider(Need(root, c), true);
            rb.mass = b.mass;
            rb.centerOfMass = t.InverseTransformPoint(root.TransformPoint(V(b.centerOfMass)));
            rb.inertiaTensor = V(b.inertiaDiagonal);
            Quaternion q = new Quaternion(b.inertiaRotation[0], b.inertiaRotation[1], b.inertiaRotation[2], b.inertiaRotation[3]);
            rb.inertiaTensorRotation = Quaternion.Inverse(t.rotation) * root.rotation * q;
        }
        foreach (string s in sc.statics) AddMeshCollider(Need(root, s), false);
        foreach (Joint j in sc.joints)
        {
            Transform t = Need(root, j.node);
            Rigidbody other = string.IsNullOrEmpty(j.to) ? null : Need(root, j.to).GetComponent<Rigidbody>();
            Vector3 pivot = root.TransformPoint(V(j.pivot));
            Vector3 axis = root.TransformDirection(V(j.axis)).normalized;
            bool limited = j.limits != null && j.limits.Length == 2;
            UnityEngine.Joint made;
            if (j.type == "hinge")
            {
                HingeJoint h = Undo.AddComponent<HingeJoint>(t.gameObject);
                made = h;
                h.connectedBody = other;
                h.anchor = t.InverseTransformPoint(pivot);
                h.axis = t.InverseTransformDirection(axis);
                if (limited)
                {
                    h.useLimits = true;
                    h.limits = new JointLimits { min = j.limits[0], max = j.limits[1] };
                }
                if (j.motor != null && j.motor.maxForce > 0)
                {
                    h.useMotor = true;
                    h.motor = new JointMotor { targetVelocity = j.motor.velocity, force = j.motor.maxForce };
                }
                if (j.spring != null && j.spring.stiffness > 0)
                {
                    h.useSpring = true;
                    h.spring = new JointSpring { spring = j.spring.stiffness, damper = j.spring.damping, targetPosition = j.spring.target };
                }
            }
            else if (j.type == "slider")
            {
                ConfigurableJoint c = Undo.AddComponent<ConfigurableJoint>(t.gameObject);
                made = c;
                c.connectedBody = other;
                c.anchor = t.InverseTransformPoint(pivot);
                c.axis = t.InverseTransformDirection(axis);
                Vector3 side = Vector3.Cross(axis, Mathf.Abs(axis.y) > 0.9f ? Vector3.forward : Vector3.up).normalized;
                c.secondaryAxis = t.InverseTransformDirection(side);
                c.xMotion = limited ? ConfigurableJointMotion.Limited : ConfigurableJointMotion.Free;
                c.yMotion = ConfigurableJointMotion.Locked;
                c.zMotion = ConfigurableJointMotion.Locked;
                c.angularXMotion = ConfigurableJointMotion.Locked;
                c.angularYMotion = ConfigurableJointMotion.Locked;
                c.angularZMotion = ConfigurableJointMotion.Locked;
                c.autoConfigureConnectedAnchor = false;
                Vector3 middle = pivot + axis * (limited ? j.center : 0f);
                c.connectedAnchor = other != null ? other.transform.InverseTransformPoint(middle) : middle;
                if (limited) c.linearLimit = new SoftJointLimit { limit = j.half };
                if (j.motor != null && j.motor.maxForce > 0)
                {
                    float damping = j.motor.damping > 0 ? j.motor.damping : j.motor.maxForce;
                    c.xDrive = new JointDrive { positionDamper = damping, maximumForce = j.motor.maxForce };
                    c.targetVelocity = new Vector3(-j.motor.velocity, 0, 0);
                }
                if (j.spring != null && j.spring.stiffness > 0)
                {
                    c.xDrive = new JointDrive { positionSpring = j.spring.stiffness, positionDamper = j.spring.damping, maximumForce = float.MaxValue };
                    c.targetPosition = new Vector3(-j.spring.target, 0, 0);
                }
            }
            else
            {
                FixedJoint f = Undo.AddComponent<FixedJoint>(t.gameObject);
                made = f;
                f.connectedBody = other;
            }
            if (j.breakForce > 0) made.breakForce = j.breakForce;
            if (j.breakTorque > 0) made.breakTorque = j.breakTorque;
        }
        Debug.Log("Kiln physics props: " + sc.bodies.Length + " bodies and " + sc.joints.Length + " joints on " + root.name);
    }
}
#endif
`

// unrealScript applies the Unreal sidecar to a level the model was imported into. It uses PrimitiveComponent's set_simulate_physics, set_mass_override_in_kg, get_center_of_mass and set_center_of_mass (https://dev.epicgames.com/documentation/en-us/unreal-engine/python-api/class/PrimitiveComponent) and PhysicsConstraintComponent's limit and drive setters (https://dev.epicgames.com/documentation/en-us/unreal-engine/python-api/class/PhysicsConstraintComponent); a constraint's twist axis is its X axis and its limits are symmetric.
const unrealScript = `"""Apply Kiln physics props to a model imported into an Unreal Engine 5 level.

Import the model into the level at its origin with the glTF importer, then run with Tools > Execute Python Script, with this file beside __SIDECAR__.
Every body's actor simulates physics with its mass, and every joint becomes a PhysicsConstraintActor at its pivot whose X axis runs along the joint axis.
"""
import json
import os

import unreal

HERE = os.path.dirname(os.path.abspath(__file__))
SIDECAR = os.path.join(HERE, "__SIDECAR__")


def vec(a):
    return unreal.Vector(a[0], a[1], a[2])


def find_actors():
    actors = {}
    for actor in unreal.EditorLevelLibrary.get_all_level_actors():
        actors.setdefault(actor.get_actor_label(), actor)
    return actors


def need(actors, name):
    if name not in actors:
        raise RuntimeError("no actor labelled %s: import the model into the level first" % name)
    return actors[name]


def component(actor):
    comp = actor.get_component_by_class(unreal.StaticMeshComponent)
    if comp is None:
        raise RuntimeError("%s has no static mesh component" % actor.get_actor_label())
    return comp


def main():
    with open(SIDECAR, encoding="utf-8") as f:
        data = json.load(f)
    actors = find_actors()
    for body in data["bodies"]:
        comp = component(need(actors, body["node"]))
        comp.set_mobility(unreal.ComponentMobility.MOVABLE)
        comp.set_simulate_physics(True)
        comp.set_mass_override_in_kg(mass_in_kg=body["mass"], override_mass=True)
        want = vec(body["centerOfMass"])
        comp.set_center_of_mass(want - comp.get_center_of_mass())
        unreal.log("Kiln: %s mass %g kg, principal inertia %s kg*cm^2" % (body["node"], body["mass"], body["inertiaDiagonal"]))
    locked = unreal.LinearConstraintMotion.LCM_LOCKED
    for joint in data["joints"]:
        actor1 = need(actors, joint["node"])
        actor2 = need(actors, joint["to"]) if joint.get("to") else None
        rot = unreal.MathLibrary.make_rot_from_x(vec(joint["axis"]))
        constraint = unreal.EditorLevelLibrary.spawn_actor_from_class(unreal.PhysicsConstraintActor, vec(joint["pivot"]), rot)
        constraint.set_actor_label(joint["name"])
        comp = constraint.constraint_comp
        comp.set_editor_property("constraint_actor1", actor1)
        comp.set_editor_property("constraint_actor2", actor2)
        limits = joint.get("limits")
        if joint["type"] == "hinge":
            for axis in ("x", "y", "z"):
                getattr(comp, "set_linear_%s_limit" % axis)(locked, 0.0)
            comp.set_angular_swing1_limit(unreal.AngularConstraintMotion.ACM_LOCKED, 0.0)
            comp.set_angular_swing2_limit(unreal.AngularConstraintMotion.ACM_LOCKED, 0.0)
            if limits:
                comp.set_angular_twist_limit(unreal.AngularConstraintMotion.ACM_LIMITED, joint["half"])
                instance = comp.get_editor_property("constraint_instance")
                instance.set_editor_property("angular_rotation_offset", unreal.Rotator(roll=joint["center"], pitch=0.0, yaw=0.0))
                comp.set_editor_property("constraint_instance", instance)
            else:
                comp.set_angular_twist_limit(unreal.AngularConstraintMotion.ACM_FREE, 0.0)
            motor = joint.get("motor")
            if motor:
                comp.set_angular_drive_mode(unreal.AngularDriveMode.TWIST_AND_SWING)
                comp.set_angular_velocity_drive_twist_and_swing(True, False)
                comp.set_angular_velocity_target(unreal.Vector(motor["velocity"] / 360.0, 0.0, 0.0))
                comp.set_angular_drive_params(0.0, motor.get("damping") or motor["maxForce"], motor["maxForce"])
            spring = joint.get("spring")
            if spring:
                comp.set_angular_drive_mode(unreal.AngularDriveMode.TWIST_AND_SWING)
                comp.set_angular_orientation_drive_twist_and_swing(True, False)
                comp.set_angular_orientation_target(unreal.Rotator(roll=spring.get("target", 0.0), pitch=0.0, yaw=0.0))
                comp.set_angular_drive_params(spring["stiffness"], spring.get("damping", 0.0), 0.0)
        elif joint["type"] == "slider":
            comp.set_linear_y_limit(locked, 0.0)
            comp.set_linear_z_limit(locked, 0.0)
            for swing in ("swing1", "swing2", "twist"):
                getattr(comp, "set_angular_%s_limit" % swing)(unreal.AngularConstraintMotion.ACM_LOCKED, 0.0)
            if limits:
                comp.set_linear_x_limit(unreal.LinearConstraintMotion.LCM_LIMITED, joint["half"])
                # The limit is symmetric about the second frame: move it to the middle of the range.
                middle = vec(joint["pivot"]) + vec(joint["axis"]) * joint["center"]
                if actor2 is not None:
                    middle = actor2.get_actor_transform().inverse_transform_location(middle)
                comp.set_constraint_reference_position(unreal.ConstraintFrame.FRAME2, middle)
            else:
                comp.set_linear_x_limit(unreal.LinearConstraintMotion.LCM_FREE, 0.0)
            motor = joint.get("motor")
            if motor:
                comp.set_linear_velocity_drive(True, False, False)
                comp.set_linear_velocity_target(unreal.Vector(motor["velocity"], 0.0, 0.0))
                comp.set_linear_drive_params(0.0, motor.get("damping") or motor["maxForce"], motor["maxForce"])
            spring = joint.get("spring")
            if spring:
                comp.set_linear_position_drive(True, False, False)
                comp.set_linear_position_target(unreal.Vector(spring.get("target", 0.0), 0.0, 0.0))
                comp.set_linear_drive_params(spring["stiffness"], spring.get("damping", 0.0), 0.0)
        else:
            for axis in ("x", "y", "z"):
                getattr(comp, "set_linear_%s_limit" % axis)(locked, 0.0)
            for swing in ("swing1", "swing2", "twist"):
                getattr(comp, "set_angular_%s_limit" % swing)(unreal.AngularConstraintMotion.ACM_LOCKED, 0.0)
        comp.set_disable_collision(True)
    unreal.log("Kiln: applied %d bodies and %d joints" % (len(data["bodies"]), len(data["joints"])))


main()
`

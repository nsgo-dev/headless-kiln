"""Place the Kiln paths of level in the open Unreal Engine 5 level as spline actors.

Run it in the Unreal Editor (5.x, Python Editor Script Plugin enabled, as it ships) from the Output Log's Python console:

    py "<dir>/level.paths.unreal.py"

The description is the .json with this script's stem (level.paths.unreal.json) unless a .json path is given; a World Outliner folder may follow it (default from the description). Each path becomes an actor labelled after it whose root is a SplineComponent, with every point's position, tangents, up vector, scale and point type, closed when the path loops; the actor is tagged kiln_path and key:value for each of the path's attributes. Per-point width, look-at targets and gameplay data stay in the description, indexed like the spline's points. The points assume models from the same source were imported with Unreal's default axis conversion and placed at the origin, unrotated and unscaled.
"""

import json
import os
import sys

import unreal


def parse_args(argv):
    sidecar = os.path.splitext(os.path.abspath(__file__))[0] + ".json"
    folder = None
    for arg in argv:
        if arg.lower().endswith(".json"):
            sidecar = arg
        else:
            folder = arg.strip("/")
    return sidecar, folder


def vector(v):
    return unreal.Vector(v[0], v[1], v[2])


def add_spline(actor):
    subobjects = unreal.get_engine_subsystem(unreal.SubobjectDataSubsystem)
    root = subobjects.k2_gather_subobject_data_for_instance(actor)[0]
    handle, fail = subobjects.add_new_subobject(unreal.AddNewSubobjectParams(parent_handle=root, new_class=unreal.SplineComponent))
    if str(fail):
        raise RuntimeError("kiln paths: %s: %s" % (actor.get_actor_label(), fail))
    lib = unreal.SubobjectDataBlueprintFunctionLibrary
    return lib.get_object(lib.get_data(handle))


def place(spec, folder):
    actors = unreal.get_editor_subsystem(unreal.EditorActorSubsystem)
    actor = actors.spawn_actor_from_class(unreal.Actor, unreal.Vector(0.0, 0.0, 0.0))
    actor.set_actor_label(spec["name"])
    spline = add_spline(actor)
    local = unreal.SplineCoordinateSpace.LOCAL
    spline.clear_spline_points(False)
    for p in spec["points"]:
        spline.add_spline_point(vector(p["position"]), local, False)
    for i, p in enumerate(spec["points"]):
        if p["type"] == "linear":
            spline.set_spline_point_type(i, unreal.SplinePointType.LINEAR, False)
        else:
            # Setting the tangents makes the point CurveCustomTangent.
            spline.set_tangents_at_spline_point(i, vector(p["arriveTangent"]), vector(p["leaveTangent"]), local, False)
        spline.set_up_vector_at_spline_point(i, vector(p["up"]), local, False)
        spline.set_scale_at_spline_point(i, vector(p["scale"]), False)
    spline.set_closed_loop(spec["closed"], False)
    spline.update_spline()
    tags = ["kiln_path"] + ["%s:%s" % (k, v) for k, v in sorted(spec["attributes"].items())]
    actor.set_editor_property("tags", [unreal.Name(t) for t in tags])
    actor.set_folder_path(folder)


def main(argv):
    sidecar, folder = parse_args(argv)
    with open(sidecar, encoding="utf-8") as f:
        data = json.load(f)
    folder = folder or data["folder"]
    for spec in data["splines"]:
        place(spec, folder)
    unreal.log("kiln paths: placed %d splines from %s" % (len(data["splines"]), os.path.basename(sidecar)))


main(sys.argv[1:])

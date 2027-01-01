# Builds testdata/liquid_push_<suffix>.blend, an unbaked liquid tank whose board, a collision effector, is lifted by its own action while the cart it is parented to carries it along the tank.
#
#   timeout 300 Blender -b --factory-startup --disable-autoexec --python make_liquid.py -- <blendsim testdata dir> <suffix>
import bpy
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

blendscrub.install()
OUT, SUFFIX = sys.argv[-2:]
bpy.ops.wm.read_factory_settings(use_empty=True); sc=bpy.context.scene; sc.render.fps=24; sc.frame_start=1; sc.frame_end=24
def box(name,loc,size):
    bpy.ops.mesh.primitive_cube_add(size=1,location=loc); o=bpy.context.object; o.name=name; o.scale=size
    bpy.ops.object.transform_apply(location=False,rotation=False,scale=True); return o
dom=box('Tank',(0,0,.5),(2,1,1)); liq=box('Water',(0,0,.15),(1.999,.998,.3)); board=box('Board',(0,0,.25),(.15,.6,.5))
bpy.ops.object.empty_add(location=(.4,0,0)); cart=bpy.context.object; cart.name='Cart'; board.parent=cart; board.location=(0,0,.25)
for fr,x in ((5,.4),(17,-.4)): cart.location.x=x; cart.keyframe_insert('location',index=0,frame=fr)
for fr,z in ((5,.25),(17,.35)): board.location.z=z; board.keyframe_insert('location',index=2,frame=fr)
m=dom.modifiers.new('f','FLUID'); m.fluid_type='DOMAIN'; d=m.domain_settings; d.domain_type='LIQUID'; d.resolution_max=16; d.cache_frame_start=5; d.cache_frame_end=16
m=liq.modifiers.new('f','FLUID'); m.fluid_type='FLOW'; m.flow_settings.flow_type='LIQUID'; m.flow_settings.flow_behavior='GEOMETRY'
m=board.modifiers.new('f','FLUID'); m.fluid_type='EFFECTOR'; m.effector_settings.effector_type='COLLISION'
path = os.path.join(OUT, "liquid_push_%s.blend" % SUFFIX)
bpy.ops.wm.save_as_mainfile(filepath=path, compress=True)

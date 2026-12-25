# Builds testdata/linkedup_b52.blend, whose files are linked from folders beside the one the .blend is in: a quad with the image //../textures/brick.png, a quad whose image is named by the same path without //, a text object in the font //../fonts/Go-Regular.ttf and a speaker with the sound //../sounds/tone.wav. None is packed; the tests write the files.
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_linkedup_fixtures.py -- <testdata dir> <Go-Regular.ttf>
import bpy
import os
import sys
import wave

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

OUT, FONT = sys.argv[sys.argv.index("--") + 1 :][:2]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
sc = bpy.context.scene
tmp = bpy.app.tempdir

for i, (name, path) in enumerate((("brick", "//../textures/brick.png"), ("unmarked", "../textures/brick.png"))):
    file = os.path.join(tmp, name + ".png")
    img = bpy.data.images.new(name, 4, 4)
    img.filepath_raw, img.file_format = file, "PNG"
    img.save()
    bpy.data.images.remove(img)
    img = bpy.data.images.load(file)
    img.name = name
    mat = bpy.data.materials.new(name)
    mat.use_nodes = True
    nt = mat.node_tree
    t = nt.nodes.new("ShaderNodeTexImage")
    t.image = img
    nt.links.new(t.outputs["Color"], nt.nodes["Principled BSDF"].inputs["Base Color"])
    me = bpy.data.meshes.new(name)
    me.from_pydata([(3 * i, 0, 0), (3 * i + 2, 0, 0), (3 * i + 2, 2, 0), (3 * i, 2, 0)], [], [(0, 1, 2, 3)])
    me.uv_layers.new(name="UVMap")
    me.materials.append(mat)
    sc.collection.objects.link(bpy.data.objects.new(name, me))
    img.filepath_raw = path

cu = bpy.data.curves.new("label", "FONT")
cu.body = "Kiln"
cu.font = bpy.data.fonts.load(FONT)
cu.font.filepath = "//../fonts/Go-Regular.ttf"
sc.collection.objects.link(bpy.data.objects.new("label", cu))

tone = os.path.join(tmp, "tone.wav")
with wave.open(tone, "wb") as f:
    f.setnchannels(1)
    f.setsampwidth(2)
    f.setframerate(8000)
    f.writeframes(bytes(1600))
sd = bpy.data.speakers.new("speaker")
sd.sound = bpy.data.sounds.load(tone)
sd.sound.filepath = "//../sounds/tone.wav"
sc.collection.objects.link(bpy.data.objects.new("speaker", sd))

# Loading files points the workspaces' file browsers at their directories; they are pointed back at the file's own.
for screen in bpy.data.screens:
    for area in screen.areas:
        for space in area.spaces:
            if space.type == "FILE_BROWSER" and space.params:
                space.params.directory = b"//"

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "linkedup_b52.blend"), compress=True, relative_remap=False)

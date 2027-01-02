"""Draw every surface kiln lays on a plain block and ball, and a few houses, as one labelled sheet.

  python3 eval/surfaces/sheet.py kiln out/surfaces                     everything, in out/surfaces/sheet.png
  python3 eval/surfaces/sheet.py ./kiln out/after marble s-wood h-slate_roof   only these

Draw it with the binary from before a change to a surface and with the one from after it, and put both sheets in the pull request: what matters is how each reads at the distance of a whole model. Names without a prefix are materials of a cad model, which kiln review dresses by their names; s- marks the surfaces of a sculpt, o- a thing sculpted of one, c- the coats dirt, dust, grime and wear at an amount of 0.2 on it beside a clean one, h- a house whose roof has that name, and t- a texture of kiln gen tex as it comes. Needs ImageMagick's montage for the sheet.
"""

import argparse
import pathlib
import subprocess
import sys

# A name, its colour, roughness and metalness, and how many times larger than half a metre the block is.
MATERIALS = [
    ("cloth_fabric", "#8a5a4a", 0.9, 0, 1), ("wool_knit", "#c9b79a", 0.95, 0, 1), ("denim", "#35507a", 0.9, 0, 1),
    ("canvas", "#c8bb9c", 0.9, 0, 1), ("felt", "#3f6b4a", 0.95, 0, 1), ("leather", "#7a4a2c", 0.55, 0, 1),
    ("rawhide", "#a8875e", 0.7, 0, 1), ("painted_metal", "#b8402e", 0.45, 0, 1), ("brushed_steel", "#b4b7ba", 0.4, 1, 1),
    ("chrome", "#d5d7da", 0.1, 1, 1), ("cast_iron", "#4a4c50", 0.6, 1, 1), ("rusty_steel", "#7a5f50", 0.7, 1, 1),
    ("gold", "#d9a84a", 0.25, 1, 1), ("plastic", "#e0b02a", 0.4, 0, 1), ("rubber", "#2b2c2e", 0.8, 0, 1),
    ("ceramic", "#dfe3e0", 0.15, 0, 1), ("terracotta", "#b5643e", 0.8, 0, 1), ("plaster", "#e4ddd0", 0.9, 0, 3),
    ("concrete", "#9a9a96", 0.85, 0, 3), ("stone", "#8d8a82", 0.85, 0, 3), ("marble", "#e6e3de", 0.2, 0, 1),
    ("brick", "#9a4d38", 0.85, 0, 3), ("stone_wall", "#9b9484", 0.9, 0, 3), ("floor_tiles", "#8fa6a8", 0.35, 0, 3),
    ("oak_wood", "#a87a4a", 0.7, 0, 1), ("painted_wood", "#5f8f9a", 0.6, 0, 1), ("bark", "#5f4a38", 0.95, 0, 1),
    ("rope", "#b59a6a", 0.9, 0, 1), ("wicker", "#b08a58", 0.8, 0, 1), ("straw", "#c9a85a", 0.95, 0, 3),
    ("sand", "#d8bf8c", 0.95, 0, 3), ("snow", "#f2f5f8", 0.8, 0, 3), ("grass", "#5c8a3a", 0.9, 0, 3),
    ("moss", "#5a6e2e", 0.95, 0, 3), ("soil", "#5a432f", 0.95, 0, 3), ("skin", "#d9a583", 0.55, 0, 1),
]
SCULPTED = ["stone", "cracked-stone", "mossy-stone", "hide", "scaly-hide", "skin", "horn", "bone", "bark", "wood", "moss", "leather", "cloth", "velvet", "straw", "wicker", "metal", "painted-metal", "rusty-metal", "glaze"]
# A roof, its colour and roughness, and the walls below it with theirs.
HOUSES = [
    ("roof_tiles", "#b5573a", 0.8, "stucco", "#e2d8c4", 0.9), ("slate_roof", "#555c66", 0.7, "brick", "#9a4d38", 0.85),
    ("cedar_shingles", "#8a6a48", 0.85, "stone_wall", "#9b9484", 0.9), ("thatch", "#c2a565", 0.95, "render", "#d9c7a0", 0.9),
]
# Things whose surface follows their shape: their material and primitives.
THINGS = {
    "hat": ("straw", """
- {shape: ellipsoid, material: m, pos: [0, .01, 0], radii: [.24, .03, .24]}
- {shape: tube, material: m, k: .012, points: [{pos: [0, .01, 0], radius: .11}, {pos: [0, .09, 0], radius: .095}]}
- {shape: ellipsoid, material: m, k: .01, pos: [0, .1, 0], radii: [.095, .035, .095]}
"""),
    "basket": ("wicker", """
- {shape: tube, material: m, section: ellipse, points: [{pos: [0, 0, 0], radius: .11, width: .03}, {pos: [0, .22, 0], radius: .15, width: .04}]}
- {shape: tube, op: subtract, material: m, section: ellipse, points: [{pos: [0, .02, 0], radius: .09, width: .03}, {pos: [0, .3, 0], radius: .15, width: .04}]}
- {shape: tube, material: m, points: [{pos: [-.17, .2, 0], radius: .014}, {pos: [-.12, .36, 0], radius: .014}, {pos: [0, .42, 0], radius: .014}, {pos: [.12, .36, 0], radius: .014}, {pos: [.17, .2, 0], radius: .014}]}
"""),
}
COATED = {"straw": "surface: straw", "cloth": "surface: cloth, color: '#5d7fb0'", "wood": "surface: wood", "plaster": "color: '#e4ddd0', roughness: .9", "fur": "color: '#8a6a48', roughness: .9"}
TEXTURES = ["snow", "denim", "plaster"]
FONTS = ["/System/Library/Fonts/Supplemental/Arial.ttf", "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf", "C:/Windows/Fonts/arial.ttf"]


def block(name, colour, rough, metal, s):
    return f"""version: 1
name: {name}
units: m
materials:
  {name}: {{color: '{colour}', roughness: {rough}{', metallic: 1' if metal else ''}}}
parts:
  - {{name: block, material: {name}, primitive: box, size: [{.5*s}, {.26*s}, {.4*s}], move: [0, {.13*s}, 0], ops: [{{op: bevel, width: {.02*s}, segments: 4}}]}}
  - {{name: ball, material: {name}, primitive: sphere, radius: {.13*s}, segments: 64, move: [{-.1*s}, {.385*s}, 0]}}
"""


def sculpt(surface):
    return f"""version: 1
name: s-{surface}
resolution: 128
triangles: 20000
materials:
- {{name: m, surface: {surface}}}
primitives:
- {{name: block, shape: box, material: m, pos: [0, .13, 0], size: [.5, .26, .4], round: .02}}
- {{name: ball, shape: sphere, material: m, pos: [-.1, .385, 0], radius: .13, k: .005}}
"""


def thing(name):
    surface, primitives = THINGS[name]
    return f"""version: 1
name: o-{name}
resolution: 256
triangles: 40000
materials:
- {{name: m, surface: {surface}}}
primitives:{primitives}"""


def coated(name):
    materials, primitives = "", ""
    for i, coat in enumerate(["none", "dirt", "dust", "grime", "wear"]):
        coats = "" if coat == "none" else f", coats: [{{name: {coat}, amount: .2}}]"
        materials += f"- {{name: {coat}, {COATED[name]}{coats}}}\n"
        body = f"shape: ellipsoid, pos: [{.5*i}, .15, 0], radii: [.2, .15, .2]" if name == "fur" else f"shape: box, pos: [{.5*i}, .13, 0], size: [.4, .26, .4], round: .02"
        primitives += f"- {{{body}, material: {coat}}}\n- {{shape: sphere, material: {coat}, pos: [{.5*i-.05}, .36, 0], radius: .12, k: .005}}\n"
    fur = "fur: {length: .02}\n" if name == "fur" else ""
    triangles = 240000 if fur else 60000
    return f"version: 1\nname: c-{name}\nresolution: 256\ntriangles: {triangles}\n{fur}materials:\n{materials}primitives:\n{primitives}"


def house(roof, colour, rough, wall, wall_colour, wall_rough):
    return f"""version: 1
name: h-{roof}
units: m
materials:
  {roof}: {{color: '{colour}', roughness: {rough}}}
  {wall}: {{color: '{wall_colour}', roughness: {wall_rough}}}
  oak: {{color: '#6b4a2c', roughness: .8}}
  terracotta: {{color: '#b5643e', roughness: .8}}
parts:
  - {{name: walls, material: {wall}, primitive: box, size: [6, 2.8, 4.4], move: [0, 1.4, 0]}}
  - {{name: gable, material: {wall}, primitive: extrude2d, height: 6, dir: [1, 0, 0], profile: [[-2.2, 0], [2.2, 0], [0, 1.9]], move: [0, 2.8, 0]}}
  - {{name: roof_front, material: {roof}, primitive: box, size: [6.8, .14, 3.3], rotDeg: [41, 0, 0], move: [0, 3.75, 1.3]}}
  - {{name: roof_back, material: {roof}, primitive: box, size: [6.8, .14, 3.3], rotDeg: [-41, 0, 0], move: [0, 3.75, -1.3]}}
  - {{name: tower, material: {wall}, primitive: cylinder, radius: 1.1, height: 5, segments: 48, move: [4.2, 2.5, .3]}}
  - {{name: tower_roof, material: {roof}, primitive: cone, radius: 1.5, height: 2.2, segments: 48, move: [4.2, 6.1, .3]}}
  - {{name: wing, material: {wall}, primitive: box, size: [2.4, 2, 2], move: [-1, 1, 3.1]}}
  - {{name: wing_roof, material: {roof}, primitive: extrude2d, height: 2.8, dir: [1, 0, 0], profile: [[-1.3, 0], [1.3, 0], [0, 1.1]], move: [-1, 2, 3.1]}}
  - {{name: door, material: oak, primitive: box, size: [1, 2, .1], move: [1.6, 1, 2.22]}}
  - {{name: pot, material: terracotta, primitive: cylinder, radius: .3, height: .5, segments: 32, move: [2.5, .25, 2.7]}}
"""


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument("kiln", help="the kiln binary to draw with")
    p.add_argument("out", type=pathlib.Path, help="folder for the models, the pictures and sheet.png")
    p.add_argument("names", nargs="*", help="draw only these")
    p.add_argument("--columns", type=int, default=9)
    a = p.parse_args()
    a.out.mkdir(parents=True, exist_ok=True)

    jobs = {m[0]: (".cad.yaml", block(*m)) for m in MATERIALS}
    jobs |= {"s-" + s: (".sculpt.yaml", sculpt(s)) for s in SCULPTED}
    jobs |= {"o-" + o: (".sculpt.yaml", thing(o)) for o in THINGS}
    jobs |= {"c-" + c: (".sculpt.yaml", coated(c)) for c in COATED}
    jobs |= {"h-" + h[0]: (".cad.yaml", house(*h)) for h in HOUSES}
    jobs |= {"t-" + t: (None, t) for t in TEXTURES}
    unknown = [n for n in a.names if n not in jobs]
    if unknown:
        sys.exit(f"no surface is called {', '.join(unknown)}: use {', '.join(jobs)}")

    drawn, failed = [], []
    for name in a.names or jobs:
        ending, text = jobs[name]
        picture, model = a.out / (name + ".png"), a.out / (name + ".glb")
        if ending is None:
            steps = [["gen", "tex", text, "-o", picture]]
        else:
            source = a.out / (name + ending)
            source.write_text(text)
            steps = [["sculpt", source, "-o", model]] if ending == ".sculpt.yaml" else [["review", source, "-ground", "-glb", model, "-o", a.out / (name + ".review.png")]]
            steps.append(["render", model, "-orbit", "12,26" if name.startswith("c-") else "28,22", "-size", "640x520", "-o", picture])
        for step in steps:
            ran = subprocess.run([a.kiln, *map(str, step)], capture_output=True, text=True)
            if ran.returncode:
                print(f"{name}: {ran.stderr.strip()}", file=sys.stderr)
                failed.append(name)
                break
        else:
            drawn += ["-label", name, str(picture)]
    font = next((["-font", f] for f in FONTS if pathlib.Path(f).exists()), [])
    if drawn:
        subprocess.run(["montage", *font, "-pointsize", "26", *drawn, "-tile", f"{a.columns}x", "-geometry", "480x390+3+3", str(a.out / "sheet.png")], check=True)
        print(a.out / "sheet.png")
    sys.exit(1 if failed else 0)


if __name__ == "__main__":
    main()

"""Writes the scenes the denoiser is trained on and renders them with kiln.

    python scenes.py assets DIR --kiln kiln     models and textures from kiln's own generators
    python scenes.py scenes DIR --count 300     scene files that place them
    python scenes.py render DIR --kiln kiln     the noisy pictures, their guides and the clean ones

Every step takes what an earlier run left and is the same for the same --seed. See README.md for the whole recipe.
"""

import argparse
import json
import math
import os
import random
import re
import subprocess

# The models and textures of the scenes that measure the denoiser, which it must not have seen.
HELD_OUT = set(
    "armchair bench book bookshelf camera candelabra car chandelier coffeetable cup curtain espresso floorlamp furniture gem globe gramophone jukebox lantern "
    "mannequin revolver rug sofa teapot telescope tree typewriter vending violin bush grass log stump rock table vase chair".split()
)
HELD_OUT_TEXTURES = set("asphalt azulejo brickwall carpet concrete denim grass knit leather linen marbletile parquet plaster wallpaper".split())

# Models a room can hold, by the height they stand at in meters; the rest of the models are props, scaled to fit where they are put.
ROOM = {
    "bathtub": 0.6, "bed": 1.0, "bunkbed": 1.7, "chaiselounge": 0.9, "chest": 0.7, "desk": 0.78, "diningchair": 0.95, "displaycase": 1.5, "door": 2.05, "filecabinet": 1.3,
    "fireplace": 1.3, "fridge": 1.8, "grandfatherclock": 2.0, "harp": 1.7, "kitchen": 2.1, "kitchenisland": 0.95, "locker": 1.8, "piano": 1.1, "podium": 1.1, "rockingchair": 1.0,
    "statue": 1.7, "synth": 0.9, "throne": 1.6, "vanity": 1.4, "wardrobe": 2.0, "whiteboard": 1.7, "winerack": 1.0, "woodstove": 1.2, "workbench": 0.9, "aquarium": 0.9,
    "dinerbooth": 1.2, "pinball": 1.7, "arcade": 1.75, "armorstand": 1.8, "organ": 2.1, "drumkit": 1.2, "guitar": 1.0, "loom": 1.6, "sewingmachine": 1.0, "watercooler": 1.2,
}
PROPS = (
    "abacus anvil apothecary armor astrolabe axe backpack barrel bell bike boat bonfire bow brazier buoy cactus cannon castle cauldron chemistry chessboard clock coin compass console crate "
    "creature crossbow crown crystal crystalball crystallamp dagger dice dragonstatue drone engine fence fountain fruitstand gargoyle gasmask gear generator glider gong greatsword guitar "
    "hammer handtruck harp helicopter helm hourglass hydrant jeep key lighthouse locker lootbox mace magicmirror mailbox mech mechhead medkit microscope mimicchest missile mixingboard "
    "motorcycle mushroom nvg obelisk openbook orrery pagodalantern phonebooth piano pillar plant plow potion pottery powercore printingpress pumpkin pylonscifi radio recordplayer robot "
    "robotarm rover runestone sailboat satellite saxophone scooter sewingmachine sextant shield ship shipwheel shotgun shrine skateboard snowmobile spacesuit spinningwheel spyglass staff "
    "statue steamengine streetlamp sundial sword synth tank television torch totem tractor trophy truck trumpet turbinejet turret ufo valve walkietalkie wardrum weathervane well "
    "wheelbarrow wheelchair windmill wizarddesk yacht zeppelin"
).split()
# Plants of leaves finer than a pixel, by name: the generator's flags, and the height in meters they can stand at. The comparison's oak, birch, pine, shrub and tuft are left out.
PLANTS = {
    "palm": ("tree -style palm", 3, 7), "deadtree": ("tree -style dead", 3, 7), "berrybush": ("bush -type berry-bush", 0.5, 2.5), "fern": ("bush -type fern-cluster", 0.3, 1.2), "ivywall": ("bush -type ivy-wall", 1, 3),
    "vine": ("bush -type hanging-vine", 1, 2.5), "wheat": ("grass -style wheat", 0.3, 1), "flowers": ("grass -style flower", 0.2, 0.8), "groundfern": ("grass -style fern", 0.2, 0.8), "moss": ("grass -style moss", 0.1, 0.3),
}
SKIES = 24

GREENERY = "bamboofence cabin cairn campfire dolmen fence gazebo haybale house hedge flower fern pagoda pergola picnic ruinedwall runestone scarecrow shrine stonehenge tent torii trellis well watermill windmill barn beehive birdhouse boathouse bridge cart".split()


def run(cmd, log=None, limit=600, **env):
    r = subprocess.run(cmd, env={**os.environ, **env}, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True, timeout=limit)
    if log is not None:
        log.write(" ".join(cmd) + "\n" + r.stdout + "\n")
        log.flush()
    return r.returncode == 0


def kinds(kiln, what):
    out = subprocess.run([kiln, "gen", "-list", what], stdout=subprocess.PIPE, text=True, check=True).stdout
    return [line.split()[3] for line in out.splitlines() if line.startswith("kiln gen ")]


def make_assets(a):
    rng = random.Random(a.seed)
    models, textures = os.path.join(a.dir, "models"), os.path.join(a.dir, "textures")
    os.makedirs(models, exist_ok=True)
    os.makedirs(textures, exist_ok=True)
    with open(os.path.join(a.dir, "assets.log"), "a") as log:
        have = set(kinds(a.kiln, "mesh")) - HELD_OUT
        for kind in sorted(have & (set(ROOM) | set(PROPS) | set(GREENERY))):
            for seed in range(1, 3):
                path = os.path.join(models, f"{kind}-{seed}.glb")
                if os.path.exists(path):
                    continue
                # Not every generator takes every flag.
                for flags in (["-textured", "-seed", str(seed)], ["-textured"], []):
                    if run([a.kiln, "gen", "mesh", kind, "-o", path, *flags], log):
                        break
        for name, (flags, _, _) in PLANTS.items():
            for seed in range(1, 4):
                path = os.path.join(models, f"{name}-{seed}.glb")
                if not os.path.exists(path):
                    run([a.kiln, "gen", "mesh", *flags.split(), "-seed", str(seed), "-o", path], log)
        for i in range(SKIES):
            path = os.path.join(textures, f"sky{i}.hdr")
            r = random.Random(a.seed * 31 + i)
            flags = ["-sun-elevation", f"{r.uniform(1, 75):.1f}", "-dust-density", f"{r.uniform(0.3, 6):.2f}", "-air-density", f"{r.uniform(0.5, 2):.2f}", "-sun-size", f"{r.uniform(0.5, 4):.2f}", "-size", "1024x512"]
            if i % 3 == 0:
                flags += ["-sun-disc=false"]
            if not os.path.exists(path):
                run([a.kiln, "sky", *flags, "-o", path], log)
        skip = "caustic causticloop cookie crosshair decal decalgen flipbook flow foliagecard gradient haircard lensflare lightning noise shader spark sparks uvgrid volume wave weather clouds fire smoke trimpack water poolwater ramp magic forcefield".split()
        for kind in sorted(set(kinds(a.kiln, "tex")) - HELD_OUT_TEXTURES - set(skip)):
            path = os.path.join(textures, kind + ".png")
            if os.path.exists(path):
                continue
            for flags in (["-size", "1024", "-seed", str(rng.randrange(1, 99))], ["-size", "1024"], []):
                if run([a.kiln, "gen", "tex", kind, "-o", path, *flags], log):
                    break


def bounds(path):
    """The bounds of a .glb's default scene, from the bounds of its position accessors."""
    with open(path, "rb") as f:
        head = f.read(20)
        doc = json.loads(f.read(int.from_bytes(head[12:16], "little")))
    lo, hi = [math.inf] * 3, [-math.inf] * 3

    def mul(m, n):
        return [sum(m[k * 4 + r] * n[c * 4 + k] for k in range(4)) for c in range(4) for r in range(4)]

    def local(n):
        if "matrix" in n:
            return n["matrix"]
        t, (x, y, z, w), s = n.get("translation", [0, 0, 0]), n.get("rotation", [0, 0, 0, 1]), n.get("scale", [1, 1, 1])
        rot = [1 - 2 * (y * y + z * z), 2 * (x * y + z * w), 2 * (x * z - y * w), 2 * (x * y - z * w), 1 - 2 * (x * x + z * z), 2 * (y * z + x * w), 2 * (x * z + y * w), 2 * (y * z - x * w), 1 - 2 * (x * x + y * y)]
        return [rot[0] * s[0], rot[1] * s[0], rot[2] * s[0], 0, rot[3] * s[1], rot[4] * s[1], rot[5] * s[1], 0, rot[6] * s[2], rot[7] * s[2], rot[8] * s[2], 0, *t, 1]

    def visit(i, m):
        n = doc["nodes"][i]
        m = mul(m, local(n))
        if "mesh" in n:
            for p in doc["meshes"][n["mesh"]]["primitives"]:
                acc = doc["accessors"][p["attributes"]["POSITION"]]
                for corner in range(8):
                    v = [acc["max" if corner >> k & 1 else "min"][k] for k in range(3)]
                    for k in range(3):
                        c = sum(m[j * 4 + k] * v[j] for j in range(3)) + m[12 + k]
                        lo[k], hi[k] = min(lo[k], c), max(hi[k], c)
        for c in n.get("children", []):
            visit(c, m)

    for i in doc["scenes"][doc.get("scene", 0)]["nodes"]:
        visit(i, [1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1])
    return lo, hi


def hexed(c):
    return "'#" + "".join(f"{max(0, min(255, round(255 * v))):02x}" for v in c) + "'"


class Scene:
    """One scene file and the material files beside it."""

    def __init__(self, a, index, assets):
        self.rng = random.Random(a.seed * 100003 + index)
        self.dir, self.name = a.dir, f"s{index:04d}"
        self.assets, self.objects, self.materials = assets, [], 0

    def add(self, x=0, y=0, z=0, rx=0, ry=0, rz=0, scale=None, **body):
        lines = [f"      - id: o{len(self.objects)}"]
        for k, v in (("x", x), ('"y"', y), ("posZ", z), ("rotX", rx), ("rotY", ry), ("rotZ", rz)):
            if v:
                lines.append(f"        {k}: {v:.5g}")
        if scale:
            for k, v in zip(("scaleX", "scaleY", "scaleZ"), scale):
                lines.append(f"        {k}: {v:.5g}")
        for k, v in body.items():
            if isinstance(v, dict):
                lines.append(f"        {k}:")
                lines += [f"          {n}: {w}" for n, w in v.items()]
            else:
                lines.append(f"        {k}: {v}")
        self.objects.append("\n".join(lines))

    def color(self, lo=0.05, hi=0.9, gray=0.3):
        r = self.rng
        v = r.uniform(lo, hi)
        if r.random() < gray:
            return [v * r.uniform(0.93, 1) for _ in range(3)]
        return [v * r.uniform(0.15, 1) for _ in range(3)]

    def material(self, kind=None, tile=None):
        r = self.rng
        kind = kind or r.choices(["matte", "textured", "metal", "glass", "coat", "wax", "velvet", "glossy", "glow"], [3, 6, 3, 2, 1.5, 1, 0.7, 2, 0.5])[0]
        m = {"type": "material", "version": 1, "baseColor": hexed(self.color())}
        if kind == "matte":
            m["roughness"] = round(r.uniform(0.5, 1), 3)
        elif kind == "paint":
            m["baseColor"], m["roughness"] = hexed(self.color(0.45, 0.95, 0.6)), round(r.uniform(0.6, 1), 3)
        elif kind == "leaf":
            m["baseColor"], m["roughness"] = hexed([r.uniform(0.05, 0.4), r.uniform(0.2, 0.6), r.uniform(0.02, 0.2)]), round(r.uniform(0.4, 0.8), 3)
            m["doubleSided"] = "true"
            m["subsurface"] = "{amount: %.2f, color: %s}" % (r.uniform(0.2, 0.6), hexed([r.uniform(0.5, 1), 1, r.uniform(0.2, 0.6)]))
        elif kind == "glossy":
            m["roughness"] = round(r.uniform(0.02, 0.45), 3)
        elif kind == "textured":
            t = r.choice(self.assets["textures"])
            base = t[:-4]
            m["baseColor"] = hexed([r.uniform(0.7, 1) for _ in range(3)])
            m["texture"] = "textures/" + t
            m["roughness"] = round(r.uniform(0.15, 1), 3)
            if os.path.exists(os.path.join(self.dir, "textures", base + "_normal.png")):
                m["normalMap"] = "{texture: textures/%s_normal.png, scale: %.2f}" % (base, r.uniform(0.4, 1.2))
            if os.path.exists(os.path.join(self.dir, "textures", base + "_roughness.png")):
                m["roughnessMap"], m["roughness"] = f"textures/{base}_roughness.png", 1
            if r.random() < 0.15:
                m["metallic"] = 1
            s = tile or math.exp(r.uniform(-0.4, 2))
            m["uv"] = "{triplanar: true, scale: [%.3g, %.3g]}" % (s, s)
        elif kind == "metal":
            m["metallic"], m["roughness"] = 1, round(r.choice([0, r.uniform(0.02, 0.2), r.uniform(0.2, 0.6)]), 3)
            m["baseColor"] = hexed(self.color(0.5, 1))
        elif kind == "glass":
            m["transmission"], m["ior"], m["roughness"] = 1, round(r.uniform(1.2, 1.9), 2), round(r.choice([0, 0, r.uniform(0.05, 0.4)]), 3)
            m["baseColor"] = hexed([r.uniform(0.8, 1) for _ in range(3)])
            if r.random() < 0.5:
                m["volume"] = "{thickness: 1, attenuationColor: %s, attenuationDistance: %.2f}" % (hexed(self.color(0.4, 1)), r.uniform(0.2, 1.5))
        elif kind == "coat":
            m["clearcoat"], m["clearcoatRoughness"], m["roughness"] = 1, round(r.uniform(0, 0.2), 3), round(r.uniform(0.3, 0.8), 3)
        elif kind == "wax":
            m["subsurface"] = "{amount: %.2f, color: %s, radius: %.2f}" % (r.uniform(0.3, 1), hexed([1, r.uniform(0.3, 0.8), r.uniform(0.2, 0.6)]), r.uniform(0.02, 0.2))
            m["roughness"] = round(r.uniform(0.25, 0.6), 3)
        elif kind == "velvet":
            m["sheen"], m["roughness"] = "{color: %s, roughness: %.2f}" % (hexed(self.color(0.3, 1)), r.uniform(0.2, 0.6)), 0.9
        elif kind == "glow":
            m["emissive"], m["emissiveStrength"], m["roughness"] = hexed(self.color(0.5, 1)), round(math.exp(r.uniform(0.7, 3.7)), 2), 0.8
        name = f"{self.name}-{self.materials}.material.yaml"
        self.materials += 1
        with open(os.path.join(self.dir, name), "w") as f:
            f.write("".join(f"{k}: {v}\n" for k, v in m.items()))
        return name

    def model(self, kind, x, z, size=None, height=None, y=0.0, own_material=False):
        files = [m for m in self.assets["models"] if m.rsplit("-", 1)[0] == kind]
        if not files:
            return False
        name = self.rng.choice(files)
        lo, hi = self.assets["models"][name]
        dims = [hi[k] - lo[k] for k in range(3)]
        s = height / max(dims[1], 1e-6) if height else size / max(*dims, 1e-6)
        if self.crowds(x, z, s * math.hypot(dims[0], dims[2]) / 2):
            return False
        ry = self.rng.uniform(-math.pi, math.pi)
        cx, cz = s * (lo[0] + hi[0]) / 2, s * (lo[2] + hi[2]) / 2
        c, sn = math.cos(ry), math.sin(ry)
        body = {"model": "models/" + name}
        if own_material:
            body["material"] = self.material()
        self.add(x - (c * cx + sn * cz), y - s * lo[1], z - (-sn * cx + c * cz), ry=ry, scale=(s, s, s), **body)
        return True

    def crowds(self, x, z, radius):
        """Whether something that wide would stand in the camera's face."""
        return math.hypot(x - self.eye[0], z - self.eye[2]) < radius + 0.9

    def primitive(self, x, z, size, y=0.0, material=None):
        r = self.rng
        mesh = r.choice(["box", "sphere", "cylinder", "capsule", "sphere"])
        if self.crowds(x, z, size / 2):
            return
        s = [size * r.uniform(0.5, 1) for _ in range(3)] if mesh in ("box", "cylinder") else [size] * 3
        if mesh == "cylinder":
            s[2] = s[0]
        half = s[1] / 2 * (2 if mesh == "capsule" else 1)
        if mesh == "capsule":
            s = [v * 0.5 for v in s]
            half /= 2
        self.add(x, y + half, z, ry=r.uniform(-3, 3), scale=s, mesh=mesh, material=material or self.material())

    def shrub(self, x, z, size):
        """A cloud of leaves over a stem: detail finer than a pixel, which no mesh kiln's other generators make has as much of."""
        r = self.rng
        if self.crowds(x, z, size / 2):
            return
        self.add(x, size * 0.3, z, scale=(size * 0.06, size * 0.6, size * 0.06), mesh="cylinder", material=self.material("textured"))
        leaves = [self.material("leaf") for _ in range(2)]
        for _ in range(r.randint(150, 900)):
            a, e, q = r.uniform(-math.pi, math.pi), r.uniform(-1, 1), r.uniform(0.3, 1) ** 0.5 * size * 0.45
            c = math.sqrt(1 - e * e)
            leaf = size * r.uniform(0.02, 0.09)
            self.add(x + q * c * math.cos(a), size * 0.62 + 0.8 * q * e, z + q * c * math.sin(a), rx=r.uniform(-1.2, 1.2), ry=r.uniform(-3.1, 3.1), rz=r.uniform(-0.6, 0.6), scale=(leaf, 1, leaf * 0.6), mesh="plane", material=r.choice(leaves))

    def light(self, x, y, z, target, power, size, shape=None):
        r = self.rng
        dx, dy, dz = target[0] - x, target[1] - y, target[2] - z
        ry, rx = math.atan2(-dx, -dz), math.atan2(dy, math.hypot(dx, dz))
        t = r.choice([[1, 1, 1], [1, 0.85, 0.68], [0.72, 0.85, 1], [1, 0.6, 0.35], [r.uniform(0.2, 1), r.uniform(0.2, 1), r.uniform(0.2, 1)]])
        d = {"kind": "area", "colorLinear": "[%.3g, %.3g, %.3g]" % tuple(t), "intensity": f"{power:.4g}", "size": "[%.3g, %.3g]" % (size * r.uniform(0.5, 1.5), size), "shape": shape or r.choice(["rect", "rect", "disk"])}
        self.add(x, y, z, rx=rx, ry=ry, light=d)

    def bulb(self, x, y, z, power, radius):
        r = self.rng
        c = [1, r.uniform(0.4, 1), r.uniform(0.1, 1)]
        r.shuffle(c)
        self.add(x, y, z, light={"kind": "point", "colorLinear": "[%.3g, %.3g, %.3g]" % tuple(c), "intensity": f"{power:.4g}", "radius": f"{radius:.3g}"})

    def sun(self, power, angle):
        r = self.rng
        self.add(0, 5, 0, rx=-r.uniform(0.25, 1.3), ry=r.uniform(-3.1, 3.1), light={"kind": "directional", "colorLinear": "[1, %.3g, %.3g]" % (r.uniform(0.75, 1), r.uniform(0.5, 1)), "intensity": f"{power:.4g}", "angle": f"{angle:.3g}"})

    def camera(self, x, y, z, target, focal=None):
        r = self.rng
        dx, dy, dz = target[0] - x, target[1] - y, target[2] - z
        self.eye = (x, y, z)
        c = {"projection": "perspective", "focalLength": f"{focal or r.uniform(24, 70):.3g}", "sensorWidth": 36, "sensorHeight": 24, "sensorFit": "auto", "near": 0.02, "far": 1000, "current": "true"}
        self.focus = math.sqrt(dx * dx + dy * dy + dz * dz)
        self.add(x, y, z, rx=math.atan2(dy, math.hypot(dx, dz)), ry=math.atan2(-dx, -dz), camera=c)

    def sky(self, level):
        r = self.rng
        warm = r.random() < 0.3
        z = [0.25 * level, 0.45 * level, 0.9 * level] if not warm else [0.35 * level, 0.35 * level, 0.6 * level]
        h = [0.7 * level, 0.8 * level, 0.9 * level] if not warm else [level, 0.65 * level, 0.4 * level]
        return {"kind": "gradient", "zenith": hexed(z), "horizon": hexed(h), "ground": hexed([0.2 * level] * 3)}

    def hdr(self):
        r = self.rng
        level = math.exp(r.uniform(-0.7, 1))
        return {"kind": "hdr", "hdr": f"textures/sky{r.randrange(SKIES)}.hdr", "rotation": "[0, %.3g, 0]" % r.uniform(-3.1, 3.1)}, level

    def plant(self, x, z, big=1.0):
        name = self.rng.choice(sorted(PLANTS))
        _, lo, hi = PLANTS[name]
        self.model(name, x, z, height=self.rng.uniform(lo, hi) * big)

    # The kinds of scenes.

    def room(self):
        r = self.rng
        w, d, h = r.uniform(3, 7), r.uniform(3.5, 8), r.uniform(2.4, 3.4)
        self.camera(r.uniform(-w / 2 + 0.3, w / 2 - 0.3), r.uniform(0.9, 1.9), d / 2 - r.uniform(0.2, 0.6), (r.uniform(-1, 1), r.uniform(0.3, 1.3), -d / 4), r.uniform(18, 40))
        wall = self.material(r.choice(["paint", "paint", "textured"]))
        slab = lambda x, y, z, sx, sy, sz, m: self.add(x, y, z, scale=(sx, sy, sz), mesh="box", material=m)
        slab(0, -0.05, 0, w + 0.4, 0.1, d + 0.4, self.material(r.choice(["textured", "textured", "glossy"])))
        slab(0, h + 0.05, 0, w + 0.4, 0.1, d + 0.4, self.material("paint"))
        slab(0, h / 2, -d / 2 - 0.05, w + 0.2, h, 0.1, self.material(r.choice(["textured", "paint"])) if r.random() < 0.5 else wall)
        slab(w / 2 + 0.05, h / 2, 0, 0.1, h, d, wall)
        slab(0, h / 2, d / 2 + 0.05, w + 0.2, h, 0.1, wall)
        window = r.random() < 0.6
        if window:
            ww, wh = r.uniform(0.8, d * 0.5), r.uniform(0.8, h * 0.6)
            sill = r.uniform(0.2, h - wh - 0.1)
            wz = r.uniform(-d / 4, d / 4)
            slab(-w / 2 - 0.05, sill / 2, wz, 0.1, sill, ww, wall)
            slab(-w / 2 - 0.05, (sill + wh + h) / 2, wz, 0.1, h - sill - wh, ww, wall)
            a, b = wz - ww / 2, wz + ww / 2
            slab(-w / 2 - 0.05, h / 2, (a - d / 2) / 2, 0.1, h, a + d / 2, wall)
            slab(-w / 2 - 0.05, h / 2, (b + d / 2) / 2, 0.1, h, d / 2 - b, wall)
        else:
            slab(-w / 2 - 0.05, h / 2, 0, 0.1, h, d, wall)
        for _ in range(r.randint(3, 7)):
            x, z = r.uniform(-w / 2 + 0.6, w / 2 - 0.6), r.uniform(-d / 2 + 0.6, d / 4)
            if r.random() < 0.75:
                k = r.choice(sorted(ROOM))
                self.model(k, x, z, height=min(ROOM[k], h - 0.1))
            else:
                self.primitive(x, z, r.uniform(0.2, 0.9))
        for _ in range(r.randint(1, 4)):
            self.model(r.choice(PROPS), r.uniform(-w / 2 + 0.4, w / 2 - 0.4), r.uniform(-d / 2 + 0.4, d / 3), size=r.uniform(0.3, 1))
        for _ in range(r.randint(0, 2)):
            self.add(r.uniform(-w / 3, w / 3), r.uniform(1.2, 1.9), -d / 2 + 0.03, scale=(r.uniform(0.4, 1.4), r.uniform(0.4, 1), 0.04), mesh="box", material=self.material())
        lit = r.random()
        if not window or lit < 0.6:
            if r.random() < 0.5:
                self.light(r.uniform(-1, 1), h - 0.06, r.uniform(-1, 1), (0, 0, 0), r.uniform(15, 80), r.uniform(0.3, 1.4))
            else:
                for _ in range(r.randint(1, 4)):
                    self.bulb(r.uniform(-w / 2.4, w / 2.4), r.uniform(1.2, h - 0.3), r.uniform(-d / 2.4, d / 3), r.uniform(3, 18), r.uniform(0.02, 0.1))
        if window and lit > 0.3:
            self.sun(r.uniform(4, 15), r.uniform(0.5, 3))
        return self.sky(r.uniform(0.4, 1)) if window else None

    def studio(self):
        r = self.rng
        a, q = r.uniform(-0.8, 0.8), r.uniform(2, 4.5)
        self.camera(q * math.sin(a), r.uniform(0.3, 2.2), q * math.cos(a), (r.uniform(-0.3, 0.3), r.uniform(0.2, 0.6), 0), r.uniform(35, 85))
        paper = self.material(r.choice(["paint", "matte", "glossy", "textured"]))
        self.add(0, -0.05, 0, scale=(14, 0.1, 14), mesh="box", material=paper)
        if r.random() < 0.6:
            self.add(0, 3, -4, scale=(14, 8, 0.1), mesh="box", material=paper if r.random() < 0.5 else self.material("matte"))
        n = r.randint(1, 6)
        for i in range(n):
            a, q = r.uniform(0, 6.3), (0 if i == 0 else r.uniform(0.5, 1.6))
            x, z = q * math.cos(a), q * math.sin(a)
            if r.random() < 0.6:
                self.model(r.choice(PROPS + sorted(ROOM)), x, z, size=r.uniform(0.5, 1.5), own_material=r.random() < 0.3)
            else:
                self.primitive(x, z, r.uniform(0.3, 1))
        for _ in range(r.randint(1, 4)):
            a, e, q = r.uniform(0, 6.3), r.uniform(0.2, 1.4), r.uniform(2.5, 5)
            self.light(q * math.cos(a) * math.cos(e), q * math.sin(e) + 0.2, q * math.sin(a) * math.cos(e), (0, 0.4, 0), math.exp(r.uniform(2.5, 5)), math.exp(r.uniform(-2, 0.8)))
        if r.random() < 0.2:
            return self.hdr()
        return self.sky(r.uniform(0.05, 0.9)) if r.random() < 0.7 else None

    def outdoor(self):
        r = self.rng
        self.camera(r.uniform(-3, 3), r.uniform(0.5, 3), r.uniform(4, 8), (r.uniform(-1, 1), r.uniform(0.3, 1.5), -2), r.uniform(24, 60))
        self.add(0, -0.05, 0, scale=(80, 0.1, 80), mesh="box", material=self.material("textured", r.uniform(0.2, 0.8)))
        for _ in range(r.randint(3, 9)):
            x, z = r.uniform(-7, 7), r.uniform(-12, 2)
            self.model(r.choice(GREENERY + PROPS), x, z, size=r.uniform(1, 5), own_material=r.random() < 0.1)
        for _ in range(r.choice([0, r.randint(1, 6), r.randint(6, 30), r.randint(6, 30)])):
            self.plant(r.uniform(-8, 8), r.uniform(-14, 3))
        for _ in range(r.randint(0, 4)):
            self.shrub(r.uniform(-6, 6), r.uniform(-14, 3), r.uniform(0.8, 6))
        for _ in range(r.randint(0, 5)):
            self.primitive(r.uniform(-4, 4), r.uniform(-5, 3), r.uniform(0.2, 1.4))
        if r.random() < 0.7:
            self.sun(r.uniform(3, 10), r.uniform(0.4, 4))
        return self.hdr() if r.random() < 0.6 else self.sky(r.uniform(0.6, 1))

    def night(self):
        r = self.rng
        self.camera(r.uniform(-2, 2), r.uniform(0.5, 2), r.uniform(3.5, 6), (r.uniform(-1, 1), r.uniform(0.3, 1.2), -1), r.uniform(24, 55))
        self.add(0, -0.05, 0, scale=(30, 0.1, 30), mesh="box", material=self.material(r.choice(["glossy", "textured", "textured"])))
        if r.random() < 0.6:
            self.add(0, 2.5, -5, scale=(14, 6, 0.2), mesh="box", material=self.material("textured"))
        for _ in range(r.randint(2, 7)):
            x, z = r.uniform(-3, 3), r.uniform(-4, 1.5)
            if r.random() < 0.65:
                self.model(r.choice(PROPS + GREENERY), x, z, size=r.uniform(0.7, 2.5))
            else:
                self.primitive(x, z, r.uniform(0.3, 1.2))
        for _ in range(r.randint(3, 14)):
            x, y, z = r.uniform(-4, 4), r.uniform(0.15, 3.5), r.uniform(-4.5, 2)
            if r.random() < 0.5:
                self.bulb(x, y, z, math.exp(r.uniform(0.5, 3.5)), r.uniform(0.02, 0.12))
            else:
                self.primitive(x, z, r.uniform(0.05, 0.25), y, self.material("glow"))
        return self.sky(r.uniform(0.03, 0.2)) if r.random() < 0.8 else None

    def write(self):
        kind = self.rng.choices(["room", "studio", "outdoor", "night"], [5, 5, 5, 3])[0]
        sky, level = getattr(self, kind)(), 1
        if isinstance(sky, tuple):
            sky, level = sky
        text = f"version: 4\nname: {self.name}\nrender:\n  resolution: [640, 480]\nenvironment:\n"
        if sky:
            text += "  sky:\n" + "".join(f"    {k}: {v}\n" for k, v in sky.items())
        text += f"  ambientIntensity: 0\n  iblIntensity: {level:.3g}\n  tonemapping: none\nlayers:\n  - name: main\n    objects:\n" + "\n".join(self.objects) + "\n"
        with open(os.path.join(self.dir, self.name + ".scene.yaml"), "w") as f:
            f.write(text)
        extra = []
        if self.rng.random() < 0.2:
            extra = ["-dof-focus", f"{self.focus * self.rng.uniform(0.7, 1.2):.3g}", "-dof-blur", str(self.rng.randint(2, 8))]
        return {"name": self.name, "kind": kind, "bounces": self.rng.choice([2, 4, 4, 6]), "flags": extra}


def write_scenes(a):
    models = {}
    for name in sorted(os.listdir(os.path.join(a.dir, "models"))):
        if name.endswith(".glb"):
            models[name] = bounds(os.path.join(a.dir, "models", name))
    plain = re.compile(r"_(normal|roughness|ao|height|metallic|orm|emissive|mask|opacity|specular|displacement|rough|metalness|sheen|thickness|transmission)\.png$")
    textures = sorted(t for t in os.listdir(os.path.join(a.dir, "textures")) if t.endswith(".png") and not plain.search(t))
    index = [Scene(a, i, {"models": models, "textures": textures}).write() for i in range(a.count)]
    # Model files by themselves, which kiln stands on paper under lights of its own.
    for i in range(a.count // 8):
        rng = random.Random(f"{a.seed}/model/{i}")
        flags = ["-orbit", f"{rng.uniform(0, 360):.0f},{rng.uniform(-5, 55):.0f}", *rng.choice([[], [], ["-look", "high-contrast"], ["-transparent"]])]
        index.insert(9 * i + 8, {"name": f"m{i:04d}", "file": os.path.join("models", rng.choice(sorted(models))), "bounces": rng.choice([3, 4, 6]), "flags": flags})
    with open(os.path.join(a.dir, "scenes.json"), "w") as f:
        json.dump(index, f, indent=1)


def render(a):
    with open(os.path.join(a.dir, "scenes.json")) as f:
        index = json.load(f)
    out = os.path.join(a.dir, "renders")
    os.makedirs(out, exist_ok=True)
    with open(os.path.join(a.dir, "render.log"), "a") as log:
        for i, s in enumerate(index):
            if i % a.of != a.part:
                continue
            rng = random.Random(a.seed * 7919 + i)
            base = [a.kiln, "render", os.path.join(a.dir, s.get("file", s["name"] + ".scene.yaml")), "-renderer", "pathtrace", "-device", "gpu", "-size", a.size, "-bounces", str(s["bounces"]), "-format", "exr", *s["flags"]]
            clean = os.path.join(out, s["name"] + ".ref")
            jobs = [(clean, a.reference, 7000 + i)]
            for k, spp in enumerate((8, 24, 64, 200)):
                jobs.append((os.path.join(out, f"{s['name']}.n{k}"), max(4, round(spp * rng.uniform(0.7, 1.4))), 100 * i + k + 1))
            for path, spp, seed in jobs:
                if os.path.exists(path + ".guides"):
                    continue
                if not run([*base, "-spp", str(spp), "-seed", str(seed), "-o", path + ".exr"], log, 1800, KILN_DENOISE_GUIDES=path + ".part"):
                    break
                os.remove(path + ".exr")
                os.replace(path + ".part", path + ".guides")


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument("step", choices=["assets", "scenes", "render"])
    p.add_argument("dir")
    p.add_argument("--kiln", default="kiln")
    p.add_argument("--seed", type=int, default=1)
    p.add_argument("--count", type=int, default=300)
    p.add_argument("--size", default="512x384")
    p.add_argument("--reference", type=int, default=1024, help="samples per pixel of the clean pictures")
    p.add_argument("--part", type=int, default=0)
    p.add_argument("--of", type=int, default=1)
    a = p.parse_args()
    {"assets": make_assets, "scenes": write_scenes, "render": render}[a.step](a)


if __name__ == "__main__":
    main()

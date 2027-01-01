# Hard surface: exact parts, gadgets, weapons, furniture, props

One `*.cad.yaml` holds the whole object. `kiln cad` builds it in a second, `kiln texture -auto` gives every material its grain, metal or paint, and the picture tells you what to change. 6 to 12 calls.

**Stock object with no exact demands** (barrel, chest, desk, rifle, door)? Take a generator and stop after its picture: `kiln gen -search "wooden chest"`, then `kiln gen mesh chest -hd -textured -o x.glb`. A wrong `-style` value answers with the list of right ones. Model it yourself when sizes, layout or design are given.

## Files

- `hard-surface/radio.cad.yaml`: handheld radio. Gadgets, boxes, electronics: shell seam, recesses, grille, knobs, keys, screws, text, clip.
- `hard-surface/blaster.cad.yaml`: pistol drawn from the side, glass cell with a coil, louvres with a glow behind, fins, gauge, hose. Weapons, tools and anything meant to impress.
- `hard-surface/nightstand.cad.yaml`: two drawers, four legs. Furniture.
- `hard-surface/lamp.cad.yaml`: jointed desk lamp. Round and hollow parts, arms at angles, cables and springs.
- `hard-surface/bracket.cad.yaml`: machined motor bracket. Parts to a drawing with exact holes.
- `hard-surface/jar.sculpt.yaml`: blue and white porcelain jar. Vases, urns, teapots, anything round with ornament: one `band` line with the key `ornament` (fret, wave, scroll, cloud, beads, petals, leaves, zigzag) each, painted or gilt. `kiln sculpt jar.sculpt.yaml -o jar.glb -color-texture 2048 -normal-map 2048 -device auto`, without `texture -auto`.

Take the closest, read it, change it, then build and look from both sides:

```sh
kiln skill hard-surface/radio.cad.yaml > radio.cad.yaml
kiln cad radio.cad.yaml -ground -o radio.glb && kiln texture -auto radio.glb -o radio_t.glb
kiln render radio_t.glb -orbit 30,18 -size 800x700 -o a.png
kiln render radio_t.glb -orbit 210,18 -size 800x700 -o b.png
kiln check -budget desktop radio_t.glb
```

The picture is framed and lit without more flags: light grey paper, softboxes, one shadow. A third number in `-orbit` is the distance in metres, for a close look. `texture -auto` sizes its grain to the object, so leave `-tile-size` out.

## Another object

Boxes and cylinders are centred on their `move`; `extrude2d` draws in the plane and stands up with `rotDeg: [90, 0, 0]`; `revolve` takes [radius, height] from the bottom up.

- **Weapon or tool**: each plate is an `extrude2d` of its outline, barrels are `revolve` with `rotDeg: [0, 0, -90]`. The outer group with `rotDeg: [0, -90, 0]` turns the muzzle from +X to the front. A grip or handle is never a slab: arcs for the fingers in its outline and a bevel of a quarter of its thickness, as in the blaster.
- **Hose, handle, spring**: a `sweep` whose `path` is `{smooth: [[x, y, z], ...]}` bends without corners; `{helix: 5, turns: 7, height: 44, plane: xz}` is a coil standing up.
- **Furniture**: one box per board so the grain follows each, a tiny bevel on all. One leg in its final place as a template, then `mirror: x`, `mirror: z`, `mirror: [x, z]`. A wood piece broader than 0.42 m is drawn as planks.
- **Part to a drawing**: every given size in `params`, one part, holes last in one `subtract` with `frame: world`, else the tools turn with the part's `rotDeg`. Read the sizes back: `kiln draw part.cad.yaml -json -o part.svg` prints `dimensions`: the overall sizes, each bore as `4X Ø3.4 THRU` and its position.
- **Machined faces, a painted casting with bare metal, a rubber lining**: a `material` on the tool of a `subtract` colours every face it cuts: `{material: bare_steel, primitive: cylinder, axis: z, radius: bore / 2, height: 60}`. `-auto` makes metal look worn; for a clean face, after `texture`: `kiln matswap x_t.glb -slot bare_steel -library brushed-steel -o x_t.glb`.
- **CAD file and drawing**: `kiln cad part.cad.yaml -o part.step` keeps holes and round bosses exact; `kiln draw part.cad.yaml -iso -o part.svg` dimensions the overall sizes, bores with their counterbores and countersinks, hole places and pitches, steps and radii; look at it with `-o part.png`. Wall and rib thickness are left out: say so when you hand it over, do not redraw it by hand.
- **A label, screen or printed picture**: `kiln decal x_t.glb -texture label.png -pos 0,.15,.3 -dir 0,0,-1 -size .2,.1 -o x_t.glb` lays it once on the face that `-dir` meets. As the texture of a material it would repeat.
- **Edit a cage of quads** (`.obj`, `.fbx`, `.blend`, `.ply`, or a `.glb` of kiln's): chain `kiln inset`, `meshextrude`, `boolean`, `bevel` and `subdiv -scheme catmull`; quads and n-gons survive every step, through `.glb` too. Look with `kiln render c.glb -wireframe -wireframe-quads -o c.png` and hand on an `.fbx` or `.obj`.
- **Walls, roofs, hulls**: `cover` lays bricks, stones, shingles, planks or plates over an earlier part, cut at edges, doors and chimneys, in one line: `{name: roof_tiles, cover: {on: roof, form: scale, size: [.13, .11], materials: [teal_a, teal_b], except: [chimney]}}`. `form: rivet` on plates follows their edges.
- **Strut, leg, pipe, bolt**: `from: [x, y, z]` and `to: [x, y, z]` instead of a height and rotations; `dir` points anything.
- **Copies** come from `pattern`; a list nests, `points` and `along: {smooth: [...]}` place freely, `kind: mirror` keeps both sides while `mirror: x` moves the part. `jitter: {offset: .01, rotDeg: [3, 20, 3], scale: .1}` and `materials: [a, b]` keep them from looking stamped, `skip: [3]` leaves one out, `with: {h: "rand(.2, .5)"}` gives each its own param.
- **On a face**: `on: {target: body, face: left}` sets only the axis of that face; `move` gives the other two.
- **Used, not new**: `-wear 0.4` on the `texture` line bares metal or wood along the edges of the paint and puts dirt in the crevices; colours stay. 0.2 is handled, 0.7 neglected.

**Materials**: `-auto` reads the last known word of the name: wood (`walnut_wood`, `oak`), metal (`steel`, `brass`, `iron`; needs `metallic: 1`), `stone`, `concrete`, `cloth`, `canvas`, `leather`, `rope`, `paint`, `plastic`, `rubber`. `glass`, `glow`, `lamp`, `lens` and anything emissive stay plain. Brushed brass or steel, finer than the polished default: `-as brass=brushed`. Use four to six with a light, a dark and an accent colour; blacks below `#23262a` and metals below `#565b61` lose their shape.

## Good numbers

- Every visible edge catches a thin highlight: bevel 1 to 3 % of the part, 2 to 4 segments. Bare boxes look like a blockout.
- Three sizes of detail: the silhouette, then recesses, seams and panels, then screws, marks and ribs. A plain box with a barrel reads as a toy: mix flat bodies with turned ones, let one part stand proud (a dome, a cage, a tank), put a second material on the largest face, show something inside through glass or slots, and finish every end with a cap, a lip or a knob.
- 5k to 25k triangles, bounds as asked (`kiln inspect radio_t.glb`), budget score above 90. More than 30 parts cost draw calls: as the last step `kiln merge radio_t.glb -o radio_m.glb` leaves one per material. Round things need 40 to 56 `segments`, and small fillets `segments: 16`.
- No part floats, no gap shows the inside, no recess is filled by what sits in it, and the back makes sense too.

## What goes wrong

- `cad-bevel-clamped`: the outline has a `fillet` smaller than the bevel, or an edge shorter than twice its width. Make the fillet larger or leave it out, since `{op: bevel, width: 3, segments: 4}` rounds a sharp corner too. Never `clamp: false`; it folds the faces.
- `cad-non-manifold` on a bevel after booleans: use `segments: 1` there, or bevel first and cut after.
- Flicker where faces meet: overlap parts by 0.5 to 2 mm instead of making them flush.
- A `revolve` whose profile starts and ends off the axis closes onto itself, hollow like a lampshade or a tube; for a solid one begin and end at radius 0.

Stop when both pictures pass the list above, usually after two or three rounds. A final picture with soft shadows: `kiln skill present`.

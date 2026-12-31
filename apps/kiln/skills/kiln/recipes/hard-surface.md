# Hard surface: exact parts, gadgets, weapons, furniture, props

One `*.cad.yaml` holds the whole object. `kiln cad` builds it in a second, `kiln texture -auto` gives every material its grain, metal or paint, and the picture tells you what to change. 6 to 12 calls.

**Stock object with no exact demands** (barrel, chest, desk, rifle, door)? Take a generator and stop after its picture: `kiln gen -search "wooden chest"`, then `kiln gen mesh chest -hd -o x.glb` and the `texture` line below. A wrong `-style` value answers with the list of right ones. Model it yourself when sizes, layout or design are given.

## Files

- `hard-surface/radio.cad.yaml`: handheld radio. Gadgets, boxes, electronics: shell seam, recesses, grille, knobs, keys, screws, text, clip.
- `hard-surface/blaster.cad.yaml`: pistol drawn from the side. Weapons and tools with a side silhouette.
- `hard-surface/nightstand.cad.yaml`: two drawers, four legs. Furniture.
- `hard-surface/lamp.cad.yaml`: jointed desk lamp. Round and hollow parts, arms at angles, cables and springs.
- `hard-surface/bracket.cad.yaml`: machined motor bracket. Parts to a drawing with exact holes.

Take the closest, read it, change it, then build and look from both sides:

```sh
kiln skill hard-surface/radio.cad.yaml > radio.cad.yaml
kiln cad radio.cad.yaml -ground -o radio.glb && kiln texture -auto radio.glb -tile-size 0.08 -o radio_t.glb
kiln render radio_t.glb -studio-preset product -bg-color '#c8ccd2' -shadow-catcher -cavity -orbit 30,18 -size 800x700 -o a.png
kiln render radio_t.glb -studio-preset product -bg-color '#c8ccd2' -shadow-catcher -cavity -orbit 210,18 -size 800x700 -o b.png
kiln check -budget desktop radio_t.glb
```

Fill the picture: a third number in `-orbit` is the distance in metres, about 2.5 times the longest side. Keep this light grey look: the default studio is dark and hides metal and black parts. `-tile-size 0.08` suits painted things under 1 m, whose paint looks hammered without it; leave it out for wood and for anything bigger.

## Another object

Boxes and cylinders are centred on their `move`; `extrude2d` draws in the plane and stands up with `rotDeg: [90, 0, 0]`; `revolve` takes [radius, height] from the bottom up.

- **Weapon or tool**: each plate is an `extrude2d` of its outline, barrels are `revolve` with `rotDeg: [0, 0, -90]`. The outer group with `rotDeg: [0, -90, 0]` turns the muzzle from +X to the front.
- **Furniture**: one box per board so the grain follows each, a tiny bevel on all. One leg in its final place as a template, then `mirror: x`, `mirror: z`, `mirror: [x, z]`. A wood piece broader than 0.42 m turns its whole material into planks: give it a material of its own.
- **Part to a drawing**: every given size in `params`, one part, holes last in one `subtract` with `frame: world`, else the tools turn with the part's `rotDeg`. Read the sizes back: `kiln draw part.cad.yaml -json -o part.svg` prints `dimensions`: the overall sizes, each bore as `4X Ø3.4 THRU` and its position.
- **Machined faces, a painted casting with bare metal, a rubber lining**: a `material` on the tool of a `subtract` colours every face it cuts: `{material: bare_steel, primitive: cylinder, axis: z, radius: bore / 2, height: 60}`. `-auto` makes metal look worn; for a clean face, after `texture`: `kiln matswap x_t.glb -slot bare_steel -library brushed-steel -o x_t.glb`.
- **CAD file and drawing**: `kiln cad part.cad.yaml -o part.step` keeps holes and round bosses exact; `kiln draw part.cad.yaml -iso -o part.svg` dimensions the overall sizes, bores and hole places. It calls a counterbore `THRU` and leaves out radii, wall and rib thickness: say so when you hand it over, do not redraw it by hand.
- **A label, screen or printed picture**: `kiln decal x_t.glb -texture label.png -pos 0,.15,.3 -dir 0,0,-1 -size .2,.1 -o x_t.glb` lays it once on the face that `-dir` meets. As the texture of a material it would repeat.
- **Copies** come from `pattern` (`{kind: points, points: [[0, 0, 0], [40, 0, 0]]}` for free places); `mirror` moves a part, it does not copy it.
- **On a face**: `on: {target: body, face: left}` sets only the axis of that face; `move` gives the other two.
- **Worn paint**: between `cad` and `texture`, `kiln chip x.glb -preset metal -amount 0.2 -depth 0.12 -size 0.002,0.008 -mask material:white_paint -o worn.glb`.

**Materials**: `-auto` reads the last known word of the name: wood (`walnut_wood`, `oak`), metal (`steel`, `brass`, `iron`; needs `metallic: 1`), `stone`, `concrete`, `cloth`, `canvas`, `leather`, `rope`, `paint`, `plastic`, `rubber`. `glass`, `glow`, `lamp`, `lens` and anything emissive stay plain. Use four to six with a light, a dark and an accent colour; blacks below `#23262a` and metals below `#565b61` lose their shape.

## Good numbers

- Every visible edge catches a thin highlight: bevel 1 to 3 % of the part, 2 to 4 segments. Bare boxes look like a blockout.
- Three sizes of detail: the silhouette, then recesses, seams and panels, then screws, marks and ribs.
- 5k to 25k triangles, bounds as asked (`kiln inspect radio_t.glb`), budget score above 90.
- No part floats, no gap shows the inside, no recess is filled by what sits in it, and the back makes sense too.

## What goes wrong

- `cad-bevel-clamped` to a tiny width, edges look sharp: the profile already has `fillet` arcs, whose short edges limit the bevel. Draw the profile with sharp corners and round everything with one `{op: bevel, width: 3, segments: 4}`. Never `clamp: false`; it folds the faces.
- `cad-non-manifold` on a bevel after booleans: use `segments: 1` there, or bevel first and cut after.
- Flicker where faces meet: overlap parts by 0.5 to 2 mm instead of making them flush.
- A hollow `revolve` (lampshade, cup, tube) comes out solid when its profile starts and ends off the axis: begin and end at radius 0 (inner wall down, rim, outer wall up), as in the lamp, or repeat the first point at the end.

Stop when both pictures pass the list above, usually after two or three rounds. A final picture with soft shadows: `kiln skill present`.

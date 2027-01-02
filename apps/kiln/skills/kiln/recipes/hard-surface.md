# Hard surface: exact parts, gadgets, weapons, furniture, props

One `*.cad.yaml` holds the whole object. `kiln review -glb` builds it, textures every material and draws the picture that tells you what to change. 3 to 6 calls.

**Stock object, no exact demands** (barrel, chest, desk, rifle, door)? Take a generator, stop after its picture: `kiln gen -search "wooden chest"`, then `kiln gen mesh chest -hd -textured -o x.glb`. Model it yourself when sizes, layout or design are given.

## Files

- `hard-surface/radio.cad.yaml`: handheld radio. Gadgets, electronics: seam, recesses, grille, knobs, keys, screws, text.
- `hard-surface/blaster.cad.yaml`: pistol with a glass cell, glowing louvres, fins, gauge, hose. Weapons, tools, showpieces.
- `hard-surface/nightstand.cad.yaml`: two drawers, four legs. Furniture.
- `hard-surface/lamp.cad.yaml`: jointed desk lamp. Round and hollow parts, arms, cables, springs.
- `hard-surface/bracket.cad.yaml`: machined motor bracket. Exact holes.
- `hard-surface/bakehouse.cad.yaml`: brick oven with embers under a shingled roof, one line a kind of piece.
- `hard-surface/clock.cad.yaml`: clock whose wheels, hands and pendulum move. Machines, toys, lids.
- `hard-surface/jar.sculpt.yaml`: blue and white porcelain jar. Round things with ornament: one `band` line with `ornament` (fret, wave, scroll, cloud, beads, petals, leaves, zigzag) each, painted or gilt. `kiln sculpt jar.sculpt.yaml -o jar.glb -color-texture 2048 -normal-map 2048 -device auto`, without `texture -auto`.

Change the closest, then build and look, with an `-at` for each part that matters:

```sh
kiln skill -start hard-surface/radio
kiln review radio.cad.yaml -ground -glb radio.glb -o look.png -at grille -at volume
```

`-at 'orbit=180,10 on=clip zoom=2'` looks from another side. One large picture: `kiln render radio.glb -orbit 30,18 -size 800x700 -o a.png`. Within a budget: `kiln check -budget desktop radio.glb`.

## Another object

Boxes and cylinders are centred on their `move`; `extrude2d` draws in the plane and stands up with `rotDeg: [90, 0, 0]`; `revolve` takes [radius, height] from the bottom up.

**Many like pieces are one line, never a script that places them**:

- `cover` lays them over an earlier part and cuts them at its edges, doors and chimneys: `{name: tiles, cover: {on: roof, form: scale, size: [.13, .11], materials: [teal_a, teal_b], except: [chimney]}}`. Forms: brick, stone, shingle, scale, plank, plate and, along edges, rivet.
- `pattern` copies a part: in a row, a grid, on `points` or `along: {smooth: [...]}`; `kind: mirror` keeps both sides, a list nests. `jitter: {offset: .01, rotDeg: [3, 20, 3], scale: .1}` and `materials: [a, b]` keep copies from looking stamped.
- `from: [x, y, z]` and `to: [x, y, z]` stand a post, strut or pipe between two points.
- `heap` fills a hollow or piles on a top: `{name: bed, material: ember, heap: {on: tray, size: .05}}`.

- **Weapon or tool**: each plate is an `extrude2d` of its outline, barrels are `revolve` with `rotDeg: [0, 0, -90]`. `rotDeg: [0, -90, 0]` on the outer group turns the muzzle to the front. A grip is never a slab: arcs for the fingers and a bevel of a quarter of its thickness.
- **Moving parts**: what turns or opens is a group with its origin on the axle or hinge (or a `pivot: [x, y, z]`), and the file ends with `motion: {seconds: 4, tracks: [{part: crank, spin: x, turns: 2}, {part: lid, turn: -x, by: 90}, {part: piston_*, bob: y, by: 8, phase: each}]}`: the .glb plays it, the review shows it.
- **Hose, handle, spring**: a `sweep` whose `path` is `{smooth: [[x, y, z], ...]}` bends without corners; `{helix: 5, turns: 7, height: 44, plane: xz}` is a standing coil.
- **Furniture**: one box per board so the grain follows each, a tiny bevel on all. One leg in its final place as a template, then `mirror: x`, `mirror: z`, `mirror: [x, z]`. Wood broader than 0.42 m is planks.
- **Part to a drawing**: every given size in `params`, one part, holes last in one `subtract` with `frame: world`, else the tools turn with the part's `rotDeg`. Read sizes back: `kiln draw part.cad.yaml -json -o part.svg` prints them, each bore as `4X Ø3.4 THRU` and place.
- **Machined faces, a painted casting with bare metal**: a `material` on the tool of a `subtract` colours every face it cuts: `{material: bare_steel, primitive: cylinder, axis: z, radius: bore / 2, height: 60}`. For a clean face, last: `kiln matswap x_t.glb -slot bare_steel -library brushed-steel -o x_t.glb`.
- **CAD file and drawing**: `kiln cad part.cad.yaml -o part.step` keeps holes and round bosses exact; `kiln draw part.cad.yaml -iso -o part.svg` dimensions sizes, bores, pitches, steps and radii; see it with `-o part.png`. Wall thickness is left out: say so.
- **Lettering on a sign, lantern, banner or menu board**: `{name: words, material: ink, primitive: text, font: brush, text: "Tea\nCake", onto: board}` paints it by brush, as large as fits, bent round a lantern. `vertical: true` writes Japanese downwards, `depth: .01` raises it.
- **A label, screen or printed picture**: `kiln decal x_t.glb -texture label.png -pos 0,.15,.3 -dir 0,0,-1 -size .2,.1 -o x_t.glb` lays it once on the face that `-dir` meets.
- **Edit a cage of quads** (`.obj`, `.fbx`, `.blend`, `.ply`, kiln's `.glb`): chain `kiln inset`, `meshextrude`, `boolean`, `bevel`, `subdiv -scheme catmull`; quads survive. `kiln render c.glb -wireframe -wireframe-quads` shows them; hand on an `.fbx` or `.obj`.
- **Crooked house or tower**: `ops: [{op: bend, axis: y, dir: x, angleDeg: 10}]` on the group bends it, its foot fixed.
- **On a face**: `on: {target: body, face: left}` sets only the axis of that face; `move` gives the other two.
- **Used, not new**: only if the task says so, `-wear 0.4` on the `review` line chips paint and dirties joints; 0.2 is handled, 0.7 old. Cases and furniture stay clean. `coats: [rust]` streaks from bolts and seams.

**Materials**: the texturing reads the last known word of the name: wood (`walnut_wood`, `oak`; `roughness` up to 0.6 is sanded, above sawn), metal (`steel`, `brass`, `iron`; needs `metallic: 1`), `stone marble concrete terracotta plaster sand denim knit velvet leather wicker bread plastic`. `brick`, `masonry` or `tiles` lie level on a wall, `roof_tiles`, `slate_roof` or `thatch` down a slope, `bark` up a trunk; close up lay bricks with `cover`. To turn one: `-grain door=up` (`level`, `along`, `across`). An emissive `dusk_sky` is drawn as a sky, its `emissive` below and `color` above; `ember` as burning coal. `green_glass` or `ruby` with only a `color` is clear but on a wall. Brushed metal: `-as brass=brushed`. Use four to six: a light, a dark, an accent; blacks below `#23262a` and metals below `#565b61` lose shape.

## Good numbers

- Every edge catches a highlight: bevel 1 to 3 % of the part, 2 to 4 segments.
- Three sizes of detail: the silhouette, then recesses, seams and panels, then screws, marks and ribs. A box with a barrel reads as a toy: mix flat bodies with turned ones, let one part stand proud, put a second material on the largest face, show something inside through glass or slots, and finish every end with a cap, a lip or a knob.
- 5k to 25k triangles, bounds as asked (the review prints them), budget score above 90. Each entry of `parts` is one node with a draw call a material: group what belongs together. Round things need 40 to 56 `segments`, and small fillets `segments: 16`.
- No part floats, no gap shows the inside, no recess is filled, and the back makes sense too.

## What goes wrong

- `cad-bevel-clamped`: the outline has a `fillet` smaller than the bevel, or an edge shorter than twice its width. Enlarge the fillet or leave it out: `{op: bevel, width: 3, segments: 4}` rounds a sharp corner too. Never `clamp: false`; it folds the faces.
- `cad-non-manifold` on a bevel after booleans: `segments: 1` there, or bevel first, cut after.
- Flicker where faces meet: overlap parts by 0.5 to 2 mm.
- A `revolve` whose profile starts and ends off the axis closes onto itself, hollow like a lampshade; for a solid one begin and end at radius 0.

Stop when both pictures pass this list. A final picture with soft shadows: `kiln skill present`.

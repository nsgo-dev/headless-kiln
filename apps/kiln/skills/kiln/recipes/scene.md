# Scene: rooms, camps, levels and their light

A scene is a folder of .glb pieces and one `*.scene.yaml` that places and lights them. 6 to 12 calls.

## Files

- Living room: `scene/living.sh` (furniture from generators), `scene/living-shell.cad.yaml` (two walls, window hole, skirting), `scene/living-lid.cad.yaml` (ceiling and the other walls, for pictures from inside), `scene/living-picture.cad.yaml` (print on the wall), `scene/living.scene.yaml` (placing, light, camera).
- Study, closed on three sides, with a fire: `scene/pieces.sh`, `scene/shell.cad.yaml`, `scene/study.scene.yaml`; the same commands.
- Outdoors: `scene/forest.sh` (props, trees, ground), `scene/forest.yaml` (what grows where), `scene/camp.scene.yaml` (night camp in a clearing).
- Level: `scene/level.txt` (map drawn in characters).

## A room

```sh
for f in living.sh living-shell.cad.yaml living-lid.cad.yaml living-picture.cad.yaml living.scene.yaml; do kiln skill scene/$f > $f; done
sh living.sh
kiln check living.scene.yaml
kiln render living.scene.yaml -size 1200x675 -shadow-res 4096 -o draft.png
kiln render living.scene.yaml -view top -hide lid -size 800x640 -o plan.png
kiln render living.scene.yaml -renderer pathtrace -device auto -spp 200 -bounces 6 -denoise -clamp-radiance 8 -size 1600x900 -o living.png
kiln export living.scene.yaml -hide lid -o living.glb
```

Work on drafts, which take seconds, and deliver the path-traced picture: light that bounces makes a room look photographed. It takes about a minute on a GPU; without one, `-size 960x540 -spp 64`, or deliver the draft.

For another room change the pieces, the shell's `params` and colours and the positions. Without its lid the model is a room to look into from outside; with a ceiling on it, it is a dark box.

- **Pieces** stand on y = 0 and face +Z; the script prints the bounds of each, and for a wrong `-style` the right ones. More kinds: `table`, `bed`, `door`, `barrel`, `crate`, `chest`, `torch`; `kiln gen -search "<thing>"` finds the rest. No generator makes a teapot, cup or picture: a few lines of CAD each (`kiln skill hard-surface`).
- **Colours**: two or three that repeat across sofa, rug, throw and picture, beside one tone of wood: the palette line of `living.sh`.
- **Floor** from `kiln gen mesh floor` (oak, walnut, pine, ash): single boards 18 mm thick, so it lies at `y: -0.018` on the shell. `-along z` runs them towards the camera, which shows them best.
- **Lived in**: a sofa with `-throw right` and pillows in `-pillow-color a,b,c`, a shelf with `-props 0.8` (vases, bowls, a box, a print among the books), a `houseplant` (monstera, rubber, snake, spider) by the window, something on the table.
- **Rug** from `kiln gen mesh rug`, or with a pattern of your own, placed 5 mm above the floor:

```sh
kiln gen tex carpet -pattern medallion -repeat 1 -size 1024 -o t/rug.png && kiln gen mesh grid -width 2 -depth 1.5 -o a/rug.glb
kiln matswap a/rug.glb -basecolor-tex t/rug.png -normal-tex t/rug_normal.png -color '#ffffff' -roughness 0.95 -o a/rug.glb >/dev/null
```

- **Shell**: the boards' top is y = 0 and the room is open at +Z, where the camera stands, and ceiling and ground reach the outer faces of the walls. The lid closes the room behind the camera too, or the sun comes in there. Cut the window hole a little smaller than the frame; a round one with a `cylinder`, `axis: z`.
- **Outside**: a model is turned round, so its outer walls are finished too: brick in both shells, the tool that cuts the room painting the inside. Behind a window stands a pane of an emissive `dusk_sky` (`color` above, `emissive` below), never a grey void.
- **Placing**: `model` is a path under the scene file's folder, without `../`. Angles are radians; positive `rotY` turns the front from +Z towards +X (1.57 faces right, -1.57 left). A camera looks along -Z, and negative `rotX` tilts it down. A desk's bounds include its raised back; its writing height is the contact point of something on it.
- **Contacts**: `check` names each piece that floats, is sunk, stands in a wall or cuts into another, by how much and with the position to write; one that is meant to gets `groups: [placed-on-purpose]`.

## A clearing in a forest

```sh
for f in forest.sh forest.yaml camp.scene.yaml; do kiln skill scene/$f > $f; done
sh forest.sh
kiln check camp.scene.yaml -shadow-res 2048
kiln render camp.scene.yaml -size 1280x720 -shadow-res 2048 -bloom 0.5 -bloom-radius 14 -o camp.png
```

`forest.yaml` keeps trees and rocks out of the polygon in `keepOut`, whose `distance` is the reach of the branches. Put the props in that clearing.

Stones or grass on one ground, only where it is flat enough:

```sh
kiln scatter hill.glb -instance rock.glb -density 2 -density-attr 'formula:slope < 25' -o stones.glb
```

By day: `zenith: '#4f7fc0', horizon: '#e8d3b0', ground: '#4a4a3a'`, no fog, and instead of the moon a directional sun (`rotX: -0.6, rotY: -0.7`, `#ffd9a0`, intensity 4, shadows).

## A whole landscape

Ground, trees, rocks, water, distance and sky in one call; do not build these by hand:

```sh
kiln gen kit biome -biome alpine -size 60 -seed 3 -out-dir land
kiln render land/biome.scene.yaml -size 1280x720 -o land.png
kiln render land/biome.scene.yaml -camera person_cam -size 1280x720 -o person.png
```

`-biome` is alpine, desert, swamp, volcanic, coastal or ruins; another `-seed` is another place. An island: `kiln gen kit island -type tropical -scene isle.scene.yaml -o isle.glb` (`shore_cam`). Trees and rocks on a terrain of your own: `kiln ecosystem terrain.glb -out-dir eco`. Put your own props into the scene file it wrote.

## Props on a piece of ground

A camp, a well, a statue: build the props first, each standing on y = 0, then one command makes the ground, levels it under each prop, textures the plain ones and joins everything into one .glb:

```sh
kiln gen mesh tent -style aframe -fabric-color '#c8611e' -o tent.glb
kiln gen kit ground -biome meadow -size 9 -prop tent.glb@-0.7,-1.9,12 -o site.glb
kiln render site.glb -size 1280x720 -orbit 30,14 -o site.png
```

`-prop file@x,z,yaw,scale` may be repeated; `-at x,z` prints the height of the ground there. The tent has its floor, flaps and pegs. A material that must stay as it is: `kiln texture -auto x.glb -skip brass -o x.glb`, one read wrongly: `-as body=brushed`, all of it weaker: `-strength 0.5`.

## A level from a map

`#` wall, `.` floor, `D` door, `P` pillar, `L` light, `C` chest, `S` stairs, `@` start; a cell is 2 m.

```sh
kiln skill scene/level.txt > level.txt
kiln gen kit dungeon -map level.txt -ceiling -scene level.scene.yaml -o level.glb
for s in wall:brick floor:cobblestone; do kiln texture -preset ${s#*:} -color '#7d766b' -size 1024 -o t/${s#*:}
kiln matswap level.glb -slot ${s%:*} -color '#ffffff' -metallic 1 -roughness 1 -basecolor-tex t/${s#*:}/${s#*:}_basecolor.png -normal-tex t/${s#*:}/${s#*:}_normal.png -orm-tex t/${s#*:}/${s#*:}_orm.png -o level.glb >/dev/null; done
```

Add props, brighter lights and a camera at eye height to the scene it wrote. Column c, row r (from 0) lies at x = 2c - columns + 1, z = 2r - rows + 1.

## Good numbers

The sun through the window, with a patch of it on the sofa or the rug that keeps its pattern (a white patch: less `intensity`), or one main light, and one or two small ones of another colour; no black corners (raise `exposure`); things near and far; something on every table and a picture on a bare wall; chairs turned as people leave them; camera 1.3 to 1.6 m high, fov 35 to 45, the furniture filling the frame. `tonemapping: agx` keeps sunlit patches from burning out.

## What goes wrong

- `extra-shadow-light`: only the first point light with `shadows: true` casts any; give it to the main lamp alone.
- Lamps and flames glow but light nothing: put a `point` light at each, inside a lamp with `specular: 0`, or wet and polished things show it as a hard dot; over embers an `area` light facing up (`rotX: 1.57`), for a fire `#ffa25c` to `#ffb473` (deeper orange dyes stone and wood), with `aces`: `agx` turns coals pink. No `shadows: true` in a `floorlamp`: it throws hard cones on the walls.

Stop when nothing floats or cuts another piece and the picture reads as a thumbnail.

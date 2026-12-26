---
title: Mesh generators
description: The procedural mesh generators kiln gen mesh runs, each making a game-ready model from its flags alone, with their usage lines and flags, generated from the gen catalog.
group: Reference
order: 53
---

<!-- Code generated from kiln's command table by `go test ./internal/cli/clitests8 -run TestReference -update` in apps/kiln. DO NOT EDIT. -->

Every generator `kiln gen mesh <kind>` runs, with its usage line and flags. `kiln gen -list mesh` lists them and `kiln gen -search <words>` finds one; each writes JSON documents whose `command` is `gen` and whose `generator` is `mesh/<kind>`. The [Command reference](cli-reference.md) covers flags, exit codes and `-json` output for every command.

## kiln gen mesh abacus

Generate procedural historical, school, and merchant counting abacus prop GLBs (suanpan, soroban, school, russian, roman, merchant).

```sh
kiln gen mesh abacus [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-columns count` | `13` | number of bead rods or slots count (7..15) |
| `-finish finish` |  | material finish: rosewood, bamboo, rainbow, bronze, or ebony (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle bead and prop placement variation |
| `-stand` |  | mount the abacus on an angled desk display easel or plinth |
| `-style style` | `suanpan` | abacus style: suanpan, soroban, school, russian, roman, or merchant |
| `-value number` | `12345` | deterministic non-negative number displayed by bead positions |

## kiln gen mesh airboat

Generate procedural Everglades swamp fan-propeller airboat, search-and-rescue patrol airboat, and bayou tour airboat GLBs.

```sh
kiln gen mesh airboat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth length` | `5.6` | overall hull length in meters (3.2..12.0) |
| `-height height` | `2.4` | overall height to fan cage or canopy top in meters (1.6..4.5) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing bow LED floodlights and roof strobe beacon |
| `-o file` |  | output GLB file (required) |
| `-rudders angle` |  | twin air-rudder steering angle in degrees (-30..30) |
| `-seed seed` | `1` | deterministic PRNG seed for propeller phase and deck variation |
| `-style style` | `swamp` | airboat style: swamp, rescue, or tour |
| `-width width` | `2.5` | hull beam width in meters (1.4..6.0) |

## kiln gen mesh aircompressor

Generate procedural workshop and construction air compressor GLBs (horizontal, vertical, trailer).

```sh
kiln gen mesh aircompressor [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height metres` |  | overall compressor height in metres (0 uses style default) |
| `-hose` | `true` | include coiled orange pneumatic air hose attached to coupler |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length metres` |  | overall compressor length in metres (0 uses style default) |
| `-material preset` |  | tank finish preset: red, blue, yellow, green, or weathered (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `42` | deterministic PRNG seed for gauge needles and detail variation |
| `-style style` | `horizontal` | compressor style: horizontal, vertical, or trailer |
| `-width metres` |  | overall compressor width in metres (0 uses style default) |

## kiln gen mesh airconditioner

Generate procedural exterior HVAC split-system condenser, rooftop dual-fan chiller, and retro window-mount air-conditioner GLBs.

```sh
kiln gen mesh airconditioner [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-brackets` | `true` | include L-shaped steel mounting brackets and support hardware |
| `-depth depth` |  | cabinet depth in meters (0 = style default) |
| `-height height` |  | cabinet height in meters (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material material` |  | cabinet material preset: white, beige, galvanized, weathered, or dark (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for fan angle and detail variation |
| `-style style` | `split` | air-conditioner style: split, rooftop, or window |
| `-width width` |  | cabinet width in meters (0 = style default) |

## kiln gen mesh airfield

Generate procedural airfield runway, ATC tower, and airstrip environment GLBs (modern, ww2, desert, carrier, bush).

```sh
kiln gen mesh airfield [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-asphalt-color color` | `#2d3138` | runway deck color in #RRGGBB hex |
| `-glass-color color` | `#4a7c9b` | tinted control-cab glass color in #RRGGBB hex |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-light-color color` | `#ffaa33` | emissive runway edge and strobe light color in #RRGGBB hex |
| `-light-pairs pairs` | `6` | number of runway edge light pairs (0..24) |
| `-marking-color color` | `#e8e6de` | painted runway markings color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-runway-length length` | `36` | runway strip length in meters (> 0) |
| `-runway-width width` | `10` | runway strip width in meters (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle environment variation |
| `-segments segments` | `16` | radial segments for cylindrical and domed geometry (8..48) |
| `-style style` | `modern` | airfield style: modern, ww2, desert, carrier, or bush |
| `-tower-color color` | `#9aa0a8` | ATC tower and structure color in #RRGGBB hex |
| `-tower-height height` | `9.5` | control tower or main mast height in meters (> 0) |
| `-windsock` | `true` | include windsock mast and segmented fabric cone |

## kiln gen mesh airhockey

Generate procedural arcade air-hockey table prop GLBs (arcade, neon, home, fourplayer, retro, mini).

```sh
kiln gen mesh airhockey [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-arch` | `true` | include overhead LED scoreboard gantry arch |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-pucks int` | `1` | number of pucks on the rink (1..4) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for striker, puck, and score variation |
| `-strikers int` | `2` | number of mallets/strikers on the rink (2 or 4) |
| `-style style` | `arcade` | table style: arcade, neon, home, fourplayer, retro, or mini |
| `-theme theme` |  | material color theme: classic, neon, retro, or ice (default depends on style) |

## kiln gen mesh airlock

Generate procedural sci-fi bulkhead airlock, iris hatch, decon chamber, vault blast door, submarine hatch, breached airlock, pressurized starship door, wheel-dogged bulkhead, and bunker blast door GLBs.

```sh
kiln gen mesh airlock [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.7` | overall bulkhead frame depth along Z in meters with starship, dogged-bulkhead, bunker (> 0) |
| `-finish finish` | `titanium` | armor surface finish: titanium, white, industrial, olive, or rusted |
| `-hazard` | `true` | include yellow/black caution threshold stripes |
| `-height height` | `2.8` | overall assembly height along Y in meters with starship, dogged-bulkhead, bunker (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing status indicator, keypad display, and hazard beacon with starship, dogged-bulkhead, bunker |
| `-locked` |  | set red locked status LEDs instead of green open status LEDs |
| `-material material` | `steel` | surface material preset with starship, dogged-bulkhead, bunker: steel, titanium, naval, weathered, or ceramic; the other styles take -finish |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | door leaf opening fraction (0.0..1.0) |
| `-scale scale` | `1` | uniform scale multiplier (> 0); starship, dogged-bulkhead, bunker take -width, -depth and -height |
| `-seed seed` | `1` | deterministic PRNG seed for conduit, bolt, and breach variation |
| `-style style` | `bulkhead` | airlock style: bulkhead, iris, chamber, vault, submarine, breached, or one of starship, dogged-bulkhead, bunker, the pressurized starship airlock, submarine wheel-dogged bulkhead and bunker blast vault door sized by -width, -depth and -height |
| `-width width` | `2.6` | overall assembly width along X in meters with starship, dogged-bulkhead, bunker (> 0) |

## kiln gen mesh airship

Generate procedural steampunk zeppelin, sky-galleon, hot-air balloon, blimp or hover carrier GLB.

```sh
kiln gen mesh airship [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-gondola-color #RRGGBB` | `#6b442a` | gondola, wooden hull or chassis sRGB #RRGGBB colour |
| `-hull-color #RRGGBB` | `#d6cab4` | envelope or primary hull sRGB #RRGGBB colour |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length metres` | `14` | overall ship length in metres (or total height, default 12.0, for balloon) |
| `-lit` |  | illuminate cabin windows, billboards, burner flame or thrusters (defaults true for blimp/carrier) |
| `-o .glb` |  | output .glb file (required) |
| `-seed seed` | `1` | deterministic variation seed |
| `-style style` | `zeppelin` | airship style: zeppelin, skygalleon, balloon, blimp, carrier |
| `-trim-color #RRGGBB` | `#c89a3e` | brass trim, stripes and accent sRGB #RRGGBB colour |

## kiln gen mesh airshipdock

Generate procedural airship mooring dock and sky-port tower GLBs (steampunk, fantasy, dieselpunk).

```sh
kiln gen mesh airshipdock [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-beacons` | `true` | include glowing approach beacons or hanging sky-lanterns |
| `-depth depth` |  | overall gangway or pier depth in meters (0 uses style default) |
| `-gangway` | `true` | include extendable boarding gangway bridge or ramp |
| `-height height` |  | mooring mast or tower height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for structural and wind variation |
| `-style style` | `steampunk` | airship dock style: steampunk, fantasy, or dieselpunk |
| `-width width` |  | overall dock base or pier width in meters (0 uses style default) |

## kiln gen mesh alchemystand

Generate procedural RPG fantasy alchemy workbench, glass alembic distillation rack, and apothecary potion shelf GLBs.

```sh
kiln gen mesh alchemystand [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.8` | stand depth in meters (0.4..2.0) |
| `-height height` | `0.9` | worktop or counter height in meters (0.5..2.4) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for flask placement, liquid levels, and prop variation |
| `-style style` | `workbench` | alchemy stand style: workbench, distiller, or apothecary |
| `-width width` | `1.6` | stand width in meters (0.6..4.0) |

## kiln gen mesh alchemyvat

Generate procedural steampunk alchemist distillation vat, sci-fi bio-specimen stasis tank, and arcane mana-crystal containment cylinder GLBs.

```sh
kiln gen mesh alchemyvat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall vat depth in meters (0 = style default) |
| `-fill level` | `0.8` | internal liquid level fraction in \[0.0, 1.0\] |
| `-height height` |  | overall vat height in meters (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing luminescent liquid, bubbles, core, and status gauges |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for bubble positions and detail variation |
| `-style style` | `alchemist` | vat style: alchemist, biotank, or arcane |
| `-width width` |  | overall vat width in meters (0 = style default) |

## kiln gen mesh altar

Generate procedural RPG temple altars, enchanting pedestals, gothic shrines, runic slabs, standing-stone, cathedral and obsidian altars, and rune altars.

```sh
kiln gen mesh altar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` | `#D4AF37` | trim metal and emissive glow hex color (#RRGGBB) |
| `-candles` | `true` | add wax pillar candles with flame tips at the altar corners |
| `-cloth-color color` | `#7A1F2B` | altar cloth or offering wood hex color (#RRGGBB) |
| `-depth metres` | `0.9` | overall altar depth in metres (the style default when unset with druid, cathedral, obsidian, arcane-enchanting, druidic-table, obsidian-shrine) |
| `-glow-intensity intensity` | `1` | emissive rune and crystal intensity multiplier with -lit and arcane-enchanting, druidic-table, obsidian-shrine (>= 0) |
| `-height metres` | `1.05` | overall altar height in metres (the style default when unset with druid, cathedral, obsidian, arcane-enchanting, druidic-table, obsidian-shrine) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive glow on runes, flames and arcane focus |
| `-o .glb` |  | output .glb file (required) |
| `-pillars int` |  | number of surrounding pillars, monoliths or braziers with arcane-enchanting, druidic-table, obsidian-shrine (2..8; 0 uses style default) |
| `-seed seed` | `1` | deterministic RNG seed for stone and candle variation |
| `-steps` | `true` | add a stepped stone dais base underneath the altar |
| `-stone-color color` | `#8A867E` | primary carved stone hex color (#RRGGBB) |
| `-style style` | `temple` | altar preset style: temple, runic, enchant, shrine, gothic, one of druid, cathedral, obsidian, the druid standing-stone, gothic marble cathedral and obsidian ritual altars, or one of arcane-enchanting, druidic-table, obsidian-shrine, the arcane enchanting, druidic standing-stone table and obsidian shrine rune altars with pillars |
| `-width metres` | `1.8` | overall altar width in metres (the style default when unset with druid, cathedral, obsidian, arcane-enchanting, druidic-table, obsidian-shrine) |

## kiln gen mesh ambulance

Generate procedural emergency ambulance GLBs (box, van, military, vintage, cyberpunk, modular, euro, field).

```sh
kiln gen mesh ambulance [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cross-color color` |  | medical cross emblem PBR base color in #RRGGBB hex |
| `-door-open fraction` |  | rear door or ramp open fraction in \[0, 1\] |
| `-height height` | `2.9` | overall vehicle height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `6.8` | overall vehicle length in meters (> 0) |
| `-light-color color` |  | emergency lightbar and strobe emissive color in #RRGGBB hex |
| `-lit` |  | with -style modular, euro or field, light the headlights, emergency roof lightbar and perimeter scene flashers |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | open fraction, 0 or 1: with -style modular, euro or field, open the rear twin medical bay doors to expose the interior stretcher cot |
| `-paint-color color` |  | body paint PBR base color in #RRGGBB hex |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-segments segments` | `20` | radial segments for wheels, beacons, and thrusters (8..64) |
| `-stripe-color color` |  | accent stripe or panel PBR base color in #RRGGBB hex |
| `-style style` | `box` | ambulance style: box, van, military, vintage, or cyberpunk, or modular, euro, or field for the detailed modular box EMS ambulance, European high-roof paramedic van and 4x4 military field ambulance, which take -open and -lit and default to 2.35 x 6.40 x 2.85 m |
| `-tire-color color` |  | rubber tire and underbody PBR base color in #RRGGBB hex |
| `-wheel-radius radius` | `0.44` | wheel or thruster radius in meters (> 0) |
| `-width width` | `2.4` | overall vehicle width in meters (> 0) |

## kiln gen mesh ammobox

Generate procedural military ammo can, artillery crate, belted LMG box, open resupply box, sci-fi energy pack, and stacked pallet GLBs.

```sh
kiln gen mesh ammobox [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | surface finish: olive, tan, wood, black, or scifi (default: style finish) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | open fraction, 0 or 1: open lid or hatch to reveal internal ammo |
| `-rounds int` | `12` | number of visible brass cartridges or energy cells (0..24) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for prop placement variation |
| `-style style` | `can` | ammo box style: can, crate, open, belted, scifi, or stack |

## kiln gen mesh ammocrate

Generate procedural olive-drab wooden military ammo crate, rugged polymer pelican tactical case, and sci-fi armored plasma ordnance pod GLBs.

```sh
kiln gen mesh ammocrate [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | crate body depth in meters (0 uses style default) |
| `-height height` |  | closed crate height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing status lock LEDs and plasma charge canisters on scifi style |
| `-o file` |  | output GLB file (required) |
| `-open fraction` | `0.65` | hinged lid opening fraction in \[0, 1\] (0 closed, 1 wide open) |
| `-seed seed` | `1` | deterministic PRNG seed for interior ordnance and surface variation |
| `-style style` | `wood` | ammo crate style: wood, tactical, or scifi |
| `-width width` |  | crate body width in meters (0 uses style default) |

## kiln gen mesh anchor

Generate procedural ship anchor GLBs (admiralty, stockless, grapnel, shipwreck, monument, danforth, oak-stock-admiralty, naval-stockless, four-fluke-grapnel).

```sh
kiln gen mesh anchor [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chain` | `true` | include heavy forged iron anchor chain draped at base |
| `-depth meters` |  | with oak-stock-admiralty, naval-stockless, four-fluke-grapnel, target depth in meters (0 uses style default) |
| `-finish finish` |  | metal finish: iron, rusted, brass, galvanized, or barnacle; with oak-stock-admiralty, naval-stockless, four-fluke-grapnel, iron, naval\_steel, bronze, rusted, or galvanized (empty uses style default) |
| `-height meters` |  | with oak-stock-admiralty, naval-stockless, four-fluke-grapnel, target height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for chain drape and weathering detail |
| `-stock` | `true` | include wooden/iron cross-stock bar |
| `-style style` | `admiralty` | anchor style: admiralty, stockless, grapnel, shipwreck, monument, danforth, or one of oak-stock-admiralty, naval-stockless, four-fluke-grapnel, the stocked iron-and-oak admiralty, the stockless naval cruiser anchor and the heavy four-fluke grapnel, sized by -height, -width and -depth |
| `-wear wear` | `0.25` | with oak-stock-admiralty, naval-stockless, four-fluke-grapnel, corroded barnacle and patina wear intensity in \[0.0, 1.0\] |
| `-width meters` |  | with oak-stock-admiralty, naval-stockless, four-fluke-grapnel, target width in meters (0 uses style default) |

## kiln gen mesh antenna

Generate procedural rooftop Yagi, cellular, military, broadcast, and sci-fi antenna GLBs.

```sh
kiln gen mesh antenna [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-elements int` | `6` | number of Yagi cross-rods, sector panels, radials, dipole bays, or emitter rings (3..12) |
| `-glow-color color` |  | beacon/signal light material color in #RRGGBB hex (empty uses style default) |
| `-height height` |  | overall antenna mast height in meters (0 uses style default: 3.5 yagi/military, 10.0 cell/broadcast, 6.0 scifi; range 0.8..60.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate top aviation/signal beacon light |
| `-mast-color color` |  | mast/structure material base color in #RRGGBB hex (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-panel-color color` |  | panel/radome material base color in #RRGGBB hex (empty uses style default) |
| `-style style` | `yagi` | antenna style: yagi, cell, military, broadcast, or scifi |

## kiln gen mesh anvil

Generate procedural RPG blacksmith anvils, stump forge blocks, dwarven runic anvils, stake anvils, and anvil stations with tools.

```sh
kiln gen mesh anvil [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall Z depth in metres with blacksmith, runic-plinth, camp (0 uses style default; else in \[0.2, 20\]) |
| `-face-color #rrggbb` | `#b8bfc8` | polished hardened steel top face sRGB #rrggbb colour |
| `-hammer` |  | place a resting blacksmith cross-peen hammer on the anvil face |
| `-height metres` |  | total prop height in metres (0 uses 0.35 bare or 0.85 with stand/stump/stake), or 0 for the style default or in \[0.2, 20\] with blacksmith, runic-plinth, camp |
| `-iron-color #rrggbb` | `#34383e` | forged iron body sRGB #rrggbb colour |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length metres` | `0.72` | overall horn-to-heel anvil length in metres (> 0), or 0 for the style default or in \[0.2, 20\] with blacksmith, runic-plinth, camp |
| `-lit` | `true` | enable glowing red-hot billet and forge ember accents with blacksmith, runic-plinth, camp |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic RNG seed for subtle organic variation |
| `-stand` |  | mount the anvil on a banded wooden tree-stump stand block |
| `-style style` | `london` | anvil style: london, continental, dwarven, stump, stake, or one of blacksmith, runic-plinth, camp, the London-pattern oak-stump, dwarven runic stone-plinth and camp field anvil stations |
| `-tools` | `true` | include cross-peen hammer, iron tongs and forged steel billet on the anvil face with blacksmith, runic-plinth, camp |
| `-wood-color #rrggbb` | `#6b472a` | timber stump and hammer handle sRGB #rrggbb colour |

## kiln gen mesh apothecary

Generate procedural RPG apothecary shop and alchemy atelier GLBs (medieval, victorian, witch, herbalist, alchemist).

```sh
kiln gen mesh apothecary [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chimney` | `true` | include stone or brick chimney stack |
| `-depth depth` | `5.2` | building depth in meters (> 0) |
| `-glass-color color` | `#8ec8d8` | display window, dome, and flask glass color in #RRGGBB hex |
| `-glow-color color` | `#44e8a8` | emissive potion, carboy, and alembic elixir color in #RRGGBB hex |
| `-height height` | `5.6` | wall/eave height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-roof-color color` | `#3f4852` | slate, shingle, tile, or copper roof color in #RRGGBB hex |
| `-roof-pitch pitch` | `38` | roof pitch angle in degrees (10..70) |
| `-seed seed` | `1` | deterministic PRNG seed for prop and framing variation |
| `-segments segments` | `16` | radial segments for flasks, domes, and curved props (8..48) |
| `-stories stories` | `2` | number of stories (1..4) |
| `-style style` | `medieval` | apothecary style: medieval, victorian, witch, herbalist, or alchemist |
| `-vials vials` | `8` | number of display potion vials (0..24) |
| `-wall-color color` | `#d4c8b2` | stone, plaster, or masonry wall color in #RRGGBB hex |
| `-width width` | `6.4` | building width in meters (> 0) |
| `-wood-color color` | `#4a3222` | timber framing, door, and herb-box color in #RRGGBB hex |

## kiln gen mesh aqueduct

Generate procedural Roman stone, ruined, timber flume, industrial steel, and arcane mana aqueduct GLBs.

```sh
kiln gen mesh aqueduct [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bay-span span` | `4.5` | center-to-center bay span in meters (> 0) |
| `-bays bays` | `4` | number of arch or trestle bays (1..16) |
| `-damage intensity` |  | weathering and collapse intensity (0..1) |
| `-height height` | `9` | overall aqueduct height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-moss-color color` |  | moss, rubble, concrete, or crystal accent color in #RRGGBB hex (defaults to style palette) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for rubble, moss, and wave variation |
| `-segments segments` | `16` | arch and pipe curve segments (6..48) |
| `-stone-color color` |  | main masonry, timber, or steel color in #RRGGBB hex (defaults to style palette) |
| `-style style` | `roman` | aqueduct style: roman, ruined, flume, industrial, or arcane |
| `-tiers tiers` | `2` | number of arcade or bracing tiers (1..3) |
| `-trim-color color` |  | voussoir, cornice, catwalk, or bronze trim color in #RRGGBB hex (defaults to style palette) |
| `-water-color color` |  | flowing water or mana stream color in #RRGGBB hex (defaults to style palette) |
| `-water-level fraction` | `0.72` | channel water or mana fill fraction (0..1; 0 for dry) |
| `-width width` | `2.2` | aqueduct deck width in meters (> 0) |

## kiln gen mesh arcade

Generate procedural retro, Japanese candy, cyberpunk and racing simulator arcade cabinet GLBs.

```sh
kiln gen mesh arcade [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` |  | cabinet body color in #RRGGBB hex (empty = style default) |
| `-depth depth` |  | cabinet depth along Z in meters with woodgrain-upright, candy-cab, cyber (0.50..1.60) or classic-upright, astro-candy, racer-pod (0.40..2.80); 0 uses style default |
| `-height height` |  | cabinet height along Y in meters with woodgrain-upright, candy-cab, cyber (1.10..2.60) or classic-upright, astro-candy, racer-pod (0.80..2.60); 0 uses style default |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate emissive CRT screen and marquee (false = powered off); not with classic-upright, astro-candy, racer-pod |
| `-material preset` |  | material preset with woodgrain-upright, candy-cab, cyber: woodgrain, candywhite, obsidian, retrored, or neon (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-players players` | `2` | control players (1 or 2 joystick/button clusters on upright/candy/cocktail; player stations, default 2, with classic-upright, astro-candy, racer-pod) |
| `-screen-color color` | `#28e0ff` | emissive CRT screen color in #RRGGBB hex |
| `-seed seed` | `1` | deterministic PRNG seed for subtle proportion and control variation |
| `-stool` | `true` | include matching cushioned arcade stool(s) with -style astro-candy |
| `-style style` | `upright` | arcade style: upright, candy, cocktail, pinball, racing, one of woodgrain-upright, candy-cab, cyber, the woodgrain T-molding upright, sit-down candy cab and cyberpunk neon pod sized by -width, -depth and -height, or one of classic-upright, astro-candy, racer-pod, the classic marquee upright, Astro City candy cabinet with -stool and sit-down racing simulator pod |
| `-trim-color color` | `#1a1d24` | bezel, deck, and trim color in #RRGGBB hex |
| `-width width` |  | cabinet width along X in meters with woodgrain-upright, candy-cab, cyber (0.45..1.60) or classic-upright, astro-candy, racer-pod (0.40..2.60); 0 uses style default |

## kiln gen mesh arch

Generate freestanding Roman, Gothic, Torii, ruin, and sci-fi archway GLBs.

```sh
kiln gen mesh arch [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` |  | optional body color override in #RRGGBB hex |
| `-depth depth` | `0.8` | front-to-back archway depth in meters (> 0) |
| `-height height` | `4` | total archway height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed (used by ruin style) |
| `-segments segments` | `12` | curve segments along the arch ring (4..48) |
| `-span span` | `3` | clear inner opening span between piers in meters (> 0) |
| `-style style` | `roman` | archway style: roman, gothic, torii, ruin, or scifi |
| `-trim-color color` |  | optional trim/keystone/glow color override in #RRGGBB hex |

## kiln gen mesh archery

Generate procedural archery target, tripod easel, bow rack, quiver, kyudo mato, and training range GLBs (medieval, olympic, range, kyudo, quiver, strawbale).

```sh
kiln gen mesh archery [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-arrows arrows` | `5` | number of embedded arrows in target (0..12) |
| `-bows bows` | `2` | number of bows on rack or stand (0..4) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-quiver` | `true` | include standing leather quiver filled with arrows |
| `-scale scale` | `1` | uniform world scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for arrow dispersion and wood variation |
| `-style style` | `medieval` | archery style: medieval, olympic, range, kyudo, quiver, or strawbale |
| `-theme theme` |  | material theme: medieval, olympic, woodland, or kyudo (empty uses style default) |

## kiln gen mesh arena

Generate a procedural multi-material combat arena GLB (colosseum, bossring, tournament, pit, scifi).

```sh
kiln gen mesh arena [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color #RRGGBB` |  | optional trim/canopy/grate/glow sRGB #RRGGBB colour override |
| `-floor-color #RRGGBB` |  | optional combat floor sRGB #RRGGBB colour override |
| `-gates int` | `2` | number of arena entry archways around the perimeter (1..4) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | enable emissive glow on neon rings and floodlights (defaults to true for scifi) |
| `-o file` |  | output GLB file (required) |
| `-radius metres` | `10` | inner combat floor radius in metres (> 0) |
| `-seed seed` |  | deterministic RNG seed for bossring pillar breakage |
| `-style style` | `colosseum` | arena style: colosseum, bossring, tournament, pit, or scifi |
| `-tiers int` | `5` | number of stepped spectator seating rows (2..10) |
| `-wall-color #RRGGBB` |  | optional bleachers/wall sRGB #RRGGBB colour override |

## kiln gen mesh armchair

Generate procedural wingback club, mid-century molded-plywood lounge, and medieval castle velvet armchair GLBs with optional matching ottoman.

```sh
kiln gen mesh armchair [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.92` | armchair seat-to-back depth in meters (> 0) |
| `-height height` | `1.06` | armchair backrest height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-ottoman` | `true` | include matching footstool ottoman positioned in front of the armchair |
| `-seed seed` | `1` | deterministic PRNG seed for subtle cushion loft and tuft variation |
| `-style style` | `wingback` | armchair style: wingback, lounge, or castle |
| `-width width` | `0.9` | armchair overall width in meters (> 0) |

## kiln gen mesh armor

Generate socket-aligned modular RPG armor and equipment pieces.

```sh
kiln gen mesh armor [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material style` | `steel` | PBR material style: iron, steel, gold, obsidian, leather, or scifi-composite |
| `-o .glb` |  | output .glb file (required) |
| `-ornate level` | `0.5` | ornateness level in \[0, 1\] controlling crests, trim, and rivets |
| `-piece piece` | `helmet` | armor piece: helmet, pauldron, chestplate, gauntlet, greaves, shield, cape, or backpack |
| `-scale factor` | `1` | uniform scale factor applied to the armor piece |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-side side` |  | attachment side: left, right, or pair for paired pieces (pauldron, gauntlet, greaves) and left or right for shield; defaults to left for sided pieces |
| `-wind-colors` |  | with -piece cape, write the cloth-pin weights kiln clothsim -pin vcolor reads into COLOR\_0 (R, G and B, 0 at the shoulders to 1 at the hem), which viewers multiply into the base color |

## kiln gen mesh armoredcar

Generate procedural armored car GLBs (8x8 recon APC, 4x4 turreted scout car, and urban tactical SWAT carrier).

```sh
kiln gen mesh armoredcar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth length` | `6.8` | overall vehicle length along Z in meters (> 0) |
| `-height height` | `2.8` | overall vehicle height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing headlights, taillights, and tactical roof strobe/lightbar |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for stowage and detail variation |
| `-style style` | `recon` | armored car style: recon, scout, or swat |
| `-turret angle` |  | roof turret yaw angle in degrees (-180..180) |
| `-width width` | `2.7` | overall vehicle width in meters (> 0) |

## kiln gen mesh armorstand

Generate procedural medieval knight plate, samurai yoroi, and viking armor display stand GLBs.

```sh
kiln gen mesh armorstand [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-crest` | `true` | include helmet plume, crescent maedate, or brow crest ornament |
| `-depth metres` | `0.62` | overall stand depth in metres (0.25..4.0) |
| `-height metres` | `1.85` | overall stand height in metres (0.60..5.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle trim and strap variation |
| `-style style` | `knight` | armor stand style: knight, samurai, or viking |
| `-weapon` | `true` | include mounted display weapon (longsword, katana, or bearded axe) |
| `-width metres` | `0.78` | overall stand width in metres (0.25..4.0) |

## kiln gen mesh armoryrack

Generate procedural armory weapon rack, armor stand, tactical gun locker, samurai dojo stand, heraldic wall plaque, and sci-fi armory bay GLBs (medieval, armorstand, tactical, samurai, wall, scifi).

```sh
kiln gen mesh armoryrack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | rack material finish: oak, iron, tactical, lacquer, or scifi (empty selects style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform overall scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for weapon and accessory variation |
| `-shields` | `true` | include shields, helmets, or secondary armor gear on the rack |
| `-slots slots` | `5` | number of weapon display slots (3..8) |
| `-style style` | `medieval` | armory rack style: medieval, armorstand, tactical, samurai, wall, or scifi |

## kiln gen mesh astrolabe

Generate procedural medieval brass planispheric, mariner, spherical, arcane, pedestal, and monumental astrolabe GLBs.

```sh
kiln gen mesh astrolabe [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` | `brass` | metal finish: brass, bronze, gold, silver, or arcane |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | include emissive star and rune crystal accents (defaults true for arcane) |
| `-o file` |  | output GLB file (required) |
| `-rings rings` | `3` | concentric gimbal rings for spherical and arcane styles (2..5) |
| `-rotation angle` | `35` | alidade and rete rotation angle in degrees (0..360) |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `42` | deterministic PRNG seed for star pointers and ring orientations |
| `-style style` | `planispheric` | astrolabe style: planispheric, mariner, spherical, arcane, pedestal, or monument |

## kiln gen mesh atm

Generate procedural urban bank ATM, store kiosk, walk-up bay, drive-up pedestal, heist-damaged ATM, cyberpunk credit terminal, bank lobby kiosk, wall-mount cash dispenser, and neon crypto terminal GLBs.

```sh
kiln gen mesh atm [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-canopy` |  | include protective top rain hood/canopy (defaults true for walkup and driveup unless explicitly set) |
| `-color color` |  | cabinet color scheme: navy, silver, black, green, or cyber (empty uses style default) |
| `-depth depth` |  | overall depth along Z in meters with lobby, wall, crypto-terminal (0 = style default; 0.30..3.00) |
| `-height height` |  | overall height along Y in meters with lobby, wall, crypto-terminal (0 = style default; 1.00..3.50) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive glowing screen, header marquee, and card-slot LED |
| `-material style` |  | material style with lobby, wall, crypto-terminal: bank-blue, brushed-steel, obsidian, or neon-slate (empty uses style default); the other styles take -color |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier (> 0); lobby, wall, crypto-terminal take -width, -depth and -height |
| `-seed seed` | `1` | deterministic PRNG seed for heist debris, wires, and subtle detail variation |
| `-style style` | `bank` | ATM style: bank, store, walkup, cyber, heist, driveup, or one of lobby, wall, crypto-terminal, the freestanding bank lobby kiosk with privacy hood, recessed wall-mount street cash dispenser and cyberpunk neon crypto terminal sized by -width, -depth and -height |
| `-width width` |  | overall width along X in meters with lobby, wall, crypto-terminal (0 = style default; 0.40..4.00) |

## kiln gen mesh axe

Generate a grip-centered procedural 3D axe, greataxe, hatchet, halberd, or sci-fi plasma axe GLB.

```sh
kiln gen mesh axe [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blade-color #RRGGBB` |  | optional #RRGGBB blade steel or sci-fi emissive energy colour |
| `-grip-color #RRGGBB` |  | optional #RRGGBB leather/tactical grip colour |
| `-haft-color #RRGGBB` |  | optional #RRGGBB shaft/haft colour |
| `-head-size scale` | `1` | blade head scale multiplier in \[0.5, 2.0\] |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | total weapon length in metres (0 = style default: 0.95m battleaxe/scifi, 1.55m greataxe, 2.10m halberd, 0.45m hatchet) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` |  | deterministic variation seed |
| `-style style` | `battleaxe` | axe style: battleaxe, greataxe, hatchet, halberd, or scifi |

## kiln gen mesh backhoe

Generate procedural construction backhoe loader, compact mini trencher tractor, and heavy quarry wheel-loader backhoe GLBs (standard, compact, heavy).

```sh
kiln gen mesh backhoe [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` | `6.2` | overall machine length in metres (> 0) |
| `-dig factor` | `0.35` | rear backhoe arm extension and front loader bucket lift factor in \[0, 1\] |
| `-height metres` | `3.2` | overall machine height in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive glow on cab roof work floodlights, headlights, and amber warning beacon |
| `-o .glb` |  | output .glb file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for backhoe swing, hydraulic hose, and wheel hub variation |
| `-style style` | `standard` | backhoe style: standard, compact, or heavy |
| `-width metres` | `2.4` | overall machine width in metres (> 0) |

## kiln gen mesh backpack

Generate procedural game-ready backpack prop GLBs (tactical, adventurer, hiking, school, scifi, courier).

```sh
kiln gen mesh backpack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bedroll` |  | include rolled sleeping pad/bedroll on top (default true for adventurer and hiking) |
| `-color color` |  | pack color palette: olive, tan, leather, navy, red, or scifi (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-pouches pouches` | `2` | number of external pouches (1..4) |
| `-scale scale` | `1` | uniform scale multiplier (0.05..20.0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle organic prop variation |
| `-style style` | `tactical` | backpack style: tactical, adventurer, hiking, school, scifi, or courier |

## kiln gen mesh baggagebelt

Generate procedural airport baggage claim carousel, factory powered roller conveyor, and sci-fi cargo bay magnetic transfer belt GLBs.

```sh
kiln gen mesh baggagebelt [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `2.5` | overall assembly height including overhead gantry in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `7.2` | overall belt or carousel length along X in meters (> 0) |
| `-lit` | `true` | enable overhead glowing carousel/status display and warning beacon |
| `-luggage int` | `3` | number of suitcases or cargo crates resting on the belt (0..6) |
| `-material preset` |  | material preset: stainless, industrial, painted, or titanium (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for curtain strip and luggage variation |
| `-style style` | `carousel` | conveyor style: carousel, factory, or scifi |
| `-width width` | `3.2` | overall belt or carousel width along Z in meters (> 0) |

## kiln gen mesh bakery

Generate procedural bakery shopfront building GLBs (parisian, medieval, victorian, pizzeria, modern).

```sh
kiln gen mesh bakery [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-awning-a-color color` |  | primary awning stripe color in #RRGGBB hex (empty uses style default) |
| `-awning-b-color color` |  | secondary awning stripe color in #RRGGBB hex (empty uses style default) |
| `-awning-depth depth` | `1.15` | shopfront awning or canopy projection depth in meters (>= 0) |
| `-chimney` | `true` | include bakehouse chimney or oven exhaust flue |
| `-depth depth` | `4.8` | building footprint depth in meters (> 0) |
| `-glass-color color` |  | display window glass tint color in #RRGGBB hex (empty uses style default) |
| `-glow-color color` |  | warm interior display and pendant light emissive color in #RRGGBB hex (empty uses style default) |
| `-height height` | `4.2` | main wall/eave height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-roof-color color` |  | roof slate/shingle/tile color in #RRGGBB hex (empty uses style default) |
| `-seed seed` | `1` | deterministic PRNG seed for pastry, firewood, and table variation |
| `-segments segments` | `16` | radial and curve tessellation segments (6..48) |
| `-style style` | `parisian` | bakery style: parisian, medieval, victorian, pizzeria, or modern |
| `-tables tables` | `2` | number of outdoor sidewalk bistro tables (0..6) |
| `-wall-color color` |  | masonry/stucco wall color in #RRGGBB hex (empty uses style default) |
| `-width width` | `6.4` | building frontage width in meters (> 0) |

## kiln gen mesh balcony

Generate modular iron, stone, modern, fireescape, and medieval balcony GLBs.

```sh
kiln gen mesh balcony [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-corbels` | `true` | include underside wall-support corbels, struts, or knee-braces |
| `-deck-color color` | `#b8b0a2` | deck slab material color in #RRGGBB hex |
| `-depth depth` | `1.1` | balcony depth projection from wall in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-rail-color color` | `#26282b` | railing material color in #RRGGBB hex |
| `-rail-height height` | `1.05` | railing height above deck floor in meters (> 0) |
| `-style style` | `iron` | balcony style: iron, stone, modern, fireescape, or medieval |
| `-width width` | `2.6` | balcony width in meters (> 0) |

## kiln gen mesh ballista

Generate a procedural medieval siege ballista, Roman scorpion, rampart turret, harpoon launcher, or elven repeating ballista GLB.

```sh
kiln gen mesh ballista [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-elev angle` | `10` | aim pitch angle in degrees (in \[-15, 45\]) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `2.2` | firing rail length in metres (in \[0.4, 20\]) |
| `-loaded` | `true` | draw the bowstring back and place a bolt or harpoon on the rail |
| `-metal-color #RRGGBB` | `#4a4f55` | sRGB #RRGGBB colour for iron/brass fittings and bolt heads |
| `-o file` |  | output GLB file (required) |
| `-rope-color #RRGGBB` | `#b89c6f` | sRGB #RRGGBB colour for torsion skeins, bowstring, and rope coils |
| `-seed seed` | `1` | deterministic variation seed |
| `-span wingspan` | `2` | bow-arm tip-to-tip wingspan in metres (in \[0.4, 20\]) |
| `-style style` | `siege` | ballista style: siege, scorpion, rampart, harpoon, or elven |
| `-wood-color #RRGGBB` | `#6b4423` | sRGB #RRGGBB colour for timber frame components |

## kiln gen mesh ballooncart

Generate procedural carnival, park, and festival helium balloon vendor cart GLBs.

```sh
kiln gen mesh ballooncart [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-balloons count` | `18` | floating balloon count (1 to 64) |
| `-depth depth` | `0.85` | cart depth in meters (0.4 to 3.0) |
| `-height height` | `2.2` | canopy height in meters (1.2 to 5.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | enable glowing marquee sign lights and illuminated LED balloons |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for balloon placement and tilt |
| `-style style` | `carnival` | cart style: carnival, park, or festival |
| `-width width` | `1.4` | cart width in meters (0.5 to 4.0) |

## kiln gen mesh bamboofence

Generate procedural Japanese garden and tropical bamboo fence GLBs (kenninji, yotsume, gate, palisade, corner, roof).

```sh
kiln gen mesh bamboofence [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-fence-height height` |  | fence height in meters (0 uses style default, otherwise 0.5..5.0) |
| `-finish finish` | `aged` | bamboo finish palette: fresh, aged, charred, golden, or mossy |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-knots` | `true` | include decorative black palm-twine lashing knots |
| `-length length` |  | fence panel length in meters (0 uses style default, otherwise 0.6..12.0) |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for culm node and height variation |
| `-style style` | `kenninji` | bamboo fence style: kenninji, yotsume, gate, palisade, corner, or roof |

## kiln gen mesh bandsaw

Generate a procedural vertical woodshop, horizontal metal-cutting, or heavy sawmill/butcher industrial bandsaw GLB.

```sh
kiln gen mesh bandsaw [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall bandsaw depth in metres (0 uses style default; range \[0.4, 3.5\]) |
| `-height height` |  | overall bandsaw height in metres (0 uses style default; range \[0.6, 3.5\]) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive gooseneck worklamp and green/red magnetic switch indicators |
| `-material preset` |  | enamel/body preset: green, grey, blue, red, stainless, or weathered (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | hinged wheel-cover door open fraction in \[0, 1\] revealing spoked wheels and toothed blade |
| `-seed seed` | `1` | deterministic PRNG seed for detail and fence/vise positioning variation |
| `-style style` | `woodshop` | bandsaw style: woodshop, metal, or sawmill |
| `-width width` |  | overall bandsaw width in metres (0 uses style default; range \[0.4, 3.5\]) |

## kiln gen mesh bandstand

Generate procedural park music bandstand, acoustic concert bandshell, and seaside promenade pavilion GLBs (victorian, shell, seaside).

```sh
kiln gen mesh bandstand [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `8` | overall bandstand depth in meters (> 0) |
| `-height height` | `6.5` | overall bandstand height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate warm chandelier, stage footlights, and festoon concert lights |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle architectural variation |
| `-sides sides` | `8` | number of polygon sides for victorian or seaside pavilion (6..12) |
| `-steps steps` | `4` | number of front entry steps (2..8) |
| `-style style` | `victorian` | bandstand style: victorian, shell, or seaside |
| `-width width` | `8` | overall bandstand width in meters (> 0) |

## kiln gen mesh bank

Generate procedural bank building and vault chamber GLBs (classical, frontier, artdeco, vault, cyberpunk).

```sh
kiln gen mesh bank [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | emissive ticker/status or boardwalk accent color in #RRGGBB hex (empty uses style default) |
| `-columns count` | `6` | column, fin, or vault locking-bolt count (2..16; uses style default when unset) |
| `-depth depth` | `12` | overall building depth in meters (> 0; uses style default when unset) |
| `-glass-color color` |  | tinted window and atrium glass color in #RRGGBB hex (empty uses style default) |
| `-gold-color color` |  | gilded brass trim and medallion color in #RRGGBB hex (empty uses style default) |
| `-height height` | `10.5` | overall building height in meters (> 0; uses style default when unset) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metal-color color` |  | brushed steel/bronze/tin hardware color in #RRGGBB hex (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for architectural detail variation |
| `-segments segments` | `24` | radial curve segments for columns, arches, and vault door (8..64) |
| `-steps steps` | `5` | entry stair steps (1..12; uses style default when unset) |
| `-stone-color color` |  | stone/brick/concrete structure color in #RRGGBB hex (empty uses style default) |
| `-style style` | `classical` | bank style: classical, frontier, artdeco, vault, or cyberpunk |
| `-vault-open fraction` |  | vault door swing fraction in \[0, 1\] (0=closed, 1=open) |
| `-width width` | `16` | overall building width in meters (> 0; uses style default when unset) |

## kiln gen mesh banquet

Generate a procedural medieval great-hall banquet table setpiece GLB (royal, viking, tavern, gothic, outdoor, round).

```sh
kiln gen mesh banquet [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-candles` | `true` | include lit table candelabras |
| `-cloth` | `true` | include draped table runner or tablecloth |
| `-feast` | `true` | populate table with platters, goblets, tankards, and bread |
| `-finish finish` |  | material finish: royal, oak, viking, gothic, or rustic (empty selects style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale factor (> 0, \<= 10) |
| `-seats int` | `8` | number of place settings (4..12) |
| `-seed seed` | `1` | deterministic PRNG seed for prop placement and cloth variation |
| `-style style` | `royal` | banquet style: royal, viking, tavern, gothic, outdoor, or round |

## kiln gen mesh barbell

Generate procedural Olympic barbell, lifting platform, dumbbell rack, kettlebell rack, plate tree, and EZ-curl stand GLBs.

```sh
kiln gen mesh barbell [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bumper style` | `competition` | plate style: competition, black, iron, or chrome |
| `-chalk` |  | include a freestanding chalk bowl stand |
| `-dumbbells pairs` | `5` | number of graduated hex dumbbell pairs for dumbbellrack (1..12) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-kettlebells kettlebells` | `6` | number of graduated cast-iron kettlebells for kettlebell style (1..16) |
| `-o file` |  | output GLB file (required) |
| `-plates plates` | `3` | number of bumper/iron plates per side (1..6) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle placement variation |
| `-style style` | `olympic` | gym prop style: olympic, platform, dumbbellrack, kettlebell, platetree, or curlbar |

## kiln gen mesh barcounter

Generate procedural pub, saloon, and neon nightclub bar counters with footrails, taps, bottles, and barstools.

```sh
kiln gen mesh barcounter [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.2` | counter assembly depth along Z in meters (> 0) |
| `-height height` | `1.12` | countertop height along +Y in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing under-bar LED strips, tap medallions, and signage |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for bottle, glass, and stool placement variation |
| `-stools int` | `3` | number of barstools lined up along the front rail (0..5) |
| `-style style` | `pub` | bar counter style: pub, saloon, or neon |
| `-width width` | `3.6` | counter width along X in meters (> 0) |

## kiln gen mesh barn

Generate a procedural gambrel barn, grain silo, horse stable, hay shed, or staddle-stone granary GLB.

```sh
kiln gen mesh barn [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional footprint depth in metres (0 uses style default) |
| `-height metres` |  | optional ridge or overall height in metres (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-roof-color #RRGGBB` |  | optional roof sRGB #RRGGBB material colour override |
| `-seed seed` | `1` | deterministic seed for subtle architectural variation |
| `-silo` |  | attach a side cylindrical grain silo next to a gambrel barn |
| `-style style` | `gambrel` | building style: gambrel, silo, stable, shed, or granary |
| `-trim-color #RRGGBB` |  | optional trim/timber sRGB #RRGGBB material colour override |
| `-wall-color #RRGGBB` |  | optional wall sRGB #RRGGBB material colour override |
| `-width metres` |  | optional footprint width in metres (0 uses style default) |

## kiln gen mesh barrel

Generate procedural wooden barrels, oil drums, explosive barrels, kegs, and sci-fi canisters.

```sh
kiln gen mesh barrel [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` |  | body material base color in #RRGGBB hex (empty uses style default) |
| `-bulge bulge` | `-1` | belly bulge factor 0..0.4 (-1 uses style default: 0.15 for wooden/keg, 0.0 for oildrum/explosive/scifi) |
| `-height height` | `0.9` | overall barrel height in meters (> 0) |
| `-hoop-color color` |  | hoop/rim material base color in #RRGGBB hex (empty uses style default) |
| `-hoops hoops` | `4` | number of metal hoops or ribs (0..12) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open-top` |  | remove top lid and carve a hollow interior cavity |
| `-radius radius` | `0.3` | base radius in meters (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for stave/dent variation |
| `-segments segments` | `20` | radial segments (6..128) |
| `-style style` | `wooden` | barrel style: wooden, oildrum, explosive, keg, or scifi |

## kiln gen mesh barricade

Generate tactical cover and defensive barricade GLBs (sandbag, jersey, spikes, sawhorse, scifi).

```sh
kiln gen mesh barricade [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | accent material color in #RRGGBB hex (empty uses style default) |
| `-body-color color` |  | primary material color in #RRGGBB hex (empty uses style default) |
| `-curve angle` |  | arc curvature angle in degrees (0..90) |
| `-height height` | `1.1` | cover height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `2.4` | barricade length in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for organic bag/stake jitter |
| `-style style` | `sandbag` | barricade style: sandbag, jersey, spikes, sawhorse, or scifi |

## kiln gen mesh barricadewall

Generate procedural concrete Jersey/T-wall barrier, stacked sandbag trench barricade, and sci-fi energy/ballistic riot shield wall GLBs.

```sh
kiln gen mesh barricadewall [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-damage damage` | `0.2` | battle damage and wear level in \[0.0, 1.0\] |
| `-depth depth` |  | overall wall depth in meters (0 uses style default; 0.3..6.0) |
| `-height height` |  | overall wall height in meters (0 uses style default; 0.5..5.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing energy barrier field, perimeter beacons, or field lights |
| `-material material` |  | surface material preset: weathered, desert, urban, military, or tactical (default: style default) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for damage, sandbag stacking, and variations |
| `-struts` | `true` | include deployable rear stabilizing struts / outriggers |
| `-style style` | `concrete` | barricade wall style: concrete, sandbag, or scifi |
| `-toprail string` |  | top rail attachment: wire, chevron, or none (default: style default) |
| `-viewport` | `true` | include recessed firing slit / viewing viewport embrasure |
| `-width width` |  | overall wall width in meters (0 uses style default; 0.8..12.0) |

## kiln gen mesh baseball

Generate procedural baseball backstop, dugout, batting cage, mound, bat rack, stadium backstop, and chain-link park softball dugout GLBs.

```sh
kiln gen mesh baseball [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-balls balls` | `12` | number of stitched leather balls to place (0..64) |
| `-bats bats` | `6` | number of ash wood bats to place (0..24) |
| `-bench` | `true` | include a wooden team dugout bench |
| `-depth depth` | `3.5` | overall prop depth in meters (> 0; 1.2..5, default 2.2, with -style park-dugout) |
| `-fence-height height` | `4` | backstop, cage, dugout, or netting height in meters (> 0; overall roof height 1.8..4.5, default 2.5, with -style park-dugout) |
| `-gear` | `true` | include team gear (duffel bag, hanging bats, water jug, softballs) with -style park-dugout |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for bat, ball, and prop placement |
| `-style style` | `backstop` | baseball prop style: backstop, dugout, battingcage, mound, batrack, stadium, or park-dugout, the galvanized chain-link community park softball dugout with a corrugated roof |
| `-width width` | `6` | overall prop width in meters (> 0; 2.4..18, default 6, with -style park-dugout) |

## kiln gen mesh basketball

Generate procedural NBA arena hoop, streetball gooseneck hoop, portable driveway hoop, indoor half-court, and Pop-A-Shot arcade basketball GLBs.

```sh
kiln gen mesh basketball [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-backboard-height height` | `1.07` | backboard height in meters (> 0) |
| `-backboard-width width` | `1.83` | backboard width in meters (> 0) |
| `-ball` | `true` | include ribbed leather basketball(s) with black seams |
| `-ball-color color` |  | pebbled leather basketball color in #RRGGBB hex (default: style palette) |
| `-glass-color color` |  | tempered glass, acrylic, or backboard panel color in #RRGGBB hex (default: style palette) |
| `-height height` | `3.05` | rim height above floor in meters (> 0; scales arcade unit proportionally) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-net-color color` |  | braided nylon or metallic chain net color in #RRGGBB hex (default: style palette) |
| `-o file` |  | output GLB file (required) |
| `-pad-color color` |  | protective foam padding, ballast base, or ramp color in #RRGGBB hex (default: style palette) |
| `-post-color color` |  | steel stanchion, gooseneck, or frame color in #RRGGBB hex (default: style palette) |
| `-rim-color color` |  | breakaway steel rim color in #RRGGBB hex (default: style palette) |
| `-rim-radius radius` | `0.229` | breakaway steel rim radius in meters (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for ball placement and clock variation |
| `-segments segments` | `20` | radial mesh segments for poles, rims, and basketballs (8..48) |
| `-shot-clock` | `true` | include glowing LED 24-second shot clock or arcade scoreboard |
| `-style style` | `arena` | basketball prop style: arena, streetball, driveway, court, or arcade |

## kiln gen mesh basketballhoop

Generate procedural basketball hoop GLBs (street gooseneck park goal, pro acrylic arena stanchion, and portable driveway hoop).

```sh
kiln gen mesh basketballhoop [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.8` | stanchion and overhang depth in meters (> 0) |
| `-height height` | `3.05` | rim height above ground in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing red LED shot-clock and backboard buzzer border |
| `-net` | `true` | include hanging woven nylon or metallic chain-link net |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for net sway and detail variation |
| `-style style` | `street` | hoop style: street, arena, or driveway |
| `-width width` | `1.83` | backboard reference width in meters (> 0) |

## kiln gen mesh bathtub

Generate procedural Victorian clawfoot, Japanese hinoki ofuro, modern freestanding, medieval wooden stave, and Roman marble bathtub GLBs.

```sh
kiln gen mesh bathtub [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-faucet` | `true` | include metallic faucet spout and valve handles |
| `-height height` | `0.62` | tub rim height along Y in meters (0.30..2.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `1.65` | outer tub length along X in meters (0.60..4.0) |
| `-metal-color color` |  | faucet, feet, hoops, and drain metal color in #RRGGBB hex (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-style style` | `clawfoot` | bathtub style: clawfoot, hinoki, modern, wooden, or roman |
| `-tub-color color` |  | tub body base color in #RRGGBB hex (empty uses style default) |
| `-water` |  | fill the tub interior with a glossy translucent bathwater surface |
| `-water-color color` |  | bathwater surface color in #RRGGBB hex (empty uses style default) |
| `-width width` | `0.78` | outer tub width along Z in meters (0.45..3.0) |

## kiln gen mesh bathyscaphe

Generate procedural deep-ocean research submersible, bathyscaphe, ROV, solo explorer, steampunk, and sci-fi mini-sub GLBs.

```sh
kiln gen mesh bathyscaphe [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-arms` | `true` | include articulated robotic manipulator claws |
| `-color palette` |  | hull color palette: yellow, orange, white, navy, or scifi (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive front LED/halogen floodlight array |
| `-o file` |  | output GLB file (required) |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `42` | deterministic PRNG seed |
| `-skids` | `true` | include protective bottom landing skids |
| `-style style` | `research` | submersible style: research, trieste, rov, solo, steampunk, or scifi |

## kiln gen mesh batteringram

Generate procedural medieval siege battering ram GLBs (covered, open, or war).

```sh
kiln gen mesh batteringram [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `5.6` | overall ram depth in meters \[2.0, 24.0\] |
| `-height height` | `3.2` | overall canopy or frame height in meters \[1.2, 14.0\] |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for timber wear, bolts, and ember variation |
| `-style style` | `covered` | battering ram style: covered, open, or war |
| `-swing degrees` |  | ram beam swing degrees \[-25, 25\] (negative pullback, positive strike) |
| `-width width` | `2.4` | overall carriage width in meters \[1.0, 12.0\] |

## kiln gen mesh bazaar

Generate procedural bazaar and market-street GLB environment kits (souk, medieval, nightmarket, moroccan, cyberpunk).

```sh
kiln gen mesh bazaar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-awning-a-color color` |  | primary awning/canopy color in #RRGGBB hex (empty uses style default) |
| `-awning-b-color color` |  | secondary awning/accent color in #RRGGBB hex (empty uses style default) |
| `-awnings` | `true` | include overhead draped canopies, pitched awnings, or rain canopies |
| `-height height` | `4.2` | overall arcade/canopy height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lanterns` | `true` | include emissive hanging lanterns or neon signboards |
| `-length length` | `12` | bazaar street length in meters (> 0) |
| `-light-color color` |  | emissive lantern/neon glow color in #RRGGBB hex (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for stall prop and canopy variation |
| `-segments segments` | `12` | arch, curve, and cylindrical segments (6..32) |
| `-stalls bays` | `4` | number of merchant stall bays per side (1..12) |
| `-style style` | `souk` | bazaar style: souk, medieval, nightmarket, moroccan, or cyberpunk |
| `-wall-color color` |  | wall/paving base color in #RRGGBB hex (empty uses style default) |
| `-width width` | `6.4` | overall bazaar width in meters (> 0) |
| `-wood-color color` |  | timber/crate base color in #RRGGBB hex (empty uses style default) |

## kiln gen mesh beacon

Generate procedural sci-fi, radio, buoy, pylon, and signal-fire beacon GLBs.

```sh
kiln gen mesh beacon [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-active` | `true` | illuminate the emissive beacon core, lantern, or signal fire |
| `-beam` |  | add a translucent emissive vertical sky-marker light pillar above the beacon |
| `-body-color color` |  | primary hull/structure color in #RRGGBB hex (empty uses style default) |
| `-glow-color color` |  | emissive beacon/beam color in #RRGGBB hex (empty uses style default) |
| `-height height` | `3.2` | overall beacon height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-radius radius` | `0.75` | base footprint radius in meters (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for structural variation |
| `-style style` | `scifi` | beacon style: scifi, radio, buoy, pylon, or signal |
| `-trim-color color` |  | secondary frame/trim color in #RRGGBB hex (empty uses style default) |

## kiln gen mesh bed

Generate procedural RPG inn, canopy, bunk, bedroll, and sci-fi berth bed GLBs.

```sh
kiln gen mesh bed [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blanket` | `true` | add draped folded blanket layer over the lower mattress |
| `-blanket-color color` | `#7c2d2d` | blanket material color in #RRGGBB hex |
| `-frame-color color` | `#6b4423` | frame material color in #RRGGBB hex |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `2` | bed length in meters (0.6..8.0) |
| `-o file` |  | output GLB file (required) |
| `-pillows pillows` | `1` | number of pillows (0..2) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle cushion variation |
| `-sheet-color color` | `#e8e2d5` | sheet and pillow material color in #RRGGBB hex |
| `-style style` | `inn` | bed style: inn, canopy, bunk, bedroll, or scifi; kiln gen mesh bunkbed and kiln gen mesh canopybed are the full versions of bunk and canopy |
| `-width width` | `1.1` | bed width in meters (0.4..8.0) |

## kiln gen mesh beehive

Generate procedural Langstroth, woven skep, wild, hollow-log, and garden bee hotel GLBs.

```sh
kiln gen mesh beehive [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` |  | hive body base color in #RRGGBB hex (empty uses style default) |
| `-boxes boxes` | `2` | number of stacked hive super boxes on langstroth (1..4) |
| `-honey` | `true` | include glossy golden dripping honey accents around entrance and base |
| `-honey-color color` |  | dripping honey accent color in #RRGGBB hex (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-roof-color color` |  | roof, lid, stand, or branch base color in #RRGGBB hex (empty uses style default) |
| `-seed seed` | `1` | deterministic PRNG seed for organic variation |
| `-style style` | `langstroth` | beehive style: langstroth, skep, wild, log, or hotel |

## kiln gen mesh beehivebox

Generate procedural farmyard Langstroth apiary beehive, medieval woven straw skep, and rustic Kenyan top-bar beehive GLBs.

```sh
kiln gen mesh beehivebox [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | optional target overall depth in meters (0 uses style default, otherwise 0.15..10) |
| `-finish finish` | `cream` | painted wood finish: cream, sage, honey, or weathered |
| `-height height` |  | optional target overall height in meters (0 uses style default, otherwise 0.15..10) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-props` | `true` | include companion apiary props (brass smoker or terracotta honey pot) |
| `-seed seed` | `1` | deterministic PRNG seed for organic straw, wood, and prop variation |
| `-style style` | `langstroth` | beehive style: langstroth, skep, or topbar |
| `-tiers boxes` | `3` | number of stacked brood and honey super boxes on langstroth (2..4) |
| `-width width` |  | optional target overall width in meters (0 uses style default, otherwise 0.15..10) |

## kiln gen mesh beekeeping

Generate procedural beekeeping apiary, Langstroth hive, straw skep, and harvest table GLBs.

```sh
kiln gen mesh beekeeping [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.9` | assembly depth in meters (> 0) |
| `-height height` | `1.25` | reference assembly height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | open fraction, 0 or 1: prop hive lid open to reveal golden honeycomb frames |
| `-seed seed` | `1` | deterministic PRNG seed for prop and color variation |
| `-style style` | `apiary` | beekeeping style: apiary, skep, or harvest |
| `-supers boxes` | `2` | number of stacked hive super boxes (1..5) |
| `-width width` | `1.6` | assembly width in meters (> 0) |

## kiln gen mesh beerbarrel

Generate procedural tavern ale keg, stacked wine cask cellar rack, and pirate rum barrel cluster GLBs (keg, rack, cluster).

```sh
kiln gen mesh beerbarrel [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall depth along Z in meters (0 = style default; 0.3..6.0) |
| `-height height` |  | overall height along Y in meters (0 = style default; 0.3..6.0) |
| `-hoops hoops` | `4` | forged iron hoops per barrel (2..8) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-props` | `true` | include tavern and dockside accent props (bucket, mug, chocks, rope, crate, bottle, lantern) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle prop placement variation |
| `-segments segments` | `24` | radial segments for barrel staves and hoops (12..48) |
| `-style style` | `keg` | barrel composition style: keg, rack, or cluster |
| `-width width` |  | overall width along X in meters (0 = style default; 0.3..6.0) |

## kiln gen mesh beertap

Generate procedural pub draft-beer tap tower, kegerator, cask pump, tavern keg, and cyberpunk bar dispenser GLBs (tbar, bridge, kegerator, cask, tavern, cyber).

```sh
kiln gen mesh beertap [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | metallic finish: brass, chrome, copper, black, or cyber (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include backlit glowing tap medallions and neon accents |
| `-o file` |  | output GLB file (required) |
| `-pints int` | `2` | number of foaming pint glasses or wooden tankards on drip tray (0..4) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for handle profiles, foam variation, and pint placement |
| `-style style` | `tbar` | beer tap style: tbar, bridge, kegerator, cask, tavern, or cyber |
| `-taps faucets` | `4` | number of draft faucets (2..6) |

## kiln gen mesh bell

Generate procedural acoustic bell, belfry, bonsho, ship, handbell, and desk call bell GLBs.

```sh
kiln gen mesh bell [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bell-color color` |  | bell bronze/brass base color in #RRGGBB hex (default depends on style) |
| `-frame` | `true` | include timber belfry/pavilion support frame for church and temple styles |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-radius radius` |  | bell mouth outer radius in meters (0 uses style default: 0.45 church/temple, 0.16 ship, 0.06 handbell/desk) |
| `-style style` | `church` | bell prop style: church, temple, ship, handbell, or desk |
| `-swing angle` |  | bell swing tilt angle in degrees (-45 to 45) |
| `-wood-color color` | `#5c3d24` | timber yoke, frame, and handle base color in #RRGGBB hex |

## kiln gen mesh bellstand

Generate a procedural Japanese bonsho temple bell pavilion, medieval timber belfry frame, or nautical brass ship-bell stanchion GLB.

```sh
kiln gen mesh bellstand [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` | `2.4` | stand depth along Z in metres (> 0) |
| `-height metres` | `3.2` | stand height along Y in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for patina, timber, and detail variation |
| `-style style` | `bonsho` | bell stand style: bonsho, belfry, or nautical |
| `-swing degrees` |  | bell or striker swing degrees in \[-25, 25\] |
| `-width metres` | `2.4` | stand width along X in metres (> 0) |

## kiln gen mesh belltower

Generate procedural church belfry, mission bell-wall, temple shoro, campanile, Orthodox, and ruined bell tower GLBs.

```sh
kiln gen mesh belltower [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bells bells` | `1` | number of cast-bronze bells (1..4) |
| `-finish finish` |  | tower structure finish: limestone, brick, stucco, cedar, mossy (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform model scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for masonry and weathering variation |
| `-spire` | `true` | include tall spire, cupola, or cross finial |
| `-style style` | `gothic` | bell tower style: gothic, mission, japanese, campanile, orthodox, ruined |

## kiln gen mesh bench

Generate procedural park, tavern, stone, picnic, and modern bench GLBs.

```sh
kiln gen mesh bench [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-armrests` | `true` | include armrests or carved side volutes (defaults to true for park, false for other styles unless set) |
| `-backrest` | `true` | include backrest (defaults to true for park, false for other styles unless set) |
| `-frame-color color` |  | frame/pedestal base color in #RRGGBB hex (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `1.8` | overall bench length in meters (0.6..6.0) |
| `-o file` |  | output GLB file (required) |
| `-seat-height height` | `0.45` | seat height in meters (0.25..0.85) |
| `-seed seed` | `1` | deterministic PRNG seed for organic plank and stone variation |
| `-slats slats` | `4` | number of wooden slats on seat and backrest (1..12) |
| `-style style` | `park` | bench style: park, tavern, stone, picnic, or modern |
| `-wood-color color` |  | seat/plank base color in #RRGGBB hex (empty uses style default) |

## kiln gen mesh bike

Generate procedural bicycle, sportbike, chopper, scooter, and cyberpunk light-cycle GLBs (bicycle, sport, chopper, scooter, lightcycle).

```sh
kiln gen mesh bike [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-basket` |  | add front wire basket on bicycle or rear delivery box on scooter |
| `-frame-color color` | `#c82b24` | painted frame or fairing color in #RRGGBB hex |
| `-glow-color color` | `#38e8ff` | headlight and neon rim glow color in #RRGGBB hex |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall vehicle length in meters (0 uses realistic style default, else 0.4..10.0) |
| `-lit` | `true` | illuminate headlight, taillight, and lightcycle neon wheel rims |
| `-o file` |  | output GLB file (required) |
| `-style style` | `bicycle` | vehicle style: bicycle, sport, chopper, scooter, or lightcycle |
| `-trim-color color` | `#cfd5dc` | chrome rim, fork, and exhaust color in #RRGGBB hex |

## kiln gen mesh billboard

Generate crossed-card, star-card, and clumped foliage billboard GLBs.

```sh
kiln gen mesh billboard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-backfaces` |  | duplicate back-facing triangles with inverted normals |
| `-base-color color` | `#ffffff` | material base color in #RRGGBB hex |
| `-bend bend` |  | quadratic bend along card forward axis (-1..1) |
| `-cards cards` |  | number of cards (0 uses layout default: 1 single, 2 cross, 3 star, 5 clump; star 2..12, clump 2..16) |
| `-double-sided` | `true` | set glTF material doubleSided flag |
| `-height height` | `1` | card height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-layout layout` | `cross` | card layout: single, cross, star, or clump |
| `-material name` | `billboard` | glTF material name |
| `-normal-mode mode` | `up` | vertex normal mode: up, radial, or face |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for clump layout |
| `-spread radius` | `0.35` | scatter radius in meters for clump layout (>= 0) |
| `-subdiv-y subdivisions` | `1` | vertical quad subdivisions (1..8) |
| `-width width` | `1` | card width in meters (> 0) |
| `-wind-colors` |  | write COLOR\_0 root-to-tip wind-sway gradient (0 at root to 1 at tips), which viewers multiply into the base color |

## kiln gen mesh billboardprop

Generate procedural highway monopole, rooftop steel-truss, and cyberpunk neon curved LED advertising billboard GLBs.

```sh
kiln gen mesh billboardprop [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.8` | structural depth in meters (> 0, \<= 100; defaults by style if omitted) |
| `-height height` | `11` | overall billboard height in meters (> 0, \<= 100; defaults by style if omitted) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate display face, floodlight lenses, and neon border strips |
| `-material material` |  | structural steel material preset: galvanized, painted, weathered, or darksteel (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for structural and display variation |
| `-style style` | `highway` | billboard style: highway, rooftop, or cyber |
| `-width width` | `12` | display face width in meters (> 0, \<= 100; defaults by style if omitted) |

## kiln gen mesh billiard

Generate procedural billiard and snooker table prop GLBs (pub, snooker, modern).

```sh
kiln gen mesh billiard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-balls` | `true` | include racked billiard or snooker balls and cue ball on the felt |
| `-cues` | `true` | include resting wooden cue sticks, chalk cube, and snooker rest |
| `-depth depth` |  | overall table depth along Z in meters (0 = style default) |
| `-height height` |  | overall table height along Y in meters (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-rack` | `true` | include triangle ball rack |
| `-seed seed` | `1` | deterministic PRNG seed for subtle ball and cue placement variation |
| `-style style` | `pub` | billiard table style: pub, snooker, or modern |
| `-width width` |  | overall table width along X in meters (0 = style default) |

## kiln gen mesh biolab

Generate procedural sci-fi xenobiology lab workstation, specimen containment chamber, and DNA sequencer GLBs (bench, chamber, sequencer).

```sh
kiln gen mesh biolab [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall station depth in meters (0 uses style default) |
| `-glass` | `true` | include transparent containment glass or glovebox hood |
| `-height height` |  | overall station height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-monitors` | `true` | include angled analysis monitors or telemetry screen |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for specimen and detail variation |
| `-style style` | `bench` | biolab station style: bench, chamber, or sequencer |
| `-vials vials` | `6` | number of specimen vials or reagent canisters (0..12) |
| `-width width` |  | overall station width in meters (0 uses style default) |

## kiln gen mesh biplane

Generate procedural biplane aircraft GLBs (fighter, stunt, duster).

```sh
kiln gen mesh biplane [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | fuselage length depth in meters (0 = style default, or 3.5..14.0) |
| `-height height` |  | overall height in meters (0 = style default, or 1.8..6.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-prop degrees` | `22` | propeller rotation degrees |
| `-seed seed` | `1` | deterministic PRNG seed for livery and detail variation |
| `-style style` | `fighter` | biplane style: fighter, stunt, or duster |
| `-width width` |  | wingspan width in meters (0 = style default, or 4.0..18.0) |

## kiln gen mesh birdbath

Generate procedural garden birdbath prop GLBs (classical, bronze, tiered).

```sh
kiln gen mesh birdbath [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.62` | overall basin depth in meters (0.20..3.00) |
| `-height height` | `0.88` | overall birdbath height in meters (0.30..3.50) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for organic variation |
| `-style style` | `classical` | birdbath style: classical, bronze, or tiered |
| `-water` | `true` | include translucent rippled water disc in the basin |
| `-width width` | `0.62` | overall basin width in meters (0.20..3.00) |

## kiln gen mesh birdcage

Generate procedural birdcage and aviary prop GLBs (victorian, bamboo, aviary).

```sh
kiln gen mesh birdcage [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bars bars` |  | vertical cage bars count (0 uses style default) |
| `-height height` |  | total height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | open fraction, 0 or 1: open the cage door or raise the sliding gate |
| `-radius radius` |  | cage radius in meters (0 uses style default) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle procedural variation |
| `-style style` | `victorian` | birdcage style: victorian, bamboo, or aviary |

## kiln gen mesh birdhouse

Generate procedural cottage birdhouse, dovecote, feeder, birdbath, and gourd nestbox GLBs.

```sh
kiln gen mesh birdhouse [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` |  | body/basin base color in #RRGGBB hex (empty uses style default) |
| `-height height` |  | overall height in meters (0 uses style default; else 0.15..10.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-post` | `true` | mount cottage, feeder, or gourd atop a tall grounded wooden garden post |
| `-post-color color` |  | post/pedestal/perch base color in #RRGGBB hex (empty uses style default) |
| `-roof-color color` |  | roof/cap/trim base color in #RRGGBB hex (empty uses style default) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle organic variation |
| `-style style` | `cottage` | birdhouse style: cottage, dovecote, feeder, birdbath, or gourd; kiln gen mesh birdbath is the full version of birdbath |

## kiln gen mesh blacksmithforge

Generate procedural medieval, dwarven, and portable field blacksmith hearth forge GLBs, stone and smelter hearths, and smithy forge stations.

```sh
kiln gen mesh blacksmithforge [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bellows` | `true` | include side double-chamber pleated leather bellows or hand-crank blower |
| `-depth depth` | `1.45` | hearth body depth in meters (0.7..4.0; 0.5..4.5 and default 1.2 with stone-arch, vaulted-smelter, portable; > 0 and default 2.2 with village, armorer, subterranean) |
| `-height height` | `3.1` | total chimney or hood height in meters (1.2..7.0; 1.0..8.0 and default 2.8 with stone-arch, vaulted-smelter, portable; > 0 and default 2.6 with village, armorer, subterranean) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing hot charcoal embers and incandescent heating sword billet |
| `-material preset` |  | material preset: stone, brick, basalt, or castiron (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for coal bed, firewood, and stone variation |
| `-style style` | `medieval` | blacksmith forge style: medieval, dwarven, field, one of stone-arch, vaulted-smelter, portable, the stone-arched hearth, dwarven vaulted smelter and riveted coal-pan forge with a quench barrel, or one of village, armorer, subterranean, the stone-hooded village forge, campaign armorer's station and subterranean master smithy with anvil, grindstone and weapon rack |
| `-tools` | `true` | include hanging tongs and hammer tool rack plus wooden quench bucket |
| `-width width` | `2.2` | hearth body width in meters (0.9..6.0; 0.6..6.0 and default 1.8 with stone-arch, vaulted-smelter, portable; > 0 and default 3.2 with village, armorer, subterranean) |

## kiln gen mesh bleachers

Generate procedural modular bleachers, grandstands, gym seating, bucket terraces, and press-box stand GLBs.

```sh
kiln gen mesh bleachers [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-aisle` | `true` | include center stair aisle with non-slip treads and handrail |
| `-color color` |  | primary seating/accent color: aluminum, wood, blue, red, or green (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `8` | overall bleacher length along X in meters (2..60) |
| `-o file` |  | output GLB file (required) |
| `-rails` | `true` | include rear and side safety guardrails |
| `-roof` |  | include overhead shade roof canopy |
| `-rows rows` | `5` | number of seating rows (3..12) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle structural variation |
| `-style style` | `aluminum` | bleacher style: aluminum, grandstand, gym, bucket, wood, or pressbox |

## kiln gen mesh blimp

Generate procedural blimp aerial prop GLBs (stadium, patrol, barrage, tour, survey).

```sh
kiln gen mesh blimp [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-fin-span span` | `4.6` | tail stabilizer fin span in meters (> 0) |
| `-gondola-color color` |  | gondola and fairing color in #RRGGBB hex (default per style) |
| `-hull-color color` |  | envelope fabric color in #RRGGBB hex (default per style) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-led-sign` | `true` | enable glowing side LED banner and navigation/telemetry beacons |
| `-length length` | `24` | overall envelope length in meters (> 0) |
| `-light-color color` |  | emissive LED banner and beacon color in #RRGGBB hex (default per style) |
| `-metal-color color` |  | propellers, struts, and hardware color in #RRGGBB hex (default per style) |
| `-o file` |  | output GLB file (required) |
| `-prop-angle angle` |  | propeller or fan rotation angle in degrees |
| `-radius radius` | `4.2` | maximum envelope radius in meters (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle variation |
| `-segments segments` | `24` | radial envelope segments (8..64) |
| `-stripe-color color` |  | livery stripe and tail fin color in #RRGGBB hex (default per style) |
| `-style style` | `stadium` | blimp style: stadium, patrol, barrage, tour, or survey |

## kiln gen mesh boat

Generate a procedural wooden rowboat, canoe, Viking longboat, survival raft, fishing skiff, clinker dinghy, river skiff, or swan-prow shallop GLB.

```sh
kiln gen mesh boat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-beam metres` | `1.35` | maximum hull width along X in metres (> 0) |
| `-height height` |  | with dinghy, river-skiff, shallop, overall height along Y in meters (0 uses style default; 0.2..50) |
| `-hull-color #RRGGBB` | `#7A4E2D` | sRGB #RRGGBB hull timber colour |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length metres` | `3.6` | overall boat length along Z in metres (> 0) |
| `-o file` |  | output GLB file (required) |
| `-oars` | `true` | add a pair of resting wooden oars or paddles |
| `-sail` |  | add mast, yardarm, and curved double-sided billowing sail (defaults true for longboat) |
| `-sail-color #RRGGBB` | `#E8DFC8` | sRGB #RRGGBB sail cloth and rope lashing colour |
| `-seed seed` | `1` | deterministic seed for organic plank and log variation |
| `-style string` | `rowboat` | watercraft style: rowboat, canoe, longboat, raft, skiff, or one of dinghy, river-skiff, shallop, the clinker harbor dinghy, the flat-bottomed river skiff and the swan-prow fantasy shallop with paired oars, where -beam and -length take 0.2..50 and default to the style's size |
| `-trim-color #RRGGBB` | `#4A2E1B` | sRGB #RRGGBB gunwale, rib, and trim colour |

## kiln gen mesh boathouse

Generate procedural lakeside timber boathouse, Nordic fjord naust, and coastal harbor slipway boathouse GLBs.

```sh
kiln gen mesh boathouse [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` | `8.5` | boathouse shed depth along Z in metres in \[4.5, 22.0\] |
| `-height metres` | `4.8` | boathouse peak height above deck in metres in \[2.8, 10.0\] |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate dock lantern, beacon lamp, and interior windows with emissive glow |
| `-o file` |  | output GLB file (required) |
| `-piling-height metres` | `1.6` | dock piling height from Y=0 to deck level in metres in \[0.5, 4.5\] |
| `-seed seed` | `1` | deterministic PRNG seed for plank, shingle, and prop variation |
| `-style style` | `lakeside` | boathouse style: lakeside, nordic, or harbor |
| `-width metres` | `6` | boathouse shed width along X in metres in \[3.5, 16.0\] |

## kiln gen mesh boattrailer

Generate procedural marina boat-trailer GLBs (bunk, tandem, jetski).

```sh
kiln gen mesh boattrailer [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall trailer depth (length) in meters (0 uses style default) |
| `-guides` |  | include twin rear guide-on posts (defaults true for tandem) |
| `-height height` |  | winch-tower / guide-post height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for minor hardware pose variation |
| `-spare` |  | include tongue-mounted spare wheel and bracket (defaults true for tandem) |
| `-style style` | `bunk` | boat trailer style: bunk, tandem, or jetski |
| `-width width` |  | overall trailer width in meters (0 uses style default) |

## kiln gen mesh boiler

Generate procedural industrial steam boiler, basement horror furnace, steampunk pressure tank, marine boiler, and hot-water tank GLBs.

```sh
kiln gen mesh boiler [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | surface finish: iron, rusted, copper, industrial, or green (empty uses style default) |
| `-gauges` | `true` | include brass pressure dial gauges |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing firebox embers behind grate |
| `-o file` |  | output GLB file (required) |
| `-pipes` | `true` | include outlet steam pipe manifold and red handwheel valves |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `42` | deterministic PRNG seed for rivet, pipe, and wear variation |
| `-style style` | `industrial` | boiler style: industrial, basement, steampunk, marine, tank, or dual |

## kiln gen mesh boilermachine

Generate procedural industrial and steampunk riveted iron steam boiler GLBs with pressure gauges, valves, and furnace piping (horizontal, vertical, steampunk).

```sh
kiln gen mesh boilermachine [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth meters` |  | target overall depth in meters (0 = style default) |
| `-height meters` |  | target overall height in meters (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing firebox coal grate and backlit pressure gauges |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for coal bed, gauge needles, and valve angles |
| `-style style` | `horizontal` | boiler style: horizontal, vertical, or steampunk |
| `-valves int` | `3` | number of handwheel valve assemblies (0..8) |
| `-width meters` |  | target overall width in meters (0 = style default) |

## kiln gen mesh bollard

Generate procedural urban, chained, harbor mooring, architectural light, hydraulic anti-ram, and Victorian cast-iron bollard GLBs.

```sh
kiln gen mesh bollard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chain` |  | connect adjacent bollards with sagging catenary iron chain (default true for chain style) |
| `-color color` |  | post finish color: yellow, black, steel, rusted, or bronze (empty uses style default) |
| `-count int` | `1` | number of bollards in a row (1..5; chain style defaults to 3) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | include emissive LED collar or diffuser head (default true for light and hydraulic styles) |
| `-o file` |  | output GLB file (required) |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle hardware and rope variation |
| `-spacing spacing` | `1.6` | center-to-center spacing in meters between bollards (> 0) |
| `-style style` | `urban` | bollard style: urban, chain, harbor, light, hydraulic, or victorian |

## kiln gen mesh bomb

Generate procedural bomb and explosive objective prop GLBs (cartoon, aerial, c4, dynamite, depthcharge, scifi).

```sh
kiln gen mesh bomb [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | casing material finish: iron, olive, tactical, red, or scifi (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for fuse curl, spark rays, and wiring variation |
| `-spark` | `true` | include lit spark or emissive armed LED/countdown readout |
| `-stand` | `true` | include ordnance cradle or wheeled dolly |
| `-sticks sticks` | `7` | number of dynamite sticks for the dynamite style (3..9) |
| `-style style` | `cartoon` | bomb style: cartoon, aerial, c4, dynamite, depthcharge, or scifi |

## kiln gen mesh bonfire

Generate procedural 3D game-checkpoint bonfire, signal beacon pyre, and campfire tripod GLBs (souls, beacon, camp).

```sh
kiln gen mesh bonfire [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.6` | overall footprint depth in metres (\[0.4, 10.0\]) |
| `-height height` | `1.8` | overall vertical height scale in metres (\[0.4, 10.0\]) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing emissive embers and sculpted flame tongues (false for cold ash) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for organic stone, bone, log, and flame variation |
| `-style style` | `souls` | bonfire style: souls, beacon, or camp |
| `-width width` | `1.6` | overall footprint width in metres (\[0.4, 10.0\]) |

## kiln gen mesh book

Generate procedural RPG book and scroll props (tome, open, grimoire, stack, scroll) with multi-material PBR leather, parchment, and brass trim.

```sh
kiln gen mesh book [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-count stack` | `4` | number of books in stack style (2..8) |
| `-cover-color #RRGGBB` | `#5c2a1d` | leather cover or scroll dowel sRGB #RRGGBB base color |
| `-height height` | `0.25` | single book height in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | illuminate arcane centerpiece gem or trim (defaults to true for grimoire unless set) |
| `-o file` |  | output GLB file (required) |
| `-page-color #RRGGBB` | `#e8dcc4` | parchment page sRGB #RRGGBB base color |
| `-seed seed` | `1` | deterministic seed for stack rotation and size variation |
| `-style style` | `tome` | book prop style: tome, open, grimoire, stack, or scroll |
| `-thickness thickness` | `0.045` | single book thickness in metres (> 0) |
| `-trim-color #RRGGBB` | `#c89d46` | brass clasp, bezel, or wax seal sRGB #RRGGBB base color |
| `-width width` | `0.18` | single book width in metres (> 0) |

## kiln gen mesh bookbindery

Generate procedural artisan bookbinding standing press, sewing frame, guillotine cutter, and leather-bound folio GLBs (press, sewing, workshop).

```sh
kiln gen mesh bookbindery [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-books books` | `5` | number of stacked/clamped books or parchment signatures (1..24) |
| `-depth depth` | `0.72` | workbench depth in meters (0.35..2.5) |
| `-height height` | `0.84` | workbench tabletop height in meters (0.35..2.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-press amount` | `0.65` | screw/platen compression amount (0.0 open .. 1.0 compressed) |
| `-seed seed` | `1` | deterministic PRNG seed for folio stacking and tool micro-variation |
| `-style style` | `press` | bookbindery style: press, sewing, or workshop |
| `-width width` | `1.25` | workbench width in meters (0.45..4.0) |

## kiln gen mesh bookcase

Generate procedural towering wizard library bookcase, Victorian mahogany glass-front bookcase, and rustic dungeon/tavern bookshelf GLBs.

```sh
kiln gen mesh bookcase [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall bookcase depth in meters (0 = style default) |
| `-fill density` | `0.8` | shelf book and curio density in \[0.0, 1.0\] |
| `-height height` |  | overall bookcase height in meters (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for books, leans, scrolls, and curios |
| `-shelves tiers` | `5` | number of horizontal shelf tiers in \[3, 7\] |
| `-style style` | `wizard` | bookcase style: wizard, victorian, or rustic |
| `-width width` |  | overall bookcase width in meters (0 = style default) |

## kiln gen mesh bookshelf

Generate procedural RPG library, tavern, wizard, industrial, and modern bookshelf GLBs with book rows.

```sh
kiln gen mesh bookshelf [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-book-color1 color` | `#7a2222` | primary book cover color in #RRGGBB hex |
| `-book-color2 color` | `#1f4b6e` | secondary book cover color in #RRGGBB hex |
| `-depth depth` | `0.36` | overall bookcase depth in meters (0.15..4) |
| `-fill density` | `0.75` | book fill density across shelves (0..1; 0 for empty shelf) |
| `-height height` | `2` | overall bookcase height in meters (0.5..12) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for book layout, heights, tilts, and colors |
| `-shelves tiers` | `5` | number of horizontal shelf tiers (2..8) |
| `-style style` | `library` | bookshelf style: library, tavern, wizard, industrial, or modern |
| `-width width` | `1.2` | overall bookcase width in meters (0.3..12) |
| `-wood-color color` | `#6b4423` | frame material base color in #RRGGBB hex |

## kiln gen mesh boommic

Generate procedural film-set studio boom microphone stand, field recordist rig, and sound mixer cart GLBs.

```sh
kiln gen mesh boommic [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle angle` | `18` | boom pole elevation angle in degrees \[-35, 70\] |
| `-depth depth` |  | base or cart depth in meters (0 uses style default) |
| `-height height` |  | stand column or cart height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive backlit VU meters, LCD display, and tally LEDs |
| `-o file` |  | output GLB file (required) |
| `-reach reach` |  | telescoping boom extension reach in meters (0 uses style default) |
| `-seed seed` | `1` | deterministic PRNG seed for windscreen fuzz, cable coil, and fader positions |
| `-style style` | `studio` | boom mic rig style: studio, field, or soundcart |
| `-width width` |  | base or cart width in meters (0 uses style default) |

## kiln gen mesh bountyboard

Generate procedural RPG quest notice board, sheriff wanted board, and cyberpunk bounty terminal GLBs (medieval, western, cyberpunk).

```sh
kiln gen mesh bountyboard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | board depth in meters (0 uses style default) |
| `-height height` |  | board height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate hanging lantern, oil lamp, or neon holographic displays |
| `-notices notices` | `7` | number of posted quest notices, wanted posters, or holo contracts (0..16) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for poster layout and detail variation |
| `-style style` | `medieval` | board style: medieval, western, or cyberpunk |
| `-width width` |  | board width in meters (0 uses style default) |

## kiln gen mesh bow

Generate a procedural recurve, longbow, compound, crossbow, or sci-fi energy bow GLB with draw pose and optional arrow.

```sh
kiln gen mesh bow [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-arrow` |  | nock a feathered arrow or crossbow bolt onto the bowstring at the current -draw pose |
| `-draw factor` |  | draw pull factor in \[0, 1\] (0 = braced, 1 = full V-draw) |
| `-grip-color #RRGGBB` |  | override sRGB #RRGGBB grip/stock material colour |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length metres` |  | bow tip-to-tip height in metres, or stock length for crossbow (0 uses style default: 1.45m, 0.85m for crossbow) |
| `-limb-color #RRGGBB` |  | override sRGB #RRGGBB limb material colour |
| `-o file` |  | output GLB file (required) |
| `-seed seed` |  | deterministic variation seed |
| `-string-color #RRGGBB` |  | override sRGB #RRGGBB bowstring/plasma material colour |
| `-style style` | `recurve` | bow style: recurve, longbow, compound, crossbow, or scifi; kiln gen mesh crossbow is the full version of crossbow |

## kiln gen mesh bowling

Generate procedural bowling alley lane, pinset, ball rack, and skittles GLBs (lane, cosmic, pinset, ballrack, skittles).

```sh
kiln gen mesh bowling [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-ball-color color` | `#1b4fd8` | primary bowling ball color in #RRGGBB hex |
| `-balls balls` | `4` | number of bowling balls (0..12) |
| `-gutter-color color` | `#1e2026` | gutter, pinsetter hood, and hardware color in #RRGGBB hex |
| `-gutters` | `true` | include recessed side gutters and outer capping rails |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `14` | lane or prop length in meters (> 0) |
| `-neon-color color` | `#00e5ff` | emissive scoreboard and cosmic neon color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-pin-color color` | `#f2efe8` | bowling pin body color in #RRGGBB hex |
| `-pins pins` | `10` | number of bowling pins in the rack (0..10) |
| `-seed seed` | `1` | deterministic PRNG seed for pin, ball, and palette variation |
| `-segments segments` | `16` | radial lathe and sphere segments (8..64) |
| `-stripe-color color` | `#cc2229` | pin neck stripe, arrow inlay, and vinyl trim color in #RRGGBB hex |
| `-style style` | `lane` | bowling style: lane, cosmic, pinset, ballrack, or skittles |
| `-width width` | `1.6` | lane or prop width in meters (> 0) |
| `-wood-color color` | `#d8a45c` | maple or oak wood deck color in #RRGGBB hex |

## kiln gen mesh bowlinglane

Generate procedural bowling alley lane, ball return, pin deck, and pinsetter masking unit GLBs (retro, cosmic, vintage).

```sh
kiln gen mesh bowlinglane [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-balls balls` | `4` | number of bowling balls on the return rack (0..8) |
| `-depth depth` | `8.5` | lane section depth from approach to pinsetter back wall in meters (> 0) |
| `-height height` | `2.4` | overhead masking unit and scoring console height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable backlit masking unit, neon gutter strips, foul light, and scoring monitor glow |
| `-o file` |  | output GLB file (required) |
| `-pins pins` | `10` | number of standing ten-pin bowling pins in triangle rack (0..10) |
| `-seed seed` | `1` | deterministic PRNG seed for bowling ball colors and subtle pin placement variation |
| `-style style` | `retro` | bowling alley style: retro, cosmic, or vintage |
| `-width width` | `2` | total lane bay width including gutters and ball return in meters (> 0) |

## kiln gen mesh boxing

Generate procedural boxing ring, MMA octagon cage, and gym bag GLBs (ring, octagon, gymbag, vintage, cyber).

```sh
kiln gen mesh boxing [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blue-color color` | `#1f4ea8` | blue corner pad, speed bag, or cyan beam color in #RRGGBB hex |
| `-canvas-color color` | `#d8d4c8` | taut canvas mat or combat deck color in #RRGGBB hex |
| `-deck-height elevation` | `1` | platform deck elevation in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metal-color color` | `#8c96a2` | brushed steel posts, turnbuckles, cage, and chains color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-post-height height` | `1.45` | corner post or cage height above deck in meters (> 0) |
| `-red-color color` | `#c82428` | red corner pad, leather bag, or magenta beam color in #RRGGBB hex |
| `-ropes count` | `4` | horizontal perimeter rope count (2..8) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle prop variation |
| `-segments segments` | `16` | radial mesh segments (6..48) |
| `-size width` | `6.1` | ring or arena width in meters (> 0) |
| `-skirt-color color` | `#1b2a4a` | platform apron skirt or timber base color in #RRGGBB hex |
| `-stairs` | `true` | include entry stairs or conditioning step box |
| `-stools` | `true` | include corner fighter stools and ringside bell |
| `-style style` | `ring` | arena style: ring, octagon, gymbag, vintage, or cyber |
| `-white-color color` | `#eceae4` | neutral corner pad, rope, or strap color in #RRGGBB hex |

## kiln gen mesh boxingring

Generate procedural boxing ring GLBs with corner posts, turnbuckles, tension ropes, canvas mat, steps, stools, and bell (championship, gym, vintage).

```sh
kiln gen mesh boxingring [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | outer platform depth in meters (0 uses style default; 3.0..12.0) |
| `-height height` |  | canvas platform height in meters (0 uses style default; 0.25..2.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-ropes strands` | `4` | number of tension rope strands per side (2..5) |
| `-seed seed` | `1` | deterministic PRNG seed for canvas ripple, skirt pleats, and prop placement |
| `-steps` | `true` | include corner entry stairs |
| `-stools` | `true` | include corner fighter stools, bucket, and brass ringside bell |
| `-style style` | `championship` | boxing ring style: championship, gym, or vintage |
| `-width width` |  | outer platform width in meters (0 uses style default; 3.0..12.0) |

## kiln gen mesh boxtruck

Generate procedural commercial moving box truck, refrigerated reefer truck, and armored cash-transport truck GLBs.

```sh
kiln gen mesh boxtruck [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth length` | `8.2` | overall truck length along Z in meters (4.8..12.0) |
| `-height height` | `3.45` | overall truck height in meters (2.4..4.6) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | enable emissive headlights, taillights, and roof clearance markers |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | open fraction, 0 or 1: open rear cargo doors, deploy hydraulic liftgate/ramp, and populate interior cargo |
| `-seed seed` | `1` | deterministic PRNG seed for cargo arrangement and detail variation |
| `-style style` | `moving` | box truck style: moving, reefer, or armored |
| `-width width` | `2.5` | overall truck body width in meters (1.8..3.6) |

## kiln gen mesh brasspipe

Generate procedural steampunk brass steam manifold, boiler pipework, and pneumatic tube station GLBs (manifold, boiler, pneumatic).

```sh
kiln gen mesh brasspipe [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.75` | overall assembly depth in meters (> 0) |
| `-gauges` | `true` | include circular dial pressure gauges |
| `-height height` | `2.2` | overall assembly height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-pipes int` | `3` | number of primary pipe runs or tube bays (2..6) |
| `-seed seed` | `1` | deterministic PRNG seed for gauge needles, valve rotations, and bolt detail |
| `-segments segments` | `18` | radial pipe segments (8..48) |
| `-style style` | `manifold` | pipework style: manifold, boiler, or pneumatic |
| `-valves` | `true` | include crimson spoked shutoff valve handwheels |
| `-width width` | `2.4` | overall assembly width in meters (> 0) |

## kiln gen mesh brazier

Generate procedural dungeon and temple fire brazier prop GLBs (tripod, temple, hanging, gothic, roman, wall).

```sh
kiln gen mesh brazier [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | material finish: iron, bronze, stone, gilded, or rusted (empty uses style default) |
| `-flame-color color` | `fire` | flame and ember color: fire, arcane, fel, or frost |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing ember bed and stylized flame mesh |
| `-o file` |  | output GLB file (required) |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for coal and flame variation |
| `-style style` | `tripod` | brazier style: tripod, temple, hanging, gothic, roman, or wall |

## kiln gen mesh bridge

Generate procedural game bridges and elevated walkways or a full 4-style kit.

```sh
kiln gen mesh bridge [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-arch-rise metres` |  | arch vault rise in metres for stone-arch bridges (0 uses automatic rise) |
| `-arches N` | `1` | arch bay count N for stone-arch bridges (1-5) |
| `-deck-color #rrggbb` |  | deck material base sRGB #rrggbb color override (empty uses style default) |
| `-height metres` | `2.5` | pier depth below deck (or tower height for suspension) in metres |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length metres` | `10` | bridge span length along Z in metres |
| `-metal-color #rrggbb` |  | metal material base sRGB #rrggbb color override (empty uses style default) |
| `-o .glb` |  | output .glb file (required for single-style export) |
| `-out-dir directory` |  | output directory for -style kit batch export |
| `-railing-color #rrggbb` |  | railing material base sRGB #rrggbb color override (empty uses style default) |
| `-sag metres` | `0.6` | mid-span catenary sag in metres for suspension bridges |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-structure-color #rrggbb` |  | structure material base sRGB #rrggbb color override (empty uses style default) |
| `-style style` | `stone-arch` | bridge style: stone-arch, suspension, timber, catwalk, or kit (all 4 styles) |
| `-width metres` | `3` | bridge deck width along X in metres |

## kiln gen mesh bridgearch

Generate procedural modular stone viaduct, riveted steel truss, and Japanese timber taiko-bashi arch bridge GLBs, and medieval, taiko and Venetian footbridges.

```sh
kiln gen mesh bridgearch [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-arches count` |  | arch span count (1..6; 0 uses style default) |
| `-height height` |  | bridge height along Y in meters (0 uses style default; 1.2..10, default 3.2, with medieval, taiko-footbridge, venetian) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall bridge length along X in meters (0 uses style default; 4..30, default 10, with medieval, taiko-footbridge, venetian) |
| `-lit` |  | add bridge lanterns with warm emissive glow (default true with medieval, taiko-footbridge, venetian) |
| `-material preset` |  | material preset: granite, sandstone, weathered, riveted, rusted, vermilion, or cedar (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for masonry, plank, and weathering variation |
| `-style style` | `stone` | bridge style: stone, steel, timber, or one of medieval, taiko-footbridge, venetian, the medieval stone humpback, Japanese taiko-bashi and Venetian marble canal footbridges |
| `-width width` |  | roadway width along Z in meters (0 uses style default; 1.2..10, default 3.2, with medieval, taiko-footbridge, venetian) |

## kiln gen mesh bridgecrane

Generate procedural factory overhead double-girder bridge crane, foundry ladle crane, and sci-fi hangar gantry hoist GLBs.

```sh
kiln gen mesh bridgecrane [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-drop drop` | `0.35` | hook or cargo clamp drop fraction (0.0 raised .. 1.0 lowered) |
| `-height height` | `9.5` | overall bridge crane height along Y in meters (4.0..28.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing overhead warning beacons and underslung worklights |
| `-material preset` | `auto` | material preset: auto, yellow, foundry, scifi, weathered, or blue |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for structural detail variation |
| `-span span` | `16` | bridge girder span along X in meters (6.0..48.0) |
| `-style style` | `factory` | bridge crane style: factory, foundry, or hangar |
| `-trolley position` | `0.5` | trolley travel position along bridge span (0.0..1.0) |
| `-width width` | `4.2` | end-truck carriage width along Z in meters (2.0..12.0) |

## kiln gen mesh building

Generate procedural multi-story game buildings or street-aligned city blocks.

```sh
kiln gen mesh building [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-block NxM` | `0x0` | city block grid NxM (e.g. 3x2) of varied seeded buildings; 0x0 generates a single building |
| `-depth metres` | `6` | building footprint depth along Z in metres |
| `-facade-color #rrggbb` |  | facade material base sRGB #rrggbb color (empty uses style default) |
| `-floor-height metres` | `3.2` | height per story in metres |
| `-floors N` | `4` | number of stories N (1-12) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (single building or combined city block) |
| `-out-dir directory` |  | output directory for individual building .glb files in -block mode |
| `-roof type` |  | roof type: flat, gable, hip, or spire (empty uses the style default) |
| `-roof-color #rrggbb` |  | roof material base sRGB #rrggbb color (empty uses style default) |
| `-seed seed` | `1` | deterministic RNG seed for facade, lighting, and block variations |
| `-spacing metres` | `2` | street/alley spacing between buildings in -block mode in metres |
| `-style style` | `modern` | building style: medieval, modern, scifi, warehouse, tower, or mixed (with -block) |
| `-trim-color #rrggbb` |  | trim material base sRGB #rrggbb color (empty uses style default) |
| `-width metres` | `8` | building footprint width along X in metres |

## kiln gen mesh bulldozer

Generate procedural heavy bulldozer GLBs (crawler, mining, military, wheeled, wasteland).

```sh
kiln gen mesh bulldozer [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blade-height height` |  | front dozer blade height in meters (0 uses style default) |
| `-blade-lift offset` |  | front dozer blade vertical lift offset in meters (0..3) |
| `-blade-width width` |  | front dozer blade width in meters (0 uses style default) |
| `-glass-color #RRGGBB` |  | tinted cab glass #RRGGBB color (empty uses style default) |
| `-height height` |  | overall height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | chassis length in meters (0 uses style default) |
| `-light-color #RRGGBB` |  | emissive work floodlights and amber beacon #RRGGBB color (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-paint-color #RRGGBB` |  | painted hull and cab #RRGGBB color (empty uses style default) |
| `-ripper` | `true` | attach rear hydraulic ripper assembly |
| `-seed seed` | `1` | deterministic RNG seed |
| `-segments segments` | `16` | radial segments for rollers, cylinders, and tires (8..48) |
| `-steel-color #RRGGBB` |  | forged steel blade, push arms, and ripper #RRGGBB color (empty uses style default) |
| `-style style` | `crawler` | bulldozer style: crawler, mining, military, wheeled, wasteland |
| `-track-color #RRGGBB` |  | tracks/tires #RRGGBB color (empty uses style default) |
| `-width width` |  | chassis width in meters (0 uses style default) |

## kiln gen mesh bulldozertrack

Generate a procedural tracked bulldozer GLB (mining, forestry, or armored).

```sh
kiln gen mesh bulldozertrack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth meters` |  | target depth/length in meters (0 uses style default; range \[0.5, 30.0\]) |
| `-height meters` |  | target height in meters (0 uses style default; range \[0.5, 20.0\]) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lift ratio` | `0.25` | blade lift and rear ripper drop ratio in \[0.0, 1.0\] |
| `-lit` | `true` | enable glowing cab work floodlights and amber roof warning beacon |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for track shoe and surface micro-variation |
| `-style style` | `mining` | bulldozer style: mining (high-drive heavy crawler with U-blade & 3-shank ripper), forestry (brush-guard sweeps, root-rake blade & towing winch), or armored (military bar-armor cage & track skirts) |
| `-width meters` |  | target width in meters (0 uses style default; range \[0.5, 30.0\]) |

## kiln gen mesh bumpercar

Generate procedural carnival bumper car and dodgem GLBs (retro, neon, vintage).

```sh
kiln gen mesh bumpercar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | body color theme override: red, turquoise, yellow, cyan, magenta, emerald, cream, or cobalt |
| `-depth depth` |  | overall car depth (length) in meters (0 uses style default) |
| `-height height` |  | body height in meters excluding trolley pole (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | illuminate headlights, taillights, and neon LED strips |
| `-o file` |  | output GLB file (required) |
| `-pole` | `true` | include rear flexible steel ceiling-grid trolley power pole |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-style style` | `retro` | bumper car style: retro, neon, or vintage |
| `-width width` |  | overall car width in meters (0 uses style default) |

## kiln gen mesh bunkbed

Generate procedural barracks, cabin, and sci-fi crew bunk bed prop GLBs (barracks, cabin, scifi).

```sh
kiln gen mesh bunkbed [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bedding` | `true` | include mattresses, folded blankets, and pillows on both tiers |
| `-depth meters` | `1.05` | overall bunk bed depth along Z in meters (0.75..1.8) |
| `-height meters` | `1.9` | overall bunk bed height along Y in meters (1.4..3.2) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing reading sconces or sci-fi cabin LED strips |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle bedding and prop variation |
| `-style style` | `barracks` | bunk bed style: barracks, cabin, or scifi |
| `-width meters` | `2.05` | overall bunk bed length along X in meters (1.4..3.2) |

## kiln gen mesh bunker

Generate grounded procedural military pillbox, shelter, guardhouse, dugout, and sci-fi outpost bunker GLBs.

```sh
kiln gen mesh bunker [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | accent sandbag/trim/emissive color in #RRGGBB hex (default depends on style) |
| `-depth depth` | `4` | bunker footprint depth in meters (> 0) |
| `-height height` | `2.6` | bunker total height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metal-color color` | `#3a4046` | steel door/vent/frame base color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic variation seed |
| `-slits slits` | `3` | number of firing embrasure slits on pillbox/scifi (1..5) |
| `-style style` | `pillbox` | bunker style: pillbox, shelter, guardhouse, dugout, or scifi |
| `-wall-color color` | `#7c7d78` | wall concrete/armor base color in #RRGGBB hex |
| `-width width` | `4.5` | bunker footprint width in meters (> 0) |

## kiln gen mesh buoy

Generate procedural maritime navigation sea buoy GLBs (channel, weather, mooring, spar, racing, scifi, channel-lantern, weather-sensor, naval-mooring, bell, gong, discus-weather).

```sh
kiln gen mesh buoy [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bell` | `true` | include suspended bronze fog bell |
| `-color color` |  | primary hull color: red, green, yellow, orange, or rusted; with channel-lantern, weather-sensor, naval-mooring, port-red, starboard-green, hazard-yellow, naval-grey, or weathered-steel; with bell, gong, discus-weather, red, green, or yellow (empty uses style default) |
| `-depth meters` | `2.6` | with bell, gong, discus-weather, hull Z footprint in meters (0.8..12.0) |
| `-diameter diameter` |  | with channel-lantern, weather-sensor, naval-mooring, float hull diameter in meters (0 uses style default; 0.8..8.0) |
| `-height height` |  | overall buoy height in meters: with channel-lantern, weather-sensor, naval-mooring, 0 uses style default, 1.5..14.0; with bell, gong, discus-weather, 1.5..18.0, default 5.2 |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive flashing navigation lantern |
| `-o file` |  | output GLB file (required) |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for weathering and hardware variation |
| `-style style` | `channel` | buoy style: channel, weather, mooring, spar, racing, scifi, one of channel-lantern, weather-sensor, naval-mooring (red/green channel bell and lantern buoy, yellow oceanographic sensor buoy and naval mine-warning float), or one of bell, gong, discus-weather (coast-guard channel bell buoy, harbor fog-gong buoy and yellow discus weather buoy) |
| `-width meters` | `2.6` | with bell, gong, discus-weather, hull X footprint in meters (0.8..12.0) |

## kiln gen mesh bus

Generate procedural buses (city, doubledecker, school, coach, shuttle) with multi-material PBR and lit headlights/marquee.

```sh
kiln gen mesh bus [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color #RRGGBB` |  | painted body material sRGB #RRGGBB base color (empty = style default) |
| `-glass-color #RRGGBB` |  | tinted glass material sRGB #RRGGBB base color (empty = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | vehicle length in metres (0 = style default: 11.0 city/coach, 10.0 doubledecker/school, 5.5 shuttle) |
| `-lit` | `true` | illuminate headlights, taillights, and destination marquee |
| `-o file` |  | output GLB file (required) |
| `-style style` | `city` | bus style: city, doubledecker, school, coach, or shuttle |
| `-trim-color #RRGGBB` |  | trim/bumper/rub-rail material sRGB #RRGGBB base color (empty = style default) |

## kiln gen mesh bush

Generate procedural game shrubs, berry bushes, ferns, ivy walls, hanging vines or desert cacti.

```sh
kiln gen mesh bush [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-density multiplier` | `1` | foliage and stem density multiplier (0.1-4.0) |
| `-height metres` |  | target height or vine drop in metres (0 uses type default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-season season` | `summer` | foliage palette season: spring, summer, autumn or winter |
| `-seed seed` | `42` | deterministic RNG seed |
| `-type type` | `shrub` | species type: shrub, berry-bush, fern-cluster, ivy-wall, hanging-vine or desert-cactus |
| `-width metres` |  | target spread width in metres (0 uses type default) |
| `-wind-colors` |  | write wind weights into COLOR\_0 (R=sway, G=tip flutter, B=cluster phase, A=core occlusion), which viewers multiply into the base color |

## kiln gen mesh busstop

Generate grounded bus stop shelter and transit signpost GLBs.

```sh
kiln gen mesh busstop [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bench` | `true` | include integrated waiting bench |
| `-depth depth` | `1.6` | shelter depth in meters (> 0) |
| `-frame-color color` |  | frame/structure base color in #RRGGBB hex (default depends on style) |
| `-glow-color color` |  | emissive display/light color in #RRGGBB hex (default depends on style) |
| `-height height` | `2.5` | shelter height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate ad-lightbox, roof light strip, and timetable display |
| `-o file` |  | output GLB file (required) |
| `-roof-color color` |  | roof/canopy base color in #RRGGBB hex (default depends on style) |
| `-seed seed` | `1` | deterministic variation seed |
| `-style style` | `modern` | bus stop style: modern, rural, retro, cyberpunk, or signpost |
| `-width width` | `3.4` | shelter width in meters (> 0) |

## kiln gen mesh busstopprop

Generate procedural urban bus stop and transit shelter GLBs (modern, rural, cyber) with cantilevered canopy, glazed wind-screens, bench, backlit ad lightbox, route-map display, signpost pole, and trash bin.

```sh
kiln gen mesh busstopprop [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.85` | overall cantilevered canopy depth in meters (> 0, \<= 100) |
| `-height height` | `2.55` | overall shelter canopy height in meters (> 0, \<= 100) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate backlit advertising lightbox, route-map display, canopy downlights, and signpost beacon |
| `-material preset` |  | material preset: city, timber, neon, weathered, or stainless (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for structural and street-furniture variation |
| `-style style` | `modern` | bus stop shelter style: modern, rural, or cyber |
| `-width width` | `3.8` | overall shelter bay width in meters (> 0, \<= 100) |

## kiln gen mesh butterchurn

Generate procedural farmhouse dairy butter churn GLBs (dasher, barrel, tabletop).

```sh
kiln gen mesh butterchurn [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | overall target depth in metres (0 uses style default) |
| `-finish finish` |  | wood and metal finish: oak, aged, cedar, or painted (empty uses style default) |
| `-height metres` |  | overall target height in metres (0 uses style default) |
| `-hoops hoops` | `4` | number of metal barrel hoops (2..6) for dasher and barrel styles |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-props` | `true` | include companion dairy props (milk pail, butter dish, catch bucket, or butter board) |
| `-seed seed` | `1` | deterministic PRNG seed for stave variation and companion prop placement |
| `-style style` | `dasher` | butter churn style: dasher, barrel, or tabletop |
| `-width metres` |  | overall target width in metres (0 uses style default) |

## kiln gen mesh cabin

Generate a procedural log cabin, alpine A-frame chalet, Tudor cottage, desert adobe house, or Nordic longhouse GLB.

```sh
kiln gen mesh cabin [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chimney` | `true` | add a stone/brick chimney stack or stove flue rising past the roof eaves |
| `-depth metres` | `6.5` | footprint depth along Z in metres in \[2.4, 40.0\] |
| `-height metres` | `4.5` | peak roof height above Y=0 in metres in \[2.2, 20.0\] |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate warm interior window glass panes for night scenes |
| `-o file` |  | output GLB file (required) |
| `-roof-color #RRGGBB` |  | base sRGB #RRGGBB colour for roof shingles/slates/parapet (empty uses style default) |
| `-seed seed` | `1` | deterministic seed for subtle architectural variation |
| `-style style` | `log` | building style: log, aframe, cottage, adobe, or longhouse |
| `-wall-color #RRGGBB` |  | base sRGB #RRGGBB colour for primary walls (empty uses style default) |
| `-width metres` | `5.5` | footprint width along X in metres in \[2.4, 30.0\] |
| `-window-color #RRGGBB` |  | base sRGB #RRGGBB colour for window glass panes (empty uses style default) |

## kiln gen mesh cabinet

Generate procedural wardrobe, locker, filing cabinet, apothecary chest, and cupboard GLBs.

```sh
kiln gen mesh cabinet [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` |  | override body wood/steel color in #RRGGBB hex |
| `-depth depth` |  | override overall depth in meters (0 uses style default, else 0.05..50) |
| `-handle-color color` |  | override metallic handles/hinges color in #RRGGBB hex |
| `-height height` |  | override overall height in meters (0 uses style default, else 0.05..50) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open-angle angle` |  | door swing angle in degrees (0..120), or drawer pull-out on filing/apothecary |
| `-seed seed` | `1` | deterministic PRNG seed for subtle geometry variation |
| `-style style` | `wardrobe` | cabinet style: wardrobe, locker, filing, apothecary, or cupboard |
| `-trim-color color` |  | override trim/molding/countertop color in #RRGGBB hex |
| `-width width` |  | override overall width in meters (0 uses style default, else 0.05..50) |

## kiln gen mesh cable

Generate procedural hanging catenary cables, powerlines, chains, ropes, pipes and bunting.

```sh
kiln gen mesh cable [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-anchors x,y,z` | `0,4,0;8,4,0` | semicolon-separated x,y,z anchor points for one or more spans |
| `-count N` | `1` | parallel bundled strand count N (1-16) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-radius metres` | `0.025` | wire, rope, pipe or chain cross-section radius in metres |
| `-sag metres` | `0.8` | catenary mid-span droop in metres (0 for taut) |
| `-seed seed` | `1` | deterministic RNG seed for bundle phase variations |
| `-segments N` | `32` | catenary subdivision segments N per span (2-512) |
| `-style style` | `cable` | cable style: cable, powerline, chain, rope, pipe, or bunting |
| `-wind metres` |  | lateral wind sway displacement at mid-span in metres |
| `-wind-colors` |  | write wind weights into COLOR\_0 (R=sway, 0 at the anchors to 1 mid-span, G=position along the span, B=strand phase, A=1), which viewers multiply into the base color |

## kiln gen mesh cablecar

Generate procedural cable car GLBs (San Francisco street cable car, alpine aerial tramway cabin, hillside funicular railcar).

```sh
kiln gen mesh cablecar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional overall depth in metres (0 uses style default) |
| `-height metres` |  | optional overall height in metres (0 uses style default: 3.15m street, 6.2m aerial, 3.65m funicular) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate headlights and warm interior cabin lights |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | open fraction, 0 or 1: slide cabin doors open |
| `-seed seed` | `1` | deterministic PRNG seed for livery, trim, and detail variation |
| `-style style` | `street` | cable car style: street, aerial, or funicular |
| `-width metres` |  | optional overall width in metres (0 uses style default) |

## kiln gen mesh cabletray

Generate procedural industrial ladder-rung cable tray, data-center wire-mesh basket tray, and sci-fi armored corridor conduit spine GLBs (ladder, basket, scifi).

```sh
kiln gen mesh cabletray [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cables cables` | `5` | number of cables or fiber bundles in the tray (2..8) |
| `-height height` | `0.85` | overall assembly height to ceiling anchor along Y in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `3` | overall cable tray run length along Z in meters (> 0) |
| `-lit` | `true` | enable glowing fiber-optic conduit strips and splice status LEDs |
| `-material preset` |  | tray finish preset: galvanized, painted, titanium, or weathered (empty uses style default) |
| `-mount mode` | `both` | mounting hardware mode: both, trapeze, or cantilever |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for cable sag, routing, and fastener variation |
| `-style style` | `ladder` | cable tray style: ladder, basket, or scifi |
| `-width width` | `0.6` | overall cable tray width along X in meters (> 0) |

## kiln gen mesh cairn

Generate procedural mountain trail stacked rock cairn, Inuit inukshuk landmark, and Nordic burial mound cairn GLBs (trail, inukshuk, burial).

```sh
kiln gen mesh cairn [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | footprint depth along Z in meters (0 uses style default) |
| `-height height` |  | overall landmark height along Y in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | enable subtle emissive carved rune accents |
| `-moss factor` | `0.45` | moss and lichen coverage factor in \[0, 1\] |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for rock displacement, stacking jitter, and scatter |
| `-style style` | `trail` | cairn style: trail, inukshuk, or burial |
| `-width width` |  | footprint width along X in meters (0 uses style default) |

## kiln gen mesh camera

Generate procedural 35mm SLR, twin-reel cinema, CCTV surveillance, bellows field, and cinema rig camera GLBs.

```sh
kiln gen mesh camera [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` |  | camera body or wood color in #RRGGBB hex; defaults to style palette |
| `-chrome-color color` |  | chrome, brass, or metal hardware color in #RRGGBB hex; defaults to style palette |
| `-glass-color color` |  | optical lens glass color in #RRGGBB hex; defaults to style palette |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-leather-color color` |  | leatherette, bellows, or grip color in #RRGGBB hex; defaults to style palette |
| `-led-color color` |  | emissive recording/IR LED or monitor color in #RRGGBB hex; defaults to style palette |
| `-lens-length length` | `1` | lens barrel length multiplier (0.3..3.0) |
| `-lens-radius radius` | `1` | lens barrel radius multiplier (0.5..2.0) |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle hardware variation |
| `-segments segments` | `24` | radial cylinder and lens segments (8..64) |
| `-style style` | `slr` | camera style: slr, cinema, cctv, bellows, or rig |
| `-tilt angle` |  | camera head pitch angle in degrees (-60..60) |
| `-tripod` |  | mount camera on a 3-leg tripod stand (defaults true for cinema and bellows) |

## kiln gen mesh campchair

Generate procedural folding canvas camp chair, wooden director's chair, and Adirondack firepit chair GLBs.

```sh
kiln gen mesh campchair [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | target overall depth in meters (0 uses style default; 0.15..3.0) |
| `-folded` |  | generate collapsed stowed transport state instead of deployed |
| `-height height` |  | target overall height in meters (0 uses style default; 0.4..3.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mug` | `true` | include enamel camp mug in cupholder or on armrest |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for fabric and enamel color variation |
| `-style style` | `folding` | camp chair style: folding, director, or adirondack |
| `-width width` |  | target overall width in meters (0 uses style default; 0.15..3.0) |

## kiln gen mesh campfire

Generate procedural survival/RPG campfire, cookfire, brazier, bonfire, or stone firepit GLB props.

```sh
kiln gen mesh campfire [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-ember-color #RRGGBB` | `#ff5511` | glowing ember sRGB #RRGGBB color |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | emit glowing emissive coals and ember core (false for extinguished charcoal) |
| `-logs logs` | `6` | number of stacked firewood logs (0..32) |
| `-o file` |  | output GLB file (required) |
| `-radius radius` | `0.65` | outer stone ring or fire bowl radius in metres (\[0.15, 5.0\]) |
| `-seed seed` | `1` | deterministic RNG seed for organic stone and log placement |
| `-stone-color #RRGGBB` | `#7a756c` | stone material sRGB #RRGGBB color |
| `-stones stones` | `12` | number of perimeter stones for stone-ring and ashlar styles (3..64) |
| `-style style` | `campfire` | campfire style: campfire, cookfire, brazier, bonfire, or firepit; kiln gen mesh brazier and kiln gen mesh bonfire are the full versions of brazier and bonfire |
| `-wood-color #RRGGBB` | `#6e472b` | wood material sRGB #RRGGBB color |

## kiln gen mesh campstove

Generate a procedural suitcase dual-burner, backpacking canister, or tent wood-burning camp stove GLB.

```sh
kiln gen mesh campstove [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cookware` | `true` | include style-matched cookware (percolator/skillet, titanium mug, or cast-iron kettle) |
| `-depth depth` |  | overall stove depth in metres (0 uses style default; range \[0.08, 3.0\]) |
| `-height height` |  | overall stove height in metres (0 uses style default; range \[0.08, 3.5\]) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive glowing burner flames or firebox wood embers |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for flame, ember, and cookware detail variation |
| `-style style` | `suitcase` | camp stove style: suitcase, canister, or woodstove |
| `-width width` |  | overall stove width in metres (0 uses style default; range \[0.08, 3.0\]) |

## kiln gen mesh canal

Generate procedural modular canal environment GLBs (venetian, amsterdam, lock, japanese, scifi).

```sh
kiln gen mesh canal [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bollards` | `true` | include canal-side bollards, mooring poles, railings, winches, or lanterns |
| `-bridge` | `true` | include spanning arched footbridge, lock service gantry, or overhead pipe conduits |
| `-channel-width width` | `4.8` | inner water channel width in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `12` | canal segment length along Z in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-quay-color color` |  | quay walkway color in #RRGGBB hex (empty uses style default) |
| `-quay-width width` | `2.4` | walkway width on each canal bank in meters (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for stone, cobble, and wave variation |
| `-segments segments` | `16` | arch, cylinder, and water mesh segments (6..64) |
| `-style style` | `venetian` | canal style: venetian, amsterdam, lock, japanese, or scifi |
| `-trim-color color` |  | railing, bollard, bridge, or accent color in #RRGGBB hex (empty uses style default) |
| `-wall-color color` |  | embankment wall color in #RRGGBB hex (empty uses style default) |
| `-wall-height height` | `2.2` | embankment wall height from bed to quay in meters (> 0) |
| `-water-color color` |  | canal water or glowing coolant color in #RRGGBB hex (empty uses style default) |
| `-water-level ratio` | `0.55` | normalized water fill ratio relative to wall-height (0.10..0.95) |

## kiln gen mesh candelabra

Generate procedural candelabra, floor candlestand, gothic sconce, menorah, melted-wax candle cluster, and standing baluster candelabra GLBs.

```sh
kiln gen mesh candelabra [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-arms arms` | `5` | number of candle arms (3, 5, or 7; 4..16 and default 8 with -style baluster) |
| `-candle-color #RRGGBB` | `#f2ead6` | wax candle sRGB #RRGGBB base color with -style baluster |
| `-drips` | `true` | include melted wax drip ridges |
| `-drop height` | `1.4` | standing height in metres with -style baluster (> 0) |
| `-finish finish` | `brass` | metal finish: brass, silver, iron, gilded, or weathered |
| `-frame-color #RRGGBB` |  | frame sRGB #RRGGBB base color with -style baluster (empty uses #c49e52) |
| `-glow-color #RRGGBB` | `#ff9e3d` | emissive flame sRGB #RRGGBB glow color with -style baluster |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive teardrop candle flames |
| `-o file` |  | output GLB file (required) |
| `-radius radius` | `0.9` | branch radius in metres with -style baluster (> 0) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for candle height and wax drip variation |
| `-style style` | `table` | candelabra style: table, floor, gothic, wall, menorah, melted, or baluster, the standing candelabra with a pedestal base, baluster stem and S-curved branches |

## kiln gen mesh cannon

Generate a procedural naval cannon, field artillery, siege mortar, fortress casemate gun, sci-fi plasma turret, howitzer, naval deck gun, coastal mortar, WWII anti-tank gun, Napoleonic field cannon, carronade, or siege gun GLB.

```sh
kiln gen mesh cannon [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color #RRGGBB` |  | optional accent/iron/coil sRGB #RRGGBB material colour override |
| `-ammo` |  | add a stacked pyramid of iron cannonballs (or plasma cells) beside the carriage |
| `-barrel-color #RRGGBB` |  | optional barrel sRGB #RRGGBB material colour override |
| `-carriage-color #RRGGBB` |  | optional carriage sRGB #RRGGBB material colour override |
| `-elev degrees` | `10` | barrel pitch elevation degrees in \[-10, 60\] (mortar defaults to 45 when omitted) |
| `-height height` |  | with -style howitzer, deck-gun, coastal-mortar, modern-howitzer, wwii, napoleonic, carronade or siege-gun, overall height in metres (unset uses the style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `1.8` | barrel length in metres in \[0.25, 20\] |
| `-material preset` |  | with -style modern-howitzer or wwii, material preset: olive, desert, german\_gray, winter, scifi\_dark, or scifi\_white (empty uses the style default) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` |  | deterministic variation seed |
| `-style style` | `naval` | artillery style: naval, field, mortar, fortress, or scifi; howitzer, deck-gun, or coastal-mortar for the towed split-trail howitzer, barbette naval deck cannon and coastal bombard mortar, which take -length as the overall length (default 5.8, > 0), -elev 0..65 (default 18), -width and -height; modern-howitzer or wwii for the modern towed 155 mm howitzer and WWII anti-tank gun, which take -length 2.5..16, -elev -5..70 (default 15), -width, -height and -material and no -ammo; or napoleonic, carronade, or siege-gun for the Napoleonic field cannon, naval carronade and fortress siege gun, which take -length as the overall length, -elev -5..25 (default 5), -width and -height; these eight styles default to seed 1 and reject the color flags (kiln gen mesh railgun -style siege makes the sci-fi railgun siege cannon) |
| `-width width` |  | with -style howitzer, deck-gun, coastal-mortar, modern-howitzer, wwii, napoleonic, carronade or siege-gun, overall width in metres (unset uses the style default) |

## kiln gen mesh cannonball

Generate procedural cannonball stacks, shot-garland racks, chain-shot, siege mortar bombs, and heated hot-shot cradles.

```sh
kiln gen mesh cannonball [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` | `iron` | ordnance surface finish: iron, rusted, bronze, or hotshot |
| `-frame` | `true` | include oak shot-garland retaining frame, chocks, or hearth pad |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-layers layers` | `3` | number of stack layers or ordnance count (2..4) |
| `-lit` |  | enable glowing red-hot heated shot emissive finish |
| `-o file` |  | output GLB file (required) |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for cast-iron pitting and placement jitter |
| `-style style` | `pyramid` | ordnance style: pyramid, triangular, chainshot, rack, mortar, or hotshot |

## kiln gen mesh canoe

Generate procedural multi-material canoe GLBs (birchbark, cedar, outrigger, dugout, aluminum, and wilderness birchbark, cedar and aluminum) with paddles.

```sh
kiln gen mesh canoe [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-beam beam` | `0.88` | maximum hull beam (width) in meters (> 0; 0.55..1.8, default 0.9, with a wilderness style) |
| `-gunwale-color #RRGGBB` |  | optional gunwale and thwart sRGB #RRGGBB color override |
| `-hull-color #RRGGBB` |  | optional hull sRGB #RRGGBB color override |
| `-hull-depth depth` | `0.36` | amidships hull depth in meters (> 0; 0.3..1.4, default 0.58, with a wilderness style) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `4.8` | overall hull length in meters (> 0; 2.4..8, default 4.8, with a wilderness style) |
| `-o file` |  | output GLB file (required) |
| `-paddle-color #RRGGBB` |  | optional paddle and lashing sRGB #RRGGBB color override |
| `-paddles paddles` | `2` | number of resting wooden paddles (0..4; 0 or 2, default 2, with a wilderness style) |
| `-rib-color #RRGGBB` |  | optional interior rib sRGB #RRGGBB color override |
| `-rocker rocker` | `0.1` | bow and stern keel rocker lift in meters (>= 0) |
| `-sail` | `true` | include Polynesian crab-claw sail on outrigger style |
| `-seat-color #RRGGBB` |  | optional seat and sail sRGB #RRGGBB color override |
| `-seats seats` | `2` | number of bench seats (0..4) |
| `-seed seed` | `1` | deterministic PRNG seed for organic variation |
| `-segments segments` | `24` | longitudinal hull segments (8..64) |
| `-style style` | `birchbark` | canoe style: birchbark, cedar, outrigger, dugout, aluminum, or the wilderness canoes wilderness-birchbark, wilderness-cedar, wilderness-aluminum |

## kiln gen mesh canopybed

Generate procedural four-poster canopy bed GLBs (royal, gothic, tropical).

```sh
kiln gen mesh canopybed [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | target footprint depth in meters (0 uses style default; otherwise 0.5..10.0) |
| `-drapes` | `true` | include tied-back corner canopy curtains and top valance |
| `-height height` |  | target overall height in meters (0 uses style default; otherwise 0.5..10.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle fabric fold and pillow variation |
| `-style style` | `royal` | canopy bed style: royal, gothic, or tropical |
| `-width width` |  | target footprint width in meters (0 uses style default; otherwise 0.5..10.0) |

## kiln gen mesh car

Generate a procedural stylized low-poly vehicle GLB (sedan, sports, suv, police, hovercar).

```sh
kiln gen mesh car [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color #RRGGBB` |  | optional painted car body sRGB #RRGGBB colour override |
| `-glass-color #RRGGBB` |  | optional tinted cabin glass sRGB #RRGGBB colour override |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length metres` |  | overall vehicle length in metres (0 = realistic ~4.4m style default) |
| `-lit` | `true` | illuminate headlights, taillights, and police lightbar or hover thrusters |
| `-o file` |  | output GLB file (required) |
| `-style style` | `sedan` | vehicle style: sedan, sports, suv, police, or hovercar |
| `-wheel-color #RRGGBB` |  | optional rubber tire sRGB #RRGGBB colour override |

## kiln gen mesh carcarrier

Generate procedural double-deck auto-transport car carriers, enclosed motorsport race-car haulers, and low-loader equipment carriers.

```sh
kiln gen mesh carcarrier [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | target overall depth in meters (0 = style default) |
| `-height height` |  | target overall height in meters (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | enable glowing headlights, taillights, and amber clearance lights |
| `-o file` |  | output GLB file (required) |
| `-ramp` |  | deploy rear hydraulic loading ramps down to ground |
| `-seed seed` | `1` | deterministic PRNG seed for livery and tie-down variation |
| `-style style` | `doubledeck` | carrier style: doubledeck, motorsport, or lowboy |
| `-width width` |  | target overall width in meters (0 = style default) |

## kiln gen mesh cargoplane

Generate procedural tactical military, bush, and dropship cargo aircraft GLBs (military, bush, dropship).

```sh
kiln gen mesh cargoplane [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` |  | overall tail-tip height in meters (0 = style default, or 3.5..20.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall fuselage length in meters (0 = style default, or 10.0..60.0) |
| `-lit` | `true` | enable glowing cockpit avionics, cargo bay lights, and navigation strobes |
| `-material material` | `auto` | livery material preset: auto, olive, arctic, desert, stealth, or civilian |
| `-o file` |  | output GLB file (required) |
| `-open fraction` | `0.35` | rear loading ramp lowering fraction in \[0.0, 1.0\] (0 = sealed, 1 = lowered) |
| `-seed seed` | `1` | deterministic PRNG seed for rotor phase and cargo variation |
| `-style style` | `military` | cargo aircraft style: military, bush, or dropship |
| `-wingspan wingspan` |  | overall wingspan in meters (0 = style default, or 12.0..70.0) |

## kiln gen mesh cargoship

Generate procedural commercial freighter vessel GLBs: stacked container ship, bulk grain/ore carrier, and crude oil tanker.

```sh
kiln gen mesh cargoship [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` | `96` | overall hull length along Z in metres (> 0) |
| `-height metres` | `28` | overall vessel height from keel to mast top in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | illuminate bridge windows, deck floodlights, and mast navigation beacons |
| `-load density` | `0.8` | cargo fill density in \[0, 1\] for container stacks or deck load |
| `-o .glb` |  | output .glb file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for cargo arrangement and color variation |
| `-style style` | `container` | cargo freighter style: container, bulk, or tanker |
| `-width metres` | `22` | hull beam width along X in metres (> 0) |

## kiln gen mesh cargotruck

Generate procedural military 6x6 canvas-canopy trucks, commercial box-van delivery trucks, and sci-fi armored logistics haulers as GLBs (military, boxvan, scifi).

```sh
kiln gen mesh cargotruck [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-axles axles` |  | number of axles: 2 (4-wheel) or 3 (6-wheel); 0 uses style default |
| `-height height` |  | overall truck height along Y in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall truck length along Z in meters (0 uses style default) |
| `-lit` | `true` | enable emissive headlights, clearance markers, and taillights |
| `-material preset` |  | material preset: olive, desert, arctic, white, express, titanium, or hazard (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | open fraction, 0 or 1: open hinged tailgate, rear cargo doors, or armored loading ramp |
| `-seed seed` | `1` | deterministic PRNG seed for canopy, tread, and cargo variation |
| `-style style` | `military` | truck style: military, boxvan, or scifi |
| `-width width` |  | overall truck width along X in meters (0 uses style default) |

## kiln gen mesh carnival

Generate procedural carnival booth, ticket kiosk, high-striker, funhouse arch, and midway arcade GLBs.

```sh
kiln gen mesh carnival [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bays bays` | `3` | midway arcade bays or shelf divisions (1..8) |
| `-bulbs bulbs` | `16` | emissive marquee bulbs count (0..64) |
| `-depth depth` | `2.2` | overall prop depth in meters (> 0) |
| `-gold color` | `#d4a238` | brass bell, finial, and trim color in #RRGGBB hex |
| `-height height` | `3.4` | overall prop height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-light color` | `#ffcf60` | emissive marquee bulb and neon sign color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for prize and prop variation |
| `-segments segments` | `16` | radial lathe and arch segments (6..48) |
| `-stripe-a color` | `#d62828` | primary stripe and curtain color in #RRGGBB hex |
| `-stripe-b color` | `#f7f1e1` | secondary stripe and panel color in #RRGGBB hex |
| `-stripes stripes` | `8` | awning and panel stripes count (2..32) |
| `-style style` | `booth` | carnival style: booth, ticket, striker, funhouse, or midway |
| `-width width` | `3.2` | overall prop width in meters (> 0) |
| `-wood color` | `#6d4528` | painted timber booth and counter color in #RRGGBB hex |

## kiln gen mesh carousel

Generate procedural Victorian, Venetian, haunted, playground, and steampunk carousel GLBs.

```sh
kiln gen mesh carousel [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-canopy-a color` |  | primary canopy stripe color in #RRGGBB hex (style default if omitted) |
| `-canopy-b color` |  | secondary canopy stripe color in #RRGGBB hex (style default if omitted) |
| `-gold color` |  | brass hardware, poles, and trim color in #RRGGBB hex (style default if omitted) |
| `-height height` | `5.4` | overall carousel height in meters (0.5..40, style-tuned if omitted) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-light color` |  | emissive marquee bulb and lamp color in #RRGGBB hex (style default if omitted) |
| `-mounts count` | `8` | mounts per ring count (2..32, style-tuned if omitted) |
| `-o file` |  | output GLB file (required) |
| `-radius radius` | `4.2` | turntable outer radius in meters (0.8..30, style-tuned if omitted) |
| `-rings rings` | `2` | concentric mount rings (1..3, style-tuned if omitted) |
| `-roof-pitch pitch` | `0.42` | canopy roof pitch ratio (0.05..1.5, style-tuned if omitted) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-segments segments` | `24` | radial mesh segments (12..64) |
| `-spin-angle degrees` |  | turntable rotation degrees |
| `-style style` | `victorian` | carousel style: victorian, venetian, haunted, playground, or steampunk |
| `-wood color` |  | wooden deck and mount color in #RRGGBB hex (style default if omitted) |

## kiln gen mesh carriage

Generate procedural historical and fantasy carriage GLBs (landau, hansom, fairytale, imperial, noble).

```sh
kiln gen mesh carriage [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` |  | lacquered/painted coach body color in #RRGGBB hex (empty uses style default) |
| `-front-wheel-radius radius` |  | front spoked wheel radius in meters (0 uses style default, otherwise 0.20..1.40) |
| `-height height` |  | overall carriage height in meters (0 uses style default, otherwise 1.0..6.0) |
| `-hood-open open` | `0.35` | folding hood, apron door, or blind open amount (0..1) |
| `-iron-color color` |  | forged iron wheel rim, axle, and spring color in #RRGGBB hex (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lanterns` | `true` | include brass carriage lanterns with emissive glow |
| `-length length` |  | overall carriage length in meters (0 uses style default, otherwise 1.2..10.0) |
| `-light-color color` |  | emissive lantern and crystal window color in #RRGGBB hex (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-rear-wheel-radius radius` |  | rear spoked wheel radius in meters (0 uses style default, otherwise 0.25..1.60) |
| `-seat-color color` |  | tufted velvet upholstery and leather hood color in #RRGGBB hex (empty uses style default) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle wheel and hardware variation |
| `-segments segments` | `16` | radial curve segments (8..48) |
| `-spokes count` | `12` | spokes per wheel count (6..24) |
| `-style style` | `landau` | carriage style: landau, hansom, fairytale, imperial, or noble |
| `-trim-color color` |  | gilded brass trim and finial color in #RRGGBB hex (empty uses style default) |
| `-width width` |  | overall track width in meters (0 uses style default, otherwise 0.8..5.0) |
| `-wood-color color` |  | wooden wheel spoke, shaft, and roof color in #RRGGBB hex (empty uses style default) |

## kiln gen mesh cart

Generate procedural handcart, covered wagon, minecart, wheelbarrow, and flatbed GLBs.

```sh
kiln gen mesh cart [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-canopy` | `true` | add arched canvas tarp canopy over wagon hoops |
| `-canopy-color color` | `#d9cfb8` | canopy material base color in #RRGGBB hex |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `1.8` | bed length in meters (> 0) |
| `-metal-color color` | `#3e434a` | metal material base color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-spokes spokes` | `8` | wheel spokes count for spoked-wheel styles (3..32) |
| `-style style` | `handcart` | cart style: handcart, wagon, minecart, wheelbarrow, or flatbed; kiln gen mesh chuckwagon is the full version of wagon |
| `-wheel-radius radius` | `0.42` | wheel radius in meters (> 0) |
| `-width width` | `1` | bed width in meters (> 0) |
| `-wood-color color` | `#8b5a2b` | wood material base color in #RRGGBB hex |

## kiln gen mesh carwash

Generate procedural automated car wash gantry, self-serve spray bay, and commercial truck wash arch GLBs.

```sh
kiln gen mesh carwash [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` |  | portal arch or canopy height in meters (0 uses style default; 2.5..9.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | wash bay or lane length in meters (0 uses style default; 4.0..28.0) |
| `-lit` | `true` | enable glowing stop/go LED traffic indicators and illuminated wash-cycle signage |
| `-material preset` | `modern` | material preset: modern, retro, industrial, or weathered |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for brush phase, boom angle, and fixture variation |
| `-style style` | `gantry` | car wash style: gantry, selfserve, or truck |
| `-width width` |  | wash bay or portal width in meters (0 uses style default; 3.0..12.0) |

## kiln gen mesh cashregister

Generate procedural cash register and retail POS terminal GLBs (antique, retro, pos, cafe, open, scifi).

```sh
kiln gen mesh cashregister [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | optional chassis surface finish: brass, beige, black, chrome, or scifi |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate the display screen, price flags, or holographic emitter |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | open fraction, 0 or 1: slide the cash drawer open to reveal compartments, banknotes, and coins |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-scanner` |  | include a countertop handheld barcode scanner and card terminal |
| `-seed seed` | `1` | deterministic PRNG seed for bill stacks, coins, and receipt variation |
| `-style style` | `antique` | cash register style: antique, retro, pos, cafe, open, or scifi |

## kiln gen mesh castle

Generate procedural medieval, fairytale, ruined, kasbah, and dread fortress castle GLBs.

```sh
kiln gen mesh castle [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-banner-color color` |  | override banner or dread slit glow color in #RRGGBB hex (empty uses style palette) |
| `-battlements` | `true` | add crenelated battlements or spikes along parapets |
| `-depth depth` | `18` | outer curtain wall depth along Z in meters (> 0) |
| `-gate-color color` |  | override timber or iron gate color in #RRGGBB hex (empty uses style palette) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keep-height height` | `12` | central keep height in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-roof-color color` |  | override roof tile or spire color in #RRGGBB hex (empty uses style palette) |
| `-seed seed` | `1` | deterministic PRNG seed for rubble, banners, and tower variation |
| `-segments segments` | `16` | radial segments for cylindrical towers, domes, and spires (8..64) |
| `-stone-color color` |  | override main masonry color in #RRGGBB hex (empty uses style palette) |
| `-style style` | `medieval` | castle style: medieval, fairytale, ruined, kasbah, or dread |
| `-tower-radius radius` | `2` | corner watchtower base radius in meters (> 0) |
| `-towers towers` | `4` | number of perimeter towers (0..8) |
| `-trim-color color` |  | override trim and molding color in #RRGGBB hex (empty uses style palette) |
| `-wall-height height` | `5.5` | curtain wall height in meters (> 0) |
| `-width width` | `18` | outer curtain wall width along X in meters (> 0) |

## kiln gen mesh catacombs

Generate procedural underground catacombs corridor, ossuary wall, crossroad vault, sarcophagus alcove, staircase, and collapsed tunnel GLBs.

```sh
kiln gen mesh catacombs [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alcoves` | `true` | populate side wall burial niches with skulls, bones, urns, and candles |
| `-bays bays` | `2` | number of repeating tunnel or wall bays (1..5) |
| `-finish finish` | `limestone` | stone material finish: limestone, damp, sandstone, basalt, or mossy |
| `-gate` |  | include wrought-iron portcullis bar gate (enabled by default for sarcophagus) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include lit wall torches and vigil candles with emissive flames |
| `-o .glb` |  | output .glb file (required) |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for masonry, bone, and rubble variation |
| `-style style` | `corridor` | catacombs style: corridor, ossuary, crossroad, sarcophagus, stairs, or collapsed |

## kiln gen mesh catamaran

Generate procedural sailing catamaran GLBs (beach, cruiser, polynesian).

```sh
kiln gen mesh catamaran [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall hull length depth in meters (0 uses style default; or 2.0..60.0) |
| `-height height` |  | overall mast height in meters (0 uses style default; or 1.5..45.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-rudders angle` |  | twin rudder steering angle in degrees (-30..30) |
| `-sails` | `true` | hoist full mainsail and jib (false for bare mast and spars) |
| `-seed seed` | `1` | deterministic PRNG seed for sail stripes, rigging, and deck details |
| `-style style` | `beach` | catamaran style: beach, cruiser, or polynesian |
| `-width width` |  | overall beam width in meters (0 uses style default; or 1.0..40.0) |

## kiln gen mesh catapult

Generate a procedural medieval siege engine GLB (mangonel, trebuchet, onager, ram, warwagon, torsion-onager, iron-mangonel, or firepot).

```sh
kiln gen mesh catapult [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-arm-angle degrees` | `25` | throwing arm or ram pose degrees \[0, 90\] |
| `-height height` | `2.4` | overall frame height in metres \[0.5, 50\] |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `3.4` | overall chassis length in metres \[0.5, 50\] |
| `-lit` | `true` | with -style torsion-onager, iron-mangonel or firepot, light the incendiary fire-pot and brazier embers |
| `-loaded` | `true` | place a faceted stone boulder projectile in the cup/sling (or ballast on ram) |
| `-metal-color #RRGGBB` | `#3f4348` | sRGB #RRGGBB forged iron colour |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `42` | deterministic RNG seed for boulder faceting and timber variation |
| `-stone-color #RRGGBB` | `#85827c` | sRGB #RRGGBB stone boulder colour |
| `-style style` | `mangonel` | siege engine style: mangonel, trebuchet, onager, ram, or warwagon, or torsion-onager, iron-mangonel, or firepot for the Roman torsion onager, iron-banded mangonel and fire-pot incendiary launcher, which take -width and -lit, raise -arm-angle from 22 (cocked) to 82 (fired) degrees with 43 as default, and reject -loaded and the color flags (kiln gen mesh trebuchet and kiln gen mesh batteringram make fuller trebuchets and battering rams) |
| `-width width` |  | with -style torsion-onager, iron-mangonel or firepot, overall chassis width in metres (0 uses the style default) |
| `-wood-color #RRGGBB` | `#6b472a` | sRGB #RRGGBB timber colour |

## kiln gen mesh cathedral

Generate procedural cathedral and abbey landmark GLBs (gothic, romanesque, byzantine, ruined, sanctum).

```sh
kiln gen mesh cathedral [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bays bays` | `6` | number of nave structural bays (2..12) |
| `-buttresses` | `true` | add lateral flying buttresses or wall pilasters |
| `-glass-color color` |  | stained-glass window color in #RRGGBB hex (empty uses style palette) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `42` | overall nave length in meters (> 0) |
| `-nave-height height` | `16` | main nave wall height in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-roof-color color` |  | pitched roof and spire color in #RRGGBB hex (empty uses style palette) |
| `-seed seed` | `1` | deterministic PRNG seed for weathering, rubble, and detail variation |
| `-segments segments` | `16` | radial curve segments for arches, domes, and rose windows (8..48) |
| `-spire-height height` | `38` | tallest spire or dome finial height in meters (>= nave-height) |
| `-stone-color color` |  | masonry stone color in #RRGGBB hex (empty uses style palette) |
| `-style style` | `gothic` | cathedral style: gothic, romanesque, byzantine, ruined, or sanctum |
| `-trim-color color` |  | timber door and iron finial color in #RRGGBB hex (empty uses style palette) |
| `-width width` | `22` | nave and aisle width in meters (> 0) |

## kiln gen mesh cathedralarch

Generate procedural Gothic cathedral nave bay, rose window portal, and cloister arcade arch GLBs.

```sh
kiln gen mesh cathedralarch [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `4.8` | bay depth along Z in meters (> 0) |
| `-height height` | `9` | overall arch height along Y in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing stained-glass backlight and emissive candlelight |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for masonry and stained-glass variation |
| `-segments segments` | `24` | arch and tracery curve segments (8..64) |
| `-stone stone` | `limestone` | primary masonry stone: limestone, sandstone, slate, or marble |
| `-style style` | `nave` | cathedral arch style: nave, rose, or cloister |
| `-width width` | `6` | bay span width along X in meters (> 0) |

## kiln gen mesh catwalk

Generate procedural modular industrial and sci-fi catwalk GLBs (straight, junction, suspended, refinery, scifi).

```sh
kiln gen mesh catwalk [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` | `#28d8ff` | emissive strip light and warning beacon color in #RRGGBB hex |
| `-bays bays` | `3` | number of structural span bays (1..16) |
| `-deck-height elevation` | `3` | walkway deck elevation above ground in meters (> 0) |
| `-grate-color color` | `#262b31` | anti-slip grating deck color in #RRGGBB hex |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-ladder` |  | add a caged vertical steel access ladder |
| `-length length` | `4` | catwalk span length in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-rail-color color` | `#e2b422` | safety handrail, kickplate, and balustrade color in #RRGGBB hex |
| `-rail-height height` | `1.1` | safety handrail height above deck in meters (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for hardware orientation variation |
| `-segments segments` | `12` | radial tube segments for handrails, rods, and beacons (6..32) |
| `-stairs` |  | add a descending steel access stair flight |
| `-steel-color color` | `#4c5560` | structural steel I-beam and column color in #RRGGBB hex |
| `-style style` | `straight` | catwalk style: straight, junction, suspended, refinery, or scifi |
| `-width width` | `1.4` | walkway deck width in meters (> 0) |

## kiln gen mesh cauldron

Generate procedural RPG alchemy cauldrons, witch pots, tripod kettles and ritual vessels as GLB.

```sh
kiln gen mesh cauldron [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color #RRGGBB` |  | optional #RRGGBB sRGB override for the vessel body material |
| `-height metres` |  | vessel or tripod assembly height in metres (0 uses style default: 0.55 for witch, 1.45 for tripod) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-liquid` | `true` | generate interior liquid surface disc and bubbling spheres submesh |
| `-liquid-color #RRGGBB` |  | optional #RRGGBB sRGB override for the interior liquid material |
| `-lit` | `true` | enable emissive glow on the liquid potion material |
| `-o .glb` |  | output .glb file (required) |
| `-radius metres` | `0.36` | belly radius in metres |
| `-seed seed` | `1` | deterministic RNG seed for bubble placement |
| `-segments segments` | `20` | radial lathe segments (6..96) |
| `-style style` | `witch` | cauldron style: witch, tripod, alchemy, ritual, kettle |
| `-trim-color #RRGGBB` |  | optional #RRGGBB sRGB override for handles, rings, bands and tripod hardware |

## kiln gen mesh cave

Generate a volumetric SDF Marching Cubes 3D cave, cavern, mineshaft, lava tube or ice grotto.

```sh
kiln gen mesh cave [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-branches N` | `1` | number of side branch tunnels N (0-8) |
| `-height metres` | `4` | nominal passage height in metres (2.2-30) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length metres` | `24` | cave spine length in metres (4-200) |
| `-o .glb` |  | output .glb file (required) |
| `-roughness strength` | `0.35` | 3D fBM rock wall displacement strength (0-1.5; omit for style default) |
| `-seed seed` | `1` | deterministic RNG seed |
| `-stalactites N` | `12` | count of ceiling stalactites and floor stalagmites N (0-200) |
| `-style style` | `tunnel` | cave style: tunnel, cavern, mineshaft, lava-tube, ice-grotto |
| `-voxel-size metres` | `0.4` | Marching Cubes voxel resolution in metres (0.1-2.0) |
| `-width metres` | `5` | nominal passage width in metres (2-40) |

## kiln gen mesh cementmixer

Generate procedural concrete mixer truck, portable construction-site drum mixer, and towable trailer mortar mixer GLBs.

```sh
kiln gen mesh cementmixer [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chute angle` |  | rear discharge chute swing angle in degrees (-45..45) |
| `-depth depth` |  | overall mixer depth (length) in meters (0 uses style default) |
| `-height height` |  | overall mixer height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | emit glowing headlights, taillights, and amber roof strobe beacon |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for paint and detail variation |
| `-spin angle` |  | mixing drum rotation angle in degrees |
| `-style style` | `truck` | cement mixer style: truck, portable, or trailer |
| `-width width` |  | overall mixer width in meters (0 uses style default) |

## kiln gen mesh centrifuge

Generate procedural laboratory, industrial, aerospace, and sci-fi centrifuge GLBs (bench, floor, industrial, aerospace, vintage, scifi).

```sh
kiln gen mesh centrifuge [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | material finish: clinical, steel, industrial, vintage, or scifi (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable backlit LED display, indicator lights, and glowing sample vials |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | open fraction, 0 or 1: open lid, door, hatch, or canopy revealing rotor and sample tubes |
| `-scale scale` | `1` | uniform overall scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for rotor angle and sample variation |
| `-style style` | `bench` | centrifuge style: bench, floor, industrial, aerospace, vintage, or scifi |
| `-tubes 4..12` | `8` | number of sample vials in rotor (4..12) |

## kiln gen mesh chain

Generate procedural interlocking hanging, catenary, anchor, shackle, and coiled iron chain GLBs.

```sh
kiln gen mesh chain [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chain-color color` | `#4a4e54` | forged iron chain color in #RRGGBB hex |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `2` | total chain length or catenary span in meters (> 0) |
| `-link-size length` | `0.14` | single link outer length in meters (> 0) |
| `-mount-color color` | `#2c2f35` | contrasting mount plate, stud, and cuff color in #RRGGBB hex |
| `-mounts` | `true` | add end anchor rings, wall mounting plates, or anchor shackles |
| `-o file` |  | output GLB file (required) |
| `-sag droop` | `0.45` | catenary vertical droop in meters for catenary style (>= 0) |
| `-seed seed` | `1` | deterministic PRNG seed for natural link twist jitter |
| `-style style` | `hanging` | chain style: hanging, catenary, anchor, shackle, or coiled |
| `-thickness radius` | `0.018` | wire/bar cross-section radius in meters (> 0) |

## kiln gen mesh chair

Generate procedural tavern chairs, pub stools, royal thrones, armchairs, and sci-fi command seats.

```sh
kiln gen mesh chair [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | trim/metal/emissive accent color in #RRGGBB hex (default: style preset) |
| `-armrests` |  | include armrests (default: false for tavern/stool, true for throne/armchair/scifi) |
| `-back-height height` | `0.95` | total chair height including backrest in meters (0.15..4) |
| `-cushion` |  | include upholstered cushion submesh (default: false for tavern/stool, true for throne/armchair/scifi) |
| `-cushion-color color` |  | upholstery cushion color in #RRGGBB hex (default: style preset) |
| `-depth depth` | `0.5` | seat footprint depth in meters (0.15..4) |
| `-frame-color color` |  | primary frame color in #RRGGBB hex (default: style preset) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seat-height height` | `0.46` | seat height above floor in meters (0.15..4) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle variations |
| `-style style` | `tavern` | chair style: tavern, stool, throne, armchair, or scifi |
| `-width width` | `0.5` | seat footprint width in meters (0.15..4) |

## kiln gen mesh chairlift

Generate procedural alpine ski-resort chairlift carrier GLBs (quad, bubble, vintage) with hanger arm, cable grip, restraint bar, and ski footrests.

```sh
kiln gen mesh chairlift [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bar` | `true` | lower safety restraint bar and ski footrests (false raises bar for boarding) |
| `-depth depth` | `1.25` | carrier seat and frame depth in meters (> 0, \<= 100) |
| `-height height` | `3.4` | overall carrier height to cable grip in meters (> 0, \<= 100) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seats seats` | `4` | number of passenger seats (2..6) |
| `-seed seed` | `1` | deterministic PRNG seed for structural variation |
| `-style style` | `quad` | chairlift style: quad, bubble, or vintage |
| `-width width` | `2.4` | overall seat bench width in meters (> 0, \<= 100) |

## kiln gen mesh chaiselounge

Generate procedural chaise lounge furniture GLBs (victorian, modern, resort) with sculpted cushions, style frames, and optional bolster pillow.

```sh
kiln gen mesh chaiselounge [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall head-to-foot depth in meters (0 uses style default) |
| `-height height` |  | overall backrest height above floor in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-pillow` | `true` | include cylindrical bolster pillow or headrest cushion at head end |
| `-seed seed` | `1` | deterministic PRNG seed for upholstery and finish variation |
| `-style style` | `victorian` | chaise lounge style: victorian, modern, or resort |
| `-width width` |  | overall seat width in meters (0 uses style default) |

## kiln gen mesh chandelier

Generate procedural overhead chandelier lighting fixtures (wheel, gothic, crystal, industrial, iron, baroque-crystal, antler) with PBR frame, wax, and emissive flame materials.

```sh
kiln gen mesh chandelier [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-candle-color #RRGGBB` | `#f2ead6` | wax candle or lamp diffuser sRGB #RRGGBB base color |
| `-depth depth` |  | overall chandelier depth along Z in meters with iron, baroque-crystal, antler (0 = style default; else 0.5..5) |
| `-drop drop` | `1.4` | suspension drop height in metres (> 0) |
| `-frame-color #RRGGBB` |  | frame material sRGB #RRGGBB base color (empty uses style default) |
| `-glow-color #RRGGBB` | `#ff9e3d` | emissive flame or bulb sRGB #RRGGBB glow color |
| `-height height` |  | overall chandelier height along +Y in meters with iron, baroque-crystal, antler (0 = style default; else 0.5..5) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lights lights` | `8` | number of candles or pendant lights around the fixture (4..16; default 8 with iron, baroque-crystal, antler) |
| `-lit` | `true` | generate glowing emissive flames or bulbs (false for unlit fixture) |
| `-o file` |  | output GLB file (required) |
| `-radius radius` | `0.9` | outer ring radius in metres (> 0) |
| `-seed seed` | `1` | random seed for deterministic candle and cord height variation |
| `-style style` | `wheel` | fixture style: wheel, gothic, crystal, industrial, or one of iron, baroque-crystal, antler, the medieval wrought-iron wheel, Baroque crystal palace and rustic antler lodge chandeliers (kiln gen mesh candelabra -style baluster builds the standing candelabra) |
| `-tiers tiers` | `1` | number of stacked rings for gothic and crystal tiers (1..3) |
| `-width width` |  | overall chandelier width along X in meters with iron, baroque-crystal, antler (0 = style default; else 0.5..5) |

## kiln gen mesh chariot

Generate procedural Roman war chariot, Victorian carriage, stagecoach, snow sled, and rickshaw GLBs.

```sh
kiln gen mesh chariot [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` |  | body wood/lacquer base color in #RRGGBB hex (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall body length in meters (0 uses realistic default per style, otherwise 0.8..12.0) |
| `-o file` |  | output GLB file (required) |
| `-scythes` |  | add bronze hub scythe blades to roman chariot wheels |
| `-seed seed` | `1` | deterministic PRNG seed for subtle vehicle variation |
| `-spokes count` | `10` | wheel spoke count (6..16) |
| `-style style` | `roman` | vehicle style: roman, carriage, stagecoach, sled, or rickshaw; kiln gen mesh carriage is the full version of carriage |
| `-trim-color color` |  | bronze/gilded/iron trim color in #RRGGBB hex (empty uses style default) |
| `-wheel-color color` |  | spoked wheel/runner base color in #RRGGBB hex (empty uses style default) |

## kiln gen mesh checkout

Generate procedural supermarket checkout lanes, self-checkout kiosks, convenience counters, fast-food registers, and cyber RFID portals.

```sh
kiln gen mesh checkout [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` | `blue` | counter color theme: blue, red, green, gray, or cyber |
| `-items` | `true` | populate conveyor belt and shelves with groceries, candy, snacks, or trays |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include backlit lane-number lantern, status beacon, and glowing POS screens |
| `-o file` |  | output GLB file (required) |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for grocery item layout and variation |
| `-style style` | `supermarket` | checkout style: supermarket, selfcheckout, convenience, express, fastfood, or cyber |

## kiln gen mesh checkpoint

Generate procedural military roadblock, quarantine decontamination arch, and sci-fi security checkpoint gate GLBs.

```sh
kiln gen mesh checkpoint [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `5.5` | checkpoint overall depth in meters (> 0) |
| `-finish finish` | `auto` | material finish: auto, olive, desert, hazmat, titanium, or weathered |
| `-height height` | `4.6` | checkpoint overhead gantry height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | illuminate overhead floodlight pods, warning beacons, and scanner emitters |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | counterweighted barrier arm lift fraction in \[0, 1\] |
| `-seed seed` | `1` | deterministic variation seed |
| `-spikes` | `true` | deploy retractable road tire-spike strip upward |
| `-style style` | `military` | checkpoint style: military, quarantine, or scifi |
| `-width width` | `9` | checkpoint overall width in meters (> 0) |

## kiln gen mesh cheesepress

Generate procedural farmhouse cheese press and aging cheese-wheel rack GLBs (screw, lever, rack).

```sh
kiln gen mesh cheesepress [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall depth in meters (0.20..3.0; 0 uses style default) |
| `-height height` |  | overall height in meters (0.30..3.5; 0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle wheel and prop placement variation |
| `-style style` | `screw` | cheese press style: screw, lever, or rack |
| `-width width` |  | overall width in meters (0.25..4.0; 0 uses style default) |

## kiln gen mesh chemistry

Generate procedural chemistry lab distillation glassware, alchemist retort, mad-scientist Tesla fluid, test-tube rack, and bioreactor GLBs.

```sh
kiln gen mesh chemistry [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-flame-color color` |  | burner flame, coals, plasma arc, or readout color in #RRGGBB hex (style default if empty) |
| `-flasks count` | `2` | auxiliary flasks or reagent vessels count (1..6) |
| `-fluid-a-color color` |  | primary chemical reagent A color in #RRGGBB hex (style default if empty) |
| `-fluid-b-color color` |  | secondary chemical reagent B color in #RRGGBB hex (style default if empty) |
| `-glass-color color` |  | borosilicate laboratory glass color in #RRGGBB hex (style default if empty) |
| `-height height` | `0.56` | overall apparatus height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform overall scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for fluid levels and spark variation |
| `-segments segments` | `20` | radial lathe segments (8..64) |
| `-stand-color color` |  | stand, tray, rack, or chassis color in #RRGGBB hex (style default if empty) |
| `-style style` | `distillation` | apparatus style: distillation, alchemist, madlab, rack, or bioreactor |
| `-tubes count` | `6` | test tubes, condenser coil turns, or feed tubes count (2..16) |
| `-width width` | `0.78` | bench footprint width in meters (> 0) |

## kiln gen mesh chessboard

Generate procedural Staunton, parlor table, marble, holo, and medieval chessboard and chess set GLBs.

```sh
kiln gen mesh chessboard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-board-size float` | `0.48` | playing grid width or circular diameter in meters (> 0) |
| `-clock` | `true` | add an analog dual-dial chess clock or holo turn timer |
| `-dark-piece-color color` |  | dark chess pieces color in #RRGGBB hex (empty = style default) |
| `-dark-square-color color` |  | dark square color in #RRGGBB hex (empty = style default) |
| `-frame-color color` |  | board frame or pedestal color in #RRGGBB hex (empty = style default) |
| `-height height` |  | board or table surface height in meters (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-light-piece-color color` |  | light chess pieces color in #RRGGBB hex (empty = style default) |
| `-light-square-color color` |  | light square color in #RRGGBB hex (empty = style default) |
| `-o file` |  | output GLB file (required) |
| `-piece-scale scale` | `1` | chess piece size scale multiplier (> 0) |
| `-pieces` | `true` | populate the board with all 32 sculpted chess pieces |
| `-seed seed` | `1` | deterministic PRNG seed for subtle piece placement variation |
| `-segments segments` | `16` | radial lathe segments (8..64) |
| `-style style` | `staunton` | chessboard style: staunton, table, marble, holo, or medieval |

## kiln gen mesh chest

Generate procedural hinged treasure, pirate, coffer, footlocker, and sci-fi chest GLBs.

```sh
kiln gen mesh chest [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` |  | override body wood/hull color in #RRGGBB hex |
| `-depth depth` | `0.55` | overall chest depth in meters (0.05..50) |
| `-height height` | `0.6` | overall closed chest height in meters (0.05..50) |
| `-hollow` | `true` | build hollow interior cavity inside the base and lid |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lock-color color` |  | override lock/clasp or emissive accent color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-open-angle angle` |  | hinged lid opening angle in degrees (0..120) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle geometry variation |
| `-style style` | `treasure` | chest style: treasure, pirate, coffer, footlocker, or scifi |
| `-trim-color color` |  | override metal straps/trim color in #RRGGBB hex |
| `-width width` | `0.9` | overall chest width in meters (0.05..50) |

## kiln gen mesh chimneystack

Generate procedural architectural chimney stack and industrial factory smokestack GLBs (victorian, factory, stone).

```sh
kiln gen mesh chimneystack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth meters` |  | target overall depth in meters (0 = style default) |
| `-height meters` |  | target overall height in meters (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing red aviation warning beacons on factory or hearth ember glow on stone |
| `-o file` |  | output GLB file (required) |
| `-pots int` | `3` | number of terracotta chimney pots on victorian style (1..4) |
| `-seed seed` | `1` | deterministic PRNG seed for masonry relief, cobbles, and weathering |
| `-style style` | `victorian` | chimney style: victorian, factory, or stone |
| `-width meters` |  | target overall width in meters (0 = style default) |

## kiln gen mesh chuckwagon

Generate procedural covered chuck wagon, merchant cart, and caravan wagon GLBs (western, merchant, caravan).

```sh
kiln gen mesh chuckwagon [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `3.6` | wagon body depth (length) in meters (> 0) |
| `-height height` | `2.55` | overall wagon height in meters (> 0) |
| `-hoops hoops` | `5` | number of canopy hoops or roof ribs (3..10) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for prop placement and weathering |
| `-spokes spokes` | `12` | number of radial wheel spokes (6..24) |
| `-style style` | `western` | wagon style: western, merchant, or caravan |
| `-width width` | `1.85` | wagon body width in meters (> 0) |

## kiln gen mesh ciderpress

Generate procedural orchard apple cider press GLBs (twintub, rack, tabletop).

```sh
kiln gen mesh ciderpress [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-apples` | `true` | include orchard apple basket, hopper apples, and cider vessel props |
| `-depth metres` |  | overall depth in metres (0 uses style default) |
| `-height metres` |  | overall height in metres (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for organic prop variation |
| `-style style` | `twintub` | cider press style: twintub, rack, or tabletop |
| `-width metres` |  | overall width in metres (0 uses style default) |

## kiln gen mesh cinema

Generate procedural urban cinema and movie theater GLBs (artdeco, drivein, multiplex, indie, cyberpunk).

```sh
kiln gen mesh cinema [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blade-height height` | `6.5` | vertical neon blade sign height in meters (>= 0) |
| `-depth depth` | `12` | building or lot depth in meters (> 0) |
| `-glass-color color` |  | tinted lobby and atrium glass color in #RRGGBB hex (empty uses style default) |
| `-height height` | `10` | main facade or screen height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-marquee-color color` |  | marquee or canopy color in #RRGGBB hex (empty uses style default) |
| `-marquee-depth depth` | `2.6` | cantilevered marquee or canopy depth in meters (> 0) |
| `-neon-color color` |  | emissive neon, bulb, and screen color in #RRGGBB hex (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-posters count` | `4` | number of movie poster lightboxes or speaker pairs count (0..12) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle architectural variation |
| `-segments segments` | `16` | curved atrium, LED wall, and cylindrical segments (6..48) |
| `-style style` | `artdeco` | cinema style: artdeco, drivein, multiplex, indie, or cyberpunk |
| `-trim-color color` |  | architectural trim and frame color in #RRGGBB hex (empty uses style default) |
| `-wall-color color` |  | facade wall color in #RRGGBB hex (empty uses style default) |
| `-width width` | `14` | building or screen width in meters (> 0) |

## kiln gen mesh circus

Generate procedural circus tent and pavilion GLB landmarks (bigtop, twinpole, royal, haunted, bazaar).

```sh
kiln gen mesh circus [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-guy-ropes` | `true` | add perimeter guy-ropes and ground stakes |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-light-color color` |  | emissive carnival bulb or lantern color in #RRGGBB hex (default per style) |
| `-o file` |  | output GLB file (required) |
| `-peak-height height` | `8.5` | roof peak height in meters (> wall-height) |
| `-pole-color color` |  | timber or metal pole and stake color in #RRGGBB hex (default per style) |
| `-poles poles` | `12` | perimeter support poles count (4..32) |
| `-radius radius` | `6` | tent base radius in meters (> 0) |
| `-rope-color color` |  | guy-rope, braid, and hardware color in #RRGGBB hex (default per style) |
| `-seed seed` | `1` | deterministic PRNG seed for flag, lantern, and lean variation |
| `-segments segments` | `32` | radial and roof curve segments (8..64) |
| `-stripe-a-color color` |  | primary canvas stripe color in #RRGGBB hex (default per style) |
| `-stripe-b-color color` |  | secondary canvas stripe color in #RRGGBB hex (default per style) |
| `-stripes stripes` | `16` | alternating fabric stripes around perimeter (4..64) |
| `-style style` | `bigtop` | tent style: bigtop, twinpole, royal, haunted, or bazaar |
| `-wall-height height` | `3.2` | side wall eave height in meters (> 0) |

## kiln gen mesh circustent

Generate procedural circus big-top, medieval tournament pavilion, and carnival sideshow tent GLBs.

```sh
kiln gen mesh circustent [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `10` | tent footprint depth in meters (> 0; defaults per style when unset) |
| `-height height` | `8.5` | overall tent height to finial tip in meters (> 0; defaults per style when unset) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate warm emissive marquee archway and string bulbs |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for pennant flutter, rope sag, and prop variation |
| `-stripes stripes` | `16` | alternating canvas stripes count (6..36; defaults per style when unset) |
| `-style style` | `bigtop` | tent style: bigtop, pavilion, sideshow |
| `-width width` | `14` | tent footprint width in meters (> 0; defaults per style when unset) |

## kiln gen mesh citybus

Generate procedural low-floor municipal transit bus, London double-decker bus, and intercity highway coach GLBs.

```sh
kiln gen mesh citybus [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth length` |  | overall bus length in meters (0 uses style default; else in \[6.0, 20.0\]) |
| `-doors` |  | slide or fold curbside passenger doors open |
| `-height height` |  | overall bus height in meters (0 uses style default; else in \[2.2, 6.0\]) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate headlights, rear brake lights, and amber LED route destination board |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for route LED matrix, vents, and trim details |
| `-style style` | `transit` | city bus style: transit, doubledecker, or coach |
| `-width width` |  | overall bus width in meters (0 uses style default; else in \[1.8, 4.0\]) |

## kiln gen mesh clapperboard

Generate procedural cinema slate clapperboard, digital timecode LED slate, vintage studio slate, and director stand GLBs.

```sh
kiln gen mesh clapperboard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth thickness` | `0.022` | board thickness in meters (0.008..0.080) |
| `-height height` | `0.26` | total slate height in meters (0.12..1.00) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open opening` | `0.35` | clapper stick opening fraction (0..1) |
| `-seed seed` | `1` | deterministic PRNG seed for timecode digits and prop placement |
| `-stand` | `true` | include tabletop display easel or studio stand and chalk/marker |
| `-style style` | `classic` | clapperboard style: classic, timecode, vintage, or director |
| `-width width` | `0.3` | slate board width in meters (0.15..1.20) |

## kiln gen mesh clawmachine

Generate procedural arcade claw crane and UFO catcher cabinet GLBs (arcade, ufo, pastel, retro, mini, cyber).

```sh
kiln gen mesh clawmachine [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-claw-drop extension` | `0.35` | claw cable drop extension (0.0..1.0) |
| `-color theme` |  | cabinet color theme: red, pink, blue, yellow, or cyber (empty = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include backlit marquee and interior LED corner strips |
| `-o file` |  | output GLB file (required) |
| `-prizes int` | `10` | number of plush toys and prize capsules piled inside (4..18) |
| `-scale multiplier` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for prize layout and claw position |
| `-style style` | `arcade` | claw machine style: arcade, ufo, pastel, retro, mini, or cyber |

## kiln gen mesh climbingframe

Generate procedural playground climbing frame GLBs (dome, monkeybars, tower).

```sh
kiln gen mesh climbingframe [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `3.2` | overall footprint depth in meters (> 0) |
| `-height height` | `2.2` | overall structure height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-rungs rungs` | `8` | number of ladder, monkey-bar, or climbing-net rungs (3..24) |
| `-seed seed` | `1` | deterministic PRNG seed for color and hold placement variation |
| `-style style` | `dome` | climbing frame style: dome, monkeybars, or tower |
| `-width width` | `3.2` | overall footprint width in meters (> 0) |

## kiln gen mesh climbingwall

Generate procedural indoor bouldering, overhang lead, speed, tower, cave, and playground climbing wall GLBs.

```sh
kiln gen mesh climbingwall [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-holds holds` | `48` | number of climbing holds (0..400) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-overhang degrees` | `15` | overhang tilt angle in degrees (0..45; defaults to style angle when omitted) |
| `-pads` | `true` | include floor crash pads |
| `-rope` |  | include top-rope and anchor hardware (defaults on for overhang, tower, speed, and playground) |
| `-seed seed` | `1` | deterministic PRNG seed for panel, hold, and volume variation |
| `-style style` | `bouldering` | climbing wall style: bouldering, overhang, tower, speed, cave, or playground |
| `-volumes volumes` | `5` | number of geometric climbing volumes (0..32) |
| `-wall-height height` |  | wall height in meters (0 uses style default) |
| `-width width` |  | wall width in meters (0 uses style default) |

## kiln gen mesh clock

Generate procedural grandfather, street, wall, mantel, and alarm clock GLBs with poseable 3D hands.

```sh
kiln gen mesh clock [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-case-color color` |  | case material color in #RRGGBB hex (default depends on style) |
| `-dial-color color` | `#f5eedc` | dial face color in #RRGGBB hex |
| `-hand-color color` | `#c89d4c` | hands and brass hardware color in #RRGGBB hex |
| `-height height` |  | overall height in meters (0 uses style default: 2.15 grandfather, 3.2 street, 0.42 wall, 0.28 mantel, 0.16 alarm) |
| `-hour value` | `10` | clock hour hand value in 0..12 |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | illuminate dial face (defaults to true for street) |
| `-minute value` | `10` | clock minute hand value in 0..60 |
| `-o file` |  | output GLB file (required) |
| `-style style` | `grandfather` | clock style: grandfather, street, wall, mantel, or alarm |

## kiln gen mesh clocktower

Generate procedural European town-square clock tower landmark GLBs (victorian, medieval, campanile, steampunk, modern, ruined).

```sh
kiln gen mesh clocktower [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bell` | `true` | include visible bronze belfry bell |
| `-finish finish` |  | surface finish: limestone, brick, medieval, steampunk, granite (empty uses style default) |
| `-hour value` | `10` | clock hour hand value in 0..12 |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | emit warm illumination on the clock faces |
| `-minute value` | `10` | clock minute hand value in 0..60 |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for structural and weathering variation |
| `-style style` | `victorian` | clock tower style: victorian, medieval, campanile, steampunk, modern, ruined |

## kiln gen mesh clockworkgear

Generate procedural steampunk clockwork gearwork GLBs (train, escapement, planetary).

```sh
kiln gen mesh clockworkgear [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.72` | overall assembly depth in meters (> 0) |
| `-height height` | `1.85` | overall assembly height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for gear phasing and detail variation |
| `-style style` | `train` | clockwork style: train, escapement, or planetary |
| `-width width` | `2.4` | overall assembly width in meters (> 0) |

## kiln gen mesh clockworkorrery

Generate procedural Renaissance and steampunk brass mechanical planetary orrery GLBs (grand, armillary, arcane).

```sh
kiln gen mesh clockworkorrery [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.2` | overall orrery depth in meters (> 0) |
| `-height height` | `1.45` | overall orrery height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate the central solar sphere and arcane accents |
| `-o file` |  | output GLB file (required) |
| `-phase angle` |  | orbital phase angle in degrees |
| `-planets bodies` | `6` | number of orbiting planetary bodies (3..8) |
| `-seed seed` | `1` | deterministic PRNG seed for orbital spacing and gear orientation |
| `-style style` | `grand` | orrery style: grand, armillary, or arcane |
| `-width width` | `1.2` | overall orrery width in meters (> 0) |

## kiln gen mesh cloud

Generate procedural stylized and volumetric game sky cloud meshes.

```sh
kiln gen mesh cloud [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-detail level` | `2` | mesh subdivision level (1-4) |
| `-height metres` |  | target cloud height in metres (0 uses type default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mood mood` |  | lighting palette mood: day, sunset, storm or alien (defaults to storm for storm-anvil, day otherwise) |
| `-normal-blend weight` | `0.75` | blend weight toward outward spherical canopy normals (0-1) |
| `-o .glb` |  | output .glb file (required), with the cloud mask (R sun-lit height, G thickness, B phase, A edge fade) in the \_CLOUD\_MASK VEC4 attribute instead of COLOR\_0, which alpha-blended parts keep as white with the edge fade in alpha |
| `-puff-count int` |  | number of cloud lobes or ribbons (1-96, 0 uses type default) |
| `-seed seed` | `1` | deterministic RNG seed |
| `-storm-glow` |  | add internal emissive lightning glow veins (for storm-anvil thunderheads) |
| `-type type` | `cumulus` | cloud type: cumulus, cirrus, storm-anvil, stylized-puff, floating-ring or cloud-bank |
| `-width metres` |  | target cloud width or ring diameter in metres (0 uses type default) |

## kiln gen mesh cnclathe

Generate procedural machine-shop metal lathe and CNC turning center GLBs (manual, cnc, turret).

```sh
kiln gen mesh cnclathe [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` |  | overall machine height along Y in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall bed length along X in meters (0 uses style default) |
| `-lit` | `true` | illuminate CNC DRO screen, overhead worklamp, and status beacon |
| `-material preset` | `default` | finish preset: default, machine-gray, machinery-green, haas-white, oilfield-yellow, cobalt-blue, or weathered |
| `-o file` |  | output GLB file (required) |
| `-open opening` |  | sliding safety door or chuck guard opening fraction in \[0, 1\] |
| `-seed seed` | `1` | deterministic PRNG seed for carriage, chuck, and workpiece variation |
| `-style style` | `cnc` | lathe style: manual, cnc, or turret |
| `-width width` |  | overall machine width (depth) along Z in meters (0 uses style default) |

## kiln gen mesh coaltower

Generate procedural railroad concrete coaling tower, timber trestle coal stage, and mine coal tipple GLBs.

```sh
kiln gen mesh coaltower [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chutes` | `true` | include counterweighted coal-delivery chutes or discharge hoppers |
| `-coal` | `true` | include heaped coal bunker fill and spilled ground coal piles |
| `-depth depth` |  | overall target depth along Z in meters (0 uses style default) |
| `-height height` |  | overall target height along Y in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-ladder` | `true` | include caged steel access ladder, catwalk, or timber stairs |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for coal heap and structural detail variation |
| `-style style` | `concrete` | coaling tower style: concrete, timber, or tipple |
| `-width width` |  | overall target width along X in meters (0 uses style default) |

## kiln gen mesh cockpit

Generate procedural sci-fi cockpit GLBs (fighter, mech, shuttle).

```sh
kiln gen mesh cockpit [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-canopy` | `true` | include armored canopy coaming, roll cage, or overhead switch panel |
| `-depth depth` |  | cockpit interior depth in meters (0 = style default, or 1.0..6.0) |
| `-height height` |  | cockpit interior height in meters (0 = style default, or 1.0..4.5) |
| `-hud palette` | `cyan` | HUD and screen emissive palette: cyan, green, or amber |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for switch and indicator variation |
| `-style style` | `fighter` | cockpit style: fighter, mech, or shuttle |
| `-width width` |  | cockpit interior width in meters (0 = style default, or 0.8..6.0) |

## kiln gen mesh coffeetable

Generate procedural living-room coffee table GLBs (modern glass & walnut, rustic iron-banded trunk, Japanese low kotatsu).

```sh
kiln gen mesh coffeetable [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | table depth in meters (0 uses style default) |
| `-drawer` | `true` | include under-top storage drawer (modern), brass trunk clasps (rustic), or under-table heater unit (kotatsu) |
| `-height height` |  | tabletop height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material material` |  | hardwood material preset: walnut, oak, cherry, cedar, or ebony (default depends on style) |
| `-o file` |  | output GLB file (required) |
| `-props` | `true` | include tabletop props (stacked art books, ceramic tray, and mug) |
| `-seed seed` | `1` | deterministic PRNG seed for tabletop prop placement and subtle variation |
| `-shelf` | `true` | include lower slatted shelf (modern), base rail plinth (rustic), or quilted futon skirt (kotatsu) |
| `-style style` | `modern` | coffee table style: modern, rustic, or kotatsu |
| `-width width` |  | table width in meters (0 uses style default) |

## kiln gen mesh coffin

Generate procedural gothic and crypt coffin GLBs (vampire, pine, cursed).

```sh
kiln gen mesh coffin [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | overall target depth in metres (0 uses style default) |
| `-height metres` |  | overall target height in metres (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open factor` | `0.3` | lid ajar/open factor in \[0.0, 1.0\] (0 closed, 1 wide open) |
| `-seed seed` | `1` | deterministic PRNG seed for plank and detail variation |
| `-style style` | `vampire` | coffin style: vampire, pine, or cursed |
| `-width metres` |  | overall target width in metres (0 uses style default) |

## kiln gen mesh coin

Generate procedural gold coin pickup, stack, treasure pile, ancient coin, and sci-fi credit chip GLBs.

```sh
kiln gen mesh coin [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | emblem or strip material color in #RRGGBB hex (empty uses style default) |
| `-count count` | `12` | coin count for stack or pile (1..40) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | add subtle emissive glow on emblem or denomination strip |
| `-metal-color color` |  | primary metal material color in #RRGGBB hex (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-radius radius` |  | single coin radius in meters (0 uses style default: 0.12 pickup/ancient/credchip, 0.03 stack/pile) |
| `-seed seed` | `1` | deterministic RNG seed for stack jitter and pile scatter |
| `-style style` | `pickup` | coin style: pickup, stack, pile, ancient, or credchip |

## kiln gen mesh colosseum

Generate procedural Roman colosseum, ruined arena, Greek theater, tournament tilt-ring, and sci-fi holo-stadium GLBs.

```sh
kiln gen mesh colosseum [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | imperial box, banner, bronze, or neon color in #RRGGBB hex (default depends on style) |
| `-bays bays` | `28` | radial arcade bays around the perimeter (8..64) |
| `-damage factor` | `0.45` | ruined collapse and rubble factor (0..1) |
| `-height height` | `16` | overall outer wall or roof height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-radius-x radius` | `28` | outer semi-major radius along X in meters (> 0) |
| `-radius-z radius` | `22` | outer semi-minor radius along Z in meters (> 0) |
| `-sand-color color` |  | arena floor sand/orchestra/energy color in #RRGGBB hex (default depends on style) |
| `-seat-rows rows` | `10` | interior stepped seating rows (3..24) |
| `-seed seed` | `1` | deterministic variation seed |
| `-stone-color color` |  | outer facade travertine/marble/armor color in #RRGGBB hex (default depends on style) |
| `-style style` | `roman` | colosseum style: roman, ruined, greek, tournament, or scifi |
| `-tiers tiers` | `3` | stacked facade tiers (1..5) |
| `-trim-color color` |  | interior seating stone/timber/deck color in #RRGGBB hex (default depends on style) |

## kiln gen mesh columns

Generate procedural classical colonnade, ruined portico, gothic cloister, Egyptian hypostyle, and sci-fi pillar array GLBs.

```sh
kiln gen mesh columns [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | accent band, rubble, or emissive light strip color in #RRGGBB hex (empty uses style default) |
| `-column-height height` | `4.2` | column order height in meters (> 0) |
| `-column-radius radius` | `0.34` | column shaft base radius in meters (> 0) |
| `-count N` | `4` | number of columns in the row N (2..16) |
| `-damage damage` |  | weathering and fracture damage intensity (0..1) |
| `-floor-color color` |  | stylobate, paving, or deck plating color in #RRGGBB hex (empty uses style default) |
| `-flutes flutes` | `16` | vertical shaft flutes (0 to disable, or 6..32) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-segments segments` | `24` | radial lathe segments (8..64) |
| `-spacing spacing` | `2.4` | center-to-center column spacing in meters (> 0) |
| `-stone-color color` |  | main shaft stone, marble, or alloy color in #RRGGBB hex (empty uses style default) |
| `-style style` | `colonnade` | architectural style: colonnade, ruined, cloister, hypostyle, or scifi |
| `-trim-color color` |  | plinth, capital, entablature, and arch trim color in #RRGGBB hex (empty uses style default) |

## kiln gen mesh combine

Generate procedural agricultural grain combine harvester, corn-head harvester, and tracked hillside combine GLBs.

```sh
kiln gen mesh combine [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-auger` |  | swing the side grain unloading auger pipe outward |
| `-depth depth` |  | overall depth along Z in meters (0 uses style default) |
| `-height height` |  | overall height along Y in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | illuminate cab roof work floodlights and amber warning beacons |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for grain mound and detail variation |
| `-style style` | `grain` | combine harvester style: grain, corn, or tracked |
| `-width width` |  | overall width along X in meters (0 uses style default) |

## kiln gen mesh commandchair

Generate procedural sci-fi bridge captain's chair, admiral command dais throne, and armored tactical combat seat GLBs.

```sh
kiln gen mesh commandchair [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-console` | `true` | include armrest control consoles, tactical tablet, or joystick pods |
| `-depth depth` |  | target overall depth in meters (0 uses style default; 0.5..4.0) |
| `-height height` |  | target overall height in meters (0 uses style default; 0.6..4.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive console keys, displays, and status trim |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for control layout variation |
| `-style style` | `captain` | command chair style: captain, admiral, or tactical |
| `-swivel angle` |  | upper seat yaw angle in degrees (-180..180) |
| `-width width` |  | target overall width in meters (0 uses style default; 0.5..4.0) |

## kiln gen mesh commtower

Generate procedural sci-fi planetary relay comm tower, military tactical uplink mast, and deep-space subspace array GLBs (relay, tactical, subspace).

```sh
kiln gen mesh commtower [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | base footprint depth in meters (0 uses style default) |
| `-dishes int` |  | number of primary dishes, phased panels, or gyroscopic emitter rings (0 uses style default, 1..6) |
| `-height height` |  | total tower height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for antenna azimuth and detail variation |
| `-style style` | `relay` | comm tower style: relay, tactical, or subspace |
| `-width width` |  | base footprint width in meters (0 uses style default) |

## kiln gen mesh compass

Generate procedural nautical, binnacle, lensatic, arcane, sundial, and chart compass prop GLBs.

```sh
kiln gen mesh compass [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | surface finish: brass, aged, olive, silver, or arcane (default: style finish) |
| `-heading degrees` |  | magnetic needle bearing degrees (0..360) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open fraction` | `1` | open fraction, 0 or 1: open hinged lid, hood shutter, gnomon, or astrolabe rings |
| `-scale scale` | `1` | uniform scale multiplier (0.01..100) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle prop variation |
| `-style style` | `pocket` | compass style: pocket, binnacle, lensatic, arcane, sundial, or chart |

## kiln gen mesh composter

Generate procedural farmyard compost bin, rotating drum tumbler, and three-bay composting station GLBs (cedar, tumbler, bay).

```sh
kiln gen mesh composter [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | overall composter depth in metres (0 uses style default) |
| `-height metres` |  | overall composter height in metres (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-open amount` | `0.45` | lid or hatch opening amount (0.0 closed to 1.0 fully open) |
| `-props` | `true` | include farmyard props (pitchfork, drip tray, sifter screen, and bucket) |
| `-seed seed` | `1` | deterministic PRNG seed for compost mound, straw, and leaf variation |
| `-style style` | `cedar` | composter style: cedar, tumbler, or bay |
| `-width metres` |  | overall composter width in metres (0 uses style default) |

## kiln gen mesh compressor

Generate a procedural garage, vertical, pancake, towable, rotary-screw, or twin-stack air compressor GLB.

```sh
kiln gen mesh compressor [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | tank/body finish color: red, yellow, blue, industrial, or rusted (empty uses style default) |
| `-gauges` | `true` | include twin pressure dial gauges and regulator manifold |
| `-hose` | `true` | include coiled pneumatic air hose and handheld blowgun |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale float` | `1` | overall uniform scale multiplier in \[0.25, 4.0\] |
| `-seed seed` | `1` | deterministic PRNG seed for subtle hose and detail variation |
| `-style style` | `garage` | compressor style: garage, vertical, pancake, towable, screw, or twinstack |

## kiln gen mesh confessional

Generate procedural cathedral confessional booth GLBs (gothic, baroque, abbey).

```sh
kiln gen mesh confessional [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall depth in meters (0 uses style default) |
| `-height height` |  | overall height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate the sanctuary status lamp above the center bay |
| `-o file` |  | output GLB file (required) |
| `-open fraction` | `0.25` | central priest-bay door opening fraction (0.0..1.0) |
| `-seed seed` | `1` | deterministic PRNG seed for drapery folds and detail variation |
| `-style style` | `gothic` | confessional booth style: gothic, baroque, or abbey |
| `-width width` |  | overall width in meters (0 uses style default) |

## kiln gen mesh console

Generate procedural control console GLBs (bridge, nuclear, studio, radar, retro).

```sh
kiln gen mesh console [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-buttons buttons` | `24` | number of backlit buttons, keys, or EQ buttons (0..96) |
| `-chassis-color color` |  | console chassis/desk color in #RRGGBB hex (defaults to style palette) |
| `-depth depth` | `0.9` | overall console depth in meters (> 0) |
| `-faders faders` | `8` | number of faders, throttle levers, switches, or faders (0..32) |
| `-height height` | `1.15` | overall console height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-led-a-color color` |  | primary emissive indicator/SCRAM color in #RRGGBB hex |
| `-led-b-color color` |  | secondary emissive indicator/status color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-screen-color color` |  | emissive display, CRT, or gauge backlight color in #RRGGBB hex |
| `-screens screens` | `2` | number of monitors, radar scopes, or dial/VU screens (0..6) |
| `-seed seed` | `1` | deterministic PRNG seed for control and indicator variation |
| `-segments segments` | `16` | radial curvature segments (8..64) |
| `-style style` | `bridge` | console style: bridge, nuclear, studio, radar, or retro |
| `-trim-color color` |  | brushed metal trim, bezel, and hardware color in #RRGGBB hex |
| `-width width` | `1.8` | overall console width in meters (> 0) |

## kiln gen mesh consoledesk

Generate procedural command-center console desk GLBs (bridge, bunker, security).

```sh
kiln gen mesh consoledesk [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.05` | overall console desk depth along Z in meters (> 0) |
| `-height height` | `1.38` | overall console desk height along Y in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive glowing telemetry screens, illuminated tactical buttons, and warning lamps |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle structural variation |
| `-style style` | `bridge` | console desk style: bridge, bunker, or security |
| `-width width` | `2.4` | overall console desk width along X in meters (> 0) |

## kiln gen mesh container

Generate procedural ISO shipping containers, walkthrough open-door cargo boxes, tanktainers, and sci-fi drop-freight pods.

```sh
kiln gen mesh container [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color #RRGGBB` | `#2c5d8f` | painted steel body sRGB #RRGGBB base color |
| `-door-angle angle` |  | rear double-door opening angle in degrees (0..160; default 110 for open, 0 otherwise) |
| `-height height` |  | container height in metres (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | container length in metres (0 uses style default) |
| `-o file` |  | output GLB file (required) |
| `-ribs ribs` | `16` | number of side corrugation or structural ribs per side (2..64) |
| `-seed seed` |  | deterministic seed for subtle procedural variation |
| `-style style` | `iso20` | container style: iso20, iso40, open, tank, or scifi |
| `-trim-color #RRGGBB` | `#8c9298` | metallic hardware and corner trim sRGB #RRGGBB base color |
| `-width width` |  | container width in metres (0 uses style default) |

## kiln gen mesh containership

Generate procedural container freighter, coastal feeder, and bulk carrier ship GLBs (panamax, feeder, bulk).

```sh
kiln gen mesh containership [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `180` | overall ship length depth in meters (> 0) |
| `-height height` | `42` | overall vessel height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | enable glowing bridge windows, deck floodlights, and navigation lights |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for container color and stack variation |
| `-stacks tiers` | `3` | ISO container stack height tiers (0..5) |
| `-style style` | `panamax` | freighter style: panamax, feeder, or bulk |
| `-width width` | `32` | hull beam width in meters (> 0) |

## kiln gen mesh controlpanel

Generate procedural wall-mounted industrial switchgear, sci-fi starship door-lock terminal, and nuclear analog meter control panel GLBs.

```sh
kiln gen mesh controlpanel [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | target overall depth in meters (0 uses style default; 0.06..1.00) |
| `-height height` |  | target overall height in meters (0 uses style default; 0.25..2.80) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive display screen, status LEDs, and indicator lamps |
| `-material material` | `steel` | enclosure material preset: steel, enamel, titanium, weathered, or hazard |
| `-o file` |  | output GLB file (required) |
| `-open-angle angle` |  | hinged service cover door opening angle in degrees (0..135) |
| `-seed seed` | `1` | deterministic PRNG seed for dial readings, switch angles, and indicator variation |
| `-style style` | `industrial` | panel style: industrial, scifi, or nuclear |
| `-width width` |  | target overall width in meters (0 uses style default; 0.20..2.50) |

## kiln gen mesh conveyor

Generate procedural industrial conveyor belt GLBs (straight, curve, incline, mining, scanner, scifi).

```sh
kiln gen mesh conveyor [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color palette` | `industrial` | finish palette: industrial, yellow, blue, rusted, or scifi |
| `-crates crates` | `2` | number of cargo crates riding on the belt (0..5) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `4` | conveyor length in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-rails` | `true` | include side guide rails |
| `-scale scale` | `1` | uniform overall scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for cargo and detail placement |
| `-style style` | `straight` | conveyor style: straight, curve, incline, mining, scanner, or scifi |
| `-width width` | `1` | belt width in meters (> 0) |

## kiln gen mesh conveyorsort

Generate procedural warehouse parcel sorting conveyor junction GLBs (diverter, incline, curve).

```sh
kiln gen mesh conveyorsort [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` |  | conveyor deck height above floor in metres (0 uses style default; 0.45..1.8) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | conveyor bed run length or curve span in metres (0 uses style default; 1.6..10.0) |
| `-lit` | `true` | enable glowing laser barcode scanner beam and Andon stack-light tower |
| `-material material` | `industrial` | frame material preset: industrial, galvanized, safety-yellow, stainless, or weathered |
| `-o file` |  | output GLB file (required) |
| `-parcels parcels` | `3` | number of cardboard shipping parcels on the belt (0..5) |
| `-seed seed` | `1` | deterministic PRNG seed for parcel placement and detail variation |
| `-style style` | `diverter` | conveyor junction style: diverter, incline, or curve |
| `-width width` |  | conveyor bed width in metres (0 uses style default; 0.45..2.0) |

## kiln gen mesh cooler

Generate procedural insulated ice-chest cooler prop GLBs (classic, rotomolded, vintage, jug, wheeled, cryo).

```sh
kiln gen mesh cooler [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | shell color override: red, blue, tan, orange, mint, or white (empty uses style default) |
| `-drinks int` | `4` | number of beverage cans or bottles nestled in ice (0..10) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | open fraction, 0 or 1: open lid to reveal interior ice bed and drinks |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for ice and drink placement |
| `-style style` | `classic` | cooler style: classic, rotomolded, vintage, jug, wheeled, or cryo |

## kiln gen mesh corral

Generate a procedural Old West split-rail horse corral, rodeo chute-gate arena pen, or medieval livestock paddock GLB.

```sh
kiln gen mesh corral [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` | `6` | enclosure depth along Z in metres (> 0) |
| `-height metres` | `1.5` | fence rail height in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open factor` |  | gate swing opening factor in \[0, 1\] (0 = closed, 1 = fully open) |
| `-seed seed` | `1` | deterministic PRNG seed for timber, hay, and hurdle variation |
| `-style style` | `western` | corral style: western, rodeo, or medieval |
| `-width metres` | `8` | enclosure width along X in metres (> 0) |

## kiln gen mesh cottoncandy

Generate procedural carnival cotton-candy cart, fairground candy-floss stall, and tabletop spun-sugar machine GLBs.

```sh
kiln gen mesh cottoncandy [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-canopy` | `true` | include pastel-striped canopy awning or marquee roof overhang |
| `-cones cones` | `6` | number of display cotton-candy cones or hanging bags (0..12) |
| `-depth depth` |  | target overall depth in meters (0 uses style default) |
| `-height height` |  | target overall height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable warm emissive marquee bulbs and power indicator lights |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for spun-sugar fluff variation |
| `-style style` | `cart` | cotton-candy style: cart, stall, or tabletop |
| `-width width` |  | target overall width in meters (0 uses style default) |

## kiln gen mesh courthouse

Generate procedural civic courthouse and courtroom diorama GLBs (classical, colonial, artdeco, victorian, courtroom).

```sh
kiln gen mesh courthouse [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clock-color color` |  | gilded clock face, bronze door, or brass railing color in #RRGGBB hex (empty uses style default) |
| `-columns columns` | `6` | portico columns or facade bays count (2..12) |
| `-glass-color color` |  | tinted arched window or interior lamp color in #RRGGBB hex (empty uses style default) |
| `-height height` | `10.5` | main building wall height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `24` | footprint length along X in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-roof-color color` |  | copper dome, slate roof, or floor/ceiling color in #RRGGBB hex (empty uses style default) |
| `-seed seed` | `1` | deterministic PRNG seed for clock hands and detail variation |
| `-segments segments` | `16` | radial segments for columns, domes, arches, and turrets (8..48) |
| `-steps steps` | `7` | grand entrance staircase steps (1..16) |
| `-stone-color color` |  | primary stone, brick, or mahogany color in #RRGGBB hex (empty uses style default) |
| `-style style` | `classical` | courthouse style: classical, colonial, artdeco, victorian, or courtroom |
| `-tower-height height` | `11` | clock tower or belfry height above roof in meters (>= 0) |
| `-trim-color color` |  | quoins, columns, cornice, or wood trim color in #RRGGBB hex (empty uses style default) |
| `-width width` | `16` | footprint width along Z in meters (> 0) |

## kiln gen mesh crabtrap

Generate procedural harbor fishing trap prop GLBs (lobster, kingcrab, creel).

```sh
kiln gen mesh crabtrap [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-buoy` | `true` | include painted marker buoy or inflatable fender resting on the trap |
| `-depth metres` |  | trap depth along Z in metres (0 uses style default) |
| `-height metres` |  | trap body height along Y in metres (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-rope` | `true` | include coiled hemp haul line and bridle harness |
| `-seed seed` | `1` | deterministic PRNG seed for slat, rope, and ballast variation |
| `-style style` | `lobster` | trap style: lobster, kingcrab, or creel |
| `-width metres` |  | trap width along X in metres (0 uses style default) |

## kiln gen mesh craftstation

Generate procedural RPG blacksmith crafting station GLBs (quench, grindstone, weaponrack, tanning, alchemy).

```sh
kiln gen mesh craftstation [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | style accent color in #RRGGBB hex (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metal-color color` |  | forged hardware base color in #RRGGBB hex (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | overall size scale multiplier (0.5..2.0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle geometry and placement variation |
| `-stocked` | `true` | populate station with props (blades, glowing flasks, resting tongs/ingots, tools) |
| `-style style` | `quench` | station style: quench, grindstone, weaponrack, tanning, or alchemy (kiln gen mesh grindstone builds full sharpening wheels) |
| `-wood-color color` |  | timber base color in #RRGGBB hex (empty uses style default) |

## kiln gen mesh crane

Generate procedural structural cranes (tower, harbor, gantry, jib, derrick) with multi-material PBR and slewable hoist.

```sh
kiln gen mesh crane [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color #RRGGBB` |  | accent/counterweight material sRGB #RRGGBB base color (empty = style default) |
| `-frame-color #RRGGBB` |  | primary frame material sRGB #RRGGBB base color (empty = style default) |
| `-height height` |  | mast height in metres (0 = style default: 12.0 tower, 5.5 harbor/gantry/derrick, 3.5 jib) |
| `-hook-drop drop` | `2.5` | hanging hoist cable drop in metres (>= 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-reach reach` |  | boom/jib horizontal reach in metres (0 = style default: 10.0 tower, 4.0 harbor, 6.0 gantry, 3.5 jib, 6.5 derrick) |
| `-seed seed` |  | deterministic variation seed |
| `-style style` | `tower` | crane style: tower, harbor, gantry, jib, or derrick |
| `-yaw degrees` |  | upper jib/spreader slew rotation degrees around +Y |

## kiln gen mesh cranetower

Generate procedural construction and shipyard tower crane GLBs (hammerhead, luffing, gantry, skyscraper, rail-gantry).

```sh
kiln gen mesh cranetower [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | with -style skyscraper or rail-gantry, overall depth in metres along Z (0 uses the style default; 1..200) |
| `-height height` |  | mast or portal height in meters (0 uses style default; 12..120) |
| `-jib length` |  | main jib or boom length in meters (0 uses style default; 12..100) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing red aviation obstruction lights and cab floodlights |
| `-material preset` | `yellow` | paint preset: yellow, red, blue, orange, or weathered |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for structural micro-detail |
| `-style style` | `hammerhead` | tower crane style: hammerhead, luffing, or gantry, or skyscraper or rail-gantry for the skyscraper lattice tower crane and shipyard rail gantry crane, which take -depth, take -width, -depth and -height in 1..200, default to a 20 degree -yaw and reject -jib, -trolley and -material |
| `-trolley fraction` | `0.55` | trolley position fraction along jib in \[0.0, 1.0\] |
| `-width width` |  | mast section or gantry rail span width in meters (0 uses style default; 1.2..48) |
| `-yaw angle` |  | jib slew rotation angle in degrees (-180..180) |

## kiln gen mesh cranetruck

Generate procedural mobile hydraulic crane truck, utility bucket cherry-picker truck, and heavy wrecker tow crane GLBs (mobile, utility, wrecker), and all-terrain telescopic boom crane GLBs (all-terrain).

```sh
kiln gen mesh cranetruck [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall truck depth (length) in meters (0 uses style default) |
| `-elev angle` | `38` | boom elevation angle in degrees (10..75) |
| `-height height` |  | overall cab/chassis reference height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing headlights and amber warning beacons |
| `-o file` |  | output GLB file (required) |
| `-outriggers` | `true` | extend stabilizing outrigger legs and ground pads |
| `-seed seed` | `1` | deterministic PRNG seed for panel and wheel micro-detail |
| `-style style` | `mobile` | crane truck style: mobile, utility, or wrecker, or all-terrain for the all-terrain telescopic boom crane, which defaults to a 20 degree -yaw, takes -width, -depth and -height in 1..200 and rejects -elev and -outriggers |
| `-width width` |  | overall chassis width in meters (0 uses style default) |
| `-yaw angle` |  | turret slewing angle in degrees (-180..180) |

## kiln gen mesh craps

Generate procedural casino & speakeasy craps dice table GLBs with chip rails, bumper walls, and dice props (vegas, speakeasy, brass).

```sh
kiln gen mesh craps [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.5` | overall craps table depth in meters (> 0) |
| `-height height` | `1.06` | overall craps table rail height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-props` | `true` | include red casino dice, stickman curved rattan dice-hook, ON/OFF puck, and stacked player rail chips |
| `-seed seed` | `1` | deterministic PRNG seed for dice placement and chip stacks |
| `-style style` | `vegas` | craps table style: vegas, speakeasy, or brass |
| `-width width` | `3.6` | overall craps table width (length) in meters (> 0) |

## kiln gen mesh crate

Generate procedural storage and loot prop GLBs (crate, barrel, chest, pallet, scifi).

```sh
kiln gen mesh crate [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` |  | optional primary body color override in #RRGGBB hex |
| `-depth depth` | `1` | prop depth in meters (> 0) |
| `-height height` | `1` | prop height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-style style` | `crate` | prop style: crate, barrel, chest, pallet, or scifi; kiln gen mesh barrel and kiln gen mesh chest are the full versions of barrel and chest |
| `-trim-color color` |  | optional trim or metal band color override in #RRGGBB hex |
| `-width width` | `1` | prop width in meters (> 0) |

## kiln gen mesh crater

Generate procedural impact crater and caldera terrain-feature GLBs (lunar, meteor, bomb, caldera, alien).

```sh
kiln gen mesh crater [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | ejecta boulder/meteorite/crystal color in #RRGGBB hex (empty = style default) |
| `-central-peak factor` | `0.35` | central rebound peak factor in \[0, 1\] |
| `-depth depth` | `1.2` | crater basin depth in meters (> 0) |
| `-ejecta boulders` | `18` | number of scattered ejecta boulders or shards (0..200) |
| `-floor-color color` |  | crater floor/puddle/glow color in #RRGGBB hex (empty = style default) |
| `-ground-color color` |  | outer terrain/regolith color in #RRGGBB hex (empty = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-noise roughness` | `0.25` | procedural terrain roughness amplitude in \[0, 1\] |
| `-o file` |  | output GLB file (required) |
| `-radius radius` | `4` | crater rim radius in meters (> 0) |
| `-rim-color color` |  | fractured inner rock/rim color in #RRGGBB hex (empty = style default) |
| `-rim-height height` | `0.55` | raised rim height in meters (>= 0) |
| `-rings rings` | `24` | radial terrain rings (8..96) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-segments segments` | `48` | angular terrain segments (12..128) |
| `-style style` | `lunar` | crater style: lunar, meteor, bomb, caldera, or alien |

## kiln gen mesh creature

Generate procedural stylized game monsters and creature base meshes.

```sh
kiln gen mesh creature [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-palette palette` | `forest` | elemental color palette: forest, fire, ice, shadow, poison, arcane, or bone |
| `-scale factor` | `1` | uniform scale factor applied to the creature |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-spikiness level` | `0.4` | spikiness level in \[0, 1\] controlling horns, dorsal spikes, and armored plates |
| `-type archetype` | `quadruped` | creature archetype: quadruped, spider, slime, golem, wyvern, mimic, skeleton-minion, or floating-eye |

## kiln gen mesh crossbow

Generate procedural medieval arbalest, repeating chu-ko-nu, tactical compound, pistol, gothic, and mounted crossbow GLBs.

```sh
kiln gen mesh crossbow [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bolt` | `true` | include a loaded bolt on the flight rail |
| `-drawn` |  | draw the bowstring back to the latch (false = braced rest pose) |
| `-finish finish` |  | material finish: medieval, tactical, gothic, or hunter (default: style-matched) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform world scale multiplier (> 0) |
| `-scope` |  | mount an optical scope or aperture sight on the upper rail |
| `-seed seed` | `42` | deterministic PRNG seed for subtle prop variation |
| `-style style` | `arbalest` | crossbow style: arbalest, repeating, tactical, pistol, gothic, or mounted |

## kiln gen mesh crusher

Generate procedural quarry jaw-crusher, scrapyard shredder, trommel screen, stamp mill, mobile crusher, and sci-fi ore-refiner GLBs.

```sh
kiln gen mesh crusher [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-catwalk` | `true` | include steel operator service platform and guardrail |
| `-color palette` |  | finish palette: yellow, blue, rusted, industrial, or scifi (default: style palette) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-ore` | `true` | include crushed rock and ore chunks in hopper and chute |
| `-scale multiplier` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for rock and detail variation |
| `-style style` | `jaw` | crusher style: jaw, shredder, trommel, stamp, mobile, or scifi |

## kiln gen mesh cryopod

Generate procedural sci-fi cryopod, stasis tube, hypersleep chamber, medtank, specimen vat, and drop-pod cryo-capsule GLBs.

```sh
kiln gen mesh cryopod [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` | `#f0a824` | warning trim and console accent color in #RRGGBB hex |
| `-chassis-color color` | `#4a5562` | armored alloy shell color in #RRGGBB hex |
| `-fluid-color color` | `#2be4ff` | emissive cryo-fluid and interior glow color in #RRGGBB hex |
| `-glass-color color` | `#8cd4e8` | tinted glass canopy color in #RRGGBB hex |
| `-height height` | `2.35` | overall prop height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `2.2` | horizontal chamber length in meters (> 0, used by hypersleep) |
| `-o file` |  | output GLB file (required) |
| `-open factor` |  | canopy or hatch opening factor in \[0, 1\] |
| `-pipe-count int` | `4` | number of coolant hoses, neural cables, or thruster vents (0..12) |
| `-radius radius` | `0.55` | chamber radius / half-width in meters (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for bubbles, hoses, and bio-core variation |
| `-segments segments` | `24` | radial subdivision segments (8..64) |
| `-style style` | `stasis` | cryopod style: stasis, hypersleep, medtank, specimen, or capsule |

## kiln gen mesh cryopodrack

Generate procedural multi-bay sci-fi cryo-storage rack and colony sleeper wall bank GLBs (wallbank, carousel, colony).

```sh
kiln gen mesh cryopodrack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bays bays` | `4` | number of cryo-pod bays (2..6), or stacked berth tiers (1..3, default 2) with -style hibernation-rack |
| `-depth depth` | `2.4` | overall rack depth in meters (1.0..8.0; with -style hibernation-rack >= 0, 0 or unset uses its default) |
| `-height height` | `2.8` | overall rack height in meters (1.4..8.0; with -style hibernation-rack >= 0, 0 or unset uses its default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing biometric status strips and cryo-chamber frost lights |
| `-material preset` | `starship` | material preset: starship, industrial, colony, or derelict |
| `-o file` |  | output GLB file (required) |
| `-open fraction` | `0.35` | cryo-drawer pod extension or canopy opening fraction in \[0.0, 1.0\]; 0 or 1, default 0, with -style hibernation-rack |
| `-seed seed` | `1` | deterministic PRNG seed for active bay selection, gauge needles, and conduit variation |
| `-style style` | `wallbank` | cryo-rack style: wallbank, carousel, colony, or hibernation-rack, the stacked colony hibernation rack of cryo tubes |
| `-width width` | `3.6` | overall rack width in meters (1.4..12.0; with -style hibernation-rack >= 0, 0 or unset uses its default) |

## kiln gen mesh cryotube

Generate procedural sci-fi cryosleep tube and laboratory specimen cryo-chamber GLBs.

```sh
kiln gen mesh cryotube [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional overall depth along Z in metres (0 uses style default) |
| `-height metres` |  | optional overall height along Y in metres (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive ice-blue displays, status LEDs, and bioluminescent core glow |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | open fraction, 0 or 1: open canopy lid, extend a cryo-drawer, or raise the specimen flange |
| `-seed seed` | `1` | deterministic PRNG seed for subtle valve and berth detail variation |
| `-style style` | `sleeper` | cryotube style: sleeper or specimen; kiln gen mesh cryopodrack -style hibernation-rack makes the stacked hibernation rack |
| `-width metres` |  | optional overall width along X in metres (0 uses style default) |

## kiln gen mesh crypt

Generate procedural vaulted stone crypt, royal tomb, ossuary, pharaoh burial chamber, and barrow GLBs.

```sh
kiln gen mesh crypt [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-candles` | `true` | include emissive candle clusters, soul-flame braziers, or mist orbs |
| `-glow-color color` |  | emissive flame, soul-fire, or mist color in #RRGGBB hex (default: style palette) |
| `-gold-color color` |  | gilded ornament, urn, and trim color in #RRGGBB hex (default: style palette) |
| `-height height` | `4.6` | chamber height along Y in meters (1.5..40) |
| `-iron-color color` |  | wrought-iron gate, brazier, and chain color in #RRGGBB hex (default: style palette) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `9` | chamber length along Z in meters (1.5..40) |
| `-niches niches` | `3` | burial wall niches per side (0..8) |
| `-o file` |  | output GLB file (required) |
| `-sarcophagus` | `true` | include central sarcophagus, knight tomb, or altar centerpiece |
| `-seed seed` | `1` | deterministic PRNG seed for masonry and prop variation |
| `-segments segments` | `16` | arch and column radial segments (6..48) |
| `-stone-color color` |  | primary stone vault and wall color in #RRGGBB hex (default: style palette) |
| `-style style` | `catacomb` | crypt style: catacomb, royal, ossuary, pharaoh, or barrow |
| `-trim-color color` |  | carved marble, sandstone, and sarcophagus color in #RRGGBB hex (default: style palette) |
| `-width width` | `6` | chamber width along X in meters (1.5..40) |

## kiln gen mesh cryptgate

Generate a procedural Gothic cemetery wrought-iron crypt gate, catacomb mausoleum door, or Victorian estate gate GLB.

```sh
kiln gen mesh cryptgate [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` | `1.6` | gate structure depth in metres (> 0) |
| `-height metres` | `4.6` | overall gate height in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open factor` |  | twin gate leaf opening factor in \[0, 1\] (0 = closed, 1 = swung open) |
| `-seed seed` | `1` | deterministic weathering and detail seed |
| `-style style` | `cemetery` | crypt gate style: cemetery, mausoleum, or iron |
| `-width metres` | `4.8` | overall gate span in metres (> 0) |

## kiln gen mesh crystal

Generate procedural cave crystal clusters, mana spires, geodes, ore nodes and floating arcane shards.

```sh
kiln gen mesh crystal [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base` | `true` | generate faceted bedrock or boulder base submesh |
| `-base-color #RRGGBB` | `#3b3e47` | rock base #RRGGBB sRGB hex color |
| `-crystal-color #RRGGBB` | `#4fd4ff` | crystal #RRGGBB sRGB hex color |
| `-height metres` | `1.4` | overall height in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | add emissive glow to the crystal material |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic RNG seed for shard angles, heights and rock facets |
| `-shards prisms` | `7` | number of crystal prisms or ore nuggets (1..24) |
| `-sides sides` | `6` | prism cross-section sides (4..8) |
| `-style style` | `cluster` | crystal style: cluster, spire, geode, ore or floating |

## kiln gen mesh crystalball

Generate procedural fortune-teller crystal ball, wizard pedestal, arcane conduit, and tarot centerpiece GLBs.

```sh
kiln gen mesh crystalball [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` | `violet` | arcane glow and crystal tint color: violet, cyan, emerald, amber, or crimson |
| `-finish finish` |  | stand material finish: brass, silver, iron, gold, or stone (default: style finish) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive inner swirling arcane core and rune accents |
| `-o file` |  | output GLB file (required) |
| `-rings` |  | include floating concentric brass astrolabe rings (enabled by default for pedestal) |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for nebula swirls, card scatter, and wax drips |
| `-style style` | `oracle` | crystal ball style: oracle, pedestal, fortune, gothic, conduit, or tripod |

## kiln gen mesh crystallamp

Generate procedural fantasy crystal lamp GLBs (elven streetlamp, dwarven sconce pillar, wizard's desk lantern).

```sh
kiln gen mesh crystallamp [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional overall depth in metres (0 uses style default) |
| `-height metres` |  | optional overall height in metres (0 uses style default: 3.4m elven, 1.55m dwarven, 0.48m lantern) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate the crystal core with emissive glow |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for crystal facet and ornament variation |
| `-style style` | `elven` | crystal lamp style: elven, dwarven, or lantern |
| `-width metres` |  | optional overall width in metres (0 uses style default) |

## kiln gen mesh cubicle

Generate procedural modular corporate office cubicle workstation GLBs (standard, quad, retro, modern, callcenter, security).

```sh
kiln gen mesh cubicle [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chair` | `true` | include ergonomic rolling office chair |
| `-color color` | `gray` | acoustic fabric partition color: gray, blue, beige, charcoal, or green |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive computer screens, task lights, and badge readers |
| `-monitors monitors` | `2` | number of computer monitors per workstation (1..3) |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for prop, binder, and sticky note variation |
| `-style style` | `standard` | cubicle style: standard, quad, retro, modern, callcenter, or security |

## kiln gen mesh curtain

Generate pleated drapes, tieback velvet curtains, theater stage curtains, Venetian blinds, and sheer curtains.

```sh
kiln gen mesh curtain [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cloth-color color` | `#8b2332` | cloth or slat material color in #RRGGBB hex |
| `-folds pleats` | `7` | vertical cloth pleats per panel (3..16) |
| `-height height` | `2.4` | curtain drop height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open fraction` | `0.35` | curtain parting or slat tilt fraction in \[0, 1\] |
| `-rod` | `true` | include top curtain rod, wall brackets, and finial endcaps |
| `-rod-color color` | `#3b342d` | rod and hardware material color in #RRGGBB hex |
| `-seed seed` | `42` | deterministic seed for organic pleat variation |
| `-style style` | `drapes` | curtain style: drapes, tieback, stage, blinds, or sheer |
| `-trim-color color` | `#d4af37` | finial, tieback, and trim material color in #RRGGBB hex |
| `-width width` | `2` | window opening width in meters (> 0) |
| `-wind strength` | `0.25` | outward cloth breeze billow strength in \[0, 1\] |

## kiln gen mesh cyberbike

Generate procedural cyberpunk neon street superbike, hubless lightcycle, and armored nomad hoverbike GLBs.

```sh
kiln gen mesh cyberbike [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth length` |  | overall vehicle length in meters (0 uses style default; else in \[1.2, 6.0\]) |
| `-height height` |  | overall vehicle height in meters (0 uses style default; else in \[0.6, 3.0\]) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-kickstand` | `true` | include side kickstand (street/lightcycle) or landing skids (hover) |
| `-lit` | `true` | illuminate neon rim rings, chassis light strips, headlights, and thrusters |
| `-neon theme` |  | neon accent theme: cyan, magenta, red, amber, or lime (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for panel bolts, vents, and trim variation |
| `-style style` | `street` | cyberbike style: street, lightcycle, or hover |
| `-width width` |  | overall vehicle width in meters (0 uses style default; else in \[0.4, 3.0\]) |

## kiln gen mesh cyberdesk

Generate procedural cyberpunk hacker desk, security surveillance console, and netrunner holo-workstation GLBs.

```sh
kiln gen mesh cyberdesk [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent color` |  | primary emissive accent color in #RRGGBB hex (empty uses style default) |
| `-cables` | `true` | include braided power/data cables and conduit bundles |
| `-depth depth` | `0.85` | overall desk depth in meters (0.5..2.0) |
| `-height height` | `0.76` | desktop surface height in meters (0.60..1.20) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include RGB underglow strips and emissive accents |
| `-monitors monitors` |  | number of display monitors or holo-panes (0 uses style default, max 8) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for screen tilt, cable routing, and prop variation |
| `-style style` | `hacker` | workstation style: hacker, security, or netrunner |
| `-width width` | `1.8` | overall desk width in meters (1.0..4.0) |

## kiln gen mesh dagger

Generate procedural RPG/stealth dagger, stiletto, kris, kukri, kunai, and ritual athame GLBs.

```sh
kiln gen mesh dagger [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-count int` | `1` | number of daggers in a fanned set (1..3, suited for kunai) |
| `-finish finish` | `steel` | material finish: steel, obsidian, silver, gilded, or arcane |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle silhouette and rune variation |
| `-sheath` |  | include a fitted leather and metal scabbard beside the blade |
| `-stand` |  | include a tabletop dagger display stand |
| `-style style` | `rondel` | dagger style: rondel, stiletto, kris, kukri, kunai, or ritual |

## kiln gen mesh dais

Generate procedural ceremonial throne, arcane ritual, and sci-fi command dais GLBs (royal, arcane, scifi).

```sh
kiln gen mesh dais [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `6` | overall dais depth in meters (> 0) |
| `-height height` | `1.8` | overall dais height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate corner braziers, arcane floor runes, or sci-fi holo-ring strips |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle architectural variation |
| `-steps tiers` | `3` | number of platform step tiers (2..5) |
| `-style style` | `royal` | dais style: royal, arcane, or scifi |
| `-width width` | `6` | overall dais width in meters (> 0) |

## kiln gen mesh dam

Generate procedural hydroelectric arch, gravity spillway, stone weir, timber crib, and sci-fi hydro-barrier dam GLBs.

```sh
kiln gen mesh dam [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-concrete-color color` |  | dam wall concrete/stone/timber color in #RRGGBB hex (default depends on style) |
| `-curvature ratio` | `0.32` | horizontal arch bow ratio (0..1) |
| `-foam-color color` |  | aerated foam or sci-fi emissive accent color in #RRGGBB hex (default depends on style) |
| `-height height` | `22` | dam wall height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-segments segments` | `24` | span/curve tessellation segments (8..64) |
| `-spillways bays` | `3` | number of spillway chutes or sluice bays (1..12) |
| `-steel-color color` |  | sluice gate, railing, and hardware color in #RRGGBB hex (default depends on style) |
| `-style style` | `arch` | dam style: arch, gravity, weir, timber, or scifi |
| `-thickness thickness` | `6` | dam crest/wall thickness in meters (> 0) |
| `-water-color color` |  | reservoir and spillway water color in #RRGGBB hex (default depends on style) |
| `-water-level level` | `0.78` | normalized reservoir level relative to dam height (0.10..0.98) |
| `-width width` | `48` | dam span width in meters (> 0) |

## kiln gen mesh dartboard

Generate procedural pub dartboard cabinet, tournament bristle board, electronic arcade dart machine, and stuck darts GLBs.

```sh
kiln gen mesh dartboard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-darts darts` | `3` | number of darts embedded in the board (0..9) |
| `-doors angle` | `125` | cabinet door open angle in degrees (0..170) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform model scale factor (0.1..20.0) |
| `-seed seed` | `1` | deterministic PRNG seed for dart placement and surface variation |
| `-style style` | `cabinet` | dartboard style: cabinet, tournament, electronic, pubwall, target, or stand |
| `-surround` | `true` | include foam catch ring and LED halo surround |
| `-wood wood` | `oak` | cabinet and frame wood finish: oak, walnut, mahogany, or painted |

## kiln gen mesh darttrap

Generate procedural dungeon wall dart, arrow-slit volley, and mechanical sawblade trap GLBs (temple, arrow, saw).

```sh
kiln gen mesh darttrap [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-armed` | `true` | include protruding poison darts, loaded steel bolts, or extended spinning sawblade |
| `-depth depth` | `1.2` | overall trap depth including floor trigger or blade track in meters (0.4..5.0) |
| `-height height` | `2` | wall block height in meters (0.8..6.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate glowing poison tips and warning/runic indicator accents |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for masonry relief and dart stagger variation |
| `-style style` | `temple` | trap style: temple, arrow, or saw |
| `-trigger` | `true` | include floor pressure plate, tripwire assembly, or extended blade floor track |
| `-width width` | `1.6` | wall trap width in meters (0.6..6.0) |

## kiln gen mesh datadisk

Generate procedural sci-fi optical data disk, cyberpunk datapad, and encrypted holocron storage GLBs.

```sh
kiln gen mesh datadisk [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth meters` |  | target depth in meters (0 uses style default) |
| `-dock` | `true` | include reader dock, charging cradle, or pedestal dock |
| `-glow color` | `cyan` | emissive data color: cyan, amber, violet, emerald, or crimson |
| `-height meters` |  | target height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for circuit, LED, and sector variation |
| `-style style` | `disk` | data storage style: disk, datapad, or holocron |
| `-width meters` |  | target width in meters (0 uses style default) |

## kiln gen mesh deliveryvan

Generate procedural commercial delivery van GLBs (courier, box, camper).

```sh
kiln gen mesh deliveryvan [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth meters` |  | optional target depth along Z in meters (0 uses style default) |
| `-height meters` |  | optional target height along Y in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing LED headlights, taillights, and roof clearance marker lights |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | open fraction, 0 or 1: open rear barn doors, sliding side door, awning, or hydraulic liftgate to expose cargo |
| `-seed seed` | `1` | deterministic PRNG seed for parcel stack layout and wheel tread phase |
| `-style style` | `courier` | delivery van style: courier (high-roof parcel van), box (cutaway freight box), or camper (overland conversion) |
| `-width meters` |  | optional target width along X in meters (0 uses style default) |

## kiln gen mesh desk

Generate procedural executive, scholar, school, computer, and sci-fi console desk GLBs.

```sh
kiln gen mesh desk [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | leather blotter, tray, or emissive screen color in #RRGGBB hex (empty uses style default) |
| `-body-color color` |  | desk body wood/alloy color in #RRGGBB hex (empty uses style default) |
| `-depth depth` | `0.78` | overall desk depth in meters (0.4..2.0) |
| `-drawers` | `true` | include side drawer pedestals or under-desk drawers with metallic pulls |
| `-height height` | `0.76` | overall desktop height in meters (0.45..1.3) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-monitors` |  | include glowing display screens (defaults to true for computer and console unless set) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle prop variation |
| `-style style` | `executive` | desk style: executive, scholar, school, computer, or console |
| `-trim-color color` |  | frame/leg/pull metallic color in #RRGGBB hex (empty uses style default) |
| `-width width` | `1.5` | overall desk width in meters (0.6..4.0) |

## kiln gen mesh deskoffice

Generate procedural executive mahogany, modern standing dual-monitor, and retro noir detective office desk GLBs.

```sh
kiln gen mesh deskoffice [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clutter` | `true` | include desktop clutter props (books, folders, phone, mug, keyboard/mouse) |
| `-depth depth` |  | desk depth in meters (0 uses style default) |
| `-drawers drawers` | `3` | pedestal drawers per side for executive/detective (1..4) |
| `-height height` |  | desk surface height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lamp` | `true` | include banker or desk lamp (defaults to false for standing) |
| `-material preset` |  | material preset: mahogany, walnut, oak, modern-white, or noir-steel (default depends on style) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle prop placement variation |
| `-style style` | `executive` | desk style: executive, standing, or detective |
| `-width width` |  | desk width in meters (0 uses style default) |

## kiln gen mesh destroyer

Generate procedural stealth guided-missile destroyer, WWII twin-funnel fleet destroyer, and sci-fi railgun corvette GLBs.

```sh
kiln gen mesh destroyer [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `84` | overall hull length depth along Z in meters (20..240) |
| `-height height` | `20` | overall warship height from keel to mast top in meters (6..60) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing bridge windows, mast navigation lights, and deck floodlights |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for radar orientation and deck detail variation |
| `-style style` | `stealth` | destroyer style: stealth, ww2, corvette |
| `-turret angle` |  | main bow turret yaw angle in degrees (-60..60) |
| `-width width` | `14` | overall hull beam width in meters (4..40) |

## kiln gen mesh dhowsail

Generate procedural Arabian Gulf and Indian Ocean lateen dhow sailboat GLBs (sambuk, jalboot, baghlah).

```sh
kiln gen mesh dhowsail [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth meters` | `13.5` | hull length along Z in meters (5.0..45.0) |
| `-height meters` | `11.5` | overall rig height in meters (3.5..35.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive glow on the brass stern cabin lantern |
| `-o file` |  | output GLB file (required) |
| `-sail factor` | `0.8` | lateen sail deploy and billow factor (0.0..1.0) |
| `-seed seed` | `1` | deterministic PRNG seed for cargo and rigging variation |
| `-style style` | `sambuk` | dhow style: sambuk, jalboot, baghlah |
| `-width meters` | `4.2` | hull beam width in meters (1.5..14.0) |

## kiln gen mesh dice

Generate procedural tabletop RPG polyhedral dice sets, casino craps dice with shaker cup, and tavern bone dice GLBs.

```sh
kiln gen mesh dice [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | target overall depth in meters (0 = style default) |
| `-height height` |  | target overall height in meters (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for dice orientation and scatter |
| `-segments segments` | `24` | radial segments for cups, chips, coins, and pips (8..48) |
| `-style style` | `rpg` | dice set style: rpg, casino, or tavern |
| `-tray` | `true` | include tray, shaker cup, chips, or tavern cup and coins |
| `-width width` |  | target overall width in meters (0 = style default) |

## kiln gen mesh dinerbooth

Generate procedural retro diner, curved lounge, cafe, fast-food, noir, and cyber booth setpiece GLBs.

```sh
kiln gen mesh dinerbooth [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | upholstery color override: red, teal, burgundy, tan, black, or cyber (empty = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lamp` | `true` | include warm tabletop, wall, or neon booth lamp |
| `-o file` |  | output GLB file (required) |
| `-props` | `true` | populate tabletop with napkin dispenser, condiments, mugs, or wallbox |
| `-scale factor` | `1` | uniform scale factor (0.05..50) |
| `-seed seed` | `1` | deterministic PRNG seed for tabletop prop placement variation |
| `-style style` | `retro` | booth style: retro, curved, cafe, fastfood, noir, or cyber |

## kiln gen mesh diningchair

Generate procedural dining chair GLBs (carved medieval oak banquet chair, steam-bent Parisian bistro chair, and Scandinavian walnut wishbone chair).

```sh
kiln gen mesh diningchair [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cushion` | `true` | include tied or upholstered seat pad cushion |
| `-depth depth` | `0.52` | chair seat reference depth in meters (> 0) |
| `-height height` | `0.94` | overall chair height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle organic variation |
| `-style style` | `medieval` | chair style: medieval, bistro, or modern |
| `-width width` | `0.5` | chair seat reference width in meters (> 0) |

## kiln gen mesh diningtable

Generate procedural medieval trestle, Victorian mahogany, and rustic tavern dining table GLBs (medieval, victorian, tavern).

```sh
kiln gen mesh diningtable [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | tabletop depth in meters (0 uses style default) |
| `-height height` |  | tabletop height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing emissive candle flames on centerpiece candelabra |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle plank and prop variation |
| `-settings` | `true` | include table place settings, plates, goblets/tankards, platters, and centerpiece candelabra |
| `-style style` | `medieval` | dining table style: medieval, victorian, or tavern |
| `-width width` |  | tabletop width in meters (0 uses style default) |

## kiln gen mesh displaycase

Generate procedural museum, jewelry, trophy, bakery, broken heist, and sci-fi display case GLBs.

```sh
kiln gen mesh displaycase [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-artifact artifact` |  | optional exhibit artifact override: diamond, crown, vase, trophies, or pastries |
| `-finish finish` |  | optional pedestal/frame finish override: marble, walnut, brass, steel, or scifi |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include interior spotlight, LED strip, alarm laser, or holographic emitter |
| `-o file` |  | output GLB file (required) |
| `-scale factor` | `1` | uniform scale factor (0.05..25) |
| `-seed seed` | `1` | deterministic PRNG seed for shard, trophy, and pastry placement |
| `-style style` | `museum` | display case style: museum, jewelry, trophy, bakery, broken, or scifi |

## kiln gen mesh displayrack

Generate procedural retail display rack GLBs (spinner, gondola, boutique).

```sh
kiln gen mesh displayrack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | rack depth in meters (0 uses style default; otherwise 0.25..5.0) |
| `-height height` |  | rack height in meters (0 uses style default; otherwise 0.25..5.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable backlit header sign and under-shelf or spotlight illumination |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for merchandise layout and color variation |
| `-stocked` | `true` | populate rack with colorful merchandise items |
| `-style style` | `spinner` | display rack style: spinner, gondola, or boutique |
| `-tiers tiers` | `4` | number of shelf or pocket tiers (2..8) |
| `-width width` |  | rack width in meters (0 uses style default; otherwise 0.25..5.0) |

## kiln gen mesh distillery

Generate procedural multi-material distillery, moonshine still, brewery vat, and alchemist alembic GLBs (copper, moonshine, brewery, alchemist, column, cellar).

```sh
kiln gen mesh distillery [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-barrels barrels` | `1` | number of oak aging or condenser barrels (0..4) |
| `-finish finish` |  | metal and patina finish: copper, aged, steel, brass, or alchemy (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing firebox embers or glowing alchemy distillate |
| `-o file` |  | output GLB file (required) |
| `-scale float` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for prop and stone variation |
| `-style style` | `copper` | distillery style: copper, moonshine, brewery, alchemist, column, or cellar |

## kiln gen mesh divingbell

Generate procedural deep-sea diving bell, bathysphere, offshore saturation bell, Victorian copper bell, Art-Deco pod, wrecked bell, and gantry cradle GLBs.

```sh
kiln gen mesh divingbell [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cage` |  | include protective tubular bumper frame (defaults true for bathysphere, saturation, wrecked, gantry) |
| `-finish finish` |  | hull material finish: yellow, iron, copper, artdeco, or rusted (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive interior cabin glow and exterior dive floodlights |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-style style` | `bathysphere` | diving bell style: bathysphere, saturation, victorian, artdeco, wrecked, or gantry |
| `-tanks` |  | include external breathing-gas cylinder rack (defaults true for saturation) |

## kiln gen mesh divingboard

Generate procedural diving board, platform tower, starting block, and waterpark jump GLBs (springboard, tower, backyard, startingblock, waterpark).

```sh
kiln gen mesh divingboard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-fulcrum` | `true` | include adjustable fulcrum wheel or track-start wedge adjuster |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material material` |  | primary structural material: concrete, steel, fiberglass, or wood (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-platform-height height` |  | platform or board elevation height in meters (0 uses style default) |
| `-rails` | `true` | include safety handrails and guardrails |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle detail variation |
| `-style style` | `springboard` | diving prop style: springboard, tower, backyard, startingblock, or waterpark; kiln gen mesh lifeguardchair makes lifeguard chairs |
| `-tiers tiers` | `3` | number of diving platform tiers for tower style (1..3) |

## kiln gen mesh djbooth

Generate procedural nightclub, vinyl, festival, lounge, portable, and cyberpunk DJ booth GLBs.

```sh
kiln gen mesh djbooth [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` | `neon` | lighting and finish color theme: neon, cyan, magenta, amber, or wood |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-laptop` | `true` | include angled DJ laptop stand and headphones |
| `-lit` | `true` | include emissive LED facade, jog rings, and mixer meters |
| `-monitors` | `true` | include flanking booth monitor speakers |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for meter bars, sleeves, and detail variation |
| `-style style` | `club` | DJ booth style: club, vinyl, festival, lounge, portable, or cyber |

## kiln gen mesh dock

Generate a modular waterfront wooden pier, fishing jetty, T-dock, floating pontoon, or stone harbor quay GLB.

```sh
kiln gen mesh dock [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color #RRGGBB` | `#C2A678` | base sRGB #RRGGBB colour for ropes, bollards, rings, or bumpers |
| `-bollards` | `true` | add mooring bollards, cleats, or iron rings along deck edges |
| `-deck-height metres` | `1.4` | deck surface elevation above Y=0 in metres in \[0.4, 12.0\] |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length metres` | `6` | dock span along Z in metres in \[1.0, 80.0\] |
| `-o file` |  | output GLB file (required) |
| `-piling-color #RRGGBB` | `#4E3D2E` | base sRGB #RRGGBB colour for pilings, framing, floats, or fenders |
| `-ropes` | `true` | add catenary guard ropes between posts or coiled mooring rope accents |
| `-seed seed` | `1` | deterministic seed for organic plank and piling variation |
| `-style style` | `pier` | dock style: pier, jetty, tdock, pontoon, or quay |
| `-width metres` | `2.4` | deck width along X in metres in \[0.8, 30.0\] |
| `-wood-color #RRGGBB` | `#8B6B4A` | base sRGB #RRGGBB colour for deck planks or quay masonry |

## kiln gen mesh doghouse

Generate procedural backyard wooden doghouse, cottage kennel, rabbit hutch, and modern pet pavilion GLBs.

```sh
kiln gen mesh doghouse [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bowl` | `true` | include a pet food/water bowl near the front entrance |
| `-depth depth` |  | structure depth in meters (0 uses style default; otherwise 0.3..6.0) |
| `-height height` |  | structure height in meters (0 uses style default; otherwise 0.3..6.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-roof-color color` |  | roof base color in #RRGGBB hex (empty uses style default) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle plank variation |
| `-style style` | `classic` | shelter style: classic, cottage, hutch, or modern; kiln gen mesh henhouse makes chicken coops |
| `-trim-color color` |  | trim/frame base color in #RRGGBB hex (empty uses style default) |
| `-wall-color color` |  | wall base color in #RRGGBB hex (empty uses style default) |
| `-width width` |  | structure width in meters (0 uses style default; otherwise 0.3..6.0) |

## kiln gen mesh dolmen

Generate procedural Neolithic portal dolmen, Stonehenge trilithon, and covered stone barrow GLBs.

```sh
kiln gen mesh dolmen [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-curbstones count` | `10` | surrounding curb boulder or cobble ring count (0..24) |
| `-depth depth` | `3` | overall monument depth in meters (> 0) |
| `-height height` | `2.6` | overall monument height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lichen` | `true` | include weathered lichen stone accents |
| `-moss` | `true` | include mossy turf pads, crevice moss, and overgrowth |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for rock weathering and boulder placement |
| `-style style` | `portal` | dolmen style: portal, trilithon, or barrow |
| `-width width` | `3.6` | overall monument width in meters (> 0) |

## kiln gen mesh door

Generate modular game doorways and interactive doors (panel, dungeon, double, scifi, gate).

```sh
kiln gen mesh door [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.2` | doorframe depth in meters (> 0) |
| `-frame` | `true` | include outer doorframe casing (false exports only the door leaf) |
| `-frame-color color` | `#4a3525` | doorframe color in #RRGGBB hex |
| `-hardware-color color` | `#c8a858` | hardware/status strip color in #RRGGBB hex |
| `-height height` | `2.2` | doorway height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-leaf-color color` | `#7a5236` | door leaf color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-open-angle angle` |  | hinge swing or slide angle in degrees (-120..120) |
| `-style style` | `panel` | door style: panel, dungeon, double, scifi, or gate |
| `-width width` | `1.2` | doorway width in meters (> 0) |

## kiln gen mesh dovecote

Generate procedural medieval stone manor dovecote tower, English timber post pigeon house, and fantasy messenger-raven rookery turret GLBs.

```sh
kiln gen mesh dovecote [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-birds` | `true` | include perched dove or raven silhouettes on ledges and roost bars |
| `-depth depth` |  | overall Z depth in meters (0 uses style default; else 0.3..30.0) |
| `-height height` |  | overall Y height in meters (0 uses style default; else 0.5..40.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for weathering and perch placement |
| `-style style` | `stone` | dovecote style: stone, post, or rookery |
| `-width width` |  | overall X width in meters (0 uses style default; else 0.3..30.0) |

## kiln gen mesh dragonstatue

Generate procedural fantasy dragon statue, imperial bronze dragon pillar, and heraldic dragon bust GLBs (guardian, imperial, bust).

```sh
kiln gen mesh dragonstatue [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | target Z depth in metres (0 preserves style proportion) |
| `-height metres` | `3.2` | total monument height in metres |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive ruby/jade eyes and glowing pearl orb |
| `-o file` |  | output GLB file (required) |
| `-plinth` | `true` | include carved pedestal plinth or heraldic shield base |
| `-seed seed` | `1` | deterministic PRNG seed for horn curl, tail coil, and wing pitch variation |
| `-style style` | `guardian` | monument style: guardian, imperial, or bust |
| `-width metres` |  | target X width in metres (0 preserves style proportion) |

## kiln gen mesh drawbridge

Generate a procedural medieval castle, counterweight bascule, or dungeon chain-lift drawbridge GLB.

```sh
kiln gen mesh drawbridge [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle degrees` |  | bridge lift angle in degrees in \[0, 90\] (0 = lowered, 90 = closed) |
| `-depth metres` | `5` | drawbridge deck span length in metres (> 0) |
| `-height metres` | `6.5` | gatehouse or frame height in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open factor` | `-1` | optional normalized opening factor in \[0, 1\] (1 = lowered, 0 = closed; overrides -angle) |
| `-seed seed` | `1` | deterministic PRNG seed for stone and timber variation |
| `-style style` | `castle` | drawbridge style: castle, bascule, or dungeon |
| `-width metres` | `6` | overall gatehouse/bridgehead width in metres (> 0) |

## kiln gen mesh drill

Generate procedural tunnel-boring machine, mole drill tank, handheld power drill, and steampunk boring auger GLBs (tbm, mole, handheld, steampunk).

```sh
kiln gen mesh drill [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bit-twist turns` | `2.5` | helical twist turns along the drill bit or auger (0.5..8.0) |
| `-brass-color color` | `#c89238` | brass/copper fittings and gauge color in #RRGGBB hex |
| `-flutes count` | `4` | helical flute or cutter spoke count (2..12) |
| `-height height` |  | overall height in meters (0 selects style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall length in meters (0 selects style default) |
| `-light-color color` |  | emissive work light or furnace color in #RRGGBB hex (empty selects style default) |
| `-o file` |  | output GLB file (required) |
| `-paint-color color` |  | painted body/housing color in #RRGGBB hex (empty selects style default) |
| `-radius radius` |  | base radius in meters (0 selects style default) |
| `-rubber-color color` | `#1c1e22` | matte rubber grip and track color in #RRGGBB hex |
| `-seed seed` | `1` | deterministic PRNG seed for hardware orientation variation |
| `-segments segments` | `24` | radial mesh segments (8..64) |
| `-steel-color color` | `#c8d0d8` | hardened-steel drill bit and cutter color in #RRGGBB hex |
| `-style style` | `tbm` | drill style: tbm, mole, handheld, or steampunk; kiln gen mesh drillpress makes drill presses |

## kiln gen mesh drillpress

Generate procedural drill press and milling machine GLB props (floor, bench, radial, mill, vintage, scifi).

```sh
kiln gen mesh drillpress [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | body paint color: gray, green, blue, red, rusted, or scifi (empty uses style default) |
| `-guard` | `true` | include flip-down transparent acrylic chuck safety shield |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier (0.1..10.0) |
| `-seed seed` | `1` | deterministic PRNG seed for handle angle and workshop detail variation |
| `-style style` | `floor` | drill press style: floor, bench, radial, mill, vintage, or scifi |
| `-vise` | `true` | include drill press vise and metal workpiece block on the worktable |

## kiln gen mesh drillrig

Generate procedural mining and deep-core drill rig GLBs (core, quarry, asteroid).

```sh
kiln gen mesh drillrig [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `4.4` | overall rig chassis depth in meters (1.5..20.0) |
| `-height height` | `6.2` | derrick mast height in meters (2.0..24.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing warning beacon, work lamps, and plasma/console emissives |
| `-material preset` |  | material preset: industrial, weathered, military, or scifi (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for structural and auger rotation variation |
| `-style style` | `core` | drill rig style: core, quarry, or asteroid |
| `-width width` | `3.2` | overall rig footprint width in meters (1.2..16.0) |

## kiln gen mesh drone

Generate procedural quadcopter, hover orb, cargo hexacopter, combat gun-drone, stealth wing, cinema quadcopter, recon quadcopter and parcel hexacopter UAVs as GLB.

```sh
kiln gen mesh drone [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth meters` |  | with -style cinema, recon or cargo, target depth in meters (0 uses the style's own; range \[0.15, 5.0\]) |
| `-glow-color #RRGGBB` |  | optional #RRGGBB sRGB override for emissive sensor eyes and navigation LEDs |
| `-height meters` |  | with -style cinema, recon or cargo, target height in meters (0 uses the style's own; range \[0.10, 3.0\]) |
| `-hull-color #RRGGBB` |  | optional #RRGGBB sRGB override for the painted composite hull material |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive glow on camera scanner eyes and navigation LEDs |
| `-o .glb` |  | output .glb file (required) |
| `-rotor-angle degrees` |  | propeller blade rotation degrees for baking spinning frames |
| `-seed seed` | `1` | deterministic RNG seed for subtle mechanical variation |
| `-span metres` | `0.75` | overall wing or rotor-tip span in metres (0.15..12) |
| `-style style` | `quad` | drone style: quad, orb, hex, combat, wing, or cinema, recon, or cargo for the cinema heavy-lift quadcopter, tactical recon quadcopter and parcel delivery hexacopter, which take -width, -depth and -height instead of -span |
| `-trim-color #RRGGBB` |  | optional #RRGGBB sRGB override for carbon/metal arms, rotors and hardware |
| `-width meters` |  | with -style cinema, recon or cargo, target width in meters (0 uses the style's own; range \[0.15, 5.0\]) |

## kiln gen mesh dronepad

Generate procedural autonomous drone landing pad, clamshell nest hangar, and cargo drone helipad GLBs (charging, nest, cargo).

```sh
kiln gen mesh dronepad [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `3.2` | pad footprint depth along Z in meters (> 0; defaults per style when unset) |
| `-height height` | `0.32` | base deck or housing height along Y in meters (> 0; defaults per style when unset) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive approach guide LEDs and status beacons |
| `-o file` |  | output GLB file (required) |
| `-open open` | `0.35` | clamshell roof door open fraction for nest style (0..1) |
| `-seed seed` | `1` | deterministic PRNG seed for sensor heading and detail variation |
| `-style style` | `charging` | drone pad style: charging, nest, or cargo |
| `-width width` | `3.2` | pad footprint width along X in meters (> 0; defaults per style when unset) |

## kiln gen mesh dropcrate

Generate procedural orbital supply drop crates, tactical airdrop pallets, and medical relief drop containers as GLBs (orbital, airdrop, medical).

```sh
kiln gen mesh dropcrate [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-beacon` | `true` | include locator beacon strobe, smoke flare, or signal mast |
| `-depth depth` | `1` | crate body depth along Z in meters (> 0) |
| `-harness` | `true` | include parachute harness, D-rings, or retro-thruster ring |
| `-height height` | `1.1` | crate body height along Y in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open factor` |  | hatch or lid opening factor in \[0, 1\] |
| `-seed seed` | `1` | deterministic PRNG seed for panel, bolt, and trim variation |
| `-style style` | `orbital` | drop crate style: orbital, airdrop, or medical |
| `-width width` | `1.2` | crate body width along X in meters (> 0) |

## kiln gen mesh dropship

Generate procedural sci-fi troop transport, VTOL gunship, and heavy cargo lifter dropship GLBs.

```sh
kiln gen mesh dropship [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall fuselage length depth in meters (0 = style default; otherwise in \[5.0, 80.0\]) |
| `-height height` |  | overall hull height in meters (0 = style default; otherwise in \[2.0, 30.0\]) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate thruster nozzles, nav strobes, and floodlights |
| `-o file` |  | output GLB file (required) |
| `-ramp-open` |  | lower rear boarding ramp or deploy underbelly cargo clamps |
| `-seed seed` | `1` | deterministic PRNG seed for hull panels, antennas, and greebles |
| `-style style` | `troop` | dropship style: troop, gunship, or cargo |
| `-vtol-angle angle` |  | VTOL thruster pod pitch angle in degrees in \[-90, 90\] |
| `-width width` |  | overall wingspan width in meters (0 = style default; otherwise in \[4.0, 60.0\]) |

## kiln gen mesh drumkit

Generate procedural acoustic, heavy-metal, jazz, electronic, and taiko drum kit GLBs.

```sh
kiln gen mesh drumkit [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bass-radius radius` |  | bass or main drum radius in meters (0 uses style default) |
| `-chrome-color color` |  | chrome hardware, rack, or trestle color in #RRGGBB hex (empty uses style default) |
| `-cymbal-color color` |  | spun-bronze cymbal or brass color in #RRGGBB hex (empty uses style default) |
| `-cymbals cymbals` |  | number of cymbals including hi-hat (0 uses style default, 1..8) |
| `-head-color color` |  | drumhead, mesh, or hide color in #RRGGBB hex (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | overall kit scale multiplier (> 0) |
| `-seat-color color` |  | throne leather, rope, or accent color in #RRGGBB hex (empty uses style default) |
| `-seed seed` | `1` | deterministic PRNG seed for hardware and stick variation |
| `-segments segments` | `24` | radial segments for drum shells and cymbals (8..48) |
| `-shell-color color` |  | drum shell or barrel color in #RRGGBB hex (empty uses style default) |
| `-style style` | `rock` | drum kit style: rock, metal, jazz, electronic, or taiko |
| `-throne` | `true` | include cushioned drummer throne or performer stool |
| `-toms toms` |  | number of toms or secondary drums (0 uses style default, 1..8) |

## kiln gen mesh drumwar

Generate procedural Japanese odaiko war drum, tribal hide battle drum, and Napoleonic military parade drum GLBs.

```sh
kiln gen mesh drumwar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.2` | overall drum assembly depth in meters (> 0) |
| `-height height` | `1.8` | overall drum assembly height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for prop and detail variation |
| `-sticks` | `true` | include pair of drumsticks or mallets on stand or drumhead |
| `-style style` | `odaiko` | drum style: odaiko, tribal, or parade |
| `-width width` | `1.4` | overall drum assembly width in meters (> 0) |

## kiln gen mesh drydock

Generate procedural naval graving drydock basin, timber slipway, and sci-fi orbital drydock cradle GLBs.

```sh
kiln gen mesh drydock [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blocks blocks` | `9` | number of keel blocks, slipway sleepers, or orbital lattice ribs (3..32) |
| `-depth depth` | `36` | overall drydock depth (length along Z) in meters (12..120) |
| `-gate` | `true` | include sea-gate caisson, winch house, or forward docking collar |
| `-height height` | `10` | overall drydock height in meters (4..40) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for weathering and articulation variation |
| `-style style` | `graving` | drydock style: graving, slipway, orbital |
| `-width width` | `18` | overall drydock width in meters (6..60) |

## kiln gen mesh dugout

Generate procedural stadium baseball dugouts and curved soccer team shelters.

```sh
kiln gen mesh dugout [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `2.2` | shelter depth along Z in meters (1.2 to 5) |
| `-gear` | `true` | include team gear (bats, helmets, water cooler / bottles, tactical board, equipment bag) |
| `-height height` | `2.5` | overall roof height along +Y in meters (1.8 to 4.5) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for gear placement and detail variation |
| `-style style` | `baseball` | dugout style: baseball or soccer (kiln gen mesh baseball -style park-dugout builds the chain-link park softball dugout) |
| `-width width` | `6` | shelter span width along X in meters (2.4 to 18) |

## kiln gen mesh dumpsterbin

Generate procedural alleyway dumpster, construction roll-off skip, and European recycling container GLBs.

```sh
kiln gen mesh dumpsterbin [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base type` | `auto` | undercarriage type: auto, casters, or skids |
| `-depth depth` |  | overall container depth along Z in meters (0 = style default, or 0.5..10.0) |
| `-fill fill` |  | interior trash bags and cardboard fill level (0..1) |
| `-height height` |  | overall container height along Y in meters (0 = style default, or 0.5..5.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material preset` | `auto` | body finish preset: auto, green, blue, rusty, yellow, galvanized, or charcoal |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | hinged lid or tailgate opening fraction (0..1) |
| `-seed seed` | `1` | deterministic PRNG seed for waste fill and lid detail variation |
| `-style style` | `alley` | container style: alley, rolloff, or recycling |
| `-width width` |  | overall container width along X in meters (0 = style default, or 0.5..10.0) |

## kiln gen mesh dumptruck

Generate procedural heavy construction dump truck, open-pit mining haul truck, and articulated off-road dumper GLBs.

```sh
kiln gen mesh dumptruck [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall truck depth (length) in meters (0 uses style default) |
| `-height height` |  | overall truck height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | enable emissive headlights, taillights, and amber roof warning beacon |
| `-loaded` |  | include mounded gravel or ore cargo fill inside the dump bed |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for cargo mound and surface variation |
| `-style style` | `construction` | dump truck style: construction, mining, or articulated |
| `-tip tip` |  | hydraulic dump-bed tip ratio (0.0 flat to 1.0 full dump) |
| `-width width` |  | overall truck width in meters (0 uses style default) |

## kiln gen mesh dungeon

Generate procedural modular RPG dungeon room and corridor GLBs (corridor, hall, prison, flooded, obsidian).

```sh
kiln gen mesh dungeon [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bays bays` | `3` | architectural structural bays along length (1..12) |
| `-floor-color color` | `#434240` | flagstone or basalt floor color in #RRGGBB hex |
| `-glow-color color` | `#ff7420` | emissive torch flame and lava channel color in #RRGGBB hex |
| `-height height` | `4` | vaulted ceiling apex height in meters (> 0) |
| `-iron-color color` | `#2a2d32` | forged iron bars, sconces, and hardware color in #RRGGBB hex |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `8` | room or corridor length along Z in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-pillars` | `true` | add structural pilasters, stone pillars, or basalt columns |
| `-seed seed` | `1` | deterministic PRNG seed for stone and prop variation |
| `-segments segments` | `12` | arch and radial curve segments (6..48) |
| `-stone-color color` | `#5c5a57` | dungeon stone block and arch color in #RRGGBB hex |
| `-style style` | `corridor` | dungeon style: corridor, hall, prison, flooded, or obsidian |
| `-torches` | `true` | add wall-mounted iron torch sconces or hanging braziers |
| `-water-color color` | `#24423b` | glossy murky water basin color in #RRGGBB hex |
| `-width width` | `4.4` | room or corridor width along X in meters (> 0) |

## kiln gen mesh dungeoncell

Generate procedural medieval stone dungeon cell, hanging iron gibbet cage, and sci-fi detention cell GLBs.

```sh
kiln gen mesh dungeoncell [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `3` | cell depth in meters (> 0) |
| `-height height` | `3` | cell height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open open` |  | door open fraction in \[0, 1\] |
| `-seed seed` | `1` | deterministic PRNG seed for stone and prop variation |
| `-style style` | `medieval` | cell style: medieval, cage, or scifi |
| `-width width` | `3.2` | cell width in meters (> 0) |

## kiln gen mesh dunktank

Generate procedural fairground dunk-tank booth GLBs (carnival, medieval, boardwalk).

```sh
kiln gen mesh dunktank [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `2` | overall tank and booth depth in meters (1.0..6.0) |
| `-dropped` |  | pose the hinged drop-seat bench in its dropped position |
| `-height height` | `2.8` | overall booth height in meters (1.8..6.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for water ripples and prop placement |
| `-style style` | `carnival` | dunk tank style: carnival, medieval, or boardwalk |
| `-width width` | `3.2` | overall booth width in meters (1.5..8.0) |

## kiln gen mesh espresso

Generate procedural espresso machine and cafe coffee station GLB props (commercial, vintage, barista, home, diner, scifi).

```sh
kiln gen mesh espresso [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | chassis finish color: chrome, red, black, brass, or teal (empty uses style default) |
| `-cups cups` | `4` | number of stacked porcelain cups on warmer or counter (0..8) |
| `-grinder` |  | include adjacent bean-hopper burr grinder |
| `-groups groups` | `2` | number of brew groups or warming stations (1..3) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform prop scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for cup placement and bean pile variation |
| `-style style` | `commercial` | espresso prop style: commercial, vintage, barista, home, diner, or scifi |

## kiln gen mesh excavator

Generate procedural tracked crawler, urban mini, open-pit mining, demolition breaker, and wheeled municipal excavator GLBs.

```sh
kiln gen mesh excavator [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-boom-angle degrees` | `42` | boom elevation degrees (-15..85; omit for style default) |
| `-bucket-angle degrees` | `-45` | bucket/breaker curl relative to stick in degrees (-140..60; omit for style default) |
| `-cab-yaw degrees` |  | upper house turret yaw in degrees (-360..360) |
| `-glass-color #RRGGBB` |  | tinted cab glass sRGB #RRGGBB color (empty uses style default) |
| `-height meters` |  | cab/house height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length meters` |  | undercarriage length in meters (0 uses style default) |
| `-light-color #RRGGBB` |  | emissive beacon/work-light sRGB #RRGGBB color (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-paint-color #RRGGBB` |  | painted body/boom sRGB #RRGGBB color (empty uses style default) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle hardware detail |
| `-segments segments` | `16` | radial segments for cylinders, wheels and beacons (6..48) |
| `-steel-color #RRGGBB` |  | chrome piston rods/teeth/rims sRGB #RRGGBB color (empty uses style default) |
| `-stick-angle degrees` | `-68` | stick pitch relative to boom in degrees (-150..30; omit for style default) |
| `-style style` | `crawler` | excavator style: crawler, mini, mining, demolition, wheeled |
| `-track-color #RRGGBB` |  | tracks/tires/undercarriage sRGB #RRGGBB color (empty uses style default) |
| `-width meters` |  | undercarriage width in meters (0 uses style default) |

## kiln gen mesh exitsign

Generate procedural illuminated emergency exit sign and corridor safety beacon GLBs.

```sh
kiln gen mesh exitsign [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-arrow arrow` | `right` | directional chevron arrow: none, left, right, or both |
| `-depth depth` | `0.1` | overall sign depth in meters (> 0) |
| `-height height` | `0.24` | overall sign height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lamps` | `true` | include twin articulated side emergency spotlight heads |
| `-lit` | `true` | enable glowing backlit sign face, chevron arrow, charge LED, and floodlight lenses |
| `-material material` | `auto` | housing material preset: auto, white, aluminum, black, or industrial |
| `-mount type` | `ceiling` | mounting hardware type: ceiling, wall, or chain |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for lamp aim and hardware variation |
| `-style style` | `american` | exit sign style: american, runningman, or scifi |
| `-width width` | `0.36` | overall sign width in meters (> 0) |

## kiln gen mesh exosuit

Generate procedural sci-fi exosuit and power-armor rig GLBs (loader, combat, frame).

```sh
kiln gen mesh exosuit [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | target overall depth in meters (0 uses style default) |
| `-height height` |  | target overall height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle mechanical pose variation |
| `-segments segments` | `16` | radial segments for tubes, pistons, and actuators (8..32) |
| `-style style` | `loader` | exosuit style: loader, combat, or frame |
| `-width width` |  | target overall width in meters (0 uses style default) |

## kiln gen mesh factory

Generate procedural industrial factory landmark GLBs (brick, foundry, assembly, chemical, steampunk).

```sh
kiln gen mesh factory [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | optional emissive furnace glow or beacon color override in #RRGGBB hex |
| `-bays bays` | `5` | structural facade/roof bays along the length (2..12) |
| `-glass-color color` |  | optional skylight and window glazing color override in #RRGGBB hex |
| `-height height` | `9` | main hall wall height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `24` | main hall length along X in meters (> 0) |
| `-metal-color color` |  | optional steel, pipe, trim, or brass color override in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-roof-color color` |  | optional roof or dome color override in #RRGGBB hex |
| `-seed seed` | `1` | deterministic PRNG seed for subtle structural variation |
| `-segments segments` | `16` | radial segments for stacks, tanks, pipes, gears, and domes (8..48) |
| `-stack-height height` | `22` | smokestack or column height in meters (> 0) |
| `-stacks int` | `2` | number of smokestacks, exhaust towers, or distillation columns (0..8) |
| `-style style` | `brick` | factory style: brick, foundry, assembly, chemical, or steampunk |
| `-wall-color color` |  | optional main hall wall color override in #RRGGBB hex |
| `-width width` | `14` | main hall width along Z in meters (> 0) |

## kiln gen mesh fence

Generate fences, walls and railings: around a path with corners and gates, or a straight run of picket, iron, ranch-rail, stone or roadblock bays.

```sh
kiln gen mesh fence [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-circle radius` |  | circular closed perimeter radius in metres centered at origin; for the styles along a path |
| `-closed` |  | close a -points polyline loop back to the first vertex; for the styles along a path |
| `-damage amount` |  | weathering and missing/tilted element amount in \[0, 1\]; for the styles along a path |
| `-gate-at fraction` | `-1` | carve a gate opening at normalized perimeter fraction in \[0, 1\] (-1 disables); for the styles along a path |
| `-gate-width metres` | `2` | clear gate opening width in metres (>= 0.4, used with -gate-at); for the styles along a path |
| `-height metres` | `1.8` | fence or wall height in metres (>= 0.3; 1.2 for the straight styles) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `3` | length of one bay along X in meters (> 0); for the straight styles |
| `-o .glb` |  | output .glb file (required) |
| `-panel-color color` | `#9e7b56` | panel or body material color in #RRGGBB hex; for the straight styles |
| `-pickets int` | `10` | pickets or bars per bay for picket/iron styles (2..64); for the straight styles |
| `-points points` |  | semicolon-separated 2D x,z or 3D x,y,z polyline path points; for the styles along a path |
| `-post-color color` | `#5c4632` | post or trim material color in #RRGGBB hex; for the straight styles |
| `-rect W,D` |  | rectangular closed perimeter W,D in metres centered at origin; for the styles along a path |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations; for the styles along a path |
| `-segment-len metres` | `2` | target post/pillar spacing in metres (>= 0.4); for the styles along a path |
| `-segments bays` | `1` | number of repeated fence bays (1..32); for the straight styles |
| `-style style` |  | fence style: along -points, -rect or -circle stone-wall, wooden-fence, iron-railing, chainlink, palisade, scifi-barrier, hedge; a straight run picket, iron, rail, stone, barrier (default wooden-fence with a path, picket without) |
| `-thickness metres` | `0.25` | wall or post thickness in metres (>= 0.04); for the styles along a path |

## kiln gen mesh ferriswheel

Generate procedural carnival, observation, vintage Victorian, abandoned Pripyat, and cyberpunk neon Ferris wheel GLBs.

```sh
kiln gen mesh ferriswheel [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-deck-color color` |  | boarding deck, stairs, and foundation color in #RRGGBB hex (empty uses style default) |
| `-frame-color color` |  | support A-frame or pylon color in #RRGGBB hex (empty uses style default) |
| `-gondola-color color` |  | primary gondola or capsule color in #RRGGBB hex (empty uses style default) |
| `-gondolas gondolas` |  | number of passenger gondolas or capsules (0 uses style default; otherwise 4..48) |
| `-hub-height height` |  | wheel hub axle height above ground in meters (0 uses style default; otherwise >= radius+1.5 and \<= 100.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-light-color color` |  | marquee bulb, starburst, or neon LED color in #RRGGBB hex (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-radius radius` |  | outer wheel radius in meters (0 uses style default; otherwise 3.0..80.0) |
| `-rim-color color` |  | wheel rim and spoke color in #RRGGBB hex (empty uses style default) |
| `-seed seed` | `1` | deterministic PRNG seed for weathering and variation |
| `-segments segments` | `14` | tubular and curved radial segments (8..32) |
| `-spokes spokes` |  | number of radial spokes per wheel face (0 uses style default; otherwise 4..48) |
| `-style style` | `carnival` | Ferris wheel style: carnival, observation, vintage, abandoned, or cyberpunk |
| `-wheel-angle angle` |  | initial wheel rotation angle in degrees (gondolas stay gravity-aligned) |

## kiln gen mesh ferryboat

Generate procedural car ferry, high-speed commuter catamaran, and heritage harbor ferry GLBs.

```sh
kiln gen mesh ferryboat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `26` | hull overall depth (length) in meters (8..96) |
| `-height height` | `8.4` | overall vessel height in meters (3..32) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing cabin windows, bridge panels, deck lamps, and navigation mast lights |
| `-o file` |  | output GLB file (required) |
| `-ramp` | `true` | include lower bow/stern hinged vehicle or boarding loading ramp |
| `-seed seed` | `1` | deterministic PRNG seed for deck furniture and detail variation |
| `-style style` | `carferry` | ferry style: carferry, commuter, or heritage |
| `-width width` | `9.6` | hull beam width in meters (3.5..36) |

## kiln gen mesh fieldtent

Generate procedural military command tent, inflatable field hospital shelter, and war-camp pavilion GLBs.

```sh
kiln gen mesh fieldtent [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall footprint depth in meters including guy-lines (0 uses style default; 1.8..32.0) |
| `-height height` |  | overall height in meters including chimney/finial (0 uses style default; 1.6..14.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material preset` | `auto` | canopy material preset: auto, olive, tan, white, crimson, royal, or weathered |
| `-o file` |  | output GLB file (required) |
| `-open fraction` | `1` | open fraction, 0 or 1: roll back entrance flaps to open the tent doorway |
| `-seed seed` | `1` | deterministic PRNG seed for cloth sag, stake tilt, and banner wave |
| `-style style` | `military` | field tent style: military, medical, or pavilion |
| `-width width` |  | overall footprint width in meters including guy-lines (0 uses style default; 1.8..24.0) |

## kiln gen mesh filecabinet

Generate procedural office and archive filing cabinet GLBs with open drawers, hanging folders, label frames, and locks (steel, library, vault).

```sh
kiln gen mesh filecabinet [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.64` | overall cabinet depth in meters (> 0) |
| `-drawers drawer` | `4` | number of vertical drawer rows (1..6) |
| `-height height` | `1.32` | overall cabinet height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material preset` |  | material preset: enamel, charcoal, oak, walnut, or armored (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-open drawer` | `0.45` | pull-out fraction for the open drawer (0.0..0.85) |
| `-seed seed` | `1` | deterministic PRNG seed for folder and card tab variation |
| `-style style` | `steel` | cabinet style: steel, library, or vault |
| `-width width` | `0.48` | overall cabinet width in meters (> 0) |

## kiln gen mesh firealarm

Generate procedural wall-mounted fire alarm pull-station, gong bell, and dual-action strobe assembly GLBs (pullstation, bell, modern).

```sh
kiln gen mesh firealarm [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.12` | overall assembly depth (wall projection) in meters (> 0) |
| `-height height` | `0.42` | overall assembly height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing xenon fire-strobe beacon and alarm indicator LED |
| `-material material` | `red` | surface material preset: red, weathered, brass, or industrial |
| `-o file` |  | output GLB file (required) |
| `-pulled state` |  | pulled handle, activated striker, or lifted protective cover state (0..1) |
| `-seed seed` | `1` | deterministic PRNG seed for fastener orientation and detail variation |
| `-style style` | `pullstation` | fire alarm style: pullstation, bell, or modern |
| `-width width` | `0.18` | overall assembly width in meters (> 0) |

## kiln gen mesh firehydrant

Generate procedural urban street fire hydrant & standpipe GLBs (american, european, industrial).

```sh
kiln gen mesh firehydrant [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bollards` |  | include protective sidewalk steel bollard guards flanking the hydrant |
| `-chains` | `true` | include hanging brass retention chains attached to nozzle caps |
| `-height height` | `0.88` | overall hydrant height in meters (0.40..2.50; auto-adjusted per style when unset) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material preset` |  | paint/material preset: red, yellow, green, blue, castiron, or weathered (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-radius radius` | `0.11` | main barrel radius in meters (0.05..0.35; auto-adjusted per style when unset) |
| `-seed seed` | `1` | deterministic PRNG seed for chain sag, bolt rotation, and rib variation |
| `-style style` | `american` | fire hydrant style: american, european, or industrial |

## kiln gen mesh firepit

Generate procedural 3D fire pit and hearth prop GLBs (stone, viking, modern).

```sh
kiln gen mesh firepit [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall pit depth in meters (0 uses style default) |
| `-height height` |  | pit rim height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing ember bed and sculpted flames |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for stone, log, rock, and flame variation |
| `-style style` | `stone` | fire pit style: stone, viking, or modern |
| `-width width` |  | overall pit width in meters (0 uses style default) |

## kiln gen mesh fireplace

Generate procedural stone hearths, Victorian mantels, cast-iron wood stoves, blacksmith forges, and modern fireplaces.

```sh
kiln gen mesh fireplace [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chimney` | `true` | include upper tapered chimney breast, smoke hood, or stovepipe flue |
| `-fire-color color` |  | emissive fire/ember color in #RRGGBB hex (empty uses style default) |
| `-height height` | `2.4` | overall chimney/surround height in meters (> 0; auto-scaled compact for stove when unset) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate glowing fire logs/coals and flame core inside the firebox |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for organic stone, coal, and flame variation |
| `-stone-color color` |  | stone/body material base color in #RRGGBB hex (empty uses style default) |
| `-style style` | `stone` | fireplace style: stone, victorian, stove, forge, or modern (forge is a fireplace-sized hearth; kiln gen mesh blacksmithforge builds full blacksmith forge stations) |
| `-trim-color color` |  | mantel/trim material base color in #RRGGBB hex (empty uses style default) |
| `-width width` | `1.8` | overall fireplace width in meters (> 0; auto-scaled compact for stove when unset) |

## kiln gen mesh firestation

Generate procedural urban brick, modern municipal, rural volunteer, airport ARFF, and Victorian fire station GLBs.

```sh
kiln gen mesh firestation [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bays bays` | `2` | number of apparatus bays (1..6; uses style default when unset) |
| `-depth depth` | `12` | overall building depth in meters (> 0; uses style default when unset) |
| `-door-color color` |  | apparatus bay door and accent color in #RRGGBB hex (empty uses style default) |
| `-door-open fraction` | `0.25` | apparatus bay door open fraction (0..1) |
| `-height height` | `8.2` | main building body height in meters (> 0; uses style default when unset) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-light-color color` |  | emissive bay beacon and light color in #RRGGBB hex (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-roof-color color` |  | roof and apron color in #RRGGBB hex (empty uses style default) |
| `-seed seed` | `1` | deterministic PRNG seed for architectural detail variation |
| `-segments segments` | `16` | curve and radial detail segments (6..48) |
| `-style style` | `brick` | fire station style: brick, modern, rural, airport, or victorian |
| `-tower-height height` | `14.5` | hose/training/watch tower or siren pole height in meters (>= 0; uses style default when unset) |
| `-trim-color color` |  | stone, terracotta, or steel trim color in #RRGGBB hex (empty uses style default) |
| `-wall-color color` |  | exterior wall material color in #RRGGBB hex (empty uses style default) |
| `-width width` | `14` | overall building width in meters (> 0; uses style default when unset) |

## kiln gen mesh firetruck

Generate procedural aerial-ladder, pumper, airport ARFF, wildland brush, vintage, aerial turntable ladder, deck-gun pumper, and 6x6 crash tender fire truck GLBs.

```sh
kiln gen mesh firetruck [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chrome-color color` |  | chrome grille, bumper, and ladder color in #RRGGBB hex (empty uses style default) |
| `-height height` |  | overall cab/body height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-ladder-angle degrees` | `22` | aerial ladder or turret elevation degrees (0..80) |
| `-ladder-extend extension` | `0.35` | aerial ladder or turret boom extension factor (0..1) |
| `-ladder-yaw degrees` |  | turntable or turret yaw degrees (-180..180) |
| `-length length` |  | overall vehicle length in meters (0 uses style default) |
| `-light-color color` |  | emissive emergency lightbar color in #RRGGBB hex (empty uses style default) |
| `-lit` | `true` | with -style turntable, deck-gun or crash, light the headlights, taillights and red/white emergency lightbar |
| `-o file` |  | output GLB file (required) |
| `-paint-color color` |  | cab and body paint color in #RRGGBB hex (empty uses style default) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle wheel and hardware variation |
| `-segments segments` | `20` | radial segments for wheels, cylinders, and bells (8..48) |
| `-stripe-color color` |  | reflective stripe or brass accent color in #RRGGBB hex (empty uses style default) |
| `-style style` | `ladder` | fire truck style: ladder, pumper, airport, brush, or vintage, or turntable, deck-gun, or crash for the municipal aerial turntable ladder engine, engine-company pumper with a deck gun and 6x6 airport foam crash tender, which take -lit, raise the ladder or monitor 25 degrees and keep their own size unless -width, -length or -height is set |
| `-tire-color color` |  | matte rubber tire color in #RRGGBB hex (empty uses style default) |
| `-width width` |  | overall vehicle width in meters (0 uses style default) |

## kiln gen mesh fishingboat

Generate procedural commercial fishing trawler, lobster boat, and wooden rowing dory GLBs.

```sh
kiln gen mesh fishingboat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall hull length depth in meters (0 uses style default; 1.5..40.0) |
| `-gear` | `true` | include deck fishing gear (crates, net reel/traps, buoys, and ropes) |
| `-height height` |  | overall mast/cabin height in meters (0 uses style default; 0.5..24.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing wheelhouse windows, deck lamps, and navigation mast lights |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for deck gear layout and minor variations |
| `-style style` | `trawler` | fishing boat style: trawler, lobster, or dory |
| `-width width` |  | overall beam width in meters (0 uses style default; 1.0..20.0) |

## kiln gen mesh fishingpier

Generate procedural coastal fishing pier jetty, boardwalk bait-shack pier head, and rustic lake fishing dock GLBs.

```sh
kiln gen mesh fishingpier [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall pier depth along water in meters (0 uses style default) |
| `-height height` |  | deck elevation height above base Y=0 in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include dock lamp post, overhead string lights, or hanging oil lantern |
| `-o file` |  | output GLB file (required) |
| `-props` | `true` | include fishing props (bait bench, lifebuoy, rope, crates, telescope, or rowboat) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for plank weathering and prop placement |
| `-style style` | `coastal` | fishing pier style: coastal, boardwalk, or lake |
| `-width width` |  | overall pier deck width in meters (0 uses style default) |

## kiln gen mesh fishrack

Generate procedural coastal fish drying rack, fishmonger ice market stall, and wooden fishing-rod dock stand GLBs (drying, market, rods).

```sh
kiln gen mesh fishrack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-count count` |  | fish per spar, market display fish per row, or fishing rod count (0 uses style default, max 32) |
| `-depth depth` |  | overall rack or stall depth in meters (0 uses style default) |
| `-height height` |  | overall height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-props` | `true` | include companion props (barrel, salt bucket, brass scale, tackle box, landing net, bait bucket) |
| `-seed seed` | `1` | deterministic PRNG seed for organic placement variation |
| `-style style` | `drying` | fish rack style: drying (Nordic stockfish A-frame), market (harbor ice stall), or rods (pier rod stand) |
| `-width width` |  | overall rack or stall width in meters (0 uses style default) |

## kiln gen mesh flag

Generate fluttering flags, hanging banners, pennants, tapestries, and guild standards.

```sh
kiln gen mesh flag [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cloth-color color` | `#b82a2a` | cloth material color in #RRGGBB hex |
| `-engine engine` |  | also write the flag for an engine: nsgo writes \<name>.cloth.scene.yaml beside -o, an NSGo Game scene drawing the .glb and simulating its cloth mesh as a cloth3d cloth pinned along its hoist or rod edge by a \_MAX\_DISTANCE vertex attribute it adds to the .glb, fluttering in a gusty wind taken from -wave |
| `-flag-height height` |  | cloth height in meters (0 uses style default: 0.9 flagpole/pennant, 1.8 banner/tapestry/stand) |
| `-flag-width width` |  | cloth width in meters (0 uses style default: 1.4 flagpole/pennant, 0.8 banner/tapestry/stand) |
| `-height height` | `3.5` | total pole or prop height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-pole-color color` | `#7a7e84` | pole/hardware material color in #RRGGBB hex |
| `-style style` | `flagpole` | flag style: flagpole, banner, pennant, tapestry, or stand |
| `-wave amplitude` | `0.12` | sinusoidal cloth ripple amplitude (0..1) |
| `-wind-colors` |  | write COLOR\_0 cloth flutter weights (0 at pinned edge to 1 at free edge), which viewers multiply into the base color |

## kiln gen mesh flail

Generate procedural medieval war flail, triple-headed flail, two-handed grain flail, gothic censer flail, meteor hammer, and armory display GLBs.

```sh
kiln gen mesh flail [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` | `iron` | metal finish: iron, steel, gilded, or weathered |
| `-heads heads` | `1` | number of chained heads (1..3; defaults per style when unset) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-links links` | `8` | chain links per head (4..14; defaults per style when unset) |
| `-o file` |  | output GLB file (required) |
| `-scale multiplier` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for forged detail variation |
| `-spikes spikes` | `14` | forged spikes per head (6..24; defaults per style when unset) |
| `-style style` | `knight` | flail style: knight, triple, twohand, gothic, meteor, or display |

## kiln gen mesh flakcannon

Generate procedural anti-aircraft flak cannon and point-defense turret GLBs (wwii, naval, scifi).

```sh
kiln gen mesh flakcannon [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | target overall depth in meters (0 uses style default) |
| `-elev angle` | `35` | barrel elevation angle in degrees (-10..85) |
| `-height height` |  | target overall height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material material` | `auto` | surface material preset: auto, feldgrau, olive, navalgray, desert, arctic, stealth, or orbital |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for bolt, conduit, and ammo-detail variation |
| `-style style` | `wwii` | flak cannon style: wwii, naval, or scifi |
| `-width width` |  | target overall width in meters (0 uses style default) |
| `-yaw yaw` |  | turret traverse yaw in degrees (-360..360) |

## kiln gen mesh flatbedtruck

Generate a procedural commercial utility, heavy highway semi, or rural farm flatbed truck GLB.

```sh
kiln gen mesh flatbedtruck [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall truck depth (length) in metres (0 uses style default; range \[3.0, 22.0\]) |
| `-height height` |  | overall truck height in metres (0 uses style default; range \[1.5, 6.0\]) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive glowing headlights, taillights, and amber roof/side clearance markers |
| `-loaded` | `true` | populate the flatbed deck with strapped cargo (pallets/crates, lumber/I-beams, or hay bales) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for cargo stack and detail variation |
| `-style style` | `utility` | flatbed truck style: utility, semi, or farm |
| `-width width` |  | overall truck width in metres (0 uses style default; range \[1.2, 6.0\]) |

## kiln gen mesh flintlock

Generate procedural flintlock weapon GLBs (pistol, blunderbuss, musket, dueling, double, steampunk).

```sh
kiln gen mesh flintlock [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bayonet` |  | attach triangular socket bayonet |
| `-finish finish` | `brass` | metal fittings finish: brass, silver, iron, weathered, or gilded |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-ramrod` | `true` | include under-barrel wooden ramrod |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle wood, flint, and wear variation |
| `-stand` |  | include tabletop display stand |
| `-style style` | `pistol` | flintlock style: pistol, blunderbuss, musket, dueling, double, or steampunk |

## kiln gen mesh floatingdock

Generate procedural floating dock, barrel raft pontoon, and lakeside swim platform GLBs (marina, barrel, swim).

```sh
kiln gen mesh floatingdock [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cleats cleats` | `-1` | number of mooring cleats or corner rope posts (-1 uses style default; 0..12) |
| `-depth depth` |  | dock depth along Z in meters (0 uses style default; 1.5..24.0) |
| `-height height` |  | dock deck height above float base in meters (0 uses style default; 0.25..1.5) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive glow on shore-power beacon, oil lantern, or solar corner light |
| `-o file` |  | output GLB file (required) |
| `-props` | `true` | include style-specific deck props (pedestal, crate/lantern, swim ladder & diving board) |
| `-seed seed` | `1` | deterministic PRNG seed for plank, drum, and prop variation |
| `-style style` | `marina` | floating dock style: marina, barrel, or swim |
| `-width width` |  | dock width along X in meters (0 uses style default; 1.5..16.0) |

## kiln gen mesh flowerstall

Generate procedural street-market florist stall GLBs (cart, stand, booth).

```sh
kiln gen mesh flowerstall [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-canopy` | `true` | include overhead striped canvas awning or roof canopy |
| `-depth depth` |  | overall stall depth in meters (0 uses style default) |
| `-flowers` | `true` | populate tiers with flower buckets, terracotta pots, and bouquets |
| `-height height` |  | overall stall height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for flower arrangement and bouquet variation |
| `-style style` | `cart` | florist stall style: cart, stand, or booth |
| `-width width` |  | overall stall width in meters (0 uses style default) |

## kiln gen mesh foodtruck

Generate procedural urban street-food truck GLBs (taco, coffee, ramen, icecream, burger, cyber).

```sh
kiln gen mesh foodtruck [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | optional body paint color: yellow, red, mint, pink, white, or cyber |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include warm lit serving window, headlights, lanterns, and menu sign |
| `-o file` |  | output GLB file (required) |
| `-open fraction` | `1` | open fraction, 0 or 1: open side serving hatch and fold-down counter |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for prop and signage variation |
| `-sign` | `true` | include sidewalk A-frame chalkboard menu and roof marquee |
| `-style style` | `taco` | food truck style: taco, coffee, ramen, icecream, burger, or cyber |

## kiln gen mesh foosball

Generate procedural foosball table GLBs (tournament, pub, modern, retro, outdoor, mini).

```sh
kiln gen mesh foosball [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | cabinet finish: wood, black, chrome, or arcade (empty uses style default) |
| `-glass` |  | include tempered glass top cover (enabled by default for pub unless -glass=false) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-rods rods` |  | number of steel player rods: 4, 6, or 8 (0 uses style default: 4 for mini, 8 otherwise) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-score-a score` |  | Team A abacus score beads on scored side (0..10) |
| `-score-b score` |  | Team B abacus score beads on scored side (0..10) |
| `-seed seed` | `1` | deterministic PRNG seed for rod poses and ball placement |
| `-style style` | `tournament` | foosball table style: tournament, pub, modern, retro, outdoor, or mini |

## kiln gen mesh football

Generate procedural American football goalpost, college upright, down-marker chain set, blocking sled, endzone, and rugby post GLBs.

```sh
kiln gen mesh football [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-balls int` |  | number of footballs to include (0..24; endzone style defaults to 3) |
| `-crossbar height` |  | crossbar height above ground in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-pads pads` | `5` | number of blocking sled pads for sled style (1..8) |
| `-pylons` |  | include weighted orange endzone corner pylons (enabled by default for college and endzone) |
| `-seed seed` | `1` | deterministic PRNG seed for wind ribbons, down number, and ball placement |
| `-style style` | `goalpost` | football prop style: goalpost, college, downmarker, sled, endzone, or rugby |
| `-upright height` |  | upright height above crossbar in meters (0 uses style default) |
| `-width width` |  | crossbar, chain span, or sled width in meters (0 uses style default) |

## kiln gen mesh footbridge

Generate modular game footbridges and catwalks (wood, stone, rope, catwalk, japanese).

```sh
kiln gen mesh footbridge [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-arch-height height` | `0.6` | mid-span arch rise or rope sag height in meters (0..3) |
| `-deck-color color` |  | optional deck material color in #RRGGBB hex |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `6` | bridge span length along X in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-rail-color color` |  | optional railing material color in #RRGGBB hex |
| `-railings` | `true` | include side railings or parapet walls |
| `-style style` | `wood` | bridge style: wood, stone, rope, catwalk, or japanese |
| `-width width` | `2` | walkable deck width along Z in meters (> 0) |

## kiln gen mesh forcefield

Generate procedural sci-fi energy barrier gate, tactical deployable cover, and security laser grid doorway GLBs (gate, cover, lasergrid).

```sh
kiln gen mesh forcefield [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-active` | `true` | generate glowing energy barrier field or security laser beams |
| `-depth depth` |  | base or frame depth in meters (0 uses style default) |
| `-energy-color #RRGGBB` |  | optional energy field or laser #RRGGBB hex color override |
| `-frame-color #RRGGBB` |  | optional armor frame #RRGGBB hex color override |
| `-height height` |  | overall barrier height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for panel and emitter micro-detail |
| `-style style` | `gate` | forcefield style: gate, cover, or lasergrid |
| `-width width` |  | overall barrier width in meters (0 uses style default) |

## kiln gen mesh forklift

Generate procedural industrial forklift GLBs (warehouse, reach, terrain, container, pallet, counterbalance, high-bay, telehandler, electric, yard, scifi).

```sh
kiln gen mesh forklift [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-fork-height elevation` |  | fork carriage elevation in meters (0 uses style default) |
| `-fork-spread spacing` |  | center-to-center fork spacing in meters (0 uses style default) |
| `-height height` |  | overall cab/ROPS height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall chassis length in meters (0 uses style default) |
| `-lift ratio` | `0.15` | with -style counterbalance, high-bay, telehandler, electric, yard or scifi, fork carriage or telescopic boom elevation ratio (0..1) |
| `-light-color color` |  | emissive beacon and floodlight color in #RRGGBB hex (empty uses style default) |
| `-lit` | `true` | with -style counterbalance, high-bay, telehandler, electric, yard or scifi, light the work lights and amber warning beacon |
| `-mast-height height` |  | vertical lifting mast height in meters (0 uses style default) |
| `-material preset` |  | with -style electric, yard or scifi, body finish preset: safety-yellow, industrial-orange, military-olive, steel-grey, or scifi-white (empty uses the style's own) |
| `-o file` |  | output GLB file (required) |
| `-paint-color color` |  | painted chassis/counterweight color in #RRGGBB hex (empty uses style default) |
| `-pallet` | `true` | with -style counterbalance, high-bay or telehandler, place a weathered wooden shipping pallet and strapped crate on the forks |
| `-seat-color color` |  | operator seat and grip color in #RRGGBB hex (empty uses style default) |
| `-seed seed` | `1` | deterministic PRNG seed for hardware variation |
| `-segments segments` | `20` | radial segments for tires and cylinders (8..64) |
| `-steel-color color` |  | forged steel mast/cage/forks color in #RRGGBB hex (empty uses style default) |
| `-style style` | `warehouse` | forklift style: warehouse, reach, terrain, container, or pallet; counterbalance, high-bay, or telehandler for the warehouse counterbalance forklift, narrow-aisle reach truck and telehandler that take -lift, -pallet and -lit and default to 1.25 x 3.1 x 2.25 m; or electric, yard, or scifi for the electric, rough-terrain yard and sci-fi exoloader forklifts that take -lift, -material and -lit and keep their own size unless -width, -length or -height is set |
| `-tilt-angle degrees` | `-2` | mast tilt degrees (-20..20, negative tilts back) |
| `-tire-color color` |  | rubber tire color in #RRGGBB hex (empty uses style default) |
| `-width width` |  | overall vehicle width in meters (0 uses style default) |

## kiln gen mesh fortress

Generate procedural Vauban star-fort, coastal sea-fort, timber stockade, dwarven stronghold, and sci-fi shield citadel GLBs.

```sh
kiln gen mesh fortress [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | emissive brazier, shield-emitter, beacon, or banner color in #RRGGBB hex (default depends on style) |
| `-bastion-depth depth` | `4.5` | outward bastion projection depth in meters (> 0) |
| `-bastions bastions` | `5` | number of corner bastions or casemate bays (3..12) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-radius radius` | `18` | main perimeter radius in meters (> 0) |
| `-roof-color color` |  | roof, turret, and gate color in #RRGGBB hex (default depends on style) |
| `-seed seed` | `1` | deterministic variation seed |
| `-segments segments` | `16` | radial segments for cylindrical towers, walls, and spires (6..64) |
| `-style style` | `starfort` | fortress style: starfort, seafort, stockade, stronghold, or scifi |
| `-towers` | `true` | add corner watchtowers, bartizans, or perimeter turret pylons |
| `-trim-color color` |  | rampart deck, courtyard, and trim color in #RRGGBB hex (default depends on style) |
| `-wall-color color` |  | wall masonry/concrete/timber/alloy color in #RRGGBB hex (default depends on style) |
| `-wall-height height` | `6` | curtain wall height in meters (> 0) |

## kiln gen mesh fortunebox

Generate procedural fortune-teller automaton booth, Shinto omikuji box, and steampunk oracle cabinet GLBs.

```sh
kiln gen mesh fortunebox [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall cabinet depth in meters (0 uses style default) |
| `-height height` |  | overall cabinet height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing crystal ball, marquee bulbs, and shrine lantern lights |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for slip, drapery, and clockwork variation |
| `-style style` | `automaton` | fortune cabinet style: automaton, omikuji, or oracle |
| `-width width` |  | overall cabinet width in meters (0 uses style default) |

## kiln gen mesh foundry

Generate procedural industrial foundry ladle, smelter, ingot casting bench, electric-arc furnace, dwarven magma basin, and crucible GLBs.

```sh
kiln gen mesh foundry [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` | `iron` | surface finish: iron, rusted, brick, dwarven, or industrial |
| `-ingots ingots` | `4` | number of stacked cast metal ingots (0..12) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-molten` | `true` | include glowing molten metal pool and pour stream |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform world scale multiplier (0.05..100) |
| `-seed seed` | `1` | deterministic PRNG seed for brick, charcoal, and ingot variation |
| `-style style` | `ladle` | foundry style: ladle, smelter, ingot, arc, dwarven, or crucible |

## kiln gen mesh fountain

Generate procedural architectural fountain GLB props (tiered, plaza, wall, zen, modern).

```sh
kiln gen mesh fountain [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color #RRGGBB` | `#5e6a52` | bronze, trim or bamboo accent PBR base color as #RRGGBB |
| `-height metres` | `2.2` | total fountain height in metres |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-radius metres` | `1.6` | outer basin radius in metres |
| `-seed seed` | `1` | deterministic RNG seed for subtle architectural variations |
| `-segments segments` | `20` | radial segments for lathed basins and bowls (6..128) |
| `-stone-color #RRGGBB` | `#9b968c` | stone or concrete PBR base color as #RRGGBB |
| `-style style` | `tiered` | fountain style: tiered, plaza, wall, zen, modern |
| `-tiers 1..4` | `2` | number of stacked water bowls for tiered/modern styles (1..4) |
| `-water` | `true` | include glossy translucent water pool and cascade stream submesh |
| `-water-color #RRGGBB` | `#2b7ca8` | water PBR base color as #RRGGBB |

## kiln gen mesh fountainplaza

Generate procedural civic town-square fountain plaza GLBs with tiered fountains, radial paving, curved benches, lamps, and planters.

```sh
kiln gen mesh fountainplaza [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-benches benches` | `4` | number of curved perimeter benches (0..6) |
| `-finish finish` |  | stone finish override: limestone, marble, terracotta, granite, or mossy (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lamps lamps` | `4` | number of perimeter lamps (0..6) |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform plaza scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for paving, foliage, and weathering variation |
| `-style style` | `european` | plaza style: european, courtyard, modern, fantasy, garden, or ruined |
| `-water` | `true` | include reflective water pool and arcing splash jets |

## kiln gen mesh fridge

Generate procedural refrigerator and beverage cooler GLBs (retro, modern, store, commercial, mini, abandoned).

```sh
kiln gen mesh fridge [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | exterior finish color: steel, mint, red, cream, black, or rusted (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include interior lighting, backlit marquee, or digital display glow |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | open fraction, 0 or 1: swing door open to reveal interior shelves and stocked drinks/food |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for stocked items and weathering variation |
| `-style style` | `retro` | refrigerator style: retro, modern, store, commercial, mini, or abandoned |

## kiln gen mesh fruitstand

Generate procedural street-market fruit stand and produce cart GLBs (market, bazaar, nightmarket).

```sh
kiln gen mesh fruitstand [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-canopy` | `true` | include overhead striped canvas, woven awning, or tarpaulin canopy |
| `-depth depth` |  | overall stall depth in meters (0 uses style default) |
| `-height height` |  | overall canopy height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate bare string bulbs under the canopy |
| `-o file` |  | output GLB file (required) |
| `-produce` | `true` | populate bins, baskets, and crates with procedural fruit piles |
| `-props` | `true` | include hanging brass scale, chalkboard sign, spice sacks, or vinyl banner |
| `-seed seed` | `1` | deterministic PRNG seed for produce piles and crate placement |
| `-style style` | `market` | fruit stand style: market, bazaar, or nightmarket |
| `-width width` |  | overall stall width in meters (0 uses style default) |

## kiln gen mesh fuelpump

Generate procedural gas station fuel pump and EV charger GLBs (retro, modern, ev).

```sh
kiln gen mesh fuelpump [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base` | `true` | include concrete protective island curb base and safety bollards |
| `-depth meters` |  | optional target depth along Z in meters (0 uses style default) |
| `-height meters` |  | optional target height along Y in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing backlit price/charge readout display, grade buttons, and marquee crown globe |
| `-material preset` |  | material finish preset: enamel, industrial, cyber, weathered, or clean (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for hose drape variation and readout accents |
| `-style style` | `retro` | fuel pump style: retro (1950s chrome glass-globe), modern (multi-grade digital dispenser), or ev (sci-fi EV/hydrogen fast charger) |
| `-width meters` |  | optional target width along X in meters (0 uses style default) |

## kiln gen mesh fueltanker

Generate procedural highway fuel tanker semi-trailer, military airfield aviation-fuel bowser, and sci-fi cryo-propellant sphere hauler GLBs.

```sh
kiln gen mesh fueltanker [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` |  | overall tanker height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall tanker length in meters (0 uses style default) |
| `-lit` |  | enable emissive marker, clearance, tail, and hazard warning lights |
| `-material preset` | `auto` | tank shell material preset: auto, stainless, painted, olive, cryo, or weathered |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for valve, gauge, and hardware variation |
| `-style style` | `highway` | fuel tanker style: highway, airfield, or cryo |
| `-width width` |  | overall tanker width in meters (0 uses style default) |

## kiln gen mesh fume

Generate procedural laboratory fume hood, cleanroom glovebox, biosafety cabinet, and industrial exhaust hood GLBs.

```sh
kiln gen mesh fume [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | surface finish: clinical, gray, steel, weathered, or scifi (empty uses style default) |
| `-glassware` | `true` | populate interior workdeck with flasks, beakers, and reagent bottles |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include lit interior fluorescent, UV, or containment task light |
| `-o file` |  | output GLB file (required) |
| `-sash height` | `0.35` | vertical glass sash open height in 0.0..1.0 |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for glassware placement and detail variation |
| `-style style` | `hood` | containment style: hood, glovebox, biosafety, industrial, scifi, or abandoned |

## kiln gen mesh furnace

Generate procedural survival stone smelter, brick kiln, blast furnace, crucible, or dwarven furnace GLB stations.

```sh
kiln gen mesh furnace [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color #RRGGBB` | `#6f6a63` | primary stone, brick, or steel body sRGB #RRGGBB color |
| `-fire-color #RRGGBB` | `#ff5a14` | glowing molten core and embers sRGB #RRGGBB color |
| `-height height` | `2.2` | overall furnace height in metres (\[0.5, 12.0\]) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate glowing emissive molten core and coals inside the firebox |
| `-metal-color #RRGGBB` | `#34383f` | iron trim, bands, pipes, and grate sRGB #RRGGBB color |
| `-o file` |  | output GLB file (required) |
| `-radius radius` | `0.75` | base furnace radius in metres (\[0.2, 5.0\]) |
| `-seed seed` | `1` | deterministic RNG seed for organic stone, brick, and coal variation |
| `-style style` | `stone` | furnace style: stone, kiln, blast, crucible, or dwarven |

## kiln gen mesh furniture

Generate procedural game interior furniture pieces across medieval, modern, scifi, and tavern styles.

```sh
kiln gen mesh furniture [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-piece piece` | `table` | furniture piece: table, chair, bed, bookshelf, desk, cabinet, couch, lamp, or rug |
| `-scale factor` | `1` | uniform scale factor applied to the furniture piece |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `medieval` | visual style: medieval, modern, scifi, or tavern |

## kiln gen mesh fuseboxwall

Generate procedural wall electrical breaker and fuse box GLBs (industrial, residential, rusty).

```sh
kiln gen mesh fuseboxwall [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.22` | enclosure depth in meters (> 0) |
| `-height height` | `0.68` | enclosure height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | enable glowing live-power pilot lamp and internal bus indicator |
| `-material preset` | `auto` | enclosure finish preset: auto, enamel, steel, olive, or rust |
| `-o file` |  | output GLB file (required) |
| `-open opening` |  | hinged front access door opening fraction (0..1) |
| `-seed seed` | `1` | deterministic PRNG seed for breaker toggles, fuse slots, and conduit layout |
| `-style style` | `industrial` | fuse box style: industrial, residential, or rusty |
| `-width width` | `0.48` | enclosure width in meters (> 0) |

## kiln gen mesh gachapon

Generate procedural Japanese gachapon capsule-toy dispenser and gumball machine GLBs (bank, single, gumball, triple, mini, cyber).

```sh
kiln gen mesh gachapon [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-capsules capsules` | `14` | visible prize capsules or gumballs per hopper (6..24) |
| `-color color` |  | cabinet color theme: white, red, yellow, pink, blue, or cyber (empty uses style default) |
| `-cols columns` | `3` | side-by-side gacha columns (1..4) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale multiplier` | `1` | uniform scale multiplier (0.05..20) |
| `-seed seed` | `1` | deterministic PRNG seed for capsule packing and dial variation |
| `-style style` | `bank` | dispenser style: bank, single, gumball, triple, mini, or cyber |

## kiln gen mesh galleon

Generate procedural Age-of-Sail tall ship galleon GLBs (pirate, royal, treasure).

```sh
kiln gen mesh galleon [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | overall ship length in metres (0 = style default) |
| `-height metres` |  | overall ship mast height in metres (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive stern cabin gallery windows and ornate stern lanterns |
| `-o file` |  | output GLB file (required) |
| `-sail factor` | `0.8` | sail billow and deploy factor in \[0.0, 1.0\] |
| `-seed seed` | `1` | deterministic variation seed |
| `-style style` | `pirate` | galleon style: pirate, royal, or treasure |
| `-width metres` |  | overall ship beam and yardarm width in metres (0 = style default) |

## kiln gen mesh gantrybridge

Generate procedural industrial overhead catwalk, highway truss sign gantry, and sci-fi hangar boarding gantry bridge GLBs (catwalk, highway, hangar).

```sh
kiln gen mesh gantrybridge [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` |  | clearance height to deck underside in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable overhead floodlight pods, sign illuminators, and warning beacons |
| `-material preset` | `galvanized` | steel surface preset: galvanized, weathered, painted, or titanium |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for sign layouts, conduit runs, and fixture details |
| `-span span` |  | bridge clear span along X in meters (0 uses style default) |
| `-style style` | `catwalk` | gantry bridge style: catwalk, highway, or hangar |
| `-width width` |  | bridge deck width along Z in meters (0 uses style default) |

## kiln gen mesh gantrycrane

Generate procedural factory overhead rail gantry crane GLBs.

```sh
kiln gen mesh gantrycrane [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `14` | track wheelbase depth in meters (4.0..60.0) |
| `-height height` | `28` | overall crane height in meters (5.0..90.0) |
| `-hoist drop` | `0.35` | spreader or hook drop fraction (0.0 raised .. 1.0 lowered) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing red apex aviation warning beacons and downward floodlights |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for structural detail variation |
| `-style style` | `factory` | gantry crane style: factory (the seaport and rtg styles moved to kiln gen mesh harborcrane -style seaport and yard-rtg) |
| `-trolley position` | `0.5` | trolley horizontal position along boom or bridge (0.0..1.0) |
| `-width width` | `18` | portal span width in meters (4.0..80.0) |

## kiln gen mesh garagedoor

Generate procedural residential sectional, commercial roll-up, and industrial glazed garage door GLBs.

```sh
kiln gen mesh garagedoor [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bollards` | `true` | include yellow steel protective bollard posts flanking the jambs |
| `-depth depth` | `0.65` | wall surround and housing depth in meters (0.30..2.50) |
| `-height height` | `2.7` | clear bay height in meters (2.0..6.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable backlit exterior keypad, photo-eye LEDs, and glowing bay status indicator |
| `-material material` | `default` | surface material preset: default, white, galvanized, charcoal, cedar, firehouse, or weathered |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | raised or rolled door opening fraction in \[0.0, 1.0\] (0 = closed, 1 = fully open) |
| `-seed seed` | `1` | deterministic PRNG seed for panel, slat, and hardware variation |
| `-style style` | `sectional` | garage door style: sectional, rollup, or glazed |
| `-width width` | `3.6` | clear bay width in meters (2.0..8.0) |

## kiln gen mesh garbage

Generate procedural municipal garbage truck, recycling truck, street sweeper, and roll-off hauler GLBs (rearloader, frontloader, recycling, sweeper, rolloff, rear-compactor, front-dumpster, sideloader).

```sh
kiln gen mesh garbage [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-active` |  | with -style rear-compactor, front-dumpster or sideloader, deploy the rear hopper blade, front forks or side grabber arm |
| `-arm-angle angle` | `15` | compactor blade, fork arm, grabber, or brush angle in degrees (-30..120) |
| `-body-color color` |  | painted compactor body or skip-bin PBR base color in #RRGGBB hex (empty uses style default) |
| `-cab-color color` |  | painted cab PBR base color in #RRGGBB hex (empty uses style default) |
| `-glass-color color` |  | tinted cab glass PBR base color in #RRGGBB hex (empty uses style default) |
| `-height height` | `3.3` | overall vehicle height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `8.4` | overall vehicle length in meters (> 0) |
| `-light-color color` |  | emissive roof beacon and work-light color in #RRGGBB hex (empty uses style default) |
| `-lit` | `true` | with -style rear-compactor, front-dumpster or sideloader, light the headlights, taillights and amber roof strobe beacons |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for hardware detail variation |
| `-segments segments` | `18` | radial segments for wheels, cylinders, and beacons (8..64) |
| `-steel-color color` |  | dark steel chassis, hydraulics, and rails PBR base color in #RRGGBB hex (empty uses style default) |
| `-style style` | `rearloader` | vehicle style: rearloader, frontloader, recycling, sweeper, or rolloff, or rear-compactor, front-dumpster, or sideloader for the 3-axle rear-loading refuse compactor, front-loading dumpster fork truck and automated side-arm truck, which take -active and -lit and keep their own size unless -width, -length or -height is set |
| `-tailgate-angle angle` |  | rear hopper tailgate or roll-off tilt angle in degrees (0..75) |
| `-tire-color color` |  | heavy rubber tire PBR base color in #RRGGBB hex (empty uses style default) |
| `-wheel-radius radius` | `0.52` | truck wheel outer radius in meters (> 0) |
| `-width width` | `2.5` | overall vehicle width in meters (> 0) |

## kiln gen mesh gargoyle

Generate procedural gothic stone gargoyle statue, waterspout grotesque, winged sentinel, gatepost guardian, awakened boss, corbel bust, and gargoyle perch GLBs.

```sh
kiln gen mesh gargoyle [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | target overall depth along Z in metres with horned, chimera, mossy-abbey (0 uses style default) |
| `-finish finish` | `limestone` | stone/metal finish: limestone, granite, mossy, obsidian, or bronze |
| `-height metres` |  | target overall height along Y in metres with horned, chimera, mossy-abbey (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | include glowing sentinel eyes and rune accents, or glowing eye sockets and corbel lantern with horned, chimera, mossy-abbey |
| `-moss` |  | include weathered moss caps on plinth and shoulders |
| `-o file` |  | output GLB file (required) |
| `-scale float` | `1` | uniform scale multiplier (0.1..20) |
| `-seed seed` | `1` | deterministic PRNG seed for weathering and organic variation |
| `-style style` | `perched` | gargoyle style: perched, waterspout, winged, guardian, awakened, bust, or one of horned, chimera, mossy-abbey, the horned perch, dragon-chimera parapet waterspout and mossy abbey statue sized by -width, -depth and -height |
| `-width metres` |  | target overall width along X in metres with horned, chimera, mossy-abbey (0 uses style default) |
| `-wings factor` | `0.65` | wing opening factor from 0 (folded) to 1 (wide open) with horned, chimera, mossy-abbey; the other styles take -wingspan |
| `-wingspan float` | `1` | wing spread multiplier (0.6..1.8) |

## kiln gen mesh gasmask

Generate procedural tactical, vintage GP-5, industrial, plague-doctor, sci-fi, and display-stand gas mask GLBs.

```sh
kiln gen mesh gasmask [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-filters canisters` | `2` | number of filter canisters: 1 or 2 (default 1 for vintage, 2 for others) |
| `-hose` |  | include corrugated breathing hose (default true for vintage, false for others) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale factor` | `1` | uniform scale factor (> 0, \<= 100) |
| `-seed seed` | `1` | deterministic PRNG seed for hardware variation |
| `-style style` | `tactical` | gas mask style: tactical, vintage, industrial, plague, scifi, or stand |
| `-tint tint` | `smoke` | eye lens tint: clear, amber, smoke, green, or cyber |

## kiln gen mesh gasstation

Generate procedural roadside gas station canopy and refueling island GLBs (modern, retro, outpost).

```sh
kiln gen mesh gasstation [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height meters` | `5.6` | overall canopy roofline height along Y in meters (3.8..10.0) |
| `-islands islands` | `2` | number of refueling pump islands under the canopy (1..3) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length meters` | `18` | overall canopy span length along X in meters (8.0..48.0) |
| `-lit` | `true` | enable recessed under-canopy LED fixtures, fascia strip lighting, and pump display glow |
| `-material preset` |  | colorway preset: standard, corporate, desert, or weathered (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for fixture and accessory variation |
| `-style style` | `modern` | gas station canopy style: modern, retro, or outpost |
| `-width meters` | `10` | overall canopy drive-through width along Z in meters (5.0..28.0) |

## kiln gen mesh gatehouse

Generate a procedural multi-material castle, drawbridge, palisade, eastern, or sci-fi gatehouse GLB.

```sh
kiln gen mesh gatehouse [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-gate-color #RRGGBB` |  | optional portcullis/drawbridge/door sRGB #RRGGBB colour override |
| `-height metres` | `8.5` | tower parapet height in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open factor` | `0.5` | gate/portcullis/drawbridge opening factor in \[0, 1\] (0 = sealed shut, 1 = fully open) |
| `-seed seed` |  | deterministic stone/timber variation seed (0 = canonical) |
| `-style style` | `castle` | gatehouse style: castle, drawbridge, palisade, eastern, or scifi |
| `-trim-color #RRGGBB` |  | optional iron/roof/accent trim sRGB #RRGGBB colour override |
| `-wall-color #RRGGBB` |  | optional masonry/log/pylon wall sRGB #RRGGBB colour override |
| `-width metres` | `10` | overall gatehouse span in metres (> 0) |

## kiln gen mesh gazebo

Generate procedural Victorian park gazebo, East-Asian tea pavilion, classical stone rotunda, wooden garden pergola, and park bandstand GLBs.

```sh
kiln gen mesh gazebo [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` |  | structure base color in #RRGGBB hex (empty uses style default) |
| `-floor-color color` |  | floor deck base color in #RRGGBB hex (empty uses style default) |
| `-height height` | `4.2` | total structure height to roof peak in meters (1.8..15.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-radius radius` | `2.4` | outer pavilion radius in meters (0.8..12.0) |
| `-railings` | `true` | include perimeter balustrade railings with an open front entry |
| `-roof-color color` |  | roof/canopy base color in #RRGGBB hex (empty uses style default) |
| `-sides sides` |  | polygonal column sides (4..12; 0 uses style default: 8 for victorian/rotunda/bandstand, 6 for pavilion, 4 for pergola) |
| `-style style` | `victorian` | gazebo style: victorian, pavilion, rotunda, pergola, or bandstand |

## kiln gen mesh gear

Generate procedural spur, spoked, helical, bevel, and sprocket mechanical gear GLBs.

```sh
kiln gen mesh gear [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bore ratio` | `0.2` | central axle bore ratio of pitch radius (0.05..0.5) |
| `-gear-color color` | `#b8924a` | gear body PBR base color in #RRGGBB hex |
| `-hub-color color` | `#464c56` | axle hub PBR base color in #RRGGBB hex |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-radius radius` | `0.5` | pitch radius in meters (> 0) |
| `-skew angle` | `20` | helical tooth twist angle in degrees for helical style (-45..45) |
| `-spokes spokes` | `5` | number of radial spokes for spoked and sprocket styles (3..8) |
| `-style style` | `spur` | gear style: spur, spoked, helical, bevel, or sprocket |
| `-teeth teeth` | `16` | number of gear teeth (6..64) |
| `-thickness thickness` | `0.14` | face width thickness in meters (> 0) |

## kiln gen mesh gem

Generate procedural gemstone and RPG crystal pickup GLBs (brilliant, emerald, rupee, bipyramid, cabochon).

```sh
kiln gen mesh gem [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cut cut` | `brilliant` | gemstone cut: brilliant, emerald, rupee, bipyramid, or cabochon |
| `-facets facets` | `12` | radial facets count for brilliant, bipyramid, or cabochon (6..32) |
| `-gem-color color` |  | optional gemstone color override in #RRGGBB hex |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | add subtle emissive inner glow for RPG pickup visibility |
| `-metal-color color` |  | optional metallic setting color override in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-radius radius` | `0.15` | gemstone outer radius in meters (> 0) |
| `-setting` |  | add a metallic bezel and claw-prong setting around the girdle |

## kiln gen mesh generator

Generate a procedural diesel, portable, transformer, steam dynamo, or sci-fi fusion power generator GLB, or a skid-diesel, outrigger-fusion or roll-cage generator pod.

```sh
kiln gen mesh generator [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color #RRGGBB` |  | optional sRGB #RRGGBB override for the painted housing/engine/armor material |
| `-depth depth` | `0.95` | with -style skid-diesel, outrigger-fusion or roll-cage, overall generator pod depth in meters (> 0) |
| `-frame-color #RRGGBB` |  | optional sRGB #RRGGBB override for the structural frame/skid/muffler material |
| `-glow-color #RRGGBB` |  | optional sRGB #RRGGBB override for the emissive indicator/worklight/core material |
| `-height height` | `1.25` | with -style skid-diesel, outrigger-fusion or roll-cage, overall generator pod height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate status LEDs, floodlights, firebox, or fusion energy core |
| `-material preset` |  | with -style skid-diesel, outrigger-fusion or roll-cage, material preset: olive, desert, safety, scifi, or weathered (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-scale float` | `1` | overall uniform scale multiplier in \[0.5, 2.0\] |
| `-seed seed` | `1` | with -style skid-diesel, outrigger-fusion or roll-cage, deterministic PRNG seed for control switch, gauge, and hardware variation |
| `-style string` | `diesel` | generator style: diesel, portable, transformer, steam, or fusion, or skid-diesel, outrigger-fusion or roll-cage for the skid-mounted military diesel, armored fusion pod on hydraulic outriggers and roll-cage construction generator pods, which take -material, -width, -depth, -height and -seed and default to 1.6 x 0.95 x 1.25 m |
| `-width width` | `1.6` | with -style skid-diesel, outrigger-fusion or roll-cage, overall generator pod width in meters (> 0) |

## kiln gen mesh glassblower

Generate procedural artisan glassblowing glory-hole furnace, marver bench, and blowpipe rack GLBs (studio, venetian, bench).

```sh
kiln gen mesh glassblower [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | target footprint depth in meters (0 uses style default; otherwise 0.4..12.0) |
| `-height height` |  | target overall height in meters (0 uses style default; otherwise 0.4..12.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing molten furnace chamber and hot glass gathers |
| `-o file` |  | output GLB file (required) |
| `-pipes count` | `3` | number of steel blowpipes on rack/rest count (0..8) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle vessel and prop variation |
| `-style style` | `studio` | glassblowing station style: studio, venetian, or bench |
| `-width width` |  | target footprint width in meters (0 uses style default; otherwise 0.4..12.0) |

## kiln gen mesh glider

Generate procedural sailplane, hang glider, RPG wind paraglider, Da Vinci ornithopter, sci-fi exo-glider, competition sailplane, vintage primary glider, or hang-glider trike GLBs.

```sh
kiln gen mesh glider [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | accent stripe, trim, ribbon, or brass color in #RRGGBB hex (empty uses style default) |
| `-bank angle` |  | with -style competition, vintage or trike, wing bank roll angle in degrees (-15..15) |
| `-dihedral degrees` | `4` | wing dihedral angle in degrees (-20..40) |
| `-frame-color color` |  | structural frame, spar, or wood color in #RRGGBB hex (empty uses style default) |
| `-glass-color color` |  | tinted canopy or visor glass color in #RRGGBB hex (empty uses style default) |
| `-glow-color color` |  | emissive sci-fi plasma wing and thruster color in #RRGGBB hex (empty uses style default) |
| `-height height` |  | with -style competition, vintage or trike, overall height in metres (0 uses the style's own) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length meters` |  | overall length in meters (0 uses style default, otherwise 0.3..25.0) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle aerodynamic and cloth variation |
| `-segments segments` | `20` | radial and airfoil subdivision segments (8..64) |
| `-style style` | `sailplane` | glider style: sailplane, hangglider, rpg, davinci, or scifi, or competition, vintage, or trike for the fiberglass competition sailplane, 1930s wooden primary glider and flex-wing hang-glider trike, which take -height and -bank |
| `-sweep-angle degrees` | `12` | wing sweep angle in degrees (-15..55) |
| `-wing-color color` |  | primary wing or armor color in #RRGGBB hex (empty uses style default) |
| `-winglets` | `true` | add upturned winglets, tip fins, or wingtip flourishes |
| `-wingspan meters` |  | overall wingspan in meters (0 uses style default, otherwise 0.5..40.0) |

## kiln gen mesh globe

Generate grounded antique desk/floor globes, armillary spheres, orreries, and holo-planet GLBs.

```sh
kiln gen mesh globe [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-globe-color color` |  | globe sphere base color in #RRGGBB hex (default depends on style) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | illuminate emissive planet/sun material (defaults true for holo and orrery) |
| `-metal-color color` |  | metal ring/hardware base color in #RRGGBB hex (default depends on style) |
| `-o file` |  | output GLB file (required) |
| `-radius radius` |  | globe sphere radius in meters (0 uses style default: 0.16 desk/armillary, 0.28 floor/orrery/holo) |
| `-stand-color color` |  | stand/pedestal base color in #RRGGBB hex (default depends on style) |
| `-style style` | `desk` | globe prop style: desk, floor, armillary, orrery, or holo |
| `-tilt tilt` | `23.5` | axial tilt in degrees (0..45) |

## kiln gen mesh goatable

Generate procedural East-Asian Go/Weiqi board tables (floor goban, scholar courtyard table, and tournament table).

```sh
kiln gen mesh goatable [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.95` | overall footprint depth along Z in meters (> 0) |
| `-height height` | `0.36` | board or tabletop height along +Y in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for mid-game stone layout and subtle placement variation |
| `-stones` | `true` | include mid-game black & white biconvex Go stones and stone bowls |
| `-style style` | `goban` | Go table style: goban, scholar, or tournament |
| `-width width` | `1.1` | overall footprint width along X in meters (> 0) |

## kiln gen mesh golempedestal

Generate procedural fantasy golem pedestal, clockwork automaton cradle, and arcane construct dais GLBs (stone, clockwork, arcane).

```sh
kiln gen mesh golempedestal [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-awakened` | `true` | enable glowing rune/power core emission and active construct posture |
| `-depth depth` | `3.2` | overall pedestal depth in meters (> 0) |
| `-height height` | `3.8` | overall construct and pedestal height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-pillars pillars` | `4` | flanking ward-stone pillars, restraint arms, or obelisk anchor pillars (0..8) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle weathered stone, gear, and rune variation |
| `-style style` | `stone` | pedestal style: stone, clockwork, or arcane |
| `-tiers tiers` | `3` | stepped plinth or concentric ring tiers count (1..6) |
| `-width width` | `3.2` | overall pedestal width in meters (> 0) |

## kiln gen mesh golf

Generate procedural golf course putting green, club bag, tee box, driving range bay, and minigolf obstacle GLBs.

```sh
kiln gen mesh golf [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-balls balls` | `3` | number of golf balls placed on green, tee, or tray (0..24) |
| `-bunker` | `true` | include sand bunker rim or sand hazard detail |
| `-clubs clubs` | `10` | number of clubs loaded in golf bags (1..14) |
| `-color theme` | `classic` | color theme: classic, resort, pro, or retro |
| `-flag-height height` | `2.15` | flagstick height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for contour, ball, and prop variation |
| `-style style` | `green` | golf prop style: green, bag, teebox, range, or minigolf; kiln gen mesh golfcart makes golf carts |

## kiln gen mesh golfcart

Generate procedural electric golf cart, utility maintenance buggy, and 4-seater resort shuttle GLBs.

```sh
kiln gen mesh golfcart [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall cart depth (length) in meters (0 uses style default) |
| `-height height` |  | overall cart height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive headlights, taillights, and utility roof beacon |
| `-o file` |  | output GLB file (required) |
| `-roof` | `true` | include canopy roof, struts, and split windshield |
| `-seed seed` | `1` | deterministic PRNG seed for club angles and minor wear variation |
| `-style style` | `course` | golf cart style: course, utility, or shuttle |
| `-width width` |  | overall cart width in meters (0 uses style default) |

## kiln gen mesh gondolaboat

Generate procedural Venetian canal gondola GLBs (classic, felze, festival, venetian).

```sh
kiln gen mesh gondolaboat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | with -style venetian, emissive cabin lamp, bow lantern, or nav-strip color in #RRGGBB hex |
| `-body-color color` |  | with -style venetian, painted cabin or lacquered hull color in #RRGGBB hex |
| `-depth depth` |  | overall hull depth (length) in meters (0 uses style default) |
| `-glass-color color` |  | with -style venetian, tinted glass color in #RRGGBB hex |
| `-height height` |  | overall gondola height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate ornate bow brass lantern and festival lamps with emissive glow |
| `-metal-color color` |  | with -style venetian, brushed steel hanger, ferro, or carriage color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-seats seats` |  | with -style venetian, passenger seats count (0 uses the style's own, otherwise 2..32) |
| `-seed seed` | `1` | deterministic PRNG seed for plank, tuft, and tassel micro-variation |
| `-segments segments` | `20` | with -style venetian, radial and hull curve segments (8..64) |
| `-style style` | `classic` | Venetian gondola style: classic, felze, or festival, or venetian for the black lacquered canal boat that takes -seats, -segments and the color flags instead of -lit |
| `-trim-color color` |  | with -style venetian, trim, upholstery, or beltline color in #RRGGBB hex |
| `-width width` |  | overall hull beam width in meters (0 uses style default) |

## kiln gen mesh gondolalift

Generate procedural aerial gondola lift cabin GLBs (alpine, egg, urban, red-alpine, tramway, vintage, scifi).

```sh
kiln gen mesh gondolalift [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | with -style red-alpine, tramway, vintage or scifi, emissive cabin lamp, bow lantern, or nav-strip color in #RRGGBB hex |
| `-body-color color` |  | with -style red-alpine, tramway, vintage or scifi, painted cabin or lacquered hull color in #RRGGBB hex |
| `-cable-length length` |  | with -style red-alpine, tramway, vintage or scifi, length of the overhead haul rope or guideway in meters (0 uses the style's own) |
| `-depth depth` | `2` | overall cabin depth along Z in meters (0.8..8.0) |
| `-glass-color color` |  | with -style red-alpine, tramway, vintage or scifi, tinted glass color in #RRGGBB hex |
| `-hanger-height height` |  | with -style red-alpine, tramway, vintage or scifi, suspension height of the hanger above the cabin roof in meters (0 uses the style's own) |
| `-height height` | `4.4` | overall cabin and hanger height along Y in meters (1.5..10.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | illuminate interior dome light and exterior marker LEDs |
| `-metal-color color` |  | with -style red-alpine, tramway, vintage or scifi, brushed steel hanger, ferro, or carriage color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | open fraction, 0 or 1: slide bi-parting cabin doors open |
| `-seats seats` |  | with -style red-alpine, tramway, vintage or scifi, passenger seats count (0 uses the style's own, otherwise 2..32) |
| `-seed seed` | `1` | deterministic PRNG seed for interior strap and detail variation |
| `-segments segments` | `20` | with -style red-alpine, tramway, vintage or scifi, radial and hull curve segments (8..64) |
| `-style style` | `alpine` | gondola cabin style: alpine, egg, or urban, or red-alpine, tramway, vintage, or scifi for the Alpine cable car, sky tram, vintage ropeway car and sci-fi sky pod hung from a haul rope, which keep their own size unless -width, -depth or -height is set, take -height as the cabin's height without the hanger and take -hanger-height, -cable-length, -seats, -segments and the color flags instead of -open and -lit |
| `-trim-color color` |  | with -style red-alpine, tramway, vintage or scifi, trim, upholstery, or beltline color in #RRGGBB hex |
| `-width width` | `2.2` | overall cabin width along X in meters (0.8..8.0) |

## kiln gen mesh gong

Generate procedural East-Asian temple, dojo, symphonic, gamelan, tabletop, and war gong GLBs.

```sh
kiln gen mesh gong [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-boss` | `true` | raise a hammered central dome boss (false for flat tam-tam face) |
| `-finish finish` | `bronze` | gong metal finish: bronze, gold, aged, lacquer, or iron |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mallet` | `true` | include padded felt and wood striking mallet |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for hammered surface and cord variation |
| `-style style` | `temple` | gong style: temple, dojo, symphonic, gamelan, tabletop, or war |
| `-tassels` | `true` | include hanging crimson silk frame tassels |

## kiln gen mesh grader

Generate procedural 6-wheel motor grader GLBs (road, mining, snow) with arched gooseneck beam, rotating moldboard blade, rear ripper, and panoramic cab.

```sh
kiln gen mesh grader [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blade angle` | `22` | center moldboard blade yaw angle in degrees (-45..45) |
| `-depth depth` | `9.2` | overall vehicle depth (length) in meters (> 0) |
| `-height height` | `3.4` | overall vehicle height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate headlights, cab floodlights, and amber roof warning beacon |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for tire lug, bolt, and detail variation |
| `-style style` | `road` | grader style: road, mining, or snow |
| `-width width` | `3.6` | overall footprint width in meters (> 0) |

## kiln gen mesh grainmill

Generate procedural medieval millstone, rotary quern, and cast-iron roller grain mill GLBs.

```sh
kiln gen mesh grainmill [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall footprint depth in meters (0 uses style default; range 0.4..6.0) |
| `-height height` |  | overall height in meters (0 uses style default; range 0.4..6.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-props` | `true` | include canvas flour sacks, wooden scoop, grain bowl, and spilled flour dust |
| `-seed seed` | `1` | deterministic PRNG seed for flour sack posture and prop placement variation |
| `-style style` | `millstone` | grain mill style: millstone, quern, or roller |
| `-width width` |  | overall footprint width in meters (0 uses style default; range 0.4..6.0) |

## kiln gen mesh gramophone

Generate procedural antique gramophone and phonograph GLBs (victorian, cylinder, victrola, portable, steampunk).

```sh
kiln gen mesh gramophone [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base-height height` | `0.18` | plinth or cabinet height in meters (> 0) |
| `-base-width width` | `0.36` | plinth or cabinet width in meters (> 0) |
| `-brass-color color` | `#d4a63a` | horn, tonearm, crank, and hardware color in #RRGGBB hex |
| `-crank-angle angle` | `35` | side wind-up crank angle in degrees |
| `-felt-color color` | `#1d5e3a` | turntable felt mat and acoustic cloth color in #RRGGBB hex |
| `-horn-flutes flutes` | `8` | number of morning-glory horn flutes (0..24) |
| `-horn-length length` | `0.48` | acoustic horn length in meters (> 0) |
| `-horn-radius radius` | `0.22` | acoustic horn bell mouth radius in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-label-color color` | `#b82028` | record center paper label and emblem color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle prop variation |
| `-segments segments` | `24` | radial lathe and cylinder segments (8..64) |
| `-style style` | `victorian` | gramophone style: victorian, cylinder, victrola, portable, or steampunk |
| `-vinyl-color color` | `#141418` | 78-RPM shellac record or wax cylinder color in #RRGGBB hex |
| `-wood-color color` | `#5c2e16` | plinth wood or suitcase leatherette color in #RRGGBB hex |

## kiln gen mesh granary

Generate procedural agricultural granary storehouse GLBs (staddle, takayuka, corncrib).

```sh
kiln gen mesh granary [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional footprint depth in metres (0 uses style default) |
| `-height metres` |  | optional overall ridge height in metres (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-props` | `true` | include exterior grain sacks, rice bales, or corn crates |
| `-roof string` |  | optional roof covering override: thatch, tile, or metal (empty uses style default) |
| `-scale scale` | `1` | uniform output scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for structural and prop variation |
| `-style style` | `staddle` | granary style: staddle, takayuka, or corncrib |
| `-width metres` |  | optional footprint width in metres (0 uses style default) |

## kiln gen mesh grandfatherclock

Generate procedural longcase pendulum grandfather clock GLBs with chime weights and moonphase dial (colonial, gothic, modern, georgian, gothic-mansion, steampunk).

```sh
kiln gen mesh grandfatherclock [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.34` | cabinet depth in meters (0.15..1.5; 0 for the style default or 0.22..0.90 with georgian, gothic-mansion, steampunk) |
| `-height height` | `2.15` | overall height in meters (0.8..5.0; 0 for the style default or 1.40..4.20 with georgian, gothic-mansion, steampunk) |
| `-hour hour` | `10` | clock hour hand position (0..12; default 10.15 with georgian, gothic-mansion, steampunk) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable warm backlit dial and interior cabinet glow |
| `-minute minute` | `10` | clock minute hand position (0..60) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for weight heights and moonphase angle |
| `-style style` | `colonial` | grandfather clock style: colonial, gothic, modern, or one of georgian, gothic-mansion, steampunk, the Georgian mahogany, Gothic mansion and steampunk observatory tall-case clocks |
| `-swing swing` | `0.25` | pendulum swing deflection (-1..1), or angle in degrees (-15..15, default 8) with georgian, gothic-mansion, steampunk |
| `-width width` | `0.56` | cabinet width in meters (0.25..2.0; 0 for the style default or 0.35..1.40 with georgian, gothic-mansion, steampunk) |

## kiln gen mesh grandpiano

Generate procedural concert, salon baby, and antique Victorian grand piano GLBs with articulated lid and pianist bench.

```sh
kiln gen mesh grandpiano [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bench` | `true` | include tufted pianist bench in front of keyboard |
| `-depth metres` |  | piano length from keybed to tail in metres (0 uses style default) |
| `-height metres` |  | closed piano height in metres (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lid fraction` | `0.75` | hinged lid prop fraction in \[0, 1\] (0=closed, 1=45 deg full stick) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for sheet music and micro variation |
| `-style style` | `concert` | grand piano style: concert, salon, or antique |
| `-width metres` |  | piano body width in metres (0 uses style default) |

## kiln gen mesh grapple

Generate procedural grappling hook and grapple launcher prop GLBs (medieval, launcher, ninja, steampunk, scifi, boarding).

```sh
kiln gen mesh grapple [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-deployed` | `true` | open/spread grapple prongs (false folds prongs compactly) |
| `-finish finish` |  | material finish: iron, tactical, brass, scifi, or weathered (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-prongs int` |  | number of grapple flukes/prongs (3..5; 0 uses style default) |
| `-rope` | `true` | include coiled climbing rope or tether cable |
| `-scale scale` | `1` | uniform prop scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle coil and craft variation |
| `-style style` | `medieval` | grapple style: medieval, launcher, ninja, steampunk, scifi, or boarding |

## kiln gen mesh grass

Generate procedural game grass, wheat, fern, wildflower or moss clumps with optional wind weights.

```sh
kiln gen mesh grass [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blades N` |  | blade, stalk, frond or leaf count N (3-256; 0 uses style default, 18 for tuft) |
| `-color #rrggbb` |  | foliage material base sRGB #rrggbb color (empty uses style default) |
| `-droop factor` |  | blade arch and gravity droop factor (>= 0; omit for style default) |
| `-flower-color #rrggbb` |  | blossom material base sRGB #rrggbb color for the flower style (empty uses style default) |
| `-height metres` |  | clump height in metres (0 uses style default, 0.45 for tuft) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required for single-style export) |
| `-out-dir directory` |  | output directory for -style kit batch export |
| `-radius metres` |  | clump footprint radius in metres (0 uses style default, 0.25 for tuft) |
| `-seed seed` | `1` | deterministic RNG seed |
| `-style style` | `tuft` | groundcover style: tuft, wheat, fern, flower, moss, or kit (all 5 styles) |
| `-width metres` |  | blade or frond width in metres (0 scales with style and height) |
| `-wind-colors` |  | write wind weights into COLOR\_0 (R=root-to-tip bend, G=per-blade phase, B=root occlusion, A=1), which viewers multiply into the base color |

## kiln gen mesh grave

Generate procedural Gothic cemetery tombstones, Celtic crosses, obelisks, sarcophagi and burial mounds as GLB.

```sh
kiln gen mesh grave [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height meters` | `1.2` | total monument height in meters |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mound` |  | add an earthy burial mound and stone border curb submesh |
| `-mound-color #RRGGBB` | `#4b4335` | burial mound sRGB #RRGGBB color |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic RNG seed for chipping and weathering |
| `-stone-color #RRGGBB` | `#7a7d78` | carved stone sRGB #RRGGBB color |
| `-style style` | `headstone` | monument style: headstone, cross, obelisk, sarcophagus, pointed |
| `-tilt degrees` |  | weathered lean angle in degrees (-25..25) |
| `-wear float` | `0.25` | deterministic corner chipping and weathering intensity (0..1) |
| `-width meters` | `0.65` | monument width in meters |

## kiln gen mesh graveyard

Generate procedural graveyard environment diorama GLBs (gothic, medieval, haunted, japanese, memorial).

```sh
kiln gen mesh graveyard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `12` | plot depth along Z in meters (4..60) |
| `-fence` | `true` | include perimeter wall or wrought-iron fence |
| `-gate` | `true` | include front entrance gate or archway |
| `-glow-color color` |  | emissive lantern and brazier glow color in #RRGGBB hex (default per style) |
| `-graves graves` | `12` | number of graves or headstone plots (2..64) |
| `-ground-color color` |  | earth, turf, or gravel ground color in #RRGGBB hex (default per style) |
| `-iron-color color` |  | wrought-iron fence, gate, and hardware color in #RRGGBB hex (default per style) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-leaning factor` | `0.35` | headstone weathering tilt factor (0..1) |
| `-moss-color color` |  | moss and turf accent color in #RRGGBB hex (default per style) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-segments segments` | `12` | radial and curve segments (6..32) |
| `-stone-color color` |  | headstone and monument stone color in #RRGGBB hex (default per style) |
| `-style style` | `gothic` | graveyard style: gothic, medieval, haunted, japanese, or memorial |
| `-width width` | `12` | plot width along X in meters (4..60) |

## kiln gen mesh gravitywell

Generate procedural sci-fi artificial gravity generator core, anti-grav lift pad, and singularity containment well GLBs (core, lift, singularity).

```sh
kiln gen mesh gravitywell [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-active` | `true` | include emissive graviton rings, lift beam column, and containment energy halo |
| `-depth depth` |  | overall Z-axis depth in meters (0 uses style default) |
| `-field-color color` |  | emissive graviton color: violet, cyan, amber, or #RRGGBB hex (empty uses style default) |
| `-height height` |  | overall Y-axis height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-pylons pylons` | `4` | number of radial stabilizer pylons, guardrail posts, or warning bollards (3..8) |
| `-rings rings` | `3` | number of gimbal, chevron field, or orbital rings (2..6) |
| `-seed seed` | `1` | deterministic PRNG seed for structural variation |
| `-style style` | `core` | gravity well style: core, lift, or singularity |
| `-width width` |  | overall X-axis width in meters (0 uses style default) |

## kiln gen mesh greatsword

Generate procedural two-handed greatsword, claymore, zweihander, colossal, flamberge, runeblade, and stone-pedestal hero sword GLBs.

```sh
kiln gen mesh greatsword [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blade-len length` |  | blade length in meters (0 uses style default) |
| `-finish finish` | `steel` | metal and grip finish: steel, darkiron, gilded, weathered, or arcane |
| `-fuller` | `true` | include recessed central fuller or rune channel |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | include emissive rune and edge accents |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for forged wear, runes, and stone pedestal detail |
| `-style style` | `claymore` | greatsword style: claymore, zweihander, colossal, flamberge, runeblade, or pedestal |

## kiln gen mesh greenhouse

Generate a procedural garden greenhouse, Victorian conservatory, geodesic biodome, hoop tunnel, or lean-to sunroom GLB.

```sh
kiln gen mesh greenhouse [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base-color #RRGGBB` |  | optional brick/stone/alloy base sRGB #RRGGBB material colour override |
| `-beds` | `true` | add interior raised wooden/concrete soil planter beds |
| `-depth metres` | `6` | overall structure depth along Z in metres (> 0) |
| `-frame-color #RRGGBB` |  | optional frame/mullion sRGB #RRGGBB material colour override |
| `-glass-color #RRGGBB` |  | optional glass/canopy sRGB #RRGGBB material colour override |
| `-height metres` | `3.2` | overall structure height along Y in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-style style` | `garden` | greenhouse style: garden, victorian, biodome, hoop, or leanto |
| `-width metres` | `4.2` | overall structure width along X in metres (> 0) |

## kiln gen mesh greenhousebench

Generate procedural botanical greenhouse potting and seedling bench GLBs (potting, nursery, victorian).

```sh
kiln gen mesh greenhousebench [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.7` | bench depth in meters (0.4..2.0) |
| `-height height` | `0.85` | work surface height in meters (0.5..1.4) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | include overhead LED grow-light bar with warm illumination |
| `-o file` |  | output GLB file (required) |
| `-pots int` | `6` | number of clay pots or planters (0..24) |
| `-seed seed` | `1` | deterministic PRNG seed for pot, foliage, and prop variation |
| `-style style` | `potting` | greenhouse bench style: potting, nursery, or victorian |
| `-width width` | `1.6` | bench width in meters (0.6..4.0) |

## kiln gen mesh grenade

Generate procedural hand grenade, frag, smoke, flashbang, stick, and sci-fi EMP grenade prop GLBs (pineapple, frag, smoke, flashbang, stick, scifi).

```sh
kiln gen mesh grenade [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-count int` | `1` | number of grenades arranged in a cluster or tray (1..6) |
| `-crate` |  | include an open wooden/metal ordnance box holding the grenades |
| `-finish finish` |  | surface finish: olive, tan, black, smoke, or scifi (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-pin` | `true` | include safety pull ring and cotter pin assembly |
| `-scale scale` | `1` | uniform prop scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for cluster yaw and placement variation |
| `-style style` | `pineapple` | grenade style: pineapple, frag, smoke, flashbang, stick, or scifi |

## kiln gen mesh grid

Generate a subdivided terrain or floor grid GLB with optional heightmap displacement, smoothing, perimeter skirt or solid slab base and albedo texture.

```sh
kiln gen mesh grid [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-albedo file` |  | PNG or JPEG file embedded as the material's base colour texture |
| `-base-color #RRGGBB` | `#889977` | base sRGB #RRGGBB material colour (white when -albedo is set) |
| `-base-y metres` |  | base elevation offset in metres |
| `-depth depth` | `10` | grid world Z depth centered at 0 (> 0) |
| `-height-scale metres` | `2` | maximum vertical displacement metres when -heightmap is set (>= 0) |
| `-heightmap file` |  | optional heightmap file for vertical displacement: 8/16-bit PNG or JPEG, 16-bit .r16 (Unreal) or .raw (Unity), float .r32, or elevations in metres from SRTM .hgt, Esri ASCII .asc, GeoTIFF .tif or single-channel .exr, whose relief and footprint set -height-scale, -width and -depth unless given |
| `-heightmap-res C` |  | samples C or CxR of a -heightmap .r16, .raw or .r32 file that is not square |
| `-invert` |  | invert the -heightmap samples (1 - h), turning peaks into pits |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material name` | `terrain` | glTF material name |
| `-o file` |  | output GLB file (required) |
| `-roughness factor` | `0.85` | PBR roughness factor in \[0, 1\] |
| `-segs-x int` | `32` | quad subdivisions along X in \[1, 512\] |
| `-segs-z int` | `32` | quad subdivisions along Z in \[1, 512\] |
| `-skirt depth` |  | downward perimeter skirt depth below base-y (>= 0) |
| `-smooth passes` |  | Laplacian smoothing passes (0-10) over the -heightmap elevations |
| `-solid-base depth` |  | close the grid into a watertight slab depth metres below base-y, with side walls and a flat bottom (>= 0; excludes -skirt) |
| `-uv-tile-u float` | `1` | UV repeat count along U (> 0) |
| `-uv-tile-v float` | `1` | UV repeat count along V (> 0) |
| `-width width` | `10` | grid world X width centered at 0 (> 0) |

## kiln gen mesh grill

Generate procedural backyard barbecue grill prop GLBs (kettle, gas, smoker, park, hibachi, brick).

```sh
kiln gen mesh grill [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | body finish color: black, red, steel, green, or rusted (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive glowing charcoal embers |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | open fraction, 0 or 1: open the grill lid or swing the grate to reveal coals |
| `-scale scale` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for coal, food, and brick variation |
| `-style style` | `kettle` | grill style: kettle, gas, smoker, park, hibachi, or brick |
| `-tools` | `true` | include hanging spatula/tongs and propane tank where applicable |

## kiln gen mesh grindstone

Generate procedural blacksmith grindstone and sharpening wheel GLBs (medieval, handcrank, seated, electric, dwarven, millstone).

```sh
kiln gen mesh grindstone [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | material finish: oak, weathered, iron, dwarven, or industrial (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for surface wear and prop variation |
| `-style style` | `medieval` | grindstone style: medieval, handcrank, seated, electric, dwarven, or millstone |
| `-treadle` | `true` | include foot-treadle pedal and crank linkage |
| `-trough` | `true` | include water-cooling wooden/iron trough or quenching basin |
| `-weapon` | `true` | include leaning sword, axe, or dagger awaiting sharpening |

## kiln gen mesh guardbooth

Generate procedural guard booth, checkpoint, sentry box, tollbooth, barrier gate, and guard shack GLBs (military, parking, sentry, toll, industrial, scifi, modern, concrete-checkpoint, vintage).

```sh
kiln gen mesh guardbooth [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `2` | with -style modern, concrete-checkpoint or vintage, booth depth along Z in meters (1.2..6.0) |
| `-finish finish` |  | material finish: olive, white, wood, industrial, or scifi (empty uses style default) |
| `-gate` | `true` | include adjacent striped drop-arm barrier gate (defaults false for sentry unless set) |
| `-gate-open fraction` |  | barrier arm raise fraction in \[0, 1\]: 1 raises the arm fully and turns the lane signals to open |
| `-height height` | `2.8` | with -style modern, concrete-checkpoint or vintage, booth height along Y in meters (2.1..5.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive interior desk light, warning beacon, and status strips |
| `-o file` |  | output GLB file (required) |
| `-open fraction` | `0.35` | with -style modern, concrete-checkpoint or vintage, sliding pass window and hinged entrance door opening fraction in \[0.0, 1.0\] |
| `-scale scale` | `1` | uniform scale multiplier (0.1..10.0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle procedural variation |
| `-style style` | `military` | guard booth style: military, parking, sentry, toll, industrial, or scifi, or modern, concrete-checkpoint or vintage for the modern security shack, sandbagged concrete military checkpoint and vintage gatehouse with a sliding pass window, which take -width, -depth, -height and -open, -finish aluminum, concrete, timber, steel or weathered, and default to their own cladding |
| `-width width` | `2.4` | with -style modern, concrete-checkpoint or vintage, booth width along X in meters (1.4..8.0) |

## kiln gen mesh guardtower

Generate procedural perimeter guard tower GLBs (military concrete & steel watchtower, frontier timber fort watchtower, or sci-fi laser-turret perimeter tower).

```sh
kiln gen mesh guardtower [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `3.2` | tower footprint depth in meters (1.5..12.0) |
| `-height height` | `8.5` | overall tower height in meters (4.0..24.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-searchlight` | `true` | include swivel searchlight, hanging lantern, or illumination pods |
| `-seed seed` | `1` | deterministic PRNG seed for detail variation |
| `-style style` | `military` | guard tower style: military, frontier, or scifi |
| `-width width` | `3.2` | tower footprint width in meters (1.5..12.0) |

## kiln gen mesh guildsign

Generate procedural medieval hanging guild and shop sign GLBs (tavern, smithy, apothecary).

```sh
kiln gen mesh guildsign [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | bracket projection depth in meters (0 uses style default) |
| `-height height` |  | assembly height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate hanging lantern, forge ember, or glowing potion emblem |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle handmade variation |
| `-style style` | `tavern` | guild sign style: tavern, smithy, or apothecary |
| `-width width` |  | signboard width in meters (0 uses style default) |

## kiln gen mesh guillotine

Generate procedural historical town-square guillotine and gothic dungeon drop-blade trap GLBs (classic, scaffold, dungeon, compact, halifax, weathered).

```sh
kiln gen mesh guillotine [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-basket` | `true` | include woven wicker catch basket (default follows style when unset) |
| `-blade-pos position` | `0.85` | blade drop position along guide rails (0.0=rested at lunette, 1.0=raised to crossbeam) |
| `-finish finish` |  | material finish: oak, darkwood, iron, or weathered (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scaffold` | `true` | include raised wooden platform and stairs (default follows style when unset) |
| `-scale scale` | `1` | uniform prop scale multiplier (0.1..10.0) |
| `-seed seed` | `1` | deterministic PRNG seed for plank jitter and weathering variation |
| `-style style` | `classic` | guillotine style: classic, scaffold, dungeon, compact, halifax, or weathered |

## kiln gen mesh guitar

Generate procedural electric, acoustic, flyingv, bass guitar, and medieval lute GLBs.

```sh
kiln gen mesh guitar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color #RRGGBB` |  | optional #RRGGBB hex override for the guitar body or soundboard |
| `-body-depth depth` |  | body depth in meters (0 uses style default, 0.015..0.50) |
| `-body-width width` |  | body width in meters (0 uses style default, 0.12..1.20) |
| `-chrome-color #RRGGBB` |  | optional #RRGGBB hex override for pickups, bridge, tuners, and frets |
| `-frets frets` |  | number of frets (0 uses style default, 8..28) |
| `-guard-color #RRGGBB` |  | optional #RRGGBB hex override for the pickguard, fretboard, or rosette |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall instrument length in meters (0 uses style default, 0.35..3.00) |
| `-neck-color #RRGGBB` |  | optional #RRGGBB hex override for the neck, headstock, or lute bowl |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle hardware variation |
| `-segments segments` | `24` | curve and radial resolution segments (8..64) |
| `-stand` | `true` | include a grounded display stand (tubular A-frame or wooden lute cradle) |
| `-string-color #RRGGBB` |  | optional #RRGGBB hex override for strings and A-frame stand tubing |
| `-strings strings` |  | number of strings (0 uses style default, 4..12) |
| `-style style` | `electric` | instrument style: electric, acoustic, flyingv, bass, or lute |

## kiln gen mesh gunpowder

Generate procedural explosive gunpowder keg, barrel stack, open powder keg, horn flask, naval magazine, and blasting detonator GLBs.

```sh
kiln gen mesh gunpowder [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` | `red` | barrel finish color: red, oak, charred, yellow, or naval |
| `-hoops hoops` | `4` | number of metal barrel hoops (4 or 6) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include lit glowing spark at the fuse tip |
| `-o file` |  | output GLB file (required) |
| `-scale multiplier` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-style style` | `keg` | gunpowder prop style: keg, stack, open, horn, magazine, or blasting |

## kiln gen mesh gurney

Generate procedural hospital gurney, ambulance cot, ICU bed, morgue table, abandoned gurney, and sci-fi medbay biobed GLBs.

```sh
kiln gen mesh gurney [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | material finish: hospital, chrome, orange, rusted, or scifi (empty uses style default) |
| `-incline angle` | `15` | backrest tilt angle in degrees (0..60) |
| `-iv` | `true` | include attached corner IV drip pole and hanging saline bag |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-rails` | `true` | raise chrome or molded side safety guardrails |
| `-scale scale` | `1` | uniform overall scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for caster swivel and cloth/wear variation |
| `-style style` | `er` | gurney style: er, ambulance, icu, morgue, abandoned, or scifi |

## kiln gen mesh gym

Generate procedural gym and fitness equipment GLBs (powerrack, cable, dumbbells, calisthenics, cardio).

```sh
kiln gen mesh gym [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` | `#d62828` | accent trim, J-hooks, and LED console tint color in #RRGGBB hex |
| `-bench` | `true` | include adjustable leather-padded weight bench where applicable |
| `-chrome-color color` | `#d4d8de` | brushed/knurled chrome bar and handle color in #RRGGBB hex |
| `-depth depth` | `1.55` | reference equipment depth in meters (> 0) |
| `-frame-color color` | `#1e2126` | powder-coated steel frame color in #RRGGBB hex |
| `-height height` | `2.2` | reference equipment height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-pad-color color` | `#242024` | stitched leather bench and saddle color in #RRGGBB hex |
| `-plates int` | `3` | weight plate pairs, stack density, or dumbbell rack fill (0..8) |
| `-rubber-color color` | `#181a1e` | matte rubber plates, mat, and belt color in #RRGGBB hex |
| `-seed seed` | `1` | deterministic PRNG seed for subtle angle and hardware variation |
| `-segments segments` | `20` | radial subdivision segments (8..64) |
| `-style style` | `powerrack` | gym equipment style: powerrack, cable, dumbbells, calisthenics, or cardio |
| `-width width` | `1.45` | reference equipment width in meters (> 0) |

## kiln gen mesh gyrocopter

Generate procedural open-cockpit sport autogyro, enclosed tandem touring gyroplane, and scrapyard gyrocopter GLBs.

```sh
kiln gen mesh gyrocopter [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall longitudinal depth in metres (0 preserves style proportion) |
| `-height height` |  | overall aircraft height in metres (0 uses style default: 2.7 sport, 2.8 enclosed, 2.6 scrap) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate nose landing headlight and tail/mast anti-collision strobes |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for structural detail variation |
| `-spin angle` |  | overhead main rotor and rear pusher propeller phase angle in degrees |
| `-style style` | `sport` | gyrocopter style: sport, enclosed, or scrap |
| `-width width` |  | overall lateral width in metres (0 preserves style proportion) |

## kiln gen mesh haircard

Generate real-time game hair-card strips from style presets or guide curves.

```sh
kiln gen mesh haircard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-atlas png` |  | hair-card atlas png (from kiln gen tex haircard) embedded as the alpha-masked base colour, tinted by -color when set (-mode cards) |
| `-atlas-tiles N` |  | map each strand's U onto one of N equal atlas tiles, matching kiln gen tex haircard -tiles (0-16, -mode cards) |
| `-child-mode mode` | `interpolated` | child mode: interpolated (blend the nearest guides on the surface) or simple (scatter around each guide) (-children) |
| `-child-radius metres` |  | root scatter radius in metres for simple children or a single guide (0 scales with head size, -children) |
| `-children N` |  | child strands N grown from the guides (0-1024; 0 puts one card on each guide, -guides) |
| `-clump factor` |  | clump factor in \[-1, 1\]: pull child tips toward their nearest guide, or spread them when negative (-children) |
| `-color #rrggbb` |  | material base sRGB #rrggbb color (defaults to #3b2618) |
| `-curl factor` |  | helical wave curl amplitude factor (>= 0; omit for style default, -mode cards) |
| `-gravity factor` |  | gravity droop strength factor (omit for style default, -mode cards) |
| `-groom file` |  | also write the cards' centrelines as an Alembic groom file .abc for Unreal's groom importer: one linear curve per card with the card's width at each point and a root UV projected about the head's centre, and with -children the guides as guide curves; Y up in metres, so import it at scale 100 (-mode cards) |
| `-guides file` |  | guide curves YAML file (guides: a list of kiln curve documents, each drawn root to tip) to grow cards along instead of a -style preset (-mode cards) |
| `-head file` |  | custom head mesh file (.glb/.gltf/.obj/.stl) to conform hair-card roots and drape over (-mode cards) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-kink metres` |  | kink curl radius in metres around each child's axis (-children) |
| `-kink-freq turns` |  | kink curl turns along a child (0 uses 2, -kink) |
| `-length metres` |  | strand length in metres for -mode cards (0 uses style default) |
| `-length-random fraction` |  | random child shortening fraction in \[0, 1\] (-children) |
| `-mode mode` | `cards` | generation mode: cards (the fur shells -mode fur-shells made are kiln fur -hair-mask) |
| `-o .glb` |  | output .glb file (required), with the shader masks in the \_HAIR\_MASK VEC3 attribute instead of COLOR\_0 |
| `-roughness metres` |  | seeded per-child waviness at the tip in metres (-children) |
| `-seed seed` | `42` | deterministic RNG seed (-mode cards) |
| `-segments N` | `8` | lengthwise subdivisions N per hair-card strand (2-64, -mode cards) |
| `-strands N` | `32` | number of hair-card strands N (1-1024, -mode cards) |
| `-style preset` | `bob` | hairstyle preset for -mode cards: bob, long, spiky, ponytail or mohawk |
| `-width metres` |  | hair-card ribbon width in metres (0 scales with head size and style, -mode cards) |

## kiln gen mesh halberd

Generate procedural medieval halberd, poleaxe, bardiche, glaive, guandao, and ceremonial guard polearm GLBs.

```sh
kiln gen mesh halberd [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` | `steel` | metal finish: steel, darkiron, gilded, or weathered |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `2.2` | total polearm length in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-rack` |  | include vertical armory display stand |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle forging and drape variation |
| `-style style` | `swiss` | polearm style: swiss, poleaxe, bardiche, glaive, guandao, or ceremonial |
| `-tassel` | `true` | include cloth tassel/pennant below the head |

## kiln gen mesh halftrack

Generate procedural WWII armored half-track vehicle GLBs (transport, recon, antiair).

```sh
kiln gen mesh halftrack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | vehicle depth in meters (0 uses style default) |
| `-height height` |  | vehicle height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate shielded blackout headlights and rear convoy taillights |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for stowage and detail variation |
| `-style style` | `transport` | half-track style: transport, recon, or antiair |
| `-turret angle` |  | pintle or AA turret yaw angle in degrees (-180..180) |
| `-width width` |  | vehicle width in meters (0 uses style default) |

## kiln gen mesh hammer

Generate procedural RPG warhammer, dwarven maul, flanged mace, sledge, and sci-fi gravity hammer GLBs.

```sh
kiln gen mesh hammer [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-grip-color color` | `#3b281c` | grip leather/wrap color in #RRGGBB hex |
| `-head-color color` | `#8a929a` | head metal color in #RRGGBB hex |
| `-head-size multiplier` | `1` | head scale multiplier (0.5..2.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `0.95` | total weapon length in meters (> 0; defaults to 1.35 for maul/scifi when unset) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle weapon variation |
| `-shaft-color color` | `#6b4423` | shaft material color in #RRGGBB hex |
| `-style style` | `warhammer` | weapon style: warhammer, maul, mace, sledge, or scifi |

## kiln gen mesh hammock

Generate procedural hammock prop GLBs (stand, pirate, camp).

```sh
kiln gen mesh hammock [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` | `1.25` | overall footprint width along Z in metres (0.6..2.8) |
| `-height metres` | `1.45` | overall support height along Y in metres (0.8..3.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-pillow` | `true` | include bolster pillow (stand), rolled blanket (pirate), or sleeping pad (camp) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle cloth drape and prop variation |
| `-style style` | `stand` | hammock style: stand, pirate, or camp |
| `-width metres` | `3.2` | overall span length along X in metres (1.6..6.0) |

## kiln gen mesh handtruck

Generate procedural warehouse hand truck and sack dolly GLBs (classic, appliance, convertible).

```sh
kiln gen mesh handtruck [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cargo boxes` |  | number of stacked cardboard cargo boxes (0..4) |
| `-depth meters` | `0.48` | overall truck depth along Z in meters in \[0.30, 0.95\] |
| `-height meters` | `1.28` | overall frame height along Y in meters in \[0.85, 2.00\] |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material material` |  | frame material preset: steel-red, industrial-blue, safety-yellow, brushed-aluminum, or galvanized (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for cargo box sizing and placement variation |
| `-style style` | `classic` | hand truck style: classic, appliance, or convertible |
| `-tilt degrees` | `12` | backward rolling tilt angle in degrees in \[0, 45\] |
| `-width meters` | `0.52` | overall truck width along X in meters in \[0.35, 0.90\] |

## kiln gen mesh hangar

Generate procedural aircraft hangar, military bunker shelter, commercial jet bay, starship dock, and vintage airfield hangar GLBs.

```sh
kiln gen mesh hangar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-door-color color` |  | hangar door color in #RRGGBB hex (default depends on style) |
| `-door-open fraction` | `0.55` | hangar door opening fraction in \[0, 1\] |
| `-floor-color color` |  | tarmac or landing deck color in #RRGGBB hex (default depends on style) |
| `-height height` | `9.5` | hangar ridge height along Y in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `24` | hangar bay length along Z in meters (> 0) |
| `-light-color color` |  | emissive apron light and window color in #RRGGBB hex (default depends on style) |
| `-o file` |  | output GLB file (required) |
| `-ribs ribs` | `6` | number of structural arch or truss ribs (3..16) |
| `-seed seed` | `1` | deterministic variation seed |
| `-segments segments` | `16` | arch curve tessellation segments (6..48) |
| `-shell-color color` |  | hangar shell color in #RRGGBB hex (default depends on style) |
| `-style style` | `arched` | hangar style: arched, military, commercial, starship, or vintage |
| `-trim-color color` |  | structural rib, guide line, and trim color in #RRGGBB hex (default depends on style) |
| `-width width` | `20` | hangar span width along X in meters (> 0) |

## kiln gen mesh hangardoor

Generate procedural starship armored hangar blast gate, sliding iris bay door, and forcefield launch bay gate GLBs.

```sh
kiln gen mesh hangardoor [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-beacons` | `true` | include warning beacons, alignment lights, and deck guidance strips |
| `-depth depth` | `2.2` | bulkhead frame depth in meters (0.6..10.0) |
| `-height height` | `8` | overall portal frame height in meters (2.5..36.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | door opening fraction in \[0, 1\] (0 = sealed, 1 = fully open) |
| `-seed seed` | `1` | deterministic PRNG seed for panel and hardware variation |
| `-style style` | `blast` | hangar door style: blast, iris, or forcefield |
| `-width width` | `12` | overall portal frame width in meters (3.0..48.0) |

## kiln gen mesh harborcrane

Generate procedural container-port STS gantry, RTG yard, shipyard jib, medieval wooden treadwheel, stiff-leg derrick, sci-fi, wharf gantry and jib, timber treadwheel, seaport STS, and rubber-tyred yard harbor crane GLBs.

```sh
kiln gen mesh harborcrane [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-boom-angle degrees` |  | jib elevation degrees on jib (25..65), wooden (18..46) and derrick (20..64); 0 uses the style default (45, 32, 42) |
| `-color color` |  | structural color theme: red, blue, yellow, green, rusted, or scifi (empty uses style default) |
| `-container` | `true` | include suspended cargo container or crate on spreader |
| `-depth depth` |  | with -style wharf-gantry, wharf-jib, treadwheel, seaport or yard-rtg, crane depth in metres along Z (unset uses the style default: the dock styles' own size, 14 on seaport and yard-rtg) |
| `-height height` |  | with -style wharf-gantry, wharf-jib, treadwheel, seaport or yard-rtg, crane height in metres along Y (unset uses the style default: the dock styles' own size, 28 on seaport and yard-rtg) |
| `-hoist fraction` |  | with -style wharf-gantry, wharf-jib, treadwheel, seaport or yard-rtg, hoist drop fraction below the boom (0.1..0.9 and 0.45 unset on the dock styles, 0..1 and 0.35 unset on seaport and yard-rtg) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | with -style wharf-gantry, wharf-jib, treadwheel, seaport or yard-rtg, light the aviation beacons and work floodlights |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform model scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for cargo and detail variation |
| `-style style` | `gantry` | harbor crane style: gantry, rtg, jib, wooden, derrick, or scifi, or wharf-gantry, wharf-jib, or treadwheel for the wharf ship-to-shore gantry, rail-mounted luffing jib wharf crane and timber quay treadwheel crane, which take -boom-angle -10..70, -trolley 0.1..0.95 and -width, -depth, -height, -hoist and -lit, or seaport or yard-rtg for the seaport ship-to-shore and rubber-tyred yard gantry cranes, which take -trolley, -width, -depth, -height, -hoist and -lit; all five reject -scale and -color |
| `-trolley fraction` | `0.5` | trolley travel along the boom, fraction 0..1, on gantry, rtg and scifi |
| `-width width` |  | with -style wharf-gantry, wharf-jib, treadwheel, seaport or yard-rtg, crane width in metres along X (unset uses the style default: the dock styles' own size, 18 on seaport and yard-rtg) |

## kiln gen mesh harp

Generate procedural harp and lyre GLBs (concert, celtic, lyre, elven, laser).

```sh
kiln gen mesh harp [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall prop depth in meters (0 = style default) |
| `-glow-color color` |  | emissive glow color in #RRGGBB hex (empty = style default) |
| `-gold-color color` |  | gilded/trim material color in #RRGGBB hex (empty = style default) |
| `-height height` |  | overall prop height in meters (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-pedals pedals` | `-1` | number of foot pedals (-1 = style default: 7 for concert, 0 for others; 0..9) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-segments segments` | `16` | radial and curve segments (6..64) |
| `-soundboard-color color` |  | soundboard material color in #RRGGBB hex (empty = style default) |
| `-string-color color` |  | string material color in #RRGGBB hex (empty = style default) |
| `-strings strings` |  | number of strings (0 = style default; 4..64) |
| `-style style` | `concert` | harp style: concert, celtic, lyre, elven, or laser |
| `-width width` |  | overall prop width in meters (0 = style default) |
| `-wood-color color` |  | frame/wood material color in #RRGGBB hex (empty = style default) |

## kiln gen mesh harpsichord

Generate procedural Baroque wing-shaped harpsichord GLBs (french, flemish, spinet) with propped lid, manuals, strings, and bench.

```sh
kiln gen mesh harpsichord [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bench` | `true` | include matching upholstered player's bench |
| `-depth depth` |  | overall case depth from keyboard to tail in meters (0 uses style default) |
| `-height height` |  | closed case rim height above floor in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-manuals manuals` | `2` | number of keyboard manuals (1 or 2) |
| `-o file` |  | output GLB file (required) |
| `-open open` | `0.72` | hinged lid prop open fraction in \[0.0, 1.0\] |
| `-seed seed` | `1` | deterministic PRNG seed for ornamental and finish variation |
| `-style style` | `french` | harpsichord style: french, flemish, or spinet |
| `-width width` |  | keyboard-end case width in meters (0 uses style default) |

## kiln gen mesh harvester

Generate procedural grain combine, corn-head, forestry, desert spice crawler, and sci-fi planetary harvester GLBs.

```sh
kiln gen mesh harvester [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-auger-angle angle` | `25` | unloading auger or crane boom swing angle in degrees |
| `-glass-color color` |  | tinted operator cab glass color in #RRGGBB hex |
| `-header-color color` |  | header, reel, and accent trim color in #RRGGBB hex |
| `-header-width width` | `7.2` | front header, intake scoop, or boom span width in meters (> 0) |
| `-height height` | `3.9` | overall vehicle height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `8.8` | overall vehicle body length in meters (> 0) |
| `-light-color color` |  | emissive work floodlight and amber beacon color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-paint-color color` |  | primary painted body and hopper color in #RRGGBB hex |
| `-reel-angle angle` |  | pickup reel or intake drum rotation angle in degrees |
| `-seed seed` | `1` | deterministic PRNG seed for mechanical detail variation |
| `-segments segments` | `18` | radial mesh segments for wheels, drums, and pipes (8..64) |
| `-steel-color color` |  | cutter bar, auger chute, and hydraulic steel color in #RRGGBB hex |
| `-style style` | `combine` | harvester style: combine, corn, forestry, spice, or scifi |
| `-tire-color color` |  | lugged rubber tire and crawler track color in #RRGGBB hex |
| `-width width` | `3.4` | chassis body width in meters (> 0) |

## kiln gen mesh haybale

Generate procedural hay bale, barn stack, haystack, silage, and harvest cluster GLBs (round, rectangular, stack, haystack, silage, wagon).

```sh
kiln gen mesh haybale [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-count count` | `1` | number of bales in stack/cluster count (1..9; defaults per style when omitted) |
| `-finish finish` |  | straw/wrap finish: golden, dry, weathered, silage, or autumn (empty uses style default) |
| `-fork` |  | include leaning wooden pitchfork with forged iron tines (default true for stack) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for organic straw, lump, and placement variation |
| `-style style` | `round` | hay bale style: round, rectangular, stack, haystack, silage, or wagon |
| `-twine` | `true` | include sisal baling twine wraps or wrap bands |

## kiln gen mesh hearth

Generate procedural medieval hearth and fireplace GLBs (tavern, bakery, greathall).

```sh
kiln gen mesh hearth [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall hearth depth in meters (0 = style default, or 0.5..4.0) |
| `-height height` |  | overall hearth height in meters (0 = style default, or 1.2..8.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing coals, embers, and stylized flames |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for masonry, fire, and prop variation |
| `-style style` | `tavern` | hearth style: tavern, bakery, or greathall |
| `-width width` |  | overall hearth width in meters (0 = style default, or 0.8..8.0) |

## kiln gen mesh helicopter

Generate procedural utility, gunship, civilian, cargo, and VTOL helicopter GLBs.

```sh
kiln gen mesh helicopter [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-glass-color color` |  | cockpit canopy PBR base color in #RRGGBB hex |
| `-hull-color color` |  | fuselage hull PBR base color in #RRGGBB hex |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `10.5` | overall fuselage length in meters (> 0) |
| `-lit` | `true` | illuminate navigation strobes and VTOL thruster cores |
| `-o file` |  | output GLB file (required) |
| `-rotor-angle angle` |  | main rotor spin angle in degrees |
| `-style style` | `utility` | helicopter style: utility, gunship, civilian, cargo, or vtol |
| `-trim-color color` |  | rotors and landing gear PBR base color in #RRGGBB hex |

## kiln gen mesh helipad

Generate procedural helipad and VTOL landing pad GLBs (rooftop, offshore, hospital, military, scifi) and elevated landing deck platforms.

```sh
kiln gen mesh helipad [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-deck-color color` | `#4c5259` | landing deck surface color in #RRGGBB hex |
| `-deck-height height` | `1.8` | landing deck elevation height above ground in meters (> 0; 0.25..10.0, default 2.4, with rooftop-deck, military-deck, scifi-deck) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-light-color color` | `#28e070` | emissive perimeter beacon and hologram color in #RRGGBB hex |
| `-light-count count` | `8` | perimeter beacon count (0..64) |
| `-lit` | `true` | enable glowing perimeter touchdown beacons and mast obstruction lights with rooftop-deck, military-deck, scifi-deck; the other styles take -light-count |
| `-marking-color color` | `#e6b81c` | painted H-marking and aiming circle color in #RRGGBB hex |
| `-material preset` | `auto` | deck material preset with rooftop-deck, military-deck, scifi-deck: auto, concrete, steel, marston, or composite |
| `-o file` |  | output GLB file (required) |
| `-radius radius` | `7.5` | landing pad outer radius in meters (> 0; 4.0..18.0, default 8, with rooftop-deck, military-deck, scifi-deck) |
| `-safety-net` | `true` | add perimeter safety net frame, railings, sandbag wall, or blast deflectors |
| `-seed seed` | `1` | deterministic PRNG seed for wind direction and prop variation |
| `-segments segments` | `24` | radial segments for circular curves and poles (6..64) |
| `-shape shape` | `octagon` | landing deck planform shape with rooftop-deck, military-deck, scifi-deck: octagon or circle |
| `-steel-color color` | `#606a73` | structural steel truss and frame color in #RRGGBB hex |
| `-style style` | `rooftop` | helipad style: rooftop, offshore, hospital, military, scifi, or one of rooftop-deck, military-deck, scifi-deck, the elevated rooftop, military and sci-fi landing deck platforms with stairs, windsock mast and refuel station |
| `-width width` |  | optional lateral deck width override in meters with rooftop-deck, military-deck, scifi-deck (0 = match the diameter; 8.0..36.0) |
| `-windsock` | `true` | add windsock pole or atmospheric sensor mast |

## kiln gen mesh helm

Generate procedural RPG, historical, and sci-fi helmets (greathelm, viking, spartan, kabuto, scifi) centered for head-bone sockets.

```sh
kiln gen mesh helm [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color #RRGGBB` | `#b82e2e` | plume, horn, crest, or visor accent sRGB #RRGGBB base color |
| `-crest` | `true` | add style crest attachment (crown ridge, viking horns, spartan plume, kabuto kuwagata, or scifi fin/antenna) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-radius radius` | `0.13` | skull/bowl outer radius in metres in \[0.03, 2.0\] |
| `-seed seed` |  | deterministic variation seed |
| `-shell-color #RRGGBB` | `#8c929c` | primary armor shell sRGB #RRGGBB base color |
| `-style style` | `greathelm` | helmet style: greathelm, viking, spartan, kabuto, or scifi |
| `-trim-color #RRGGBB` | `#c9a24b` | reinforcing bands and metallic trim sRGB #RRGGBB base color |

## kiln gen mesh henhouse

Generate procedural farm chicken coop, poultry run, red barn coop, tractor, medieval dovecote, and modern garden coop GLBs.

```sh
kiln gen mesh henhouse [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-eggs` | `true` | include straw nesting box with eggs and feed trough |
| `-finish finish` |  | material finish: wood, redbarn, cedar, weathered, or white (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-ramp` | `true` | include a cleated wooden chicken ramp |
| `-run` |  | attach an enclosed wire-mesh poultry run |
| `-scale scale` | `1` | uniform scale multiplier (> 0 and \<= 20) |
| `-seed seed` | `1` | deterministic PRNG seed for straw, egg, and plank variation |
| `-style style` | `coop` | henhouse style: coop, run, redbarn, tractor, medieval, or modern |

## kiln gen mesh hitchingpost

Generate procedural hitching post prop GLBs (western saloon rail and water trough, victorian cast-iron horse-head post, and medieval tavern tether post).

```sh
kiln gen mesh hitchingpost [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall footprint depth in meters (0 uses style default; 0.30..4.00) |
| `-height height` |  | main post/rail height in meters (0 uses style default; 0.50..3.50) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lantern` |  | include wrought-iron bracket and hanging emissive lantern (default true for tavern) |
| `-o file` |  | output GLB file (required) |
| `-reins` | `true` | include draped coiled braided hemp/leather tether reins |
| `-seed seed` | `1` | deterministic PRNG seed for weathered timber, stone, and rope variation |
| `-style style` | `western` | hitching post style: western, victorian, or tavern |
| `-trough` |  | include iron-banded wooden horse watering trough with translucent water (default true for western) |
| `-width width` |  | overall prop width in meters (0 uses style default; 0.30..6.00) |

## kiln gen mesh hockey

Generate procedural ice and street hockey goal, dasher boards, penalty box, pond, street, and crease prop GLBs.

```sh
kiln gen mesh hockey [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.12` | goal cage or booth depth in meters (> 0) |
| `-glass` | `true` | include clear plexiglass shielding for boards and penaltybox |
| `-goal-height height` | `1.22` | goal cage or dasher board height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-net` | `true` | include woven nylon goal net mesh |
| `-o file` |  | output GLB file (required) |
| `-pucks pucks` | `3` | number of vulcanized rubber pucks to scatter (0..24) |
| `-seed seed` | `1` | deterministic PRNG seed for prop placement and snow variation |
| `-sticks sticks` | `2` | number of hockey sticks to place (0..12) |
| `-style style` | `goal` | hockey style: goal, boards, penaltybox, pond, street, or crease |
| `-width width` | `1.83` | goal, board section, or booth width in meters (> 0) |

## kiln gen mesh hologram

Generate procedural sci-fi hologram projector pedestal, cyberpunk holo-kiosk, and tactical star-map emitter GLBs.

```sh
kiln gen mesh hologram [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-active` | `true` | emit active holographic projection geometry and light cone |
| `-color color` | `cyan` | holographic emitter color theme: cyan, magenta, amber, emerald, or crimson |
| `-depth depth` | `1.8` | overall footprint depth in meters (> 0) |
| `-height height` | `2.6` | overall projector and projection height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-rings rings` | `3` | number of orbital or holographic rings (1..6) |
| `-seed seed` | `1` | deterministic PRNG seed for orbital, shutter, and panel variation |
| `-segments segments` | `24` | radial curve segments (12..64) |
| `-style style` | `pedestal` | hologram projector style: pedestal, kiosk, or starmap |
| `-width width` | `1.8` | overall footprint width in meters (> 0) |

## kiln gen mesh holotable

Generate procedural sci-fi bridge and war-room holographic projection table GLBs.

```sh
kiln gen mesh holotable [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | with -style starmap, terrain or citygrid, overall table depth in meters (0 = style default; otherwise in \[1.2, 6.0\]) |
| `-finish finish` | `titanium` | console chassis finish: titanium, dark, white, military, or gold |
| `-height height` |  | with -style starmap, terrain or citygrid, overall table height in meters (0 = style default; otherwise in \[0.7, 2.5\]) |
| `-holo-color color` | `cyan` | hologram emission color: cyan, amber, emerald, crimson, or violet |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing holographic projection and illuminated perimeter UI pads |
| `-o file` |  | output GLB file (required) |
| `-rings` | `true` | include floating orbital or grid calibration rings |
| `-scale scale` | `1` | uniform scale factor (0.05..20.0) |
| `-seed seed` | `1` | deterministic PRNG seed for projection layout and cable variation |
| `-style style` | `planet` | holo-table style: planet, tactical, fleet, city, relic, or off, or starmap, terrain or citygrid for the war-room hologram tables, which take -width, -depth and -height, -finish titanium, obsidian, military, cyber or brass, and default to each style's own size and chassis |
| `-width width` |  | with -style starmap, terrain or citygrid, overall table width in meters (0 = style default; otherwise in \[1.2, 6.0\]) |

## kiln gen mesh hoopball

Generate procedural pro arena hydraulic glass-backboard, urban street-park gooseneck, and classic school-yard fan-backboard basketball hoop GLBs.

```sh
kiln gen mesh hoopball [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-ball` | `true` | include a pebbled orange basketball resting beside the base |
| `-depth depth` |  | stanchion reach depth in meters (0 uses style default) |
| `-height height` |  | overall hoop height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate red LED shot-clock digits and backboard perimeter buzzer strip on arena |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for net drape and basketball placement |
| `-style style` | `arena` | basketball hoop style: arena, street, or yard |
| `-width width` |  | backboard width in meters (0 uses style default) |

## kiln gen mesh hopper

Generate procedural industrial bulk-material hopper and chute GLBs (ore, forklift, grain, concrete, rail, scifi).

```sh
kiln gen mesh hopper [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | primary hopper finish color: yellow, blue, rusted, galvanized, or scifi (empty uses style default) |
| `-fill` | `true` | include bulk ore, gravel, or grain fill mound inside hopper |
| `-grate` | `true` | include top steel grizzly screening grate |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-ladder` | `true` | include maintenance access ladder and handrails |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for ore chunks, fill mound, and surface variation |
| `-style style` | `ore` | hopper style: ore, forklift, grain, concrete, rail, or scifi |

## kiln gen mesh horsewagon

Generate procedural medieval farm hay wagon, frontier buckboard cargo wagon, and royal enclosed town carriage GLBs.

```sh
kiln gen mesh horsewagon [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cargo` | `true` | include style-specific cargo, crates, hay bales, luggage, and lamps |
| `-depth depth` |  | wagon body depth in meters (0 uses style default, otherwise 1.5..6.0) |
| `-height height` |  | overall wagon height in meters (0 uses style default, otherwise 1.0..4.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable warm emissive glow on hanging lanterns and brass coach lamps |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for cargo and spoke variation |
| `-spokes wheel` |  | spokes per wheel (0 uses style default, otherwise 6..20) |
| `-steer angle` |  | front axle steering angle in degrees (-35..35) |
| `-style style` | `haywagon` | wagon style: haywagon, buckboard, or carriage |
| `-width width` |  | wagon body width in meters (0 uses style default, otherwise 0.8..3.2) |

## kiln gen mesh hospital

Generate procedural hospital and medical facility civic building GLBs (modern, historic, field, asylum, scifi).

```sh
kiln gen mesh hospital [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-canopy` | `true` | include ER ambulance canopy, entrance portico, or triage awning |
| `-cross-color color` |  | medical cross emblem color in #RRGGBB hex (empty uses style default) |
| `-depth depth` | `18` | building depth in meters (> 0) |
| `-glass-color color` |  | window and atrium glass color in #RRGGBB hex (empty uses style default) |
| `-height height` | `16` | main building height in meters (> 0) |
| `-helipad` | `true` | include rooftop helipad or med-drone landing pad |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-light-color color` |  | emissive canopy light and beacon color in #RRGGBB hex (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-roof-color color` |  | roof, trim, and HVAC steel color in #RRGGBB hex (empty uses style default) |
| `-seed seed` | `1` | deterministic PRNG seed for roof and facade variation |
| `-segments segments` | `16` | radial and curve segments (8..48) |
| `-stories stories` | `4` | number of building stories (1..12) |
| `-style style` | `modern` | hospital style: modern, historic, field, asylum, or scifi |
| `-wall-color color` |  | wall facade color in #RRGGBB hex (empty uses style default) |
| `-width width` | `24` | building width in meters (> 0) |

## kiln gen mesh hospitalcart

Generate procedural hospital medical crash cart and surgical trolley GLBs (crash, surgical, scifi) with drawer bank, defibrillator ECG monitor, oxygen tank, sharps bin, and IV pole.

```sh
kiln gen mesh hospitalcart [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.56` | overall closed cart depth in meters (> 0) |
| `-height height` | `1.38` | overall cart height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate defibrillator ECG readout, status LEDs, and sci-fi accent strips |
| `-material preset` |  | material preset: er-red, stainless, scifi-white, icu-blue, or worn (default: style preset) |
| `-o file` |  | output GLB file (required) |
| `-open float` | `0.35` | pull-out fraction of the active supply drawer (0..1) |
| `-seed seed` | `1` | deterministic PRNG seed for instrument, vial, and caster variation |
| `-style style` | `crash` | hospital cart style: crash, surgical, or scifi |
| `-width width` | `0.78` | overall cart width in meters (> 0) |

## kiln gen mesh hotairballoon

Generate procedural vintage striped, Montgolfier ornamental, and steampunk explorer hot-air balloon GLBs.

```sh
kiln gen mesh hotairballoon [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `10` | overall envelope depth along Z in meters (> 0) |
| `-gores gores` | `16` | vertical envelope gores count (8..24) |
| `-height height` | `15` | overall balloon height from gondola skids to crown in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing propane burner flame jet and warm throat illumination |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for sandbag sway and trim variation |
| `-style style` | `classic` | balloon style: classic, montgolfier, or steampunk |
| `-width width` | `10` | overall envelope width along X in meters (> 0) |

## kiln gen mesh hotdogcart

Generate procedural NYC hot-dog, pretzel, ice-cream, coffee, boardwalk, and taco vendor cart GLBs.

```sh
kiln gen mesh hotdogcart [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | umbrella and accent color theme: nyc, red, yellow, pink, or green (empty uses style default) |
| `-condiments` | `true` | include ketchup/mustard bottles, napkin box, and beverage cooler |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for prop placement variation |
| `-style style` | `nyc` | vendor cart style: nyc, pretzel, icecream, coffee, boardwalk, or taco |
| `-umbrella` | `true` | include tall striped octagonal vendor umbrella or canopy |

## kiln gen mesh hourglass

Generate grounded hourglass and sand-clock prop GLBs with translucent glass and progress-posed sand.

```sh
kiln gen mesh hourglass [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-frame-color color` |  | frame material base color in #RRGGBB hex (default depends on style) |
| `-glass-color color` | `#cfe8f5` | glass tint color in #RRGGBB hex |
| `-height height` |  | overall hourglass height in meters (0 uses style default: 2.2 giant, 0.28 others) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | illuminate sand with emissive arcane glow (defaults to true for gothic) |
| `-o file` |  | output GLB file (required) |
| `-pillars pillars` | `4` | number of vertical frame pillars (3 to 6) |
| `-progress fraction` | `0.35` | sand elapsed fraction from 0 (upper bulb full) to 1 (lower bulb full) |
| `-sand-color color` |  | sand material base color in #RRGGBB hex (default depends on style) |
| `-style style` | `brass` | hourglass style: brass, wood, gothic, giant, or modern |

## kiln gen mesh houseboat

Generate procedural floating houseboat GLBs (canal, bayou, modern).

```sh
kiln gen mesh houseboat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `12` | overall hull length depth in meters (5..32) |
| `-height height` | `3.8` | overall houseboat height in meters (2.2..10) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | emit warm glowing cabin windows and porch lanterns |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for plank, foliage, and prop variation |
| `-style style` | `canal` | houseboat style: canal, bayou, or modern |
| `-width width` | `4.6` | overall hull beam width in meters (2.4..14) |

## kiln gen mesh hoverbike

Generate procedural sci-fi and cyberpunk hoverbike speeder GLBs (cyberpunk, recon, wasteland).

```sh
kiln gen mesh hoverbike [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` |  | overall speeder height in meters (0 uses style default; else in \[0.6, 2.2\]) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall speeder length in meters (0 uses style default; else in \[1.8, 6.0\]) |
| `-lit` | `true` | enable glowing plasma vents, anti-grav repulsor rings, headlights, and HUD |
| `-material preset` |  | material preset: carbon, desert, rust, chrome, matte, or neon (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for panel, vent, and greeble variation |
| `-skids` | `true` | deploy retractable landing skids (false retracts skids into underbelly) |
| `-style style` | `cyberpunk` | hoverbike style: cyberpunk, recon, or wasteland |
| `-width width` |  | overall speeder width in meters (0 uses style default; else in \[0.6, 2.5\]) |

## kiln gen mesh hoverboard

Generate procedural sci-fi hoverboard and inductive charging dock GLBs (retro, cyber, racer, industrial, minimal, dock).

```sh
kiln gen mesh hoverboard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-dock` |  | include inductive charging pad base |
| `-fins` |  | include rear aerodynamic stabilizer fins |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive repulsor rings and neon trim |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for micro-detail placement |
| `-style style` | `cyber` | hoverboard style: retro, cyber, racer, industrial, minimal, or dock |
| `-theme theme` |  | color theme: retro, cyber, racer, stealth, or arctic (empty uses style default) |

## kiln gen mesh hovercar

Generate procedural cyberpunk spinner, sleek sci-fi hover sedan, and utility hover truck GLBs.

```sh
kiln gen mesh hovercar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth length` |  | overall vehicle length in meters (0 = style default; otherwise in \[2.5, 12.0\]) |
| `-height height` |  | overall vehicle height in meters (0 = style default; otherwise in \[0.8, 4.5\]) |
| `-hover clearance` |  | underside hover clearance in meters in \[0.0, 2.0\] |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for hardware and cargo variation |
| `-style style` | `spinner` | hovercar style: spinner, sedan, or truck |
| `-width width` |  | overall vehicle width in meters (0 = style default; otherwise in \[1.2, 6.0\]) |

## kiln gen mesh hovercraft

Generate procedural amphibious hovercraft and repulsor skiff GLBs (military, rescue, swamp, ferry, scifi, patrol, landing-craft, passenger-ferry).

```sh
kiln gen mesh hovercraft [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | trim stripe and emissive accent color in #RRGGBB hex (default depends on style) |
| `-fan-count fans` |  | number of rear propulsion fans or thrusters (1..4, 0 uses style default) |
| `-glass-color color` |  | tinted cabin glass color in #RRGGBB hex (default depends on style) |
| `-height height` |  | overall height in meters (0 uses style default) |
| `-hull-color color` |  | painted hull and superstructure color in #RRGGBB hex (default depends on style) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall length in meters (0 uses style default) |
| `-lit` | `true` | with patrol, landing-craft, passenger-ferry, illuminate spotlight, navigation, and strobe lights |
| `-o file` |  | output GLB file (required) |
| `-rudder degrees` |  | with patrol, landing-craft, passenger-ferry, vertical steering rudder deflection in degrees in \[-30, 30\] |
| `-seed seed` | `1` | deterministic PRNG seed for hardware variation |
| `-segments segments` | `24` | radial segments for shrouds and skirt (8..64) |
| `-skirt-color color` |  | pleated rubber skirt color in #RRGGBB hex (default depends on style) |
| `-skirt-height height` |  | air-cushion skirt height in meters (0 uses style default) |
| `-style style` | `military` | hovercraft style: military, rescue, swamp, ferry, scifi, or one of patrol, landing-craft, passenger-ferry, the coast-guard patrol hovercraft, the olive-drab assault landing craft and the civilian passenger ferry |
| `-width width` |  | overall width in meters (0 uses style default) |

## kiln gen mesh humvee

Generate procedural military armored 4x4 HMMWV Humvee GLBs (up-armored gun-truck with roof turret, slant-back recon fastback, or open-bed cargo troop carrier).

```sh
kiln gen mesh humvee [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `4.65` | vehicle overall depth in meters (3.2..7.5) |
| `-height height` | `1.88` | vehicle cabin roof height in meters (1.3..3.2) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | illuminate headlights, blackout taillights, and roof convoy beacon |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for detail variation |
| `-style style` | `guntruck` | humvee style: guntruck, slantback, or cargo |
| `-turret degrees` |  | roof gunner turret yaw degrees (-180..180) |
| `-width width` | `2.16` | vehicle body width in meters (1.4..3.6) |

## kiln gen mesh hydrant

Generate procedural urban fire hydrant, standpipe, and bollard GLBs (american, european, industrial, bollard, vintage).

```sh
kiln gen mesh hydrant [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` | `#c42820` | painted cast-iron body color in #RRGGBB hex |
| `-bolts` | `true` | add hex bolt heads around base and bonnet flanges |
| `-cap-color color` | `#c8cdd2` | metallic nozzle cap, bolt, and hardware color in #RRGGBB hex |
| `-height height` | `0.82` | overall prop height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle hardware variation |
| `-segments segments` | `20` | radial lathe segments (8..64) |
| `-style style` | `american` | hydrant style: american, european, industrial, bollard, or vintage |

## kiln gen mesh hydroplane

Generate procedural twin-float bush seaplane, racing hydroplane boat, and amphibious flying boat GLBs (floatplane, racer, flyingboat).

```sh
kiln gen mesh hydroplane [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `7.8` | overall fuselage or hull depth in meters (1.5..40.0) |
| `-height height` | `2.9` | overall aircraft height in meters (0.8..15.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate wingtip navigation lights and nose landing lamp |
| `-o file` |  | output GLB file (required) |
| `-prop angle` |  | propeller blade rotation angle in degrees |
| `-seed seed` | `1` | deterministic PRNG seed for panel and livery variation |
| `-style style` | `floatplane` | hydroplane style: floatplane, racer, or flyingboat |
| `-width width` | `9.6` | overall wingspan or beam width in meters (1.5..40.0) |

## kiln gen mesh hydroponics

Generate procedural sci-fi hydroponics grow pod, aeroponic tower, and Mars bio-dome planter GLBs (rack, tower, pod).

```sh
kiln gen mesh hydroponics [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall bay depth in meters (0 uses style default) |
| `-glass` | `true` | include translucent glass enclosure or mist chamber panels |
| `-height height` |  | overall bay height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive grow LED bars, halos, and climate display |
| `-o file` |  | output GLB file (required) |
| `-plants` | `true` | include procedural leafy crop clusters and sprouts |
| `-seed seed` | `1` | deterministic PRNG seed for foliage and detail variation |
| `-style style` | `rack` | hydroponics style: rack, tower, or pod |
| `-tiers tiers` |  | number of vertical grow tiers (1..6, 0 uses style default) |
| `-width width` |  | overall bay width in meters (0 uses style default) |

## kiln gen mesh icebox

Generate procedural vintage icebox cabinet, general-store dairy cooler, and roadside ice merchandiser GLBs.

```sh
kiln gen mesh icebox [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | cabinet depth in metres (0 uses style default) |
| `-height metres` |  | cabinet height in metres (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | door or lid opening fraction in \[0, 1\] |
| `-seed seed` | `1` | deterministic PRNG seed for interior and prop variation |
| `-style style` | `antique` | icebox style: antique, store, or merchandiser |
| `-width metres` |  | cabinet width in metres (0 uses style default) |

## kiln gen mesh icebreaker

Generate a procedural polar research icebreaker, nuclear Arctic heavy icebreaker, or coast-guard ice cutter GLB.

```sh
kiln gen mesh icebreaker [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` | `96` | overall hull length in metres (> 0) |
| `-height metres` | `32` | overall vessel height from keel to masthead in metres (> 0) |
| `-helipad` | `true` | include aft helicopter deck with markings and safety netting |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate bridge windows, searchlights, and mast navigation beacons |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic detail variation seed |
| `-style style` | `research` | icebreaker style: research, nuclear, or cutter |
| `-width metres` | `20` | hull beam width in metres (> 0) |

## kiln gen mesh icecreamcart

Generate procedural ice-cream pushcart, Italian gelato cart, and vintage ice-cream tricycle GLBs.

```sh
kiln gen mesh icecreamcart [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | cart body depth in meters (0 uses style default, otherwise 0.4..2.0) |
| `-flavors tubs` | `4` | number of gelato or ice-cream flavor tubs (3..6) |
| `-height height` |  | countertop height in meters (0 uses style default, otherwise 0.6..1.6) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | open fraction, 0 or 1: prop freezer lid open to showcase ice-cream tubs |
| `-palette palette` |  | enamel palette: pastel, mint, vintage, or cream (empty uses style default) |
| `-seed seed` | `1` | deterministic PRNG seed for scoop swirl and cone variation |
| `-style style` | `pushcart` | cart style: pushcart, gelato, or tricycle |
| `-umbrella` | `true` | include striped sun umbrella or scalloped canopy |
| `-width width` |  | cart body width in meters (0 uses style default, otherwise 0.5..2.5) |

## kiln gen mesh icecreamtruck

Generate procedural neighborhood musical ice-cream van, vintage gelato step-van, and boardwalk soft-serve truck GLBs (retro, gelato, beach).

```sh
kiln gen mesh icecreamtruck [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall truck body depth (length) in meters (0 uses style default) |
| `-height height` |  | overall truck body height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing roof sign, serving counter lights, and headlights |
| `-o file` |  | output GLB file (required) |
| `-open fraction` | `1` | open fraction, 0 or 1: deploy striped awning, flip-down serving counter, and open serving window |
| `-seed seed` | `1` | deterministic PRNG seed for menu tiles and counter props |
| `-style style` | `retro` | ice-cream truck style: retro, gelato, or beach |
| `-width width` |  | overall truck body width in meters (0 uses style default) |

## kiln gen mesh igloo

Generate procedural arctic snow-block igloo, glacial ice dome, and sci-fi polar outpost geodesic igloo GLBs.

```sh
kiln gen mesh igloo [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-courses courses` | `7` | number of snow-block or panel courses (4..14) |
| `-depth meters` | `5.4` | overall footprint depth including entry tunnel along Z in meters in \[2.5, 25.0\] |
| `-height meters` | `2.5` | dome crown height above Y=0 in meters in \[1.4, 14.0\] |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate warm interior hearth, lantern, or porthole glow |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for block jitter, snowdrifts, and icicles |
| `-style style` | `snow` | igloo style: snow, ice, or outpost |
| `-width meters` | `4` | dome diameter along X in meters in \[2.0, 20.0\] |

## kiln gen mesh incubator

Generate procedural bio-lab, sci-fi specimen, hatchery, neonatal, farm, and breached incubator GLBs.

```sh
kiln gen mesh incubator [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | material color theme: cyan, green, amber, clinical, or wood (empty uses style default) |
| `-eggs eggs` | `4` | number of eggs for hatchery and farm styles (1..6) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive nutrient fluid, heat lamp, or LED telemetry readout |
| `-o file` |  | output GLB file (required) |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for bubbles, egg tilt, and shard variation |
| `-style style` | `specimen` | incubator style: specimen, lab, hatchery, neonatal, farm, or broken |

## kiln gen mesh inn

Generate procedural roadside inn, ryokan, chalet, caravanserai, and retro motel GLBs.

```sh
kiln gen mesh inn [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chimney` | `true` | include masonry chimney, bath vent, windcatcher, or rooftop HVAC stack |
| `-glass-color color` |  | window glazing color in #RRGGBB hex (defaults to style palette) |
| `-glow-color color` |  | emissive window/lantern/neon color in #RRGGBB hex (defaults to style palette) |
| `-height height` | `8.5` | overall building height along Y in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `14` | overall building footprint length along X in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-roof-color color` |  | roof tile/slate/shingle color in #RRGGBB hex (defaults to style palette) |
| `-rooms rooms` | `4` | guest rooms / window bays per main facade (2..8) |
| `-seed seed` | `1` | deterministic PRNG seed for lit room patterns and subtle variation |
| `-segments segments` | `16` | radial segments for arches, columns, and lanterns (6..48) |
| `-sign` | `true` | include hanging inn lantern sign, paper lanterns, portal braziers, or neon motel pylon |
| `-stories stories` | `2` | number of stories (1..4) |
| `-style style` | `coaching` | inn style: coaching, ryokan, chalet, caravanserai, or motel |
| `-wall-color color` |  | wall masonry/plaster/stucco color in #RRGGBB hex (defaults to style palette) |
| `-width width` | `10` | overall building footprint width along Z in meters (> 0) |
| `-wood-color color` |  | timber/balcony/trim color in #RRGGBB hex (defaults to style palette) |

## kiln gen mesh ioncannon

Generate procedural planetary defense ion cannon dome, orbital heavy particle battery, and siege plasma cannon GLBs.

```sh
kiln gen mesh ioncannon [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-coils coils` | `5` | number of accelerator energy coils along barrel (2..12) |
| `-depth depth` |  | overall footprint depth in meters (0 uses style default) |
| `-elev angle` | `42` | barrel elevation pitch angle in degrees (0..85; defaults to style angle when omitted) |
| `-height height` |  | overall installation height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for structural detailing |
| `-style style` | `planetary` | ion cannon style: planetary, orbital, or siege |
| `-width width` |  | overall footprint width in meters (0 uses style default) |
| `-yaw angle` |  | turret yaw rotation angle in degrees (-360..360) |

## kiln gen mesh ironmaiden

Generate procedural gothic iron maiden, spiked reliquary coffin, and crypt standing sarcophagus GLBs.

```sh
kiln gen mesh ironmaiden [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chains` | `true` | include padlock hasp, draped iron chains, or candle sconces |
| `-depth depth` | `0.78` | overall front-to-back depth in meters (0.35..2.5) |
| `-height height` | `2.25` | overall upright height in meters (1.0..5.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open open` | `0.35` | twin door open fraction (0.0 closed .. 1.0 wide open) |
| `-seed seed` | `1` | deterministic PRNG seed for weathering, spike, chain, and candle variation |
| `-spikes` | `true` | include internal forged spikes lining door interiors and chamber |
| `-style style` | `gothic` | sarcophagus style: gothic, reliquary, or crypt |
| `-width width` | `0.95` | overall shoulder width in meters (0.4..3.0) |

## kiln gen mesh ivstand

Generate procedural hospital IV drip stand, ICU infusion tower, blood-transfusion pole, field tripod, vintage, and sci-fi bio-infusion GLBs.

```sh
kiln gen mesh ivstand [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bags count` | `2` | hanging IV drip bags or bottles count (1..4; defaults to style count if omitted) |
| `-finish finish` |  | surface finish: chrome, clinical, olive, rusted, or scifi (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive pump LCD screens and glowing scifi vials |
| `-o file` |  | output GLB file (required) |
| `-pumps count` | `1` | pole-mounted digital infusion pumps count (0..3; defaults to style count if omitted) |
| `-scale scale` | `1` | uniform scale multiplier (0.1..10.0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle bag and tubing variation |
| `-style style` | `hospital` | IV stand style: hospital, icu, blood, field, vintage, or scifi |

## kiln gen mesh jeep

Generate a procedural off-road jeep GLB (military Willys, lifted trail 4x4, or safari canopy).

```sh
kiln gen mesh jeep [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth meters` |  | target length/depth in meters (0 uses style default; range \[1.5, 10.0\]) |
| `-height meters` |  | target height in meters (0 uses style default; range \[0.8, 5.0\]) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing twin round headlamps, off-road lightbar, and red taillights |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for wheel rotation and detail variation |
| `-style style` | `military` | jeep style: military (WWII Willys MB), trail (lifted 4x4 Wrangler), or safari (open-air wildlife canopy) |
| `-top` | `true` | include canvas canopy roof or roll-cage soft top |
| `-width meters` |  | target width in meters (0 uses style default; range \[0.8, 6.0\]) |

## kiln gen mesh jetpack

Generate procedural jetpack, rocket-belt, flight-pack, and hangar rack GLBs (scifi, retro, bounty, winged, steampunk, rack).

```sh
kiln gen mesh jetpack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | surface finish: chrome, tactical, bounty, brass, or arctic (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive thruster core and status strips |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for surface detail variation |
| `-style style` | `scifi` | jetpack style: scifi, retro, bounty, winged, steampunk, or rack |
| `-wings` |  | include deployable stabilizer wings |

## kiln gen mesh jetski

Generate procedural racing, standup, rescue, touring, hydrofoil, sport, coast-guard, and wave-runner personal watercraft GLBs.

```sh
kiln gen mesh jetski [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | racing stripe and sponson accent color in #RRGGBB hex (empty uses style default) |
| `-deck-color color` |  | upper deck and cowl color in #RRGGBB hex (empty uses style default) |
| `-height height` |  | overall craft height in meters (0 uses style default) |
| `-hull-color color` |  | lower hull fiberglass/carbon color in #RRGGBB hex (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall hull length in meters (0 uses style default) |
| `-lit` | `true` | with sport, coast-guard, wave-runner, illuminate navigation lights, dash display, and rescue strobe beacon |
| `-o file` |  | output GLB file (required) |
| `-seat-color color` |  | matte saddle seat and rubber footwell color in #RRGGBB hex (empty uses style default) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle hull variation |
| `-segments segments` | `20` | longitudinal hull and tube tessellation segments (8..64) |
| `-sponsons` | `true` | add contoured side hull stabilizer sponsons |
| `-steer-angle angle` |  | handlebar and jet-nozzle steering angle in degrees (-40..40, or -25..25 with sport, coast-guard, wave-runner, where it defaults to 0) |
| `-style style` | `racing` | watercraft style: racing, standup, rescue, touring, hydrofoil, or one of sport, coast-guard, wave-runner, the sport jet ski, the coast-guard rescue water-scooter and the touring wave runner |
| `-trim-color color` |  | metallic jet-nozzle, handlebar, and hardware color in #RRGGBB hex (empty uses style default) |
| `-width width` |  | maximum beam width in meters (0 uses style default) |

## kiln gen mesh jetty

Generate procedural coastal jetty and breakwater GLBs (breakwater, marsh, tetrapod, tropical, pontoon).

```sh
kiln gen mesh jetty [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-armor-count int` | `24` | number of armor boulders, tetrapods, bents, or flotation drums (0..200) |
| `-concrete-color color` | `#9e9b93` | concrete mole, promenade, and tetrapod color in #RRGGBB hex |
| `-height height` | `2.2` | deck height above waterline/seabed in meters (0.5..12) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lanterns int` | `4` | number of beacon, lantern, or power-pedestal light fixtures (0..40) |
| `-length length` | `18` | overall jetty length in meters (4..120) |
| `-light-color color` | `#ffb95a` | emissive beacon and resort lantern color in #RRGGBB hex |
| `-metal-color color` | `#4b5358` | rusted iron and steel hardware color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for rock, plank, and layout variation |
| `-segments segments` | `12` | radial segments for pilings, boulders, tetrapods, and drums (6..32) |
| `-stone-color color` | `#7c7d78` | granite riprap boulder and footing color in #RRGGBB hex |
| `-style style` | `breakwater` | jetty style: breakwater, marsh, tetrapod, tropical, or pontoon |
| `-width width` | `3.6` | walkway deck width in meters (1..24) |
| `-wood-color color` | `#8b623f` | weathered timber, teak, and thatch color in #RRGGBB hex |

## kiln gen mesh jukebox

Generate procedural jukebox hero prop GLBs (wurlitzer, chrome, wallbox, cyberpunk, steampunk, classic, diner, holographic).

```sh
kiln gen mesh jukebox [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-buttons buttons` |  | selection bank push-buttons (4..40, 0 = style default) |
| `-chrome-color color` |  | mirror chrome or brass trim color in #RRGGBB hex (empty = style default) |
| `-depth depth` |  | cabinet depth in meters (0 = style default) |
| `-grille-color color` |  | speaker grille cloth or baffle color in #RRGGBB hex (empty = style default) |
| `-height height` |  | overall prop height in meters (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | with -style classic, diner or holographic, illuminate rainbow/neon pilasters, bubble-tube trim, and backlit song-title strip |
| `-material material` |  | with -style classic, diner or holographic, cabinet material preset: walnut, cherry, turquoise, chrome, or obsidian (empty uses style default) |
| `-neon-a-color color` |  | primary emissive neon color in #RRGGBB hex (empty = style default) |
| `-neon-b-color color` |  | secondary emissive neon or title backlight color in #RRGGBB hex (empty = style default) |
| `-o file` |  | output GLB file (required) |
| `-records records` |  | visible vinyl records, pages, bars, or gears (1..24, 0 = style default) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle mechanical and light variation |
| `-segments segments` | `20` | radial arch and dome segments (8..64) |
| `-style style` | `wurlitzer` | jukebox style: wurlitzer, chrome, wallbox, cyberpunk, or steampunk, or classic, diner or holographic for the 1950s arched bubble-tube, 1970s diner vinyl and cyberpunk holographic wall-mount jukeboxes, which take -material and -lit and default to their own size and material and -seed 1 |
| `-width width` |  | cabinet width in meters (0 = style default) |
| `-wood-color color` |  | cabinet wood, paint, or chassis color in #RRGGBB hex (empty = style default) |

## kiln gen mesh junkship

Generate procedural East-Asian imperial merchant junk, river trading junk, and coastal pirate war junk GLBs with bamboo-battened lug sails.

```sh
kiln gen mesh junkship [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `15` | hull overall depth (length) in meters (> 0) |
| `-height height` | `12.5` | overall vessel and mast height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate hanging red paper and silk stern and cabin lanterns |
| `-o file` |  | output GLB file (required) |
| `-sail factor` | `0.8` | battened lug-sail billow and deploy factor in \[0.0, 1.0\] |
| `-seed seed` | `1` | deterministic PRNG seed for cargo, rigging, and wind wave variation |
| `-style style` | `merchant` | junk vessel style: merchant, river, or war |
| `-width width` | `4.8` | hull beam width in meters (> 0) |

## kiln gen mesh katana

Generate procedural Japanese katana, daisho stand, nodachi, tanto, cyberpunk thermal blade, and naginata GLBs.

```sh
kiln gen mesh katana [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-curve factor` | `1` | blade sori curvature factor (0..2) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-saya` | `true` | include lacquered saya scabbard or blade sheath |
| `-scale scale` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for blade and cord details |
| `-stand` |  | include horizontal katanakake display stand (default true for daisho) |
| `-style style` | `katana` | weapon style: katana, daisho, nodachi, tanto, cyber, or naginata |
| `-tsuba shape` | `round` | tsuba handguard shape: round, square, floral, or tactical |
| `-wrap wrap` | `black` | tsuka silk ito wrap: black, crimson, indigo, white, or cyber |

## kiln gen mesh kayak

Generate procedural kayak and double-bladed paddle GLBs (touring, whitewater, tandem, inuit, fishing, sea-touring, playboat, sit-on-top).

```sh
kiln gen mesh kayak [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cockpits cockpits` |  | number of cockpits in \[1, 2\] (0 uses style default) |
| `-deck-color color` |  | upper deck color in #RRGGBB hex (empty uses style default) |
| `-hull-color color` |  | lower hull color in #RRGGBB hex (empty uses style default) |
| `-hull-depth depth` |  | hull depth in meters in \[0.18, 0.70\], or \[0.22, 0.90\] with sea-touring, playboat, sit-on-top (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall hull length in meters in \[1.5, 8.0\], or \[1.5, 7.5\] with sea-touring, playboat, sit-on-top (0 uses style default) |
| `-o file` |  | output GLB file (required) |
| `-paddle` | `true` | include resting double-bladed paddle on deck |
| `-paddle-color color` |  | double-bladed paddle color in #RRGGBB hex (empty uses style default) |
| `-rocker rocker` | `-1` | bow and stern rocker upturn factor in \[0.0, 0.50\] (\< 0 uses style default) |
| `-seat-color color` |  | seat pan and backrest color in #RRGGBB hex (empty uses style default) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle rigging and paddle variation |
| `-segments segments` | `24` | hull cross-section segments (8..64) |
| `-style style` | `touring` | kayak style: touring, whitewater, tandem, inuit, fishing, or one of sea-touring, playboat, sit-on-top, the touring sea kayak with hatches and rudder, the whitewater playboat with grab handles and bumpers, and the sit-on-top fishing kayak with rod holders and tackle crate |
| `-trim-color color` |  | coaming, hatches, rigging, and hardware color in #RRGGBB hex (empty uses style default) |
| `-width width` |  | hull beam width in meters in \[0.40, 1.50\], or \[0.40, 1.80\] with sea-touring, playboat, sit-on-top (0 uses style default) |

## kiln gen mesh kayakrack

Generate procedural lakeside kayak and canoe storage rack GLBs with hulls, paddles, and life-vest hooks (lakeside, marina, canoe).

```sh
kiln gen mesh kayakrack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.1` | overall rack depth in meters (> 0) |
| `-height height` | `2.1` | overall rack height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-paddles` | `true` | include leaning kayak or canoe paddles |
| `-seed seed` | `1` | deterministic PRNG seed for hull palette and prop variation |
| `-style style` | `lakeside` | kayak rack style: lakeside, marina, or canoe |
| `-tiers tiers` | `3` | number of vertical storage tiers (1..4) |
| `-width width` | `2.4` | overall rack width in meters (> 0) |

## kiln gen mesh kennel

Generate procedural wooden hound doghouse, medieval castle hunting kennel stall, and military K9 chainlink enclosure GLBs (doghouse, medieval, military).

```sh
kiln gen mesh kennel [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bowls` | `true` | include food/water bowls, feed trough, or water bucket props |
| `-depth depth` |  | kennel depth in meters (0 uses style default; otherwise 0.5..8.0) |
| `-height height` |  | kennel height in meters (0 uses style default; otherwise 0.5..5.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for plank, shingle, and straw variation |
| `-style style` | `doghouse` | kennel style: doghouse, medieval, or military |
| `-width width` |  | kennel width in meters (0 uses style default; otherwise 0.5..8.0) |

## kiln gen mesh key

Generate procedural quest-item keys (skeleton, ornate, modern, arcane, keycard) with seeded bit teeth, PBR metals, and optional emissive gems.

```sh
kiln gen mesh key [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color #RRGGBB` |  | accent gem or stripe sRGB #RRGGBB color (empty uses style default) |
| `-gem` |  | add a faceted glowing gem or status accent in the key bow (enabled by default for ornate and arcane) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `0.14` | overall key length in metres (> 0) |
| `-metal-color #RRGGBB` |  | primary metal sRGB #RRGGBB base color (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for bit tooth profile variation |
| `-style style` | `skeleton` | key style: skeleton, ornate, modern, arcane, or keycard |
| `-teeth N` | `3` | number of bit notches or cuts N (2-6) |

## kiln gen mesh kiln

Generate procedural pottery, brick oven, studio, anagama, industrial rotary, brick beehive, tunnel anagama, and electric kiln GLBs.

```sh
kiln gen mesh kiln [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chimney multiplier` | `1` | chimney height multiplier (0.5..2.0) |
| `-depth depth` |  | with -style brick-beehive, tunnel-anagama or electric, overall kiln depth in meters (0 uses style default; 0.2..30.0) |
| `-finish finish` | `brick` | surface finish: brick, clay, stone, steel, or weathered |
| `-height height` |  | with -style brick-beehive, tunnel-anagama or electric, overall kiln height in meters (0 uses style default; 0.2..30.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing firemouth coals, embers, or burner glow |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | with -style brick-beehive, tunnel-anagama or electric, open fraction, 0 or 1: open kiln door or lid to reveal interior shelves and ceramic vessels |
| `-pots int` | `4` | number of terracotta ceramic vessels or amphorae beside kiln (0..8) |
| `-scale scale` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for pottery, ember, and masonry variation |
| `-style style` | `beehive` | kiln style: beehive, bottle, studio, anagama, brickoven, or rotary, or brick-beehive, tunnel-anagama or electric for the brick bottle kiln, wood-fired tunnel kiln and electric studio kiln with interior shelves, which take -width, -depth, -height and -open 1 to open the door or lid, and default to their own size, a closed door and -lit false |
| `-width width` |  | with -style brick-beehive, tunnel-anagama or electric, overall kiln width in meters (0 uses style default; 0.2..30.0) |

## kiln gen mesh kiosk

Generate procedural street-vendor kiosks and food stalls (yatai, newsstand, ticket, foodcart, cyberpunk) with awnings, glowing signs/lanterns, and optional customer stools.

```sh
kiln gen mesh kiosk [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-awning-color #RRGGBB` |  | awning, noren, umbrella, or shutter sRGB #RRGGBB base color (empty uses style default) |
| `-body-color #RRGGBB` |  | booth body sRGB #RRGGBB base color (empty uses style default) |
| `-depth depth` |  | kiosk depth in metres (0 uses style default) |
| `-glow-color #RRGGBB` |  | emissive lantern, marquee, or neon sRGB #RRGGBB base color (empty uses style default) |
| `-height height` |  | kiosk height in metres (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate paper lanterns, interior bulb, backlit ads, or neon marquee signs |
| `-o file` |  | output GLB file (required) |
| `-stools` | `true` | add front customer stools along the counter (defaults true for yatai and cyberpunk, false for others unless set) |
| `-style style` | `yatai` | kiosk style: yatai, newsstand, ticket, foodcart, or cyberpunk; kiln gen mesh newsstand is the full version of newsstand |
| `-width width` |  | kiosk width in metres (0 uses style default) |

## kiln gen mesh kitchen

Generate procedural kitchen counter, stove, fridge, island, and tavern bar GLBs.

```sh
kiln gen mesh kitchen [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` | `#d8d2c5` | cabinet or enamel body base color in #RRGGBB hex |
| `-depth depth` |  | unit depth in meters (0 uses style default) |
| `-height height` |  | unit height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metal-color color` | `#c8cfd6` | hardware and metal base color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-style style` | `counter` | kitchen prop style: counter, stove, fridge, island, or bar; kiln gen mesh kitchenisland is the full version of island |
| `-top-color color` | `#8c6239` | countertop or ledge base color in #RRGGBB hex |
| `-width width` |  | unit width in meters (0 uses style default) |

## kiln gen mesh kitchenisland

Generate procedural kitchen and commercial chef prep island GLBs (modern, farmhouse, chef).

```sh
kiln gen mesh kitchenisland [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1` | island depth in meters (0.65..1.8) |
| `-height height` | `0.92` | countertop height in meters (0.75..1.2) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-props` | `true` | include cutting board, knife block, fruit bowl, copper pots, and barstools |
| `-seed seed` | `1` | deterministic PRNG seed for prop placement and cookware variation |
| `-style style` | `modern` | kitchen island style: modern, farmhouse, or chef |
| `-width width` | `2.2` | island width in meters (1.2..4.5) |

## kiln gen mesh kotatsu

Generate procedural Japanese kotatsu heated table setpieces (classic, ryokan, modern, round, summer, hearth).

```sh
kiln gen mesh kotatsu [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | fabric color theme: indigo, crimson, plaid, cream, or matcha (empty uses style default) |
| `-cushions cushions` | `4` | number of zabuton floor cushions or zaisu chairs (0..4) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for prop and fabric variation |
| `-style style` | `classic` | kotatsu style: classic, ryokan, modern, round, summer, or hearth |
| `-tatami` | `true` | include woven tatami floor mat base with brocade border |
| `-tea` | `true` | include teapot, teacups, and mikan tangerine bowl (or style tabletop props) |

## kiln gen mesh labcentrifuge

Generate procedural bio-lab and sci-fi centrifuge GLBs (benchtop, floor, scifi).

```sh
kiln gen mesh labcentrifuge [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | chassis depth in meters (0 uses style default) |
| `-height height` |  | chassis height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | enable glowing digital RPM/timer readout and status LEDs |
| `-material material` |  | chassis material preset: clinical, steel, biohazard, or scifi (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-open factor` | `0.45` | hinged lid opening factor (0..1) |
| `-seed seed` | `1` | deterministic PRNG seed for sample liquid variation |
| `-style style` | `benchtop` | centrifuge style: benchtop, floor, or scifi |
| `-tubes tubes` | `8` | number of seated sample test tubes in the rotor (4..12) |
| `-width width` |  | chassis width in meters (0 uses style default) |

## kiln gen mesh ladder

Generate procedural wooden, steel, caged, rope, and step ladder GLBs.

```sh
kiln gen mesh ladder [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-brackets` | `true` | add wall standoff mounting brackets on steel and caged ladders |
| `-height height` | `3` | overall vertical ladder height in meters (0.6..30.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lean degrees` |  | lean angle in degrees for wood and steel ladders (0..25) |
| `-o file` |  | output GLB file (required) |
| `-rail-color color` |  | rail material base color in #RRGGBB hex (empty uses style default) |
| `-rung-color color` |  | rung material base color in #RRGGBB hex (empty uses style default) |
| `-rungs rungs` |  | number of rungs (0 auto-calculates at ~0.3m spacing; 2..100) |
| `-seed seed` | `1` | deterministic PRNG seed for organic variation on wood and rope ladders |
| `-style style` | `wood` | ladder style: wood, steel, caged, rope, or step |
| `-width width` | `0.5` | ladder width between rail centers in meters (0.25..2.0) |

## kiln gen mesh lamp

Generate grounded game lighting prop GLBs with emissive glow materials.

```sh
kiln gen mesh lamp [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` | `#2a2e34` | body material base color in #RRGGBB hex |
| `-glow-color color` |  | emissive glow color in #RRGGBB hex (default depends on style) |
| `-glow-strength factor` | `2.5` | emissive intensity factor (>= 0) |
| `-height height` |  | prop height in meters (0 uses style default: 3.5 streetlamp/scifi, 1.0 bollard, 0.6 torch, 0.4 lantern) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-style style` | `streetlamp` | lighting prop style: streetlamp, torch, lantern, bollard, or scifi |

## kiln gen mesh lander

Generate procedural planetary orbital descent lander GLBs (lunar, cargo, colony).

```sh
kiln gen mesh lander [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `4.8` | overall lander footprint depth in meters (1.5..24.0) |
| `-height height` | `5.6` | overall lander height in meters (1.5..24.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-legs legs` |  | number of landing legs (0 for style default: lunar 4, cargo 4, colony 6; or 3..8) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for hull greebles, cargo layout, and antenna orientation |
| `-segments segments` | `20` | radial geometry segments (8..64) |
| `-style style` | `lunar` | lander style: lunar, cargo, or colony |
| `-width width` | `4.8` | overall lander footprint width in meters (1.5..24.0) |

## kiln gen mesh lantern

Generate a procedural handheld, paper, stone, hurricane, or wall-mounted lantern GLB with emissive core.

```sh
kiln gen mesh lantern [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-frame-color #RRGGBB` |  | optional sRGB #RRGGBB override for the frame material |
| `-glow-color #RRGGBB` |  | optional sRGB #RRGGBB override for the glowing glass/paper core material |
| `-handle` | `true` | include top carrying bail ring, hanging chain hook, or roof finial ring |
| `-height metres` |  | overall lantern height in metres (0 uses style default: 0.42m, or 1.4m for stone) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate the emissive glass/paper core material |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic variation seed |
| `-style string` | `medieval` | lantern style: medieval, paper, stone, hurricane, or wall; kiln gen mesh pagodalantern is the full version of stone |

## kiln gen mesh lanternpost

Generate procedural medieval timber crossroads, Victorian gaslight, and fantasy elven twin-arm lantern post GLBs.

```sh
kiln gen mesh lanternpost [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall depth in metres (0 preserves style proportion) |
| `-height height` |  | overall post height in metres (0 uses style default: 3.2 timber, 3.6 victorian, 3.8 elven) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate the candle flame, gas mantle, or elven crystal core |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for organic detail variation |
| `-style style` | `timber` | lantern post style: timber, victorian, or elven |
| `-width width` |  | overall lateral width in metres (0 preserves style proportion) |

## kiln gen mesh lasercannon

Generate procedural sci-fi quad turbolaser battery, orbital anti-ship beam turret, and heavy tripod laser cannon GLBs.

```sh
kiln gen mesh lasercannon [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall depth in meters (0.40..30; 0 uses style default) |
| `-elev degrees` | `12` | barrel elevation degrees (-20..75) |
| `-height height` |  | overall height in meters (0.40..20; 0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lens-color color` |  | emissive lens color: red, green, or cyan (default: style preset) |
| `-lit` | `true` | illuminate emissive focusing lenses, muzzle cores, and power indicators |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for hull greeble and detail variation |
| `-style style` | `quad` | laser cannon style: quad, orbital, or tripod |
| `-width width` |  | overall width in meters (0.40..25; 0 uses style default) |
| `-yaw degrees` |  | turret azimuth degrees (-180..180) |

## kiln gen mesh laserturret

Generate procedural sci-fi automated defense laser turret GLBs (sentry, ceiling, orbital).

```sh
kiln gen mesh laserturret [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall footprint depth in meters (0.30..25; 0 uses style default) |
| `-elev degrees` | `8` | barrel elevation degrees (-45..75) |
| `-height height` |  | overall turret height in meters (0.30..25; 0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing energy capacitor cells, focusing crystal aperture, and targeting optic |
| `-material preset` | `military` | armor material preset: military, stealth, ceramic, industrial, or orbital |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for panel greebles, bolts, and conduit variation |
| `-style style` | `sentry` | laser turret style: sentry, ceiling, or orbital |
| `-width width` |  | overall footprint width in meters (0.30..25; 0 uses style default) |
| `-yaw degrees` |  | turret azimuth degrees (-180..180) |

## kiln gen mesh lathe

Generate procedural industrial engine, CNC, vintage, woodworking, benchtop, and sci-fi lathe GLBs.

```sh
kiln gen mesh lathe [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` | `industrial` | finish color scheme: industrial, green, blue, rusted, or scifi |
| `-guard` | `true` | include chuck or splash safety guard |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for carriage, chuck, and workpiece variation |
| `-style style` | `engine` | lathe style: engine, cnc, vintage, wood, bench, or scifi |
| `-workpiece` | `true` | include mounted metal or wood workpiece in chuck |

## kiln gen mesh launchramp

Generate procedural vehicle launch ramp GLBs (stunt, motocross, scifi).

```sh
kiln gen mesh launchramp [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-curve factor` | `0.55` | ramp profile concavity factor in \[0.0, 1.0\] (0 = straight wedge, 1 = steep kicker) |
| `-guardrails` | `true` | include side safety guardrails and chevron guide strips |
| `-height height` |  | takeoff lip height in meters (0 uses style default; 1.0..14.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall ramp length in meters (0 uses style default; 4.0..40.0) |
| `-lit` | `true` | enable glowing directional boost chevrons and edge runway lights |
| `-material preset` |  | material preset: steel, timber, alloy, weathered, or neon (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for structural and surface detail variation |
| `-style style` | `stunt` | launch ramp style: stunt, motocross, or scifi |
| `-width width` |  | overall ramp deck width in meters (0 uses style default; 2.0..20.0) |

## kiln gen mesh launchsite

Generate procedural rocket launchsite megastructure GLBs (orbital, silo, seaplatform, massdriver, retro).

```sh
kiln gen mesh launchsite [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-concrete-color color` | `#8a8d91` | reinforced concrete pad and bunker color in #RRGGBB hex |
| `-door-open fraction` | `0.45` | blast door slide, swing-arm retraction, or sled fraction (0..1) |
| `-glow-color color` | `#38d8ff` | emissive beacon, floodlight, and accelerator coil color in #RRGGBB hex |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-masts masts` | `4` | number of perimeter lightning or floodlight masts (0..12) |
| `-o file` |  | output GLB file (required) |
| `-pad-radius radius` | `18` | overall launchpad base radius in meters (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for layout variation |
| `-segments segments` | `20` | radial cylinder and sphere segments (8..64) |
| `-steel-color color` | `#b83a2b` | painted steel tower, truss, and blast-door color in #RRGGBB hex |
| `-style style` | `orbital` | launchsite style: orbital, silo, seaplatform, massdriver, or retro |
| `-swing-arms coils` | `4` | number of umbilical swing arms, service platforms, or accelerator coils (0..12) |
| `-tank-color color` | `#e6e9ec` | cryogenic tank, dome, and crew walkway color in #RRGGBB hex |
| `-tower-height height` | `32` | umbilical tower, crane, or railgun ramp height in meters (> 0) |
| `-warning-color color` | `#e8a820` | hazard bollard, stripe, and clamp color in #RRGGBB hex |

## kiln gen mesh lawnmower

Generate procedural lawnmower prop GLBs (push, riding, zeroturn, reel, robot, electric).

```sh
kiln gen mesh lawnmower [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bag` | `true` | include rear grass-catcher bag attachment |
| `-color color` |  | body paint color: red, green, yellow, orange, or blue (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for tire tread and fabric variation |
| `-style style` | `push` | lawnmower style: push, riding, zeroturn, reel, robot, or electric |

## kiln gen mesh levelcrossing

Generate procedural railway level-crossing gate and crossbuck flasher GLBs (american, japanese, rural).

```sh
kiln gen mesh levelcrossing [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.2` | foundation or sleeper apron depth in meters (0.4..4.0) |
| `-height height` | `4` | signal mast height in meters (2.0..7.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate emissive red signal lamps and amber indicator lights |
| `-o file` |  | output GLB file (required) |
| `-open factor` |  | barrier arm lift factor in \[0, 1\] (0=lowered, 1=raised) |
| `-seed seed` | `1` | deterministic PRNG seed for hardware and surface variation |
| `-style style` | `american` | level crossing style: american, japanese, or rural |
| `-width width` | `4.5` | barrier arm span width in meters (1.8..12.0) |

## kiln gen mesh library

Generate procedural Beaux-Arts, Gothic, arcane, modern, and Victorian reading-room library GLBs.

```sh
kiln gen mesh library [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | lamp/rune/banker-shade emissive accent color in #RRGGBB hex (empty uses style default) |
| `-columns columns` | `6` | portico/colonnade/buttress/gallery columns count (2..16) |
| `-glass-color color` |  | window/curtain-glass/skylight color in #RRGGBB hex (empty uses style default) |
| `-height height` | `10.5` | overall main wall height in meters (> 0; defaults to style size when unset) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `24` | overall X-axis length in meters (> 0; defaults to style size when unset) |
| `-o file` |  | output GLB file (required) |
| `-roof-color color` |  | copper/slate roof and dome base color in #RRGGBB hex (empty uses style default) |
| `-seed seed` | `1` | deterministic PRNG seed for architectural and book-row variation |
| `-segments segments` | `20` | radial segments for domes, columns, arches, and lamps (8..64) |
| `-shelves shelves` | `5` | bookshelf tiers or timber louver density shelves (2..12) |
| `-steps steps` | `6` | entry staircase or terrace steps count (1..20) |
| `-stone-color color` |  | limestone/concrete/masonry base color in #RRGGBB hex (empty uses style default) |
| `-style style` | `classical` | library style: classical, gothic, arcane, modern, or readingroom |
| `-width width` | `16` | overall Z-axis width in meters (> 0; defaults to style size when unset) |
| `-wood-color color` |  | oak/mahogany/timber base color in #RRGGBB hex (empty uses style default) |

## kiln gen mesh lifeboat

Generate procedural SOLAS enclosed lifeboats, classic clinker wooden ocean-liner lifeboats, and inflatable rescue rafts as GLBs (solas, wooden, raft).

```sh
kiln gen mesh lifeboat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chocks` | `true` | include steel or timber deck support cradle chocks |
| `-depth depth` |  | hull length depth along Z in meters (0 uses style default) |
| `-height height` |  | overall vessel height along Y in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing top SOS distress strobe beacon |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for hull, rope, and detail variation |
| `-style style` | `solas` | lifeboat style: solas, wooden, or raft |
| `-width width` |  | hull beam width along X in meters (0 uses style default) |

## kiln gen mesh lifeguardchair

Generate procedural beachfront timber lifeguard chair, poolside stainless stand, and baywatch observation tower GLBs.

```sh
kiln gen mesh lifeguardchair [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall footprint depth in meters (> 0; 0 uses style default) |
| `-gear` | `true` | include hanging life-ring and rescue buoy or paddleboard |
| `-height height` |  | reference chair or tower height in meters (> 0; 0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for gear angle and flag wave variation |
| `-style style` | `beach` | lifeguard chair style: beach, pool, or tower |
| `-umbrella` | `true` | include sun umbrella or shade canopy |
| `-width width` |  | overall chair or deck width in meters (> 0; 0 uses style default) |

## kiln gen mesh lifering

Generate procedural maritime lifebuoy ring, pier rescue cabinet, dock post, vintage liner, poolside station, and ship-rail cradle GLBs.

```sh
kiln gen mesh lifering [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color scheme` |  | lifebuoy color scheme: orange, red, white, yellow, or vintage (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-post` |  | include pier mounting post or stand (defaults true for cabinet, post, and pool) |
| `-rope` | `true` | include looped grab rope and coiled throw line |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-style style` | `ring` | lifebuoy style: ring, cabinet, post, vintage, pool, or shiprail |

## kiln gen mesh lift

Generate procedural hydraulic scissor lift, two-post car lift, freight cage, pallet jack, engine hoist, and sci-fi grav-lift GLBs.

```sh
kiln gen mesh lift [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` | `yellow` | painted steel color scheme: yellow, blue, red, orange, or scifi |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lift extension` | `0.35` | normalized lift extension height (0.0..1.0) |
| `-o file` |  | output GLB file (required) |
| `-rails` | `true` | include safety guardrails and protective barriers |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for mechanical detail variation |
| `-style style` | `scissor` | lift style: scissor, carlift, freight, palletjack, enginehoist, or scifi; kiln gen mesh palletjack is the full version of palletjack |

## kiln gen mesh lighthouse

Generate procedural lighthouse landmark GLBs (coastal, stone, harbor, pharos, scifi).

```sh
kiln gen mesh lighthouse [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base-radius radius` | `3.2` | tower base radius in meters (> 0) |
| `-gallery-radius radius` | `2.4` | cantilevered gallery deck radius in meters (> 0) |
| `-height height` | `24` | overall lighthouse height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-light-color color` | `#ffdf7a` | emissive beacon and lantern color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-roof-color color` | `#2d5c4e` | roof, cupola, and ironwork color in #RRGGBB hex |
| `-seed seed` | `1` | deterministic PRNG seed for architectural variation |
| `-segments segments` | `24` | radial tower segments (8..64) |
| `-stone-color color` | `#787670` | foundation plinth and stone annex color in #RRGGBB hex |
| `-stripe-color color` | `#c42820` | stripe and trim band color in #RRGGBB hex |
| `-stripes count` | `5` | alternating horizontal stripe count (0..24) |
| `-style style` | `coastal` | lighthouse style: coastal, stone, harbor, pharos, or scifi; kiln gen kit dock -type lighthouse makes a lighthouse on a waterline foundation, and kiln gen kit lighthouse makes coastal lighthouse kit props |
| `-top-radius radius` | `1.8` | tower top radius in meters (> 0) |
| `-tower-color color` | `#e8e6e0` | main tower masonry/metal color in #RRGGBB hex |

## kiln gen mesh lighthousebeacon

Generate procedural Fresnel lighthouse lantern assembly, harbor breakwater steel beacon tower, and coastal stone fire-brazier beacon GLBs.

```sh
kiln gen mesh lighthousebeacon [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-beacon-color color` |  | signal light / marine livery color: amber, red, green, white (empty uses style default) |
| `-depth depth` |  | overall Z depth in metres (0 uses style default; else in \[0.5, 50\]) |
| `-height height` |  | overall Y height in metres (0 uses style default; else in \[0.5, 50\]) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive glowing Fresnel lamp, navigation beacon, or fire-brazier flame |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for masonry, boulder, and flame variation |
| `-style style` | `fresnel` | coastal beacon style: fresnel, breakwater, firebeacon |
| `-width width` |  | overall X width in metres (0 uses style default; else in \[0.5, 50\]) |

## kiln gen mesh lighthouseprop

Generate procedural coastal lighthouse tower and beacon GLBs (coastal, skeletal, scifi).

```sh
kiln gen mesh lighthouseprop [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base-radius radius` | `3.2` | foundation plinth radius in meters (1.2..12.0) |
| `-height height` | `22` | overall tower height in meters (8.0..80.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate the rotating Fresnel lens or laser beacon core |
| `-material preset` |  | material preset: classic, weathered, iron, titanium, or granite (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for lens angle and detail variation |
| `-style style` | `coastal` | lighthouse style: coastal, skeletal, or scifi |

## kiln gen mesh lightship

Generate procedural coast-guard lightship, harbor tugboat, and coastal research vessel GLBs.

```sh
kiln gen mesh lightship [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall vessel length/depth in meters (0 uses style default) |
| `-height height` |  | overall vessel height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive Fresnel beacon, navigation lights, and glowing cabin windows |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle deck and mast variation |
| `-style style` | `lightship` | vessel style: lightship, tugboat, or research |
| `-width width` |  | hull beam width in meters (0 uses style default) |

## kiln gen mesh loadingdock

Generate procedural warehouse truck loading dock bay, factory freight platform, and starport cargo apron GLBs.

```sh
kiln gen mesh loadingdock [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` | `5` | overall dock and apron depth along Z in metres (2.8..12.0) |
| `-height metres` | `4.8` | overall bay facade height along Y in metres (3.2..9.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate red/green dock-lock traffic signal and overhead bay floodlight |
| `-material material` | `concrete` | surface material preset: concrete, weathered, industrial, or titanium |
| `-o file` |  | output GLB file (required) |
| `-open ratio` | `0.35` | bay roll-up or blast door opening ratio (0.0..1.0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle structural detail variation |
| `-style style` | `warehouse` | loading dock style: warehouse, factory, or starport |
| `-width metres` | `6` | overall bay width along X in metres (3.5..14.0) |

## kiln gen mesh locker

Generate procedural school, gym, station, military, parcel, and horror locker bank GLBs.

```sh
kiln gen mesh locker [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bays bays` | `4` | number of side-by-side locker bays (2..6) |
| `-bench` |  | include wooden locker-room bench in front |
| `-color color` |  | locker finish color: blue, gray, red, green, olive, or rusted (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open-bay 0..6` |  | 1-based index of locker door swung open (0..6, 0 = all closed) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for hardware, prop, and wear variation |
| `-style style` | `school` | locker style: school, gym, station, military, parcel, or horror |

## kiln gen mesh loggingtruck

Generate procedural Pacific-Northwest heavy timber semi-truck, grapple loader, and articulated log-forwarder GLBs.

```sh
kiln gen mesh loggingtruck [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth meters` | `11.5` | overall vehicle length along Z in meters in \[5.0, 22.0\] |
| `-height meters` | `3.8` | overall crown height above Y=0 in meters in \[2.4, 7.5\] |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate headlights, taillights, and roof amber clearance beacons |
| `-logs logs` | `10` | number of stacked timber logs (0..18) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for log taper, bark ridges, and length stagger |
| `-style style` | `semi` | logging truck style: semi, grapple, or forwarder |
| `-width meters` | `2.6` | overall truck width along X in meters in \[1.8, 5.0\] |

## kiln gen mesh longship

Generate procedural Norse Viking longship GLBs: dragon-prow drakkar war ship, wide trading knarr, and sleek raiding snekkja.

```sh
kiln gen mesh longship [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` | `18` | hull overall length along Z in metres (> 0) |
| `-height metres` | `11.5` | overall mast height along Y in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-sail factor` | `0.8` | square wool sail deploy and billow factor in \[0, 1\] |
| `-seed seed` | `1` | deterministic PRNG seed for plank, shield, cargo, and sail variation |
| `-shields` | `true` | mount painted round bossed shields along port and starboard gunwale rails |
| `-style style` | `drakkar` | Viking ship style: drakkar, knarr, or snekkja |
| `-width metres` | `4.2` | hull beam width along X in metres (> 0) |

## kiln gen mesh loom

Generate procedural weaving loom GLBs (floor, tapestry, viking, industrial, tabletop, workshop).

```sh
kiln gen mesh loom [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bench` | `true` | include weaver's wooden bench and yarn basket |
| `-cloth-color color` | `crimson` | woven cloth color: crimson, indigo, emerald, ochre, or linen |
| `-finish finish` | `oak` | loom frame material finish: oak, walnut, weathered, or iron |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform output scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle handcrafted variation |
| `-style style` | `floor` | loom style: floor, tapestry, viking, industrial, tabletop, or workshop |

## kiln gen mesh lootbox

Generate procedural supply-drop crates, sci-fi rarity loot pods, battle-royale air-drops, tactical weapon cases, and relic lockbox GLBs.

```sh
kiln gen mesh lootbox [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-beacon` |  | attach a vertical signal antenna and strobe beacon |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | open fraction, 0 or 1: hinge lid open at an angle revealing interior tray and loot |
| `-rarity tier` | `rare` | rarity emissive tier: common, rare, epic, legendary, or mythic |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for micro-detail variation |
| `-style style` | `scifi` | lootbox style: scifi, airdrop, weaponcase, legendary, cyber, or open |

## kiln gen mesh luggagecart

Generate procedural luggage cart GLBs (bellhop birdcage, airport nesting trolley, vintage platform cart) with optional stacked suitcases.

```sh
kiln gen mesh luggagecart [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `1.92` | overall cart height along Y in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `1.22` | overall cart length along Z in meters (> 0) |
| `-luggage int` | `2` | number of stacked suitcases/trunks on the deck (0..4) |
| `-material preset` | `auto` | frame material preset: auto, brass, chrome, aluminum, bronze, or aged |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for luggage layout and caster angle variation |
| `-style style` | `bellhop` | cart style: bellhop, airport, or vintage |
| `-width width` | `0.66` | overall cart width along X in meters (> 0) |

## kiln gen mesh mace

Generate procedural medieval flanged mace, morningstar, paladin mace, war-maul, royal scepter, and studded war club GLBs.

```sh
kiln gen mesh mace [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` | `steel` | metal finish: steel, darkiron, gold, bronze, or weathered |
| `-flanges N` | `6` | number of flanges, spike columns, or stud rows N (4..10) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle craft variation |
| `-spikes` | `true` | include crown or head thrusting spikes |
| `-stand` |  | include oak weapon display plinth |
| `-style style` | `flanged` | mace style: flanged, morningstar, paladin, maul, scepter, or club |

## kiln gen mesh magicmirror

Generate procedural fantasy magic mirror GLBs (gilded, gothic, tabletop).

```sh
kiln gen mesh magicmirror [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.48` | overall mirror depth in meters (> 0; auto-adjusted per style when unset) |
| `-height height` | `2.35` | overall mirror height in meters (> 0; auto-adjusted per style when unset) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive arcane scrying shimmer, cabochon gems, runes, or candle flames |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for arcane ripple, filigree, and tilt variation |
| `-style style` | `gilded` | magic mirror style: gilded, gothic, or tabletop |
| `-width width` | `1.1` | overall mirror width in meters (> 0; auto-adjusted per style when unset) |

## kiln gen mesh mahjong

Generate procedural mahjong parlor table GLBs (classic, automatic, teahouse).

```sh
kiln gen mesh mahjong [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` | `0.94` | table top depth along Z in metres (> 0) |
| `-height metres` | `0.76` | table perimeter rail height above Y=0 in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | enable glowing digital dice console and score displays on automatic style |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for mid-game tile layout, discards, and drawer offsets |
| `-style style` | `classic` | mahjong table style: classic, automatic, or teahouse |
| `-tiles` | `true` | include 4 stacked tile walls, player hands, central discards, wind cube, and dice |
| `-width metres` | `0.94` | table top width along X in metres (> 0) |

## kiln gen mesh mailbox

Generate grounded procedural mailbox and postbox props (suburban, pillar, street, japanese, wall, victorian-pillar, navy-collection, retro-twin-slot, american, british, twin-slot).

```sh
kiln gen mesh mailbox [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` |  | mailbox body material color in #RRGGBB hex (default depends on style) |
| `-depth depth` |  | with -style victorian-pillar, navy-collection or retro-twin-slot, overall prop depth in meters (0 uses style default; 0.15..6.0); with -style american, british or twin-slot, overall depth along Z (0 = style default; 0.25..2.0) |
| `-flag-color color` |  | flag, handle, or trim material color in #RRGGBB hex (default depends on style) |
| `-flag-up` |  | raise the outgoing-mail signal flag vertically on suburban mailboxes |
| `-height height` | `1.25` | overall prop height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material preset` | `default` | with -style american, british or twin-slot, material preset: default, postal-blue, royal-red, weathered, vintage-green, or brushed-steel |
| `-o file` |  | output GLB file (required) |
| `-open-angle angle` |  | front mail door, chute, or lid opening angle in degrees (0..110) |
| `-post-color color` |  | post, plinth, or mount material color in #RRGGBB hex (default depends on style) |
| `-seed seed` |  | deterministic variation seed (0 disables variation) |
| `-style style` | `suburban` | mailbox style: suburban, pillar, street, japanese, or wall; victorian-pillar, navy-collection or retro-twin-slot for the Victorian pillar postbox, navy-blue street collection box and retro twin-slot Japanese postbox, which take -width and -depth and -open-angle 0 to 65, and default to their own size, -open-angle 0 and -seed 1; or american, british or twin-slot for the American collection mailbox, British royal pillar postbox and Japanese twin-slot pedestal postbox, which take -width, -depth and -material and -open-angle up to 58, 54 and 55 degrees, and default to their own size, a closed chute and -seed 1 |
| `-width width` |  | with -style victorian-pillar, navy-collection or retro-twin-slot, overall prop width in meters (0 uses style default; 0.15..6.0); with -style american, british or twin-slot, overall width along X (0 = style default; 0.25..2.0) |

## kiln gen mesh mailtruck

Generate procedural Grumman LLV postal mail truck, European royal-post panel van, and vintage parcel delivery van GLBs.

```sh
kiln gen mesh mailtruck [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | vehicle body length/depth in meters (0 uses style default) |
| `-height height` |  | vehicle total height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | enable glowing headlights, red taillights, and amber roof beacon |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | open fraction, 0 or 1: open curbside sliding door and rear cargo door to reveal mail trays and parcels |
| `-seed seed` | `1` | deterministic PRNG seed for cargo and parcel layout |
| `-style style` | `llv` | mail truck style: llv, royal, or vintage |
| `-width width` |  | vehicle body width in meters (0 uses style default) |

## kiln gen mesh mainframe

Generate procedural retro and sci-fi mainframe computer bank GLBs (ibm360, bunker, vaulttec, pdp, cyberpunk).

```sh
kiln gen mesh mainframe [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | secondary panel, door, and console color in #RRGGBB hex (empty uses style default) |
| `-bays bays` | `3` | number of cabinet bays (1..8) |
| `-chassis-color color` |  | painted steel cabinet color in #RRGGBB hex (empty uses style default) |
| `-depth depth` | `1.05` | overall mainframe depth in meters (> 0) |
| `-glass-color color` |  | tinted glass window, CRT, and tube color in #RRGGBB hex (empty uses style default) |
| `-height height` | `2.05` | overall mainframe height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-led-a-color color` |  | primary emissive LED, CRT trace, or conduit color in #RRGGBB hex (empty uses style default) |
| `-led-b-color color` |  | secondary emissive status lamp or filament color in #RRGGBB hex (empty uses style default) |
| `-lights lights` | `16` | status indicator lights per register row (0..64) |
| `-metal-color color` |  | brushed metal trim, hub, and hardware color in #RRGGBB hex (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-reels reels` | `2` | magnetic tape reels per tape bay (0..8) |
| `-seed seed` | `1` | deterministic PRNG seed for lamp states and reel angles |
| `-segments segments` | `20` | radial segments for tape reels, dials, and tubes (8..64) |
| `-style style` | `ibm360` | mainframe style: ibm360, bunker, vaulttec, pdp, or cyberpunk |
| `-width width` | `2.8` | overall mainframe bank width in meters (> 0) |

## kiln gen mesh manaforge

Generate procedural fantasy mana forge GLBs (arcane, dwarven, crystal).

```sh
kiln gen mesh manaforge [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `2.6` | overall forge depth along Z in meters (0.8..12.0) |
| `-height height` | `3` | overall forge height along Y in meters (1.0..12.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for crystal facets, rune accents, and prop variation |
| `-style style` | `arcane` | forge style: arcane, dwarven, or crystal |
| `-width width` | `2.6` | overall forge width along X in meters (0.8..12.0) |

## kiln gen mesh manholecover

Generate procedural urban cast-iron sewer manhole cover, hinged storm-drain grate, and sci-fi sub-deck hatch GLBs (sewer, grate, scifi).

```sh
kiln gen mesh manholecover [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-collar preset` | `concrete` | outer collar ring preset: concrete, asphalt, iron, or steel |
| `-diameter diameter` |  | cover diameter in meters for circular styles (0 = style default; 0.30..2.50) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material preset` | `castiron` | cover metal preset: castiron, rusted, galvanized, bronze, or titanium |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | lid opening fraction in \[0.0, 1.0\] (0 = seated flush, 1 = ajar/open revealing shaft rim and ladder rung) |
| `-seed seed` | `1` | deterministic PRNG seed for lug wear, bolt angle, and lid offset variation |
| `-style style` | `sewer` | manhole cover style: sewer, grate, or scifi |
| `-thickness thickness` |  | cover and collar thickness in meters (0 = style default; 0.02..0.30) |
| `-width width` |  | outer frame width in meters for square grate style (0 = style default; 0.30..2.50) |

## kiln gen mesh mannequin

Generate procedural fashion, tailor, artist, crash-test, horror, and cyber mannequin GLBs.

```sh
kiln gen mesh mannequin [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | surface finish: white, linen, wood, yellow, chrome, or weathered (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-pose pose` |  | mannequin pose: neutral, contrapposto, action, or seated (empty uses style default) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for pose, crack, and detail variation |
| `-stand` | `true` | include circular glass/wood display plinth or tripod pedestal |
| `-style style` | `fashion` | mannequin style: fashion, tailor, artist, crashtest, horror, or cyber |

## kiln gen mesh mausoleum

Generate procedural mausoleum and crypt landmark GLBs (classical, gothic, egyptian, rotunda, ruined).

```sh
kiln gen mesh mausoleum [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | trim, gold, moss, or plinth color in #RRGGBB hex (style default when empty) |
| `-columns columns` | `4` | portico or colonnade columns count (2..16) |
| `-depth depth` | `7.2` | overall footprint depth in meters (> 0) |
| `-door-open fraction` |  | crypt door opening fraction (0..1) |
| `-glow-color color` |  | emissive interior or stained-glass color in #RRGGBB hex (style default when empty) |
| `-height height` | `5.4` | overall landmark height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metal-color color` |  | crypt door and ironwork color in #RRGGBB hex (style default when empty) |
| `-o file` |  | output GLB file (required) |
| `-roof-color color` |  | roof or dome color in #RRGGBB hex (style default when empty) |
| `-seed seed` | `1` | deterministic PRNG seed for weathering and variation |
| `-segments segments` | `16` | radial and arch curve segments (6..48) |
| `-steps steps` | `3` | stepped plinth steps count (1..8) |
| `-stone-color color` |  | primary masonry color in #RRGGBB hex (style default when empty) |
| `-style style` | `classical` | mausoleum style: classical, gothic, egyptian, rotunda, or ruined |
| `-width width` | `5.6` | overall footprint width in meters (> 0) |

## kiln gen mesh mech

Generate procedural articulated combat mechs and sci-fi walkers (.glb + articulated joints + optional .scene.yaml).

```sh
kiln gen mesh mech [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | hex color of the trim instead of the palette's |
| `-arm-length factor` | `1` | arm length factor (0.4-2.5) |
| `-armor-color color` |  | hex color of the armor plates instead of the palette's |
| `-frame-color color` |  | hex color of the frame, joints and barrels instead of the palette's |
| `-height metres` |  | optional overall height override in metres (0 uses class default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-leg-length factor` | `1` | leg length factor (0.4-2.5); the mech keeps its -height |
| `-o .glb` |  | output .glb file (required) |
| `-palette palette` | `military` | armor/frame/visor palette: military, desert, arctic, hazard, crimson, obsidian |
| `-scene .scene.yaml` |  | optional companion .scene.yaml file with dramatic hangar lighting and hero low-angle framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-segments sides` |  | sides of round parts (8-48, 0 = each part's own) |
| `-torso-width factor` | `1` | torso width factor (0.4-2.5); the mech keeps its -height |
| `-torso-yaw degrees` |  | turn of the torso, head and arms in degrees around +Y |
| `-type class` | `assault` | mech class: scout, assault, siege, industrial, spider-walker, sentinel |
| `-visor-color color` |  | hex color of the glowing visor and lights instead of the palette's |
| `-weapon-scale factor` | `1` | weapon size factor (0.3-2.5) |
| `-weapons loadout` | `standard` | weapon loadout: standard, heavy, melee, unarmed |

## kiln gen mesh mechbay

Generate procedural giant mech hangar maintenance gantry bay, orbital drop-dock cradle, and industrial repair bay GLBs.

```sh
kiln gen mesh mechbay [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `12` | bay depth along Z in meters (6..40) |
| `-height height` | `16` | bay gantry height along Y in meters (8..40) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for crane, clamp, and arm pose variation |
| `-style style` | `gantry` | mech bay style: gantry, dropdock, or repair |
| `-tiers tiers` | `3` | number of catwalk service tiers (1..5) |
| `-width width` | `14` | bay width along X in meters (6..40) |

## kiln gen mesh mechhead

Generate procedural giant mecha armored head, sensor pod turret, and cybernetic titan helm GLBs.

```sh
kiln gen mesh mechhead [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall head depth in meters (0 uses style default) |
| `-height height` |  | overall head height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-segments segments` | `20` | curved surface segments (8..48) |
| `-style style` | `gundam` | mecha head style: gundam, cyclops, or titan |
| `-width width` |  | overall head width in meters (0 uses style default) |

## kiln gen mesh mechlegs

Generate procedural bipedal and quadruped mech lower-chassis walker legs GLBs (reverse, biped, quad), or a single leg with -side.

```sh
kiln gen mesh mechlegs [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-armor` | `true` | include armor plates, kneecap shields and thigh shrouds with -side |
| `-depth depth` |  | overall stance depth in meters (0 uses style default; otherwise 0.5..40.0) |
| `-height height` |  | overall mech legs height to turret ring in meters (0 uses style default; otherwise 0.5..40.0) |
| `-hydraulics` | `true` | include hydraulic shock pistons and cable conduits with -side |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing servo status rings and chassis warning indicators |
| `-material preset` |  | armor material preset: military, industrial, desert, arctic, stealth, or crimson, or olive, gunmetal, desert, arctic or industrial paint with -side (default depends on style) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for armor panel and conduit variation |
| `-segments segments` | `16` | radial segments for drums, pistons and cables with -side (8..32) |
| `-side right` |  | build a single leg, right or left (mirrored across X), instead of the whole chassis: the reverse-joint chicken leg, heavy assault walker leg or spider strut for reverse, biped and quad |
| `-stride stride` |  | walking stride pose offset in \[0.0, 1.0\] (0 = neutral stance, 1 = full stride) |
| `-style style` | `reverse` | mech legs style: reverse, biped, or quad |
| `-width width` |  | overall stance width in meters (0 uses style default; otherwise 0.5..40.0) |

## kiln gen mesh medbaybed

Generate procedural sci-fi diagnostic biobed, modern ICU hospital bed, and military field-hospital stretcher cot GLBs.

```sh
kiln gen mesh medbaybed [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `0.78` | bed deck height in meters (0.35..1.4) |
| `-incline angle` | `18` | backrest incline angle in degrees (0..60) |
| `-iv` | `true` | include IV drip pole and bedside vitals monitor stand |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `2.15` | bed overall length in meters (1.5..3.2) |
| `-lit` | `true` | enable glowing vitals monitor display, diagnostic scanner emitters, and status LEDs |
| `-material material` |  | frame material preset: clinical, titanium, olive, or chrome (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-rails` | `true` | include articulated side safety rails or overhead diagnostic scanner arch |
| `-seed seed` | `1` | deterministic PRNG seed for bedding creases and detail variation |
| `-style style` | `biobed` | medbay bed style: biobed, icu, or field |
| `-width width` | `0.95` | bed overall width in meters (0.55..1.8) |

## kiln gen mesh medcabinet

Generate procedural first-aid, sci-fi bio-gel, and vintage hospital medical cabinet GLBs.

```sh
kiln gen mesh medcabinet [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | cabinet depth in meters (0 uses style default) |
| `-height height` |  | cabinet height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing status cross, bio-gel light, or diagnostic screen |
| `-o file` |  | output GLB file (required) |
| `-open opening` | `0.45` | hinged door opening fraction in \[0.0, 1.0\] |
| `-seed seed` | `1` | deterministic PRNG seed for interior supply placement |
| `-style style` | `firstaid` | cabinet style: firstaid, scifi, or vintage |
| `-width width` |  | cabinet width in meters (0 uses style default) |

## kiln gen mesh medkit

Generate procedural health-pickup medkit prop GLBs (classic, military, scifi, open, aed, wallstation).

```sh
kiln gen mesh medkit [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | case color theme: white, red, olive, yellow, or scifi (empty uses style default) |
| `-emblem emblem` | `cross` | medical emblem relief: cross, caduceus, heart, or plus |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | open fraction, 0 or 1: open lid or cabinet door with interior medical supplies (defaults true for -style open) |
| `-scale scale` | `1` | uniform scale factor (0.1..20.0) |
| `-seed seed` | `1` | deterministic PRNG seed for interior supply and detail variation |
| `-style style` | `classic` | medkit style: classic, military, scifi, open, aed, or wallstation |

## kiln gen mesh medpod

Generate procedural sci-fi medical healing pod, nano-surgery bay, and field trauma med-bed GLBs.

```sh
kiln gen mesh medpod [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-canopy-open factor` | `0.25` | canopy dome or scanner arch opening factor in \[0, 1\] |
| `-depth depth` | `2.35` | overall pod depth / bed length in meters (1.2..5.0) |
| `-height height` | `1.85` | overall pod height in meters (0.9..4.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for robotic arm, hose, and monitor variation |
| `-segments segments` | `20` | radial subdivision segments (8..64) |
| `-style style` | `autopod` | medical pod style: autopod, surgery, or field |
| `-width width` | `1.35` | overall pod width in meters (0.6..4.0) |

## kiln gen mesh menhir

Generate procedural Celtic standing menhir, Viking runic boundary stone, and overgrown forest spirit stone GLBs.

```sh
kiln gen mesh menhir [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.75` | main menhir base depth in meters (> 0) |
| `-height height` | `3.6` | main menhir height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable mystical runic and sigil illumination |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for faceting, boulders, lichen, and roots |
| `-style style` | `celtic` | menhir style: celtic, runic, or forest |
| `-width width` | `1.2` | main menhir base width in meters (> 0) |

## kiln gen mesh merrygoround

Generate procedural playground steel roundabout, inclusive seated spinner, and vintage park mini-carousel platform GLBs.

```sh
kiln gen mesh merrygoround [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bars count` | `6` | radial handrail or grab pole count (3..8) |
| `-height height` |  | target overall height in meters (0 uses style default; 0.6..6.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-radius radius` |  | circular deck radius in meters (0 uses style default; 0.6..5.0) |
| `-seed seed` | `1` | deterministic PRNG seed for pie-slice color & detail variation |
| `-spin angle` |  | spinning deck rotation angle in degrees (-360..360) |
| `-style style` | `classic` | merry-go-round style: classic, seated, or fairground |

## kiln gen mesh metaldetector

Generate procedural security metal detector arch, body scanner, handheld wand, mine-sweeper, and sci-fi checkpoint GLBs.

```sh
kiln gen mesh metaldetector [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alarm` |  | show red alert LEDs instead of green clear status |
| `-finish finish` |  | housing finish palette: gray, black, white, olive, or scifi (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive status bars, scan curtains, and LCD screen |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for prop placement and sensor angle variation |
| `-style style` | `arch` | detector style: arch, bodyscanner, handheld, minesweeper, checkpoint, or scifi |
| `-tray` | `true` | include adjacent security bin tray table or field gear tray |

## kiln gen mesh microscope

Generate procedural multi-material laboratory microscope GLBs (lab, antique, stereo, electron, scifi).

```sh
kiln gen mesh microscope [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-arm-angle angle` |  | stand arm / viewing head tilt angle in degrees (-35..35) |
| `-body-color #RRGGBB` |  | optional primary frame sRGB #RRGGBB color override |
| `-glass-color #RRGGBB` |  | optional optical lenses and glass slide sRGB #RRGGBB color override |
| `-height height` |  | base prop height in meters before -scale (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-light-color #RRGGBB` |  | optional emissive illuminator, monitor, or hologram sRGB #RRGGBB color override |
| `-metal-color #RRGGBB` |  | optional chrome/brass barrels and knobs sRGB #RRGGBB color override |
| `-o file` |  | output GLB file (required) |
| `-objectives int` |  | number of objective barrels on turret/array (0 = style default; otherwise 1..6) |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle hardware variation |
| `-segments segments` | `20` | radial lathe/cylinder segments (8..64) |
| `-slide` | `true` | include glass specimen slide, cover slip, and spring clips |
| `-stage-color #RRGGBB` |  | optional matte specimen stage and trim sRGB #RRGGBB color override |
| `-style style` | `lab` | microscope style: lab, antique, stereo, electron, or scifi |

## kiln gen mesh micstand

Generate procedural stage, studio, broadcast, overhead, and boxing microphone stand GLBs.

```sh
kiln gen mesh micstand [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cable` | `true` | include coiled XLR microphone cable at base |
| `-finish finish` | `chrome` | hardware finish: chrome, black, gold, brass, or retro |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-popfilter` |  | include gooseneck circular mesh pop filter |
| `-scale scale` | `1` | uniform scale factor (0.05..20.0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle cable and angle variation |
| `-style style` | `vintage` | microphone stand style: vintage, boom, studio, broadcast, overhead, or boxing |

## kiln gen mesh millmachine

Generate procedural milling machine GLBs (knee, cnc, boring).

```sh
kiln gen mesh millmachine [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` | `1.7` | overall machine depth along Z in metres (1.0..5.0) |
| `-height metres` | `2.2` | overall machine height along Y in metres (1.4..4.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing DRO/CNC readout screen, status beacon, and LED worklamp |
| `-material material` |  | body paint material preset: enamel, industrial, machinist, weathered, or cleanroom (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-open ratio` | `0.35` | sliding enclosure door or safety chip shield opening ratio (0.0..1.0) |
| `-seed seed` | `1` | deterministic PRNG seed for handwheel angles, tool carousel, and shop detail variation |
| `-style style` | `knee` | milling machine style: knee, cnc, or boring |
| `-width metres` | `1.5` | overall machine width along X in metres (0.9..4.5) |

## kiln gen mesh mimicchest

Generate procedural RPG mimic monster treasure chest GLBs (classic, ironbound, eldritch).

```sh
kiln gen mesh mimicchest [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.72` | overall chest depth in meters (0.2..20) |
| `-height height` | `0.78` | overall closed chest height in meters (0.2..20) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mouth ratio` | `0.68` | jaw openness ratio (0..1; 0 closed disguise, 1 wide lunging maw) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for fangs, coins, eyes, and tentacles |
| `-style style` | `classic` | mimic chest style: classic, ironbound, or eldritch |
| `-width width` | `1.1` | overall chest width in meters (0.2..20) |

## kiln gen mesh mine

Generate procedural tactical, naval, and sci-fi hazard mine prop GLBs (naval, antitank, claymore, bouncing, proximity, space).

```sh
kiln gen mesh mine [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-armed` | `true` | include emissive armed sensor LED, dome, laser, or energy core bands |
| `-chain` | `true` | include mooring chain and seabed anchor weight for naval mine |
| `-finish finish` |  | surface finish: olive, rusted, naval, tactical, or scifi (empty uses style default) |
| `-horns horns` | `10` | number of contact horns for naval and space mines (6..18) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle geometry variation |
| `-style style` | `naval` | mine style: naval, antitank, claymore, bouncing, proximity, or space |

## kiln gen mesh mininglaser

Generate procedural sci-fi mining laser drill rig, tripod beam cutter, and orbital turret extractor GLBs.

```sh
kiln gen mesh mininglaser [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-beam` |  | include active emissive mining laser beam core |
| `-beam-color color` | `orange` | emissive lens and beam color: orange, cyan, amber, or violet |
| `-depth depth` |  | overall assembly depth in meters (0 = style default) |
| `-elev degrees` | `12` | emitter barrel elevation degrees (-25..65) |
| `-height height` |  | overall assembly height in meters (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for panel, bolt, and fin variation |
| `-segments segments` | `16` | radial cylinder and lens tessellation segments (8..48) |
| `-style style` | `rig` | mining laser style: rig, tripod, or turret |
| `-width width` |  | overall assembly width in meters (0 = style default) |
| `-yaw degrees` |  | gimbal or turret azimuth degrees (-180..180) |

## kiln gen mesh miningrig

Generate procedural mining rig GLBs (bucketwheel, headframe, drillrig, scifi, stampmill) with multi-material PBR.

```sh
kiln gen mesh miningrig [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | safety handrail and trim color in #RRGGBB hex (empty = style default) |
| `-boom-angle degrees` | `14` | boom, backstay, mast, or ore chute elevation degrees (-30..75) |
| `-buckets count` |  | digging buckets, pulley spokes, drill cutters, ore pods, or stamps count (0 = style default, 4..32) |
| `-glow-color color` |  | emissive work floodlights, beacons, or plasma beam color in #RRGGBB hex (empty = style default) |
| `-height height` |  | overall rig height in meters (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall rig length in meters (0 = style default) |
| `-o file` |  | output GLB file (required) |
| `-paint-color color` |  | painted superstructure, body, or shed color in #RRGGBB hex (empty = style default) |
| `-seed seed` | `1` | deterministic PRNG seed for phase and detail variation |
| `-segments segments` | `16` | radial cylinder and wheel tessellation segments (6..48) |
| `-steel-color color` |  | structural steel or timber truss color in #RRGGBB hex (empty = style default) |
| `-style style` | `bucketwheel` | mining rig style: bucketwheel, headframe, drillrig, scifi, or stampmill |
| `-track-color color` |  | forged-steel buckets, tracks, cables, or stamps color in #RRGGBB hex (empty = style default) |
| `-wheel-radius radius` |  | bucket wheel, sheave pulley, drill head, plasma collar, or flywheel radius in meters (0 = style default) |
| `-width width` |  | overall rig width in meters (0 = style default) |

## kiln gen mesh missile

Generate procedural guided missile, SAM launcher, cruise missile, silo ballistic missile, rocket pod, and sci-fi torpedo GLBs.

```sh
kiln gen mesh missile [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bands` | `true` | include yellow and red ordnance identification bands |
| `-dolly` | `true` | include wheeled munitions dolly, launcher base, or stand |
| `-finish finish` |  | fuselage finish: white, olive, stealth, arctic, or scifi (empty uses style default) |
| `-fins fins` | `4` | stabilizer fins count: 4 or 6 |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle layout variation |
| `-style style` | `airtoair` | ordnance style: airtoair, sam, cruise, silo, pod, or scifi; kiln gen mesh missilepod is the full version of pod |

## kiln gen mesh missilepod

Generate procedural tactical missile launcher pod GLBs (sam, rocket, vls).

```sh
kiln gen mesh missilepod [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cols columns` | `4` | missile tube grid columns (1..6) |
| `-depth depth` | `2.6` | overall launcher footprint depth in meters (> 0) |
| `-elev angle` | `32` | launcher elevation angle in degrees (0..85) |
| `-height height` | `2.4` | overall launcher height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing targeting optic and launch-ready status LEDs |
| `-material preset` | `olive` | armor finish preset: olive, desert, gunmetal, arctic, or scifi |
| `-o file` |  | output GLB file (required) |
| `-rows rows` | `2` | missile tube grid rows (1..6) |
| `-seed seed` | `1` | deterministic PRNG seed for warhead stagger and rivet detail |
| `-style style` | `sam` | launcher style: sam, rocket, or vls |
| `-width width` | `2.2` | overall launcher footprint width in meters (> 0) |

## kiln gen mesh missiletruck

Generate procedural 8x8 mobile missile launcher truck GLBs (mlrs, sam, scifi).

```sh
kiln gen mesh missiletruck [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` | `9.6` | nominal chassis length in metres (> 0) |
| `-elev angle` | `28` | launcher pod elevation angle in degrees (0..75) |
| `-height metres` | `3.4` | nominal stowed height in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing headlights, warning beacons, and targeting LEDs |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `42` | deterministic PRNG seed for stowage and detail variation |
| `-style style` | `mlrs` | missile truck style: mlrs, sam, or scifi |
| `-width metres` | `3` | nominal chassis width in metres (> 0) |
| `-yaw angle` |  | launcher turntable yaw angle in degrees (-90..90) |

## kiln gen mesh mixingboard

Generate procedural studio, live FOH, broadcast, compact, DMX lighting, and vintage mixing console GLBs.

```sh
kiln gen mesh mixingboard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-channels strips` |  | number of channel strips (0 uses style default, else 8..24) |
| `-finish finish` |  | surface finish: studio, black, vintage, broadcast, or cyber (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include backlit VU meter bridge, glowing LED level ladders, and touchscreens |
| `-o .glb` |  | output .glb file path (required) |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for fader, knob, and LED meter variation |
| `-stand` | `true` | include floor console pedestal legs or flight-case stand |
| `-style style` | `studio` | console style: studio, live, broadcast, compact, lighting, or vintage |

## kiln gen mesh monastery

Generate procedural monastery landmark GLBs (abbey, tibetan, zen, meteora, ruined).

```sh
kiln gen mesh monastery [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | courtyard, moss, bell, and finial accent color in #RRGGBB hex (default: style palette) |
| `-bays bays` | `5` | architectural bays or arches per facade (2..10) |
| `-depth depth` | `18` | compound footprint depth in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-roof-color color` |  | roof tile, slate, or gold color in #RRGGBB hex (default: style palette) |
| `-roof-pitch degrees` | `32` | roof pitch degrees (10..60) |
| `-seed seed` | `1` | deterministic PRNG seed for weathering and silhouette variation |
| `-segments segments` | `16` | radial segments for columns, domes, lanterns, and crags (8..48) |
| `-style style` | `abbey` | monastery style: abbey, tibetan, zen, meteora, or ruined |
| `-tower-height height` | `14.5` | bell tower, sanctuary, or dome height in meters (> 0) |
| `-trim-color color` |  | stone trim, cornice, or crag color in #RRGGBB hex (default: style palette) |
| `-wall-color color` |  | primary masonry or whitewash wall color in #RRGGBB hex (default: style palette) |
| `-wall-height height` | `4.6` | main cloister or hall height in meters (> 0) |
| `-width width` | `18` | compound footprint width in meters (> 0) |
| `-wood-color color` |  | carved timber balcony, door, and column color in #RRGGBB hex (default: style palette) |

## kiln gen mesh monolith

Generate procedural alien monolith, precursor pylon, Stonehenge ring, brutalist spire, eldritch shrine, and portal landmark GLBs.

```sh
kiln gen mesh monolith [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | primary material color: obsidian, granite, sandstone, basalt, or titanium (default: style) |
| `-floating` |  | levitate upper segments and orbiting rock shards |
| `-height height` | `6` | monolith height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing alien or arcane energy fissures and conduits |
| `-o file` |  | output GLB file (required) |
| `-scale multiplier` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for crater, shard, and fracture variation |
| `-style style` | `alien` | monolith style: alien, precursor, stonehenge, brutalist, eldritch, or portal |

## kiln gen mesh monorail

Generate procedural monorail train car and elevated guideway GLBs (straddle, retro, suspended).

```sh
kiln gen mesh monorail [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `15` | overall monorail car and guideway depth (length) in meters (> 0) |
| `-height height` | `5.6` | overall monorail and guideway height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing LED nose headlights, tail strip, accent strips, and warm cabin interior glow |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle roof pod and guideway detail variation |
| `-style style` | `straddle` | monorail style: straddle, retro, or suspended |
| `-track` | `true` | include elevated concrete or steel guideway beam segment and support piers |
| `-width width` | `3.2` | overall monorail width in meters (> 0) |

## kiln gen mesh mortar

Generate procedural tactical infantry, medieval siege bombard, and sci-fi plasma mortar GLBs (infantry, siege, plasma).

```sh
kiln gen mesh mortar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-ammo` | `true` | include stacked ammunition (finned mortar shells in crate, iron/stone bombs, or energy canisters) |
| `-depth depth` |  | footprint depth in meters (0 uses style default; 0.4..6) |
| `-elev elevation` | `60` | high-angle mortar barrel elevation in degrees (40..80) |
| `-height height` |  | barrel assembly height in meters (0 uses style default; 0.5..5) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing plasma coils, targeting optics, or slow-match brazier ember |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for shell, crate, and detail variation |
| `-style style` | `infantry` | mortar style: infantry, siege, or plasma |
| `-width width` |  | footprint width in meters (0 uses style default; 0.4..6) |

## kiln gen mesh mosque

Generate procedural mosque landmark GLBs (ottoman, persian, moorish, mughal, sahel).

```sh
kiln gen mesh mosque [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `16` | prayer hall depth in meters (> 0) |
| `-dome-color color` |  | dome or roof color in #RRGGBB hex (style default when empty) |
| `-dome-radius radius` | `4.8` | central dome radius in meters (> 0) |
| `-gold-color color` |  | gilded brass finial and lantern color in #RRGGBB hex (style default when empty) |
| `-hall-height height` | `8.5` | prayer hall wall height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-minaret-height height` | `22` | minaret tower height in meters (> 0) |
| `-minarets towers` | `4` | number of minaret towers (0..4) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle architectural variation |
| `-segments segments` | `20` | radial mesh segments (8..48) |
| `-style style` | `ottoman` | architectural style: ottoman, persian, moorish, mughal, or sahel |
| `-tile-color color` |  | glazed tile or inlay accent color in #RRGGBB hex (style default when empty) |
| `-trim-color color` |  | carved timber and arch trim color in #RRGGBB hex (style default when empty) |
| `-wall-color color` |  | wall masonry/marble/adobe color in #RRGGBB hex (style default when empty) |
| `-width width` | `16` | prayer hall width in meters (> 0) |

## kiln gen mesh mri

Generate procedural hospital MRI, CT scanner, open-bore scanner, surgical C-arm, and sci-fi med-scanner GLBs.

```sh
kiln gen mesh mri [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-console` |  | include adjacent technician diagnostic monitor cart |
| `-finish finish` |  | surface finish: clinical, blue, gray, weathered, or scifi (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive bore LED ring and console screens |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform model scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle detail variation |
| `-style style` | `mri` | scanner style: mri, ct, open, carm, scifi, or abandoned |
| `-table-pos float` | `0.35` | patient table slide extension into bore (0.0..1.0) |

## kiln gen mesh museum

Generate procedural museum building and gallery interior GLBs (pyramid, classical, spiral, victorian, gallery).

```sh
kiln gen mesh museum [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` | `#d9b24c` | gilded ornament, artifact, and gallery spotlight color in #RRGGBB hex |
| `-banner-color color` | `#9e2a2b` | exhibition banner, velvet rope, and canvas color in #RRGGBB hex |
| `-banners count` | `4` | hanging exhibition banner or wall-art count (0..16) |
| `-columns count` | `8` | portico column or structural bay count (2..24) |
| `-glass-color color` | `#8eb8cc` | glazed pyramid, skylight, pool, and vitrine glass color in #RRGGBB hex |
| `-height height` | `16` | overall height along Y in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `36` | overall footprint length along X in meters (> 0) |
| `-metal-color color` | `#5b6268` | structural steel, bronze mullion, dome, and frame color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-pedestals count` | `6` | artifact display or courtyard sculpture pedestal count (0..16) |
| `-seed seed` | `1` | deterministic PRNG seed for artifact and ornament variation |
| `-segments segments` | `24` | radial curve segments for domes, spirals, and columns (8..64) |
| `-stone-color color` | `#ded6c6` | stone, marble, concrete, or terracotta wall color in #RRGGBB hex |
| `-style style` | `pyramid` | museum style: pyramid, classical, spiral, victorian, or gallery |
| `-width width` | `28` | overall footprint width along Z in meters (> 0) |

## kiln gen mesh neonpanel

Generate procedural cyberpunk vertical kanji-style neon signboards, rooftop neon arrow marquees, and alleyway tube-neon light wall GLBs.

```sh
kiln gen mesh neonpanel [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | panel housing depth in meters (0 uses style default: 0.34 vertical, 0.42 marquee, 0.48 wall) |
| `-height height` |  | panel height in meters (0 uses style default: 3.40 vertical, 1.35 marquee, 2.80 wall) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for glyph layout, tube accents, and cabling variation |
| `-style style` | `vertical` | neon panel style: vertical, marquee, or wall |
| `-width width` |  | panel width in meters (0 uses style default: 0.90 vertical, 3.20 marquee, 4.40 wall) |

## kiln gen mesh netshed

Generate procedural coastal fisherman's net shed, wharf gear shack, and stilt drying hut GLBs (english, shack, stilt).

```sh
kiln gen mesh netshed [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | footprint depth in meters (0 uses style default; 1.5..16) |
| `-height height` |  | overall building height in meters (0 uses style default; 2.0..12) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lamp` | `true` | include warm emissive harbor lantern or porch bulb |
| `-nets` | `true` | include draped or hanging fishing nets with floats |
| `-o file` |  | output GLB file (required) |
| `-props` | `true` | include coastal gear props (fish boxes, oars, coiled rope, buoys, workbench, ladder) |
| `-seed seed` | `1` | deterministic PRNG seed for siding, net, and prop variation |
| `-style style` | `english` | net shed style: english, shack, or stilt |
| `-width width` |  | footprint width in meters (0 uses style default; 1.5..12) |

## kiln gen mesh newsstand

Generate procedural urban sidewalk newsstand kiosk GLBs (nyc, parisian, tokyo) with magazine racks, newspapers, backlit signs, and coolers.

```sh
kiln gen mesh newsstand [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | kiosk depth in metres (0 uses style default) |
| `-height height` |  | kiosk height in metres (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate backlit sign boxes, header marquees, and interior lamps |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for magazine, newspaper, and prop variation |
| `-style style` | `nyc` | newsstand style: nyc, parisian, or tokyo |
| `-width width` |  | kiosk width in metres (0 uses style default) |

## kiln gen mesh noticeboard

Generate procedural public noticeboard and shrine ema-rack GLBs (village, trailhead, shrine).

```sh
kiln gen mesh noticeboard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall roof/shelter depth in meters (0 uses style default; 0.35..2.5) |
| `-glass` | `true` | include translucent glass front pane on village and trailhead cases |
| `-height height` |  | overall structure height in meters (0 uses style default; 1.4..4.5) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate overhead reading lamp or shrine eaves lantern |
| `-notices notices` |  | number of pinned notices or hanging ema plaques (0 uses style default; 0..60) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for flyer/plaque placement and shake variation |
| `-style style` | `village` | noticeboard style: village, trailhead, or shrine |
| `-width width` |  | overall board width in meters (0 uses style default; 0.8..5.0) |

## kiln gen mesh nvg

Generate procedural tactical night-vision goggles (quad GPNVG-18, dual PVS-31, mono PVS-14, stealth tri-lens, helmet rig, and cased kit) GLBs.

```sh
kiln gen mesh nvg [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color palette` | `black` | colorway palette: black, tan, olive, stealth, or arctic |
| `-flipped` |  | stow NVGs in flipped-up position instead of deployed |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive phosphor-green or white-phosphor objective lens glow |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier in \[0.1, 20\] |
| `-seed seed` | `1` | deterministic PRNG seed for cable, fastener, and detail variation |
| `-style style` | `quad` | NVG style: quad, dual, mono, stealth, helmet, or cased |

## kiln gen mesh obelisk

Generate procedural obelisk, runic monolith, sci-fi alien monolith, ruined monument, and arcane pylon GLBs.

```sh
kiln gen mesh obelisk [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base-width width` | `1.1` | shaft base width in meters (> 0) |
| `-cap-color color` |  | pyramidion/metal trim color in #RRGGBB hex (default: style palette) |
| `-damage damage` |  | weathering and fracture damage factor (0..1) |
| `-glow-color color` |  | emissive rune/energy conduit color in #RRGGBB hex (default: style palette) |
| `-height height` | `6` | overall monument height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-pedestal-color color` |  | stepped pedestal/altar base color in #RRGGBB hex (default: style palette) |
| `-pedestal-height height` | `0.95` | stepped pedestal/altar height in meters (>= 0) |
| `-pyramidion-ratio ratio` | `0.14` | capstone pyramidion height ratio of total height (0.05..0.40) |
| `-rune-bands bands` | `4` | number of carved rune or relief bands along the shaft (0..16) |
| `-seed seed` | `1` | deterministic PRNG seed for weathering, rubble, and glyph variation |
| `-stone-color color` |  | main shaft stone/obsidian color in #RRGGBB hex (default: style palette) |
| `-style style` | `egyptian` | obelisk style: egyptian, runic, scifi, ruined, or pylon |
| `-top-width width` | `0.68` | shaft top width in meters (> 0 and \<= base-width) |

## kiln gen mesh obeliskrune

Generate procedural runic obelisk monolith GLBs (egyptian, arcane, cursed).

```sh
kiln gen mesh obeliskrune [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall obelisk depth in meters (0 = style default, or 0.8..10.0) |
| `-height height` |  | overall obelisk height in meters (0 = style default, or 2.0..20.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing carved rune inscriptions, braziers, and levitating energy core |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for rune glyphs, fractures, and ornament variation |
| `-style style` | `egyptian` | obelisk style: egyptian, arcane, or cursed |
| `-width width` |  | overall obelisk width in meters (0 = style default, or 0.8..10.0) |

## kiln gen mesh observatory

Generate procedural astronomical observatory landmark GLBs (modern, victorian, radio, arcane, scifi).

```sh
kiln gen mesh observatory [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | railing, trim, and holographic accent color override in #RRGGBB hex |
| `-base-height height` | `5.5` | base drum or tower height in meters (> 0) |
| `-dome-color color` |  | dome shell or dish color override in #RRGGBB hex |
| `-dome-radius radius` | `4.2` | dome, radio dish, or armillary radius in meters (> 0) |
| `-dome-yaw degrees` | `25` | dome or dish azimuth rotation degrees in \[-360, 360\] |
| `-glass-color color` |  | lens, window, and sensor core color override in #RRGGBB hex |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metal-color color` |  | telescope, truss, and hardware color override in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-radius radius` | `4.5` | base building radius in meters (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for architectural variation |
| `-segments segments` | `28` | radial segments (8..64) |
| `-slit-open fraction` | `0.75` | dome shutter slit opening fraction in \[0, 1\] |
| `-style style` | `modern` | observatory style: modern, victorian, radio, arcane, or scifi |
| `-telescope-pitch degrees` | `38` | telescope, dish, or emitter elevation degrees in \[0, 85\] |
| `-wall-color color` |  | wall/drum base color override in #RRGGBB hex |

## kiln gen mesh observatorydome

Generate procedural astronomical observatory slit dome, telescope, and tower GLBs (classic, modern, steampunk).

```sh
kiln gen mesh observatorydome [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `8` | overall observatory footprint depth in meters (> 0) |
| `-elev elevation` | `42` | telescope elevation angle in degrees (15..75) |
| `-height height` | `10` | overall observatory height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing interior observatory console, windows, and warning beacon |
| `-o file` |  | output GLB file (required) |
| `-open opening` | `0.65` | dome slit shutter opening fraction (0.0..1.0) |
| `-seed seed` | `1` | deterministic PRNG seed for structural and weathering variation |
| `-style style` | `classic` | observatory style: classic, modern, or steampunk |
| `-width width` | `8` | overall observatory footprint width in meters (> 0) |

## kiln gen mesh octagonring

Generate procedural MMA octagon fight cage, underground chain-link fight pit, and cyberpunk energy-barrier combat octagon GLBs.

```sh
kiln gen mesh octagonring [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | target overall depth in meters (0 uses style default) |
| `-height height` |  | target overall height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive broadcast LEDs, underground floodlights, or cyber neon barriers |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | fighter entry gate door swing fraction in \[0.0, 1.0\] (0.0 closed, 1.0 open) |
| `-seed seed` | `1` | deterministic PRNG seed for ringside prop placement variation |
| `-style style` | `mma` | combat octagon style: mma, underground, or cyber |
| `-width width` |  | target overall width in meters (0 uses style default) |

## kiln gen mesh oilpumpjack

Generate procedural oilfield nodding-donkey pumpjack and wellhead rig GLBs (classic, wasteland, modern).

```sh
kiln gen mesh oilpumpjack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` |  | overall rig height in meters (0 uses style default; 2.2..16.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall unit length in meters (0 uses style default; 3.0..24.0) |
| `-lit` | `true` | enable emissive warning beacon and control panel status LEDs |
| `-material preset` |  | material preset: painted, rusted, industrial, desert, or offshore (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-phase phase` | `0.15` | walking-beam cycle phase in \[0.0, 1.0\] articulating horsehead, pitman arms, and counterweight cranks |
| `-seed seed` | `1` | deterministic PRNG seed for weathering, scrap, and hardware variation |
| `-style style` | `classic` | pumpjack style: classic, wasteland, or modern |
| `-width width` |  | overall skid width in meters (0 uses style default; 1.4..10.0) |

## kiln gen mesh oilrig

Generate procedural offshore oil platform, pumpjack, semi-submersible, jack-up, and ocean fortress rig GLBs.

```sh
kiln gen mesh oilrig [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-deck-color color` |  | concrete or anti-slip deck color in #RRGGBB hex (empty uses style default) |
| `-deck-height meters` |  | main deck elevation above Y=0 in meters (0 uses style default) |
| `-derrick-height meters` |  | derrick or superstructure height above main deck in meters (0 uses style default) |
| `-flame-color color` |  | emissive flare flame and beacon color in #RRGGBB hex (empty uses style default) |
| `-flare` | `true` | include angled flare boom or vent stack with emissive gas flame |
| `-helipad` | `true` | include cantilevered octagonal helipad with safety-yellow H marking |
| `-hull-color color` |  | hull, pontoon, quarters, and tank color in #RRGGBB hex (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-legs count` |  | support leg or column count (0 uses style default, or 3..8) |
| `-length meters` |  | platform length along X in meters (0 uses style default) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for crane, armor, and flame variation |
| `-segments segments` | `12` | radial segments for cylindrical legs, silos, and flames (6..32) |
| `-steel-color color` |  | structural steel jacket and derrick color in #RRGGBB hex (empty uses style default) |
| `-style style` | `offshore` | oil rig style: offshore, pumpjack, semisub, jackup, fortress (pumpjack builds the classic pumpjack of kiln gen mesh oilpumpjack, which takes only -length, -width and -seed here) |
| `-warning-color color` |  | safety-yellow cranes, railings, and markings color in #RRGGBB hex (empty uses style default) |
| `-width meters` |  | platform width along Z in meters (0 uses style default) |

## kiln gen mesh olivepress

Generate procedural ancient Mediterranean stone mill and screw olive-oil press GLBs (roman, millstone, courtyard).

```sh
kiln gen mesh olivepress [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.6` | overall footprint depth in meters (0.5..20.0) |
| `-height height` | `2.2` | overall structure height in meters (0.5..20.0) |
| `-jars jars` | `2` | number of terracotta amphorae or oil collection jars (0..8) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-press progress` | `0.5` | screw compression, lever angle, or millstone sweep progress (0.0..1.0) |
| `-seed seed` | `1` | deterministic PRNG seed for organic placement and detail variation |
| `-style style` | `roman` | olive press style: roman, millstone, or courtyard |
| `-width width` | `2.6` | overall footprint width in meters (0.5..20.0) |

## kiln gen mesh operatingtable

Generate procedural surgical operating table, overhead lamp, and Mayo tray GLBs (modern, vintage, dental, cyber, field, abandoned).

```sh
kiln gen mesh operatingtable [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | surface finish: steel, clinical, vintage, rusted, or cyber (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lamp` | `true` | include articulated overhead surgical shadowless lamp |
| `-lit` | `true` | enable emissive overhead surgical lamp pods and displays |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for instrument and wear variation |
| `-style style` | `modern` | table style: modern, vintage, dental, cyber, field, or abandoned |
| `-tray` | `true` | include wheeled stainless-steel Mayo surgical instrument stand |

## kiln gen mesh organ

Generate procedural pipe and console organ GLBs (cathedral, hammond, baroque, haunted, theater, gothic-revival, gilded-baroque, manor, grand-cathedral, gothic, calliope).

```sh
kiln gen mesh organ [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bench` | `true` | include a matching grounded organ bench in front of the console |
| `-depth depth` |  | overall organ depth in meters (0 = style default; 0.5..30 with -style gothic-revival, gilded-baroque or manor, 0 or 0.8..6 with grand-cathedral, gothic or calliope) |
| `-glow-color color` |  | optional emissive lamp/candle/tab color override in #RRGGBB hex |
| `-gold-color color` |  | optional gilded trim/hardware color override in #RRGGBB hex |
| `-height height` |  | overall organ height in meters (0 = style default; 0.5..30 with -style gothic-revival, gilded-baroque or manor, 0 or 2.2..14 with grand-cathedral, gothic or calliope) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-key-color color` |  | optional ivory key/candle color override in #RRGGBB hex |
| `-lit` | `true` | with -style gothic-revival, gilded-baroque, manor, grand-cathedral, gothic or calliope, enable glowing music-desk lamps, candelabra and sconces, or steam-gauge lights |
| `-manuals manuals` |  | number of keyboard manuals (0 = style default, or 1..5; 1..4 with -style gothic-revival, gilded-baroque or manor) |
| `-o file` |  | output GLB file (required) |
| `-pipe-color color` |  | optional organ pipe/metal color override in #RRGGBB hex |
| `-pipe-count pipes` |  | number of facade organ pipes or drawbars (0 = style default, or 5..96; 9..81 with -style gothic-revival, gilded-baroque or manor) |
| `-seed seed` | `1` | deterministic PRNG seed for drawstop, drawbar, and candle variation |
| `-segments segments` | `16` | radial segments for cylindrical pipes, turned legs, and finials (6..48) |
| `-style style` | `cathedral` | organ style: cathedral, hammond, baroque, haunted, or theater; gothic-revival, gilded-baroque or manor for the Gothic-Revival cathedral, gilded Baroque and haunted-manor parlor pipe organs, which take -lit and default to their own size, -pipe-count and -manuals; or grand-cathedral, gothic or calliope for the grand cathedral, haunted Gothic mansion and steam-calliope organs, which take -lit and -bench and default to their own size |
| `-width width` |  | overall organ width in meters (0 = style default; 0.5..30 with -style gothic-revival, gilded-baroque or manor, 0 or 1.5..12 with grand-cathedral, gothic or calliope) |
| `-wood-color color` |  | optional organ case wood color override in #RRGGBB hex |

## kiln gen mesh orrery

Generate procedural clockwork brass orrery, armillary sphere, holographic star-map, and arcane celestial prop GLBs.

```sh
kiln gen mesh orrery [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | surface material finish: brass, bronze, gold, holo, or arcane (default: style-matched) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive sun, astral crystal, or hologram core glow |
| `-o file` |  | output GLB file (required) |
| `-planets planets` | `6` | number of orbiting planets (3..8) |
| `-rings rings` | `3` | number of concentric celestial rings (2..5) |
| `-scale scale` | `1` | uniform prop scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for orbital phases and inclinations |
| `-style style` | `clockwork` | orrery style: clockwork, armillary, holo, arcane, desk, or grand |

## kiln gen mesh outpost

Generate procedural sci-fi habitat, military checkpoint bunker, and arctic research outpost GLBs.

```sh
kiln gen mesh outpost [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `4.5` | outpost footprint depth in meters (> 0) |
| `-height height` | `3.2` | outpost hull height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic variation seed |
| `-style style` | `scifi` | outpost style: scifi, military, or arctic |
| `-width width` | `6` | outpost footprint width in meters (> 0) |

## kiln gen mesh oven

Generate procedural kitchen range, wood-fired pizza oven, commercial stove, vintage cookstove, bakery deck oven, and retro stove GLBs.

```sh
kiln gen mesh oven [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | body finish color: steel, black, brick, cream, or red (empty uses style default) |
| `-cookware` | `true` | include cookware (pot, skillet, kettle, loaves, or pizza peel) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include warm interior oven glow or pizza hearth flames |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | open fraction, 0 or 1: hinge oven door ajar revealing interior wire racks |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle detail variation |
| `-style style` | `range` | oven style: range, pizza, commercial, vintage, bakery, or retro |

## kiln gen mesh paddock

Generate procedural horse ranch paddock shelter, equestrian jump hurdle, and pasture hay feeder GLBs.

```sh
kiln gen mesh paddock [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `3.6` | overall paddock section depth in meters (1.2..24.0) |
| `-gate` |  | swing the paddock entry gate open |
| `-height height` | `2.8` | overall shelter or roof height in meters (1.2..24.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-rails rails` | `3` | number of horizontal fence rails (1..6) |
| `-seed seed` | `1` | deterministic PRNG seed for timber, hay, and foliage variation |
| `-style style` | `shelter` | paddock style: shelter, jump, or feeder |
| `-width width` | `4.8` | overall paddock section width in meters (1.2..24.0) |

## kiln gen mesh pagoda

Generate procedural Japanese pagoda, Chinese octagonal tower, castle keep, stone stupa, and belltower GLBs.

```sh
kiln gen mesh pagoda [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` |  | total spire height in meters (1.0..80.0; 0 uses style default: 16.0, or 3.6 for stone) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate warm glowing shoji paper window panels on each tier |
| `-o file` |  | output GLB file (required) |
| `-roof-color color` |  | roof tile base color in #RRGGBB hex (empty uses style default) |
| `-style style` | `japanese` | pagoda style: japanese, chinese, castle, stone, or belltower |
| `-tiers tiers` |  | stacked roof tiers (2..7; 0 uses style default: 5 japanese/chinese, 3 castle/stone, 2 belltower) |
| `-trim-color color` |  | pillar/railing/ridge trim color in #RRGGBB hex (empty uses style default) |
| `-wall-color color` |  | wall/plaster base color in #RRGGBB hex (empty uses style default) |
| `-width width` |  | base footprint width in meters (0.5..40.0; 0 uses style default: 6.0, or 1.6 for stone) |

## kiln gen mesh pagodalantern

Generate procedural Japanese stone and bronze garden lantern (Toro) GLBs (kasuga, yukimi, oribe, bronze, pagoda, mossy).

```sh
kiln gen mesh pagodalantern [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | surface finish: granite, mossy, sandstone, bronze, or basalt (default: style finish) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include warm glowing fire-chamber lantern core |
| `-moss` |  | include weathered moss caps on eaves and plinth |
| `-o file` |  | output GLB file (required) |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `42` | deterministic PRNG seed for weathering and moss placement |
| `-style style` | `kasuga` | lantern style: kasuga, yukimi, oribe, bronze, pagoda, or mossy |
| `-tiers tiers` | `3` | number of roof tiers for pagoda style (1..3) |

## kiln gen mesh palletjack

Generate procedural warehouse hydraulic pallet jack, electric ride-on walkie pallet truck, and high-lift scissor pallet truck GLBs (manual, electric, scissor).

```sh
kiln gen mesh palletjack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height metres` |  | overall height in metres (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length metres` |  | overall length in metres (0 uses style default) |
| `-lift factor` | `0.15` | fork lift height factor in \[0, 1\] |
| `-lit` | `true` | enable emissive glow on battery charge gauge and status LED for electric style |
| `-material preset` | `default` | paint material preset: default, yellow, orange, blue, red, or galvanized |
| `-o .glb` |  | output .glb file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for tiller tilt, steering angle, and hardware variation |
| `-style style` | `manual` | pallet jack style: manual, electric, or scissor |
| `-width metres` |  | overall width in metres (0 uses style default) |

## kiln gen mesh parkingmeter

Generate procedural sidewalk parking meter, dual-head meter, pay kiosk, EV charger, and barrier gate GLBs (classic, double, kiosk, ev, barrier, retro).

```sh
kiln gen mesh parkingmeter [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` | `silver` | housing finish color: silver, gray, yellow, blue, or rusted |
| `-expired` | `true` | show red expired flag/warning instead of green active indicator |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform prop scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle hardware and finish variation |
| `-solar` |  | include top angled solar cell panel |
| `-style style` | `classic` | parking meter style: classic, double, kiosk, ev, barrier, or retro |

## kiln gen mesh patrolboat

Generate procedural tactical riverine gunboat, coast guard interceptor RIB, and stealth hydrofoil patrol cutter GLBs (gunboat, coastguard, stealth).

```sh
kiln gen mesh patrolboat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-beam beam` |  | overall hull beam width in meters (0 = style default, or 1.8..8.5) |
| `-height height` |  | overall vessel height in meters (0 = style default, or 1.8..8.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall hull length in meters (0 = style default, or 5.0..28.0) |
| `-lit` | `true` | enable glowing searchlight, port/starboard navigation lights, masthead beacon, and console glow |
| `-material material` |  | hull finish material preset: naval, coastguard, stealth, olive, or arctic (empty = style default) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for deck hardware, antennas, and equipment variation |
| `-style style` | `gunboat` | patrol boat style: gunboat, coastguard, or stealth |

## kiln gen mesh pendulumtrap

Generate procedural dungeon swinging pendulum trap GLBs (axe, scythe, flail).

```sh
kiln gen mesh pendulumtrap [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.8` | overall trap corridor depth in meters (> 0) |
| `-height height` | `4.4` | overall trap structure height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for masonry and detail variation |
| `-style style` | `axe` | pendulum trap style: axe, scythe, or flail |
| `-swing degrees` | `22` | pendulum swing pose degrees (-75..75) |
| `-width width` | `3.6` | overall corridor archway span width in meters (> 0) |

## kiln gen mesh pergola

Generate procedural garden pergola and trellis arbor GLBs (garden, wisteria, modern).

```sh
kiln gen mesh pergola [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `3.2` | pergola span depth along Z in meters (1.5..12.0) |
| `-height height` | `2.8` | pergola beam height in meters (2.0..6.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include hanging bistro string bulbs, lanterns, or recessed LED strip |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for foliage, blossom clusters, and variation |
| `-style style` | `garden` | pergola style: garden, wisteria, or modern |
| `-vines` | `true` | include draped vines, wisteria blossoms, or planter foliage |
| `-width width` | `3.8` | pergola span width along X in meters (1.5..12.0) |

## kiln gen mesh periscope

Generate procedural submarine, mast, trench, tank, steampunk, and sci-fi periscope prop GLBs.

```sh
kiln gen mesh periscope [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | material finish: steel, naval, olive, brass, or scifi (empty uses style default) |
| `-handles` | `true` | include fold-out grips, handlebars, or elevation wheels |
| `-height height` |  | override mast or column height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle fixture and angle variation |
| `-style style` | `submarine` | periscope style: submarine, mast, trench, tank, steampunk, or scifi |

## kiln gen mesh phonebooth

Generate grounded streetscape phone booths (british, retro, japanese, police, cyberpunk, k6, nyc, green-kiosk) with glass and lighting.

```sh
kiln gen mesh phonebooth [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` |  | frame/body base color in #RRGGBB hex (empty uses style default) |
| `-depth depth` | `1.05` | with -style k6, nyc or green-kiosk, overall booth depth in meters (0.75..2.20) |
| `-door-angle angle` |  | front door opening angle in degrees (0..110) |
| `-glass-color color` |  | translucent glass color in #RRGGBB hex (empty uses style default) |
| `-glow-color color` |  | emissive lamp/sign color in #RRGGBB hex (empty uses style default) |
| `-height height` | `2.4` | overall booth height in meters |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate interior ceiling lamp, top header sign, and beacon |
| `-material preset` | `default` | with -style k6, nyc or green-kiosk, material preset: default, weathered, chrome, or night |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle geometry variation |
| `-style style` | `british` | phone booth style: british, retro, japanese, police, or cyberpunk, or k6, nyc or green-kiosk for the red K6 domed phone box, 1980s NYC folding-door payphone booth and green-frame Japanese telephone kiosk, which take -material, -width and -depth, -height 1.95 to 3.60 and -door-angle 0 to 85 (80 for nyc), and default to -height 2.45 and the door a quarter open |
| `-width width` | `1.05` | with -style k6, nyc or green-kiosk, overall booth width in meters (0.75..2.20) |

## kiln gen mesh phonograph

Generate procedural antique phonograph GLBs (gramophone, cylinder, victrola).

```sh
kiln gen mesh phonograph [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall prop depth in meters (> 0; 0 uses style default) |
| `-height height` |  | overall prop height in meters (> 0; 0 uses style default) |
| `-horn-angle angle` |  | acoustic horn azimuth angle in degrees |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lid-angle angle` | `65` | cabinet lid opening angle in degrees for victrola (0..105) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for fine detail variation |
| `-segments segments` | `24` | radial curve segments (8..48) |
| `-style style` | `gramophone` | phonograph style: gramophone, cylinder, or victrola |
| `-width width` |  | overall prop width in meters (> 0; 0 uses style default) |

## kiln gen mesh photobooth

Generate procedural photo booth, purikura, passport kiosk, vintage boardwalk, selfie ring-light, and cyberpunk holo-booth GLBs.

```sh
kiln gen mesh photobooth [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | palette color override: red, cream, pink, blue, wood, or cyber (empty uses style default) |
| `-curtain fraction` | `0.25` | curtain pulled-open fraction (0.0 closed .. 1.0 open) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include backlit marquee, interior flash diffuser, and illuminated screens |
| `-o file` |  | output GLB file (required) |
| `-scale factor` | `1` | uniform scale factor (0.05..50) |
| `-seed seed` | `1` | deterministic PRNG seed for curtain ripple and photo strip variation |
| `-style style` | `classic` | photo booth style: classic, purikura, passport, vintage, selfie, or cyber |

## kiln gen mesh piano

Generate procedural concert grand, saloon upright, Baroque harpsichord, Rhodes electric, and synth workstation piano GLBs.

```sh
kiln gen mesh piano [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bench` | `true` | include matching tufted bench or wooden swivel stool |
| `-black-key-color color` |  | ebony black key color in #RRGGBB hex |
| `-body-color color` |  | piano case color in #RRGGBB hex (empty uses style default) |
| `-brass-color color` |  | brass harp, pedal, hinge, or chrome hardware color in #RRGGBB hex |
| `-felt-color color` |  | soundboard felt, bench cushion, or emissive synth LCD color in #RRGGBB hex |
| `-height height` |  | closed case height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | front-to-back case length in meters (0 uses style default) |
| `-lid-angle angle` | `35` | propped lid opening angle in degrees (0..75) |
| `-o file` |  | output GLB file (required) |
| `-octaves octaves` |  | keyboard octaves (2..8, 0 uses style default) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle hardware variation |
| `-segments segments` | `20` | curve and lathe segments (8..64) |
| `-style style` | `grand` | piano style: grand, upright, harpsichord, electric, or synth |
| `-white-key-color color` |  | ivory white key color in #RRGGBB hex |
| `-width width` |  | left-to-right case width in meters (0 uses style default) |

## kiln gen mesh pickup

Generate procedural RPG and shooter game pickups, collectibles and loot containers.

```sh
kiln gen mesh pickup [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-emissive multiplier` | `2.5` | emissive glow intensity multiplier (>= 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-open fraction` |  | lid opening fraction in \[0, 1\] for treasure-chest |
| `-pivot mode` | `bottom` | origin mode: bottom (rests flush on Y=0) or center (geometric center at origin for hovering/spinning) |
| `-rarity tier` | `common` | rarity tier tuning trim metal and emissive glow: common, uncommon, rare, epic, or legendary |
| `-scale factor` | `1` | uniform scale factor applied to the pickup |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type type` | `health-potion` | pickup type: health-potion, mana-potion, coin-stack, gem-crystal, ammo-crate, medkit, keycard, treasure-chest, or orb-relic |

## kiln gen mesh picnic

Generate procedural park picnic table, patio umbrella table, concrete rest-stop table, octagon beer-garden bench, steel park table, and meadow blanket picnic setpiece GLBs.

```sh
kiln gen mesh picnic [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-basket` |  | include woven wicker picnic basket and tableware props (enabled by default for blanket style) |
| `-cloth` |  | include draped red-and-white checkered picnic cloth |
| `-finish finish` |  | surface finish: cedar, weathered, concrete, green, or painted (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for plank, umbrella, and prop variation |
| `-style style` | `wood` | picnic style: wood, umbrella, concrete, octagon, blanket, or steel |
| `-umbrella` |  | include tall octagonal patio sun umbrella (enabled by default for umbrella style) |

## kiln gen mesh pier

Generate procedural waterfront pier, boardwalk, wharf, boathouse dock, and stone breakwater GLBs (fishing, boardwalk, wharf, boathouse, stone).

```sh
kiln gen mesh pier [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bays bays` | `5` | number of structural piling/support bays (2..24) |
| `-deck-height height` | `1.4` | deck surface height above waterline Y=0 in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lantern-count int` | `2` | number of lanterns, streetlamps, or marker lamps (0..16) |
| `-length length` | `12` | overall pier length in meters (> 0) |
| `-light-color color` |  | emissive lantern, globe, or beacon color in #RRGGBB hex (empty uses style default) |
| `-metal-color color` |  | iron bollards, cleats, railings, and steel hardware color in #RRGGBB hex (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-piling-color color` |  | wet lower pilings, braces, or base foundation color in #RRGGBB hex (empty uses style default) |
| `-piling-depth depth` | `2` | piling or foundation depth below waterline Y=0 in meters (>= 0) |
| `-rope-color color` |  | mooring rope, trim, hazard striping, or roof accent color in #RRGGBB hex (empty uses style default) |
| `-seed seed` | `1` | deterministic PRNG seed for plank, piling, and masonry variation |
| `-segments segments` | `12` | radial segments for pilings, bollards, lamps, and beacons (6..48) |
| `-style style` | `fishing` | pier style: fishing, boardwalk, wharf, boathouse, or stone |
| `-width width` | `3.6` | pier deck width in meters (> 0) |
| `-wood-color color` |  | primary deck, timber, concrete, or stone color in #RRGGBB hex (empty uses style default) |

## kiln gen mesh piergate

Generate procedural harbor marina security pier gates, Victorian boardwalk archways, and coastal customs checkpoints.

```sh
kiln gen mesh piergate [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall gate depth along Z in meters (0 uses style default) |
| `-height height` |  | overall gate height along +Y in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | gate or barrier opening fraction in \[0, 1\] (0 closed, 1 fully open) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle weathering and hardware variation |
| `-style style` | `marina` | pier gate style: marina, boardwalk, or customs |
| `-width width` |  | overall gate width along X in meters (0 uses style default) |

## kiln gen mesh pillar

Generate modular architectural column and pillar GLBs (doric, square, octagon, broken, scifi).

```sh
kiln gen mesh pillar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-flutes flutes` | `12` | sinusoidal shaft flutes for doric/broken styles (0..32) |
| `-height height` | `4` | total pillar height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-radius radius` | `0.35` | shaft base radius in meters (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for broken pillar fracture |
| `-shaft-color color` | `#c8c0b4` | shaft material color in #RRGGBB hex |
| `-sides segments` | `24` | radial segments for circular/fluted shafts (4..64) |
| `-style style` | `doric` | pillar style: doric, square, octagon, broken, or scifi |
| `-taper ratio` | `0.88` | top-to-bottom shaft radius ratio (0.2..1.5\] |
| `-trim-color color` | `#8e867c` | base, capital, and trim color in #RRGGBB hex |

## kiln gen mesh pillory

Generate procedural medieval pillory, ankle stocks, double pillory, dais platform, dungeon manacle post, and weathered pillory GLBs.

```sh
kiln gen mesh pillory [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | material finish: oak, darkwood, weathered, or iron (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | open fraction, 0 or 1: raise hinged top yoke open (defaults to true for weathered style) |
| `-padlock` | `true` | include forged iron padlock and chain |
| `-scale factor` | `1` | uniform scale factor (0.1..10.0) |
| `-seed seed` | `1` | deterministic PRNG seed for timber, hardware, and weathering variation |
| `-style style` | `standing` | pillory style: standing, stocks, double, platform, dungeon, or weathered |

## kiln gen mesh pinball

Generate procedural pinball machine and tabletop bagatelle GLBs (arcade, retro, scifi, horror, tabletop).

```sh
kiln gen mesh pinball [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bumpers bumpers` | `3` | number of playfield pop bumpers or tabletop pockets (1..8) |
| `-cabinet-color color` |  | cabinet and backbox color in #RRGGBB hex (empty = style default) |
| `-chrome-color color` |  | chrome legs, rails, plunger, and pinball color in #RRGGBB hex (empty = style default) |
| `-height height` |  | overall machine height in meters (0 uses style default, else 0.10..3.00) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | cabinet length along Z in meters (0 uses style default, else 0.30..3.00) |
| `-neon-a color` |  | primary emissive translight and bumper color in #RRGGBB hex (empty = style default) |
| `-neon-b color` |  | secondary emissive score display and accent color in #RRGGBB hex (empty = style default) |
| `-o file` |  | output GLB file (required) |
| `-playfield-color color` |  | playfield deck color in #RRGGBB hex (empty = style default) |
| `-playfield-slope degrees` |  | playfield incline degrees (0 uses style default, else 2.0..20.0) |
| `-ramps ramps` | `1` | number of elevated playfield ramps (0..3) |
| `-seed seed` | `1` | deterministic PRNG seed for playfield layout variation |
| `-segments segments` | `16` | radial segments for curved parts (8..48) |
| `-style style` | `arcade` | pinball style: arcade, retro, scifi, horror, or tabletop |
| `-width width` |  | cabinet width along X in meters (0 uses style default, else 0.20..2.00) |

## kiln gen mesh pinballprop

Generate procedural arcade pinball machine cabinet GLBs (classic, modern, vintage).

```sh
kiln gen mesh pinballprop [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` |  | overall backbox height in meters (0 uses style default; custom 1.30..2.60) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | cabinet length in meters (0 uses style default; custom 0.90..2.20) |
| `-lit` | `true` | illuminate vertical backbox scoreboard, pop-bumper caps, and playfield inserts |
| `-material material` |  | cabinet material preset: painted, cyber, wood, or chrome (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for playfield fixture and ball variation |
| `-style style` | `classic` | pinball cabinet style: classic, modern, or vintage |
| `-width width` |  | cabinet width in meters (0 uses style default; custom 0.42..1.10) |

## kiln gen mesh pingpong

Generate procedural table-tennis (ping-pong) table, net, paddles, balls, and scoreboard GLBs (tournament, recroom, outdoor, folded, arena, mini).

```sh
kiln gen mesh pingpong [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-balls int` | `3` | number of ping-pong balls placed on the table (0..12) |
| `-color color` |  | tabletop surface color: blue, green, charcoal, or concrete (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-paddles int` | `2` | number of paddles placed on the table (0..4) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-scoreboard` |  | include a flip scoreboard prop beside the table |
| `-seed seed` | `1` | deterministic PRNG seed for paddle and ball placement |
| `-style style` | `tournament` | table style: tournament, recroom, outdoor, folded, arena, or mini |

## kiln gen mesh pirateship

Generate procedural Golden-Age pirate galleon, Caribbean brigantine raider, and haunted ghost-ship frigate GLBs.

```sh
kiln gen mesh pirateship [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall hull depth (stern-to-bow length) in meters (0 = style default) |
| `-height height` |  | overall mast height in meters (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing stern lanterns and captain's cabin windows |
| `-o file` |  | output GLB file (required) |
| `-sails` | `true` | hoist billowing full square and jib sails (false = bare masts and yards) |
| `-seed seed` | `1` | deterministic PRNG seed for sail billow, tears, and prop variation |
| `-style style` | `galleon` | ship style: galleon, brigantine, or ghost |
| `-width width` |  | hull beam width in meters (0 = style default) |

## kiln gen mesh pitstop

Generate procedural motorsport pit-stop gantry, pit-wall stand, paddock garage, fuel rig, start/finish arch, and tire barrier GLBs.

```sh
kiln gen mesh pitstop [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive pit-release LED lights and telemetry screens |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform world scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for prop placement variation |
| `-style style` | `gantry` | pit-stop style: gantry, pitwall, garage, fuelrig, startarch, or tires |
| `-team color` | `red` | team livery color: red, blue, silver, yellow, or green |
| `-tires tires` | `4` | number of stacked slick racing tires (2..8) |

## kiln gen mesh plane

Generate a procedural WWI biplane, WWII prop fighter, supersonic jet, bush seaplane, or commercial airliner GLB.

```sh
kiln gen mesh plane [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-glass-color #RRGGBB` |  | optional sRGB #RRGGBB override for cockpit canopy and windows |
| `-hull-color #RRGGBB` |  | optional sRGB #RRGGBB override for fuselage and wing paint |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate wingtip navigation lights and jet afterburner exhaust glow |
| `-o file` |  | output GLB file (required) |
| `-style string` | `biplane` | aircraft style: biplane, fighter, jet, seaplane, or airliner; kiln gen mesh biplane and kiln gen mesh hydroplane are the full versions of biplane and seaplane |
| `-trim-color #RRGGBB` |  | optional sRGB #RRGGBB override for stripes, struts, and trim accents |
| `-wingspan metres` |  | wing tip-to-tip span in metres (0 uses style default: 9.5m biplane/fighter, 12.5m jet/seaplane, 24m airliner) |

## kiln gen mesh planetarium

Generate procedural Zeiss twin-sphere planetarium projector, single-ball optical starball, and sci-fi holodome star-projector GLBs.

```sh
kiln gen mesh planetarium [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `2.4` | overall footprint depth in meters (0.40..20) |
| `-height height` | `3.2` | overall projector height in meters (0.40..20) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing optical star-projector apertures and console displays |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for mechanical variation |
| `-style style` | `zeiss` | planetarium projector style: zeiss, compact, or scifi |
| `-tilt tilt` | `35` | latitude gimbal tilt angle in degrees (0..90) |
| `-width width` | `2.4` | overall footprint width in meters (0.40..20) |

## kiln gen mesh plasmacell

Generate procedural sci-fi plasma energy cell, fusion battery pack, and industrial plasma fuel drum GLBs (canister, battery, drum).

```sh
kiln gen mesh plasmacell [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-charge charge` | `0.85` | energy charge level in \[0, 1\] for plasma fill and indicator bars |
| `-depth depth` |  | overall depth in meters (0 uses style default; > 0 overrides) |
| `-height height` |  | overall height in meters (0 uses style default; > 0 overrides) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-plasma color` | `cyan` | emissive plasma core color: cyan, green, magenta, amber, or blue |
| `-ribs count` | `4` | protective armor rib, cooling fin, or strut count (2..12) |
| `-seed seed` | `1` | deterministic PRNG seed for plasma filament, valve, and bolt variation |
| `-segments segments` | `24` | radial subdivision segments (8..64) |
| `-style style` | `canister` | cell style: canister, battery, or drum |
| `-width width` |  | overall width in meters (0 uses style default; > 0 overrides) |

## kiln gen mesh plasmagun

Generate procedural sci-fi infantry plasma rifle, alien plasma pistol, and heavy squad plasma cannon GLBs.

```sh
kiln gen mesh plasmagun [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-energy color` |  | plasma energy color: cyan, green, or magenta (empty uses style default) |
| `-finish finish` |  | hull surface finish: slate, white, stealth, or alien (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-optic` |  | include top reflex optic or targeting pod (default true for rifle, false otherwise) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for variation |
| `-style style` | `rifle` | weapon style: rifle, pistol, or cannon |

## kiln gen mesh platformbench

Generate procedural train station double-sided cast-iron & oak platform bench and canopy GLBs (victorian, canopy, modern).

```sh
kiln gen mesh platformbench [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth meters` | `1.15` | double-sided footprint depth along Z in meters (0.7..2.2) |
| `-height meters` |  | overall structure height along Y in meters (0 uses style default; otherwise 0.9..4.5) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing overhead lamp, canopy lantern, or backlit timetable light |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle slat and hardware variation |
| `-slats slats` | `5` | number of slats per seat and per backrest (3..10) |
| `-style style` | `victorian` | platform bench style: victorian, canopy, or modern |
| `-width meters` | `2.4` | bench length along X in meters (1.2..6.0) |

## kiln gen mesh plow

Generate procedural moldboard walking plow, tractor furrow plow, and hydraulic V-blade snowplow GLBs.

```sh
kiln gen mesh plow [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle angle` |  | blade or vee sweep angle in degrees in \[-30, 30\] |
| `-blades count` | `3` | furrow bottom count for tractor style in \[2, 5\] |
| `-depth depth` |  | overall depth in meters (0 = style default; otherwise in \[0.6, 12.0\]) |
| `-height height` |  | overall height in meters (0 = style default; otherwise in \[0.4, 4.0\]) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for hardware and detail variation |
| `-style style` | `moldboard` | plow style: moldboard, tractor, or snowplow |
| `-width width` |  | overall width in meters (0 = style default; otherwise in \[0.4, 8.0\]) |

## kiln gen mesh podium

Generate procedural winners podium, trophy plinth, press lectern, and ceremony stage GLBs (olympic, motorsport, lectern, esports, award, marble).

```sh
kiln gen mesh podium [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-backdrop` |  | include sponsor or ceremony backdrop wall (style default applies if omitted) |
| `-finish finish` |  | material finish: classic, racing, wood, esports, or marble (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mics int` |  | number of gooseneck microphones (0..3; lectern defaults to 2 if omitted) |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for procedural detail variation |
| `-style style` | `olympic` | podium style: olympic, motorsport, lectern, esports, award, or marble |
| `-trophy` | `true` | include championship trophy cup (style default applies if omitted) |

## kiln gen mesh pokertable

Generate procedural casino Texas Hold'em oval, Western saloon octagonal, and VIP high-roller poker table GLBs.

```sh
kiln gen mesh pokertable [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chips` | `true` | include clay poker chip stacks, dealer button, card shoe, and dealt playing cards |
| `-depth depth` |  | overall table depth in meters (0 = style default) |
| `-height height` |  | table rail height in meters (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing recessed under-rail LED strip (casino/vip) or kerosene lamp flame (saloon) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for chip stacks, pot scatter, and card angles |
| `-style style` | `casino` | poker table style: casino, saloon, or vip |
| `-width width` |  | overall table width in meters (0 = style default) |

## kiln gen mesh policecar

Generate procedural police vehicle GLBs (cruiser, suv, swat, pursuit, spinner).

```sh
kiln gen mesh policecar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-antennas antennas` | `2` | number of trunk/roof whip antennas (0..6) |
| `-blue-light-color color` |  | emissive blue emergency light color in #RRGGBB hex (empty uses style default) |
| `-height height` |  | overall vehicle height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall vehicle length in meters (0 uses style default) |
| `-o file` |  | output GLB file (required) |
| `-primary-color color` |  | primary body paint color in #RRGGBB hex (empty uses style default) |
| `-push-bar` | `true` | add front steel push-bumper ram bar |
| `-red-light-color color` |  | emissive red emergency light color in #RRGGBB hex (empty uses style default) |
| `-secondary-color color` |  | contrasting door/roof panel color in #RRGGBB hex (empty uses style default) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle hardware variation |
| `-segments segments` | `20` | radial segments for wheels, pods, and lights (8..64) |
| `-style style` | `cruiser` | vehicle style: cruiser, suv, swat, pursuit, or spinner |
| `-tire-color color` |  | rubber tire and pad color in #RRGGBB hex (empty uses style default) |
| `-trim-color color` |  | steel push-bar, rim, and hardware color in #RRGGBB hex (empty uses style default) |
| `-wheel-radius radius` |  | wheel or hover-pod radius in meters (0 uses style default) |
| `-width width` |  | overall vehicle width in meters (0 uses style default) |

## kiln gen mesh policestation

Generate procedural police precinct, modern HQ, Japanese koban, county sheriff, and cyberpunk precinct bunker GLBs.

```sh
kiln gen mesh policestation [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-antenna-height height` |  | rooftop radio tower or mast height in meters (0 uses style default) |
| `-blue-color color` |  | iconic glowing blue police globe and signage color in #RRGGBB hex (empty uses style default) |
| `-bollards bollards` | `6` | number of front security bollards (0..24) |
| `-depth depth` |  | building footprint depth in meters (0 uses style default) |
| `-glass-color color` |  | tinted office and booth window glass color in #RRGGBB hex (empty uses style default) |
| `-height height` |  | main building roof height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-light-color color` |  | secondary beacon, red koban globe, or warm window glow color in #RRGGBB hex (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic variation seed for lit windows, rooftop units, and hardware |
| `-segments segments` | `16` | radial segments for globes, arches, bollards, and masts (8..48) |
| `-stories stories` |  | number of building stories (0 uses style default, 1..12) |
| `-style style` | `precinct` | police station style: precinct, modern, koban, sheriff, or cyberpunk |
| `-trim-color color` |  | limestone, timber, or architectural trim color in #RRGGBB hex (empty uses style default) |
| `-wall-color color` |  | primary masonry, concrete, or armor wall color in #RRGGBB hex (empty uses style default) |
| `-width width` |  | building footprint width in meters (0 uses style default) |

## kiln gen mesh pontoonboat

Generate a procedural twin-pontoon boat GLB (leisure lake cruiser, utility river work barge, or fishing pontoon deck boat).

```sh
kiln gen mesh pontoonboat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-canopy` | `true` | include folding bimini top canopy |
| `-depth metres` | `6.8` | overall hull length in metres (> 0) |
| `-height metres` | `2.4` | overall height in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | illuminate navigation, docking, helm, and deck courtesy lights |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic detail and prop layout seed |
| `-style style` | `leisure` | pontoon boat style: leisure, utility, or fishing |
| `-width metres` | `2.6` | overall beam width in metres (> 0) |

## kiln gen mesh pooltable

Generate procedural billiard, pool, snooker, barbox, and carom table GLBs (classic, snooker, barbox, modern, carom).

```sh
kiln gen mesh pooltable [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-balls` | `true` | include billiard, snooker, or carom balls on the baize |
| `-brass-color color` |  | brass/chrome casting and hardware color in #RRGGBB hex (empty = style default) |
| `-cue-color color` |  | wooden cue shaft and rack color in #RRGGBB hex (empty = style default) |
| `-cues` | `true` | include resting wooden pool cues and chalk cube |
| `-felt-color color` |  | baize playing cloth color in #RRGGBB hex (empty = style default) |
| `-height height` |  | overall table height in meters (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall table length in meters (0 = style default) |
| `-o file` |  | output GLB file (required) |
| `-pocket-color color` |  | leather drop pocket and bumper color in #RRGGBB hex (empty = style default) |
| `-rack` | `true` | include wooden triangle ball rack |
| `-seed seed` | `1` | deterministic PRNG seed for ball and cue placement variation |
| `-segments segments` | `16` | radial lathe and sphere segments (8..48) |
| `-style style` | `classic` | table style: classic, snooker, barbox, modern, or carom |
| `-width width` |  | overall table width in meters (0 = style default) |
| `-wood-color color` |  | table frame, rail, and leg color in #RRGGBB hex (empty = style default) |

## kiln gen mesh popcorn

Generate procedural vintage popcorn carts, cinema poppers, cotton-candy carts, and striped popcorn bucket GLBs (cart, cinema, tabletop, cottoncandy, fairground, buckets).

```sh
kiln gen mesh popcorn [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-buckets int` | `2` | number of striped popcorn boxes or cones on side tray (0..5) |
| `-color color` | `red` | enamel paint color theme: red, black, gold, pink, or blue |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include warm interior heating lamp and backlit marquee glow |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform overall scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for popcorn mound and prop variation |
| `-style style` | `cart` | popcorn prop style: cart, cinema, tabletop, cottoncandy, fairground, or buckets |

## kiln gen mesh portal

Generate procedural stargate, arcane, obsidian, sci-fi, and telepad portal GLBs.

```sh
kiln gen mesh portal [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | accent trim and rune color in #RRGGBB hex (empty uses style default) |
| `-active` | `true` | generate glowing double-sided portal energy vortex submesh |
| `-chevrons count` | `7` | radial chevron or rune block count (4..12) |
| `-frame-color color` |  | frame material color in #RRGGBB hex (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-radius radius` | `1.5` | portal opening radius in meters (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for organic stone variation |
| `-steps` | `true` | add stepped entrance dais or ramp at the base |
| `-style style` | `stargate` | portal style: stargate, arcane, obsidian, scifi, or telepad |
| `-vortex-color color` |  | vortex energy color in #RRGGBB hex (empty uses style default) |

## kiln gen mesh portalgate

Generate procedural fantasy portal gate GLBs (arcane, demonic, waygate).

```sh
kiln gen mesh portalgate [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-active` | `true` | include swirling translucent emissive portal vortex membrane |
| `-chevrons int` | `7` | number of glowing rune keystones or crystals around the arch (3..12) |
| `-depth depth` | `3.2` | overall dais depth in meters (> 0) |
| `-height height` | `6.4` | overall gate height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for organic stone, shards, and crystal variation |
| `-steps` | `true` | include stepped dais or plinth base |
| `-style style` | `arcane` | portal gate style: arcane, demonic, or waygate |
| `-width width` | `5.6` | overall gate width in meters (> 0) |

## kiln gen mesh portalring

Generate procedural sci-fi jumpgate, steampunk astrolabe, and floating crystal ring portal GLBs.

```sh
kiln gen mesh portalring [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-aperture` | `true` | include translucent glowing warp or energy aperture membrane |
| `-depth depth` | `2.4` | portal base and ring depth in meters (> 0, \<= 200) |
| `-height height` | `6.4` | overall portal height in meters (> 0, \<= 200) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for structural variation |
| `-segments segments` | `48` | radial ring segments (16..96) |
| `-style style` | `jumpgate` | portal ring style: jumpgate, astrolabe, or crystal |
| `-width width` | `6` | overall portal span width in meters (> 0, \<= 200) |

## kiln gen mesh portcullis

Generate procedural castle, dungeon, and fortress iron portcullis gatehouse GLBs.

```sh
kiln gen mesh portcullis [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.3` | stone wall depth in meters (0.5..6) |
| `-height height` | `4.4` | overall archway height in meters (2.2..16) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open factor` | `0.25` | portcullis grate lift factor in \[0, 1\] (0 = sealed, 1 = raised) |
| `-seed seed` | `1` | deterministic PRNG seed for masonry and iron variation |
| `-style style` | `castle` | portcullis style: castle, dungeon, or fortress |
| `-width width` | `3.6` | overall archway width in meters (1.5..16) |

## kiln gen mesh portico

Generate procedural classical temple and civic entrance portico facades (Doric, Corinthian, and ruined sandstone).

```sh
kiln gen mesh portico [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-columns count` | `6` | front colonnade column count (4..8) |
| `-depth depth` | `5.6` | overall portico depth along Z in meters (> 0) |
| `-height height` | `7.8` | overall portico height along +Y in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for weathering, ruin collapse, and detail variation |
| `-style style` | `doric` | portico style: doric, corinthian, or ruined |
| `-width width` | `12` | overall portico width along X in meters (> 0) |

## kiln gen mesh postoffice

Generate procedural post office civic building GLBs (classical, village, frontier, british, modern).

```sh
kiln gen mesh postoffice [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | mailbox, fascia, and signage accent color in #RRGGBB hex (default depends on style) |
| `-columns columns` | `4` | number of portico/porch columns or facade piers (2..8) |
| `-depth depth` |  | building footprint depth in meters (0 uses style default) |
| `-flagpole` | `true` | include rooftop/plaza flagpole or telegraph insulator mast |
| `-glass-color color` |  | lit window and glazing color in #RRGGBB hex (default depends on style) |
| `-height height` |  | building total height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mailboxes mailboxes` | `2` | number of curbside/sidewalk mailboxes or pillar boxes (0..4) |
| `-o file` |  | output GLB file (required) |
| `-roof-color color` |  | roof slate/metal/shingle color in #RRGGBB hex (default depends on style) |
| `-seed seed` | `1` | deterministic variation seed |
| `-segments segments` | `16` | radial segments for columns, domes, and pillar boxes (8..48) |
| `-steps steps` | `4` | number of front entrance steps (1..8) |
| `-style style` | `classical` | post office style: classical, village, frontier, british, or modern |
| `-trim-color color` |  | cornice, column, and trim color in #RRGGBB hex (default depends on style) |
| `-wall-color color` |  | wall masonry/timber color in #RRGGBB hex (default depends on style) |
| `-width width` |  | building footprint width in meters (0 uses style default) |

## kiln gen mesh potion

Generate procedural RPG potion flasks and alchemy bottles (round, conical, vial, square, elixir) with translucent glass, glowing inner liquid, and cork stoppers.

```sh
kiln gen mesh potion [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cork` | `true` | include tapered cork or crystal stopper in the bottle neck |
| `-cork-color #RRGGBB` | `#a67b4b` | cork stopper sRGB #RRGGBB color |
| `-fill fill` | `0.72` | inner potion liquid fill level in \[0, 1\] (0 produces an empty bottle) |
| `-glass-color #RRGGBB` | `#d8eef8` | outer glass shell sRGB #RRGGBB tint color |
| `-height height` | `0.24` | total bottle height including stopper in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-liquid-color #RRGGBB` | `#e6283c` | inner potion liquid sRGB #RRGGBB color |
| `-lit` | `true` | enable emissive glow on the inner potion liquid material |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic RNG seed for subtle glass and bubble variation |
| `-style style` | `round` | potion bottle style: round, conical, vial, square, or elixir |

## kiln gen mesh potionrack

Generate procedural RPG alchemy potion rack GLBs (apothecary counter rack, arcane brass carousel, witch's gnarled shelf).

```sh
kiln gen mesh potionrack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall rack depth in meters (0 = style default) |
| `-fill density` | `0.85` | bottle fill density in \[0.0, 1.0\] |
| `-height height` |  | overall rack height in meters (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing luminescent potion liquids (ruby, emerald, mana-blue, amber) and candle flames |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for bottle placement, shapes, colors, and prop variation |
| `-style style` | `apothecary` | rack style: apothecary, arcane, or witch |
| `-width width` |  | overall rack width in meters (0 = style default) |

## kiln gen mesh pottery

Generate a procedural RPG clay pot, Greek amphora, dungeon urn, ceramic vase, or terracotta planter GLB mesh.

```sh
kiln gen mesh pottery [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` | `#B85D3B` | main clay/ceramic body PBR hex color (#RRGGBB) |
| `-handles` | `true` | add curved twin side loop handles (defaults to true for amphora and urn, false for others) |
| `-height meters` | `0.65` | overall vessel body height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lid` |  | add a fitted domed knobbed lid atop the vessel rim |
| `-o file` |  | output GLB file (required) |
| `-radius meters` | `0.24` | maximum belly radius in meters (> 0) |
| `-seed seed` |  | deterministic seed for subtle handmade ceramic profile variation (0 for canonical) |
| `-segments N` | `24` | radial lathe segments N (6..128) |
| `-style style` | `amphora` | vessel silhouette style: amphora, urn, pot, vase, planter |
| `-trim-color color` | `#D4A373` | decorative collar/glaze band PBR hex color (#RRGGBB) |

## kiln gen mesh potterywheel

Generate procedural pottery wheel and ceramicist workshop GLBs (studio, kickwheel, japanese, workshop, tabletop, ancient).

```sh
kiln gen mesh potterywheel [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` | `studio` | wheel frame material finish: studio, oak, cedar, stone, or weathered |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform model scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for ceramic and prop variation |
| `-stool` | `true` | include potter's stool and water bucket accessories |
| `-style style` | `studio` | pottery wheel style: studio, kickwheel, japanese, workshop, tabletop, or ancient |
| `-vessel vessel` | `vase` | wet clay vessel on the wheelhead: vase, bowl, amphora, teapot, or none |

## kiln gen mesh powercore

Generate procedural sci-fi fusion power core column, starship capacitor bank, and portable field generator GLBs.

```sh
kiln gen mesh powercore [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cells cells` |  | number of energy cells or magnetic pinch rings (0 uses style default, else 2..12) |
| `-core-color color` | `cyan` | emissive plasma color: cyan, amber, or green |
| `-depth depth` |  | overall unit depth in meters (0 uses style default) |
| `-height height` |  | overall unit height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for structural variation |
| `-style style` | `column` | power core style: column, capacitor, or portable |
| `-width width` |  | overall unit width in meters (0 uses style default) |

## kiln gen mesh powerline

Generate procedural powerline pylon, utility pole, urban pole, H-frame, catenary span, and storm-damaged pole GLBs.

```sh
kiln gen mesh powerline [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | structure material finish: galvanized, wood, concrete, or rusted (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale multiplier` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle hardware and cable variation |
| `-style style` | `pylon` | powerline style: pylon, woodpole, urban, hframe, span, or damaged |
| `-tower-height height` |  | tower or pole height in meters (0 uses style default) |
| `-transformer` | `true` | include pole-mounted transformer drum or control box |
| `-wires` | `true` | include sagging catenary conductor cables |

## kiln gen mesh powerplant

Generate procedural power plant landmark GLBs (nuclear, thermal, geothermal, solar, fusion).

```sh
kiln gen mesh powerplant [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-concrete-color color` |  | concrete or brick base color in #RRGGBB hex (default depends on style) |
| `-glow-color color` |  | emissive beacon, solar receiver, or plasma color in #RRGGBB hex (default depends on style) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `84` | station footprint length along X in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for structural variation |
| `-segments segments` | `28` | radial lathe segments for towers, domes, and stacks (12..64) |
| `-stacks stacks` | `2` | number of exhaust stacks, fan cells offset, or switchyard pylons (1..4) |
| `-steel-color color` |  | industrial steel cladding and pipe color in #RRGGBB hex (default depends on style) |
| `-style style` | `nuclear` | power plant style: nuclear, thermal, geothermal, solar, or fusion |
| `-tower-height height` | `48` | primary tower or stack height in meters (> 0) |
| `-towers towers` | `2` | number of primary cooling towers, drums, tanks, or plasma conduits (1..4) |
| `-trim-color color` |  | structural trim, louver, and mirror color in #RRGGBB hex (default depends on style) |
| `-warning-color color` |  | aviation warning stripe and insulator color in #RRGGBB hex (default depends on style) |
| `-width width` | `56` | station footprint width along Z in meters (> 0) |

## kiln gen mesh press

Generate procedural hydraulic, shop, printing, wine, stamping, and sci-fi press GLBs.

```sh
kiln gen mesh press [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | frame finish color: red, gray, yellow, wood, or scifi (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for mechanical and material detail variation |
| `-stroke fraction` | `0.25` | ram extension fraction (0..1) |
| `-style style` | `hydraulic` | press style: hydraulic, shop, printing, wine, stamping, or scifi; kiln gen mesh printingpress is the full version of printing |
| `-workpiece` | `true` | include workpiece under the ram (billet, bearing, parchment, grapes, blank, or ingot) |

## kiln gen mesh pressbrake

Generate procedural sheet-metal press brake and stamping press GLBs (hydraulic, stamping, hframe).

```sh
kiln gen mesh pressbrake [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` | `1.45` | overall frame depth along Z in metres (0.55..3.5) |
| `-height metres` | `2.45` | overall machine height along Y in metres (1.2..4.2) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing CNC HMI screen, status indicator lamps, and work-zone LED |
| `-material preset` |  | material preset: industrial, vintage, workshop, safety, or weathered (empty selects style default) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle tooling, hose, and workpiece variation |
| `-stroke ratio` | `0.25` | ram stroke closure ratio from 0.0 (open) to 1.0 (closed) |
| `-style style` | `hydraulic` | press style: hydraulic, stamping, or hframe |
| `-width metres` | `2.6` | overall machine width along X in metres (0.65..5.5) |

## kiln gen mesh printeroffice

Generate procedural office copier, jammed copier, blueprint plotter, dot-matrix printer, desktop printer cart, and paper shredder GLBs.

```sh
kiln gen mesh printeroffice [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall printer depth in meters (0 uses style default) |
| `-height height` |  | overall printer height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive glowing LCD control panel and status indicator LEDs |
| `-material preset` |  | material preset: office, charcoal, beige, industrial, or cleanroom (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | open fraction, 0 or 1: articulate scanner lid or print-zone hood open, extend paper trays, and pull out the shredder bin |
| `-paper` | `true` | include stacked paper trays, rolled blueprint media, fanfold continuous paper, reams, or shredder waste |
| `-seed seed` | `1` | deterministic PRNG seed for printhead position and paper sheet variation |
| `-style style` | `copier` | printer style: copier, copier-jammed, plotter, dotmatrix, desktop, or shredder |
| `-width width` |  | overall printer width in meters (0 uses style default) |

## kiln gen mesh printingpress

Generate procedural printing press GLBs (gutenberg wooden screw press, albion iron hand press, rotary newspaper press).

```sh
kiln gen mesh printingpress [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.8` | overall press depth along Z in meters (> 0) |
| `-height height` | `2.1` | overall press height along Y in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-press phase` | `0.25` | platen/lever stroke or cylinder cycle phase (0.0..1.0) |
| `-seed seed` | `1` | deterministic PRNG seed for sheet jitter and type layout |
| `-sheets sheets` | `12` | number of stacked printed broadsheet sheets (0..64) |
| `-style style` | `gutenberg` | printing press style: gutenberg, albion, or rotary |
| `-width width` | `1.4` | overall press width along X in meters (> 0) |

## kiln gen mesh prison

Generate procedural prison compound, cellblock, Alcatraz, sheriff jail, and sci-fi detention GLBs.

```sh
kiln gen mesh prison [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cells cells` | `6` | number of prison cells per row or bay (1..24) |
| `-concrete-color color` | `#8b8d89` | concrete, stone, or timber wall color in #RRGGBB hex |
| `-glass-color color` | `#2d4a5c` | watchtower and booth glazing color in #RRGGBB hex |
| `-height height` | `8.5` | overall structure height along Y in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `24` | overall compound or building length along X in meters (> 0) |
| `-light-color color` | `#ffcf70` | emissive searchlight, lamp, or laser-grid color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle architectural variation |
| `-segments segments` | `16` | radial segments for cylindrical and curved elements (6..48) |
| `-steel-color color` | `#32373d` | forged steel bars, catwalk, and gate color in #RRGGBB hex |
| `-style style` | `compound` | prison style: compound, cellblock, alcatraz, sheriff, or scifi |
| `-tiers tiers` | `2` | number of stacked cellblock tiers (1..4) |
| `-towers towers` | `4` | number of guard watchtowers or security towers (0..8) |
| `-width width` | `18` | overall compound or building width along Z in meters (> 0) |
| `-wire-color color` | `#8c949c` | razor-wire, trim, and hardware color in #RRGGBB hex |

## kiln gen mesh projector

Generate procedural cinema, carousel, digital, magic-lantern, and holographic projector GLBs.

```sh
kiln gen mesh projector [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-beam-length length` | `0.65` | volumetric projection beam length in meters (0..5, 0 disables beam) |
| `-body-color #RRGGBB` |  | optional housing body sRGB #RRGGBB color override |
| `-glass-color #RRGGBB` |  | optional optical lens glass sRGB #RRGGBB color override |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lens-length length` | `0.14` | optical lens barrel length in meters (0.03..0.60) |
| `-light-color #RRGGBB` |  | optional emissive lamp and beam sRGB #RRGGBB color override |
| `-metal-color #RRGGBB` |  | optional metallic hardware/brass sRGB #RRGGBB color override |
| `-o file` |  | output GLB file (required) |
| `-reel-color #RRGGBB` |  | optional film reel/tray/fin sRGB #RRGGBB color override |
| `-reel-radius radius` | `0.16` | film reel or slide tray radius in meters (0.04..0.50) |
| `-scale factor` | `1` | uniform scale factor (0.05..50) |
| `-seed seed` | `1` | deterministic PRNG seed for film fill, slide, and holo variation |
| `-segments segments` | `24` | radial segments for cylindrical optics and reels (8..64) |
| `-style style` | `cinema` | projector style: cinema, carousel, digital, magiclantern, or holo |
| `-tilt-angle degrees` |  | head pitch tilt degrees (-45..45, positive pitches upward) |

## kiln gen mesh prop

Generate procedural game level-dressing props or a full 8-prop kit.

```sh
kiln gen mesh prop [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-emissive-color #rrggbb` | `#ffaa33` | emissive material base sRGB #rrggbb color |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metal-color #rrggbb` | `#4a4f55` | metal material base sRGB #rrggbb color |
| `-o .glb` |  | output .glb file (required for single-prop export) |
| `-out-dir directory` |  | output directory for -type kit batch export |
| `-scale factor` | `1` | uniform scale factor applied to the prop |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-stone-color #rrggbb` | `#9a968c` | stone material base sRGB #rrggbb color |
| `-type type` | `crate` | prop type: crate, barrel, chest, table, bench, lantern, signpost, column-ruin, or kit (all 8 props) |
| `-wood-color #rrggbb` | `#8b5a2b` | wood material base sRGB #rrggbb color |

## kiln gen mesh pulpit

Generate procedural cathedral oak pulpit, gothic stone lectern pulpit, and mahogany courtroom rostrum GLBs.

```sh
kiln gen mesh pulpit [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-book` | `true` | include open illuminated manuscript or tome resting on the reading desk |
| `-depth depth` |  | overall pulpit depth in meters (0 uses style default) |
| `-height height` |  | overall pulpit height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include flanking brass reading lamps or wax candle sconces |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for organic ornament and candle variation |
| `-style style` | `cathedral` | pulpit style: cathedral, gothic, or rostrum |
| `-width width` |  | overall pulpit width in meters (0 uses style default) |

## kiln gen mesh pump

Generate procedural industrial, oilfield, gas-station, village hand-pump, dewatering, and sci-fi pump GLBs (gas, pumpjack, centrifugal, handpump, dewatering, scifi).

```sh
kiln gen mesh pump [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | housing color scheme: red, yellow, blue, rusted, green, or scifi (empty uses style default) |
| `-gauges` | `true` | include pressure or flow dials and readouts |
| `-hose` | `true` | include fuel, suction, or transfer hose and nozzle |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform mesh scale factor (0.05..50) |
| `-seed seed` | `1` | deterministic PRNG seed for mechanical and weathering variation |
| `-style style` | `gas` | pump style: gas, pumpjack, centrifugal, handpump, dewatering, or scifi (pumpjack builds the classic pumpjack of kiln gen mesh oilpumpjack, which takes only -seed here) |

## kiln gen mesh punchingbag

Generate procedural boxing heavy bag, speed-bag platform, freestanding dummy, double-end bag, gym rack, and wooden Muk Yan Jong GLBs.

```sh
kiln gen mesh punchingbag [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bags int` | `3` | number of hanging heavy bags for rack style (1..4) |
| `-chains` | `true` | include steel suspension chains and swivel links |
| `-color color` | `black` | leather and finish color: black, red, leather, or vintage |
| `-gloves` | `true` | include a pair of hanging or resting boxing gloves |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale factor` | `1` | uniform scale factor in \[0.05, 20\] |
| `-seed seed` | `1` | deterministic PRNG seed for creasing, chain twist, and stance variation |
| `-style style` | `heavy` | training prop style: heavy, speedbag, freestanding, doubleend, rack, or wooden |

## kiln gen mesh puppetstage

Generate procedural street puppet theater booth, marionette proscenium stage, and kamishibai story theater GLBs.

```sh
kiln gen mesh puppetstage [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-curtain fraction` | `0.65` | curtain draw or folding door opening fraction in \[0, 1\] |
| `-depth depth` |  | theater footprint depth in meters (0 uses style default) |
| `-height height` |  | overall theater height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate stage footlight bulbs or storyteller lantern |
| `-o file` |  | output GLB file (required) |
| `-props` | `true` | include puppet clapping sticks, marionette cross-bars, or hyoshigi clappers |
| `-seed seed` | `1` | deterministic PRNG seed for drapery and prop variation |
| `-style style` | `punch` | puppet theater style: punch, marionette, or kamishibai |
| `-width width` |  | theater footprint width in meters (0 uses style default) |

## kiln gen mesh pylonscifi

Generate procedural sci-fi energy pylon GLBs (alien floating crystal power pylon, industrial shield relay tower, and cyberpunk high-voltage conduit pillar).

```sh
kiln gen mesh pylonscifi [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall Z depth in meters (0 uses style default; 0.60..8.00) |
| `-height height` |  | overall Y height in meters (0 uses style default; 1.20..14.00) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | energize glowing energy core crystal, plasma coils, and neon status strips |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for structural and orbital variation |
| `-style style` | `alien` | pylon style: alien, relay, or cyber |
| `-width width` |  | overall X width in meters (0 uses style default; 0.60..8.00) |

## kiln gen mesh pyramid

Generate procedural Egyptian pyramids, Mayan temples, ziggurats, ruined tombs and sci-fi monoliths.

```sh
kiln gen mesh pyramid [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | capstone and emissive accent hex color (#RRGGBB); defaults to style palette |
| `-base metres` | `16` | base footprint width in metres |
| `-capstone` | `true` | include golden pyramidion or levitating apex capstone |
| `-height metres` | `11` | overall monument height in metres |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | illuminate apex capstone and edge energy channels (defaults true for scifi) |
| `-o .glb` |  | output .glb file (required) |
| `-seed seed` | `1` | deterministic RNG seed for ruined block wear and rubble |
| `-stone-color color` |  | primary stone or obsidian hex color (#RRGGBB); defaults to style palette |
| `-style style` | `egyptian` | pyramid preset style: egyptian, mayan, ziggurat, ruined, scifi |
| `-tiers int` | `6` | number of stepped terrace courses (3..12) |
| `-trim-color color` |  | trim, balustrade and cornice hex color (#RRGGBB); defaults to style palette |

## kiln gen mesh quadbike

Generate procedural off-road ATV quadbike GLBs (utility, sport, military, amphibious, scifi, ranch, motocross, tactical).

```sh
kiln gen mesh quadbike [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-frame-color color` |  | chassis and rack frame color in #RRGGBB hex (empty uses style default) |
| `-height height` | `1.18` | overall vehicle height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `2.15` | overall vehicle length in meters (> 0) |
| `-light-color color` |  | emissive light color in #RRGGBB hex (empty uses style default) |
| `-lit` | `true` | with -style ranch, motocross or tactical, light the twin front LED headlights and rear brake taillight |
| `-o file` |  | output GLB file (required) |
| `-paint-color color` |  | bodywork paint color in #RRGGBB hex (empty uses style default) |
| `-racks` | `true` | include cargo racks, ammo crate, bed rails, or rear battery pack |
| `-seat-color color` |  | saddle seat color in #RRGGBB hex (empty uses style default) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle tread variation |
| `-segments segments` | `16` | radial segments for wheels and tubes (8..48) |
| `-steer-angle angle` |  | front wheel and handlebar steering angle in degrees (-35..35) |
| `-style style` | `utility` | quadbike style: utility, sport, military, amphibious, or scifi, or ranch, motocross, or tactical for the 4x4 utility quad, motocross sport quad and tactical recon 4-wheeler, which take -lit, steer up to 30 degrees and keep their own proportions unless -width, -length or -height is set |
| `-tire-color color` |  | rubber tire color in #RRGGBB hex (empty uses style default) |
| `-wheel-radius radius` | `0.31` | outer wheel radius in meters (> 0) |
| `-width width` | `1.18` | overall vehicle width in meters (> 0) |

## kiln gen mesh racetrack

Generate a procedural banked racetrack, speedway or circuit with kerbs, barriers, gantry and AI waypoints.

```sh
kiln gen mesh racetrack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bank degrees` | `12` | maximum corner banking angle in degrees (0-45) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-layout layout` | `gp` | circuit layout: oval, gp, figure8, rally, kart, custom |
| `-o .glb` |  | output .glb file (required) |
| `-points x,y,z` |  | semicolon-separated 3D x,y,z control points for -layout custom (at least 3 points) |
| `-samples samples` |  | uniform arc-length loop samples (0 chooses automatically) |
| `-scale scale` | `1` | uniform circuit scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-theme theme` | `asphalt` | surface theme: asphalt, dirt, futuristic |
| `-waypoints .json` |  | optional output .json file for dense AI racing-line and checkpoint waypoints |
| `-width metres` | `12` | drivable track surface width in metres (default 12.0) |

## kiln gen mesh radar

Generate procedural military surveillance radar and naval scanner GLBs.

```sh
kiln gen mesh radar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | feed-horn, trim, and counterweight accent color in #RRGGBB hex (empty uses style default) |
| `-base-color color` |  | pedestal or pier base color in #RRGGBB hex (empty uses style default) |
| `-dish-color color` |  | dish or scanner base color in #RRGGBB hex (empty uses style default) |
| `-elev angle` | `35` | dish pitch tilt angle in degrees (0..85) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-radius meters` |  | scanner half-width in meters (0 uses style default: military 1.5, naval 0.85) |
| `-style style` | `military` | radar style: military or naval; kiln gen mesh satellitedish makes the dish, rooftop and observatory dishes |
| `-yaw angle` |  | azimuth rotation angle in degrees (-180..180) |

## kiln gen mesh radararray

Generate procedural military phased-array, deep-space telemetry, and air-search radar tower GLBs (phased, telemetry, airsearch).

```sh
kiln gen mesh radararray [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | overall depth in metres (0 uses style default) |
| `-height metres` |  | overall height in metres (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate aviation warning beacons and control-room telemetry strips |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for structural variation |
| `-style style` | `phased` | radar installation style: phased, telemetry, or airsearch |
| `-width metres` |  | overall width in metres (0 uses style default) |
| `-yaw degrees` | `25` | antenna azimuth rotation in degrees (-180..180) |

## kiln gen mesh radarconsole

Generate procedural tactical radar operator console GLBs (naval CIC PPI, ATC dual-scope desk, sci-fi tactical scanner).

```sh
kiln gen mesh radarconsole [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blips blips` | `6` | number of glowing radar target blips (0..24) |
| `-depth depth` |  | overall console depth in meters (0 uses style default) |
| `-height height` |  | overall console height in meters (0 uses style default) |
| `-hood` | `true` | include anti-glare radar scope hood |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material preset` |  | material preset: navy, charcoal, olive, titanium, or ivory (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-rack` | `true` | include side equipment rack and cooling vents |
| `-seed seed` | `1` | deterministic PRNG seed for blip placement, LED states, and toggle positions |
| `-style style` | `naval` | console style: naval, atc, or scifi |
| `-sweep angle` | `42` | radar sweep beam angle in degrees (0..360) |
| `-width width` |  | overall console width in meters (0 uses style default) |

## kiln gen mesh radarvan

Generate procedural mobile satellite broadcast news van, Doppler weather radar truck, and military EW telemetry command truck GLBs (news, weather, military).

```sh
kiln gen mesh radarvan [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `6.4` | overall vehicle depth (length) in meters (> 0) |
| `-elev elevation` | `30` | radar dish elevation tilt in degrees (0..75) |
| `-height height` | `3.6` | overall vehicle height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing headlights, amber roof beacons, mast obstruction light, and dish transceiver LEDs |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for antenna, louver, and equipment detail variation |
| `-style style` | `news` | radar van style: news, weather, or military |
| `-width width` | `2.3` | overall vehicle width in meters (> 0) |
| `-yaw azimuth` | `25` | radar dish azimuth rotation in degrees (-180..180) |

## kiln gen mesh radio

Generate a procedural vintage cathedral, boombox, military, Bakelite, or ham radio GLB.

```sh
kiln gen mesh radio [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color #RRGGBB` |  | optional sRGB #RRGGBB override for knobs, handset, and trim accents |
| `-antenna-length length` |  | whip antenna length in metres (0 uses style default) |
| `-body-color #RRGGBB` |  | optional sRGB #RRGGBB override for radio cabinet casing |
| `-chrome-color #RRGGBB` |  | optional sRGB #RRGGBB override for chrome trims, louvers, and antenna |
| `-depth depth` |  | cabinet depth in metres (0 uses style default) |
| `-dial-color #RRGGBB` |  | optional sRGB #RRGGBB override for backlit frequency dial and VU meters |
| `-dial-glow intensity` | `1` | emissive backlit dial and meter intensity (0..4, 0 disables glow) |
| `-grille-color #RRGGBB` |  | optional sRGB #RRGGBB override for speaker cloth and perforated grille |
| `-height height` |  | cabinet height in metres (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-knobs knobs` |  | number of rotary tuning knobs (0 uses style default, 1..12) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for dial needles, knobs, and switch states |
| `-segments segments` | `20` | radial curve segments (8..64) |
| `-style style` | `cathedral` | radio style: cathedral, boombox, military, bakelite, or ham |
| `-width width` |  | cabinet width in metres (0 uses style default) |

## kiln gen mesh radiotower

Generate procedural open-world radio broadcast, cellular monopole, guyed mast, military comms, rooftop relay, and sci-fi uplink tower GLBs.

```sh
kiln gen mesh radiotower [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-beacon` | `true` | include emissive aviation obstruction or holographic warning beacon |
| `-dishes int` | `2` | number of microwave dish drums or transceivers (0..6) |
| `-finish finish` |  | surface finish: aviation, galvanized, rusted, olive, or scifi (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier (0.1..10.0) |
| `-seed seed` | `1` | deterministic PRNG seed for antenna azimuths and detail variation |
| `-shelter` | `true` | include base equipment shelter, generator housing, or comms cabinet |
| `-style style` | `lattice` | tower style: lattice, cell, guyed, military, rooftop, or scifi |
| `-tower-height height` |  | tower height in meters (0 uses style default; 3.0..120.0) |

## kiln gen mesh raft

Generate procedural survival, river, tactical, emergency, and bamboo raft GLBs (castaway, whitewater, zodiac, liferaft, bamboo).

```sh
kiln gen mesh raft [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color #RRGGBB` |  | optional crate/oar/motor accent sRGB #RRGGBB color override |
| `-cargo` | `true` | include cargo props, paddles, steering oars, or outboard motor |
| `-hull-color #RRGGBB` |  | optional hull log/tube sRGB #RRGGBB color override |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `3.6` | overall raft length in meters (> 0) |
| `-light-color #RRGGBB` |  | optional emissive rescue strobe/lantern sRGB #RRGGBB color override |
| `-log-count count` | `7` | number of hull logs, bamboo culms, or deck slats count (3..16) |
| `-o file` |  | output GLB file (required) |
| `-rope-color #RRGGBB` |  | optional rope lashing/grab-line sRGB #RRGGBB color override |
| `-sail` | `true` | include mast/sail, weather canopy, bow dodger, or deck shelter |
| `-sail-color #RRGGBB` |  | optional sailcloth/canopy/deck sRGB #RRGGBB color override |
| `-seed seed` | `1` | deterministic PRNG seed for organic variation |
| `-segments segments` | `16` | radial and curve tessellation segments (8..64) |
| `-style style` | `castaway` | raft style: castaway, whitewater, zodiac, liferaft, or bamboo |
| `-tube-radius radius` | `0.22` | log or inflatable pontoon tube radius in meters (> 0) |
| `-width width` | `2.2` | overall raft beam width in meters (> 0) |

## kiln gen mesh railgun

Generate procedural sci-fi electromagnetic railgun GLBs (rifle, naval turret, tripod railcannon, siege artillery).

```sh
kiln gen mesh railgun [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-charge intensity` | `1` | emissive cyan charge strip intensity (0..2.0) |
| `-coils coils` |  | number of electromagnetic accelerator coils along the rails (2..24; 0 uses style default) |
| `-depth length` |  | overall length along the barrel axis in meters (0 uses style default) |
| `-elev angle` |  | barrel elevation pitch angle in degrees (-15..60; defaults to style angle when omitted) |
| `-height height` |  | overall height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material preset` |  | with -style siege, material preset: olive, desert, german\_gray, winter, scifi\_dark, or scifi\_white (empty uses scifi\_dark) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for greeble and panel variation |
| `-style style` | `rifle` | railgun style: rifle, naval, or tripod, or siege for the wheeled railgun siege artillery, which takes -width 1.2..8, -depth 2.5..16, -height 1..6, -elev -5..70 (default 15) and -material and rejects -coils and -charge |
| `-width width` |  | overall width in meters (0 uses style default) |

## kiln gen mesh railswitch

Generate procedural railroad harp switch stands, mine-cart track lever switches, and motorized track point boxes.

```sh
kiln gen mesh railswitch [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | target overall depth along Z in metres (0 uses style default) |
| `-height metres` |  | target overall height along Y in metres (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for hardware and surface variation |
| `-style style` | `harp` | switch stand style: harp, minecart, or motor |
| `-thrown` |  | pose lever, throw rod, target vane, and signal lamp in the thrown/diverging position |
| `-width metres` |  | target overall width along X in metres (0 uses style default) |

## kiln gen mesh raingauge

Generate procedural weather and garden rain-gauge prop GLBs (garden, tipping, farm).

```sh
kiln gen mesh raingauge [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.36` | overall footprint depth in meters (0.1..5.0) |
| `-height height` | `1.25` | total prop height in meters (0.25..6.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic variation seed |
| `-style style` | `garden` | rain gauge style: garden, tipping, or farm |
| `-water-level fraction` | `0.42` | rainfall fill fraction inside the measuring cylinder (0..1) |
| `-width width` | `0.36` | overall footprint width in meters (0.1..5.0) |

## kiln gen mesh raisedbed

Generate procedural raised garden planter bed GLBs (cedar vegetable bed, corrugated-steel herb bed, cold-frame planter).

```sh
kiln gen mesh raisedbed [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.1` | bed depth along Z in meters (0.5..3.0) |
| `-height height` | `0.55` | planter wall height in meters (0.25..1.4) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-plants` | `true` | include crops, herbs, seedlings, plant-marker stakes, and garden props |
| `-seed seed` | `1` | deterministic PRNG seed for soil, foliage, and prop variation |
| `-style style` | `cedar` | planter bed style: cedar, corrugated, or coldframe |
| `-width width` | `2` | bed width along X in meters (0.6..6.0) |

## kiln gen mesh reachstacker

Generate procedural seaport container reach stacker, timber log-handler stacker, and steel-mill coil handler GLBs (container, timber, coil).

```sh
kiln gen mesh reachstacker [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `11.4` | overall vehicle depth (length) in meters (> 0) |
| `-elev angle` | `24` | telescoping boom elevation angle in degrees (5..60) |
| `-height height` | `4.6` | overall vehicle height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing boom work floodlights, headlights, and amber warning beacon |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for tire tread phase and subtle industrial detail variation |
| `-style style` | `container` | reach stacker style: container, timber, or coil |
| `-width width` | `4.2` | overall vehicle width in meters (> 0) |

## kiln gen mesh reactorcore

Generate procedural sci-fi warp core, toroidal tokamak fusion chamber, heavy-water fission reactor, and room-sized tokamak, warp, fission, arcane, and compact reactor core GLBs.

```sh
kiln gen mesh reactorcore [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-catwalk` | `true` | include circular service catwalk with safety railings and access ladder |
| `-coils count` |  | magnetic containment coil ring count (0 = style default; otherwise in \[3, 16\]) |
| `-core-color color` | `#28d8ff` | with -style solenoid-tokamak, dilithium-warp, pressure-vessel, arcane or compact, emissive plasma, warp, or crystal core color in #RRGGBB hex |
| `-diameter diameter` |  | overall reactor diameter in meters (0 = style default; otherwise in \[2.0, 24.0\]) |
| `-hazard-color color` | `#e6a818` | with -style solenoid-tokamak, dilithium-warp, pressure-vessel, arcane or compact, hazard collar and accent trim color in #RRGGBB hex |
| `-height height` |  | overall reactor height in meters (0 = style default; otherwise in \[2.5, 32.0\]) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing plasma/Cherenkov energy core and radiation status beacons |
| `-material preset` | `titanium` | material preset: titanium, industrial, copper, ceramic, or weathered |
| `-metal-color color` | `#5a6572` | with -style solenoid-tokamak, dilithium-warp, pressure-vessel, arcane or compact, armored chassis color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-pipes count` |  | heavy coolant manifold pipe count (0 = style default; otherwise in \[2, 12\]) |
| `-rings rings` | `5` | with -style solenoid-tokamak, dilithium-warp, pressure-vessel, arcane or compact, containment, energy, gimbal, or fuel-cell rings (2..16) |
| `-seed seed` | `1` | deterministic PRNG seed for conduit, valve, and hardware variation |
| `-segments segments` | `24` | with -style solenoid-tokamak, dilithium-warp, pressure-vessel, arcane or compact, radial lathe and torus segments (8..64) |
| `-style style` | `warp` | reactor core style: warp, tokamak, or fission, or solenoid-tokamak, dilithium-warp, pressure-vessel, arcane or compact for the room-sized tokamak with a central solenoid, dilithium warp core, pressurized fission vessel, arcane crystal cradle and boxy outpost power unit, which take -rings, -segments and the color flags, -coils 4 to 32 and -pipes 2 to 16, and default to 3.2 m across and 3.2 m high with 12 coils and 6 pipes |
| `-trim-color color` | `#b8783e` | with -style solenoid-tokamak, dilithium-warp, pressure-vessel, arcane or compact, copper/brass coils and coolant pipes color in #RRGGBB hex |

## kiln gen mesh reactorroom

Generate procedural sci-fi reactor room GLBs (fusion, tokamak, fission).

```sh
kiln gen mesh reactorroom [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-catwalks` | `true` | include elevated grated catwalks, guardrails, and monitoring console |
| `-depth depth` | `12` | chamber interior depth in meters (6.0..40.0) |
| `-height height` | `8` | chamber interior height in meters (4.0..24.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-rings count` | `6` | containment rings, toroidal coils, or fuel-rod rows count (3..16) |
| `-seed seed` | `1` | deterministic PRNG seed for structural and console variation |
| `-style style` | `fusion` | reactor room style: fusion, tokamak, or fission |
| `-width width` | `12` | chamber interior width in meters (6.0..40.0) |

## kiln gen mesh recordplayer

Generate procedural vinyl turntable, stereo console, suitcase, DJ deck, audiophile rig, and record crate GLBs.

```sh
kiln gen mesh recordplayer [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cover` | `true` | include hinged clear tinted acrylic dust cover (or suitcase speaker lid) |
| `-cover-open fraction` |  | dust cover opening fraction in \[0, 1\]: 1 props the hinged cover open at 45 degrees |
| `-finish finish` |  | body and cabinet finish: walnut, black, silver, teal, or red (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-records int` | `8` | number of upright vinyl LP sleeves in console or crate (0..12) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for vinyl sleeve order, colors, and subtle variation |
| `-style style` | `hifi` | record player style: hifi, console, suitcase, dj, audiophile, or crate |

## kiln gen mesh refinery

Generate procedural industrial refinery GLBs (petrochem, offshore, scifi, smelter, rusted).

```sh
kiln gen mesh refinery [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | safety rail and accent color in #RRGGBB hex (empty uses style default) |
| `-flame-color color` |  | emissive flare, plasma, or beacon color in #RRGGBB hex (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `28` | overall X footprint length in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-pipe-color color` |  | manifold piping color in #RRGGBB hex (empty uses style default) |
| `-pipe-count pipes` | `5` | number of parallel manifold pipes (1..12) |
| `-seed seed` | `1` | deterministic PRNG seed for layout and detail variation |
| `-segments segments` | `20` | radial curve segments (8..64) |
| `-steel-color color` |  | structural steel color in #RRGGBB hex (empty uses style default) |
| `-style style` | `petrochem` | refinery style: petrochem, offshore, scifi, smelter, or rusted |
| `-tank-color color` |  | storage tank color in #RRGGBB hex (empty uses style default) |
| `-tanks tanks` | `3` | number of storage tanks or silos (1..8) |
| `-tower-height height` | `24` | tallest tower or flare stack height in meters (> 0) |
| `-towers towers` | `3` | number of cracking or scrubber towers (1..8) |
| `-width width` | `18` | overall Z footprint width in meters (> 0) |

## kiln gen mesh revolver

Generate procedural revolver prop GLBs (western, snubnose, magnum, topbreak, tactical, holster).

```sh
kiln gen mesh revolver [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-barrel-len multiplier` | `1` | barrel length multiplier (0.5..2.0) |
| `-cartridges cartridges` |  | loose brass cartridges placed beside revolver (0..12) |
| `-chambers chambers` | `6` | cylinder chambers count: 5, 6, or 8 |
| `-finish finish` | `blued` | metal finish: blued, chrome, brass, tactical, or weathered |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform mesh scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for cartridge layout and variation |
| `-style style` | `western` | revolver style: western, snubnose, magnum, topbreak, tactical, or holster |

## kiln gen mesh rifle

Generate procedural tactical rifle, sniper, lever-action, bullpup, sci-fi pulse rifle, and armory rack GLBs.

```sh
kiln gen mesh rifle [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bipod` |  | include folding front bipod (default true for sniper, false otherwise) |
| `-finish finish` |  | surface finish: tactical, tan, wood, arctic, or scifi (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-scope` |  | include telescopic or red-dot optic (default depends on style) |
| `-seed seed` | `1` | deterministic PRNG seed for variation |
| `-style style` | `carbine` | weapon style: carbine, sniper, lever, bullpup, scifi, or rack |
| `-suppressor` |  | attach cylindrical muzzle suppressor (default true for sniper, false otherwise) |

## kiln gen mesh road

Sweep 3D roads, paths, racetracks, and bridge decks along splines with curbs and lane UVs.

```sh
kiln gen mesh road [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-camber camber` |  | center road crown camber height in meters (0..0.5) |
| `-closed` |  | close spline into a loop (loop style defaults to true) |
| `-curb-color color` | `#9a9690` | curb base color in #RRGGBB hex |
| `-curbs` | `true` | add raised left and right sidewalk curbs in a separate curb material |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-points x,y,z` |  | semicolon-separated x,y,z control points (overrides -style) |
| `-steps steps` | `12` | spline subdivision steps per control segment (1..64) |
| `-style style` | `straight` | built-in path style: straight, s-curve, turn90, loop, or bridge |
| `-surface-color color` | `#3c3f44` | road surface base color in #RRGGBB hex |
| `-thickness thickness` | `0.15` | road slab thickness below top surface in meters (> 0) |
| `-uv-tile-v repeats` | `0.25` | UV V repeats per meter along arc length (> 0) |
| `-width width` | `6` | roadbed lane width in meters (> 0) |

## kiln gen mesh roadbarrier

Generate procedural water-filled plastic traffic barrier, striped A-frame sawhorse roadblock, and automatic boom-arm checkpoint gate GLBs.

```sh
kiln gen mesh roadbarrier [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.55` | base footprint depth along Z in meters (0.25..1.5) |
| `-height height` | `1.05` | barrier height along Y in meters (0.6..2.2) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `2` | overall barrier length along X in meters (0.8..6.0) |
| `-lit` |  | enable emissive top amber warning beacon lights and checkpoint status LEDs |
| `-material preset` | `standard` | material preset: standard, weathered, highvis, or tactical |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | boom-arm lift fraction for boomgate (0..1; 0=closed, 1=raised) |
| `-seed seed` | `1` | deterministic PRNG seed for cap orientation, beacon phase, and hardware variation |
| `-style style` | `plastic` | barrier style: plastic, sawhorse, or boomgate |

## kiln gen mesh roadroller

Generate procedural vibratory compactor road roller, tandem double-drum roller, and Victorian steamroller GLBs.

```sh
kiln gen mesh roadroller [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth meters` |  | target length/depth in meters (0 uses style default) |
| `-height meters` |  | target height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing work floodlights and amber warning beacon |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for bolts, tread lugs, and trim variation |
| `-steer angle` |  | articulated steering angle in degrees (-30 to 30) |
| `-style style` | `compactor` | road roller style: compactor, tandem, or steamroller |
| `-width meters` |  | target width in meters (0 uses style default) |

## kiln gen mesh roastspit

Generate procedural medieval tavern roasting spit, wilderness campfire spit, and Viking cauldron-and-spit GLBs.

```sh
kiln gen mesh roastspit [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | firepit depth in meters (0 uses style default, range \[0.5, 5.0\]) |
| `-height height` |  | frame height in meters (0 uses style default, range \[0.5, 4.0\]) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing emissive embers and sculpted flames |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for stone, log, coal, and flame variation |
| `-style style` | `tavern` | roasting spit style: tavern, camp, or viking |
| `-width width` |  | overall spit frame width in meters (0 uses style default, range \[0.6, 6.0\]) |

## kiln gen mesh robot

Generate procedural sci-fi helper bots, bipedal combat mechs, 6-wheeled rovers, retro tin robots and steampunk automatons as GLB.

```sh
kiln gen mesh robot [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color #RRGGBB` |  | chassis/armor sRGB #RRGGBB color (empty uses style default) |
| `-glow-color #RRGGBB` |  | emissive visor/eye sRGB #RRGGBB color (empty uses style default) |
| `-height meters` |  | overall robot height in meters (0 uses style default: 1.2 helper/retro, 2.4 mech, 0.9 rover, 1.8 automaton) |
| `-joint-color #RRGGBB` |  | joints/limbs sRGB #RRGGBB color (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate visor eyes, chest core and status LEDs with emissive PBR |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic RNG seed for subtle pose and proportion variation |
| `-style style` | `helper` | robot style: helper, mech, rover, retro, automaton |

## kiln gen mesh robotarm

Generate procedural 6-axis industrial robot arms (welding, cleanroom, cargo) with articulated joints, dress pack, and end-effectors.

```sh
kiln gen mesh robotarm [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` |  | target overall height in meters (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | enable emissive status beacon LEDs and end-effector indicator lights |
| `-material material` | `auto` | arm housing material: auto, orange, white, gunmetal, yellow, or titanium |
| `-o file` |  | output GLB file (required) |
| `-pose pose` | `0.5` | shoulder/elbow articulation pose from 0 (retracted) to 1 (extended) |
| `-reach reach` |  | target nominal arm reach in meters (0 = style default) |
| `-seed seed` | `1` | deterministic PRNG seed for dress-pack and detail variation |
| `-style style` | `welding` | robot arm style: welding, cleanroom, or cargo |
| `-yaw yaw` |  | base turret yaw angle in degrees |

## kiln gen mesh rock

Generate rocks: fractured boulders, cliffs, crystals, asteroids, pebbles and slabs with UVs, or plain smooth boulders, layered cliffs, crystal clusters, stalagmites and low-poly rocks.

```sh
kiln gen mesh rock [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base-color #rrggbb` |  | material base sRGB #rrggbb color (empty uses the type's default) |
| `-count N` | `1` | number of rock variations N to batch-generate into -out-dir (1-256); for the fractured types |
| `-facets N` |  | Voronoi planar fracture facet count N (0-64; omit for the type's default); for the fractured types |
| `-flat` |  | use flat per-triangle normals (defaults to true for lowpoly and crystal-cluster); for the plain types |
| `-flat-bottom` | `true` | flatten the base so the rock sits solidly on terrain (defaults false for asteroid unless set); for the fractured types |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-moss strength` |  | upward-facing moss strength baked into COLOR\_0 (0..1); for the plain types |
| `-moss-color color` | `#4a6b3a` | moss tint color in #RRGGBB hex; for the plain types |
| `-moss-vcolor` |  | bake a shader mask into COLOR\_0 (R=upward moss/snow slope, G=crevice AO, B=height, A=1), which viewers multiply into the base color; for the fractured types |
| `-o .glb` |  | output .glb file (required unless -out-dir is set) |
| `-out-dir directory` |  | output directory for batch rock variations (rock\_000.glb, ...); for the fractured types |
| `-radius radius` | `1` | base scale radius in meters (> 0); for the plain types |
| `-roughness-geo amplitude` |  | surface roughness amplitude (0-1.5, omit for the type's default; 0-1 for the plain types) |
| `-scale sx,sy,sz` |  | non-uniform proportions sx,sy,sz or uniform s (omit for the type's default); for the fractured types |
| `-scale-y ratio` | `0.75` | vertical aspect ratio (> 0); for the plain types |
| `-seed seed` | `1` | deterministic RNG seed |
| `-strata strength` |  | horizontal geological strata ledge strength (0-2.0; omit for the type's default); for the fractured types |
| `-subdiv N` | `3` | icosphere subdivision level N (2-5; 1-5 for the plain types) |
| `-type type` | `boulder` | rock type: fractured, with UVs and tangents, boulder, cliff, crystal, asteroid, pebble, slab, or plain smooth-boulder, layered-cliff, crystal-cluster, stalagmite, lowpoly |

## kiln gen mesh rocket

Generate a procedural multi-material rocket, booster, lander, or missile GLB (retro, orbital, booster, lander, missile).

```sh
kiln gen mesh rocket [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-fins int` |  | number of radial fins or landing legs (0 = style default: 3 retro, 4 orbital/booster/lander/missile; otherwise 3..6) |
| `-glow-color #RRGGBB` |  | optional thruster exhaust and viewport emissive sRGB #RRGGBB colour override |
| `-height metres` |  | overall rocket height in metres (0 = style default: 12 retro/booster, 24 orbital, 6.5 lander, 8 missile) |
| `-hull-color #RRGGBB` |  | optional primary fuselage sRGB #RRGGBB colour override |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | add glowing emissive thruster exhaust and viewport/porthole glow |
| `-o file` |  | output GLB file (required) |
| `-style style` | `retro` | rocket style: retro, orbital, booster, lander, or missile |
| `-trim-color #RRGGBB` |  | optional fins, foil, or landing-leg sRGB #RRGGBB colour override |

## kiln gen mesh rockingchair

Generate procedural Appalachian porch rocker, Victorian velvet parlor rocker, and woven wicker conservatory rocking chair GLBs.

```sh
kiln gen mesh rockingchair [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blanket` | `true` | include draped throw blanket folded over backrest or armrest |
| `-depth depth` |  | overall rocking chair depth in meters (0 uses style default) |
| `-height height` |  | overall rocking chair height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for wood, weave, and drape variation |
| `-style style` | `porch` | rocking chair style: porch, victorian, or wicker |
| `-tilt degrees` |  | rocking pitch angle in degrees (-12 to 12, positive tilts backward) |
| `-width width` |  | overall rocking chair width in meters (0 uses style default) |

## kiln gen mesh rollercoaster

Generate procedural roller-coaster track, trestle, and train landmark GLBs (loop, wooden, corkscrew, minetrain, cyberpunk).

```sh
kiln gen mesh rollercoaster [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-car-color #RRGGBB` |  | coaster train car #RRGGBB color (empty uses style default) |
| `-cars cars` | `4` | number of coaster train cars (0..12) |
| `-footer-color #RRGGBB` |  | concrete footer or rock pier #RRGGBB color (empty uses style default) |
| `-height height` | `14` | track crest or loop elevation height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `36` | overall track span length in meters (> 0) |
| `-light-color #RRGGBB` |  | emissive headlight or neon LED #RRGGBB color (empty uses style default) |
| `-loop-radius radius` | `6.5` | vertical loop or corkscrew helix radius in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-rail-color #RRGGBB` |  | running rails and spine #RRGGBB color (empty uses style default) |
| `-seed seed` | `1` | deterministic PRNG seed for structural variation |
| `-segments segments` | `96` | track spline subdivision segments (24..256) |
| `-style style` | `loop` | coaster style: loop, wooden, corkscrew, minetrain, or cyberpunk |
| `-support-color #RRGGBB` |  | support columns or wooden trestle #RRGGBB color (empty uses style default) |
| `-supports count` | `8` | number of support bents or columns count (2..32) |
| `-track-width width` | `1.25` | running rail gauge width in meters (> 0) |

## kiln gen mesh roof

Generate modular architectural roof GLBs (gable, hip, shed, pagoda, dome).

```sh
kiln gen mesh roof [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base-color color` | `#8c4234` | roof material base color in #RRGGBB hex |
| `-depth depth` | `4` | building footprint depth along Z in meters (> 0) |
| `-height height` | `1.8` | roof peak height above Y=0 in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-overhang overhang` | `0.3` | horizontal eaves overhang beyond footprint in meters (>= 0) |
| `-style style` | `gable` | roof style: gable, hip, shed, pagoda, or dome |
| `-thickness thickness` | `0.12` | roof slab thickness in meters (> 0) |
| `-trim` | `true` | add ridge beam, fascia, or drum trim in a separate trim material |
| `-trim-color color` | `#4a3a2e` | trim material base color in #RRGGBB hex |
| `-uv-scale scale` | `1` | world-space shingle/tile UV scale (> 0) |
| `-width width` | `4` | building footprint width along X in meters (> 0) |

## kiln gen mesh rootcellar

Generate procedural root cellar and subterranean vault entrance GLBs (mound, storm, vault) with articulated doors.

```sh
kiln gen mesh rootcellar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall cellar entrance depth in meters (0 uses style default; range 0.5..24.0) |
| `-height height` |  | overall cellar entrance height in meters (0 uses style default; range 0.5..24.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lantern` | `true` | include hanging or wall-mounted emissive lantern |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | door opening fraction in \[0, 1\] (0 closed, 1 fully open) |
| `-props` | `true` | include exterior dressing props (harvest crate, padlock hasp, wine cask, or moss) |
| `-seed seed` | `1` | deterministic PRNG seed for masonry, earth mound, and prop variation |
| `-style style` | `mound` | root cellar style: mound, storm, or vault |
| `-width width` |  | overall cellar entrance width in meters (0 uses style default; range 0.5..24.0) |

## kiln gen mesh ropebridge

Generate procedural suspension rope bridge GLBs (jungle, himalayan, dungeon).

```sh
kiln gen mesh ropebridge [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-damaged` |  | include broken, missing, or tilted planks and snapped suspenders |
| `-depth depth` | `1.8` | walkable deck depth along Z in meters (0.6..8) |
| `-height height` | `3.2` | anchor tower or pylon height in meters (1.2..12) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-sag factor` | `0.35` | catenary droop factor (0..1) |
| `-seed seed` | `1` | deterministic PRNG seed for plank jitter, damage, and flag wave |
| `-style style` | `jungle` | bridge style: jungle, himalayan, or dungeon |
| `-width width` | `12` | bridge span width along X in meters (2..60) |

## kiln gen mesh roulette

Generate procedural casino roulette table and spinning wheel GLBs (casino, wheel, saloon, modern, scifi).

```sh
kiln gen mesh roulette [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-black-color color` | `#181a1e` | black wheel pocket and bumper rail color in #RRGGBB hex |
| `-brass-color color` | `#d4a842` | turret, frets, and hardware color in #RRGGBB hex |
| `-chips stacks` | `12` | number of casino chip stacks on the betting layout (0..48) |
| `-felt-color color` | `#0f6b3a` | betting baize felt color in #RRGGBB hex |
| `-green-color color` | `#148844` | zero pocket and green chip color in #RRGGBB hex |
| `-height height` | `0.9` | overall table or wheel height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `2.45` | overall table length in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-pockets pockets` | `37` | number of wheel pockets (12..48; 37 European, 38 American) |
| `-red-color color` | `#b81d24` | red wheel pocket and chip color in #RRGGBB hex |
| `-seed seed` | `1` | deterministic PRNG seed for chip stacks and ball placement |
| `-segments segments` | `32` | radial lathe segments (8..64) |
| `-spin-angle angle` |  | wheel rotor spin angle in degrees |
| `-style style` | `casino` | roulette style: casino, wheel, saloon, modern, or scifi |
| `-wheel-radius radius` | `0.42` | roulette wheel bowl outer radius in meters (> 0) |
| `-width width` | `1.25` | overall table width in meters (> 0) |
| `-wood-color color` | `#5a2414` | table wood, lacquer, or alloy color in #RRGGBB hex |

## kiln gen mesh roundhouse

Generate procedural steam railway brick roundhouse, frontier timber engine house, and industrial diesel locomotive shed GLBs.

```sh
kiln gen mesh roundhouse [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bays bays` | `3` | number of locomotive stall bays (1 to 5) |
| `-depth depth` | `14` | stall bay radial depth in meters (6 to 40) |
| `-height height` | `7.2` | main eave wall height in meters (4 to 20) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable warm doorway lantern and clerestory illumination |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | open fraction, 0 or 1: swing or roll stall doors open |
| `-seed seed` | `1` | deterministic PRNG seed for subtle structural variation |
| `-style style` | `brick` | roundhouse style: brick, timber, or industrial |
| `-width width` | `5.4` | single stall bay front width in meters (3 to 12) |

## kiln gen mesh rover

Generate procedural planetary Mars/lunar exploration rover, pressurized buggy, and mining rover GLBs (science, buggy, mining).

```sh
kiln gen mesh rover [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `3` | overall rover chassis depth in meters (> 0) |
| `-height height` | `2.1` | overall rover height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for surface detail and ore variation |
| `-segments segments` | `18` | radial wheel and cylinder segments (8..48) |
| `-style style` | `science` | rover style: science, buggy, or mining |
| `-width width` | `2.2` | overall rover track width in meters (> 0) |

## kiln gen mesh royalbed

Generate procedural four-poster royal canopy, Baroque, gothic, Oriental, noble, and dais bed GLBs.

```sh
kiln gen mesh royalbed [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | fabric palette color: crimson, royal, emerald, ivory, or gothic (empty uses style default) |
| `-curtains` | `true` | include tied-back corner canopy drapes (defaults false for noble unless set) |
| `-dais` |  | elevate bed on a 2-step carpeted chamber dais (defaults true for style dais) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-pillows pillows` | `4` | number of plump pillows and bolsters (2..6) |
| `-scale scale` | `1` | uniform scale multiplier (0.1..10.0) |
| `-seed seed` | `1` | deterministic PRNG seed for organic drape and cushion variation |
| `-style style` | `fourposter` | royal bed style: fourposter, baroque, gothic, oriental, noble, or dais |

## kiln gen mesh ruinedpillar

Generate procedural broken classical fluted marble column, shattered dungeon ashlar pier, and Egyptian temple column stump GLBs.

```sh
kiln gen mesh ruinedpillar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-break ratio` | `0.58` | fracture height ratio along the shaft (0..1) |
| `-depth depth` | `1.2` | plinth base depth in meters (> 0) |
| `-flutes flutes` | `16` | shaft flutes count for classical columns (0 or 6..32) |
| `-height height` | `3.8` | intact reference column height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for fracture profile, fallen drums, and rubble |
| `-style style` | `classical` | ruined pillar style: classical, dungeon, or egyptian |
| `-width width` | `1.2` | plinth base width in meters (> 0) |

## kiln gen mesh ruinedwall

Generate procedural ruined wall modular kit GLBs (castle, concrete, temple).

```sh
kiln gen mesh ruinedwall [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-damage factor` | `0.55` | breach and crumble intensity factor (0.0..1.0) |
| `-depth depth` | `0.7` | wall depth (thickness) along Z in meters (0.25..4.0) |
| `-height height` | `3.6` | intact wall height along Y in meters (1.2..16.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for fracture profile, rubble, and foliage variation |
| `-style style` | `castle` | ruined wall style: castle, concrete, or temple |
| `-width width` | `6` | wall section width along X in meters (1.5..30.0) |

## kiln gen mesh runestone

Generate procedural RPG waystone, Nordic runestone, shattered arcane pillar, Celtic druid stone, obsidian stele, and shrine GLBs.

```sh
kiln gen mesh runestone [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` | `granite` | stone surface finish: granite, mossy, obsidian, sandstone, or marble |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive carved rune channels, arcane core, and shrine flames |
| `-moss` | `true` | include mossy caps and base accents |
| `-o file` |  | output GLB file (required) |
| `-rune-color color` | `cyan` | emissive rune color: cyan, gold, crimson, emerald, or violet |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for weathering, boulders, and glyph variation |
| `-style style` | `nordic` | runestone style: nordic, waystone, shattered, celtic, obsidian, or shrine |

## kiln gen mesh sailboat

Generate procedural Bermudan cruising sloop, two-masted ocean ketch yacht, and gaff-rigged wooden cutter sailboat GLBs (sloop, ketch, cutter), and coastal sloop, tanbark cutter and outrigger proa sailing craft.

```sh
kiln gen mesh sailboat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall length depth along Z in meters (0 = style default; 0.5..50.0) |
| `-height height` |  | overall masthead height along Y in meters (0 = style default; 0.5..50.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing warm cabin portlights and red/green bow navigation lights |
| `-o file` |  | output GLB file (required) |
| `-sail factor` | `0.75` | with coastal-sloop, tanbark-cutter, outrigger, sail wind-billow/fill factor (0..1) |
| `-sails` | `true` | hoist billowing full sails (false leaves bare masts, booms, and rigging) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle sail billow and helm variation |
| `-style style` | `sloop` | sailboat style: sloop, ketch, cutter, or one of coastal-sloop, tanbark-cutter, outrigger, the fiberglass coastal sloop yacht, the varnished gaff cutter with tanbark sails and the tropical outrigger proa, which take -width 0.8..25 (default 2.8), -depth 2..60 (default 8.5) and -height 2..60 (default 9.6) |
| `-width width` |  | overall beam width along X in meters (0 = style default; 0.5..50.0) |

## kiln gen mesh sandbox

Generate procedural playground timber sandbox, shaded canopy sandpit, and pirate-boat sandbox GLBs.

```sh
kiln gen mesh sandbox [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-canopy` | `true` | include overhead striped canvas sun-shade canopy |
| `-depth depth` | `2.1` | overall sandbox depth in meters (0.80..12) |
| `-height height` | `1.85` | overall canopy or mast height in meters (0.25..6) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for sand mounds and toy placement |
| `-style style` | `canopy` | sandbox style: canopy, octagon, or boat |
| `-toys` | `true` | include sculpted sandcastle, plastic bucket, shovel, rake, and dump truck |
| `-width width` | `2.1` | overall sandbox width in meters (0.80..12) |

## kiln gen mesh sarcophagus

Generate procedural Egyptian, Gothic, and Nordic tomb sarcophagus GLBs.

```sh
kiln gen mesh sarcophagus [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall footprint depth in meters (0 uses style default; range 0.4..6.0) |
| `-height height` |  | overall height in meters (0 uses style default; range 0.4..6.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open factor` |  | lid slide and skew ajar factor (0.0 closed to 1.0 open) |
| `-seed seed` | `1` | deterministic PRNG seed for flanking props and carving variation |
| `-style style` | `egyptian` | sarcophagus style: egyptian, gothic, or nordic |
| `-width width` |  | overall footprint width in meters (0 uses style default; range 0.4..6.0) |

## kiln gen mesh satellite

Generate procedural orbital satellite, space telescope, CubeSat, weather drum, and deep-space relay GLBs (comms, telescope, cubesat, relay, weather).

```sh
kiln gen mesh satellite [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` | `#2ad8ff` | emissive beacon and sensor lens color in #RRGGBB hex |
| `-body-length length` | `1.8` | main bus length in meters (> 0) |
| `-body-radius radius` | `0.85` | main bus radius in meters (> 0) |
| `-deploy-angle angle` |  | solar wing or door deployment angle in degrees (-90..90) |
| `-dish-radius radius` | `0.75` | primary parabolic dish or sensor radius in meters (> 0) |
| `-foil-color color` | `#d4a234` | gold MLI thermal foil color in #RRGGBB hex |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metal-color color` | `#b8c0c8` | brushed aluminum and structural metal color in #RRGGBB hex |
| `-metallic metallic` | `0.78` | base structural metal metallic factor (0.0..1.0) |
| `-o file` |  | output GLB file (required) |
| `-roughness roughness` | `0.36` | base structural metal roughness (0.04..1.0) |
| `-seed seed` | `1` | deterministic PRNG seed for antenna and hardware variation |
| `-segments segments` | `24` | radial curvature segments (8..64) |
| `-solar-color color` | `#182d5a` | photovoltaic solar panel color in #RRGGBB hex |
| `-style style` | `comms` | satellite style: comms, telescope, cubesat, relay, or weather |
| `-wing-span span` | `6.4` | overall solar wing or radiator span in meters (> 0) |

## kiln gen mesh satellitedish

Generate procedural radio telescope, military radar, rooftop satellite dish, comms array, radome, sci-fi uplink, ribbed radio dish, pedestal dish, and concrete-pier telescope GLBs.

```sh
kiln gen mesh satellitedish [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | with -style pedestal, rooftop-plate or observatory-pier, feed-horn, trim, and counterweight accent color in #RRGGBB hex (empty uses style default) |
| `-base-color color` |  | with -style pedestal, rooftop-plate or observatory-pier, pedestal or pier base color in #RRGGBB hex (empty uses style default) |
| `-beacon` | `true` | include red aviation/status warning beacon |
| `-diameter diameter` |  | with -style observatory, tactical or rooftop-sled, parabolic reflector diameter in meters (> 0; 0 uses style default); with -style pedestal, rooftop-plate or observatory-pier, dish diameter, twice its radius (0.3..50; style default when omitted) |
| `-dish-color color` |  | with -style pedestal, rooftop-plate or observatory-pier, dish base color in #RRGGBB hex (empty uses style default) |
| `-elev degrees` | `45` | dish elevation tilt angle in degrees (15..85) |
| `-finish finish` |  | surface finish: white, olive, galvanized, rusted, or scifi (empty uses style default) |
| `-height height` |  | with -style observatory, tactical or rooftop-sled, pedestal elevation-pivot height in meters (> 0; 0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | with -style observatory, tactical or rooftop-sled, enable glowing aviation warning strobe and transceiver status LEDs |
| `-o file` |  | output GLB file (required) |
| `-ribs ribs` | `12` | with -style observatory, tactical or rooftop-sled, number of rear radial truss ribs (6..24) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic variation seed |
| `-style style` | `telescope` | dish style: telescope, military, rooftop, array, radome, or scifi; observatory, tactical or rooftop-sled for the ribbed deep-space observatory, tactical uplink and sled-mounted rooftop telecom radio dishes, which take -diameter, -height, -ribs, -lit, -finish white, olive, arctic, weathered or industrial, -yaw at any angle and -elev 0 to 90, and default to -elev 35; or pedestal, rooftop-plate or observatory-pier for the pedestal satellite dish, footplate rooftop dish and concrete-pier radio telescope, which take -diameter 0.3 to 50, the color flags, -yaw -180 to 180 and -elev 0 to 85, and default to -elev 35 |
| `-yaw degrees` |  | dish azimuth yaw rotation in degrees (0..360) |

## kiln gen mesh sawmill

Generate procedural sawmill, bandsaw, table saw, log deck, and vintage headrig GLB props (frontier, bandsaw, tablesaw, shed, logdeck, vintage).

```sh
kiln gen mesh sawmill [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` | `frontier` | material finish: frontier, industrial, weathered, or modern |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-logs logs` | `3` | number of bark-covered timber logs (1..6) |
| `-o file` |  | output GLB file (required) |
| `-planks` | `true` | include neatly stacked sawn lumber planks |
| `-roof` |  | include open-sided timber shed canopy roof |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for log and lumber variation |
| `-style style` | `frontier` | sawmill style: frontier, bandsaw, tablesaw, shed, logdeck, or vintage |

## kiln gen mesh saxophone

Generate procedural saxophone musical prop GLBs (alto, tenor, baritone, soprano, stage).

```sh
kiln gen mesh saxophone [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bell-radius multiplier` | `1` | acoustic bell flare radius multiplier (> 0) |
| `-brass-color color` | `#d8aa38` | lacquered brass or gold keywork color in #RRGGBB hex |
| `-cork-color color` | `#c69862` | neck cork and cane reed color in #RRGGBB hex |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-keys` | `true` | include mother-of-pearl key cups, rod linkages, and bell key guards |
| `-mouthpiece-color color` | `#16161a` | ebonite mouthpiece and rubber pad color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-pearl-color color` | `#f2efe6` | iridescent mother-of-pearl key inlay color in #RRGGBB hex |
| `-scale multiplier` | `1` | overall scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle hardware variation |
| `-segments segments` | `20` | radial tube segments (8..64) |
| `-stand` | `true` | include folding tubular tripod saxophone stand |
| `-stand-color color` | `#222428` | tubular steel tripod stand color in #RRGGBB hex |
| `-style style` | `alto` | saxophone style: alto, tenor, baritone, soprano, or stage |

## kiln gen mesh scaffolding

Generate procedural modular scaffolding (steel, timber, bamboo, rolling, stage) with decks, guardrails, and climbing ladder.

```sh
kiln gen mesh scaffolding [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bay-width width` | `2.2` | modular bay width along X in metres (> 0) |
| `-bays count` | `2` | horizontal bay count along X in \[1, 6\] |
| `-depth depth` | `1.2` | platform depth along Z in metres (> 0) |
| `-floor-height height` | `2` | vertical tier height in metres (> 0) |
| `-floors count` | `2` | vertical floor tier count along Y in \[1, 6\] |
| `-frame-color #RRGGBB` |  | frame material sRGB #RRGGBB base color (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-ladder` | `true` | add vertical climbing access ladder connecting all floors |
| `-o file` |  | output GLB file (required) |
| `-plank-color #RRGGBB` |  | deck plank material sRGB #RRGGBB base color (empty uses style default) |
| `-rails` | `true` | add safety guardrails and toe-boards along outer deck edges |
| `-seed seed` |  | deterministic seed for subtle plank variation |
| `-style style` | `steel` | scaffolding style: steel, timber, bamboo, rolling, or stage |

## kiln gen mesh scarecrow

Generate grounded scarecrow, training dummy, armor stand, and archery target GLBs.

```sh
kiln gen mesh scarecrow [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | accent material base color in #RRGGBB hex (default depends on style) |
| `-cloth-color color` |  | cloth or straw material base color in #RRGGBB hex (default depends on style) |
| `-hat` | `true` | add wide-brimmed pointed hat (default true for farm and pumpkin) |
| `-height height` | `1.9` | overall prop height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | illuminate carved jack-o'-lantern eyes and mouth (default true for pumpkin) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic seed for organic lean and straw variation |
| `-style style` | `farm` | prop style: farm, pumpkin, dummy, armorstand, or archery |
| `-wood-color color` | `#6b4c32` | timber material base color in #RRGGBB hex |

## kiln gen mesh schoolbus

Generate procedural yellow conventional, flat-nose transit, and short school bus GLBs.

```sh
kiln gen mesh schoolbus [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall vehicle length depth in meters (0 = style default; otherwise in \[3.5, 22.0\]) |
| `-height height` |  | overall roof height in meters (0 = style default; otherwise in \[2.0, 6.0\]) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate headlights, taillights, and flashing red/amber roof warning lights |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for window sash offsets, roof vents, and trim details |
| `-stop` |  | swing out driver-side octagonal STOP sign arm and front yellow crossing gate arm |
| `-style style` | `classic` | school bus style: classic, transit, or short |
| `-width width` |  | overall body width in meters (0 = style default; otherwise in \[1.6, 6.0\]) |

## kiln gen mesh scooter

Generate procedural urban scooter GLBs (vespa, electric, delivery, trike, cyberpunk).

```sh
kiln gen mesh scooter [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cargo-box` |  | mount a painted rear insulated cargo box (always included on delivery style) |
| `-chrome-color color` |  | chrome bezel, mirror, rack, and fork color in #RRGGBB hex (default: style palette) |
| `-height height` | `1.12` | overall scooter height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `1.78` | overall scooter length in meters (> 0) |
| `-light-color color` |  | emissive headlamp, LED dash, and rim glow color in #RRGGBB hex (default: style palette) |
| `-o file` |  | output GLB file (required) |
| `-paint-color color` |  | body fairing/stem color in #RRGGBB hex (default: style palette) |
| `-seat-color color` |  | leather saddle seat and trim color in #RRGGBB hex (default: style palette) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle hardware variation |
| `-segments segments` | `20` | radial mesh segments (8..64) |
| `-steer-angle degrees` |  | front steering turn degrees (-45..45) |
| `-style style` | `vespa` | scooter style: vespa, electric, delivery, trike, or cyberpunk |
| `-tire-color color` |  | matte rubber tire and grip color in #RRGGBB hex (default: style palette) |
| `-wheel-radius radius` | `0.21` | wheel outer radius in meters (> 0) |
| `-width width` | `0.68` | overall handlebar/body width in meters (> 0) |

## kiln gen mesh scoreboard

Generate procedural stadium, arena jumbotron, baseball, gym, esports, and tabletop scoreboard GLBs.

```sh
kiln gen mesh scoreboard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-away score` | `17` | away team score displayed on LED/flip panels (0..99) |
| `-board-height height` |  | scoreboard cabinet height in meters (0 uses style default) |
| `-home score` | `24` | home team score displayed on LED/flip panels (0..99) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for clock time, innings, and indicator variation |
| `-style style` | `stadium` | scoreboard style: stadium, jumbotron, baseball, gym, esports, or tabletop |
| `-theme theme` | `classic` | color theme: classic, modern, retro, or esports |
| `-truss` | `true` | include structural steel support truss, pylons, or rigging frame |
| `-width width` |  | scoreboard cabinet width in meters (0 uses style default) |

## kiln gen mesh screw

Generate Blender-style lathe rotational surfaces and helical screw coils from 2D profiles or presets.

```sh
kiln gen mesh screw [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle degrees` | `360` | sweep angle per iteration in degrees (non-zero; supports partial arcs like 180 or 270, and a negative angle sweeps the other way round the axis, coiling a helix the other hand) |
| `-axis axis` | `y` | revolution axis: y, x, or z |
| `-cap-ends` | `true` | cap open top/bottom rings at r > 0 and partial-angle or helical end faces |
| `-color #RRGGBB` |  | optional sRGB hex material tint #RRGGBB overriding the preset material colour |
| `-hard-angle degrees` | `45` | profile corner crease angle threshold in degrees (0-180) when -smooth-normals is enabled |
| `-iterations turns` | `1` | number of revolution turns (clamped 1-32; defaults to 4 for spring-coil and spring, 5 for bolt-thread) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metallic f` |  | optional PBR metallic factor f in \[0, 1\] overriding the preset material |
| `-o .glb` |  | output .glb file (required) |
| `-preset preset` | `chalice` | built-in lathe/helical profile preset (ignored when -profile is set): chalice, amphora, pillar, bottle, cannon, chess-pawn, nozzle, lamp-post, spring-coil, vase, goblet, wine-bottle, column, spring, bolt-thread, ribbed-nozzle |
| `-profile r,y` |  | custom semicolon-separated 2D r,y profile points in metres (e.g. "0.5,0;0.3,0.5;0.4,1.0"; comma-separated r:y points such as "0.5:0,0.3:0.5" also read) |
| `-roughness f` |  | optional PBR roughness factor f in \[0, 1\] overriding the preset material |
| `-scale multiplier` | `1` | uniform size multiplier (> 0) applied to the profile and the -screw pitch |
| `-screw metres` |  | axial translation per turn in metres for helical coils/threads (defaults to 0.35 for spring-coil, 0.14 for spring and 0.08 for bolt-thread) |
| `-smooth-normals` | `true` | smooth radial and profile normals with crease preservation at sharp profile corners |
| `-steps N` | `24` | angular segments N per turn (clamped 3-256) |

## kiln gen mesh scythe

Generate procedural scythe, war-scythe, bone reaper, kama sickle, and altar display GLBs (reaper, farm, warscythe, bone, kama, display).

```sh
kiln gen mesh scythe [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blade-len length` |  | blade sweep length in meters (0 uses style default) |
| `-finish finish` |  | blade and trim finish: steel, rusted, obsidian, bone, or arcane (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | include emissive blade edge and rune highlight |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | overall uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle organic and cloth variation |
| `-style style` | `reaper` | scythe style: reaper, farm, warscythe, bone, kama, or display |
| `-wraps` | `true` | include cloth or leather shaft wrappings |

## kiln gen mesh seawall

Generate procedural coastal seawall, stone quay, and tetrapod breakwater GLBs (concrete, quay, tetrapod).

```sh
kiln gen mesh seawall [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-armor int` | `10` | number of wave-dissipating tetrapod armor units for tetrapod style (0..40) |
| `-depth depth` | `4` | embankment depth from seaward toe to promenade back in meters (1.5..20) |
| `-height height` | `3.6` | seawall height from base to promenade coping in meters (1.5..12) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-ladder` | `true` | include maintenance ladder (concrete) or stone access stairs (quay) |
| `-o file` |  | output GLB file (required) |
| `-railing` | `true` | include promenade safety handrail and mooring bollard |
| `-seed seed` | `1` | deterministic PRNG seed for block, boulder, and tetrapod variation |
| `-style style` | `concrete` | seawall style: concrete, quay, or tetrapod |
| `-width width` | `8` | section width along shoreline in meters (2..40) |

## kiln gen mesh securitycam

Generate procedural wall and ceiling security CCTV camera GLBs (bullet, dome, cyber).

```sh
kiln gen mesh securitycam [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.42` | camera assembly depth in meters (0.05..5) |
| `-height height` | `0.26` | camera assembly height in meters (0.05..5) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing red recording tally LED, infrared LED ring, and status indicators |
| `-material material` | `auto` | surface material preset: auto, white, charcoal, industrial, tactical, or cyber |
| `-o file` |  | output GLB file (required) |
| `-pitch pitch` | `-18` | camera head tilt pitch angle in degrees (-90..90) |
| `-scale scale` | `1` | uniform scale multiplier (0.1..20) |
| `-seed seed` | `1` | deterministic PRNG seed for conduit drape, fastener orientation, and detail variation |
| `-style style` | `bullet` | camera style: bullet, dome, or cyber |
| `-width width` | `0.24` | camera assembly width in meters (0.05..5) |
| `-yaw yaw` |  | camera head pan yaw angle in degrees (-180..180) |

## kiln gen mesh seedcabinet

Generate procedural apothecary, botanical, and general-store seed & herb specimen cabinet GLBs.

```sh
kiln gen mesh seedcabinet [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cols columns` |  | drawer or bin columns (0 uses style default) |
| `-depth depth` |  | cabinet depth in meters (0 uses style default) |
| `-height height` |  | cabinet height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open-drawers open` | `3` | number of drawers pulled partly open |
| `-rows rows` |  | drawer rows (0 uses style default) |
| `-seed seed` | `1` | deterministic PRNG seed for drawer and prop variation |
| `-style style` | `apothecary` | cabinet style: apothecary, botanical, or generalstore |
| `-width width` |  | cabinet width in meters (0 uses style default) |

## kiln gen mesh seesaw

Generate procedural playground classic plank teeter-totter, spring-mounted rocker seesaw, and 4-seat quad park seesaw GLBs.

```sh
kiln gen mesh seesaw [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | target overall depth in meters (0 uses style default; 0.3..4.0) |
| `-height height` |  | target overall height in meters (0 uses style default; 0.4..3.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for color and detail variation |
| `-style style` | `classic` | seesaw style: classic, spring, or quad |
| `-tilt angle` | `10` | beam tilt angle in degrees (-20..20) |
| `-width width` |  | target overall width along beam axis in meters (0 uses style default; 1.0..8.0) |

## kiln gen mesh seismograph

Generate procedural vintage rotating-drum seismograph, glass-cased observatory barograph, and field geophone station GLBs.

```sh
kiln gen mesh seismograph [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall assembly depth in meters (0 = style default) |
| `-height height` |  | overall assembly height in meters (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive calibration lamp, status LEDs, or digital waveform display |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for seismogram waveform phase and detail variation |
| `-style style` | `vintage` | seismograph style: vintage, cased, or field |
| `-tremor amplitude` | `0.35` | seismic tremor amplitude (0.0..1.0) controlling stylus deflection and waveform spikes |
| `-width width` |  | overall assembly width in meters (0 = style default) |

## kiln gen mesh sentrybox

Generate procedural 3D sentry box and guard post GLBs (royal palace wooden box, military checkpoint kiosk, medieval stone bartizan turret).

```sh
kiln gen mesh sentrybox [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | footprint depth in metres (0 uses style default) |
| `-detail` | `true` | include architectural ornaments and accessories (crest, barrier post, corbel brackets) |
| `-height height` |  | overall height in metres (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate lantern, warning beacon, or iron wall torch |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle structural variation |
| `-style style` | `royal` | sentry box style: royal, military, or stone |
| `-width width` |  | footprint width in metres (0 uses style default) |

## kiln gen mesh serverrack

Generate procedural datacenter, network, retro tape mainframe, tactical, quantum AI, blade enterprise, liquid-cooled and mainframe server rack GLBs.

```sh
kiln gen mesh serverrack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cables` | `true` | include patch cables, conduits, or liquid-coolant tubes |
| `-chassis-color #RRGGBB` |  | optional #RRGGBB override for cabinet/frame steel material |
| `-depth depth` |  | cabinet depth in meters (0 uses style default) |
| `-door-open-angle angle` |  | front door opening angle in degrees \[0, 135\] |
| `-glass-color #RRGGBB` |  | optional #RRGGBB override for tinted glass door/window material |
| `-height height` |  | cabinet height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-led-a-color #RRGGBB` |  | optional #RRGGBB override for primary emissive status LEDs / coolant tubes |
| `-led-b-color #RRGGBB` |  | optional #RRGGBB override for secondary emissive status LEDs |
| `-lit` | `true` | with -style enterprise, liquid or mainframe, include emissive status and activity LED arrays |
| `-material material` | `obsidian` | with -style enterprise, liquid or mainframe, surface material preset: obsidian, titanium, cleanroom, or retro |
| `-metal-color #RRGGBB` |  | optional #RRGGBB override for brushed aluminum faceplates and hardware |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for blade layout, LEDs, and cables |
| `-segments segments` | `14` | radial segments for cylinders, reels, and cables (6..48) |
| `-style style` | `datacenter` | server rack style: datacenter, network, retro, tactical, or quantum, or enterprise, liquid or mainframe for the blade server cabinet, liquid-cooled AI supercomputer and retro tape-drive mainframe, which take -material and -lit, -units 4 to 24 blade slots and -door-open-angle 0 or 108, and default to 0.80 x 1.10 x 2.10 m with 12 slots |
| `-units count` |  | rack unit count U in \[4, 48\] (0 uses style default) |
| `-width width` |  | cabinet width in meters (0 uses style default) |

## kiln gen mesh sewer

Generate procedural modular sewer tunnel and chamber GLBs (victorian, culvert, junction, industrial, catacomb).

```sh
kiln gen mesh sewer [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-channel-width width` | `1.8` | central drainage channel width in meters (>= 0, \< 0.85\*width) |
| `-grates` | `true` | include barred iron grates, portcullis, and floor drainage grates |
| `-height height` | `3.8` | interior crown height along Y in meters (>= 1.8) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lamps` | `true` | include emissive cage lamps, fluorescent fixtures, or wall torches |
| `-length length` | `8` | tunnel or chamber length along Z in meters (>= 1.5) |
| `-light-color color` |  | emissive lamp or torch color in #RRGGBB hex (empty uses style default) |
| `-metal-color color` |  | rusted iron pipe, ladder, and grate color in #RRGGBB hex (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for masonry and prop variation |
| `-segments segments` | `20` | arch and pipe curve tessellation segments (8..64) |
| `-style style` | `victorian` | sewer style: victorian, culvert, junction, industrial, or catacomb |
| `-walkway-color color` |  | damp stone or grated walkway color in #RRGGBB hex (empty uses style default) |
| `-wall-color color` |  | brick, concrete, or stone vault color in #RRGGBB hex (empty uses style default) |
| `-water-color color` |  | murky sewer water color in #RRGGBB hex (empty uses style default) |
| `-water-level ratio` | `0.55` | effluent water fill ratio in \[0, 1\] (0 omits water) |
| `-width width` | `4.8` | interior width along X in meters (>= 1.8) |

## kiln gen mesh sewingloom

Generate procedural textile loom and sewing frame GLBs (quilt, silk, tapestry).

```sh
kiln gen mesh sewingloom [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall frame depth in meters (0 uses style default: 0.82 quilt, 1.45 silk, 0.78 tapestry) |
| `-height height` |  | overall frame height in meters (0 uses style default: 1.08 quilt, 1.22 silk, 1.95 tapestry) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-props` | `true` | include craft accessories (spools, pincushion, shears, shuttles, seat cushion, or bobbin rack) |
| `-seed seed` | `1` | deterministic PRNG seed for textile pattern and prop placement variation |
| `-style style` | `quilt` | loom or frame style: quilt, silk, or tapestry |
| `-tilt factor` | `0.35` | frame tilt or warp-angle factor in \[0, 1\] |
| `-width width` |  | overall frame width in meters (0 uses style default: 1.40 quilt, 1.15 silk, 1.38 tapestry) |

## kiln gen mesh sewingmachine

Generate procedural vintage Singer treadle, tabletop, modern electric, industrial Juki, tailor table, and serger sewing machine GLBs.

```sh
kiln gen mesh sewingmachine [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cloth` | `true` | include draped fabric swatch feeding under the presser foot |
| `-finish finish` |  | surface finish: blackgold, white, mint, industrial, or weathered (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for cloth drape and prop variation |
| `-spools spools` | `2` | number of colorful thread spools or cones (1..6) |
| `-style style` | `treadle` | sewing machine style: treadle, vintage, modern, industrial, tailor, or serger |

## kiln gen mesh sextant

Generate procedural nautical sextant, octant, cased, stand, steampunk, and modern survey sextant GLBs.

```sh
kiln gen mesh sextant [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle angle` | `25` | index arm reading angle in degrees (0..60) |
| `-finish finish` |  | material finish: brass, aged, ebony, black, or gold (default: style finish) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for micro-detail variation |
| `-shades` | `true` | include hinged colored sun-filter shades |
| `-style style` | `brass` | sextant style: brass, octant, cased, stand, steampunk, or modern |

## kiln gen mesh shield

Generate centered procedural RPG shield GLBs (heater, round, kite, tower, scifi).

```sh
kiln gen mesh shield [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-curvature depth` | `0.12` | horizontal cylindrical bow depth along +Z in \[0, 0.5\] |
| `-face-color color` | `#2b4a78` | shield face base color as sRGB #RRGGBB |
| `-grip-color color` | `#4a301e` | rear grip handle color as sRGB #RRGGBB |
| `-height height` |  | shield height in meters (0 uses style default; heater/kite 0.8, round 0.7, tower 1.2, scifi 0.9) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-rim-color color` | `#b8bec6` | shield metallic rim color as sRGB #RRGGBB |
| `-style style` | `heater` | shield style: heater, round, kite, tower, or scifi |
| `-thickness thickness` | `0.04` | shield body thickness in meters (> 0) |
| `-width width` |  | shield width in meters (0 uses style default; heater/kite 0.6, round 0.7, tower 0.65, scifi 0.75) |

## kiln gen mesh shieldgen

Generate procedural sci-fi energy shield generator GLBs (dome, pylon, portable, relay).

```sh
kiln gen mesh shieldgen [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-active` | `true` | energize emissive plasma core, emitter strips, and status beacons |
| `-armor-color color` | `#3d4650` | gunmetal armor chassis color in #RRGGBB hex |
| `-coil-color color` | `#c4783e` | copper induction coil color in #RRGGBB hex |
| `-coils coils` |  | emitter/accelerator coils count (0 uses style default; range 2..12) |
| `-core-color color` | `#24dcff` | emissive energy field core color in #RRGGBB hex |
| `-depth depth` |  | overall Z depth in meters (0 uses style default) |
| `-fins fins` |  | radiator or projector fins count (0 uses style default; range 3..8) |
| `-height height` |  | overall Y height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for gimbal angle and conduit variation |
| `-style style` | `dome` | generator style: dome, pylon, portable, or relay |
| `-width width` |  | overall X width in meters (0 uses style default) |

## kiln gen mesh ship

Generate procedural pirate galleon, caravel, freighter, patrol boat or sci-fi starfighter GLB.

```sh
kiln gen mesh ship [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-hull-color #RRGGBB` |  | hull sRGB #RRGGBB colour (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length metres` |  | overall ship length in metres (0 uses style default: 18m galleon/freighter, 12m caravel/patrol, 10m starfighter) |
| `-lit` |  | illuminate cabin lanterns, bridge windows or ion thrusters (defaults true for starfighter) |
| `-o .glb` |  | output .glb file (required) |
| `-sail-color #RRGGBB` |  | sail or wing accent sRGB #RRGGBB colour (empty uses style default) |
| `-sails` | `true` | include billowing canvas sails on masts (defaults true for galleon/caravel) |
| `-seed seed` | `1` | deterministic variation seed |
| `-style style` | `galleon` | ship style: galleon, caravel, freighter, patrol, starfighter |
| `-trim-color #RRGGBB` |  | trim, mast or thruster sRGB #RRGGBB colour (empty uses style default) |

## kiln gen mesh shipwheel

Generate procedural sailing-ship helm wheel, double warship station, brass yacht wheel, telegraph console, wall wheel, and airship helm GLBs.

```sh
kiln gen mesh shipwheel [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle angle` |  | wheel rotation angle in degrees (0..360) |
| `-binnacle` |  | include a brass compass binnacle pedestal ahead of the wheel |
| `-finish finish` |  | material finish: mahogany, oak, weathered, brass, or steampunk (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle detail variation |
| `-spokes spokes` |  | number of turned wheel spokes: 6, 8, or 10 (0 uses style default) |
| `-style style` | `galleon` | ship wheel style: galleon, double, brass, telegraph, wall, or airship |

## kiln gen mesh shogitable

Generate procedural Japanese shogi board tables (traditional floor shogiban, shogun castle lacquer set, and modern parlor club table) as GLBs.

```sh
kiln gen mesh shogitable [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.44` | overall footprint depth in meters (> 0; defaults per style when unset) |
| `-height height` | `0.28` | board playing surface height in meters (> 0; defaults per style when unset) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-pieces` | `true` | include 9x9 mid-game tapered pentagonal wooden shogi pieces on board and captured pieces on komadai stands |
| `-seed seed` | `1` | deterministic PRNG seed for subtle piece placement and prop variation |
| `-style style` | `traditional` | shogi table style: traditional, castle, club |
| `-width width` | `0.86` | overall footprint width in meters (> 0; defaults per style when unset) |

## kiln gen mesh shoji

Generate procedural Japanese shoji screen, folding byobu, yukimi-shoji, moon-window, fusuma, and torn dojo partition GLBs.

```sh
kiln gen mesh shoji [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` | `cedar` | wood and trim finish: cedar, darkwood, lacquer, bamboo, or aged |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | enable warm backlit translucent paper glow |
| `-o file` |  | output GLB file (required) |
| `-open open` | `0.25` | sliding door open fraction or folding zigzag angle factor (0..1) |
| `-panels panels` | `4` | number of screen panels (2..6) |
| `-scale scale` | `1` | uniform world scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for grain and damage variation |
| `-style style` | `sliding` | shoji style: sliding, folding, yukimi, moon, fusuma, or torn |

## kiln gen mesh shootinggallery

Generate procedural carnival midway shooting-gallery booth, Wild-West target range, and tactical indoor firing-lane GLBs.

```sh
kiln gen mesh shootinggallery [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `2.6` | overall gallery depth in meters (1.2..10.0) |
| `-height height` | `2.9` | overall gallery height in meters (1.8..6.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive marquee bulbs, lanterns, and range spotlights |
| `-o file` |  | output GLB file (required) |
| `-rifles rifles` | `2` | number of gallery rifles or shooting bench stations (0..6) |
| `-seed seed` | `1` | deterministic PRNG seed for target and prop placement |
| `-style style` | `carnival` | shooting gallery style: carnival, western, or tactical |
| `-targets targets` | `6` | number of targets per track or rail (2..16) |
| `-width width` | `3.8` | overall gallery width in meters (1.5..12.0) |

## kiln gen mesh shoppingcart

Generate procedural shopping cart, nested corral, warehouse flatbed, survivor loot cart, grocery basket, wire grocery cart, platform push cart, and double-basket trolley GLBs (classic, nested, flatbed, survivor, basket, full, grocery, platform, double).

```sh
kiln gen mesh shoppingcart [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` | `red` | plastic accent and finish color: red, blue, green, yellow, or rusted |
| `-count int` | `4` | number of interlocked carts for nested style or stacked baskets (2..5) |
| `-height metres` | `1.02` | with -style grocery, platform or double, overall cart height in metres (> 0) |
| `-items` |  | populate cart or basket with grocery or scavenged items |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length metres` | `1.05` | with -style grocery, platform or double, overall cart length in metres (> 0) |
| `-material preset` | `chrome` | with -style grocery, platform or double, material preset: chrome, galvanized, painted, or weathered |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform world scale multiplier (0.1..10.0) |
| `-seat` | `true` | with -style grocery, platform or double, include fold-down child seat flap (grocery) or rear utility/purse tray (platform, double) |
| `-seed seed` | `1` | deterministic PRNG seed for caster angles and item placement |
| `-style style` | `classic` | shopping cart style: classic, nested, flatbed, survivor, basket, or full, or grocery, platform or double for the chrome wire-mesh grocery cart, heavy-duty warehouse platform push cart and compact double-basket trolley, which take -material, -length, -width, -height and -seat and default to their own size, -material chrome, -seat and -seed 1 |
| `-width metres` | `0.6` | with -style grocery, platform or double, overall cart width in metres (> 0) |

## kiln gen mesh shotgun

Generate procedural shotgun weapon prop GLBs (pump, double, sawedoff, tactical, drum, scifi).

```sh
kiln gen mesh shotgun [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | surface finish: wood, tactical, weathered, chrome, or scifi (empty uses style default) |
| `-heatshield` |  | include perforated barrel heat-shield (auto-enabled on tactical unless explicitly false) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-saddle` |  | include side receiver shell holder (auto-enabled on tactical unless explicitly false) |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for loose shell placement and weathering |
| `-shells shells` | `4` | number of loose 12-gauge shells beside the shotgun (0..12) |
| `-style style` | `pump` | shotgun style: pump, double, sawedoff, tactical, drum, or scifi |

## kiln gen mesh showerstall

Generate procedural walk-in shower stall GLBs (modern, locker, vintage) with tiled walls, drain pan, plumbing, niche, and glass door or curtain.

```sh
kiln gen mesh showerstall [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall stall depth in meters (0 uses style default) |
| `-height height` |  | enclosure wall height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open open` | `0.25` | glass door swing or curtain pull-back open factor in \[0.0, 1.0\] |
| `-seed seed` | `1` | deterministic PRNG seed for tile and finish variation |
| `-style style` | `modern` | shower stall style: modern, locker, or vintage |
| `-width width` |  | overall stall width in meters (0 uses style default) |

## kiln gen mesh shrine

Generate procedural Shinto, wayside, waypoint, forest, and oasis shrine GLBs.

```sh
kiln gen mesh shrine [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `3.6` | overall shrine depth in meters (> 0) |
| `-glow-color color` | `#ffb84d` | emissive lantern, candle, or crystal color in #RRGGBB hex |
| `-height height` | `3.4` | overall shrine height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lantern-count count` | `2` | flanking lantern, obelisk, or brazier count (0..6) |
| `-o file` |  | output GLB file (required) |
| `-roof-color color` | `#3e464f` | roof tile, slate, copper, or moss color in #RRGGBB hex |
| `-seed seed` | `1` | deterministic PRNG seed for subtle organic variation |
| `-segments segments` | `16` | radial cylinder and lathe segments (6..64) |
| `-steps steps` | `3` | foundation or pathway steps count (0..8) |
| `-stone-color color` | `#9a968e` | carved stone or sandstone color in #RRGGBB hex |
| `-style style` | `shinto` | shrine style: shinto, wayside, waypoint, forest, or oasis |
| `-width width` | `3.2` | overall shrine width in meters (> 0) |
| `-wood-color color` | `#b83224` | timber, ironwork, or gilded trim color in #RRGGBB hex |

## kiln gen mesh siegetower

Generate procedural medieval siege tower GLBs (belfry, ironclad, helepolis).

```sh
kiln gen mesh siegetower [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-banners` | `true` | include flanking war banners on the parapet |
| `-depth depth` | `5.4` | base chassis depth in meters \[2.8, 16.0\] |
| `-drawbridge degrees` | `32` | front drawbridge drop degrees \[0, 95\] (0=raised, 90=horizontal) |
| `-floors floors` | `3` | number of interior assault floors \[2, 6\] |
| `-height height` | `11.5` | overall tower height in meters \[5.0, 28.0\] |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-rawhide` | `true` | include wet rawhide fire-shield or defensive side plating |
| `-seed seed` | `1` | deterministic PRNG seed for plank, rivet, and banner variation |
| `-style style` | `belfry` | siege tower style: belfry, ironclad, or helepolis |
| `-wheels side` | `2` | wheels per side: 2 or 3 (4 or 6 wheels total) |
| `-width width` | `4.8` | base chassis width in meters \[2.4, 14.0\] |

## kiln gen mesh sign

Generate signs: road, tavern, neon, banner, notice-board, kiosk and milestone signs that show text and an icon, or a waypost, billboard and blank signs with panels to texture.

```sh
kiln gen mesh sign [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bg-color #rrggbb` |  | display background sRGB #rrggbb color (default per sign type); for the types that show text |
| `-boards boards` | `3` | number of directional arrow boards for waypost (1..6); for the blank types |
| `-depth-layer layer` |  | write the sign\_display material's glTF extras.depthLayer, the coplanar draw layer (-16 to 16) NSGo Game draws the display face on over the board's 0, beside its few-millimetre lift (0 writes none); for the types that show text |
| `-emissive strength` |  | emissive strength for the sign display face (neon-sign and holo-kiosk default to 2.0 when unset); for the types that show text |
| `-engine engine` |  | also write the sign for an engine: nsgo writes \<stem>.scene.yaml beside -o, an NSGo Game prefab drawing the .glb with a blank display face and the -text as a label3d child on each face, centred on the box the text would be baked in, its size fitted to that box, and in -fg-color through the object's selfModulate, so a game can change or translate it; for the types that show text |
| `-fg-color #rrggbb` |  | display foreground/text sRGB #rrggbb color (default per sign type); for the types that show text |
| `-font file` |  | with -engine nsgo, the .ttf, .otf, or SDF .json or .fnt font file inside the NSGo Game project that the label3d draws in (default Go Regular); for the types that show text |
| `-height height` |  | height in metres (0 uses the type's default): of the display face, or of the whole sign for the blank types |
| `-icon icon` | `none` | emblem icon: none, arrow-left, arrow-right, arrow-up, skull, sword, shield, potion, star, or hazard; for the types that show text |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-panel-color color` | `#c4a47c` | sign panel base color in #RRGGBB hex; for the blank types |
| `-post-color color` | `#5a422e` | post/frame base color in #RRGGBB hex; for the blank types |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-text text` |  | display text rendered onto the sign face (with -engine nsgo, drawn over it as a label3d); for the types that show text |
| `-type type` | `road-sign` | sign type: showing -text and -icon road-sign, tavern-sign, neon-sign, war-banner, notice-board, holo-kiosk, milestone; with blank panels, their UVs \[0, 1\], waypost, billboard, blank-road-sign, blank-tavern-sign, blank-notice-board |
| `-width width` |  | sign display width in meters (0 uses sign-type default); for the types that show text |
| `-wind-colors` |  | with -type war-banner, write its cloth's wind weights into COLOR\_0 (R=sway, 0 at the rod to 1 at the hem, G=edge flutter, B=phase, A=1), which viewers multiply into the base color; for the types that show text |

## kiln gen mesh signalsbox

Generate procedural railway signal box and interlocking tower GLBs (victorian, industrial, alpine).

```sh
kiln gen mesh signalsbox [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` | `3.8` | main cabin footprint depth along Z in metres (> 0) |
| `-height metres` | `6.2` | operating floor eave height in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | enable glowing warm interior cabin windows |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for lever positions and trim variation |
| `-style style` | `victorian` | signal box style: victorian, industrial, or alpine |
| `-width metres` | `5.6` | main cabin footprint width along X in metres (> 0) |

## kiln gen mesh silo

Generate procedural farm grain silo, concrete elevator, hopper bin, chemical tank, and missile silo GLBs (grain, concrete, hopper, chemical, missile, weathered).

```sh
kiln gen mesh silo [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-auger` | `true` | include external grain auger, discharge chute, or pipe manifold |
| `-finish finish` |  | wall surface finish: galvanized, concrete, rusted, white, or industrial (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-ladder` | `true` | include caged side access ladder, stairs, and roof rails |
| `-o file` |  | output GLB file (required) |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for weathering and structural detail variation |
| `-style style` | `grain` | silo style: grain, concrete, hopper, chemical, missile, or weathered |
| `-towers towers` | `1` | number of linked silo towers (1..3; concrete defaults to 2 unless set) |

## kiln gen mesh silobunker

Generate procedural missile silo and underground bunker hatch GLBs (icbm, pillbox, orbital).

```sh
kiln gen mesh silobunker [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall apron depth in meters (0 uses style default; 6.0..80.0) |
| `-height height` |  | superstructure height in meters (0 uses style default; 2.0..24.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive perimeter warning strobe lights and interior shaft illumination |
| `-material preset` | `concrete` | material preset: concrete, weathered, olive, arctic, or titanium |
| `-o file` |  | output GLB file (required) |
| `-open fraction` | `0.35` | blast door opening fraction in \[0.0, 1.0\] (0 = sealed, 1 = fully open) |
| `-seed seed` | `1` | deterministic PRNG seed for conduit, bollard, and hardware variation |
| `-style style` | `icbm` | silo bunker style: icbm, pillbox, or orbital |
| `-width width` |  | overall apron width in meters (0 uses style default; 6.0..60.0) |

## kiln gen mesh skateboard

Generate procedural skateboard, longboard, retro cruiser, electric mountainboard, and hoverboard GLBs.

```sh
kiln gen mesh skateboard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | bushing, stripe, motor, or neon trim color in #RRGGBB hex (empty uses style default) |
| `-deck-color color` |  | deck underside/body color in #RRGGBB hex (empty uses style default) |
| `-grip-color color` |  | griptape or footpad color in #RRGGBB hex (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-kick-angle angle` |  | kicktail angle in degrees (0..45; 0 uses style default) |
| `-length length` |  | deck length in meters (0.30..2.50; 0 uses style default) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for hardware detail variation |
| `-segments segments` | `20` | radial and curve tessellation segments (8..64) |
| `-style style` | `street` | board style: street, longboard, retro, electric, or hoverboard |
| `-thickness thickness` |  | deck thickness in meters (0.005..0.08; 0 uses style default) |
| `-truck-color color` |  | truck, hardware, or thruster housing color in #RRGGBB hex (empty uses style default) |
| `-truck-height height` |  | truck or thruster height in meters (0.02..0.20; 0 uses style default) |
| `-wheel-color color` |  | wheel urethane, tire, or repulsor glow color in #RRGGBB hex (empty uses style default) |
| `-wheel-radius radius` |  | wheel radius in meters (0.012..0.15; 0 uses style default) |
| `-width width` |  | deck width in meters (0.10..0.60; 0 uses style default) |

## kiln gen mesh skatebowl

Generate procedural skatepark vert half-pipe, poured concrete bowl, and street funbox GLBs.

```sh
kiln gen mesh skatebowl [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-board` | `true` | include a detailed skateboard resting on the deck or flat bottom |
| `-depth depth` | `10` | obstacle longitudinal depth in meters (3 to 30) |
| `-height height` | `2.4` | ramp lip or structure height in meters (0.6 to 6) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for board placement and accent variation |
| `-style style` | `halfpipe` | skatepark obstacle style: halfpipe, concrete, or funbox |
| `-width width` | `6` | obstacle lateral width in meters (2 to 24) |

## kiln gen mesh skatepark

Generate procedural modular skatepark obstacle GLBs (quarterpipe, funbox, plaza).

```sh
kiln gen mesh skatepark [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `3.2` | overall obstacle depth along Z in meters (> 0) |
| `-height height` | `1.2` | overall obstacle height along Y in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-rails` | `true` | include galvanized steel grind rails and safety guardrails |
| `-seed seed` | `1` | deterministic PRNG seed for subtle structural variation |
| `-segments segments` | `16` | curve smoothness segments for transitions and round steel pipes (6..48) |
| `-style style` | `quarterpipe` | skatepark obstacle style: quarterpipe, funbox, or plaza |
| `-width width` | `3.6` | overall obstacle width along X in meters (> 0) |

## kiln gen mesh skee

Generate procedural arcade skee-ball alley cabinet GLBs (classic, neon, vintage, double, compact, carnival).

```sh
kiln gen mesh skee [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-balls balls` | `5` | number of skee-balls in return chute and ramp (0..9) |
| `-cage` | `true` | include protective target wire or acrylic cage |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | lane length in meters (0 uses style default, or in \[1.5, 6.0\]) |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform mesh scale factor in \[0.05, 20\] |
| `-seed seed` | `1` | deterministic PRNG seed for ball placement and score display |
| `-style style` | `classic` | skee-ball style: classic, neon, vintage, double, compact, or carnival |
| `-theme theme` |  | material palette theme: boardwalk, neon, vintage, or carnival (empty uses style default) |
| `-tickets` | `true` | include front ticket dispenser and coin box |

## kiln gen mesh ski

Generate procedural alpine skis, vintage wooden skis, chairlift carrier, ski rack, slalom gate, and jump ramp GLBs.

```sh
kiln gen mesh ski [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-pairs pairs` | `3` | number of ski pairs in rack style (1..5) |
| `-poles` | `true` | include ski poles, twin slalom gate poles, or jump guide flags |
| `-scale scale` | `1` | uniform scale multiplier (0.1..10.0) |
| `-seats seats` | `4` | number of seats in chairlift style (2..4) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle prop variation |
| `-style style` | `alpine` | ski prop style: alpine, vintage, chairlift, rack, slalom, or jumpramp |
| `-theme theme` | `alpine` | color theme: racing, alpine, vintage, or neon |

## kiln gen mesh skidsteer

Generate procedural compact jobsite skid-steer bucket loader, tracked pallet-fork loader, and hydraulic breaker skid-steer GLBs.

```sh
kiln gen mesh skidsteer [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `3.2` | overall nominal depth in meters (> 0) |
| `-height height` | `2.05` | overall nominal cab height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lift factor` |  | loader arm elevation factor in \[0, 1\] |
| `-lit` | `true` | illuminate front/rear LED work lamps and amber roof beacon |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for tread, bolt, and detail variation |
| `-style style` | `bucket` | skid-steer style: bucket, tracked, or breaker |
| `-width width` | `1.75` | overall nominal width in meters (> 0) |

## kiln gen mesh skirack

Generate procedural alpine ski and snowboard rack GLBs (lodge chalet, resort steel corral, vintage backcountry).

```sh
kiln gen mesh skirack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall rack depth in meters (0 uses style default) |
| `-fill fraction` | `0.8` | rack slot occupancy fraction of skis, snowboards, and poles (0.0..1.0) |
| `-height height` |  | overall rack height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for equipment layout, colors, and lean angles |
| `-style style` | `lodge` | ski rack style: lodge, resort, or vintage |
| `-width width` |  | overall rack width in meters (0 uses style default) |

## kiln gen mesh skullthrone

Generate procedural dark-fantasy skull and boss-room throne GLBs (bone, warlord, lich).

```sh
kiln gen mesh skullthrone [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-braziers` | `true` | include flanking soul-fire braziers or frost-flame sconces |
| `-dais` | `true` | include stepped stone/obsidian dais base underneath the throne |
| `-depth metres` | `2.4` | overall throne depth in metres (0.8..12.0) |
| `-height metres` | `3.4` | overall throne height in metres (1.2..14.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive glow on flames, runes and skull eyes |
| `-o .glb` |  | output .glb file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for skull, blade and crystal variation |
| `-style style` | `bone` | throne style: bone, warlord, or lich |
| `-width metres` | `2.6` | overall throne width in metres (0.8..12.0) |

## kiln gen mesh sled

Generate procedural winter snow sled GLBs (flyer, toboggan, skeleton, snowracer, pulk).

```sh
kiln gen mesh sled [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` | `#b82924` | painted knees, cushion, bumpers, or cargo color in #RRGGBB hex |
| `-cargo` | `true` | include pull rope, cushion, saddle bumpers, brake, or strapped expedition cargo |
| `-curl-radius radius` | `0.12` | front runner or nose curl radius in meters (> 0) |
| `-height height` | `0.24` | overall sled height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `1.35` | overall sled length in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-rope-color color` | `#b89c6f` | hemp pull rope, straps, and grip color in #RRGGBB hex |
| `-seed seed` | `1` | deterministic PRNG seed for subtle organic and cargo variation |
| `-segments segments` | `16` | curve and tube subdivision segments (6..48) |
| `-slats slats` | `5` | deck or planking slats count (3..12) |
| `-steel-color color` | `#c8cfd6` | steel runners, frame, and hardware color in #RRGGBB hex |
| `-style style` | `flyer` | sled style: flyer, toboggan, skeleton, snowracer, or pulk |
| `-width width` | `0.54` | overall sled width in meters (> 0) |
| `-wood-color color` | `#c68b4a` | varnished wood slats, deck, or hull color in #RRGGBB hex |

## kiln gen mesh sleepingbag

Generate procedural survival sleeping bag and bedroll GLBs (mummy, rectangular, rolled, cot, frontier, shelter).

```sh
kiln gen mesh sleepingbag [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | outer shell color: orange, olive, blue, red, tan, or plaid (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open fraction` | `1` | open fraction, 0 or 1: fold back top flap revealing inner lining |
| `-pad` | `true` | include foam sleeping pad or tarp beneath |
| `-pillow` | `true` | include camp pillow or frontier pillow log |
| `-scale scale` | `1` | uniform mesh scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for baffle and fold variation |
| `-style style` | `mummy` | sleeping bag style: mummy, rectangular, rolled, cot, frontier, or shelter |

## kiln gen mesh sleigh

Generate procedural winter sleigh GLBs (holiday, troika, dogsled, bobsled, icequeen).

```sh
kiln gen mesh sleigh [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` |  | body lacquer/wood/fiberglass/crystal color in #RRGGBB hex (empty uses style default) |
| `-cargo` | `true` | include rear cargo bay items (gift sack & boxes, trunk, supply bag, gear, or crystal chest) |
| `-height height` |  | overall sleigh height in meters (0 uses style default, otherwise 0.45..2.4) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lanterns` | `true` | include twin carriage lanterns, trail lamps, marker lights, or frost lanterns |
| `-length length` |  | overall sleigh length in meters (0 uses style default, otherwise 1.2..6.0) |
| `-light-color color` |  | lantern glow and rune emissive color in #RRGGBB hex (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-runner-color color` |  | runner blade and stanchion color in #RRGGBB hex (empty uses style default) |
| `-runner-curl curl` | `1` | front runner upturn and scroll curl factor (0.0..1.5) |
| `-seat-color color` |  | velvet/fur/canvas/foam seat color in #RRGGBB hex (empty uses style default) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle variation |
| `-segments segments` | `20` | curve and radial tessellation segments (8..48) |
| `-style style` | `holiday` | sleigh style: holiday, troika, dogsled, bobsled, or icequeen |
| `-trim-color color` |  | gold/brass/lashing/silver trim color in #RRGGBB hex (empty uses style default) |
| `-width width` |  | overall sleigh width in meters (0 uses style default, otherwise 0.5..2.6) |

## kiln gen mesh slideset

Generate procedural playground and poolside slide GLBs (classic, spiral, water).

```sh
kiln gen mesh slideset [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `3.8` | overall slide footprint depth in meters (> 0) |
| `-height height` | `2.6` | overall slide height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for color and structural variation |
| `-steps steps` | `7` | number of ladder or stair steps (3..20) |
| `-style style` | `classic` | slide style: classic, spiral, or water |
| `-waves waves` | `2` | chute wave undulations or spiral coil waves (1..8) |
| `-width width` | `1.6` | overall slide footprint width in meters (> 0) |

## kiln gen mesh slotmachine

Generate procedural casino slot machine and pachinko arcade GLBs (vegas, modern, antique, pachinko, cyberpunk).

```sh
kiln gen mesh slotmachine [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cabinet-color color` |  | cabinet body color in #RRGGBB hex (default per style) |
| `-chrome-color color` |  | chrome, brass, or metal trim color in #RRGGBB hex (default per style) |
| `-depth depth` | `0.56` | cabinet depth in meters (> 0) |
| `-height height` | `1.72` | overall height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lever-angle angle` | `22` | side pull-lever or launch knob angle in degrees (-15..75) |
| `-neon-a color` |  | primary emissive marquee/trim color in #RRGGBB hex (default per style) |
| `-neon-b color` |  | secondary emissive button/accent color in #RRGGBB hex (default per style) |
| `-o file` |  | output GLB file (required) |
| `-reel-color color` |  | reel drum or playfield color in #RRGGBB hex (default per style) |
| `-reels reels` | `3` | number of spinning symbol reels (1..5) |
| `-seed seed` | `1` | deterministic PRNG seed for reel phase and detail variation |
| `-segments segments` | `20` | radial segments for curved parts (8..64) |
| `-stool` |  | include a padded swivel casino stool in front of the cabinet |
| `-style style` | `vegas` | slot machine style: vegas, modern, antique, pachinko, or cyberpunk |
| `-width width` | `0.62` | cabinet width in meters (> 0) |

## kiln gen mesh smith

Generate procedural blacksmith smithy workshop GLBs (medieval, dwarven, japanese, frontier, arcane).

```sh
kiln gen mesh smith [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chimney-height height` | `5.4` | forge chimney height in meters (> 0) |
| `-glow-color color` |  | emissive coals, magma, or arcane rune color in #RRGGBB hex (style default if empty) |
| `-height height` | `3` | wall eave height in meters (> 0) |
| `-iron-color color` |  | forged iron or bronze hardware color in #RRGGBB hex (style default if empty) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `6.4` | workshop length along X in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-porch` | `true` | include front forging porch, veranda, or hitching yard |
| `-roof-color color` |  | slate, shingle, or tile roof color in #RRGGBB hex (style default if empty) |
| `-roof-pitch angle` | `32` | roof slope angle in degrees (5..65) |
| `-seed seed` | `1` | deterministic PRNG seed for coals, crystals, and prop placement |
| `-segments segments` | `16` | radial segments for barrels, wheels, stumps, and rings (8..64) |
| `-stone-color color` |  | stone, basalt, brick, or clay hearth color in #RRGGBB hex (style default if empty) |
| `-style style` | `medieval` | smithy style: medieval, dwarven, japanese, frontier, or arcane |
| `-width width` | `4.6` | workshop width along Z in meters (> 0) |
| `-wood-color color` |  | timber framing, planks, and stump color in #RRGGBB hex (style default if empty) |

## kiln gen mesh smokehouse

Generate procedural 3D smokehouse and BBQ barrel smoker GLBs (timber, stone, barrel).

```sh
kiln gen mesh smokehouse [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall footprint depth in meters (0 uses style default) |
| `-height height` |  | overall structure height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing firebox embers |
| `-o file` |  | output GLB file (required) |
| `-open open` | `0.25` | door or lid open fraction (0.0 closed to 1.0 wide open) |
| `-seed seed` | `1` | deterministic PRNG seed for wood, stone, and meat placement variation |
| `-style style` | `timber` | smokehouse style: timber, stone, or barrel |
| `-width width` |  | overall footprint width in meters (0 uses style default) |

## kiln gen mesh snipernest

Generate procedural tactical sniper hide and overwatch nest GLBs (urban, forest, desert).

```sh
kiln gen mesh snipernest [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-camo-net` | `true` | include draped camouflage netting canopy and support poles |
| `-depth depth` |  | overall nest depth in meters (0 uses style default; 1.4..12.0) |
| `-height height` |  | overall nest height in meters (0 uses style default; 0.8..10.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material preset` |  | material preset: urban, woodland, arid, winter, or night (default: style preset) |
| `-o file` |  | output GLB file (required) |
| `-props` | `true` | include shooting mat, tripod spotting scope, ammo box, and radio pack props |
| `-seed seed` | `1` | deterministic PRNG seed for cover and prop variation |
| `-style style` | `urban` | sniper nest style: urban, forest, or desert |
| `-width width` |  | overall nest width in meters (0 uses style default; 1.2..10.0) |

## kiln gen mesh snowboard

Generate procedural alpine snowboard, bindings, lodge rack, grind rail, and winter boots GLBs (freestyle, powder, alpine, rack, rail, boots).

```sh
kiln gen mesh snowboard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bindings` | `true` | include highback strap bindings (or plate bindings for alpine) |
| `-boards boards` | `4` | number of upright boards for the rack style (2..6) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier in \[0.1, 10.0\] |
| `-seed seed` | `1` | deterministic PRNG seed for rack colorway and prop placement variation |
| `-stance stance` | `duck` | binding stance: regular, goofy, or duck |
| `-style style` | `freestyle` | snowboard style: freestyle, powder, alpine, rack, rail, or boots |
| `-theme theme` | `alpine` | colorway theme: alpine, neon, wood, stealth, or retro |

## kiln gen mesh snowcat

Generate procedural tracked snowcat GLBs (groomer, polar, quadtrack).

```sh
kiln gen mesh snowcat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blade` | `true` | include front hydraulic snow-grooming plow blade |
| `-depth depth` | `5.2` | chassis depth (length) in meters \[3.0, 12.0\] |
| `-height height` | `2.9` | overall vehicle height in meters \[1.8, 6.0\] |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | emit glow on cab roof floodlights, headlights, and amber beacons |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for cargo and detail variation |
| `-style style` | `groomer` | snowcat style: groomer, polar, or quadtrack |
| `-width width` | `3.8` | overall track-to-track width in meters \[2.0, 8.0\] |

## kiln gen mesh snowmobile

Generate procedural snowmobile and polar hover-sled GLBs (sport, rescue, military, vintage, scifi).

```sh
kiln gen mesh snowmobile [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-glass-color color` |  | tinted windscreen color in #RRGGBB hex (default from style) |
| `-height height` | `1.22` | overall vehicle height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `2.85` | overall vehicle length in meters (> 0) |
| `-light-color color` |  | emissive headlight, taillight, beacon, and vent color in #RRGGBB hex (default from style) |
| `-o file` |  | output GLB file (required) |
| `-paint-color color` |  | nose cowl and body panel color in #RRGGBB hex (default from style) |
| `-seat-color color` |  | contoured saddle seat color in #RRGGBB hex (default from style) |
| `-seed seed` | `1` | deterministic PRNG seed for micro-detail variation |
| `-segments segments` | `16` | curve and cylinder tessellation segments (8..48) |
| `-ski-length length` | `1.05` | front steering ski length in meters (> 0) |
| `-steer-angle angle` |  | front ski and handlebar steering angle in degrees (-35..35) |
| `-style style` | `sport` | snowmobile style: sport, rescue, military, vintage, or scifi |
| `-track-color color` |  | rubber drive track, ski, and grip color in #RRGGBB hex (default from style) |
| `-track-length length` | `1.65` | rear caterpillar drive track length in meters (> 0) |
| `-tunnel-color color` |  | aluminum tunnel, suspension strut, and hardware color in #RRGGBB hex (default from style) |
| `-width width` | `1.18` | overall ski-stance width in meters (> 0) |

## kiln gen mesh snowplow

Generate procedural winter snowplow and snow-clearing vehicle GLBs (highway, snowcat, blower, pickup, arctic).

```sh
kiln gen mesh snowplow [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blade-angle angle` | `15` | blade yaw or chute angle in degrees (-45..45) |
| `-blade-color color` |  | snowplow blade or auger color in #RRGGBB hex (empty = style default) |
| `-blade-lift lift` |  | front blade lift height in meters (0..1.2) |
| `-blade-width width` |  | front plow blade or auger width in meters (0 = style default) |
| `-glass-color color` |  | tinted cab glass color in #RRGGBB hex (empty = style default) |
| `-height height` |  | overall vehicle height in meters (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall vehicle length in meters (0 = style default) |
| `-light-color color` |  | emissive strobe and headlight color in #RRGGBB hex (empty = style default) |
| `-o file` |  | output GLB file (required) |
| `-paint-color color` |  | painted cab and hopper color in #RRGGBB hex (empty = style default) |
| `-seed seed` | `1` | deterministic PRNG seed for hardware detail variation |
| `-segments segments` | `18` | radial segments for wheels, rollers, and beacons (8..48) |
| `-steel-color color` |  | chassis and hydraulic steel color in #RRGGBB hex (empty = style default) |
| `-style style` | `highway` | vehicle style: highway, snowcat, blower, pickup, or arctic |
| `-tire-color color` |  | tires and grouser tracks color in #RRGGBB hex (empty = style default) |
| `-width width` |  | overall vehicle width in meters (0 = style default) |

## kiln gen mesh soccer

Generate procedural soccer goal, net, corner flags, dugout shelter, and ball prop GLBs (regulation, futsal, street, training, dugout, beach).

```sh
kiln gen mesh soccer [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-balls balls` | `1` | number of paneled soccer balls placed around the goal (0..12) |
| `-cones` |  | include agility training cones (enabled by default for training style) |
| `-depth depth` |  | rear stanchion and net depth in meters (0 uses style default) |
| `-flags` |  | include corner flags (enabled by default for dugout style) |
| `-goal-height height` |  | goal crossbar height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-net` | `true` | include braided net or cage mesh geometry |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for ball, cone, and net variation |
| `-style style` | `regulation` | soccer prop style: regulation, futsal, street, training, dugout, or beach |
| `-width width` |  | goal mouth width in meters (0 uses style default) |

## kiln gen mesh sofa

Generate procedural modern, chesterfield, sectional, loveseat, and daybed sofa GLBs.

```sh
kiln gen mesh sofa [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.9` | overall sofa depth in meters (0.6..2.5) |
| `-fabric-color color` |  | upholstery base color in #RRGGBB hex (empty uses style default) |
| `-height height` | `0.85` | overall sofa height in meters (0.55..1.4) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-leg-color color` |  | leg/trim base color in #RRGGBB hex (empty uses style default) |
| `-length length` | `2.1` | overall sofa length in meters (1.0..5.0) |
| `-o file` |  | output GLB file (required) |
| `-pillow-color color` |  | throw pillow accent color in #RRGGBB hex (empty uses style default) |
| `-pillows pillows` | `2` | number of angled accent throw pillows (0..4) |
| `-seats seats` | `3` | number of cushion seats divisions (2..4) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle cushion and pillow angle variation |
| `-style style` | `modern` | sofa style: modern, chesterfield, sectional, loveseat, or daybed |

## kiln gen mesh solararray

Generate procedural ground-mount tracking solar farm, deployable orbital gold-foil wing, off-grid camp, base-building panel row, sun tracker, rooftop rack, portable charger, spacecraft wing, outpost pod, station dual wing, and hex-petal heliostat solar array GLBs.

```sh
kiln gen mesh solararray [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base-color color` |  | with -style panel-row, tracker, rooftop, portable or wing, concrete/steel/hull base color in #RRGGBB hex (empty uses style default) |
| `-cell-color color` |  | with -style panel-row, tracker, rooftop, portable or wing, photovoltaic silicon cell color in #RRGGBB hex (empty uses style default) |
| `-deploy ratio` | `1` | with -style outpost, dual-wing or hex-petal, wing deployment ratio in \[0, 1\] (0=stowed, 1=deployed) |
| `-depth depth` | `2.6` | overall array depth in meters (0.4..25.0) |
| `-frame-color color` |  | with -style panel-row, tracker, rooftop, portable or wing, aluminum/frame rail color in #RRGGBB hex (empty uses style default) |
| `-height height` | `2.8` | overall installation height in meters (0.3..15.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate inverter charge-status and telemetry LEDs |
| `-material preset` |  | material preset: monocrystalline, polycrystalline, orbital-gold, or tactical-matte (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-panels modules` |  | with -style panel-row, tracker, rooftop, portable or wing, number of side-by-side panel modules (1..6); with -style outpost, dual-wing or hex-petal, photovoltaic panels per wing or petals for hex-petal (2..8); style default when omitted |
| `-seed seed` | `1` | deterministic PRNG seed for cell variation and cable routing |
| `-style style` | `ground` | solar array style: ground, orbital, or camp; panel-row, tracker, rooftop, portable or wing for the base-building panel row, sun-tracking pedestal, rooftop rack, portable camp charger and spacecraft solar wing, which take -panels 1 to 6, -tilt 0 to 75, -yaw and the color flags and default to 3 panels at 30 degrees; or outpost, dual-wing or hex-petal for the deployable outpost power pod, space-station dual wing and hex-petal heliostat, which take -panels 2 to 8, -tilt -60 to 60 and -deploy and default to 3.6 x 2.2 x 2.8 m at 28 degrees |
| `-tilt tilt` | `32` | panel elevation tilt angle in degrees (-85..85) |
| `-width width` | `4.8` | overall array width in meters (0.6..40.0) |
| `-yaw rotation` |  | with -style panel-row, tracker, rooftop, portable or wing, azimuth rotation in degrees for the tracker (-180..180) |

## kiln gen mesh solarheater

Generate procedural rooftop solar water heater and thermal collector GLBs (tubes, flatplate, trough).

```sh
kiln gen mesh solarheater [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall footprint depth along Z in meters (0 = style default; 0.8..8.0) |
| `-height height` |  | overall peak height along Y in meters (0 = style default; 0.8..6.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material preset` | `galvanized` | surface preset: galvanized, white, stainless, weathered, or industrial |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for valve, bolt, and plumbing variation |
| `-style style` | `tubes` | solar heater style: tubes, flatplate, or trough |
| `-tilt tilt` | `35` | collector tilt angle in degrees (10.0..65.0) |
| `-tubes tube` | `18` | evacuated glass tube or riser count (6..36) |
| `-width width` |  | overall collector width along X in meters (0 = style default; 0.8..12.0) |

## kiln gen mesh solartower

Generate procedural concentrated solar power tower, heliostat field, colony solar mast, parabolic trough, sun-beacon, and ruined solar spire GLBs.

```sh
kiln gen mesh solartower [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` | `concrete` | architectural surface finish: concrete, steel, mars, rusted, or scifi |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive superheated thermal receiver crown |
| `-mirrors panels` | `12` | number of heliostat mirror panels (4..16) |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for panel and damage variation |
| `-style style` | `csp` | solar tower style: csp, heliostat, colony, parabolic, beacon, or ruined |

## kiln gen mesh sonarstation

Generate procedural submarine hydrophone sonar console, bathymetry cartography desk, and abyssal sensor station GLBs.

```sh
kiln gen mesh sonarstation [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall station depth in meters (0 uses style default) |
| `-headphones` | `true` | include acoustic headphones hung on a side hook with coiled cord |
| `-height height` |  | overall station height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive waterfall spectrogram, bearing dial, and frequency indicators |
| `-material preset` | `naval` | material preset: naval, vintage, titanium, or weathered |
| `-o file` |  | output GLB file (required) |
| `-recorder mode` | `auto` | secondary display mode: auto, stripchart, or monitors |
| `-seed seed` | `1` | deterministic PRNG seed for spectrogram traces, bearing angle, and switch positions |
| `-style style` | `submarine` | station style: submarine, bathymetry, or abyssal |
| `-width width` |  | overall station width in meters (0 uses style default) |

## kiln gen mesh spacepod

Generate procedural sci-fi escape pod, orbital drop pod, and re-entry capsule GLBs (escape, droppod, capsule).

```sh
kiln gen mesh spacepod [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `2.4` | pod hull depth in meters (0.8..12.0) |
| `-hatch-open opening` |  | hatch or blast-door opening fraction (0..1) |
| `-height height` | `3.4` | pod overall height in meters (1.2..16.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for hull panel and tile variation |
| `-segments segments` | `24` | radial hull segments (8..64) |
| `-style style` | `escape` | space pod style: escape, droppod, or capsule |
| `-thrusters clusters` | `4` | number of retro-thruster pods or RCS clusters (0..8) |
| `-width width` | `2.4` | pod hull width in meters (0.8..12.0) |

## kiln gen mesh spaceport

Generate procedural sci-fi spaceport landmark GLBs (terminal, frontier, military, orbital, lunar).

```sh
kiln gen mesh spaceport [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-beacons` | `true` | include emissive approach chevrons, floodlights, holo guide rings, and warning beacons |
| `-blast-shields` | `true` | include blast deflectors, pit baffles, trenches, bumper shields, or regolith berms |
| `-concrete-color color` |  | landing pad concrete/regolith color in #RRGGBB hex (empty uses style default) |
| `-glow-color color` |  | emissive beacon and approach light color in #RRGGBB hex (empty uses style default) |
| `-hull-color color` |  | terminal/hull plating color in #RRGGBB hex (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-pad-height height` | `1.2` | landing pad elevation height in meters (> 0) |
| `-radius radius` | `12` | landing pad or docking bay radius in meters (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for prop and hardware variation |
| `-segments segments` | `24` | radial segments for cylindrical and dome geometry (8..64) |
| `-style style` | `terminal` | spaceport style: terminal, frontier, military, orbital, or lunar |
| `-tower-height height` | `14` | control spire, gantry, or comms tower height in meters (> 0) |
| `-trim-color color` |  | blast deflector and steel truss color in #RRGGBB hex (empty uses style default) |

## kiln gen mesh spaceprobe

Generate procedural deep-space satellite and planetary reconnaissance probe GLBs (voyager, orbiter, recon).

```sh
kiln gen mesh spaceprobe [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-diameter diameter` |  | primary dish or spherical hull diameter in meters (0 uses style default) |
| `-height height` |  | overall spacecraft height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing telemetry beacons, optical sensor rings, and propulsion accents |
| `-material material` | `nasa` | surface material preset: nasa, stealth, scientific, or weathered |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for MLI foil facets and micro-details |
| `-span span` |  | overall wing or boom span in meters (0 uses style default) |
| `-style style` | `voyager` | space probe style: voyager, orbiter, or recon |

## kiln gen mesh spacesuit

Generate procedural EVA spacesuit display stand, airlock suit locker, and heavy planetary exosuit GLBs (eva, locker, heavy).

```sh
kiln gen mesh spacesuit [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent accent` | `orange` | mission stripe accent palette: orange, blue, red, or gold |
| `-depth depth` | `1` | base or locker bay depth in meters (0.5..4.0) |
| `-height height` | `2.1` | overall rig height in meters (1.2..4.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for hose routing and locker detail |
| `-segments segments` | `20` | radial subdivision segments (8..48) |
| `-style style` | `eva` | spacesuit style: eva, locker, or heavy |
| `-visor-open fraction` |  | sun visor raise fraction in \[0, 1\]: 1 raises the gold EVA visor shield fully |
| `-width width` | `1.2` | base or locker bay width in meters (0.6..4.0) |

## kiln gen mesh speakerstack

Generate procedural guitar amp full-stack, concert PA line-array, reggae sound system, studio monitor, stage wedge, and boombox GLBs.

```sh
kiln gen mesh speakerstack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cabs cabinets` | `2` | number of stacked speaker cabinets or units (1..4) |
| `-color color` | `black` | cabinet finish color: black, tweed, red, wood, or chrome |
| `-grille` | `true` | include protective mesh grilles (false exposes woofer cones) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing power, status, and clip LEDs |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform world scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for cable routing and subtle prop variation |
| `-style style` | `guitar` | speaker stack style: guitar, festival, reggae, studio, wedge, or boombox |

## kiln gen mesh spear

Generate grip-centered procedural polearm GLBs (spear, lance, trident, glaive, scifi).

```sh
kiln gen mesh spear [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blade-color color` | `#c8d0d8` | blade and metal/emissive color in #RRGGBB hex |
| `-grip-color color` | `#3a2618` | grip wrap color in #RRGGBB hex |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `2.1` | total weapon length in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle weapon variation |
| `-shaft-color color` | `#6e4b30` | shaft color in #RRGGBB hex |
| `-style style` | `spear` | polearm style: spear, lance, trident, glaive, or scifi |

## kiln gen mesh speedboat

Generate procedural speedboat GLBs (runabout, racer, patrol).

```sh
kiln gen mesh speedboat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall hull depth length in meters (0 = style default, or 3.0..16.0) |
| `-engines count` |  | transom outboard/stern drive count (0 = style default, or 1..3) |
| `-height height` |  | overall speedboat height in meters (0 = style default, or 0.9..4.5) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing bow navigation lights, helm gauges, and patrol strobe |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for hardware and instrument variation |
| `-style style` | `runabout` | speedboat style: runabout, racer, or patrol |
| `-width width` |  | hull beam width in meters (0 = style default, or 1.2..5.0) |

## kiln gen mesh spellbook

Generate procedural fantasy RPG arcane spellbook and grimoire prop GLBs (lectern, closed, floating, chained, stack, altar).

```sh
kiln gen mesh spellbook [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` | `crimson` | dyed leather cover color: crimson, indigo, emerald, obsidian, or leather |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing arcane sigil and gem accents |
| `-o file` |  | output GLB file (required) |
| `-open fraction` | `1` | open fraction, 0 or 1: open fanned pages instead of clasped closed cover (defaults per style when omitted) |
| `-scale scale` | `1` | uniform prop scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for page flutter, stack rotation, and rune variation |
| `-style style` | `lectern` | spellbook style: lectern, closed, floating, chained, stack, or altar |

## kiln gen mesh spellcircle

Generate procedural fantasy arcane ritual summoning circle, celestial runic floor seal, and candle sigil GLBs (arcane, summoning, celestial).

```sh
kiln gen mesh spellcircle [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` | `3` | overall circle depth in metres (> 0) |
| `-height metres` | `0.85` | overall height of raised ritual props in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive glow on runes, crystals, flames, and core sigils |
| `-o .glb` |  | output .glb file (required) |
| `-props` | `true` | include perimeter ritual props (crystal pedestals, candle clusters, or obelisk markers) |
| `-seed seed` | `1` | deterministic PRNG seed for stone, crystal, and candle variation |
| `-style style` | `arcane` | spell circle style: arcane, summoning, or celestial |
| `-width metres` | `3` | overall circle width in metres (> 0) |

## kiln gen mesh sphinx

Generate procedural ancient desert sphinx monument GLBs (great, guardian, ruined).

```sh
kiln gen mesh sphinx [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall depth in meters (0.8..80.0; 0 uses style default) |
| `-height height` |  | overall height in meters (0.5..40.0; 0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate glowing temple brazier bowls and guardian eyes (false = extinguished) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for weathering, sandbank, and rubble variation |
| `-style style` | `great` | sphinx monument style: great, guardian, or ruined |
| `-width width` |  | overall width in meters (0.5..40.0; 0 uses style default) |

## kiln gen mesh spikewall

Generate procedural dungeon spike floor trap, crushing spiked corridor wall, and medieval cheval-de-frise barricade GLBs.

```sh
kiln gen mesh spikewall [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cols columns` |  | spike grid columns or stakes per tier (0 uses style default) |
| `-depth depth` |  | overall depth along Z in meters (0 uses style default) |
| `-extend factor` | `1` | spike extension or deployment factor in \[0, 1\] |
| `-height height` |  | overall height along Y in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-rows rows` |  | spike grid rows or stake tiers (0 uses style default) |
| `-seed seed` | `1` | deterministic PRNG seed for masonry, spike, and ballast variation |
| `-style style` | `floor` | spike trap or barrier style: floor, crusher, or barricade |
| `-width width` |  | overall width along X in meters (0 uses style default) |

## kiln gen mesh spinningwheel

Generate procedural fairytale and medieval spinning wheel GLB props (saxony, castle, greatwheel, fairytale, cottage, weathered).

```sh
kiln gen mesh spinningwheel [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-basket` |  | include woven yarn basket and 3-legged wooden milking stool (enabled by default for cottage style) |
| `-distaff` | `true` | include tall flax and raw wool distaff pole |
| `-finish finish` |  | wood and hardware finish: oak, walnut, cherry, weathered, or gilded (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle handmade variation |
| `-spokes spokes` | `12` | turned wooden drive wheel spokes (8..16) |
| `-style style` | `saxony` | spinning wheel style: saxony, castle, greatwheel, fairytale, cottage, or weathered |

## kiln gen mesh spline

Extrude architectural and terrain cross-section profiles along a 3D Catmull-Rom spline.

```sh
kiln gen mesh spline [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bank degrees` |  | maximum curvature-based roll banking in degrees |
| `-cap` | `true` | add flat UV-mapped start and end caps when open |
| `-closed` |  | close the spline into a seamless loop without end caps |
| `-height metres` |  | cross-section height in metres (0 uses profile default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-points x,y,z` |  | semicolon-separated 3D x,y,z Catmull-Rom spline control points (required) |
| `-profile profile` | `curb` | cross-section profile: curb, guardrail, track, pipe, trench, arch-tunnel, molding, custom |
| `-profile-points x,y` |  | semicolon-separated 2D x,y cross-section points for -profile custom |
| `-subdiv N` | `16` | Catmull-Rom samples N per control-point span |
| `-uv-scale scale` | `1` | world-meter arc-length UV tiling scale |
| `-width metres` |  | cross-section width in metres (0 uses profile default) |

## kiln gen mesh spotlight

Generate procedural cinema spotlight, DMX moving-head, searchlight, worklight, follow-spot, and PAR-can rig GLBs.

```sh
kiln gen mesh spotlight [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-barndoors` | `true` | include 4 hinged barn-door light flaps |
| `-color color` |  | housing finish color: black, silver, yellow, olive, or chrome (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include bright emissive lens and subtle volumetric light cone stub |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for cable, shutter, and accent variation |
| `-style style` | `studio` | spotlight style: studio, movinghead, searchlight, worklight, followspot, or parcan |
| `-tilt angle` | `15` | lamp pitch angle in degrees (-45..75) |

## kiln gen mesh sprinklerhead

Generate procedural ceiling fire-suppression and lawn irrigation sprinkler head GLBs (pendent, industrial, lawn).

```sh
kiln gen mesh sprinklerhead [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cage` |  | include protective wire impact guard cage (default true for industrial) |
| `-depth depth` |  | overall assembly depth in meters (0.04..4.0; 0 uses style default) |
| `-height height` |  | overall assembly height in meters (0.04..4.0; 0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-material preset` |  | material preset: brass, chrome, bronze, painted, or turf (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-pipe` | `true` | include red-painted overhead steel fire-pipe tee fitting (default false for lawn) |
| `-seed seed` | `1` | deterministic PRNG seed for detail and orientation variation |
| `-style style` | `pendent` | sprinkler style: pendent, industrial, or lawn |
| `-width width` |  | overall assembly width in meters (0.04..4.0; 0 uses style default) |

## kiln gen mesh spyglass

Generate procedural nautical spyglass, field binoculars, lookout pedestal, and steampunk scope GLBs (pirate, stand, binoculars, lookout, steampunk, cased).

```sh
kiln gen mesh spyglass [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-draws tubes` | `4` | number of telescoping brass draw tubes (2..4) |
| `-extend factor` | `0.75` | telescoping draw extension factor (0..1) |
| `-finish finish` | `brass` | metal finish: brass, aged, chrome, black, or steampunk |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle ornament variation |
| `-style style` | `pirate` | spyglass style: pirate, stand, binoculars, lookout, steampunk, or cased |

## kiln gen mesh stable

Generate procedural RPG horse stable GLBs (medieval timber stalls, western livery porch, and manor stone stable).

```sh
kiln gen mesh stable [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional footprint depth in metres (0 uses style default) |
| `-height metres` |  | optional overall ridge height in metres (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-props` | `true` | include stable props (hay mangers, trough/barrel, saddle, pitchfork, wheel, horseshoe, lanterns) |
| `-seed seed` | `1` | deterministic PRNG seed for gate angles, straw scatter, and weathering variation |
| `-stalls stalls` |  | number of horse stalls (1..5; 0 uses style default) |
| `-style style` | `medieval` | stable style: medieval, western, or manor |
| `-width metres` |  | optional footprint width in metres (0 uses style default) |

## kiln gen mesh stadium

Generate procedural sports stadium and arena landmark GLBs (football, baseball, athletics, dome, scifi).

```sh
kiln gen mesh stadium [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-concrete-color color` | `#9ea4ad` | concrete and steel structure color in #RRGGBB hex |
| `-height height` | `32` | overall architectural height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `160` | overall stadium length along X in meters (> 0) |
| `-light-color color` | `#fff4d6` | emissive floodlight, scoreboard, and neon color in #RRGGBB hex |
| `-light-towers count` | `4` | floodlight tower / pylon count (0..8) |
| `-o file` |  | output GLB file (required) |
| `-roof-color color` | `#dde3ea` | roof canopy and dome shell color in #RRGGBB hex |
| `-roof-cover fraction` | `0.65` | roof canopy coverage fraction (0..1) |
| `-seat-color color` | `#1e5aa8` | tiered grandstand seating color in #RRGGBB hex |
| `-seed seed` | `1` | deterministic PRNG seed for structural detail variation |
| `-segments segments` | `48` | circumferential tessellation segments (16..96) |
| `-style style` | `football` | stadium style: football, baseball, athletics, dome, or scifi |
| `-tiers tiers` | `2` | grandstand seating tiers (1..4) |
| `-turf-color color` | `#2d7a36` | pitch and field turf color in #RRGGBB hex |
| `-width width` | `130` | overall stadium width along Z in meters (> 0) |

## kiln gen mesh staff

Generate a procedural RPG caster staff or scepter GLB with grip-centered origin and emissive crystal focus.

```sh
kiln gen mesh staff [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-gem-color #RRGGBB` |  | optional sRGB #RRGGBB override for the crystal/orb focus |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length metres` |  | total staff length in metres (0 uses style default: 1.75m, or 0.65m for scepter) |
| `-lit` | `true` | illuminate the crystal/orb focus material with emissive output |
| `-metal-color #RRGGBB` |  | optional sRGB #RRGGBB override for metallic hardware and prongs |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic seed for organic gnarl and crystal facet variation |
| `-shaft-color #RRGGBB` |  | optional sRGB #RRGGBB override for the shaft material |
| `-style string` | `arcane` | staff archetype: arcane, druid, cleric, crescent, or scepter |

## kiln gen mesh stage

Generate procedural concert stage, boxing ring, medieval dais, theater podium, and DJ booth GLBs.

```sh
kiln gen mesh stage [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-deck-color color` |  | stage deck/mat color in #RRGGBB hex (empty uses style default) |
| `-depth depth` |  | stage footprint depth in meters (0 uses style default) |
| `-glow-color color` |  | emissive spotlight/neon/accent color in #RRGGBB hex (empty uses style default) |
| `-height height` |  | truss or canopy height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate stage spotlights, neon arches, and LED strips |
| `-o file` |  | output GLB file (required) |
| `-style style` | `concert` | stage style: concert, ring, medieval, podium, or dj |
| `-truss-color color` |  | truss/frame/post color in #RRGGBB hex (empty uses style default) |
| `-width width` |  | stage footprint width in meters (0 uses style default) |

## kiln gen mesh stagecoach

Generate procedural Wild West stagecoach, royal carriage, gothic hearse, armored escort, and mail coach GLBs.

```sh
kiln gen mesh stagecoach [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` |  | coach cabin color in #RRGGBB hex (empty uses style default) |
| `-front-wheel-radius radius` |  | front wheel radius in meters (0 uses style default, otherwise 0.25..1.50) |
| `-glass-color color` |  | tinted carriage window glass color in #RRGGBB hex (empty uses style default) |
| `-height height` |  | overall coach height in meters (0 uses style default, otherwise 1.6..5.0) |
| `-iron-color color` |  | forged iron tire, spring, and rack color in #RRGGBB hex (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lanterns` | `true` | mount brass/iron carriage lanterns with emissive glow |
| `-length length` |  | overall coach length in meters (0 uses style default, otherwise 2.0..12.0) |
| `-light-color color` |  | emissive carriage lantern glow color in #RRGGBB hex (empty uses style default) |
| `-luggage` | `true` | include strapped rooftop trunks or rear cargo coffers |
| `-o file` |  | output GLB file (required) |
| `-rear-wheel-radius radius` |  | rear wheel radius in meters (0 uses style default, otherwise 0.25..1.50) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle wheel and luggage variation |
| `-segments segments` | `20` | radial segments for wheels, hubs, and arches (8..48) |
| `-spokes count` |  | wheel spoke count (0 uses style default, otherwise 6..24) |
| `-style style` | `western` | coach style: western, royal, gothic, armored, or mail |
| `-trim-color color` |  | gold/brass trim and molding color in #RRGGBB hex (empty uses style default) |
| `-width width` |  | overall coach width in meters (0 uses style default, otherwise 1.2..4.5) |
| `-wood-color color` |  | spoked wheel and chassis wood color in #RRGGBB hex (empty uses style default) |

## kiln gen mesh stagecurtain

Generate procedural theater proscenium velvet stage curtain arch and footlights GLB.

```sh
kiln gen mesh stagecurtain [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `2.6` | stage deck and apron depth in meters (0.8..20) |
| `-height height` | `5.4` | overall proscenium arch height in meters (2..30) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate footlights and proscenium bulbs with warm emissive glow |
| `-o file` |  | output GLB file (required) |
| `-open open` | `0.45` | curtain parting open fraction in \[0, 1\] |
| `-pleats pleats` | `18` | vertical drapery pleats per curtain panel (4..48) |
| `-seed seed` | `1` | deterministic PRNG seed for drapery fold variation |
| `-style style` | `opera` | proscenium style: opera, cinema, or vaudeville |
| `-width width` | `8` | overall proscenium width in meters (2..40) |

## kiln gen mesh stairs

Generate procedural game stairs, spiral staircases, ramps, ladders and landings.

```sh
kiln gen mesh stairs [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base-color color` |  | hex color of the treads and structure instead of the finish's |
| `-bottom-landing metres` |  | optional bottom landing depth in metres |
| `-collision .glb` |  | optional output .glb path for simplified smooth-slope collision proxy mesh |
| `-finish finish` | `stone` | material finish: stone, wood, metal, scifi, or concrete |
| `-height metres` | `3` | total floor-to-floor rise in metres |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | horizontal run length in metres for ramps (0 uses ~12 degree accessible slope) |
| `-o .glb` |  | output .glb file |
| `-radius radius` | `1.5` | outer radius in metres for spiral stairs |
| `-rail-color color` |  | hex color of the railings instead of the finish's |
| `-railing-height metres` | `1` | handrail height above tread or landing surface in metres |
| `-railings mode` | `both` | railing placement mode: both, left, right, or none |
| `-step-depth metres` | `0.28` | tread run depth in metres |
| `-step-height metres` | `0.18` | maximum riser height in metres for character-controller step-up compliance |
| `-steps steps` |  | exact number of steps or rungs up to 128, instead of the fewest that -step-height allows |
| `-support support` | `frame` | support of the steps: frame (side stringers and risers, or a spiral's struts), solid (filled down to the ground) or none (floating treads) |
| `-tilt degrees` |  | tilt angle from vertical in degrees for ladders (0-25) |
| `-top-landing metres` |  | optional top landing depth in metres |
| `-turn direction` | `right` | turn direction for l-shaped, u-shaped, and spiral stairs: left or right |
| `-turns revolutions` | `1` | number of full 360-degree revolutions for spiral stairs |
| `-type type` | `straight` | traversal type: straight, l-shaped, u-shaped, spiral, ramp, or ladder |
| `-width metres` | `1.5` | flight, ramp, or ladder width in metres (0.55m default for ladders unless set) |

## kiln gen mesh starfighter

Generate procedural sci-fi space interceptor, twin-engine heavy bomber, and stealth delta-wing recon starfighter GLBs.

```sh
kiln gen mesh starfighter [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | fuselage depth along Z in meters (0 uses style default) |
| `-height height` |  | overall height along Y in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-livery livery` | `vanguard` | squadron paint livery: vanguard, obsidian, cobalt, or desert |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for hull greeble and detail variation |
| `-skids` |  | extend retractable landing skids underneath the hull |
| `-style style` | `interceptor` | starfighter style: interceptor, bomber, or recon |
| `-width width` |  | wingspan width along X in meters (0 uses style default) |

## kiln gen mesh stasis

Generate procedural sci-fi stasis chamber, cryo-sleep bay, alien containment pod, cryosleep pod, sleeper coffin, and industrial bio-cryo tank GLBs.

```sh
kiln gen mesh stasis [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall depth in meters (0 = style default; 0.50..4.00 with cryosleep-pod, sleeper-coffin, industrial) |
| `-glass-color #RRGGBB` |  | optional frosted cryo-glass #RRGGBB hex color override |
| `-glow-color #RRGGBB` |  | optional emissive stasis accent #RRGGBB hex color override |
| `-height height` |  | overall height in meters (0 = style default; 0.60..4.50 with cryosleep-pod, sleeper-coffin, industrial) |
| `-hoses hoses` | `4` | number of umbilical coolant hoses (0..8) |
| `-hull-color #RRGGBB` |  | optional brushed titanium hull #RRGGBB hex color override |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing ice-blue stasis interior lights, frost rings, and vitals telemetry screen with cryosleep-pod, sleeper-coffin, industrial; the other styles take -powered |
| `-o file` |  | output GLB file (required) |
| `-open factor` |  | hatch or canopy opening factor in \[0, 1\] |
| `-powered` | `true` | illuminate emissive status lights, screens, and stasis field; cryosleep-pod, sleeper-coffin, industrial take -lit |
| `-seed seed` | `1` | deterministic PRNG seed for hose sag and interior detail variation |
| `-segments segments` | `24` | radial subdivision segments (8..64) |
| `-style style` | `upright` | stasis chamber style: upright, horizontal, containment, or one of cryosleep-pod, sleeper-coffin, industrial, the cryosleep pod, deep-space sleeper coffin and industrial bio-cryo tank |
| `-width width` |  | overall width in meters (0 = style default; 0.50..4.50 with cryosleep-pod, sleeper-coffin, industrial) |

## kiln gen mesh stasisvat

Generate procedural bio-containment stasis vat and cloning tube GLBs (biopod, cloning, hazmat).

```sh
kiln gen mesh stasisvat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.4` | overall footprint depth in meters (> 0) |
| `-height height` | `2.6` | overall chamber height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive glowing bio-status monitor, fluid backlight, and status LEDs |
| `-material material` | `clinical` | surface material preset: clinical, biohazard, xenotech, or weathered |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for internal bubbles and specimen silhouette variation |
| `-style style` | `cloning` | stasis vat style: biopod, cloning, or hazmat |
| `-width width` | `1.4` | overall footprint width in meters (> 0) |

## kiln gen mesh statue

Generate procedural RPG monument statue, runic monolith, bust, temple idol or sword-in-stone GLB.

```sh
kiln gen mesh statue [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color #RRGGBB` | `#c8a24a` | accent trim and rune sRGB #RRGGBB colour |
| `-height metres` | `2.4` | total monument height including plinth in metres |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | add subtle emissive glow on runes, eyes or gems |
| `-o .glb` |  | output .glb file (required) |
| `-plinth` | `true` | include stepped base pedestal under the sculpture |
| `-plinth-color #RRGGBB` | `#5a5d60` | plinth pedestal sRGB #RRGGBB colour |
| `-seed seed` | `1` | deterministic weathering seed |
| `-statue-color #RRGGBB` | `#8a8d8f` | statue body sRGB #RRGGBB colour |
| `-style style` | `knight` | monument style: knight, monolith, bust, idol, swordstone |
| `-wear [0, 1]` | `0.15` | deterministic weathered stone chipping in \[0, 1\] |

## kiln gen mesh steamengine

Generate procedural Victorian stationary mill steam engine, wheeled traction engine, and steampunk dynamo turbine GLBs.

```sh
kiln gen mesh steamengine [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | optional overall depth along Z in meters (0 uses style default) |
| `-flywheel-angle angle` |  | flywheel and crank rotation angle in degrees |
| `-height height` |  | optional overall height along Y in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive firebox embers or dynamo arc-lamp glow |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for rivet, coal, and pipe variation |
| `-style style` | `mill` | steam engine style: mill, traction, or dynamo |
| `-width width` |  | optional overall width along X in meters (0 uses style default) |

## kiln gen mesh steamship

Generate procedural vintage steamship GLBs (riverboat, paddle, launch).

```sh
kiln gen mesh steamship [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall hull length depth along Z in meters (0 uses style default; 4.0..60.0) |
| `-height height` |  | overall vessel height to funnel crown in meters (0 uses style default; 1.8..28.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive glow on cabin windows, portholes, bow searchlight, and brass deck lanterns |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for hull, deck, and prop detail variation |
| `-spin angle` |  | paddlewheel or propeller rotation angle in degrees |
| `-style style` | `riverboat` | steamship style: riverboat, paddle, or launch |
| `-width width` |  | hull beam width along X in meters (0 uses style default; 1.5..24.0) |

## kiln gen mesh stocks

Generate procedural medieval wooden foot stocks, double stocks, covered village stocks, and standing pillory GLBs.

```sh
kiln gen mesh stocks [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bench` | `true` | include wooden prisoner bench behind the stocks |
| `-depth depth` |  | overall depth in meters (0 uses style default; 0.5..3.5) |
| `-height height` |  | overall height in meters (0 uses style default; 0.7..3.6) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | upper hinged board opening fraction (0.0 closed .. 1.0 raised) |
| `-plinth` | `true` | include stepped cobblestone plinth or timber platform base |
| `-seed seed` | `1` | deterministic PRNG seed for timber, cobblestone, and shingle variation |
| `-style style` | `foot` | stocks style: foot, double, covered, or pillory |
| `-width width` |  | overall width in meters (0 uses style default; 0.6..4.0) |

## kiln gen mesh stonearch

Generate procedural monumental stone archway GLBs (roman, gothic, canyon).

```sh
kiln gen mesh stonearch [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.8` | front-to-back arch depth in meters (0.5..20) |
| `-height height` | `6.2` | overall arch height in meters (2..40) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for weathering, moss, and rock strata |
| `-style style` | `roman` | stone arch style: roman, gothic, or canyon |
| `-width width` | `5.6` | overall arch width in meters (1.5..40) |

## kiln gen mesh stonehenge

Generate procedural Neolithic stone circle henge, Highland standing-stone ring, and arcane ley-line solstice circle GLBs.

```sh
kiln gen mesh stonehenge [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` | `24` | overall henge diameter along Z in metres (> 0) |
| `-height metres` | `5.5` | tallest monolith or trilithon height in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-ruined ratio` | `0.35` | weathering and toppled stone ratio in \[0, 1\] |
| `-seed seed` | `1` | deterministic PRNG seed for stone irregularity, lichen, and fallen slabs |
| `-style style` | `classic` | stone circle style: classic, highland, or arcane |
| `-width metres` | `24` | overall henge diameter along X in metres (> 0) |

## kiln gen mesh streetbench

Generate procedural urban park, architectural plaza, and transit street bench GLBs (park, plaza, transit).

```sh
kiln gen mesh streetbench [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-armrests` | `true` | include end armrests and center anti-vandalism armrest divider |
| `-depth depth` | `0.68` | overall bench depth along Z in meters (0.40..1.20; auto-adjusted per style when unset) |
| `-finish finish` | `classic` | material finish preset: classic, weathered, modern, or municipal |
| `-height height` | `0.86` | overall bench height along Y in meters (0.42..1.30; auto-adjusted per style when unset) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `1.85` | overall bench length along X in meters (1.0..4.0; auto-adjusted per style when unset) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle slat and hardware variation |
| `-slats slats` | `5` | number of contoured seat and backrest slats per zone (3..9) |
| `-style style` | `park` | street bench style: park, plaza, or transit |

## kiln gen mesh streetcar

Generate procedural streetcar and urban tram GLBs (vintage, euro, modern, doubledecker, cyber, wrecked).

```sh
kiln gen mesh streetcar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | body color scheme override: crimson, yellow, blue, green, or cyber (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | include glowing headlights and warm interior window glow |
| `-o file` |  | output GLB file (required) |
| `-pantograph` | `true` | include roof overhead pantograph or trolley pole |
| `-scale scale` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-style style` | `vintage` | streetcar style: vintage, euro, modern, doubledecker, cyber, or wrecked |
| `-tracks` |  | include cobblestone/asphalt embedded steel tram rails beneath |

## kiln gen mesh streetlamp

Generate procedural urban streetlamp and highway light-pole GLBs (victorian, highway, boulevard, modern, stadium, cyber).

```sh
kiln gen mesh streetlamp [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-arms arms` | `1` | number of luminaire arms (1 or 2; boulevard defaults to 2 when omitted) |
| `-banner` |  | include vertical street banner flag bracket |
| `-finish finish` |  | metal finish: black, galvanized, bronze, rusted, or cyber (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive glowing bulb or diffuser lens |
| `-o file` |  | output GLB file (required) |
| `-scale factor` | `1` | uniform scale factor (0.1..10.0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle prop variation |
| `-style style` | `victorian` | streetlamp style: victorian, highway, boulevard, modern, stadium, or cyber |

## kiln gen mesh streetsweeper

Generate procedural municipal street sweeper truck, compact sidewalk vacuum sweeper, and airport runway jet-blower sweeper GLBs.

```sh
kiln gen mesh streetsweeper [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-brushes` | `true` | deploy rotary gutter brushes outward in sweeping position |
| `-depth depth` | `6.4` | overall vehicle depth (length) in meters (> 0) |
| `-height height` | `2.9` | overall vehicle height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing headlights, taillights, and amber roof strobe |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for brush bristle and trim variation |
| `-style style` | `municipal` | sweeper style: municipal, compact, or runway |
| `-width width` | `2.5` | overall vehicle width in meters (> 0) |

## kiln gen mesh streetvendor

Generate procedural 3D street-food vendor cart GLB assets (yatai ramen cart, cyberpunk neon noodle kiosk, Parisian crepe/coffee cart).

```sh
kiln gen mesh streetvendor [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | cart depth in metres (0 uses style default) |
| `-height height` |  | cart height in metres (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate chochin paper lanterns, cyberpunk neon sign bars, or cafe string bulbs |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for prop placement and detail variation |
| `-stools` | `true` | include front customer barstools (defaults true for yatai and cyberpunk, false for crepe unless explicitly set) |
| `-style style` | `yatai` | street vendor cart style: yatai, cyberpunk, or crepe |
| `-width width` |  | cart width in metres (0 uses style default) |

## kiln gen mesh strengthtester

Generate procedural carnival high-striker, arcade boxing punch-bag, and vintage grip-strength tester GLBs (highstriker, boxing, grip).

```sh
kiln gen mesh strengthtester [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall depth in meters (0 uses style default) |
| `-height height` |  | overall height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive carnival marquee bulbs, arcade LED score display, and dial backlight |
| `-o file` |  | output GLB file (required) |
| `-score score` | `0.72` | normalized score reading in \[0, 1\] positioning the sliding puck, LED gauge, or dial needle |
| `-seed seed` | `1` | deterministic PRNG seed for subtle structural variation |
| `-style style` | `highstriker` | strength-tester style: highstriker, boxing, or grip |
| `-width width` |  | overall width in meters (0 uses style default) |

## kiln gen mesh submarine

Generate procedural research, naval, nautilus, bathyscaphe, sci-fi, nuclear, WWII U-boat, and explorer submarine, and research submersible, bathysphere, and ROV GLBs.

```sh
kiln gen mesh submarine [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-arms` | `true` | with research-submersible, bathysphere, rover, deploy twin articulated hydraulic manipulator arms |
| `-beam beam` |  | with nuclear, wwii, bathyscaphe-explorer, overall X-axis hull beam in meters (0 uses style default); with research-submersible, bathysphere, rover, 1.0..12.0, default 2.6 |
| `-cradle` | `true` | with nuclear, wwii, bathyscaphe-explorer, include drydock timber-and-steel keel cradle blocks supporting the hull |
| `-glass-color color` |  | viewport glass color in #RRGGBB hex (empty uses style default) |
| `-height height` |  | with nuclear, wwii, bathyscaphe-explorer, overall Y-axis height in meters including sail and cradle (0 uses style default); with research-submersible, bathysphere, rover, 1.0..10.0, default 2.4 |
| `-hull-color color` |  | hull material color in #RRGGBB hex (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall hull length in meters (0 uses style default: 5.5 for research/scifi, 18 for naval/nautilus, 4 for bathyscaphe; with research-submersible, bathysphere, rover, 1.2..16.0, default 4.6) |
| `-lit` | `true` | illuminate front floodlights and viewport glow |
| `-material preset` |  | with nuclear, wwii, bathyscaphe-explorer, material preset: stealth, kriegsmarine, yellow, weathered, or arctic (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | with nuclear, wwii, bathyscaphe-explorer, research-submersible, bathysphere, rover, deterministic PRNG seed for layout and pose variation |
| `-style style` | `research` | submarine style: research, naval, nautilus, bathyscaphe, scifi, one of the exterior hulls nuclear, wwii, bathyscaphe-explorer (nuclear attack sub, WWII U-boat and yellow bathyscaphe explorer), or one of the submersibles research-submersible, bathysphere, rover (deep-sea research submersible, 1930s bathysphere and ROV pod) |
| `-trim-color color` |  | trim and hardware color in #RRGGBB hex (empty uses style default) |

## kiln gen mesh submarinedock

Generate procedural submarine pen drydock, deep-sea submersible moonpool, and harbor U-boat berth GLBs (pen, moonpool, berth).

```sh
kiln gen mesh submarinedock [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-crane` | `true` | include overhead bridge crane, A-frame launch davits, or dockside jib crane |
| `-depth depth` |  | overall dock bay depth in meters (0 uses style default) |
| `-height height` |  | dock wall or gantry height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive dock floodlights, moonpool glow, and navigation beacons |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for crane carriage and deck prop placement |
| `-style style` | `pen` | submarine dock style: pen, moonpool, or berth |
| `-width width` |  | overall dock bay width in meters (0 uses style default) |

## kiln gen mesh substation

Generate procedural high-voltage electrical substation, transformer, switchgear, padmount, and Tesla relay GLBs.

```sh
kiln gen mesh substation [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-fence` |  | include perimeter chain-link security fence |
| `-finish finish` | `industrial` | surface finish: industrial, green, galvanized, rusted, scifi |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing status and arc indicators |
| `-o file` |  | output GLB file (required) |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for structural and wire variation |
| `-style style` | `yard` | substation style: yard, transformer, switchgear, padmount, tesla, fenced |
| `-wires` | `true` | include overhead catenary busbar cables |

## kiln gen mesh subwaygate

Generate procedural subway fare gate and turnstile bank GLBs (metro, nyc, cyber).

```sh
kiln gen mesh subwaygate [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | cabinet depth along passage direction in meters (0 uses style default) |
| `-height height` |  | overall gate height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lanes lanes` | `2` | number of passage lanes (1..8) |
| `-lit` | `true` | illuminate emissive lane indicators, card readers, and holographic barriers |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | barrier wing or turnstile arm open fraction (0..1) |
| `-seed seed` | `1` | deterministic PRNG seed for lane indicator and rotor variation |
| `-style style` | `metro` | fare gate style: metro, nyc, or cyber |
| `-width width` |  | overall bank width in meters (0 uses style default for lane count) |

## kiln gen mesh subwaytrain

Generate procedural stainless-steel urban subway metro car, commuter railcar, and retro elevated train car GLBs.

```sh
kiln gen mesh subwaytrain [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth length` | `18` | carbody length along Z in meters (8.0..28.0) |
| `-height height` | `3.65` | overall car height from rail tread to roof top in meters (2.8..5.2) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | enable glowing headlights, red tail markers, amber LED headsign, and warm cabin strip |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | open fraction, 0 or 1: slide passenger doors open to reveal interior seats and grab poles |
| `-seed seed` | `1` | deterministic PRNG seed for underbody and rooftop detail variation |
| `-style style` | `metro` | subway car style: metro, commuter, or retro |
| `-width width` | `2.95` | carbody width in meters (2.0..4.5) |

## kiln gen mesh sunbed

Generate procedural beach resort and poolside sun lounger, cushion, and side table GLBs (teak, resort, cabana).

```sh
kiln gen mesh sunbed [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `2.05` | lounger depth / length in meters (> 0) |
| `-height height` | `0.34` | seat frame height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-recline angle` | `32` | backrest recline angle in degrees (0..75) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle detail variation |
| `-style style` | `teak` | sunbed style: teak, resort, or cabana |
| `-towel` | `true` | include draped striped beach towel and chilled side drink prop |
| `-width width` | `0.78` | lounger width in meters (> 0) |

## kiln gen mesh sunclock

Generate procedural monumental sun-clock GLBs (celestial, aztec, equatorial).

```sh
kiln gen mesh sunclock [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` | `3.2` | overall monument depth in metres (> 0) |
| `-height metres` | `3.6` | overall monument height in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-latitude angle` | `42` | polar gnomon / dial inclination angle in degrees (15..70) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `42` | deterministic PRNG seed for relief and ornament variation |
| `-style style` | `celestial` | sun-clock style: celestial, aztec, or equatorial |
| `-width metres` | `3.2` | overall monument width in metres (> 0) |

## kiln gen mesh sundial

Generate procedural sundial prop GLBs (garden, armillary, roman, ancient, plaza, puzzle).

```sh
kiln gen mesh sundial [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` | `stone` | material finish: stone, marble, verdigris, bronze, or sandstone |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-latitude angle` | `45` | gnomon inclination angle in degrees (15..65) |
| `-moss` |  | include weathered moss trim on plinth and pedestal |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | overall uniform scale multiplier (0.1..20) |
| `-seed seed` | `1` | deterministic PRNG seed for weathering and puzzle ring variation |
| `-steps steps` | `2` | number of plinth steps (1..3) |
| `-style style` | `garden` | sundial style: garden, armillary, roman, ancient, plaza, or puzzle |

## kiln gen mesh supercomputer

Generate procedural supercomputer centerpiece GLBs (cray, quantum, exascale, aicore, nasa).

```sh
kiln gen mesh supercomputer [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` | `#b8252a` | glossy trim panel and armor color in #RRGGBB hex |
| `-bench-color color` | `#3a2c26` | leather bench and console pad color in #RRGGBB hex |
| `-cables cables` | `16` | number of coaxial cables, cooling hoses, or data conduits (0..48) |
| `-chassis-color color` | `#232830` | anodized chassis and frame color in #RRGGBB hex |
| `-columns columns` | `12` | number of cabinet columns or rack bays (4..24) |
| `-glow-color color` | `#2ef2ff` | emissive LED, coolant, and AI core color in #RRGGBB hex |
| `-gold-color color` | `#d4a63a` | polished gold/copper stage and busbar color in #RRGGBB hex |
| `-height height` | `2.15` | overall height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-radius radius` | `1.35` | footprint radius in meters (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for status light and cable variation |
| `-segments segments` | `24` | radial segments (8..64) |
| `-stages stages` | `5` | number of thermal stages, blade tiers, or lattice rings (2..10) |
| `-style style` | `cray` | supercomputer style: cray, quantum, exascale, aicore, or nasa |

## kiln gen mesh supplydrop

Generate procedural airdrop and orbital tactical supply crate GLBs (military parachute pallet, battle-royale care package, sci-fi orbital drop pod).

```sh
kiln gen mesh supplydrop [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | target overall depth in meters (0 uses style default; 0.6..4.0) |
| `-height height` |  | target overall height in meters (0 uses style default; 0.6..4.5) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing locator beacon and smoke flare canister emissive lights |
| `-material preset` | `default` | material preset: default, olive, desert, arctic, crimson, cobalt, or titanium |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | hinged access doors/petals opening fraction (0.0=closed .. 1.0=open) |
| `-seed seed` | `1` | deterministic PRNG seed for loot and smoke variation |
| `-style style` | `military` | supply drop style: military, carepackage, or orbital |
| `-width width` |  | target overall width in meters (0 uses style default; 0.6..4.0) |

## kiln gen mesh surfboard

Generate procedural surfboard, longboard, swallowtail fish, paddleboard (SUP), windsurfer, and beach rack GLBs.

```sh
kiln gen mesh surfboard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-boards boards` | `4` | number of upright boards for the rack style (2..6) |
| `-fins fins` | `3` | number of skeg fins (1, 2, 3, or 4; style default used when omitted) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale multiplier` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for board and prop variation |
| `-stand` |  | include an upright wooden display stand |
| `-stripe stripe` | `classic` | board color and stripe theme: classic, tropical, wood, neon, or vintage |
| `-style style` | `shortboard` | surfboard style: shortboard, longboard, fish, sup, windsurf, or rack |

## kiln gen mesh surfboardrack

Generate procedural surfboard display rack GLBs (shack, bamboo, horizontal).

```sh
kiln gen mesh surfboardrack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-boards count` | `4` | surfboard count held in rack (1..8) |
| `-depth depth` | `0.78` | overall rack depth in meters (0.35..3.0) |
| `-height height` | `1.95` | overall rack height in meters (0.9..4.5) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for board colors, lengths, and subtle variation |
| `-style style` | `shack` | rack style: shack, bamboo, or horizontal |
| `-width width` | `1.85` | overall rack width in meters (0.6..6.0) |

## kiln gen mesh swing

Generate procedural park swing sets, garden porch swings, tire swings, seesaws, playground slides, steel A-frame swing sets, porch swing arbors, and tire-swing stands.

```sh
kiln gen mesh swing [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `2` | with -style steel-aframe, porch-arbor or tire-stand, overall A-frame base depth in meters (> 0) |
| `-frame-color color` |  | optional frame material color override in #RRGGBB hex |
| `-height height` | `2.4` | overall frame height along +Y in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seat-color color` |  | optional seat, plank, tire, or chute color override in #RRGGBB hex |
| `-seats seats` | `2` | number of suspended swing seats on park style (1..4) |
| `-seed seed` | `1` | with -style steel-aframe, porch-arbor or tire-stand, deterministic PRNG seed for subtle structural variation |
| `-style style` | `park` | playground prop style: park, porch, tire, seesaw, slide; or steel-aframe, porch-arbor or tire-stand for the playground steel A-frame swing set, garden timber porch swing arbor and rustic tire-swing stand, which take -depth and -seed, -swing-angle -30 to 30, and default to -width 3.2, -height 2.5, -seats 2 and -seed 1 (kiln gen mesh seesaw and kiln gen mesh slideset make fuller seesaws and slides) |
| `-swing-angle angle` |  | seat swing or seesaw tilt angle in degrees (-45..45) |
| `-width width` | `3.4` | overall frame width along X in meters (> 0) |

## kiln gen mesh sword

Generate grip-centered RPG melee weapon GLBs (broadsword, katana, greatsword, dagger, scifi).

```sh
kiln gen mesh sword [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blade-color color` |  | blade color in #RRGGBB hex (default #d0d6dc, or #33ddff for scifi) |
| `-blade-width width` |  | blade width in meters (0 uses style default) |
| `-grip-color color` | `#4a2e1e` | grip color in #RRGGBB hex |
| `-guard-color color` | `#c4a24c` | guard and pommel color in #RRGGBB hex |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall length in meters (0 uses style default) |
| `-o file` |  | output GLB file (required) |
| `-style style` | `broadsword` | weapon style: broadsword, katana, greatsword, dagger, or scifi |

## kiln gen mesh synth

Generate procedural synthesizer, modular wall cabinet, stage keyboard rig, keytar, groovebox, and cyber console GLBs.

```sh
kiln gen mesh synth [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cables` | `true` | include draping modular patch cables |
| `-finish finish` | `walnut` | chassis and cheek finish: walnut, black, silver, retro, or cyber |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive LEDs, step pads, and oscilloscope display |
| `-o file` |  | output GLB file (required) |
| `-octaves octaves` | `3` | keyboard octaves (2..5) |
| `-scale scale` | `1` | overall uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for knob angles, LEDs, and cable routing |
| `-stand` | `true` | include X-frame/Z-frame keyboard stand and sustain pedal |
| `-style style` | `analog` | synthesizer style: analog, modular, stage, keytar, groovebox, or cyber |

## kiln gen mesh table

Generate procedural tavern, round pedestal, crafting workbench, banquet, and sci-fi holo-table GLB props.

```sh
kiln gen mesh table [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color #RRGGBB` |  | optional sRGB #RRGGBB override for hardware, cloth runner, or holo-display accents |
| `-backboard` |  | add a rear tool-pegboard backboard on workbench tables (defaults to true for workbench) |
| `-height height` | `0.78` | tabletop surface height along Y in metres |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-leg-color #RRGGBB` |  | optional sRGB #RRGGBB override for the legs and structural frame material |
| `-length length` | `1.6` | overall table length along X in metres |
| `-o file` |  | output GLB file (required, must end in .glb) |
| `-planks planks` | `4` | number of tabletop wood planks (1-16) for tavern, workbench, and banquet styles |
| `-runner` |  | add a draped cloth table runner on banquet tables (defaults to true for banquet) |
| `-seed seed` | `1` | deterministic RNG seed for subtle plank variation |
| `-shelf` |  | add a lower storage shelf between the legs (defaults to true for workbench) |
| `-style style` | `tavern` | table style: tavern, round, workbench, banquet, or scifi |
| `-top-color #RRGGBB` |  | optional sRGB #RRGGBB override for the tabletop material |
| `-width width` | `0.9` | overall table width along Z in metres |

## kiln gen mesh taiko

Generate procedural Japanese Taiko drum GLBs (odaiko, nagado, shime, war, ensemble, festival).

```sh
kiln gen mesh taiko [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` | `keyaki` | barrel wood finish: keyaki, crimson, black, aged, or festival |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier (0.1..10.0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle prop variation |
| `-sticks` | `true` | include paired wooden bachi drumsticks |
| `-studs studs` | `24` | brass rim studs count per row (16..40) |
| `-style style` | `odaiko` | taiko drum style: odaiko, nagado, shime, war, ensemble, or festival |

## kiln gen mesh tank

Generate procedural armored tank and IFV vehicle GLBs (mbt, ww2, heavy, hover, ifv).

```sh
kiln gen mesh tank [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | emissive optics, headlights, and hover-vent color in #RRGGBB hex (empty uses style default) |
| `-armor-color color` |  | hull and turret armor color in #RRGGBB hex (empty uses style default) |
| `-barrel-length length` | `4.8` | main cannon length in meters (> 0) |
| `-barrel-pitch angle` | `3` | cannon elevation angle in degrees (-15..45) |
| `-gun-color color` | `#3d4147` | cannon barrel and mechanical hardware color in #RRGGBB hex |
| `-height height` | `2.4` | overall hull-and-turret height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `6.8` | hull length in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle hardware variation |
| `-segments segments` | `16` | radial segments for wheels, barrels, and domes (8..48) |
| `-style style` | `mbt` | tank style: mbt, ww2, heavy, hover, or ifv |
| `-track-color color` | `#26282a` | tread, road-wheel, and thruster-cowling color in #RRGGBB hex |
| `-turret-yaw angle` |  | turret rotation angle in degrees |
| `-wheel-count wheels` | `6` | road wheels per side (3..10) |
| `-width width` | `3.6` | overall width in meters (> 0) |

## kiln gen mesh tanktruck

Generate procedural stainless fuel tanker semi-truck, airport jet-fuel refueler bowser, and municipal water-spray tanker truck GLBs.

```sh
kiln gen mesh tanktruck [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth length` | `10.8` | overall truck length in meters (> 0) |
| `-hatches hatches` | `4` | number of top tank dome hatches (2..5) |
| `-height height` | `3.6` | overall truck height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing headlights, taillights, and amber warning beacons |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for mechanical detail variation |
| `-style style` | `fuel` | tank truck style: fuel, aviation, or water |
| `-width width` | `2.6` | overall truck width in meters (> 0) |

## kiln gen mesh tankturret

Generate procedural armored tank turret and heavy gun emplacement GLBs (mbt, wwii, scifi).

```sh
kiln gen mesh tankturret [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-elev elevation` | `5` | main cannon barrel elevation in degrees (-15..45) |
| `-height height` |  | turret hull height in meters (0 = style default, or 0.6..4.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | turret hull length in meters (0 = style default, or 2.0..10.0) |
| `-lit` | `true` | enable glowing targeting laser, optic reticles, and sci-fi gauss coils |
| `-material preset` | `auto` | armor paint preset: auto, olive, desert, winter, urban, steel, or stealth |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | commander cupola hatch opening fraction (0.0..1.0) |
| `-seed seed` | `1` | deterministic PRNG seed for stowage and detail variation |
| `-style style` | `mbt` | turret style: mbt, wwii, or scifi |
| `-width width` |  | turret hull width in meters (0 = style default, or 1.5..8.0) |

## kiln gen mesh tapereel

Generate procedural vintage reel-to-reel tape recorder, mainframe tape drive, wiretap Nagra, and mastering console GLBs.

```sh
kiln gen mesh tapereel [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing amber VU meters and transport status lamps |
| `-o file` |  | output GLB file (required) |
| `-reels finish` | `silver` | metallic reel finish: silver, gold, black, or red |
| `-scale multiplier` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for reel angles, tape balance, and meter needles |
| `-stand` | `true` | include rolling studio trolley, cabinet pedestal, or field cradle |
| `-style style` | `studio` | tape reel style: studio, computer, wiretap, mastering, desktop, or scifi |

## kiln gen mesh tavern

Generate procedural fantasy tavern, Viking mead hall, frontier saloon, pirate rum-inn, and Japanese izakaya GLBs.

```sh
kiln gen mesh tavern [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chimney` | `true` | include stone chimney stack, smoke louver, or exhaust flue |
| `-glass-color color` |  | window/lantern glass color in #RRGGBB hex (empty = style default) |
| `-glow-color color` |  | emissive window/lantern glow color in #RRGGBB hex (empty = style default) |
| `-height height` |  | wall height to eaves in meters (0 = style default; 2.4..16) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | building length along X in meters (0 = style default; 4..32) |
| `-o file` |  | output GLB file (required) |
| `-roof-color color` |  | roof shingle/tile color in #RRGGBB hex (empty = style default) |
| `-roof-pitch degrees` |  | roof slope degrees (0 = style default; 15..65) |
| `-seed seed` | `1` | deterministic PRNG seed for prop and timber variation |
| `-segments segments` | `16` | radial segments for barrels, lanterns, and pilings (8..48) |
| `-sign` | `true` | include hanging tavern sign, saloon fascia, or noren signage |
| `-stories stories` |  | number of stories (0 = style default; 1..3) |
| `-style style` | `medieval` | tavern style: medieval, nordic, saloon, pirate, or izakaya |
| `-timber-color color` |  | timber framing color in #RRGGBB hex (empty = style default) |
| `-wall-color color` |  | wall material color in #RRGGBB hex (empty = style default) |
| `-width width` |  | building width along Z in meters (0 = style default; 3.5..24) |

## kiln gen mesh tavernbar

Generate procedural RPG tavern bar counter GLBs (medieval innkeeper counter, Western saloon bar, and pirate dockside rum bar).

```sh
kiln gen mesh tavernbar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-backbar` | `true` | include back bottle shelf, mirrored cabinet, or canopy rack |
| `-depth depth` | `0.75` | counter depth along Z in meters (0.45..1.5) |
| `-height height` | `1.08` | counter height along Y in meters (0.8..1.4) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-l-shape` |  | add an L-shaped side return wing to the bar counter |
| `-lanterns` | `true` | include hanging or mounted lanterns with warm emissive glow |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for bottle, tankard, and prop placement |
| `-stools int` | `3` | number of front barstools (0..8) |
| `-style style` | `medieval` | tavern bar style: medieval, saloon, or pirate |
| `-width width` | `3.2` | counter width along X in meters (1.6..8.0) |

## kiln gen mesh taxi

Generate procedural urban taxi GLBs (nyc, london, tokyo, tuktuk, hovercab).

```sh
kiln gen mesh taxi [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-checkered` | `true` | include side checkered beltline or roofline accent trim |
| `-chrome-color color` |  | chrome bumper, grille, and rim color in #RRGGBB hex (empty uses style default) |
| `-height height` |  | overall vehicle height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall vehicle length in meters (0 uses style default) |
| `-light-color color` |  | emissive roof sign and accent light color in #RRGGBB hex (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-paint-color color` |  | body paint color in #RRGGBB hex (empty uses style default) |
| `-roof-sign` | `true` | include illuminated rooftop TAXI / FOR HIRE / lantern / holo-beacon sign |
| `-seed seed` | `1` | deterministic PRNG seed for subtle vehicle detail variation |
| `-segments segments` | `18` | radial segments for wheels, lamps, and pods (8..48) |
| `-style style` | `nyc` | taxi style: nyc, london, tokyo, tuktuk, or hovercab |
| `-tire-color color` |  | tire rubber color in #RRGGBB hex (empty uses style default) |
| `-trim-color color` |  | trim and checkered dark color in #RRGGBB hex (empty uses style default) |
| `-wheel-radius radius` |  | wheel or hover-pod radius in meters (0 uses style default) |
| `-width width` |  | overall vehicle width in meters (0 uses style default) |

## kiln gen mesh teleporter

Generate procedural sci-fi teleporter pad, transporter chamber, ring-gate arch, Tesla platform, alien plinth, booth, starship transporter pad, quantum gate, and arcane rune circle GLBs.

```sh
kiln gen mesh teleporter [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-active` | `true` | include bright glowing energy rings and beam or portal field |
| `-color color` | `cyan` | energy glow color: cyan, amber, violet, emerald, or crimson |
| `-diameter diameter` | `4.4` | with -style starship, quantum or arcane, overall platform diameter in meters (2.0..14.0) |
| `-finish finish` | `titanium` | hull surface finish: titanium, white, dark, brass, or obsidian (tesla defaults to brass, alien defaults to obsidian) |
| `-height height` | `3.6` | with -style starship, quantum or arcane, overall pylon or arch height in meters (1.6..12.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-pylons pylons` | `3` | number of outer emitter pylons (3..6) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for cable routing, chevron offset, and crystal variation |
| `-style style` | `pad` | teleporter style: pad, chamber, arch, tesla, alien, or pod, or starship, quantum or arcane for the starship transporter pad, quantum gate and arcane rune circle, which take -diameter and -height, -finish default, titanium, obsidian, brass, marble or rust, and default to a 4.4 m platform 3.6 m high with -finish default |

## kiln gen mesh telescope

Generate grounded procedural telescope, spyglass, viewfinder, and sensor scope GLBs.

```sh
kiln gen mesh telescope [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-elev angle` | `28` | tube pitch aim angle in degrees (-20..75) |
| `-extend factor` | `0.85` | telescoping drawtube extension factor (0..1) |
| `-height height` |  | overall instrument height in meters (0 uses style default: 1.5 tripod/pedestal, 0.45 spyglass length) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lens-color color` |  | optical glass lens color in #RRGGBB hex (default depends on style) |
| `-o file` |  | output GLB file (required) |
| `-stand-color color` |  | tripod/stand/grip base color in #RRGGBB hex (default depends on style) |
| `-style style` | `brass` | telescope style: brass, spyglass, observatory, viewfinder, or scifi |
| `-tube-color color` |  | optical tube base color in #RRGGBB hex (default depends on style) |

## kiln gen mesh television

Generate procedural television and CCTV monitor stack GLBs (vintage, crt80s, oled, spaceage, stack).

```sh
kiln gen mesh television [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-antenna` | `true` | add rabbit-ear / dipole television antenna |
| `-bezel-color color` |  | override bezel, controls, and cable color in #RRGGBB hex |
| `-cabinet-color color` |  | override main cabinet color in #RRGGBB hex |
| `-chrome-color color` |  | override chrome, brass, and aluminum hardware color in #RRGGBB hex |
| `-depth depth` |  | override overall depth in meters (0 uses style default, else 0.05..20) |
| `-glow-color color` |  | override emissive screen glow color in #RRGGBB hex |
| `-height height` |  | override overall height in meters (0 uses style default, else 0.05..20) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-legs` | `true` | add splayed legs, pedestal stand, rubber feet, or rack base |
| `-o file` |  | output GLB file (required) |
| `-screen-color color` |  | override dark screen glass color in #RRGGBB hex |
| `-screen-on` | `true` | enable glowing emissive screen phosphor and power indicator |
| `-seed seed` | `1` | deterministic PRNG seed for dial, antenna, and stack variation |
| `-segments segments` | `16` | curved screen, dial, and cylinder tessellation segments (8..48) |
| `-style style` | `vintage` | television style: vintage, crt80s, oled, spaceage, or stack |
| `-width width` |  | override overall width in meters (0 uses style default, else 0.05..20) |

## kiln gen mesh temple

Generate procedural Greek, Mayan, Egyptian, East Asian, and ruined temple landmark GLBs.

```sh
kiln gen mesh temple [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | altar, brazier, or ornamental accent color in #RRGGBB hex (style default if empty) |
| `-columns-x N` | `6` | column count across width N (2..16) |
| `-columns-z N` | `10` | column count along length N (2..24) |
| `-damage damage` |  | weathering and ruin damage factor in \[0, 1\] |
| `-height height` | `8` | overall temple height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `16` | temple length along Z in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-roof-color color` |  | roof tile or cap color in #RRGGBB hex (style default if empty) |
| `-seed seed` | `1` | deterministic PRNG seed for ruin and overgrowth placement |
| `-segments segments` | `16` | radial segments for columns and round details (6..48) |
| `-steps N` | `3` | platform or terrace step count N (1..12) |
| `-stone-color color` |  | masonry stone color in #RRGGBB hex (style default if empty) |
| `-style style` | `greek` | temple style: greek, mayan, egyptian, asian, or ruined |
| `-trim-color color` |  | bronze, gold, lacquer, or moss trim color in #RRGGBB hex (style default if empty) |
| `-width width` | `10` | temple width along X in meters (> 0) |

## kiln gen mesh tennis

Generate procedural tennis court net, umpire chair, ball machine, and racket/ball prop GLBs (court, umpire, ballmachine, racketset, clay, grass).

```sh
kiln gen mesh tennis [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-balls balls` | `12` | number of optic-yellow tennis balls to scatter (0..200) |
| `-benches` |  | include court-side player benches (enabled by default on clay and grass styles) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-net-height height` | `1.07` | net post height in meters (0.4..3.0) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for scattered balls and prop placement |
| `-style style` | `court` | tennis asset style: court, umpire, ballmachine, racketset, clay, or grass |
| `-surface surface` | `hard` | court surface palette: hard, clay, grass, or indoor |
| `-umpire` |  | include an elevated umpire chair beside the net |
| `-width width` | `10.97` | court doubles width in meters (2..30) |

## kiln gen mesh tennisnet

Generate procedural championship tennis net, urban park chain-link net, and beach volleyball court net GLBs.

```sh
kiln gen mesh tennisnet [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | assembly footprint depth in meters (0 uses style default) |
| `-height height` |  | net post height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-props` | `true` | include court props (umpire high chair, tennis rackets/balls, or beach volleyball) |
| `-seed seed` | `1` | deterministic PRNG seed for prop placement variation |
| `-style style` | `championship` | court net style: championship, park, or volleyball |
| `-width width` |  | net post-to-post span width in meters (0 uses style default) |

## kiln gen mesh tent

Generate procedural camp tents, tournament pavilions, yurts, market stalls, and survival tarp shelters.

```sh
kiln gen mesh tent [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` | `3.2` | footprint depth along Z in metres (> 0) |
| `-fabric-color #RRGGBB` | `#d8ccb8` | canvas cloth #RRGGBB hex color |
| `-height metres` | `2.1` | peak height along +Y in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output .glb or .json scene file (required) |
| `-open-front` | `true` | leave front entry opening or folded-back flaps |
| `-ropes` | `true` | generate angled guy-ropes and ground stakes |
| `-sag 0..0.4` | `0.12` | catenary fabric sag between poles and ridges in 0..0.4 |
| `-seed seed` | `1` | deterministic RNG seed for organic cloth ripple and stake variation |
| `-segments count` | `12` | cloth panel tessellation count (2..64) |
| `-stripe-color #RRGGBB` | `#8c2f27` | accent stripe and trim #RRGGBB hex color |
| `-style style` | `aframe` | shelter style: aframe, pavilion, yurt, stall, tarp |
| `-width metres` | `2.6` | footprint width along X in metres (> 0) |
| `-wood-color #RRGGBB` | `#6e4b30` | wooden poles and frame #RRGGBB hex color |

## kiln gen mesh terrain

Generate seeded procedural 3D terrain chunk GLBs.

```sh
kiln gen mesh terrain [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-biome-colors` | `true` | bake elevation and slope biome shading into COLOR\_0 |
| `-depth depth` | `20` | chunk depth along Z in meters (> 0) |
| `-frequency frequency` | `2` | base procedural noise frequency (> 0) |
| `-height relief` | `5` | maximum vertical relief in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-octaves octaves` | `5` | noise octaves (1..8) |
| `-seed seed` | `1` | deterministic heightfield seed |
| `-segments N` | `64` | grid resolution N producing N x N quads (4..256) |
| `-skirt depth` |  | downward perimeter chunk skirt depth in meters (>= 0) |
| `-style style` | `hills` | terrain style: hills, mountains, canyon, island, crater, or dunes |
| `-uv-tile tiling` | `4` | world-space UV tiling factor (> 0) |
| `-width width` | `20` | chunk width along X in meters (> 0) |

## kiln gen mesh text3d

Build extruded, bevelled 3D text from a font as a mesh (Blender Text object).

```sh
kiln gen mesh text3d [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-align string` | `left` | horizontal alignment of each line on X = 0: left, center, right, justify; justify stretches the word gaps of every line but the last to the widest |
| `-bevel-depth metres` |  | metres the bevel rounds the edges out and the caps forward |
| `-bevel-resolution segments` | `4` | extra bevel profile segments, 0-32; 0 is a straight chamfer |
| `-char-spacing factor` | `1` | advance factor of every character |
| `-color #rrggbb` | `#e8e8e8` | sRGB #rrggbb of the front and back faces |
| `-extrude depth` | `0.1` | depth in metres the text extends each way along Z, so it is twice this thick |
| `-fbx-smoothing mode` | `face` | smoothing mode of an .fbx output, derived from split normals: face (a smoothing group per polygon), edge (a hard or smooth flag per edge, as Blender's Smoothing: Edge) or off |
| `-fill string` | `both` | which caps to close: both, front, back, none |
| `-font file` | `regular` | TrueType or OpenType font file, or an embedded Go font: regular, bold, italic, bolditalic, mono, monobold |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-line-spacing factor` | `1` | line height factor |
| `-o file` |  | output mesh file ending in .glb, .obj, .stl, .ply, .3mf, .step, .fbx, .dae, .usda or .usdz (default out/text3d.glb) |
| `-offset metres` |  | metres every outline grows, or shrinks when negative |
| `-resolution segments` | `12` | straight segments per curve of an outline, 1-64 |
| `-side-color #rrggbb` | `#8c8c8c` | sRGB #rrggbb of the extruded and bevelled sides |
| `-size size` | `1` | em size in metres |
| `-text text` |  | UTF-8 text to build, with \\n for a line break and \\\\ for a backslash (required) |
| `-valign string` | `baseline` | vertical alignment on Y = 0: baseline (of the first line), top, center or bottom |
| `-word-spacing factor` | `1` | advance factor of whitespace |

## kiln gen mesh theater

Generate procedural theater landmark GLBs (opera, globe, proscenium, broadway, concert).

```sh
kiln gen mesh theater [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-columns columns` | `6` | number of facade columns or structural bays (2..16) |
| `-curtain-color color` | `#8e1b26` | velvet curtain and seating color in #RRGGBB hex |
| `-curtain-open fraction` | `0.55` | stage curtain opening fraction in \[0, 1\] |
| `-gold-color color` | `#d4a843` | gilded bronze trim, arch, and marquee color in #RRGGBB hex |
| `-height height` | `16` | overall theater height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `24` | overall theater length along Z in meters (> 0) |
| `-light-color color` | `#ffd98a` | emissive footlight, marquee, and foyer color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-roof-color color` | `#4d8c78` | copper dome, thatch, deck, or plaza color in #RRGGBB hex |
| `-seed seed` | `1` | deterministic PRNG seed for architectural variation |
| `-segments segments` | `20` | curve, dome, and column segments (8..64) |
| `-stone-color color` | `#dfd5c3` | primary stone, plaster, brick, or shell color in #RRGGBB hex |
| `-style style` | `opera` | theater style: opera, globe, proscenium, broadway, or concert |
| `-tiers tiers` | `3` | number of gallery, balcony, or shell tiers (1..6) |
| `-width width` | `18` | overall theater width along X in meters (> 0) |

## kiln gen mesh theaterseat

Generate procedural cinema, gilded opera-house, and VIP recliner theater seating row GLBs.

```sh
kiln gen mesh theaterseat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | row footprint depth in meters (0 uses style default; 0.45..1.80) |
| `-folded` |  | fold flip-up seats upright (cinema/opera) or stow recliner footrests upright (recliner) |
| `-height height` |  | overall backrest height in meters (0 uses style default; 0.70..1.80) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seats seats` | `3` | number of seats in the row (1..8) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle upholstery and plaque variation |
| `-style style` | `cinema` | seating style: cinema, opera, or recliner |
| `-width width` |  | per-seat center-to-center width in meters (0 uses style default; 0.40..1.50) |

## kiln gen mesh throne

Generate procedural royal, darklord, stone, baroque, ice, and scifi throne GLBs.

```sh
kiln gen mesh throne [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-braziers` |  | include flanking fire braziers/pillars (default true for stone) |
| `-canopy` |  | include tall draped throne canopy/backdrop (default true for baroque) |
| `-color color` |  | theme color: crimson, royal, obsidian, gold, or ice (empty uses style default) |
| `-dais` | `true` | include stepped carpeted dais platform |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for sculptural detail variation |
| `-style style` | `royal` | throne style: royal, darklord, stone, baroque, ice, or scifi |

## kiln gen mesh thronechair

Generate procedural gilded royal velvet, forged-iron warlord, and Dwarven granite-and-bronze throne GLBs.

```sh
kiln gen mesh thronechair [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-dais` | `true` | mount throne atop a stepped carpet-draped royal dais platform |
| `-depth depth` |  | overall throne depth in meters (0 uses style default) |
| `-height height` |  | overall throne height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for ornamental variation |
| `-style style` | `royal` | throne style: royal, iron, or dwarven |
| `-width width` |  | overall throne width in meters (0 uses style default) |

## kiln gen mesh ticketbooth

Generate procedural carnival ticket booth, Art-Deco cinema box office, and theme-park admission kiosk GLBs.

```sh
kiln gen mesh ticketbooth [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.8` | overall booth depth in meters (> 0) |
| `-height height` | `3.4` | overall booth height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing marquee bulbs, neon accents, and interior lamp |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for interior and prop variation |
| `-style style` | `carnival` | booth style: carnival, cinema, or park |
| `-width width` | `1.8` | overall booth width in meters (> 0) |

## kiln gen mesh ticketgate

Generate procedural subway fare gate and transit turnstile bank GLBs (subway, tripod, fullheight).

```sh
kiln gen mesh ticketgate [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall depth along Z in meters (0 = style default; 0.4..10.0) |
| `-height height` |  | overall height along Y in meters (0 = style default; 0.6..6.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lanes lanes` | `2` | number of passage lanes (1..4) |
| `-lit` | `true` | enable glowing IC card tap reader pads, ticket slot guides, and green/red lane arrow indicators |
| `-material preset` | `steel` | material finish preset: steel, dark, brass, or transit |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | flap retraction or rotor opening fraction (0..1) |
| `-seed seed` | `1` | deterministic PRNG seed for lane indicator direction and rotor variation |
| `-style style` | `subway` | ticket gate style: subway, tripod, or fullheight |
| `-width width` |  | overall bank width along X in meters (0 = style default; 0.5..20.0) |

## kiln gen mesh ticketmachine

Generate procedural transit ticket kiosk, Japanese JR rail fare vending machine, and vintage ticket dispenser GLBs (metro, japanese, vintage).

```sh
kiln gen mesh ticketmachine [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-canopy` | `true` | include overhead glare canopy, backlit route-map lightboard, or domed glass crown |
| `-depth depth` |  | overall depth in meters (0 uses style default) |
| `-height height` |  | overall height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for screen UI, ticket roll, and detail variation |
| `-segments segments` | `24` | radial segments for curved parts (8..64) |
| `-style style` | `metro` | ticket machine style: metro, japanese, or vintage |
| `-width width` |  | overall width in meters (0 uses style default) |

## kiln gen mesh tiki

Generate procedural tropical island carved tiki idol statue, bamboo tiki torch stand, and beachfront tiki hut bar GLBs.

```sh
kiln gen mesh tiki [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall target depth in meters (0 uses style default) |
| `-height height` |  | overall target height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing fire-bowl eyes, torch flame, or cabana string bulbs |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for carving and detail variation |
| `-style style` | `idol` | tiki prop style: idol, torch, or bar |
| `-width width` |  | overall target width in meters (0 uses style default) |

## kiln gen mesh tollbooth

Generate procedural highway toll plaza booth, automated ETC/coin-basket lane, and customs inspection booth GLBs.

```sh
kiln gen mesh tollbooth [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` |  | overall canopy roof height along Y in meters (0 uses style default; range 3.2..10.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall longitudinal island/lane length along Z in meters (0 uses style default; range 4.0..24.0) |
| `-lit` | `true` | enable glowing green arrow / red X lane signal, fare LED readout, and canopy lights |
| `-material material` | `standard` | surface material preset: standard, weathered, stainless, or industrial |
| `-o file` |  | output GLB file (required) |
| `-open fraction` | `0.25` | lane barrier boom-arm opening fraction in \[0.0, 1.0\] (0 = closed, 1 = raised) |
| `-seed seed` | `1` | deterministic PRNG seed for fare readout and fixture variation |
| `-style style` | `highway` | toll booth style: highway, automated, or customs |
| `-width width` |  | overall canopy and lane width along X in meters (0 uses style default; range 3.0..14.0) |

## kiln gen mesh torch

Generate procedural dungeon wall sconce, handheld wood, iron cage brazier, tiki, and arcane crystal torches with optional emissive flame and wall bracket.

```sh
kiln gen mesh torch [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bracket` | `true` | add wrought-iron wall mounting plate and ring holder (defaults true for sconce and cage, false for others unless set) |
| `-flame-color #RRGGBB` | `#ff7b1c` | emissive flame/crystal sRGB #RRGGBB base color |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | torch shaft length in metres (0 uses style default: 0.65m, or 1.5m for tiki) |
| `-lit` | `true` | generate sculpted emissive flame or glowing crystal submesh |
| `-metal-color #RRGGBB` | `#3b3e42` | iron/metal fittings sRGB #RRGGBB base color |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic seed for organic flame and wood variation |
| `-style style` | `sconce` | torch style: sconce, handheld, cage, tiki, or arcane; kiln gen mesh torchwall is the full version of sconce |
| `-wood-color #RRGGBB` | `#5c3a21` | wood shaft sRGB #RRGGBB base color |

## kiln gen mesh torchwall

Generate procedural RPG dungeon wall torch sconce GLBs (dungeon, gothic, dwarven).

```sh
kiln gen mesh torchwall [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | target sconce depth in meters along Z (0 uses style default) |
| `-height height` |  | target sconce height in meters along Y (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing multi-layer sculpted flame and hot ember core |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for flame, ember, and forging variation |
| `-style style` | `dungeon` | wall torch sconce style: dungeon, gothic, dwarven |
| `-width width` |  | target sconce width in meters along X (0 uses style default) |

## kiln gen mesh torii

Generate procedural Japanese Shinto Torii gate landmark GLBs (myojin, shinmei, ryobu, stone, corridor, ruined).

```sh
kiln gen mesh torii [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-count gates` | `1` | number of sequential gates (1..6; corridor defaults to 5) |
| `-finish finish` |  | material finish: vermilion, cedar, stone, mossy, or dark (default: style finish) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lanterns` |  | include flanking stone toro lanterns (stone defaults to true unless set) |
| `-o file` |  | output GLB file (required) |
| `-rope` | `true` | include braided shimenawa rope and white paper shide (shinmei defaults to false unless set) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for weathering and organic variation |
| `-style style` | `myojin` | torii style: myojin, shinmei, ryobu, stone, corridor, or ruined |

## kiln gen mesh torpedo

Generate procedural submarine torpedo, stowage rack, triple-tube deck launcher, and sci-fi photon torpedo GLBs (ww2, modern, rack, launcher, mini, photon).

```sh
kiln gen mesh torpedo [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cradle` | `true` | include wheeled loading dolly or magnetic cradle |
| `-finish finish` |  | surface finish: naval, olive, black, brass, or scifi (empty uses style default) |
| `-fins fins` | `4` | number of stabilizer fins (4 or 6) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform world scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for hardware and banding variation |
| `-style style` | `ww2` | torpedo style: ww2, modern, rack, launcher, mini, or photon; kiln gen mesh torpedorack is the full version of rack |

## kiln gen mesh torpedorack

Generate procedural submarine torpedo storage rack, loading cradle, and photon torpedo magazine bay GLBs (wwii, modern, scifi).

```sh
kiln gen mesh torpedorack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clamps` | `true` | include hinged cradle retaining clamps, bolts, and saddle liners |
| `-height height` |  | overall rack height in meters (0 uses style/tier default) |
| `-hoist` | `true` | include overhead hoist rail, trolley, winch drum, and lifting slings |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall rack length in meters (0 uses style default) |
| `-loading state` | `stowed` | loading state: stowed, loading, or ready |
| `-material preset` | `auto` | material preset: auto, naval-steel, olive-drab, weathered-iron, stealth-grey, or titanium-holo |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for mechanical variation |
| `-slots slots` | `2` | number of horizontal torpedo slots per tier (1..4) |
| `-style style` | `wwii` | torpedo rack style: wwii, modern, or scifi |
| `-tiers tiers` | `2` | number of vertical storage tiers (1..4) |
| `-torpedoes torpedoes` | `-1` | number of loaded torpedoes (-1 fills all slots, 0..tiers\*slots) |
| `-width width` |  | overall rack bay width in meters (0 uses style/slot default) |

## kiln gen mesh totem

Generate procedural 3D carved totem pole and shamanic spirit ward GLBs (cedar, shaman, stone).

```sh
kiln gen mesh totem [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.8` | base pole depth in meters (> 0) |
| `-height height` | `4.2` | overall totem height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for carving and ornament variation |
| `-style style` | `cedar` | totem style: cedar, shaman, or stone |
| `-tiers tiers` | `3` | number of stacked carved guardian tiers (2..5) |
| `-width width` | `0.8` | base pole width in meters (> 0) |
| `-wings` | `true` | include crowning wings, horns, or ceremonial headdress |

## kiln gen mesh tower

Generate a procedural castle, watchtower, wizard spire, lighthouse, or sci-fi guard tower GLB.

```sh
kiln gen mesh tower [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color #RRGGBB` |  | optional trim/accent sRGB #RRGGBB material colour override |
| `-height metres` | `8` | total tower height in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-merlons int` | `10` | number of battlement merlons around the castle parapet in \[6, 24\] |
| `-o file` |  | output GLB file (required) |
| `-radius metres` | `2` | base tower radius in metres (> 0) |
| `-roof` | `true` | add conical/pitched/domed roof cap; false leaves open battlement or lookout deck |
| `-roof-color #RRGGBB` |  | optional roof sRGB #RRGGBB material colour override |
| `-seed seed` | `1` | deterministic seed for organic architectural variation |
| `-style style` | `castle` | tower style: castle, watchtower, wizard, lighthouse, or scifi; kiln gen mesh watchtower is the full version of watchtower |
| `-wall-color #RRGGBB` |  | optional wall sRGB #RRGGBB material colour override |

## kiln gen mesh towtruck

Generate procedural flatbed rollback car-carrier, hook-and-chain A-frame wrecker, and wheel-lift repo tow truck GLBs (rollback, wrecker, wheellift).

```sh
kiln gen mesh towtruck [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-deploy deployment` |  | bed tilt, boom lift, or wheel-lift stinger deployment fraction in \[0, 1\] |
| `-depth depth` |  | overall Z-axis depth in meters (0 uses style default) |
| `-height height` |  | overall Y-axis height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive headlights, taillights, and rooftop amber LED lightbar |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle structural variation |
| `-style style` | `rollback` | tow truck style: rollback, wrecker, or wheellift |
| `-width width` |  | overall X-axis width in meters (0 uses style default) |

## kiln gen mesh track

Generate procedural modular railway track, minecart rail, tramway, buffer stop, and monorail guideway GLBs.

```sh
kiln gen mesh track [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-ballast` | `true` | include trapezoidal gravel ballast embankment bed (default true for railroad/bumper, false for others) |
| `-ballast-color color` |  | ballast/slab base color in #RRGGBB hex (empty uses style default) |
| `-curve angle` |  | horizontal bend arc angle in degrees (-90..90) |
| `-gauge gauge` |  | rail gauge spacing in meters (0 uses style default: 1.435 standard, 0.75 minecart, 0.85 monorail) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `6` | track segment arc length in meters (1.0..40.0) |
| `-lit` | `true` | include emissive alignment guide strips on monorail guideway (default true for monorail, false for others) |
| `-o file` |  | output GLB file (required) |
| `-rail-color color` |  | steel rail base color in #RRGGBB hex (empty uses style default) |
| `-style style` | `railroad` | track style: railroad, minecart, tram, bumper, or monorail; kiln gen mesh trainbuffer is the full version of bumper |
| `-tie-color color` |  | sleeper/tie or beam base color in #RRGGBB hex (empty uses style default) |

## kiln gen mesh tractor

Generate procedural agricultural tractor GLBs (farm, vintage, articulated, tracked, loader, modern, open-station, prairie).

```sh
kiln gen mesh tractor [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cab` | `true` | include enclosed glazed operator cab (false uses open ROPS station) |
| `-front-wheel-radius radius` |  | front tire or track pod radius in meters (0 uses style default) |
| `-glass-color color` |  | cab glass tint color in #RRGGBB hex (empty uses style default) |
| `-height height` |  | overall tractor height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall tractor length in meters (0 uses style default) |
| `-light-color color` |  | emissive work light color in #RRGGBB hex (empty uses style default) |
| `-lit` |  | with -style modern, open-station or prairie, light the headlights, cab roof floodlights and amber warning beacon |
| `-loader-lift lift` | `0.25` | front loader arm lift fraction in \[0, 1\] for loader style |
| `-o file` |  | output GLB file (required) |
| `-paint-color color` |  | body paint color in #RRGGBB hex (empty uses style default) |
| `-rear-wheel-radius radius` |  | rear tire or track pod radius in meters (0 uses style default) |
| `-rim-color color` |  | wheel rim and grille color in #RRGGBB hex (empty uses style default) |
| `-seed seed` | `1` | deterministic PRNG seed for tread and detail variation |
| `-segments segments` | `24` | radial wheel and cylinder segments (8..64) |
| `-steer angle` |  | with -style modern, open-station or prairie, front wheel or articulated pivot steering angle in degrees (-30 to 30) |
| `-style style` | `farm` | tractor style: farm, vintage, articulated, tracked, or loader, or modern, open-station, or prairie for the modern glazed-cab row-crop tractor, 1950s open-station tractor and articulated dual-wheel prairie tractor, which take -steer and -lit and default to 2.55 x 4.60 x 3.10 m |
| `-tire-color color` |  | rubber tire and chassis color in #RRGGBB hex (empty uses style default) |
| `-width width` |  | overall tractor width in meters (0 uses style default) |

## kiln gen mesh trafficcone

Generate procedural highway traffic cone, roadwork bollard drum, and airport runway safety cone GLBs.

```sh
kiln gen mesh trafficcone [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base shape` |  | weighted base shape: square or octagonal (default: style default) |
| `-base-width width` | `0.38` | weighted base footprint width in meters (0.24..0.85) |
| `-height height` | `0.75` | overall cone or drum height in meters (0.35..1.50) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` |  | enable emissive flashing amber LED topper or runway strobe beacon |
| `-material preset` |  | material preset: orange, lime, blue, weathered, or aviation (default: style default) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for micro-alignment variation |
| `-stack int` | `1` | number of nested cones for cone style (1..5) |
| `-style style` | `cone` | traffic cone style: cone, drum, or runway |

## kiln gen mesh trafficlight

Generate procedural urban traffic signal mast-arm, pedestrian crosswalk, European post, railroad crossing, racing gantry, and cyberpunk pylon GLBs.

```sh
kiln gen mesh trafficlight [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-arm-len length` | `5.5` | cantilever mast-arm, gate, or gantry span length in meters (1.0..15.0) |
| `-color color` |  | housing/finish color scheme: yellow, black, galvanized, green, or cyber (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-ped` | `true` | include lower pedestrian crosswalk signal box and push-button where applicable |
| `-scale scale` | `1` | uniform output scale multiplier (0.05..20.0) |
| `-seed seed` | `1` | deterministic PRNG seed for hardware and detail variation |
| `-state state` | `green` | active lamp state: red, yellow, green, or off |
| `-style style` | `mastarm` | signal style: mastarm, pedestrian, european, railroad, racing, or cyber |

## kiln gen mesh train

Generate rail vehicles: a minecart, locomotive, boxcar, flatcar, tram and monorail with bogie and axle nodes and coupler sockets, or a steel boxcar, streetcar, steam, metro and bullet train in one piece.

```sh
kiln gen mesh train [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color #RRGGBB` |  | primary carbody sRGB #RRGGBB color (empty uses the type's default); for the one-piece types |
| `-cargo mode` | `ore` | cargo load mode for minecart and flatcar: ore, coal, gems, empty; for the articulated types |
| `-gauge meters` |  | track gauge in meters (0 = auto: 0.6m narrow mining gauge for minecart, 1.435m standard gauge for others); for the articulated types |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | car length in metres (0 uses the type's default, around 11.0m); for the one-piece types |
| `-lit` | `true` | illuminate front headlamp and passenger cabin windows; for the one-piece types |
| `-o .glb` |  | output .glb file (required) |
| `-scale factor` | `1` | uniform scale factor applied to the rail vehicle; for the articulated types |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations; for the articulated types |
| `-theme theme` | `industrial` | material theme: industrial, vintage, scifi, rusty; for the articulated types |
| `-trim-color #RRGGBB` |  | trim, brass, or livery stripe sRGB #RRGGBB color (empty uses the type's default); for the one-piece types |
| `-type type` | `locomotive` | rail vehicle type: articulated minecart, locomotive, boxcar, flatcar, tram, monorail; in one piece steel-boxcar, streetcar, steam, metro, bullet (kiln gen mesh tramcar is a fuller streetcar) |
| `-wheel-color #RRGGBB` |  | bogie, wheel, and underframe sRGB #RRGGBB color (empty uses the type's default); for the one-piece types |

## kiln gen mesh trainbuffer

Generate procedural European steel rail buffer stop, heavy hydraulic terminal bumper, and wooden timber bump-post GLBs.

```sh
kiln gen mesh trainbuffer [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `3.4` | track bed depth in meters along Z (1.6..8.0) |
| `-gauge gauge` | `1.435` | rail gauge spacing in meters (0.6..2.2; standard 1.435) |
| `-height height` | `1.25` | buffer stop height in meters above track bed (0.7..2.6) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lamp` | `true` | include emissive red end-of-track marker lamp and stop sign |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for ballast and weathering variation |
| `-style style` | `steel` | buffer stop style: steel, hydraulic, or timber |
| `-width width` | `2.6` | track bed and sleeper width in meters (1.4..5.0) |

## kiln gen mesh tramcar

Generate procedural electric street tramcar GLBs with roof pantographs, bogies, doors, and destination headsigns (modern, lisbon, doubledeck).

```sh
kiln gen mesh tramcar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` | `13.5` | overall tramcar length along the track in metres (> 0) |
| `-height metres` | `3.85` | overall tramcar height including roof pantograph in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive headlights, taillights, LED destination headsign, and cabin interior glow |
| `-o .glb` |  | output .glb file (required) |
| `-open fraction` |  | open fraction, 0 or 1: slide or fold passenger doors open to expose boarding steps and cabin interior |
| `-seed seed` | `1` | deterministic PRNG seed for livery and equipment variation |
| `-style style` | `modern` | tramcar style: modern, lisbon, or doubledeck |
| `-width metres` | `2.45` | overall tramcar width in metres (> 0) |

## kiln gen mesh trampoline

Generate procedural backyard, Olympic, park, rebounder, water, and octagonal trampoline GLBs.

```sh
kiln gen mesh trampoline [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-ladder` | `true` | include access ladder or boarding step |
| `-net` | `true` | include safety enclosure net and poles |
| `-o file` |  | output GLB file (required) |
| `-pad-color color` | `blue` | vinyl spring pad color: blue, green, red, black, or yellow |
| `-radius radius` |  | mat/frame radius in meters (0 uses style default, valid range 0.35..8.0) |
| `-seed seed` | `1` | deterministic PRNG seed for spring phase and weave variation |
| `-springs springs` |  | visible radial springs count (0 uses style default, valid range 8..120) |
| `-style style` | `backyard` | trampoline style: backyard, olympic, park, rebounder, water, or octagon |

## kiln gen mesh trap

Generate procedural articulated game dungeon traps and interactive mechanisms.

```sh
kiln gen mesh trap [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-armed state` | `0.5` | mechanism preview state in \[0, 1\] driving the movable glTF node transform |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scale factor` | `1` | uniform scale factor applied to the trap |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-theme theme` | `dungeon` | material theme: dungeon, temple, scifi, or industrial |
| `-type type` | `spike-trap` | trap type: spike-trap, pendulum-axe, pressure-plate, portcullis, lever-switch, dart-wall, flame-grate, or spinning-blade |

## kiln gen mesh trapdoor

Generate procedural floor trapdoor and escape hatch GLBs (cellar, pit, bunker).

```sh
kiln gen mesh trapdoor [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.2` | outer frame depth in meters (> 0) |
| `-height height` | `0.55` | curb and shaft height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | door opening fraction in \[0, 1\] |
| `-seed seed` | `1` | deterministic PRNG seed for masonry and plank variation |
| `-style style` | `cellar` | trapdoor style: cellar, pit, or bunker |
| `-width width` | `1.2` | outer frame width in meters (> 0) |

## kiln gen mesh trashcan

Generate procedural urban trash can and dumpster prop GLBs (metal, dumpster, wheelie, park, office).

```sh
kiln gen mesh trashcan [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` |  | optional body color override in #RRGGBB hex |
| `-height height` |  | optional overall height override in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lid` | `true` | include lid on metal, dumpster, and wheelie styles |
| `-lid-color color` |  | optional lid or accent color override in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-open-angle angle` |  | lid hinge opening angle in degrees (0..120) |
| `-seed seed` |  | deterministic seed for subtle prop variation |
| `-style style` | `metal` | container style: metal, dumpster, wheelie, park, or office |

## kiln gen mesh trawler

Generate procedural North Atlantic stern trawler, Gulf shrimp outrigger boat, and weathered wooden coastal trawler GLBs.

```sh
kiln gen mesh trawler [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-booms factor` | `0.7` | outrigger or derrick boom deployment factor in \[0.0, 1.0\] |
| `-depth metres` | `14.5` | trawler overall length along Z in metres in \[6.5, 36.0\] |
| `-height metres` | `6.2` | trawler overall height from keel to masthead in metres in \[3.2, 16.0\] |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate wheelhouse windows, deck floodlights, and mast navigation lights |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for deck crates, fenders, and buoy variation |
| `-style style` | `stern` | trawler style: stern, shrimp, or wooden |
| `-width metres` | `5.4` | trawler hull beam width along X in metres in \[2.5, 14.0\] |

## kiln gen mesh treadmill

Generate procedural commercial treadmill, curved runner, folding treadmill, VR treadmill, rower, and elliptical GLBs.

```sh
kiln gen mesh treadmill [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bottle` |  | include sport water bottle and draped gym towel accent |
| `-console` | `true` | include display console and telemetry screen |
| `-finish finish` | `charcoal` | frame finish: charcoal, silver, red, or cyber |
| `-incline degrees` |  | deck incline angle in degrees (0..15) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle mechanical variations |
| `-style style` | `commercial` | cardio machine style: commercial, curved, folding, vr, rower, or elliptical; kiln gen mesh vrmachine is the full version of vr |

## kiln gen mesh treasurechest

Generate procedural RPG pirate, royal, and boss treasure chest GLBs with overflowing gold, chalices, and gems.

```sh
kiln gen mesh treasurechest [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | chest body depth in meters (0 uses style default; range 0.3..10.0) |
| `-height height` |  | closed chest height in meters (0 uses style default; range 0.3..10.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive glow on arcane gemstones and boss runes |
| `-o file` |  | output GLB file (required) |
| `-open ratio` | `0.7` | hinged lid opening ratio (0.0 closed .. 1.0 wide open at 95 deg) |
| `-seed seed` | `1` | deterministic PRNG seed for coin stacks, chalices, and gems |
| `-style style` | `pirate` | treasure chest style: pirate, royal, or boss |
| `-width width` |  | chest body width in meters (0 uses style default; range 0.3..10.0) |

## kiln gen mesh treasurepile

Generate procedural dragon gold hoard, pirate treasure cave pile, bullion stack, relic cluster, and cursed treasure mound GLBs.

```sh
kiln gen mesh treasurepile [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chalices chalices` | `3` | number of golden chalices or goblets (0..6) |
| `-chest` |  | include a half-buried open treasure chest |
| `-gems gemstones` | `12` | number of faceted gemstones (4..24) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-radius radius` |  | mound spread radius in meters (0 selects style default) |
| `-scale scale` | `1` | uniform output scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for scatter and prop placement |
| `-style style` | `hoard` | treasure pile style: hoard, pirate, bullion, relics, small, or cursed |

## kiln gen mesh trebuchet

Generate procedural medieval and fantasy trebuchet siege engine GLBs (counterweight, warwolf, traction, rampart, arcane).

```sh
kiln gen mesh trebuchet [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-arm-angle degrees` | `25` | throwing arm pose degrees \[-45, 75\] |
| `-height height` | `4.8` | overall frame height in meters \[1.5, 40\] |
| `-iron-color color` |  | forged iron or gilded bronze hardware color in #RRGGBB hex (default depends on style) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `5.6` | overall chassis length in meters \[1.5, 40\] |
| `-o file` |  | output GLB file (required) |
| `-rope-color color` |  | hemp rope sling and cordage color in #RRGGBB hex (default depends on style) |
| `-seed seed` | `1` | deterministic PRNG seed for stone faceting and detail variation |
| `-segments segments` | `16` | radial segments for wheels, axles, ropes, and projectiles \[6, 48\] |
| `-stone-color color` |  | stone boulder or arcane crystal color in #RRGGBB hex (default depends on style) |
| `-style style` | `counterweight` | trebuchet style: counterweight, warwolf, traction, rampart, or arcane |
| `-wheel-radius radius` | `0.55` | transport wheel radius in meters \[0.15, 2.5\] |
| `-width width` | `2.8` | overall frame width in meters \[0.8, 25\] |
| `-wood-color color` |  | timber frame and beam color in #RRGGBB hex (default depends on style) |

## kiln gen mesh tree

Generate a tree with optional wind weights, its foliage leaf cards on branching bark (oak, pine, birch, dead, bush) or solid low-poly crowns (palm, deadwood, pine, oak, birch).

```sh
kiln gen mesh tree [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bark-color #rrggbb` |  | bark material base sRGB #rrggbb color (empty uses style default) |
| `-branches N` |  | primary child branch count N (1-64; 0 uses style default); for -build cards |
| `-build build` |  | foliage build: cards, leaf cards on branches, or solid, closed low-poly crowns (default cards where the style has them) |
| `-crown-radius radius` | `1.6` | foliage crown radius in meters (> 0); for -build solid |
| `-gnarl factor` |  | branch curvature and organic jitter factor (>= 0; omit for style default); for -build cards |
| `-height metres` |  | tree height in metres (0 uses the style's default; 5 for -build solid) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-leaf-color #rrggbb` |  | foliage material base sRGB #rrggbb color (empty uses style default) |
| `-leaf-density multiplier` |  | foliage leaf-card density multiplier (>= 0, 0 strips leaves; omit for style default); for -build cards |
| `-leaf-size metres` |  | leaf card size in metres (0 scales with style and height); for -build cards |
| `-levels N` |  | branching recursion depth N (1-4; 0 uses style default); for -build cards |
| `-o .glb` |  | output .glb file (required) |
| `-seed seed` | `42` | deterministic RNG seed |
| `-style style` | `oak` | tree style: oak, pine, birch, dead, bush, or with solid foliage pine, oak, palm, birch, deadwood |
| `-trunk-radius metres` |  | base trunk radius in metres (0 scales with style and height; 0.2 for -build solid) |
| `-wind-colors` |  | write wind-sway weights into COLOR\_0 (R=height, G=branch bend, B=flutter phase; R=height, G=flutter for -build solid), which viewers multiply into the base color |

## kiln gen mesh trellis

Generate procedural garden rose-vine trellis arch, vineyard grape trellis row, and cedar planter wall trellis GLBs.

```sh
kiln gen mesh trellis [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall trellis depth in meters (0 uses style default; 0.2..10.0) |
| `-height height` |  | overall trellis height in meters (0 uses style default; 0.8..12.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for vine, leaf, and bloom variation |
| `-style style` | `arch` | trellis style: arch, vineyard, or wall |
| `-vines` | `true` | include climbing woody vines, foliage clusters, and roses or grape clusters |
| `-width width` |  | overall trellis width in meters (0 uses style default; 0.4..20.0) |

## kiln gen mesh truck

Generate procedural commercial and utility trucks (pickup, semi, dump, military, fire) as multi-material PBR GLB.

```sh
kiln gen mesh truck [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bed-angle angle` |  | dump bed tilt angle in degrees in \[0, 45\] (used by dump style) |
| `-body-color #RRGGBB` |  | painted cab/body material sRGB #RRGGBB base color (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall truck length in metres (0 uses style default: 5.4m pickup, 7.2m semi/dump/military, 8.5m fire) |
| `-lit` | `true` | illuminate headlights, taillights, and fire-truck emergency lightbar |
| `-o file` |  | output GLB file (required) |
| `-style style` | `pickup` | truck style: pickup, semi, dump, military, or fire |
| `-trim-color #RRGGBB` |  | chrome/steel trim material sRGB #RRGGBB base color (empty uses style default) |
| `-wheel-color #RRGGBB` |  | rubber tire material sRGB #RRGGBB base color (empty uses default dark rubber) |

## kiln gen mesh trumpet

Generate procedural brass trumpet, herald fanfare trumpet, cavalry bugle, French horn, and flugelhorn GLBs (jazz, herald, bugle, frenchhorn, flugelhorn).

```sh
kiln gen mesh trumpet [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-banner` | `true` | attach hanging embroidered heraldic banner on herald style |
| `-banner-color color` | `#9e1b24` | heraldic cloth banner color in #RRGGBB hex |
| `-bell-radius radius` | `0.062` | flared acoustic bell rim radius in meters (> 0) |
| `-brass-color color` | `#d8a638` | polished golden brass tubing and bell color in #RRGGBB hex |
| `-cord-color color` | `#b2222c` | braided cavalry bugle cord and tassel color in #RRGGBB hex |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `0.48` | nominal instrument length in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-pearl-color color` | `#f2efe8` | mother-of-pearl valve button inlay color in #RRGGBB hex |
| `-scale scale` | `1` | overall uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle hardware and cloth variation |
| `-segments segments` | `20` | radial tube and lathe segments (8..64) |
| `-silver-color color` | `#d8dce2` | silver-plated body, chrome slide, and mouthpiece color in #RRGGBB hex |
| `-style style` | `jazz` | trumpet style: jazz, herald, bugle, frenchhorn, or flugelhorn |
| `-valves valves` | `3` | number of piston or rotary valves (0..4) |

## kiln gen mesh tugboat

Generate procedural tugboat and river pushboat GLBs (harbor, steam, pushboat).

```sh
kiln gen mesh tugboat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `13.5` | overall hull length (depth) in meters (3..100) |
| `-fenders` | `true` | include bow rubber pudding bumper and hanging side tire fenders |
| `-height height` | `6.8` | overall vessel height in meters (1.8..50) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing bridge searchlight, wheelhouse interior, and navigation lights |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for fender wear, towline coils, and deck gear |
| `-style style` | `harbor` | tugboat style: harbor, steam, or pushboat |
| `-width width` | `4.6` | hull beam width in meters (1.5..40) |

## kiln gen mesh tunnel

Generate procedural modular timber mineshaft, brick sewer, metro tube, highway road, and sci-fi corridor tunnel GLBs.

```sh
kiln gen mesh tunnel [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-glow-color color` |  | emissive light fixture color in #RRGGBB hex (empty uses style default) |
| `-height height` | `3.2` | tunnel interior height along Y in meters (1.8..16.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `6` | tunnel module length along Z in meters (1.0..40.0) |
| `-lit` | `true` | include glowing emissive ceiling or wall light fixtures |
| `-o file` |  | output GLB file (required) |
| `-rib-color color` |  | structural rib/timber/steel color in #RRGGBB hex (empty uses style default) |
| `-ribs ribs` | `4` | number of structural arch or timber support ribs along length (2..12) |
| `-style style` | `mine` | tunnel style: mine, sewer, metro, highway, or scifi |
| `-wall-color color` |  | primary wall/vault base color in #RRGGBB hex (empty uses style default) |
| `-width width` | `3.6` | tunnel interior width along X in meters (1.5..20.0) |

## kiln gen mesh turbinejet

Generate procedural aircraft and sci-fi jet turbine engine GLBs (turbofan, fighter, plasma).

```sh
kiln gen mesh turbinejet [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blades count` | `18` | compressor fan blade count (6..48) |
| `-diameter diameter` |  | nacelle outer diameter in meters (0 uses style default; or 0.4..8.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | engine length in meters (0 uses style default; or 1.0..18.0) |
| `-lit` |  | enable glowing afterburner or plasma exhaust core |
| `-material preset` | `default` | material preset: default, airline, stealth, titanium, weathered, or scifi |
| `-mount structure` | `pylon` | mounting structure: pylon or stand |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for plumbing, fasteners, and trim variation |
| `-style style` | `turbofan` | engine style: turbofan, fighter, or plasma |

## kiln gen mesh turnstile

Generate procedural subway, speedgate, full-height, vintage, stadium, and cyber turnstile GLBs.

```sh
kiln gen mesh turnstile [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | cabinet housing finish: steel, dark, brass, yellow, or cyber (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lanes lanes` | `1` | number of side-by-side passage lanes (1..4) |
| `-lit` | `true` | include emissive green/red lane status arrows and contactless card pad glow |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | open fraction, 0 or 1: retract speedgate wings / cyber barriers and show green go status |
| `-scale scale` | `1` | uniform scale multiplier (0.1..10.0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle rotor angle and detail variation |
| `-style style` | `subway` | turnstile style: subway, speedgate, fullheight, vintage, stadium, or cyber |

## kiln gen mesh turret

Generate turrets: gun, missile, radar, shield, laser and flak emplacements with yaw, pitch and muzzle nodes a game turns, or sentry, gatling, missile, laser and Tesla coil turrets in one piece.

```sh
kiln gen mesh turret [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-elev degrees` |  | aim degrees upward, on the turret\_pitch node of an articulated type (-30..60 for the one-piece types, 5 by default) |
| `-glow-color color` |  | emissive sensor and energy core color in #RRGGBB hex (default: the type's own); for the one-piece types |
| `-height height` | `1.65` | overall turret height in meters (0.40..12); for the one-piece types |
| `-hull-color color` |  | armored hull color in #RRGGBB hex (default: the type's own); for the one-piece types |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate emissive sensor eye, laser core, and Tesla discharge orb; for the one-piece types |
| `-metal-color color` |  | gunmetal barrel and mechanical color in #RRGGBB hex (default: the type's own); for the one-piece types |
| `-o .glb` |  | output .glb file (required) |
| `-scale factor` | `1` | uniform scale factor applied to the turret; for the articulated types |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-theme theme` | `military` | faction material theme: military, scifi, industrial, alien, stealth; for the articulated types |
| `-type type` | `gun-turret` | turret type: articulated gun-turret, missile-pod, radar-dish, shield-generator, laser-pylon, flak-cannon; in one piece sentry, gatling, missile, laser, tesla |
| `-yaw degrees` |  | aim degrees around +Y, on the turret\_yaw node of an articulated type (-180..180 for the one-piece types) |

## kiln gen mesh turretgun

Generate procedural automated sentry turret, twin autocannon emplacement, and plasma defense turret GLBs.

```sh
kiln gen mesh turretgun [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `1.35` | overall footprint depth in meters (0.25..20) |
| `-elev angle` | `5` | weapon elevation angle in degrees (-25..55) |
| `-height height` | `1.45` | overall turret height in meters (0.25..20) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for mechanical variation |
| `-style style` | `sentry` | turret style: sentry, autocannon, or plasma |
| `-width width` | `1.1` | overall footprint width in meters (0.25..20) |
| `-yaw angle` |  | turret head horizontal aim angle in degrees (-180..180) |

## kiln gen mesh typewriter

Generate procedural vintage mechanical and electric typewriter prop GLBs (classic, portable, noir, electric, brass, weathered).

```sh
kiln gen mesh typewriter [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-carriage offset` |  | horizontal carriage slide offset (-1.0..1.0) |
| `-color color` |  | body finish color: black, mint, red, cream, brass, or weathered (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-paper` | `true` | include fed paper sheet curling out of the platen roller |
| `-ribbon` |  | include adjacent spare ink-ribbon tin |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle prop variation |
| `-style style` | `classic` | typewriter style: classic, portable, noir, electric, brass, or weathered |

## kiln gen mesh ufo

Generate procedural flying saucer, alien scout craft, tripod walker, abduction disk, and mothership GLBs (saucer, scout, abductor, tripod, mothership).

```sh
kiln gen mesh ufo [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` | `#2d333d` | dark mechanical trim, vents, and strut color in #RRGGBB hex |
| `-beam-height height` | `4.5` | abduction tractor-beam cone height in meters (>= 0) |
| `-dome-color color` | `#3a6b8c` | glossy tinted cupola dome color in #RRGGBB hex |
| `-dome-radius radius` | `1.25` | upper cupola dome radius in meters (> 0) |
| `-glow-color color` | `#48ff9c` | emissive rim lights, visor, tractor beam, and reactor color in #RRGGBB hex |
| `-height height` | `1.35` | overall craft body height in meters (> 0) |
| `-hull-color color` | `#b6c0cc` | brushed metallic alien alloy hull color in #RRGGBB hex |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-leg-count count` | `3` | number of landing pods, tripod legs, or hangar bays count (2..8) |
| `-lights-count lights` | `12` | number of rim viewport lights (0..64) |
| `-o file` |  | output GLB file (required) |
| `-radius radius` | `3.2` | outer hull radius in meters (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle structural variation |
| `-segments segments` | `32` | radial lathe segments (8..64) |
| `-style style` | `saucer` | UFO style: saucer, scout, abductor, tripod, or mothership |

## kiln gen mesh valve

Generate procedural industrial pipe gate-valve, refinery manifold, brass bulkhead valve, ball valve, wellhead tree, and puzzle console GLBs (gate, manifold, brass, ball, christmas, puzzle).

```sh
kiln gen mesh valve [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | handwheel and finish color: red, yellow, blue, brass, or rusted (empty uses style default) |
| `-flanges` | `true` | include bolted pipe mating flanges |
| `-gauge` | `true` | include brass dial pressure gauge |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform prop scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for bolt rotation, gauge needles, and detail variation |
| `-spokes spokes` | `5` | number of handwheel spokes (4..6) |
| `-style style` | `gate` | valve style: gate, manifold, brass, ball, christmas, or puzzle; kiln gen mesh wellhead is the full version of christmas |

## kiln gen mesh vanity

Generate procedural Victorian boudoir, Hollywood backstage, and Art-Deco dressing vanity table GLBs.

```sh
kiln gen mesh vanity [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | vanity desk depth in meters (0 uses style default) |
| `-height height` |  | total vanity height including mirror in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing perimeter makeup bulbs or table lamps |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for tabletop prop placement variation |
| `-stool` | `true` | include matching cushioned vanity stool tucked in front |
| `-style style` | `victorian` | vanity style: victorian, backstage, or artdeco |
| `-width width` |  | vanity desk width in meters (0 uses style default) |

## kiln gen mesh vehicle

Generate procedural hard-surface game vehicles or a full 5-vehicle kit.

```sh
kiln gen mesh vehicle [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color #rrggbb` | `#d96b27` | accent material base sRGB #rrggbb color |
| `-emissive-color #rrggbb` | `#33ddff` | emissive material base sRGB #rrggbb color |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required for single-vehicle export) |
| `-out-dir directory` |  | output directory for -type kit batch export |
| `-primary-color #rrggbb` | `#4a6480` | hull material base sRGB #rrggbb color |
| `-scale factor` | `1` | uniform scale factor applied to the vehicle |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type type` | `spaceship` | vehicle type: spaceship, rover, boat, cart, drone, or kit (all 5 vehicles) |

## kiln gen mesh vending

Generate procedural urban/cyberpunk vending machine and kiosk GLBs (drink, snack, retro, kiosk, scifi).

```sh
kiln gen mesh vending [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` | `#d9362e` | painted cabinet body color in #RRGGBB hex |
| `-depth depth` | `0.78` | cabinet depth in meters (> 0) |
| `-glow-color color` | `#66e8ff` | emissive display and marquee color in #RRGGBB hex |
| `-height height` | `1.85` | cabinet height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate emissive display showcase, screen, and marquee |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for shelf item variation |
| `-stocked` | `true` | populate interior shelves with miniature cans or snack boxes |
| `-style style` | `drink` | machine style: drink, snack, retro, kiosk, or scifi; kiln gen mesh vendingdrink is the full version of drink |
| `-trim-color color` | `#242830` | metallic trim, bezel, and chute color in #RRGGBB hex |
| `-width width` | `1.05` | cabinet width in meters (> 0) |

## kiln gen mesh vendingdrink

Generate procedural street drink vending machine GLBs (Japanese illuminated jidohanbaiki, classic American soda dispenser, cyberpunk stim-pack/energy-cell kiosk).

```sh
kiln gen mesh vendingdrink [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional overall depth in metres (0 uses style default) |
| `-height metres` |  | optional overall height in metres (0 uses style default: 1.83m japanese, 1.85m american, 1.98m cyber) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate showcase interior, header marquee, and selection push-buttons |
| `-material preset` | `auto` | cabinet material preset: auto, enamel, retro, stainless, weathered, or neon |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for drink stock, colors, and trim variation |
| `-style style` | `japanese` | vending machine style: japanese, american, or cyber |
| `-width metres` |  | optional overall width in metres (0 uses style default) |

## kiln gen mesh vent

Generate procedural HVAC duct, rooftop exhaust fan, AC unit, wall louver, and turbine air shaft GLBs.

```sh
kiln gen mesh vent [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-body-color color` | `#9aa4ad` | casing material color in #RRGGBB hex |
| `-fan-angle angle` |  | impeller blade rotation angle in degrees |
| `-grille` | `true` | include front slatted vent grille cover on duct |
| `-height height` |  | unit height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | unit length in meters (0 uses style default) |
| `-o file` |  | output GLB file (required) |
| `-style style` | `duct` | vent style: duct, rooftop, acunit, louver, or turbine; kiln gen mesh ventduct is the full version of duct |
| `-trim-color color` | `#383e45` | trim and impeller material color in #RRGGBB hex |
| `-width width` |  | unit width in meters (0 uses style default) |

## kiln gen mesh ventduct

Generate procedural rectangular galvanized ceiling ductwork, spiral-seam exposed loft air ducts with 90-degree elbow, and sci-fi armored bulkhead exhaust shafts with louvered grilles and exhaust fans.

```sh
kiln gen mesh ventduct [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-fan` | `true` | include interior exhaust fan rotor and shroud assembly |
| `-hangers` | `true` | include threaded steel ceiling hanger trapeze brackets |
| `-height height` | `0.48` | duct cross-section height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `3.6` | overall duct run length in meters (> 0) |
| `-lit` | `true` | enable warning beacon and status indicator lights |
| `-material material` | `galvanized` | surface material preset: galvanized, brushed, painted, weathered, or gunmetal (spiral defaults to brushed, scifi defaults to gunmetal) |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | open fraction, 0 or 1: swing hinged access vent cover open for crawlspace entry |
| `-sections sections` | `3` | number of modular flanged duct sections (1..6) |
| `-seed seed` | `1` | deterministic PRNG seed for blade angle and mechanical detail variation |
| `-style style` | `rect` | ventilation duct style: rect, spiral, or scifi |
| `-width width` | `0.72` | duct cross-section width in meters (> 0) |

## kiln gen mesh vfx

Generate real-time game VFX primitive meshes (slash, shockwave, beam, vortex, aura) and weapon-slash, projectile ribbon and shockwave trail meshes.

```sh
kiln gen mesh vfx [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-arc-deg degrees` | `160` | slash and trail sweep angle in degrees in (0, 360\] (slash-arc default 150, claw-swipe 135, shockwave-ring 360) |
| `-blades int` |  | blade count for claw-swipe (default 3) or speed-line fins for thrust-cone (default 4) |
| `-color #rrggbb` | `#44ddff` | sRGB material base and emissive color #rrggbb or #rrggbbaa |
| `-crossed` |  | build beam as a classic 2-card crossed X-beam instead of a tube |
| `-emissive multiplier` | `2` | emissive intensity multiplier (>= 0) |
| `-head-color #rrggbb` | `#66eeff` | trail types: sRGB leading-edge color #rrggbb (alpha 1) of the head-to-tail gradient |
| `-height metres` |  | dome lift for shockwave (default 0), funnel height for vortex (default 2.5), or a trail's rise, thrust length, blade spread or skirt height in metres |
| `-hemi` |  | build aura as a ground hemisphere dome (y >= 0) instead of a full sphere shell |
| `-inner-radius metres` |  | trail types: inner ribbon or cone radius in metres |
| `-jagged amplitude` |  | lightning displacement amplitude in metres along the beam spine |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length metres` |  | beam length in metres along +Z (default 3.0) |
| `-name name` |  | node and material name (defaults to vfx\_\<type>) |
| `-o .glb` |  | output .glb file (required) |
| `-outer-radius metres` |  | trail types: outer ribbon or cone radius in metres |
| `-points x,y,z;...` |  | semicolon-separated x,y,z;... spline waypoints for projectile-ribbon (defaults to a parabolic arc) |
| `-radius metres` |  | primary radius in metres (slash/shockwave/aura default 1.0, beam default 0.15) |
| `-radius-bottom metres` |  | vortex bottom radius in metres (default 0.25) |
| `-radius-top metres` |  | vortex top radius in metres (default 1.0) |
| `-rings N` |  | secondary rings N (vortex default 24, aura 16, tubular beam radial sides 12) |
| `-seed seed` | `1` | deterministic PRNG seed for jagged beam lightning displacement |
| `-segments N` |  | primary subdivisions N (slash/vortex/aura default 32, shockwave 48, beam 24; slash-arc/projectile-ribbon/claw-swipe 32, spin-vortex 64, thrust-cone 24, shockwave-ring 48) |
| `-tail-color #rrggbb` | `#1144ff` | trail types: sRGB trailing-tail color #rrggbb (alpha 0) of the head-to-tail gradient |
| `-taper factor` | `1` | slash tip taper factor in \[0, 1\] (1 tapers both ends to sharp points) |
| `-tilt degrees` |  | trail types: pitch tilt angle around X in degrees |
| `-turns float` |  | spin-vortex helical turns (default 1.5) |
| `-twist-deg degrees` | `360` | vortex spiral twist angle in degrees from bottom to top, or the trails' helical ribbon twist along the sweep (default 0) |
| `-type type` |  | VFX type: the primitives slash, shockwave, beam, vortex or aura, or the trails slash-arc, spin-vortex, thrust-cone, projectile-ribbon, claw-swipe, shockwave-ring (required) |
| `-width metres` |  | blade or ring radial width in metres (slash default 0.35, shockwave default 0.3) |
| `-with-texture` |  | trail types: embed procedural streak/alpha-gradient PNG textures in the GLB |

## kiln gen mesh viaduct

Generate procedural modular viaduct and elevated guideway GLBs (railway, highway, truss, ruined, maglev).

```sh
kiln gen mesh viaduct [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | emissive lamp or maglev track color in #RRGGBB hex (style default if empty) |
| `-curve-angle angle` |  | total horizontal curve angle in degrees (-120..120) |
| `-damage intensity` |  | weathering and fracture intensity (0..1) |
| `-deck-color color` |  | asphalt, ballast, or composite deck color in #RRGGBB hex (style default if empty) |
| `-deck-width width` | `8` | deck width in meters (> 0) |
| `-height height` | `16` | viaduct deck height above ground in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metal-color color` |  | steel rails, trusses, guardrails, and poles color in #RRGGBB hex (style default if empty) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-segments segments` | `16` | arch and curve tessellation segments (6..48) |
| `-span-length meters` | `14` | length of each span in meters (> 0) |
| `-spans spans` | `3` | number of modular spans (1..12) |
| `-stone-color color` |  | masonry or concrete structure color in #RRGGBB hex (style default if empty) |
| `-style style` | `railway` | viaduct style: railway, highway, truss, ruined, or maglev |

## kiln gen mesh vikingboat

Generate procedural Nordic clinker-built Viking drakkar longship, knarr cargo vessel, and karve coastal raider GLBs.

```sh
kiln gen mesh vikingboat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall hull length (depth) in meters (0 = style default) |
| `-height height` |  | midships hull freeboard height in meters (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-oars` | `true` | deploy rowing oars through side oarports |
| `-sails` | `true` | hoist billowing striped square sail (false furls sail on yard) |
| `-seed seed` | `1` | deterministic PRNG seed for shield patterns, sail ripple, and cargo jitter |
| `-shields shields` | `-1` | round Viking shields per side (0..14; -1 = style default) |
| `-style style` | `drakkar` | Viking vessel style: drakkar, knarr, or karve |
| `-width width` |  | overall hull beam width in meters (0 = style default) |

## kiln gen mesh violin

Generate procedural concert violin, viola, cello, double bass, baroque, and electric string instrument GLBs.

```sh
kiln gen mesh violin [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bow` | `true` | include horsehair bow resting beside the instrument |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale factor (0.05..20.0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle wood/peg/bow variation |
| `-stand` |  | include collapsible instrument stand |
| `-strings strings` | `4` | number of strings (4 or 5) |
| `-style style` | `violin` | instrument style: violin, viola, cello, doublebass, baroque, or electric |
| `-varnish finish` | `amber` | varnish finish: amber, crimson, ebony, natural, or sunburst |

## kiln gen mesh volcano

Generate procedural volcano terrain GLBs (stratovolcano, active, shield, island, obsidian).

```sh
kiln gen mesh volcano [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-ash-color color` | `#4a4648` | volcanic ash and scree color in #RRGGBB hex |
| `-base-radius radius` | `20` | outer base radius in meters (> 0) |
| `-crater-depth depth` | `2.8` | summit crater depth in meters (>= 0 and \< height) |
| `-crater-radius radius` | `3.6` | summit crater radius in meters (> 0 and \< base-radius) |
| `-height height` | `12` | summit peak height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lava-color color` | `#ff4d12` | emissive molten lava color in #RRGGBB hex |
| `-lava-flows flows` | `4` | number of radial lava flows or fissures (0..16) |
| `-o file` |  | output GLB file (required) |
| `-rings rings` | `28` | radial terrain rings (6..128) |
| `-rock-color color` | `#2b292c` | dark basalt rock color in #RRGGBB hex |
| `-roughness-amp amplitude` | `0.65` | procedural terrain roughness amplitude in meters (>= 0) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-segments segments` | `48` | angular segments around the cone (12..128) |
| `-style style` | `stratovolcano` | volcano style: stratovolcano, active, shield, island, or obsidian |
| `-water-color color` | `#144a66` | ocean water ring color in #RRGGBB hex (island style) |

## kiln gen mesh vrmachine

Generate procedural cyberpunk neural-dive VR pod chair, omnidirectional VR treadmill rig, and 6-DOF arcade motion simulator cockpit GLBs.

```sh
kiln gen mesh vrmachine [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | target overall depth in meters (0 uses style default) |
| `-height height` |  | target overall height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for cable routing and surface detail variation |
| `-style style` | `chair` | VR rig style: chair, treadmill, or simulator |
| `-theme theme` | `obsidian` | cyberpunk color theme: obsidian, ivory, or arcade |
| `-width width` |  | target overall width in meters (0 uses style default) |

## kiln gen mesh wagon

Generate procedural Conestoga covered, merchant, Romani vardo, prisoner cage, and alchemist peddler wagon GLBs.

```sh
kiln gen mesh wagon [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | trim, crate, barrel, and panel accent color in #RRGGBB hex (empty uses style default) |
| `-canvas-color color` |  | canvas canopy, awning, or curtain color in #RRGGBB hex (empty uses style default) |
| `-cargo` | `true` | include style cargo, lanterns, barrels, chains, and potion props |
| `-height height` |  | overall wagon height in meters (0 uses style default, otherwise 1.0..4.5) |
| `-hoops count` |  | canopy hoop, rib, or bay count (0 uses style default, otherwise 3..12) |
| `-iron-color color` |  | forged iron tire, bar, and hardware color in #RRGGBB hex (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | wagon bed length in meters (0 uses style default, otherwise 1.5..8.0) |
| `-light-color color` |  | emissive lantern, window, and potion color in #RRGGBB hex (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle wheel and prop variation |
| `-segments segments` | `16` | radial cylinder and arch segments (8..48) |
| `-spokes wheel` |  | spokes per wheel (0 uses style default, otherwise 6..20) |
| `-style style` | `covered` | wagon style: covered, merchant, vardo, prisoner, or peddler |
| `-wheel-radius radius` |  | rear spoked wheel radius in meters (0 uses style default, otherwise 0.25..1.2) |
| `-width width` |  | wagon bed width in meters (0 uses style default, otherwise 0.8..3.5) |
| `-wood-color color` |  | timber bed and wheel color in #RRGGBB hex (empty uses style default) |

## kiln gen mesh walkietalkie

Generate procedural tactical, retro CB, military manpack, firefighter, sci-fi, and dual-charger walkie-talkie GLBs.

```sh
kiln gen mesh walkietalkie [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-antenna multiplier` | `1` | antenna length multiplier (0.5..2.0) |
| `-clip` | `true` | include belt clip, backpack bracket, or shoulder speaker-mic |
| `-color color` |  | housing color scheme: black, olive, yellow, retro, or scifi (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-screen` | `true` | enable backlit LCD display and glowing status LEDs |
| `-seed seed` | `1` | deterministic PRNG seed for antenna flex and control variation |
| `-style style` | `tactical` | walkie-talkie style: tactical, retro, manpack, firefighter, scifi, or charger |

## kiln gen mesh warbanner

Generate procedural medieval heraldic war standard, tribal trophy totem banner, and samurai sashimono battle flag GLBs.

```sh
kiln gen mesh warbanner [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.55` | base stand depth in meters (0.25..2.0) |
| `-height height` | `3` | total standard height in meters (1.5..6.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for cloth ripples, battle wear, and trophy variation |
| `-style style` | `heraldic` | war banner style: heraldic, tribal, or samurai |
| `-width width` | `1.1` | overall banner or crossbar width in meters (0.4..3.0) |
| `-wind intensity` | `0.45` | cloth billow and wave intensity (0.0..1.0) |

## kiln gen mesh wardrobe

Generate procedural antique armoire, Victorian mirrored wardrobe, and tactical gear locker GLBs (armoire, victorian, locker).

```sh
kiln gen mesh wardrobe [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | target overall depth in meters (0 uses style default; otherwise 0.3..4.0) |
| `-height height` |  | target overall height in meters (0 uses style default; otherwise 0.8..6.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-open fraction` | `0.25` | hinged double-door opening fraction (0.0 closed .. 1.0 wide open) |
| `-seed seed` | `1` | deterministic PRNG seed for interior garment and prop variation |
| `-style style` | `armoire` | wardrobe style: armoire, victorian, or locker |
| `-width width` |  | target overall width in meters (0 uses style default; otherwise 0.4..6.0) |

## kiln gen mesh warehouse

Generate procedural industrial logistics, brick harbor, Quonset, sawtooth, and sci-fi cargo warehouse GLBs.

```sh
kiln gen mesh warehouse [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | bollard, skylight, and status light color in #RRGGBB hex (defaults to style palette) |
| `-dock-bays bays` | `3` | number of loading or freight bays (1..12) |
| `-door-color color` |  | bay door and shutter color in #RRGGBB hex (defaults to style palette) |
| `-door-open fraction` |  | bay door open fraction (0..1) |
| `-height height` | `7` | main wall height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `24` | building length along X in meters (> 0) |
| `-o file` |  | output GLB file (required) |
| `-roof-color color` |  | roof and rooftop unit color in #RRGGBB hex (defaults to style palette) |
| `-roof-pitch angle` | `22` | roof pitch angle in degrees (5..60) |
| `-seed seed` | `1` | deterministic PRNG seed for rooftop and hardware layout variation |
| `-segments segments` | `24` | curved and cylindrical segments (8..64) |
| `-style style` | `logistics` | warehouse style: logistics, brick, quonset, sawtooth, or scifi |
| `-trim-color color` |  | dock, structural steel, and trim color in #RRGGBB hex (defaults to style palette) |
| `-wall-color color` |  | exterior wall color in #RRGGBB hex (defaults to style palette) |
| `-width width` | `14` | building width along Z in meters (> 0) |

## kiln gen mesh warehousebay

Generate modular industrial warehouse pallet-racking, cantilever rack, and steel mezzanine bay GLBs (pallet, cantilever, mezzanine).

```sh
kiln gen mesh warehousebay [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall bay depth in meters (0 uses style default; range 0.6..12.0) |
| `-fill fill` | `0.75` | cargo fill fraction in \[0.0, 1.0\] (0 = empty rack, 1 = fully loaded) |
| `-height height` |  | overall bay height in meters (0 uses style default; range 2.0..14.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-levels levels` | `3` | number of shelf or arm levels (2..5) |
| `-lit` | `true` | enable overhead LED high-bay strip lighting and illuminated aisle signage |
| `-material preset` | `industrial` | material preset: industrial, galvanized, weathered, or logistics |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for pallet, carton, and pipe bundle variation |
| `-style style` | `pallet` | warehouse bay style: pallet, cantilever, or mezzanine |
| `-width width` |  | overall bay width in meters (0 uses style default; range 1.2..16.0) |

## kiln gen mesh warhammer

Generate procedural medieval, dwarven, Nordic, colossal, paladin, and rack-mounted warhammer GLBs.

```sh
kiln gen mesh warhammer [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` | `steel` | metal finish: steel, darkiron, dwarven, gilded, or obsidian |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | haft length in meters (0 = style default; otherwise in \[0.3, 3.0\]) |
| `-o file` |  | output GLB file (required) |
| `-runes` | `true` | include metallic and emissive rune inlays |
| `-scale multiplier` | `1` | uniform scale multiplier in \[0.1, 10.0\] |
| `-seed seed` | `1` | deterministic PRNG seed for forging and rune variation |
| `-spikes` | `true` | include crown, beak, and striking-face spikes |
| `-style style` | `medieval` | warhammer style: medieval, dwarven, nordic, colossal, paladin, or stand |

## kiln gen mesh warhorn

Generate procedural Norse curved ox-horn, gilded royal signal horn, and monumental Dwarven runic warhorn GLBs.

```sh
kiln gen mesh warhorn [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall horn and cradle depth in meters (0 = style default) |
| `-height height` |  | overall assembly height in meters (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for surface variation, rivets, and drapery |
| `-stand` | `true` | include carved timber, mahogany, or runic stone display cradle stand |
| `-style style` | `norse` | warhorn style: norse, royal, or dwarven |
| `-width width` |  | overall horn span width in meters (0 = style default) |

## kiln gen mesh warpcore

Generate procedural starship warp-core column, singularity, tokamak, quantum, industrial, and critical reactor GLBs.

```sh
kiln gen mesh warpcore [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | plasma glow color: cyan, blue, amber, crimson, violet, or emerald (empty uses style default) |
| `-finish finish` |  | armor hull finish: titanium, dark, white, copper, or industrial (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable bright emissive plasma column, reaction chamber, and console screens |
| `-o file` |  | output GLB file (required) |
| `-rings rings` | `6` | number of magnetic constrictor coil rings (4..10) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for structural and conduit variation |
| `-style style` | `column` | warp core style: column, singularity, tokamak, quantum, industrial, or critical |

## kiln gen mesh washingmachine

Generate procedural washing machine and laundromat prop GLBs (frontload, laundromat, stacked, topload, vintage, abandoned).

```sh
kiln gen mesh washingmachine [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-basket` |  | include plastic laundry basket and detergent jug prop |
| `-color color` |  | cabinet finish color: white, silver, black, mint, or rusted (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing LED cycle timer display |
| `-o file` |  | output GLB file (required) |
| `-open fraction` |  | open fraction, 0 or 1: open porthole door or top lid to reveal stainless inner drum |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle prop variation |
| `-style style` | `frontload` | washing machine style: frontload, laundromat, stacked, topload, vintage, or abandoned |

## kiln gen mesh watchpost

Generate procedural open-world watchpost and lookout checkpoint GLBs (lookout, tollgate, scrap).

```sh
kiln gen mesh watchpost [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | overall footprint depth along Z in metres in \[2.0, 24.0\] (0 uses style default) |
| `-height metres` |  | overall structure height above Y=0 in metres in \[3.0, 28.0\] (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate cab lamp, tollgate lantern, or scrap spotlight glow |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for weathering and prop placement variation |
| `-style style` | `lookout` | watchpost style: lookout, tollgate, or scrap |
| `-width metres` |  | overall footprint width along X in metres in \[2.0, 24.0\] (0 uses style default) |

## kiln gen mesh watchtower

Generate procedural outpost watchtower GLBs (wooden, firelookout, military, medieval, prison, scifi).

```sh
kiln gen mesh watchtower [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | material finish: wood, stone, olive, concrete, or scifi (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for structural variation |
| `-spotlight` | `true` | include roof/rail searchlight, hanging lantern, or signal brazier |
| `-stairs` | `true` | include access ladder or switchback stairs |
| `-style style` | `wooden` | watchtower style: wooden, firelookout, military, medieval, prison, or scifi |
| `-tower-height height` |  | support structure height in meters (0 uses style default) |

## kiln gen mesh water

Generate Gerstner ocean/water mesh and seamless wave normal, caustics and flow maps.

```sh
kiln gen mesh water [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-amplitude metres` |  | wave vertical amplitude in metres (0 uses preset default) |
| `-caustics-out .png` |  | optional output seamless tileable Voronoi-ridge caustics .png |
| `-choppiness choppiness` |  | horizontal Gerstner crest choppiness (0 uses preset default) |
| `-flow-mode mode` | `river` | 2D flow-map mode: river, vortex, radial, turbulent |
| `-flowmap-out .png` |  | optional output 2D flow-map .png (R=flowX\*0.5+0.5, G=flowY\*0.5+0.5, B=speed) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-normal-out .png` |  | optional output seamless tileable tangent-space wave normal .png |
| `-o .glb` |  | optional output .glb Gerstner water mesh file, with the wave mask (R height, G foam and crest, B slope) in the \_WAVE\_MASK VEC4 attribute instead of COLOR\_0 |
| `-preset preset` | `ocean` | wave spectrum preset: calm, ocean, choppy, stylized |
| `-resolution N` | `128` | mesh grid vertex resolution N or NxN (2-1024 per axis) |
| `-seed seed` |  | deterministic integer seed for wave directions, phases and maps |
| `-size W` | `64` | world footprint W or WxD in metres (e.g. 64 or 64x32) |
| `-tex-size pixels` | `512` | baked texture width and height in pixels (16-4096) |
| `-time seconds` |  | wave simulation time in seconds |
| `-uv-scale factor` | `1` | UV0 repeat factor across the water mesh (> 0) |

## kiln gen mesh waterbody

Generate procedural game river, waterfall or pond mesh with flow and foam data.

```sh
kiln gen mesh waterbody [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bank-width metres` | `1.2` | river bank width per side in metres for -with-bed (>= 0) |
| `-depth metres` | `1.5` | water channel, pool or pond depth in metres (> 0) |
| `-drop-curve ratio` | `0.35` | waterfall forward plunge throw ratio ratio in (0, 4\] |
| `-flowmap .png` |  | optional output top-down 2D RG flowmap + B foam .png texture |
| `-height metres` | `8` | waterfall drop height in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required unless -flowmap is set), with the shader mask (R foam, G depth, B flow speed, A edge fade) in the \_WATER\_MASK VEC4 attribute instead of COLOR\_0 |
| `-points points` |  | semicolon-separated 3D x,y,z or 2D x,z spline points for river (optional; defaults to a meandering river) |
| `-pool-radius metres` |  | waterfall splash pool radius in metres (0 auto-scales from width) |
| `-radius metres` | `8` | pond radius in metres (> 0) |
| `-roughness [0,1]` | `0.35` | pond shoreline irregularity in \[0,1\] |
| `-seed seed` |  | deterministic integer seed for shoreline noise and ripples |
| `-subdiv N` | `32` | mesh subdivision resolution N (4-256) |
| `-type type` | `river` | waterbody type: river, waterfall, pond |
| `-width metres` | `4` | river or waterfall surface width in metres (> 0) |
| `-with-bed` |  | include sunken riverbed/bank channel or shoreline basin mesh |

## kiln gen mesh watercooler

Generate procedural water cooler, drinking fountain, bottle-filler station, vintage crock, and spare jug rack GLBs (office, fountain, bottlefiller, modern, vintage, rack).

```sh
kiln gen mesh watercooler [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | cabinet color scheme: white, black, steel, or beige (empty uses style default) |
| `-cups` | `true` | include side paper-cup dispenser tube and wastebasket |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-level level` | `0.72` | water fill level inside translucent jug (0.2..0.95) |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform model scale factor (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for bubbles and prop micro-variation |
| `-style style` | `office` | water cooler style: office, fountain, bottlefiller, modern, vintage, or rack; kiln gen mesh waterfountain is the full version of fountain |

## kiln gen mesh watercrane

Generate procedural steam-railway trackside water column crane and booster tank GLBs (column, american, depot).

```sh
kiln gen mesh watercrane [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `2.6` | spout reach and footprint depth in meters (> 0) |
| `-height height` | `4.8` | overall crane or tank height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive coal brazier embers or top signal lantern |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for hose sway and detail variation |
| `-style style` | `column` | water crane style: column, american, or depot |
| `-swing angle` |  | spout arm swivel angle in degrees around vertical axis |
| `-width width` | `2.2` | base footprint width in meters (> 0) |

## kiln gen mesh waterfall

Generate procedural cliff, tiered, cave, frozen, and arcane waterfall environment GLBs.

```sh
kiln gen mesh waterfall [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `4.5` | overall front-to-back depth in meters (> 0) |
| `-foam-amount amount` | `0.7` | splash mist and foam amount (0..1) |
| `-foam-color color` | `#e6f2f8` | aerated splash foam and mist color in #RRGGBB hex |
| `-height height` | `6` | overall waterfall height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-moss-color color` | `#3f6b3a` | moss, snow, or arcane rune trim color in #RRGGBB hex |
| `-o file` |  | output GLB file (required) |
| `-pool-radius radius` | `2` | lower plunge pool radius in meters (> 0) |
| `-rock-color color` | `#464b50` | wet cliff and boulder rock color in #RRGGBB hex |
| `-seed seed` | `1` | deterministic PRNG seed for rock and water variation |
| `-segments segments` | `20` | subdivision and radial segments (8..64) |
| `-style style` | `cliff` | waterfall style: cliff, tiered, cave, frozen, or arcane |
| `-tiers count` | `3` | cascade step count for tiered waterfalls (1..8) |
| `-water-color color` | `#2c7da0` | flowing water, ice, or mana color in #RRGGBB hex |
| `-width width` | `4.5` | overall cliff and cascade width in meters (> 0) |

## kiln gen mesh waterfountain

Generate a procedural drinking fountain or garden water basin GLB (park, wall, or tsukubai).

```sh
kiln gen mesh waterfountain [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth meters` |  | target depth in meters (0 uses style default; range \[0.2, 4.0\]) |
| `-dogbowl` | `true` | include lower cast-iron pet drinking bowl on park style |
| `-height meters` |  | target height in meters (0 uses style default; range \[0.2, 3.0\]) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier in \[0.2, 5.0\] |
| `-seed seed` | `1` | deterministic PRNG seed for organic stone, pebble, and bamboo variation |
| `-style style` | `park` | fountain style: park (fluted cast-iron pedestal), wall (dual-height stainless bubbler), or tsukubai (Japanese granite & bamboo basin) |
| `-water` | `true` | include translucent water surface and pouring/bubbler stream |
| `-width meters` |  | target width in meters (0 uses style default; range \[0.2, 4.0\]) |

## kiln gen mesh waterheater

Generate procedural basement and utility water heater and boiler tank GLBs (standing, boiler, tankless).

```sh
kiln gen mesh waterheater [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth meters` |  | target overall depth in meters (0 = style default, otherwise 0.20..6.00) |
| `-height meters` |  | target overall height in meters (0 = style default, otherwise 0.20..6.00) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing pilot flame, firebox glow, or digital temperature readout |
| `-material preset` |  | tank body material preset: enamel, galvanized, castiron, copper, or rusted (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for valve wheel angles, dial needles, and rivet variation |
| `-style style` | `standing` | water heater style: standing, boiler, or tankless |
| `-width meters` |  | target overall width in meters (0 = style default, otherwise 0.20..6.00) |

## kiln gen mesh watermill

Generate procedural medieval riverside watermill building landmark GLBs (medieval, stone, frontier, japanese, ruined, dual).

```sh
kiln gen mesh watermill [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | material finish palette override: medieval, stone, frontier, japanese, or mossy (empty uses style default) |
| `-flume` | `true` | include elevated wooden water flume chute |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-sacks` | `true` | include stacked grain/flour sacks and millstone by entrance |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for structural and prop variation |
| `-style style` | `medieval` | watermill style: medieval, stone, frontier, japanese, ruined, or dual |
| `-wheel-angle degrees` |  | waterwheel rotation angle in degrees (0..360) |

## kiln gen mesh watertower

Generate procedural rooftop, municipal, brick, railway, and spheroid water tower GLBs.

```sh
kiln gen mesh watertower [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bands bands` |  | tension hoop, seam ring, or stringcourse bands (0 uses style default, 0..24) |
| `-beacon-color color` |  | emissive aviation warning beacon or lantern color in #RRGGBB hex (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-ladder` | `true` | include access ladder and safety cage/brackets |
| `-legs legs` |  | support legs, buttresses, or pedestal flutes (0 uses style default, 3..16) |
| `-o file` |  | output GLB file (required) |
| `-pipe-color color` |  | riser pipe, hoops, catwalk, ladder, and spout color in #RRGGBB hex (empty uses style default) |
| `-roof-color color` |  | conical roof, copper spire, or accent color in #RRGGBB hex (empty uses style default) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle structural variation |
| `-segments segments` | `24` | radial lathe segments (8..64) |
| `-steel-color color` |  | support structure, trestle, shaft, or pedestal color in #RRGGBB hex (empty uses style default) |
| `-style style` | `rooftop` | water tower style: rooftop, municipal, brick, railway, spheroid |
| `-tank-color color` |  | tank stave/steel/brick color in #RRGGBB hex (empty uses style default) |
| `-tank-height height` |  | tank body height in meters (0 uses style default) |
| `-tank-radius radius` |  | tank radius in meters (0 uses style default) |
| `-tower-height height` |  | support structure height under the tank in meters (0 uses style default) |

## kiln gen mesh waterwheel

Generate procedural medieval overshot, undershot, bamboo noria, steampunk turbine, and paddleboat waterwheel GLBs.

```sh
kiln gen mesh waterwheel [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle angle` |  | wheel rotation angle in degrees around the Z axle |
| `-buckets buckets` | `16` | number of buckets or paddles around the rim (8..32) |
| `-flume` |  | add overhead wooden/iron water flume chute with glossy flowing water stream |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metal-color color` |  | forged/cast iron base color in #RRGGBB hex (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-radius radius` | `1.8` | outer wheel radius in meters (0.4..8.0) |
| `-stand` |  | add grounded A-frame axle support stand resting on Y=0 (otherwise axle is centered at origin) |
| `-style style` | `overshot` | waterwheel style: overshot, undershot, noria, steampunk, or paddleboat |
| `-width width` | `0.7` | wheel face width in meters (0.15..4.0) |
| `-wood-color color` |  | timber/bamboo base color in #RRGGBB hex (empty uses style default) |

## kiln gen mesh waystone

Generate procedural open-world RPG fast-travel runic waystone, ancient ley-line monolith, and roadside Celtic marker stone GLBs.

```sh
kiln gen mesh waystone [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-active` | `true` | enable awakened glowing runes and crystals (false for dormant weathered stone) |
| `-depth depth` | `2.4` | overall footprint depth in meters (0.5..10.0) |
| `-height height` | `3.6` | overall monument height in meters (1.0..12.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for stone weathering, boulders, and crystal variation |
| `-style style` | `waystone` | waystone style: waystone, leyline, or celtic |
| `-width width` | `2.4` | overall footprint width in meters (0.5..10.0) |

## kiln gen mesh weapon

Generate procedural RPG/action game weapons or a full 8-weapon kit.

```sh
kiln gen mesh weapon [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-emissive-color #rrggbb` | `#44ccff` | emissive crystal material base sRGB #rrggbb color |
| `-grip-color #rrggbb` | `#4a2e1b` | grip and leather material base sRGB #rrggbb color |
| `-guard-color #rrggbb` | `#c49a45` | guard and trim material base sRGB #rrggbb color |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metal-color #rrggbb` | `#b8c0c8` | metal material base sRGB #rrggbb color |
| `-o .glb` |  | output .glb file (required for single-weapon export) |
| `-out-dir directory` |  | output directory for -type kit batch export |
| `-scale factor` | `1` | uniform scale factor applied to the weapon |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type type` | `sword` | weapon type: sword, axe, spear, shield, staff, bow, hammer, dagger, or kit (all 8 weapons) |
| `-wood-color #rrggbb` | `#7a4f2a` | wood shaft and limb material base sRGB #rrggbb color |

## kiln gen mesh weaponlocker

Generate procedural tactical, sci-fi, and police armory weapon locker GLBs (military, scifi, police).

```sh
kiln gen mesh weaponlocker [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.62` | cabinet depth in meters (0.38..1.60) |
| `-height height` | `2.05` | cabinet height in meters (1.20..3.20) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing internal rack LEDs and keypad status indicators |
| `-o file` |  | output GLB file (required) |
| `-open opening` | `0.65` | hinged double door opening fraction (0.0 closed .. 1.0 wide open) |
| `-seed seed` | `1` | deterministic PRNG seed for weapon and gear micro-variation |
| `-style style` | `military` | weapon locker style: military, scifi, or police |
| `-width width` | `1.2` | cabinet width in meters (0.60..3.00) |

## kiln gen mesh weather

Generate procedural game weather volume and atmospheric VFX meshes.

```sh
kiln gen mesh weather [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color #rrggbb` |  | sRGB tint color #rrggbb (defaults per type) |
| `-density multiplier` | `1` | density multiplier (> 0) |
| `-emissive multiplier` |  | emissive intensity multiplier (>= 0, defaults per type) |
| `-height metres` |  | weather volume height in metres (defaults per type) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-radius metres` |  | weather volume radius in metres (defaults per type) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-type type` |  | weather VFX type: rain-sheets, snow-drift, sandstorm-dust, falling-leaves, ash-embers, lightning-bolt, fog-cards or god-rays (required) |
| `-wind-colors` |  | with -type snow-drift or falling-leaves, write each card's drift phase into COLOR\_0 (B, in place of the tint's), which viewers multiply into the base color |
| `-wind-tilt degrees` |  | wind or shaft tilt angle in degrees in \[-75, 75\] (defaults per type) |
| `-with-texture` |  | embed procedural alpha streak/flake/ray PNG texture in the GLB |

## kiln gen mesh weatherstation

Generate procedural meteorological weather station GLBs (stevenson, alpine, planetary).

```sh
kiln gen mesh weatherstation [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-beacon` | `true` | include emissive status beacon and telemetry indicator LEDs |
| `-depth metres` |  | overall station footprint depth in metres (0 = style default) |
| `-heading degrees` | `35` | wind vane and sensor head azimuth in degrees |
| `-height metres` |  | total station mast height in metres (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic variation seed |
| `-style style` | `stevenson` | weather station style: stevenson, alpine, or planetary |
| `-width metres` |  | overall station footprint width in metres (0 = style default) |

## kiln gen mesh weathervane

Generate procedural rooftop weathervane, anemometer, and barn cupola GLBs (rooster, dragon, ship, anemometer, cupola, witch).

```sh
kiln gen mesh weathervane [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cardinals` | `true` | include N/E/S/W compass crossbars |
| `-finish finish` |  | metal finish: copper, verdigris, iron, brass, or steel (style default if omitted) |
| `-heading degrees` |  | wind pointer azimuth in degrees (0..360) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale factor` | `1` | uniform scale factor (0.05..50) |
| `-seed seed` | `1` | deterministic variation seed |
| `-style style` | `rooster` | weathervane style: rooster, dragon, ship, anemometer, cupola, or witch |

## kiln gen mesh weightbench

Generate procedural gym weight bench, incline FID bench, and power cage GLBs with barbells and weight plates.

```sh
kiln gen mesh weightbench [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall bench or cage depth in meters (0 uses style default) |
| `-height height` |  | overall upright or frame height in meters (0 uses style default) |
| `-incline incline` |  | backrest incline angle in degrees (0..75; defaults to 35 for incline style) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-plates plates` | `3` | weight plates per side of the barbell (0..5) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle prop orientation variation |
| `-style style` | `olympic` | bench style: olympic, incline, or cage |
| `-width width` |  | overall frame width in meters (0 uses style default) |

## kiln gen mesh welder

Generate procedural welding cart, oxy-acetylene trolley, robotic arm, spot welder, portable inverter, plasma rig, MIG/TIG cart, twin-tank oxy-acetylene cart, and plasma-cutter cart GLBs.

```sh
kiln gen mesh welder [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cables` | `true` | include coiled torch, hose, and ground clamp cables |
| `-color color` |  | body paint color theme: blue, red, yellow, industrial, or scifi (default per style) |
| `-height height` |  | with -style mig-tig, twin-tank or plasma-cutter, overall cart height in metres (0 uses the style default; range \[0.65, 2.0\]) |
| `-helmet` | `true` | include a welding hood/helmet resting on the unit |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | with -style mig-tig, twin-tank or plasma-cutter, overall cart length in metres (0 uses the style default; range \[0.45, 2.4\]) |
| `-lit` | `true` | with -style mig-tig, twin-tank or plasma-cutter, light the digital amp readout, power status LEDs and plasma indicators |
| `-material preset` | `auto` | with -style mig-tig, twin-tank or plasma-cutter, finish preset: auto, blue, red, steel, weathered, or scifi |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for pose and cable variation |
| `-style style` | `mig` | welder style: mig, oxy, robot, spot, portable, or plasma, or mig-tig, twin-tank, or plasma-cutter for the workshop MIG/TIG welder cart, twin-tank oxy-acetylene cart and sci-fi plasma-cutter cart, which take -length, -width, -height, -material and -lit |
| `-width width` |  | with -style mig-tig, twin-tank or plasma-cutter, overall cart width in metres (0 uses the style default; range \[0.3, 1.4\]) |

## kiln gen mesh well

Generate procedural RPG wishing well, stone cistern, oriental basin, desert well, and ruined wellhead GLBs.

```sh
kiln gen mesh well [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bucket` | `true` | include crank/pulley, hanging rope, and suspended bucket or clay jar |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-radius radius` | `0.75` | outer wellhead radius in meters (0.25..5.0) |
| `-roof` | `true` | include overhead roof/canopy (default true for village/oriental, false for stone/desert/ruined) |
| `-roof-color color` |  | roof/shingle base color in #RRGGBB hex (empty uses style default) |
| `-seed seed` | `1` | deterministic PRNG seed for organic stone jitter and ruin breakage |
| `-segments segments` | `16` | radial segments for circular wellhead (6..64) |
| `-stone-color color` |  | masonry base color in #RRGGBB hex (empty uses style default) |
| `-style style` | `village` | well style: village, stone, oriental, desert, or ruined |
| `-wall-height height` | `0.85` | stone wellhead height in meters (0.25..4.0) |
| `-wood-color color` |  | timber base color in #RRGGBB hex (empty uses style default) |

## kiln gen mesh wellhead

Generate procedural industrial oil/gas Christmas-tree wellhead, geothermal steam wellhead, and mine shaft headframe GLBs.

```sh
kiln gen mesh wellhead [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cage` | `true` | include protective crash cage, service stairs, or shaft grate |
| `-depth depth` | `2.6` | overall footprint depth in meters (> 0) |
| `-height height` | `3.4` | overall assembly height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for valve, bolt, and detail variation |
| `-style style` | `oil` | wellhead style: oil, geothermal, or mineshaft |
| `-width width` | `2.6` | overall footprint width in meters (> 0) |

## kiln gen mesh wheelbarrow

Generate procedural construction steel, medieval wooden, dual-wheel garden, mining ore, concrete, and tipped wheelbarrow GLBs.

```sh
kiln gen mesh wheelbarrow [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` |  | tray finish color: blue, red, yellow, wood, or rusted (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-load load` |  | tray load fill: none, dirt, bricks, ore, logs, or concrete (empty uses style default) |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-shovel` |  | include leaning spade/shovel resting in tray (defaults true for concrete and garden) |
| `-style style` | `steel` | wheelbarrow style: steel, medieval, garden, mining, concrete, or tipped |

## kiln gen mesh wheelchair

Generate procedural hospital, vintage, electric, sports, abandoned, and sci-fi wheelchair GLBs.

```sh
kiln gen mesh wheelchair [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | frame material finish: chrome, black, wood, rusted, or scifi (empty uses style default) |
| `-footrests` | `true` | include hinged front footrest plates |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | overall uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-spokes spokes` | `12` | number of radial wheel spokes (8..20) |
| `-style style` | `hospital` | wheelchair style: hospital, vintage, electric, sports, abandoned, or scifi |

## kiln gen mesh whiteboard

Generate procedural whiteboard, corkboard, chalkboard, heist board, flipchart, and smartboard GLBs (rolling, detective, chalkboard, heist, flipchart, smartboard).

```sh
kiln gen mesh whiteboard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | frame finish: aluminum, oak, black, cork, or scifi (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-markers` | `true` | include tray markers, chalk, styluses, and eraser |
| `-notes notes` | `6` | number of sticky notes or pinned clue cards (0..16) |
| `-o file` |  | output GLB file (required) |
| `-scale multiplier` | `1` | overall scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for note layout and prop variation |
| `-strings` | `true` | include red conspiracy string web for detective and heist styles |
| `-style style` | `rolling` | board style: rolling, detective, chalkboard, heist, flipchart, or smartboard |

## kiln gen mesh windmill

Generate a procedural multi-material windmill or wind turbine GLB (dutch, stone, farm, mediterranean, turbine).

```sh
kiln gen mesh windmill [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle degrees` | `15` | initial rotor rotation angle in degrees |
| `-blade-length metres` | `4.2` | sail or blade radius from hub in metres (> 0, \< height) |
| `-blades int` |  | number of sails or blades (0 = style default: 4 dutch/stone/mediterranean, 12 farm, 3 turbine) |
| `-height metres` | `8` | tower height to rotor hub in metres (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-roof-color #RRGGBB` |  | optional cap/timber/nacelle sRGB #RRGGBB colour override |
| `-sail-color #RRGGBB` |  | optional sail cloth/blade sRGB #RRGGBB colour override |
| `-seed seed` |  | deterministic variation seed (0 = canonical) |
| `-style style` | `dutch` | windmill style: dutch, stone, farm, mediterranean, or turbine |
| `-wall-color #RRGGBB` |  | optional tower wall/steel sRGB #RRGGBB colour override |

## kiln gen mesh window

Generate modular casement, arched, shuttered, industrial, and porthole window GLBs.

```sh
kiln gen mesh window [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.2` | frame depth in meters (> 0) |
| `-frame-color color` | `#5a4432` | frame material color in #RRGGBB hex |
| `-glass` | `true` | include translucent glass submesh |
| `-glass-color color` | `#99cce6` | glass material color in #RRGGBB hex |
| `-height height` | `1.2` | window height in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-panes-x panes` | `2` | horizontal mullion panes (1..8) |
| `-panes-y panes` | `2` | vertical mullion panes (1..8) |
| `-style style` | `casement` | window style: casement, arched, shuttered, industrial, or porthole |
| `-width width` | `1.4` | window width in meters (> 0) |

## kiln gen mesh windturbine

Generate procedural wind turbine, offshore monopile, vertical Darrieus, prairie farm windmill, micro off-grid, and sci-fi ducted energy spire GLBs.

```sh
kiln gen mesh windturbine [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle angle` |  | rotor spin angle in degrees (0..360) |
| `-beacon` | `true` | include emissive red aviation warning light on nacelle |
| `-blades blades` | `3` | number of rotor blades (2..6) |
| `-finish finish` |  | surface finish: white, offshore, weathered, galvanized, or scifi (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform overall scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for structural and weathering variation |
| `-style style` | `modern` | wind turbine style: modern, offshore, vertical, prairie, micro, or scifi |

## kiln gen mesh winepress

Generate procedural medieval vineyard wine press, lever-beam press, and Roman olive-oil press GLBs (basket, beam, olive).

```sh
kiln gen mesh winepress [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | target overall depth along Z in meters (0 = style default; 0.4..8.0) |
| `-height height` |  | target overall height along Y in meters (0 = style default; 0.4..8.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-press ratio` | `0.45` | screw/beam compression ratio (0.0 = raised, 1.0 = fully pressed) |
| `-props` | `true` | include catch bucket, wicker grape basket, or terracotta amphora props |
| `-seed seed` | `1` | deterministic PRNG seed for grape, stave, and prop placement variation |
| `-style style` | `basket` | press style: basket (vineyard stave basket), beam (monastery lever-beam), or olive (Roman stone basin) |
| `-width width` |  | target overall width along X in meters (0 = style default; 0.4..8.0) |

## kiln gen mesh winerack

Generate procedural wine-rack, cellar unit, iron cage, barrel bar, wine cooler, and countertop rack GLBs.

```sh
kiln gen mesh winerack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cols columns` | `5` | number of bottle columns (3..8) |
| `-fill bottles` | `0.85` | fraction of slots stocked with wine bottles (0.2..1.0) |
| `-finish finish` |  | frame finish: oak, walnut, iron, steel, or weathered (empty uses style default) |
| `-glasses` | `true` | include stemmed wine glasses where supported |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-rows tiers` | `4` | number of bottle tiers (2..6) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for bottle placement and bottle variation |
| `-style style` | `cellar` | wine rack style: cellar, diamond, iron, barrel, cooler, or counter |

## kiln gen mesh wizarddesk

Generate procedural fantasy archmage study writing desk, astrologer's scroll table, and dark enchanter's lectern desk GLBs.

```sh
kiln gen mesh wizarddesk [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall desk depth in meters (0 = style default) |
| `-height height` |  | desktop working height in meters (0 = style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive crystal orb, rune inlay, soul-gem, and candlelight glow |
| `-o file` |  | output GLB file (required) |
| `-props` | `true` | include tabletop arcane props (tomes, scrolls, orb, instruments, candles) |
| `-seed seed` | `1` | deterministic PRNG seed for prop jitter, book stacks, and scroll angles |
| `-style style` | `archmage` | desk style: archmage, astrologer, or enchanter |
| `-width width` |  | overall desk width in meters (0 = style default) |

## kiln gen mesh woodstove

Generate procedural antique potbelly woodstove, homestead cookstove range, and Nordic modern glass-door woodstove GLBs.

```sh
kiln gen mesh woodstove [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall stove depth in meters (0 uses style default) |
| `-height height` |  | overall stove height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate firebox with glowing embers and flames |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for firewood and ember variation |
| `-style style` | `potbelly` | woodstove style: potbelly, range, or nordic |
| `-width width` |  | overall stove width in meters (0 uses style default) |

## kiln gen mesh workbench

Generate procedural crafting workbench prop GLBs (garage, carpenter, weapon, electronics, alchemist, scifi).

```sh
kiln gen mesh workbench [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-finish finish` |  | material finish: garage, oak, industrial, weathered, or scifi (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-pegboard` | `true` | include vertical tool pegboard, hutch, or gantry with overhead light |
| `-scale scale` | `1` | uniform scale multiplier (0.1..10.0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle prop placement variation |
| `-style style` | `garage` | workbench style: garage, carpenter, weapon, electronics, alchemist, or scifi |
| `-tools` | `true` | populate desktop and backpanel with hand tools and station props |
| `-vise` | `true` | include cast-iron, wooden, or pneumatic bench vise |

## kiln gen mesh wrestling

Generate procedural pro-wrestling ring, steel cage, lucha hex ring, entrance ramp, and Olympic mat GLBs.

```sh
kiln gen mesh wrestling [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-chairs chairs` |  | number of ringside folding chairs (0..16; indie defaults to 6 if unset) |
| `-deck-height height` | `1` | elevated ring deck height above Y=0 in meters (0.2..3.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-ropes tiers` | `3` | number of tensioned rope tiers (3 or 4) |
| `-seed seed` | `1` | deterministic PRNG seed for prop placement variation |
| `-size float` | `6` | ring width or mat diameter in meters (2.0..20.0) |
| `-steps` | `true` | include diamond-plate steel corner steps |
| `-style style` | `pro` | wrestling arena style: pro, cage, hex, indie, ramp, or mat |
| `-table` |  | include ringside announcer table with monitors |

## kiln gen mesh wrestlingring

Generate procedural pro wrestling, championship boxing, and Lucha Libre arena ring GLBs.

```sh
kiln gen mesh wrestlingring [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | ring platform depth in meters (0 uses style default) |
| `-height height` |  | overall corner post height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate LED corner ring posts and apron broadcast strips |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for skirt pleat and detail variation |
| `-style style` | `pro` | ring style: pro, boxing, or lucha |
| `-width width` |  | ring platform width in meters (0 uses style default) |

## kiln gen mesh xray

Generate procedural hospital, airport-security, dental, and vintage X-ray prop GLBs (radiology, lightbox, mobile, airport, dental, vintage).

```sh
kiln gen mesh xray [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-films film` | `2` | number of radiograph film sheets on lightbox (1..4) |
| `-finish finish` | `clinical` | surface finish palette: clinical, gray, chrome, airport, or weathered |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include emissive glowing lightbox, collimator lamp, and monitor screens |
| `-o file` |  | output GLB file (required) |
| `-scale scale` | `1` | uniform scale multiplier (> 0) |
| `-seed seed` | `1` | deterministic PRNG seed for subtle structural variation |
| `-style style` | `radiology` | X-ray prop style: radiology, lightbox, mobile, airport, dental, or vintage; kiln gen mesh xrayscanner is the full version of airport |

## kiln gen mesh xrayscanner

Generate procedural airport security, cargo pallet, and full-body X-ray scanner GLBs (airport, cargo, fullbody).

```sh
kiln gen mesh xrayscanner [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` |  | overall scanner height in meters along Y (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall scanner length in meters along X (0 uses style default) |
| `-lit` | `true` | illuminate false-color X-ray displays, scan strips, and red radiation warning beacons |
| `-material preset` | `auto` | material preset: auto, tsa, customs, industrial, scifi, or weathered |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-style style` | `airport` | scanner style: airport, cargo, or fullbody |
| `-trays trays` | `3` | number of plastic security trays or cargo pallets (0..6) |
| `-width width` |  | overall scanner width in meters along Z (0 uses style default) |

## kiln gen mesh yacht

Generate procedural superyacht, sport cruiser, sailing sloop, classic mahogany runabout, and catamaran yacht GLBs.

```sh
kiln gen mesh yacht [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color color` |  | underwater light, pool, and accent color in #RRGGBB hex (empty uses style default) |
| `-beam beam` |  | hull beam width in meters (0 uses style default) |
| `-deck-color color` |  | teak or mahogany deck color in #RRGGBB hex (empty uses style default) |
| `-decks decks` |  | number of superstructure decks (1..5; 0 uses style default) |
| `-glass-color color` |  | cabin window and windscreen color in #RRGGBB hex (empty uses style default) |
| `-height height` |  | hull and cabin height in meters (0 uses style default) |
| `-hull-color color` |  | sculpted hull color in #RRGGBB hex (empty uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` |  | overall yacht length in meters (0 uses style default) |
| `-mast-height height` |  | mast or radar tower height in meters (0 uses style default) |
| `-o file` |  | output GLB file (required) |
| `-sails` |  | include billowing mainsail and jib sails (defaults true for sailing and catamaran) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-segments segments` | `24` | hull and curve segments (8..64) |
| `-style style` | `superyacht` | yacht style: superyacht, sport, sailing, runabout, or catamaran |
| `-trim-color color` |  | chrome railing, mast, and hardware color in #RRGGBB hex (empty uses style default) |

## kiln gen mesh yachtboat

Generate procedural luxury superyacht, sleek sport express cruiser, and expedition explorer motor yacht GLBs.

```sh
kiln gen mesh yachtboat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth meters` | `28` | overall yacht length along Z in meters (10.0..110.0) |
| `-height meters` | `10.5` | overall yacht height from keel to masthead in meters (3.5..32.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable warm interior saloon windows, underwater/deck strip LEDs, and mast navigation lights |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for deck, lounge, and fitting variation |
| `-style style` | `superyacht` | motor yacht style: superyacht, express, explorer |
| `-width meters` | `7.6` | hull beam width along X in meters (3.0..24.0) |

## kiln gen mesh yurt

Generate procedural nomadic yurt dwellings, warlord command pavilions, and nordic turf-roof huts.

```sh
kiln gen mesh yurt [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-banners` | `true` | include flanking banner poles or decorative entrance pennants |
| `-chimney` | `true` | include protruding stovepipe chimney and rain cap |
| `-depth depth` | `5.4` | footprint depth along Z in meters (> 0) |
| `-height height` | `3.4` | overall roof height along +Y in meters (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output GLB file (required) |
| `-ropes` | `true` | include tensioned belly ropes, guy-lines, and ground stakes |
| `-seed seed` | `1` | deterministic PRNG seed for organic cloth, stone, and prop variation |
| `-segments segments` | `24` | radial wall and roof tessellation segments (12..48) |
| `-style style` | `steppe` | yurt style: steppe, warlord, or nordic |
| `-width width` | `5.4` | footprint width along X in meters (> 0) |

## kiln gen mesh zamboni

Generate procedural ice resurfacer Zamboni GLBs (arena, compact, vintage).

```sh
kiln gen mesh zamboni [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | overall resurfacer depth in meters (0 uses style default) |
| `-dump fraction` |  | front snow-hopper dump tilt fraction in \[0, 1\] |
| `-height height` |  | overall resurfacer height in meters (0 uses style default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | illuminate headlights, work lamps, and amber rotating warning beacon |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed |
| `-style style` | `arena` | resurfacer style: arena, compact, or vintage |
| `-width width` |  | overall resurfacer width in meters (0 uses style default) |

## kiln gen mesh zeppelin

Generate procedural rigid zeppelin and dirigible airship GLBs (transatlantic, military, steampunk, cyberpunk, dreadnought).

```sh
kiln gen mesh zeppelin [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-engines nacelles` | `4` | number of outboard or underslung engine nacelles (0..8) |
| `-fin-span fin span` | `6.4` | tail stabilizer fin span in meters (> 0) |
| `-gondola-color #RRGGBB` |  | optional gondola or superstructure #RRGGBB hex color override |
| `-hull-color #RRGGBB` |  | optional dirigible envelope #RRGGBB hex color override |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `48` | overall airship length in meters (> 0) |
| `-light-color #RRGGBB` |  | optional emissive cabin window, searchlight, or holo #RRGGBB hex color override |
| `-metal-color #RRGGBB` |  | optional metallic nacelle, propeller, or brass #RRGGBB hex color override |
| `-o file` |  | output GLB file (required) |
| `-prop-angle angle` | `22` | propeller blade rotation angle in degrees |
| `-radius radius` | `6.8` | maximum hull radius in meters (> 0) |
| `-ribs ribs` | `14` | number of structural hull ribs (4..48) |
| `-seed seed` | `1` | deterministic PRNG seed for structural variation |
| `-segments segments` | `24` | radial hull segments (8..64) |
| `-stripe-color #RRGGBB` |  | optional stripe or camouflage #RRGGBB hex color override |
| `-style style` | `transatlantic` | zeppelin style: transatlantic, military, steampunk, cyberpunk, or dreadnought |

## kiln gen mesh zeppelinhangar

Generate procedural zeppelin airship hangar GLBs (airdock, barn, steampunk).

```sh
kiln gen mesh zeppelinhangar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `72` | overall hangar bay depth in meters (24.0..260.0) |
| `-height height` | `26` | overall hangar arch or ridge height in meters (10.0..80.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing rooftop aviation warning beacons and warm interior bay lights |
| `-o file` |  | output GLB file (required) |
| `-open fraction` | `0.35` | hangar door opening fraction in \[0.0, 1.0\] (0 = sealed, 1 = fully open) |
| `-seed seed` | `1` | deterministic PRNG seed for structural bay and fixture variation |
| `-style style` | `airdock` | zeppelin hangar style: airdock, barn, or steampunk |
| `-width width` | `36` | overall hangar span width in meters (14.0..120.0) |

## kiln gen mesh ziggurat

Generate procedural stepped temple ziggurat GLBs (mesopotamian mudbrick ziggurat, mayan jungle stone pyramid, and dark obsidian arcane ritual ziggurat).

```sh
kiln gen mesh ziggurat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` |  | base footprint depth in meters (0 uses style default; 6.0..80.0) |
| `-height height` |  | stepped pyramid height in meters excluding roof-comb/spire (0 uses style default; 4.0..50.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | include glowing summit sanctuary braziers and arcane portal runes |
| `-o file` |  | output GLB file (required) |
| `-seed seed` | `1` | deterministic PRNG seed for weathering, moss, and masonry variation |
| `-style style` | `mesopotamian` | ziggurat style: mesopotamian, mayan, or obsidian |
| `-tiers tiers` | `4` | number of stepped pyramid tiers (3..7) |
| `-width width` |  | base footprint width in meters (0 uses style default; 6.0..80.0) |

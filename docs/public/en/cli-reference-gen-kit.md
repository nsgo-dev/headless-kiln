---
title: Kit generators
description: The procedural generators of themed sets and whole places kiln gen kit runs, each working from its flags alone, with their usage lines and flags, generated from the gen catalog.
group: Reference
order: 54
---

<!-- Code generated from kiln's command table by `go test ./internal/cli/clitests8 -run TestReference -update` in apps/kiln. DO NOT EDIT. -->

Every generator `kiln gen kit <kind>` runs, with its usage line and flags: themed sets, such as a tavern's furniture, and whole places, most with a companion scene. `kiln gen -list kit` lists them and `kiln gen -search <words>` finds one; each writes JSON documents whose `command` is `gen` and whose `generator` is `kit/<kind>`. The [Command reference](cli-reference.md) covers flags, exit codes and `-json` output for every command.

## kiln gen kit airport

Generate procedural airport terminal, hangar, and airfield prop assets.

```sh
kiln gen kit airport [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override asset depth in metres (0 uses preset default) |
| `-finish finish` | `intl-modern` | architectural and lighting finish: intl-modern, regional-retro, military-airbase, night-tarmac |
| `-height metres` |  | override asset height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with airfield lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `control-tower` | airport or airfield prop preset: control-tower, baggage-carousel, check-in-desk, boarding-gate, radar-dish, runway-lights, hangar-bay, terminal-concourse |
| `-width metres` |  | override asset width in metres (0 uses preset default) |

## kiln gen kit alchemist

Generate procedural fantasy alchemist workshop, apothecary and potion-lab props.

```sh
kiln gen kit alchemist [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `arcane-emerald` | alchemist finish: arcane-emerald, crimson-elixir, amber-apothecary, shadow-occult |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with atmospheric arcane workshop lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `alembic-table` | alchemist preset: alembic-table, potion-shelf, herb-rack, mortar-pedestal, crystal-crucible, grimoire-desk, elixir-barrel, alchemist-study |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit apiary

Generate procedural pastoral beekeeping & honey-farm beehive, straw skep, honey extractor and stall prop assets.

```sh
kiln gen kit apiary [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `meadow-pastel` | material and lighting finish: meadow-pastel, natural-cedar, cottage-white, alpine-larch |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched pastoral apiary lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `langstroth-hive` | apiary prop preset: langstroth-hive, straw-skep, honey-extractor, comb-frame-rack, smoker-bench, pollinator-bed, honey-stall, meadow-apiary |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit aquarium

Generate procedural aquarium, marine-lab, and underwater exhibit props (glass tunnel, coral tank, touch pool, jellyfish tank, dive bell, observation deck, filtration unit, and aquarium hall).

```sh
kiln gen kit aquarium [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-finish finish` | `deep-ocean` | aquarium material finish: deep-ocean, tropical-reef, bioluminescent, brass-nautilus |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with oceanic gallery lighting and hero framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `glass-tunnel` | aquarium exhibit preset: glass-tunnel, coral-tank, touch-pool, jellyfish-tank, dive-bell, observation-deck, filtration-unit, aquarium-hall |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln gen kit arcade

Generate procedural retro arcade cabinets, pinball tables, jukeboxes, claw machines, vending machines, diner booths, CRT stacks and arcade rooms.

```sh
kiln gen kit arcade [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-glow multiplier` | `1.6` | emissive strength multiplier for marquees, CRT screens and neon tubes (0..3) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with moody neon arcade lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-theme theme` | `synthwave` | cabinet and neon color theme: synthwave, classic-80s, pastel-diner, cyber-gold |
| `-type preset` | `arcade-cabinet` | retro arcade prop preset: arcade-cabinet, pinball-table, jukebox, claw-machine, vending-machine, diner-booth, crt-stack, arcade-room |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit arch

Generate grid-snapped modular game architecture pieces or a full 10-piece level kit; for a kit with the manifest kiln wfc lays out levels from, use kiln modular.

```sh
kiln gen kit arch [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-door-height metres` |  | doorway or archway opening height in metres (0 uses default) |
| `-door-width metres` |  | doorway or archway opening width in metres (0 uses default) |
| `-floor-color #rrggbb` | `#9e988e` | floor and roof material base sRGB #rrggbb color |
| `-grid metres` | `2` | modular grid cell width in metres |
| `-height metres` | `3` | story wall and stair height in metres |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-no-trim` |  | omit baseboard, crown, frame, stringer and fascia trim moldings |
| `-o .glb` |  | output .glb file (required for single-piece export) |
| `-out-dir directory` |  | output directory for -piece kit batch export |
| `-piece piece` | `wall` | architectural piece: wall, wall-door, wall-window, corner, floor, stairs, pillar, archway, roof-gable, fence, or kit (all 10 pieces) |
| `-roof-pitch degrees` | `35` | gable roof pitch angle in degrees (5-75) |
| `-segments N` | `12` | radial segment count N for archway curve and pillar shaft (4-64) |
| `-sill-height metres` |  | window sill height above floor in metres (0 uses default) |
| `-steps N` | `12` | stair step count N (2-64) |
| `-thickness metres` | `0.25` | wall and floor slab thickness in metres |
| `-trim-color #rrggbb` | `#8c7d6b` | trim material base sRGB #rrggbb color |
| `-uv-scale metres` | `1` | metres one UV repeat spans on every face (> 0) |
| `-wall-color #rrggbb` | `#d4cfc5` | wall material base sRGB #rrggbb color |
| `-window-height metres` |  | window opening height in metres (0 uses default) |
| `-window-width metres` |  | window opening width in metres (0 uses default) |

## kiln gen kit arctic

Generate procedural arctic outpost, igloo, iceberg, glacier arch, polar cabin, dog sled, snow pine, and ice crystal assets.

```sh
kiln gen kit arctic [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-palette palette` | `daylight` | polar lighting and material palette: daylight, aurora, blizzard, twilight |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with crisp polar or aurora lighting and hero framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-snow amount` | `0.7` | snowdrift coverage and thickness amount (0..1) |
| `-type preset` | `igloo` | arctic environment preset: igloo, iceberg, glacier-arch, polar-cabin, dog-sled, snow-pine, ice-crystal, arctic-outpost |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln gen kit arena

Generate a procedural boss-fight or symmetric PvP combat arena (.glb + gameplay sockets + optional .scene.yaml).

```sh
kiln gen kit arena [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cover 0..1` | `0.5` | tactical cover density 0..1 |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-radius metres` | `18` | arena playable radius in metres (8-64) |
| `-scene .scene.yaml` |  | optional ready-to-render .scene.yaml file with mood lighting and overview camera |
| `-seed seed` | `1` | deterministic RNG seed |
| `-spawns N` | `4` | symmetric spawn point count N (2-16) |
| `-type layout` | `colosseum` | arena layout: colosseum, courtyard, temple-ring, scifi-deck, lava-pit, rooftop; kiln gen mesh arena makes empty stands around a floor, with their seating tiers, gates and colors to set |

## kiln gen kit armory

Generate procedural medieval royal armory, halberd rack, armor mannequin, shield wall and crossbow bench prop assets.

```sh
kiln gen kit armory [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `royal-steel` | material and lighting finish: royal-steel, gilded-paladin, dark-iron, bronze-legion |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched armory lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `halberd-rack` | armory prop preset: halberd-rack, armor-mannequin, shield-wall, crossbow-bench, sword-stand, banner-pole, munitions-chest, royal-armory |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit auction

Generate procedural fine-art auction house, velvet pedestal, rostrum, bid paddle and spotlight arch prop assets.

```sh
kiln gen kit auction [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `london-crimson` | material and lighting finish: london-crimson, paris-ivory, geneva-noir, gilded-emerald |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched gallery lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `auction-rostrum` | auction prop preset: auction-rostrum, velvet-pedestal, easel-frame, bidder-seating, phone-bid-desk, catalog-stand, spotlight-arch, auction-saleroom |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit bakery

Generate procedural bakery and kitchen interior prop assets (brick ovens, prep counters, bread racks, cauldron hearths, spice shelves, butcher blocks, pastry cases and bakery vignettes).

```sh
kiln gen kit bakery [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-finish finish` | `rustic-stone` | material and finish finish: rustic-stone, parisian-cafe, cottage-oak, modern-bistro |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with warm hearth lighting and hero framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `brick-oven` | bakery interior preset: brick-oven, prep-counter, bread-rack, cauldron-hearth, spice-shelf, butcher-block, pastry-case, bakery-interior |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln gen kit bank

Generate procedural grand bank vault, steel vault door, teller cage, safety-deposit wall and gold bullion cart prop assets.

```sh
kiln gen kit bank [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `gilded-marble` | material and lighting finish: gilded-marble, federal-steel, art-deco-brass, modern-obsidian |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched bank vault lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `vault-door` | bank prop preset: vault-door, teller-cage, deposit-box-wall, bullion-cart, check-desk, stanchion-rope, security-console, grand-bank-vault |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit barbershop

Generate procedural classic barbershop, chrome swivel chair, striped pole and mirror station prop assets.

```sh
kiln gen kit barbershop [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `brooklyn-crimson` | material and lighting finish: brooklyn-crimson, vintage-mint, london-walnut, noir-chrome |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched parlor lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `barber-chair` | barbershop prop preset: barber-chair, barber-pole, mirror-station, towel-warmer, waiting-sofa, shampoo-basin, coat-rack, classic-barbershop |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit bathhouse

Generate procedural hot-spring onsen and traditional bathhouse props (steaming pools, bamboo fences, hinoki tubs, wash stations, lantern posts, stone basins, waterfall rocks and onsen courtyards).

```sh
kiln gen kit bathhouse [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-finish finish` | `hinoki-natural` | material and atmosphere finish: hinoki-natural, snow-onsen, roman-marble, twilight-lantern |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with thermal mist lighting and hero framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `steaming-pool` | bathhouse preset: steaming-pool, bamboo-fence, hinoki-tub, wash-station, lantern-post, stone-basin, waterfall-rock, onsen-courtyard |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln gen kit bazaar

Generate procedural desert oasis bazaar, souk and caravan market props (spice stalls, carpet looms, brass lamp stands, caravan tents, oasis fountains, amphora clusters, tea lounges and grand bazaars), and Silk Road caravan camp props (silk pavilion, spice cart, rug loom, oasis well, brass brazier, camel saddle rack, carpet divan and a whole camp).

```sh
kiln gen kit bazaar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default); for -type silk-pavilion, spice-cart, rug-loom, oasis-well, brass-brazier, camel-saddle-rack, carpet-divan or caravan-camp: override prop depth in metres (0 uses preset default) |
| `-finish finish` | `marrakech-spice` | material and atmosphere finish: marrakech-spice, persian-cobalt, silk-gold, twilight-souk; for -type silk-pavilion, spice-cart, rug-loom, oasis-well, brass-brazier, camel-saddle-rack, carpet-divan or caravan-camp: material and lighting finish: samarkand-crimson, sahara-indigo, saffron-gold, obsidian-night, default samarkand-crimson |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default); for -type silk-pavilion, spice-cart, rug-loom, oasis-well, brass-brazier, camel-saddle-rack, carpet-divan or caravan-camp: override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with desert souk lighting and hero framing; for -type silk-pavilion, spice-cart, rug-loom, oasis-well, brass-brazier, camel-saddle-rack, carpet-divan or caravan-camp: optional NSGo Game v4 .scene.yaml path with finish-matched desert caravan lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `spice-stall` | bazaar preset: spice-stall, carpet-loom, brass-lamp-stand, caravan-tent, oasis-fountain, amphora-cluster, tea-lounge, grand-bazaar; or silk-pavilion, spice-cart, rug-loom, oasis-well, brass-brazier, camel-saddle-rack, carpet-divan or caravan-camp |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default); for -type silk-pavilion, spice-cart, rug-loom, oasis-well, brass-brazier, camel-saddle-rack, carpet-divan or caravan-camp: override prop width in metres (0 uses preset default) |

## kiln gen kit biome

Compose a complete procedural game biome level (.scene.yaml + GLB asset bundle).

```sh
kiln gen kit biome [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-biome preset` | `alpine` | biome preset: alpine, desert, swamp, volcanic, coastal, ruins |
| `-density multiplier` | `1` | prop and foliage placement density multiplier (0.1-4.0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o dir` | `./biome` | short for -out-dir: the output dir |
| `-out-dir directory` | `./biome` | output directory for biome.scene.yaml, biome.json and GLB assets |
| `-preset string` | `alpine` | another name for -biome |
| `-seed seed` | `42` | deterministic RNG seed |
| `-size metres` | `64` | terrain extent in metres (16-512) |

## kiln gen kit boathouse

Generate procedural lakeside rowing boathouse, racing scull rack, timber pier, oar wall and mooring hoist prop assets.

```sh
kiln gen kit boathouse [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `oxford-cedar` | material and lighting finish: oxford-cedar, new-england-white, nordic-pine, regatta-navy |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched lakeside boathouse lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `scull-rack` | boathouse prop preset: scull-rack, oar-wall, timber-pier, boat-hoist, rowboat-cradle, life-ring-post, regatta-bench, lake-boathouse; kiln gen kit dock and kiln gen kit marina make a boathouse for a harbor |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit bookstore

Generate procedural vintage bookstore, coffee-roastery and antique shop prop assets (book islands, espresso bars, antique curio cabinets, reading nooks, vinyl racks, cash counters, ladder shelving and cozy bookshop vignettes).

```sh
kiln gen kit bookstore [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-finish finish` | `london-walnut` | interior material finish: london-walnut, parisian-cream, nordic-birch, midnight-cafe |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with bookshop window light and brass lamp lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `book-island` | bookstore preset: book-island, espresso-bar, antique-curio, reading-nook, vinyl-rack, cash-counter, ladder-shelving, cozy-bookshop |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln gen kit botanical

Generate procedural Victorian botanical conservatory, palm planter, koi fountain and glass gazebo prop assets.

```sh
kiln gen kit botanical [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `kew-white` | material and lighting finish: kew-white, verdigris-iron, terracotta-sun, twilight-glass |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched conservatory lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `glass-gazebo` | botanical prop preset: glass-gazebo, koi-fountain, palm-planter, iron-trellis, orchid-terrarium, wrought-bench, watering-cart, botanical-pavilion; kiln gen kit greenhouse makes potting benches, planter beds and other growing props, and kiln gen mesh greenhouse makes the building with its size and colors to set |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit bowling

Generate procedural retro bowling alley and lounge props (bowling lanes, pin racks, ball returns, scoring desks, shoe counters, neon lane signs, lounge sofas and complete bowling alleys).

```sh
kiln gen kit bowling [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `retro-70s` | material and lighting finish: retro-70s, cosmic-neon, classic-wood, dive-alley |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with retro neon alley lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `bowling-lane` | bowling prop preset: bowling-lane, pin-rack, ball-return, scoring-desk, shoe-counter, neon-lane-sign, lounge-sofa, bowling-alley; kiln gen mesh bowling makes one lane, rack or pinsetter with its own controls |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit boxing

Generate procedural retro boxing gym, canvas ring, heavy bag rack, speed-bag stand and locker bench prop assets.

```sh
kiln gen kit boxing [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `brooklyn-grit` | material and lighting finish: brooklyn-grit, championship-gold, crimson-club, neon-fight |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched boxing arena lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `boxing-ring` | boxing gym prop preset: boxing-ring, heavy-bag-rack, speed-bag-stand, round-bell-desk, corner-stool, glove-shelf, ring-lights-rig, boxing-gym; kiln gen mesh boxing makes one ring, octagon or bag rig with its own controls; kiln gen kit gym makes a ring among fitness equipment |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit brewery

Generate procedural craft brewery, copper mash-tun, fermenter tank and taproom bar prop assets.

```sh
kiln gen kit brewery [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `copper-heritage` | material and lighting finish: copper-heritage, steel-microbrew, bavarian-oak, industrial-loft |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched brewhouse lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `mash-tun` | brewery prop preset: mash-tun, fermenter-tank, taproom-bar, oak-barrel-rack, keg-pallet, bottling-table, grain-hopper, craft-brewery |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit broadcast

Generate procedural retro radio and TV broadcast studio, mixing console, boom mic and on-air booth prop assets.

```sh
kiln gen kit broadcast [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `analog-walnut` | material and lighting finish: analog-walnut, newsroom-steel, pirate-radio, neon-synth |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched broadcast studio lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `mixing-console` | broadcast studio prop preset: mixing-console, boom-mic-desk, reel-to-reel, studio-camera, on-air-sign, acoustic-panel, monitor-wall, broadcast-booth |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit bunker

Generate procedural underground fallout bunker and military command vault prop assets (blast doors, airlock hatches, comms consoles, supply racks, diesel generators, bunk alcoves, vent scrubbers and command bunker vignettes).

```sh
kiln gen kit bunker [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-finish finish` | `coldwar-olive` | material and lighting finish: coldwar-olive, vault-cobalt, concrete-rust, red-alert |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with underground vault and warning beacon lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `blast-door` | underground bunker preset: blast-door, airlock-hatch, comms-console, supply-rack, generator-unit, bunk-alcove, vent-duct, command-bunker |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln gen kit butcher

Generate procedural old-world butcher & delicatessen shop, chopping block, deli counter and brass scale prop assets.

```sh
kiln gen kit butcher [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `victorian-tile` | material and lighting finish: victorian-tile, parisian-marble, rustic-timber, modern-steel |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched butcher shop lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `chopping-block` | butcher prop preset: chopping-block, deli-counter, cleaver-rack, brass-scale, sausage-rail, cold-locker, tile-sink, butcher-shop |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit camp

Generate procedural RPG & survival campsite, outpost, and field props across medieval, frontier, military, and nomad styles, with a fire's socket\_flame as an empty node.

```sh
kiln gen kit camp [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable glowing emissive campfire and ember beds |
| `-o .glb` |  | output .glb file (required) |
| `-piece piece` | `tent` | campsite piece: tent, campfire, cooking-pot, bedroll, woodpile, watchtower, barricade, well, or campsite |
| `-scale factor` | `1` | uniform scale factor applied to the campsite prop |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-style style` | `medieval` | visual style: medieval, frontier, military, or nomad |

## kiln gen kit canyon

Generate procedural red-rock canyon formations, mesas, hoodoos, arches and frontier props.

```sh
kiln gen kit canyon [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override asset depth in metres (0 uses preset default) |
| `-finish finish` | `sedona-red` | rock strata and lighting finish: sedona-red, utah-ochre, mars-rust, moonlit-slate |
| `-height metres` |  | override asset height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with desert canyon lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `mesa-butte` | canyon or frontier prop preset: mesa-butte, hoodoo-spire, canyon-arch, slot-wall, dry-gulch, water-tower, mine-trestle, canyon-diorama |
| `-width metres` |  | override asset width in metres (0 uses preset default) |

## kiln gen kit carnival

Generate procedural carnival carousels, ferris wheels, ticket booths, game tents, prize wheels, popcorn carts, string lights and fairground plazas.

```sh
kiln gen kit carnival [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `classic-red` | material finish: classic-red, pastel-summer, neon-night, haunted-faded |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with fairground dusk, summer, neon or haunted lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `carousel` | carnival preset: carousel, ferris-wheel, ticket-booth, game-tent, prize-wheel, popcorn-cart, string-lights, fairground-plaza |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit carpenter

Generate procedural master carpenter woodshop, joiner's workbench, band saw, lumber rack and hand-plane wall prop assets.

```sh
kiln gen kit carpenter [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `heritage-maple` | material and lighting finish: heritage-maple, walnut-luthier, industrial-teal, nordic-spruce |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched woodshop lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `joiner-workbench` | carpenter prop preset: joiner-workbench, band-saw, lumber-rack, tool-pegboard, wood-lathe, sawhorse-pair, dust-collector, carpenter-shop |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit casino

Generate procedural casino roulette tables, blackjack tables, slot machines, poker tables, chip cages, neon arches, bar stool sets and casino floors.

```sh
kiln gen kit casino [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `vegas-gold` | material and lighting finish: vegas-gold, monte-carlo, cyber-neon, vintage-noir |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with casino lounge lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `roulette-table` | casino prop preset: roulette-table, blackjack-table, slot-machine, poker-table, chip-cage, neon-arch, bar-stool-set, casino-floor |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit castle

Generate procedural castle throne room and banquet hall interior props (royal thrones, banquet tables, heraldic banners, iron chandeliers, armor stands, great hearths, war tables and throne halls).

```sh
kiln gen kit castle [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override asset depth in metres (0 uses preset default) |
| `-finish finish` | `royal-crimson` | castle material finish: royal-crimson, obsidian-dark, golden-sun, frost-citadel |
| `-height metres` |  | override asset height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with torchlit hall lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `royal-throne` | castle interior preset: royal-throne, banquet-table, heraldic-banner, iron-chandelier, armor-stand, great-hearth, war-table, throne-hall; kiln gen kit fortress makes castle walls, towers and keeps |
| `-width metres` |  | override asset width in metres (0 uses preset default) |

## kiln gen kit catacomb

Generate procedural underground catacomb, ossuary alcove, sarcophagus and torch brazier prop assets.

```sh
kiln gen kit catacomb [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `paris-limestone` | material and lighting finish: paris-limestone, gothic-slate, cursed-obsidian, damp-moss |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched subterranean catacomb lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `sarcophagus` | catacomb prop preset: sarcophagus, ossuary-alcove, crypt-gate, iron-brazier, ribbed-vault-bay, reliquary-pedestal, candle-shrine, catacomb-chamber |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit chalet

Generate procedural alpine mountain chalet, stone hearth, antler chandelier and ski-lodge prop assets.

```sh
kiln gen kit chalet [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `swiss-pine` | material and lighting finish: swiss-pine, tyrol-oak, nordic-birch, glacier-slate |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched alpine lodge lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `stone-hearth` | chalet prop preset: stone-hearth, timber-dining-table, antler-chandelier, ski-boot-bench, firewood-rack, lodge-sofa, cuckoo-clock-wall, alpine-chalet |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit circus

Generate procedural vintage big-top circus tents, arena rings, trapeze rigs, cannon props, performer wagons, pedestals, spotlights and circus grounds.

```sh
kiln gen kit circus [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `vintage-scarlet` | visual finish: vintage-scarlet, royal-gold, midnight-troupe, faded-creepy |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with carnival arena lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `big-top-tent` | circus preset: big-top-tent, circus-ring, trapeze-rig, cannon-prop, wagon-caravan, performer-pedestal, spotlight-stand, circus-ground; kiln gen mesh circus makes one tent with its own controls |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit clinic

Generate procedural hospital beds, IV stands, vital monitors, medicine cabinets, operating lamps, exam tables, wheelchairs and med-bay vignettes.

```sh
kiln gen kit clinic [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `sterile-white` | clinic material finish: sterile-white, vintage-ward, scifi-medbay, abandoned-clinic |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with clinical lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `hospital-bed` | hospital/clinic prop preset: hospital-bed, iv-stand, vital-monitor, med-cabinet, operating-lamp, exam-table, wheelchair, med-bay |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit clocktower

Generate procedural steampunk clocktower belfry, brass gearworks, bell yoke and clockface prop assets.

```sh
kiln gen kit clocktower [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `westminster-brass` | material and lighting finish: westminster-brass, gothic-iron, steampunk-copper, prague-astronomical |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched clocktower lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `clockface-dial` | clocktower prop preset: clockface-dial, gear-train-frame, belfry-bell-yoke, pendulum-shaft, escapement-wheel, catwalk-bridge, chime-console, clocktower-belfry |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit coral

Generate procedural underwater coral reef, kelp forest, anemone, sea arch, sunken anchor, abyssal vent, and reef diorama assets.

```sh
kiln gen kit coral [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-glow intensity` | `1` | bioluminescent anemone and abyssal vent glow intensity (0..3; 0 disables emissive glow) |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with underwater blue-teal lighting and hero framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `staghorn-coral` | underwater reef prop preset: staghorn-coral, brain-coral, kelp-forest, anemone, sea-arch, sunken-anchor, abyssal-vent, reef-diorama |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |
| `-zone zone` | `tropical` | underwater biome zone: tropical, kelp-cold, abyssal, bleached |

## kiln gen kit courtroom

Generate procedural classic courtroom, judge bench and jury box prop assets.

```sh
kiln gen kit courtroom [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `federal-mahogany` | material and lighting finish: federal-mahogany, bailey-oak, modern-walnut, marble-senate |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched courtroom lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `judge-bench` | courtroom prop preset: judge-bench, witness-stand, jury-box, counsel-table, gallery-pew, gavel-lectern, scales-seal, courtroom-hall |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit crystal

Generate procedural fantasy crystal clusters, geodes, runestones, magic portals and arcane props.

```sh
kiln gen kit crystal [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color color` | `amethyst` | mineral and arcane color: amethyst, azure, emerald, crimson, amber, frost, void |
| `-glow intensity` | `1.2` | emissive glow intensity (0..3; 0 disables crystal core, rune, and vortex glow) |
| `-height metres` |  | override asset height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional ready-to-render .scene.yaml file with moody arcane cavern lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-shards spires` | `7` | number of crystal spires or orbiting shards (1..64) |
| `-type preset` | `cluster` | crystal or arcane prop preset: cluster, geode, runestone, magic-portal, floating-obelisk, mana-lantern, ley-pylon; kiln gen mesh crystal makes clusters, spires, geodes and ore nodes of any color and number of sides, with or without a rock base |

## kiln gen kit cyber

Generate procedural cyberpunk neon billboards, vending kiosks, HVAC units, holo terminals, barricades, rooftop dishes, noodle bars and neon alleys, and cyberpunk bar props (noodle kiosk, synth bar counter, neon sign rig, holo vending machine, chrome barstool, steam vent, alley booth and a whole alley bar).

```sh
kiln gen kit cyber [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `neo-tokyo` | material and lighting finish: neo-tokyo, magenta-rain, acid-chrome, amber-noir; for -type noodle-kiosk, synth-bar-counter, neon-sign-rig, holo-vending, chrome-barstool, steam-vent-unit, alley-booth or cyber-alley-bar |
| `-glow multiplier` | `1.8` | emissive strength multiplier for neon tubes and holograms (0..4); for -type neon-billboard, vending-kiosk, hvac-unit, holo-terminal, cyber-barricade, rooftop-dish, noodle-bar, neon-alley |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-neon palette` | `duo` | emissive neon accent palette: cyan, magenta, amber, lime, crimson, duo; for -type neon-billboard, vending-kiosk, hvac-unit, holo-terminal, cyber-barricade, rooftop-dish, noodle-bar, neon-alley |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with dark neon-night cyber lighting; for -type noodle-kiosk, synth-bar-counter, neon-sign-rig, holo-vending, chrome-barstool, steam-vent-unit, alley-booth or cyber-alley-bar: optional NSGo Game v4 .scene.yaml path with finish-matched rain-alley neon lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `neon-billboard` | cyberpunk asset preset: neon-billboard, vending-kiosk, hvac-unit, holo-terminal, cyber-barricade, rooftop-dish, noodle-bar, neon-alley; or noodle-kiosk, synth-bar-counter, neon-sign-rig, holo-vending, chrome-barstool, steam-vent-unit, alley-booth or cyber-alley-bar |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit datacenter

Generate procedural server farm, quantum core and cyber-vault prop assets.

```sh
kiln gen kit datacenter [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `cyber-cyan` | material and lighting finish: cyber-cyan, enterprise-dark, cleanroom-silver, breach-crimson |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched vault lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `server-aisle` | datacenter prop preset: server-aisle, quantum-core, cooling-chiller, cable-bridge, biometric-gate, holo-terminal, battery-bank, datacenter-hall |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit dentist

Generate procedural dental clinic, articulated dental chair, overhead lamp, instrument tray and sterilizer cabinet prop assets.

```sh
kiln gen kit dentist [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `modern-mint` | material and lighting finish: modern-mint, retro-cream, clinical-sky, noir-vintage |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched dental clinic lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `dental-chair` | dentist prop preset: dental-chair, instrument-delivery, overhead-lamp, sterilizer-cabinet, xray-arm, doctor-stool, rinse-sink-unit, dental-operatory |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit desert

Generate procedural desert oasis pool, nomad tent, sandstone arch, date palm, obelisk, caravan camp, cactus cluster, and desert diorama assets.

```sh
kiln gen kit desert [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-biome biome` | `sahara` | desert material biome: sahara, red-rock, dunes-gold, moonlit |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with sun-baked desert lighting and hero framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `oasis-pool` | desert environment preset: oasis-pool, nomad-tent, sandstone-arch, date-palm, desert-obelisk, caravan-camp, cactus-cluster, desert-diorama |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln gen kit diner

Generate procedural 1950s retro diner, cafe and roadside eatery props (booths, chrome counters, jukeboxes, neon signs, milkshake bars, menu boards, patio tables and retro diners).

```sh
kiln gen kit diner [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `cherry-50s` | material finish: cherry-50s, mint-pastel, neon-midnight, wasteland-rust |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with retro diner neon lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `diner-booth` | retro diner preset: diner-booth, chrome-counter, jukebox, neon-sign, milkshake-bar, menu-board, patio-table, retro-diner |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit distillery

Generate procedural craft whisky and moonshine copper-still distillery, mash tun, barrel rick, worm condenser, spirit safe, bottling line, tasting bar, and stillhouse hall assets.

```sh
kiln gen kit distillery [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-finish finish` | `highland-copper` | regional material finish: highland-copper, kentucky-bourbon, victorian-gin, backwoods-tin |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with stillhouse lighting and hero framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `copper-still` | craft distillery preset: copper-still, mash-tun, barrel-rick, worm-condenser, spirit-safe, bottling-line, tasting-bar, stillhouse-hall; kiln gen mesh distillery makes more stills, among them moonshine and column stills and an alembic; kiln gen kit winery makes a copper still and a tasting bar among wine-making props |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln gen kit dock

Generate procedural waterline-aligned piers, docks, lighthouses, harbor cranes, buoys and seawall bollards.

```sh
kiln gen kit dock [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-deck-height metres` | `1.2` | deck elevation above waterline Y=0 in metres |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length metres` | `8` | structure length along Z (or tower/boom reference) in metres |
| `-o .glb` |  | output .glb file (required) |
| `-scale factor` | `1` | uniform scale factor applied to the generated asset |
| `-seed seed` | `1` | deterministic RNG seed for plank and prop variations |
| `-theme theme` | `wooden` | material theme: wooden, industrial, medieval, coastal |
| `-type type` | `pier` | waterfront asset type: pier, dock-l, boathouse, lighthouse, crane, buoy, bollard-row; kiln gen mesh lighthouse makes a standalone parametric lighthouse tower; kiln gen mesh pier makes one pier, dock or quay with its own controls; kiln gen kit marina makes a boathouse among fishing-harbor props and kiln gen kit boathouse a rowing club house |
| `-water-depth metres` | `2.5` | piling/foundation submersion depth below waterline Y=0 in metres |
| `-width metres` | `3.2` | structure width along X (or base diameter reference) in metres |

## kiln gen kit dojo

Generate procedural East Asian dojo pavilions, arched bridges, stone lanterns, bamboo fences, zen gardens, katana stands and cherry blossom trees.

```sh
kiln gen kit dojo [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with serene seasonal lighting |
| `-season palette` | `spring` | seasonal palette: spring, autumn, winter, night |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `dojo-hall` | dojo preset: dojo-hall, arched-bridge, stone-lantern, bamboo-fence, zen-garden, katana-stand, cherry-tree, dojo-courtyard; kiln gen kit pagoda has more stone lanterns, zen gardens and bridges, with pagodas and a teahouse |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit dungeon

Generate a procedural BSP or ASCII tilemap-to-3D game dungeon level.

```sh
kiln gen kit dungeon [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-ceiling` |  | generate ceiling slabs over walkable cells |
| `-ceiling-color #rrggbb` | `#4e4a45` | ceiling material base sRGB #rrggbb color |
| `-floor-color #rrggbb` | `#6f6a63` | floor material base sRGB #rrggbb color |
| `-grid metres` | `2` | grid cell size in metres |
| `-height metres` | `3` | wall height in metres |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-map file` |  | ASCII 2D tilemap file (# wall, . floor, D door, P pillar, S stairs, C chest, L light, @ player); omits procedural BSP generation |
| `-o .glb` |  | output .glb file (required) |
| `-rooms N` | `6` | target room count N for procedural BSP generation (1-64) |
| `-scene file` |  | optional .scene.yaml file referencing the exported .glb with point lights at every L marker |
| `-seed seed` | `1` | deterministic RNG seed for procedural generation |
| `-size WxD` | `20x20` | procedural dungeon grid dimensions WxD in cells (9x9 to 128x128) |
| `-trim-color #rrggbb` | `#595047` | trim material base sRGB #rrggbb color |
| `-wall-color #rrggbb` | `#8d867b` | wall material base sRGB #rrggbb color |
| `-wall-thickness metres` | `0.3` | wall slab and doorway thickness in metres |

## kiln gen kit dyehouse

Generate procedural historical textile dyehouse & silk-dyeing courtyard, dye vat, drying rack and indigo cauldron prop assets.

```sh
kiln gen kit dyehouse [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `fez-terracotta` | material and lighting finish: fez-terracotta, kyoto-indigo, venetian-crimson, saffron-bazaar |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched dyehouse courtyard lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `dye-vat` | dyehouse prop preset: dye-vat, drying-rack, indigo-cauldron, fabric-bolt-shelf, pigment-bench, cloth-wringer, dye-jar-rack, dyehouse-yard |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit excavation

Generate procedural archaeological dig site, fossil grid, shade canopy, sifting screen and field tent prop assets.

```sh
kiln gen kit excavation [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `sahara-sand` | material and lighting finish: sahara-sand, badlands-ochre, jungle-clay, tundra-shale |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched dig site lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `grid-trench` | excavation prop preset: grid-trench, sifting-screen, field-tent, artifact-table, shade-canopy, crate-stack, floodlight-tripod, dig-site |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit factory

Generate procedural assembly-line factory props: conveyor belts, 6-axis robot arms, stamping presses, pallet jacks, overhead gantries, safety barriers, control booths and assembly lines.

```sh
kiln gen kit factory [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `safety-yellow` | visual finish: safety-yellow, robotics-orange, cleanroom-white, rust-foundry |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with industrial high-bay lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `conveyor-belt` | factory preset: conveyor-belt, robot-arm, stamping-press, pallet-jack, overhead-gantry, safety-barrier, control-booth, assembly-line |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit farm

Generate procedural rural farm, barn, windmill, well, scarecrow, haystack, farm cart, crop plot, and farmstead diorama assets.

```sh
kiln gen kit farm [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-crop crop` | `wheat` | crop variety for crop-plot, farm-cart, and farmstead crop: wheat, pumpkin, cabbage |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-finish finish` | `classic` | architectural and seasonal material finish: classic, medieval, nordic, autumn |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with sunny golden countryside lighting and hero framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `barn` | rural farm preset: barn, windmill, well, scarecrow, haystack, farm-cart, crop-plot, farmstead |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln gen kit firestation

Generate procedural fire station, emergency and rescue prop assets (fire hydrants, hose reels, alarm boxes, fire pole bays, gear lockers, rescue racks, dispatch consoles and firehouse bay vignettes).

```sh
kiln gen kit firestation [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-finish finish` | `classic-red` | firehouse architectural finish: classic-red, brick-heritage, modern-steel, night-alert |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with firehouse lighting and hero framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `fire-hydrant` | fire station prop preset: fire-hydrant, hose-reel, alarm-box, fire-pole-bay, gear-locker, rescue-rack, dispatch-console, firehouse-bay |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln gen kit floorplan

Generate a walkable multi-storey building interior and its room graph from a footprint.

```sh
kiln gen kit floorplan [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-corridor-width metres` | `1.5` | smallest clear corridor width in metres |
| `-depth metres` |  | preset footprint depth along Z in metres (0 uses 8 for rect, 14 otherwise) |
| `-door-height metres` | `2.1` | doorway height in metres |
| `-door-width metres` | `0.9` | doorway width in metres |
| `-engine engine` |  | also write the level for this engine beside -o: nsgo, an NSGo Game \<stem>.scene.yaml that keeps it editable as CSG, each storey and the roof a combiner with a collider whose box primitives are the walls, slabs and trim and whose subtract boxes are the doorways and windows, with its \<stem>.\<material>.material.yaml files and the stairs and furniture in \<stem>.props.glb |
| `-floor-height metres` | `3.2` | floor-to-floor height in metres |
| `-floors N` | `2` | number of storeys N (1-12) |
| `-footprint shape` | `rect` | footprint shape (rect, l, u, t) sized by -width and -depth, or corners "x,z x,z ..." in metres with axis-aligned edges on a 0.5 m grid |
| `-furnish` |  | furnish rooms by type: living, bed, kitchen, office and storage |
| `-graph JSON` |  | room graph JSON file (empty writes \<out>.rooms.json) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-min-room metres` | `2.4` | smallest clear room width and depth in metres |
| `-o .glb` |  | output .glb file |
| `-seed seed` | `1` | deterministic seed for the room layout, lit windows and furniture |
| `-style style` | `modern` | facade, stairs and furniture style: medieval, modern, scifi, warehouse, tower |
| `-wall-thickness metres` | `0.15` | interior wall thickness in metres |
| `-width metres` |  | preset footprint width along X in metres (0 uses 12 for rect, 16 for l, 18 for u and t) |

## kiln gen kit floristry

Generate procedural boutique flower shop, tiered bloom stand, glass floral cooler and wrapping counter prop assets.

```sh
kiln gen kit floristry [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `parisian-pastel` | material and lighting finish: parisian-pastel, provence-sage, terracotta-bloom, midnight-orchid |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched boutique floral lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `bloom-stand` | floristry prop preset: bloom-stand, floral-cooler, wrapping-counter, flower-cart, potting-bench, ribbon-rack, arch-trellis, florist-boutique |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit forge

Generate procedural medieval blacksmith forge, anvil, and armory workshop assets (stone hearths, anvil blocks, quench troughs, grindstones, bellows, workbenches, armor stands, and smithy dioramas).

```sh
kiln gen kit forge [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-finish finish` | `medieval` | masonry and metal finish: medieval, dwarven, nordic, imperial |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | toggle glowing embers and white-hot steel billet (false for cold unlit forge) |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with warm forge-fire lighting and hero framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `stone-hearth` | blacksmith workshop preset: stone-hearth, anvil-block, quench-trough, grindstone, bellows, workbench, armor-stand, smithy-shop |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln gen kit fortress

Generate procedural medieval castle keeps, gatehouses, towers, curtain walls, barbicans and walled citadels.

```sh
kiln gen kit fortress [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-piece piece` | `fortress` | fortress piece: keep, gatehouse, corner-tower, curtain-wall, barbican, fortress; kiln gen mesh castle makes a whole castle with its size, tower count and colors to set, and kiln gen kit castle its furniture |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic RNG seed |
| `-size metres` |  | primary footprint or citadel span in metres (0 uses piece default) |
| `-theme theme` | `stone` | material theme: stone, sandstone, obsidian, snow |
| `-tower-height metres` |  | tower or keep height in metres (0 uses piece default) |
| `-wall-height metres` |  | curtain wall rampart height in metres (0 uses default) |

## kiln gen kit forum

Generate procedural classical Roman forum and aqueduct props (arcade bays, Corinthian columns, triumphal arches, chariots, mosaic plinths, marble rostra, aqueduct bays and Roman forum vignettes).

```sh
kiln gen kit forum [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-finish finish` | `imperial-marble` | atmospheric material finish: imperial-marble, travertine-sun, bronze-senate, ruined-pompeii |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with Mediterranean sky and Roman brazier lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `roman-arch` | Roman architecture/prop preset: roman-arch, corinthian-column, triumphal-arch, chariot-prop, mosaic-plinth, marble-rostra, aqueduct-bay, roman-forum; kiln gen mesh colosseum makes the amphitheater itself |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln gen kit foundry

Generate procedural industrial iron foundry, molten crucible, drop-hammer press and ingot mold prop assets.

```sh
kiln gen kit foundry [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `bessemer-soot` | material and lighting finish: bessemer-soot, rust-mill, dwarven-bronze, modern-arc |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched foundry lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `blast-furnace` | foundry prop preset: blast-furnace, molten-crucible, drop-hammer, ingot-mold-table, slag-cart, quench-tank, overhead-ladle, iron-foundry |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit gasstation

Generate procedural roadside gas-station fuel pumps, canopy bays, tire stacks, hydraulic lifts, tool chests, price pylons, oil drum racks and service stations.

```sh
kiln gen kit gasstation [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `route66-retro` | visual finish: route66-retro, modern-highway, neon-midnight, wasteland-rust |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with highway forecourt lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `fuel-pump` | gasstation preset: fuel-pump, canopy-bay, tire-stack, hydraulic-lift, tool-chest, price-pylon, oil-drum-rack, service-station; kiln gen mesh gasstation makes a canopy over its pumps with its size and number of pump islands to set |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit glassworks

Generate procedural artisan glassblowing studio, glory-hole furnace, marver bench and stained-glass prop assets.

```sh
kiln gen kit glassworks [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `murano-amber` | material and lighting finish: murano-amber, bohemian-cobalt, venetian-brick, modern-hotshop |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched hotshop lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `glory-furnace` | glassworks prop preset: glory-furnace, marver-table, gaffer-bench, annealing-kiln, blowpipe-rack, stained-glass-frame, vase-pedestal, glassworks-studio |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit graveyard

Generate procedural gothic graveyard props, tombstones, crypts, iron fences, dead trees and cemetery plots.

```sh
kiln gen kit graveyard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with moonlit foggy gothic lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `headstone` | graveyard preset: headstone, obelisk, crypt, iron-fence, cemetery-gate, stone-coffin, dead-tree, cemetery-plot; kiln gen mesh graveyard makes a whole graveyard with its size, number of graves and colors to set |
| `-weathered amount` | `0.5` | weathering, moss tint, tilt and stone roughness amount (0..1) |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit greenhouse

Generate procedural botanical greenhouse and conservatory prop assets (glass-house, potting-bench, terrarium-dome, planter-bed, hanging-baskets, watering-station, trellis-arbor, and conservatory).

```sh
kiln gen kit greenhouse [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-finish finish` | `victorian-iron` | botanical material finish: victorian-iron, cottage-cedar, botanical-white, hydro-scifi |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with botanical lighting and hero framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `glass-house` | botanical greenhouse preset: glass-house, potting-bench, terrarium-dome, planter-bed, hanging-baskets, watering-station, trellis-arbor, conservatory; kiln gen kit botanical makes a show garden with a gazebo, koi fountain and palms, and kiln gen mesh greenhouse makes the building with its size and colors to set |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln gen kit ground

Make the ground of a scene: uneven grass, forest floor, sand or snow with a worn path and a clearing, strewn with tufts, stones and flowers, and stand props on it without floating.

```sh
kiln gen kit ground [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-at x,z` |  | report the ground's height at x,z; repeat it or separate several by ';'. Without -o it only reports |
| `-biome biome` | `meadow` | biome: meadow, forest, autumn, desert, snow |
| `-clearing x,z,radius` |  | worn bare clearing x,z,radius; repeat it or separate several by ';', none for none (default one just in front of the middle) |
| `-edge edge` | `cut` | edge: cut, a block with its soil showing, or soft, a mound that runs out flat into its surroundings |
| `-flowers multiple` | `1` | how many flowers, as a multiple of the biome's own; 0 for none |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file: the ground as ground, ground\_sides, ground\_grass, ground\_stones, ground\_flowers and ground\_leaves, and each prop under its own node |
| `-path "x,z x,z ..."` |  | worn path through the points "x,z x,z ..."; repeat it or separate several by ';', none for none (default from the first clearing to the front edge) |
| `-path-width metres` |  | path width in metres (default one that suits the size) |
| `-prop file@x,z[,yaw[,scale]]` |  | stand a model on the ground: file@x,z\[,yaw\[,scale\]\], yaw in degrees about Y; the ground is levelled under it and kept clear around it. Repeat it or separate several by ';' |
| `-relief metres` |  | height in metres between hollows and rises (default one that suits the size; 0 is flat) |
| `-seed seed` | `1` | deterministic random seed |
| `-size metres` | `12` | ground size in metres, W or WxD along X and Z, centred on the origin |
| `-stones multiple` | `1` | how many stones, as a multiple of the biome's own; 0 for none |
| `-texture texels` | `2048` | side of the ground's one unrepeated texture in texels: 256, 512, 1024, 2048 or 4096 |
| `-texture-props` | `true` | give the props' flat-coloured materials the surfaces kiln texture -auto gives; false keeps them as they are |
| `-tufts multiple` | `1` | how many grass tufts, ferns and leaves, as a multiple of the biome's own; 0 for none |

## kiln gen kit gym

Generate procedural boxing rings, squat racks, treadmills, dumbbell racks, punching bags, bench presses, locker banks and fitness studio vignettes.

```sh
kiln gen kit gym [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `oldschool-boxing` | visual finish: oldschool-boxing, modern-chrome, neon-crossfit, underground-iron |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched gym lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `boxing-ring` | gym preset: boxing-ring, squat-rack, treadmill, dumbbell-rack, punching-bag, bench-press, locker-bank, fitness-studio; kiln gen kit boxing makes a boxing gym, with a ring, heavy and speed bags and a bell desk |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit hangar

Generate procedural aviation hangar, maintenance bay, tow tractor and runway-support prop assets.

```sh
kiln gen kit hangar [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `airbase-olive` | material and lighting finish: airbase-olive, civil-white, carrier-gray, scifi-alloy |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched hangar lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `truss-bay` | hangar prop preset: truss-bay, boarding-stairs, tow-tug, engine-stand, gpu-cart, tool-chest, fuel-bowser, hangar-bay |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit helipad

Generate procedural rooftop and military helipad, windsock, fuel bowser and beacon prop assets.

```sh
kiln gen kit helipad [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `rooftop-civil` | material and lighting finish: rooftop-civil, hospital-medevac, military-olive, offshore-deck |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched rooftop helipad lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `landing-deck` | helipad prop preset: landing-deck, windsock-mast, fuel-bowser, foam-cannon, beacon-array, control-kiosk, safety-net-rail, rooftop-helipad; kiln gen mesh helipad makes parametric landing pads and elevated landing deck platforms |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit industrial

Generate procedural industrial factory, refinery, scaffolding, pipeline, and machinery props.

```sh
kiln gen kit industrial [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path showcasing the asset |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-tiers N` | `2` | vertical tier count N for multi-tier presets (1-8) |
| `-type preset` | `scaffolding` | industrial asset preset: scaffolding, storage-tank, generator, conveyor, pipe-rack, silo, pallet-stack, control-panel |
| `-weathered factor` | `0.35` | rust/grime weathering factor in \[0, 1\] |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln gen kit island

Generate a procedural coastal island or archipelago (.glb + optional .scene.yaml).

```sh
kiln gen kit island [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-foliage density` | `0.5` | with -scene, dry-land foliage and rock scatter density in \[0, 1\] |
| `-height metres` | `16` | peak elevation in metres (1-200) |
| `-islets count` | `2` | satellite islet count around the main island (0-8) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-radius metres` | `45` | main island radius in metres (8-500) |
| `-resolution N` | `160` | grid cells per axis N (clamped 16-160) |
| `-scene .scene.yaml` |  | optional companion NSGo Game v4 .scene.yaml path with trees, rocks, plants, the open sea and a sky; their files are written beside it as \<scene>\_tree\_0.glb, \<scene>\_rock\_0.glb and so on |
| `-seed seed` | `1` | deterministic RNG seed |
| `-type preset` | `tropical` | island preset: tropical, volcanic, nordic, atoll, rocky-crag |

## kiln gen kit izakaya

Generate procedural Japanese izakaya, ramen yatai, sushi counters, noren arches, chochin lantern clusters, sake barrel walls, vending machines and tatami booths, and sushi bar props (hinoki counter, neta showcase, conveyor belt, sake shelf, noren entry, lantern rack and a whole sushi bar).

```sh
kiln gen kit izakaya [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override asset depth in metres (0 uses preset default); for -type hinoki-counter, neta-showcase, conveyor-belt, sake-bar-shelf, noren-entry, sushi-booth, lantern-rack or sushi-izakaya: override prop depth in metres (0 uses preset default) |
| `-finish finish` | `shinjuku-night` | material and lighting finish: shinjuku-night, kyoto-cedar, neon-alley, rainy-noir; for -type hinoki-counter, neta-showcase, conveyor-belt, sake-bar-shelf, noren-entry, sushi-booth, lantern-rack or sushi-izakaya: material and lighting finish: edomae-hinoki, kyoto-lacquer, neon-shinjuku, modern-slate, default edomae-hinoki |
| `-height metres` |  | override asset height in metres (0 uses preset default); for -type hinoki-counter, neta-showcase, conveyor-belt, sake-bar-shelf, noren-entry, sushi-booth, lantern-rack or sushi-izakaya: override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with night alleyway lighting; for -type hinoki-counter, neta-showcase, conveyor-belt, sake-bar-shelf, noren-entry, sushi-booth, lantern-rack or sushi-izakaya: optional NSGo Game v4 .scene.yaml path with finish-matched izakaya lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `ramen-yatai` | izakaya preset: ramen-yatai, sushi-counter, noren-arch, lantern-cluster, sake-wall, vending-machine, tatami-booth, izakaya-alley; or hinoki-counter, neta-showcase, conveyor-belt, sake-bar-shelf, noren-entry, sushi-booth, lantern-rack or sushi-izakaya |
| `-width metres` |  | override asset width in metres (0 uses preset default); for -type hinoki-counter, neta-showcase, conveyor-belt, sake-bar-shelf, noren-entry, sushi-booth, lantern-rack or sushi-izakaya: override prop width in metres (0 uses preset default) |

## kiln gen kit jazzclub

Generate procedural underground jazz club, grand piano stage, velvet booths, brass mic and speakeasy bar prop assets.

```sh
kiln gen kit jazzclub [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `blue-note-indigo` | material and lighting finish: blue-note-indigo, harlem-amber, velvet-crimson, noir-brass |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched moody jazz club lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `grand-piano` | jazz club prop preset: grand-piano, upright-bass-stand, drum-kit-riser, vintage-mic-stand, velvet-booth, cocktail-table, speakeasy-bar, jazz-club-stage |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit jungle

Generate procedural Mesoamerican jungle temple, overgrown ziggurat and ancient relic prop assets (step ziggurats, jaguar statues, vine pillars, sun altars, rope bridges, stone totems, cenote pools and jungle sanctum vignettes), and jungle ruin sanctuary props (idol altar, mossy stele, ruined archway, brazier plinth, offering basin, totem pillar, stepped dais and a whole sanctuary).

```sh
kiln gen kit jungle [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default); for -type idol-altar, mossy-stele, ruined-archway, brazier-plinth, offering-basin, totem-pillar, stepped-dais or jungle-sanctuary: override prop depth in metres (0 uses preset default) |
| `-finish finish` | `mossy-mayan` | atmospheric material finish: mossy-mayan, golden-eldorado, obsidian-aztec, twilight-jade; for -type idol-altar, mossy-stele, ruined-archway, brazier-plinth, offering-basin, totem-pillar, stepped-dais or jungle-sanctuary: material and lighting finish: mayan-jade, angkor-moss, obsidian-sun, sunken-coral, default mayan-jade |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default); for -type idol-altar, mossy-stele, ruined-archway, brazier-plinth, offering-basin, totem-pillar, stepped-dais or jungle-sanctuary: override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with jungle canopy sky and temple brazier lighting; for -type idol-altar, mossy-stele, ruined-archway, brazier-plinth, offering-basin, totem-pillar, stepped-dais or jungle-sanctuary: optional NSGo Game v4 .scene.yaml path with finish-matched jungle ruin lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `step-ziggurat` | jungle temple preset: step-ziggurat, jaguar-statue, vine-pillar, sun-altar, rope-bridge, stone-totem, cenote-pool, jungle-sanctum; or idol-altar, mossy-stele, ruined-archway, brazier-plinth, offering-basin, totem-pillar, stepped-dais or jungle-sanctuary |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default); for -type idol-altar, mossy-stele, ruined-archway, brazier-plinth, offering-basin, totem-pillar, stepped-dais or jungle-sanctuary: override prop width in metres (0 uses preset default) |

## kiln gen kit lab

Generate procedural sci-fi research lab equipment, cryo-pods, server racks and bio-containment kits.

```sh
kiln gen kit lab [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override asset depth in metres (0 uses preset default) |
| `-glow intensity` | `1.5` | emissive glow intensity (0..3) for bio-fluid, holograms and status LEDs |
| `-height metres` |  | override asset height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml file with cool clinical sci-fi lab lighting and hero framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-theme theme` | `clean-white` | lab material and lighting theme: clean-white, clinical-teal, dark-ops, amber-hazard, bio-green |
| `-type preset` | `cryo-pod` | sci-fi lab asset preset: cryo-pod, server-rack, bio-tank, holo-table, med-bay, lab-bench, containment-door, research-bay |
| `-width metres` |  | override asset width in metres (0 uses preset default) |

## kiln gen kit laundromat

Generate procedural retro coin laundromat, front-load washer, folding table and neon sign prop assets.

```sh
kiln gen kit laundromat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `retro-mint` | material and lighting finish: retro-mint, brooklyn-chrome, pastel-peach, midnight-neon |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched laundromat lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `washer-bank` | laundromat prop preset: washer-bank, dryer-stack, folding-table, laundry-cart, detergent-vending, change-machine, waiting-bench, coin-laundromat |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit library

Generate procedural fantasy library bookcases, brass orreries, refracting telescopes, scholar desks, grimoire lecterns, globe stands, scroll racks and observatory studies.

```sh
kiln gen kit library [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `mahogany` | material finish: mahogany, arcane, royal-ivory, gothic |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with warm candlelit/starlit study lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `grand-bookcase` | library preset: grand-bookcase, orrery, telescope, scholar-desk, lectern, globe-stand, scroll-rack, observatory-study |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit lighthouse

Generate procedural coastal lighthouse, Fresnel lens lantern room, foghorn station and maritime navigation assets (bell buoys, sea walls, lifeboat davits, harbor cranes, anchor monuments and coastal headlands).

```sh
kiln gen kit lighthouse [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `maine-striped` | material and lighting finish: maine-striped, atlantic-stone, nordic-red, storm-weathered, or with the coastal kit types new-england, nordic-stone, weathered-iron, storm-beacon (default new-england) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched coastal lighthouse lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `beacon-tower` | lighthouse prop preset: beacon-tower, fresnel-lantern, foghorn-shed, keeper-desk, lifeboat-davit, mooring-bollard, channel-buoy, coastal-station, or one of the coastal kit types lighthouse-tower, granite-foghorn-shed, buoy-bell, sea-wall, gooseneck-davit, harbor-crane, anchor-monument, coastal-headland; kiln gen mesh lighthouse makes a single parametric lighthouse tower |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit loot

Generate procedural RPG dungeon interactive loot props and clutter (chests, mimics, alchemy tables, bookshelves, weapon racks, braziers, cages, and treasure vaults).

```sh
kiln gen kit loot [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with moody torchlit dungeon framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-state state` | `open` | interactive prop state: closed, open, looted |
| `-tier tier` | `rare` | rarity tier controlling metal trim and arcane glow: common, rare, epic, legendary |
| `-type preset` | `treasure-chest` | dungeon loot preset: treasure-chest, mimic-chest, alchemy-table, bookshelf, weapon-rack, brazier, iron-cage, treasure-vault |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln gen kit magicshop

Generate procedural fantasy magic shop, enchanting table and relic bazaar prop assets.

```sh
kiln gen kit magicshop [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `arcane-violet` | material and lighting finish: arcane-violet, gilded-ivory, eldritch-emerald, crimson-occult |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched arcane lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `enchant-altar` | magic shop prop preset: enchant-altar, wand-display, crystal-orb-stand, scroll-counter, floating-candles, rune-portal, spellbook-case, arcane-emporium |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit mall

Generate procedural shopping mall, atrium and retail storefront prop assets (glass kiosks, mannequin displays, checkout lanes, atrium fountains, directory totems, food-court tables, planter benches and mall concourse vignettes).

```sh
kiln gen kit mall [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-finish finish` | `modern-terrazzo` | mall material finish: retro-80s-neon, modern-terrazzo, luxury-brass, abandoned-mall |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with mall atrium skylight and accent lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `glass-kiosk` | shopping mall preset: glass-kiosk, mannequin-display, checkout-lane, atrium-fountain, directory-totem, foodcourt-table, planter-bench, mall-concourse |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln gen kit marina

Generate procedural coastal marina, yacht pier and fishing village prop assets (fishing trawlers, wooden piers, fish stalls, lobster traps, net racks, fuel docks, boathouses and marina cove vignettes).

```sh
kiln gen kit marina [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-finish finish` | `new-england-cedar` | regional material finish: new-england-cedar, mediterranean-white, nordic-red, foggy-harbor |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with coastal sky and pier lantern lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `fishing-trawler` | coastal marina preset: fishing-trawler, wooden-pier, fish-stall, lobster-traps, net-rack, fuel-dock, boathouse, marina-cove; kiln gen kit dock makes a boathouse among piers, cranes and buoys and kiln gen kit boathouse a rowing club house |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln gen kit mine

Generate procedural underground mine shafts, portals, ore veins and mining machinery props (.glb + optional .scene.yaml).

```sh
kiln gen kit mine [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | depth override in metres (omit for preset default) |
| `-height metres` |  | height override in metres (omit for preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-ore variant` | `gold` | ore mineral variant: gold, iron, crystal, coal, mithril |
| `-scene .scene.yaml` |  | optional companion .scene.yaml file with underground lantern lighting and camera framing |
| `-seed seed` | `1` | deterministic RNG seed |
| `-type preset` | `mine-portal` | mine preset: mine-portal, timber-frame, ore-vein, mine-hoist, ore-cart-dump, rail-switch, explosive-crate, mine-chamber |
| `-width metres` |  | width override in metres (omit for preset default) |

## kiln gen kit monastery

Generate procedural medieval cloister arches, stained windows, pipe organs, nave pews, bell towers, altar shrines, scriptorium desks and cloister courtyards.

```sh
kiln gen kit monastery [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `gothic-limestone` | visual finish: gothic-limestone, abbey-sandstone, candlelit-crypt, ruined-moss |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with cloister and sanctuary lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `cloister-arch` | monastery preset: cloister-arch, stained-window, pipe-organ, pew-row, bell-tower, altar-shrine, scriptorium-desk, cloister-courtyard |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit museum

Generate procedural museum, art gallery, and exhibition hall prop assets (pedestal cases, framed paintings, velvet stanchions, fossil skeletons, marble busts, info plaques, gallery benches and exhibition halls).

```sh
kiln gen kit museum [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-finish finish` | `classical-marble` | curatorial material finish: classical-marble, modern-minimal, egyptian-gold, nocturne-heist |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with gallery lighting and hero framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `pedestal-case` | museum prop preset: pedestal-case, framed-painting, velvet-stanchion, fossil-skeleton, marble-bust, info-plaque, gallery-bench, exhibition-hall |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln gen kit newsroom

Generate procedural retro newspaper newsroom, typewriter desk, light-table, teletype and corkboard prop assets.

```sh
kiln gen kit newsroom [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `manhattan-oak` | material and lighting finish: manhattan-oak, noir-steel, fleet-brass, midcentury-teal |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched newsroom lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `reporter-desk` | newsroom prop preset: reporter-desk, layout-light-table, teletype-unit, archive-file-bank, story-corkboard, editor-podium, coffee-cart, editorial-newsroom |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit newsstand

Generate procedural city street newsstand, magazine kiosk, phone booth and metro entrance prop assets.

```sh
kiln gen kit newsstand [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `manhattan-green` | material and lighting finish: manhattan-green, paris-morris, london-red, tokyo-neon |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched city street lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `corner-newsstand` | newsstand prop preset: corner-newsstand, magazine-rack, phone-booth, newspaper-box, metro-kiosk-sign, sidewalk-bench, poster-column, city-street-corner |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit observatory

Generate procedural astronomical observatory, brass telescope dome and star-chart study prop assets.

```sh
kiln gen kit observatory [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `victorian-brass` | material and lighting finish: victorian-brass, royal-greenwich, modern-titanium, arcane-astral |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched observatory lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `refractor-scope` | observatory prop preset: refractor-scope, orrery-stand, dome-arch, star-chart-desk, celestial-globe, lens-cabinet, astrolabe-pedestal, observatory-rotunda |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit office

Generate procedural modern office workstations, cubicle pods, conference tables, filing cabinets, water coolers, whiteboards, server cabinets and office floors.

```sh
kiln gen kit office [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `corporate-gray` | office material finish: corporate-gray, startup-wood, minimal-white, night-ops |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with office lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `workstation` | modern office prop preset: workstation, cubicle-pod, conference-table, filing-cabinet, water-cooler, whiteboard, server-cabinet, office-floor |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit oilrig

Generate procedural offshore oil rig derrick tower, pipe manifold, mud pump skid, offshore crane, flare stack, lifeboat davit, steel catwalk, and drilling deck assets.

```sh
kiln gen kit oilrig [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-finish finish` | `north-sea-rust` | offshore industrial material finish: north-sea-rust, gulf-yellow, arctic-slate, cyber-offshore |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with marine atmospheric lighting and hero framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `derrick-tower` | offshore oil rig preset: derrick-tower, pipe-manifold, mud-pump-skid, offshore-crane, flare-stack, lifeboat-davit, steel-catwalk, oilrig-deck |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln gen kit orchard

Generate procedural medieval orchard fruit trees, beehive stands, cider presses, harvest crates, stone wells, wicker baskets, wheelbarrows and orchard groves.

```sh
kiln gen kit orchard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `autumn-apple` | visual finish: autumn-apple, spring-blossom, citrus-mediterranean, golden-harvest |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with pastoral orchard sunlight |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `fruit-tree` | orchard preset: fruit-tree, beehive-stand, cider-press, harvest-crates, stone-well, wicker-baskets, wheelbarrow, orchard-grove |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit outpost

Generate procedural sci-fi planetary outpost, habitat dome and Mars rover prop assets.

```sh
kiln gen kit outpost [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `nasa-white` | material and lighting finish: nasa-white, mars-ochre, lunar-titanium, cyber-frontier |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched planetary lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `hab-dome` | planetary outpost prop preset: hab-dome, airlock-module, mars-rover, hydro-pod, comms-array, solar-wing, cargo-pod, planetary-base |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit pagoda

Generate procedural East-Asian pagodas, stone lanterns, bamboo fountains, tea pavilions, moon bridges, zen gardens and incense censers, and Japanese teahouse props (tea table, garden lantern and fountain, engawa deck, tokonoma alcove, tea hearth, garden bridge and a whole teahouse).

```sh
kiln gen kit pagoda [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override asset depth in metres (0 uses preset default); for -type tea-table, tea-garden-lantern, tea-garden-fountain, engawa-deck, tokonoma-alcove, tea-hearth, garden-bridge or zen-teahouse: override prop depth in metres (0 uses preset default) |
| `-finish finish` | `vermilion-classic` | material and lighting finish: vermilion-classic, cedar-zen, autumn-gold, mist-jade; for -type tea-table, tea-garden-lantern, tea-garden-fountain, engawa-deck, tokonoma-alcove, tea-hearth, garden-bridge or zen-teahouse: material and lighting finish: kyoto-cedar, autumn-maple, moss-granite, snow-hinoki, default kyoto-cedar |
| `-height metres` |  | override asset height in metres (0 uses preset default); for -type tea-table, tea-garden-lantern, tea-garden-fountain, engawa-deck, tokonoma-alcove, tea-hearth, garden-bridge or zen-teahouse: override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with tranquil finish-matched lighting; for -type tea-table, tea-garden-lantern, tea-garden-fountain, engawa-deck, tokonoma-alcove, tea-hearth, garden-bridge or zen-teahouse: optional NSGo Game v4 .scene.yaml path with finish-matched teahouse lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `tiered-pagoda` | pagoda or zen garden preset: tiered-pagoda, stone-lantern, bamboo-fountain, tea-pavilion, moon-bridge, zen-garden, incense-censer, zen-courtyard; or tea-table, tea-garden-lantern, tea-garden-fountain, engawa-deck, tokonoma-alcove, tea-hearth, garden-bridge or zen-teahouse; kiln gen mesh pagoda makes one tower with its tiers and colors to set, Japanese, Chinese, castle, stone or belltower, and kiln gen kit dojo a martial arts hall and its garden |
| `-width metres` |  | override asset width in metres (0 uses preset default); for -type tea-table, tea-garden-lantern, tea-garden-fountain, engawa-deck, tokonoma-alcove, tea-hearth, garden-bridge or zen-teahouse: override prop width in metres (0 uses preset default) |

## kiln gen kit patisserie

Generate procedural Parisian patisserie, glass pastry vitrine, macaron tower, chocolate fountain and marble cafe counter prop assets.

```sh
kiln gen kit patisserie [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `paris-pistachio` | material and lighting finish: paris-pistachio, rose-macaron, belgian-cocoa, gilded-ivory |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched Parisian patisserie lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `pastry-vitrine` | patisserie prop preset: pastry-vitrine, macaron-tower, chocolate-fountain, marble-cafe-counter, bistro-table-set, cake-pedestal, bread-rack, parisian-patisserie |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit pharmacy

Generate procedural vintage apothecary and pharmacy cabinet, counter and glass jar display prop assets.

```sh
kiln gen kit pharmacy [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `victorian-walnut` | material and lighting finish: victorian-walnut, edwardian-cream, emerald-chemist, modern-dispensary |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched apothecary lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `apothecary-chest` | pharmacy prop preset: apothecary-chest, dispensary-counter, mortar-station, tincture-shelf, balance-scale, herb-drying-rack, glass-vitrine, vintage-pharmacy |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit planet

Generate a procedural cube-sphere planet of LOD tiles with an ocean, biome splatmaps and a scene.

```sh
kiln gen kit planet [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-atmosphere preset` |  | write Nishita sky parameters from a kiln render -sky-preset preset (noon, golden-hour, sunset, overcast or twilight) into the scene and manifest, the atmosphere scaled to the planet |
| `-frequency features` | `1.6` | noise features per planet radius; higher makes more, smaller continents |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-level level` | `1` | quadtree level: 2^level tiles along each cube face edge (0-4) |
| `-lods count` | `3` | LOD count per tile, each half the resolution of the last (1-6) |
| `-max-elevation metres` | `60` | height of the highest peaks above -radius in metres |
| `-noise basis` | `fbm` | relief basis: fbm, or ridged for fBm continents with ridged mountain ranges |
| `-o dir` | `out/planet` | short for -out-dir: the output dir |
| `-ocean share` | `0.6` | share of the surface under the sea (0-0.95; 0 for no ocean) |
| `-octaves count` | `6` | noise octave count (1-12) |
| `-out-dir directory` | `out/planet` | output directory for planet.scene.yaml, planet.json, preview.glb, preview.png, ocean.glb and tiles/ |
| `-preview-size pixels` | `256` | width in pixels of the equirectangular biome preview map preview.png; its height is half |
| `-radius metres` | `1000` | distance from the centre to the deepest ocean floor in metres |
| `-roughness gain` | `0.5` | fBm gain in \[0, 1\]: how much each finer octave adds |
| `-rules [name=]minAlt-maxAlt:minSlope-maxSlope[:concavity[:weight]][:latitude>t\|:latitude<t]` |  | comma-separated overrides of the biome layers seabed, sand, grass, desert, rock, snow and ice in kiln splat -rules grammar, where altitude is the fraction of -max-elevation and the only data map is latitude, 0 at the equator to 1 at the poles: \[name=\]minAlt-maxAlt:minSlope-maxSlope\[:concavity\[:weight\]\]\[:latitude>t\|:latitude\<t\] |
| `-sea-level fraction` | `0.4` | sea level as a fraction of -max-elevation above -radius (above 0, at most 0.8) |
| `-seed seed` |  | deterministic seed of the relief |
| `-skirt metres` |  | skirt depth in metres hiding cracks between tiles at different LODs (0 sizes it from the widest crack the LOD chain opens) |
| `-tile-res cells` | `32` | LOD0 cells along each tile edge, a power of two (4-128) |

## kiln gen kit planetarium

Generate procedural planetarium, space-museum and rocket-launch prop assets.

```sh
kiln gen kit planetarium [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `apollo-retro` | material and lighting finish: apollo-retro, deep-cosmos, modern-white, brass-orrery |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched observatory lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `star-projector` | planetarium prop preset: star-projector, dome-seating, rocket-gantry, lunar-lander, satellite-dish, mission-desk, planet-mobile, space-exhibit; kiln gen mesh planetarium makes one star projector with its own controls |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit police

Generate procedural police precinct, detective office and evidence room prop assets.

```sh
kiln gen kit police [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type type` | `detective-desk` | police precinct prop type: detective-desk, evidence-board, mugshot-wall, holding-bench, dispatch-radio, locker-evidence, barricade-horse, precinct-bullpen |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit postoffice

Generate procedural vintage post office, brass P.O. box wall, sorting desk and mail-drop prop assets.

```sh
kiln gen kit postoffice [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `federal-brass` | material and lighting finish: federal-brass, royal-crimson, parisian-cream, nordic-oak |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched post office lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `pobox-wall` | post office prop preset: pobox-wall, teller-window, sorting-rack, pillar-mailbox, parcel-scale, mail-cart, writing-desk, post-office-hall |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit pottery

Generate procedural ceramic pottery studio, kick-wheel, drying shelves, ceramic kiln and glaze station prop assets.

```sh
kiln gen kit pottery [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `terracotta-warm` | material and lighting finish: terracotta-warm, kyoto-celadon, cobalt-porcelain, stoneware-ash |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched ceramic pottery studio lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `potter-wheel` | pottery prop preset: potter-wheel, ceramic-kiln, drying-rack, wedging-table, glaze-buckets, amphora-display, slab-roller, pottery-studio |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit powerplant

Generate procedural industrial power plant, electrical substation and energy facility props (cooling towers, transformer banks, turbine generators, pylon towers, control panels, pipe manifolds, solar arrays and substation yards).

```sh
kiln gen kit powerplant [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-finish finish` | `industrial-steel` | material and atmosphere finish: industrial-steel, soviet-concrete, clean-solar, reactor-alert |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with industrial lighting and hero framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `cooling-tower` | powerplant preset: cooling-tower, transformer-bank, turbine-generator, pylon-tower, control-panel, pipe-manifold, solar-array, substation-yard |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln gen kit printshop

Generate procedural vintage printshop, letterpress machine, type-case cabinet and ink bench prop assets.

```sh
kiln gen kit printshop [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `gutenberg-iron` | material and lighting finish: gutenberg-iron, victorian-press, fleet-street, artisan-oak |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched vintage printshop lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `letterpress-machine` | printshop prop preset: letterpress-machine, type-cabinet, ink-bench, paper-guillotine, drying-rack, bookbind-press, broadsheet-stack, vintage-printshop |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit prison

Generate procedural prison cell bars, bunk cots, guard towers, interrogation tables, security gates, cafeteria benches, searchlight posts and cellblock wings.

```sh
kiln gen kit prison [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `concrete-modern` | material finish: concrete-modern, iron-vintage, scifi-detention, rust-abandoned |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with detention lighting and camera framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `cell-bars` | prison preset: cell-bars, bunk-cot, guard-tower, interrogation-table, security-gate, cafeteria-bench, searchlight-post, cellblock-wing |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit pyramid

Generate procedural Ancient Egyptian pyramids, obelisks, sarcophagi, Anubis statues, lotus pillars, canopic altars, hieroglyph steles and tomb chambers.

```sh
kiln gen kit pyramid [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `sandstone-sun` | visual finish: sandstone-sun, royal-lapis, obsidian-curse, alabaster-temple |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with desert sun or tomb chamber lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `stepped-pyramid` | pyramid preset: stepped-pyramid, granite-obelisk, sarcophagus, anubis-statue, lotus-pillar, canopic-altar, hieroglyph-stele, tomb-chamber |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit quarry

Generate procedural stone quarry, derrick crane, cut-block cart, rock crusher and cliff prop assets.

```sh
kiln gen kit quarry [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `carrara-marble` | material and lighting finish: carrara-marble, granite-gray, sandstone-red, basalt-dark |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched quarry lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `derrick-crane` | quarry prop preset: derrick-crane, stone-block-stack, rail-ore-cart, rock-crusher, blasting-shed, quarry-ledge, chisel-bench, stone-quarry |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit ranger

Generate procedural national-park fire-lookout tower and wilderness ranger prop assets.

```sh
kiln gen kit ranger [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `cascade-cedar` | material and lighting finish: cascade-cedar, sierra-pine, autumn-ridge, snowy-timber |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched wilderness lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `lookout-tower` | ranger prop preset: lookout-tower, ranger-cabin, trailhead-kiosk, fire-ring, canoe-rack, bear-locker, picnic-shelter, ranger-outpost |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit recordshop

Generate procedural vinyl record shop, listening booth, crate bin and turntable counter prop assets.

```sh
kiln gen kit recordshop [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `indie-birch` | material and lighting finish: indie-birch, shibuya-vinyl, punk-brick, hifi-walnut |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched record shop lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `vinyl-bin` | recordshop prop preset: vinyl-bin, listening-station, dj-counter, speaker-stack, cassette-wall, turntable-stand, poster-rack, record-shop |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit ruins

Generate procedural ancient ruins, broken pillars, arches, obelisks, altars, stone circles and braziers.

```sh
kiln gen kit ruins [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-damage amount` | `0.45` | ruin breakage, missing blocks, tilt and rubble amount (0..1) |
| `-era theme` | `medieval` | material/era theme: greek, medieval, desert, obsidian, jungle |
| `-height metres` |  | monument base height in metres (0 uses type default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-moss strength` | `0.5` | upward-facing moss strength in the -moss-vcolor mask (0..1) |
| `-moss-vcolor` |  | bake a shader mask into COLOR\_0 (R=upward moss, G=ground dirt, B=edge wear, A=cavity AO), which viewers multiply into the base color |
| `-o .glb` |  | output .glb file (required) |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic RNG seed |
| `-type type` | `broken-pillar` | ruin type: broken-pillar, ruined-arch, obelisk, altar, stone-circle, collapsed-wall, brazier |

## kiln gen kit sawmill

Generate procedural sawmill and lumberyard props: band sawmill, log pile, lumber cart, timber crane, wood splitter, planks stack, sawdust hoppers and a sawmill yard, and log crib, plank rack, gantry hoist, lumber pallet, sawbuck horse, tally shed and a lumberyard storage bay.

```sh
kiln gen kit sawmill [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-finish finish` | `pacific-pine` | timber and industrial material finish: pacific-pine, redwood-rust, nordic-birch, industrial-steel; for -type log-crib, plank-rack, gantry-hoist, lumberyard-hopper, lumber-pallet, sawbuck-horse, tally-shed or lumberyard-bay: regional timber and steel material finish: pacific-cedar, nordic-pine, redwood-mill, industrial-steel, default pacific-cedar |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with forest-clearing sunlight and hero framing; for -type log-crib, plank-rack, gantry-hoist, lumberyard-hopper, lumber-pallet, sawbuck-horse, tally-shed or lumberyard-bay: optional companion .scene.yaml path with lumberyard daylight lighting and hero framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `band-sawmill` | sawmill and lumberyard preset: band-sawmill, log-pile, lumber-cart, timber-crane, wood-splitter, planks-stack, sawdust-hopper, sawmill-yard; or log-crib, plank-rack, gantry-hoist, lumberyard-hopper, lumber-pallet, sawbuck-horse, tally-shed or lumberyard-bay |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln gen kit school

Generate procedural classroom, lecture hall and campus interior props (student desks, chalkboards, lecterns, lockers, science benches, bookshelves, campus benches and classrooms).

```sh
kiln gen kit school [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `japanese-highschool` | visual finish: japanese-highschool, classic-ivy, modern-campus, abandoned-school |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with classroom and campus lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `student-desk` | school preset: student-desk, chalkboard, teacher-lectern, locker-row, science-bench, bookshelf-unit, campus-bench, classroom-interior |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit sewer

Generate procedural modular underground sewer tunnels, culverts, sluice gates, grates, pipes and cisterns.

```sh
kiln gen kit sewer [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (0 uses preset default) |
| `-finish finish` | `brick` | masonry/concrete PBR finish: brick, concrete, ancient-stone |
| `-height metres` |  | optional height override in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional ready-to-render .scene.yaml file with underground sewer lighting and framing |
| `-seed seed` | `1` | deterministic RNG seed |
| `-type preset` | `tunnel-straight` | modular sewer preset: tunnel-straight, tunnel-corner, tunnel-junction, sluice-gate, drain-grate, pipe-cluster, manhole-shaft, sewer-cistern; kiln gen mesh sewer makes tunnels and chambers with their length, lamps, grates and colors to set |
| `-water mode` | `murky` | drainage liquid mode: murky, slime, dry |
| `-width metres` |  | optional width override in metres (0 uses preset default) |

## kiln gen kit ship

Generate procedural ships, boats and naval vessels (.glb + optional open-sea .scene.yaml).

```sh
kiln gen kit ship [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length metres` |  | overall hull length in metres (0 uses the preset default: 24 galleon, 16 longship, 9 fishing-boat, 18 cargo-barge, 15 patrol-gunboat, 4.2 rowboat) |
| `-o .glb` |  | output .glb file (required) |
| `-palette palette` | `classic` | hull, trim and sail color palette: classic, pirate, royal, nordic, naval |
| `-sails state` | `full` | sail deployment state on sailing vessels: full, furled, none |
| `-scene .scene.yaml` |  | optional companion .scene.yaml file with open-sea lighting and hero framing |
| `-seed seed` | `1` | deterministic RNG seed |
| `-type type` | `galleon` | vessel type: galleon, longship, fishing-boat, cargo-barge, patrol-gunboat, rowboat; kiln gen mesh ship makes simple low-poly ships in any colors, among them a caravel, a freighter and a starfighter, and kiln gen mesh galleon, longship, fishingboat, patrolboat and boat are the full version of galleon, longship, fishing-boat, patrol-gunboat and rowboat |
| `-waterline` |  | align the hull waterline to Y=0 so the vessel floats on a Y=0 sea plane (false grounds the keel at Y=0) |

## kiln gen kit shipyard

Generate procedural drydock shipyard, hull-cradle and naval repair yard prop assets (keel cradles, ship rib frames, drydock gates, gantry winches, rope walks, pitch cauldrons, sail loft tables and shipyard bay vignettes).

```sh
kiln gen kit shipyard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-finish finish` | `age-of-sail` | maritime material finish: age-of-sail, victorian-iron, nordic-tar, industrial-dock |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with maritime sky and pitch furnace lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `keel-cradle` | drydock shipyard preset: keel-cradle, ship-rib-frame, drydock-gate, gantry-winch, rope-walk, pitch-cauldron, sail-loft-table, shipyard-bay |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln gen kit shogun

Generate procedural samurai armory and shogun audience hall props: armor and katana stands, shoji screen, war drum, banners, castle gate, tatami dais and a whole hall.

```sh
kiln gen kit shogun [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `edo-lacquer` | material and lighting finish: edo-lacquer, kyoto-gold, obsidian-clan, crimson-ashigaru |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched castle lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `armor-display` | shogun prop preset: armor-display, katana-rack, shoji-screen, war-drum, banner-stand, castle-gate, tatami-dais, shogun-hall; kiln gen mesh pagoda -style castle makes the castle keep |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit shrine

Generate procedural fantasy RPG wayshrines, magic portals, healing fountains, runestones and floating islands.

```sh
kiln gen kit shrine [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alignment palette` | `arcane` | magical alignment palette: arcane, holy, nature, fire, void, frost |
| `-emissive multiplier` | `2.8` | emissive glow intensity multiplier (>= 0; 0 disables rune and crystal glow) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scale factor` | `1` | uniform scale factor (> 0) |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type type` | `wayshrine` | shrine type: wayshrine, portal-gate, crystal-pylon, healing-fountain, runestone, summoning-circle, floating-island |

## kiln gen kit siege

Generate procedural medieval/fantasy siege engines and war machines.

```sh
kiln gen kit siege [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-palette palette` | `oak` | material palette: oak, ironclad, royal, burnt |
| `-scale multiplier` | `1` | uniform scale multiplier (> 0) |
| `-scene .scene.yaml` |  | optional ready-to-render .scene.yaml file with dramatic battlefield lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-state state` | `armed` | mechanical combat state: armed, fired, resting |
| `-type preset` | `catapult` | siege engine preset: catapult, trebuchet, battering-ram, siege-tower, ballista, mantlet-shield, cannon-battery; kiln gen mesh catapult, trebuchet, batteringram, siegetower and ballista are the full version of each but mantlet-shield and cannon-battery, while the kit gives them all one palette and an armed, fired or resting state |

## kiln gen kit skatepark

Generate procedural urban skatepark, half-pipe and street-sport prop assets.

```sh
kiln gen kit skatepark [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses type default) |
| `-height metres` |  | override prop height in metres (0 uses type default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type type` | `half-pipe` | skatepark prop type: half-pipe, quarter-ramp, grind-rail, funbox-ledge, bowl-corner, graffiti-wall, bleacher-bench, skate-plaza; kiln gen mesh skatepark makes one obstacle with its own controls |
| `-width metres` |  | override prop width in metres (0 uses type default) |

## kiln gen kit ski

Generate procedural ski lift towers, gondola cabins, ski racks, chalet hearths, snow cannons, trail signposts, timber decks and alpine station vignettes.

```sh
kiln gen kit ski [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `swiss-timber` | visual finish: swiss-timber, modern-alpine, retro-80s, night-powder |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched alpine lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `lift-tower` | ski resort preset: lift-tower, gondola-cabin, ski-rack, chalet-hearth, snow-cannon, trail-signpost, timber-deck, alpine-station |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit solarfarm

Generate procedural photovoltaic solar-array and battery-storage microgrid prop assets.

```sh
kiln gen kit solarfarm [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `desert-utility` | material and lighting finish: desert-utility, alpine-bifacial, cyber-grid, orbital-gold |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched solar farm lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `solar-tracker` | solarfarm prop preset: solar-tracker, battery-bank, inverter-skid, heliostat-mirror, combiner-box, solar-carport, pyranometer-post, solarfarm-bay |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit space

Generate procedural sci-fi space stations, orbital props, jump-gates, asteroids and spacecraft interiors.

```sh
kiln gen kit space [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-emissive multiplier` | `1` | emissive intensity multiplier (0 disables glow and asteroid ore veins) |
| `-faction theme` | `federation` | faction hull theme: federation, industrial, empire, alien |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scale factor` | `1` | uniform scale factor applied to the asset |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type type` | `station-ring` | space asset type: station-ring, hangar-bay, satellite, solar-array, asteroid, jump-gate, cryo-pod, command-bridge |

## kiln gen kit spaceport

Generate procedural sci-fi spaceport terminal, landing pad, cryo-cargo and customs prop assets.

```sh
kiln gen kit spaceport [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `orbital-white` | material and lighting finish: orbital-white, frontier-rust, syndicate-noir, solaris-gold |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched orbital port lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `landing-beacon` | spaceport prop preset: landing-beacon, cryo-container, customs-gate, boarding-gantry, fuel-pylon, flight-kiosk, cargo-hoverbed, spaceport-pad |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit stable

Generate procedural medieval horse stalls, hay carts, water troughs, saddle racks, hitching posts, corral fences, feed barns and ranch courtyards.

```sh
kiln gen kit stable [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `medieval-oak` | visual finish: medieval-oak, frontier-red, royal-stone, weathered-ranch |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with pastoral ranch lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `horse-stall` | stable preset: horse-stall, hay-cart, water-trough, saddle-rack, hitching-post, corral-fence, feed-barn, ranch-courtyard |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit stadium

Generate procedural sports stadium props: soccer goals, basketball hoops, bleachers, scoreboards, floodlight towers, dugouts, trophy podiums and mini stadiums.

```sh
kiln gen kit stadium [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-palette palette` | `classic` | team color and lighting palette: classic, championship, night-neon, retro |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with stadium floodlight/daylight lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-tiers rows` | `5` | seating rows for bleachers and mini-stadium (2..12) |
| `-type preset` | `soccer-goal` | sports stadium prop preset: soccer-goal, basketball-hoop, bleachers, scoreboard, floodlight-tower, dugout, trophy-podium, mini-stadium |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit stall

Generate procedural medieval/fantasy marketplace stalls, merchant carts, and bazaar props.

```sh
kiln gen kit stall [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override stall or bazaar depth in metres (0 uses preset default) |
| `-goods 0..1` | `0.7` | goods fullness 0..1 for crates, bottles, rugs, and props |
| `-height metres` |  | override stall or bazaar height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-palette palette` | `warm` | color palette: warm, royal, desert, rustic, emerald |
| `-scene .scene.yaml` |  | optional ready-to-render .scene.yaml file with golden-hour market lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `produce-stall` | marketplace preset: produce-stall, weapon-stall, potion-stall, fabric-stall, merchant-cart, barrel-cluster, bazaar-tent, market-square; kiln gen kit bazaar makes desert souk and caravan props |
| `-width metres` |  | override stall or bazaar width in metres (0 uses preset default) |

## kiln gen kit starship

Generate procedural sci-fi starships, dropships, drones, landing pads and spaceport hangar bays.

```sh
kiln gen kit starship [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-faction livery` | `vanguard` | faction hull and emissive livery: vanguard, crimson, industrial, stealth, white-ops |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-landed` | `true` | deploy landing gear/skids grounded at y=0 (false retracts gear for in-flight spawns) |
| `-length metres` |  | optional overall length override in metres (0 uses preset default) |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion NSGo Game v4 .scene.yaml path with orbital/hangar lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `starfighter` | starship preset: starfighter, dropship, freighter, recon-drone, escape-pod, landing-pad, fuel-tug, hangar-bay |

## kiln gen kit street

Generate procedural urban street furniture and city props across modern, vintage, cyberpunk, and industrial themes.

```sh
kiln gen kit street [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lit` | `true` | enable emissive lamps, screens, signals, and glowing collars |
| `-o .glb` |  | output .glb file (required) |
| `-piece piece` | `streetlight` | street piece: streetlight, traffic-light, fire-hydrant, bench, trash-bin, bus-stop, mailbox, bollard, vending-machine, or phone-booth |
| `-scale factor` | `1` | uniform scale factor applied to the street prop |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-theme theme` | `modern` | visual theme: modern, vintage, cyberpunk, or industrial |

## kiln gen kit submarine

Generate procedural submarine control room, torpedo bay and naval bridge prop assets.

```sh
kiln gen kit submarine [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `cold-war-steel` | material and lighting finish: cold-war-steel, diesel-brass, stealth-black, red-alert |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched naval interior lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `periscope-station` | submarine prop preset: periscope-station, helm-console, torpedo-rack, bulkhead-hatch, sonar-desk, bunk-bay, ballast-manifold, sub-bridge |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit subway

Generate procedural metro / subway station and underground transit prop assets (turnstiles, ticket kiosks, platform benches, tile pillars, route signs, subway cars, escalator banks, and station platform vignettes).

```sh
kiln gen kit subway [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-finish finish` | `nyc-tile` | station architectural finish: nyc-tile, tokyo-modern, london-retro, abandoned-rust |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with underground transit lighting and hero framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `turnstile` | metro / subway prop preset: turnstile, ticket-kiosk, platform-bench, tile-pillar, route-sign, subway-car, escalator-bank, station-platform |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln gen kit swamp

Generate procedural bayou props, bald cypress trees, stilt shacks, boardwalks, glowing mushrooms and bog dioramas.

```sh
kiln gen kit swamp [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mood mood` | `murky` | atmosphere mood: murky, biolum, misty, toxic |
| `-moss density` | `0.7` | moss draping and overgrowth density (0..1) |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with foggy bayou lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `cypress-tree` | swamp preset: cypress-tree, stilt-shack, boardwalk, glow-mushroom, mossy-log, swamp-skiff, bog-ruin, bayou-diorama |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit tailor

Generate procedural bespoke tailor shop, dress mannequin, fabric bolt rack and sewing table prop assets.

```sh
kiln gen kit tailor [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `savile-row` | material and lighting finish: savile-row, parisian-couture, milan-velvet, vintage-linen |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched tailor atelier lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `dress-mannequin` | tailor prop preset: dress-mannequin, cutting-table, fabric-bolt-rack, sewing-machine-desk, tri-fold-mirror, fitting-podium, garment-rack, tailor-atelier |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit tannery

Generate procedural medieval leatherworking & hide tannery craft-yard prop assets.

```sh
kiln gen kit tannery [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `medieval-oak` | material and lighting finish: medieval-oak, nordic-birch, frontier-pine, guild-walnut |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched tannery yard lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `hide-frame` | tannery prop preset: hide-frame, soaking-vat, fleshing-beam, leather-rack, stitching-horse, bark-barrel, drying-line, tannery-yard |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit tavern

Generate procedural medieval tavern and inn interior assets (bar counters, hearths, feast tables, wine racks, chandeliers, booths, keg stands, and tavern hall dioramas).

```sh
kiln gen kit tavern [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clutter density` | `0.7` | prop clutter density in \[0, 1\] (tankards, bottles, candles, plates, casks) |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-finish finish` | `rustic` | material and wood finish: rustic, noble, nordic, coastal |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with warm hearth and candlelight framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `bar-counter` | tavern interior preset: bar-counter, hearth-fireplace, feast-table, wine-rack, wheel-chandelier, tavern-booth, keg-stand, tavern-hall |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln gen kit temple

Generate procedural ancient temples, step pyramids, colonnades, sanctum altars, torii gates, pagodas and pylon gates.

```sh
kiln gen kit temple [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override temple depth in metres (0 uses preset default) |
| `-finish finish` | `sandstone` | stone/timber/trim material finish: sandstone, marble, jade-stone, crimson-wood, obsidian |
| `-height metres` |  | override temple height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with golden-hour sunlit monumental lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-tiers count` | `4` | number of terraces on step-pyramid or stories on pagoda count (1..12) |
| `-type preset` | `step-pyramid` | temple architecture preset: step-pyramid, colonnade, sanctum-altar, torii-gate, pagoda, pylon-gate, temple-courtyard |
| `-weathered amount` | `0.3` | moss tint, age darkening and stone roughness variation amount (0..1) |
| `-width metres` |  | override temple width in metres (0 uses preset default) |

## kiln gen kit theater

Generate procedural proscenium stages, velvet seats, spotlight rigs, Art Deco ticket marquees, orchestra stands, 35mm film projectors, stage curtains and grand auditoriums.

```sh
kiln gen kit theater [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `opera-crimson` | material finish: opera-crimson, art-deco-gold, indie-noir, concert-neon |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with opera, Art Deco, noir or concert lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `proscenium-stage` | theater preset: proscenium-stage, velvet-seats, spotlight-rig, ticket-marquee, orchestra-stand, projector-booth, velvet-curtain, grand-auditorium |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit tollbooth

Generate procedural highway toll plaza, boom barrier, booth cabin and speed gantry prop assets.

```sh
kiln gen kit tollbooth [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `interstate-concrete` | material and lighting finish: interstate-concrete, european-autoroute, retro-turnpike, border-security |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched highway plaza lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `booth-cabin` | tollbooth prop preset: booth-cabin, boom-barrier, toll-canopy, payment-kiosk, jersey-island, speed-gantry, warning-bollard, toll-plaza |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit toyshop

Generate procedural vintage wooden toyshop, rocking horse, train display table and dollhouse prop assets.

```sh
kiln gen kit toyshop [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `nuremberg-oak` | material and lighting finish: nuremberg-oak, pastel-nursery, crimson-holiday, nordic-birch |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched vintage toyshop lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `rocking-horse` | toyshop prop preset: rocking-horse, train-display-table, dollhouse-cabinet, toy-soldier-shelf, toymaker-bench, block-tower-bin, carousel-musicbox, vintage-toyshop |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit trainstation

Generate procedural vintage train station, departure board, ticket booth and platform prop assets (split-flap departure boards, arched ticket booths, station clocks, oak benches, brass luggage trolleys, canopy bays, signal semaphores and station concourse vignettes).

```sh
kiln gen kit trainstation [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-finish finish` | `grand-central` | architectural material finish: grand-central, victorian-iron, nordic-timber, metro-deco |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with concourse skylight and platform globe lantern lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `departure-board` | trainstation preset: departure-board, ticket-booth, station-clock, platform-bench, luggage-trolley, canopy-bay, signal-semaphore, station-concourse |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln gen kit vetclinic

Generate procedural veterinary clinic, exam table, kennel bank, X-ray lightbox and supply cart prop assets.

```sh
kiln gen kit vetclinic [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `clinical-teal` | material and lighting finish: clinical-teal, warm-birch, modern-steel, pastel-mint |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched vetclinic lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `exam-table` | vetclinic prop preset: exam-table, kennel-bank, xray-lightbox, supply-cart, pet-scale, reception-desk, grooming-tub, vet-exam-room |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit viking

Generate procedural Norse Viking longhouse, mead hall and runestone prop assets.

```sh
kiln gen kit viking [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type type` | `dragon-prow` | Viking prop type: dragon-prow, mead-table, runestone, shield-rack, hearth-pit, timber-gate, war-banner, longhouse-hall |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit volcano

Generate procedural volcanic, lava, basalt column and obsidian biome props.

```sh
kiln gen kit volcano [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override asset depth in metres (0 uses preset default) |
| `-glow intensity` | `2` | emissive glow intensity for molten lava and ember veins (0..4) |
| `-height metres` |  | override asset height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-palette palette` | `magma` | volcanic emissive and rock palette: magma, sulfur, blue-fire, ash |
| `-scene .scene.yaml` |  | optional ready-to-render .scene.yaml file with dramatic volcanic lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `basalt-columns` | volcanic biome prop preset: basalt-columns, lava-pool, obsidian-spire, magma-fissure, caldera-vent, lava-bridge, volcano-diorama |
| `-width metres` |  | override asset width in metres (0 uses preset default) |

## kiln gen kit watchmaker

Generate procedural horology, clockwork pendulum, gear lathe and watchmaker workshop prop assets.

```sh
kiln gen kit watchmaker [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `geneva-brass` | material and lighting finish: geneva-brass, blackforest-walnut, steampunk-copper, modern-steel |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched watchmaker lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `horology-bench` | watchmaker prop preset: horology-bench, grandfather-clock, gear-lathe, pendulum-wall, parts-cabinet, watch-display-case, orrery-clock, watchmaker-shop |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit windfarm

Generate procedural wind turbine, substation transformer, met-mast and windfarm prop assets.

```sh
kiln gen kit windfarm [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `nordic-white` | material and lighting finish: nordic-white, offshore-yellow, desert-sand, industrial-slate |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with finish-matched windfarm lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `wind-turbine` | windfarm prop preset: wind-turbine, transformer-pad, met-mast, blade-cradle, switchgear-box, turbine-base, warning-signpost, windfarm-bay |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit windmill

Generate procedural windmill, waterwheel mill, grain silo, millstone press, flour wagon, wooden sluice, hay crane, and mill homestead assets, and timber watermill parts (paddle wheel, millstone hopper, sluice gate, water flume, flour sack pallet, grain hoist, mill gearbox and a whole watermill).

```sh
kiln gen kit windmill [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | optional depth override in metres (> 0; 0 uses preset default) |
| `-finish finish` | `dutch-brick` | architectural material finish: dutch-brick, alpine-timber, stone-medieval, weathered-frontier; for -type paddle-wheel, millstone-hopper, sluice-gate, water-flume, flour-sack-pallet, grain-hoist, mill-gearbox or timber-watermill: regional material finish: cotswold-oak, alpine-spruce, mossy-granite, black-forest, default cotswold-oak |
| `-height metres` |  | optional height override in metres (> 0; 0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional companion .scene.yaml path with pastoral golden-hour lighting and hero framing; for -type paddle-wheel, millstone-hopper, sluice-gate, water-flume, flour-sack-pallet, grain-hoist, mill-gearbox or timber-watermill: optional companion .scene.yaml path with riverside daylight lighting and hero framing |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `dutch-windmill` | rural grain-mill preset: dutch-windmill, waterwheel-mill, grain-silo, millstone-press, flour-wagon, wooden-sluice, hay-crane, mill-homestead; or paddle-wheel, millstone-hopper, sluice-gate, water-flume, flour-sack-pallet, grain-hoist, mill-gearbox or timber-watermill; kiln gen mesh windmill makes more windmills, with their blades and colors to set |
| `-width metres` |  | optional width override in metres (> 0; 0 uses preset default) |

## kiln gen kit winery

Generate procedural vineyard, winery and stone cellar props (cask racks, grape presses, vine rows, tasting bars, bottle vaults, copper stills, cellar arches and complete wine cellars), and Mediterranean vineyard props (grape trellis, wine press, terrace pergola, harvest cart, stone wall gate, amphora rack, tasting table and a whole Tuscan vineyard).

```sh
kiln gen kit winery [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-finish finish` | `tuscan-stone` | material finish: tuscan-stone, bordeaux-oak, napa-modern, aged-crypt; for -type grape-trellis, wine-press, terrace-pergola, harvest-cart, stone-wall-gate, amphora-rack, tasting-table or tuscan-vineyard: material and lighting finish: tuscan-sun, bordeaux-stone, napa-cedar, autumn-harvest, default tuscan-sun |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-scene .scene.yaml` |  | optional NSGo Game v4 .scene.yaml path with warm cellar lantern lighting; for -type grape-trellis, wine-press, terrace-pergola, harvest-cart, stone-wall-gate, amphora-rack, tasting-table or tuscan-vineyard: optional NSGo Game v4 .scene.yaml path with finish-matched Mediterranean vineyard lighting |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type preset` | `cask-rack` | winery preset: cask-rack, grape-press, vine-row, tasting-bar, bottle-vault, copper-still, cellar-arch, winery-cellar; or grape-trellis, wine-press, terrace-pergola, harvest-cart, stone-wall-gate, amphora-rack, tasting-table or tuscan-vineyard; kiln gen kit distillery makes a copper still and a tasting bar among whisky-making props |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

## kiln gen kit worksite

Generate procedural construction site, scaffolding and heavy-machinery prop assets.

```sh
kiln gen kit worksite [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth metres` |  | override prop depth in metres (0 uses preset default) |
| `-height metres` |  | override prop height in metres (0 uses preset default) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o .glb` |  | output .glb file (required) |
| `-seed seed` | `1` | deterministic RNG seed for procedural variations |
| `-type type` | `crane-base` | construction worksite prop type: crane-base, cement-mixer, rebar-pallet, traffic-cones, porta-cabin, pipe-trench, scaffold-frame, worksite-yard |
| `-width metres` |  | override prop width in metres (0 uses preset default) |

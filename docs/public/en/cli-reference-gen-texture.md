---
title: Texture generators
description: The procedural texture generators kiln gen tex runs, each making a texture or PBR material from its flags alone, with their usage lines and flags, generated from the gen catalog.
group: Reference
order: 54
---

<!-- Code generated from kiln's command table by `go test ./internal/cli/clitests8 -run TestReference -update` in apps/kiln. DO NOT EDIT. -->

Every generator `kiln gen tex <kind>` runs, with its usage line and flags. `kiln gen -list tex` lists them and `kiln gen -search <words>` finds one; each writes JSON documents whose `command` is `gen` and whose `generator` is `tex/<kind>`. The [Command reference](cli-reference.md) covers flags, exit codes and `-json` output for every command.

## kiln gen tex acoustic

Synthesize seamless procedural recording studio acoustic foam and timber diffuser PBR textures (wedge, pyramid, diffuser).

```sh
kiln gen tex acoustic [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for 5-map PBR PNG set (required) |
| `-repeat repeats` | `2` | panel tile repeats per axis (1..32) |
| `-seed seed` | `42` | deterministic integer seed for micro-grain and block variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `wedge` | acoustic panel style (wedge, pyramid, diffuser) |
| `-tint tint` | `charcoal` | surface color tint (charcoal, slate, crimson, cobalt, ochre, walnut, natural; defaults to natural for diffuser) |
| `-wear wear` | `0.15` | dust, ridge scuffing, and aging wear factor (0..1) |

## kiln gen tex acousticfoam

Synthesize seamless procedural studio acoustic foam PBR textures (wedge, pyramid, and eggcrate profiles).

```sh
kiln gen tex acousticfoam [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for 5-map PBR PNG set (required) |
| `-repeat repeats` | `4` | acoustic module repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for open-cell foam pores, speckle, and wear variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `wedge` | acoustic foam profile style (wedge, pyramid, eggcrate) |
| `-tint tint` | `charcoal` | polyurethane foam color tint (charcoal, slate, cobalt, crimson, ochre) |
| `-wear wear` | `0.2` | foam oxidation, valley dust, and ridge scuffing wear (0..1) |

## kiln gen tex acoustictile

Synthesize seamless procedural studio acoustic foam, fissured mineral ceiling tile, and slatted oak acoustic panel PBR textures.

```sh
kiln gen tex acoustictile [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output directory or file prefix for 5-map PBR PNG output (required) |
| `-repeat repeats` | `4` | periodic tile repeats per axis (1..64) |
| `-seed seed` | `42` | deterministic integer seed for pores, fissures, wood grain, and wear |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `foam` | acoustic tile pattern style (foam, ceiling, slat) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color override for the primary tile surface |
| `-wear intensity` | `0.25` | surface dust, yellowing, scuffing, and edge wear intensity (0..1) |

## kiln gen tex agedconcrete

Synthesize seamless procedural brutalist formwork, spalled bunker, and oil-stained warehouse concrete PBR textures.

```sh
kiln gen tex agedconcrete [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o string` |  | output PNG path, prefix, or directory for seamless PBR maps (albedo, normal, roughness, ao, height) (required) |
| `-repeat repeat` | `4` | periodic concrete panel or slab repeat count per tile (1..8) |
| `-seed seed` | `42` | deterministic integer seed for concrete features and variation |
| `-size size` | `512` | square texture size in pixels (32..2048) |
| `-style style` | `formwork` | aged concrete style (formwork, bunker, warehouse) |
| `-tint tint` | `natural` | concrete color tint (natural, warm, cool, aged) |
| `-wear wear` | `0.45` | spalling, cracking, and staining wear intensity (0..1; uses style default when omitted) |

## kiln gen tex anodized

Synthesize seamless procedural brushed anodized gunmetal aluminum, bead-blasted tactical titanium, and satin cobalt anodized alloy PBR texture sets.

```sh
kiln gen tex anodized [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory where albedo.png, normal.png, roughness.png, ao.png, and height.png are written (required) |
| `-repeat repeat` | `3` | machined panel or rib tiling repeat count (1..16) |
| `-seed seed` | `42` | deterministic integer seed for grain, scratches, and heat-tint variation |
| `-size pixels` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `gunmetal` | anodized metal style (gunmetal, titanium, cobalt) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color override for the anodized alloy dye |
| `-wear wear` | `0.35` | edge abrasion and micro-scratch wear intensity (0..1) |

## kiln gen tex ashground

Synthesize seamless procedural volcanic ash, smoldering charcoal embers, and burned wildfire soot ground PBR maps.

```sh
kiln gen tex ashground [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for PBR PNG maps (albedo, normal, roughness, ao, height; required) |
| `-repeat repeat` | `3` | tiling pattern repeat frequency per tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed for ash, ember, and cinder variation |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `volcanic` | ash ground style (volcanic, embers, wildfire) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color tint override for base ash and soot tone |
| `-wear wear` | `0.35` | erosion, ash buildup, and surface wear (0..1) |

## kiln gen tex asphalt

Synthesize seamless procedural urban asphalt, cracked tarmac, highway, dashed, crosswalk, and wet puddle PBR maps.

```sh
kiln gen tex asphalt [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base-color #RRGGBB` | `#3a3d42` | base asphalt #RRGGBB hex color |
| `-cracks density` | `0.25` | Voronoi fissure road crack density (0..1) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output mode (albedo, height, roughness, mask) |
| `-o file` |  | output primary asphalt PNG file (required) |
| `-out-height file` |  | optional extra grayscale heightmap PNG file |
| `-out-mask file` |  | optional extra grayscale paint-marking and puddle mask PNG file |
| `-out-roughness file` |  | optional extra grayscale roughness map PNG file |
| `-paint-color #RRGGBB` | `#e6e2d5` | road marking paint #RRGGBB hex color |
| `-puddles coverage` |  | rain puddle wet coverage (0..1) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 1..4096, instead of -width and -height |
| `-style style` | `weathered` | road surface style (fresh, weathered, highway, dashed, crosswalk) |
| `-wear intensity` | `0.3` | paint chipping and tire-track wear intensity (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln gen tex asphaltstripe

Synthesize seamless procedural striped road asphalt PBR textures (highway centerline, zebra crosswalk, parking stall).

```sh
kiln gen tex asphaltstripe [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required) |
| `-repeat repeats` | `2` | lane or stripe pattern repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for aggregate, cracks, and wear variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `highway` | road asphalt stripe style (highway, crosswalk, parking) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color override for road marking paint |
| `-wear wear` | `0.3` | surface wear, paint chipping, tire scuffing, and crack weathering factor (0..1) |

## kiln gen tex astroturf

Synthesize seamless procedural stadium striped artificial football turf, manicured golf putting-green turf, and worn backyard synthetic grass PBR maps.

```sh
kiln gen tex astroturf [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required) |
| `-repeat repeat` | `4` | pattern tiling repeat count per tile (1..64) |
| `-seed seed` | `42` | deterministic integer seed for blade, infill, and wear variation |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `stadium` | synthetic turf style (stadium, golf, backyard) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex grass color tint override |
| `-wear wear` | `0.25` | surface foot-traffic and scuff wear intensity (0..1) |

## kiln gen tex azulejo

Synthesize seamless procedural Portuguese & Spanish hand-painted azulejo glazed ceramic tile PBR textures (albedo, normal, roughness, ao, height).

```sh
kiln gen tex azulejo [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `4` | tile repeats per axis (1..32) |
| `-seed seed` | `42` | deterministic integer seed for brushwork and kiln variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `lisbon` | azulejo ceramic style (lisbon, moorish, talavera) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex glaze tint for primary pigment |
| `-wear amount` | `0.18` | glaze craquelure, chipping, and grout aging amount (0..1) |

## kiln gen tex bake

Bake seamless tileable procedural PBR material maps (albedo, normal, ORM, height) from the built-in library.

```sh
kiln gen tex bake [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-list` |  | list all built-in procedural PBR materials and exit |
| `-material preset` | `brick` | PBR material preset: brick, cobblestone, wood-planks, bark, concrete, asphalt, metal-plate, rust, fabric, sand, snow, mud, marble, ceramic-tile, scifi-hull, grass-ground |
| `-normal-strength multiplier` | `2.5` | tangent-space normal slope multiplier (> 0) |
| `-out-dir directory` |  | output directory for albedo.png, normal.png, orm.png, height.png and material.json (required unless -list) |
| `-scale count` | `1` | integer tiling repeat count (1-16) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size pixels` | `512` | square texture resolution in pixels (16-4096) |
| `-wear amount` |  | weathering, grime and roughness boost amount (0-1) |

## kiln gen tex bamboo

Synthesize seamless procedural bamboo stalk, woven basketry, tropical green, smoked slat, and Japanese fence PBR textures.

```sh
kiln gen tex bamboo [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-fiber-strength intensity` | `0.55` | longitudinal vascular fiber grain intensity (0..1) |
| `-gloss factor` | `0.65` | natural waxy silica sheen factor (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output channel mode (albedo, normal, roughness, height, ao) |
| `-node-freq frequency` | `3` | horizontal bamboo node ring frequency per tile (1..12) |
| `-o file` |  | output primary bamboo texture PNG file (required) |
| `-out-ao file` |  | optional companion grayscale ambient occlusion map PNG file |
| `-out-height file` |  | optional companion grayscale height/displacement map PNG file |
| `-out-normal file` |  | optional companion tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness map PNG file |
| `-poles int` | `8` | vertical bamboo poles or weave repeats across X (2..32) |
| `-preset preset` | `stalks` | bamboo surface preset (stalks, woven, green, smoked, fence) |
| `-seed seed` | `1` | deterministic integer seed for pole variation and fiber detail |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-weathering intensity` | `0.25` | age mottling, sun-bleach, and patina intensity (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex bamboofloor

Synthesize seamless procedural bamboo strip plank flooring, carbonized parquet bamboo tiles, and woven split-bamboo matting PBR textures.

```sh
kiln gen tex bamboofloor [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix, PNG path, or directory for PBR maps (required) |
| `-repeat repeats` | `4` | bamboo plank, parquet block, or weave repeats per tile (2..32) |
| `-seed seed` | `42` | deterministic integer seed for culm fiber, node placement, and weathering variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `plank` | bamboo flooring style (plank, parquet, woven) |
| `-tint tint` |  | optional base color tint (#RRGGBB or named: natural, honey, carbonized, espresso, blonde, sage, amber, walnut) |
| `-wear intensity` | `0.25` | surface scuffing, varnish dulling, and seam grime intensity (0..1) |

## kiln gen tex bamboomat

Synthesize seamless procedural woven split-bamboo screen mat, charred dark bamboo panel, and lashed coastal reed fencing PBR textures.

```sh
kiln gen tex bamboomat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png; required) |
| `-repeat repeat` | `3` | periodic pattern repeat count per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for fiber, node, and wear variation |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `woven` | bamboo mat material style (woven, charred, reed) |
| `-tint tint` |  | optional hex color tint override (e.g. #d4a259) |
| `-wear wear` | `0.2` | aging, scuffing, and weathering wear intensity (0..1) |

## kiln gen tex barbedwire

Synthesize seamless procedural barbed wire, razor concertina, and rusted perimeter wire PBR textures.

```sh
kiln gen tex barbedwire [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required) |
| `-repeat repeats` | `2` | wire run repeats per tile (1..16) |
| `-seed seed` | `1` | deterministic integer seed for weathering and variation |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `twisted` | barbed wire style (twisted, razor, rusted) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color override for wire tint |
| `-wear wear` | `0.35` | corrosion, grime, and scratch wear intensity (0..1) |

## kiln gen tex bark

Synthesize seamless procedural tree bark furrows, birch lenticels, pine plates, and mossy trunk PBR textures.

```sh
kiln gen tex bark [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.7` | furrow and fissure depth contrast (0.1..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map instead of RGB albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-moss moss` |  | organic forest moss and lichen coverage in crevices (0..1) |
| `-o file` |  | output tree bark texture PNG file (required) |
| `-scale frequency` | `6` | integer periodic base frequency for seamless tiling (2..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-species species` | `oak` | tree bark species (oak, birch, pine, redwood, charred) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex barkbirch

Synthesize seamless procedural white paper-birch, peeling silver-birch, and mature fissured birch bark PBR texture maps.

```sh
kiln gen tex barkbirch [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for PBR PNG maps (albedo, normal, roughness, ao, height) (required) |
| `-repeat repeat` | `3` | seamless pattern repeat count per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for lenticels, scars, and bark variation |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `paper` | birch bark style (paper, peeling, mature) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color override for bark tint |
| `-wear wear` | `0.35` | weathering, peel, and fissure wear intensity (0..1) |

## kiln gen tex barkpine

Synthesize seamless procedural pine, giant redwood, and mossy boreal spruce conifer bark PBR texture maps.

```sh
kiln gen tex barkpine [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for PBR PNG maps (albedo, normal, roughness, ao, height; required) |
| `-repeat repeats` | `3` | pattern tiling repeats across tile (1..16) |
| `-seed seed` | `1` | deterministic integer seed for bark plates, grain, and weathering |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `ponderosa` | conifer bark style (ponderosa, redwood, mossy) |
| `-tint #RRGGBB` |  | optional base bark #RRGGBB hex color tint override |
| `-wear intensity` | `0.35` | bark flaking, weathering, or moss intensity (0..1) |

## kiln gen tex basalt

Synthesize seamless procedural hexagonal columnar basalt, volcanic vesicular lava rock, and fractured cliff-face basalt PBR textures.

```sh
kiln gen tex basalt [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o path` |  | output directory or primary albedo PNG path for PBR maps (required) |
| `-repeat repeats` | `4` | periodic pattern repeats per tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed |
| `-size resolution` | `512` | square texture resolution in pixels (16..2048) |
| `-style style` | `columnar` | volcanic basalt terrain style (columnar, vesicular, cliff) |
| `-tint tint` | `charcoal` | basalt mineral tint (charcoal, obsidian, iron, ash, mossy) |
| `-wear wear` | `0.35` | surface chipping, lichen, and weathering wear factor (0..1) |

## kiln gen tex basaltcolumn

Synthesize seamless procedural Giant's Causeway hexagonal basalt columns, weathered coastal sea-stack basalt, and glowing-seam volcanic rift basalt PBR maps.

```sh
kiln gen tex basaltcolumn [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required) |
| `-repeat repeat` | `4` | hexagonal column repeat count per tile axis (1..32) |
| `-seed seed` | `42` | deterministic integer seed for column layout, stepping, and surface detail |
| `-size size` | `512` | square output texture size in pixels (16..4096) |
| `-style style` | `causeway` | basalt column style (causeway, coastal, rift) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex base basalt color override |
| `-wear intensity` | `0.35` | weathering, edge chipping, and surface wear intensity (0..1) |

## kiln gen tex birch

Synthesize seamless procedural peeling paper birch, silver birch, and mossy boreal birch bark PBR textures.

```sh
kiln gen tex birch [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o string` |  | output PNG path, prefix, or directory for seamless PBR maps (albedo, normal, roughness, ao, height) (required) |
| `-repeat repeat` | `2` | periodic bark pattern repeat count per tile (1..8) |
| `-seed seed` | `42` | deterministic integer seed for bark features and variation |
| `-size size` | `512` | square texture size in pixels (32..2048) |
| `-style style` | `paper` | birch bark style (paper, silver, mossy) |
| `-tint tint` | `natural` | bark color tint (natural, warm, cool, aged) |
| `-wear wear` | `0.45` | peeling, fissure, and weathering wear intensity (0..1; uses style default when omitted) |

## kiln gen tex bone

Synthesize seamless procedural weathered bone, polished ivory, porous marrow, mineralized fossil, and catacomb ossuary PBR textures.

```sh
kiln gen tex bone [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-aging level` | `0.45` | weathering patina and crevice stain level (0..1) |
| `-crack-density density` | `0.45` | desiccation crack or mineral vein density (0..1) |
| `-gloss level` | `0.3` | surface polish and sheen level (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, height, ao) |
| `-o file` |  | output bone PNG file (required) |
| `-out-ao file` |  | optional companion seamless grayscale ambient occlusion PNG file |
| `-out-height file` |  | optional companion seamless grayscale heightmap PNG file |
| `-out-normal file` |  | optional companion seamless tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion seamless grayscale roughness PNG file |
| `-porosity level` | `0.35` | cortical pitting and trabecular pore level (0..1) |
| `-preset preset` | `weathered` | bone material preset (weathered, ivory, porous, fossil, ossuary) |
| `-scale scale` | `1` | feature tiling scale multiplier (0.25..8) |
| `-seed seed` | `1` | deterministic integer seed for bone grain, cracks, and layout |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex braid

Synthesize seamless procedural braided hemp rope, woven rattan wicker basket, and steel wire-mesh cable braid PBR textures.

```sh
kiln gen tex braid [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `256` | output texture height in pixels (16..2048) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, metallic, height, ao) |
| `-normal-strength strength` | `2.5` | tangent-space normal map strength (0.1..10) |
| `-o file` |  | primary output braided texture PNG file (required) |
| `-out-ao file` |  | optional companion grayscale ambient occlusion map PNG file |
| `-out-height file` |  | optional companion grayscale height/displacement map PNG file |
| `-out-metallic file` |  | optional companion grayscale metallic map PNG file |
| `-out-normal file` |  | optional companion tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness map PNG file |
| `-seed seed` | `42` | deterministic integer seed for fiber, tonal, and wear variation |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..2048, instead of -width and -height |
| `-strands count` | `4` | periodic braid repeat count per tile (1..16) |
| `-style style` | `rope` | braid material style (rope, wicker, wire) |
| `-tightness tightness` | `0.72` | braid weave packing tightness (0.2..1) |
| `-wear wear` | `0.2` | aging, fray, scuff, or tarnish wear intensity (0..1) |
| `-width width` | `256` | output texture width in pixels (16..2048) |

## kiln gen tex brassplate

Synthesize seamless procedural riveted steampunk brass hull plate, engine-turned perlage guilloche, and aged naval beveled brass panel PBR textures.

```sh
kiln gen tex brassplate [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `4` | pattern tile repeats per edge (1..16) |
| `-seed seed` | `42` | deterministic integer seed for surface variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `riveted` | brass plate surface style (riveted, perlage, naval) |
| `-tint tint` | `antique` | brass finish tint (antique, polished, naval, bronze, verdigris) |
| `-wear wear` | `0.35` | tarnish, verdigris patina, and surface scratch wear intensity (0..1) |

## kiln gen tex brickherringbone

Synthesize seamless procedural 45-degree herringbone brick courtyard and promenade paver PBR texture maps.

```sh
kiln gen tex brickherringbone [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for PBR PNG maps (albedo, normal, roughness, ao, height; required) |
| `-repeat repeat` | `4` | periodic herringbone repeat count per tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed for brick firing, chipping, and mortar variation |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `redclay` | herringbone brick paver style (redclay, charcoal, terracotta) |
| `-tint #RRGGBB` |  | optional base brick #RRGGBB hex color tint override |
| `-wear wear` | `0.35` | weathering, edge chipping, and joint sand/grime wear (0..1) |

## kiln gen tex brickwall

Synthesize seamless procedural multi-bond brick wall PBR albedo, height, roughness, and mask textures.

```sh
kiln gen tex brickwall [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bevel bevel` | `0.03` | edge smoothness and bevel width (0..0.2) |
| `-bias bias` |  | with -bond node, per-brick color bias toward -color1 or -color2 (-1..1) |
| `-bond bond` | `running` | masonry bond pattern (running, flemish, stack, herringbone, basketweave, ashlar), or node, Blender's Brick Texture node: running rows staggered every -offset-freq rows and squashed every -squash-freq rows, one map at a time |
| `-color1 #RRGGBB` | `#a84a32` | primary brick #RRGGBB hex color |
| `-color2 #RRGGBB` | `#6d2e1f` | secondary brick #RRGGBB hex color |
| `-cols cols` | `4` | brick grid cols across X (1..128) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary PBR output mode (albedo, height, roughness, mask; with -bond node: color, height, mortar, id, default color) |
| `-mortar thickness` | `0.04` | mortar joint thickness (0..0.3) |
| `-mortar-color #RRGGBB` | `#b8b2a6` | mortar joint #RRGGBB hex color |
| `-mortar-smooth falloff` | `0.2` | with -bond node, mortar bevel smoothstep falloff (0..1) |
| `-o file` |  | primary output PNG file (required) |
| `-offset offset` | `0.5` | running bond row stagger offset (0..1) |
| `-offset-freq N` | `2` | with -bond node, apply the row stagger every N rows (1..64) |
| `-out-height file` |  | optional companion heightmap PNG file |
| `-out-mask file` |  | optional companion brick-vs-mortar mask PNG file |
| `-out-roughness file` |  | optional companion roughness map PNG file |
| `-rows rows` | `8` | brick grid rows across Y (1..128) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 1..4096, instead of -width and -height |
| `-squash multiplier` | `1` | with -bond node, horizontal brick width multiplier on squash rows (0.1..16) |
| `-squash-freq N` | `2` | with -bond node, apply the squash every N rows (1..64) |
| `-wear strength` | `0.25` | surface chipping and weathering strength (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln gen tex brushedsteel

Generate seamless procedural anisotropic brushed stainless steel, engine-turned perlage metal, and CNC-milled aluminum PBR textures.

```sh
kiln gen tex brushedsteel [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for 5-map PBR PNG set (required) |
| `-repeat repeat` | `4` | integer periodic pattern repeat count per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for micro-striations, scratches, and smudges |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `linear` | machined metal surface style (linear, perlage, milled) |
| `-tint tint` | `steel` | metal alloy tint (steel, chrome, titanium, aluminum, bronze, gunmetal or #RRGGBB) |
| `-wear wear` | `0.3` | smudge, scuff, oxidation, and scratch wear intensity (0..1) |

## kiln gen tex brushedtitanium

Synthesize seamless procedural brushed titanium, heat-tinted exhaust alloy, and bead-blasted tactical titanium PBR textures.

```sh
kiln gen tex brushedtitanium [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `4` | pattern tile repeats per edge (1..16) |
| `-seed seed` | `42` | deterministic integer seed for surface variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `linear` | brushed titanium surface style (linear, heattint, beadblast) |
| `-tint tint` | `raw` | titanium alloy finish tint (raw, gunmetal, anodized, champagne, stealth) |
| `-wear wear` | `0.25` | surface micro-scratch, scuff, and oxide wear intensity (0..1) |

## kiln gen tex burlap

Synthesize seamless procedural coarse woven jute burlap, coffee grain-sack, and hemp sandbag PBR textures.

```sh
kiln gen tex burlap [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `8` | plain-weave cycle repeats per tile (2..64) |
| `-seed seed` | `42` | deterministic integer seed for yarn slub, twist, stray fibers, and patina |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `sack` | coarse burlap fabric style (sack, sandbag, striped) |
| `-tint #RGB` |  | optional #RGB or #RRGGBB hex color tint blended onto the fabric albedo |
| `-wear wear` | `0.35` | fraying, stray fiber fuzz, dust, and age-stain wear (0..1) |

## kiln gen tex camo

Synthesize seamless tileable military and sci-fi camouflage PBR textures (woodland, digital, splinter, tiger, hex).

```sh
kiln gen tex camo [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-grain noise` |  | fabric or matte paint micro-grain noise (0..0.5) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output camouflage texture PNG file (required) |
| `-palette palette` | `woodland` | 4-color camouflage palette (woodland, desert, arctic, urban, naval, cyber) |
| `-pattern pattern` | `woodland` | camouflage pattern (woodland, digital, splinter, tiger, hex) |
| `-scale frequency` | `4` | integer periodic base frequency for seamless tiling (1..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-sharpness crispness` | `1` | edge crispness from soft spray (0) to hard paint (1) (0..1) |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex canvas

Synthesize seamless procedural primed oil canvas, heavy tent duck tarpaulin, and aged military canvas PBR textures.

```sh
kiln gen tex canvas [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output directory or file prefix for 5-map PBR PNG set (required) |
| `-repeat density` | `16` | weave thread repeat density per tile (2..128) |
| `-seed seed` | `42` | deterministic integer seed for slub, crease, and weathering variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `primed` | canvas material style (primed, tarp, aged) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color tint overriding style base tone |
| `-wear wear` | `0.35` | surface aging, crease, grime, and fiber fray wear factor (0..1; uses style default when omitted) |

## kiln gen tex canvasfabric

Synthesize seamless procedural sailcloth canvas, waxed military tent duck cloth, and coarse woven burlap PBR textures.

```sh
kiln gen tex canvasfabric [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for albedo.png, normal.png, roughness.png, ao.png, and height.png (required) |
| `-repeat repeat` | `4` | macro weave and seam repeat count per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for yarn, slub, and weathering variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `sailcloth` | canvas fabric style (sailcloth, tent, burlap) |
| `-tint #RRGGBB` |  | optional hex color #RRGGBB override for fabric dye tint |
| `-wear wear` | `0.25` | fading, creasing, staining, or fraying wear intensity (0..1) |

## kiln gen tex carbon

Synthesize seamless procedural 2x2 twill carbon fiber, plain weave, Kevlar aramid, forged marbled carbon, and hex tech-mesh PBR textures.

```sh
kiln gen tex carbon [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clearcoat level` | `0.8` | glossy resin clearcoat level (0..1) |
| `-color1 color` |  | optional primary carbon tow hex RGB color override (default #1A1D22) |
| `-color2 color` |  | optional secondary sheen or Kevlar accent hex RGB color override |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR mode (albedo, height, roughness, anisotropy) |
| `-o file` |  | primary output carbon texture PNG file (required) |
| `-out-anisotropy file` |  | optional auxiliary anisotropy direction-angle map PNG file |
| `-out-height file` |  | optional auxiliary seamless heightmap PNG file |
| `-out-roughness file` |  | optional auxiliary roughness map PNG file |
| `-scale scale` | `16` | weave or flake repeat scale (1..128) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-style style` | `twill` | carbon composite style (twill, plain, kevlar, forged, hexmesh) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex carbonfiber

Synthesize seamless procedural carbon-fiber composite PBR textures (twill, plain, forged, kevlar, dry, tinted).

```sh
kiln gen tex carbonfiber [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cells repeats` | `8` | weave or flake repeats per tile (2..64) |
| `-gloss glossiness` | `0.85` | clearcoat glossiness (0..1; uses preset default when omitted) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-preset preset` | `twill` | carbon-fiber composite preset (twill, plain, forged, kevlar, dry, tinted) |
| `-seed seed` | `42` | deterministic integer seed for fiber and flake variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-tint tint` | `charcoal` | clearcoat or resin tint (charcoal, red, blue, gold, green) |

## kiln gen tex carbonhoneycomb

Synthesize seamless procedural aerospace carbon-fiber honeycomb panel, anodized aluminum honeycomb mesh, and sci-fi metallic hex armor plating PBR textures.

```sh
kiln gen tex carbonhoneycomb [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `4` | hexagonal lattice repeats per edge (1..16) |
| `-seed seed` | `42` | deterministic integer seed for surface variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `carbon` | honeycomb surface style (carbon, aluminum, armor) |
| `-tint tint` | `graphite` | aerospace finish tint (graphite, titanium, gold, cobalt, crimson, emerald) |
| `-wear wear` | `0.25` | edge chipping, scuffing, clearcoat abrasion, and grime wear intensity (0..1) |

## kiln gen tex carbonweave

Generate seamless procedural glossy 2x2 twill carbon-fiber, Kevlar-carbon hybrid, and forged chopped-tow carbon PBR textures.

```sh
kiln gen tex carbonweave [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o path` |  | output directory, file prefix, or albedo PNG path for the 5-map PBR set (required) |
| `-repeat repeat` | `8` | weave or chopped-tow pattern repeat count per tile (1..64) |
| `-seed seed` | `42` | deterministic integer seed for filament, flake, and wear variation |
| `-size pixels` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `twill` | carbon-fiber composite style (twill, kevlar, forged) |
| `-tint tint` | `none` | optional clearcoat or resin tint (none, charcoal, red, blue, gold, green, or #RRGGBB) |
| `-wear wear` | `0.15` | clearcoat micro-scratch, scuffing, and resin-haze wear (0..1) |

## kiln gen tex carpet

Synthesize seamless procedural hotel corridor carpet, Persian rug, tatami mat, plush shag, and ceremonial runner PBR textures.

```sh
kiln gen tex carpet [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale pile/weave heightmap instead of RGB albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output carpet texture PNG file (required) |
| `-pattern pattern` | `hotel` | carpet or mat pattern (hotel, persian, tatami, shag, runner) |
| `-pile amplitude` | `0.35` | tufted yarn and pile micro-texture amplitude (0..1) |
| `-preset preset` | `crimson-gold` | color palette preset (crimson-gold, overlook-orange, royal-navy, tatami-straw, emerald-velvet, charcoal-office) |
| `-scale count` | `4` | integer motif repeat count across the tile (1..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-wear wear` | `0.1` | traffic-path fading and pile compression wear (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex carpetpersian

Synthesize seamless procedural Persian medallion carpet, tribal kilim rug, and royal hall runner PBR textures.

```sh
kiln gen tex carpetpersian [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for albedo, normal, roughness, ao, and height PNG maps (required) |
| `-repeat repeat` | `2` | pattern repeat count per tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed for dye abrash, knot, and wear variation |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `medallion` | carpet weave and motif style (medallion, kilim, runner) |
| `-tint color` |  | optional hex color override for primary carpet field (e.g. #8B1E24) |
| `-wear wear` | `0.18` | foot-traffic fading and pile wear intensity (0..1) |

## kiln gen tex castiron

Synthesize seamless procedural seasoned sand-cast iron, Victorian decorative relief, and hammered forged wrought iron PBR textures.

```sh
kiln gen tex castiron [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required) |
| `-repeat repeats` | `3` | pattern repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for casting grain and hammer variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `seasoned` | cast iron surface style (seasoned, victorian, forged) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color override for iron base tone |
| `-wear wear` | `0.2` | surface wear, ridge polish, and patina aging factor (0..1) |

## kiln gen tex caustic

Synthesize seamless tileable underwater and glass light-caustics textures with optional RGB chromatic dispersion.

```sh
kiln gen tex caustic [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bg #RRGGBB` | `#000000` | deep water background #RRGGBB hex color |
| `-brightness multiplier` | `1` | caustic intensity multiplier (0.1..4) |
| `-cells count` | `8` | periodic cell grid count for seamless tiling (2..64) |
| `-color #RRGGBB` | `#B8F2FF` | caustic light #RRGGBB hex tint |
| `-dispersion offset` | `0.015` | RGB chromatic offset used in prism mode (0..0.1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `water` | caustic synthesis mode (water, prism, ripples) |
| `-o file` |  | output caustic texture PNG file (required) |
| `-phase phase` |  | periodic animation phase in \[0, 1) where 0 and 1 match identically |
| `-seed seed` | `1` | deterministic integer seed |
| `-sharpness exponent` | `3.5` | caustic filament contrast exponent (0.5..16) |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex ceramic

Synthesize seamless procedural glazed ceramic tile PBR albedo, height, roughness, and mask textures, and subway, square, hex, checkerboard and Moroccan tile layouts from colour presets.

```sh
kiln gen tex ceramic [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bevel width` | `0.08` | with -preset, beveled tile edge profile width (0..0.3) |
| `-color1 #RRGGBB` | `#edf2f4` | primary glazed ceramic #RRGGBB hex color |
| `-color2 #RRGGBB` | `#2e6f8e` | secondary ceramic glaze or motif #RRGGBB hex color |
| `-cols cols` | `4` | tile grid cols across X (1..128) |
| `-grout width` | `0.035` | grout seam width (0.01..0.15) |
| `-grout-color #RRGGBB` | `#c8c4bc` | recessed grout #RRGGBB hex color |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-heightmap` |  | with -preset, write a grayscale height map instead of the albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary PBR output mode (albedo, height, roughness, mask) |
| `-o file` |  | primary output PNG file (required) |
| `-out-height file` |  | optional companion heightmap PNG file |
| `-out-mask file` |  | optional companion tile-vs-grout mask PNG file |
| `-out-roughness file` |  | optional companion roughness map PNG file |
| `-pattern pattern` | `subway` | with -preset, tile layout pattern (subway, square, hex, checker, moroccan) |
| `-preset preset` |  | tile colour preset of the tile layout generator (white-subway, pool-aqua, terracotta, diner-bw, emerald-zellige, slate-modern); it takes -pattern and its own defaults for -rows, -cols and -grout, and -color1 and -grout-color override the preset's colours |
| `-rows rows` | `8` | tile grid rows across Y (1..128) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 1..4096, instead of -width and -height |
| `-style style` | `subway` | ceramic tile style (subway, mosaic, zellige, scallop, azulejo) |
| `-variation amount` | `0.12` | with -preset, per-tile glaze shade jitter and surface micro-glaze amount (0..1) |
| `-wear wear` | `0.1` | grout grime and glaze crazing wear (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln gen tex ceramicglaze

Synthesize seamless procedural raku, glazed subway tile, and speckled stoneware ceramic PBR textures (albedo, normal, roughness, AO, height).

```sh
kiln gen tex ceramicglaze [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required) |
| `-repeat repeats` | `3` | pattern repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for glaze flow, crazing, and speckle variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `raku` | ceramic glaze style (raku, subway, stoneware) |
| `-tint #RRGGBB` |  | optional glaze #RRGGBB hex color override |
| `-wear wear` | `0.15` | surface wear, crazing patina, and glaze abrasion factor (0..1) |

## kiln gen tex ceramicgrid

Synthesize seamless procedural glazed subway brick, swimming-pool mosaic, and grimy clinical ceramic grid tile PBR textures.

```sh
kiln gen tex ceramicgrid [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for 5-map PBR PNG set (required) |
| `-repeat repeats` | `4` | tile grid repeats per edge (1..16) |
| `-seed seed` | `42` | deterministic integer seed for tile, crack, and grime variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `subway` | ceramic tile grid style (subway, pool, clinical) |
| `-tint tint` | `auto` | ceramic glaze tint (auto, white, turquoise, mint, cobalt, ivory, sage or #RRGGBB) |
| `-wear wear` | `0.35` | grime, cracked glaze, chipped edges, and grout mildew wear intensity (0..1) |

## kiln gen tex ceramicmosaic

Synthesize seamless procedural Moroccan zellige star-and-cross ceramic, Roman stone tesserae, and glossy pool glass mosaic PBR texture sets.

```sh
kiln gen tex ceramicmosaic [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for albedo.png, normal.png, roughness.png, ao.png, and height.png (required) |
| `-repeat repeat` | `3` | mosaic pattern repeat count per tile axis (1..32) |
| `-seed seed` | `1` | deterministic integer seed for tile variation and weathering |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `zellige` | ceramic or tesserae mosaic style (zellige, roman, pool) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color tint override for mosaic glaze or stone |
| `-wear wear` | `0.25` | aging, crazing, chipping, and grime wear (0..1) |

## kiln gen tex chainlink

Synthesize seamless procedural galvanized diamond chain-link fence, welded wire cage grid, and hexagonal chicken-wire PBR maps.

```sh
kiln gen tex chainlink [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for 5-map PBR PNG set (required) |
| `-repeat repeats` | `8` | mesh cell repeats per tile (2..32) |
| `-seed seed` | `42` | deterministic integer seed for zinc spangle, rust, and weathering |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `diamond` | wire-mesh fencing style (diamond, welded, chicken) |
| `-tint tint` | `galvanized` | wire finish tint (galvanized, black, green, rust, brass, or #RRGGBB hex) |
| `-wear wear` | `0.3` | rust, oxidation, zinc flaking, and grime wear intensity (0..1) |

## kiln gen tex chainlinkfence

Synthesize seamless procedural galvanized diamond chain-link fence, rust-weathered perimeter mesh, and vinyl-coated security fence PBR textures.

```sh
kiln gen tex chainlinkfence [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `4` | diamond mesh tile repeats per edge (1..16) |
| `-seed seed` | `42` | deterministic integer seed for surface variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `galvanized` | chain-link wire mesh style (galvanized, rusted, vinyl) |
| `-tint tint` | `zinc` | wire coating or metal finish tint (zinc, steel, green, black, rust) |
| `-wear wear` | `0.3` | oxidation, rust, and vinyl chipping wear intensity (0..1) |

## kiln gen tex chainmail

Synthesize seamless procedural chainmail, Japanese kusari, brigandine, and scale-mail PBR textures.

```sh
kiln gen tex chainmail [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bg-color color` | `#221D1A` | backing leather or cloth hex RGB color (e.g. #221D1A) |
| `-cols columns` | `12` | ring or scale repeat columns (1..64) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metal-color color` | `#B8C0C8` | base metal hex RGB color (e.g. #B8C0C8) |
| `-mode mode` | `albedo` | primary output PBR mode (albedo, height, metallic, roughness, mask) |
| `-o file` |  | primary output chainmail texture PNG file (required) |
| `-out-height file` |  | optional auxiliary seamless heightmap PNG file |
| `-out-mask file` |  | optional auxiliary opacity/cutout mask PNG file |
| `-out-metallic file` |  | optional auxiliary metallic map PNG file |
| `-out-roughness file` |  | optional auxiliary roughness map PNG file |
| `-pattern pattern` | `european` | armor weave pattern (european, japanese, scale, brigandine, ringmesh) |
| `-rows rows` | `12` | ring or scale repeat rows (1..64) |
| `-rust amount` | `0.1` | rust and tarnish weathering amount (0..1) |
| `-rust-color color` | `#8B421E` | rust and oxidation hex RGB color (e.g. #8B421E) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-transparent` |  | emit transparent alpha (A=0) in open gaps between rings for alpha-cutout armor |
| `-width width` | `512` | output texture width in pixels (16..4096) |
| `-wire ratio` | `0.24` | wire or ring thickness ratio (0.1..0.45) |

## kiln gen tex checker

Generate 2D-seamless procedural checkerboard, diamond-tile, octagonal floor, and nested UV-test textures modeled after Blender's Checker Texture node.

```sh
kiln gen tex checker [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 #RRGGBB` | `#e8e4dc` | primary tile #RRGGBB hex color |
| `-color2 #RRGGBB` | `#2b2e33` | secondary tile #RRGGBB hex color |
| `-cols columns` | `8` | even checker columns across X (2..256) |
| `-grout width` |  | recessed tile grout seam width relative to cell (0..0.25) |
| `-grout-color #RRGGBB` | `#555555` | recessed grout seam #RRGGBB hex color |
| `-height height` | `512` | output texture height in pixels (16..2048) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `color` | output mode (color, mask, height) |
| `-o file` |  | output checker texture PNG file (required) |
| `-rows rows` | `8` | even checker rows across Y (2..256) |
| `-scale cells` |  | even checker cells for both -cols and -rows (2..256; overridden by -cols/-rows) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..2048, instead of -width and -height |
| `-softness falloff` | `0.01` | anti-aliased edge smoothing falloff (0..0.25) |
| `-style style` | `classic` | checker pattern style (classic, diamond, octagonal, nested) |
| `-wear amount` |  | seeded periodic tile tint and grain amount (0..1) |
| `-width width` | `512` | output texture width in pixels (16..2048) |

## kiln gen tex checkerplate

Synthesize seamless procedural industrial diamond-tread steel, 5-bar brushed aluminum, and rusted catwalk checker plate PBR textures.

```sh
kiln gen tex checkerplate [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory (or .png base path) for PBR PNG maps (required) |
| `-repeat repeats` | `4` | checker pattern repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for mill-scale, scuffs, and rust |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `steel` | checker plate style (steel, aluminum, rusted) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex base metal tint override |
| `-wear wear` | `0.3` | surface wear, boot scuffs, grime, and rust factor (0..1) |

## kiln gen tex checkplate

Synthesize seamless procedural industrial diamond tread, five-bar checker-plate, and studded catwalk steel floor PBR textures.

```sh
kiln gen tex checkplate [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory or file prefix for albedo, normal, roughness, AO, and height PNGs (required) |
| `-repeat repeats` | `8` | pattern cell repeats per tile along U and V (1..64) |
| `-seed seed` | `42` | deterministic integer seed for surface wear, scratches, and grime variation |
| `-size pixels` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `diamond` | industrial tread plate style (diamond, fivebar, studded) |
| `-tint tint` |  | optional metal or coating tint (#RRGGBB or steel, aluminum, gunmetal, galvanized, safety-yellow, oxide) |
| `-wear intensity` | `0.3` | foot-traffic scuffing, corner grime, and rust intensity (0..1) |

## kiln gen tex chevron

Synthesize seamless procedural chevron oak parquet, industrial safety barrier, veined marble tile, woven textile, and sci-fi armor PBR textures.

```sh
kiln gen tex chevron [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle degrees` | `45` | chevron V-seam slant degrees (15..75) |
| `-bevel-width width` | `0.04` | seam and chamfer bevel width fraction (0..0.25) |
| `-cols count` | `4` | number of chevron V-column pairs across U count (1..32) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, height, ao) |
| `-o file` |  | primary output chevron PNG file (required) |
| `-out-ao file` |  | optional companion grayscale ambient occlusion map PNG file |
| `-out-height file` |  | optional companion grayscale height/displacement map PNG file |
| `-out-normal file` |  | optional companion tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness map PNG file |
| `-preset preset` | `parquet` | chevron material preset (parquet, safety, marble, fabric, scifi) |
| `-rows count` | `8` | number of chevron strips along V count (1..64) |
| `-seed seed` | `1` | deterministic integer seed for grain, veining, and wear variation |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-wear intensity` | `0.25` | scuff, chipping, and aging wear intensity (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex cinderblock

Synthesize seamless procedural concrete masonry CMU cinderblock wall PBR maps (raw, painted, weathered).

```sh
kiln gen tex cinderblock [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for cinderblock PBR PNG maps (required) |
| `-repeat repeats` | `4` | running-bond block column repeats per tile (1..32) |
| `-seed seed` | `1` | deterministic integer seed for block, pore, and stain variation |
| `-size pixels` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `raw` | cinderblock wall style (raw, painted, weathered) |
| `-tint #RRGGBB` |  | optional base concrete or paint #RRGGBB hex color override |
| `-wear intensity` | `0.35` | weathering, scuffing, chipping, and grime intensity (0..1) |

## kiln gen tex circuitgold

Synthesize seamless procedural gold-trace emerald PCB, matte-black server motherboard, cyberpunk glowing microcircuit wafer, and solder-mask circuit board PBR textures.

```sh
kiln gen tex circuitgold [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory (writes albedo.png, normal.png, roughness.png, ao.png, height.png) or .png file prefix (required) |
| `-repeat repeats` | `3` | circuit pattern repeats across the tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for trace routing, IC layout, and wear variation |
| `-size pixels` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `pcb` | circuit board style (pcb, server, cyber, motherboard, cyberboard, vintage); the solder-mask board styles motherboard, cyberboard, vintage default to -repeat 2 (1..16) and a per-style -wear, and a non-directory -o is a prefix for \<prefix>\_albedo.png and the other maps |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color override for substrate or conduit palette, or a board style's solder mask |
| `-wear amount` | `0.15` | surface scuffing, flux patina, tarnish, and dust amount (0..1) |

## kiln gen tex circuitry

Synthesize seamless procedural sci-fi PCB, cyberpunk glowing traces, IC chip pads, and alien circuitry PBR textures, or 45-degree palette-preset circuit boards with microchips and glow.

```sh
kiln gen tex circuitry [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bg-color #RRGGBB` |  | optional substrate #RRGGBB hex color override |
| `-chips packages` | `4` | number of IC chip packages (0..16) |
| `-density density` | `0.7` | trace fill density (0.2..1) |
| `-glow radius` |  | with -preset, outer emissive glow radius in pixels around traces and vias (0..12) |
| `-grid count` | `24` | routing grid cell count (8..64) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR mode (albedo, emissive, height, metallic) |
| `-o file` |  | output circuitry texture PNG file for -mode (required) |
| `-out-emissive file` |  | optional companion emissive mask PNG file |
| `-out-height file` |  | optional companion heightmap PNG file |
| `-out-metallic file` |  | optional companion metallic mask PNG file |
| `-pad-color #RRGGBB` |  | optional via pad #RRGGBB hex color override |
| `-preset preset` |  | draw a 45-degree circuit board with microchips in this palette preset (pcb-green, cyber-cyan, crimson-core, gold-wafer, blueprint) instead of a -style: -width and -height are 16..4096, -grid 8..128, -density 0.1..1, -chips 0..32, -seed defaults to 1, -mode is albedo or height (grayscale height and emissive mask), and -trace-width and -glow apply |
| `-seed seed` | `42` | deterministic routing and chip layout seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 1..4096, instead of -width and -height |
| `-style style` | `pcb` | circuitry visual style (pcb, cyberpunk, gold, blueprint, alien) |
| `-trace-color #RRGGBB` |  | optional conductive trace #RRGGBB hex color override |
| `-trace-width pixels` | `2.5` | with -preset, trace line width in pixels (0.8..16) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln gen tex claycourt

Synthesize seamless procedural tennis clay court (red Roland-Garros, green Har-Tru) and groomed baseball infield dirt PBR maps.

```sh
kiln gen tex claycourt [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required) |
| `-repeat repeat` | `3` | pattern sweep or rake repeat count per tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed for grit, mottling, and scuff patterns |
| `-size size` | `512` | square output texture size in pixels (16..4096) |
| `-style style` | `redclay` | surface style (redclay, greenclay, infield) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex base color override |
| `-wear wear` | `0.35` | surface wear, scuff, and loose-dust intensity (0..1) |

## kiln gen tex clouds

Synthesize seamless tileable procedural clouds, sky-dome cirrus/cumulus, billowing smoke, and space nebula textures.

```sh
kiln gen tex clouds [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-mask` |  | output transparent-background PNG where cloud density drives alpha |
| `-cloud #RRGGBB` |  | lit cloud/plasma #RRGGBB hex color (defaults to mode palette) |
| `-coverage coverage` | `0.5` | cloud density coverage bias (0.05..0.95) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `cumulus` | cloud synthesis mode (cumulus, cirrus, smoke, nebula) |
| `-o file` |  | output clouds texture PNG file (required) |
| `-octaves octaves` | `5` | fBm detail octaves (1..8) |
| `-scale frequency` | `4` | base periodic cell frequency for seamless tiling (1..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-shadow #RRGGBB` |  | cloud underside/secondary #RRGGBB hex color (defaults to mode palette) |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-sky #RRGGBB` |  | background sky #RRGGBB hex color (defaults to mode palette) |
| `-softness softness` | `0.35` | cloud edge transition softness (0.05..1) |
| `-warp strength` | `0.6` | domain-warp turbulence strength (0..4) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex cobblestone

Synthesize seamless procedural cobblestone, flagstone, fan-paver, ashlar, riverstone and street sett PBR textures.

```sh
kiln gen tex cobblestone [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 #RRGGBB` | `#8e8a82` | primary stone #RRGGBB hex color |
| `-color2 #RRGGBB` | `#5b5852` | secondary stone #RRGGBB hex color |
| `-gap width` | `0.08` | mortar joint width (0..0.3) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-heightmap` |  | with -preset, write a grayscale height map with domed stones bright and mortar joints dark |
| `-jitter amount` | `0.75` | Voronoi and stone irregularity amount (0..1) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output mode (albedo, height, roughness, mask) |
| `-mortar-color #RRGGBB` | `#3b3730` | recessed mortar #RRGGBB hex color |
| `-moss moss` |  | green moss growth inside mortar crevices (0..1) |
| `-o file` |  | primary output texture PNG file (required) |
| `-out-height file` |  | optional companion grayscale heightmap PNG file |
| `-out-mask file` |  | optional companion stone-vs-joint mask PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness PNG file |
| `-pattern pattern` | `cobble` | paving pattern (cobble, flagstone, fan, ashlar, riverstone) |
| `-preset preset` |  | stone colour preset of the classic cobble generator (granite, sandstone, mossy-ruin, basalt-wet, dungeon-slate, roman-travertine); it takes -pattern cobble, flagstone, sett, ashlar and its own defaults for -scale, -gap and -moss |
| `-roundness rounding` | `0.5` | stone crown dome and bevel rounding (0..1) |
| `-scale count` | `8` | tile cell grid count for seamless tiling (1..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 1..4096, instead of -width and -height |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln gen tex cobblestreet

Synthesize seamless procedural European fan-arch granite setts, medieval river-cobble alleyway, rain-slicked Victorian basalt, puddled sett and mossy cobble street PBR textures.

```sh
kiln gen tex cobblestreet [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o path` |  | output directory or primary albedo PNG path for PBR maps (required) |
| `-repeat repeat` | `4` | periodic pattern repeat count per tile (2..16; 1..32 for the wet styles) |
| `-seed seed` | `42` | deterministic integer seed |
| `-size resolution` | `512` | square texture resolution in pixels (16..2048; 16..4096 for the wet styles) |
| `-style style` | `fan` | cobblestone street pattern style (fan, medieval, wet), or a wet style (rain, puddle, mossy): rain-slicked cobbles, reflective puddle setts or mossy medieval cobbles |
| `-tint #RRGGBB` |  | optional #RRGGBB hex stone albedo tint |
| `-wear wear` | `0.35` | surface wear, edge chipping, and weathering wear factor (0..1) |

## kiln gen tex concrete

Synthesize seamless procedural brutalist formwork concrete, cracked asphalt, sidewalk slabs, and exposed aggregate PBR textures.

```sh
kiln gen tex concrete [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cracks intensity` | `0.2` | surface hairline crack and spalling intensity (0..1) |
| `-grime dirt` | `0.3` | water-stain, efflorescence, and surface mottling dirt (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map with dark pores, tie-rod holes, joints, and cracks |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `formwork` | concrete surface mode (formwork, asphalt, sidewalk, aggregate) |
| `-o file` |  | output concrete texture PNG file (required) |
| `-preset preset` | `raw-gray` | material color preset (raw-gray, weathered-bunker, wet-asphalt, warm-limestone, painted-industrial) |
| `-scale frequency` | `4` | periodic panel/cell frequency (1..32) |
| `-seed seed` | `1` | deterministic RNG seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex concreteform

Synthesize seamless procedural architectural formwork concrete PBR texture sets (board, brutalist, ribbed).

```sh
kiln gen tex concreteform [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for albedo.png, normal.png, roughness.png, ao.png, and height.png (required) |
| `-repeat repeat` | `3` | formwork pattern repeat count per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for concrete grain and weathering |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `board` | formwork concrete style (board, brutalist, ribbed) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color override for concrete tint |
| `-wear intensity` | `0.3` | weathering, chipping, and streaking intensity (0..1) |

## kiln gen tex cookie

Generate light cookies (gobos): window, blinds, bars, fan, flashlight, foliage, caustics and stained-glass patterns for spot lights or as point-light cubemaps.

```sh
kiln gen tex cookie [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-asset-root directory` |  | project directory the -scene projector path starts from, which must contain -o (defaults to the scene directory) |
| `-border pixels` | `2` | black pixels along each edge of a spot cookie, so clamped sampling stays dark outside it |
| `-count count` |  | preset repeat count: window panes across, slats, bars, blades, rings, or the foliage, caustics and stained-glass density (0 = the preset's own) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-kind kind` | `spot` | light kind: spot (one square texture across the cone) or point (a cubemap around the light) |
| `-layout layout` | `hcross` | point cookie layout: hcross, vcross, strip or faces, as texcubemap writes them |
| `-light id` |  | id of the spot or point light in -scene |
| `-linear` |  | write linear transmittance instead of sRGB-encoded values |
| `-o file` |  | output PNG file: the spot cookie, or the cubemap in -layout hcross, vcross or strip |
| `-out-dir directory` |  | output directory for -layout faces (\<prefix>\_px.png, ...) |
| `-prefix prefix` | `cookie` | file name prefix for -layout faces |
| `-preset preset` | `window` | cookie preset: window (window frame of count x rows panes with mullions), blinds (venetian blinds of count slats), bars (prison bars, count bars and two crossbars), fan (ceiling or vent fan of count swept blades behind a grille), flashlight (flashlight hot spot, falloff and count reflector rings), foliage (seeded dappled light through leaves, count sets leaf density), caustics (seeded water caustic network, count sets cell density), stained-glass (seeded coloured glass cells with lead came, count sets cell density) |
| `-rows int` |  | window panes down (0 = the preset's own) |
| `-scene file` |  | scene file to edit in place, rewritten with two-space indents and its comments kept: the spot light -light, or with -kind point the point light, gets the cookie as its projector, so kiln render and NSGo Game project it |
| `-seed seed` | `1` | random seed of the foliage, caustics and stained-glass patterns |
| `-size pixels` |  | spot cookie or cubemap face side in pixels, 16..4096 (default 256 for spot, 128 for point) |
| `-softness float` |  | edge softness, 0 (crisp) to 1 (very soft), as from a large or distant light |

## kiln gen tex copper

Synthesize seamless procedural hammered copper, verdigris oxidized roof sheets, riveted bronze plates, and brushed rose-copper PBR maps.

```sh
kiln gen tex copper [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output albedo PNG file or base path prefix for PBR maps (required) |
| `-patina coverage` | `0.55` | verdigris oxidation coverage in \[0..1\] (uses preset default when omitted) |
| `-preset preset` | `verdigris` | copper material preset (verdigris, hammered, riveted, brushed, tarnished, roof) |
| `-roughness roughness` | `0.28` | base metal roughness in \[0..1\] (uses preset default when omitted) |
| `-scale scale` | `1` | pattern tiling scale multiplier (0.25..16) |
| `-seed seed` | `42` | deterministic integer seed for surface variation |
| `-size pixels` | `512` | square texture resolution in pixels (16..2048) |

## kiln gen tex copperpatina

Synthesize seamless procedural oxidized verdigris copper, riveted boiler plate, and patinated statue bronze PBR textures (albedo, normal, roughness, ao, height).

```sh
kiln gen tex copperpatina [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for 5-map PBR PNG set (required) |
| `-repeat repeats` | `4` | panel, plate, or casting pattern repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for oxidation streaks, hammering, and patina |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `roof` | copper patina surface style (roof, riveted, statue) |
| `-tint tint` | `verdigris` | metal alloy and patina tint (verdigris, copper, bronze, brass, antique) |
| `-wear wear` | `0.45` | verdigris oxidation and patina buildup wear (0..1) |

## kiln gen tex coral

Synthesize seamless procedural tropical brain-coral, honeycomb star-coral, bleached reef limestone, living reef crust, and bioluminescent deep-sea coral PBR textures.

```sh
kiln gen tex coral [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color-variation variation` | `0.5` | colony pigment hue and patch variation (0..1) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, height, ao) |
| `-o file` |  | output coral PNG file (required) |
| `-out-ao file` |  | optional companion grayscale ambient occlusion map PNG file |
| `-out-height file` |  | optional companion grayscale height/displacement map PNG file |
| `-out-normal file` |  | optional companion tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness map PNG file |
| `-pore-depth depth` | `0.55` | calcareous pore, septa, and valley recess depth (0..1) |
| `-preset preset` | `brain` | coral biological preset (brain, honeycomb, bleached, reef, biolum) |
| `-ridge-freq frequency` | `1` | labyrinth ridge and corallite frequency multiplier (0.25..4) |
| `-scale scale` | `1` | overall seamless tiling scale (0.25..8) |
| `-seed seed` | `1` | deterministic integer seed for coral colony variation |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 1..4096, instead of -width and -height |
| `-wetness wetness` | `0.45` | marine moisture sheen wetness lowering roughness (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln gen tex cork

Synthesize seamless procedural pressed corkboard, natural wine-stopper cork, smoked acoustic cork, raw cork-oak bark, and hexagonal cork tile PBR textures.

```sh
kiln gen tex cork [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color-variation variation` | `0.5` | per-granule and per-tile tonal variation (0..1) |
| `-grain-size size` | `1` | cork granule or bark plate size multiplier (0.25..4) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, height, ao) |
| `-o file` |  | output cork texture PNG file (required) |
| `-out-ao file` |  | optional companion grayscale ambient occlusion map PNG file |
| `-out-height file` |  | optional companion grayscale height/displacement map PNG file |
| `-out-normal file` |  | optional companion tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness map PNG file |
| `-pore-depth depth` | `0.55` | lenticel pore, binder crevice, and fissure depth (0..1) |
| `-preset preset` | `board` | cork material preset (board, natural, smoked, raw, tiled) |
| `-scale scale` | `1` | pattern tiling frequency scale (0.25..8) |
| `-seed seed` | `1` | deterministic integer seed for cork granule and pore layout |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 1..4096, instead of -width and -height |
| `-wear wear` | `0.25` | pin-hole, scuff, lichen, and chamfer wear (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln gen tex corkboard

Synthesize seamless procedural corkboard, cork flooring tiles, and raw cork bark PBR textures (albedo, normal, roughness, ao, height).

```sh
kiln gen tex corkboard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for 5-map PBR PNG set (required) |
| `-repeat repeats` | `4` | tile or granule pattern repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for cork granules, pores, and wear |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `bulletin` | cork surface style (bulletin, tiles, bark) |
| `-tint tint` | `natural` | cork color tint (natural, honey, smoked, bleach, espresso) |
| `-wear wear` | `0.25` | surface aging, pinholes, and patina wear (0..1) |

## kiln gen tex corrugated

Synthesize seamless procedural galvanized corrugated metal roofing, ribbed shipping container steel, rusted scrap iron, and painted cladding PBR maps.

```sh
kiln gen tex corrugated [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color #RRGGBB` |  | optional base paint or metal tint #RRGGBB hex color override |
| `-depth depth` | `1` | corrugation profile relief depth (0.1..2) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, metallic, ao, height) |
| `-o file` |  | output primary corrugated metal PNG file (required) |
| `-out-ao file` |  | optional companion grayscale ambient occlusion PNG file |
| `-out-height file` |  | optional companion seamless grayscale heightmap PNG file |
| `-out-metallic file` |  | optional companion grayscale metallic map PNG file |
| `-out-normal file` |  | optional companion tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness map PNG file |
| `-ribs ribs` | `8` | corrugated ribs across tile width (2..64) |
| `-seams seams` | `2` | horizontal sheet overlap seams per tile (0..8) |
| `-seed seed` | `1` | deterministic integer seed for spangle, rust, and weathering |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-style style` | `galvanized` | corrugated metal style (galvanized, container, rusted, painted) |
| `-wear intensity` | `0.35` | rust, paint chipping, dents, and grime intensity (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex corrugatedrust

Synthesize seamless procedural rusted corrugated iron, flaking shanty cladding, and weathered galvanized barn tin PBR textures.

```sh
kiln gen tex corrugatedrust [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for albedo.png, normal.png, roughness.png, ao.png, and height.png (required) |
| `-repeat repeat` | `4` | corrugation tile repeat density across the sheet (1..32) |
| `-seed seed` | `1` | deterministic integer seed for corrosion, spangle, and weathering |
| `-size pixels` | `512` | square texture resolution in pixels (32..4096) |
| `-style style` | `rust` | corrugated weathered metal style (rust, shanty, barn) |
| `-tint #RRGGBB` |  | optional base metal or paint #RRGGBB hex color override |
| `-wear intensity` | `0.55` | corrosion, flaking, oxidation, and denting intensity (0..1) |

## kiln gen tex corrugatedtin

Synthesize seamless procedural corrugated tin, galvanized roofing, rust-streaked siding, and painted warehouse cladding PBR textures.

```sh
kiln gen tex corrugatedtin [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `4` | corrugation tile repeats per edge (1..16) |
| `-seed seed` | `42` | deterministic integer seed for surface variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `galvanized` | corrugated sheet metal style (galvanized, rusted, painted) |
| `-tint tint` | `zinc` | sheet metal or enamel tint (zinc, oxide, slate, olive, ochre) |
| `-wear wear` | `0.35` | oxidation, rust streaks, and paint-chipping wear intensity (0..1) |

## kiln gen tex courtmaple

Generate seamless procedural hardwood maple basketball court, multi-sport gym strip, and vintage scuffed school gym PBR texture sets.

```sh
kiln gen tex courtmaple [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required) |
| `-repeat repeat` | `3` | maple strip tile repeat factor (1..32) |
| `-seed seed` | `42` | deterministic integer seed for board tone, grain, and scuffs |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `pro` | maple court flooring style (pro, gym, vintage) |
| `-tint #RRGGBB` |  | optional wood base #RRGGBB hex color override |
| `-wear wear` | `0.25` | scuffing, varnish dulling, and traffic wear (0..1) |

## kiln gen tex crackedasphalt

Generate seamless procedural weathered highway asphalt with tar-sealed cracks, freshly patched urban street asphalt, and rain-dampened oil-sheen parking lot tarmac PBR textures.

```sh
kiln gen tex crackedasphalt [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o path` |  | output directory, file prefix, or albedo PNG path for the 5-map PBR set (required) |
| `-repeat repeat` | `4` | crack network and patch repeat count per tile (1..64) |
| `-seed seed` | `42` | deterministic integer seed for cracks, aggregate, patches, and puddles |
| `-size pixels` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `tarseal` | cracked asphalt surface style (tarseal, patched, wet) |
| `-tint tint` | `none` | optional mineral or dust tint (none, charcoal, slate, warm, cool, ochre, rust, or #RRGGBB) |
| `-wear wear` | `0.35` | crack density, pothole spalling, and aggregate raveling wear (0..1) |

## kiln gen tex crackedmud

Synthesize seamless procedural sun-baked desert playa, red clay lakebed, and alkali salt-flat cracked mud PBR textures.

```sh
kiln gen tex crackedmud [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `6` | primary polygonal mud-plate repeats per tile (2..32) |
| `-seed seed` | `42` | deterministic integer seed |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `playa` | desiccated terrain style (playa, redclay, alkali) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex albedo tint blended over the style palette |
| `-wear wear` | `0.35` | rim chipping, micro-cracking, and windblown dust wear factor (0..1; uses style default when omitted) |

## kiln gen tex crosshair

Generate anti-aliased SDF FPS/TPS HUD crosshair and tactical reticle PNGs.

```sh
kiln gen tex crosshair [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-center-dot` | `true` | include center aiming dot |
| `-color color` | `#00ff66` | reticle fill hex color (#RRGGBB) |
| `-gap gap` | `8` | center gap radius in pixels (>= 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-length length` | `18` | bar length or ring radius in pixels (> 0) |
| `-o file` |  | output transparent RGBA PNG file (required) |
| `-outline width` | `1.5` | contrast outline width in pixels (>= 0; 0 disables outline) |
| `-outline-color color` | `#000000` | contrast outline hex color (#RRGGBB) |
| `-size size` | `128` | output square size in pixels (16..1024) |
| `-style style` | `cross` | reticle style (cross, dot, circle, chevron, shotgun, sniper) |
| `-thickness thickness` | `3` | bar or stroke thickness in pixels (> 0) |

## kiln gen tex crystalvein

Synthesize seamless procedural fantasy cave crystal ore vein PBR maps (amethyst geode seam, cyan mana-quartz matrix, emerald cavern pockets).

```sh
kiln gen tex crystalvein [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for synthesized PBR PNG maps (albedo, normal, roughness, ao, height; required) |
| `-repeat repeat` | `3` | periodic vein network repeat frequency per tile (1..16) |
| `-seed seed` | `1` | deterministic integer seed for fractures, veins, and crystal facets |
| `-size pixels` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `amethyst` | crystal ore vein style (amethyst, mana, emerald) |
| `-tint #RRGGBB` |  | optional crystal #RRGGBB hex color override |
| `-wear wear` | `0.35` | cavern dust, crystal chipping, and rock erosion wear (0..1) |

## kiln gen tex damage

Synthesize transparent-background impact decals (bullet hole, scorch, crack, slash, and splatter) with zero-border alpha falloff.

```sh
kiln gen tex damage [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color #RRGGBB` |  | optional #RRGGBB primary tint override (e.g. #33cc44) |
| `-intensity multiplier` | `1` | opacity and density multiplier in (0..2\] |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output transparent RGBA PNG file (required) |
| `-radius radius` | `0.75` | normalized decal spread radius in (0.1..0.95\] |
| `-seed seed` | `1` | deterministic integer seed |
| `-size size` | `256` | square decal size in pixels (32..2048) |
| `-style style` | `bullet` | damage decal style (bullet, scorch, crack, slash, splatter) |

## kiln gen tex damagedplaster

Synthesize seamless procedural peeling stucco, cracked lime plaster over wood lath, and weathered terracotta plaster PBR textures.

```sh
kiln gen tex damagedplaster [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o path` |  | output directory or primary albedo PNG path for PBR maps (required) |
| `-repeat repeats` | `4` | pattern repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed |
| `-size resolution` | `512` | square texture resolution in pixels (16..2048) |
| `-style style` | `brick` | damaged plaster material style (brick, lath, stucco) |
| `-tint tint` | `natural` | plaster color tint (natural, ochre, terracotta, chalk, sage, slate, or #RRGGBB) |
| `-wear wear` | `0.38` | plaster spalling and peeling wear factor (0..1) |

## kiln gen tex damascus

Synthesize seamless procedural Damascus steel, mokume-gane copper-gold woodgrain metal, and Valyrian folded-steel PBR texture sets.

```sh
kiln gen tex damascus [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-etch depth` | `0.6` | acid-etch relief and micro-groove depth (0..1) |
| `-hammer intensity` | `0.25` | forged hammer dimple intensity (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-layers count` | `10` | folded billet lamination band count (2..32) |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, metallic, height, ao) |
| `-o file` |  | output primary Damascus metal PNG file (required) |
| `-out-albedo file` |  | optional companion sRGB albedo PNG file |
| `-out-ao file` |  | optional companion grayscale ambient occlusion PNG file |
| `-out-height file` |  | optional companion seamless grayscale heightmap PNG file |
| `-out-metallic file` |  | optional companion grayscale metallic map PNG file |
| `-out-normal file` |  | optional companion tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness map PNG file |
| `-seed seed` | `1` | deterministic integer seed for swirl and hammer variation |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-style style` | `steel` | folded-metal style (steel, mokume, valyrian) |
| `-warp strength` | `0.75` | domain-warp swirl turbulence strength (0..2) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex decal

Synthesize alpha-transparent procedural game decals (scorch marks, bullet holes, splatters, puddles, and cracked glass).

```sh
kiln gen tex decal [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color #RRGGBB` |  | optional #RRGGBB hex color override (defaults per decal type) |
| `-detail int` | `14` | count of radiating rays, crack arms, or satellite droplets (3..64) |
| `-height height` | `512` | output decal height in pixels (32..4096) |
| `-intensity intensity` | `0.9` | peak decal opacity intensity (0.1..1) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output alpha-transparent decal PNG file (required) |
| `-radius radius` | `0.72` | normalized outer decal radius (0.15..0.92) |
| `-seed seed` | `1` | deterministic RNG seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 32..4096, instead of -width and -height |
| `-type type` | `scorch` | game decal type (scorch, bullet-hole, splatter, puddle, glass-crack) |
| `-width width` | `512` | output decal width in pixels (32..4096) |

## kiln gen tex denim

Synthesize seamless procedural denim twill, duck canvas, ripstop cloth, herringbone tweed, and burlap PBR maps.

```sh
kiln gen tex denim [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output mode (albedo, height, roughness, mask) |
| `-o file` |  | output primary woven textile PNG file (required) |
| `-out-height file` |  | optional extra grayscale weave heightmap PNG file |
| `-out-mask file` |  | optional extra grayscale warp/weft or yarn/gap mask PNG file |
| `-out-roughness file` |  | optional extra grayscale roughness map PNG file |
| `-scale frequency` | `32` | thread repeat frequency across the tile (4..256) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 1..4096, instead of -width and -height |
| `-style style` | `denim` | woven textile style (denim, canvas, ripstop, tweed, burlap) |
| `-warp-color #RRGGBB` |  | warp yarn #RRGGBB hex color (defaults per style) |
| `-wear intensity` | `0.2` | stonewash fading and fuzz distress intensity (0..1) |
| `-weft-color #RRGGBB` |  | weft yarn #RRGGBB hex color (defaults per style) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln gen tex denimfabric

Synthesize seamless procedural raw selvedge indigo twill denim, stonewashed faded denim, and heavy workwear duck-canvas PBR textures.

```sh
kiln gen tex denimfabric [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o string` |  | output PNG path, prefix, or directory for seamless PBR maps (albedo, normal, roughness, ao, height) (required) |
| `-repeat repeat` | `4` | periodic weave repeat count per tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed for yarn slubs, fading, and surface variation |
| `-size size` | `512` | square texture size in pixels (32..2048) |
| `-style style` | `raw` | denim fabric style (raw, stonewash, workwear) |
| `-tint tint` | `natural` | fabric dye tint (natural, warm, cool, aged) |
| `-wear wear` | `0.22` | fading, whiskering, abrasion, and lint wear intensity (0..1; uses style default when omitted) |

## kiln gen tex denimtwill

Synthesize seamless procedural denim twill fabric PBR textures (raw indigo, stone-washed, and heavy charcoal workwear).

```sh
kiln gen tex denimtwill [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required) |
| `-repeat repeat` | `4` | twill weave pattern repeat count per tile (1..64) |
| `-seed seed` | `42` | deterministic integer seed for slub, fiber, and distress variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `indigo` | denim twill fabric style (indigo, stonewash, charcoal) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color override for warp yarn dyeing |
| `-wear wear` | `0.25` | fading, whiskering, and abrasion wear intensity (0..1) |

## kiln gen tex diamond

Synthesize seamless procedural industrial diamond-plate steel tread, checker-plate flooring, rusted deck, painted safety tread, and rubber mat PBR textures.

```sh
kiln gen tex diamond [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cells count` | `8` | periodic tread cell repeat count per tile (1..64) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o path` |  | output directory, file prefix, or albedo PNG path for synthesized PBR maps (required) |
| `-preset preset` | `aluminum` | diamond-plate material preset (aluminum, steel, rusted, painted, rubber, fivebar) |
| `-relief relief` | `1` | normal map bump depth and height relief (0..2) |
| `-seed seed` | `42` | deterministic integer seed for scratches, grain, and weathering |
| `-size pixels` | `512` | square texture resolution pixels (16..4096) |
| `-wear contrast` | `0.35` | crest polish, paint-chip, grime, and rust contrast (0..1) |

## kiln gen tex dirt

Synthesize seamless procedural forest loam, cracked clay, plowed farmland, dusty trail, and red clay PBR maps.

```sh
kiln gen tex dirt [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 #RRGGBB` | `#6d4e35` | primary topsoil #RRGGBB hex color |
| `-color2 #RRGGBB` | `#3b281a` | secondary dark soil or crevice #RRGGBB hex color |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output mode (albedo, height, roughness, mask) |
| `-o file` |  | output primary dirt PNG file (required) |
| `-out-height file` |  | optional extra grayscale heightmap PNG file |
| `-out-mask file` |  | optional extra grayscale clod/plate/pebble mask PNG file |
| `-out-roughness file` |  | optional extra grayscale roughness map PNG file |
| `-pebbles density` | `0.25` | embedded small pebble density (0..1) |
| `-scale frequency` | `8` | primary soil, crack, or furrow frequency (1..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 1..4096, instead of -width and -height |
| `-style style` | `loam` | dirt terrain style (loam, cracked, plowed, trail, redclay) |
| `-wet wetness` |  | soil moisture and mud wetness (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln gen tex dots

Synthesize seamless procedural dot, perforation, raised grip stud, concentric ring, and scatter textures.

```sh
kiln gen tex dots [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bg #RRGGBB` | `#1E293B` | background #RRGGBB or #RRGGBBAA hex color (ignored with -transparent) |
| `-cols columns` | `12` | dot grid columns across the tile (2..128) |
| `-dot-color #RRGGBB` | `#F8FAFC` | dot foreground #RRGGBB or #RRGGBBAA hex color |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output a grayscale height/bump map (raised dots bright, background dark) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output texture PNG file (required) |
| `-pattern pattern` | `hex-dots` | dot pattern (hex-dots, grid-dots, rings, studs, scatter) |
| `-radius radius` | `0.32` | dot radius as a fraction of cell pitch (0.05..0.48) |
| `-rows rows` | `12` | dot grid rows across the tile (2..128; odd counts round up to even for hex-stagger) |
| `-seed seed` | `1` | deterministic RNG seed for scatter positions and subtle dot-size variation |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-softness softness` | `0.04` | anti-alias edge softness fraction (0..0.5) |
| `-transparent` |  | render on a transparent alpha background for UI and decal overlays |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex dryearth

Synthesize seamless procedural sun-parched arid steppe dirt, packed hiking trail earth, and pebbled desert hardpan PBR texture sets.

```sh
kiln gen tex dryearth [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for 5-map PBR PNG set (required) |
| `-repeat repeat` | `4` | periodic pattern repeat multiplier per tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed for terrain micro-detail and stone scatter |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `steppe` | dry earth terrain style (steppe, trail, hardpan) |
| `-tint #RRGGBB` |  | optional base soil #RRGGBB hex tint override |
| `-wear intensity` | `0.45` | fracture, erosion, and weathering intensity (0..1) |

## kiln gen tex fabric

Synthesize seamless procedural woven cloth, denim twill, tartan plaid, quilted gambeson, and chainmail PBR textures.

```sh
kiln gen tex fabric [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map instead of color albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output fabric texture PNG file (required) |
| `-preset preset` | `linen` | color palette preset (linen, denim, burlap, crimson-tartan, gambeson, steel-mail) |
| `-roughness strength` | `0.15` | fiber micro-variation and fuzz noise strength (0..1) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-threads count` | `32` | seamless thread or cell repeat count across the tile (4..256) |
| `-warp #RRGGBB` |  | optional warp #RRGGBB hex color override |
| `-weave weave` | `plain` | fabric weave pattern (plain, twill, tartan, quilted, chainmail) |
| `-weft #RRGGBB` |  | optional weft #RRGGBB hex color override |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex fabricvelvet

Synthesize seamless procedural royal crimson velvet, gold-on-burgundy Baroque damask brocade, and gothic crushed indigo velvet PBR textures.

```sh
kiln gen tex fabricvelvet [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for PBR PNG maps (albedo, normal, roughness, ao, height; required) |
| `-repeat repeat` | `3` | pattern tiling repeat count per tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed for pile, mottling, and crease variation |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `royal` | velvet fabric style (royal, damask, crushed) |
| `-tint override` |  | optional hex color override (e.g. #8B1A2B or 1A6B3C) |
| `-wear wear` | `0.15` | fabric rubbing, fray, and aging wear intensity (0..1) |

## kiln gen tex feather

Synthesize seamless procedural overlapping hawk, peacock, swan, raven, and parrot plumage PBR textures.

```sh
kiln gen tex feather [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-barb-density density` | `0.65` | angled barb striation density (0..1) |
| `-cols cols` | `4` | overlapping feather cols across the tile (2..32) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-iridescence strength` | `0.5` | structural iridescence and sheen strength (0..1) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, height, ao) |
| `-o file` |  | primary output feather PNG file (required) |
| `-out-ao file` |  | optional companion seamless grayscale ambient occlusion PNG file |
| `-out-height file` |  | optional companion seamless grayscale heightmap PNG file |
| `-out-normal file` |  | optional companion seamless tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion seamless grayscale roughness PNG file |
| `-overlap overlap` | `0.55` | imbricated feather overlap factor (0..1) |
| `-preset preset` | `hawk` | plumage species preset (hawk, peacock, swan, raven, parrot) |
| `-rows rows` | `6` | overlapping feather rows across the tile (2..32) |
| `-seed seed` | `1` | deterministic integer seed for feather jitter, barring, and barb variation |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex felt

Synthesize seamless procedural billiard baize, architectural acoustic wool, nomadic yurt wool, craft needle-felt, and vintage fur-felt PBR textures.

```sh
kiln gen tex felt [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-fiber-density density` | `0.65` | entangled wool fiber density (0..1) |
| `-fuzz fuzz` | `0.55` | surface micro-nap and velvety fuzz (0..1) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, height, ao) |
| `-o file` |  | output felt PNG file (required) |
| `-out-ao file` |  | optional companion seamless grayscale ambient occlusion PNG file |
| `-out-height file` |  | optional companion seamless grayscale height/displacement PNG file |
| `-out-normal file` |  | optional companion seamless tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion seamless grayscale roughness PNG file |
| `-pilling pilling` | `0.25` | raised wool nub and fiber clump pilling (0..1) |
| `-preset preset` | `baize` | felt material preset (baize, acoustic, yurt, craft, hat) |
| `-scale scale` | `1` | fiber and mottling tiling scale (0.25..8) |
| `-seed seed` | `1` | deterministic integer seed for fiber layout and wear variation |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 1..4096, instead of -width and -height |
| `-wear wear` | `0.3` | chalk, ball-track, brushed sheen, or mottling wear (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln gen tex fire

Synthesize procedural flame tongue, fireball, plasma thruster, and cel-shaded wisp VFX sprites.

```sh
kiln gen tex fire [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha` | `true` | write density to alpha channel (false outputs additive RGB on opaque black) |
| `-height height` | `256` | output sprite height in pixels (32..4096) |
| `-intensity multiplier` | `1` | brightness and core temperature multiplier (0.2..3) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output fire VFX sprite PNG file (required) |
| `-palette palette` | `fire` | temperature color palette (fire, plasma, fel, soul) |
| `-phase phase` |  | periodic rising turbulence phase in \[0, 1) for seamless looping flipbooks |
| `-seed seed` | `1` | deterministic RNG seed for turbulence synthesis |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 32..4096, instead of -width and -height |
| `-style style` | `flame` | fire VFX sprite style (flame, fireball, thruster, wisp) |
| `-turbulence distortion` | `0.6` | turbulent upward fBm curl distortion (0..2) |
| `-width width` | `256` | output sprite width in pixels (32..4096) |

## kiln gen tex fleece

Synthesize seamless procedural sherpa fleece, brushed wool felt, and polar microfleece PBR texture sets.

```sh
kiln gen tex fleece [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o path` |  | output directory, file prefix, or PNG path for synthesized PBR maps (required) |
| `-repeat repeats` | `4` | periodic pattern repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for tufts, fibers, and pilling |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `sherpa` | fleece and wool fabric style (sherpa, felt, polar) |
| `-tint tint` | `natural` | wool dye tint (natural, cream, oatmeal, charcoal, forest, navy, burgundy, camel, or #RRGGBB hex) |
| `-wear intensity` | `0.25` | surface matting, pilling, and wear intensity (0..1) |

## kiln gen tex flipbook

Synthesize procedural VFX particle flipbook sprite sheets with clean cell-border falloff and grid metadata.

```sh
kiln gen tex flipbook [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cell-size pixels` | `64` | per-frame square pixels (16..512) |
| `-color #RRGGBB` |  | optional #RRGGBB primary tint override |
| `-cols columns` | `4` | flipbook grid columns (1..16) |
| `-effect preset` | `explosion` | VFX particle preset (explosion, smoke, spark, shockwave, portal or flame) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output flipbook PNG sprite-sheet file (required) |
| `-rows rows` | `4` | flipbook grid rows (1..16) |
| `-seed seed` | `1` | deterministic integer seed |

## kiln gen tex flow

Generate 2D-seamless game flow-map and curl-noise vector-field textures.

```sh
kiln gen tex flow [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle degrees` |  | flow direction degrees (river heading or radial rotation) |
| `-blue-speed` | `true` | encode flow speed in blue channel (false writes neutral 128) |
| `-center-x center` | `0.5` | normalized horizontal center for vortex/radial modes (0..1) |
| `-center-y center` | `0.5` | normalized vertical center for vortex/radial modes (0..1) |
| `-directx` |  | invert the green Y velocity for the DirectX UV convention (V down) instead of OpenGL's (V up) |
| `-height pixels` | `512` | output height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `curl` | flow field mode (curl, river, vortex, radial, waterfall, waves) |
| `-o file` |  | output flow-map PNG file (required) |
| `-octaves octaves` | `3` | periodic curl fBM octaves (1..8) |
| `-scale scale` | `4` | integer periodic curl frequency scale (1..64) |
| `-seed seed` | `1` | deterministic RNG seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-spiral spiral` |  | inward/outward vortex spiral factor (-1..1) |
| `-strength multiplier` | `1` | velocity field magnitude multiplier (non-zero, -16..16; negative reverses the flow) |
| `-turbulence amount` | `0.35` | curl eddy perturbation amount (0..8) |
| `-width pixels` | `512` | output width in pixels (16..4096) |

## kiln gen tex foam

Synthesize seamless procedural acoustic wedge foam, ocean seafoam, styrofoam beads, open-cell sponge, and tactical EVA foam PBR textures.

```sh
kiln gen tex foam [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cell-density density` | `1` | bubble, bead, or pore density multiplier (0.25..4) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, height, ao) |
| `-o file` |  | primary output foam PNG file (required) |
| `-out-ao file` |  | optional companion seamless grayscale ambient occlusion PNG file |
| `-out-height file` |  | optional companion seamless grayscale heightmap PNG file |
| `-out-normal file` |  | optional companion seamless tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion seamless grayscale roughness PNG file |
| `-pore-depth depth` | `0.5` | pore, seam, or tread relief depth (0..1) |
| `-preset preset` | `acoustic` | foam material preset (acoustic, seafoam, styrofoam, sponge, eva) |
| `-ridge-count count` | `4` | acoustic wedge or EVA diamond tread count (1..16) |
| `-scale scale` | `1` | pattern tiling scale multiplier (0.25..8) |
| `-seed seed` | `1` | deterministic integer seed for cellular and noise variation |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 1..4096, instead of -width and -height |
| `-wear wear` | `0.15` | surface scuffing, compression, and aging wear (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln gen tex foammat

Synthesize seamless procedural interlocking EVA gym puzzle foam mat, martial-arts dojo vinyl tatami, and padded wrestling mat PBR textures.

```sh
kiln gen tex foammat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for albedo.png, normal.png, roughness.png, ao.png, and height.png (required) |
| `-repeat repeat` | `3` | pattern repeat count across the tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed for surface variation and wear |
| `-size pixels` | `512` | square texture resolution in pixels (32..4096) |
| `-style style` | `puzzle` | mat surface style (puzzle, dojo, wrestling) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color override for primary mat tint |
| `-wear wear` | `0.25` | surface scuffs, traffic polish, and chalk wear intensity (0..1) |

## kiln gen tex foliagecard

Synthesize procedural game foliage cards (branch, fern, grass, pine, vine) with albedo, alpha dilation, mask, normal, and translucency maps, or seasonal RGBA cutout cards (branch, fern, grass tuft, palm, ivy).

```sh
kiln gen tex foliagecard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 color` | `#2d5a27` | base leaf hex RGB color (e.g. #2d5a27) |
| `-color2 color` | `#72a83c` | tip leaf hex RGB color (e.g. #72a83c) |
| `-density density` | `1` | leaf/blade count density multiplier (0.2..2) |
| `-dilate pixels` | `4` | RGB edge dilation pixels into transparent areas for mipmap fringe prevention (0..16) |
| `-height height` | `512` | output foliage card height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-kind kind` | `branch` | foliage card kind (branch, fern, grass, pine, vine) |
| `-mode mode` | `albedo` | primary output channel mode (albedo, mask, normal, translucency) |
| `-o file` |  | primary output foliage card PNG file (required) |
| `-out-mask file` |  | optional companion opacity mask PNG file |
| `-out-normal file` |  | optional companion tangent-space normal map PNG file |
| `-out-translucency file` |  | optional companion translucency mask PNG file |
| `-season palette` |  | draw a single RGBA alpha-cutout card in this seasonal colour palette (summer, spring, autumn, winter, alien) instead, of -kind branch, fern, grass-tuft, palm, ivy (branch when unset), with -density as its number of leaves, blades or leaflet pairs (4..128, 18 when unset) and -mode albedo or mask; it takes -width (64..4096), -height and -seed, and none of the card maps' own flags |
| `-seed seed` | `1` | deterministic RNG seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-stem-color color` | `#5a4228` | woody stem hex RGB color (e.g. #5a4228) |
| `-width width` | `512` | output foliage card width in pixels (16..4096) |

## kiln gen tex forestfloor

Synthesize seamless procedural woodland fallen autumn leaf litter, conifer pine-needle duff, and damp root-laced forest humus PBR texture sets.

```sh
kiln gen tex forestfloor [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory, prefix, or .png path for seamless 5-map PBR PNGs (albedo, normal, roughness, ao, height) (required) |
| `-repeat repeat` | `4` | base pattern tiling repeat density (1..32) |
| `-seed seed` | `42` | deterministic integer seed for organic scatter and noise |
| `-size size` | `512` | square texture size in pixels (32..4096) |
| `-style style` | `autumn` | woodland terrain style (autumn, needles, humus) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex albedo color tint |
| `-wear intensity` | `0.35` | decay, moisture, and weathering intensity (0..1) |

## kiln gen tex fur

Synthesize seamless tileable procedural animal fur strands, wolf/bear pelts, tiger stripes, leopard rosettes, and curly sheep wool PBR/height textures.

```sh
kiln gen tex fur [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-density density` | `0.75` | fur strand thickness and layering density (0.1..1) |
| `-height height` | `512` | output texture height in pixels (32..4096) |
| `-heightmap` |  | output grayscale fur-strand height/bump map (overlapping hair tips bright, undercoat dark) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `pelt` | fur or wool synthesis mode (pelt, tiger, leopard, wool) |
| `-o file` |  | output fur texture PNG file (required) |
| `-preset preset` | `timber-wolf` | coat color palette preset (timber-wolf, grizzly-brown, arctic-white, bengal-orange, savanna-gold, cream-wool) |
| `-scale frequency` | `8` | integer periodic clump/pattern frequency for seamless tiling (2..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 32..4096, instead of -width and -height |
| `-wave waviness` | `0.35` | natural strand curl and waviness (0..1) |
| `-width width` | `512` | output texture width in pixels (32..4096) |

## kiln gen tex gem

Synthesize seamless tileable procedural faceted crystal gem, geode quartz cluster, iridescent opal, and glowing mana crystal PBR/height textures.

```sh
kiln gen tex gem [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-edge-glow accent` | `0.35` | bright crystal ridge and bevel edge accent (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map instead of albedo RGB |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `faceted` | crystal synthesis mode (faceted, geode, opal, mana) |
| `-o file` |  | output crystal gem texture PNG file (required) |
| `-preset preset` | `amethyst` | gemstone palette preset (amethyst, ruby, emerald, sapphire, citrine, obsidian-prism) |
| `-scale frequency` | `8` | integer periodic crystal facet frequency for seamless tiling (2..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-sparkle intensity` | `0.4` | specular facet highlight glint intensity (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex glacier

Synthesize seamless procedural glacial blue ice, crevasse, and frozen lake PBR textures.

```sh
kiln gen tex glacier [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `4` | structural fracture and ridge repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for fracture and frost variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `blueice` | glacial ice style (blueice, crevasse, frozenlake) |
| `-tint tint` | `glacial` | ice color tint (glacial, arctic, cobalt, turquoise, midnight, or #RRGGBB) |
| `-wear wear` | `0.35` | frost dust, snowpack drift, and scuff wear intensity (0..1) |

## kiln gen tex glass

Synthesize seamless tileable raindrop-streaked window glass, frosted privacy glass, fluted reeded glass, and shattered tempered glass PBR/normal/height textures.

```sh
kiln gen tex glass [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-density density` | `0.6` | droplet, frost, or crack density (0.1..1) |
| `-height height` | `512` | output texture height in pixels (32..4096) |
| `-heightmap` |  | output grayscale height/roughness map instead of tinted glass albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `raindrops` | glass synthesis mode (raindrops, frosted, fluted, shattered) |
| `-normal-map` |  | output tangent-space RGB refraction normal map instead of tinted glass albedo |
| `-o file` |  | output glass texture PNG file (required) |
| `-phase phase` |  | periodic downward rain-scroll phase in \[0, 1) where 0 and 1 match identically |
| `-scale frequency` | `12` | integer periodic droplet, flute, or cell frequency (2..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 32..4096, instead of -width and -height |
| `-tint #RRGGBB` | `#BAE6FD` | glass #RRGGBB hex tint color |
| `-width width` | `512` | output texture width in pixels (32..4096) |

## kiln gen tex gold

Synthesize seamless procedural hammered gold, ornate filigree, coin hoard, and Damascus forged steel PBR and heightmap textures.

```sh
kiln gen tex gold [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `512` | output texture height in pixels (32..4096) |
| `-heightmap` |  | output grayscale relief heightmap instead of RGB albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `hammered` | precious-metal synthesis mode (hammered, filigree, coins, damascus) |
| `-o file` |  | output gold texture PNG file (required) |
| `-preset preset` | `royal-gold` | metal alloy color preset (royal-gold, antique-bronze, rose-gold, sterling-silver, damascus-steel, eldorado-jade) |
| `-scale scale` | `8` | integer periodic motif scale across the texture (2..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 32..4096, instead of -width and -height |
| `-tarnish amount` | `0.2` | antique oxidation and recess tarnish amount (0..1) |
| `-width width` | `512` | output texture width in pixels (32..4096) |

## kiln gen tex goldleaf

Synthesize seamless procedural gold-leaf gilding PBR textures (baroque, hammered, antique).

```sh
kiln gen tex goldleaf [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png; required) |
| `-repeat repeats` | `3` | tileable pattern repeats across each axis (1..32) |
| `-seed seed` | `42` | deterministic integer seed for leaf variation, hammer dimples, and craquelure |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `baroque` | gold-leaf gilding style (baroque, hammered, antique) |
| `-tint #RRGGBB` |  | optional hex #RRGGBB color tint override for the gold foil |
| `-wear intensity` | `0.3` | rubbing, tarnish, and bole exposure intensity (0..1) |

## kiln gen tex gradient

Generate procedural gradient and multi-stop color ramp textures modeled after Blender's Gradient Texture node.

```sh
kiln gen tex gradient [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-from-fac` |  | write gradient factor into the alpha channel for transparent particle masks |
| `-angle degrees` |  | rotation degrees around gradient center |
| `-center-x x` | `0.5` | normalized center x coordinate (0..1) |
| `-center-y y` | `0.5` | normalized center y coordinate (0..1) |
| `-dither` |  | apply ordered 4x4 Bayer dithering to reduce 8-bit banding |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-invert` |  | invert gradient factor (1 - fac) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output gradient PNG file (required) |
| `-repeat mode` | `clamp` | coordinate wrap mode (clamp, repeat, pingpong) |
| `-scale scale` | `1` | gradient coordinate scale (0.001..1000) |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 1..4096, instead of -width and -height |
| `-stops stops` | `#000000,#ffffff` | comma-separated #RRGGBB, #RRGGBBAA, or pos:#RRGGBB color ramp stops |
| `-type type` | `linear` | gradient type (linear, quadratic, easing, diagonal, spherical, quadratic-sphere, radial, diamond) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln gen tex graffitiwall

Synthesize seamless procedural urban graffiti concrete wall, street-art alley brick wall, and tagged glossy subway tile PBR texture sets.

```sh
kiln gen tex graffitiwall [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png; required) |
| `-repeat repeat` | `2` | integer tile repeat count for panels, bricks, or tiles (1..16) |
| `-seed seed` | `1` | deterministic integer seed for tags, drips, and surface distress |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `concrete` | graffiti wall style (concrete, brick, subway) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color override for graffiti accent palette |
| `-wear intensity` | `0.35` | weathering, flaking paint, grime streaks, and crack intensity (0..1) |

## kiln gen tex granite

Synthesize seamless procedural polished countertop, bush-hammered monument, and split-face ashlar granite PBR textures.

```sh
kiln gen tex granite [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o path` |  | output directory or primary albedo PNG path for PBR maps (required) |
| `-repeat repeats` | `4` | tileable pattern repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed |
| `-size resolution` | `512` | square texture resolution in pixels (16..2048) |
| `-style style` | `polished` | granite surface style (polished, hammered, ashlar) |
| `-tint tint` | `gray` | mineral palette tint (gray, rose, charcoal, ivory, emerald) |
| `-wear wear` | `0.25` | surface micro-pitting, grime, and edge chipping wear factor (0..1) |

## kiln gen tex granitepolish

Synthesize seamless procedural polished grey granite, rose-pink Balmoral granite, and iridescent blue-flash labradorite PBR texture sets.

```sh
kiln gen tex granitepolish [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for polished granite PBR PNG maps (required) |
| `-repeat repeat` | `3` | crystal pattern tile repeat frequency (1..32) |
| `-seed seed` | `42` | deterministic integer seed for crystal grain and mineralization |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `grey` | polished granite style (grey, rose, labradorite) |
| `-tint #RRGGBB` |  | optional base stone #RRGGBB hex color override |
| `-wear intensity` | `0.15` | surface polish wear, micro-scratches, and pitting intensity (0..1) |

## kiln gen tex grass

Synthesize seamless tileable procedural meadow grass blades, forest moss, autumn fallen leaves, and mowed turf lawn PBR/height textures.

```sh
kiln gen tex grass [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-density density` | `0.75` | blade, leaf, or clump coverage density (0.1..1) |
| `-flowers density` |  | scattered wildflower or clover accent density (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map (bright raised tips/leaves/tufts, dark soil gaps) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `meadow` | ground foliage synthesis mode (meadow, moss, autumn, turf) |
| `-o file` |  | output grass texture PNG file (required) |
| `-preset preset` | `spring` | foliage color palette preset (spring, dry-savanna, forest-deep, autumn-gold, alien-teal) |
| `-scale frequency` | `8` | base integer periodic frequency for seamless tiling (2..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex gravel

Synthesize seamless procedural crushed gravel, river pebble, railway ballast, volcanic scree, and beach shingle PBR maps.

```sh
kiln gen tex gravel [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 #RRGGBB` |  | primary stone #RRGGBB hex color (defaults to style palette) |
| `-color2 #RRGGBB` |  | secondary stone #RRGGBB hex color (defaults to style palette) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output mode (albedo, height, roughness, mask) |
| `-o file` |  | output primary gravel PNG file (required) |
| `-out-height file` |  | optional extra grayscale heightmap PNG file |
| `-out-mask file` |  | optional extra grayscale stone-vs-soil mask PNG file |
| `-out-roughness file` |  | optional extra grayscale roughness map PNG file |
| `-scale density` | `12` | primary stone grid density across tile (2..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 1..4096, instead of -width and -height |
| `-soil-color #RRGGBB` |  | substrate soil or sand #RRGGBB hex color (defaults to style palette) |
| `-style style` | `crushed` | gravel surface style (crushed, river, ballast, scree, shingle) |
| `-wet wetness` |  | surface wetness darkening albedo and lowering roughness (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln gen tex gravelroad

Synthesize seamless procedural crushed-limestone gravel driveway, river-pea shingle path, and railway track ballast PBR texture sets.

```sh
kiln gen tex gravelroad [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for 5-map PBR PNG set (required) |
| `-repeat repeats` | `8` | periodic primary stone cell repeats per tile (2..64) |
| `-seed seed` | `42` | deterministic integer seed for stone layout and mineral variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `driveway` | gravel aggregate style (driveway, pea, ballast) |
| `-tint #RRGGBB` |  | optional stone aggregate #RRGGBB hex tint override |
| `-wear wear` | `0.35` | tire-track dust, pebble polish, or rail-rust wear intensity (0..1) |

## kiln gen tex grid

Synthesize anti-aliased procedural sci-fi tech-grid, blueprint, polar radar, isometric, and HUD reticle textures.

```sh
kiln gen tex grid [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bg #RRGGBB` |  | background #RRGGBB or #RRGGBBAA hex color (defaults to mode palette, or transparent with -transparent) |
| `-cells count` | `8` | major cell or polar ring count (1..128) |
| `-glow radius` |  | soft outer glow halo radius in pixels around major lines (0..16) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-line-width pixels` | `2` | major line thickness in pixels (0.25..64) |
| `-major #RRGGBB` |  | major line #RRGGBB or #RRGGBBAA hex color (defaults to mode palette) |
| `-minor #RRGGBB` |  | minor line #RRGGBB or #RRGGBBAA hex color (defaults to mode palette) |
| `-minor-width pixels` | `1` | minor line thickness in pixels (0..32; 0 hides minor lines) |
| `-mode mode` | `cartesian` | pattern mode (cartesian, blueprint, polar, isometric, reticle) |
| `-o file` |  | output grid texture PNG file (required) |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-subdiv multiplier` | `4` | minor subdivisions per major cell or polar spoke multiplier (1..32) |
| `-transparent` |  | render on a transparent alpha background for HUD and decal overlays |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex grime

Synthesize procedural dirt, vertical drip streaks, ground splash, splatter, and soot grime masks or composite them onto an albedo texture.

```sh
kiln gen tex grime [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-amount amount` | `0.5` | grime coverage and intensity amount (0..1) |
| `-color #RRGGBB` | `#3a3228` | grime tint #RRGGBB hex color when compositing onto -in |
| `-height height` | `256` | output mask height in pixels when -in is not given (1..4096) |
| `-in file` |  | optional base albedo PNG or JPEG file to composite grime onto |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mask-only` |  | output grayscale grime mask even when -in is provided |
| `-o file` |  | output grime mask or composited PNG file (required) |
| `-scale scale` | `6` | procedural pattern frequency scale (>0) |
| `-seed seed` | `1` | deterministic noise seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 1..4096, instead of -width and -height |
| `-streak-length factor` | `0.7` | vertical drip elongation factor for streaks style (0..1) |
| `-style style` | `streaks` | grime weathering style (streaks, ground, splatter or soot) |
| `-width width` | `256` | output mask width in pixels when -in is not given (1..4096) |

## kiln gen tex haircard

Render clumped, kinked hair strands into a tiled hair-card atlas with alpha, depth, root-to-tip, strand ID and flow maps.

```sh
kiln gen tex haircard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clump 0..1` | `0.6` | how far strand tips pull onto their clump centre, 0..1 |
| `-clumps N` | `3` | clumps N per tile (1..16) |
| `-dilate pixels` | `4` | albedo RGB bleed into transparent pixels against mipmap fringes (0..16) |
| `-height height` | `1024` | atlas height in pixels (16..4096) |
| `-jitter 0..1` | `0.12` | per-strand brightness variation, 0..1 |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-kink 0..1` | `0.08` | wave amplitude as a share of the tile width, 0..1 |
| `-kink-freq N` | `2` | waves N along a strand (0..16) |
| `-length-var 0..1` | `0.35` | random strand shortening, 0..1 of the full length |
| `-o file` |  | output RGBA albedo PNG file (required) |
| `-out-alpha file` |  | optional greyscale coverage PNG file |
| `-out-depth file` |  | optional depth PNG file, white for the nearest strand |
| `-out-flow file` |  | optional strand-direction flow PNG file (RG = 0.5 + 0.5 \* image-space direction) |
| `-out-id file` |  | optional per-strand random grey ID PNG file |
| `-out-root-tip file` |  | optional PNG file black at strand roots and white at tips |
| `-root-color #rrggbb` | `#2b1a10` | strand root sRGB #rrggbb |
| `-roughness 0..1` | `0.3` | per-strand frizz, 0..1 |
| `-seed seed` | `1` | deterministic RNG seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-strands N` | `96` | strands N per tile (1..2048) |
| `-taper 0..1` | `0.25` | tip width as a share of the root width, 0..1 |
| `-thickness pixels` | `1.6` | root strand width in pixels (0.3..16) |
| `-tiles N` | `4` | equal-width strand tiles N side by side (1..16); pass the same N to haircard -atlas-tiles |
| `-tip-color #rrggbb` | `#7a5236` | strand tip sRGB #rrggbb |
| `-width width` | `1024` | atlas width in pixels (16..4096) |

## kiln gen tex herringbone

Synthesize seamless procedural herringbone parquet, paving brick, glazed ceramic tile, and tweed fabric PBR texture sets.

```sh
kiln gen tex herringbone [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory (writes albedo/normal/roughness/ao/height PNGs) or .png file prefix (required) |
| `-repeat repeats` | `4` | herringbone pattern repeats across the tile (1..32) |
| `-seed seed` | `1` | deterministic integer seed for per-piece variation and surface wear |
| `-size pixels` | `512` | square texture resolution in pixels (32..4096) |
| `-style style` | `parquet` | herringbone material style (parquet, brick, tile, tweed) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color tint applied to the base material palette |
| `-wear intensity` | `0.25` | surface wear, grime, chipping, or abrasion intensity (0..1; uses style default when omitted) |

## kiln gen tex hexgrid

Synthesize seamless tileable hexagonal energy-shield, beveled armor, honeycomb, heightmap, and grid-mask textures.

```sh
kiln gen tex hexgrid [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bevel width` | `0.15` | edge bevel or glow falloff width in \[0, 0.5\] |
| `-cell-color #RRGGBB` |  | optional #RRGGBB hex cell interior color override |
| `-cols columns` | `8` | horizontal hex columns (2..64; odd values round up to even for seamless tiling) |
| `-height height` | `256` | output texture height in pixels (32..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-line-color #RRGGBB` |  | optional #RRGGBB hex border or groove color override |
| `-line-width width` | `0.12` | normalized hex groove or border width in (0, 0.5) |
| `-o file` |  | output hex-grid texture PNG file (required) |
| `-rows rows` | `8` | vertical hex rows (2..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 32..4096, instead of -width and -height |
| `-style style` | `shield` | hex-grid visual style (shield, armor, honeycomb, height, mask) |
| `-variation variation` | `0.25` | per-cell deterministic brightness and color variation in \[0, 1\] |
| `-width width` | `256` | output texture width in pixels (32..4096) |

## kiln gen tex hexmesh

Synthesize seamless procedural hexagonal expanded-metal grating, honeycomb grille, and sci-fi armor mesh PBR textures.

```sh
kiln gen tex hexmesh [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for PBR PNG maps (albedo, normal, roughness, ao, height) (required) |
| `-repeat repeats` | `4` | hexagonal cell repeats across tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for grain, wear, and cell variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `grating` | hexagonal mesh style (grating, honeycomb, scifi) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color tint override |
| `-wear intensity` | `0.35` | surface wear, scratches, and edge abrasion intensity (0..1) |

## kiln gen tex hexpaver

Synthesize seamless procedural hexagonal concrete sidewalk pavers, Mediterranean terracotta hex tiles, and mossy weathered park path hex stones PBR textures.

```sh
kiln gen tex hexpaver [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o path` |  | output directory or primary albedo PNG path for PBR maps (required) |
| `-repeat repeat` | `4` | periodic hex grid repeat count per tile (2..16) |
| `-seed seed` | `42` | deterministic integer seed |
| `-size resolution` | `512` | square texture resolution in pixels (16..2048) |
| `-style style` | `concrete` | hexagonal paver style (concrete, terracotta, mossy) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex paver albedo tint |
| `-wear wear` | `0.35` | surface wear, edge chipping, and weathering wear factor (0..1) |

## kiln gen tex hologram

Synthesize procedural sci-fi hologram scanline, hex energy shield, HUD radar, matrix data-stream, and wiregrid textures.

```sh
kiln gen tex hologram [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-accent-color #RRGGBB` | `#FF3DF0` | secondary highlight and glitch #RRGGBB hex RGB color |
| `-color #RRGGBB` | `#00E5FF` | primary hologram #RRGGBB hex RGB color |
| `-density density` | `1` | line, cell, or column density multiplier (0.2..2.5) |
| `-glitch intensity` | `0.2` | horizontal scanline tear and chromatic aberration intensity (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `rgba` | primary output mode (rgba, emissive, alpha) |
| `-o file` |  | primary output hologram texture PNG file (required) |
| `-out-alpha file` |  | optional auxiliary grayscale opacity/energy mask PNG file |
| `-out-emissive file` |  | optional auxiliary opaque bloom-ready emissive PNG file |
| `-phase phase` |  | animation scroll and pulse phase (0..1) |
| `-seed seed` | `1` | deterministic integer seed for glitch bands, glyphs, and impact ripples |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-style style` | `scanline` | hologram style (scanline, shield, hud, matrix, wiregrid) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex hologrid

Synthesize seamless procedural sci-fi tactical holographic floor grid, cyberpunk neon circuit deck, and alien hexagonal energy-field matrix PBR textures.

```sh
kiln gen tex hologrid [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for synthesized PBR PNG maps (required) |
| `-repeat repeat` | `4` | grid pattern repeat count per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for circuit routing, noise, and wear |
| `-size size` | `512` | square output texture size in pixels (16..4096) |
| `-style style` | `tactical` | holographic grid style (tactical, cyber, alien) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color override for energy grid and glow |
| `-wear intensity` | `0.25` | surface scuffing, micro-scratch, and wear intensity (0..1) |

## kiln gen tex honeycomb

Synthesize seamless procedural hexagonal honeycomb PBR textures (sci-fi armor, beeswax, vent grille, cyber conduits, aerospace foil, and ceramic hex tile).

```sh
kiln gen tex honeycomb [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bevel bevel` | `0.14` | cell wall bevel thickness (0.01..0.45) |
| `-cells columns` | `8` | hexagonal cell columns per tile (2..64) |
| `-depth depth` | `0.75` | cell cavity relief depth (0..1) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output albedo PNG file or base path prefix; writes albedo, normal, roughness, metallic, height, and ao PNGs (required) |
| `-preset preset` | `armor` | honeycomb material preset (armor, beeswax, vent, cyber, aerospace, tile) |
| `-seed seed` | `42` | deterministic integer seed for cell and micro-surface variation |
| `-size pixels` | `512` | output texture resolution in pixels (16..4096) |

## kiln gen tex houndstooth

Synthesize seamless procedural woven wool houndstooth, detective tweed, puppytooth suiting, Prince of Wales glen check, and upholstery PBR textures.

```sh
kiln gen tex houndstooth [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-fuzz fuzz` | `0.35` | wool micro-fiber nap and slub fuzz (0..1) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, height, ao) |
| `-o file` |  | output houndstooth PNG file (required) |
| `-out-ao file` |  | optional companion grayscale ambient occlusion map PNG file |
| `-out-height file` |  | optional companion grayscale height/displacement map PNG file |
| `-out-normal file` |  | optional companion tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness map PNG file |
| `-preset preset` | `classic` | houndstooth fabric preset (classic, tweed, puppytooth, glencheck, upholstery) |
| `-scale scale` | `4` | houndstooth motif repeat scale per tile (1..32) |
| `-seed seed` | `1` | deterministic integer seed for yarn slubs, fiber fuzz, and wear |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 1..4096, instead of -width and -height |
| `-thread-count count` | `8` | warp/weft yarns per motif count (4..32) |
| `-wear wear` | `0.15` | fabric pilling and dye fading wear (0..1) |
| `-weave-depth depth` | `0.55` | yarn twill relief and crevice depth (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln gen tex ice

Synthesize seamless tileable procedural glacial ice, window frost crystals, frozen lake cracks, and sastrugi snow crust PBR/height textures.

```sh
kiln gen tex ice [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cracks density` | `0.55` | fracture and fissure density (0..1) |
| `-depth-color #RRGGBB` |  | deep ice or water #RRGGBB hex color override (defaults to mode palette) |
| `-frost intensity` | `0.4` | surface frost and snow dusting intensity (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/roughness map instead of albedo RGB |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output ice texture PNG file (required) |
| `-scale frequency` | `6` | integer periodic cell frequency for seamless tiling (2..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-style style` | `glacier` | ice style (glacier, frost, frozen-lake, snow-crust) |
| `-surface-color #RRGGBB` |  | bright frost or fracture #RRGGBB hex color override (defaults to mode palette) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex icecrack

Synthesize seamless procedural fractured glacial blue ice, frozen lake pressure cracks, and frosted permafrost PBR texture sets.

```sh
kiln gen tex icecrack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for albedo.png, normal.png, roughness.png, ao.png, and height.png (required) |
| `-repeat repeat` | `3` | periodic fracture cell repeat count per tile (1..32) |
| `-seed seed` | `1` | deterministic integer seed for fracture and crystal variation |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `glacier` | cracked ice style (glacier, lake, frosted) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex ice tint color override |
| `-wear intensity` | `0.35` | fracture weathering, frost, and scratch intensity (0..1) |

## kiln gen tex iceglacier

Synthesize seamless procedural glacial ice wall, fractured frozen lake, and arctic sastrugi snow-ice crust PBR textures.

```sh
kiln gen tex iceglacier [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output directory or file prefix for 5-map PBR PNG set (required) |
| `-repeat density` | `4` | fracture, bubble, or sastrugi repeat density per tile (1..64) |
| `-seed seed` | `42` | deterministic integer seed for fracture, bubble, and drift variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `glacier` | ice/snow terrain style (glacier, frozenlake, sastrugi) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color tint overriding style base ice tone |
| `-wear wear` | `0.35` | surface frost, crack crazing, and wind-scour wear factor (0..1; uses style default when omitted) |

## kiln gen tex kevlarweave

Synthesize seamless procedural tactical Kevlar weave, aramid composite twill, and military ripstop nylon PBR textures.

```sh
kiln gen tex kevlarweave [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory or file prefix for 5-map PBR PNG output (required) |
| `-repeat repeats` | `4` | periodic weave pattern repeats per tile (1..64) |
| `-seed seed` | `42` | deterministic integer seed for fiber striations, dye jitter, and wear |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `ballistic` | tactical fabric weave style (ballistic, aramid, ripstop) |
| `-tint override` |  | optional hex color override (#RRGGBB) for primary fabric fibers |
| `-wear intensity` | `0.2` | tactical scuffing, crest abrasion, and dust intensity (0..1) |

## kiln gen tex knit

Synthesize seamless procedural wool sweater knit (stockinette, rib, cable, nordic) and wicker basketweave PBR textures.

```sh
kiln gen tex knit [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 color` | `#9e382e` | primary yarn or reed hex RGB color (e.g. #9e382e) |
| `-color2 color` | `#efe6d5` | secondary/accent yarn or weft hex RGB color (e.g. #efe6d5) |
| `-cols cols` | `16` | horizontal stitch repeat cols across the tile (2..128) |
| `-fuzz amount` | `0.35` | yarn micro-fiber fuzz and ply twist amount (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output channel mode (albedo, height, roughness, mask) |
| `-o file` |  | primary output PNG file (required) |
| `-out-height file` |  | optional companion seamless heightmap PNG file |
| `-out-mask file` |  | optional companion yarn-loop-vs-gap mask PNG file |
| `-out-roughness file` |  | optional companion roughness map PNG file |
| `-rows rows` | `16` | vertical stitch repeat rows across the tile (2..128) |
| `-seed seed` | `1` | deterministic integer seed for yarn fuzz and dye variation |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-style style` | `stockinette` | knit or weave style (stockinette, rib, cable, nordic, wicker) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex knitwool

Synthesize seamless procedural chunky Aran cable-knit, 2x2 ribbed fisherman, and Nordic Fair-Isle wool PBR textures.

```sh
kiln gen tex knitwool [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for PBR PNG maps (albedo, normal, roughness, ao, height) (required) |
| `-repeat repeat` | `4` | pattern repeat count per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for yarn fiber, ply, and wear variation |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `cable` | knitted wool style (cable, ribbed, nordic) |
| `-tint color` |  | optional hex RGB color override for primary yarn (e.g. #c89d6c) |
| `-wear wear` | `0.15` | wool pilling, fuzz, and fade wear intensity (0..1) |

## kiln gen tex knurl

Synthesize seamless procedural diamond knurling, carbon-fiber weave, stippling, speaker grille, and rubber tread PBR textures.

```sh
kiln gen tex knurl [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth depth` | `0.75` | relief depth and cavity shadow contrast (0.05..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map instead of RGB albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output knurl texture PNG file (required) |
| `-pattern pattern` | `diamond` | knurl/grip surface pattern (diamond, carbon, stipple, grille, tread) |
| `-preset preset` | `gunmetal` | material color preset (gunmetal, carbon-black, polymer-fde, anodized-red, brass-machined, rubber-matte) |
| `-scale count` | `16` | integer tile repeat count across the texture (2..128) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex knurling

Synthesize seamless procedural machined metal grip knurling PBR textures (diamond, straight, annular).

```sh
kiln gen tex knurling [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for 5-map PBR PNG output (required) |
| `-repeat repeats` | `16` | periodic knurling pitch repeats per tile (2..128) |
| `-seed seed` | `42` | deterministic integer seed for lathe striations, tool chatter, and wear |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `diamond` | machined knurling pattern style (diamond, straight, annular) |
| `-tint tint` | `steel` | metal alloy finish tint (steel, gunmetal, brass, titanium, anodized, copper, or #RRGGBB) |
| `-wear intensity` | `0.3` | peak burnishing, edge wear, and oiled crevice grime intensity (0..1) |

## kiln gen tex lace

Synthesize seamless procedural Chantilly floral, Gothic spiderweb, crochet doily, gold filigree, and sheer curtain lace PBR textures.

```sh
kiln gen tex lace [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, height, ao) |
| `-motif-density density` | `0.55` | embroidered medallion and scroll density (0..1) |
| `-net-density density` | `0.55` | backing tulle and lattice net density (0..1) |
| `-o file` |  | output lace PNG file (required) |
| `-out-ao file` |  | optional companion grayscale ambient occlusion map PNG file |
| `-out-height file` |  | optional companion seamless grayscale heightmap PNG file |
| `-out-normal file` |  | optional companion tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness map PNG file |
| `-preset preset` | `chantilly` | lace fabric preset (chantilly, gothic, crochet, filigree, curtain) |
| `-scale scale` | `1` | pattern repeat scale (0.25..8) |
| `-seed seed` | `1` | deterministic integer seed for thread tension and wear variation |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 1..4096, instead of -width and -height |
| `-thread-thickness thickness` | `0.5` | thread and cordonnet thickness (0.1..1) |
| `-wear wear` | `0.15` | fraying, aging, and patina wear (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln gen tex lava

Synthesize seamless tileable volcanic magma, cracked basalt crust, and emissive molten fissure textures.

```sh
kiln gen tex lava [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-crust thickness` | `0.5` | cooled dark basalt crust thickness (0.05..0.95) |
| `-emissive` |  | output pure emissive map (black cooled crust, vivid glowing magma veins) |
| `-heat intensity` | `0.55` | molten glow fraction and blackbody temperature intensity (0.05..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale heightmap (raised basalt plates, recessed molten fissures) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output lava texture PNG file (required) |
| `-scale frequency` | `6` | integer periodic cell frequency for seamless tiling (2..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-style style` | `cracked` | lava style (cracked, flowing, embers, plasma) |
| `-warp turbulence` | `1.2` | organic domain-warp turbulence distorting crust plates (0..6) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex lavaflow

Synthesize seamless procedural volcanic lava PBR textures (magma fissures, ropey pahoehoe folds, and glassy obsidian flow).

```sh
kiln gen tex lavaflow [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for albedo.png, normal.png, roughness.png, ao.png, and height.png (required) |
| `-repeat repeat` | `3` | pattern tile repeat count per axis (1..16) |
| `-seed seed` | `42` | deterministic integer seed for fractures, flow warps, and ash |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `magma` | volcanic lava flow style (magma, pahoehoe, obsidian) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color tint override |
| `-wear wear` | `0.35` | volcanic ash, cooling crust, and pumice dust wear (0..1) |

## kiln gen tex leaf

Synthesize seamless procedural fallen leaves, forest foliage, hedge canopy, tropical leaves, dead litter, and clover bed PBR textures.

```sh
kiln gen tex leaf [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-density density` | `120` | leaf scatter density per tile (10..1000) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o string` |  | output PNG path, prefix, or directory for seamless PBR maps (albedo, normal, roughness, height, ao) (required) |
| `-preset preset` | `autumn` | foliage surface preset (autumn, forest, hedge, tropical, dead, clover) |
| `-seed seed` | `42` | deterministic integer seed for leaf placement and color variation |
| `-size size` | `512` | square texture size in pixels (32..2048) |
| `-veins veins` | `0.7` | leaf midrib and lateral veins normal relief strength (0..1) |
| `-wet wetness` | `0.25` | surface wetness and roughness reduction (0..1; uses preset default when omitted) |

## kiln gen tex leather

Synthesize seamless procedural pebbled full-grain leather, crocodile hide, stitched saddle leather, and suede PBR textures.

```sh
kiln gen tex leather [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map instead of color albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output leather texture PNG file (required) |
| `-preset preset` | `saddle-brown` | color palette preset (saddle-brown, obsidian-black, oxblood-red, tan-vintage, emerald-hide, ivory-parchment) |
| `-scale scale` | `12` | periodic cell or panel repeat scale across the tile (2..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-style style` | `pebbled` | leather surface style (pebbled, crocodile, stitched, suede) |
| `-wear wear` | `0.25` | distress creases, scuff lightening, and patina wear (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex leatherquilt

Synthesize seamless procedural quilted leather PBR textures (chesterfield, gambeson, cockpit).

```sh
kiln gen tex leatherquilt [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for seamless PBR PNG maps (albedo, normal, roughness, ao, height) (required) |
| `-repeat repeat` | `3` | diamond quilt repeat count per tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed for grain, mottling, and wear variation |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `chesterfield` | quilted leather style (chesterfield, gambeson, cockpit) |
| `-tint tint` |  | optional hex color tint override for base leather (e.g. #8B2635) |
| `-wear wear` | `0.25` | surface wear, rub marks, and creasing intensity (0..1) |

## kiln gen tex leatherstitch

Synthesize seamless procedural stitched leather panel, saddle seam, pebbled contrast-thread jacket, and distressed flight-jacket PBR maps.

```sh
kiln gen tex leatherstitch [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory or file prefix for 5-map PBR PNGs (albedo, normal, roughness, ao, height; required) |
| `-repeat repeat` | `4` | leather panel grid tile repeat count across U and V (1..16) |
| `-seed seed` | `42` | deterministic integer seed for leather grain, creases, and stitch variation |
| `-size pixels` | `512` | square texture resolution in pixels (32..2048) |
| `-style style` | `saddle` | stitched leather style (saddle, pebbled, vintage) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color tint override for base leather hide |
| `-wear intensity` | `0.35` | edge scuffing, pull-up patina, and crease wear intensity (0..1; uses style default when omitted) |

## kiln gen tex lensflare

Synthesize procedural optical lens-flare, sun starburst, anamorphic streak, bokeh, sparkle, and halo VFX sprites.

```sh
kiln gen tex lensflare [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blades sides` | `6` | aperture polygon sides for bokeh (3..12) |
| `-chromatic strength` | `0.35` | rainbow dispersion strength on halos and rings (0..1) |
| `-color #RRGGBB` |  | optional #RRGGBB primary tint override |
| `-intensity multiplier` | `1` | optical brightness multiplier (> 0) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output lens-flare PNG file (required) |
| `-preset preset` | `sun` | optical flare preset (sun, anamorphic, bokeh, sparkle, ring) |
| `-rays count` | `8` | diffraction starburst count for sun and sparkle (2..32) |
| `-size size` | `256` | square texture size in pixels (32..2048) |
| `-transparent` |  | encode flare intensity into alpha for standard alpha-blended quads instead of additive RGB on black |

## kiln gen tex lightning

Synthesize procedural lightning bolt, forked electric arc, Tesla orb, and storm web VFX sprites.

```sh
kiln gen tex lightning [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha` | `true` | write intensity to alpha channel (false outputs additive RGB on opaque black) |
| `-bolts bolts` | `2` | number of main discharge bolts (1..16) |
| `-branches branches` | `6` | number of forked secondary branches (0..48) |
| `-color #RRGGBB` | `#38BDF8` | corona glow #RRGGBB hex color |
| `-glow radius` | `14` | exponential outer corona glow radius in pixels (1..64) |
| `-height height` | `512` | output sprite height in pixels (64..4096) |
| `-jaggedness amplitude` | `0.35` | midpoint-displacement zigzag amplitude (0.05..1) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `bolt` | lightning VFX mode (bolt, arc, orb, web) |
| `-o file` |  | output lightning VFX sprite PNG file (required) |
| `-seed seed` | `1` | deterministic RNG seed for arc displacement |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 64..4096, instead of -width and -height |
| `-thickness width` | `2.5` | core white filament width in pixels (0.8..16) |
| `-width width` | `512` | output sprite width in pixels (64..4096) |

## kiln gen tex limestone

Synthesize seamless procedural limestone ashlar, karst cliff strata, and fossiliferous honed stone PBR textures.

```sh
kiln gen tex limestone [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o path` |  | output directory or primary albedo PNG path for PBR maps (required) |
| `-repeat repeats` | `4` | pattern repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed |
| `-size resolution` | `512` | square texture resolution in pixels (16..2048) |
| `-style style` | `ashlar` | limestone material style (ashlar, strata, fossil) |
| `-tint tint` | `natural` | mineral color tint (natural, cream, honey, chalk, slate, buff, or #RRGGBB) |
| `-wear wear` | `0.3` | weathering, pitting, and erosion wear factor (0..1) |

## kiln gen tex linen

Synthesize seamless procedural slubbed natural linen, canvas sailcloth, and woven damask fabric PBR maps.

```sh
kiln gen tex linen [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o path` |  | output directory, prefix, or primary albedo PNG path for seamless PBR maps (required) |
| `-repeat repeat` | `12` | weave repeat count per tile (2..64) |
| `-seed seed` | `42` | deterministic integer seed for yarn slubs, weave variation, and weathering |
| `-size resolution` | `512` | square texture resolution in pixels (32..2048) |
| `-style style` | `natural` | linen fabric style (natural, sailcloth, damask) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex dye tint applied to the fabric palette |
| `-wear wear` | `0.2` | surface wear, fading, and patina intensity (0..1; uses style default when omitted) |

## kiln gen tex linenweave

Synthesize seamless procedural unbleached flax, fine ivory table linen, and coarse medieval homespun linen PBR textures.

```sh
kiln gen tex linenweave [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o path` |  | output directory or primary albedo PNG path for PBR maps (required) |
| `-repeat repeat` | `4` | macro weave repeat count per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed |
| `-size resolution` | `512` | square texture resolution in pixels (16..2048) |
| `-style style` | `flax` | linen fabric style (flax, ivory, homespun) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color override for the fabric base tone |
| `-wear wear` | `0.2` | pilling, crease fray, and fading wear intensity (0..1) |

## kiln gen tex louver

Synthesize seamless procedural architectural metal vent louvers, wooden plantation shutters, and stamped cooling grille PBR textures.

```sh
kiln gen tex louver [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix, PNG path, or directory for PBR maps (required) |
| `-repeat repeats` | `6` | louver slat or blister repeats per tile (2..32) |
| `-seed seed` | `42` | deterministic integer seed for grain, spangle, and weathering variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `vent` | architectural louver style (vent, shutter, stamped) |
| `-tint tint` |  | optional base color tint (#RRGGBB or named: galvanized, slate, olive, cream, navy, terracotta, charcoal, rust) |
| `-wear intensity` | `0.25` | surface weathering, soot streaks, and chipped-paint intensity (0..1) |

## kiln gen tex macrame

Synthesize seamless procedural knotted macrame, rope lattice, and cargo-netting PBR textures (diamond, cargo, braid).

```sh
kiln gen tex macrame [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory or file prefix for PBR PNG maps (required) |
| `-repeat repeats` | `4` | lattice or column pattern repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for twist, fiber, and wear variation |
| `-size resolution` | `512` | square texture resolution in pixels (32..4096) |
| `-style style` | `diamond` | knotted-cord pattern style (diamond, cargo, braid) |
| `-tint #RRGGBB` |  | optional cord #RRGGBB hex color or named tint (natural, ecru, hemp, terracotta, indigo, olive, charcoal) |
| `-wear intensity` | `0.25` | fiber fraying, fuzz, and weathering intensity (0..1) |

## kiln gen tex magic

Generate 2D-seamless iridescent interference, oil-slick, and arcane-energy textures modeled after Blender's Magic Texture node.

```sh
kiln gen tex magic [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 #RRGGBB` | `#000000` | low-value #RRGGBB hex tint for duotone mode |
| `-color2 #RRGGBB` | `#ffffff` | high-value #RRGGBB hex tint for duotone mode |
| `-depth depth` | `2` | trigonometric cascade depth (0..10) |
| `-distortion distortion` | `1` | trigonometric cascade distortion (0..100) |
| `-height height` | `512` | output texture height in pixels (16..2048) |
| `-invert` |  | invert output values (1 - v) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `color` | output mode (color, fac, iridescent, duotone) |
| `-o file` |  | output Magic texture PNG file (required) |
| `-scale frequency` | `4` | integer periodic torus frequency (1..128) |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..2048, instead of -width and -height |
| `-width width` | `512` | output texture width in pixels (16..2048) |
| `-z-slice offset` |  | phase offset along the Z slice |

## kiln gen tex marble

Synthesize seamless procedural marble, granite, travertine, and terrazzo architectural stone textures.

```sh
kiln gen tex marble [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base #RRGGBB` |  | optional base stone #RRGGBB hex color override |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/roughness map with recessed veins and pores |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output stone texture PNG file (required) |
| `-pattern pattern` | `veined` | stone pattern (veined, granite, travertine, terrazzo) |
| `-preset preset` | `carrara` | stone color preset (carrara, nero-gold, emerald, rose, granite-gray, terrazzo-cream) |
| `-scale frequency` | `4` | periodic feature frequency (1..32; rounded to integer period for seamless tiling) |
| `-seed seed` | `1` | deterministic RNG seed |
| `-sharpness exponent` | `2.5` | vein and pore contrast exponent (0.5..12) |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-turbulence intensity` | `3.5` | domain-warp distortion intensity (0..16) |
| `-vein #RRGGBB` |  | optional vein or aggregate #RRGGBB hex color override |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex marbleslab

Synthesize seamless procedural veined architectural marble slab PBR textures across Carrara, Nero Marquina, and Verde Alpi styles.

```sh
kiln gen tex marbleslab [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `4` | slab tile repeats per edge (1..16) |
| `-seed seed` | `42` | deterministic integer seed for vein and slab variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `carrara` | marble slab style (carrara, nero, verde) |
| `-tint tint` | `natural` | mineral color tint (natural, ivory, champagne, slate, emerald, obsidian, or #RRGGBB) |
| `-wear wear` | `0.25` | surface acid-etching and scuff wear roughness intensity (0..1) |

## kiln gen tex marbletile

Synthesize seamless procedural palace marble tile, checkerboard ballroom, octagon-dot, hex mosaic, and veined travertine PBR textures.

```sh
kiln gen tex marbletile [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 #RRGGBB` | `#F3EFE8` | primary marble slab #RRGGBB hex color |
| `-color2 #RRGGBB` | `#23262C` | secondary/alternating marble slab #RRGGBB hex color |
| `-cols columns` | `4` | tile columns across X (1..64) |
| `-grout fraction` | `0.02` | grout seam width fraction (0.005..0.1) |
| `-grout-color #RRGGBB` | `#6E6A63` | grout seam #RRGGBB hex color |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output channel mode (albedo, height, roughness, mask) |
| `-o file` |  | output primary marble tile texture PNG file (required) |
| `-out-height file` |  | optional companion grayscale heightmap PNG file |
| `-out-mask file` |  | optional companion tile-vs-grout mask PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness map PNG file |
| `-pattern pattern` | `checker` | tile layout pattern (checker, grid, octagon, hex, brick) |
| `-rows rows` | `4` | tile rows across Y (1..64) |
| `-seed seed` | `1` | deterministic integer seed for per-tile vein rotation and tonal variation |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 1..4096, instead of -width and -height |
| `-vein-color #RRGGBB` | `#8C8984` | mineral vein #RRGGBB hex color |
| `-veins intensity` | `1` | marble veining intensity (0..2; 0 disables veins) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln gen tex marblevein

Synthesize seamless procedural Carrara white, Nero Marquina gold-veined black, and Verde Guatemala emerald marble PBR texture sets.

```sh
kiln gen tex marblevein [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o string` |  | output directory for seamless veined marble PBR PNG maps (albedo, normal, roughness, ao, height) (required) |
| `-repeat repeat` | `2` | vein pattern tile repeat frequency (1..16) |
| `-seed seed` | `42` | deterministic integer seed for domain-warped mineral veining |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `carrara` | marble stone style (carrara, nero, verde) |
| `-tint #RRGGBB` |  | optional base stone #RRGGBB hex color override |
| `-wear wear` | `0.15` | surface polish wear, micro-etching, and fissure wear (0..1) |

## kiln gen tex matcap

Synthesize spherical MatCap shader textures with studio lighting, Fresnel rim, and border extension.

```sh
kiln gen tex matcap [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base-color #RRGGBB` |  | optional #RRGGBB base color override |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-key-azimuth degrees` | `-35` | key light horizontal degrees |
| `-key-elevation degrees` | `45` | key light vertical degrees |
| `-metallic factor` | `-1` | metallic reflection factor (0..1, -1 uses preset default) |
| `-o file` |  | output MatCap texture PNG file (required) |
| `-preset preset` | `clay` | MatCap shading preset (clay, chrome, gold, toon, jade, pearl, normal) |
| `-rim-color #RRGGBB` |  | optional #RRGGBB Fresnel rim color override |
| `-rim-strength strength` | `-1` | Fresnel rim light strength (0..2, -1 uses preset default) |
| `-roughness roughness` | `-1` | specular surface roughness (0.02..1, -1 uses preset default) |
| `-size size` | `256` | square texture size in pixels (32..2048) |
| `-toon-steps bands` |  | cel-shading quantization bands (0 = preset default/smooth, 2..8 = quantized) |

## kiln gen tex metal

Synthesize seamless procedural brushed, diamond-plate, corrugated, riveted, and hex-mesh industrial metal PBR textures.

```sh
kiln gen tex metal [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map instead of RGB albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output metal texture PNG file (required) |
| `-pattern pattern` | `brushed` | metal surface pattern (brushed, diamond-plate, corrugated, riveted, hex-mesh) |
| `-preset preset` | `steel` | metal alloy color preset (steel, aluminum, copper, brass, gunmetal, rusted-iron) |
| `-scale count` | `8` | integer tile repeat count across the texture (2..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-wear amount` | `0.25` | patina, rust, grime, and micro-scratch amount (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex metalgrid

Synthesize seamless procedural chain-link fence, perforated steel, expanded diamond mesh, industrial bar grating, and hex grille PBR maps.

```sh
kiln gen tex metalgrid [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metal-color #RRGGBB` | `#B4BCC4` | base steel #RRGGBB hex color |
| `-mode mode` | `albedo` | primary output mode (albedo, height, roughness, mask) |
| `-o file` |  | output primary metal grid PNG file (required) |
| `-out-height file` |  | optional extra grayscale heightmap PNG file |
| `-out-mask file` |  | optional extra grayscale cutout opacity mask PNG file |
| `-out-roughness file` |  | optional extra grayscale roughness map PNG file |
| `-rust amount` | `0.1` | rust weathering amount on steel strands (0..1) |
| `-rust-color #RRGGBB` | `#8C4420` | rust weathering #RRGGBB hex color |
| `-scale frequency` | `10` | periodic cell repeat frequency (1..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 1..4096, instead of -width and -height |
| `-style style` | `chainlink` | metal grid style (chainlink, perforated, expanded, grating, hexgrille) |
| `-thickness ratio` | `0.22` | wire or bar thickness ratio (0.08..0.45) |
| `-transparent` | `true` | emit transparent alpha (A=0) in open holes for alpha-cutout fences and catwalks |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln gen tex metalplate

Synthesize seamless procedural industrial treadplate, riveted armor, sci-fi hull panels, corrugated metal, and walkway grate PBR textures.

```sh
kiln gen tex metalplate [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base-color #RRGGBB` | `#7a848e` | base metallic #RRGGBB hex color |
| `-cols columns` | `4` | integer panel/pattern columns across X (1..64) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output mode (albedo, height, roughness, metallic) |
| `-o file` |  | primary output PNG file (required) |
| `-out-height file` |  | optional grayscale heightmap PNG file |
| `-out-metallic file` |  | optional grayscale metallic mask PNG file |
| `-out-roughness file` |  | optional grayscale roughness PNG file |
| `-pattern pattern` | `riveted` | metal plate pattern (treadplate, riveted, scifi, corrugated, grate) |
| `-rivets` |  | add raised perimeter dome rivets (defaults to true when -pattern riveted) |
| `-rows rows` | `4` | integer panel/pattern rows across Y (1..64) |
| `-rust amount` | `0.15` | oxidation and rust weathering amount (0..1) |
| `-rust-color #RRGGBB` | `#8c3d1e` | rust oxidation #RRGGBB hex color |
| `-scratches intensity` | `0.25` | brushed metal and micro-scratch wear intensity (0..1) |
| `-seam width` | `0.025` | panel seam groove width (0..0.15) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 1..4096, instead of -width and -height |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln gen tex mosaicglass

Synthesize seamless procedural Gothic cathedral stained glass, Art-Nouveau Tiffany glass mosaic, and architectural glass block PBR texture sets.

```sh
kiln gen tex mosaicglass [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory (writes albedo/normal/roughness/ao/height PNGs) or .png file prefix (required) |
| `-repeat repeats` | `3` | pattern repeats across the tile (1..32) |
| `-seed seed` | `1` | deterministic integer seed for pane colors, swirls, and surface wear |
| `-size pixels` | `512` | square texture resolution in pixels (32..4096) |
| `-style style` | `cathedral` | glass mosaic style (cathedral, tiffany, glassblock) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color tint applied to the glass palette |
| `-wear intensity` | `0.2` | patina, oxidation, dust, and grime intensity (0..1; uses style default when omitted) |

## kiln gen tex moss

Synthesize seamless procedural forest cushion moss, lichen crust, clover turf, swamp peat, and ruin stone moss PBR maps.

```sh
kiln gen tex moss [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base-color #RRGGBB` | `#3d362d` | underlying soil or stone #RRGGBB hex color |
| `-coverage density` | `0.75` | moss growth density over substrate (0..1) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output mode (albedo, height, roughness, mask) |
| `-moss-color1 #RRGGBB` | `#5a8a32` | primary sunlit moss #RRGGBB hex color |
| `-moss-color2 #RRGGBB` | `#294a1a` | secondary shaded moss #RRGGBB hex color |
| `-o file` |  | output primary moss texture PNG file (required) |
| `-out-height file` |  | optional extra grayscale heightmap PNG file |
| `-out-mask file` |  | optional extra grayscale moss-coverage splatmask PNG file |
| `-out-roughness file` |  | optional extra grayscale roughness map PNG file |
| `-scale frequency` | `8` | noise and colony spatial frequency (1..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 1..4096, instead of -width and -height |
| `-style style` | `cushion` | moss surface style (cushion, lichen, clover, swamp, ruin) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln gen tex mossrock

Synthesize seamless procedural mossy granite boulder, lichen-crusted cliff stone, and wet stream-bed rock PBR textures.

```sh
kiln gen tex mossrock [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for seamless PBR PNG maps (albedo, normal, roughness, ao, height) (required) |
| `-repeat repeat` | `3` | rock formation repeat cells per tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed for rock fracture and organic growth |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `forest` | mossy rock material style (forest, lichen, stream) |
| `-tint #RRGGBB` |  | optional rock base #RRGGBB hex color tint override |
| `-wear intensity` | `0.45` | moss, lichen, and weathering intensity (0..1) |

## kiln gen tex mossybark

Synthesize seamless procedural old-growth oak bark with moss, peeling paper-birch bark, and flaky redwood pine bark PBR textures.

```sh
kiln gen tex mossybark [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `4` | pattern tile repeats per edge (1..16) |
| `-seed seed` | `42` | deterministic integer seed for surface variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `oak` | tree bark surface style (oak, birch, pine) |
| `-tint tint` | `forest` | woodland bark and moss tint (forest, emerald, autumn, lichen, charred) |
| `-wear wear` | `0.4` | moss and lichen growth coverage wear intensity (0..1) |

## kiln gen tex mossyrock

Synthesize seamless procedural mossy woodland boulders, wet creek river stones, and overgrown ruin cliff rock PBR textures.

```sh
kiln gen tex mossyrock [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o path` |  | output directory or primary albedo PNG path for PBR maps (required) |
| `-repeat repeats` | `4` | macro boulder or masonry repeats per tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed |
| `-size resolution` | `512` | square texture resolution in pixels (16..2048) |
| `-style style` | `forest` | mossy rock surface style (forest, creek, ruin) |
| `-tint #RGB` |  | optional #RGB or #RRGGBB hex color tint blended onto albedo |
| `-wear wear` | `0.35` | weathering, moss spread, and erosion wear factor (0..1; uses style default when omitted) |

## kiln gen tex mossystone

Synthesize seamless procedural overgrown mossy ruin stone, temple masonry, fieldstone wall, and damp dungeon cobble PBR textures.

```sh
kiln gen tex mossystone [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `4` | masonry pattern tile repeats per edge (1..16) |
| `-seed seed` | `42` | deterministic integer seed for surface variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `temple` | mossy stone masonry style (temple, fieldstone, dungeon) |
| `-tint tint` | `jungle` | stone and moss color tint (jungle, granite, sandstone, slate, limestone) |
| `-wear wear` | `0.45` | moss, lichen, and overgrowth wear intensity (0..1) |

## kiln gen tex mud

Synthesize seamless tileable wet swamp mud, tire-rut dirt road, forest humus soil, and rain-puddled clay PBR albedo, height, and roughness textures.

```sh
kiln gen tex mud [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `512` | output texture height in pixels (32..4096) |
| `-heightmap` |  | output grayscale height/bump map (puddle basins flat-dark, mud ridges bright) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `wet-mud` | mud terrain synthesis mode (wet-mud, tire-ruts, forest-soil, red-clay) |
| `-o file` |  | output mud texture PNG file (required) |
| `-pebbles density` | `0.25` | embedded stone and grit density (0..1) |
| `-preset preset` | `peat-brown` | soil color preset (peat-brown, trench-dark, red-laterite, marsh-olive, pale-silt) |
| `-roughness-map` |  | output grayscale PBR roughness map (water puddles smooth/dark, dry soil rough/bright) |
| `-scale frequency` | `6` | integer periodic lump or rut frequency for seamless tiling (2..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 32..4096, instead of -width and -height |
| `-wetness level` | `0.45` | water puddle flood level (0..1) |
| `-width width` | `512` | output texture width in pixels (32..4096) |

## kiln gen tex mudcrack

Synthesize seamless procedural sun-baked cracked mud, alkali salt-flat polygon crust, and damp river-silt PBR textures.

```sh
kiln gen tex mudcrack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for albedo.png, normal.png, roughness.png, ao.png, and height.png (required) |
| `-repeat repeat` | `4` | periodic polygon plate repeat count per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for polygon layout and surface detail |
| `-size size` | `512` | square output texture size in pixels (16..4096) |
| `-style style` | `baked` | mud-crack material style (baked, saltflat, damp) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color tint override |
| `-wear wear` | `0.35` | desiccation, dust, erosion, and sub-crack wear intensity (0..1) |

## kiln gen tex muddyground

Synthesize seamless procedural muddy ground PBR texture sets (ruts, trench, marsh: albedo, normal, roughness, ao, height).

```sh
kiln gen tex muddyground [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for seamless PBR PNG maps (albedo, normal, roughness, ao, height) (required) |
| `-repeat repeat` | `2` | integer tile repeat count for ruts, churn, and drainage features (1..16) |
| `-seed seed` | `42` | deterministic integer seed for mud relief, footprints, puddles, and debris |
| `-size resolution` | `512` | square texture resolution in pixels (32..4096) |
| `-style style` | `ruts` | muddy ground style (ruts, trench, marsh) |
| `-tint tint` |  | optional soil color tint (brown, clay, peat, silt, ochre, or #RRGGBB hex) |
| `-wear wear` | `0.5` | rain saturation, puddle depth, and churn wear (0..1) |

## kiln gen tex nebula

Synthesize procedural 2:1 equirectangular or seamless tileable space skyboxes with starfields and cosmic nebulae.

```sh
kiln gen tex nebula [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-equirect` | `true` | evaluate 3D unit-sphere clouds for pinch-free 2:1 equirectangular skyboxes (false for periodic 2D tiling) |
| `-height pixels` | `256` | output height in pixels (32..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-nebula-strength multiplier` | `1` | nebula cloud brightness multiplier (0..3; 0 disables nebula) |
| `-o file` |  | output space skybox PNG file (required) |
| `-preset preset` | `carina` | cosmic palette preset (carina, orion, void, inferno, emerald) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 32..4096, instead of -width and -height |
| `-star-density multiplier` | `1` | starfield density multiplier (0..5; 0 disables stars) |
| `-width pixels` | `512` | output width in pixels (32..4096) |

## kiln gen tex neon

Synthesize procedural cyberpunk neon tube signboard, synthwave sunset/grid, glowing arrow, equalizer bar, and emblem emissive textures.

```sh
kiln gen tex neon [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-glow radius` | `18` | outer neon bloom spread radius in pixels (2..64) |
| `-height height` | `512` | output texture height in pixels (64..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `frame` | neon sign mode (frame, arrow, synthwave, bars, emblem) |
| `-o file` |  | output neon texture PNG file (required) |
| `-palette palette` | `cyber-pink` | dual-color neon palette (cyber-pink, outrun, toxic-lime, amber-noir, ice-blue) |
| `-primary #RRGGBB` |  | optional primary neon #RRGGBB hex color override |
| `-scanlines strength` |  | holographic scanline modulation strength (0..1) |
| `-secondary #RRGGBB` |  | optional secondary neon #RRGGBB hex color override |
| `-seed seed` | `1` | deterministic integer seed for tube flicker and segment accents |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 64..4096, instead of -width and -height |
| `-transparent` |  | render on a transparent alpha background for overlay decals |
| `-tube-width pixels` | `4` | neon glass tube core width in pixels (1..24) |
| `-width width` | `512` | output texture width in pixels (64..4096) |

## kiln gen tex noise

Generate strictly 2D-seamless procedural noise PNG textures.

```sh
kiln gen tex noise [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 color` | `#000000` | low-value hex color (#RRGGBB) |
| `-color2 color` | `#ffffff` | high-value hex color (#RRGGBB) |
| `-contrast multiplier` | `1` | contrast multiplier around 0.5 (0.1..4) |
| `-gain persistence` | `0.5` | amplitude persistence per octave (0.1..0.9) |
| `-height pixels` | `256` | output height in pixels (16..2048) |
| `-invert` |  | invert output values (1 - x) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lacunarity multiplier` | `2` | integer frequency multiplier per octave (2..4) |
| `-o file` |  | output PNG file (required) |
| `-octaves octaves` | `4` | fractal octaves (1..8) |
| `-scale frequency` | `4` | integer periodic cell frequency (1..64) |
| `-seed seed` | `1` | deterministic RNG seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..2048, instead of -width and -height |
| `-type type` | `fbm` | noise type (perlin, fbm, ridged, voronoi-f1, voronoi-edge, voronoi-color, marble or wood-rings) |
| `-width pixels` | `256` | output width in pixels (16..2048) |

## kiln gen tex obsidian

Synthesize seamless procedural volcanic obsidian glass, snowflake obsidian, and carved monolith PBR textures.

```sh
kiln gen tex obsidian [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output directory or file prefix for PBR PNG maps (required) |
| `-repeat repeat` | `4` | tileable pattern repeat density (1..32) |
| `-seed seed` | `42` | deterministic integer seed |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `conchoidal` | obsidian volcanic glass style (conchoidal, snowflake, monolith) |
| `-tint tint` | `jet` | volcanic mineral sheen tint (jet, indigo, mahogany, emerald, silver) |
| `-wear wear` | `0.25` | volcanic ash dust, edge chipping, and abrasion wear (0..1) |

## kiln gen tex paintchip

Synthesize seamless procedural chipped and peeling paint PBR textures (industrial machinery enamel, distressed coastal wood, and battle-worn military armor).

```sh
kiln gen tex paintchip [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for PBR PNG maps: albedo.png, normal.png, roughness.png, ao.png, height.png (required) |
| `-repeat repeat` | `3` | periodic pattern repeat count per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for flake pattern, grain, and corrosion |
| `-size pixels` | `512` | square texture resolution pixels (16..4096) |
| `-style style` | `industrial` | chipped paint surface style (industrial, wood, military) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color override for the top paint coat |
| `-wear intensity` | `0.45` | peeling, chipping, and weathering intensity (0..1) |

## kiln gen tex paisley

Synthesize seamless procedural Kashmiri silk, bandana cotton, Victorian brocade, bohemian indigo linen, and 1970s velvet paisley PBR maps.

```sh
kiln gen tex paisley [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metallic-accent intensity` | `0.35` | metallic gold thread sheen intensity (0..1) |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, height, ao) |
| `-motif-density density` | `0.65` | paisley boteh and floral filler density (0..1) |
| `-o file` |  | output primary paisley PNG file (required) |
| `-out-ao file` |  | optional companion grayscale ambient occlusion PNG file |
| `-out-height file` |  | optional companion seamless grayscale heightmap PNG file |
| `-out-normal file` |  | optional companion tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness map PNG file |
| `-preset preset` | `kashmir` | paisley textile preset (kashmir, bandana, brocade, indigo, psychedelic) |
| `-scale scale` | `1` | pattern tiling scale multiplier (0.25..4) |
| `-seed seed` | `1` | deterministic integer seed for paisley motif placement and variation |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 1..4096, instead of -width and -height |
| `-wear intensity` | `0.15` | fabric fading and fiber wear intensity (0..1) |
| `-weave-depth depth` | `0.5` | textile weave and nap relief depth (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln gen tex panel

Synthesize seamless procedural sci-fi hull plating, greeble bulkhead, and trim-sheet armor PBR, height, and emissive textures.

```sh
kiln gen tex panel [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bevel width` | `0.06` | seam groove and panel bevel width (0.01..0.2) |
| `-emissive` |  | output pure glowing LED emissive mask on black |
| `-grid count` | `4` | base periodic tile subdivision count (2..16) |
| `-height height` | `512` | output texture height in pixels (64..4096) |
| `-heightmap` |  | output grayscale height/bump map (raised beveled plates and bolts bright, seams and vents dark) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lights` | `true` | include small emissive status LED strips and indicator dots on selected panels |
| `-mode mode` | `hull` | panel synthesis mode (hull, bulkhead, greeble, trim) |
| `-o file` |  | output panel texture PNG file (required) |
| `-preset preset` | `titanium` | sci-fi armor color preset (titanium, orbital-white, military-olive, cyber-dark, rust-freighter) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 64..4096, instead of -width and -height |
| `-wear amount` | `0.2` | edge scuffing and seam grime amount (0..1) |
| `-width width` | `512` | output texture width in pixels (64..4096) |

## kiln gen tex paper

Synthesize seamless tileable procedural aged parchment, corrugated cardboard, crumpled paper, Japanese washi, and vintage ledger PBR/height textures.

```sh
kiln gen tex paper [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-aging intensity` | `0.35` | foxing spots, stain blotches, and yellowing wear intensity (0..1) |
| `-fibers density` | `0.3` | visible paper fiber strand density (0..1) |
| `-height height` | `512` | output texture height in pixels (32..4096) |
| `-heightmap` |  | output grayscale height/bump map (creases, flutes, and fibers crisp and measurable) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `parchment` | paper synthesis mode (parchment, cardboard, crumpled, washi, ledger) |
| `-o file` |  | output paper texture PNG file (required) |
| `-preset preset` | `antique` | paper color preset (antique, kraft-brown, ivory-vellum, charred-scroll, blueprint-paper, rice-white) |
| `-scale frequency` | `6` | integer periodic crease, flute, or fiber frequency for seamless tiling (2..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 32..4096, instead of -width and -height |
| `-width width` | `512` | output texture width in pixels (32..4096) |

## kiln gen tex paperwall

Synthesize seamless procedural vintage Victorian wallpaper, peeling manor wallpaper, and Japanese shoji washi paper PBR maps.

```sh
kiln gen tex paperwall [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for albedo.png, normal.png, roughness.png, ao.png, and height.png (required) |
| `-repeat repeat` | `3` | pattern repeat count across tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for grain, stains, tears, and fibers |
| `-size size` | `512` | square output texture size in pixels (16..4096) |
| `-style style` | `victorian` | wallpaper or paper style (victorian, peeling, washi) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex base color override |
| `-wear intensity` | `0.35` | aging, damp staining, peeling, or fiber-wear intensity (0..1) |

## kiln gen tex parquet

Synthesize seamless procedural luxury hardwood parquet (Versailles, herringbone, basketweave, chevron, star-inlay) PBR textures.

```sh
kiln gen tex parquet [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 color` | `#B8844E` | primary hardwood hex RGB color (#RRGGBB) |
| `-color2 color` | `#6E4427` | secondary contrasting hardwood hex RGB color (#RRGGBB) |
| `-gap width` | `0.015` | joint seam width in tile units (0.005..0.08) |
| `-gap-color color` | `#24160D` | joint seam hex RGB color (#RRGGBB) |
| `-gloss factor` | `0.65` | varnish polish factor affecting roughness (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output channel mode (albedo, height, roughness, mask) |
| `-o file` |  | output parquet texture PNG file (required) |
| `-out-height file` |  | optional extra output PNG file for grayscale heightmap |
| `-out-mask file` |  | optional extra output PNG file for wood-vs-seam mask |
| `-out-roughness file` |  | optional extra output PNG file for grayscale roughness map |
| `-pattern pattern` | `versailles` | parquet layout pattern (versailles, herringbone, basketweave, chevron, star) |
| `-scale count` | `4` | tile repeat count across texture (1..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex parquetwood

Synthesize seamless procedural parquet wood flooring PBR maps (herringbone oak, chevron walnut, aged Versailles panels).

```sh
kiln gen tex parquetwood [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for parquet PBR PNG maps (albedo, normal, roughness, ao, height; required) |
| `-repeat repeats` | `2` | parquet pattern repeats per tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed for wood grain and board variation |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `herringbone` | parquet wood flooring style (herringbone, chevron, versailles) |
| `-tint #RRGGBB` |  | optional wood stain #RRGGBB hex color override |
| `-wear intensity` | `0.25` | varnish scuff, patina, and joint wear intensity (0..1) |

## kiln gen tex patina

Synthesize seamless procedural oxidized copper roof, cast-bronze statue patina, and riveted copper hull PBR maps.

```sh
kiln gen tex patina [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output albedo PNG file or base path prefix for 5-map PBR set (required) |
| `-repeat repeats` | `2` | periodic pattern repeats per tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed for patina variation |
| `-size pixels` | `512` | square texture resolution in pixels (16..2048) |
| `-style style` | `roof` | patina surface style (roof, bronze, riveted) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color tint blended into the verdigris patina |
| `-wear intensity` | `0.55` | oxidation and weathering intensity in \[0..1\] (uses style default when omitted) |

## kiln gen tex pattern

Generate 2D-seamless procedural geometric pattern and tile mask textures with optional heightmap output.

```sh
kiln gen tex pattern [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 #RRGGBB` | `#d8dce2` | primary tile #RRGGBB hex color |
| `-color2 #RRGGBB` | `#9aa5b4` | secondary alternating tile #RRGGBB hex color |
| `-grout fraction` | `0.08` | mortar or border thickness fraction (0..0.4) |
| `-grout-color #RRGGBB` | `#2b3038` | grout or background #RRGGBB hex color |
| `-height height` | `256` | output texture height in pixels (16..2048) |
| `-height-out file` |  | optional grayscale heightmap PNG file for bump or normal baking |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output pattern PNG file (required) |
| `-scale count` | `4` | integer periodic repeat count (1..32) |
| `-seed seed` | `1` | deterministic seed for per-tile tonal variation |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..2048, instead of -width and -height |
| `-type type` | `hex` | geometric pattern type (hex, brick, herringbone, chevron, scales, diamond, weave, polka) |
| `-variation amount` |  | per-tile tonal variation amount (0..0.5) |
| `-width width` | `256` | output texture width in pixels (16..2048) |

## kiln gen tex pebble

Synthesize seamless procedural river pebbles, zen garden stones, mosaic courtyard paving, beach shingle, and wet stream cobbles PBR textures.

```sh
kiln gen tex pebble [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color-variation variation` | `0.55` | per-pebble color and mineral variation (0..1) |
| `-density density` | `0.78` | pebble packing density (0.1..1) |
| `-grout-depth depth` | `0.65` | recessed sand/mortar bed depth (0..1) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, height, ao) |
| `-o file` |  | output primary pebble texture PNG file (required) |
| `-out-albedo file` |  | optional companion albedo PNG file |
| `-out-ao file` |  | optional companion grayscale ambient occlusion map PNG file |
| `-out-height file` |  | optional companion grayscale height/displacement map PNG file |
| `-out-normal file` |  | optional companion tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness map PNG file |
| `-preset preset` | `river` | pebble surface preset (river, zen, mosaic, beach, stream) |
| `-roundness roundness` | `0.75` | pebble silhouette and crown roundness (0..1) |
| `-scale scale` | `1` | tiling scale multiplier (0.25..4) |
| `-seed seed` | `42` | deterministic integer seed for pebble placement and mineral variation |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 1..4096, instead of -width and -height |
| `-wetness wetness` | `0.3` | surface wetness and specular sheen (0..1; uses preset default when omitted) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln gen tex pegboard

Synthesize seamless procedural pegboard, tool-wall, and perforated grille PBR textures (masonite, metal, hex).

```sh
kiln gen tex pegboard [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for 5-map PBR PNGs (required) |
| `-repeat repeats` | `8` | perforation grid repeats per tile (2..64) |
| `-seed seed` | `42` | deterministic integer seed for grain and wear variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `masonite` | perforated board style (masonite, metal, hex) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color tint override for the board surface |
| `-wear wear` | `0.35` | surface scuff, oil, and edge-chip wear intensity (0..1) |

## kiln gen tex perforatedmetal

Synthesize seamless procedural perforated steel sheet, slotted ventilation panel, and micro-perforated speaker grille PBR textures (albedo, normal, roughness, AO, height).

```sh
kiln gen tex perforatedmetal [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for PBR PNG maps: albedo.png, normal.png, roughness.png, ao.png, height.png (required) |
| `-repeat repeats` | `4` | perforation grid repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for grain, foam, and wear variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `round` | perforated metal style (round, slotted, speaker) |
| `-tint #RRGGBB` |  | optional base metal or paint #RRGGBB hex color override |
| `-wear wear` | `0.15` | surface wear, edge scratching, and oxidation factor (0..1) |

## kiln gen tex perforatedsteel

Synthesize seamless procedural perforated sheet-metal PBR textures (staggered round-hole grate, slotted louver vent, hex acoustic grille).

```sh
kiln gen tex perforatedsteel [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `4` | pattern tile repeats per edge (1..16) |
| `-seed seed` | `42` | deterministic integer seed for surface variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `round` | perforated sheet style (round, slotted, hex) |
| `-tint tint` | `galvanized` | sheet-metal finish tint (galvanized, gunmetal, stainless, anodized, rust) |
| `-wear wear` | `0.3` | punch-edge burr burnish, oxidation, rust, and grime wear intensity (0..1) |

## kiln gen tex perlin

Synthesize mathematically seamless periodic Perlin FBM, ridged, billow, domain-warped, and 3-channel RGB noise textures.

```sh
kiln gen tex perlin [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `256` | output texture height in pixels (16..4096) |
| `-invert` |  | invert output values (1 - v) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lacunarity multiplier` | `2` | integer frequency multiplier per octave (2..4) |
| `-mode mode` | `fbm` | noise synthesis mode (fbm, ridged, billow, warped, rgb) |
| `-normalize` | `true` | stretch output range cleanly to \[0, 1\] |
| `-o file` |  | output Perlin noise PNG file (required) |
| `-octaves octaves` | `4` | fractal octaves count (1..8) |
| `-persistence gain` | `0.5` | amplitude gain per octave (0..1\] |
| `-scale period` | `4` | base integer tiling period (1..128) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-warp amplitude` | `0.35` | periodic domain warp amplitude (0..4) |
| `-width width` | `256` | output texture width in pixels (16..4096) |

## kiln gen tex pinebark

Synthesize seamless procedural ponderosa pine, redwood fibrous, and wildfire-charred conifer bark PBR textures.

```sh
kiln gen tex pinebark [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeat` | `4` | periodic bark plate or ridge repeat frequency (1..16) |
| `-seed seed` | `42` | deterministic integer seed for bark plates and fissures |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `ponderosa` | conifer bark style (ponderosa, redwood, charred) |
| `-tint #RGB` |  | optional #RGB or #RRGGBB hex tint applied to bark albedo |
| `-wear wear` | `0.3` | bark weathering, flaking, moss, or ash wear factor (0..1) |

## kiln gen tex plaster

Synthesize seamless tileable procedural Venetian stucco, rough adobe plaster, painted drywall, and peeling antique wallpaper PBR/height textures.

```sh
kiln gen tex plaster [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-damage intensity` | `0.2` | hairline cracks, water-stain mottling, and peeling intensity (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map (trowel ridges bright, pits/cracks/peeled-undercoat dark) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `stucco` | plaster synthesis mode (stucco, adobe, drywall, peeling) |
| `-o file` |  | output plaster texture PNG file (required) |
| `-preset preset` | `warm-cream` | architectural plaster palette preset (warm-cream, terracotta-adobe, sage-stucco, aged-ochre, haunted-teal, gallery-white) |
| `-roughness amplitude` | `0.4` | surface troweling and grit bump amplitude (0..1) |
| `-scale frequency` | `4` | base integer periodic frequency for seamless tiling (1..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex plastercrack

Synthesize seamless procedural spider-cracked aged lime plaster, exposed wooden lath-and-plaster ruin wall, and damp mold-stained cellar plaster PBR maps.

```sh
kiln gen tex plastercrack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for albedo.png, normal.png, roughness.png, ao.png, and height.png (required) |
| `-repeat repeat` | `3` | base seamless tile pattern repeat frequency (1..16) |
| `-seed seed` | `1` | deterministic integer seed for cracks, spalling, wood grain, and stains |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `aged` | plaster degradation style (aged, lath, damp) |
| `-tint #RRGGBB` |  | optional base plaster #RRGGBB hex color override |
| `-wear intensity` | `0.45` | cracking, spalling, lath exposure, and mold/damp intensity (0..1) |

## kiln gen tex poolwater

Synthesize seamless procedural swimming pool caustic water, tropical turquoise lagoon, and woodland pond ripple PBR texture maps.

```sh
kiln gen tex poolwater [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for albedo.png, normal.png, roughness.png, ao.png, and height.png (required) |
| `-repeat repeat` | `3` | pattern tiling repeat count per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for waves, caustics, and surface detail |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `pool` | water surface style (pool, lagoon, pond) |
| `-tint #RRGGBB` |  | optional water color override #RRGGBB hex tint |
| `-wear intensity` | `0.35` | ripple choppiness and wind turbulence intensity (0..1) |

## kiln gen tex porcelain

Synthesize seamless procedural glazed porcelain, Ming blue-and-white ceramic, and crackle-glazed jade celadon PBR textures.

```sh
kiln gen tex porcelain [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required) |
| `-repeat repeats` | `3` | pattern repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for glaze pooling, crackle, and brushwork |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `bone` | porcelain glaze style (bone, ming, celadon) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color tint override for the glaze body |
| `-wear wear` | `0.15` | surface wear, micro-scratches, crazing, and glaze aging factor (0..1) |

## kiln gen tex quilt

Synthesize seamless procedural diamond-quilted tufted Chesterfield leather, padded satin, and channel-quilted upholstery PBR textures.

```sh
kiln gen tex quilt [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for 5 PBR PNG maps (required) |
| `-repeat repeats` | `4` | quilt pattern repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for grain, mottling, and wear variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `chesterfield` | quilted upholstery style (chesterfield, diamond, channel) |
| `-tint color` |  | optional base upholstery color (#RRGGBB hex or named tint: oxblood, cognac, espresso, emerald, navy, ivory, charcoal, burgundy) |
| `-wear wear` | `0.2` | surface patina, crest scuffing, and crease wear intensity (0..1) |

## kiln gen tex quiltedleather

Synthesize seamless procedural diamond-tufted Chesterfield, sports-car stitched, and padded gambeson leather PBR textures.

```sh
kiln gen tex quiltedleather [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `4` | diamond tuft repeats per edge (1..16) |
| `-seed seed` | `42` | deterministic integer seed for hide grain and variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `chesterfield` | quilted leather style (chesterfield, sportscar, gambeson) |
| `-tint tint` | `oxblood` | leather dye tint (oxblood, cognac, espresso, obsidian, olive) |
| `-wear wear` | `0.3` | patina, scuffing, and crease wear intensity (0..1) |

## kiln gen tex ramp

Generate procedural color ramp, particle glow, vignette, checker or calibration grid PNG textures.

```sh
kiln gen tex ramp [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle degrees` |  | orientation angle in degrees for linear and angular ramps |
| `-cells count` | `8` | subdivision count per axis for checker and grid types (2..128) |
| `-gamma exponent` | `1` | falloff curve exponent (0.1..8.0) |
| `-gradient file` |  | also write the ramp's colours as an NSGo Game gradient resource file \<name>.gradient.yaml, stop for stop, or with extra stops where -gamma or -smooth bends the mix |
| `-height pixels` | `256` | output height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-line-width pixels` | `2` | grid line thickness in pixels for grid type (1..16) |
| `-o file` |  | output PNG file (required) |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 1..4096, instead of -width and -height |
| `-smooth` |  | use smoothstep interpolation between ramp stops instead of linear |
| `-stops stops` |  | comma-separated hex color stops (#RRGGBB or #RRGGBBAA with optional :pos in 0..1; defaults to #000000,#ffffff) |
| `-type type` | `linear` | ramp type (linear, radial, angular, diamond, checker or grid) |
| `-width pixels` | `256` | output width in pixels (1..4096) |

## kiln gen tex rattan

Synthesize seamless procedural woven rattan, wicker, and Viennese cane PBR textures (albedo, normal, roughness, AO, height).

```sh
kiln gen tex rattan [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `6` | weave pattern repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for strand and fiber variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `cane` | woven rattan style (cane, wicker, herringbone) |
| `-tint tint` | `natural` | rattan finish tint (natural, honey, walnut, bleached, ebony) |
| `-wear wear` | `0.15` | surface wear, fiber fray, and patina aging factor (0..1) |

## kiln gen tex redclay

Synthesize seamless procedural red laterite, terracotta earth, and eroded canyon clay PBR texture maps.

```sh
kiln gen tex redclay [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for PBR PNG maps (albedo, normal, roughness, ao, height; required) |
| `-repeat repeat` | `2` | periodic pattern repeat count per tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed for mineral, crack, and pebble variation |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `laterite` | red clay terrain style (laterite, terracotta, canyon) |
| `-tint #RRGGBB` |  | optional base clay #RRGGBB hex color tint override |
| `-wear wear` | `0.35` | weathering, desiccation cracking, and dust wear (0..1) |

## kiln gen tex ribbedrubber

Synthesize seamless procedural anti-slip ribbed rubber floor runner, gym speckled cable-mat, and truck-bed liner PBR textures.

```sh
kiln gen tex ribbedrubber [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for 5-map PBR PNG set (required) |
| `-repeat repeats` | `4` | rib or mat cell repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for micro-pebble grain, EPDM speckles, and wear variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `corrugated` | anti-slip rubber style (corrugated, gym, truckbed) |
| `-tint tint` | `charcoal` | rubber compound color tint (charcoal, black, slate, terracotta, safety) |
| `-wear wear` | `0.2` | scuffing, crown abrasion, and groove dust wear (0..1) |

## kiln gen tex roof

Synthesize seamless procedural terracotta, slate, thatch, and standing-seam metal roof PBR textures.

```sh
kiln gen tex roof [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cols columns` | `8` | tile or panel columns across X (2..64) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map instead of RGB albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `terracotta` | roofing geometry mode (terracotta, slate, thatch, standing-seam) |
| `-moss coverage` |  | mossy lichen seam coverage (0..1) |
| `-o file` |  | output roof texture PNG file (required) |
| `-preset preset` | `tuscan-clay` | material color preset (tuscan-clay, english-slate, cottage-thatch, copper-patina, charcoal-zinc, japanese-kawara) |
| `-rows rows` | `8` | tile or eaves rows across Y (2..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-wear wear` | `0.2` | per-tile tonal aging, soot, and edge chipping wear (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex roofing

Synthesize seamless procedural terracotta, slate, scallop, wood shake, and thatch roofing PBR texture sets.

```sh
kiln gen tex roofing [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 #RRGGBB` |  | primary tile #RRGGBB hex color (defaults to style palette) |
| `-color2 #RRGGBB` |  | secondary tile #RRGGBB hex color (defaults to style palette) |
| `-cols columns` | `8` | tile or shingle columns across X (1..64) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output mode (albedo, height, roughness, mask) |
| `-moss amount` | `0.1` | moss and lichen overlap weathering amount (0..1) |
| `-moss-color #RRGGBB` | `#4A6132` | moss and lichen #RRGGBB hex color |
| `-o file` |  | output primary roofing texture PNG file (required) |
| `-out-height file` |  | optional grayscale heightmap PNG file |
| `-out-mask file` |  | optional tile-vs-seam mask PNG file |
| `-out-roughness file` |  | optional grayscale roughness PNG file |
| `-rows rows` | `8` | tile or shingle rows across Y (1..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 1..4096, instead of -width and -height |
| `-style style` | `terracotta` | roofing tile style (terracotta, slate, scallop, shake, thatch) |
| `-wear variation` | `0.2` | surface chipping and weathering variation (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln gen tex rubbergrid

Synthesize seamless procedural studded, perforated, and ribbed rubber flooring PBR textures (albedo, normal, roughness, AO, height).

```sh
kiln gen tex rubbergrid [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for PBR PNG maps (albedo, normal, roughness, ao, height) (required) |
| `-repeat repeats` | `4` | pattern repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for grain, scuff, and dust variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `coin` | rubber flooring style (coin, perforated, ribbed) |
| `-tint #RRGGBB` |  | optional #RRGGBB or #RGB hex base rubber color override |
| `-wear wear` | `0.25` | surface wear, scuffing, and dust accumulation factor (0..1) |

## kiln gen tex rubbermat

Synthesize seamless procedural rubber mat PBR textures (gym, drainage, ribbed, puzzle).

```sh
kiln gen tex rubbermat [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeat` | `4` | pattern tile repeat count per edge (1..32) |
| `-seed seed` | `42` | deterministic integer seed for rubber grain and wear variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `gym` | rubber mat style (gym, drainage, ribbed, puzzle) |
| `-tint tint` | `charcoal` | base rubber tint (charcoal, slate, navy, terracotta, forest or #RRGGBB) |
| `-wear wear` | `0.25` | surface scuffing, dust, and traffic wear intensity (0..1) |

## kiln gen tex rune

Synthesize procedural arcane magic circle, eldritch sigil, sci-fi holo-ring, and alchemy floor rune decals.

```sh
kiln gen tex rune [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bg #RRGGBB` | `#000000` | background #RRGGBB hex color used when -transparent=false |
| `-color #RRGGBB` | `#38BDF8` | emissive rune #RRGGBB hex color (hot white core with tinted glow) |
| `-glow radius` | `6` | soft outer emissive glow halo radius in pixels (0..24) |
| `-height height` | `512` | output decal height in pixels (64..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-line-width thickness` | `3` | primary stroke thickness in pixels (1..16) |
| `-o file` |  | output rune decal PNG file (required) |
| `-points order` | `6` | inscribed star/polygon symmetry order (3..12) |
| `-seed seed` | `1` | deterministic RNG seed for procedural rune glyphs and arc gaps |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 64..4096, instead of -width and -height |
| `-style style` | `arcane` | rune decal style (arcane, eldritch, holo, alchemy) |
| `-transparent` | `true` | transparent alpha background for floor decals (false renders opaque background for additive blending) |
| `-width width` | `512` | output decal width in pixels (64..4096) |

## kiln gen tex rust

Synthesize seamless tileable procedural iron rust, peeling industrial paint, copper verdigris patina, and rain-streak corrosion PBR textures.

```sh
kiln gen tex rust [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base #RRGGBB` |  | base metal or paint #RRGGBB hex color override (defaults to mode palette) |
| `-coverage coverage` | `0.55` | rust or corrosion coverage fraction (0.05..0.95) |
| `-drips intensity` | `0.35` | vertical downward streak bleeding intensity (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mask` |  | output grayscale corrosion/roughness mask (0=clean metal/paint, 255=heavy corrosion) |
| `-mode mode` | `iron-rust` | corrosion synthesis mode (iron-rust, peeling-paint, verdigris, rain-streaks) |
| `-o file` |  | output rust texture PNG file (required) |
| `-rust #RRGGBB` |  | primary oxide or patina #RRGGBB hex color override (defaults to mode palette) |
| `-scale frequency` | `6` | base integer periodic frequency for seamless tiling (1..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex rustplate

Synthesize seamless procedural weathered ship-hull steel plate, peeling painted bulkhead, and flaked oxide corrosion PBR maps.

```sh
kiln gen tex rustplate [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory or file prefix for 5-map PBR PNGs (albedo, normal, roughness, ao, height; required) |
| `-repeat repeat` | `2` | plate grid tile repeat count across U and V (1..16) |
| `-seed seed` | `42` | deterministic integer seed for plate variation, rust streaks, and oxide scales |
| `-size pixels` | `512` | square texture resolution in pixels (32..2048) |
| `-style style` | `hull` | corroded steel plate style (hull, peeling, flaked) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color tint override for base steel or paint |
| `-wear intensity` | `0.55` | corrosion, rust-bleed, paint peeling, and pitting intensity (0..1; uses style default when omitted) |

## kiln gen tex rustysteel

Generate seamless procedural corroded shipyard hull, flaking red-oxide Corten weathering steel, and blistered painted industrial steel PBR textures.

```sh
kiln gen tex rustysteel [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for 5-map PBR PNG set (required) |
| `-repeat repeat` | `4` | integer periodic plate/pattern repeat count per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for corrosion pits, rust flakes, drips, and blisters |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `hull` | corroded steel surface style (hull, corten, blistered) |
| `-tint tint` | `oxide` | oxide or industrial paint tint (oxide, corten, navy, ochre, slate, crimson or #RRGGBB) |
| `-wear wear` | `0.55` | corrosion, pitting, rust bleed-through, and paint flaking wear coverage (0..1) |

## kiln gen tex sand

Synthesize seamless tileable procedural desert sand ripples, wet beach sand, cracked dry mudflats, and riverbed gravel PBR/height textures.

```sh
kiln gen tex sand [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-grain amplitude` | `0.25` | fine mineral sand grain micro-noise amplitude (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map (ripple crests and pebbles bright, troughs and cracks dark) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `ripples` | terrain synthesis mode (ripples, beach, cracked-mud, gravel) |
| `-o file` |  | output sand texture PNG file (required) |
| `-preset preset` | `sahara` | mineral color preset (sahara, red-mars, white-coral, black-volcanic, dry-clay, river-pebble) |
| `-scale frequency` | `8` | integer periodic ripple or plate frequency for seamless tiling (2..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-warp distortion` | `0.6` | wind-drift domain-warp distortion (0..4) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex sanddune

Synthesize seamless procedural wind-rippled desert sand dunes, wet beach tide ripples, and Martian red dune PBR textures.

```sh
kiln gen tex sanddune [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `6` | primary ripple wave repeats per tile (2..32) |
| `-seed seed` | `42` | deterministic integer seed for dune ripples and grain variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `sahara` | sand terrain style (sahara, beach, mars) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color tint blended over the style palette |
| `-wear intensity` | `0.35` | surface erosion, trough debris, or water-film intensity (0..1; uses style default when omitted) |

## kiln gen tex sanddunes

Synthesize seamless procedural wind-rippled desert sand dunes, damp shoreline sand, and Martian regolith PBR textures.

```sh
kiln gen tex sanddunes [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for PBR PNG maps (albedo, normal, roughness, ao, height) (required) |
| `-repeat repeat` | `4` | primary wind or wave ripple repeat count per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for ripples, grains, and weathering |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `sahara` | sand dune style (sahara, shore, mars) |
| `-tint #RRGGBB` |  | optional base sand #RRGGBB hex color override |
| `-wear intensity` | `0.35` | wind scour, trough sediment, shell, or gravel intensity (0..1) |

## kiln gen tex sandstone

Synthesize procedural seamless stratified desert sandstone, red canyon cliff, Egyptian masonry, badlands, and columnar cliff PBR textures.

```sh
kiln gen tex sandstone [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 color` | `#c86d3b` | primary hex RGB mineral color (e.g. #c86d3b) |
| `-color2 color` | `#e2b07a` | secondary hex RGB mineral color (e.g. #e2b07a) |
| `-erosion intensity` | `0.45` | wind-warp and vertical fracture intensity (0..1) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, height, roughness, mask) |
| `-o file` |  | output sandstone PNG file (required) |
| `-out-height file` |  | optional companion seamless grayscale heightmap PNG file |
| `-out-mask file` |  | optional companion hard-strata vs crevice mask PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness PNG file |
| `-seed seed` | `1` | deterministic integer seed for geological strata and crack variation |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 1..4096, instead of -width and -height |
| `-strata count` | `10` | horizontal sedimentary layer frequency count (3..24) |
| `-style style` | `canyon` | sandstone geological style (canyon, desert, blocks, badlands, cliff) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln gen tex sandstonewall

Synthesize seamless procedural Sahara ashlar sandstone, Petra rose-red stratified temple masonry, and sun-baked adobe mudbrick plaster PBR maps.

```sh
kiln gen tex sandstonewall [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for seamless PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required) |
| `-repeat repeat` | `4` | masonry course repeat factor per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for block layout, strata, and erosion |
| `-size size` | `512` | square output texture size in pixels (16..4096) |
| `-style style` | `ashlar` | sandstone masonry style (ashlar, petra, adobe) |
| `-tint #RRGGBB` |  | optional base sandstone #RRGGBB hex color override |
| `-wear factor` | `0.35` | wind erosion, plaster spalling, and mortar recession factor (0..1) |

## kiln gen tex satin

Synthesize seamless procedural bridal champagne silk satin, draped crimson gown satin, kimono brocade, shot-silk taffeta, and quilted satin PBR textures.

```sh
kiln gen tex satin [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-fold-depth depth` | `0.55` | drape fold and pillow puff depth (0..1) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, height, ao) |
| `-o file` |  | output primary satin PNG file (required) |
| `-out-ao file` |  | optional companion grayscale ambient occlusion map PNG file |
| `-out-height file` |  | optional companion grayscale displacement/height map PNG file |
| `-out-normal file` |  | optional companion tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness map PNG file |
| `-preset preset` | `champagne` | silk satin material preset (champagne, crimson, kimono, shotsilk, quilted) |
| `-quilt-size count` | `6` | diamond quilt or kimono motif cell count per tile (2..24) |
| `-scale scale` | `1` | drape and motif tiling scale multiplier (0.25..8) |
| `-seed seed` | `1` | deterministic integer seed for drape and weave variation |
| `-sheen sheen` | `0.75` | directional silk luster and specular sheen (0..1) |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 1..4096, instead of -width and -height |
| `-thread-density density` | `96` | satin warp/weft thread density per tile (16..512) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln gen tex scale

Generate seamless procedural dragon, scale-mail armor, and koi fish scale PBR textures.

```sh
kiln gen tex scale [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cols columns` | `8` | overlapping scale columns across X (2..64) |
| `-height height` | `256` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, metallic, ao, height) |
| `-o file` |  | primary output scale texture PNG file (required) |
| `-out-albedo file` |  | optional companion seamless albedo PNG file |
| `-out-ao file` |  | optional companion seamless grayscale ambient occlusion PNG file |
| `-out-height file` |  | optional companion seamless grayscale heightmap PNG file |
| `-out-metallic file` |  | optional companion seamless grayscale metallic PNG file |
| `-out-normal file` |  | optional companion seamless tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion seamless grayscale roughness PNG file |
| `-overlap overlap` | `0.55` | imbricated scale overlap factor (0.1..0.9) |
| `-rows rows` | `10` | overlapping scale rows across Y (2..64) |
| `-seed seed` | `42` | deterministic integer seed for scale jitter, pigment, and micro-detail |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-style style` | `dragon` | scale material and geometry style (dragon, armor, koi) |
| `-wear intensity` | `0.35` | edge wear, patina, or organic mottling intensity (0..1) |
| `-width width` | `256` | output texture width in pixels (16..4096) |

## kiln gen tex scales

Synthesize seamless procedural dragon/fish scales, roof shingles, and scale-mail armor PBR textures.

```sh
kiln gen tex scales [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 #RRGGBB` |  | override scale center/highlight #RRGGBB color |
| `-color2 #RRGGBB` |  | override scale edge/shadow #RRGGBB color |
| `-cols columns` | `8` | scale columns across X (2..64) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map instead of RGB albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output scale texture PNG file (required) |
| `-pattern pattern` | `dragon` | overlapping scale pattern (dragon, fish, shingles, armor) |
| `-preset preset` | `emerald-dragon` | material color preset (emerald-dragon, crimson-wyrm, koi-gold, slate-roof, cedar-shingle, steel-lamellar) |
| `-rows rows` | `10` | scale rows across Y (2..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-variation jitter` | `0.2` | per-scale color and value jitter (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex scalesarmor

Synthesize seamless procedural medieval steel scale mail, gilded dragon-scale cuirass, and oxidized bronze lamellar armor PBR maps.

```sh
kiln gen tex scalesarmor [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for albedo.png, normal.png, roughness.png, ao.png, and height.png (required) |
| `-repeat repeat` | `4` | seamless scale grid repeat factor (1..32) |
| `-seed seed` | `42` | deterministic integer seed for forging, scratches, and patina |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `steel` | scale armor style (steel, dragon, bronze) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex base metal or lacquer tint override |
| `-wear intensity` | `0.35` | surface wear, scratches, polish, and patina intensity (0..1) |

## kiln gen tex scifi

Synthesize seamless procedural sci-fi hull paneling, bulkhead plating, deck grating, cyberpunk conduits, and weathered starship PBR textures.

```sh
kiln gen tex scifi [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bevel width` | `0.035` | panel seam bevel width (0.002..0.25) |
| `-emissive` | `true` | generate emissive status strips, conduits, and indicator accents |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory (writes albedo/normal/roughness/metallic/height/ao/emissive PNGs) or .png file prefix (required) |
| `-panels density` | `4` | base panel grid subdivision density (1..32) |
| `-preset preset` | `hull` | sci-fi paneling material preset (hull, corridor, bulkhead, deck, cyber, weathered) |
| `-seed seed` | `1` | deterministic integer seed for panel layout, greebles, and surface wear |
| `-size pixels` | `512` | square texture resolution in pixels (32..4096) |
| `-wear intensity` | `0.25` | edge wear, scratches, and grime intensity (0..1; uses preset default when omitted) |

## kiln gen tex scratches

Synthesize seamless tileable procedural micro-scratches, weapon gouges, brushed wear, and spiderweb impact crack PBR masks.

```sh
kiln gen tex scratches [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-alpha-mask` |  | output transparent-background PNG where scratch intensity drives alpha |
| `-angle degrees` |  | preferred orientation in degrees (used in directional mode) |
| `-count N` | `180` | number of scratches or crack branches N (1..5000) |
| `-curvature bend` | `0.35` | quadratic Bezier arc bend (0..2) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-invert` |  | output dark scratches on white background instead of bright scratches on black |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-line-width width` | `1.5` | peak scratch stroke width in pixels (0.5..24) |
| `-max-len length` | `0.22` | maximum stroke length as fraction of image diagonal (0..1\] |
| `-min-len length` | `0.04` | minimum stroke length as fraction of image diagonal (0..1\] |
| `-mode mode` | `micro` | scratch synthesis mode (micro, gouges, directional, cracks) |
| `-o file` |  | output scratches texture PNG file (required) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-spread spread` | `15` | angular spread in degrees for directional mode (0..180) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex sequin

Synthesize seamless procedural overlapping metallic sequin, iridescent disc, and spangle fabric PBR textures (round, diamond, mermaid).

```sh
kiln gen tex sequin [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `12` | sequin column repeats per tile (2..64) |
| `-seed seed` | `42` | deterministic integer seed for disc tilt, shimmer, and flip variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `round` | sequin geometry style (round, diamond, mermaid) |
| `-tint tint` | `gold` | metallic or iridescent tint (gold, silver, rose, emerald, sapphire, obsidian, holo, or #RRGGBB; defaults by style when omitted) |
| `-wear amount` | `0.12` | surface scuffing, micro-scratches, and edge tarnish amount (0..1) |

## kiln gen tex shingle

Synthesize seamless procedural cedar wood shake, Victorian fish-scale, asphalt, mossy cabin, and diamond slate roof shingle PBR textures.

```sh
kiln gen tex shingle [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cols columns` | `6` | shingle columns across X (2..64) |
| `-grain-strength intensity` | `0.65` | wood grain, mineral grit, or slate cleavage intensity (0..1.5) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output channel mode (albedo, normal, roughness, height, ao) |
| `-moss-amount amount` | `0.2` | damp moss and lichen growth amount under overhangs (0..1) |
| `-o file` |  | output primary shingle texture PNG file (required) |
| `-out-albedo file` |  | optional companion albedo PNG file |
| `-out-ao file` |  | optional companion grayscale ambient occlusion map PNG file |
| `-out-height file` |  | optional companion grayscale heightmap PNG file |
| `-out-normal file` |  | optional companion tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness map PNG file |
| `-overlap overlap` | `0.35` | course overhang overlap fraction (0.05..0.75) |
| `-preset preset` | `cedar` | shingle material and geometry preset (cedar, fishscale, asphalt, mossy, diamond) |
| `-rows rows` | `8` | shingle course rows across Y (2..64) |
| `-seed seed` | `1` | deterministic integer seed for shingle variation |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-weathering amount` | `0.35` | surface aging, fading, and edge wear amount (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex shoji

Synthesize seamless procedural Japanese shoji washi-paper screen, kumiko cedar lattice, and koshi panel PBR textures.

```sh
kiln gen tex shoji [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for 5-map PBR PNG set (required) |
| `-repeat repeats` | `4` | lattice cell repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for wood grain, washi fibers, and wear variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `grid` | Japanese shoji lattice style (grid, asanoha, koshi) |
| `-tint tint` | `hinoki` | wood and washi color tint (hinoki, cedar, smoked, ebony, ivory) |
| `-wear wear` | `0.2` | paper aging, foxing, and wood patina wear (0..1) |

## kiln gen tex silverplate

Synthesize seamless procedural mirror-polished sterling silver, ornate chased Baroque silverware engraving, and tarnished antique pewter-silver armor plate PBR texture sets.

```sh
kiln gen tex silverplate [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png; required) |
| `-repeat repeat` | `3` | integer periodic motif repeat across the tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed for surface variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `sterling` | silver plate style (sterling, engraved, tarnished) |
| `-tint #RRGGBB` |  | optional #RRGGBB or #RGB hex color override for the silver alloy |
| `-wear wear` | `0.25` | surface handling smudge, patina, and scratch wear (0..1) |

## kiln gen tex skin

Synthesize seamless procedural character skin pores, reptilian hide, undead decay, and alien chitin PBR textures.

```sh
kiln gen tex skin [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-blemishes blemishes` | `0.25` | freckles, mottling, and vein/scar pigmentation blemishes (0..1) |
| `-depth depth` | `0.5` | pore and crease bump relief depth (0.05..1) |
| `-height height` | `512` | output texture height in pixels (32..4096) |
| `-heightmap` |  | output grayscale micro-pore/bump heightmap instead of color albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `pores` | skin surface mode (pores, reptile, undead, chitin) |
| `-o file` |  | output skin texture PNG file (required) |
| `-preset preset` | `warm-fair` | color palette preset (warm-fair, olive-tan, deep-umber, orc-green, undead-ash, alien-crimson) |
| `-scale scale` | `16` | periodic pore or scale repeat scale across the tile (4..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 32..4096, instead of -width and -height |
| `-width width` | `512` | output texture width in pixels (32..4096) |

## kiln gen tex sky

Synthesize seamless 360-degree equirectangular skybox dome textures with Rayleigh/Mie scattering, sun, clouds, stars, and aurora.

```sh
kiln gen tex sky [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-clouds fraction` | `0.35` | upper-hemisphere cloud cover fraction (0..1) |
| `-ground #RRGGBB` |  | lower-hemisphere ground bounce #RRGGBB hex color (defaults to preset) |
| `-height height` | `512` | output skybox height in pixels (32..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output equirectangular skybox PNG file (required) |
| `-preset preset` | `day` | sky dome preset (day, sunset, night, aurora, overcast, alien) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 32..4096, instead of -width and -height |
| `-stars density` | `-1` | starfield density (0..1, or -1 for preset default) |
| `-sun-azimuth degrees` | `180` | sun compass heading degrees (0..360) |
| `-sun-elevation degrees` |  | sun elevation degrees (-30..90; defaults per preset) |
| `-turbidity turbidity` | `2.5` | atmospheric Mie haze turbidity (1..10) |
| `-width width` | `1024` | output skybox width in pixels (32..4096) |

## kiln gen tex slate

Synthesize seamless procedural cleaved slate, hexagonal basalt, shale cliff, obsidian, and slate tile PBR textures.

```sh
kiln gen tex slate [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 #RRGGBB` |  | primary rock #RRGGBB hex color (defaults to style palette) |
| `-color2 #RRGGBB` |  | secondary rock #RRGGBB hex color (defaults to style palette) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output mode (albedo, height, roughness, mask) |
| `-o file` |  | output primary slate texture PNG file (required) |
| `-out-height file` |  | optional grayscale heightmap PNG file |
| `-out-mask file` |  | optional shelf-vs-crevice mask PNG file |
| `-out-roughness file` |  | optional grayscale roughness PNG file |
| `-scale frequency` | `8` | fracture or column spatial frequency (1..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-sharpness sharpness` | `0.7` | cleavage step and facet sharpness (0..1) |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 1..4096, instead of -width and -height |
| `-style style` | `cleaved` | dark rock and slate style (cleaved, basalt, shale, obsidian, tiles) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln gen tex slatecliff

Synthesize seamless procedural stratified slate cliff, sedimentary red-ochre canyon rock layers, and coastal wet-sheen sea-cliff shale PBR textures.

```sh
kiln gen tex slatecliff [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `4` | strata pattern repeats per edge (1..16) |
| `-seed seed` | `42` | deterministic integer seed for geological variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `slate` | cliff rockface style (slate, canyon, shale) |
| `-tint tint` | `bluegrey` | mineral rockface tint (bluegrey, ochre, charcoal, moss, iron) |
| `-wear wear` | `0.35` | erosion, crevice debris, and weathering wear intensity (0..1) |

## kiln gen tex slatefloor

Synthesize seamless procedural cleft slate flagstone and architectural stone floor tile PBR textures.

```sh
kiln gen tex slatefloor [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `4` | tile course repeats per edge (1..16) |
| `-seed seed` | `42` | deterministic integer seed for surface variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `ashlar` | slate floor style (ashlar, multicolor, honed) |
| `-tint tint` | `charcoal` | slate stone tint (charcoal, bluegrey, autumn, sage, graphite) |
| `-wear wear` | `0.3` | surface scuffing, edge chipping, and crevice dust wear intensity (0..1) |

## kiln gen tex slateroof

Synthesize seamless procedural overlapping slate roof shingle PBR maps (rectangular Welsh slate, scalloped fish-scale, and weathered mossy slate).

```sh
kiln gen tex slateroof [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for PBR maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required) |
| `-repeat repeat` | `4` | shingle column repeat count per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for tile variation and weathering |
| `-size size` | `512` | square output texture size in pixels (16..4096) |
| `-style style` | `rectangular` | slate roof shingle style (rectangular, scalloped, mossy) |
| `-tint #RRGGBB` |  | optional slate base tint #RRGGBB hex color override |
| `-wear wear` | `0.35` | weathering, chipping, and moss/lichen wear intensity (0..1) |

## kiln gen tex slime

Synthesize seamless tileable toxic acid slime, bubbling swamp ooze, alien bio-membrane, and ectoplasm textures.

```sh
kiln gen tex slime [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bubbles density` | `0.6` | bubble and blister density and dome prominence (0..1) |
| `-emissive` |  | output pure glowing neon-core emissive mask on black |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale heightmap (domed bubbles and veins bright, troughs dark) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `bubbles` | slime synthesis mode (bubbles, veins, swamp, ectoplasm) |
| `-o file` |  | output slime texture PNG file (required) |
| `-phase phase` |  | periodic bubbling and pulsing animation phase in \[0, 1) (0.0 and 1.0 match bit-for-bit) |
| `-preset preset` | `toxic-green` | color palette preset (toxic-green, alien-purple, swamp-murk, ecto-cyan, amber-ichor) |
| `-scale frequency` | `6` | integer periodic cell frequency for seamless tiling (2..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex smoke

Synthesize volumetric smoke puff, exhaust plume, dust cloud, and explosion VFX sprites.

```sh
kiln gen tex smoke [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-density density` | `0.75` | peak smoke opacity density (0.1..1) |
| `-height height` | `256` | output sprite height in pixels (32..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-light #RRGGBB` | `#E2E8F0` | lit highlight smoke tint #RRGGBB hex color |
| `-mode mode` | `puff` | volumetric smoke mode (puff, plume, dust, explosion) |
| `-o file` |  | output volumetric smoke sprite PNG file (required) |
| `-phase phase` |  | periodic swirling turbulence phase in \[0, 1) (0.0 and 1.0 match bit-for-bit) |
| `-seed seed` | `1` | deterministic RNG seed |
| `-shadow #RRGGBB` | `#334155` | shadowed underside smoke tint #RRGGBB hex color |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 32..4096, instead of -width and -height |
| `-softness softness` | `0.4` | outer edge feather softness (0.05..1) |
| `-turbulence turbulence` | `0.6` | curl/fBm billow turbulence distortion (0..2) |
| `-width width` | `256` | output sprite width in pixels (32..4096) |

## kiln gen tex snow

Synthesize seamless tileable procedural fresh powder snow, wind-swept alpine drifts, packed trail footprints, and road slush PBR or height textures.

```sh
kiln gen tex snow [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-depth contrast` | `0.5` | shadow and height relief contrast (0.05..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map (drift crests bright, shadow troughs and footprints dark) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `powder` | snow surface synthesis mode (powder, drifts, packed, slush) |
| `-o file` |  | output snow texture PNG file (required) |
| `-preset preset` | `alpine-blue` | snow lighting and color preset (alpine-blue, sunset-pink, overcast-gray, arctic-teal, urban-slush) |
| `-scale frequency` | `6` | integer periodic drift frequency for seamless tiling (2..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-sparkle density` | `0.3` | crystalline ice-glint sparkle density (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex snowdrift

Synthesize seamless procedural wind-sculpted arctic snowdrifts, sun-glazed snowpack, and slushy trodden winter snow PBR maps.

```sh
kiln gen tex snowdrift [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required) |
| `-repeat repeats` | `3` | wind drift pattern repeats across tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for snowdrift variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `powder` | snowdrift surface style (powder, crust, slush) |
| `-tint color` |  | optional snow albedo #RRGGBB hex color override |
| `-wear wear` | `0.35` | wind scour, refreeze glaze, or slush rut wear (0..1) |

## kiln gen tex snowtrack

Synthesize seamless procedural snow track PBR textures (tire ruts, groomed corduroy, and boot-trampled trail).

```sh
kiln gen tex snowtrack [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output directory or file prefix for 5-map PBR PNGs (required) |
| `-repeat repeats` | `2` | periodic track or rib repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for drift, tracks, and crystal sparkle |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `tire` | snow track style (tire, corduroy, trail) |
| `-tint tint` | `fresh` | snow and ice color tint (fresh, alpine, slush, twilight) |
| `-wear wear` | `0.35` | compaction, slush thaw, and grit wear intensity (0..1) |

## kiln gen tex solarcell

Synthesize seamless procedural photovoltaic solar panel PBR textures (mono, satellite, thinfilm).

```sh
kiln gen tex solarcell [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory (writes albedo/normal/roughness/ao/height PNGs) or .png file prefix (required) |
| `-repeat repeats` | `4` | solar cell grid repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for wafer variation, grain shimmer, and weathering |
| `-size pixels` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `mono` | photovoltaic solar panel style (mono, satellite, thinfilm) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color tint override for the photovoltaic wafer palette |
| `-wear amount` | `0.15` | surface dust, micro-scratches, and glass hazing amount (0..1) |

## kiln gen tex spark

Generate procedural game VFX particle, flare, shockwave, slash-arc, magic-rune, radial glow, starburst, vortex, and halo sprite textures.

```sh
kiln gen tex spark [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-angle degrees` |  | sprite rotation degrees |
| `-arms arms` | `6` | spike or polygon arms for star and rune-ring (3..16) |
| `-color #RRGGBB` | `#ff8822` | outer glow hex #RRGGBB color |
| `-core-color #RRGGBB` | `#ffffff` | hot core hex #RRGGBB color |
| `-falloff exponent` | `2.2` | radial shapes: falloff exponent (0.2..16) |
| `-height pixels` | `256` | output height in pixels (16..2048) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-noise amount` | `0.25` | fBM turbulence amount (0..1) |
| `-o file` |  | output VFX sprite PNG file (required) |
| `-opaque-bg` |  | render over opaque black background (alpha=255) for pure additive blending |
| `-premultiply` |  | output premultiplied alpha RGB for additive/premul shaders |
| `-radius radius` | `0.65` | glow-ring and halo: peak radius in normalized \[0, 1\] (0.05..0.95) |
| `-seed seed` | `1` | deterministic RNG seed |
| `-shape shape` | `flare` | VFX sprite shape (flare, star, ring, shockwave, puff, slash, rune-ring, spark, glow, glow-ring, starburst, vortex, halo); the radial shapes glow, glow-ring, starburst, vortex, halo are 16..4096 pixels, take -falloff, -radius and -twist, count their rays or arms with -arms (1..32), and default to -color #38BDF8, -core-color #FFFFFF, -thickness 0.12 (0.01..0.5) and -noise 0 when those are unset |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..2048, instead of -width and -height |
| `-softness softness` | `0.35` | falloff softness (> 0..10) |
| `-thickness thickness` | `0.15` | ring, slash, rune, or streak thickness (> 0..1) |
| `-twist twist` | `3` | vortex: spiral twist factor (-20..20) |
| `-width pixels` | `256` | output width in pixels (16..2048) |

## kiln gen tex stainedglass

Synthesize procedural Gothic rose window, lancet, diamond quarry, Voronoi mosaic, and arcane stained-glass PBR textures.

```sh
kiln gen tex stainedglass [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-lead thickness` | `0.04` | lead came line thickness (0.01..0.15) |
| `-lead-color color` | `#1c1e22` | hex RGB color for lead cames (e.g. #1c1e22) |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, emissive, roughness, mask) |
| `-o file` |  | output stained-glass PNG file (required) |
| `-out-emissive file` |  | optional companion backlit emissive PNG file |
| `-out-mask file` |  | optional companion glass-vs-lead opacity mask PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness PNG file |
| `-palette palette` | `cathedral` | jewel-tone glass color palette (cathedral, royal, arcane, warm, ice) |
| `-pattern pattern` | `rose` | stained-glass layout pattern (rose, lancet, diamond, mosaic, arcane) |
| `-petals petals` | `12` | radial symmetry petals for rose and arcane (4..24) |
| `-scale scale` | `8` | cell grid density scale for diamond and mosaic (2..64) |
| `-seed seed` | `1` | deterministic integer seed for pane colors and glass mottle |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 1..4096, instead of -width and -height |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln gen tex stainedwood

Synthesize seamless procedural stained wood PBR textures (varnished walnut planks, charred Shou-Sugi-Ban cedar siding, and weathered barnwood boards).

```sh
kiln gen tex stainedwood [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output directory or file prefix for 5-map PBR PNGs (required) |
| `-repeat repeats` | `4` | periodic plank courses or siding boards repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for grain, knots, char scales, and board variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `walnut` | stained wood style (walnut, charred, barnwood) |
| `-tint tint` | `espresso` | wood stain and patina tint (espresso, amber, ash, mahogany) |
| `-wear wear` | `0.35` | varnish scuff, char flaking, and weathering wear intensity (0..1) |

## kiln gen tex stone

Synthesize seamless procedural cliff rock, sedimentary canyon wall, columnar basalt, and limestone cave PBR textures.

```sh
kiln gen tex stone [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map instead of RGB albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `cliff` | geological rock mode (cliff, canyon, basalt, cave) |
| `-moss coverage` |  | upper-ledge moss and lichen coverage (0..1; mossy-cliff defaults to 0.45 when unset) |
| `-o file` |  | output stone texture PNG file (required) |
| `-preset preset` | `alpine-granite` | natural stone color preset (alpine-granite, red-canyon, obsidian-basalt, mossy-cliff, limestone-cave, desert-ochre) |
| `-scale frequency` | `6` | integer periodic rock/stratum frequency (2..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-sharpness sharpness` | `0.65` | rock facet and fracture ridge sharpness (0..1) |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex stonewall

Synthesize seamless procedural castle ashlar, dry-stone, mossy dungeon, sandstone, basalt, and ruin masonry PBR textures.

```sh
kiln gen tex stonewall [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mortar width` | `0.04` | mortar joint width fraction (0.005..0.25) |
| `-moss moss` |  | crevice moss growth factor (0..1; uses preset default when omitted) |
| `-o path` |  | output directory or primary albedo PNG path for PBR maps (required) |
| `-preset preset` | `castle` | stone wall material preset (castle, drystone, dungeon, sandstone, basalt, ruin) |
| `-rows courses` | `6` | masonry courses per tile (2..32) |
| `-seed seed` | `42` | deterministic integer seed |
| `-size resolution` | `512` | square texture resolution in pixels (16..2048) |
| `-weathering weathering` | `0.25` | surface chipping and erosion weathering factor (0..1; uses preset default when omitted) |

## kiln gen tex stripes

Synthesize seamless procedural industrial hazard, chevron, racing, crosswalk, and barber-pole stripe textures.

```sh
kiln gen tex stripes [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 #RRGGBB` |  | primary stripe #RRGGBB or #RRGGBBAA hex color override |
| `-color2 #RRGGBB` |  | background stripe #RRGGBB or #RRGGBBAA hex color override (ignored with -transparent) |
| `-duty fraction` | `0.5` | primary stripe width fraction (0.05..0.95) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output stripe texture PNG file (required) |
| `-pattern pattern` | `hazard` | stripe pattern (hazard, chevron, racing, crosswalk, barber) |
| `-preset preset` | `caution` | color palette preset (caution, danger, cyber, racing-red, road) |
| `-repeat repeat` | `6` | integer tile repeat count for seamless tiling (1..64) |
| `-seed seed` | `1` | deterministic seed for -wear distress noise |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-transparent` |  | make the background transparent alpha for trim-sheet and road-decal overlays |
| `-wear amount` |  | painted-wear chipping and tire-scuff grime amount (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex stucco

Synthesize seamless procedural Mediterranean lime plaster, Tuscan terracotta stucco, desert adobe clay, weathered render, and Venetian marmorino PBR textures.

```sh
kiln gen tex stucco [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-cracks crack` | `0.25` | hairline and shrinkage crack density (0..1) |
| `-grit grit` | `0.4` | fine mineral sand grit intensity (0..1) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output channel mode (albedo, normal, roughness, height, ao) |
| `-o file` |  | output primary stucco texture PNG file (required) |
| `-out-ao file` |  | optional companion grayscale ambient occlusion map PNG file |
| `-out-height file` |  | optional companion grayscale height/displacement map PNG file |
| `-out-normal file` |  | optional companion tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness map PNG file |
| `-preset preset` | `mediterranean` | stucco material preset (mediterranean, tuscan, adobe, weathered, venetian) |
| `-scale scale` | `4` | spatial pattern repeat scale (0.5..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 1..4096, instead of -width and -height |
| `-trowel strength` | `0.5` | hand-trowel sweep relief strength (0..1) |
| `-weathering weathering` | `0.3` | patina, staining, and flaking weathering intensity (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln gen tex stuccowall

Synthesize seamless procedural Mediterranean lime stucco, sun-baked adobe plaster, and peeling colonial wall PBR texture sets.

```sh
kiln gen tex stuccowall [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for PBR PNG maps: albedo.png, normal.png, roughness.png, ao.png, height.png (required) |
| `-repeat repeat` | `3` | macro plaster pattern repeat count per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for plaster strokes, cracks, and weathering |
| `-size size` | `512` | square output texture size in pixels (16..4096) |
| `-style style` | `mediterranean` | stucco wall style (mediterranean, adobe, peeling) |
| `-tint #RRGGBB` |  | optional base plaster tint #RRGGBB hex color override |
| `-wear intensity` | `0.35` | weathering, flaking, cracking, and pitting intensity (0..1) |

## kiln gen tex suede

Synthesize seamless procedural brushed buckskin suede, nubuck leather, charcoal Alcantara microsuede, saddle-stitched suede panels, and distressed tactical suede PBR textures.

```sh
kiln gen tex suede [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-grain-scale scale` | `1` | micro-fiber suede grain frequency scale (0.25..4) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, height, ao) |
| `-nap-strength strength` | `0.55` | brushed directional nap cloud strength (0..1) |
| `-o file` |  | primary output suede PNG file (required) |
| `-out-ao file` |  | optional companion grayscale ambient occlusion map PNG file |
| `-out-height file` |  | optional companion seamless grayscale heightmap PNG file |
| `-out-normal file` |  | optional companion seamless tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness map PNG file |
| `-preset preset` | `buckskin` | suede material preset (buckskin, nubuck, alcantara, stitched, distressed) |
| `-scale scale` | `4` | directional nap cloud and panel repeat scale (0.5..16) |
| `-scuff-amount amount` | `0.35` | scuff streak and burnished wear amount (0..1) |
| `-seed seed` | `1` | deterministic integer seed for nap, scuff, and panel variation |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 1..4096, instead of -width and -height |
| `-stitching intensity` | `0.5` | recessed seam and saddle-stitching intensity (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln gen tex tartan

Synthesize seamless procedural Scottish Highland wool tartan, buffalo-check flannel, Black Watch clan plaid, estate tweed, and picnic gingham PBR textures.

```sh
kiln gen tex tartan [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-fuzz intensity` | `0.35` | brushed wool nap and fiber fuzz intensity (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, height, ao) |
| `-o file` |  | primary output tartan PNG file (required) |
| `-out-ao file` |  | optional companion seamless grayscale ambient occlusion PNG file |
| `-out-height file` |  | optional companion seamless grayscale heightmap PNG file |
| `-out-normal file` |  | optional companion seamless tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion seamless grayscale roughness PNG file |
| `-preset preset` | `royal` | tartan plaid preset (royal, flannel, blackwatch, tweed, gingham) |
| `-scale count` | `2` | full sett repeat count across the tile (1..16) |
| `-seed seed` | `1` | deterministic integer seed for yarn slub, nap, and wear variation |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-thread-count repeat` | `64` | warp and weft threads per sett repeat (16..256) |
| `-wear amount` | `0.15` | surface abrasion and dye fade amount (0..1) |
| `-weave-depth depth` | `0.55` | twill or plain-weave micro-relief depth (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex tatami

Synthesize seamless procedural Japanese woven igusa rush tatami floor mat PBR textures (classic, ryukyu, dojo).

```sh
kiln gen tex tatami [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `2` | tatami layout repeats per tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed for rush and wear variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `classic` | tatami mat style (classic, ryukyu, dojo) |
| `-tint tint` | `fresh` | igusa rush and border color tint (fresh, aged, amber, charcoal) |
| `-wear intensity` | `0.25` | barefoot traffic wear and reed smoothing intensity (0..1) |

## kiln gen tex tatamiweave

Synthesize seamless procedural Japanese woven igusa rush tatami flooring PBR textures (fresh, aged, ryukyu).

```sh
kiln gen tex tatamiweave [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required) |
| `-repeat repeats` | `2` | tatami pattern repeats per tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed for stalk, weave, and wear variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `fresh` | tatami flooring style (fresh, aged, ryukyu) |
| `-tint override` |  | optional hex color override (#RRGGBB) blended into the rush albedo |
| `-wear wear` | `0.2` | fiber fray, edge wear, and foot-traffic sheen wear intensity (0..1) |

## kiln gen tex terracotta

Synthesize seamless procedural Mediterranean terracotta clay floor tiles, octagon-dot pavers, and hexagonal kiln-baked cotto PBR textures.

```sh
kiln gen tex terracotta [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for 5-map PBR PNG output (required) |
| `-repeat repeats` | `4` | tile pattern repeats per axis (1..32) |
| `-seed seed` | `42` | deterministic integer seed for kiln firing variation and clay pores |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `saltillo` | terracotta tile style (saltillo, octagon, hex) |
| `-tint tint` | `terracotta` | clay base tint (terracotta, ochre, sienna, tuscan, adobe, rose or #RRGGBB) |
| `-wear wear` | `0.35` | surface wear, efflorescence, and chipped edge patina (0..1) |

## kiln gen tex terracottaroof

Synthesize seamless procedural terracotta barrel roof tile PBR textures (Spanish clay, weathered Tuscan villa, and glazed imperial ceramic).

```sh
kiln gen tex terracottaroof [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png; required) |
| `-repeat repeats` | `4` | tile course repeats per seamless texture (1..32) |
| `-seed seed` | `42` | deterministic integer seed for tile variation and weathering |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `spanish` | terracotta roof tile style (spanish, tuscan, imperial) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color override for clay or glaze base |
| `-wear intensity` | `0.35` | weathering, dust, lichen, moss, and glaze wear intensity (0..1) |

## kiln gen tex terracottatile

Synthesize seamless procedural Mexican Saltillo, Provençal hexagonal tomette, and weathered courtyard quarry terracotta floor tile PBR texture sets.

```sh
kiln gen tex terracottatile [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory (writes albedo/normal/roughness/ao/height PNGs) or .png file prefix (required) |
| `-repeat repeats` | `4` | terracotta tile repeats across the texture (1..32) |
| `-seed seed` | `1` | deterministic integer seed for per-tile kiln variation and surface wear |
| `-size pixels` | `512` | square texture resolution in pixels (32..4096) |
| `-style style` | `saltillo` | terracotta tile style (saltillo, hexagonal, quarry) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color tint applied to the clay tile palette |
| `-wear intensity` | `0.25` | surface wear, scuffing, dust, and corner chipping intensity (0..1; uses style default when omitted) |

## kiln gen tex terrazzo

Synthesize seamless procedural Venetian, modern, dark, pastel, and brass-inlay terrazzo PBR textures.

```sh
kiln gen tex terrazzo [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-base-color #RRGGBB` |  | optional #RRGGBB hex override for cement binder color |
| `-chip-scale scale` | `1` | stone chip size scale multiplier (0.4..2.5) |
| `-density density` | `1` | stone chip scatter density multiplier (0.2..2) |
| `-grid count` | `2` | brass divider strip panel count per tile axis for brass style (1..16) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output mode (albedo, height, roughness, mask) |
| `-o file` |  | primary output texture PNG file (required) |
| `-out-height file` |  | optional companion grayscale heightmap PNG file |
| `-out-mask file` |  | optional companion chip-vs-binder mask PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness PNG file |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 1..4096, instead of -width and -height |
| `-style style` | `venetian` | terrazzo style (venetian, modern, dark, pastel, brass) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln gen tex terrazzotile

Synthesize seamless procedural polished Venetian, modern, and dark basalt-brass terrazzo tile PBR texture maps.

```sh
kiln gen tex terrazzotile [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for albedo.png, normal.png, roughness.png, ao.png, and height.png (required) |
| `-repeat repeat` | `2` | tile bay repeat count per axis (1..16) |
| `-seed seed` | `1` | deterministic integer seed for aggregate chip scatter and noise |
| `-size pixels` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `venetian` | terrazzo material style (venetian, modern, basalt) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex color override for binder tint |
| `-wear wear` | `0.15` | surface scuffing, micro-pitting, and matte wear intensity (0..1) |

## kiln gen tex thatch

Synthesize seamless procedural straw, palm, mossy reed, Japanese kayabuki, and woven grass thatch PBR textures.

```sh
kiln gen tex thatch [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, height, ao) |
| `-moss-amount amount` | `0.25` | damp moss growth amount along seams (0..1) |
| `-o file` |  | output primary thatch texture PNG file (required) |
| `-out-ao file` |  | optional companion grayscale ambient occlusion map PNG file |
| `-out-height file` |  | optional companion grayscale height/displacement map PNG file |
| `-out-normal file` |  | optional companion tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness map PNG file |
| `-preset preset` | `straw` | thatch material preset (straw, palm, mossy, kayabuki, woven) |
| `-scale scale` | `1` | tiling pattern scale multiplier (0.25..8) |
| `-seed seed` | `1` | deterministic integer seed for stalk variation and weathering |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 1..4096, instead of -width and -height |
| `-stalk-density density` | `1` | stalk, reed, or leaflet packing density (0.25..4) |
| `-tiers tiers` | `4` | horizontal bundle courses or twine tiers across Y (1..32) |
| `-weathering weathering` | `0.35` | sun-bleaching and age weathering factor (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln gen tex trackrubber

Synthesize seamless procedural Olympic tartan running track, cobalt-blue Mondo track, and speckled gym rubber flooring PBR maps.

```sh
kiln gen tex trackrubber [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for albedo.png, normal.png, roughness.png, ao.png, and height.png (required) |
| `-repeat repeats` | `3` | running lanes or interlocking gym tile repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for granules, speckles, and wear |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `olympic` | athletic rubber surface style (olympic, blue, gym) |
| `-tint #RRGGBB` |  | optional base rubber tint #RRGGBB hex color override |
| `-wear intensity` | `0.25` | spike scuffs, chalk dust, and lane wear intensity (0..1) |

## kiln gen tex travertine

Synthesize seamless procedural Roman pitted travertine limestone, vein-cut ashlar, and Versailles paver PBR textures.

```sh
kiln gen tex travertine [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o path` |  | output directory or primary albedo PNG path for PBR maps (required) |
| `-repeat repeats` | `2` | pattern repeats per tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed |
| `-size resolution` | `512` | square texture resolution in pixels (16..2048) |
| `-style style` | `veincut` | travertine stone style (veincut, ashlar, versailles) |
| `-tint tint` | `roman` | mineral color tint (roman, ivory, walnut, silver, gold, or #RRGGBB) |
| `-wear wear` | `0.35` | surface pitting, chipping, and weathering wear (0..1; uses style default when omitted) |

## kiln gen tex tweedwool

Synthesize seamless procedural Scottish herringbone Harris tweed, houndstooth suiting, and Highland tartan wool PBR textures.

```sh
kiln gen tex tweedwool [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for PBR PNG maps (albedo, normal, roughness, ao, height) (required) |
| `-repeat repeats` | `4` | pattern repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for yarn, fleck, and wear variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `herringbone` | wool weave style (herringbone, houndstooth, tartan) |
| `-tint override` |  | optional hex color override (e.g. #4a6b52 or #7a3b2e) |
| `-wear intensity` | `0.15` | fabric nap wear, pilling, and fading intensity (0..1) |

## kiln gen tex uvgrid

Generate color-coded, monochrome, or texel-density UV calibration grid textures.

```sh
kiln gen tex uvgrid [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-arrows` | `true` | draw upward +V orientation chevrons inside each tile |
| `-circles` | `true` | draw anti-aliased stretch-detection circles inside each tile |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-labels` | `true` | draw 5x7 bitmap coordinate labels (A1..H8) in each tile |
| `-o file` |  | output UV calibration grid PNG file (required) |
| `-size size` | `512` | square texture size in pixels (64..4096) |
| `-style style` | `color` | grid visual style (color, mono, texel) |
| `-subdiv divisions` | `2` | sub-checker divisions per major tile (1..8) |
| `-tiles divisions` | `8` | major grid divisions per axis (2..26; e.g. 8 gives A1..H8) |

## kiln gen tex velvet

Synthesize seamless procedural crushed velvet, tufted Victorian upholstery, embossed Baroque damask, corduroy velveteen, and theater-curtain drape PBR textures.

```sh
kiln gen tex velvet [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-crush-amount amount` | `0.65` | swirling crushed nap patch amount (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output PBR channel mode (albedo, normal, roughness, height, ao) |
| `-o file` |  | output primary velvet PNG file (required) |
| `-out-ao file` |  | optional companion grayscale ambient occlusion PNG file |
| `-out-height file` |  | optional companion grayscale height/displacement PNG file |
| `-out-normal file` |  | optional companion tangent-space normal map PNG file |
| `-out-roughness file` |  | optional companion grayscale roughness PNG file |
| `-pile-strength strength` | `0.75` | velvet pile depth and micro-fuzz strength (0..1) |
| `-preset preset` | `crushed` | velvet fabric preset (crushed, tufted, damask, corduroy, curtain) |
| `-scale scale` | `1` | pattern tiling scale multiplier (0.25..16) |
| `-seed seed` | `1` | deterministic integer seed for nap and fiber variation |
| `-sheen sheen` | `0.7` | grazing anisotropic velvet sheen intensity (0..1) |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-tuft-count count` | `4` | diamond tuft button grid repeat count (1..16) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex ventlouver

Synthesize seamless procedural industrial HVAC, factory storm-shutter, and sci-fi bulkhead exhaust louver PBR textures.

```sh
kiln gen tex ventlouver [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output directory or file prefix for 5-map PBR PNG output (required) |
| `-repeat repeats` | `3` | periodic louver bay repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for metal grain, spangle, rust, and wear |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `hvac` | louver vent architectural style (hvac, factory, scifi) |
| `-tint tint` |  | optional #RRGGBB hex color tint override for frame and louver blades |
| `-wear intensity` | `0.3` | dust, rust streaks, paint chipping, soot, and edge-wear intensity (0..1) |

## kiln gen tex volcanicrock

Synthesize seamless procedural volcanic basalt lava crust, glowing magma-vein caldera rock, and fractured obsidian PBR textures.

```sh
kiln gen tex volcanicrock [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `4` | pattern tile repeats per edge (1..16) |
| `-seed seed` | `42` | deterministic integer seed for surface variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `basalt` | volcanic rock surface style (basalt, magma, obsidian) |
| `-tint tint` | `charcoal` | volcanic mineral tint (charcoal, ash, sulfur, ember, iron) |
| `-wear wear` | `0.35` | pyroclastic ash, mineral crusting, and weathering wear intensity (0..1) |

## kiln gen tex volume

Generate seamlessly tileable 3D noise volumes for volumetric clouds, fog and smoke detail: Nubis-style Perlin-Worley shape and Worley detail volumes, curl distortion and a cloud weather map.

```sh
kiln gen tex volume [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-channels N` |  | channels N (1-4) of a perlin-worley, worley or perlin volume, channel c at frequency·2^c (default 1) |
| `-format encoding` | `slices-png` | volume encoding: slices-png, raw-half, raw-float; slices-png is one 16-bit atlas of the Z slices in kiln sdfbake's layout |
| `-frequency cells` |  | noise cells across the longest side in the first octave of the first channel (default 8 for nubis, else 4) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for the textures and volume.json (default out/texvolume) |
| `-octaves octaves` | `3` | fBm octaves (1-8), each with twice the cells and half the weight of the last; octaves finer than two voxels a cell are left out |
| `-resolution N` | `128` | voxels N a side, or WxHxD, at most 256; a depth of 1 makes a 2D texture; for nubis the shape volume's, the detail volume getting a quarter and the curl texture W×H |
| `-seed seed` | `1` | noise seed |
| `-type type` | `nubis` | noise type: nubis, perlin-worley, worley, perlin, curl; nubis writes the shape, detail and curl textures of Guerrilla's Nubis clouds |
| `-weather file` |  | also write a tileable cloud weather map to this PNG file: R coverage, G cloud type |
| `-weather-size pixels` | `512` | weather map side in pixels |

## kiln gen tex voronoi

Generate 2D-seamless procedural Voronoi and cellular textures modeled after Blender's Voronoi Texture node.

```sh
kiln gen tex voronoi [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 #RRGGBB` | `#000000` | low-value #RRGGBB hex tint for grayscale modes |
| `-color2 #RRGGBB` | `#ffffff` | high-value #RRGGBB hex tint for grayscale modes |
| `-exponent exponent` | `2` | Minkowski distance exponent (0.25..16) |
| `-feature feature` | `f1` | Voronoi feature (f1, f2, smooth-f1, distance-to-edge, cell-color, crackle) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-invert` |  | invert output values (1 - v) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-metric metric` | `euclidean` | distance metric (euclidean, manhattan, chebyshev, minkowski) |
| `-normalize` |  | stretch a scalar feature's values to the full range before -invert and the -color1 to -color2 tint |
| `-o file` |  | output Voronoi PNG file (required) |
| `-octaves octaves` | `1` | fBm octaves (1..6) for scalar features: each adds the feature at twice the cell frequency and half the weight |
| `-randomness amount` | `1` | cell point jitter amount (0..1) |
| `-scale frequency` | `8` | integer periodic cell grid frequency (1..128) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-smoothness radius` | `0.25` | polynomial smoothing radius for smooth-f1 (0..1) |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex wallpaper

Synthesize seamless procedural embossed interior wallpaper PBR maps (damask, artdeco, stripes, seigaiha, trellis).

```sh
kiln gen tex wallpaper [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-age intensity` |  | antique yellowing, damp stain, and wear intensity (0..1) |
| `-bg-color #RRGGBB` | `#263c35` | base paper #RRGGBB hex color |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output mode (albedo, height, roughness, metallic) |
| `-o file` |  | output primary wallpaper PNG file (required) |
| `-out-height file` |  | optional extra grayscale heightmap PNG file |
| `-out-metallic file` |  | optional extra grayscale metallic mask PNG file |
| `-out-roughness file` |  | optional extra grayscale roughness map PNG file |
| `-pattern pattern` | `damask` | wallpaper motif pattern (damask, artdeco, stripes, seigaiha, trellis) |
| `-pattern-color #RRGGBB` | `#c9a45c` | embossed motif #RRGGBB hex color |
| `-scale count` | `4` | motif tile repeat count (1..32) |
| `-seed seed` | `1` | deterministic integer seed for fiber grain and aging |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 1..4096, instead of -width and -height |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln gen tex warning

Synthesize seamless procedural industrial hazard stripes, chevrons, caution borders, radiation decals, and sci-fi airlock PBR maps.

```sh
kiln gen tex warning [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 #RRGGBB` | `#f2b705` | primary safety hazard #RRGGBB hex color |
| `-color2 #RRGGBB` | `#1c1e21` | secondary contrast #RRGGBB hex color |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `albedo` | primary output mode (albedo, roughness, metallic, mask) |
| `-o file` |  | output primary hazard warning PNG file (required) |
| `-out-mask file` |  | optional extra grayscale stripe pattern mask PNG file |
| `-out-metallic file` |  | optional extra grayscale metallic mask PNG file |
| `-out-roughness file` |  | optional extra grayscale roughness map PNG file |
| `-seed seed` | `1` | deterministic integer seed for paint chipping and scuff variation |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 1..4096, instead of -width and -height |
| `-stripes count` | `6` | stripe repeat count per tile (2..24) |
| `-style style` | `stripes` | hazard layout style (stripes, chevron, border, radiation, airlock) |
| `-wear intensity` | `0.3` | chipped paint and scuffing intensity (0..1) |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln gen tex water

Synthesize seamless tileable water surface textures, wave heightmaps, tangent-space normal maps, and loop-animatable Gerstner-wave and ripple normal maps.

```sh
kiln gen tex water [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-choppiness sharpness` | `0.6` | wave crest steepness and ridge sharpness (0..1) |
| `-deep-color #RRGGBB` |  | optional deep water #RRGGBB hex override |
| `-directx` |  | with -preset, write the normal map in the DirectX convention (-Y, green down) |
| `-foam coverage` | `0.25` | whitecap and stylized foam coverage (0..1) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale wave heightfield instead of shaded albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-mode mode` | `ocean` | water surface synthesis mode (ocean, pond, toon, rapids) |
| `-normal-map` |  | output tangent-space RGB normal map derived from the periodic wave heightfield |
| `-o file` |  | output water texture PNG file (required; a -preset normal map may also be JPEG) |
| `-phase phase` |  | periodic animation phase in \[0, 1) where 0 and 1 match identically |
| `-preset preset` |  | write a square, loop-animatable Gerstner-wave and ripple tangent-space normal map of this water preset (ocean, pond, rain, river) instead of the -mode surface, 32..2048 pixels a side, taking -phase, -seed, -waves, -strength, -wind-angle and -flip-y |
| `-scale frequency` | `6` | periodic integer wave frequency for seamless tiling (2..32) |
| `-seed seed` | `1` | deterministic integer seed |
| `-shallow-color #RRGGBB` |  | optional shallow water #RRGGBB hex override |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-strength intensity` | `1` | with -preset, the normal slope intensity (> 0) |
| `-waves drops` | `12` | with -preset, the number of harmonic wave components or rain drops (2..48) |
| `-width width` | `512` | output texture width in pixels (16..4096) |
| `-wind-angle angle` | `30` | with -preset, the dominant wave travel angle in degrees |

## kiln gen tex wave

Generate 2D-seamless procedural wave textures (wood grain, marble veins, sand dunes, ripples).

```sh
kiln gen tex wave [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-color1 color` | `#000000` | low-value hex color (#RRGGBB) |
| `-color2 color` | `#ffffff` | high-value hex color (#RRGGBB) |
| `-detail octaves` | `3` | distortion fBM octaves (1..8) |
| `-detail-roughness roughness` | `0.5` | distortion octave roughness (0..1) |
| `-detail-scale multiplier` | `2` | integer distortion frequency multiplier (1..16) |
| `-direction axis` | `x` | wave orientation axis (x, y, diagonal) |
| `-distortion amount` | `4` | periodic fBM phase warp amount (0..32) |
| `-height pixels` | `512` | output height in pixels (16..2048) |
| `-invert` |  | invert output values (1 - x) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output wave PNG file (required) |
| `-phase offset` |  | wave phase offset in radians |
| `-profile profile` | `sin` | periodic wave profile (sin, saw, triangle) |
| `-scale frequency` | `6` | integer periodic wave frequency (1..64) |
| `-seed seed` | `1` | deterministic RNG seed for distortion |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..2048, instead of -width and -height |
| `-type type` | `bands` | wave type (bands, rings) |
| `-width pixels` | `512` | output width in pixels (16..2048) |

## kiln gen tex wear

Synthesize procedural or curvature-driven PBR edge-wear, paint-chipping, scuff, and scratch masks.

```sh
kiln gen tex wear [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-amount amount` | `0.45` | overall wear coverage amount (0..1) |
| `-contrast contrast` | `0.75` | edge sharpness contrast (0=soft, 1=razor-sharp chips) |
| `-height height` | `256` | output height in pixels when -in is omitted |
| `-in file` |  | optional input curvature, AO, or height mask file |
| `-invert` |  | invert the output wear mask |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output grayscale wear mask PNG file (required) |
| `-scale scale` | `6` | grunge and chip feature frequency scale (>0) |
| `-scratches float` | `0.25` | additive micro-scratch overlay weight (0..1) |
| `-seed seed` | `1` | deterministic noise seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side at least 1, instead of -width and -height |
| `-style style` | `chips` | wear style (chips, scuffs, scratches, or rust-edge) |
| `-width width` | `256` | output width in pixels when -in is omitted |

## kiln gen tex weldedseam

Synthesize seamless procedural welded steel hull plates, riveted battleship armor, and heat-blued TIG stainless weld seam PBR textures (albedo, normal, roughness, AO, height).

```sh
kiln gen tex weldedseam [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required) |
| `-repeat repeats` | `2` | plate pattern repeats per tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed for plate, weld, and wear variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `hull` | welded steel plate style (hull, armor, tig) |
| `-tint #RRGGBB` |  | optional base paint or steel #RRGGBB hex color override |
| `-wear wear` | `0.3` | surface wear, rust, scratches, and oxidation intensity (0..1) |

## kiln gen tex wetasphalt

Synthesize seamless procedural wet asphalt, puddled city street, tar-cracked highway, and oil-slick parking lot PBR textures.

```sh
kiln gen tex wetasphalt [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `4` | macro surface feature repeats per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for aggregate, puddles, and cracks |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `puddled` | wet asphalt surface style (puddled, cracked, oilslick) |
| `-tint tint` | `charcoal` | wet tarmac color tint (charcoal, slate, warm, midnight) |
| `-wear intensity` | `0.35` | traffic abrasion, aggregate exposure, and weathering intensity (0..1) |

## kiln gen tex wetcobble

Synthesize seamless procedural rain-soaked European fan-pattern, granite setts, and medieval puddled cobblestone PBR textures.

```sh
kiln gen tex wetcobble [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o path` |  | output directory or primary albedo PNG path for PBR maps (required) |
| `-repeat repeat` | `4` | periodic pattern repeat count per tile (2..16) |
| `-seed seed` | `42` | deterministic integer seed |
| `-size resolution` | `512` | square texture resolution in pixels (16..2048) |
| `-style style` | `setts` | wet cobblestone pattern style (setts, fan, medieval) |
| `-tint #RRGGBB` |  | optional #RRGGBB hex stone albedo tint |
| `-wear wear` | `0.35` | surface wear, edge rounding, and rainwater pooling wear factor (0..1) |

## kiln gen tex wetconcrete

Synthesize seamless procedural rain-slicked concrete sidewalk, wet underground parking garage, and storm-drenched brutalist rooftop PBR maps.

```sh
kiln gen tex wetconcrete [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for seamless PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required) |
| `-repeat repeat` | `4` | concrete slab repeat count per tile (1..32) |
| `-seed seed` | `42` | deterministic integer seed for slab variation, cracks, and puddles |
| `-size size` | `512` | square output texture size in pixels (16..4096) |
| `-style style` | `sidewalk` | wet concrete surface style (sidewalk, garage, rooftop) |
| `-tint #RRGGBB` |  | optional base concrete #RRGGBB hex color override |
| `-wear factor` | `0.35` | puddle coverage, wetness contrast, and surface wear factor (0..1) |

## kiln gen tex wood

Synthesize seamless procedural wood grain, floorboards, herringbone parquet, and end-grain PBR textures.

```sh
kiln gen tex wood [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-distortion distortion` | `2.5` | fBm turbulence grain distortion (0..20) |
| `-height height` | `512` | output texture height in pixels (16..4096) |
| `-heightmap` |  | output grayscale height/bump map instead of RGB albedo |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o file` |  | output wood texture PNG file (required) |
| `-pattern pattern` | `planks` | wood layout pattern (planks, grain, herringbone, endgrain) |
| `-planks-x columns` | `2` | plank columns across X for planks and herringbone (1..32) |
| `-planks-y rows` | `6` | plank rows across Y (1..64) |
| `-preset preset` | `oak` | wood species color preset (oak, walnut, pine, cherry, ebony, weathered) |
| `-rings density` | `12` | annual wood ring density (1..100) |
| `-seam fraction` | `0.03` | plank bevel seam gap fraction (0..0.25) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 16..4096, instead of -width and -height |
| `-width width` | `512` | output texture width in pixels (16..4096) |

## kiln gen tex woodgrain

Synthesize seamless procedural continuous timber woodgrain PBR textures with growth rings, knots, pores, medullary rays, and varnish.

```sh
kiln gen tex woodgrain [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-knots knots` | `2` | number of organic warped wood knots (0..6; uses preset default when omitted) |
| `-o file` |  | output albedo PNG file or path prefix for PBR maps (required) |
| `-preset preset` | `oak` | timber species preset (oak, walnut, pine, mahogany, driftwood, charred) |
| `-rings frequency` | `12` | growth ring frequency per tile (2..48; uses preset default when omitted) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size resolution` | `512` | square texture resolution in pixels (32..2048) |
| `-varnish smoothness` | `0.35` | clearcoat gloss smoothness (0..1; uses preset default when omitted) |

## kiln gen tex woodplank

Synthesize seamless procedural wood plank, floorboard, decking, parquet, chevron, and shipdeck PBR maps.

```sh
kiln gen tex woodplank [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-bevel bevel` | `0.02` | plank edge bevel width (0..0.15) |
| `-color1 #RRGGBB` | `#c69258` | primary earlywood #RRGGBB hex color |
| `-color2 #RRGGBB` | `#7b4b24` | secondary latewood #RRGGBB hex color |
| `-cols columns` | `2` | plank columns across X (1..32) |
| `-gap width` | `0.025` | plank seam width (0..0.15) |
| `-gap-color #RRGGBB` | `#24160c` | plank seam or caulk #RRGGBB hex color |
| `-grain contrast` | `1` | wood ring and fiber contrast (0..2) |
| `-height height` | `512` | output texture height in pixels (1..4096) |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-knots intensity` | `0.3` | wood knot density and intensity (0..1) |
| `-mode mode` | `albedo` | primary output mode (albedo, height, roughness, mask) |
| `-nails` |  | add recessed nail-head or wood-plug dots near plank ends |
| `-o file` |  | output primary wood plank PNG file (required) |
| `-out-height file` |  | optional extra grayscale heightmap PNG file |
| `-out-mask file` |  | optional extra grayscale plank-vs-seam mask PNG file |
| `-out-roughness file` |  | optional extra grayscale roughness map PNG file |
| `-pattern pattern` | `staggered` | plank layout pattern (staggered, decking, parquet, chevron, shipdeck) |
| `-rows rows` | `8` | plank rows across Y (1..64) |
| `-seed seed` | `1` | deterministic integer seed |
| `-size N\|WxH` |  | output size N\|WxH in pixels, each side 1..4096, instead of -width and -height |
| `-width width` | `512` | output texture width in pixels (1..4096) |

## kiln gen tex woodshingles

Synthesize seamless procedural split cedar shakes, tapered red-cedar shingles, and moss-crested scalloped wood shingles PBR texture maps.

```sh
kiln gen tex woodshingles [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o directory` |  | output directory for PBR PNG maps (albedo, normal, roughness, ao, height; required) |
| `-repeat repeat` | `4` | periodic course repeat count per tile (1..16) |
| `-seed seed` | `42` | deterministic integer seed for wood grain, shake width, and moss variation |
| `-size size` | `512` | square texture size in pixels (16..4096) |
| `-style style` | `weathered` | wood shingle roofing style (weathered, cedar, scalloped) |
| `-tint #RRGGBB` |  | optional base wood #RRGGBB hex color tint override |
| `-wear wear` | `0.35` | weathering, splits, lichen, and moss wear (0..1) |

## kiln gen tex wovenburlap

Synthesize seamless procedural coarse jute burlap sack, military sandbag canvas, and medieval undyed hemp cloth PBR textures.

```sh
kiln gen tex wovenburlap [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `4` | weave pattern repeats per edge (1..32) |
| `-seed seed` | `42` | deterministic integer seed for weave and fiber variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `jute` | woven cloth style (jute, sandbag, hemp) |
| `-tint tint` | `natural` | cloth dye or fiber tint (natural, oatmeal, olive, khaki, charcoal) |
| `-wear wear` | `0.3` | fraying, dirt, and sun-bleached fiber wear intensity (0..1) |

## kiln gen tex wovenrattan

Synthesize seamless procedural woven rattan, open-hex Viennese chair cane, interlaced wicker, and tropical palm-reed PBR textures.

```sh
kiln gen tex wovenrattan [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `4` | weave pattern repeats per edge (1..16) |
| `-seed seed` | `42` | deterministic integer seed for strand and fiber variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `cane` | woven rattan basketry style (cane, wicker, tropical) |
| `-tint tint` | `natural` | rattan and cane finish tint (natural, honey, bleached, espresso, weathered) |
| `-wear wear` | `0.25` | fiber fraying, sun-bleach scuffing, and crevice patina wear intensity (0..1) |

## kiln gen tex wroughtiron

Synthesize seamless procedural hammered wrought-iron, ornamental scrollwork grille, and riveted forged metal PBR textures.

```sh
kiln gen tex wroughtiron [flags]
```

| Flag | Default | Description |
| --- | --- | --- |
| `-json` |  | write one JSON document to stdout, also on failure |
| `-o prefix` |  | output file prefix or directory for PBR PNG maps (required) |
| `-repeat repeats` | `2` | pattern tile repeats per edge (1..16) |
| `-seed seed` | `42` | deterministic integer seed for surface variation |
| `-size resolution` | `512` | square texture resolution in pixels (16..4096) |
| `-style style` | `hammered` | wrought-iron surface style (hammered, scrollwork, lattice) |
| `-tint tint` | `charcoal` | forged iron finish tint (charcoal, gunmetal, bronze, verdigris, rust) |
| `-wear wear` | `0.35` | forge-scale oxidation, rust, and edge burnish wear intensity (0..1) |

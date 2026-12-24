---
title: 由瓦片地图生成 3D 关卡
description: 把 Tiled 或 LDtk 瓦片地图变成带贴图、分块、带碰撞体和套件构件的 3D 关卡，地图中的对象成为场景节点。
group: 指南
order: 49
---

`kiln tilemap3d` 把 2D 瓦片地图变成 3D 关卡，做法同 Crocotile、Sprytile 和 Godot 的 GridMap 用瓦片搭关卡：格子变成用图块集贴图的方块、坡道、十字交叉或公告板精灵以及模块化套件构件，地图中的对象变成场景节点。它通过 NSGo Game 的加载器读取 Tiled 地图（`.tmx`、`.tmj`）和 LDtk 项目（`.ldtk`），写出一个 NSGo Game 场景，模型放在场景旁边。

```sh
kiln modular -grid 1 -wall-height 1 -out-dir level/kit
kiln tilemap3d level/dungeon.tmj -o level/dungeon.scene.yaml -json
kiln render level/dungeon.scene.yaml -camera eye -o eye.png
```

| Tiled 地图 | 生成的关卡 | 玩家视角 |
|---|---|---|
| ![2D 的地牢地图](https://files.sugi.moe/vldsxpuo.png) | ![作为 3D 关卡的地牢](https://files.sugi.moe/mj03493l.png) | ![从出生点看到的地牢](https://files.sugi.moe/i1tpbxbc.png) |

映射文件说明每个图层和瓦片变成什么，默认是地图旁边的 `<地图名>.tilemap3d.yaml`，也可以用 `-mapping` 指定。`kiln spec tilemap3d` 列出全部键，`kiln schema tilemap3d` 给出 JSON Schema。

```yaml
version: 1
tileSize: 1
chunk: 16
terrain: {layer: height, step: 0.5}
layers:
  - {name: walls, height: 2}
rules:
  - {name: wall, layer: walls, class: wall, extrude: {top: 15, side: 3}}
  - {name: floor, layer: ground, extrude: {}}
  - {name: ramp, class: ramp, slope: {}}
  - {name: grass, class: grass, cross: {height: 0.8}}
  - {name: torch, tiles: [7], billboard: {}}
  - {name: rail, layer: rails, kit: {kit: kit, piece: wall}}
objects:
  - {type: PlayerStart, kind: spawn}
  - {type: Torch, kind: light, y: 1.6, light: {color: "#ffb060"}}
  - {type: Trigger, kind: trigger, height: 2.5}
```

## 规则

每个格子采用第一条与它匹配的规则。规则可以按 `layer`、局部瓦片 ID（`tiles`，在 `tileset` 中从 0 计数）、Tiled 瓦片的 class 或 LDtk 瓦片的枚举标签（`class`）、瓦片属性（`property: name` 或 `name=value`）以及 LDtk IntGrid 值（`intgrid`）匹配。IntGrid 格子用所在图层的自动瓦片贴图。

- `extrude` 升起一个高为图层 `height`（或规则自己的高度）的方块；高度为 0 时铺一块平瓦片。顶面显示格子自己的瓦片，按翻转标志旋转和镜像，除非 `top` 指定了别的瓦片；侧面每隔一个瓦片竖直重复 `side`。两个方块相贴的面不生成。
- `slope` 铺一段坡道，朝高于它的邻格中最低的那个升起，未设 `rise` 时升到那个邻格的顶面，所以挨着墙的坡道仍会爬向另一侧的台地。
- `cross` 把瓦片立成两块交叉的面片，适合草丛；`billboard` 把瓦片立成绕 Y 轴转向镜头的精灵。
- `kit` 放置一个 `kiln modular` 套件的构件。默认 `rotate: flags` 时，构件按格子的翻转标志旋转和镜像，与瓦片的旋转和镜像一致。`autotile` 则根据同一规则匹配了哪些邻格，挑选 `single`、`end`、`straight`、`corner`、`tee` 或 `cross`，并旋转到合适的朝向。

图层位于各自的 `elevation`；`stack: true` 让每个格子立在之前图层在该格建好的东西上。`terrain` 图层把每个格子抬高其高度乘以 `step`：LDtk IntGrid 图层按值，Tiled 图层按瓦片的 `height` 属性。没有规则匹配的瓦片和 IntGrid 值列在报告的 `unmapped` 中，并注明各占多少格。

## 输出

方块、坡道和精灵按图块集合并成每块 `chunk` 格的分块，超过 `chunkTriangles` 的分块会一分为四，直到每块都不超出。每个图块集的瓦片打包进一张贴图集，每个瓦片四周重复 `pad` 像素的边缘像素，模型以最近邻方式采样、不用 mipmap，所以像素画保持清晰，瓦片之间不会串色。镂空的精灵放在单独的 `decor` 模型里。

| 文件 | 内容 |
|---|---|
| `<名称>.scene.yaml` | 放置分块、套件构件和公告板的 `level` 图层；`collision` 图层；`objects` 图层；从东南方俯视的 `camera`、位于第一个出生点的 `eye` 镜头和 `sun`。 |
| `<名称>_chunks/chunk_X_Y.glb`、`decor_X_Y.glb` | 分块模型，按第一个格子命名。 |
| `<名称>_chunks/sprite_*.png` | 每个公告板的瓦片。 |
| `<名称>_chunks/kit.gridmap.yaml`、`kit.meshlib.glb` | 使用 `-format gridmap` 时，所有套件构件合成的一个 NSGo Game 网格地图（由 `kit_gridmap` 对象放置，取代逐个构件的对象）及其网格库。 |

默认的 `collision: boxes` 把实心区间相同的格子合并成尽可能少的盒子，给每段坡道一个倾斜的盒子，给每块平瓦片一个 `floor` 厚的盒子。`mesh` 给每个分块一个三角网格碰撞体，`none` 不写碰撞体。套件构件带静态刚体；放进网格地图时，由游戏用 `world3d.GridMap.AddCollidersToWorld` 按每个条目的包围盒生成，因为 kiln 还没有写场景的 `gridMapColliders`([nsgo-game#4165](https://github.com/nsgo-dev/nsgo-game/issues/4165))。

对象按第一条 `layer`、`type` 和 `name` 都匹配的 `objects` 规则变成节点，并加入以规则 `kind` 命名的组：`trigger` 在对象的矩形上方得到一个至少一格宽的触发盒，`light` 得到一个点光源，`spawn` 和 `marker` 节点只是位置；没有规则匹配的对象成为 marker。每个节点把对象的自定义字段、类型和所在图层保存为属性。

加上 `-json` 时，报告统计瓦片、方块、坡道、精灵和套件构件，并列出各分块及其三角形数、贴图集、碰撞体、节点和未映射的瓦片。同样的地图和映射文件总是写出相同的字节。

## 网格地图

`-format gridmap` 像 Godot 的 GridMap 放置 MeshLibrary 条目那样放置套件构件。一格在 X 和 Z 方向上为 `tileSize`，高度取所有构件高度相对最低者都是其整数倍的最大步长，所以每个构件都立在对象方式下的同一位置。网格库包含每个套件的全部构件（缩放到 `tileSize`），并为格子翻转标志镜像过的构件各加一份镜像副本，因为 kiln 还没有写网格地图的镜像朝向（[nsgo-game#4165](https://github.com/nsgo-dev/nsgo-game/issues/4165)）。一格只能放一个条目，所以同一格同一高度上的两个套件构件会报错。

## 限制

只读取正交、有限且每边不超过 4096 格的地图。场景按相对自身目录的路径引用套件构件，所以套件必须位于场景目录或其子目录中。NSGo Game 的加载器会丢弃 LDtk IntGrid 值、Tiled 瓦片 class 和 LDtk 枚举标签，因此 Kiln 直接从地图文件中读取它们。

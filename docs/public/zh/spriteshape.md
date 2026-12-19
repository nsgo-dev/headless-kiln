---
title: 精灵形状
description: 用平铺填充、按坡度挑选的边缘精灵、转角块和碰撞体搭建 2D 样条地形，输出到 NSGo Game、Godot 和 Unity。
group: 指南
order: 48
---

`kiln spriteshape` 把 2D 样条装扮成平台游戏的地形，做法同 Unity 的 Sprite Shape、Ferr2D 和 Godot 的 SmartShape2D，但读的是文本文件，不需要编辑器。闭合样条得到一块在世界空间平铺的填充；每条样条都得到边缘精灵，按外法线朝向挑选并沿边平铺；尖角处可以放转角精灵；碰撞体沿轮廓生成。

```sh
kiln spriteshape level.spriteshape.yaml -o out/level -engine nsgo,godot,unity -show-collider
```

![一块带坑的闭合地面和一段开放的悬台：坡上铺草，墙上是岩石，转角是卵石](https://files.sugi.moe/2aowcv2x.png)

`kiln spec spriteshape` 列出全部键，`kiln schema spriteshape` 给出 JSON Schema；文件可以是 YAML 或 JSON。点的单位是世界单位，y 轴向上，`pixelsPerUnit` 决定精灵显示多大。精灵路径相对于文件本身，命令会把精灵复制到输出目录，所以每个引擎文件都能在自己旁边找到它们。

```yaml
version: 1
pixelsPerUnit: 32
fill: {texture: dirt.png}
edges:
  - {name: top, angles: [50, 130], sprites: [grass.png, grass2.png]}
  - {name: wall, angles: [130, 410], sprites: [rock.png]}
corners: {outer: corner.png, inner: inner.png, angle: 50}
splines:
  - name: ground
    closed: true
    points:
      - {pos: [0, 0]}
      - {pos: [0, 4]}
      - {pos: [5, 5], mode: continuous}
      - {pos: [9, 4]}
      - {pos: [9, 0]}
  - name: ledge
    points: [{pos: [10, 6.5]}, {pos: [11.5, 7], mode: continuous}, {pos: [13, 6.5]}]
```

## 样条

点的 `mode` 可以是 `linear`（没有控制柄）、`continuous`（控制柄方向相反，曲线在此处平滑；不给控制柄时曲线自然穿过相邻点）或 `broken`（`in` 和 `out` 控制柄各自独立）。样条会被采样到与曲线相差不超过 `tolerance`，默认是四分之一像素。

闭合样条会被转成顺时针，这样行进方向左侧的法线朝外。开放样条保持原方向：向右延伸时，法线朝上。

## 边缘与转角

每段采样边取第一个 `angles` 包含其外法线的边缘组，角度从 +x 起逆时针计：`[45, 135]` 是顶面，范围可以越过 360。没有组包含的边保持裸露。属于同一组的连续边组成一段，这段的条带在每个弯折处斜接，并用该组的精灵平铺，精灵顶部朝外。`fit` 平铺整数个精灵并拉伸到恰好填满这段；`stretch` 保持精灵宽度，只拉伸最后一个。`seed` 决定每块从组内哪个精灵中选取。

样条转向不小于 `corners.angle` 的点，凸角用 `outer` 精灵，凹角用 `inner` 精灵；相邻的段在此处截止，不再斜接穿过。外角精灵按形状右上角的样子绘制，内角精灵按坑底右侧的样子绘制，两者都会旋转到各自的转角。

## 文件

| 引擎 | 文件 | 内容 |
|---|---|---|
| 预览 | `<name>.preview.png` | 在 CPU 上绘制的形状，每次运行像素相同；`-show-collider` 会把碰撞体画在上面。 |
| `nsgo` | `<name>.scene.yaml` | NSGo Game 的 `polygon2d` 对象：填充、每块边缘和每个转角各一个，另有每条碰撞边一个静态 `segment` 碰撞体。 |
| `godot` | `<name>.tscn` | 每条样条一个平铺的 `Polygon2D` 填充、每种精灵一个列出其各块的 `Polygon2D`，以及一个 `StaticBody2D`，闭合时带 `CollisionPolygon2D`，开放时带由线段组成的 `ConcavePolygonShape2D`。 |
| `unity` | `<name>.spriteshape.json`、`KilnSpriteShape.cs` | 对边车文件执行 Assets > Kiln > Build Sprite Shape，会生成由网格渲染器组成的预制体，闭合时带 `PolygonCollider2D`，开放时带 `EdgeCollider2D`。`-unitypackage` 会把它们和精灵一起打包。 |

Godot 用的是 `Polygon2D` 而不是带贴图的 `Line2D`，因为 `Line2D` 沿整条线重复同一张贴图，无法在段之间换精灵，也放不了转角。NSGo Game 场景里每块一个对象、碰撞体用线段，是因为 `polygon2d` 只接受一条轮廓，而 `collider2d` 没有多边形或链形状。

`collider.offset` 让碰撞体沿法线向外移动（负值向内），`collider.tolerance` 控制碰撞体的简化程度，默认两个像素。

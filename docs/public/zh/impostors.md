---
title: 八面体替身
description: 把模型烘焙成八面体替身贴图集，并用生成的着色器在 Unity、Unreal、Godot 或 NSGo Game 中绘制。
group: 指南
order: 46
---

`kiln billboard -mode octahedral` 从覆盖模型上半球（默认，适合立在地面上的物体）或在 `-hemi=false` 时覆盖整个球面的一组方向渲染模型，把各帧打包成 `albedo.png`、`normal.png` 和 `depth.png`，并写出 `impostor.json`。游戏随后用一张朝向相机的卡片代替模型：它的着色器挑出离视线最近的三帧，混合它们，并按深度平移每一帧，使卡片在相机移动时保留视差。`-shader` 会写出这个着色器，并填好本次烘焙的常量：

```sh
kiln billboard -mode octahedral -grid 8 -mesh out/tree-impostor/card.glb -shader unity-hlsl,godot tree.glb
```

| `-shader` | 文件 | 用途 |
|---|---|---|
| `unity-hlsl` | `KilnImpostor.hlsl` | Shader Graph 的 Custom Function 文件，一张图可用于 URP、HDRP 和内置管线：顶点函数接 Vertex Position，片元函数输出 Base Color、Alpha、Alpha Clip Threshold 和物体空间法线。 |
| `unreal-hlsl` | `KilnImpostorVertex.hlsl`、`KilnImpostorPixel.hlsl`、`KilnImpostorUnreal.md` | 两个 Custom 表达式的代码，一个用于 World Position Offset，一个用于像素输出，以及需要连接的节点。 |
| `godot` | `kiln_impostor.gdshader` | Godot 4 空间着色器。 |
| `wgsl` | `kiln_impostor.wgsl` | NSGo Game 自定义材质着色器；其他 WGSL 渲染器绑定同名的相机、绘制和贴图即可使用。 |

文件写入 `<-o>/shaders`，除非 `-shader-out` 指定了其他目录；每个文件的开头都写明了需要连接什么。

## 绘制卡片

- 顶点阶段会把卡片重建为朝向相机、足以覆盖包围球的大小，所以任何四边形都可以，只用到它的 UV。把它放在模型原点所在的位置，等比缩放，并绘制双面。
- `albedo.png` 是带光照的渲染结果，所以请以无光照方式绘制；或者在平光下烘焙，再交给引擎重新打光。
- 导入贴图集时关闭 mipmap 并钳制边缘，`normal.png` 和 `depth.png` 作为线性数据导入，而不是法线贴图。各帧之间没有留边，mip 层级会混入相邻视角。
- 着色器按引擎的 glTF 导入器的方式把 Kiln 的坐标轴映射到引擎：Unity 镜像 X 轴，Unreal 交换 Y 和 Z 并把米换算成厘米。以其他方式导入的卡片需要修改那一行 `FromEngine` 坐标重排。

Kiln 的测试用 NSGo Game 编译 WGSL 着色器；在装有 glslang 的环境中，还用它的 HLSL 和 GLSL 前端编译 HLSL 与 Godot 的帧映射代码；CI 中不会用 Unity、Unreal 和 Godot 本身来编译它们。

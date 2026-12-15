---
title: 免费 3D 素材
description: 搜索开放的模型、材质和 HDRI 素材库，下载素材并记录其许可证与署名，再在场景中使用。
group: 指南
order: 30
---

`kiln assets` 搜索开放的模型、材质和 HDRI 素材库，把每个素材下载到单独的目录，连同它的许可证、署名和每个文件的 SHA-256，并转成 kiln 其他命令能读取的形式：模型为 `.glb`，材质为 `*.material.yaml`，HDRI 可直接用作 `hdr` 天空。

## 搜索、下载、导入、渲染

```sh
kiln assets search armchair -type model
kiln assets get polyhaven:ArmChair_01
kiln import assets/polyhaven-ArmChair_01/ArmChair_01.glb -o chair.scene.yaml
kiln render chair.scene.yaml -o out/chair.png
```

`search` 列出每个结果的 `<source>:<id>`、类型、许可证、作者、面数、页面和预览链接；`-source` 选择单个素材库，`-limit` 设置结果数，`-json` 以相同信息供智能体读取。`kiln assets thumb <source>:<id> -o preview.png` 把预览图保存为 PNG。

`get` 写入 `assets/<source>-<id>/`，除非 `-o` 指定了别的目录。文件先下载到旁边的临时目录，只有当素材库声明的每个大小和校验和都匹配、且整个素材不超过 `-max-mb` 时才移到最终位置；会解压到目录之外的压缩包条目会被拒绝。glTF、OBJ 或 STL 模型经 kiln 自己的加载器转换为 `<id>.glb`（`-format gltf` 则保留素材库原有的文件），每个 `.glb` 都会试加载，因此 kiln 读不了的模型在下载时就会被标出，而不是等到导入时。

素材的 `kiln-asset.yaml` 记录它的来历：来源、id、页面、SPDX 许可证、作者、需要署名的那一行、下载地址、每个文件的大小和 SHA-256，以及获取时间。再次运行 `get` 会按它校验文件，只重新下载有改动或缺失的部分。

导入后的场景可以像其他场景一样编辑。下载的材质是一个 `*.material.yaml`，贴图放在它旁边；用 `kiln material assets/polyhaven-rock_wall_08/rock_wall_08.material.yaml` 预览它，并在场景对象的 `material` 中以相对场景目录的路径引用它。对于 HDRI，`get` 会打印应写入场景的天空：

```yaml
environment:
  sky:
    kind: hdr
    hdr: assets/polyhaven-abandoned_bakery/abandoned_bakery_1k.hdr
```

`hdr` 天空可读取 Radiance `.hdr` 和扫描线 OpenEXR `.exr`，因此 ambientCG 的 EXR 全景图也能用；`get` 会试解码 EXR，遇到分块、深度、多部分或 PXR24、B44、DWA 压缩的文件时给出警告，而不打印天空。

## 素材库

| 来源 | 素材 | 许可证 | 密钥 |
| --- | --- | --- | --- |
| `polyhaven` | 模型、材质、HDRI | CC0 | 无 |
| `ambientcg` | 材质、模型、HDRI（EXR） | CC0 | 无 |
| `sketchfab` | 模型 | 因模型而异 | 下载需 `SKETCHFAB_API_TOKEN` |
| `polypizza` | 低多边形模型 | CC0、CC-BY | `POLYPIZZA_API_KEY` |
| `smithsonian` | 3D 扫描 | CC0 | `DATA_GOV_API_KEY` |
| `nasa` | 航天器、地形、可打印 STL | 公有领域 | 无 |
| `objaverse` | 模型 | 因模型而异 | 无 |
| `fuel` | 机器人模型 | 因模型而异 | 无 |

`kiln assets sources` 显示哪些素材库当前可用、它们的条款页面，以及各自的密钥在哪里获取。默认的 `-source all` 并行搜索所有无需密钥和已设置密钥的素材库，每个都有超时，并把名称匹配的结果排在前面。

- Poly Haven 的 API 条款要求客户端表明身份并为 Poly Haven 署名；kiln 发送注明 kiln 的 User-Agent，署名行也会注明 Poly Haven。
- Sketchfab 搜索无需令牌，下载需要。只列出 Sketchfab 标为可下载的模型。
- NASA 的模型属于公有领域，但其上的 NASA 徽章和标志受其媒体使用准则限制。它的文件列表来自 GitHub API，未认证时每小时允许 60 次请求；在 `GITHUB_TOKEN` 或 `GH_TOKEN` 中设置令牌可提高上限。
- Objaverse 是一个 Sketchfab 模型数据集（ODC-By），每个模型有各自的许可证。它的元数据分为 160 个分片；每次搜索都会再把几个分片索引进缓存，并说明覆盖了多少。
- Gazebo Fuel 的模型以 Z 轴朝上，导入后会侧躺，需要旋转。

## 许可证

默认情况下，搜索和 `get` 保留 CC0、公有领域、CC-BY 和 CC-BY-SA。`-license cc0,cc-by` 把范围缩小到所列的许可证族。NonCommercial 和 NoDerivatives 许可证只有在加上 `-include-nc-nd` 或 `-license` 点名时才出现在搜索中，而 `get` 只有在加上 `-include-nc-nd` 时才会下载它们，并给出警告。CC-BY 和 CC-BY-SA 要求署名：使用 `kiln-asset.yaml` 中的 `attribution` 行。

`get` 还会在素材的每个文件（包括 `kiln-asset.yaml`）旁边写入 NSGo Game 的导入附属文件，记录署名：作者（素材未注明作者时为素材库）、SPDX 许可证、作为 `source` 的页面，以及作为 `notice` 的署名行。无论游戏如何列出文件，`go tool game release` 和 `go tool game credits` 都会读取它。附属文件中已有的署名会保留，不是 SPDX 表达式的许可证则改为给出警告。`-json` 在 `credits` 下列出这些附属文件。

## API 密钥

```sh
kiln assets key set polypizza
kiln assets key list
kiln assets key remove polypizza
kiln assets setup
```

`key set` 打印密钥的获取地址，并在终端中询问是否打开该页面（`-open` 不问直接打开，`-no-open` 从不询问）；随后以不回显的方式读取密钥，stdin 不是终端时则读取 stdin 的一行。它从不通过参数接收密钥。密钥在保存前会先向素材库校验，保存到系统钥匙串；没有钥匙串时，以仅你可读的明文保存到 kiln 用户配置目录中的 `credentials.yaml`。`key list` 最多显示密钥的后四个字符及其来源。`setup` 逐个引导设置所有需要密钥的素材库。

环境变量优先于钥匙串，钥匙串优先于文件。在终端中搜索或 `get` 需要尚未设置的密钥时，kiln 会当场提议设置；拒绝会记在 `assets-state.yaml` 中，不再询问。`-json` 运行和 CI 从不提示：它们在 `needsKey` 中报告缺少的密钥，连同其页面和需要人来运行的命令。

## 缓存

搜索和元数据响应在 `<user cache dir>/kiln/assets` 下缓存 24 小时，已下载的文件只要校验和仍然匹配就会复用；`-refresh` 重新询问素材库。请求会超时，同时最多运行四个，并对 429 和 5xx 响应退避重试。

## kiln 不搜索的素材库

- Kenney、Quaternius、ShareTextures 和 3DTextures.me 发布免费素材，但没有机器可读的索引；请到它们的网站下载。许多 Quaternius 模型也在 Poly Pizza 上。
- Thingiverse 的 API 和条款位于浏览器验证之后，因此无法确认允许自动化使用。BlenderKit 的免费素材使用它自己的免版税许可证而非知识共享许可证，并需要账号。
- TurboSquid、CGTrader、Free3D 和 Fab 不提供公开的下载 API，混合了在再分发方面规则不同的免费和付费许可证，并禁止抓取。

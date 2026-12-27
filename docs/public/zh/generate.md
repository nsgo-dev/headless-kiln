---
title: 生成式资产
description: 用生成式服务制作概念图、角色多视图和 3D 模型，并掌控它们的费用、缓存与来源记录。
group: 指南
order: 40
---

`kiln gen` 向生成式服务索取 Kiln 自己建不出来的东西：通过 OpenAI 兼容的图像 API 生成概念图和角色多视图，通过 TokenHub 上的腾讯混元 3D 生成带贴图的 3D 模型；`kiln tripo` 通过 Tripo 生成 3D 模型。`kiln character` 从一个 `*.character.yaml`，或从已有的模型和概念图出发，把它们串成可用于游戏的角色。每个请求都由服务商计费，因此 Kiln 每个请求最多发送一次，并记录每个文件是如何生成的。

## 从角色到游戏资产

```sh
kiln spec character
kiln gen keys set openai
kiln gen keys set hunyuan
kiln character mira.character.yaml -dry-run
kiln character mira.character.yaml
```

`kiln spec character` 列出该文件的键。正视图根据描述生成；其他视图都是对这张正视图的编辑，从而让各视图的脸、服装和配色保持一致。无论描述写了什么，每个提示词都会加上重建所需的框架：文件指定的 A 字或 T 字姿势、完整身形、正交相机和纯白背景。

`kiln character` 写入 `out/<name>/`，每一步一个文件，每一步读取上一步的结果：

| 步骤 | 输出 | 由谁完成 |
|---|---|---|
| views | `views/<view>.png` | `kiln gen turnaround`，或从 `source.views` 复制 |
| model | `<name>.glb` | 混元，或就地读取 `source.mesh` |
| mesh | `<name>-mesh.glb` | `kiln mesh`：落地，无论手臂或道具伸得多宽，都缩放到角色的 `height` 高度，减面到 `game.tris`，脸部保留更多细节 |
| texture | `<name>-textured.glb` | `kiln project -flatten -fill texture`：把正、背、侧视图（画上的明暗已压平）投射到生成的颜色之上，生成器把光照烘进了这些颜色；任何视图都看不到的部分保留模型自身与视图匹配后的贴图 |
| toon | `<name>-toon.glb` | `game.look` 为 toon 时运行 `kiln mesh -toon`：脸、皮肤、头发和布料的卡通材质，以 `VRMC_materials_mtoon` 写入并记在材质的 extras 中，之后的每个文件都带着它们；投射的视图在角色展示的每个表面上保留画上的明暗、光泽和高光，只有部件根据模型颜色重建的表面才去除光照（`-toon-flat-keep`），除非 `game.toonFlat` 为每个部件设置 `-toon-flat` |
| rig | `<name>-rigged.glb` | 带 `game.chains` 的 `kiln rig -chains`，其弹簧写为 `VRMC_springBone`；有 `parts.body` 时加上与正、背视图拟合的 `-body`，有 `parts.outfit` 时加上 `-outfit` |
| expressions | `<name>-face.glb` | 带 `game.expressions` 的 `kiln mesh -add-shapes`，未写表情且脸画在贴图上时先加 `vrm`；有 `parts.face` 时运行 `kiln mesh -face-parts` 并始终加 `vrm`，有 `parts.hair` 时还会根据背视图加 `-hair-parts`；形态键让模型超出 NSGo Game 的上限时失败 |
| clips | `<name>-clips.glb` | 为每个 `game.clips` 运行 `kiln clip`，然后用 NSGo Game 的弹簧模拟让每个片段带着弹簧播放并把摆动写成关键帧，这样不支持弹簧骨骼的播放器也能看到头发和裙摆在动；行走、奔跑或待机会先播放几个周期，让摆动能循环 |
| export | `export/<name>.glb`、`.vrm`、`-usd.glb` | 带 `game.lods` 的 `kiln mesh -lods`，脸部形态键只放在最精细的一级，每一级都保留弹簧；带 `game.authors` 的 `kiln vrm`，VRM 的元数据要求填写作者；为 Apple 的 USDZ 转换器导出一级，并检查它无法承载的内容。每个 `.glb` 都会重新加载，远超比例的 LOD 级别会给出警告 |
| scene | `<name>.scene.yaml` | 带 `game.look` 的 `kiln import -look` |
| turntable | `turntable/` | 按包围盒取景的 `kiln turntable`，因此伸向一侧的道具不会让人物变小；`PATH` 上有 ffmpeg 时输出 MP4，否则输出 GIF |
| review | `review/` | `kiln views`、按骨架头部取景的面部特写、从侧面看每个片段的联系表，以及 `score.json`，即导出的脸对照正视图的 `kiln facescore` 结果 |

转台和审阅图以 720x960（`-size`）、2 倍超采样（`-ss`）和 4 倍多重采样渲染；在 `-device cpu` 下，`-ss 1` 能让它们快好几倍。

高度最先设定，因此骨架的弹簧和片段的步幅都以米为单位。导出的片段把弹簧的摆动写成关键帧，文件也保留了弹簧：自行模拟弹簧的游戏（如带 `springBones: fromGLTF` 的 NSGo Game 动画图）要把弹簧关节从片段中屏蔽掉，否则会摆动两次。没有 `game.authors` 时不写 `.vrm`，运行会给出警告。NSGo Game 目前还不能从加载的 glTF 中读取卡通材质，所以在游戏中导出的文件会先用 PBR 回退材质绘制；`kiln import -look toon` 和 `kiln render` 能读取卡通外观。`game.rig: false` 构建不带骨架、表情、片段和 VRM 的道具或生物；空列表（如 `clips: []`）关闭对应步骤；`-until <step>` 提前停止。

`parts: {body: {}}` 用模板身体替换生成模型的皮肤：与正、背视图所示皮肤拟合的固定拓扑四边形管，带上胸、手指和脚趾的完整 VRM 骨架，以及单一的肤色（脸部部件会把它设为脸的颜色）。生成的服装保留，按附近的身体分配权重，服装下面的身体面会删除；生成贴图溢到服装和头发上的皮肤保持原样。

实验性，需手动开启：`parts: {outfit: [...]}` 用基于模板身体、取自部件库的服装替换生成模型的服装：`boots`、`bracelet`、`brooch`、`buttons`、`skirt`、`bow`、`blouse`、`sailor-collar` 和 `sash`，它们的下摆、宽度、袖口和颜色从正、背视图读取。它们的材质是平涂的赛璐璐颜色，细节线条干净（如领子的条纹和裙子的波浪边），而不是投射的贴图；刚性部件各跟随一根骨骼，裙子的各层跟随裙子骨链，其余部件跟随下面的身体，被它们盖住的身体面会删除。生成的服装随之删除，领口以下搭在它们上面的头发也一样；`generated` 保留没有部件覆盖的生成服装。它需要 `parts.body`。设置 `parts.outfitFit: mesh` 时，部件改为与生成的服装而非视图轮廓拟合：裙子的各层取其体积、下摆和褶数，袖子、靴子、胸针和蝴蝶结取其尺寸，身体的权重则带到除裙子外的所有部件上。

实验性，需手动开启：`parts: {clothFrom: mesh}` 保留生成模型自己的服装及其设计中的每一层、荷叶边和衣片及其权重，但把它重建为干净的赛璐璐服装：去除重建产生的碎片，在其原样的表面上平滑着色，并用从概念视图中取的几种平涂颜色重画它的贴图（贴图中烘进的光照看起来像玻璃），让各层保持分开：裙子的彩色饰带画上波浪边，臀部以上彩色布料上的浅色饰线（如领子的条纹）保留，从褶皱间透出的模型皮肤改用服装的颜色。领子的条纹沿边缘画成干净的线条，最外层裙子画成半透明，靴子、手镯、胸针、纽扣和背后的蝴蝶结换成与服装拟合的部件库部件，胸衣上肤色的小块变成珍珠。它需要 `parts.body`，并取代 `parts.outfit`。

实验性，需手动开启：`parts: {surface: model}` 保留生成模型自己带贴图的皮肤、脸、头发和服装，只采用部件的骨架：`parts.body` 的骨架（带 UpperChest、手指和脚趾）及其权重带到模型的皮肤和服装上，大腿上方的裙子各层保留骨架自己的权重；加上 `parts: {face: {}, hair: [{from: mesh}]}` 时，头发骨链沿模型自己的发束追踪并带碰撞体，脸只用于定位它们，模型的头发按每个顶点最近的发束分配权重。画上的脸保留其贴花和表情。它需要 `parts.body`，不接受 `parts.outfit` 和 `parts.clothFrom`。生成的手通常是连指手套状，手指粘在一起，所以默认（`parts.hands: template`）从手腕起用模板身体的手替换：按模型的手调整大小和姿势，焊接到它的手腕，在原来手的位置按其贴图上色，每根手指分开并有自己的骨骼；`parts.hands: model` 保留模型自己的手。

`parts: {face: {}}` 用为角色构建的脸替换生成模型的脸：一个与模型头发下的头部拟合的头部模板，眼睛、睫毛、眉毛和嘴根据正视图重画为各自独立的网格，带眼部和下颌关节，并由全部 18 个 VRM 表情驱动，而画上的脸的贴花只能覆盖贴图。它的 `eyes`、`brows` 和 `mouth` 目前只接受 `auto`，从正视图读取；`blush: false` 不画腮红。

`parts.hair` 列出用来替换生成模型头发的发簇类型，可选 `ahoge`、`fringe`、`side` 和 `back`：在脸部头部模板上梳理的动漫发簇，刘海之外沿头发下缘、正背视图中每个发尖对应一簇；从发缝扫到眉间形成尖角的刘海；远侧太阳穴垂下的一缕；一根卷曲的呆毛。它们使用平涂的赛璐璐发色和更深的内层，正视图中戴的发夹刚性固定在头上，每簇头发都有一条弹簧骨链，摆动时避开拟合在头、颈和肩内部的碰撞体。它需要 `parts.face` 和 `source.views.back`；kiln rig 自己的头发骨链不放入 `game.chains`。`expressions` 步骤在模型旁写出每个视图的头发叠在构建的头发上的图，即 `<name>-face-hair-front.png` 和 `-back.png`，其报告的 `hairParts` 给出发尖、各类发簇、骨链，以及头发与每个视图的吻合程度。带 `from: mesh` 的条目（如 `hair: [{from: mesh}]`）改为重建生成模型自己的头发并保留其设计：去除其中不是头发的部分（溢到上面的皮肤和发夹颜色、孤岛、垂到视图中头发以下的部分），把它的碎面和毛糙边缘平滑地融入头发主体并使用视图中的赛璐璐颜色，每缕头发的末端都得到一个扫掠的发簇和自己的弹簧骨链；省略 `kind` 时保留所有类型。没有 `parts.hair` 时，生成模型保留自己的头发。

`kiln facescore <name>.glb -concept front.png [-vrm <name>.vrm]` 对照概念图衡量一张脸：是否仍画有脸部贴花；在 1200 px 特写中虹膜边缘的梯度能量，缩到概念图的比例后与概念图自身相比；完全闭眼时是否还露出虹膜，以及特写中除眼睛之外是否有任何变化；VRM 的 18 个预设绑定了多少；以及两张脸的皮肤叠合后，眼睛和嘴离概念图的位置相差多少个头高。它渲染导出文件最精细的细节级别，因为特写显示的就是这一级。概念图从不放大，它衡量的渲染图保留在 `-renders-dir` 中。

已有的视图会保留，因此手工修好的视图不会丢失；角色文件在视图绘制之后有改动时，运行会提示。只有当模型所依据的视图或网格设置改变时才会重新生成模型，手工放置或编辑的模型会保留。之后的每一步都在 `steps.json` 中记录自己的设置和所读文件的哈希，只在其中之一改变时重新运行；因此新增一个片段会重做片段及其后的步骤，但保留网格、骨架和脸，中途停下的运行会从停下的地方继续。`-force` 重做每一步，但未改变的请求取自缓存；`-regenerate` 会再次付费。

## 从已生成的模型出发

`source` 块从磁盘上已有的文件（相对角色文件）构建，例如在别处运行的混元任务及其所依据的原画。这样任何步骤都不会发送请求或读取密钥，文件也无需描述：

```yaml
version: 1
name: Tide Healer
height: 1.55
source:
  mesh: hunyuan/mv.glb
  views: {front: art/front.png, back: art/back.png}
game: {tris: 40000, clips: [idle, walk, run, attack, jump], authors: [Mira Studio]}
```

各步骤也可以单独运行：

```sh
kiln gen image a lighthouse keeper, anime concept art -o keeper.png
kiln gen image mira.character.yaml -ref style.png
kiln gen turnaround mira.character.yaml -o out/mira/views
kiln gen model out/mira/views -o out/mira/mira.glb
```

`-ref` 把参考图发送到 `/v1/images/edits`，而不是只根据提示词生成。`kiln gen model` 接受一张正视图或一个多视图目录，kiln 会检查能否加载返回的模型。面数交给混元决定，默认为几十万；`kiln character` 请求 100000，这是骨架步骤能处理的主角级游戏预算，除非文件设置了 `mesh.faces`。

## 费用与重新运行

- `-dry-run` 按将要发送的样子打印每个请求，图片以名称、大小和哈希显示，不发送任何内容；它不读取密钥，因此从不弹出钥匙串提示。
- 请求的键由决定其结果的一切构成：端点、模型、提示词、参数及输入图片的哈希。来源记录带有相同键的输出保持不动；否则已付费的结果从 `<user cache dir>/kiln/gen` 取出。
- 只有 429（表示服务商拒绝了请求）会重试。请求发出后的其他任何情况都可能已经计费，因此 kiln 会报告而不重试。
- 混元任务的 id 在 kiln 开始等待之前就已记录。超时或被中断的运行会让任务继续在服务商处运行，下一次运行会等待那个任务而不是提交新任务，只要 TokenHub 仍保留它（24 小时）。

## 多视图模型

混元的 `multi_view_images` 只接受公开 URL，而 Kiln 没有自己的图床，因为是否公开未发布的概念图由用户决定。没有图床时，`kiln gen model` 只发送正视图，并说明省略了哪些视图。对于已在网上的图片，传入 `-view back=https://...`；或者把 `KILN_GEN_UPLOAD_CMD` 设为一条发布 `{file}` 并打印其 URL 的命令，它通过 shell 运行，路径会加引号。

## Tripo

```sh
kiln tripo login
kiln tripo text a weathered wooden treasure chest -o chest.glb
kiln tripo image concept.png -model P2-20260801 -face-limit 8000 -o chest-low.glb
kiln tripo multiview front.png left.png back.png right.png -o chest.glb
kiln tripo balance
```

`kiln tripo` 通过 Tripo 的 v3 API 生成模型：可以从提示词、一张图片，或按正面、左面、背面、右面顺序给出的两到四个视图出发，省略的视图写 `-`。本地图片会先上传，PNG 和 JPEG 走 `/v3/files`，WebP 走预签名上传；URL 原样发送。H 系列（默认的 `v3.1-20260211` 和 `v3.0-20250812`）生成细节丰富的模型，P 系列（`P2-20260801`、`P1-20260311`）生成拓扑干净的低模；所选模型不接受的选项和面数上限会在上传或计费之前被拒绝。Kiln 会把每个 `.glb` 重新加载一遍，`-json` 报告其三角形数和顶点数；H 系列的 `-quad` 网格以 FBX 返回，并保留该扩展名。

请求的缓存与续跑方式与 `kiln gen` 相同，有效期为 Tripo 保留任务文件的 7 天。停止等待的运行（`-timeout`，默认 10 分钟）会打印任务 ID；重新运行同一命令，或运行 `kiln tripo task <id> -wait -o chest.glb`，即可取回该任务而无需再次付费。Tripo 的下载链接会过期，因此任务一成功就下载模型，其 `.gen.yaml` 记录任务 ID、模型、输入、Tripo 给出的创建时间和任务费用。

Tripo 的密钥属于两个站点之一：国际站（`ov`，`openapi.tripo3d.ai`）或中国大陆站（`cn`，`openapi.tripo3d.com`）。`kiln tripo login` 把密钥连同其区域一起保存，`-region`、`KILN_TRIPO_REGION` 或 `TRIPO_REGION` 可覆盖该区域；kiln 从不猜测区域。`login` 默认通过浏览器登录：打印一个链接和一次性验证码，验证码获批后保存密钥；加 `-no-wait` 时立即返回，由下一次 `login` 完成。这种登录方式沿用 Tripo 官方 CLI 的协议，不属于 Tripo 公开的 API，因此在 Tripo 尚未开启它的地方，用 `kiln tripo login -key` 从终端或 stdin 读取在控制台 API 密钥页面创建的密钥。环境变量 `KILN_TRIPO_API_KEY` 或 `TRIPO_API_KEY` 优先，`kiln tripo logout` 会删除已保存的密钥。

生成的身体也可以沿用已有的绑定，而不必重新绑定：`kiln wrap` 把绑定好的模板贴合到它上面，保留模板的拓扑、UV、蒙皮和动画片段（[把模板包裹到扫描模型上](authoring.md#wrapping-a-template-onto-a-scan)）。

## 密钥与端点

```sh
kiln gen keys list
kiln gen keys base openai https://gateway.example/v1
kiln gen keys remove openai
```

密钥的存放位置与 `kiln assets` 的密钥相同：先看环境变量（`KILN_OPENAI_API_KEY`，然后 `OPENAI_API_KEY`；`KILN_HUNYUAN_API_KEY`，然后 `TOKENHUB_API_KEY`），再看系统钥匙串，最后是私有的 `credentials.yaml`。`keys set` 从终端或 stdin 读取密钥，从不通过参数接收，任何命令最多显示密钥的后四个字符。基础 URL 依次取自 `-base-url`、`KILN_OPENAI_BASE_URL`（或 `OPENAI_BASE_URL`）和 `KILN_HUNYUAN_BASE_URL`，然后是凭据旁边的 `gen.yaml`；末尾的 `/v1` 会去掉，因此任何 OpenAI 兼容网关都能用。TokenHub 的提交和查询路径遵循其公开的 API，`KILN_HUNYUAN_SUBMIT_PATH` 和 `KILN_HUNYUAN_QUERY_PATH` 可为把它们映射到别处的网关改动路径。这些命令都不在 `kiln mcp` 下运行。

## 来源记录与许可证

每个生成的文件旁边，`<file>.gen.yaml` 记录服务商、模型、端点、操作、提示词及改写后的提示词、参数、每张输入图片的角色和 SHA-256（URL 不含查询部分）、服务商的请求 id 和任务 id、请求的键、生成时间、服务商的条款以及文件自身的哈希。它从不保存密钥、图片字节或签名链接。

它的许可证是 `generated`：即服务商条款所允许的范围，而不是素材库的许可证。文件旁边的 NSGo Game 导入附属文件以 `LicenseRef-Kiln-Generated` 为服务商和模型署名，并以条款页面作为来源，因此 `go tool game release` 接受它，`go tool game credits` 会列出它。生成的资产能否在某个产品中发布，由其所有者对照这些条款核实。

# Cloudy Lite 极致性能与动效清理改造方案

> **目标画像**：老旧核显 / 轻薄办公本（Intel HD 4000 ~ UHD 620、4~8 GB 内存，Windows 优先）
> **改造路线**：彻底裁剪版 Lite 分支（代码级删除重型着色器、玻璃材质、复杂动效与边缘高负载模块，不兼容旧 `settings.json`，独立应用身份与配置目录）

---

## 1. 核心目标与量化验收基线

| 维度 | 改造前现状（默认开启） | Lite 改造目标 |
| --- | --- | --- |
| **自定义 GPU 着色器** | 18 处 `shader.MustCompile`（含单像素 63 次采样的 `barGlassShader`、9 套动态背景、主题揭示、逐字扫光等） | **0 处**（全部移除，100% 回归基础 2D 矢量/位图绘制） |
| **系统与界面模糊** | 默认 Mica（`VibrancySidebar`）+ `BackdropBlur` + 歌词多行 `Blur` + 发光双层 `Blur` + 弹窗展开期 `Blur` | **0 模糊**（强制 `VibrancyNone`，所有浮层纯色 + 1px 细边框） |
| **常规播放期帧率** | 逐字扫光满刷新率（60~144 fps）、底栏旋转唱片 15 fps、动态背景 30 fps、彗星进度条 30 fps | **接近 0 fps**（仅进度条移动 1 物理像素或歌词换句时触发单帧重绘） |
| **界面动效** | 弹簧缩放、共享元素 3D 飞行、弹窗生长模糊、液态透镜、主题圆形揭示 | **极致瞬切**（仅保留 hover/press 瞬时或极短纯色反馈、歌词切行定位） |
| **内存与解码开销** | 列表封面 CPU/GPU 双解码、封面内存缓存 32 MB、封面请求最高 800 px、可选 ~982 MB 本地 ONNX 模型 | **消除列表双解码**、封面请求封顶 400 px、封面缓存 16 MB（后台 4 MB）、页面缓存减半、彻底移除 ONNX/AI 模块 |
| **防误覆盖** | `mygo.json` 指向 `nya-owo/cloudy` 自动更新，且启动迁移旧目录 | 独立 `Cloudy Lite` / `cloudy-lite` 身份，移除旧目录迁移，彻底移除上游自动更新 |

---

## 2. 架构决策汇总（设计定稿）

1. **表面材质与窗口合成**：全纯色平面化。禁用 Win11 Mica/Acrylic（强制 `VibrancyNone`），移除所有 `BackdropBlur`、液态玻璃、毛玻璃及重阴影（`Shadow(0, 18, 44, -12)`）；菜单、弹窗、设置页改用 `a.pal` 纯色表面 + 1px `hairline` 边框（极轻阴影或无阴影）；底部播放条默认停靠底部直角（`BarDocked` 固化，移除悬浮胶囊模式）。
2. **动效底线**：彻底移除所有位移动画、缩放弹簧、共享元素飞行、展开模糊、旋转唱片、液态透镜、水滴液颈、主题揭示和列表入场交错动画；仅保留按钮/列表项 hover 与 press 的瞬时/极短背景变色反馈，以及歌词切行定位。
3. **Now Playing 与歌词**：
   - 歌词彻底改为**纯按行高亮**（仅切行时重绘，播放期 0 fps），删除逐字扫光 shader（`lyric_sweep.go`）、歌词景深模糊（`LyricBlur`）、双层发光辉光（`NpLight`）、透视弧形歌词（`LyricPerspective`）与舞台歌词（`LyricsStage`）。
   - 播放页背景改为**封面主色双色线性渐变**（切歌时取主色生成，0 模糊、0 离屏纹理 Canvas），彻底删除 9 套动态背景着色器与静态 1/8 模糊图。
4. **边缘高负载模块处置**：
   - **保留并轻量化**：桌面歌词（`ui_float.go` / `desk_*.go`）——移除 `desk_scroll.go` 扫光 shader，改为轻量按行/低频渲染。
   - **彻底删除**：Mini 悬浮窗、歌单拖拽排序、音频分析面板（含 player 侧 FFT）、本地 AI 播客字幕与智能切歌分轨（`internal/speech`、`internal/automix`、`internal/onnx`）、macOS 灵动岛（`notch`）、背景图库与焚毁特效。
5. **设置与配置**：彻底删除所有废弃的视觉/动效/玻璃/省电/Mini/分析/AI/更新设置项，精简设置分组；使用全新的 `cloudy-lite` 独立配置目录，不兼容旧 `settings.json`。
6. **平台与测试**：Windows 优先（移除 macOS 灵动岛）；保留 `cloudy-dev` 自动化调试通道（独立或明确命名 socket），清理废弃视觉测试并重设 Lite 零帧预算测试基线。

---

## 3. 模块删除与重构清单

### 3.1 彻底删除的文件 / 目录

| 分类 | 待删除文件 / 目录 | 关联解耦点 |
| --- | --- | --- |
| **液态/毛玻璃着色器** | `internal/app/ui_barglass.go`<br>`internal/app/glass_preview.go` | `ui_pane.go`、`ui_player.go`、`ui_settings.go`、`go.mod`（若不再使用 `plugins/glass`） |
| **9 套动态背景着色器** | `internal/app/backdrop.go`<br>`internal/app/backdrop_scenes.go`<br>`internal/app/backdrop_silk.go`<br>`internal/app/backdrop_latent.go`<br>`internal/app/backdrop_moon.go`<br>`internal/app/backdrop_pool.go`<br>对应 `backdrop*_test.go` | `ui_nowplaying.go`、`app.go`、`settings.go` |
| **舞台歌词与光效** | `internal/app/ui_stage.go`<br>`internal/app/ui_stage_styles.go`<br>`internal/app/ui_stage_cadenza.go`<br>`internal/app/stage_chisu.go`<br>`internal/app/stage_scene.go`<br>`internal/app/ui_light.go`<br>对应 `stage_*_test.go`、`light_test.go` | `ui_nowplaying.go`、`ui_player.go`、`ui_expand.go`、`settings.go` |
| **主题揭示与局部炫技 Shader** | `internal/app/theme_reveal.go`<br>`internal/app/page_gallery_burn.go`<br>`internal/app/page_image.go` / `page_gallery.go`（自定义背景图库）<br>对应 `theme_reveal_test.go`、`burn_frames_test.go` | `app.go`、`ui_main.go`、`ui_settings.go`、`ui_cover.go`（移除 `glareShader`） |
| **Mini 悬浮窗** | `internal/app/ui_mini.go`<br>`internal/app/mini_more.go`<br>`internal/app/mini_layer_windows.go`<br>`internal/app/mini_layer_other.go`<br>`internal/app/mini_mouse_windows.go`<br>`internal/app/mini_mouse_other.go`<br>`internal/app/mini_more_test.go` | `ui_float.go`（删除 L1300-1467 Mini 逻辑）、`app.go`（`miniWin`）、`tray.go`、`settings.go` |
| **音频分析面板 & FFT** | `internal/app/ui_analysis.go`<br>`internal/app/analysis.go`<br>`internal/app/analysis_key_test.go`<br>`internal/player/analysis.go`<br>`internal/player/analysis_test.go`<br>`internal/player/analysis_loud_test.go` | `app.go`（`an`、`anScrub`）、`ui_nowplaying.go`（`paneAnalysis`）、`internal/player/player.go`、`settings.go` |
| **AI 播客字幕 & 智能切歌分轨** | `internal/speech/`（整个目录）<br>`internal/automix/`（整个目录）<br>`internal/onnx/`（整个目录）<br>`internal/player/stems.go`、`buildup.go`、`automix.go` 及对应测试<br>`internal/app/captions.go`、`ui_captions.go`、`automix.go` 及对应测试 | `main.go`（移除 `automix.IsHelper` 拦截）、`app.go`、`ui_nowplaying.go`（`paneCaptions`）、`internal/player/player.go`、`gapless.go`、`profile.go`、`ui_settings.go` |
| **歌单拖拽排序** | `internal/app/ui_song_drag.go`<br>`internal/app/ui_order_mode.go`<br>`internal/app/playlist_order.go`（如有）及对应测试 | `app.go`（`songDrag`、`orderEdits`、`orderGlide`、`orderRevision`）、`ui_main.go`、`ui_pages.go`、`ui_track_motion.go`、`ui_playlist.go` |
| **macOS 灵动岛** | `internal/app/notch_darwin.go`<br>`internal/app/notch_other.go`<br>`internal/app/ui_notch.go`<br>`internal/app/notch_test.go`、`notch_settings_test.go` | `app.go`（`notch`）、`settings.go`、`ui_settings.go` |
| **省电模式与上游自动更新** | `internal/app/power_saver.go`<br>`internal/app/updates.go`、`ui_update.go`、`channel.go`、`whats_new.go` | `app.go`、`ui_settings.go`、`mygo.json`（移除 `updates` 配置段） |

### 3.2 核心重构文件清单

| 文件 | 改造要点 |
| --- | --- |
| `mygo.json` | 改为 `name: "Cloudy Lite"`、`slug: "cloudy-lite"`、`identifier: "io.github.nya-owo.cloudy-lite"`；删除 `updates` 段，彻底断绝上游更新覆盖风险。 |
| `internal/app/ui_pane.go` | 将 `paneSurfaceAt` / `a.pane` / `a.dialogPane` / `a.paneGrowing` 统一收口为**纯色 `a.pal` 背景 + 1px `hairline` 边框**，移除所有 `barGlass`、`glass.Paint`、`BackdropBlur` 与重阴影。 |
| `internal/app/motion_kit.go`<br>`internal/app/ui_expand.go` | 剥离弹簧/补间/飞行/生长模糊/液态透镜：`growPane` 直接按目标尺寸瞬显；`pressPose`、`loadedIn`、`cardIn`、`commentIn` 改为透传（no-op）；移除 `flights`、`coverFlight`、`scalingBody`、`barDisc`（旋转唱片）；移除 `motionOff/Lite/Full` 三级分发。 |
| `internal/app/ui_nowplaying.go`<br>`internal/app/lyric_sweep.go` | 播放页背景改为封面主色双色线性渐变（直接矢量绘制，无离屏 Canvas）；歌词改为纯按行高亮（当前行粗体/高对比度，其余行次要色），彻底删除 `lyric_sweep` shader 与 `p.AnimationFrame()` 全刷新率循环。 |
| `internal/app/ui_player.go` | 固化停靠式纯色底栏（移除悬浮胶囊与玻璃逻辑）；彻底删除 `Smoke` 30 fps 彗星尾焰与音频电平读取；进度条仅在移动 >= 1 物理像素时触发单帧重绘；封面静态显示不旋转。 |
| `internal/app/ui_float.go`<br>`internal/app/desk_scroll.go` | 保留桌面歌词窗口，删除 `desk_scroll.go` 中的扫光着色器与高频动画，改为按行瞬切/低频文本渲染；删除 Mini 窗创建与切换代码。 |
| `internal/app/ui_cover.go`<br>`internal/app/ui_together_drops.go` | 移除封面 3D 倾斜与 `glareShader` 反光；移除一起听液颈融合路径动画（改为静态双圆点）。 |
| `internal/app/artwork.go`<br>`internal/app/cache_trim.go`<br>`internal/app/mem_release.go` | **深度内存与解码优化**：见第 4 节。 |
| `internal/app/settings.go`<br>`internal/app/ui_settings.go` | 删除 `moveOldData()` / `copyFormerData()`；清理全部废弃字段与设置行（玻璃、外观预览、动效、背景图库、歌词模糊/发光/透视/舞台、省电、Mini、AI 字幕、自动更新）；设置页精简为纯核心听歌配置。 |
| `internal/app/perf_test.go` 等 | 删除与已裁剪模块/动效绑定的旧测试；更新 `perf_test.go` 为 **Lite 零帧基线测试**（验证播放期歌词静态 0 fps、底栏无旋转 0 fps、页面/弹窗瞬切无残留 `FramePending`）。 |

---

## 4. 内存、解码与渲染管线深度压榨细节

### 4.1 消除封面双解码（CPU & GC 减半）
- **现状痛点**：`artwork.go` 中 `decodeArt` 对每一张封面同时执行标准库 `image.Decode` 和 GPU `ui.DecodeBitmap`，仅为了给列表和背景计算 `dominantColor`、`blurImage`、`coverPalette`、`meanLight`、`scene.CoverOf`。在低配 CPU 上快速滚动歌单时，会产生大量短命 RGBA 对象和双倍解码耗时。
- **Lite 方案**：
  1. 列表与普通页面封面：**仅调用 `ui.DecodeBitmap`**，完全跳过 `image.Decode` 与所有调色板/模糊计算。
  2. 当前播放曲目（Now Playing）：仅在切歌时对单张当前封面按需取极小缩略图（如 64×64）提取 1~2 个主色用于双色线性渐变，之后立即释放 CPU 像素。
  3. 封面网络请求参数 `netease.Sized(url, n)` 全局封顶至 **`400px`**（列表项保持 `96~160px`，播放页封面封顶 `400px`，不再拉取 `600/800px` 大图）。

### 4.2 缓存上限与主动内存回收
- **封面内存缓存（`artwork.go`）**：
  - 前台上限 `artLimit`：`32 MB → 16 MB`（超限 trim 至 `12 MB`）。
  - 托盘隐藏上限 `hiddenArtLimit`：`8 MB → 4 MB`。
  - 并发抓取信号量 `sem`：`8 → 4`（降低弱网/低配 CPU 瞬时并发峰值）。
- **页面数据缓存（`cache_trim.go`）**：上限整体减半：
  - `maxCachedPlaylists`: `48 → 24`
  - `maxCachedArtists`: `24 → 12`
  - `maxCachedAlbums`: `32 → 16`
  - `maxCachedUsers`: `16 → 8`
  - `maxCachedPodcasts`: `24 → 12`
  - `maxCachedSearches`: `16 → 8`
  - `maxNavHistory`: `64 → 32`
  - `maxAutoTagCache`: `256 → 128`
- **堆内存回收（`mem_release.go`）**：
  - 移除 `npMoving()` 延迟判断（已无展开动画）。
  - 切页/失焦触发阈值 `eventWorth`：`16 MB → 8 MB`；后台巡检 `quietWorth`：`32 MB → 16 MB`，在 4~8 GB 机器上更积极地将空闲堆归还操作系统。

### 4.3 后台轮询与帧唤醒收敛
- **常规播放态**：
  - 底栏唱片：静态，**0 fps**。
  - 进度条：按物理像素步进唤醒（约 0.5~2 fps），无 `Smoke` 30 fps 循环。
  - Now Playing 歌词：仅在切行时触发 1 次重绘（约 0.2~0.5 fps），无 `AnimationFrame()` 满刷循环。
  - 桌面歌词（打开时）：仅在切行时重绘，移除 `desk_scroll` 扫光着色器；`desk_watch.go` 全屏检测间隔从 `120ms` 放宽至 `500ms`（降低后台唤醒频率）。

---

## 5. 分阶段实施路线图

每次改造按**独立可编译、可验证阶段**推进，避免一次性改爆难以排错：

### 阶段一：应用身份隔离与重型独立模块剥离
- 修改 `mygo.json` 为 `Cloudy Lite` / `cloudy-lite`，移除 `updates` 配置；移除 `updates.go`、`ui_update.go`、`channel.go`、`whats_new.go` 及 `moveOldData`/`copyFormerData`。
- 彻底删除：
  - AI 播客字幕与分轨（`internal/speech`、`internal/automix`、`internal/onnx`、player 侧 `stems/buildup/automix`、`main.go` helper 拦截）
  - 音频分析面板（`ui_analysis.go`、`analysis.go`、player 侧 `analysis.go`）
  - Mini 悬浮窗（`ui_mini.go`、`mini_*.go`、`ui_float.go` Mini 段）
  - 歌单拖拽排序（`ui_song_drag.go`、`ui_order_mode.go`）
  - macOS 灵动岛（`notch*.go`、`ui_notch.go`）
- **阶段验收**：`go vet ./internal/...` 通过，`go build .` 成功，启动后独立数据目录生效且无上游更新请求。

### 阶段二：着色器、玻璃与模糊体系清零
- 删除 `ui_barglass.go`、`glass_preview.go`、`backdrop*.go`、`ui_stage*.go`、`stage_*.go`、`ui_light.go`、`theme_reveal.go`、`page_gallery_burn.go`、`page_image.go`/`page_gallery.go`、`power_saver.go`。
- 改造 `ui_pane.go`：所有浮层、菜单、弹窗、设置页统一纯色 + 1px `hairline` 边框，移除 `BackdropBlur` 与重阴影。
- 强制 `VibrancyNone`（禁用 Mica/Acrylic）；固化 `ui_player.go` 停靠式纯色底栏并删除 `Smoke` 尾焰；删除 `ui_cover.go` 的 `glareShader`。
- **阶段验收**：全仓库搜索 `shader.MustCompile`、`BackdropBlur`、`.Blur(` 归零（除必要的静态图标/无 GPU 模糊外），编译运行确认明暗两套主题下菜单/弹窗/底栏层次清晰可读。

### 阶段三：动效瞬切化与歌词/播放页零帧重构
- 改造 `motion_kit.go` 与 `ui_expand.go`：移除所有弹簧、飞行、缩放、展开模糊、液态透镜、旋转唱片、交错入场；弹窗/页面/播放页全部瞬切，仅保留按钮/列表项纯色 hover/press 反馈。
- 重构 `ui_nowplaying.go` 与 `lyric_sweep.go`：播放页背景改为封面主色双色线性渐变；歌词改为纯按行高亮（0 fps 空闲）；移除 `ui_together_drops.go` 液颈路径动画。
- 轻量化桌面歌词（`desk_scroll.go`）：移除扫光 shader，改为按行切换渲染；`desk_watch.go` 轮询放宽至 `500ms`。
- **阶段验收**：使用 `cloudy-dev` 或实机运行，确认播放态 GPU 占用骤降、点击切页/开关播放页零延迟无残影。

### 阶段四：设置页大瘦身与内存/解码压榨
- 精简 `settings.go` 与 `ui_settings.go`：彻底删除所有废弃字段与设置控件，重构清爽的 Lite 设置分组。
- 改造 `artwork.go`、`cache_trim.go`、`mem_release.go`：
  - 消除列表封面双解码，仅当前播放曲目按需提取主色；
  - 封面请求封顶 `400px`；
  - 封面内存上限 `16 MB`（后台 `4 MB`）、页面缓存减半、收紧空闲 `FreeOSMemory` 阈值。
- **阶段验收**：快速滚动 200+ 首歌单观察内存峰值与回落速度，确认无 CPU 解码抖动。

### 阶段五：测试基线重建与最终验收
- 清理已删除模块与废弃动效/玻璃测试文件，修正 `TestHoversTakeTheSet` 等过时静态规则测试。
- 重写 `internal/app/perf_test.go`：建立 **Lite 零帧预算回归测试**（播放态底栏 0 fps、歌词静止态 0 fps、弹窗/切页瞬切无残留动画帧），并新增**静态源码防回退测试**（禁止仓库内重新引入 `shader.MustCompile`、`BackdropBlur`、`.Blur(` 与非必要 `AnimationFrame()`）。
- 运行 `go vet ./internal/...` 与 `go run ./scripts/testshard` 全量通过；对比改造前后二进制体积、空闲/播放期 GPU 占用与内存占用。

### 阶段六：规范文件、Skill、文档与工程配置全面同步
代码瘦身的同时，同步重写项目的所有 AI 规范、设计文档、Skill 与对外文档，**从制度和工具层彻底防止后续开发/AI 助手把动效与玻璃代码“写回来”**：

| 目标文件 / 目录 | 改造内容 |
| --- | --- |
| **`AGENTS.md`** | 全面重写为 **Cloudy Lite 开发与 Agent 规范**：<br>1. 更新 Code map，删除已裁剪模块（`internal/speech`、`automix`、`onnx`、`ui_stage*`、`ui_analysis`、`ui_mini`、`notch*`、`updates`、`backdrop*`、`ui_barglass` 等）。<br>2. 彻底替换“The interface”与“Settings rows”章节，删除动效 token、液态玻璃、三级动效、玻璃/背景预览卡片等旧约束，改为 **Lite 硬红线**（零 shader、零模糊、零弹簧/飞行、纯色 + 1px 细边、0 fps 静态播放态）。<br>3. 清理上游 `nya-owo/cloudy` 专属发布流程（预览版、感谢墙、作者提交签名限制），改为 Lite 仓库自身的分支、CI 与验收标准。 |
| **`docs/ui.md`** | 全面重写为 **Cloudy Lite 界面设计规范**：<br>1. 移除全部液态玻璃、毛玻璃、重阴影、11 个动效 token、主题圆形揭示、`pressPose`/`growFrom`/`loadedIn`、歌单拖拽与 `液体UI经验.md` 引用。<br>2. 确立 Lite 平面视觉规范：纯色表面明度层级（页面 vs 浮层 vs 控件）、1px `hairline` 边框、停靠式底栏、纯按行高亮歌词、封面主色双色线性渐变播放页。<br>3. 明确**性能红线**：禁止新增 GPU shader、实时模糊、高频定时重绘与列表双解码。 |
| **`.agents/skills/`** | 1. 更新 `.agents/skills/mygo-maintenance/SKILL.md`：保留 MyGo 生命周期/身份/线程/验证规范，补充 Cloudy Lite 性能与渲染约束（禁用 `BackdropBlur`/`.Blur(`/持续 `AnimationFrame()`，优先纯色 2D 绘制与低内存解码）。<br>2. 新增项目专属性能护栏 skill（如 `.agents/skills/cloudy-lite-perf/SKILL.md`）：沉淀 Lite 零动效、零着色器、低内存缓存与零帧预算测试（`perf_test.go`）的开发与审查清单，让所有后续 Agent 改动自动受控。 |
| **`README.md` & `CHANGELOG.md`** | 1. 彻底重写 `README.md` 为 **Cloudy Lite** 介绍：突出“面向老旧核显与低内存电脑的极致轻量网易云音乐客户端”定位，列明与原版 Cloudy 的核心取舍（砍掉玻璃/动效/AI/分析换取极低 GPU 与内存占用）、支持的功能、Windows 本地构建方式，并保留基于 `nya-owo/cloudy` / `egoist/mygo-cloudmusic` 的致谢与 AGPL-3.0 协议说明。<br>2. 移除上游 `nya-owo/cloudy` 下载/Star 徽章、QQ 群及旧版炫技宣传图（液态玻璃、9 套背景、律动、分析页、翻页台历等）。<br>3. 重置或分节标记 `CHANGELOG.md` 的 Cloudy Lite 起点版本。 |
| **废弃文档与媒体资源** | 1. 删除已裁剪功能对应文档：`docs/automix-models.md`、`docs/sponsor.md`（若不再保留赞助/感谢墙）；按需清理 `docs/media/` 下废弃的大体积演示视频/炫技动图以减小仓库体积。<br>2. 评估清理或归档 `website/`（若 Lite 不维护独立官网）。<br>3. 更新 `mcp/README.md`：同步独立 socket 名（`cloudy-lite-automation.sock`）与精简后的自动化页面/命令清单。<br>4. 精简 `RELEASING.md` 为 Windows 单平台手动/Tag 发布流程（无自动更新通道与预览版通道）。 |
| **`.github/` CI 与模板** | 1. 保留并精简 `.github/workflows/test.yml`（Windows 构建 + `go vet` + Lite 零帧预算单测）。<br>2. 移除上游专属工作流：`preview.yml`、`release-macos.yml`、`release-macos-intel.yml`、`release-linux.yml`、`FUNDING.yml`；按需改造 `release.yml` 为纯 Windows 打包发布。<br>3. 更新 `.github/ISSUE_TEMPLATE/*` 与 `PULL_REQUEST_TEMPLATE.md` 为 Cloudy Lite 模板（要求附低端机配置/资源占用信息，移除上游玻璃/动效勾选项）。 |

---

## 6. 风险与注意事项

1. **纯色平面下的层级可读性**：移除玻璃模糊与重阴影后，浮层（菜单/弹窗/设置页）与底层页面同色容易“粘连”。需在 `ui_pane.go` 中严格保证浮层背景色与页面背景色有明确明度差，并配以 1px `hairline` 边框（明暗双主题与 Now Playing `onDark` 场景均需逐一检查）。
2. **`mygo` 框架依赖清理**：移除 `plugins/glass` 调用后，执行 `go mod tidy` 检查是否有可一并剔除的间接依赖（注：`purego` 仍被 `internal/ocr` 与 `internal/netease` 使用，不可强删）。
3. **`cloudy-dev` 自动化通道**：建议将 `automation_server.go` 的监听 socket 改为 `%TEMP%\cloudy-lite-automation.sock`（或在需要调试时通过环境变量指定），避免与同机运行的原版 Cloudy 冲突。
4. **规范先行防回退**：虽然“阶段六”列在收尾做全面同步，但 `AGENTS.md` 与 `docs/ui.md` 中的动效/玻璃强制条款应在**阶段二启动前**就先解除或替换，避免开发与测试过程中规范与代码互相打架。

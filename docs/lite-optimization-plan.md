# Cloudy Lite 第二阶段精简与性能调优计划

> **目标画像**：低配 Windows 机器（老旧核显 Intel HD 4000–UHD 620、4–8 GB 内存、机械盘/入门 SSD）
> **前置基础**：第一阶段（[lite-overhaul-plan.md](lite-overhaul-plan.md)）已完成零 shader、零模糊、零重动效与播放近 0 fps 改造。本阶段聚焦 **I/O 消抖、后台零空转、内存收紧、死代码/依赖瘦身与边缘重型模块裁剪**。

---

## 1. 范围约定与保留项

### 1.1 明确保留（不裁剪）
- **支持墙 / 赞助页 / 反馈**：保留 `ui_support*.go`、`support.go`、`support_avatars.go`、`feedback.go`（后续可按需顺手评估其中的 `image.Decode`，不删减功能）。
- **DSD / 变速变调 / 自动音效**：保留 `player/dsd.go`、`player/stretch.go`、`player/effects.go`、`ui_effects.go`、`auto_effects.go` 及对应音效设置。

### 1.2 本阶段核心目标

| 维度 | 当前现状 | 优化目标 |
| :--- | :--- | :--- |
| **封面磁盘缓存 I/O** | 每次命中 `artDisk.read` 同步 `os.Chtimes` 写盘；冷启动立即 `go d.prune()` 全量扫描 256 个目录 | 命中读盘 **零同步写盘**（mtime 节流 >= 12–24h）；启动后延迟 20–30s 或首次写盘再触发 `prune` |
| **后台空转唤醒** | `followProgress`（1s）、`desk_watch`（500ms）、`watchQuiet`（30s）在暂停/隐藏态仍持续唤醒主线程 | 暂停/关闭功能时 **零 ticker 唤醒**；桌面歌词自动隐藏后降频或事件驱动恢复；托盘回收一次后进入静默态 |
| **CPU 峰值与内存上限** | 本地缩略图用 `CatmullRom` + Q90；切歌主色解码 400px 全图；页面缓存上限偏宽（24 歌单/16 专辑/12 歌手） | 缩略图改 `BiLinear` + Q80；主色提取更轻量；常规页面缓存减半，托盘隐藏时激进释放 |
| **构建与死代码** | `internal/ocr` 全项目零引用；`debug_shots.go` 无 build tag 直接打入正式包（连带 `runtime/pprof`） | 删除 `internal/ocr`；`debug_shots.go` 加 `//go:build debug` 隔离；清理 `ui_discovery.go` 残留阴影 |
| **边缘重型模块与依赖** | 保留了私信+动图贴纸（~3,500 行）、听歌周报/封面墙（~2,700 行）、一起听（~2,100 行）、听歌识曲（~760 行 + 多套冗余音频编解码依赖）、Discord RPC（~370 行） | 彻底移除上述 5 个模块及相关测试/设置/自动化动作，`go mod tidy` 清理 `NeteaseCloudMusic-Audio-Recognize-Reverse` 及间接音频解码子树 |

---

## 2. 分阶段实施路线

按“风险由低到高、收益即时可见、每个阶段独立可回归可回滚”的原则分为 **4 个阶段（建议按阶段分 PR / 分支落地）**。

---

### 阶段一：低风险运行时性能调优（零功能删减）

#### 1.1 封面磁盘缓存 I/O 优化（`internal/app/art_disk.go`）
- **`read()` 消除高频 `os.Chtimes`**：
  - 修改 `artDisk.read`（约 L85–L103）：先 `os.Stat`（或由打开句柄 `Stat`）检查 `ModTime()`，仅当 `now.Sub(info.ModTime()) >= 12*time.Hour` 时才调用 `os.Chtimes(p, now, now)`，避免滚动歌单时密集触发 NTFS 元数据写入。
- **延后启动期 `prune()`**：
  - 修改 `newArtDisk`（约 L64–L68）：移除构造时立即 `go d.prune()`，改为通过 `time.AfterFunc(25*time.Second, ...)` 在启动平稳后执行首次体积测量与裁剪（或在首次 `write` 时触发）。

#### 1.2 收敛后台常驻 Ticker（降后台唤醒与功耗）
- **任务栏进度条**（`internal/app/taskbar_progress.go` L50–L60）：
  - 移除永久空转的 `for range time.Tick(time.Second)`。
  - 改为受控 `time.Ticker`（带 `stop` 通道），仅在 `a.settings.TaskbarProgress && a.pl.Playing()` 时运行；暂停、停止播放或关闭设置开关时立即停止 ticker，并确保 `syncProgress()` 同步一次最终状态。
- **桌面歌词守护**（`internal/app/desk_watch.go` L57–L120）：
  - 当桌面歌词因停止播放进入自动隐藏态（`a.desk.idle == true`）且未显示时，将轮询间隔从 `500ms` 降至 `2s`（或暂停轮询并在播放状态恢复时重新唤醒），减少无意义的 Win32 置顶检查。
- **空闲内存回收**（`internal/app/mem_release.go` L106–L124）：
  - `watchQuiet` 改用可管理的 `time.Ticker` 替代 `time.Tick`。
  - 增加静默标记：当窗口隐藏到托盘且已完成一次 `releaseHidden` 回收后，跳过后续 `quietCheck` 直到窗口再次显示或发生切歌，避免托盘静置期间每 30 秒唤醒主线程。

#### 1.3 图片解码与缩略图轻量优化（`internal/app/artwork.go`）
- **本地封面缩略图**（L261–L286）：
  - 将 `xdraw.CatmullRom.Scale` 替换为 `xdraw.BiLinear.Scale`，JPEG 编码质量从 `90` 调整为 `80`，显著降低本地大封面首次生成缩略图的 CPU 耗时与内存分配。
- **主色提取优化**（L247–L255、L435–L465）：
  - `dominantColor` 仅需 `24x24` 采样。对于网络封面，评估在 `backdrop == true` 路径优先复用已有低分辨率缩略图（如列表/底栏已缓存的 96px/120px 封面）提取 `tint`，仅在未命中时回退解码当前封面字节，减少切歌瞬间的 400×400 CPU 全图解码峰值。

#### 1.4 收紧页面缓存上限与托盘释放（`internal/app/cache_trim.go`、`mem_release.go`）
- 下调 `cache_trim.go`（L14–L23）默认上限：
  - `maxCachedPlaylists`: `24` → `10`
  - `maxCachedAlbums`: `16` → `8`
  - `maxCachedArtists`: `12` → `6`
  - `maxCachedPodcasts`: `12` → `6`
  - `maxCachedUsers`: `8` → `4`
  - `maxCachedSearches`: `8` → `4`
- 增强 `releaseHidden(tray bool)`：
  - 当 `tray == true` 时，执行激进裁剪（除当前页、正在加载项与“我喜欢的音乐”外尽量释放），同时调用 `a.art.sweepGone()` 清理弱引用表，并清理发现页非当前分类的 `filteredPlaylists` 缓存。

#### 1.5 零星视觉残留修正
- `internal/app/ui_discovery.go`（L51）：移除分类药丸的 `painter.Shadow(...)`，统一改为 Lite 规范的纯色填充 + 1px `hairline` 边框。

---

### 阶段二：死代码清理与构建隔离（零功能影响）

#### 2.1 移除零引用的 `internal/ocr`
- **删除目录**：`internal/ocr/`（含 `ocr.go`、`ocr_windows.go`、`ocr_darwin.go`、`ocr_other.go`、`winrt_windows.go`、测试与 `testdata/gen.go`）。
- **核验**：确认全仓库无任何引用残留。

#### 2.2 `debug_shots.go` 增加构建标签隔离
- 给 `internal/app/debug_shots.go` 顶部增加 `//go:build debug`，使其连同 `runtime/pprof` 不再编入正式发布二进制。
- 新增极简 `internal/app/debug_shots_stub.go`（`//go:build !debug`），提供调用方所需的空操作 stub（如有）。

---

### 阶段三：边缘重型功能裁剪（按模块逐个落地，每个模块独立提交）

> **通用清理清单（每个模块裁剪时必须同步检查）**：
> 1. `app.go` 结构体字段、初始化与生命周期回调；
> 2. `settings.go` / `ui_settings.go` / `ui_settings_pages.go` 移除死开关与设置分组；
> 3. `ui_pages.go` / `ui_main.go` / `side_custom.go` / `home_custom.go` 移除页面路由与导航入口；
> 4. `automation.go` / `automation_actions.go` 同步移除对应页面与命令（保证 `TestAutomationActionsListed` 通过）；
> 5. `AGENTS.md` 中的“Intentionally removed from Cloudy Lite”列表同步更新。

#### 3.1 移除 Discord Rich Presence（~370 行，最独立、最容易先切）
- **删除文件**：
  - `internal/discord/`（整目录）
  - `internal/app/presence.go`、`internal/app/presence_test.go`
- **解耦点**：`app.go`（`discord` 字段与初始化）、切歌/播放状态同步钩子、`settings.go` / `ui_settings.go`（Discord 开关）。

#### 3.2 移除听歌识曲 + 清理重型音频依赖（~760 行 + `go.mod` 瘦身）
- **删除文件**：
  - `internal/recognition/`（整目录：`capture_windows.go`、`capture_other.go`、`listen.go`、`match.go` 及测试）
  - `internal/app/ui_recognition.go`、`internal/app/ui_recognition_test.go`、`internal/app/recognition_history.go`
- **解耦点**：`app.go`（`recognized` 状态）、顶部栏/侧栏识曲入口、`automation.go`、`ui_pages.go`。
- **依赖清理**：执行 `go mod tidy`，核验 `go.mod` 中移除：
  - `github.com/XiaoMengXinX/NeteaseCloudMusic-Audio-Recognize-Reverse`
  - 及其间接拉入的 `go-audio/*`、`jfreymuth/oggvorbis`、`jfreymuth/vorbis`、`kazzmir/opus-go`、`pion/opus`（以实际 `go mod tidy` 结果为准）。

#### 3.3 移除一起听 Listen Together（~2,100+ 行，简化播放主链路）
- **删除文件**：
  - `internal/together/`（整目录：`session.go`、`session_test.go`）
  - `internal/netease/listen_together.go`、`listen_together_test.go`、`listen_together_live_test.go`
  - `internal/player/together.go`、`internal/player/together_test.go`
  - `internal/app/together.go`、`internal/app/together_test.go`、`internal/app/ui_together.go`
- **解耦点**：
  - `app.go`（`together` 字段、`a.pl.Crossfade = a.togetherCrossfade` 简化为直接读取设置、`a.pl.Listened` 中的 `together.natural`）；
  - 播放控制（切歌、seek、队列变更中的房间同步分支）；
  - Now Playing / 播放栏 / 菜单中的一起听入口。

#### 3.4 移除听歌周报 / 听歌报告 / 封面墙（~2,700+ 行）
- **删除文件**：
  - `internal/app/ui_week.go`、`internal/app/listen_log.go`、`internal/app/listen_report.go`
  - `internal/app/ui_wall.go`、`internal/app/ui_wall_find.go`
  - `internal/app/wall_test.go`、`internal/app/wall_find_test.go`、`internal/app/wall_time_test.go`
  - （注意：**保留** `internal/app/ui_support_wall.go`，它属于支持墙模块）
- **解耦点**：
  - `app.go`（`wallState`、`keepListened` 等听歌明细日志写入）；
  - `ui_nowplaying.go`（移除 `paneWall` 标签页及相关切换逻辑）；
  - `perf_test.go`（L172 移除 `paneWall` 枚举）；
  - 侧栏/我的/历史页面的周报入口与 `ui_pages.go`。

#### 3.5 移除私信 + 动图贴纸系统（~3,500+ 行，代码与内存收益最大）
- **删除文件**：
  - `internal/netease/private_messages*.go`、`private_message_content*.go`、`private_message_media*.go`、`private_message_read*.go`、`private_stickers*.go`、`private_small_emoji.go`
  - `internal/app/private_*.go`（含 `private_inbox*`、`private_messages*`、`private_message_*`、`private_sticker_*`、`private_avatar*`、`private_classic_emoji*`、`private_emoji*`、`private_history_delete*`、`private_minimal_closure*`、`private_server_unread*` 等全部源与测试文件）
  - `internal/app/ui_private_*.go`
  - `docs/private-messages.md`
- **解耦点**：
  - `internal/app/artwork.go`：移除 `artwork.sticker` 字段、`getSticker`、`stickerInputLimit`、`isWebPSticker` 等动图贴纸分支，恢复纯净的单帧封面解码路径；
  - `app.go` / `ui_main.go` / `ui_account.go`：移除私信未读轮询、红点计数、私信面板与右键“分享到私信”；
  - `ui_pages.go` / `automation_actions.go`：清理私信路由与动作。

---

### 阶段四：护栏加固与全面验证

#### 4.1 补充性能与静态护栏（`internal/app/perf_test.go`）
- 在静态检查中新增约束：
  - 禁止在生产代码中使用裸 `time.Tick(`（强制使用可停止的 `time.NewTicker`，杜绝后台空转与泄漏）。
- 新增单元测试验证：
  - `artDisk.read` 在短时间内重复命中时不修改文件 `ModTime`；
  - `taskbar_progress` 在暂停/关闭开关后不持续触发回调；
  - 托盘隐藏 `releaseHidden(true)` 后页面缓存严格收敛到下限。

#### 4.2 回归测试与构建核验
每个阶段完成后均执行：
1. `go vet ./internal/...`
2. 针对性单测：`go test ./internal/app -run 'TestLite|TestNowPlaying|TestAutomationActionsListed|...' -count=5`
3. 全量测试分片：`go run ./scripts/testshard`
4. 阶段三全部完成后执行：`go mod tidy` 并对比以下量化指标：
   - **二进制体积**：`go build` 产出 `.exe` 大小（前后对比）
   - **冷启动耗时 & 内存**：启动首屏时间、播放中 Working Set、隐藏托盘 10 秒后 Working Set
   - **后台空闲 CPU**：暂停播放并隐藏到托盘 1 分钟的 CPU 时间增量（目标趋近 0%）
   - **视觉核验**：Light 主题、Dark 主题、Now Playing（`onDark`）下确认页面导航、设置面板、发现页药丸与切歌体验无回归。

---

## 3. 风险点与注意事项

1. **`listen_log.go` 与最近播放/听歌打卡的边界**：裁剪 `listen_log.go` / `listen_report.go` 时，需先确认 `a.remember`（本地最近播放 `recent`）与 `a.listened`（网易云听歌打卡 `scrobble`）不依赖 `listen_log.go`，确保“最近播放”与“云端听歌打卡”功能完好。
2. **Now Playing 面板状态持久化**：移除 `paneWall` 后，若用户旧配置里持久化了 `npPane == paneWall`，加载时需安全回退到 `paneLyrics`。
3. **测试文件联动**：`helpers_test.go`、`ui_settings_test.go`、`automation_test.go` 等公共测试可能引用被删模块的字段或页面，需按模块随删随修，保持每步 `go test` 全绿。

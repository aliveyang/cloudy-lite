# AGENTS.md

Cloudy Lite is a stripped-down, ultra-lightweight fork of Cloudy (`nya-owo/cloudy` / `egoist/mygo-cloudmusic`), built with Go and MyGo for **Windows low-end machines** (legacy iGPUs such as Intel HD 4000–UHD 620, 4–8 GB RAM). Every design and code change serves one priority: minimal GPU/CPU/memory footprint and instant, stutter-free responsiveness.

## Shell on Windows (Hard Rule)

This repository is worked on from Windows. Every shell command must run in **PowerShell** (`pwsh` / `powershell`), and every `exec_command` call must explicitly set its shell to PowerShell, including simple file reads. Before sending a command, check that the tool call's `shell` field is `powershell`; never pass `bash`, `sh`, Git Bash, WSL, or another POSIX shell. The login shell is not a reliable substitute, and bash sessions started here can hang without returning output. If a command returns no output or hangs, stop it and re-run the same command under PowerShell rather than switching shells. Use PowerShell cmdlets and syntax for paths, environment variables, loops, and file operations; do not pass PowerShell-produced paths to another shell for deletion or moving.

## Lite Guardrails (Hard Rules)

Never violate these rules or re-introduce upstream visual bloat:

1. **Zero custom GPU shaders**: Do not add `shader.MustCompile` anywhere in the repository.
2. **Zero real-time blur or translucency**: Do not use `BackdropBlur`, `.Blur(`, `glass.Paint`, or system window translucency (`VibrancySidebar` / `VibrancyGlassClear`). The window stays `VibrancyNone`.
3. **Zero heavy motion**: No springs, shared-element flights, grow/scale transitions, rotating covers, liquid lenses, or theme reveal animations. Views, dialogs, menus, Now Playing, and theme switches are **instant**. Only lightweight color hover/press feedback and lyric line jumping are allowed.
   In MyGo, `ui.Animation{}` is a 500 ms spring: use `Jump` for "instant", never the zero `Animation`.
4. **Near-0 fps playback**: Do not run continuous `AnimationFrame()` loops or high-frequency tickers during normal playback. The progress bar redraws only when advancing by at least 1 physical pixel; lyrics redraw only on line changes.
5. **Low-memory image & cache discipline**: Do not double-decode covers (CPU + GPU) for list items. Lists use GPU `ui.DecodeBitmap` only; dominant-color extraction runs only on demand for the currently playing cover at tiny resolution. Cap network cover requests at `400px` and keep cover/page memory caches lean (`artLimit = 16 MB`, `hiddenArtLimit = 4 MB`).
6. **Independent Lite identity**: Keep `mygo.json` and user data isolated as `Cloudy Lite` / `cloudy-lite`. Never point auto-updates or data migration at upstream `nya-owo/cloudy`.

## Code Map

- `main.go` starts `internal/app`. The UI is MyGo, an immediate-mode GPU framework: every frame is built from the app's state.
- `internal/netease`: NetEase Cloud Music API (eapi encryption, login, playlists, song URLs, cloud drive).
- `internal/lyrics`: parsing LRC / word-timed lyrics and merging translations (rendered line-by-line in Lite).
- `internal/local`: reading local audio file tags.
- `internal/download`: downloading songs with tags, cover, and lyrics.
- `internal/player`: playback, queue, streaming, disk cache, fades, loudness, and system media controls.
- `internal/app`: everything else in one package around the `app` struct (`app.go`). Files are named by responsibility; `ui_*.go` build views:
  - Pages: `ui_pages.go` routes; `ui_discovery.go`, `ui_daily.go`, `ui_style_daily.go`, `ui_playlist.go`, `ui_album.go`, `ui_artist.go`, `ui_user.go`, `ui_mine.go`, `ui_search.go`, `ui_podcast.go`, `ui_radio.go`, `ui_recent.go`, `ui_cloud.go`, `ui_downloads.go`.
  - Player & lyrics: `ui_player.go` (docked solid player bar), `ui_nowplaying.go` (2-color gradient backdrop + line-highlighted lyrics), `fullscreen.go`, `ui_float.go` / `desk_*.go` (lightweight desktop lyrics window).
  - Downloads & cloud uploads: `downloads.go`, `downloads_more.go`, `cloud_upload.go`, backed by `jobQueue` (`jobqueue.go`) and `ui_job_queue.go`.
  - Settings & state: `settings.go`, `ui_settings.go`, `session.go`, `history.go`. Write persisted files with `writeFileAtomic`.
  - Memory & cache: `artwork.go`, `art_disk.go`, `cache_trim.go`, `mem_release.go`.
  - Windows integration: `tray.go`, `thumbbar.go`, `taskbar_progress.go`, `keys.go`, `ui_shortcuts.go`, `menu.go`.
  - Account: `login.go`, `ui_account.go` (`signedIn` resets personal state; `accountGen` drops stale replies).

**Intentionally removed from Cloudy Lite** (do not re-add): liquid/frosted glass shaders (`ui_barglass`, `glass_preview`), dynamic Now Playing backdrops (`backdrop*`), stage lyrics & glow (`ui_stage*`, `ui_light`), theme reveal & burn shaders (`theme_reveal`, `page_gallery_burn`, `page_image`/`page_gallery`), Mini window (`ui_mini`), playlist drag-sort (`ui_song_drag`, `ui_order_mode`), audio analysis & FFT (`ui_analysis`, `player/analysis`), local AI captions & automix/stems (`internal/speech`, `internal/automix`, `internal/onnx`), macOS notch (`notch*`), power-saver toggle (`power_saver`), private messages & animated stickers (`private_*`, `ui_private_*`), Discord RPC (`internal/discord`, `presence*`), song recognition (`internal/recognition`, `ui_recognition*`), listen together (`internal/together`, `*together*`), weekly listening report and cover wall (`ui_week`, `listen_log`, `listen_report`, `listen_netease`, `ui_wall*`), OCR (`internal/ocr`), and upstream auto-updater (`updates*`, `channel`, `whats_new`).

### Threads

The app's state is read and mutated on the main thread only, so it has no locks. Blocking work (network, disk, decoding) runs in a goroutine and posts results back via `a.post(func() { ... })`, which executes on the main thread and redraws. Bump a generation counter (`accountGen`, `jobQueue.gen`, etc.) when starting work that a later action can make stale, and discard mismatched results.

### The Framework

MyGo is pinned to `github.com/nya-owo/mygo` via the `replace` directive in `go.mod` (Windows taskbar thumbnail, tray, and Windows 10 frame live there). Take single upstream fixes by cherry-pick only; never merge upstream wholesale.

## How Changes Land

- Keep changes small, focused, and easy to revert (one logical change per branch/PR).
- Before merging or finishing a task:
  - Run `go vet ./internal/...`.
  - Run affected tests (`go test ./internal/app -run '...'`) and frame-budget/guardrail tests in `perf_test.go`.
  - For UI changes, verify visually in **both Light and Dark themes** and over **Now Playing (`onDark`)**, checking surface contrast (solid fill + 1px hairline border) and confirming zero unintended redraws.

## The Interface

Read [docs/ui.md](docs/ui.md) before changing any view. In short:

- Build from the shared helpers (`a.pal` / `paneInk`, `a.pane` / `a.dialogPane`, `iconButton`, `pillButton`, `primaryButton`, `segmentedControl`, `menuAction`, `a.say`), not raw colors or ad-hoc styles.
- All floating surfaces are **solid with a 1px `hairline` border** (no blur, no heavy drop shadow). The player bar is **docked at the bottom**.
- Corners stick to `8 / 14 / 20 / 26` (`TestCornersKeepToFour`) plus `999` for circles/capsules.
- All transitions are **instant**. No animations, no shaders, no blur.

## Settings Rows

Settings follow one clean, flat layout:

- **One row = name + one control**, `48px` high (`plainRow`). No grey subtitle under the name and no group footnotes; put explanations in `desc` (shown as tooltip on hover and indexed by settings search). Only `warn` renders beneath the name. Status text (`stateRow`, e.g. cache size) sits at the row's trailing end.
- **Four controls only**:
  - switch: `k.toggle`;
  - segmented control: `k.pick` / `k.pickTips` / `k.pickIcons` (2–3 short choices, <=4 chars each);
  - value + `⌄` menu: `k.choose` / `k.menu` (no capsule around it; `selectOpensUp` flips the chevron when opening upward);
  - action: `k.button` (accent text, no capsule), `danger` (grey, red on hover), `k.confirm` (asks again before destructive action), `k.addRow` (`+` in accent).
- Secondary controls use a conditional sub-row (`k.sub`).
- Sliders (`settingSlider`) and accent swatches (`accentSwatch`) remain where menus cannot represent the value.
- Paths display their last two segments (`shortPath`) with the full path in the tooltip.
- Keep settings strictly to active Lite features; remove dead switches rather than hiding them.

## AI Control (`cloudy-dev` MCP)

Cloudy Lite retains the local automation channel (`internal/app/automation.go`, `automation_actions.go`, `automation_server.go`) for inspection and verification, using an isolated socket (`%TEMP%\cloudy-lite-automation.sock`) so it does not collide with upstream Cloudy.

- Keep `automationActions` and `automationPages` in sync with active Lite pages/commands (`TestAutomationActionsListed`).
- Do not add a UI toggle for automation.

## Tests

Only write tests for behavior that can genuinely break.

**Write tests for:**
- User input and resulting state: clicks, keys, scrolling, seeking, playback controls, queue operations, liking, navigation.
- Pure logic: lyric parsing, time/count formatting, player queue, seeking, fading, disk cache, stream/image decoding.
- Regressions you just fixed (explain the bug in a one-sentence comment).
- **Lite performance & guardrail budgets** in `perf_test.go`: idle and playback views must stay near 0 fps, transitions must leave no pending animation frames, and static checks must block re-introducing shaders or blurs.

**Do not write tests that:**
- Assert static label lists or settings row order.
- Test MyGo framework internals.
- Depend on wall-clock phase.

**How:**
- Use `ui.NewTester` and `newTestApp` (`internal/app/helpers_test.go`).
- Stub network/clipboard via package variables (`likeSong`, `copyText`, etc.) and restore with `defer`.
- Run `go vet ./internal/...` and targeted `go test ./internal/app -run '...'` (with `-count=5` for new UI tests). Run the full app suite with `go run ./scripts/testshard`. Fix or delete flaky tests; never retry them.

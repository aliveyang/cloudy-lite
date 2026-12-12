---
name: cloudy-lite-perf
description: Enforce Cloudy Lite's ultra-lightweight performance guardrails for low-end Windows machines (legacy iGPUs, 4-8 GB RAM). Use when modifying UI views, playback, lyrics, image caching, settings, or reviewing any PR/change in Cloudy Lite.
---

# Cloudy Lite Performance Guardrails

Cloudy Lite targets legacy iGPUs (Intel HD 4000–UHD 620) and 4–8 GB RAM Windows machines. Every change must preserve **zero custom shaders, zero real-time blur, instant UI transitions, near-0 fps playback, and low memory usage**.

## Forbidden Patterns (Hard Reject)

Never introduce or re-introduce any of the following:

1. **Custom GPU shaders**: `shader.MustCompile`, custom fragment shaders, glass refraction, theme reveal, glare, burn, or sweep shaders.
2. **Real-time blur & translucency**: `BackdropBlur`, `.Blur(`, `glass.Paint`, `VibrancySidebar`, `VibrancyGlassClear`, heavy pane shadows (`Shadow(0, 18, 44, -12)`).
3. **Heavy motion & continuous loops**:
   - Springs, element flights, `pressPose` scale bounce, `growPane` size/blur transitions, `loadedIn`/`cardIn` staggered fades, rotating covers, liquid lenses, or progress-bar smoke trails.
   - Continuous `AnimationFrame()` or `AnimationFrameRate(...)` loops during idle or normal music playback.
4. **CPU+GPU double image decoding**: Calling `image.Decode` alongside `ui.DecodeBitmap` for list/grid items.
5. **Upstream bloat & coupling**: Re-adding removed modules (`internal/speech`, `internal/automix`, `internal/onnx`, `ui_analysis`, `ui_mini`, `ui_stage*`, `backdrop*`, `ui_barglass`, `ui_song_drag`, `notch*`, `power_saver`, `updates*`) or pointing updates/data migration at `nya-owo/cloudy`.

## Required Lite Patterns

- **Surfaces**: Use `a.pane` / `a.dialogPane` with solid `a.pal` / `paneInk` fills and a **1px `hairline` border**. Keep the player bar docked flat at the bottom.
- **Transitions**: All page switches, menus, dialogs, settings, Now Playing, and Light/Dark theme toggles are **instant (0 ms)**. Only pure-color hover/press veils and lyric active-line jumps are allowed.
- **Instant means `Jump`**: In MyGo, the zero value `ui.Animation{}` is a 500 ms spring, not an instant transition. Use `Jump` (or a 1 ns duration only where no jump key exists); never use `ui.Animation{}` to mean "no animation".
- **Playback & Lyrics**:
  - Progress bar wakes only when advancing by `>= 1` physical pixel.
  - Now Playing background is a direct **2-color linear gradient** from the current cover's dominant color (no offscreen canvas, no blur).
  - Lyrics (both Now Playing and desktop lyrics) highlight **line-by-line** only, redrawing only when the active line changes.
- **Images & Memory**:
  - Lists decode via `ui.DecodeBitmap` only.
  - Dominant color is extracted on demand only for the currently playing cover at tiny resolution (e.g. `<= 64x64`), then CPU pixels are released immediately.
  - Cap network cover sizes at `400px`; keep `artLimit <= 16 MB`, `hiddenArtLimit <= 4 MB`, and lean page caches in `cache_trim.go`.

## Review & Verification Checklist

Before finishing any code change in Cloudy Lite:

1. **Static red-line check**: Confirm zero occurrences of `shader.MustCompile`, `BackdropBlur`, `.Blur(`, `glass.Paint`, `VibrancySidebar`, `VibrancyGlassClear`, and no new continuous `AnimationFrame()` loops.
2. **Build & Vet**: Run `go vet ./internal/...`.
3. **Tests & Frame Budgets**: Run affected tests (`go test ./internal/app -run '...'`) and `perf_test.go` to confirm near-0 fps idle/playback and zero pending frames after transitions.
4. **Visual check**: Inspect Light theme, Dark theme, and Now Playing (`onDark`) to ensure solid surface separation and 1px hairline readability without blur or drop shadows.

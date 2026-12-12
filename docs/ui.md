# Cloudy Lite Interface Guide

Visual and interaction rules for **Cloudy Lite**. Every rule is designed for **zero custom shaders, zero real-time blur, instant response, and clear flat hierarchy** on legacy iGPUs (HD 4000–UHD 620) and 4–8 GB RAM Windows machines.

## Hard Red Lines

- **Zero shaders**: Never introduce `shader.MustCompile` anywhere in the UI.
- **Zero blur & translucency**: Never use `BackdropBlur`, `.Blur(`, `glass.Paint`, or OS translucency (`VibrancySidebar` / `VibrancyGlassClear`). Always run with `VibrancyNone`.
- **Zero heavy motion**: No springs, element flights, grow/scale transitions, rotating covers, liquid lenses, or theme reveal shaders.
- **Near-0 fps idle & playback**: Never schedule continuous `AnimationFrame()` loops for visual decoration, lyric sweeps, or background animation.

## Before You Start

- **Rule**: Build from the shared helpers (`a.pal`, `paneInk`, `a.pane`, `a.dialogPane`, `iconButton`, `pillButton`, `primaryButton`, `segmentedControl`, `menuAction`, `a.say`), never raw colors or one-off surfaces.
- **Rule**: Check every UI change in both **Light** and **Dark** themes, and over **`onDark`** surfaces (Now Playing, desktop lyrics). Without blur or heavy shadows, contrast and 1px borders carry the entire visual hierarchy.

## Color

- **Rule**: Take page colors from `a.pal` (`paletteFor`, `ui_kit.go`): `bg`, `sidebar`, `text`, `muted`, `faint`, `hairline`, `hover`, `press`, `accent`, `onAccent`, `cardShade`. On floating panes and dark overlays, take ink from `paneInk` (`a.inkOn(onDark)`: `text`, `muted`, `faint`, `hover`, `press`, `line`).
- **Rule**: Destructive actions use `dangerColor` (`#e5484d`), regardless of accent.
- **Rule**: Accent comes from the listener's choice (`chosenAccent`) or the current cover (`AccentCover`); do not hardcode fixed accent colors elsewhere.
- `onDark` marks surfaces that stay dark in both themes (Now Playing, desktop lyrics). Every control and menu drawn over them uses `onDark` and white ink.
- **Practice**: Use `text` for primary content, `muted` for secondary metadata, and `faint` for placeholders/subtle icons. Hover and press states use palette veils (`hover`, `press`), not arbitrary color shifts.

## Surfaces & Elevation (Pure Solid Flat)

- **Rule**: All floating surfaces (menus, popovers, dialogs, toasts, settings) must go through `a.pane` (menus, popovers, toasts; radius 20) or `a.dialogPane` (dialogs and settings; radius 26) in `ui_pane.go`.
- **Rule**: Floating surfaces are **pure solid** with clear luminance separation from the underlying `bg` and a **1px `hairline` border**. Do not add `BackdropBlur`, glass materials, or heavy drop shadows (`Shadow(0, 18, 44, -12)`).
- **Rule**: Settings cards take `a.cardColors()` (solid fill + subtle border/shade, no glass).
- **Rule**: The player bar is **docked flat along the bottom** of the window (solid surface + 1px top `hairline`), not a floating glass capsule.
- **Rule**: The Now Playing background is a **2-color linear gradient** derived from the current cover's dominant color, drawn directly with no blur and no offscreen backdrop canvas.

## Corners

- **Rule** (`TestCornersKeepToFour`): `8` for small controls, `14` for cards, rows, and covers, `20` for menus/popovers/page cards, `26` for dialogs and settings. Special shapes are not corners: `999` (circles, capsules) and `3, 4, 13, 17, 36` for existing badges and half-height capsules. Do not add new radii.

## Type

- **Practice**: Reuse existing text helpers and sizes:
  - Page title: `a.heading` (30, 700) or cover header (30, 800, letter spacing `-0.6`).
  - Section title: `a.section` (19, 700, `-0.3`) or `a.sectionLarge` (24).
  - Dialog header: `dialogHeader` (20, 700, with `12.5` subtitle).
  - Settings group header: `12.5`, 600, `muted`.
- **Practice**: Body text `13–14`, secondary `12–12.5`, small print `11–11.5`, badges `10.5`. Stick to existing sizes (`10.5, 11, 11.5, 12, 12.5, 13, 13.5, 14, 15, 16`) and weights (`400` body, `600` labels/selected, `700` titles, `800` hero titles).
- Interface copy is Simplified Chinese. Actions that open a follow-up dialog end with `…` (e.g. `更改位置…`).

## Space & Size

- **Practice**: Page horizontal padding is `pagePad` (`40`). Common gaps are `4, 6, 8, 10, 12, 14` (`2` for tight stacked text, `28` between groups). Control horizontal padding is `10–18`.
- **Rule** (settings): Every settings row is `48` high.
- **Practice**: Song rows are `54` high (radius `14`). Capsule buttons are `32` (dialogs) or `36` (pages) high.
- **Practice**: Icon button hit area is icon size + `16` (`roundButton`). Icons are `16` in most places, `14` in capsules, `18–20` for primary player controls.

## Controls

Reuse one helper per role:

- Standalone icon: `iconButton` / `roundButton` (pure-color circular hover/press veil, no scale bounce).
- Play/pause: `playButton` (instant icon swap, no spring).
- Page capsule button: `pillButton` / `wordPill`; counters (`收藏`, `评论`, `分享`): `socialPill` (instant count update).
- Comments drawer: `drawComments` (instant open/close over pages and Now Playing).
- Dialog footer buttons: `dialogFooter` with `primaryButton` (accent), `dangerButton` (red), or plain `ui.Button`.
- Short choice (2–3 items, <=4 chars, no membership tag): `a.segmented` / `segmentedControl` / `segmentedIcons` (`30` tall track, `3` inset, `999` radius, instant capsule snap, no liquid lens).
- Longer choice / action value in settings: `k.choose` / `k.menu` / `a.valueSelect` (`⌄` flips up when `selectOpensUp`).
- Menus: `menuAction` via `a.menuBelow` / `a.openMenu`; song context menu via `songMenuLabeled`. **Rule** (`TestMenusHaveIconsOrNone`): either every row in a menu has an icon or none does; destructive actions sit last in their own group (`danger`).
- Status feedback: `a.say(what, msg)` (solid bordered toast, replaces previous toast of the same key).
- Control explanations go in tooltips, never grey subtitles under rows.
- Paginated lists end in `a.pageFoot`; empty/error states use `a.empty` / `a.centered`.

## Feedback & Motion (Instant by Default)

- **Rule**: All view transitions are **instant** (0 ms): page navigation, opening/closing menus, popovers, dialogs, settings, Now Playing, and switching Light/Dark themes.
- **Rule**: An instant transition uses `Jump`, not `ui.Animation{}`: MyGo's zero `Animation` is a 500 ms spring.
- **Rule**: Only lightweight, non-layout visual feedback is allowed:
  - Instant or ultra-short pure-color hover/press veil (`a.pal.hover` / `a.pal.press`).
  - Lyric active-line highlight jump.
- **Rule**: **No** springs, **no** `pressPose` scale bounce, **no** `growFrom`/`growPane` size or blur animation, **no** `loadedIn`/`cardIn` staggered fades, **no** cover flights, **no** rotating album disc, and **no** continuous progress-bar trail effects.

## Lyrics & Desktop Lyrics

- **Rule**: Now Playing lyrics render **line-by-line only**: active line in bold high-contrast white, inactive lines in `muted` white. Redraw occurs only when the active line changes (0 fps between lines). No word-by-word sweep shader, no per-line depth blur, no glow layers, no perspective arc, and no stage styles.
- **Rule**: Desktop lyrics (`ui_float.go` / `desk_*.go`) render as a lightweight line-based overlay with no sweep shader and no high-frequency animation loop.

## Checking It

- Verify Light theme, Dark theme, narrow (~1100 px) and wide windows, Now Playing (`onDark`), and desktop lyrics.
- Check surface separation: menus, dialogs, and the docked player bar must read clearly against the page via solid luminance contrast + 1px `hairline` border.
- Verify performance: run `perf_test.go` and inspect runtime GPU/CPU usage to ensure idle and playback states stay near **0 fps** with zero pending animation frames.

# no-mouse

Keyboard-driven pointer targeting overlay using GTK + GJS.

## Requirements
- Linux desktop with GTK3 and GJS installed.
- A compositor/window manager that allows a floating always-on-top window.
- For pointer movement:
  - X11: works via GDK pointer warp.
  - Wayland: requires compositor/tool support (for example `hyprctl` on Hyprland, or `ydotool`).

## Run
```sh
gjs mouseless.gjs
```

If your WM tiles it, set a window rule to force floating for:
- title: `Grid Overlay`
- app id: `org.gtk.GridOverlay`

## Hyprland setup
Add these rules to `~/.config/hypr/hyprland.conf` so the overlay always appears above tiled apps:

```ini
windowrulev2 = float,title:^(Grid Overlay)$
windowrulev2 = pin,title:^(Grid Overlay)$
windowrulev2 = noborder,title:^(Grid Overlay)$
windowrulev2 = noanim,title:^(Grid Overlay)$
```

Reload Hyprland config:

```sh
hyprctl reload
```

Quick one-shot test without editing config:

```sh
hyprctl keyword windowrulev2 "float,title:^(Grid Overlay)$"
hyprctl keyword windowrulev2 "pin,title:^(Grid Overlay)$"
```

## Controls
- `a..z` + `a..z` (two letters): selects one cell in a 26x26 grid (`aa`..`zz`) and moves the pointer there.
- `;`: hide overlay, left-click underlying app at current pointer position, then exit.
- `'`: hide overlay, right-click underlying app at current pointer position, then exit.
- `Esc`: close overlay.

## Overlay behavior
- Full-screen floating window with 90% transparency (10% tint).
- Displays a 26x26 two-letter grid across the full screen.
- Drawn on a `Gtk.DrawingArea` using Cairo.

Notes:
- On Wayland, direct pointer warp is usually blocked for security.
- Current fallbacks in `mouseless.gjs` are:
  - `hyprctl dispatch movecursor <x> <y>` (Hyprland)
  - `wlrctl pointer click left|right` (wlroots compositors)
  - `ydotool mousemove --absolute <x> <y>`
  - `ydotool click 0xC0|0xC1` for left/right click

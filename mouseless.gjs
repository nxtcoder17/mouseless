imports.gi.versions.Gtk = "3.0";
imports.gi.versions.Gdk = "3.0";
const { Gdk, GLib, Gtk } = imports.gi;
const Cairo = imports.cairo;

const WINDOW_TINT_ALPHA = 0.025;
const LABEL_ALPHA = 0.98;
const LABEL_FONT_SIZE = 20;
const GRID_DIM = 26;
const FONT_FAMILY = "NxtFont";
const LABEL_BG_ALPHA = 0.78;
const LABEL_BG_PAD_X = 6;
const LABEL_BG_PAD_Y = 4;
const LABEL_BG_RADIUS = 4;
const LABEL_BG_BORDER_ALPHA = 0.4;
const LABEL_BG_BORDER_WIDTH = 1;
const LABEL_TEXT_SHADOW_ALPHA = 0.18;
const STATUS_TIMEOUT_MS = 1100;
const TARGET_MARK_TIMEOUT_MS = 1400;
const PICK_ONCE = ARGV.includes("--pick-once");

let app = new Gtk.Application({ application_id: "me.nxtcoder17.mouseless" });

// this function should be used to create a grid on the screen
function createGrid() {
  app.connect("activate", onActivate);
  app.run([]);
}

function drawRoundedRect(cr, x, y, w, h, r) {
    let radius = Math.min(r, w / 2, h / 2);
    cr.newSubPath();
    cr.arc(x + w - radius, y + radius, radius, -Math.PI / 2, 0);
    cr.arc(x + w - radius, y + h - radius, radius, 0, Math.PI / 2);
    cr.arc(x + radius, y + h - radius, radius, Math.PI / 2, Math.PI);
    cr.arc(x + radius, y + radius, radius, Math.PI, 3 * Math.PI / 2);
    cr.closePath();
}

function onActivate() {
  let win = new Gtk.ApplicationWindow({ application: app });
  let area = null;
  let screen = win.get_screen();
  let visual = screen.get_rgba_visual();
  let monitor = screen.get_primary_monitor();
  let geometry = screen.get_monitor_geometry(monitor);
  let keyBuffer = "";
  let statusText = "";
  let statusUntil = 0;
  let targetMark = null;
  let targetMarkUntil = 0;
  let isDisposed = false;

  function safeQueueDraw() {
      if (isDisposed || area === null) {
          return;
      }

      try {
          area.queue_draw();
      } catch (_err) {
          isDisposed = true;
      }
  }

  function setStatus(text, timeoutMs = STATUS_TIMEOUT_MS) {
      statusText = text;
      statusUntil = Date.now() + timeoutMs;
      GLib.timeout_add(GLib.PRIORITY_DEFAULT, timeoutMs + 10, () => {
          safeQueueDraw();
          return GLib.SOURCE_REMOVE;
      });
  }

  function setTargetMark(x, y, timeoutMs = TARGET_MARK_TIMEOUT_MS) {
      targetMark = { x, y };
      targetMarkUntil = Date.now() + timeoutMs;
      GLib.timeout_add(GLib.PRIORITY_DEFAULT, timeoutMs + 10, () => {
          safeQueueDraw();
          return GLib.SOURCE_REMOVE;
      });
  }

  function commandExists(cmd) {
      return GLib.find_program_in_path(cmd) !== null;
  }

  function runCommandOk(cmd) {
      try {
          let [ok, _stdout, _stderr, status] = GLib.spawn_command_line_sync(cmd);
          return ok && status === 0;
      } catch (_err) {
          return false;
      }
  }

  function movePointer(x, y) {
      let display = Gdk.Display.get_default();
      let displayName = display ? display.get_name() : "";
      let isWayland = displayName.includes("wayland") || GLib.getenv("WAYLAND_DISPLAY") !== null;

      if (!isWayland) {
          try {
              let deviceManager = display.get_device_manager();
              let pointer = deviceManager.get_client_pointer();
              pointer.warp(screen, x, y);
              return true;
          } catch (_err) {
              return false;
          }
      }

      if (GLib.getenv("HYPRLAND_INSTANCE_SIGNATURE") && commandExists("hyprctl")) {
          if (runCommandOk(`hyprctl dispatch movecursor ${x} ${y}`)) {
              runCommandOk(`hyprctl dispatch movecursor ${x + 1} ${y}`);
              runCommandOk(`hyprctl dispatch movecursor ${x} ${y}`);
              return true;
          }
      }

      if (commandExists("ydotool")) {
          if (runCommandOk(`ydotool mousemove --absolute ${x} ${y}`)) {
              runCommandOk(`ydotool mousemove --absolute ${x + 1} ${y}`);
              runCommandOk(`ydotool mousemove --absolute ${x} ${y}`);
              return true;
          }
      }

      return false;
  }

  if (visual && screen.is_composited()) {
      win.set_visual(visual);
  }

  win.set_title("mouseless");
  win.set_decorated(false);
  win.set_app_paintable(true);
  win.set_keep_above(true);
  win.set_skip_taskbar_hint(true);
  win.set_skip_pager_hint(true);
  win.set_type_hint(Gdk.WindowTypeHint.SPLASHSCREEN);
  win.set_accept_focus(true);
  win.set_focus_on_map(true);
  win.stick();
  win.move(geometry.x, geometry.y);
  win.set_default_size(geometry.width, geometry.height);
  win.resize(geometry.width, geometry.height);

  win.connect("realize", () => {
      let gdkWindow = win.get_window();
      if (gdkWindow && gdkWindow.set_override_redirect) {
          gdkWindow.set_override_redirect(true);
      }
  });

  win.connect("key-press-event", (_widget, event) => {
      let [, keyval] = event.get_keyval();
      if (keyval === Gdk.KEY_Escape) {
          win.close();
          return true;
      }

      let codepoint = Gdk.keyval_to_unicode(keyval);
      if (codepoint === 0) {
          return false;
      }

      let ch = String.fromCharCode(codepoint).toLowerCase();
      if (ch < "a" || ch > "z") {
          return false;
      }

      keyBuffer += ch;
      keyBuffer = keyBuffer.slice(-2);

      if (keyBuffer.length === 2) {
          let selectedLabel = keyBuffer;
          let col = keyBuffer.charCodeAt(0) - 97;
          let row = keyBuffer.charCodeAt(1) - 97;
          let cellWidth = geometry.width / GRID_DIM;
          let cellHeight = geometry.height / GRID_DIM;
          let targetX = Math.floor(geometry.x + ((col + 0.5) * cellWidth));
          let targetY = Math.floor(geometry.y + ((row + 0.5) * cellHeight));
          targetX = Math.max(geometry.x, Math.min(geometry.x + geometry.width - 1, targetX));
          targetY = Math.max(geometry.y, Math.min(geometry.y + geometry.height - 1, targetY));
          let moved = movePointer(targetX, targetY);
          setTargetMark(targetX, targetY);
          setStatus(moved ? `selected: ${keyBuffer}` : `selected: ${keyBuffer} (move failed)`);

          if (PICK_ONCE) {
              print(JSON.stringify({
                  x: targetX,
                  y: targetY,
                  label: selectedLabel,
                  moved,
              }));
              app.quit();
              return true;
          }

          keyBuffer = "";
      }

      safeQueueDraw();
      return false;
  });

  area = new Gtk.DrawingArea();
  area.connect("draw", (_widget, cr) => {
      let width = area.get_allocated_width();
      let height = area.get_allocated_height();
      let now = Date.now();

      cr.setOperator(Cairo.Operator.SOURCE);
      cr.setSourceRGBA(0, 0, 0, WINDOW_TINT_ALPHA);
      cr.paint();

      cr.setOperator(Cairo.Operator.OVER);
      cr.selectFontFace(FONT_FAMILY, Cairo.FontSlant.NORMAL, Cairo.FontWeight.BOLD);
      cr.setFontSize(LABEL_FONT_SIZE);

      let cellWidth = width / GRID_DIM;
      let cellHeight = height / GRID_DIM;

      for (let row = 0; row < GRID_DIM; row += 1) {
          for (let col = 0; col < GRID_DIM; col += 1) {
              let label = String.fromCharCode(97 + col) + String.fromCharCode(97 + row);
              let extents = cr.textExtents(label);
              let x = (col * cellWidth) + ((cellWidth - extents.width) / 2) - extents.xBearing;
              let y = (row * cellHeight) + ((cellHeight - extents.height) / 2) - extents.yBearing;

              let bgX = x + extents.xBearing - LABEL_BG_PAD_X;
              let bgY = y + extents.yBearing - LABEL_BG_PAD_Y;
              let bgW = extents.width + (LABEL_BG_PAD_X * 2);
              let bgH = extents.height + (LABEL_BG_PAD_Y * 2);
              drawRoundedRect(cr, bgX, bgY, bgW, bgH, LABEL_BG_RADIUS);
              cr.setSourceRGBA(0.97, 0.98, 0.95, LABEL_BG_ALPHA);
              cr.fillPreserve();
              cr.setLineWidth(LABEL_BG_BORDER_WIDTH);
              cr.setSourceRGBA(0.42, 0.47, 0.42, LABEL_BG_BORDER_ALPHA);
              cr.stroke();

              cr.setSourceRGBA(0, 0, 0, LABEL_TEXT_SHADOW_ALPHA);
              cr.moveTo(x + 1, y + 1);
              cr.showText(label);
              cr.setSourceRGBA(0.08, 0.1, 0.08, LABEL_ALPHA);
              cr.moveTo(x, y);
              cr.showText(label);
          }
      }

      if (targetMark && now < targetMarkUntil) {
          cr.setLineWidth(2);
          cr.setSourceRGBA(1, 0.25, 0.25, 0.95);
          cr.arc(targetMark.x, targetMark.y, 14, 0, 2 * Math.PI);
          cr.stroke();
          cr.moveTo(targetMark.x - 20, targetMark.y);
          cr.lineTo(targetMark.x + 20, targetMark.y);
          cr.moveTo(targetMark.x, targetMark.y - 20);
          cr.lineTo(targetMark.x, targetMark.y + 20);
          cr.stroke();
      }

      if (keyBuffer.length > 0) {
          cr.setFontSize(24);
          cr.setSourceRGBA(0, 0, 0, 0.7);
          cr.rectangle(10, 8, 170, 38);
          cr.fill();
          cr.setSourceRGBA(1, 1, 1, 0.95);
          cr.moveTo(20, 36);
          cr.showText(`typed: ${keyBuffer}`);
      } else if (statusText.length > 0 && now < statusUntil) {
          cr.setFontSize(22);
          cr.setSourceRGBA(0, 0, 0, 0.72);
          cr.rectangle(10, 8, 210, 38);
          cr.fill();
          cr.setSourceRGBA(1, 1, 1, 0.95);
          cr.moveTo(20, 35);
          cr.showText(statusText);
      }

      return false;
  });

  win.add(area);
  win.connect("destroy", () => {
      isDisposed = true;
  });
  win.show_all();
}

createGrid();

#!/bin/bash
# Runs a command on a private, invisible desktop, so that tests with real
# windows and clicks do not disturb the one in use.
# usage: headless.sh <new directory> <command...>
set -eu
here=$(realpath "$(dirname "$0")")
if [ -z "${PRIVATE_DESKTOP:-}" ]; then
  mkdir -p "$1/run"
  chmod 700 "$1/run"
  unset WAYLAND_DISPLAY DISPLAY HYPRLAND_INSTANCE_SIGNATURE SWAYSOCK
  export PRIVATE_DESKTOP=1 XDG_RUNTIME_DIR=$1/run XDG_SESSION_TYPE=wayland
  # What the app remembers must not mix with that of the user.
  export XDG_DATA_HOME=$1/data XDG_CACHE_HOME=$1/cache
  # Nor may its settings, such as dark or light, get in here.
  export GSETTINGS_BACKEND=memory GDK_DEBUG=no-portals XDG_DESKTOP_PORTAL_DIR=$1/run
  # dbus-broker would start the accessibility registry through systemd, which
  # does not know this private bus.
  export ATSPI_DBUS_IMPLEMENTATION=dbus-daemon
  export LC_ALL=C.UTF-8 # the tests read English
  export WLR_BACKENDS=headless WLR_LIBINPUT_NO_DEVICES=1 XDG_CURRENT_DESKTOP=sway
  exec dbus-run-session -- "$0" "$@" 2> >(grep -vE "dbus-daemon|portal|^$" >&2)
fi
shift
export READY=$XDG_RUNTIME_DIR/ready
sway -c "$here/sway.conf" >"$XDG_RUNTIME_DIR/sway.log" 2>&1 &
for _ in $(seq 100); do [ -e "$READY" ] && break; sleep 0.1; done
SWAYSOCK=$(echo "$XDG_RUNTIME_DIR"/sway-ipc.*.sock)
WAYLAND_DISPLAY=$(basename "$(find "$XDG_RUNTIME_DIR" -name 'wayland-?' | head -1)")
export SWAYSOCK WAYLAND_DISPLAY
code=0
gdbus call --session --dest org.a11y.Bus --object-path /org/a11y/bus \
  --method org.freedesktop.DBus.Properties.Set org.a11y.Status IsEnabled "<true>" >/dev/null
dbus-update-activation-environment WAYLAND_DISPLAY XDG_CURRENT_DESKTOP XDG_RUNTIME_DIR
# Without any keyboard, no window has the focus, and apps draw themselves so.
wtype -s 2000000000 -k F13 &
keyboard=$!
"$@" || code=$?
kill $keyboard
swaymsg exit >/dev/null 2>&1 || true
wait
exit $code

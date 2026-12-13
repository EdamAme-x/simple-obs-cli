#!/usr/bin/env bash
# Start a real OBS Studio without a display (Xvfb + software OpenGL) for
# end-to-end tests. Usage: scripts/obs-headless.sh HOME_DIR [PASSWORD] [PORT]
# OBS's own config is written under HOME_DIR, so obs-cli run with
# HOME=HOME_DIR (and XDG_CONFIG_HOME=HOME_DIR/.config) finds the port and
# password the way it does on a desktop.
set -euo pipefail
home=${1:?usage: obs-headless.sh HOME_DIR [PASSWORD] [PORT]}
password=${2:-e2e-secret-pass}
port=${3:-4455}
cfg="$home/.config/obs-studio"
mkdir -p "$cfg/plugin_config/obs-websocket"
cat > "$cfg/plugin_config/obs-websocket/config.json" <<JSON
{"alerts_enabled":false,"auth_required":true,"first_load":false,"server_enabled":true,"server_password":"$password","server_port":$port}
JSON
# FirstRun=false and a LastVersion newer than OBS: no first-run wizard or "what's new"
# dialog, which would block requests that run on the UI thread (StartRecord).
for f in global.ini user.ini; do
  printf '[General]\nFirstRun=false\nLastVersion=553779200\nEnableAutoUpdates=false\n' > "$cfg/$f"
done
cd "$home"
HOME="$home" XDG_CONFIG_HOME="$home/.config" LIBGL_ALWAYS_SOFTWARE=1 nohup xvfb-run -a -s "-screen 0 1280x720x24" \
  obs --disable-shutdown-check --disable-updater --multi --minimize-to-tray > "$home/obs.log" 2>&1 &
i=0
until (exec 3<>"/dev/tcp/127.0.0.1/$port") 2>/dev/null; do
  i=$((i + 1))
  if [ "$i" -ge 120 ]; then
    echo "OBS did not open port $port" >&2
    tail -50 "$home/obs.log" >&2
    exit 1
  fi
  sleep 1
done
echo "OBS is listening on $port"

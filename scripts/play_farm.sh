#!/usr/bin/env bash
# Start FrameForge, wait until it answers, then open the dashboard.
# Usage: play_farm [stop]
# Env:   FF_PORT (default 8080)
set -u

PORT="${FF_PORT:-8080}"
URL="http://127.0.0.1:${PORT}"
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJ="$(cd "$HERE/.." && pwd)"
LOG="$PROJ/frameforge.log"

say() { printf '%s\n' "$*"; }
die() { printf 'play_farm: %s\n' "$*" >&2; exit 1; }

# probe: prints the first bytes of the reply from the port. Gives up after 3 s,
# so a frozen process that holds the port cannot hang this script.
probe() {
  timeout 3 bash -c '
    exec 3<>"/dev/tcp/127.0.0.1/$1" || exit 1
    printf "GET / HTTP/1.0\r\nHost: 127.0.0.1\r\n\r\n" >&3
    head -c 4000 <&3' _ "$PORT" 2>/dev/null
}

# answers: true when something on the port replies to an HTTP request.
answers() {
  case "$(probe)" in HTTP/*) return 0 ;; esac
  return 1
}

# is_frameforge: true when the page on the port is the FrameForge dashboard.
is_frameforge() {
  case "$(probe)" in *FrameForge*|*frameforge*) return 0 ;; esac
  return 1
}

open_browser() {
  if command -v am >/dev/null 2>&1; then
    am start -a android.intent.action.VIEW -d "$URL" >/dev/null 2>&1 \
      && return 0
  fi
  say "Open this address in your browser: $URL"
}

PIDFILE="$PROJ/.frameforge.pid"

# alive: true when a FrameForge process of ours still exists (pid file, or pgrep if installed).
alive() {
  if [ -f "$PIDFILE" ] && kill -0 "$(cat "$PIDFILE" 2>/dev/null)" 2>/dev/null; then return 0; fi
  command -v pgrep >/dev/null 2>&1 && pgrep -x frameforge >/dev/null 2>&1
}

stop_server() {
  local pid
  pid="$(cat "$PIDFILE" 2>/dev/null || true)"
  if [ -n "$pid" ]; then
    kill -CONT "$pid" 2>/dev/null; kill -TERM "$pid" 2>/dev/null
  fi
  if command -v pkill >/dev/null 2>&1; then
    pkill -CONT -x frameforge >/dev/null 2>&1; pkill -TERM -x frameforge >/dev/null 2>&1
  fi
  local n=0
  while alive && [ "$n" -lt 6 ]; do sleep 0.5; n=$((n + 1)); done
  [ -n "$pid" ] && kill -KILL "$pid" 2>/dev/null
  command -v pkill >/dev/null 2>&1 && pkill -KILL -x frameforge >/dev/null 2>&1
  rm -f "$PIDFILE"
  sleep 0.5
}

if [ "${1:-}" = "stop" ]; then
  stop_server
  say "FrameForge stopped."
  exit 0
fi

[ -f "$PROJ/go.mod" ] && [ -d "$PROJ/cmd/frameforge" ] \
  || die "project folder not found at $PROJ. Download the ZIP again, unzip it, then run: bash scripts/install-play-farm.sh"

cd "$PROJ" || die "cannot enter $PROJ"

# 1. Already running and healthy: just open it.
if answers; then
  if is_frameforge; then
    say "FrameForge is already running at $URL"
    open_browser
    exit 0
  fi
  die "port $PORT is used by something that is not FrameForge. Try: FF_PORT=8081 play_farm"
fi

# 2. A stale frameforge process that does not answer: stop it.
if alive; then
  say "Found a FrameForge process that is not answering. Stopping it."
  stop_server
fi

# 3. Build when the binary is missing or the code is newer.
if [ ! -x ./frameforge ] || [ -n "$(find . -name '*.go' -newer ./frameforge 2>/dev/null | head -n 1)" ]; then
  command -v go >/dev/null 2>&1 || die "Go is not installed. Run: pkg install -y golang"
  say "Building FrameForge (first time can take a few minutes)..."
  go build -o frameforge ./cmd/frameforge || die "build failed. Run 'go build ./cmd/frameforge' to see the error."
fi
command -v ffmpeg >/dev/null 2>&1 || say "Warning: ffmpeg not found. Run: pkg install -y ffmpeg"

# 4. Start in the background.
command -v termux-wake-lock >/dev/null 2>&1 && termux-wake-lock >/dev/null 2>&1
nohup ./frameforge -addr "127.0.0.1:${PORT}" >"$LOG" 2>&1 &
PID=$!
echo "$PID" >"$PIDFILE"

# 5. Wait until it answers (up to 40 seconds).
i=0
while [ "$i" -lt 80 ]; do
  if answers; then
    say "FrameForge is running at $URL (log: $LOG)"
    open_browser
    exit 0
  fi
  if ! kill -0 "$PID" 2>/dev/null; then
    say "FrameForge stopped right after starting. Last log lines:"
    tail -n 8 "$LOG" 2>/dev/null
    exit 1
  fi
  sleep 0.5
  i=$((i + 1))
done
say "FrameForge did not answer in 40 seconds. Last log lines:"
tail -n 8 "$LOG" 2>/dev/null
exit 1

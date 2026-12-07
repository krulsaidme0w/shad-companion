#!/bin/sh
set -eu
cd "$(dirname "$0")"

unset LD_PRELOAD XOVI_ROOT
export RM_ENV_FILE="$PWD/settings.env" RM_CODEX_BIN="$PWD/codex"
export RM_MATH_RENDERER="$PWD/shad-server"
export RM_LISTEN=127.0.0.1:28749 RM_SERVER_URL=http://127.0.0.1:28749
export RM_READER_LISTEN=127.0.0.1:28750
export RM_ACCESS_TOKEN= RM_FULLSCREEN=1
export RM_DOWNLOAD_DIR=/home/root/SHAD-Companion
export RM_NATIVE_IMPORT_DIR="$PWD/data/native-import"
export RM_STUDY_ARTIFACTS="$PWD/data/artifacts"
umask 077

case "${1:-}" in
    --import-native) exec ./shad-server import-pdfs ;;
    --export-study) exec ./shad-server export-study ;;
esac
if [ -x "$PWD/pdf-tools/render-page" ]; then
    export RM_PDF_RENDERER="$PWD/pdf-tools/render-page"
fi
if [ -x "$PWD/pdf-tools/text-pages" ]; then
    export RM_PDF_TEXT="$PWD/pdf-tools/text-pages"
fi
if [ "${1:-}" = --serve ]; then
    exec ./shad-server
fi
if pidof shad-companion >/dev/null; then
    echo "SHAD Companion is already open." >&2
    exit 1
fi

server_pid=
ui_pid=
cleanup() {
    if [ -n "$ui_pid" ]; then
        kill "$ui_pid" 2>/dev/null || true
    fi
    if [ -n "$server_pid" ]; then
        kill "$server_pid" 2>/dev/null || true
        wait "$server_pid" 2>/dev/null || true
    fi
}
trap cleanup EXIT
trap 'exit 130' INT HUP TERM

if ! busybox wget -q -T 1 -O /dev/null "$RM_SERVER_URL/healthz" 2>/dev/null; then
    ./shad-server &
    server_pid=$!
fi
for attempt in 1 2 3 4 5; do
    [ -z "$server_pid" ] || kill -0 "$server_pid" 2>/dev/null || exit 1
    if busybox wget -q -T 1 -O /dev/null "$RM_SERVER_URL/healthz" 2>/dev/null; then
        [ -z "$server_pid" ] || kill -0 "$server_pid" 2>/dev/null || exit 1
        break
    fi
    [ "$attempt" -lt 5 ] || { echo "SHAD Companion backend did not start." >&2; exit 1; }
    sleep 1
done

if [ -n "${QTFB_KEY:-}" ]; then
    shim=/home/root/xovi/exthome/appload/shims/qtfb-shim.so
    if [ ! -f "$shim" ]; then
        shim=/home/root/shims/qtfb-shim.so
    fi
    [ -f "$shim" ] || { echo "AppLoad framebuffer shim not found." >&2; exit 1; }
    if [ -f "$PWD/platforms/libqlinuxfb.so" ]; then
        export QT_QPA_PLATFORM_PLUGIN_PATH="$PWD/platforms"
    fi
    QT_QUICK_BACKEND=software QT_QPA_FB_NO_LIBINPUT=1 \
        QT_QPA_EVDEV_TOUCHSCREEN_PARAMETERS=/dev/input/event3 \
        QT_QPA_EVDEV_KEYBOARD_PARAMETERS=/dev/input/virtual_keyboard \
        QTFB_SHIM_MODEL=RMPP QTFB_SHIM_INPUT_MODE=RMPP QTFB_SHIM_MODE=N_RGB565 LD_PRELOAD="$shim" \
        ./shad-companion -platform linuxfb &
else
    QT_QUICK_BACKEND=epaper ./shad-companion -platform epaper &
fi
ui_pid=$!
wait "$ui_pid"

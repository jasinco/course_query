#!/bin/bash
# Installs the packages for Linux as a user would, opens the planner from its desktop entry, and takes pictures of it.
# For a computer that is thrown away afterwards (.github/workflows/package.yml):
#
#	tools/try/linux.sh dist shots
#
# It needs Xvfb, openbox, xdotool, wmctrl, imagemagick, desktop-file-utils and curl.
set -euo pipefail
dist=$(realpath "$1") shots=$(realpath -m "$2") here=$(dirname "$(realpath "$0")")
[ -n "${CI:-}" ] || { echo "This installs packages and changes /etc/hosts. It is only for CI."; exit 1; }
mkdir -p "$shots"
status=http://127.0.0.1:8765/api/status
say() { printf '\n== %s\n' "$*"; }
fail() { echo "FAILED: $*"; cat "$log"; import -window root "$shots/failed.png" || true; exit 1; }
# until 100 COMMAND... tries for that many tenths of a second.
until_() { local n=$1; shift; for _ in $(seq "$n"); do "$@" >/dev/null 2>&1 && return; sleep .1; done; return 1; }
gone() { ! "$@"; }
planner() { pgrep -x course-query; }
# Asks the window to close, as its button does. "xdotool windowclose" would destroy it, and GTK aborts the program then.
close_window() { wmctrl -i -c "$(window | tail -1)"; }
log=$(mktemp)
from_menu() { gtk-launch course-query >>"$log" 2>&1; }
# A program that crashed is gone as well, but it says so.
closed() {
	until_ 100 gone planner || fail "still running after its window was closed"
	! grep -E 'SIG[A-Z]+:|^panic|Bail out' "$log" || fail "it crashed when its window was closed"
}

# No test asks the school for anything: it finds the courses of today already there.
echo '127.0.0.1 querycourse.ntust.edu.tw' | sudo tee -a /etc/hosts >/dev/null
prepare() { mkdir -p "$1/course-query"; sed "s/NOW/$(date -Iseconds)/" "$here/courses.json" > "$1/course-query/latest.json"; }
prepare "$HOME/.cache"

say "Installing the .deb"
sudo apt-get install -y "$dist"/course-query_*_amd64.deb
desktop-file-validate /usr/share/applications/course-query.desktop
course-query -version

export DISPLAY=:99
Xvfb :99 -screen 0 1400x960x24 >/dev/null 2>&1 &
until_ 50 xdotool getdisplaygeometry || fail "no display"
openbox >/dev/null 2>&1 &
# As every desktop does when someone logs in. Without it GTK waits in vain for services that cannot find the display.
dbus-update-activation-environment --systemd DISPLAY
sleep 1

say "Opening it from the applications menu"
start=$(date +%s%3N)
from_menu
until_ 200 curl -fs "$status" || fail "the planner does not answer"
# The window has the class that the desktop entry names, or the taskbar shows it without its icon.
window() { xdotool search --onlyvisible --class '^course-query$'; }
until_ 200 window || fail "no window"
echo "The window came after $(($(date +%s%3N) - start)) ms"
sleep 6
planner >/dev/null || fail "it has ended"
import -window root "$shots/linux.png"
# A page that did not draw is one flat colour.
colours=$(convert "$shots/linux.png" -crop 1000x600+200+200 -format %k info:)
[ "$colours" -gt 50 ] || fail "the window is blank: $colours colours"
echo "$colours colours in the window"

say "Using the commands beside it"
course-query search 測試 | tee /dev/stderr | grep -q CS1000301
course-query plan add CS1000301
sleep 2
import -window root "$shots/linux-added.png"

say "Opening it again brings up the same window"
course-query
[ "$(planner | wc -l)" = 1 ] || fail "two planners"

say "Opening it right after closing it gives a new one"
old=$(planner)
close_window
from_menu
fresh() { [ "$(planner | wc -l)" = 1 ] && [ "$(planner)" != "$old" ] && window; }
until_ 200 fresh || fail "no new window"
until_ 100 curl -fs "$status" || fail "the new planner does not answer"
sleep 2
planner >/dev/null || fail "the new one has ended"
! grep -E 'SIG[A-Z]+:|^panic|Bail out' "$log" || fail "the first one crashed when its window was closed"

say "Closing the window stops it"
close_window
closed
grep -q CS1000301 ~/.config/course-query/plan-1152.json || fail "the timetable was not saved"

say "Another port is used if the usual one is taken"
servers=()
occupy() { python3 -m http.server "$1" --bind 127.0.0.1 >/dev/null 2>&1 & servers+=($!); }
occupy 8765
sleep 1
from_menu
until_ 200 curl -fs "${status/8765/8766}" || fail "the planner is not on the next port"
until_ 200 window || fail "no window on the next port"
[ "$(cat ~/.config/course-query/running.lock)" = 8766 ] || fail "the lock does not have the port"
course-query status
course-query -port 9000
[ "$(planner | wc -l)" = 1 ] || fail "two planners, on different ports"
close_window
closed

say "It explains that no port is free"
for port in 8766 8767 18765 28765; do occupy $port; done
sleep 1
from_menu
until_ 100 xdotool search --onlyvisible --name 臺科大課程查詢 || fail "no dialog"
sleep 1
import -window root "$shots/linux-port.png"
kill "${servers[@]}"; pkill -x course-query; until_ 50 gone planner

sed 's/^/  | /' "$log"

say "Installing the archive for one user, without root"
sudo apt-get remove -y course-query >/dev/null
archive=$(ls "$dist"/course-query-*-linux-amd64.tar.gz)
sh "$dist/install.sh" "$archive"
~/.local/bin/course-query -version

say "Without the .deb's AppArmor profile it opens in the browser"
browser=$(mktemp -d)
printf '#!/bin/sh\necho "$1" > %s/opened\n' "$browser" > "$browser/xdg-open"
chmod +x "$browser/xdg-open"
PATH=$browser:$PATH ~/.local/bin/course-query &
until_ 100 grep -q 8765 "$browser/opened" || fail "no browser"
curl -fs "$status" >/dev/null || fail "the planner has ended"
pkill -x course-query; until_ 50 gone planner

sh "$dist/install.sh" --uninstall
[ ! -e ~/.local/bin/course-query ] || fail "the command is still there"
[ -e ~/.config/course-query/plan-1152.json ] || fail "the timetable went with the program"

say "Installing the .rpm on Fedora"
docker run --rm -v "$dist:/dist:ro" fedora:latest sh -c 'dnf install -y /dist/course-query-*.x86_64.rpm >/tmp/log 2>&1 || { tail -20 /tmp/log; exit 1; }; course-query -version'
say "All good"

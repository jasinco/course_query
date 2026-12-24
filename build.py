# /// script
# requires-python = ">=3.10"
# dependencies = ["openpyxl"]
# ///
"""Load NTUST courses into courses.js, which index.html reads.

    uv run build.py                    download the latest semester from the school site
    uv run build.py --serve            open the page; it downloads once a day, or when you ask it to
    uv run build.py --semester 1151    a particular semester (works with --serve too)
    uv run build.py out.xlsx           use a file saved with the site's Excel button
"""

import argparse
import html
import json
import os
import re
import sys
import threading
import time
import urllib.request
import webbrowser
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime, timezone
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

HERE = Path(__file__).resolve().parent
OUT = HERE / "courses.js"
API = "https://querycourse.ntust.edu.tw/QueryCourse/api"
MIN_AGE = 60  # seconds: never ask the school site again sooner than this

# 課程系所代碼表, NTUST Office of Academic Affairs, 2025-09-12.
DEPTS = {
    "AC": "自動化及控制研究所", "AD": "建築系", "AE": "先進科技全英語學士學位學程",
    "AI": "人工智慧跨域科技研究所", "AS": "先進半導體科技研究所", "AT": "應用科技學士學位學程",
    "BA": "企業管理系", "BB": "醫學工程學士學位學程", "BE": "醫學工程研究所",
    "CC": "人文社會學科／語言中心", "CD": "創意設計學士班", "CE": "工程學士班", "CH": "化學工程系",
    "CI": "色彩與照明科技研究所", "CS": "資訊工程系", "CT": "營建工程系",
    "CX": "色彩影像與照明科技學士學位學程", "DE": "設計研究所", "DT": "設計系", "EC": "電資學士班",
    "EE": "電機工程系", "EN": "應用科技研究所", "EO": "光電工程研究所", "EP": "師資培育中心",
    "ES": "能源永續科技研究所", "ET": "電子工程系", "FB": "財務金融學士學位學程", "FE": "語言中心",
    "FL": "應用外語系", "FN": "財務金融研究所", "GD": "全球發展工程學士學位學程", "GE": "人文社會學科",
    "GX": "綠能產業機電工程學士學位學程", "HC": "不分系學士班", "IB": "智慧財產權學士學位學程",
    "IC": "資通科技國際學士學位學程", "IM": "工業管理系", "IS": "國際半導體製程設備專班",
    "MA": "MBA", "MB": "管理學士班", "ME": "機械工程系", "MG": "管理研究所", "MI": "資訊管理系",
    "MS": "材料科技研究所", "PA": "專利研究所", "PE": "體育室", "RD": "高階科技研發碩士學位學程",
    "SD": "半導體高階經營暨研發碩士在職學位學程", "SG": "新加坡管理碩士在職專班",
    "SI": "智慧製造科技研究所", "TB": "科技管理學士學位學程", "TC": "通識教育中心",
    "TE": "先進科技全英語外國學生專班", "TM": "科技管理研究所", "TX": "材料科學與工程系",
    "VE": "數位學習與教育研究所", "ZA": "校際課程（AI 聯盟）",
    "3N": "校際課程（臺師大）", "3T": "校際課程（臺大）",
    # Not in the official table; every CM course in the export is Mandarin for foreign students.
    "CM": "華語課程",
}

# Tag shown in the page -> text to look for in 備註.
TAGS = {
    "英語授課": "英語授課", "EMI": "EMI課程", "PBL": "PBL課程",
    "創新教學": "創新教學課程", "業界師資": "業界師資協同教學",
}
CLOSED = ("遴選不開放選修", "不開放電腦選課")

COLUMNS = {
    "code": "課程代碼", "name": "課程名稱", "teacher": "授課教師", "dim": "向度", "credit": "學分數",
    "req": "選修必修", "term": "全半學年", "enrolled": "選課總人數",
    "cap0": "本校初選人數上限(限舊生)", "cap": "本校加退選人數上限/新生第一學期初選人數上限",
    "ntu": "開放台大名額", "ntnu": "開放師大名額", "lecture": "上課時數", "lab": "實習時數",
    "room": "教室", "slots": "節次", "note": "備註", "foreign": "境外生人數",
}
# The same fields as the site's API names them.
FIELDS = {
    "code": "CourseNo", "name": "CourseName", "teacher": "CourseTeacher", "dim": "Dimension",
    "credit": "CreditPoint", "req": "RequireOption", "term": "AllYear", "enrolled": "AllStudent",
    "cap0": "Restrict1", "cap": "Restrict2", "ntu": "NTURestrict", "ntnu": "NTNURestrict",
    "lecture": "CourseTimes", "lab": "PracticalTimes", "room": "ClassRoomNo", "slots": "Node",
    "note": "Contents", "foreign": "AbroadPeople",
}
REQ = {"R": "必", "E": "選"}
TERM = {"H": "半", "F": "全"}
SLOT = re.compile(r"^[MTWRFSU](10|[0-9A-D])$")
UNLIMITED = 9999


def text(value):
    return re.sub(r"\s+", " ", str(value)).strip() if value is not None else ""


def number(value):
    if value is None or text(value) == "":
        return None
    n = float(value)
    return int(n) if n.is_integer() else n


def cap(value):
    n = number(value)
    return None if n is None or n >= UNLIMITED else n


def notes(value):
    plain = html.unescape(re.sub(r"<[^>]*>", "", text(value)))
    return [part.strip() for part in plain.split("／") if part.strip()]


class SourceError(Exception):
    """The source could not be read, or does not look like course data."""


def ask(path, body=None):
    request = urllib.request.Request(
        f"{API}/{path}",
        data=None if body is None else json.dumps(body).encode(),
        headers={"Content-Type": "application/json; charset=utf-8", "User-Agent": "course-query"},
    )
    try:
        with urllib.request.urlopen(request, timeout=60) as reply:
            return json.load(reply)
    except (OSError, ValueError) as error:
        raise SourceError(f"{API}/{path}: {error}") from error


def from_site(semester=None):
    """Every undergraduate and graduate course of one semester, as the site lists them."""
    if not semester:
        try:
            semester = ask("semestersinfo")[0]["Semester"]
        except (LookupError, TypeError) as error:
            raise SourceError("the site returned no semester list") from error
    search = {
        "Semester": semester, "CourseNo": "", "CourseName": "", "CourseTeacher": "", "Dimension": "",
        "CourseNotes": "", "CampusNotes": "", "ForeignLanguage": 0, "OnlyIntensive": 0, "OnlyGeneral": 0,
        "OnleyNTUST": 0, "OnlyMaster": 0, "OnlyUnderGraduate": 0, "OnlyNode": 0, "Language": "zh",
    }
    with ThreadPoolExecutor(2) as pool:
        parts = list(pool.map(lambda level: ask("courses", {**search, level: 1}), ("OnlyUnderGraduate", "OnlyMaster")))
    rows = []
    for row in (row for part in parts for row in part or []):
        try:
            cell = {key: row[field] for key, field in FIELDS.items()}
        except (LookupError, TypeError) as error:
            raise SourceError(f"the site's course format has changed: {error}") from error
        cell["req"] = REQ.get(cell["req"], cell["req"])
        cell["term"] = TERM.get(cell["term"], cell["term"])
        rows.append(cell)
    if not rows:
        raise SourceError(f"the site returned no courses for semester {semester}")
    now = datetime.now().astimezone().isoformat(timespec="seconds")
    return catalog(rows, asof=now, semester=semester)


def from_xlsx(path):
    from zipfile import BadZipFile

    import openpyxl
    from openpyxl.utils.exceptions import InvalidFileException

    try:
        book = openpyxl.load_workbook(path, data_only=True)
    except (OSError, BadZipFile, InvalidFileException) as error:
        raise SourceError(f"{path}: {error}") from error
    lines = book.worksheets[0].iter_rows(values_only=True)
    header = [text(h) for h in next(lines)]
    missing = [h for h in COLUMNS.values() if h not in header]
    if missing:
        raise SourceError(f"{path}: missing column(s): {', '.join(missing)}")
    at = {key: header.index(h) for key, h in COLUMNS.items()}
    rows = [{key: line[i] for key, i in at.items()} for line in lines if any(v is not None for v in line)]
    stamp = book.properties.modified or book.properties.created
    asof = stamp.replace(tzinfo=timezone.utc).astimezone().date().isoformat() if stamp else ""
    return catalog(rows, asof=asof, semester="")


def merge(rows):
    courses, current = {}, None
    for cell in rows:
        code = text(cell["code"])
        # A row without a code, or repeating one, carries more periods of that course.
        if code and code not in courses:
            parts = notes(cell["note"])
            joined = "／".join(parts)
            courses[code] = {
                "code": code, "name": text(cell["name"]),
                "teacher": text(cell["teacher"]).replace(",", "、").replace("未 定", "未定"),
                "dim": text(cell["dim"]), "credit": number(cell["credit"]) or 0,
                "req": text(cell["req"]), "term": text(cell["term"]),
                "enrolled": number(cell["enrolled"]) or 0,
                "cap0": cap(cell["cap0"]), "cap": cap(cell["cap"]),
                "ntu": number(cell["ntu"]), "ntnu": number(cell["ntnu"]),
                "lecture": number(cell["lecture"]), "lab": number(cell["lab"]),
                "foreign": number(cell["foreign"]) or 0,
                "slots": [], "room": [], "note": parts,
                "tags": [tag for tag, needle in TAGS.items() if needle in joined],
                "closed": any(needle in joined for needle in CLOSED),
            }
        if code:
            current = courses[code]
        if current is None:
            raise SourceError("the first row has no course code")
        for slot in filter(None, (s.strip().upper() for s in text(cell["slots"]).split(","))):
            if not SLOT.match(slot):
                raise SourceError(f"{current['code']}: unknown period {slot!r}")
            if slot not in current["slots"]:
                current["slots"].append(slot)
        room = text(cell["room"])
        if room and room not in current["room"]:
            current["room"].append(room)
    return list(courses.values())


def catalog(rows, asof, semester):
    courses = merge(rows)
    prefixes = sorted({c["code"][:2] for c in courses})
    # Empty values are dropped to keep the file small. Zeros stay: 0 credits is real data.
    return {
        "asof": asof, "semester": semester, "tags": list(TAGS),
        "depts": {p: DEPTS.get(p, "") for p in prefixes},
        "courses": [
            {k: v for k, v in c.items() if v is not None and v is not False and v not in ("", [])}
            for c in courses
        ],
    }


def write(data):
    """Replace courses.js in one step, so a failed run never leaves half a file."""
    meta = {k: v for k, v in data.items() if k != "courses"}
    lines = [json.dumps(c, ensure_ascii=False, separators=(",", ":")) for c in data["courses"]]
    draft = OUT.with_suffix(".tmp")
    draft.write_text(
        "// Generated by build.py. Do not edit.\n"
        f"window.CATALOG={json.dumps(meta, ensure_ascii=False)};\n"
        "window.CATALOG.courses=[\n" + ",\n".join(lines) + "\n];\n",
        encoding="utf-8",
    )
    os.replace(draft, OUT)
    term = f"semester {data['semester']}, " if data["semester"] else ""
    print(f"{OUT.name}: {term}{len(lines)} courses, as of {data['asof']}", flush=True)
    unnamed = [p for p, name in data["depts"].items() if not name]
    if unnamed:
        print("No department name for:", ", ".join(unnamed), flush=True)


def serve(port, semester):
    lock, last = threading.Lock(), {"at": 0.0, "data": None}

    def refresh():
        with lock:  # several tabs asking at once share one download
            if last["data"] is None or time.monotonic() - last["at"] > MIN_AGE:
                data = from_site(semester)
                write(data)
                last.update(at=time.monotonic(), data=data)
            return last["data"]

    class Handler(BaseHTTPRequestHandler):
        def send(self, status, kind, body):
            self.send_response(status)
            self.send_header("Content-Type", f"{kind}; charset=utf-8")
            self.send_header("Content-Length", str(len(body)))
            self.send_header("Cache-Control", "no-store")
            self.end_headers()
            self.wfile.write(body)

        def do_GET(self):
            path = self.path.split("?")[0]
            if path in ("/", "/index.html"):
                self.send(200, "text/html", (HERE / "index.html").read_bytes())
            elif path == "/courses.js":
                # `live` tells the page that this server can refresh the data.
                self.send(200, "text/javascript", OUT.read_bytes() + b"window.CATALOG.live=true;\n")
            else:
                self.send(404, "text/plain", b"Not found")

        def do_POST(self):
            if self.path != "/refresh":
                return self.send(404, "text/plain", b"Not found")
            try:
                status, reply = 200, refresh()
            except SourceError as error:
                print(f"Refresh failed: {error}", file=sys.stderr, flush=True)
                status, reply = 502, {"error": str(error)}
            self.send(status, "application/json", json.dumps(reply, ensure_ascii=False).encode())

        def log_message(self, *args):
            pass

    try:
        server = ThreadingHTTPServer(("127.0.0.1", port), Handler)
    except OSError as error:
        raise SourceError(f"port {port}: {error.strerror}. Is it already running? Otherwise pick another with --port.") from error
    if not OUT.exists():
        print("Downloading courses for the first time...", flush=True)
        refresh()
    url = f"http://127.0.0.1:{port}/"
    print(f"Open {url}  (Ctrl+C to stop)", flush=True)
    webbrowser.open(url)
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        pass


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("xlsx", nargs="?", type=Path, help="read this Excel export instead of the site")
    parser.add_argument("--semester", help="such as 1152; the latest one if left out")
    parser.add_argument("--serve", action="store_true", help="open the page, which can then refresh its own data")
    parser.add_argument("--port", type=int, default=8765)
    args = parser.parse_args()
    if args.xlsx and (args.serve or args.semester):
        parser.error("an Excel file cannot be combined with --serve or --semester")
    try:
        if args.serve:
            serve(args.port, args.semester)
        else:
            write(from_xlsx(args.xlsx) if args.xlsx else from_site(args.semester))
    except SourceError as error:
        sys.exit(f"Nothing changed. {error}")


if __name__ == "__main__":
    main()

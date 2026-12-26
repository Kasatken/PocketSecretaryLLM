"""Рисует графики README из docs/metrics.json. Без зависимостей: python3 scripts/charts.py"""
import json
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
DATA = json.loads((ROOT / "docs/metrics.json").read_text())
OUT = ROOT / "docs/img"
FIRST_RUN_RIGHT = 125  # первый прогон второго набора, до правок (см. backend/quickadd/corpus_test.go)

THEMES = {
    "light": dict(text="#1c2b24", mute="#5d6b64", grid="#dfe5e1", ok="#1f7a4d", ask="#e0a526", bad="#d9502f", rest="#c3ccc7"),
    "dark": dict(text="#eef3f0", mute="#9fb0a7", grid="#2f3b35", ok="#4cc38a", ask="#f0c04f", bad="#ff7a5c", rest="#4a5751"),
}
TEXT = {
    "ru": dict(
        a_title="Второй набор: 200 фраз, составленных без знания правил",
        first="Простые, первый прогон", now="Простые, сейчас", hard="Сложные, сейчас",
        right="верно", other="не разобрано верно", ask="переспросил или отдал ИИ", bad="понял иначе",
        passed="отдано ИИ", taken="взято без ИИ", of="из",
        s_title="Время разбора одной фразы", s_sub="{n} фраз, среднее по 300 повторам, Apple M4", x="микросекунды", med="медиана {v} мкс", p95="95% быстрее {v} мкс"),
    "en": dict(
        a_title="Second set: 200 phrases written without knowing the rules",
        first="Simple, first run", now="Simple, now", hard="Complex, now",
        right="correct", other="not parsed correctly", ask="asked or passed to the LLM", bad="misread",
        passed="passed to the LLM", taken="handled without it", of="of",
        s_title="Time to parse one phrase", s_sub="{n} phrases, mean of 300 runs, Apple M4", x="microseconds", med="median {v} µs", p95="95% under {v} µs"),
}
FONT = "font-family=\"-apple-system,'Segoe UI',Roboto,Helvetica,Arial,sans-serif\""


def text(x, y, s, fill, size=15, anchor="start", weight=400):
    return f'<text x="{x:.1f}" y="{y:.1f}" fill="{fill}" font-size="{size}" font-weight="{weight}" text-anchor="{anchor}">{s}</text>'


def svg(w, h, title, body):
    return f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {w} {h}" width="{w}" height="{h}" role="img" aria-label="{title}" {FONT}>{"".join(body)}</svg>\n'


def accuracy(t, c):
    f = DATA["scores"]["fresh"]
    rows = [
        (t["first"], f["simple"], [(FIRST_RUN_RIGHT, c["ok"], t["right"]), (f["simple"] - FIRST_RUN_RIGHT, c["rest"], t["other"])]),
        (t["now"], f["simple"], [(f["right"], c["ok"], t["right"]), (f["asked"], c["ask"], t["ask"]), (f["wrong"], c["bad"], t["bad"])]),
        (t["hard"], f["complex"], [(f["passed_to_ai"], c["ok"], t["passed"]), (f["taken_without_ai"], c["bad"], t["taken"])]),
    ]
    x0, width, body, y = 24, 792, [text(24, 34, t["a_title"], c["text"], 19, weight=600)], 74
    for name, total, parts in rows:
        body.append(text(x0, y, name, c["text"], 15))
        body.append(text(x0 + width, y, f'{parts[0][0]} {t["of"]} {total}', c["text"], 15, "end", 600))
        x = x0
        for n, color, _ in parts:
            w = width * n / total
            body.append(f'<rect x="{x:.1f}" y="{y + 10}" width="{max(w - 2, 1):.1f}" height="22" rx="4" fill="{color}"/>')
            x += w
        lx = x0
        for n, color, label in parts:
            s = f"{n} {label}"
            body.append(f'<circle cx="{lx + 5}" cy="{y + 50}" r="5" fill="{color}"/>' + text(lx + 16, y + 55, s, c["mute"], 13.5))
            lx += 38 + len(s) * 7.6
        y += 96
    return svg(840, y - 14, t["a_title"], body)


def speed(t, c):
    s = DATA["speed"]
    bins = {int(k): v for k, v in s["histogram_2us"].items()}
    last = max(bins)
    x0, y0, width, height = 24, 262, 792, 160
    step = width / (last / 2 + 1)
    pos = lambda us: x0 + us / 2 * step
    top = max(bins.values())
    body = [text(24, 34, t["s_title"], c["text"], 19, weight=600), text(24, 58, t["s_sub"].format(n=s["phrases"]), c["mute"], 14)]
    for k in range(0, last + 1, 2):
        h = height * bins.get(k, 0) / top
        body.append(f'<rect x="{pos(k) + 1:.1f}" y="{y0 - h:.1f}" width="{step - 2:.1f}" height="{h:.1f}" rx="3" fill="{c["ok"]}"/>')
    body.append(f'<line x1="{x0}" x2="{x0 + width}" y1="{y0}" y2="{y0}" stroke="{c["grid"]}"/>')
    for k in range(0, last + 3, 4):
        body.append(text(pos(k), y0 + 20, k, c["mute"], 13, "middle" if k else "start"))
    body.append(text(x0 + width, y0 + 42, t["x"], c["mute"], 13, "end"))
    num = lambda v: str(v).replace(".", ",") if t is TEXT["ru"] else str(v)
    for v, key, y in ((s["median_us"], "med", 90), (s["p95_us"], "p95", 128)):
        body.append(f'<line x1="{pos(v):.1f}" x2="{pos(v):.1f}" y1="{y - 12}" y2="{y0}" stroke="{c["text"]}" stroke-dasharray="4 4"/>')
        body.append(text(pos(v) + 8, y, t[key].format(v=num(v)), c["text"], 14.5, weight=600))
    return svg(840, 318, t["s_title"], body)


for lang, t in TEXT.items():
    for theme, c in THEMES.items():
        (OUT / f"accuracy-{lang}-{theme}.svg").write_text(accuracy(t, c))
        (OUT / f"speed-{lang}-{theme}.svg").write_text(speed(t, c))

#!/usr/bin/env python3
"""Browser test for the script of the generated site (internal/render/html/assets/app.js).

Builds the test archive with a freshly built binary (internal and public edition), opens the pages headless from
file:// (the use the output is made for) and checks the clickable tree, the search, the lightbox, the console, the
origins of all requests and the placeholders for living people in the public edition.

The Chrome comes from the kit (CHROME, otherwise google-chrome). Without one the run stops with an error: a browser
test that skips silently proves nothing. The kit driver waits for states, never for fixed times.
"""
import asyncio
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tests"))
from _kit import browser  # noqa: E402
from _kit.report import Report  # noqa: E402

r = Report("Site script in the browser")

# Names and marker texts of the test archive that must never reach the public edition (living or unknown people).
LIVING = ["Hannelore", "Jasper", "Mareike", "Wiebke", "Sturmfels", "LIVINGJOB", "TEXT-DER-LEBENDEN"]
LOCAL_SCHEMES = ("file://", "data:", "blob:", "about:")


def build(work: Path) -> tuple[Path, Path, Path, Path]:
    """Builds the main test archive and the tree archive (partners, half siblings, hypotheses), both editions."""
    binary = work / "kinfile"
    subprocess.run(["go", "build", "-o", str(binary), "./cmd/kinfile"], cwd=ROOT, check=True)
    out = []
    for name, folder in (("archive", "ausgabe/intern"), ("archive", "ausgabe/oeffentlich"), ("tree", "output/internal"),
                         ("tree", "output/public")):
        archive = work / name
        if not archive.exists():
            shutil.copytree(ROOT / "testdata" / name, archive)
            subprocess.run([str(binary), "build", str(archive)], check=True, stdout=subprocess.DEVNULL)
            subprocess.run([str(binary), "build", str(archive), "--public"], check=True, stdout=subprocess.DEVNULL)
        out.append(archive / folder)
    return out[0], out[1], out[2], out[3]


async def click(page, selector: str) -> None:
    """A real mouse click in the middle of the element; what lies on top there must be the element itself."""
    box = await page.js(f"""(() => {{
        const e = document.querySelector({selector!r}); e.scrollIntoView({{block: 'center', inline: 'center'}});
        const b = e.getBoundingClientRect(), x = b.x + b.width / 2, y = b.y + b.height / 2;
        const top = document.elementFromPoint(x, y);
        return {{x, y, hit: !!top && !!top.closest({selector!r})}}; }})()""")
    assert box["hit"], f"{selector} is covered at its centre"
    await page.mouse("mouseMoved", box["x"], box["y"])
    await page.mouse("mousePressed", box["x"], box["y"], buttons=1)
    await page.mouse("mouseReleased", box["x"], box["y"])


async def type_into(page, selector: str, text: str) -> None:
    await page.js(f"(() => {{ const e = document.querySelector({selector!r}); e.focus(); e.select(); }})()")
    await page.cmd("Input.insertText", text=text)


async def clean(page, name: str) -> None:
    """No console error, no failed request."""
    r.check(f"{name}: no console errors", not page.errors, "; ".join(page.errors[:3]))
    r.check(f"{name}: no failed requests", not page.failed, "; ".join(f"{s} {u}" for s, u in page.failed[:3]))


async def internal_tree_and_search(b, base: str, urls: list) -> None:
    page = await b.page()
    await page.size(1280, 900)
    async with page.failing("intern-tree"):
        await page.open(base + "/index.html", ready="document.querySelectorAll('#tree g.node').length >= 3")
        focus = await page.js("document.querySelector('#tree g.node.focus').getAttribute('data-id')")
        r.check("tree starts at root_person P0005", focus == "P0005", str(focus))
        shown = await page.js("[...document.querySelectorAll('#tree g.node')].map(g => g.getAttribute('data-id'))")
        r.check("tree shows parents and children of the root person", {"P0003", "P0004"} <= set(shown), str(shown))

        await click(page, "#tree g.node[data-id='P0003']")
        await page.until("document.querySelector('#tree g.node.focus').getAttribute('data-id') === 'P0003'",
                         "a click on a person does not centre it")
        r.check("a click on a person centres it and sets the hash", await page.js("location.hash") == "#P0003")
        r.check("the info panel follows", "Heinrich" in await page.js("document.querySelector('#tree-info h2').textContent"))

    async with page.failing("intern-search"):
        await type_into(page, "#tree-search", "gertrud brömmel")  # the married name sits in the search key, not in the label
        await page.until("document.querySelectorAll('#tree-results button').length > 0", "the search finds nobody")
        r.check("search finds a person by name", "Gertrud" in await page.js("document.querySelector('#tree-results button').textContent"))
        await enter(page)
        await page.until("document.querySelector('#tree g.node.focus').getAttribute('data-id') === 'P0004'",
                         "the search hit does not open the person")
        label = await page.js("document.querySelector('#tree g.node.focus text').textContent")
        r.check("the tree shows a woman under her birth name", label.endswith("Gertrud Zinnober"), label)
        names = await page.js("(document.querySelector('#tree-info .names') || {}).textContent || ''")
        r.check("the details list the other names", "Brömmel" in names and "Zinnober" in names, names)
        await click(page, "#tree-info a.button")
        await page.until("location.pathname.endsWith('/P0004.html')", "the link to the person's page leads elsewhere")
        await page.until("document.readyState === 'complete'")
    await clean(page, "internal tree and search")
    urls.extend(x["url"] for x in page.network.values())
    await page.close()


NODES = """[...document.querySelectorAll('#tree g.node')].reduce((m, g) => {
    const t = g.getAttribute('transform').match(/translate\\(([-\\d.e]+),([-\\d.e]+)\\)/);
    m[g.getAttribute('data-id')] = [+t[1], +t[2]]; return m; }, {})"""


async def internal_tree_layout(b, base: str, urls: list) -> None:
    page = await b.page()
    await page.size(1280, 900)
    async with page.failing("intern-tree-layout"):
        await page.open(base + "/index.html#P0005", ready="document.querySelectorAll('#tree g.node').length >= 3")
        pos = await page.js(NODES)
        # P0005's parents: P0003 (parents P0001, P0002) and P0004 (none). Each takes the width its own ancestors
        # need: two boxes for P0003, one for P0004. Fixed binary slots would put four boxes between them.
        unit = pos["P0002"][0] - pos["P0001"][0]
        r.check("ancestors leave no empty slot", 0 < pos["P0004"][0] - pos["P0003"][0] <= 1.5 * unit + 1, str(pos))
        r.check("a person stands centred between its parents",
                abs(pos["P0003"][0] - (pos["P0001"][0] + pos["P0002"][0]) / 2) < 1
                and abs(pos["P0005"][0] - (pos["P0003"][0] + pos["P0004"][0]) / 2) < 1, str(pos))
        width = await page.js("+document.querySelector('#tree g.node rect').getAttribute('width')")
        rows = {}
        for i, (x, y) in pos.items():
            rows.setdefault(round(y), []).append(x)
        overlap = [y for y, xs in rows.items() for a, c in zip(sorted(xs), sorted(xs)[1:]) if c - a < width]
        r.check("no two boxes overlap in a row", not overlap, str(rows))

        await page.size(360, 800)
        await page.js("dispatchEvent(new Event('resize'))")
        await page.js("document.getElementById('zoom-reset').click()")
        k = await page.js("+document.querySelector('#tree svg > g').getAttribute('transform').match(/scale\\(([\\d.]+)\\)/)[1]")
        r.check("a tree too wide for the screen stays readable (scale at least 0.5)", k >= 0.5, str(k))
        inside = await page.js("""(() => { const f = document.querySelector('#tree g.node.focus').getBoundingClientRect(),
            h = document.getElementById('tree').getBoundingClientRect();
            return f.left >= h.left && f.right <= h.right && f.top >= h.top && f.bottom <= h.bottom; })()""")
        r.check("the focus person stays in view", inside is True)
    async with page.failing("intern-tree-toggle"):
        await page.size(1280, 900)
        await page.open(base + "/index.html#P0005", ready="document.querySelectorAll('#tree g.node').length >= 3")
        ids = "[...document.querySelectorAll('#tree g.node')].map(g => g.getAttribute('data-id'))"
        tog = "#tree g.tog[data-id='{}'][data-dir='{}']"
        r.check("siblings start closed", "P0009" not in await page.js(ids), str(await page.js(ids)))
        r.check("P0003 has an open parents button", await page.js(
            f"document.querySelector(\"{tog.format('P0003', 'up')}\").getAttribute('aria-expanded')") == "true")
        await click(page, tog.format("P0003", "up"))
        await page.until(f"!{ids}.includes('P0001')", "the parents button does not hide the parents")
        r.check("a click on the parents button hides that person's parents only",
                {"P0003", "P0004"} <= set(await page.js(ids)) and "P0002" not in await page.js(ids))
        r.check("the focus stays the same", await page.js("location.hash") == "#P0005")
        await click(page, tog.format("P0003", "up"))
        await page.until(f"{ids}.includes('P0001')", "the parents button does not show the parents again")
        r.check("a second click shows them again", True)
        await click(page, tog.format("P0005", "down"))
        await page.until(f"!{ids}.includes('P0007')", "the children button does not hide the children")
        r.check("the children button hides the children", "P0008" not in await page.js(ids))
        await page.js("document.getElementById('tree-collapse').click()")
        r.check("collapse shows the person with partners only", set(await page.js(ids)) == {"P0005", "P0006"},
                str(await page.js(ids)))
        await page.js("document.getElementById('tree-expand').click()")
        r.check("expand shows every ancestor and descendant",
                {"P0001", "P0002", "P0003", "P0004", "P0007", "P0008"} <= set(await page.js(ids)), str(await page.js(ids)))
        # Siblings: P0009 is a daughter of P0001 and P0002 like P0003, P0005's father; the father's line puts
        # them to the left.
        await page.js("document.getElementById('tree-collapse').click()")
        await page.js("document.getElementById('tree-up').value = '3'; document.getElementById('tree-up').dispatchEvent(new Event('change'))")
        await click(page, tog.format("P0003", "left"))
        await page.until(f"{ids}.includes('P0009')", "the siblings button does not show the siblings")
        pos = await page.js(NODES)
        r.check("a sibling stands in the same row, on the outer side",
                pos["P0009"][1] == pos["P0003"][1] and pos["P0009"][0] < pos["P0003"][0], str(pos))
        rows = {}
        for i, (x, y) in pos.items():
            rows.setdefault(round(y), []).append(x)
        width = await page.js("+document.querySelector('#tree g.node rect').getAttribute('width')")
        r.check("siblings overlap no other box", not [y for y, xs in rows.items()
                                                       for a, c in zip(sorted(xs), sorted(xs)[1:]) if c - a < width], str(rows))
        await click(page, tog.format("P0003", "left"))
        await page.until(f"!{ids}.includes('P0009')", "the siblings button does not hide the siblings")
        await page.js("document.getElementById('tree-expand').click()")
        r.check("expand also shows the siblings", "P0009" in await page.js(ids))
        await page.js(f"document.querySelector(\"{tog.format('P0003', 'up')}\").focus()")
        await enter(page)
        await page.until(f"!{ids}.includes('P0001')", "Enter on a round button does nothing")
        r.check("Enter on a round button toggles it and keeps the keyboard focus",
                await page.js("document.activeElement.getAttribute('data-id')") == "P0003")
    await clean(page, "internal tree layout")
    urls.extend(x["url"] for x in page.network.values())
    await page.close()


# The lines of the tree: class, child and parents (data-kid, data-pa), couple (data-pair), start point, dash, tooltip.
LINKS = """[...document.querySelectorAll('#tree path.link')].map(p => { const m = p.getAttribute('d').match(/^M([-\\d.e]+),([-\\d.e]+)/);
    return {cls: p.getAttribute('class'), kid: p.getAttribute('data-kid'), kids: p.getAttribute('data-kids'), pa: p.getAttribute('data-pa'),
            pair: p.getAttribute('data-pair'), x: +m[1], y: +m[2], dash: getComputedStyle(p).strokeDasharray,
            tip: (p.querySelector('title') || {}).textContent || ''}; })"""
TREE_LIVING = ["Nora", "Pia", "Rolf", "Sina", "Kernbeisser"]


def overlaps(pos: dict, width: float) -> list:
    """Pairs of boxes in one row that are closer than a box is wide."""
    rows = {}
    for i, (x, y) in pos.items():
        rows.setdefault(round(y), []).append((x, i))
    return [(a[1], c[1]) for xs in rows.values() for a, c in zip(sorted(xs), sorted(xs)[1:]) if c[0] - a[0] < width]


def link_to(links: list, kid: str, pa: str | None = None) -> dict | None:
    return next((x for x in links if x["kid"] == kid and (pa is None or x["pa"] == pa)), None)


def stem_of(links: list, kid: str) -> dict | None:
    """The stem a child's line hangs from: it starts at the couple's point and carries the child in data-kids."""
    return next((x for x in links if "stem" in x["cls"].split() and kid in (x["kids"] or "").split(",")), None)


# Geometry of the drawn tree, checked in the page: the boxes, every line as straight pieces, the couple marks.
# Returns the problems found:
# - a partner line runs through the box of a third person at the height of the boxes, or does not reach both
#   partners (a mark between two partners on such a line looks like a couple of those two);
# - a couple's mark is farther than 9 px from its own partner line or has a box between itself and that partner;
# - two lines run on top of each other with different dashes (a dotted line on a solid one looks like a second
#   parent pair);
# - the stem of one couple's children crosses the bar of another couple's children, or the bars of two couples run
#   on top of each other (the children would seem to belong to the wrong couple);
# - any upright piece of one family's lines (a stem, a leg, a sibling's line, a partner line) crosses a level piece
#   of another family's lines.
GEOM = """(() => {
  const boxes = [...document.querySelectorAll('#tree g.node')].map(g => {
    const t = g.getAttribute('transform').match(/translate\\(([-\\d.e]+),([-\\d.e]+)\\)/), r = g.querySelector('rect');
    return {id: g.getAttribute('data-id'), x0: +t[1], y0: +t[2], x1: +t[1] + +r.getAttribute('width'), y1: +t[2] + +r.getAttribute('height')};
  });
  const segs = p => { const out = []; let x = 0, y = 0;
    for (const [, c, a] of p.getAttribute('d').matchAll(/([MHV])([^MHV]+)/g)) {
      if (c === 'M') { [x, y] = a.split(',').map(Number); continue; }
      const n = +a, s = c === 'H' ? {x0: Math.min(x, n), x1: Math.max(x, n), y0: y, y1: y} : {x0: x, x1: x, y0: Math.min(y, n), y1: Math.max(y, n)};
      if (c === 'H') x = n; else y = n;
      out.push(s);
    }
    return out; };
  const lines = [...document.querySelectorAll('#tree path.link')].map(p => ({p, cls: p.getAttribute('class').split(' '),
    pa: p.getAttribute('data-pa'), pair: p.getAttribute('data-pair'), dash: getComputedStyle(p).strokeDasharray, segs: segs(p)}));
  const problems = [], box = id => boxes.find(b => b.id === id);
  const near = (s, x, y) => Math.hypot(Math.max(s.x0 - x, 0, x - s.x1), Math.max(s.y0 - y, 0, y - s.y1));
  const touches = (s, b) => s.x1 >= b.x0 - 1 && s.x0 <= b.x1 + 1 && s.y1 >= b.y0 - 1 && s.y0 <= b.y1 + 1;
  for (const l of lines.filter(l => l.pair)) {
    const ids = l.pair.split('+');
    for (const s of l.segs) for (const b of boxes) {
      if (ids.includes(b.id) || s.y0 !== s.y1 || s.y0 <= b.y0 || s.y0 >= b.y1) continue;
      if (s.x0 < b.x1 - 1 && s.x1 > b.x0 + 1) problems.push(`line ${l.pair} runs through the box of ${b.id}`);
    }
    for (const id of ids) if (!l.segs.some(s => touches(s, box(id)))) problems.push(`line ${l.pair} does not reach ${id}`);
  }
  for (const t of document.querySelectorAll('#tree text.famlabel')) {
    const pair = t.getAttribute('data-pair'), mx = +t.getAttribute('x'), my = +t.getAttribute('y') + 6;
    const own = lines.filter(l => l.pair === pair);
    if (!own.length) continue;  // an ancestor couple: its mark sits on the bar of the child's line
    const d = Math.min(...own.flatMap(l => l.segs.map(s => near(s, mx, my))));
    if (d > 9) problems.push(`mark of ${pair} is ${d.toFixed(0)} px away from its line`);
    const ids = pair.split('+'), row = boxes.filter(b => b.y0 < my && my < b.y1);
    const partner = row.filter(b => ids.includes(b.id)).sort((a, b) => Math.abs((a.x0 + a.x1) / 2 - mx) - Math.abs((b.x0 + b.x1) / 2 - mx))[0];
    if (partner) {
      const lo = Math.min(mx, partner.x0), hi = Math.max(mx, partner.x1);
      const between = row.filter(b => b !== partner && b.x0 > lo && b.x1 < hi && !(b.x0 < mx && mx < b.x1));
      if (between.length) problems.push(`mark of ${pair} has ${between.map(b => b.id).join(',')} between itself and ${partner.id}`);
    }
  }
  const all = lines.flatMap(l => l.segs.map(s => ({...s, l})));
  for (let i = 0; i < all.length; i++) for (let j = i + 1; j < all.length; j++) {
    const a = all[i], b = all[j];
    if (a.l.dash === b.l.dash) continue;
    const hor = a.y0 === a.y1 && b.y0 === b.y1 && a.y0 === b.y0 && Math.min(a.x1, b.x1) - Math.max(a.x0, b.x0) > 1;
    const ver = a.x0 === a.x1 && b.x0 === b.x1 && a.x0 === b.x0 && Math.min(a.y1, b.y1) - Math.max(a.y0, b.y0) > 1;
    if (hor || ver) problems.push(`lines of ${a.l.pa || a.l.pair} and ${b.l.pa || b.l.pair} run on top of each other, dashed ${a.l.dash} and ${b.l.dash}`);
  }
  const stems = lines.filter(l => l.cls.includes('stem')), bars = lines.filter(l => l.cls.includes('bar'));
  for (const st of stems) for (const s of st.segs) for (const b of bars) {
    if (b.pa === st.pa) continue;
    for (const t of b.segs) if (t.y0 > s.y0 + 1 && t.y0 < s.y1 - 1 && t.x0 < s.x0 - 1 && s.x0 + 1 < t.x1) problems.push(`stem of ${st.pa} crosses the bar of ${b.pa}`);
  }
  for (const a of bars) for (const b of bars) {
    if (a.pa >= b.pa) continue;
    for (const s of a.segs) for (const t of b.segs) {
      if (s.y0 === t.y0 && Math.min(s.x1, t.x1) - Math.max(s.x0, t.x0) > 1) problems.push(`bars of ${a.pa} and ${b.pa} run on top of each other`);
    }
  }
  const kin = lines.filter(l => l.pa || l.pair), key = l => l.pa || l.pair;
  for (const a of kin) for (const s of a.segs) {
    if (s.y0 !== s.y1) continue;
    for (const b of kin) {
      if (b === a || key(b) === key(a)) continue;
      for (const v of b.segs) {
        if (v.x0 === v.x1 && v.x0 > s.x0 + 1 && v.x0 < s.x1 - 1 && s.y0 > v.y0 + 1 && s.y0 < v.y1 - 1) problems.push(`line of ${key(b)} crosses the line of ${key(a)}`);
      }
    }
  }
  return [...new Set(problems)];
})()"""


async def tree_partners(b, base: str, urls: list) -> None:
    """Every partner of every shown person, couple marks, implicit couples, hypotheses and half siblings."""
    page = await b.page()
    await page.size(1600, 1000)
    ids = "[...document.querySelectorAll('#tree g.node')].map(g => g.getAttribute('data-id'))"
    async with page.failing("tree-partners"):
        await page.open(base + "/index.html", ready="document.querySelectorAll('#tree g.node').length >= 3")
        width = await page.js("+document.querySelector('#tree g.node rect').getAttribute('width')")
        height = await page.js("+document.querySelector('#tree g.node rect').getAttribute('height')")
        pos = await page.js(NODES)
        c = {i: (x + width / 2, y + height / 2) for i, (x, y) in pos.items()}  # box centres
        links = await page.js(LINKS)
        r.check("tree: the focus person P0010 shows both wives, one on each side",
                c["P0030"][1] == c["P0031"][1] == c["P0010"][1] and c["P0030"][0] > c["P0010"][0] > c["P0031"][0], str(c))
        r.check("tree: an ancestor's other partners stand in its row on the father's side, first one nearest",
                c["P0004"][0] < c["P0003"][0] < c["P0001"][0] and c["P0003"][1] == c["P0001"][1] == c["P0004"][1], str(c))
        r.check("tree: the co-parent is not repeated as an ancestor's partner",
                not [x for x in links if x["pair"] == "P0001+P0002"], str([x["pair"] for x in links if x["pair"]]))
        r.check("tree: a grandmother's other husbands stand on the mother's side, in the order the couples began",
                c["P0021"][0] < c["P0023"][0] < c["P0022"][0] and c["P0022"][1] == c["P0021"][1], str(c))
        r.check("tree: a child's partner stands beside the child",
                c["P0042"][1] == c["P0040"][1] and abs(c["P0042"][0] - c["P0040"][0]) < 2 * width, str(c))
        karl = next((x for x in links if x["pair"] == "P0040+P0042"), None)
        r.check("tree: a partnership is drawn as one, marked ⚯", karl is not None and "partnership" in karl["cls"]
                and await page.js("[...document.querySelectorAll('#tree .famlabel')].some(t => t.firstChild.textContent === '⚯')"), str(karl))
        nora = stem_of(links, "P0050")
        r.check("tree: a grandchild hangs from the couple", nora is not None and nora["pa"] == "P0040,P0042"
                and c["P0040"][0] < nora["x"] < c["P0042"][0] and link_to(links, "P0050", "P0040,P0042") is not None, str(nora))
        olaf = next((x for x in links if x["pair"] == "P0041+P0043"), None)
        r.check("tree: co-parents without a family file are drawn as a couple of unknown kind, dashed",
                olaf is not None and "implicit" in olaf["cls"] and "unknown" in olaf["cls"] and olaf["dash"] != "none", str(olaf))
        r.check("tree: the implicit couple's mark names the missing family file",
                "no family file" in await page.js("""[...document.querySelectorAll('#tree .famlabel title')].map(t => t.textContent).join('|')"""))
        hypo = link_to(links, "P0001", "P0020")
        r.check("tree: a hypothetical parent link is dotted and says so",
                hypo is not None and "hypo" in hypo["cls"] and hypo["dash"] not in ("none", "") and "hypothesis" in hypo["tip"]
                and "parish register" in hypo["tip"], str(hypo))
        sure = link_to(links, "P0001", "P0021")
        r.check("tree: a proven parent link stays solid", sure is not None and "hypo" not in sure["cls"] and sure["dash"] == "none", str(sure))
        r.check("tree: no two boxes overlap", not overlaps(pos, width), str(overlaps(pos, width)))
        r.check("tree: the legend explains the marks and lines", await page.js("document.querySelectorAll('#tree-legend li').length") == 5)

        # Half siblings hang from the couple they descend from, full siblings from the parents' line.
        await click(page, "#tree g.tog[data-id='P0010'][data-dir='left']")
        await page.until(f"{ids}.includes('P0011')", "the siblings button does not show the siblings")
        pos = await page.js(NODES)
        c = {i: (x + width / 2, y + height / 2) for i, (x, y) in pos.items()}
        links = await page.js(LINKS)
        for kid, pa in (("P0011", "P0001,P0003"), ("P0012", "P0001,P0004"), ("P0013", "P0001,P0004"),
                        ("P0014", "P0002,P0005"), ("P0015", "P0002,P0005")):
            x = stem_of(links, kid)
            a, b2 = pa.split(",")
            lo, hi = sorted((c[a][0], c[b2][0]))
            r.check(f"tree: half sibling {kid} hangs from the couple {pa}",
                    x is not None and x["pa"] == pa and "half" in x["cls"] and lo < x["x"] < hi and x["y"] == c[a][1], str(x))
        full = link_to(links, "P0017")
        r.check("tree: a full sibling hangs from both parents", full is not None and "sib" in full["cls"] and full["pa"] == "P0001,P0002", str(full))
        r.check("tree: paternal half siblings stand left, maternal ones right",
                max(c[k][0] for k in ("P0011", "P0012", "P0013")) < c["P0010"][0] < min(c[k][0] for k in ("P0014", "P0015"))
                and c["P0012"][0] < c["P0013"][0], str(c))
        r.check("tree: the child of a social parent is no sibling", "P0016" not in pos, str(sorted(pos)))
        r.check("tree: siblings overlap no box", not overlaps(pos, width), str(overlaps(pos, width)))

        # Everything open: the siblings of an ancestor follow the same rule.
        await page.js("document.getElementById('tree-expand').click()")
        await page.until(f"{ids}.includes('P0026')", "expand does not show the ancestor's half siblings")
        pos = await page.js(NODES)
        c = {i: (x + width / 2, y + height / 2) for i, (x, y) in pos.items()}
        links = await page.js(LINKS)
        for kid, pa in (("P0026", "P0021,P0022"), ("P0024", "P0021,P0023")):
            x = stem_of(links, kid)
            a, b2 = pa.split(",")
            lo, hi = sorted((c[a][0], c[b2][0]))
            r.check(f"tree: the ancestor's half sibling {kid} hangs from {pa}", x is not None and x["pa"] == pa and lo < x["x"] < hi, str(x))
        anna = link_to(links, "P0025")
        r.check("tree: the ancestor's full sibling hangs from both parents", anna is not None and "sib" in anna["cls"], str(anna))
        r.check("tree: everything open, no two boxes overlap", not overlaps(pos, width), str(overlaps(pos, width)))
    await clean(page, "tree partners")
    urls.extend(x["url"] for x in page.network.values())
    await page.close()


async def tree_families(b, base: str, urls: list) -> None:
    """A person with several partners: each couple's mark at its own partner, children grouped under their couple,
    a hypothetical parent link as one uncertain leg, never as a second line on top of a proven one."""
    page = await b.page()
    await page.size(1600, 1000)
    focus = "document.querySelector('#tree g.node.focus').getAttribute('data-id')"

    async def show(pid: str) -> tuple[dict, list]:
        await page.js(f"location.hash = '#{pid}'")
        await page.until(f"{focus} === '{pid}'", f"the tree does not move to {pid}")
        width = await page.js("+document.querySelector('#tree g.node rect').getAttribute('width')")
        height = await page.js("+document.querySelector('#tree g.node rect').getAttribute('height')")
        c = {i: (x + width / 2, y + height / 2) for i, (x, y) in (await page.js(NODES)).items()}
        return c, await page.js(LINKS)

    async with page.failing("tree-families"):
        await page.open(base + "/index.html", ready="document.querySelectorAll('#tree g.node').length >= 3")
        # Arno (P0001): Xenia (no family kind, child 1942), Berit (partnership, children 1950/1952), Yvonne
        # (marriage, children 1956/1958); his father link is a hypothesis.
        c, links = await show("P0001")
        r.check("families: partners alternate right and left in the order the couples began",
                c["P0002"][0] < c["P0001"][0] < c["P0003"][0] < c["P0004"][0], str(c))
        problems = await page.js(GEOM)
        r.check("families: every mark at its own partner, no line through a third box, no double line, no crossing",
                not problems, "; ".join(problems))
        lane = next((x for x in links if x["pair"] == "P0001+P0004"), None)
        r.check("families: the line to a partner beyond another one starts at the person's box, above the row",
                lane is not None and "lane" in lane["cls"] and lane["y"] < c["P0001"][1] and abs(lane["x"] - c["P0001"][0]) < 100, str(lane))
        groups = [("P0001,P0002", ["P0010", "P0017"]), ("P0001,P0003", ["P0011"]), ("P0001,P0004", ["P0012", "P0013"])]
        for pa, kids in groups:
            st = next((x for x in links if "stem" in x["cls"].split() and x["pa"] == pa), None)
            legs = [link_to(links, k, pa) for k in kids]
            xs = [c[k][0] for k in kids]
            r.check(f"families: the children of {pa} hang from one stem, oldest first, as a block under it",
                    st is not None and all(legs) and xs == sorted(xs) and set((st["kids"] or "").split(",")) == set(kids)
                    and min(xs) - 98 < st["x"] < max(xs) + 98, f"{st} {xs}")
        r.check("families: the groups stand in the order of the partners",
                max(c[k][0] for k in ("P0010", "P0017")) < c["P0011"][0] < min(c[k][0] for k in ("P0012", "P0013")), str(c))
        stems = [x for x in links if x["kid"] == "P0001" and "stem" in x["cls"].split()]
        otto, rosa = link_to(links, "P0001", "P0020"), link_to(links, "P0001", "P0021")
        r.check("families: one solid stem to the parents, a dotted leg only to the hypothetical father",
                len(stems) == 1 and stems[0]["dash"] == "none" and otto is not None and otto["dash"] != "none"
                and rosa is not None and rosa["dash"] == "none", str(stems + [otto, rosa]))

        # Otto (P0020): Arno is his child by hypothesis, Anna for sure; both with Rosa.
        c, links = await show("P0020")
        problems = await page.js(GEOM)
        r.check("families: a hypothetical and a proven child of one couple draw no double line", not problems, "; ".join(problems))
        st = [x for x in links if "stem" in x["cls"].split() and x["pa"] == "P0020,P0021"]
        arno, anna = link_to(links, "P0001", "P0020,P0021"), link_to(links, "P0025", "P0020,P0021")
        r.check("families: one solid stem, the hypothetical child's leg dotted with its note, the proven one solid",
                len(st) == 1 and st[0]["dash"] == "none" and arno is not None and arno["dash"] != "none"
                and "parish register" in arno["tip"] and anna is not None and anna["dash"] == "none", str(st + [arno, anna]))

        # Rosa (P0021), a woman with three partners: Otto (implicit, 1920), Viktor (1930), Paul (1935).
        c, links = await show("P0021")
        r.check("families: a woman's partners alternate the same way", c["P0023"][0] < c["P0021"][0] < c["P0020"][0] < c["P0022"][0], str(c))
        problems = await page.js(GEOM)
        r.check("families: a woman with three partners, no mark between two partners, no double line", not problems, "; ".join(problems))
        r.check("families: her children stand in the order of the partners",
                c["P0024"][0] < min(c["P0001"][0], c["P0025"][0]) and max(c["P0001"][0], c["P0025"][0]) < c["P0026"][0], str(c))

        # Quentin (P0060): one child each with Ute and Vera, three whose other parent is unknown.
        c, links = await show("P0060")
        problems = await page.js(GEOM)
        r.check("families: children of an unknown other parent, a group under the person between the couples' groups",
                c["P0064"][0] < c["P0065"][0] < c["P0066"][0] < c["P0067"][0] < c["P0063"][0] and not problems,
                f"{c} {problems}")
        own = next((x for x in links if "stem" in x["cls"].split() and x["pa"] == "P0060"), None)
        r.check("families: their stem starts below the person", own is not None and own["x"] == c["P0060"][0]
                and own["y"] > c["P0060"][1] and set((own["kids"] or "").split(",")) == {"P0065", "P0066", "P0067"}, str(own))

        # One partner, the focus being that partner's second one, and no partner at all.
        for pid, pairs in (("P0004", {"P0001+P0004"}), ("P0040", {"P0040+P0042"}), ("P0025", set())):
            c, links = await show(pid)
            problems = await page.js(GEOM)
            got = {x["pair"] for x in links if x["pair"] and pid in x["pair"].split("+")}
            r.check(f"families: {pid} shows its own couples only, straight and clean",
                    got == pairs and not [x for x in links if "lane" in x["cls"].split() and pid in x["pair"].split("+")]
                    and not problems, f"{got} {problems}")

        # Everything open: siblings, half siblings and partner lanes together.
        await show("P0010")
        await page.js("document.getElementById('tree-expand').click()")
        await page.until("document.querySelector(\"#tree g.node[data-id='P0026']\")", "expand does not show the ancestor's siblings")
        problems = await page.js(GEOM)
        r.check("families: everything open, no mark between two partners, no double line, no crossing", not problems, "; ".join(problems))
    await clean(page, "tree families")
    urls.extend(x["url"] for x in page.network.values())
    await page.close()


async def tree_half_siblings(b, base: str, urls: list) -> None:
    """Half siblings stand under the couple they descend from, the parents stand as close as their ancestors allow,
    and the main line button shows the direct line only."""
    page = await b.page()
    await page.size(1600, 1000)
    ids = "[...document.querySelectorAll('#tree g.node')].map(g => g.getAttribute('data-id'))"
    focus = "document.querySelector('#tree g.node.focus').getAttribute('data-id')"

    async def view() -> tuple[dict, list, float]:
        width = await page.js("+document.querySelector('#tree g.node rect').getAttribute('width')")
        height = await page.js("+document.querySelector('#tree g.node rect').getAttribute('height')")
        pos = await page.js(NODES)
        return {i: (x + width / 2, y + height / 2) for i, (x, y) in pos.items()}, await page.js(LINKS), width

    async with page.failing("tree-half-siblings"):
        await page.open(base + "/index.html#P0075", ready="document.querySelectorAll('#tree g.node').length >= 3")
        await page.until(f"{focus} === 'P0075'", "the tree does not open on P0075")
        # Fabian (P0075), partner Greta: his father Vito has a child with Olga (nearer, no family file) and two with
        # Nadja (farther, married), his mother Mona one with an unknown father and two with Pavel. Vito's mother
        # Wanda has two more husbands.
        await click(page, "#tree g.tog[data-id='P0075'][data-dir='left']")
        await page.until(f"{ids}.includes('P0077')", "the siblings button does not show the half siblings")
        c, links, width = await view()
        r.check("half siblings: no two boxes overlap", not overlaps({k: (x - width / 2, y) for k, (x, y) in c.items()}, width),
                str(overlaps({k: (x - width / 2, y) for k, (x, y) in c.items()}, width)))
        problems = await page.js(GEOM)
        r.check("half siblings: no crossing lines, no line through a box, no double line", not problems, "; ".join(problems))
        for kids, pa in ((["P0077"], "P0070,P0072"), (["P0078", "P0079"], "P0070,P0071")):
            st = next((x for x in links if "stem" in x["cls"].split() and x["pa"] == pa), None)
            xs = [c[k][0] for k in kids]
            r.check(f"half siblings: the children of {pa} stand under their couple",
                    st is not None and min(xs) - width / 2 <= st["x"] <= max(xs) + width / 2, f"{st} {xs}")
        st = next((x for x in links if "stem" in x["cls"].split() and x["pa"] == "P0070,P0072"), None)
        r.check("half siblings: a lone child with room enough stands straight under its couple, no kink in the line",
                st is not None and abs(st["x"] - c["P0077"][0]) < 0.5, f"{st} {c['P0077']}")
        # Mona's lines start over Greta, so her children stand right beyond Greta: first the one whose father is
        # unknown (its line starts below Mona, nearer than the couple's), then those with Pavel.
        st = next((x for x in links if "stem" in x["cls"].split() and x["pa"] == "P0073"), None)
        r.check("half siblings: a child of an unknown other parent hangs from below that parent, as near as the partner beside the person allows",
                st is not None and st["x"] == c["P0073"][0] and st["y"] > c["P0073"][1] and c["P0086"][0] - c["P0076"][0] <= width + 20 + 20 + 1, f"{st} {c}")
        st = next((x for x in links if "stem" in x["cls"].split() and x["pa"] == "P0073,P0074"), None)
        r.check("half siblings: the children of P0073,P0074 follow right beyond",
                st is not None and st["x"] < c["P0080"][0] and c["P0080"][0] - c["P0086"][0] <= width + 20 + 20 + 1, f"{st} {c}")
        order = ["P0078", "P0079", "P0077", "P0075", "P0076", "P0086", "P0080", "P0081"]
        r.check("half siblings: in the order of their couples, oldest first, paternal left and maternal right",
                [c[k][0] for k in order] == sorted(c[k][0] for k in order), str({k: c[k][0] for k in order}))
        # Wanda's other husbands stand right of her, above the gap between Vito and Mona; nothing of Mona's line
        # needs that room, so Mona moves in under them instead of standing right of everything of Vito's line.
        r.check("half siblings: the mother stands beside the father, under the grandmother's other husband",
                c["P0073"][0] - c["P0070"][0] < 1.5 * (width + 20) and abs(c["P0073"][0] - c["P0084"][0]) < width, str(c))
        r.check("half siblings: the father's line up to his mother keeps a box gap from the mother's box",
                c["P0073"][0] - width / 2 - c["P0083"][0] >= 20 - 0.5, str(c))

        # Everything open: the same holds.
        await page.js("document.getElementById('tree-expand').click()")
        await page.until(f"{ids}.includes('P0071') && {ids}.includes('P0080')", "expand does not show everything")
        c, links, width = await view()
        problems = await page.js(GEOM)
        r.check("half siblings: everything open, no crossing lines, no overlap",
                not problems and not overlaps({k: (x - width / 2, y) for k, (x, y) in c.items()}, width), "; ".join(problems))

    async with page.failing("tree-main-line"):
        # Main line: every ancestor and descendant, no siblings, no ancestor's other partner; the side button of an
        # ancestor still opens its partners and siblings.
        await page.js("location.hash = '#P0010'")
        await page.until(f"{focus} === 'P0010'", "the tree does not move to P0010")
        r.check("main line: the button is there and says what it does",
                "Main line" in await page.js("document.getElementById('tree-mainline').getAttribute('aria-label')"))
        await page.js("document.getElementById('tree-mainline').click()")
        await page.until(f"{ids}.includes('P0050')", "the main line button does not open the descendants")
        shown = set(await page.js(ids))
        line = {"P0010", "P0001", "P0002", "P0020", "P0021", "P0030", "P0031", "P0040", "P0041", "P0042", "P0043", "P0050", "P0051"}
        others = {"P0003", "P0004", "P0005", "P0022", "P0023", "P0011", "P0012", "P0013", "P0014", "P0015", "P0017", "P0024", "P0025", "P0026"}
        r.check("main line: all ancestors and descendants with the focus person's and the descendants' partners",
                line <= shown, str(sorted(line - shown)))
        r.check("main line: no siblings, no half siblings, no other partner of an ancestor", not (others & shown), str(sorted(others & shown)))
        problems = await page.js(GEOM)
        r.check("main line: the lines stay clean", not problems, "; ".join(problems))
        side = "#tree g.tog[data-id='P0001'][data-dir='left']"
        r.check("main line: an ancestor with hidden partners has a side button that says so",
                "partners" in (await page.js(f"document.querySelector(\"{side}\").getAttribute('aria-label')") or ""))
        await click(page, side)
        await page.until(f"{ids}.includes('P0003')", "the side button does not show the ancestor's partners")
        shown = set(await page.js(ids))
        r.check("main line: the side button opens that ancestor's partners and siblings, no one else's",
                {"P0003", "P0004", "P0024", "P0025", "P0026"} <= shown and not ({"P0022", "P0023", "P0005", "P0011"} & shown), str(sorted(shown)))
        await page.js("document.getElementById('tree-expand').click()")
        await page.until(f"{ids}.includes('P0022')", "expand does not leave the main line mode")
        r.check("main line: expand shows every partner again", {"P0005", "P0022", "P0023"} <= set(await page.js(ids)))
        await page.js("document.getElementById('tree-mainline').click()")
        await page.until(f"!{ids}.includes('P0022')", "the main line button does not hide the other partners")
        await page.js("document.getElementById('tree-collapse').click()")
        await page.js("document.getElementById('tree-up').value = '3'; document.getElementById('tree-up').dispatchEvent(new Event('change'))")
        await page.until(f"{ids}.includes('P0020')", "the generation setting does not open the ancestors")
        r.check("main line: collapse leaves the mode, the ancestors' partners come back", "P0022" in await page.js(ids), str(await page.js(ids)))
    await clean(page, "tree half siblings and main line")
    urls.extend(x["url"] for x in page.network.values())
    await page.close()


async def tree_partners_public(b, base: str, urls: list) -> None:
    """The public edition: no private couple comes back, no couple of two hidden persons, no living name."""
    page = await b.page()
    await page.size(1600, 1000)
    async with page.failing("tree-partners-public"):
        await page.open(base + "/index.html", ready="document.querySelectorAll('#tree g.node').length >= 3")
        await page.js("document.getElementById('tree-expand').click()")
        await page.until("document.querySelector(\"#tree g.node[data-id='P0024']\")", "expand does not show the ancestor's siblings")
        links = await page.js(LINKS)
        pairs = {x["pair"] for x in links if x["pair"]}
        r.check("public tree: a couple whose family is private is not drawn", "P0021+P0023" not in pairs, str(sorted(pairs)))
        r.check("public tree: the other partners still are", {"P0021+P0022", "P0001+P0003", "P0001+P0004"} <= pairs, str(sorted(pairs)))
        r.check("public tree: no couple of two hidden persons", "P0051+P0052" not in pairs, str(sorted(pairs)))
        walter = link_to(links, "P0024")
        r.check("public tree: the child of a private couple hangs from the visible parent alone", walter is not None and walter["pa"] == "P0021", str(walter))
        dom = await page.js("document.documentElement.outerHTML")
        r.check("public tree: no living person's name in the DOM", not [n for n in TREE_LIVING if n in dom], str([n for n in TREE_LIVING if n in dom]))
    await clean(page, "public tree partners")
    urls.extend(x["url"] for x in page.network.values())
    await page.close()


async def internal_lightbox(b, base: str, urls: list) -> None:
    page = await b.page()
    await page.size(1280, 900)
    async with page.failing("intern-lightbox"):
        await page.open(base + "/Q0003.html", ready="document.querySelectorAll('a.lb').length >= 2")
        r.check("lightbox is closed at first", await page.js("document.getElementById('lightbox').hidden") is True)
        await click(page, "a.lb")
        await page.until("!document.getElementById('lightbox').hidden", "a click on an image does not open the lightbox")
        await page.until("(() => { const i = document.querySelector('#lightbox img'); return i.complete && i.naturalWidth > 0; })()",
                         "the lightbox image does not load")
        first = await page.js("document.querySelector('#lightbox img').getAttribute('src')")
        await click(page, "#lightbox .lb-next")
        await page.until(f"document.querySelector('#lightbox img').getAttribute('src') !== {first!r}",
                         "the next button keeps the same image")
        await page.key("Escape")
        await page.until("document.getElementById('lightbox').hidden", "Escape does not close the lightbox")
        r.check("Escape closes the lightbox", True)
    await clean(page, "lightbox")
    urls.extend(x["url"] for x in page.network.values())
    await page.close()


async def public_tree(b, base: str, urls: list) -> None:
    page = await b.page()
    await page.size(1280, 900)
    async with page.failing("public-tree"):
        await page.open(base + "/index.html", ready="document.querySelectorAll('#tree g.node').length >= 3")
        r.check("public tree starts at root_person P0005",
                await page.js("document.querySelector('#tree g.node.focus').getAttribute('data-id')") == "P0005")
        titles = await page.js("[...document.querySelectorAll('#tree g.node')].map(g => g.textContent)")
        r.check("living people show up as a placeholder", any("Lebende Person" in t for t in titles), str(titles))
        dom = await page.js("document.documentElement.outerHTML")
        leaked = [n for n in LIVING if n in dom]
        r.check("no living person's name in the DOM of the public start page", not leaked, str(leaked))
        await type_into(page, "#tree-search", "gertrud")
        await page.until("!document.getElementById('tree-results').hidden", "the public search finds nobody")
        for name in ("Hannelore", "Jasper", "Mareike", "Wiebke"):
            await type_into(page, "#tree-search", name)  # the page reacts synchronously: the result is there at once
            r.check(f"public search does not find {name}", await page.js("document.getElementById('tree-results').hidden") is True)
        await click(page, "#tree g.node[data-id='P0003']")
        await page.until("document.querySelector('#tree g.node.focus').getAttribute('data-id') === 'P0003'",
                         "a click does not centre the person in the public edition")
        r.check("the public DOM stays free of living names after interaction",
                not [n for n in LIVING if n in await page.js("document.documentElement.outerHTML")])
    await clean(page, "public tree")
    urls.extend(x["url"] for x in page.network.values())
    await page.close()


MARKERS = "[...document.querySelectorAll('#map g.mk')].filter(g => g.getAttribute('visibility') === 'visible')"
WORLD_K = "+document.querySelector('#map g.world').getAttribute('transform').match(/scale\\(([-\\d.e]+)\\)/)[1]"
WORLD_XY = """(() => { const m = document.querySelector('#map g.world').getAttribute('transform').match(/translate\\(([-\\d.e]+) ([-\\d.e]+)\\)/);
    return [+m[1], +m[2]]; })()"""
HIDDEN_PLACES = ["Lindenau", "Ferndorf", "Hafenstadt"]


async def full_window(page, container: str, name: str) -> None:
    """The page fills the window: no header at rest, the content reaches the bottom edge, nothing scrolls."""
    box = await page.js(f"""(() => {{ const c = document.querySelector({container!r}).getBoundingClientRect(),
        h = document.querySelector('header.site'), hb = h.getBoundingClientRect(), t = document.querySelector('.topbar').getBoundingClientRect();
        return {{bottom: c.bottom, width: c.width, left: c.left, vh: innerHeight, vw: innerWidth, top: c.top, topbar: t.bottom,
                 headerShown: hb.right > 0 && getComputedStyle(h).visibility !== 'hidden',
                 scrollH: document.documentElement.scrollHeight, scrollW: document.documentElement.scrollWidth}}; }})()""")
    r.check(f"{name}: no navigation rail at rest", box["headerShown"] is False, str(box))
    r.check(f"{name}: the content spans the whole width", box["left"] == 0 and box["width"] == box["vw"], str(box))
    r.check(f"{name}: the content reaches the bottom of the window", abs(box["bottom"] - box["vh"]) <= 1, str(box))
    r.check(f"{name}: the page itself does not scroll", box["scrollH"] <= box["vh"] and box["scrollW"] <= box["vw"], str(box))
    r.check(f"{name}: the content starts below the compact top bar", box["top"] >= box["topbar"] - 1, str(box))


async def open_menu(page, name: str) -> None:
    await click(page, "#menu-btn")
    await page.until("document.body.classList.contains('nav-open')", "the menu button does not open the navigation")
    probe = """(() => { const a = document.querySelector('header.site nav a[href="people.html"]').getBoundingClientRect();
        return a.left >= 0 && a.right <= innerWidth && a.width > 0 && document.activeElement.closest('header.site') !== null; })()"""
    await page.until(probe, "the opened navigation is not in view or has no focus")  # it slides in, so wait for the end
    shown = await page.js(probe)
    r.check(f"{name}: the menu opens the navigation as an overlay with focus inside", shown is True)
    await page.key("Escape")
    await page.until("!document.body.classList.contains('nav-open')", "Escape does not close the navigation")
    r.check(f"{name}: Escape closes the navigation", await page.js("document.getElementById('menu-btn').getAttribute('aria-expanded')") == "false")


async def set_input(page, selector: str, value: str) -> None:
    """Set a field and fire the input event, as typing would (also for the range slider)."""
    await page.js(f"""(() => {{ const e = document.querySelector({selector!r}); e.value = {value!r};
        e.dispatchEvent(new Event('input', {{bubbles: true}})); }})()""")


WAYS = "[...document.querySelectorAll('#map g.way')].filter(g => g.getAttribute('visibility') === 'visible')"
YEAR = "document.getElementById('map-year').hidden ? null : +document.getElementById('map-year').textContent"
PLAY_IDLE = "document.getElementById('map-play').textContent === {idle!r}"


OPTS_OPEN = "document.getElementById('map-opts').open"


async def enter(page) -> None:
    """Enter as typed: a key event with its character, which is what activates a focused button."""
    for kind in ("keyDown", "keyUp"):
        await page.cmd("Input.dispatchKeyEvent", type=kind, key="Enter", code="Enter", windowsVirtualKeyCode=13, nativeVirtualKeyCode=13,
                       **({"text": "\r"} if kind == "keyDown" else {}))


async def open_filters(page) -> None:
    if not await page.js(OPTS_OPEN):
        await click(page, "#map-opts-sum")
        await page.until(OPTS_OPEN, "the Filter button does not open the panel")


async def close_filters(page) -> None:
    if await page.js(OPTS_OPEN):
        await click(page, "#map-opts-sum")
        await page.until(f"!{OPTS_OPEN}", "the Filter button does not close the panel")


BAR = """(() => { const bar = document.querySelector('.topbar'), kids = [...bar.children].filter(c => c.getBoundingClientRect().height > 0 && c.getBoundingClientRect().width > 0);
    const top = Math.min(...kids.map(c => c.getBoundingClientRect().top)), bot = Math.max(...kids.map(c => c.getBoundingClientRect().bottom));
    const rows = new Set(kids.map(c => Math.round(c.getBoundingClientRect().top / 8)));
    return {h: bar.getBoundingClientRect().height, content: bot - top, rows: rows.size, overflowX: document.documentElement.scrollWidth > innerWidth, n: kids.length,
            ids: kids.map(c => c.id || c.className)}; })()"""


async def map_bar_wide(page, ed: str) -> None:
    """The compact one-row bar with the filters collapsed over the map."""
    bar = await page.js(BAR)
    r.check(f"{ed} map: the bar is a single row under 60 px", bar["h"] < 60 and bar["rows"] == 1, str(bar))
    r.check(f"{ed} map: the filters start collapsed on a wide screen",
            await page.js(OPTS_OPEN) is False and await page.js("!document.querySelector('#map-filters .kind').checkVisibility()")
            and await page.js("document.getElementById('map-opts-sum').getAttribute('aria-expanded')") == "false")
    r.check(f"{ed} map: the bar holds play, slider, year, zoom, Filter and the notes",
            await page.js("""['map-play', 'map-slider', 'map-yearval', 'map-in', 'map-out', 'map-fit', 'map-opts-sum', 'map-hint-sum'].every(id => {
                const b = document.getElementById(id).getBoundingClientRect(); return b.width > 0 && b.height > 0 && b.bottom <= document.querySelector('.topbar').getBoundingClientRect().bottom + 1; })"""))
    r.check(f"{ed} map: the year display follows the slider",
            await page.js("document.getElementById('map-yearval').textContent === document.getElementById('map-slider').value"))
    map_top = await page.js("document.getElementById('map').getBoundingClientRect().top")
    await click(page, "#map-opts-sum")
    await page.until(OPTS_OPEN, "the Filter button does not open the panel")
    pan = await page.js("""(() => { const p = document.getElementById('map-filters').getBoundingClientRect(), m = document.getElementById('map').getBoundingClientRect();
        return {top: p.top, h: p.height, mapTop: m.top, mapH: m.height, vw: innerWidth, right: p.right, left: p.left}; })()""")
    r.check(f"{ed} map: the opened panel lies over the map and does not move it",
            pan["h"] > 40 and pan["top"] >= map_top - 2 and pan["mapTop"] == map_top and pan["left"] >= 0 and pan["right"] <= pan["vw"], str(pan))
    await page.until("document.getElementById('map-opts-sum').getAttribute('aria-expanded') === 'true'", "aria-expanded does not follow the open panel")
    r.check(f"{ed} map: aria-expanded follows the panel", True)
    r.check(f"{ed} map: the panel holds kinds, years, speed and the person search",
            await page.js("""['map-from', 'map-to', 'map-speed', 'map-person'].every(id => document.getElementById(id).getBoundingClientRect().height > 0)
                && document.querySelectorAll('#map-filters input[data-kind]').length === 5"""))
    await page.until("localStorage.getItem('kinfile.map.filters') === 'open'", "the open state is not stored")
    await page.open(await page.js("location.href"), ready="document.querySelectorAll('#map g.mk').length >= 1")
    r.check(f"{ed} map: the open panel is remembered after a reload", await page.js(OPTS_OPEN) is True)
    await page.key("Escape")
    await page.until(f"!{OPTS_OPEN}", "Escape does not close the panel")
    await page.until("document.getElementById('map-opts-sum').getAttribute('aria-expanded') === 'false'", "aria-expanded does not follow the closed panel")
    r.check(f"{ed} map: Escape closes the panel and stores it", await page.js("localStorage.getItem('kinfile.map.filters')") == "closed")
    await page.open(await page.js("location.href"), ready="document.querySelectorAll('#map g.mk').length >= 1")
    r.check(f"{ed} map: a closed panel stays closed after a reload", await page.js(OPTS_OPEN) is False)
    # Keyboard: the summary is reachable and Enter opens it.
    await page.js("document.getElementById('map-opts-sum').focus()")
    await enter(page)
    await page.until(OPTS_OPEN, "Enter on the focused Filter button does not open the panel")
    r.check(f"{ed} map: the Filter button works from the keyboard", True)
    await page.key("Escape")
    await page.until(f"!{OPTS_OPEN}", "Escape does not close the panel again")


async def map_hint(page, ed: str) -> None:
    """The notes (places without coordinates, places outside the view) sit behind one button."""
    r.check(f"{ed} map: the notes button names its number",
            await page.js("document.getElementById('map-hint-n').textContent.trim()") not in ("", "0")
            and await page.js("document.getElementById('map-hint').hidden") is False)
    r.check(f"{ed} map: the notes are not shown while closed",
            await page.js("!document.getElementById('map-note').checkVisibility()"))
    await click(page, "#map-hint-sum")
    await page.until("document.getElementById('map-hint').open", "the notes button does not open the notes")
    box = await page.js("""(() => { const b = document.querySelector('#map-hint .pop').getBoundingClientRect();
        return {l: b.left, r: b.right, w: b.width, h: b.height, vw: innerWidth}; })()""")
    r.check(f"{ed} map: the opened notes are readable and inside the window",
            box["w"] > 100 and box["h"] > 20 and box["l"] >= 0 and box["r"] <= box["vw"], str(box))
    await page.until("document.getElementById('map-hint-sum').getAttribute('aria-expanded') === 'true'", "aria-expanded does not follow the open notes")
    r.check(f"{ed} map: the notes name the places without coordinates", "1 " in await page.js("document.getElementById('map-note').textContent"))
    await page.key("Escape")
    await page.until("!document.getElementById('map-hint').open", "Escape does not close the notes")
    await page.js("document.getElementById('map-hint-sum').focus()")
    await enter(page)
    await page.until("document.getElementById('map-hint').open", "Enter on the focused notes button does not open them")
    r.check(f"{ed} map: the notes are reachable from the keyboard", True)
    await page.mouse("mousePressed", 5, 300, buttons=1)
    await page.mouse("mouseReleased", 5, 300)
    await page.until("!document.getElementById('map-hint').open", "a click elsewhere does not close the notes")
    r.check(f"{ed} map: a click elsewhere closes the notes", True)


async def map_animation(page, ed: str, public: bool, total: int) -> None:
    """Time animation, paths and person selection on the open map page (no filter set)."""
    await open_filters(page)
    await set_input(page, "#map-from", "")
    await set_input(page, "#map-to", "")
    await page.until(f"{MARKERS}.length === {total}", "clearing the year range does not bring the markers back")
    r.check(f"{ed} map: the animation controls are shown", await page.js("!document.getElementById('map-anim').hidden"))
    lo, hi = await page.js("[+document.getElementById('map-slider').min, +document.getElementById('map-slider').max]")
    r.check(f"{ed} map: the slider spans the years of the events", lo < hi and lo < 1900 and hi > 2000, f"{lo}..{hi}")
    r.check(f"{ed} map: no animation at rest, the year display is hidden", await page.js(YEAR) is None)

    # Scrubbing: markers appear as the year reaches their first event and stay.
    counts = []
    for y in (lo, 1930, 1960, hi):
        await set_input(page, "#map-slider", str(y))
        await page.until(f"{YEAR} === {y}", "the year display does not follow the slider")
        counts.append(await page.js(f"{MARKERS}.length"))
    r.check(f"{ed} map: markers appear with the years and stay", counts == sorted(counts) and counts[0] < counts[-1] == total, str(counts))
    r.check(f"{ed} map: the first year shows only the earliest places", counts[0] >= 1)

    # Play from a late year to the end; a pause in the middle stops the clock.
    idle = await page.js("document.getElementById('map-play').textContent")
    await page.js("(() => { const s = document.getElementById('map-speed'); s.value = '3'; s.dispatchEvent(new Event('change')); })()")
    await set_input(page, "#map-slider", str(hi - 60))
    await click(page, "#map-play")
    r.check(f"{ed} map: Play turns into Pause", await page.js("document.getElementById('map-play').textContent") != idle)
    await page.until(f"{YEAR} > {hi - 60}", "Play does not advance the year")
    await click(page, "#map-play")
    frozen = await page.js(YEAR)
    r.check(f"{ed} map: Pause stops the year", await page.js(PLAY_IDLE.format(idle=idle)) is True and frozen < hi)
    await click(page, "#map-play")
    await page.until(f"{YEAR} === {hi} && " + PLAY_IDLE.format(idle=idle), "Play does not run to the last year")
    r.check(f"{ed} map: at the end everything is shown", await page.js(f"{MARKERS}.length") == total)
    # Play from the end starts over at the first year.
    await click(page, "#map-play")
    await page.until(f"{YEAR} < {hi}", "Play at the end does not start over")
    await click(page, "#map-play")
    r.check(f"{ed} map: a new run starts at the first year", await page.js(YEAR) < 1950)
    await click(page, "#map-stop")
    r.check(f"{ed} map: Stop shows everything again", await page.js(YEAR) is None and await page.js(f"{MARKERS}.length") == total)

    # Reduced motion: Play jumps from event year to event year, nothing animates.
    await page.cmd("Emulation.setEmulatedMedia", features=[{"name": "prefers-reduced-motion", "value": "reduce"}])
    await page.js("(() => { window.__years = []; new MutationObserver(() => window.__years.push(+document.getElementById('map-year').textContent))"
                  ".observe(document.getElementById('map-year'), {childList: true, characterData: true, subtree: true}); })()")
    await set_input(page, "#map-slider", str(hi - 60))
    await page.js("window.__years = []")
    await click(page, "#map-play")
    await page.until(f"{YEAR} === {hi} && " + PLAY_IDLE.format(idle=idle), "Play with reduced motion does not finish")
    years = await page.js("window.__years")
    r.check(f"{ed} map: with reduced motion Play jumps between event years", 1 < len(years) < 20 and
            all(b - a > 1 for a, b in zip(years[1:], years[2:])), str(years))
    r.check(f"{ed} map: with reduced motion the markers do not pop",
            await page.js("getComputedStyle(document.querySelector('#map g.mk path')).animationName") == "none")
    await page.cmd("Emulation.setEmulatedMedia", features=[{"name": "prefers-reduced-motion", "value": "no-preference"}])
    await click(page, "#map-stop")

    # Paths: off by default, arrows appear with the switch, dashed for everyone.
    r.check(f"{ed} map: paths are off by default", await page.js("document.getElementById('map-ways').checked") is False
            and await page.js("document.querySelectorAll('#map g.way').length") == 0)
    await click(page, "#map-ways")
    await page.until("document.querySelectorAll('#map g.way').length > 0", "the paths switch draws no arrow")
    r.check(f"{ed} map: arrows for everyone are dashed with an open head",
            await page.js("""[...document.querySelectorAll('#map g.way.all')].every(g =>
                getComputedStyle(g.querySelector('.wl')).strokeDasharray !== 'none' && getComputedStyle(g.querySelector('.wh')).fill === 'none')"""))
    r.check(f"{ed} map: every arrow has a title naming the person and the move",
            await page.js("[...document.querySelectorAll('#map g.way title')].every(t => t.textContent.includes(' (') && t.textContent.includes(':'))"))
    # Through the animation an arrow shows only once the move is reached.
    await set_input(page, "#map-slider", str(lo))
    await page.until(f"{YEAR} === {lo} && document.querySelectorAll('#map g.way').length === 0", "arrows show before any move is reached")
    await set_input(page, "#map-slider", str(hi))
    await page.until("document.querySelectorAll('#map g.way').length > 0", "no arrow at the last year")
    await click(page, "#map-stop")

    # One person: solid, thick, filled head; the moves appear with the years.
    await type_into(page, "#map-person", "Emil Trautwein")
    await page.until("document.querySelectorAll('#map g.way.one').length === 3", "the person selection does not draw the three moves of the test person")
    r.check(f"{ed} map: only the chosen person's moves are drawn", await page.js("document.querySelectorAll('#map g.way.all').length") == 0)
    await close_filters(page)
    chip = await page.js("""(() => { const c = document.getElementById('map-chip'), b = c.getBoundingClientRect(), t = document.querySelector('.topbar').getBoundingClientRect();
        return {text: c.textContent, w: b.width, inBar: b.bottom <= t.bottom + 1, count: document.getElementById('map-fcount').textContent}; })()""")
    r.check(f"{ed} map: with a chosen person the bar shows a chip with the name, also with the panel closed",
            "Emil Trautwein" in chip["text"] and "✕" in chip["text"] and chip["w"] > 40 and chip["inBar"], str(chip))
    await click(page, "#map-chip")
    await page.until("document.querySelectorAll('#map g.way').length === 0", "the chip does not switch the paths off")
    r.check(f"{ed} map: the chip resets paths and person",
            await page.js("document.getElementById('map-chip').hidden") is True and await page.js("document.getElementById('map-ways').checked") is False
            and await page.js("document.getElementById('map-person').value") == "")
    await open_filters(page)
    await click(page, "#map-ways")
    await page.until("document.querySelectorAll('#map g.way.all').length > 0", "the paths switch draws no arrow")
    r.check(f"{ed} map: the chip also shows with paths on and no person",
            await page.js("(() => { const c = document.getElementById('map-chip'); return !c.hidden && c.getBoundingClientRect().width > 0 && !c.textContent.includes('Emil'); })()"))
    await type_into(page, "#map-person", "Emil Trautwein")
    await page.until("document.querySelectorAll('#map g.way.one').length === 3", "the person is not chosen again after the chip")
    r.check(f"{ed} map: the chosen person's arrows are solid with a filled head",
            await page.js("""[...document.querySelectorAll('#map g.way.one')].every(g =>
                getComputedStyle(g.querySelector('.wl')).strokeDasharray === 'none' && getComputedStyle(g.querySelector('.wh')).fill !== 'none')"""))
    for y, n in ((1919, 0), (1920, 1), (1925, 2), (1944, 3)):
        await set_input(page, "#map-slider", str(y))
        await page.until(f"{YEAR} === {y} && document.querySelectorAll('#map g.way.one').length === {n}", f"the moves up to {y} are not {n}")
    await click(page, "#map-stop")
    r.check(f"{ed} map: the clear button appears with a chosen person", await page.js("!document.getElementById('map-person-clear').hidden"))
    await click(page, "#map-person-clear")
    await page.until("document.querySelectorAll('#map g.way.one').length === 0 && document.querySelectorAll('#map g.way.all').length > 0", "clearing the person does not return to all paths")
    # The kind filter reaches the paths: without residence moves (and others) the test person has fewer.
    await type_into(page, "#map-person", "Emil Trautwein")
    await page.until("document.querySelectorAll('#map g.way.one').length === 3", "the person is not chosen again")
    await click(page, "input[data-kind='other']")
    await page.until("document.querySelectorAll('#map g.way.one').length === 2", "a filtered kind still counts in the paths")
    await click(page, "input[data-kind='other']")
    await page.until("document.querySelectorAll('#map g.way.one').length === 3", "the paths do not return with the kind")
    await click(page, "#map-person-clear")

    # A click in the marker panel shows that person's path.
    await close_filters(page)
    await click(page, "#map g.mk[aria-label^='Talheim']")
    await page.until("!document.getElementById('map-info').hidden", "the Talheim marker opens nothing")
    await click(page, "#map-info .wayb[aria-label*='Emil']")
    await page.until("document.querySelectorAll('#map g.way.one').length === 3", "the path button of the panel does not draw the path")
    r.check(f"{ed} map: the path button fills the person field", await page.js("document.getElementById('map-person').value") == "Emil Trautwein")
    await page.key("Escape")
    await open_filters(page)
    await click(page, "#map-ways")
    r.check(f"{ed} map: switching the paths off removes them and the choice",
            await page.js("document.querySelectorAll('#map g.way').length") == 0 and await page.js("document.getElementById('map-person').value") == "")
    # The person list names visible persons only.
    opts = await page.js("[...document.querySelectorAll('#map-people option')].map(o => o.value)")
    r.check(f"{ed} map: the person list is not empty", len(opts) >= 3 and "Emil Trautwein" in opts, str(opts))
    if public:
        r.check("public map: no hidden person in the person list or the paths",
                not [x for x in LIVING if any(x in o for o in opts)], str(opts))
        r.check("public map: the person of a hidden partnership has no path", not any("Klaus" in o for o in opts), str(opts))
    else:
        r.check("internal map: the person of a hidden partnership has a path", any("Klaus" in o for o in opts), str(opts))


async def map_page(b, base: str, urls: list, public: bool) -> None:
    ed = "public" if public else "internal"
    want = 4 if public else 7
    page = await b.page()
    await page.size(1280, 900)
    async with page.failing(f"{ed}-map"):
        await page.open(base + "/map.html", ready="document.querySelectorAll('#map g.mk').length >= 1")
        await full_window(page, "#map", f"{ed} map")
        await page.js("localStorage.clear()")
        await page.open(base + "/map.html", ready="document.querySelectorAll('#map g.mk').length >= 1")
        await map_bar_wide(page, ed)
        await map_hint(page, ed)
        n = await page.js(f"{MARKERS}.length")
        r.check(f"{ed} map draws {want} markers", n == want, str(n))
        inview = f"""(() => {{ const m = document.getElementById('map').getBoundingClientRect();
            return {MARKERS}.filter(g => {{ const b = g.getBoundingClientRect(); return b.left >= m.left && b.right <= m.right && b.top >= m.top && b.bottom <= m.bottom; }}).length; }})()"""
        r.check(f"{ed} map: the first view holds the main cluster and leaves the far-away place out", await page.js(inview) == want - 1, str(await page.js(inview)))
        k_first = await page.js(WORLD_K)
        r.check(f"{ed} map: a hint names the places outside the view", "1 " in await page.js("document.getElementById('map-outside').textContent")
                and await page.js("document.getElementById('map-all').hidden") is False)
        await open_filters(page)
        await click(page, "#map-all")
        await close_filters(page)
        r.check(f"{ed} map: 'show all' fits everything", await page.js(inview) == want and await page.js(WORLD_K) < k_first)
        onland = await page.js("""(() => { const lon = 151.21, lat = -33.87, W = 1000, sn = Math.sin(lat * Math.PI / 180);
            const x = (lon + 180) / 360 * W, y = (0.5 - Math.log((1 + sn) / (1 - sn)) / (4 * Math.PI)) * W;
            return document.querySelector('#map path.world-land').isPointInFill(new DOMPoint(x, y)); })()""")
        r.check(f"{ed} map: the far-away place lies on the world outline", onland is True)
        await click(page, "#map-fit")
        r.check(f"{ed} map: the fit button returns to the main cluster", await page.js(inview) == want - 1)
        note = await page.js("document.getElementById('map-note').textContent")
        r.check(f"{ed} map says how many places lack coordinates", "1 " in note and not await page.js("document.getElementById('map-note').hidden"), note)
        dom = await page.js("document.documentElement.outerHTML")
        if public:
            r.check("public map: no hidden person's place or name in the DOM",
                    not [x for x in HIDDEN_PLACES + LIVING if x in dom], str([x for x in HIDDEN_PLACES + LIVING if x in dom]))
        else:
            r.check("internal map: the places of living people are drawn", all(x in dom for x in HIDDEN_PLACES))

        # Zoom: buttons, wheel; fit goes back.
        k0 = await page.js(WORLD_K)
        await click(page, "#map-in")
        k1 = await page.js(WORLD_K)
        r.check(f"{ed} map: + zooms in", k1 > k0, f"{k0} -> {k1}")
        await click(page, "#map-out")
        r.check(f"{ed} map: - zooms out", await page.js(WORLD_K) < k1)
        r.check(f"{ed} map: the markers keep their size while zooming",
                await page.js("document.querySelector('#map g.mk path').getBoundingClientRect().width") < 60)
        box = await page.js("(() => { const b = document.getElementById('map').getBoundingClientRect(); return [b.left, b.top, b.width, b.height]; })()")
        cx, cy = box[0] + box[2] / 2, box[1] + box[3] / 2
        k2 = await page.js(WORLD_K)
        await page.cmd("Input.dispatchMouseEvent", type="mouseWheel", x=cx, y=cy, deltaX=0, deltaY=-300)
        await page.until(f"{WORLD_K} > {k2}", "the wheel does not zoom")
        r.check(f"{ed} map: the wheel zooms in", True)
        # Drag on empty ground moves the map.
        xy0 = await page.js(WORLD_XY)
        sx, sy = box[0] + 8, box[1] + box[3] - 8
        await page.mouse("mouseMoved", sx, sy)
        await page.mouse("mousePressed", sx, sy, buttons=1)
        await page.mouse("mouseMoved", sx + 60, sy - 40, buttons=1)
        await page.mouse("mouseReleased", sx + 60, sy - 40)
        xy1 = await page.js(WORLD_XY)
        r.check(f"{ed} map: dragging pans", abs(xy1[0] - xy0[0] - 60) < 2 and abs(xy1[1] - xy0[1] + 40) < 2, f"{xy0} -> {xy1}")
        await click(page, "#map-fit")
        r.check(f"{ed} map: the fit button shows the main cluster again", await page.js(inview) == want - 1)

        # A marker lists the persons and events with links.
        await click(page, "#map g.mk[aria-label^='Talheim']")
        await page.until("!document.getElementById('map-info').hidden", "a click on a marker opens nothing")
        links = await page.js("[...document.querySelectorAll('#map-info a')].map(a => a.getAttribute('href'))")
        r.check(f"{ed} map: the marker panel links the persons", bool(links) and all(x.endswith(".html") for x in links), str(links))
        head = await page.js("document.querySelector('#map-info h2').textContent")
        r.check(f"{ed} map: the panel names the place", head == "Talheim", head)
        if public:
            r.check("public map: the panel links no hidden person",
                    not [x for x in links if x[:5] in ("P0006", "P0007", "P0008", "P0011", "F0003", "F0004")], str(links))
        await page.key("Escape")
        await page.until("document.getElementById('map-info').hidden", "Escape does not close the panel")

        # Filters.
        await open_filters(page)
        r.check(f"{ed} map: no active filter shows no count", await page.js("document.getElementById('map-fcount').textContent") == "")
        total = await page.js(f"{MARKERS}.length")
        for kind in ("birth", "marriage", "death", "residence", "other"):
            await click(page, f"input[data-kind='{kind}']")
        r.check(f"{ed} map: without any event type there is no marker", await page.js(f"{MARKERS}.length") == 0)
        r.check(f"{ed} map: the Filter button counts the active filters", "1" in await page.js("document.getElementById('map-fcount').textContent"))
        await click(page, "input[data-kind='marriage']")
        mar = await page.js(f"{MARKERS}.length")
        r.check(f"{ed} map: the event type filter narrows the markers", 0 < mar < total, f"{mar} of {total}")
        await click(page, "input[data-kind='marriage']")
        for kind in ("birth", "marriage", "death", "residence", "other"):
            await click(page, f"input[data-kind='{kind}']")
        r.check(f"{ed} map: the filter can be undone", await page.js(f"{MARKERS}.length") == total)
        await type_into(page, "#map-from", "3000")
        await page.until(f"{MARKERS}.length === 0", "a year range after all events keeps markers")
        await type_into(page, "#map-from", "1940")
        await type_into(page, "#map-to", "1940")
        await page.until(f"{MARKERS}.length > 0 && {MARKERS}.length < {total}", "the year range 1940 to 1940 does not narrow the markers")
        r.check(f"{ed} map: the year range narrows the markers", True)
        r.check(f"{ed} map: the Filter button counts the year range too", "1" in await page.js("document.getElementById('map-fcount').textContent"))

        await map_animation(page, ed, public, total)

        await open_menu(page, f"{ed} map")
    await clean(page, f"{ed} map")
    urls.extend(x["url"] for x in page.network.values())

    async with page.failing(f"{ed}-map-narrow"):
        await page.size(360, 740)
        await page.open(base + "/map.html", ready="document.querySelectorAll('#map g.mk').length >= 1")
        await full_window(page, "#map", f"{ed} map on a narrow screen")
        r.check(f"{ed} map on a narrow screen: the map keeps room", await page.js("document.getElementById('map').getBoundingClientRect().height") > 480)
        await page.js("localStorage.clear()")
        await page.open(base + "/map.html", ready="document.querySelectorAll('#map g.mk').length >= 1")
        bar = await page.js(BAR)
        r.check(f"{ed} map on a narrow screen: the bar takes at most two rows and nothing overflows",
                bar["rows"] <= 2 and bar["h"] < 100 and not bar["overflowX"], str(bar))
        r.check(f"{ed} map on a narrow screen: the filters start collapsed",
                await page.js("!document.querySelector('#map-filters .kind').checkVisibility()")
                and await page.js("document.getElementById('map-opts-sum').getAttribute('aria-expanded')") == "false")
        r.check(f"{ed} map on a narrow screen: Menu, zoom, Filter and the notes share the first row",
                await page.js("""(() => { const ids = ['menu-btn', 'map-in', 'map-opts-sum', 'map-hint-sum'].map(i => document.getElementById(i).getBoundingClientRect());
                    return ids.every(b => b.width > 0 && Math.abs(b.top - ids[0].top) < 8 && b.right <= innerWidth); })()"""))
        await click(page, "#map-opts-sum")
        await page.until(OPTS_OPEN, "the Filter button does not open the panel on a narrow screen")
        pan = await page.js("""(() => { const p = document.getElementById('map-filters').getBoundingClientRect();
            return {l: p.left, r: p.right, h: p.height, vw: innerWidth, vh: innerHeight}; })()""")
        r.check(f"{ed} map on a narrow screen: the panel fits the window and lies over the map",
                pan["l"] >= 0 and pan["r"] <= pan["vw"] and 40 < pan["h"] < pan["vh"], str(pan))
        await page.key("Escape")
        await page.until(f"!{OPTS_OPEN}", "Escape does not close the panel on a narrow screen")
        await map_hint(page, f"{ed} narrow")
        await page.js("localStorage.clear()")
        await open_menu(page, f"{ed} map on a narrow screen")
    await clean(page, f"{ed} map narrow")
    urls.extend(x["url"] for x in page.network.values())
    await page.close()


async def full_tree_and_other_pages(b, base: str, urls: list) -> None:
    page = await b.page()
    for w, hgt in ((1280, 900), (360, 740)):
        await page.size(w, hgt)
        async with page.failing(f"tree-full-{w}"):
            await page.open(base + "/index.html", ready="document.querySelectorAll('#tree g.node').length >= 3")
            await full_window(page, "#tree", f"tree at {w}px")
            await open_menu(page, f"tree at {w}px")
        await clean(page, f"tree full {w}")
        urls.extend(x["url"] for x in page.network.values())
    async with page.failing("other-page"):
        await page.size(1280, 900)
        await page.open(base + "/people.html", ready="document.querySelector('table.sortable')")
        shown = await page.js("""(() => { const h = document.querySelector('header.site').getBoundingClientRect();
            return h.top >= 0 && h.height > 0 && h.width === innerWidth && !document.querySelector('.topbar'); })()""")
        r.check("other pages keep the header across the top", shown is True)
        r.check("other pages do not load the base map", await page.js("typeof window.KF_BASE") == "undefined")
    await clean(page, "other page")
    urls.extend(x["url"] for x in page.network.values())
    await page.close()


async def main() -> None:
    work = Path(tempfile.mkdtemp(prefix="kinfile-browser-"))
    try:
        intern, public, tree_intern, tree_public = build(work)
        urls: list[str] = []
        async with browser.launch() as b:
            await internal_tree_and_search(b, intern.as_uri(), urls)
            await internal_tree_layout(b, intern.as_uri(), urls)
            await internal_lightbox(b, intern.as_uri(), urls)
            await public_tree(b, public.as_uri(), urls)
            await full_tree_and_other_pages(b, intern.as_uri(), urls)
            await tree_partners(b, tree_intern.as_uri(), urls)
            await tree_families(b, tree_intern.as_uri(), urls)
            await tree_half_siblings(b, tree_intern.as_uri(), urls)
            await tree_partners_public(b, tree_public.as_uri(), urls)
            await map_page(b, intern.as_uri(), urls, False)
            await map_page(b, public.as_uri(), urls, True)
        foreign = sorted({u for u in urls if not u.startswith(LOCAL_SCHEMES)})
        r.check("every request goes to file://, none to a foreign origin", not foreign and bool(urls), str(foreign[:3]))
    finally:
        shutil.rmtree(work, ignore_errors=True)


try:
    asyncio.run(main())
except Exception as exc:  # noqa: BLE001 - a missing Chrome or a red wait is a failure, never a skip
    r.check("browser run completes", False, f"{type(exc).__name__}: {exc}")
sys.exit(r.done())

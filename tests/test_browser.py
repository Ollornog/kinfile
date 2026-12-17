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


def build(work: Path) -> tuple[Path, Path]:
    binary = work / "kinfile"
    subprocess.run(["go", "build", "-o", str(binary), "./cmd/kinfile"], cwd=ROOT, check=True)
    archive = work / "archive"
    shutil.copytree(ROOT / "testdata" / "archive", archive)
    subprocess.run([str(binary), "build", str(archive)], check=True, stdout=subprocess.DEVNULL)
    subprocess.run([str(binary), "build", str(archive), "--public"], check=True, stdout=subprocess.DEVNULL)
    return archive / "ausgabe" / "intern", archive / "ausgabe" / "oeffentlich"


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
        await page.key("Enter")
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
        await page.key("Enter")
        await page.until(f"!{ids}.includes('P0001')", "Enter on a round button does nothing")
        r.check("Enter on a round button toggles it and keeps the keyboard focus",
                await page.js("document.activeElement.getAttribute('data-id')") == "P0003")
    await clean(page, "internal tree layout")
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


async def map_page(b, base: str, urls: list, public: bool) -> None:
    ed = "public" if public else "internal"
    want = 4 if public else 7
    page = await b.page()
    await page.size(1280, 900)
    async with page.failing(f"{ed}-map"):
        await page.open(base + "/map.html", ready="document.querySelectorAll('#map g.mk').length >= 1")
        await full_window(page, "#map", f"{ed} map")
        r.check(f"{ed} map: the filters are open on a wide screen",
                await page.js("document.querySelector('#map-filters .kind').getBoundingClientRect().height") > 20)
        n = await page.js(f"{MARKERS}.length")
        r.check(f"{ed} map draws {want} markers", n == want, str(n))
        inview = f"""(() => {{ const m = document.getElementById('map').getBoundingClientRect();
            return {MARKERS}.filter(g => {{ const b = g.getBoundingClientRect(); return b.left >= m.left && b.right <= m.right && b.top >= m.top && b.bottom <= m.bottom; }}).length; }})()"""
        r.check(f"{ed} map: the first view holds the main cluster and leaves the far-away place out", await page.js(inview) == want - 1, str(await page.js(inview)))
        k_first = await page.js(WORLD_K)
        r.check(f"{ed} map: a hint names the places outside the view", "1 " in await page.js("document.getElementById('map-outside').textContent")
                and await page.js("document.getElementById('map-all').hidden") is False)
        await click(page, "#map-all")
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
        total = await page.js(f"{MARKERS}.length")
        for kind in ("birth", "marriage", "death", "residence", "other"):
            await click(page, f"input[data-kind='{kind}']")
        r.check(f"{ed} map: without any event type there is no marker", await page.js(f"{MARKERS}.length") == 0)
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

        await open_menu(page, f"{ed} map")
    await clean(page, f"{ed} map")
    urls.extend(x["url"] for x in page.network.values())

    async with page.failing(f"{ed}-map-narrow"):
        await page.size(360, 740)
        await page.open(base + "/map.html", ready="document.querySelectorAll('#map g.mk').length >= 1")
        await full_window(page, "#map", f"{ed} map on a narrow screen")
        r.check(f"{ed} map on a narrow screen: the map keeps room", await page.js("document.getElementById('map').getBoundingClientRect().height") > 480)
        r.check(f"{ed} map on a narrow screen: the filters start collapsed",
                await page.js("document.querySelector('#map-filters .kind').getBoundingClientRect().height") == 0
                and await page.js("document.getElementById('map-tools-toggle').getAttribute('aria-expanded')") == "false")
        await click(page, "#map-tools-toggle")
        r.check(f"{ed} map on a narrow screen: the toggle opens the filters",
                await page.js("document.querySelector('#map-filters .kind').getBoundingClientRect().height") > 20)
        await click(page, "#map-tools-toggle")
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
        intern, public = build(work)
        urls: list[str] = []
        async with browser.launch() as b:
            await internal_tree_and_search(b, intern.as_uri(), urls)
            await internal_tree_layout(b, intern.as_uri(), urls)
            await internal_lightbox(b, intern.as_uri(), urls)
            await public_tree(b, public.as_uri(), urls)
            await full_tree_and_other_pages(b, intern.as_uri(), urls)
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

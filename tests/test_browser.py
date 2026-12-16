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
        await type_into(page, "#tree-search", "gertrud zinnober")  # the birth name sits in the search key, not in the label
        await page.until("document.querySelectorAll('#tree-results button').length > 0", "the search finds nobody")
        r.check("search finds a person by name", "Gertrud" in await page.js("document.querySelector('#tree-results button').textContent"))
        await page.key("Enter")
        await page.until("document.querySelector('#tree g.node.focus').getAttribute('data-id') === 'P0004'",
                         "the search hit does not open the person")
        await click(page, "#tree-info a.button")
        await page.until("location.pathname.endsWith('/P0004.html')", "the link to the person's page leads elsewhere")
        await page.until("document.readyState === 'complete'")
    await clean(page, "internal tree and search")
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


async def main() -> None:
    work = Path(tempfile.mkdtemp(prefix="kinfile-browser-"))
    try:
        intern, public = build(work)
        urls: list[str] = []
        async with browser.launch() as b:
            await internal_tree_and_search(b, intern.as_uri(), urls)
            await internal_lightbox(b, intern.as_uri(), urls)
            await public_tree(b, public.as_uri(), urls)
        foreign = sorted({u for u in urls if not u.startswith(LOCAL_SCHEMES)})
        r.check("every request goes to file://, none to a foreign origin", not foreign and bool(urls), str(foreign[:3]))
    finally:
        shutil.rmtree(work, ignore_errors=True)


try:
    asyncio.run(main())
except Exception as exc:  # noqa: BLE001 - a missing Chrome or a red wait is a failure, never a skip
    r.check("browser run completes", False, f"{type(exc).__name__}: {exc}")
sys.exit(r.done())

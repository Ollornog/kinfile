"""Shared headless-Chrome driver for browser tests — the kit's browser variant (`repokit sync --browser`, todo @6cdedc).

This file is copied here by `repokit sync --browser` — do not edit by hand. Its Node twin is `browser.mjs`; both follow
the same rules, taken over from the Playwright evaluation (2026-12-04: the patterns, not the tool):

- **Wait for a state, never for a fixed time.** `Page.until(expr)` polls inside the page and survives navigations,
  `Page.open()` waits for a new, complete document (not for one load event, which may come before the listener or not
  at all), `Page.idle()` waits until no request of the current document is in flight. `pruefe_feste_pausen` keeps fixed
  sleeps out of the suites that use this driver (a negative check says so: `# negative-wait: <why>`).
- **A red wait says where it stood** (URL, readyState, requests in flight, page errors, machine load) and leaves a
  trail: screenshot, DOM, console and network as files in `BROWSER_TRAIL_DIR` (the CI uploads it as an artifact).
- **Chrome over `--remote-debugging-pipe`:** no port, no `DevToolsActivePort` race, no WebSocket library — stdlib only.
- **The Chrome comes from `CHROME` first and is read once before the timed start** (cold image disk, B-1/B-13).

Environment: CHROME, BROWSER_START_LIMIT_S (60), BROWSER_WAIT_LIMIT_S (30, only stops a hang), BROWSER_TRAIL_DIR,
BROWSER_CPU_SLOWDOWN (e.g. 4), BROWSER_LATENCY_MS (e.g. 200), BROWSER_LOAD_SAMPLE (tests only: "<load1> <cores>").

The answer limit of every DevTools command grows with the host's load: factor max(1, load1 / cores), at most
LOAD_CAP (S18: on a host at load 62 with 12 threads `Page.navigate` got no answer within 35 s). A command that still
gets no answer names load and factor, so a red under overload reads as one.

    from _kit import browser

    async def main():
        async with browser.launch() as b:
            page = await b.page()
            await page.open(base + "/", ready="document.querySelector('#list li')")
            async with page.failing("list shows the item"):
                assert await page.js("document.querySelector('#list li').textContent") == "one"
"""
from __future__ import annotations

import asyncio
import base64
import contextlib
import fcntl
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
import threading
import time

from .faelle import mit_fallzahl, zaehle_fall

#: Request types that stay open by design and never count as "in flight".
IGNORED_TYPES = frozenset({"EventSource", "WebSocket"})
#: Marks a sleep in a browser suite as a negative check ("nothing happens within …"), see `pruefe_feste_pausen`.
NEGATIVE_WAIT = "negative-wait:"
#: Highest factor for the answer limits under load: enough for an overloaded host, not a hung Chrome waiting forever.
LOAD_CAP = 4.0


def load_factor(env=None) -> tuple[float, float, int]:
    """(factor, load1, cores) for the answer limits: max(1, load1 / cores), at most LOAD_CAP. `BROWSER_LOAD_SAMPLE`
    ("<load1> <cores>") replaces the measurement in tests; without a load average the factor is 1."""
    env = os.environ if env is None else env
    sample = (env.get("BROWSER_LOAD_SAMPLE") or "").split()
    try:
        if len(sample) == 2:
            load, cores = float(sample[0]), int(sample[1])
        else:
            load, cores = os.getloadavg()[0], os.cpu_count() or 1
    except (OSError, ValueError):
        return 1.0, 0.0, os.cpu_count() or 1
    cores = max(1, cores)
    return min(LOAD_CAP, max(1.0, load / cores)), load, cores


def load_note(f: tuple[float, float, int]) -> str:
    return f"limit x{f[0]:.1f} for load {f[1]:.1f} on {f[2]} cores"


def _num(env, name: str, default: float) -> float:
    try:
        return float(env.get(name, "") or default)
    except ValueError:
        return default


def find_chrome(env=None) -> str:
    """The Chrome to run: `CHROME` (a path or a name on PATH) wins over `google-chrome`. A wrong `CHROME` stops the run
    instead of falling back to another Chrome, whose files may still be cold on the runner's disk."""
    env = os.environ if env is None else env
    want = (env.get("CHROME") or "").strip() or "google-chrome"
    found = want if "/" in want else shutil.which(want, path=env.get("PATH", ""))
    if found and os.path.isfile(found) and os.access(found, os.X_OK):
        return found
    raise RuntimeError(f"CHROME={want!r} is not an executable" if env.get("CHROME") else f"{want} is not an executable")


def _is_elf(path: str) -> bool:
    try:
        with open(path, "rb") as fh:
            return fh.read(4) == b"\x7fELF"
    except OSError:
        return False


def chrome_files(chrome: str) -> list[str]:
    """The files a Chrome start reads first: the real binary (found through the wrapper scripts in front of it), its
    siblings (paks, ICU data, V8 snapshot, bundled libraries) and the shared libraries `ldd` lists."""
    seen: set[str] = set()
    binary: list[str] = []

    def walk(path: str) -> None:
        real = os.path.realpath(path)
        if real in seen or len(seen) > 8 or not os.path.exists(real):
            return
        seen.add(real)
        if _is_elf(real):
            binary.append(real)
            return
        sibling = os.path.join(os.path.dirname(real), "chrome")
        if os.path.exists(sibling):
            walk(sibling)
        text = ""
        try:
            if os.path.getsize(real) < 65536:
                with open(real, encoding="utf-8", errors="replace") as fh:
                    text = fh.read()
        except OSError:
            pass  # not readable
        for m in re.finditer(r'^\s*exec\s+(?:-a\s+\S+\s+)?"?(/[^\s"]+)', text, re.M):
            walk(m.group(1))

    walk(chrome)
    if not binary:
        return []
    files = [binary[0]]
    if binary[0].endswith("/chrome"):
        folder = os.path.dirname(binary[0])
        for name in sorted(os.listdir(folder)):
            f = os.path.join(folder, name)
            if f != binary[0] and os.path.isfile(f):
                files.append(f)
    try:
        ldd = subprocess.run(["ldd", binary[0]], capture_output=True, text=True, timeout=60, check=False).stdout
    except (OSError, subprocess.TimeoutExpired):
        ldd = ""
    for m in re.finditer(r"=> (/\S+)", ldd):
        f = os.path.realpath(m.group(1))
        if f not in files and os.path.isfile(f):
            files.append(f)
    return files


def prewarm(chrome: str) -> dict:
    """Read Chrome's files once, before the timed start: on a fresh runner they are cold on the image disk, and Chrome
    would fault its ~300 MB binary in page by page inside the start limit (state D, folio_wait_bit_common)."""
    files = chrome_files(chrome)
    t0 = time.monotonic()
    count = size = 0
    for f in files:
        try:
            with open(f, "rb") as fh:
                while chunk := fh.read(1 << 20):
                    size += len(chunk)
            count += 1
        except OSError:
            pass  # unreadable: Chrome will say so
    return {"binary": files[0] if files else None, "count": count, "bytes": size, "seconds": time.monotonic() - t0}


def chrome_state(pid: int | None = None) -> str:
    """Load and free memory of the machine; with `pid` also state and kernel wait function of Chrome's processes."""
    def read(path: str) -> str:
        try:
            with open(path, encoding="utf-8", errors="replace") as fh:
                return fh.read().strip()
        except OSError:
            return "?"

    mem = next((z for z in read("/proc/meminfo").split("\n") if z.startswith("MemAvailable")), "")
    lines = [f"load {' '.join(read('/proc/loadavg').split()[:3])}; {' '.join(mem.split())}"]
    if pid:
        def stat(p: str) -> list[str]:
            s = read(f"/proc/{p}/stat")
            return s.rsplit(")", 1)[-1].split() if ")" in s else ["?", ""]

        try:
            pids = [z for z in os.listdir("/proc") if z.isdigit()]
        except OSError:
            pids = []
        family = {str(pid)}
        for _ in range(4):
            family |= {p for p in pids if stat(p)[1] in family}
        for p in sorted(family, key=int)[:30]:
            lines.append(f"pid {p} {read(f'/proc/{p}/comm')} state={stat(p)[0]} wchan={read(f'/proc/{p}/wchan')}")
    return " | ".join(lines)


class CdpError(RuntimeError):
    def __init__(self, message: str, hung: bool = False):
        super().__init__(message)
        self.hung = hung


def _high_fd(fd: int) -> int:
    """The fd moved above 4, so that the redirections to 3 and 4 in the child cannot overwrite it."""
    if fd > 4:
        return fd
    high = fcntl.fcntl(fd, fcntl.F_DUPFD, 10)
    os.close(fd)
    return high


class Browser:
    """One headless Chrome. `await Browser.start()` or `async with launch() as b`; `await b.page()` opens a tab."""

    def __init__(self):
        self.proc: subprocess.Popen | None = None
        self.profile = ""
        self.log = None
        self.warm: dict = {}
        self._loop: asyncio.AbstractEventLoop | None = None
        self._wfd = -1
        self._id = 0
        self._waiting: dict[int, asyncio.Future] = {}
        self._pages: dict[str, Page] = {}
        self._closed: str | None = None
        self.env: dict = {}
        self.start_limit = self.wait_limit = 0.0
        self.started = 0.0

    @classmethod
    async def start(cls, chrome: str | None = None, extra: tuple = (), env=None, quiet: bool = False) -> Browser:
        b = cls()
        b.env = dict(os.environ if env is None else env)
        b.start_limit = _num(b.env, "BROWSER_START_LIMIT_S", 60)
        b.wait_limit = _num(b.env, "BROWSER_WAIT_LIMIT_S", 30)
        chrome = chrome or find_chrome(b.env)
        b.warm = prewarm(chrome)
        if not quiet:
            print(f"  info Chrome {chrome} -> {b.warm['binary']}: {b.warm['count']} files, "
                  f"{b.warm['bytes'] / 1e6:.0f} MB read before the start in {b.warm['seconds']:.1f} s", flush=True)
        b.profile = tempfile.mkdtemp(prefix="kit-browser-")
        b.log = tempfile.NamedTemporaryFile(prefix="kit-chrome-", suffix=".log", delete=False)
        to_chrome_r, to_chrome_w = os.pipe()
        from_chrome_r, from_chrome_w = os.pipe()
        to_chrome_r, from_chrome_w = _high_fd(to_chrome_r), _high_fd(from_chrome_w)
        args = ["--headless=new", "--no-sandbox", "--disable-gpu", "--hide-scrollbars", "--no-first-run",
                "--no-default-browser-check", "--disable-dev-shm-usage",
                # a busy machine must not make Chrome throttle the timers the waits poll with
                "--disable-background-timer-throttling", "--disable-renderer-backgrounding",
                "--disable-backgrounding-occluded-windows",
                "--remote-debugging-pipe", f"--user-data-dir={b.profile}", *extra, "about:blank"]
        # Chrome reads commands from fd 3 and writes to fd 4. A tiny Python in front moves the pipe ends there and execs
        # Chrome (same pid, so `proc.pid` is Chrome's); `sh` cannot (dash knows no fd above 9), and `preexec_fn` is not
        # safe next to the reader threads.
        mover = ("import os, sys; r, w = int(sys.argv[1]), int(sys.argv[2]); os.dup2(r, 3); os.dup2(w, 4);"
                 " [os.close(f) for f in (r, w) if f > 4]; os.execv(sys.argv[3], sys.argv[3:])")
        b.started = time.monotonic()
        b.proc = subprocess.Popen([sys.executable, "-I", "-c", mover, str(to_chrome_r), str(from_chrome_w), chrome, *args],
                                  pass_fds=(to_chrome_r, from_chrome_w), stdin=subprocess.DEVNULL, stdout=b.log,
                                  stderr=subprocess.STDOUT)
        os.close(to_chrome_r)
        os.close(from_chrome_w)
        b._wfd = to_chrome_w
        b._loop = asyncio.get_running_loop()
        threading.Thread(target=b._reader, args=(from_chrome_r,), daemon=True).start()
        try:
            version = await b.send("Browser.getVersion", limit=b.start_limit)
        except CdpError as e:
            where = chrome_state(b.proc.pid) if b.proc.poll() is None else f"exit {b.proc.returncode}"
            out = b.output()
            await b.close()
            raise RuntimeError(f"Chrome did not answer on its DevTools pipe ({e}): {out}\n  {where}") from None
        if not quiet:
            print(f"  info Chrome {version['product']} answered {time.monotonic() - b.started:.1f} s after the start",
                  flush=True)
        return b

    def output(self) -> str:
        try:
            self.log.flush()
            with open(self.log.name, encoding="utf-8", errors="replace") as fh:
                return " | ".join(fh.read().strip().split("\n")[-5:])
        except (OSError, AttributeError):
            return "(no output)"

    def _reader(self, fd: int) -> None:
        rest = b""
        try:
            while chunk := os.read(fd, 1 << 16):
                rest += chunk
                while (end := rest.find(b"\0")) >= 0:
                    raw, rest = rest[:end], rest[end + 1:]
                    try:
                        msg = json.loads(raw)
                    except ValueError:
                        continue
                    self._loop.call_soon_threadsafe(self._dispatch, msg)
        except OSError:
            pass
        finally:
            os.close(fd)
            with contextlib.suppress(RuntimeError):  # loop already closed
                self._loop.call_soon_threadsafe(self._fail, "Chrome closed the DevTools pipe")

    def _fail(self, why: str) -> None:
        self._closed = self._closed or why
        for fut in self._waiting.values():
            if not fut.done():
                fut.set_exception(CdpError(why))
        self._waiting.clear()

    def _dispatch(self, msg: dict) -> None:
        if "id" in msg:
            fut = self._waiting.pop(msg["id"], None)
            if fut and not fut.done():
                if "error" in msg:
                    fut.set_exception(CdpError(msg["error"].get("message", str(msg["error"]))))
                else:
                    fut.set_result(msg.get("result", {}))
        elif "method" in msg:
            page = self._pages.get(msg.get("sessionId", ""))
            if page:
                page._event(msg["method"], msg.get("params", {}))

    async def send(self, method: str, params: dict | None = None, session: str | None = None,
                   limit: float | None = None) -> dict:
        """One command; its result, or `CdpError` (also when Chrome does not answer within `limit` seconds)."""
        if self._closed:
            raise CdpError(self._closed)
        self._id += 1
        n = self._id
        fut = self._loop.create_future()
        self._waiting[n] = fut
        msg = {"id": n, "method": method, "params": params or {}}
        if session:
            msg["sessionId"] = session
        data = json.dumps(msg).encode() + b"\0"
        try:
            while data:
                data = data[os.write(self._wfd, data):]
        except OSError as e:
            self._waiting.pop(n, None)
            raise CdpError(f"Chrome closed the DevTools pipe ({e})") from None
        load = load_factor(self.env)
        limit = (self.wait_limit + 5 if limit is None else limit) * load[0]
        try:
            return await asyncio.wait_for(fut, limit)
        except TimeoutError:
            self._waiting.pop(n, None)
            raise CdpError(f"no answer to {method} within {limit:.1f} s ({load_note(load)})", hung=True) from None

    async def page(self, dark: bool = False, ignore: tuple = (), script: str = "") -> Page:
        """A fresh tab, attached and recording. `ignore`: parts of addresses whose answers and open requests do not count
        (expected 404s, long polls); `script`: JavaScript for every new document."""
        target = await self.send("Target.createTarget", {"url": "about:blank"})
        attached = await self.send("Target.attachToTarget", {"targetId": target["targetId"], "flatten": True})
        page = Page(self, attached["sessionId"], target["targetId"], ignore)
        self._pages[page.session] = page
        await page.cmd("Page.enable")
        await page.cmd("Runtime.enable")
        await page.cmd("Network.enable")
        await page.cmd("Log.enable")
        await page.cmd("Emulation.setEmulatedMedia",
                       features=[{"name": "prefers-color-scheme", "value": "dark" if dark else "light"}])
        if script:
            await page.cmd("Page.addScriptToEvaluateOnNewDocument", source=script)
        cpu = _num(self.env, "BROWSER_CPU_SLOWDOWN", 1)
        if cpu > 1:
            await page.cmd("Emulation.setCPUThrottlingRate", rate=cpu)
        latency = _num(self.env, "BROWSER_LATENCY_MS", 0)
        if latency > 0:
            await page.cmd("Network.emulateNetworkConditions", offline=False, latency=latency,
                           downloadThroughput=-1, uploadThroughput=-1)
        return page

    async def close(self) -> None:
        """Stop Chrome, wait until it has exited, then remove its profile and log."""
        if self.proc and self.proc.poll() is None:
            with contextlib.suppress(CdpError):
                await self.send("Browser.close", limit=2)
            for _ in range(50):
                if self.proc.poll() is not None:
                    break
                await asyncio.sleep(0.1)  # negative-wait: polls the exit, bounded to 5 s
            if self.proc.poll() is None:
                self.proc.kill()
                with contextlib.suppress(subprocess.TimeoutExpired):
                    self.proc.wait(timeout=5)
        with contextlib.suppress(OSError):
            os.close(self._wfd)
        self._wfd = -1
        for _ in range(10):
            try:
                shutil.rmtree(self.profile)
                break
            except FileNotFoundError:
                break
            except OSError:
                await asyncio.sleep(0.2)  # negative-wait: Chrome's helpers may still write for a moment
        if self.log:
            self.log.close()
            with contextlib.suppress(OSError):
                os.unlink(self.log.name)


@contextlib.asynccontextmanager
async def launch(chrome: str | None = None, extra: tuple = (), env=None, quiet: bool = False):
    """`async with launch() as b:` — a started Chrome that is closed again, also after an exception."""
    b = await Browser.start(chrome, extra, env, quiet)
    try:
        yield b
    finally:
        await b.close()


class Page:
    """One tab: commands, evaluation, waiting for states; console, page errors, network and dialogs are recorded."""

    def __init__(self, browser: Browser, session: str, target: str, ignore: tuple = ()):
        self.browser, self.session, self.target, self.ignore = browser, session, target, tuple(ignore)
        self.console: list[tuple[float, str, str]] = []   # (time, level, text)
        self.errors: list[str] = []                      # exceptions, console errors, unexpected dialogs
        self.failed: list[tuple[int, str]] = []          # answers >= 400 not in `ignore`
        self.network: dict[str, dict] = {}
        self.dialogs: list[tuple[str, str]] = []
        self.loader = None
        self._trails = 0

    # -- recording ---------------------------------------------------------------------------------------------------
    def _event(self, method: str, p: dict) -> None:
        now = time.time()
        if method == "Runtime.consoleAPICalled":
            text = " ".join(str(a.get("value", a.get("description", a.get("type")))) for a in p.get("args", []))
            self.console.append((now, p["type"], text))
            if p["type"] == "error":
                self.errors.append(text)
        elif method == "Runtime.exceptionThrown":
            d = p["exceptionDetails"]
            text = (d.get("exception") or {}).get("description") or d.get("text", "")
            self.console.append((now, "exception", text))
            self.errors.append(text)
        elif method == "Log.entryAdded":
            # Chrome's own messages: CSP violations, blocked mixed content, interventions. Network failures are in the
            # network record and JavaScript errors come through Runtime, so only the others count as page errors.
            e = p["entry"]
            self.console.append((now, f"log-{e['level']}", f"{e['source']}: {e['text']}"
                                 + (f" ({e['url']})" if e.get("url") else "")))
            if e["level"] == "error" and e["source"] not in ("network", "javascript"):
                self.errors.append(f"{e['source']}: {e['text']}")
        elif method == "Page.javascriptDialogOpening":
            # A dialog blocks every further command; answer it so a failed check cannot hang the run. A leave-page
            # prompt is expected after a check left unsaved changes, any other dialog counts as an error.
            self.dialogs.append((p["type"], p["message"]))
            if p["type"] != "beforeunload":
                self.errors.append(f"unexpected {p['type']} dialog: {p['message']}")
            asyncio.ensure_future(self._answer_dialog())
        elif method == "Page.frameNavigated" and not p["frame"].get("parentId"):
            self.loader = p["frame"]["loaderId"]
            # Chrome reports no end for a request of a document that went away; it is not in flight any more.
            for r in self.network.values():
                if "end" not in r and r.get("loader") != self.loader:
                    r["end"], r["error"] = now, "document left"
        elif method == "Network.requestWillBeSent":
            rid = p["requestId"]
            if rid in self.network and p.get("redirectResponse"):
                old = self.network.pop(rid)
                old["status"], old["end"] = p["redirectResponse"]["status"], now
                self.network[f"{rid}>{len(self.network)}"] = old
            self.network[rid] = {"method": p["request"]["method"], "url": p["request"]["url"], "type": p.get("type"),
                                 "loader": p.get("loaderId"), "start": now}
            if len(self.network) > 2000:
                self.network.pop(next(iter(self.network)))
        elif method == "Network.responseReceived":
            r = self.network.get(p["requestId"])
            status, url = p["response"]["status"], p["response"]["url"]
            if r:
                r["status"], r["type"] = status, p.get("type", r["type"])
            if status >= 400 and not any(part in url for part in self.ignore):
                self.failed.append((status, url))
                self.console.append((now, "network", f"{status} {url}"))
        elif method in ("Network.loadingFinished", "Network.loadingFailed"):
            r = self.network.get(p["requestId"])
            if r:
                r["end"] = now
                if method == "Network.loadingFailed":
                    r["error"] = p.get("errorText", "") + (" (canceled)" if p.get("canceled") else "")

    async def _answer_dialog(self) -> None:
        with contextlib.suppress(CdpError):
            await self.cmd("Page.handleJavaScriptDialog", accept=True)

    def inflight(self) -> list[dict]:
        """Requests of this tab still open (EventSource, WebSocket and `ignore` addresses do not count)."""
        return [r for r in self.network.values() if "end" not in r and r.get("type") not in IGNORED_TYPES
                and not any(part in r["url"] for part in self.ignore)]

    # -- commands ----------------------------------------------------------------------------------------------------
    async def cmd(self, method: str, _limit: float | None = None, **params) -> dict:
        return await self.browser.send(method, params, self.session, _limit)

    async def js(self, expr: str):
        """Evaluate `expr` (promises are awaited) and return its value; a page exception is an AssertionError."""
        try:
            r = await self.cmd("Runtime.evaluate", expression=expr, returnByValue=True, awaitPromise=True)
        except CdpError as e:
            if e.hung:
                raise AssertionError(f"eval did not settle ({e}): {expr[:200]}\n  {await self.describe()}") from None
            raise
        if "exceptionDetails" in r:
            d = r["exceptionDetails"]
            raise AssertionError(f"JS error: {(d.get('exception') or {}).get('description') or d.get('text')}"
                                 f" — {expr[:200]}")
        return r.get("result", {}).get("value")

    async def describe(self) -> str:
        """Where the page stands, for an error message; never hangs (a page that does not answer says so)."""
        answers = True
        try:
            r = await self.cmd("Runtime.evaluate", 2, expression="[location.href, document.readyState]",
                               returnByValue=True)
            href, state = r.get("result", {}).get("value") or ["?", "?"]
            where = f"at {href} readyState={state}"
        except CdpError as e:
            where, answers = f"the page does not answer ({e})", False
        now = time.time()
        open_ = [f"{r['method']} {r['url']} ({now - r['start']:.1f} s)" for r in self.inflight()[:10]]
        lines = [where, f"requests in flight: {', '.join(open_)}" if open_ else "no request in flight"]
        if self.errors:
            lines.append("page errors: " + " | ".join(self.errors[-5:]))
        proc = self.browser.proc
        lines.append(chrome_state(None if answers or proc is None or proc.poll() is not None else proc.pid))
        return "\n  ".join(lines)

    def trail_dir(self) -> str:
        return self.browser.env.get("BROWSER_TRAIL_DIR") or os.path.join(tempfile.gettempdir(),
                                                                         f"kit-browser-trail-{os.getpid()}")

    async def trail(self, name: str, folder: str | None = None) -> str:
        """The trail of a red check: `<folder>/<name>.{png,html,console.txt,network.txt,json}`. Every part has its own
        short limit; a part that fails is named in the summary instead of stopping the rest. Returns the path stem."""
        folder = folder or self.trail_dir()
        os.makedirs(folder, exist_ok=True)
        base = os.path.join(folder, re.sub(r"[^\w.-]+", "_", str(name))[:80] or "trail")
        summary: dict = {"name": name, "time": time.strftime("%Y-%m-%dT%H:%M:%S%z"), "missing": []}
        try:
            r = await self.cmd("Runtime.evaluate", 3, expression="[location.href, document.readyState, document.title]",
                               returnByValue=True)
            summary["url"], summary["readyState"], summary["title"] = r.get("result", {}).get("value") or [None] * 3
        except CdpError as e:
            summary["missing"].append(f"location: {e}")
        try:
            r = await self.cmd("Page.captureScreenshot", 10, format="png")
            with open(base + ".png", "wb") as fh:
                fh.write(base64.b64decode(r["data"]))
        except CdpError as e:
            summary["missing"].append(f"screenshot: {e}")
        try:
            r = await self.cmd("Runtime.evaluate", 5, expression="document.documentElement.outerHTML",
                               returnByValue=True)
            with open(base + ".html", "w", encoding="utf-8") as fh:
                fh.write(str(r.get("result", {}).get("value", "")))
        except CdpError as e:
            summary["missing"].append(f"dom: {e}")
        stamp = lambda t: time.strftime("%H:%M:%S", time.localtime(t)) + f".{int(t * 1000) % 1000:03d}"  # noqa: E731
        with open(base + ".console.txt", "w", encoding="utf-8") as fh:
            fh.writelines(f"{stamp(t)} {level} {text}\n" for t, level, text in self.console)
        now = time.time()
        with open(base + ".network.txt", "w", encoding="utf-8") as fh:
            for r in self.network.values():
                took = f"IN FLIGHT {now - r['start']:.1f} s" if "end" not in r else f"{(r['end'] - r['start']) * 1000:.0f} ms"
                fh.write(f"{stamp(r['start'])} {r['method']} {r['url']} {r.get('status', '-')} {took}"
                         f"{' ' + r['error'] if r.get('error') else ''}\n")
        summary.update(inflight=[f"{r['method']} {r['url']}" for r in self.inflight()], errors=self.errors[-50:],
                       dialogs=self.dialogs, machine=chrome_state())
        with open(base + ".json", "w", encoding="utf-8") as fh:
            json.dump(summary, fh, indent=2)
            fh.write("\n")
        return base

    @contextlib.asynccontextmanager
    async def failing(self, name: str):
        """`async with page.failing("name"):` — if the block raises, write the trail `name` and raise on with its path."""
        try:
            yield
        except Exception as e:
            try:
                note = f"trail: {await self.trail(name)}.*"
            except Exception as t:  # noqa: BLE001 — the trail must never hide the real error
                note = f"no trail: {t}"
            e.args = ((f"{e.args[0]}\n  {note}" if e.args else note), *e.args[1:])
            raise

    async def _wait_error(self, why: str, cause: str, t0: float) -> AssertionError:
        msg = f"{why} (after {time.monotonic() - t0:.1f} s)" + (f" — last: {cause}" if cause else "")
        msg += "\n  " + await self.describe()
        # A red wait leaves its trail by itself (at most five per tab), so a failure outside any check still has one.
        if self._trails < 5:
            self._trails += 1
            try:
                msg += f"\n  trail: {await self.trail(f'wait-{self._trails}')}.*"
            except Exception as e:  # noqa: BLE001
                msg += f"\n  no trail: {e}"
        return AssertionError(msg)

    async def until(self, expr: str, why: str | None = None, limit: float | None = None):
        """Wait until `expr` (JavaScript, evaluated in the page) is truthy and return its value. Polls inside the page
        every 20 ms in slices of one second and starts a new slice after a navigation, so a check may wait across a
        reload. `limit` (seconds, default BROWSER_WAIT_LIMIT_S) only stops a hang."""
        limit = self.browser.wait_limit if limit is None else limit
        why = why or f"still false: {expr}"
        t0 = time.monotonic()
        cause = ""
        while True:
            left = limit - (time.monotonic() - t0)
            if left <= 0:
                raise await self._wait_error(why, cause, t0)
            part = min(left, 1.0) * 1000
            expression = (
                "new Promise((res) => { const t0 = performance.now(); (function f() {"
                f" let v, err; try {{ v = ({expr}); }} catch (e) {{ err = String(e); }}"
                " if (v) return res({ok: true, v});"
                f" if (performance.now() - t0 >= {part:.0f}) return res({{ok: false, err}});"
                " setTimeout(f, 20); })(); })")
            try:
                r = await self.cmd("Runtime.evaluate", left + 5, expression=expression, awaitPromise=True,
                                   returnByValue=True)
            except CdpError as e:
                cause = str(e)  # the document went away under the wait (navigation, reload): try in the next one
                await asyncio.sleep(0.05)  # negative-wait: short back-off before the next slice
                continue
            if "exceptionDetails" in r:
                d = r["exceptionDetails"]
                cause = (d.get("exception") or {}).get("description") or d.get("text", "")
                await asyncio.sleep(0.05)  # negative-wait: short back-off before the next slice
                continue
            v = r.get("result", {}).get("value") or {}
            if v.get("ok"):
                return v.get("v")
            cause = v.get("err") or ""

    async def open(self, url: str, ready: str | None = None) -> None:
        """Open `url` as a fresh document and wait until it is complete, then until `ready` (an expression) is true.

        Waits for the STATE of the new document (readyState complete), not for one load event. No mark in the old
        document is needed: Chrome holds a `Runtime.evaluate` until a pending navigation has committed (measured
        2026-12-14: 710 ms behind a reload whose answer took 800 ms), so the wait never sees the old document. A URL that differs only in its hash is a same-document navigation; it is reloaded so the page reads
        its hash again — but only once the page shows the new URL: Chrome answers `Page.navigate` before the renderer
        has taken the hash over, and a reload sent at once reloads the OLD URL or is cancelled by the hash change, and
        then no load event ever comes (PWM-Control main 14.12.: "no Page.loadEventFired within 30 s: …/config#net").
        A failed navigation stops here with Chrome's reason."""
        t0 = time.monotonic()

        def left() -> float:
            return max(0.001, self.browser.wait_limit - (time.monotonic() - t0))

        r = await self.cmd("Page.navigate", url=url)
        if r.get("errorText"):
            raise AssertionError(f"navigation to {url} failed: {r['errorText']}\n  {await self.describe()}")
        if not r.get("loaderId"):
            await self.until(f"location.href === new URL({json.dumps(url)}).href",
                             f"{url}: the hash change did not arrive", left())
            await self.cmd("Page.reload")
        await self.until("document.readyState === 'complete'", f"{url} did not load",
                         left())
        if ready:
            await self.until(ready, f"{url} loaded, but never ready: {ready}")

    async def idle(self, quiet: float = 0.3, limit: float | None = None) -> None:
        """Wait until no request of this tab has been in flight for `quiet` seconds."""
        limit = self.browser.wait_limit if limit is None else limit
        t0 = time.monotonic()
        since = None if self.inflight() else time.monotonic()
        while True:
            if self.inflight():
                since = None
            elif since is None:
                since = time.monotonic()
            if since is not None and time.monotonic() - since >= quiet:
                return
            if time.monotonic() - t0 > limit:
                raise await self._wait_error("the page did not become idle", "", t0)
            await asyncio.sleep(0.025)  # negative-wait: polls the recorded network state, not the page

    async def frames(self) -> None:
        """Two animation frames: what a click changed is laid out and painted."""
        await self.js("new Promise(r => requestAnimationFrame(() => requestAnimationFrame(r)))")

    async def size(self, width: int, height: int) -> None:
        await self.cmd("Emulation.setDeviceMetricsOverride", width=width, height=height, deviceScaleFactor=1,
                       mobile=False)

    async def auth(self, user: str, password: str) -> None:
        token = base64.b64encode(f"{user}:{password}".encode()).decode()
        await self.cmd("Network.setExtraHTTPHeaders", headers={"Authorization": f"Basic {token}"})

    async def mouse(self, kind: str, x: float, y: float, buttons: int = 0) -> None:
        await self.cmd("Input.dispatchMouseEvent", type=kind, x=x, y=y,
                       button="none" if kind == "mouseMoved" and not buttons else "left", buttons=buttons,
                       clickCount=0 if kind == "mouseMoved" else 1)

    async def key(self, name: str) -> None:
        code = {"Escape": 27, "Enter": 13, "Tab": 9, "Backspace": 8, "ArrowDown": 40, "ArrowUp": 38}[name]
        for kind in ("rawKeyDown", "keyUp"):
            await self.cmd("Input.dispatchKeyEvent", type=kind, key=name, code=name, windowsVirtualKeyCode=code,
                           nativeVirtualKeyCode=code)

    async def shot(self, path: str, full: bool = True) -> None:
        r = await self.cmd("Page.captureScreenshot", format="png", captureBeyondViewport=full)
        with open(path, "wb") as fh:
            fh.write(base64.b64decode(r["data"]))

    async def close(self) -> None:
        with contextlib.suppress(CdpError):
            await self.browser.send("Target.closeTarget", {"targetId": self.target}, limit=5)
        self.browser._pages.pop(self.session, None)


# -- the rule for the suites that use this driver -------------------------------------------------------------------
_USES = re.compile(r"(?:\b_kit\b.*\bbrowser\b|browser\.mjs)")
#: `time.sleep(`, `asyncio.sleep(`, `page.sleep(` and the JavaScript idiom `new Promise((r) => setTimeout(r, …))`; a
#: `setTimeout` as a watchdog (a limit, not a pause) is not a sleep.
_SLEEP = re.compile(r"(?:\.sleep\s*\(|\bsleep\s*\(|new\s+Promise\s*\(\s*\(?\s*(\w+)\s*\)?\s*=>\s*setTimeout\s*\(\s*\1\s*,)")


def pruefe_feste_pausen(root: str, dateien: list[str] | None = None) -> list[str]:
    """A suite that drives the browser through this kit waits for states, not for fixed times.

    WHY (todo @6cdedc, Playwright evaluation 2026-12-04): a fixed sleep is a race against the machine's load — PWM-Control
    nightly-repeat 2026-11-29, UnderDoc TestSelectSeveralAndMove. Checked are the files that import the kit driver
    (`dateien`: tracked paths relative to `root`; default: all tracked .py/.mjs/.js outside tests/_kit). A line with a
    sleep is a finding unless it carries `negative-wait: <why>` (a negative check: "nothing happens within …")."""
    from .hygiene import getrackte_dateien, zeilen_wie_grep
    if dateien is None:
        dateien = [d for d in getrackte_dateien(root) if d.endswith((".py", ".mjs", ".js"))
                   and not d.startswith("tests/_kit/")]
    befunde = []
    for rel in dateien:
        try:
            with open(os.path.join(root, rel), encoding="utf-8", errors="replace") as fh:
                text = fh.read()
        except OSError:
            continue
        if not _USES.search(text):
            continue
        zaehle_fall()
        for nr, line in enumerate(zeilen_wie_grep(text), 1):
            if _SLEEP.search(line) and NEGATIVE_WAIT not in line:
                befunde.append(f"{rel}:{nr}: fixed sleep in a browser suite — wait for a state (until/idle/open), "
                               f"or mark a negative check with `{NEGATIVE_WAIT} <why>`")
    return befunde


pruefe_feste_pausen = mit_fallzahl("browser.pruefe_feste_pausen", pruefe_feste_pausen)

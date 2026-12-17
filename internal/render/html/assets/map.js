/* kinfile map page: places of the events on a bundled base map (mapbase.js). No tiles, no requests, works from
   file://. Pan: drag or arrow keys; zoom: wheel, pinch, + and - buttons. Time animation: markers appear as the
   year runs from the earliest to the latest event. Paths: one arrow per move of a person (consecutive dated
   events at different places). */
(function () {
  "use strict";
  var dataEl = document.getElementById("kf-map"), host = document.getElementById("map");
  if (!dataEl || !host) return;
  var D = JSON.parse(dataEl.textContent), T = D.text, NS = "http://www.w3.org/2000/svg";
  var BASE = window.KF_BASE || { land: [], lakes: [], countries: [], regions: [] };

  function el(name, attrs, text) {
    var e = document.createElementNS(NS, name);
    for (var k in attrs || {}) e.setAttribute(k, attrs[k]);
    if (text != null) e.textContent = text;
    return e;
  }
  function h(name, attrs, text) {
    var e = document.createElement(name);
    for (var k in attrs || {}) e.setAttribute(k, attrs[k]);
    if (text != null) e.textContent = text;
    return e;
  }

  // ---------- projection: Web Mercator on a world of WORLD units ----------
  var WORLD = 1000;
  function mx(lon) { return (lon + 180) / 360 * WORLD; }
  function my(lat) {
    var s = Math.sin(Math.max(-85, Math.min(85, lat)) * Math.PI / 180);
    return (0.5 - Math.log((1 + s) / (1 - s)) / (4 * Math.PI)) * WORLD;
  }
  function pathOf(list, close) {
    var out = [];
    list.forEach(function (a) {
      var d = "";
      for (var i = 0; i + 1 < a.length; i += 2) {
        d += (i ? "L" : "M") + mx(a[i]).toFixed(3) + " " + my(a[i + 1]).toFixed(3);
      }
      out.push(d + (close ? "Z" : ""));
    });
    return out.join("");
  }

  // ---------- shapes: the event kind is told by shape as well as by colour ----------
  function symPath(kind, r) {
    var q = r * 0.9;
    switch (kind) {
      case "birth": return "M" + -r + " 0a" + r + " " + r + " 0 1 0 " + 2 * r + " 0a" + r + " " + r + " 0 1 0 " + -2 * r + " 0Z";
      case "marriage": return "M0 " + -r * 1.15 + "L" + r * 1.15 + " 0L0 " + r * 1.15 + "L" + -r * 1.15 + " 0Z";
      case "death": return "M" + -q + " " + -q + "h" + 2 * q + "v" + 2 * q + "h" + -2 * q + "Z";
      case "residence": return "M0 " + -r * 1.1 + "L" + r * 1.05 + " " + r * 0.8 + "L" + -r * 1.05 + " " + r * 0.8 + "Z";
      default: // hexagon
        var p = [], i;
        for (i = 0; i < 6; i++) p.push((r * Math.cos(Math.PI / 3 * i)).toFixed(2) + " " + (r * Math.sin(Math.PI / 3 * i)).toFixed(2));
        return "M" + p.join("L") + "Z";
    }
  }
  document.querySelectorAll("path[data-sym]").forEach(function (p) {
    var k = p.getAttribute("data-sym");
    p.setAttribute("d", symPath(k, 6));
    p.setAttribute("class", "k-" + k);
  });

  // ---------- svg scene ----------
  var svg = el("svg");
  var world = el("g", { "class": "world" });
  if (BASE.world && BASE.world.length) {
    world.appendChild(el("path", { "class": "world-land", d: pathOf(BASE.world, true) }));
    world.appendChild(el("path", { "class": "sea", d: pathOf([[-12, 34, 36, 34, 36, 62, -12, 62]], true) }));
  }
  [["land", true, "land"], ["lakes", true, "lake"], ["regions", false, "region"], ["countries", false, "country"]].forEach(function (s) {
    if (BASE[s[0]] && BASE[s[0]].length) world.appendChild(el("path", { "class": s[2], d: pathOf(BASE[s[0]], s[1]) }));
  });
  var wayLayer = el("g", { "class": "ways" });
  var layer = el("g", { "class": "markers" });
  svg.appendChild(world);
  svg.appendChild(wayLayer);
  svg.appendChild(layer);
  host.appendChild(svg);

  // ---------- state ----------
  var view = { k: 1, x: 0, y: 0 };
  var MINK = 2, MAXK = 4000;
  var active = {}, from = null, to = null, selected = null;
  var cur = null, bnd = [0, 0], playing = false, timer = null; // cur: the year of the animation, null = off
  var waysOn = false, who = null, ways = [];
  var slider = document.getElementById("map-slider");
  D.kinds.forEach(function (k) { active[k.id] = true; });

  var markers = D.places.map(function (pl) {
    var g = el("g", { "class": "mk", tabindex: "0", role: "button" });
    var ring = el("circle", { "class": "ring", r: 0 });
    var shape = el("path"), label = el("text", { "class": "n", "text-anchor": "middle", dy: "0.35em" });
    shape.addEventListener("animationend", function () { g.classList.remove("pop"); });
    g.appendChild(ring);
    g.appendChild(shape);
    g.appendChild(label);
    layer.appendChild(g);
    var m = { pl: pl, g: g, ring: ring, shape: shape, label: label, wx: mx(pl.lon), wy: my(pl.lat), base: [], shown: [], seen: 0 };
    g.addEventListener("click", function () { if (!moved) select(m); });
    g.addEventListener("keydown", function (e) { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); select(m); } });
    return m;
  });

  // Events by person, for the paths (only events with a year can be part of a path).
  var pname = {}, byPerson = {};
  (D.people || []).forEach(function (p) { pname[p.id] = p.n; byPerson[p.id] = []; });
  markers.forEach(function (m) {
    m.pl.e.forEach(function (ev) {
      if (!ev.y) return;
      (ev.p || []).forEach(function (id) { if (byPerson[id]) byPerson[id].push({ ev: ev, m: m }); });
    });
  });
  Object.keys(byPerson).forEach(function (id) { byPerson[id].sort(function (a, b) { return a.ev.o - b.ev.o; }); });
  var reduced = window.matchMedia ? window.matchMedia("(prefers-reduced-motion: reduce)") : { matches: false };

  function passes(ev) {
    if (!active[ev.k]) return false;
    if (from == null && to == null) return true;
    if (!ev.y) return false;
    return (from == null || ev.y >= from) && (to == null || ev.y <= to);
  }

  // The years of the events that pass the filters give the range of the animation.
  function bounds() {
    var lo = Infinity, hi = -Infinity;
    markers.forEach(function (m) {
      m.pl.e.forEach(function (ev) { if (ev.y && passes(ev)) { lo = Math.min(lo, ev.y); hi = Math.max(hi, ev.y); } });
    });
    return lo > hi ? [0, 0] : [lo, hi];
  }
  // During the animation an event shows once its year is reached; undated ones only at the end.
  function timeOk(ev) {
    if (cur == null) return true;
    return ev.y ? ev.y <= cur : cur >= bnd[1];
  }

  function refresh() {
    bnd = bounds();
    if (cur != null) {
      cur = Math.max(bnd[0], Math.min(bnd[1], cur));
      yearEl.textContent = String(cur);
    }
    slider.min = bnd[0]; slider.max = bnd[1];
    slider.value = cur == null ? bnd[1] : cur;
    if (yearVal) yearVal.textContent = slider.value;
    updateBar();
    markers.forEach(function (m) {
      m.base = m.pl.e.filter(passes);
      m.shown = m.base.filter(timeOk);
      var n = m.shown.length;
      m.g.setAttribute("visibility", n ? "visible" : "hidden");
      var grew = n > m.seen;
      m.seen = n;
      if (!n) return;
      var count = {}, best = "other", bestN = -1;
      m.shown.forEach(function (ev) { count[ev.k] = (count[ev.k] || 0) + 1; });
      D.kinds.forEach(function (k) { if ((count[k.id] || 0) > bestN) { best = k.id; bestN = count[k.id] || 0; } });
      var r = Math.min(17, 9 + Math.sqrt(n) * 1.6);
      m.r = r;
      m.shape.setAttribute("d", symPath(best, r));
      var hot = cur != null && m.shown.some(function (ev) { return ev.y && ev.y > cur - 10; });
      var popping = m.g.classList.contains("pop");
      m.g.setAttribute("class", "mk k-" + best + (selected === m ? " sel" : "") + (hot ? " hot" : "") + (popping ? " pop" : ""));
      m.ring.setAttribute("r", hot ? (r + 5).toFixed(1) : 0);
      if (grew && playing) { // the new events pop out once; the CSS switches this off for reduced motion
        m.g.classList.remove("pop");
        void m.g.getBoundingClientRect();
        m.g.classList.add("pop");
      }
      m.label.textContent = n > 1 ? String(n) : "";
      m.g.setAttribute("aria-label", m.pl.n + ", " + n + " " + T.mapevents);
    });
    rebuildWays();
    if (selected) showInfo(selected);
    place();
  }

  // ---------- paths: an arrow for each move of a person ----------
  // Consecutive dated events of a person at different places make a move; the same place in a row is one stay.
  function rebuildWays() {
    wayLayer.textContent = "";
    ways = [];
    if (!waysOn) return;
    var ids = who ? [who] : Object.keys(byPerson);
    ids.forEach(function (id) {
      var stops = [];
      (byPerson[id] || []).forEach(function (x) {
        if (!passes(x.ev)) return;
        var last = stops[stops.length - 1];
        if (!last || last.m !== x.m) stops.push({ m: x.m, y: x.ev.y });
      });
      for (var i = 1; i < stops.length; i++) {
        var a = stops[i - 1], b = stops[i];
        if (cur != null && b.y > cur) break; // the move has not happened yet
        var g = el("g", { "class": "way " + (who ? "one" : "all"), visibility: "hidden" });
        var title = T.mapwaytitle.replace("{n}", pname[id]).replace("{a}", a.m.pl.n).replace("{b}", b.m.pl.n).replace("{y}", b.y);
        g.appendChild(el("title", {}, title));
        var halo = el("line", { "class": "halo" }), line = el("line", { "class": "wl" }), head = el("path", { "class": "wh" });
        g.appendChild(halo); g.appendChild(line); g.appendChild(head);
        (function (pid) { g.addEventListener("click", function () { if (!moved) setWho(pid); }); })(id);
        wayLayer.appendChild(g);
        ways.push({ g: g, halo: halo, line: line, head: head, a: a.m, b: b.m, one: !!who });
      }
    });
  }
  function placeWays() {
    ways.forEach(function (w) {
      var x1 = w.a.wx * view.k + view.x, y1 = w.a.wy * view.k + view.y, x2 = w.b.wx * view.k + view.x, y2 = w.b.wy * view.k + view.y;
      var dx = x2 - x1, dy = y2 - y1, len = Math.hypot(dx, dy), r1 = (w.a.r || 9) + 2, r2 = (w.b.r || 9) + 3;
      if (len < r1 + r2 + 10) { w.g.setAttribute("visibility", "hidden"); return; } // the places touch at this zoom
      w.g.setAttribute("visibility", "visible");
      var ux = dx / len, uy = dy / len, sx = x1 + ux * r1, sy = y1 + uy * r1, ex = x2 - ux * r2, ey = y2 - uy * r2;
      var hs = w.one ? 11 : 8, bx = ex - ux * hs, by = ey - uy * hs, nx = -uy * hs * 0.5, ny = ux * hs * 0.5;
      [w.halo, w.line].forEach(function (l) {
        l.setAttribute("x1", sx.toFixed(1)); l.setAttribute("y1", sy.toFixed(1));
        l.setAttribute("x2", (w.one ? bx : ex).toFixed(1)); l.setAttribute("y2", (w.one ? by : ey).toFixed(1));
      });
      // the chosen person gets a filled triangle, everyone else an open chevron: told apart without colour
      w.head.setAttribute("d", w.one
        ? "M" + ex.toFixed(1) + " " + ey.toFixed(1) + "L" + (bx + nx).toFixed(1) + " " + (by + ny).toFixed(1) + "L" + (bx - nx).toFixed(1) + " " + (by - ny).toFixed(1) + "Z"
        : "M" + (bx + nx).toFixed(1) + " " + (by + ny).toFixed(1) + "L" + ex.toFixed(1) + " " + ey.toFixed(1) + "L" + (bx - nx).toFixed(1) + " " + (by - ny).toFixed(1));
    });
  }

  function place() {
    world.setAttribute("transform", "translate(" + view.x + " " + view.y + ") scale(" + view.k + ")");
    markers.forEach(function (m) {
      m.g.setAttribute("transform", "translate(" + (m.wx * view.k + view.x).toFixed(1) + " " + (m.wy * view.k + view.y).toFixed(1) + ")");
    });
    placeWays();
  }

  // ---------- view ----------
  function size() { return [host.clientWidth || 800, host.clientHeight || 600]; }
  function fitBox(x0, y0, x1, y1, pad) {
    var s = size(), w = Math.max(x1 - x0, 1e-6), hh = Math.max(y1 - y0, 1e-6);
    var k = Math.min((s[0] - 2 * pad) / w, (s[1] - 2 * pad) / hh);
    view.k = Math.max(MINK, Math.min(MAXK, k));
    view.x = s[0] / 2 - view.k * (x0 + x1) / 2;
    view.y = s[1] / 2 - view.k * (y0 + y1) / 2;
    place();
  }
  // The main cluster: markers nearest to the weighted median until they hold 80 % of the events, plus any that
  // follow without a gap; far-away outliers stay out of the first view.
  function median(list) { // [value, weight] pairs
    list.sort(function (a, b) { return a[0] - b[0]; });
    var total = list.reduce(function (n, x) { return n + x[1]; }, 0), acc = 0;
    for (var i = 0; i < list.length; i++) { acc += list[i][1]; if (acc * 2 >= total) return list[i][0]; }
    return 0;
  }
  function cluster(vis) {
    var mlon = median(vis.map(function (m) { return [m.pl.lon, m.base.length]; }));
    var mlat = median(vis.map(function (m) { return [m.pl.lat, m.base.length]; }));
    var withD = vis.map(function (m) {
      var dx = (m.pl.lon - mlon) * Math.cos(mlat * Math.PI / 180), dy = m.pl.lat - mlat;
      return { m: m, d: Math.hypot(dx, dy) };
    }).sort(function (a, b) { return a.d - b.d; });
    var total = vis.reduce(function (n, m) { return n + m.base.length; }, 0), acc = 0, keep = [], last = 0, i = 0;
    for (; i < withD.length && acc < 0.8 * total; i++) { acc += withD[i].m.base.length; keep.push(withD[i].m); last = withD[i].d; }
    for (; i < withD.length && withD[i].d <= 1.5 * last + 2; i++) { keep.push(withD[i].m); last = withD[i].d; }
    return keep;
  }
  var outsideN = 0;
  function outside(n) {
    var o = document.getElementById("map-outside"), b = document.getElementById("map-all");
    outsideN = n;
    if (o) o.textContent = n ? T.mapoutside.replace("{n}", n) : "";
    if (b) b.hidden = !n;
    updateHint();
  }
  function fitMarkers(everything) {
    var vis = markers.filter(function (m) { return m.base.length; }); // the animation does not move the view
    if (!vis.length) vis = markers;
    var inner = everything === true || vis.length < 3 ? vis : cluster(vis);
    outside(vis.length - inner.length);
    vis = inner;
    if (!vis.length) { fitBox(mx(5), my(55.5), mx(16), my(46), 10); return; }
    var x0 = Infinity, y0 = Infinity, x1 = -Infinity, y1 = -Infinity;
    vis.forEach(function (m) {
      x0 = Math.min(x0, m.wx); x1 = Math.max(x1, m.wx); y0 = Math.min(y0, m.wy); y1 = Math.max(y1, m.wy);
    });
    var minSpan = 3 / 360 * WORLD, cx = (x0 + x1) / 2, cy = (y0 + y1) / 2;
    if (x1 - x0 < minSpan) { x0 = cx - minSpan / 2; x1 = cx + minSpan / 2; }
    if (y1 - y0 < minSpan) { y0 = cy - minSpan / 2; y1 = cy + minSpan / 2; }
    fitBox(x0, y0, x1, y1, 48);
  }
  function zoomAt(f, px, py) {
    var k = Math.max(MINK, Math.min(MAXK, view.k * f));
    f = k / view.k;
    view.x = px - (px - view.x) * f;
    view.y = py - (py - view.y) * f;
    view.k = k;
    place();
  }

  // ---------- gestures ----------
  var pointers = {}, drag = null, moved = false;
  function local(e) { var r = host.getBoundingClientRect(); return [e.clientX - r.left, e.clientY - r.top]; }
  host.addEventListener("wheel", function (e) {
    e.preventDefault();
    var p = local(e), unit = e.deltaMode === 1 ? 33 : 1;
    zoomAt(Math.exp(-e.deltaY * unit * 0.0016), p[0], p[1]);
  }, { passive: false });
  host.addEventListener("pointerdown", function (e) {
    pointers[e.pointerId] = local(e);
    var ps = Object.keys(pointers).map(function (k) { return pointers[k]; });
    drag = { start: local(e), x: view.x, y: view.y, dist: ps.length === 2 ? Math.hypot(ps[0][0] - ps[1][0], ps[0][1] - ps[1][1]) : null, pan: false };
    moved = false;
  });
  host.addEventListener("pointermove", function (e) {
    if (!drag || !pointers[e.pointerId]) return;
    pointers[e.pointerId] = local(e);
    var ps = Object.keys(pointers).map(function (k) { return pointers[k]; });
    if (ps.length >= 2) {
      var d = Math.hypot(ps[0][0] - ps[1][0], ps[0][1] - ps[1][1]);
      if (drag.dist) zoomAt(d / drag.dist, (ps[0][0] + ps[1][0]) / 2, (ps[0][1] + ps[1][1]) / 2);
      drag.dist = d; moved = true; drag.pan = false;
      return;
    }
    var p = local(e), dx = p[0] - drag.start[0], dy = p[1] - drag.start[1];
    if (!moved && Math.abs(dx) + Math.abs(dy) > 5) {
      moved = true;
      try { host.setPointerCapture(e.pointerId); } catch (err) { /* the pointer is gone */ }
      host.classList.add("dragging");
    }
    if (moved) { view.x = drag.x + dx; view.y = drag.y + dy; place(); }
  });
  function end(e) {
    delete pointers[e.pointerId];
    host.classList.remove("dragging");
    var left = Object.keys(pointers);
    if (left.length === 1) { // a pinch ends: carry on dragging with the remaining finger
      drag = { start: pointers[left[0]], x: view.x, y: view.y, dist: null, pan: true };
    } else if (!left.length) {
      drag = null;
      setTimeout(function () { moved = false; }, 0); // swallows the click that ends a drag
    }
  }
  host.addEventListener("pointerup", end);
  host.addEventListener("pointercancel", end);
  host.addEventListener("keydown", function (e) {
    var s = size(), step = 60;
    if (e.target !== host) return;
    if (e.key === "+" || e.key === "=") zoomAt(1.25, s[0] / 2, s[1] / 2);
    else if (e.key === "-") zoomAt(1 / 1.25, s[0] / 2, s[1] / 2);
    else if (e.key === "ArrowLeft") { view.x += step; place(); }
    else if (e.key === "ArrowRight") { view.x -= step; place(); }
    else if (e.key === "ArrowUp") { view.y += step; place(); }
    else if (e.key === "ArrowDown") { view.y -= step; place(); }
    else return;
    e.preventDefault();
  });
  function btn(id, fn) { var b = document.getElementById(id); if (b) b.addEventListener("click", fn); }
  btn("map-in", function () { var s = size(); zoomAt(1.5, s[0] / 2, s[1] / 2); });
  btn("map-out", function () { var s = size(); zoomAt(1 / 1.5, s[0] / 2, s[1] / 2); });
  btn("map-fit", function () { fitMarkers(false); });
  btn("map-all", function () { fitMarkers(true); });

  // ---------- filters ----------
  document.querySelectorAll("input[data-kind]").forEach(function (c) {
    c.addEventListener("change", function () { active[c.getAttribute("data-kind")] = c.checked; refresh(); });
  });
  function year(id) {
    var v = parseInt(document.getElementById(id).value, 10);
    return isNaN(v) ? null : v;
  }
  ["map-from", "map-to"].forEach(function (id) {
    document.getElementById(id).addEventListener("input", function () { from = year("map-from"); to = year("map-to"); refresh(); });
  });

  // ---------- time animation ----------
  var anim = document.getElementById("map-anim"), playB = document.getElementById("map-play"), stopB = document.getElementById("map-stop"),
    speed = document.getElementById("map-speed"), yearEl = document.getElementById("map-year"),
    yearVal = document.getElementById("map-yearval");
  function setPlaying(on) {
    playing = on;
    playB.textContent = on ? T.mappause : T.mapplay;
    if (!on && timer) { clearTimeout(timer); timer = null; }
  }
  function setYear(y) {
    cur = y;
    yearEl.textContent = String(y);
    yearEl.hidden = false;
    stopB.hidden = false;
    refresh();
  }
  function nextYear() { // the reduced-motion step: straight to the next year that has an event
    var best = bnd[1];
    markers.forEach(function (m) { m.pl.e.forEach(function (ev) { if (ev.y && ev.y > cur && ev.y < best && passes(ev)) best = ev.y; }); });
    return best;
  }
  function step() {
    timer = null;
    if (!playing) return;
    var next = reduced.matches ? nextYear() : cur + 1;
    if (next >= bnd[1]) { setYear(bnd[1]); setPlaying(false); return; }
    setYear(next);
    var s = parseInt(speed.value, 10) || 2;
    timer = setTimeout(step, (reduced.matches ? [1400, 900, 500] : [300, 150, 60])[s - 1]);
  }
  var span0 = bounds();
  if (anim && span0[1] > span0[0]) {
    anim.hidden = false;
    document.getElementById("map-speedbox").hidden = false;
    playB.addEventListener("click", function () {
      if (playing) { setPlaying(false); return; }
      if (cur == null || cur >= bnd[1]) setYear(bnd[0]);
      setPlaying(true);
      timer = setTimeout(step, 0);
    });
    stopB.addEventListener("click", function () {
      setPlaying(false);
      cur = null;
      yearEl.hidden = true;
      stopB.hidden = true;
      refresh();
    });
    slider.addEventListener("input", function () { setPlaying(false); setYear(parseInt(slider.value, 10)); });
  }

  // ---------- paths: switch and person selection ----------
  var waysBox = document.getElementById("map-ways-box"), waysCb = document.getElementById("map-ways"),
    personIn = document.getElementById("map-person"), personList = document.getElementById("map-people"),
    personClear = document.getElementById("map-person-clear"), labels = {};
  function setWho(id) {
    who = id;
    if (id) { waysOn = true; waysCb.checked = true; }
    var label = id ? labels[id] : "";
    if (personIn.value !== label) personIn.value = label;
    personClear.hidden = !id;
    refresh();
  }
  if (waysBox && (D.people || []).length) {
    waysBox.hidden = false;
    var seenName = {};
    D.people.forEach(function (p) { seenName[p.n] = (seenName[p.n] || 0) + 1; });
    D.people.forEach(function (p) {
      labels[p.id] = seenName[p.n] > 1 ? p.n + " (" + p.id + ")" : p.n;
      personList.appendChild(h("option", { value: labels[p.id] }));
    });
    waysCb.addEventListener("change", function () {
      waysOn = waysCb.checked;
      if (!waysOn) { who = null; personIn.value = ""; personClear.hidden = true; }
      refresh();
    });
    function lookup(text, loose) {
      var t = text.trim().toLowerCase(), hit = null, part = [];
      if (!t) return null;
      D.people.forEach(function (p) {
        var l = labels[p.id].toLowerCase();
        if (l === t) hit = p.id;
        else if (l.indexOf(t) >= 0) part.push(p.id);
      });
      return hit || (loose && part.length === 1 ? part[0] : null);
    }
    personIn.addEventListener("input", function () {
      var id = lookup(personIn.value, false);
      if (id) setWho(id);
      else if (!personIn.value.trim() && who) setWho(null);
    });
    personIn.addEventListener("change", function () { // Enter or leaving the field: a single partial match counts
      var id = lookup(personIn.value, true);
      if (id) setWho(id);
      else if (who) personIn.value = labels[who];
    });
    personClear.addEventListener("click", function () { setWho(null); });
  }

  // ---------- info panel ----------
  var info = document.getElementById("map-info");
  function showInfo(m) {
    info.textContent = "";
    var close = h("button", { type: "button", "class": "close", "aria-label": T.close }, "✕");
    close.addEventListener("click", function () { select(null); });
    info.appendChild(close);
    info.appendChild(h("h2", {}, m.pl.n));
    info.appendChild(h("p", { "class": "muted small" }, m.shown.length + " " + T.mapevents));
    if (!m.shown.length) { info.appendChild(h("p", {}, T.mapempty)); info.hidden = false; return; }
    var ul = h("ul");
    m.shown.forEach(function (ev) {
      var li = h("li", { "class": "k-" + ev.k });
      var sym = el("svg", { "class": "sym", viewBox: "-8 -8 16 16", "aria-hidden": "true" });
      sym.appendChild(el("path", { d: symPath(ev.k, 6), "class": "k-" + ev.k }));
      li.appendChild(sym);
      li.appendChild(h("a", { href: ev.u }, ev.w));
      li.appendChild(document.createTextNode(" · " + ev.l));
      (ev.p || []).forEach(function (id) { // the path of a person of this event
        var one = ev.p.length === 1;
        var b = h("button", { type: "button", "class": "wayb", title: T.mapwayof.replace("{n}", pname[id]), "aria-label": T.mapwayof.replace("{n}", pname[id]) },
          "→ " + (one ? T.mapway : pname[id]));
        b.addEventListener("click", function () { setWho(id); });
        li.appendChild(document.createTextNode(" "));
        li.appendChild(b);
      });
      ul.appendChild(li);
    });
    info.appendChild(ul);
    info.hidden = false;
  }
  function select(m) {
    selected = m;
    markers.forEach(function (x) { x.g.classList.toggle("sel", x === m); });
    if (m) showInfo(m); else info.hidden = true;
  }
  document.addEventListener("keydown", function (e) { if (e.key === "Escape" && selected) select(null); });

  // ---------- bar: filter panel and notes as overlays, state of the bar ----------
  // The panel is a <details>, so it works without script; here it only gains the stored state, Escape,
  // aria-expanded and the chip with the count of active filters.
  var chip = document.getElementById("map-chip"), opts = document.getElementById("map-opts"),
    optsSum = document.getElementById("map-opts-sum"), hint = document.getElementById("map-hint"),
    hintSum = document.getElementById("map-hint-sum"), KEY = "kinfile.map.filters";
  function store(v) { try { if (v == null) return localStorage.getItem(KEY); localStorage.setItem(KEY, v); } catch (e) { /* no storage: the default stays */ } return null; }
  function updateBar() {
    var n = 0, off = D.kinds.some(function (k) { return !active[k.id]; });
    if (off) n++;
    if (from != null || to != null) n++;
    if (waysOn) n++;
    var c = document.getElementById("map-fcount");
    if (c) c.textContent = n ? " (" + n + ")" : "";
    if (chip) {
      chip.hidden = !waysOn;
      if (waysOn) {
        var t = who ? T.mapchip.replace("{n}", labels[who] || "") : T.mapchipall;
        chip.textContent = "";
        chip.appendChild(h("span", { "class": "chip-t" }, t));
        chip.appendChild(h("span", { "aria-hidden": "true" }, " ✕"));
        chip.setAttribute("title", T.mapchipreset + ": " + t);
        chip.setAttribute("aria-label", T.mapchipreset + ": " + t);
      }
    }
  }
  function updateHint() {
    var n = D.missing + outsideN, nb = document.getElementById("map-hint-n");
    if (!hint) return;
    hint.hidden = !(n || document.getElementById("map-note").textContent);
    if (nb) nb.textContent = n ? " " + n : "";
  }
  if (chip) chip.addEventListener("click", function () { // the chip switches the paths off and clears the person
    waysOn = false; who = null; waysCb.checked = false; personIn.value = ""; personClear.hidden = true;
    refresh();
    optsSum.focus();
  });
  function expanded(d, sum) { sum.setAttribute("aria-expanded", d.open ? "true" : "false"); }
  if (opts && hint) {
    opts.open = store() === "open";
    expanded(opts, optsSum); expanded(hint, hintSum);
    opts.addEventListener("toggle", function () {
      expanded(opts, optsSum);
      store(opts.open ? "open" : "closed");
      if (opts.open) hint.open = false;
    });
    hint.addEventListener("toggle", function () { expanded(hint, hintSum); if (hint.open) opts.open = false; });
    document.addEventListener("keydown", function (e) {
      if (e.key !== "Escape") return;
      [[opts, optsSum], [hint, hintSum]].forEach(function (p) {
        if (!p[0].open) return;
        var inside = p[0].contains(document.activeElement);
        p[0].open = false;
        if (inside) p[1].focus();
      });
    });
    document.addEventListener("pointerdown", function (e) { // the notes are a pop-up: a tap elsewhere closes them
      if (hint.open && !hint.contains(e.target)) hint.open = false;
    });
  }

  // ---------- start ----------
  var note = document.getElementById("map-note");
  if (!D.places.length) note.textContent = T.mapnone;
  else if (D.missing) note.textContent = T.mapmissing.replace("{n}", D.missing);
  else note.hidden = true;
  if (!D.places.length && D.missing) note.textContent = T.mapnone + " " + T.mapmissing.replace("{n}", D.missing);
  updateHint();
  refresh();
  fitMarkers();
  if (window.ResizeObserver) {
    var first = true;
    new ResizeObserver(function () { if (first) { first = false; return; } place(); }).observe(host);
  }
  window.addEventListener("resize", function () { place(); });
})();

/* kinfile map page: places of the events on a bundled base map (mapbase.js). No tiles, no requests, works from
   file://. Pan: drag or arrow keys; zoom: wheel, pinch, + and - buttons. */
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
  var layer = el("g", { "class": "markers" });
  svg.appendChild(world);
  svg.appendChild(layer);
  host.appendChild(svg);

  // ---------- state ----------
  var view = { k: 1, x: 0, y: 0 };
  var MINK = 2, MAXK = 4000;
  var active = {}, from = null, to = null, selected = null;
  D.kinds.forEach(function (k) { active[k.id] = true; });

  var markers = D.places.map(function (pl) {
    var g = el("g", { "class": "mk", tabindex: "0", role: "button" });
    var shape = el("path"), label = el("text", { "class": "n", "text-anchor": "middle", dy: "0.35em" });
    g.appendChild(shape);
    g.appendChild(label);
    layer.appendChild(g);
    var m = { pl: pl, g: g, shape: shape, label: label, wx: mx(pl.lon), wy: my(pl.lat), shown: [] };
    g.addEventListener("click", function () { if (!moved) select(m); });
    g.addEventListener("keydown", function (e) { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); select(m); } });
    return m;
  });

  function passes(ev) {
    if (!active[ev.k]) return false;
    if (from == null && to == null) return true;
    if (!ev.y) return false;
    return (from == null || ev.y >= from) && (to == null || ev.y <= to);
  }

  function refresh() {
    markers.forEach(function (m) {
      m.shown = m.pl.e.filter(passes);
      var n = m.shown.length;
      m.g.setAttribute("visibility", n ? "visible" : "hidden");
      if (!n) return;
      var count = {}, best = "other", bestN = -1;
      m.shown.forEach(function (ev) { count[ev.k] = (count[ev.k] || 0) + 1; });
      D.kinds.forEach(function (k) { if ((count[k.id] || 0) > bestN) { best = k.id; bestN = count[k.id] || 0; } });
      var r = Math.min(17, 9 + Math.sqrt(n) * 1.6);
      m.r = r;
      m.shape.setAttribute("d", symPath(best, r));
      m.g.setAttribute("class", "mk k-" + best + (selected === m ? " sel" : ""));
      m.label.textContent = n > 1 ? String(n) : "";
      m.g.setAttribute("aria-label", m.pl.n + ", " + n + " " + T.mapevents);
    });
    if (selected) showInfo(selected);
  }

  function place() {
    world.setAttribute("transform", "translate(" + view.x + " " + view.y + ") scale(" + view.k + ")");
    markers.forEach(function (m) {
      m.g.setAttribute("transform", "translate(" + (m.wx * view.k + view.x).toFixed(1) + " " + (m.wy * view.k + view.y).toFixed(1) + ")");
    });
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
    var mlon = median(vis.map(function (m) { return [m.pl.lon, m.shown.length]; }));
    var mlat = median(vis.map(function (m) { return [m.pl.lat, m.shown.length]; }));
    var withD = vis.map(function (m) {
      var dx = (m.pl.lon - mlon) * Math.cos(mlat * Math.PI / 180), dy = m.pl.lat - mlat;
      return { m: m, d: Math.hypot(dx, dy) };
    }).sort(function (a, b) { return a.d - b.d; });
    var total = vis.reduce(function (n, m) { return n + m.shown.length; }, 0), acc = 0, keep = [], last = 0, i = 0;
    for (; i < withD.length && acc < 0.8 * total; i++) { acc += withD[i].m.shown.length; keep.push(withD[i].m); last = withD[i].d; }
    for (; i < withD.length && withD[i].d <= 1.5 * last + 2; i++) { keep.push(withD[i].m); last = withD[i].d; }
    return keep;
  }
  function outside(n) {
    var o = document.getElementById("map-outside"), b = document.getElementById("map-all");
    if (o) o.textContent = n ? T.mapoutside.replace("{n}", n) : "";
    if (b) b.hidden = !n;
  }
  function fitMarkers(everything) {
    var vis = markers.filter(function (m) { return m.shown.length; });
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

  // ---------- filters collapse on a narrow screen ----------
  (function () {
    var bar = document.getElementById("map-tools"), tg = document.getElementById("map-tools-toggle");
    if (!bar || !tg || !window.matchMedia) return;
    var mq = window.matchMedia("(max-width: 600px)");
    function set(collapsed) { bar.classList.toggle("collapsed", collapsed); tg.setAttribute("aria-expanded", collapsed ? "false" : "true"); }
    set(mq.matches);
    tg.addEventListener("click", function () { set(!bar.classList.contains("collapsed")); });
    if (mq.addEventListener) mq.addEventListener("change", function (e) { set(e.matches); });
  })();

  // ---------- start ----------
  var note = document.getElementById("map-note");
  if (!D.places.length) note.textContent = T.mapnone;
  else if (D.missing) note.textContent = T.mapmissing.replace("{n}", D.missing);
  else note.hidden = true;
  if (!D.places.length && D.missing) note.textContent = T.mapnone + " " + T.mapmissing.replace("{n}", D.missing);
  refresh();
  fitMarkers();
  if (window.ResizeObserver) {
    var first = true;
    new ResizeObserver(function () { if (first) { first = false; return; } place(); }).observe(host);
  }
  window.addEventListener("resize", function () { place(); });
})();

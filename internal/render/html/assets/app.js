/* kinfile site script: tree, search, table filter/sort, lightbox. Works offline from file://. */
(function () {
  "use strict";

  // ---------- helpers ----------
  function fold(s) {
    return (s || "").toLowerCase()
      .replace(/ä/g, "ae").replace(/ö/g, "oe").replace(/ü/g, "ue").replace(/ß/g, "ss")
      .normalize("NFD").replace(/[̀-ͯ]/g, "");
  }
  function el(name, attrs, text) {
    var e = document.createElementNS("http://www.w3.org/2000/svg", name);
    for (var k in attrs) e.setAttribute(k, attrs[k]);
    if (text != null) e.textContent = text;
    return e;
  }
  function h(name, attrs, text) {
    var e = document.createElement(name);
    for (var k in attrs || {}) e.setAttribute(k, attrs[k]);
    if (text != null) e.textContent = text;
    return e;
  }

  // ---------- print buttons ----------
  document.querySelectorAll("[data-print]").forEach(function (b) {
    b.addEventListener("click", function () { window.print(); });
  });

  // ---------- table filter ----------
  document.querySelectorAll("input[data-filter]").forEach(function (input) {
    var box = document.getElementById(input.getAttribute("data-filter"));
    if (!box) return;
    input.addEventListener("input", function () {
      var q = fold(input.value.trim());
      box.querySelectorAll("tbody tr").forEach(function (tr) {
        tr.hidden = q !== "" && fold(tr.textContent).indexOf(q) < 0;
      });
      box.querySelectorAll("section").forEach(function (sec) {
        var head = sec.querySelector("h2");
        var headHit = q !== "" && head && fold(head.textContent).indexOf(q) >= 0;
        if (headHit) sec.querySelectorAll("tbody tr").forEach(function (tr) { tr.hidden = false; });
        var any = sec.querySelector("tbody tr:not([hidden])");
        sec.hidden = q !== "" && !any && !headHit;
      });
    });
  });

  // ---------- table sort ----------
  document.querySelectorAll("table.sortable").forEach(function (table) {
    table.querySelectorAll("th[data-sort]").forEach(function (th, col) {
      th.tabIndex = 0;
      function sort() {
        var asc = th.getAttribute("aria-sort") !== "ascending";
        table.querySelectorAll("th").forEach(function (o) { o.removeAttribute("aria-sort"); });
        th.setAttribute("aria-sort", asc ? "ascending" : "descending");
        var num = th.getAttribute("data-sort") === "num";
        var body = table.tBodies[0];
        var rows = Array.prototype.slice.call(body.rows);
        rows.sort(function (a, b) {
          var x = a.cells[col], y = b.cells[col];
          var vx = x.getAttribute("data-v") || x.textContent, vy = y.getAttribute("data-v") || y.textContent;
          var r = num ? (parseFloat(vx) || 0) - (parseFloat(vy) || 0) : fold(vx).localeCompare(fold(vy));
          return asc ? r : -r;
        });
        rows.forEach(function (r) { body.appendChild(r); });
      }
      th.addEventListener("click", sort);
      th.addEventListener("keydown", function (e) { if (e.key === "Enter") sort(); });
    });
  });

  // ---------- lightbox ----------
  (function () {
    var box = document.getElementById("lightbox");
    var links = Array.prototype.slice.call(document.querySelectorAll("a.lb"));
    if (!box || !links.length) return;
    var img = box.querySelector("img"), cap = box.querySelector("figcaption"), cur = 0, last = null;
    function show(i) {
      cur = (i + links.length) % links.length;
      img.src = links[cur].getAttribute("href");
      cap.textContent = links[cur].getAttribute("data-caption") || "";
    }
    function close() { box.hidden = true; img.removeAttribute("src"); if (last) last.focus(); }
    links.forEach(function (a, i) {
      a.addEventListener("click", function (e) {
        e.preventDefault(); last = a; show(i); box.hidden = false; box.querySelector(".lb-close").focus();
      });
    });
    box.querySelector(".lb-close").addEventListener("click", close);
    box.querySelector(".lb-prev").addEventListener("click", function () { show(cur - 1); });
    box.querySelector(".lb-next").addEventListener("click", function () { show(cur + 1); });
    box.addEventListener("click", function (e) { if (e.target === box) close(); });
    document.addEventListener("keydown", function (e) {
      if (box.hidden) return;
      if (e.key === "Escape") close();
      if (e.key === "ArrowLeft") show(cur - 1);
      if (e.key === "ArrowRight") show(cur + 1);
    });
  })();

  // ---------- tree ----------
  var dataEl = document.getElementById("kf-data");
  var host = document.getElementById("tree");
  if (!dataEl || !host) return;
  var D = JSON.parse(dataEl.textContent);
  var P = D.people, T = D.text;
  var ids = Object.keys(P).sort();
  if (!ids.length) return;

  var kids = {}, partners = {};
  ids.forEach(function (id) {
    (P[id].p || []).forEach(function (pr) {
      (kids[pr[0]] = kids[pr[0]] || []).push({ id: id, t: pr[1] || "" });
    });
  });
  (D.families || []).forEach(function (f) {
    f.p.forEach(function (a) {
      f.p.forEach(function (b) {
        if (a !== b) (partners[a] = partners[a] || []).push({ id: b, fam: f });
      });
    });
  });

  var W = 184, H = 54, GX = 22, GY = 64, UNIT = W + GX;
  var up = 3, down = 2;
  var focus = (location.hash || "").slice(1);
  if (!P[focus]) focus = P[D.root] ? D.root : ids[0];

  var svg = el("svg", { role: "group", "aria-label": "Tree" });
  var view = el("g", {});
  svg.appendChild(view);
  host.appendChild(svg);
  var zoom = { k: 1, x: 0, y: 0 };
  function applyZoom() { view.setAttribute("transform", "translate(" + zoom.x + "," + zoom.y + ") scale(" + zoom.k + ")"); }

  // Parents shown as ancestors: biological group, otherwise the first group.
  function parentsOf(id) {
    var ps = P[id].p || [], bio = ps.filter(function (p) { return !p[1] || p[1] === "biological"; });
    var group = bio.length ? bio : ps.filter(function (p) { return p[1] === (ps[0] || [])[1]; });
    group = group.slice(0, 2);
    group.sort(function (a, b) {
      var sa = (P[a[0]] || {}).s === "f" ? 1 : 0, sb = (P[b[0]] || {}).s === "f" ? 1 : 0;
      return sa - sb;
    });
    return group;
  }
  function childrenOf(id) { return kids[id] || []; }

  function render() {
    while (view.firstChild) view.removeChild(view.firstChild);
    var links = el("g", {}), nodes = el("g", {});
    view.appendChild(links); view.appendChild(nodes);
    var placed = [];

    function node(id, x, y) {
      var p = P[id];
      var cls = "node " + (p.s || "u") + (p.h ? " hidden" : "") + (id === focus ? " focus" : "");
      var g = el("g", { "class": cls, transform: "translate(" + (x - W / 2) + "," + (y - H / 2) + ")", tabindex: "0", role: "button", "data-id": id });
      var sym = p.h ? "" : (p.s === "m" ? "♂ " : p.s === "f" ? "♀ " : "");
      g.appendChild(el("title", {}, p.n + (p.y ? " (" + p.y + ")" : "")));
      g.appendChild(el("rect", { width: W, height: H, rx: 7 }));
      var name = sym + p.n;
      if (name.length > 25) name = name.slice(0, 24) + "…";
      g.appendChild(el("text", { x: 10, y: 22 }, name));
      if (p.y) g.appendChild(el("text", { x: 10, y: 41, "class": "y" }, p.y));
      nodes.appendChild(g);
      placed.push([x, y]);
    }
    function link(d, cls) { links.appendChild(el("path", { d: d, "class": "link " + (cls || "") })); }
    function elbow(x1, y1, x2, y2, cls) {
      var my = (y1 + y2) / 2;
      link("M" + x1 + "," + y1 + "V" + my + "H" + x2 + "V" + y2, cls);
    }

    // Ancestors: binary slots per generation.
    var depthUsed = 0;
    (function scan(id, g) {
      if (g > depthUsed) depthUsed = g;
      if (g >= up) return;
      parentsOf(id).forEach(function (pr) { if (P[pr[0]]) scan(pr[0], g + 1); });
    })(focus, 0);
    var span = Math.pow(2, depthUsed) * UNIT;
    (function anc(id, g, idx, x, y) {
      if (g >= up) return;
      var ps = parentsOf(id);
      ps.forEach(function (pr, k) {
        if (!P[pr[0]]) return;
        var n = Math.pow(2, g + 1), slot = idx * 2 + (ps.length === 1 ? (P[pr[0]].s === "f" ? 1 : 0) : k);
        var px = (slot + 0.5) * span / n - span / 2, py = -(g + 1) * (H + GY);
        elbow(x, y - H / 2, px, py + H / 2, pr[1] && pr[1] !== "biological" ? "nonbio" : "");
        node(pr[0], px, py);
        anc(pr[0], g + 1, slot, px, py);
      });
    })(focus, 0, 0, 0, 0);

    // Focus and partners (first right, second left, then alternating further out).
    node(focus, 0, 0);
    var ps = [], seen = {};
    (partners[focus] || []).forEach(function (q) { if (!seen[q.id] && P[q.id]) { seen[q.id] = 1; ps.push(q); } });
    var anchors = [];
    ps.forEach(function (q, k) {
      var side = k % 2 === 0 ? 1 : -1, dist = Math.floor(k / 2) + 1;
      var x = side * dist * (UNIT + 40);
      link("M" + (side * W / 2) + ",0H" + (x - side * W / 2), "partner");
      // Anchor for the children line: in the gap next to this partner.
      var ax = dist === 1 ? x / 2 : x - side * (W / 2 + 20);
      if (q.fam.t === "marriage") links.appendChild(el("text", { x: ax - 6, y: -6, "class": "famlabel" }, "⚭"));
      node(q.id, x, 0);
      anchors.push({ partner: q.id, x: ax });
    });

    // Descendants: children grouped by the other parent.
    var widthCache = {};
    function width(id, d) {
      var key = id + "/" + d;
      if (widthCache[key] != null) return widthCache[key];
      var w = 1;
      if (d < down) {
        var cs = childrenOf(id), sum = 0;
        cs.forEach(function (c) { sum += width(c.id, d + 1); });
        if (sum > w) w = sum;
      }
      return (widthCache[key] = w);
    }
    function placeKids(id, d, left, px, py, list) {
      if (d > down) return;
      list.forEach(function (c) {
        var w = width(c.id, d), cx = left + w * UNIT / 2, cy = d * (H + GY);
        elbow(px, py, cx, cy - H / 2, c.t && c.t !== "biological" ? "nonbio" : "");
        node(c.id, cx, cy);
        if (d < down) placeKids(c.id, d + 1, left, cx, cy + H / 2, childrenOf(c.id));
        left += w * UNIT;
      });
    }
    if (down > 0) {
      var groups = [], all = childrenOf(focus), used = {};
      anchors.forEach(function (a) {
        var list = all.filter(function (c) {
          return !used[c.id] && (P[c.id].p || []).some(function (pr) { return pr[0] === a.partner; });
        });
        list.forEach(function (c) { used[c.id] = 1; });
        if (list.length) groups.push({ x: a.x, list: list });
      });
      var rest = all.filter(function (c) { return !used[c.id]; });
      if (rest.length) groups.push({ x: 0, list: rest, own: true });
      groups.sort(function (a, b) { return a.x - b.x; });
      var total = 0;
      groups.forEach(function (g) { g.list.forEach(function (c) { total += width(c.id, 1); }); });
      var left = -total * UNIT / 2;
      groups.forEach(function (g) {
        var gw = 0;
        g.list.forEach(function (c) { gw += width(c.id, 1); });
        placeKids(focus, 1, left, g.x, g.own ? H / 2 : 0, g.list);
        left += gw * UNIT;
      });
    }

    // Fit view.
    var minX = Infinity, maxX = -Infinity, minY = Infinity, maxY = -Infinity;
    placed.forEach(function (p) {
      minX = Math.min(minX, p[0] - W / 2); maxX = Math.max(maxX, p[0] + W / 2);
      minY = Math.min(minY, p[1] - H / 2); maxY = Math.max(maxY, p[1] + H / 2);
    });
    fit(minX, maxX, minY, maxY);
    info();
    if (history.replaceState) history.replaceState(null, "", "#" + focus);
  }

  var bbox = null;
  function fit(minX, maxX, minY, maxY) {
    bbox = [minX, maxX, minY, maxY];
    var cw = host.clientWidth || 800, ch = host.clientHeight || 600, pad = 30;
    var k = Math.min(1, (cw - pad) / (maxX - minX), (ch - pad) / (maxY - minY));
    if (k < 0.35) {
      k = 0.35;
      zoom = { k: k, x: cw / 2, y: ch / 2 };
    } else {
      zoom = { k: k, x: cw / 2 - k * (minX + maxX) / 2, y: ch / 2 - k * (minY + maxY) / 2 };
    }
    applyZoom();
  }

  function info() {
    var box = document.getElementById("tree-info");
    if (!box) return;
    box.textContent = "";
    var p = P[focus];
    var head = h("h2", {}, p.n + (p.y ? " (" + p.y + ")" : ""));
    box.appendChild(head);
    if (p.u) {
      var a = h("a", { href: p.u, "class": "button" }, "📄 " + T.openfile);
      box.appendChild(h("p")).appendChild(a);
    }
    function list(label, items) {
      var sec = h("div");
      sec.appendChild(h("strong", {}, label + ": "));
      if (!items.length) sec.appendChild(document.createTextNode(T.none));
      items.forEach(function (id, i) {
        if (i) sec.appendChild(document.createTextNode(", "));
        var b = h("button", { type: "button" }, P[id].n + (P[id].y ? " (" + P[id].y + ")" : ""));
        b.addEventListener("click", function () { setFocus(id); });
        sec.appendChild(b);
      });
      box.appendChild(sec);
    }
    list(T.parents, (p.p || []).map(function (x) { return x[0]; }).filter(function (id) { return P[id]; }));
    var pl = [], seen = {};
    (partners[focus] || []).forEach(function (q) { if (!seen[q.id] && P[q.id]) { seen[q.id] = 1; pl.push(q.id); } });
    list(T.partners, pl);
    list(T.children, (kids[focus] || []).map(function (c) { return c.id; }));
    var sib = {};
    (p.p || []).forEach(function (pr) {
      (kids[pr[0]] || []).forEach(function (c) { if (c.id !== focus) sib[c.id] = 1; });
    });
    list(T.siblings, Object.keys(sib).sort());
  }

  function setFocus(id) {
    if (!P[id]) return;
    focus = id;
    render();
  }

  // Pointer handling: drag to pan, pinch/wheel to zoom, click to focus, double click to open.
  var pointers = {}, drag = null, clickTimer = null;
  function zoomAt(f, cx, cy) {
    var k = Math.max(0.15, Math.min(3, zoom.k * f));
    zoom.x = cx - (cx - zoom.x) * k / zoom.k;
    zoom.y = cy - (cy - zoom.y) * k / zoom.k;
    zoom.k = k;
    applyZoom();
  }
  function local(e) { var r = host.getBoundingClientRect(); return [e.clientX - r.left, e.clientY - r.top]; }
  host.addEventListener("wheel", function (e) {
    e.preventDefault();
    var p = local(e);
    zoomAt(e.deltaY < 0 ? 1.12 : 1 / 1.12, p[0], p[1]);
  }, { passive: false });
  host.addEventListener("pointerdown", function (e) {
    pointers[e.pointerId] = local(e);
    // Remember the node now: pointer capture retargets later events to the host.
    var n = e.target.closest && e.target.closest("g.node");
    drag = { start: local(e), x: zoom.x, y: zoom.y, moved: false, dist: null, node: n };
    host.setPointerCapture(e.pointerId);
  });
  host.addEventListener("pointermove", function (e) {
    if (!drag || !pointers[e.pointerId]) return;
    pointers[e.pointerId] = local(e);
    var ps = Object.keys(pointers).map(function (k) { return pointers[k]; });
    if (ps.length === 2) {
      var d = Math.hypot(ps[0][0] - ps[1][0], ps[0][1] - ps[1][1]);
      if (drag.dist) zoomAt(d / drag.dist, (ps[0][0] + ps[1][0]) / 2, (ps[0][1] + ps[1][1]) / 2);
      drag.dist = d; drag.moved = true;
      return;
    }
    var p = local(e), dx = p[0] - drag.start[0], dy = p[1] - drag.start[1];
    if (Math.abs(dx) + Math.abs(dy) > 5) { drag.moved = true; host.classList.add("dragging"); }
    if (drag.moved) { zoom.x = drag.x + dx; zoom.y = drag.y + dy; applyZoom(); }
  });
  function end(e) {
    delete pointers[e.pointerId];
    host.classList.remove("dragging");
    if (!drag) return;
    var moved = drag.moved, g = drag.node;
    if (Object.keys(pointers).length === 0) drag = null;
    if (moved || e.type === "pointercancel") return;
    if (!g) return;
    var id = g.getAttribute("data-id");
    if (clickTimer && clickTimer.id === id) {
      clearTimeout(clickTimer.t); clickTimer = null;
      if (P[id].u) location.href = P[id].u;
      return;
    }
    if (clickTimer) clearTimeout(clickTimer.t);
    clickTimer = { id: id, t: setTimeout(function () { clickTimer = null; if (id !== focus) setFocus(id); }, 260) };
  }
  host.addEventListener("pointerup", end);
  host.addEventListener("pointercancel", end);
  host.addEventListener("keydown", function (e) {
    var g = e.target.closest && e.target.closest("g.node");
    if (g && e.key === "Enter") {
      var id = g.getAttribute("data-id");
      if (id === focus && P[id].u) location.href = P[id].u; else setFocus(id);
    }
    if (e.key === "+" || e.key === "=") zoomAt(1.2, host.clientWidth / 2, host.clientHeight / 2);
    if (e.key === "-") zoomAt(1 / 1.2, host.clientWidth / 2, host.clientHeight / 2);
  });

  function btn(id, fn) { var b = document.getElementById(id); if (b) b.addEventListener("click", fn); }
  btn("zoom-in", function () { zoomAt(1.2, host.clientWidth / 2, host.clientHeight / 2); });
  btn("zoom-out", function () { zoomAt(1 / 1.2, host.clientWidth / 2, host.clientHeight / 2); });
  btn("zoom-reset", function () { if (bbox) fit.apply(null, bbox); });
  var upSel = document.getElementById("tree-up"), downSel = document.getElementById("tree-down");
  if (upSel) { up = +upSel.value; upSel.addEventListener("change", function () { up = +upSel.value; render(); }); }
  if (downSel) { down = +downSel.value; downSel.addEventListener("change", function () { down = +downSel.value; render(); }); }
  window.addEventListener("hashchange", function () {
    var id = location.hash.slice(1);
    if (P[id] && id !== focus) setFocus(id);
  });

  // Search.
  var input = document.getElementById("tree-search"), results = document.getElementById("tree-results");
  if (input && results) {
    var index = ids.filter(function (id) { return !P[id].h; }).map(function (id) {
      return { id: id, k: fold(P[id].n + " " + (P[id].q || "") + " " + id) };
    });
    input.addEventListener("input", function () {
      var q = fold(input.value.trim());
      results.textContent = "";
      if (!q) { results.hidden = true; return; }
      var words = q.split(/\s+/);
      var hits = index.filter(function (x) { return words.every(function (w) { return x.k.indexOf(w) >= 0; }); }).slice(0, 12);
      hits.forEach(function (x) {
        var b = h("button", { type: "button" }, P[x.id].n + (P[x.id].y ? " (" + P[x.id].y + ")" : ""));
        b.addEventListener("click", function () { results.hidden = true; input.value = ""; setFocus(x.id); host.focus(); });
        results.appendChild(h("li")).appendChild(b);
      });
      results.hidden = hits.length === 0;
    });
    input.addEventListener("keydown", function (e) {
      if (e.key === "Enter") { var b = results.querySelector("button"); if (b) b.click(); }
      if (e.key === "Escape") { results.hidden = true; }
    });
  }

  render();
  window.addEventListener("resize", function () { if (bbox) fit.apply(null, bbox); });
})();

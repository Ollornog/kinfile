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

  // ---------- navigation overlay (full-window pages) ----------
  (function () {
    var btn = document.getElementById("menu-btn"), nav = document.getElementById("nav");
    if (!btn || !nav) return;
    var back = document.getElementById("nav-backdrop");
    function set(open) {
      document.body.classList.toggle("nav-open", open);
      btn.setAttribute("aria-expanded", open ? "true" : "false");
      if (open) { var a = nav.querySelector("nav a"); if (a) a.focus(); } else btn.focus();
    }
    btn.addEventListener("click", function (e) { e.preventDefault(); set(!document.body.classList.contains("nav-open")); });
    if (back) back.addEventListener("click", function () { set(false); });
    var close = nav.querySelector(".menu-close");
    if (close) close.addEventListener("click", function (e) { e.preventDefault(); set(false); });
    document.addEventListener("keydown", function (e) {
      if (e.key === "Escape" && document.body.classList.contains("nav-open")) set(false);
    });
  })();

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

  var W = 196, H = 62, GX = 20, GY = 56, UNIT = W + GX;
  var up = 3, down = 2, MAXG = 40;
  // Per person, set by its round buttons: shown parents (openUp) and children (openDown). Without an entry the
  // generation settings decide.
  var openUp = {}, openDown = {}, openSib = {}, sibAll = false;
  function upOpen(id, g) { return g < MAXG && (id in openUp ? openUp[id] : g < up); }
  function downOpen(id, d) { return d < MAXG && (id in openDown ? openDown[id] : d < down); }
  function sibOpen(id) { return id in openSib ? openSib[id] : sibAll; }
  // Brothers and sisters, half siblings included, oldest first.
  function born(id) { var m = /\d{4}/.exec(P[id].y || ""); return m ? +m[0] : 9999; }
  function siblingsOf(id) {
    var seen = {}, out = [];
    seen[id] = 1;
    (P[id].p || []).forEach(function (pr) {
      (kids[pr[0]] || []).forEach(function (c) { if (!seen[c.id] && P[c.id]) { seen[c.id] = 1; out.push(c.id); } });
    });
    return out.sort(function (a, b) { return born(a) - born(b) || (a < b ? -1 : 1); });
  }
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

  function render(keep) {
    while (view.firstChild) view.removeChild(view.firstChild);
    var links = el("g", {}), nodes = el("g", {}), togs = el("g", {});
    view.appendChild(links); view.appendChild(nodes); view.appendChild(togs);
    var placed = [];

    function node(id, x, y) {
      var p = P[id];
      var cls = "node " + (p.s || "u") + (p.h ? " hidden" : "") + (id === focus ? " focus" : "");
      var g = el("g", { "class": cls, transform: "translate(" + (x - W / 2) + "," + (y - H / 2) + ")", tabindex: "0", role: "button", "data-id": id });
      var sym = p.h ? "" : (p.s === "m" ? "♂ " : p.s === "f" ? "♀ " : "");
      g.appendChild(el("title", {}, p.n + (p.y ? " (" + p.y + ")" : "") + (p.a ? "\n" + p.a.join("\n") : "")));
      g.appendChild(el("rect", { width: W, height: H, rx: 7 }));
      // Full name on up to two lines; only a third line's worth is cut.
      var lines = wrap(sym + p.n, 27);
      lines.forEach(function (line, i) {
        g.appendChild(el("text", { x: 10, y: (lines.length > 1 ? 18 : 24) + i * 16 }, line));
      });
      if (p.y) g.appendChild(el("text", { x: 10, y: lines.length > 1 ? 53 : 45, "class": "y" }, p.y));
      nodes.appendChild(g);
      placed.push([x, y]);
    }
    // Round button on the top (parents) or bottom (children) edge of a box.
    function toggle(id, dir, x, y, open) {
      var label = T[(open ? "hide" : "show") + (dir === "up" ? "parents" : dir === "down" ? "children" : "siblings")];
      var g = el("g", { "class": "tog" + (open ? " open" : ""), transform: "translate(" + x + "," + y + ")",
        tabindex: "0", role: "button", "aria-label": label, "aria-expanded": open ? "true" : "false",
        "data-id": id, "data-dir": dir });
      g.appendChild(el("title", {}, label));
      g.appendChild(el("circle", { r: 10 }));
      var arrow = (dir === "left") === open ? "M-2,-5L3,0L-2,5" : "M2,-5L-3,0L2,5";
      g.appendChild(el("path", { d: dir === "up" || dir === "down" ? (open ? "M-5,0H5" : "M-5,0H5M0,-5V5") : arrow }));
      togs.appendChild(g);
    }
    function link(d, cls) { links.appendChild(el("path", { d: d, "class": "link " + (cls || "") })); }
    function elbow(x1, y1, x2, y2, cls) {
      var my = (y1 + y2) / 2;
      link("M" + x1 + "," + y1 + "V" + my + "H" + x2 + "V" + y2, cls);
    }

    // Ancestors: each person gets as much width as its own ancestors need (at least one box), so
    // missing ancestors leave no empty slots. The father's line goes left, the mother's right.
    function known(id) { return parentsOf(id).filter(function (pr) { return P[pr[0]]; }); }
    // Lay out bottom-up: a person stands centred between its own parents, a person without shown parents
    // takes one box of width. Each block reaches from left to t.r, so neighbouring lines never overlap. Siblings
    // stand on the outer side: the father's line to the left, the mother's to the right.
    function shiftTree(t, dx) {
      t.x += dx;
      t.sibs.forEach(function (b) { b.x += dx; });
      t.kids.forEach(function (c) { shiftTree(c, dx); });
    }
    function lay(id, g, left, side) {
      var t = { id: id, kids: [], sibs: [], side: side }, cur = left;
      if (upOpen(id, g)) {
        var ps = known(id);
        ps.forEach(function (pr, k) {
          var sd = ps.length === 2 ? (k === 0 ? -1 : 1) : (P[pr[0]].s === "f" ? 1 : -1);
          var c = lay(pr[0], g + 1, cur, sd);
          c.t = pr[1];
          t.kids.push(c);
          cur = c.r;
        });
      }
      t.x = t.kids.length ? (t.kids[0].x + t.kids[t.kids.length - 1].x) / 2 : left + UNIT / 2;
      var r = t.kids.length ? cur : left + UNIT;
      t.sib = g > 0 ? siblingsOf(id) : [];
      if (t.sib.length && sibOpen(id)) {
        var n = t.sib.length;
        if (side < 0) {
          var room = t.x - UNIT / 2 - n * UNIT;
          if (room < left) { shiftTree(t, left - room); r += left - room; }
          t.sib.forEach(function (b, i) { t.sibs.push({ id: b, x: t.x - (n - i) * UNIT }); });
        } else {
          t.sib.forEach(function (b, i) { t.sibs.push({ id: b, x: t.x + (i + 1) * UNIT }); });
          r = Math.max(r, t.x + UNIT / 2 + n * UNIT);
        }
      }
      t.r = r;
      return t;
    }
    var tree = lay(focus, 0, 0, -1), shift = tree.x;
    (function draw(t, g) {
      var y = -g * (H + GY), top = y - H / 2, bar = top - GY / 2;
      if (known(t.id).length && g < MAXG) toggle(t.id, "up", t.x - shift, top, t.kids.length > 0);
      if (t.sib && t.sib.length) toggle(t.id, t.side < 0 ? "left" : "right", t.x - shift + t.side * W / 2, y, t.sibs.length > 0);
      t.sibs.forEach(function (b) {
        link("M" + (b.x - shift) + "," + top + "V" + bar + "H" + (t.x - shift) + "V" + top, "sib");
        node(b.id, b.x - shift, y);
      });
      t.kids.forEach(function (c) {
        var px = c.x - shift, py = -(g + 1) * (H + GY);
        elbow(t.x - shift, top, px, py + H / 2, c.t && c.t !== "biological" ? "nonbio" : "");
        node(c.id, px, py);
        draw(c, g + 1);
      });
    })(tree, 0);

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

    // Siblings of the focus person: to the left, beyond a partner standing there.
    var fsib = siblingsOf(focus);
    if (fsib.length) {
      var edge = Math.min.apply(null, [0].concat(ps.map(function (q, k) { return k % 2 ? -(Math.floor(k / 2) + 1) * (UNIT + 40) : 0; })));
      toggle(focus, "left", edge - W / 2, 0, sibOpen(focus));
      if (sibOpen(focus)) fsib.forEach(function (b, i) {
        var bx = edge - (fsib.length - i) * UNIT - 20, top = -H / 2;
        link("M" + bx + "," + top + "V" + (top - GY / 2) + "H0V" + top, "sib");
        node(b, bx, 0);
      });
    }

    // Descendants: children grouped by the other parent.
    var widthCache = {};
    function width(id, d) {
      var key = id + "/" + d;
      if (widthCache[key] != null) return widthCache[key];
      var w = 1;
      if (downOpen(id, d)) {
        var cs = childrenOf(id), sum = 0;
        cs.forEach(function (c) { sum += width(c.id, d + 1); });
        if (sum > w) w = sum;
      }
      return (widthCache[key] = w);
    }
    function placeKids(id, d, left, px, py, list) {
      list.forEach(function (c) {
        var w = width(c.id, d), cx = left + w * UNIT / 2, cy = d * (H + GY), open = downOpen(c.id, d);
        elbow(px, py, cx, cy - H / 2, c.t && c.t !== "biological" ? "nonbio" : "");
        node(c.id, cx, cy);
        if (childrenOf(c.id).length && d < MAXG) toggle(c.id, "down", cx, cy + H / 2, open);
        if (open) placeKids(c.id, d + 1, left, cx, cy + H / 2, childrenOf(c.id));
        left += w * UNIT;
      });
    }
    if (childrenOf(focus).length) toggle(focus, "down", 0, H / 2, downOpen(focus, 0));
    if (downOpen(focus, 0)) {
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
    if (keep) bbox = [minX, maxX, minY, maxY]; else fit(minX, maxX, minY, maxY);
    info();
    if (history.replaceState) history.replaceState(null, "", "#" + focus);
  }

  // Breaks a name into at most two lines at spaces; an overlong second line ends with "…".
  function wrap(s, max) {
    if (s.length <= max) return [s];
    var cut = s.lastIndexOf(" ", max);
    if (cut <= 0) cut = max;
    var rest = s.slice(cut).trim();
    if (rest.length > max) rest = rest.slice(0, max - 1) + "…";
    return [s.slice(0, cut), rest];
  }

  var bbox = null, MINK = 0.5;
  function fit(minX, maxX, minY, maxY) {
    bbox = [minX, maxX, minY, maxY];
    var cw = host.clientWidth || 800, ch = host.clientHeight || 600, pad = 30;
    var k = Math.min(1, (cw - pad) / (maxX - minX), (ch - pad) / (maxY - minY));
    if (k < MINK) {
      // Too wide to read as a whole: fill the height (readable), keep the focus person in the middle
      // without leaving empty space at the sides; drag or zoom out for the rest.
      k = Math.max(MINK, Math.min(1, (ch - pad) / (maxY - minY)));
      var x = cw / 2;
      x = Math.min(x, pad / 2 - k * minX);
      x = Math.max(x, cw - pad / 2 - k * maxX);
      var y = ch / 2 - k * (minY + maxY) / 2;
      if (k * (maxY - minY) > ch - pad) y = ch / 2;
      zoom = { k: k, x: x, y: y };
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
    if (p.a) {
      var nm = h("div", { "class": "names" });
      nm.appendChild(h("strong", {}, T.names + ": "));
      nm.appendChild(document.createTextNode(p.a.join(" · ")));
      box.appendChild(nm);
    }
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

  // Opens or closes the parents or children behind a round button. The button stays where it was on screen.
  function flip(t, keyboard) {
    var id = t.getAttribute("data-id"), dir = t.getAttribute("data-dir"), open = t.getAttribute("aria-expanded") === "true";
    var sel = 'g.tog[data-id="' + id + '"][data-dir="' + dir + '"]';
    var before = t.getBoundingClientRect();
    (dir === "up" ? openUp : dir === "down" ? openDown : openSib)[id] = !open;
    render(true);
    var now = view.querySelector(sel);
    if (!now) return;
    var after = now.getBoundingClientRect();
    zoom.x += before.left - after.left; zoom.y += before.top - after.top;
    applyZoom();
    if (keyboard) now.focus();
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
    var n = e.target.closest && e.target.closest("g.node"), t = e.target.closest && e.target.closest("g.tog");
    drag = { start: local(e), x: zoom.x, y: zoom.y, moved: false, dist: null, node: n, tog: t };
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
    var moved = drag.moved, g = drag.node, t = drag.tog;
    if (Object.keys(pointers).length === 0) drag = null;
    if (moved || e.type === "pointercancel") return;
    if (t) { flip(t, false); return; }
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
    var t = e.target.closest && e.target.closest("g.tog");
    if (t && (e.key === "Enter" || e.key === " ")) { e.preventDefault(); flip(t, true); return; }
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
  function depth(u, d, sib) {
    openUp = {}; openDown = {}; openSib = {};
    if (sib != null) sibAll = sib;
    up = u; down = d;
    if (upSel) upSel.value = String(u);
    if (downSel) downSel.value = String(d);
    render();
  }
  if (upSel) { up = +upSel.value; upSel.addEventListener("change", function () { depth(+upSel.value, down); }); }
  if (downSel) { down = +downSel.value; downSel.addEventListener("change", function () { depth(up, +downSel.value); }); }
  btn("tree-expand", function () { depth(99, 99, true); });
  btn("tree-collapse", function () { depth(0, 0, false); });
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

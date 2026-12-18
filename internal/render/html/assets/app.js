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

  // Brothers and sisters and children are listed oldest first.
  function born(id) { var m = /\d{4}/.exec(P[id].y || ""); return m ? +m[0] : 9999; }
  function byBirth(a, b) { return born(a) - born(b) || (a < b ? -1 : 1); }

  // Parent links per child: [id, type, status, note]; kids[parent] lists the children with the link type.
  var kids = {}, partners = {}, couples = {};
  ids.forEach(function (id) {
    (P[id].p || []).forEach(function (pr) {
      (kids[pr[0]] = kids[pr[0]] || []).push({ id: id, t: pr[1] || "" });
    });
  });
  Object.keys(kids).forEach(function (k) { kids[k].sort(function (a, b) { return byBirth(a.id, b.id); }); });
  // Couples: the families plus the implicit ones (parents of a shared child without a family file, f.x).
  function ckey(a, b) { return a < b ? a + "+" + b : b + "+" + a; }
  (D.families || []).forEach(function (f) {
    if (f.p.length === 2 && !couples[ckey(f.p[0], f.p[1])]) couples[ckey(f.p[0], f.p[1])] = f;
    f.p.forEach(function (a) {
      f.p.forEach(function (b) {
        if (a !== b) (partners[a] = partners[a] || []).push({ id: b, fam: f });
      });
    });
  });
  // A person's partners in the order of the families, each once.
  function partnersOf(id) {
    var seen = {}, out = [];
    (partners[id] || []).forEach(function (q) { if (!seen[q.id] && P[q.id]) { seen[q.id] = 1; out.push(q); } });
    return out;
  }
  function linkOf(kid, pa) {
    var ps = P[kid].p || [];
    for (var i = 0; i < ps.length; i++) if (ps[i][0] === pa) return ps[i];
    return null;
  }
  function norm(t) { return !t || t === "biological" ? "" : t; }
  // Line style and tooltip of the link from a child to its parent(s): dashed for a parent who is not the
  // biological one, dotted with a tooltip for a link that is a hypothesis.
  function linkMeta(kid, pas) {
    var cls = [], tip = "";
    pas.forEach(function (pa, i) {
      var pr = linkOf(kid, pa);
      if (!pr) return;
      if (i === 0 && norm(pr[1])) cls.push("nonbio");
      if (pr[2] === "hypothesis" && !tip) { cls.push("hypo"); tip = T.sthypothesis + (pr[3] ? ": " + pr[3] : ""); }
    });
    return { cls: cls.join(" "), tip: tip };
  }
  // Mark of a couple: ⚭ marriage, ⚯ partnership, ? unknown kind or no family file.
  function famMark(f) {
    var t = f.t === "marriage" || f.t === "partnership" ? f.t : "unknown";
    return {
      sym: t === "marriage" ? "⚭" : t === "partnership" ? "⚯" : "?",
      tip: f.x ? T.implicitcouple : T["ft" + t],
      cls: "partner " + t + (f.x ? " implicit" : "")
    };
  }

  var W = 196, H = 62, GX = 20, GY = 56, UNIT = W + GX;
  // PU: distance between a person and a partner (room for the mark); GAP: extra room between sibling groups.
  var PU = UNIT + 40, GAP = 20;
  var up = 3, down = 2, MAXG = 40;
  // Per person, set by its round buttons: shown parents (openUp) and children (openDown). Without an entry the
  // generation settings decide.
  var openUp = {}, openDown = {}, openSib = {}, sibAll = false;
  function upOpen(id, g) { return g < MAXG && (id in openUp ? openUp[id] : g < up); }
  function downOpen(id, d) { return d < MAXG && (id in openDown ? openDown[id] : d < down); }
  function sibOpen(id) { return id in openSib ? openSib[id] : sibAll; }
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
  function known(id) { return parentsOf(id).filter(function (pr) { return P[pr[0]]; }); }
  function childrenOf(id) { return kids[id] || []; }

  // Brothers and sisters, reached through the parents parentsOf() shows (a step or social parent beside the
  // biological ones brings none). Full siblings share exactly these parents. With split, half siblings form
  // groups per parent couple: the shared parent (pa) and their other parent (co, "" if unknown), in the order of
  // that parent's partners, oldest first within a group; without split they count as full siblings.
  function siblingGroups(id, split) {
    var ps = known(id).map(function (pr) { return pr[0]; }), seen = {}, full = [], half = {}, keys = [], n = 0;
    seen[id] = 1;
    ps.forEach(function (pa) {
      childrenOf(pa).forEach(function (c) {
        if (seen[c.id] || !P[c.id]) return;
        seen[c.id] = 1; n++;
        var shared = ps.filter(function (x) { return linkOf(c.id, x); }), via = shared[0], lt = norm(linkOf(c.id, via)[1]);
        var co = (P[c.id].p || []).filter(function (pr) { return ps.indexOf(pr[0]) < 0 && norm(pr[1]) === lt && P[pr[0]]; })[0];
        if (!split || (shared.length === ps.length && !co)) { full.push(c.id); return; }
        var key = via + "/" + (co ? co[0] : "");
        if (!half[key]) { half[key] = { pa: via, co: co ? co[0] : "", list: [] }; keys.push(key); }
        half[key].list.push(c.id);
      });
    });
    function rank(g) {
      var i = partnersOf(g.pa).map(function (q) { return q.id; }).indexOf(g.co);
      return g.co && i >= 0 ? i : 1e6;
    }
    var groups = keys.map(function (k) { return half[k]; });
    groups.sort(function (a, b) { return ps.indexOf(a.pa) - ps.indexOf(b.pa) || rank(a) - rank(b); });
    return { full: full, half: groups, n: n };
  }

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
    // A line; with a tooltip it gets a wider invisible twin, so the tooltip is easy to reach.
    function link(d, cls, tip, attrs) {
      var p = el("path", { d: d, "class": "link " + (cls || "") });
      for (var k in attrs || {}) p.setAttribute(k, attrs[k]);
      links.appendChild(p);
      if (tip) {
        p.appendChild(el("title", {}, tip));
        var hit = el("path", { d: d, "class": "hit" });
        hit.appendChild(el("title", {}, tip));
        links.appendChild(hit);
      }
      return p;
    }
    function mark(f, x, y) {
      var m = famMark(f), pair = ckey(f.p[0], f.p[1]);
      var t = el("text", { x: x, y: y, "class": "famlabel", "text-anchor": "middle", "data-pair": pair }, m.sym);
      t.appendChild(el("title", {}, m.tip));
      links.appendChild(t);
    }
    // A partner beside a person at (x, y), with the partner line, the couple's mark and the box. A partner next to
    // the person (no lane) gets a straight line with the mark in the gap at ax. A partner beyond another one gets a
    // line that leaves the top of the person's box, runs on its own lane above the nearer partner, comes down in
    // the gap at ax and enters the box from the side; the mark sits on that last piece, next to this partner. So
    // no mark stands on a line between two partners, and the children's line of that couple still starts at ax.
    function partnerAt(id, x, y, q) {
      var s = q.dx > 0 ? 1 : -1, m = famMark(q.fam), inner = x + q.dx - s * W / 2, attrs = { "data-pair": ckey(id, q.id) };
      if (q.lane == null) {
        link("M" + (x + s * W / 2) + "," + y + "H" + inner, m.cls, null, attrs);
        mark(q.fam, x + q.ax, y - 6);
      } else {
        var x0 = x + s * (W / 2 - 14 - 10 * Math.min(q.lane, 2));
        link("M" + x0 + "," + (y - H / 2) + "V" + laneY(y, q.lane) + "H" + (x + q.ax) + "V" + y + "H" + inner,
          m.cls + " lane", null, attrs);
        mark(q.fam, (x + q.ax + inner) / 2, y - 6);
      }
      node(q.id, x + q.dx, y);
    }
    // Height of lane i above a row at y: just above the boxes, below the bars of the row's siblings.
    function laneY(y, i) { return y - H / 2 - 7 - 5 * Math.min(i, 2); }
    // The classes (not biological, hypothesis) every item of a list of line styles shares.
    function common(metas) {
      return metas.map(function (m) { return m.cls ? m.cls.split(" ") : []; }).reduce(function (acc, c) {
        return acc.filter(function (k) { return c.indexOf(k) >= 0; });
      }).join(" ");
    }
    function sharedTip(cls) { return /\bhypo\b/.test(cls) ? T.sthypothesis : null; }
    // The lines from a couple's point (ax, ay) to its children: a stem down to the bar at by, pieces along the bar
    // and a leg into each child (kids: id, x, top, meta). Every piece is drawn once, and a style applies to a
    // piece only if it applies to every child whose line runs through it: a hypothetical child beside a proven one
    // gets a dotted leg, never a dotted line on top of a solid one that would look like a second parent pair.
    function fan(ax, ay, by, kids, pa, cls) {
      var ids = kids.map(function (k) { return k.id; }).join(","), c = common(kids.map(function (k) { return k.meta; }));
      link("M" + ax + "," + ay + "V" + by, (cls + " stem " + c).trim(), sharedTip(c), { "data-kids": ids, "data-pa": pa });
      [1, -1].forEach(function (s) {
        var side = kids.filter(function (k) { return (k.x - ax) * s > 0; }).sort(function (a, b) { return (a.x - b.x) * s; });
        var from = ax, run = null;
        side.forEach(function (k, i) {
          var users = side.slice(i), pc = common(users.map(function (u) { return u.meta; }));
          if (run && run.c === pc) run.to = k.x; else {
            if (run) piece(run);
            run = { from: from, to: k.x, c: pc, ids: users };
          }
          from = k.x;
        });
        if (run) piece(run);
      });
      function piece(r) {
        link("M" + r.from + "," + by + "H" + r.to, (cls + " bar " + r.c).trim(), sharedTip(r.c),
          { "data-kids": r.ids.map(function (k) { return k.id; }).join(","), "data-pa": pa });
      }
      kids.forEach(function (k) {
        link("M" + k.x + "," + by + "V" + k.top, (cls + " " + k.meta.cls).trim(), k.meta.tip, { "data-kid": k.id, "data-pa": pa });
      });
    }

    // ---- ancestors ----
    // Each person gets as much width as its own ancestors need (at least one box), so missing ancestors leave no
    // empty slots. The father's line goes left, the mother's right. Laid out bottom-up: a person stands centred
    // between its parents. Each block reaches from left to t.r, so neighbouring lines never overlap. Beside a person
    // stand, on the outer side, its other partners and its full siblings; half siblings stand on the side of the
    // parent they share, under that parent's couple. t.row holds these boxes with their offset dx from the person.
    function shiftTree(t, dx) {
      t.x += dx;
      t.kids.forEach(function (c) { shiftTree(c, dx); });
    }
    // Gives the items of one side their offsets, outward from the person: start is where the side begins.
    function outward(list, sign, start) {
      var d = start;
      list.forEach(function (it) {
        d += it.step + (it.gap && d > 0 ? GAP : 0);
        it.dx = sign * d;
        if (it.kind === "partner") it.ax = it.dx - sign * PU / 2;
      });
      return d;
    }
    // The row beside person t: partners (except the other parents of the person below, below), full siblings and
    // half sibling groups. Partners only for ancestors (g > 0): the focus person's partners come with its
    // descendants. Only the first partner stands next to the person; each further one gets a lane (partnerAt),
    // t.nl counts them.
    function sideRow(t, g, below, startL, startR) {
      var left = [], right = [], outer = t.side < 0 ? left : right;
      if (g > 0) {
        var co = below ? known(below).map(function (pr) { return pr[0]; }) : [];
        partnersOf(t.id).forEach(function (q) {
          if (co.indexOf(q.id) >= 0) return;
          outer.push({ id: q.id, kind: "partner", fam: q.fam, step: PU, lane: outer.length ? outer.length - 1 : null });
        });
      }
      t.nl = Math.min(3, Math.max(0, outer.length - 1));
      var sg = siblingGroups(t.id, t.kids.length > 0);
      t.nsib = sg.n;
      t.edge = outer.length * PU;
      if (sg.n && sibOpen(t.id)) {
        sg.full.forEach(function (b, i) { outer.push({ id: b, kind: "sib", step: UNIT, gap: i === 0 }); });
        if (t.side < 0) reverseTail(outer, sg.full.length);
        var j = { "-1": 0, "1": 0 };
        sg.half.forEach(function (grp) {
          var pn = t.kids.filter(function (c) { return c.id === grp.pa; })[0], s = pn ? pn.side : -1;
          var list = s < 0 ? left : right, jj = j[s]++;
          grp.list.forEach(function (b, i) { list.push({ id: b, kind: "half", pa: grp.pa, co: grp.co, j: jj, step: UNIT, gap: i === 0 }); });
          if (s < 0) reverseTail(list, grp.list.length);
        });
      }
      t.dl = outward(left, -1, startL);
      t.dr = outward(right, 1, startR);
      t.row = left.concat(right);
    }
    // On the left side the boxes go outward from right to left; reversing a group keeps the oldest leftmost.
    function reverseTail(list, n) {
      var tail = list.splice(list.length - n, n).reverse();
      tail.forEach(function (it, i) { it.gap = i === 0; });
      Array.prototype.push.apply(list, tail);
    }
    function lay(id, g, left, side, below) {
      var t = { id: id, kids: [], row: [], side: side }, cur = left;
      if (upOpen(id, g)) {
        var ps = known(id);
        ps.forEach(function (pr, k) {
          var sd = ps.length === 2 ? (k === 0 ? -1 : 1) : (P[pr[0]].s === "f" ? 1 : -1);
          var c = lay(pr[0], g + 1, cur, sd, id);
          t.kids.push(c);
          cur = c.r;
        });
      }
      t.x = t.kids.length ? (t.kids[0].x + t.kids[t.kids.length - 1].x) / 2 : left + UNIT / 2;
      var r = t.kids.length ? cur : left + UNIT;
      if (g > 0) {
        sideRow(t, g, below, 0, 0);
        var lo = t.x - t.dl - UNIT / 2;
        if (lo < left) { shiftTree(t, left - lo); r += left - lo; }
        r = Math.max(r, t.x + t.dr + UNIT / 2);
      }
      t.r = r;
      return t;
    }
    var tree = lay(focus, 0, 0, -1, null), shift = tree.x;

    // Draws the row beside person t (at x, y): partners, full siblings on the bar of the parents' lines, half
    // siblings on a bar of their own from the couple they descend from (staggered per group and kept above the
    // partner lanes, so the lines of two groups never run on top of each other).
    function drawRow(t, x, y) {
      var top = y - H / 2, bar = top - GY / 2, fans = {}, order = [];
      t.row.forEach(function (it) {
        var bx = x + it.dx;
        if (it.kind === "partner") { partnerAt(t.id, x, y, it); return; }
        if (it.kind === "sib") {
          link("M" + bx + "," + top + "V" + bar + "H" + x, "sib",
            null, { "data-kid": it.id, "data-pa": known(t.id).map(function (pr) { return pr[0]; }).join(",") });
        } else {
          var key = it.pa + "/" + it.co;
          if (!fans[key]) { fans[key] = { it: it, kids: [] }; order.push(key); }
          fans[key].kids.push({ id: it.id, x: bx, top: top, meta: linkMeta(it.id, it.co ? [it.pa, it.co] : [it.pa]) });
        }
        node(it.id, bx, y);
      });
      order.forEach(function (k) {
        var it = fans[k].it, a = anchor(t, it.pa, it.co, y);
        var hb = Math.max(bar + 4, top - 12 - 6 * (t.nl || 0) - 6 * Math.min(it.j, 2));
        fan(a[0], a[1], hb, fans[k].kids, it.pa + (a[2] ? "," + it.co : ""), "half");
      });
    }
    // Where the line to the children of the couple pa + co starts: in the gap between the two partner boxes
    // (third value true), or below pa when co is unknown or not shown beside pa.
    function anchor(t, pa, co, y) {
      var c = t.kids.filter(function (k) { return k.id === pa; })[0], px = c.x - shift, py = y - (H + GY);
      var q = co ? c.row.filter(function (it) { return it.kind === "partner" && it.id === co; })[0] : null;
      return q ? [px + q.ax, py, true] : [px, py + H / 2, false];
    }
    // A person's line to its parents: one stem from the box up to the parents' bar (pbar, nearer the parents than
    // the siblings' bar), from there one leg to each parent. A leg is dotted when the link to that parent is a
    // hypothesis; the stem only when every parent link is one, so a hypothetical father beside a proven mother
    // shows as one parent couple with one uncertain leg.
    function draw(t, g) {
      var x = t.x - shift, y = -g * (H + GY), top = y - H / 2, bar = top - GY / 2, pbar = bar - 12;
      if (known(t.id).length && g < MAXG) toggle(t.id, "up", x, top, t.kids.length > 0);
      if (g > 0) {
        if (t.nsib) toggle(t.id, t.side < 0 ? "left" : "right", x + t.side * (t.edge + W / 2), y, sibOpen(t.id));
        drawRow(t, x, y);
      }
      var metas = t.kids.map(function (k) { return linkMeta(t.id, [k.id]); });
      if (metas.length) {
        var c = common(metas), attrs = { "data-kid": t.id, "data-pa": t.kids.map(function (k) { return k.id; }).join(",") };
        // Full siblings join the stem at the siblings' bar: above it the stem is theirs too.
        if (t.row.some(function (it) { return it.kind === "sib"; })) {
          link("M" + x + "," + top + "V" + bar, ("stem " + c).trim(), sharedTip(c), attrs);
          link("M" + x + "," + bar + "V" + pbar, "stem", null, attrs);
        } else {
          link("M" + x + "," + top + "V" + pbar, ("stem " + c).trim(), sharedTip(c), attrs);
        }
      }
      t.kids.forEach(function (k, i) {
        var px = k.x - shift, py = -(g + 1) * (H + GY);
        link("M" + x + "," + pbar + "H" + px + "V" + (py + H / 2), metas[i].cls, metas[i].tip, { "data-kid": t.id, "data-pa": k.id });
        node(k.id, px, py);
        draw(k, g + 1);
      });
      var f = t.kids.length === 2 && couples[ckey(t.kids[0].id, t.kids[1].id)];
      if (f) mark(f, x, pbar - 4);
    }

    // ---- focus and descendants ----
    // Partners beside a person in the order the couples began: first right, second left, then alternating further
    // out. ax is the anchor for the children of that couple, in the gap before the partner; a partner beyond
    // another one on the same side gets a lane (see partnerAt).
    function coupleRow(id) {
      return partnersOf(id).map(function (q, k) {
        var side = k % 2 === 0 ? 1 : -1, n = Math.floor(k / 2), dx = side * (n + 1) * PU;
        return { id: q.id, fam: q.fam, dx: dx, ax: dx - side * PU / 2, lane: n ? n - 1 : null };
      });
    }
    // Children grouped by couple: with the partner who is their other parent of the same kind (else any partner
    // they have a link to), ordered by the couple's anchor, i.e. left to right like the partners, oldest first
    // within a group. Children whose other parent is unknown or no partner form a group under the person.
    function kidGroups(id, row) {
      var by = {}, groups = row.map(function (q) { return (by[q.id] = { ax: q.ax, co: q.id, list: [] }); });
      var own = { ax: 0, co: "", list: [], own: true };
      groups.push(own);
      childrenOf(id).forEach(function (c) {
        var t = norm(c.t), ps = (P[c.id].p || []).filter(function (pr) { return pr[0] !== id && by[pr[0]]; });
        var co = ps.filter(function (pr) { return norm(pr[1]) === t; })[0] || ps[0];
        (co ? by[co[0]] : own).list.push(c);
      });
      return groups.filter(function (g) { return g.list.length; }).sort(function (a, b) { return a.ax - b.ax; });
    }
    // Puts each group of children centred under its couple's anchor, as near as the groups beside it allow: the
    // centres c keep the order, leave no overlap and have the least squared distance to the anchors, weighted by
    // 1 / width, so a narrow group stays under its anchor and a wide one, whose anchor stays over it anyway, moves.
    // That is an isotonic regression of c minus the room the groups to the left need, solved by pooling adjacent
    // violators (a pool: weighted sum s, weight n, k groups). Then the bar heights: a group whose bar runs past the
    // anchor of another group gets the lower bar, so that the other group's stem ends above it instead of crossing.
    function placeGroups(gs, d) {
      var room = 0, pools = [], i, j, k;
      function mean(p) { return p.s / p.n; }
      gs.forEach(function (g, gi) {
        if (gi) room += (gs[gi - 1].w + g.w) / 2 + GAP;
        g.room = room;
        pools.push({ s: (g.ax - room) / g.w, n: 1 / g.w, k: 1 });
        while (pools.length > 1 && mean(pools[pools.length - 2]) > mean(pools[pools.length - 1])) {
          var last = pools.pop(), prev = pools[pools.length - 1];
          prev.s += last.s; prev.n += last.n; prev.k += last.k;
        }
      });
      i = 0;
      pools.forEach(function (p) { for (k = 0; k < p.k; k++, i++) gs[i].c = mean(p) + gs[i].room; });
      gs.forEach(function (g) {
        var left = g.c - g.w / 2;
        g.xs = g.list.map(function (c) { var cb = block(c.id, d + 1), cx = left + cb.off; left += cb.w; return cx; });
        g.lo = Math.min(g.ax, g.xs[0]); g.hi = Math.max(g.ax, g.xs[g.xs.length - 1]); g.lv = 0;
      });
      for (var n = 0; n < gs.length; n++) {
        for (i = 0; i < gs.length; i++) {
          for (j = 0; j < gs.length; j++) {
            var covers = i !== j && gs[i].lo < gs[j].ax - 1 && gs[j].ax + 1 < gs[i].hi;
            if (covers) gs[i].lv = Math.min(2, Math.max(gs[i].lv, gs[j].lv + 1));
          }
        }
      }
      var most = Math.max.apply(null, gs.map(function (g) { return g.lv; }).concat([0]));
      gs.forEach(function (g) { g.by = H / 2 + GY / 2 + 9 * (g.lv - most / 2); });
    }
    // Block of a person with its partners and open descendants, in px: w is the width, off the distance from the
    // block's left edge to the person, nl the number of partner lanes. A block is at least one UNIT, like a
    // single box.
    var blocks = {};
    function block(id, d) {
      var key = id + "/" + d;
      if (blocks[key]) return blocks[key];
      var row = coupleRow(id), groups = [], lo = -W / 2, hi = W / 2, nl = 0;
      row.forEach(function (q) {
        lo = Math.min(lo, q.dx - W / 2); hi = Math.max(hi, q.dx + W / 2);
        if (q.lane != null) nl = Math.max(nl, q.lane + 1);
      });
      if (downOpen(id, d)) {
        groups = kidGroups(id, row);
        groups.forEach(function (g) { g.w = 0; g.list.forEach(function (c) { g.w += block(c.id, d + 1).w; }); });
        placeGroups(groups, d);
      }
      var L = lo - GX / 2, R = hi + GX / 2;
      groups.forEach(function (g) { L = Math.min(L, g.c - g.w / 2); R = Math.max(R, g.c + g.w / 2); });
      return (blocks[key] = { row: row, groups: groups, off: -L, w: R - L, lo: lo, hi: hi, nl: Math.min(3, nl) });
    }
    // Draws the partners and descendants of a person standing at (x, y); depth d.
    function placeDesc(id, d, x, y) {
      var b = block(id, d);
      b.row.forEach(function (q) { partnerAt(id, x, y, q); });
      if (childrenOf(id).length && d < MAXG) toggle(id, "down", x, y + H / 2, downOpen(id, d));
      if (!downOpen(id, d)) return;
      var cy = y + H + GY;
      b.groups.forEach(function (g) {
        var drawn = g.list.map(function (c, i) {
          var cx = x + g.xs[i];
          node(c.id, cx, cy);
          placeDesc(c.id, d + 1, cx, cy);
          return { id: c.id, x: cx, top: cy - H / 2, meta: linkMeta(c.id, g.co ? [id, g.co] : [id]) };
        });
        fan(x + g.ax, g.own ? y + H / 2 : y, y + g.by, drawn, id + (g.co ? "," + g.co : ""), "");
      });
    }
    node(focus, 0, 0);
    var fb = block(focus, 0);
    // Siblings of the focus person: full ones to the left beyond a partner standing there, half ones on the
    // side of the parent they share.
    sideRow(tree, 0, null, -(fb.lo + W / 2), fb.hi - W / 2);
    tree.nl = fb.nl;
    draw(tree, 0);
    if (tree.nsib) toggle(focus, "left", fb.lo, 0, sibOpen(focus));
    drawRow(tree, 0, 0);
    placeDesc(focus, 0, 0, 0);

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

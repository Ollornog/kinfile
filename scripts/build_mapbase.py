#!/usr/bin/env python3
"""Regenerate internal/render/html/assets/mapbase.js, the bundled base map of the map page.

Source: Natural Earth 1:10m vector data (public domain), as GeoJSON from the natural-earth-vector repository of
the Natural Earth project on GitHub. The script clips it to Europe and simplifies it
(Douglas-Peucker), so the result stays small. Only the Python standard library is needed.

    python3 scripts/build_mapbase.py <folder with the four Natural Earth GeoJSON files>

Files used: ne_110m_admin_0_countries (coarse world outline), ne_10m_admin_0_countries, ne_10m_admin_0_boundary_lines_land,
ne_10m_admin_1_states_provinces_lines, ne_10m_lakes (each as .geojson).
"""
import json
import math
import os
import sys

BBOX = (-12.0, 34.0, 36.0, 62.0)  # lon0, lat0, lon1, lat1
TOL_LAND, TOL_LINE, TOL_LAKE, TOL_WORLD = 0.06, 0.05, 0.06, 0.25
ADMIN1 = {"Germany", "Austria", "Switzerland", "Liechtenstein", "Czechia", "Poland"}
OUT = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "internal", "render", "html", "assets", "mapbase.js")


def dp(pts, tol):
    if len(pts) < 3:
        return pts
    keep = [False] * len(pts)
    keep[0] = keep[-1] = True
    stack = [(0, len(pts) - 1)]
    while stack:
        a, b = stack.pop()
        (x1, y1), (x2, y2) = pts[a], pts[b]
        dx, dy = x2 - x1, y2 - y1
        n = math.hypot(dx, dy)
        best, idx = 0.0, -1
        for i in range(a + 1, b):
            x, y = pts[i]
            d = math.hypot(x - x1, y - y1) if n == 0 else abs(dy * (x - x1) - dx * (y - y1)) / n
            if d > best:
                best, idx = d, i
        if best > tol:
            keep[idx] = True
            stack += [(a, idx), (idx, b)]
    return [p for p, k in zip(pts, keep) if k]


def clip_ring(ring):
    """Sutherland-Hodgman against the bounding box."""
    x0, y0, x1, y1 = BBOX
    edges = [(lambda p: p[0] >= x0, 0, x0), (lambda p: p[0] <= x1, 0, x1),
             (lambda p: p[1] >= y0, 1, y0), (lambda p: p[1] <= y1, 1, y1)]
    for inside, axis, val in edges:
        out = []
        for i, cur in enumerate(ring):
            prev = ring[i - 1]
            if inside(cur) != inside(prev):
                t = (val - prev[axis]) / (cur[axis] - prev[axis])
                out.append((val, prev[1] + t * (cur[1] - prev[1])) if axis == 0
                           else (prev[0] + t * (cur[0] - prev[0]), val))
            if inside(cur):
                out.append(cur)
        ring = out
        if not ring:
            return []
    return ring


def extent(r):
    xs, ys = [p[0] for p in r], [p[1] for p in r]
    return (max(xs) - min(xs)) * (max(ys) - min(ys))


def inbox(p):
    return BBOX[0] <= p[0] <= BBOX[2] and BBOX[1] <= p[1] <= BBOX[3]


def enc(pts):
    return [round(c, 2) for p in pts for c in p]


def rings(geom):
    polys = geom["coordinates"] if geom["type"] == "MultiPolygon" else [geom["coordinates"]]
    for poly in polys:
        for r in poly[:1]:  # outer rings only
            yield [tuple(p[:2]) for p in r]


def lines(geom):
    ls = geom["coordinates"] if geom["type"] == "MultiLineString" else [geom["coordinates"]]
    for l in ls:
        run = []
        for p in l:
            p = tuple(p[:2])
            if inbox(p):
                run.append(p)
            elif run:
                yield run
                run = []
        if run:
            yield run


def load(d, name):
    with open(os.path.join(d, name + ".geojson"), encoding="utf-8") as f:
        return json.load(f)["features"]


def main(d):
    land, lakes, borders = [], [], []
    for ft in load(d, "ne_10m_admin_0_countries"):
        for r in rings(ft["geometry"]):
            r = clip_ring(r)
            if len(r) >= 3 and extent(r) >= 0.03:
                r = dp(r, TOL_LAND)
                if len(r) >= 4:
                    land.append(enc(r))
    for ft in load(d, "ne_10m_lakes"):
        for r in rings(ft["geometry"]):
            if all(inbox(p) for p in r):
                if extent(r) < 0.05:
                    continue
                r = dp(r, TOL_LAKE)
                if len(r) >= 4:
                    lakes.append(enc(r))
    for ft in load(d, "ne_10m_admin_0_boundary_lines_land"):
        for l in lines(ft["geometry"]):
            l = dp(l, TOL_LINE)
            if len(l) >= 2:
                borders.append((0, enc(l)))
    for ft in load(d, "ne_10m_admin_1_states_provinces_lines"):
        if ft["properties"].get("ADM0_NAME") not in ADMIN1:
            continue
        for l in lines(ft["geometry"]):
            l = dp(l, TOL_LINE)
            if len(l) >= 2:
                borders.append((1, enc(l)))
    world = []
    for ft in load(d, "ne_110m_admin_0_countries"):
        for r in rings(ft["geometry"]):
            if min(p[1] for p in r) < -60:
                continue  # Antarctica is never needed
            r = dp(r, TOL_WORLD)
            if len(r) >= 4:
                world.append(enc(r))
    data = {"world": world, "land": land, "lakes": lakes,
            "countries": [b for k, b in borders if k == 0], "regions": [b for k, b in borders if k == 1]}
    with open(OUT, "w", encoding="utf-8") as f:
        f.write("/* Base map of Europe, generated by scripts/build_mapbase.py from Natural Earth (public domain),\n"
                "   clipped and simplified. Coordinates are lon,lat pairs. */\n")
        f.write("window.KF_BASE=" + json.dumps(data, separators=(",", ":")) + ";\n")
    print(os.path.getsize(OUT), "bytes;", len(land), "land rings,", len(lakes), "lakes")


if __name__ == "__main__":
    if len(sys.argv) != 2:
        sys.exit(__doc__)
    main(sys.argv[1])

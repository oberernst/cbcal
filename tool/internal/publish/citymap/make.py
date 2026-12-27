"""Makes the map's data from public files. Run it only when districts change.

    python make.py RAW MAPSHAPER

RAW holds, all in longitude and latitude:
  cd.json      NYC Community Districts, NYC Department of City Planning
  nta.json     2020 Neighborhood Tabulation Areas, attributes only, NYC Open Data 9nt8-h7nd
  st1-5.json   NYC Street Centerline by borough, types 1 and 2, NYC Open Data inkn-q76z
  county.zip   cb_2023_us_county_500k, US Census Bureau
Needs shapely.
"""

import collections, json, math, pathlib, re, subprocess, sys, tempfile

from shapely import STRtree, transform as move
from shapely.geometry import LineString, MultiLineString, Polygon, box, shape
from shapely.ops import linemerge, unary_union

RAW, MAPSHAPER = pathlib.Path(sys.argv[1]), sys.argv[2]
HERE = pathlib.Path(__file__).parent

# A flat grid of 4 m, x east and y south of a corner past the city's northwest.
WEST, NORTH, UNIT = -74.30, 40.96, 4.0
DOWN = 111_050 / UNIT
ACROSS = 111_320 * math.cos(math.radians(40.7)) / UNIT

BOROUGHS = {1: ("manhattan", "Manhattan", "MN"), 2: ("bronx", "Bronx", "BX"), 3: ("brooklyn", "Brooklyn", "BK"),
            4: ("queens", "Queens", "QN"), 5: ("staten-island", "Staten Island", "SI")}


def flat(lon, lat):
    return (lon - WEST) * ACROSS, (NORTH - lat) * DOWN


def transform(g):
    return move(g, lambda x, y: flat(x, y), interleaved=False)


def pack(points):
    """The first point, then the step to each next one."""
    out, was = [], (0, 0)
    for x, y in points:
        at = (round(x), round(y))
        if out and at == was:
            continue
        out += [at[0] - was[0], at[1] - was[1]]
        was = at
    return out


def parts(g, kind):
    return [p for p in getattr(g, "geoms", [g]) if p.geom_type == kind and not p.is_empty]


def dump(path, value):
    path.write_text(json.dumps(value, separators=(",", ":"), ensure_ascii=False) + "\n")


with tempfile.TemporaryDirectory() as tmp:
    topo, land = pathlib.Path(tmp, "topo.json"), pathlib.Path(tmp, "land.json")
    subprocess.run([MAPSHAPER, str(RAW / "cd.json"), "-clean", "-simplify", "dp", "interval=16", "keep-shapes",
                    "-filter-islands", "min-area=90000", "-o", str(topo), "format=topojson", "no-quantization"], check=True, stderr=subprocess.DEVNULL)
    subprocess.run([MAPSHAPER, str(RAW / "county.zip"), "-clip", "bbox=-75.8,40.0,-72.4,41.5",
                    "-filter", "!(STATEFP=='36' && ['005','047','061','081','085'].includes(COUNTYFP))",
                    "-dissolve", "-simplify", "dp", "interval=110", "-o", str(land), "format=geojson"], check=True, stderr=subprocess.DEVNULL)
    topo, land = json.loads(topo.read_text()), json.loads(land.read_text())

arcs = [[flat(*p) for p in a] for a in topo["arcs"]]
shapes, kept = {}, []


def ring(ids):
    out = []
    for i in ids:
        a = arcs[i] if i >= 0 else arcs[~i][::-1]
        out += a if not out else a[1:]
    return out


for g in next(iter(topo["objects"].values()))["geometries"]:
    polys = g["arcs"] if g["type"] == "MultiPolygon" else [g["arcs"]]
    cd = g["properties"]["BoroCD"]
    kept.append((cd, polys))
    shapes[cd] = unary_union([Polygon(ring(p[0]), [ring(h) for h in p[1:]]).buffer(0) for p in polys])

city = unary_union([s.buffer(1) for s in shapes.values()])
frame = box(-31000, -14000, 39000, 25500)
around = unary_union([transform(shape(g.get("geometry", g))) for g in land.get("features", land.get("geometries", []))]).buffer(0)
around = around.intersection(frame).difference(city.buffer(18))
ground = unary_union([city, around]).buffer(20).buffer(-20)

# Water lines, as harbor charts engrave them: closer together near the shore.
rings, out = [], 0
for step in (14, 17, 21, 27, 35, 46, 60, 78):
    out += step
    near = box(-7000, -5000, 19500, 18500)
    line = unary_union([p.buffer(out).simplify(2.5 + out / 25) for p in parts(ground, "Polygon")]).boundary.intersection(near)
    line = linemerge(line) if line.geom_type == "MultiLineString" else line
    rings.append([pack(l.coords) for l in parts(line, "LineString") if l.length > 90])


def heart(s):
    """A point well inside a shape, for its label."""
    big = max(parts(s, "Polygon"), key=lambda p: p.area)
    step = big
    size = math.sqrt(big.area)
    for f in (0.4, 0.3, 0.22, 0.15, 0.1, 0.05):
        shrunk = big.buffer(-size * f)
        if not shrunk.is_empty:
            step = max(parts(shrunk, "Polygon"), key=lambda p: p.area)
            break
    return [round(v) for v in step.representative_point().coords[0]]


dump(HERE / "city.json", {
    "west": WEST, "north": NORTH, "across": round(ACROSS, 3), "down": round(DOWN, 3),
    "arcs": [pack(a) for a in arcs],
    "districts": [{"cd": cd, "arcs": polys, "at": heart(shapes[cd])} for cd, polys in sorted(kept, key=lambda k: k[0])],
    "around": [pack(p.exterior.simplify(10).coords) for p in parts(around, "Polygon") if p.area > 9000],
    "rings": rings,
})

near = collections.defaultdict(list)
for r in json.loads((RAW / "nta.json").read_text()):
    if r["ntatype"] == "0":
        near[r["cdta2020"]].append(r)


def plain(name):
    return re.sub(r" ?\((\w+)\)", r" \1", name).replace("'", "’")


found = json.loads((HERE / "found.json").read_text())
boards = []
for cd in sorted(shapes):
    b, n = divmod(cd, 100)
    if n > 18:
        continue
    slug, borough, short = BOROUGHS[b]
    rows = near[f"{short}{n:02}"]
    kind, url = found[f"{slug}-{n}"]
    boards.append({"id": f"{slug}-{n}", "cd": cd, "borough": borough, "number": n,
                   "name": plain(re.sub(r"^\w+ | \(CD .*$", "", rows[0]["cdtaname"])),
                   "neighborhoods": [plain(r["ntaname"]) for r in rows], "url": url, "posts": kind})
dump(HERE / "boards.json", boards)

for b in BOROUGHS:
    rows = [r for r in json.loads((RAW / f"st{b}.json").read_text()) if r.get("the_geom")]
    lines = [transform(shape(r["the_geom"])) for r in rows]
    tree = STRtree(lines)
    for board in (x for x in boards if x["cd"] // 100 == b):
        inside = shapes[board["cd"]].buffer(-6)
        named = collections.defaultdict(list)
        for i in tree.query(inside, predicate="intersects"):
            named[(rows[i]["rw_type"], rows[i].get("full_street_name") or i)] += parts(lines[i], "LineString")
        roads = {"1": [], "2": []}
        for (kind, _), ls in named.items():
            merged = linemerge(MultiLineString(ls)) if len(ls) > 1 else ls[0]
            for l in parts(merged.simplify(2).intersection(inside), "LineString"):
                if l.length > 12:
                    roads[kind].append(l)
        roads = {k: [pack(l.coords) for l in sorted(v, key=lambda l: -l.length)] for k, v in roads.items()}
        dump(HERE / "streets" / f"{board['id']}.json", {"streets": roads["1"], "highways": roads["2"]})

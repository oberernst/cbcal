{
const $ = id => document.getElementById(id);
const el = (tag, props = {}, ...kids) => {
  const e = Object.assign(document.createElement(tag), props);
  e.append(...kids.filter(k => k != null && k !== false));
  return e;
};
const data = JSON.parse($("data").textContent);
const city = core.open(data.city);
const boards = data.boards.map(b => ({ ...b, label: `${b.borough} ${b.number}`, ...city.districts.get(b.cd) }));
const byId = new Map(boards.map(b => [b.id, b])), byCd = new Map(boards.map(b => [b.cd, b]));
const covered = boards.filter(b => b.covered);
for (const b of covered) for (const m of b.covered.meetings) if (m.at) m.spot = core.project(city, ...m.at);

// The colors of each borough's street signs until the 1980s.
const signs = {
  Manhattan: ["#f6c021", "#14191b", "#b98a07"], "Staten Island": ["#f6c021", "#14191b", "#b98a07"],
  Bronx: ["#1f55ad", "#ffffff", "#123569"], Brooklyn: ["#14191b", "#ffffff", "#000000"], Queens: ["#ffffff", "#1f55ad", "#b9c4d3"],
};
const alarm = new Map(boards.map(b => [b.id, core.warning(b)]).filter(([, w]) => w));
const parks = {
  164: "Central Park", 226: "Van Cortlandt Park", 227: "Bronx Park", 228: "Pelham Bay Park", 355: "Prospect Park", 356: "Marine Park and Floyd Bennett Field",
  480: "LaGuardia Airport", 481: "Flushing Meadows–Corona Park", 482: "Forest Park", 483: "Kennedy Airport", 484: "Jamaica Bay", 595: "Great Kills Park",
};
const posts = {
  pdf: "The board posts its calendar as a PDF.", scan: "The board posts its calendar as a scanned page.", page: "The board lists its meetings on a web page.",
  events: "The board keeps an online events calendar.", script: "The board uses nyc.gov’s calendar tool.", google: "The board keeps a Google Calendar.",
  agendas: "The board posts agendas for its meetings, not a calendar.", none: "No current calendar was on its site when we last looked.",
};
const paint = (e, b) => { const [plate, letter] = signs[b.borough]; e.style.setProperty("--plate", plate); e.style.setProperty("--letter", letter); return e; };

// Three canvases lie one on another: the water, always moving, the land, drawn
// again only when the view of it changes, and what is picked, pointed at or
// flashing.
const canvas = $("map");
const below = () => { const e = el("canvas"); e.setAttribute("aria-hidden", "true"); canvas.before(e); return e.getContext("2d"); };
const water = below(), land = below(), live = canvas.getContext("2d");
let ctx = live;
const calm = matchMedia("(prefers-reduced-motion:reduce)"), night = matchMedia("(prefers-color-scheme:dark)"), narrow = matchMedia("(max-width:860px)");
const clamp = (v, a, b) => Math.min(b, Math.max(a, v));
const ease = t => 1 - (1 - clamp(t, 0, 1)) ** 3;
const ramp = (v, a, b) => clamp((v - a) / (b - a), 0, 1);

/* What is looked at. */
const all = core.box(boards.flatMap(b => [b.box.slice(0, 2), b.box.slice(2)]));
let picked = null, chosen = null, over = null, touring = false;
let view = { width: 1, height: 1, left: 0, right: 0, top: 0, bottom: 0 }, dpr = 1;
let cam = null, goal = null, limits = [0.01, 3];

const pace = core.pace();
const grain = flying => {
  dpr = pace.scale(Math.min(devicePixelRatio || 1, 2), flying);
  const w = Math.round(view.width * dpr), h = Math.round(view.height * dpr);
  if (canvas.width !== w || canvas.height !== h) for (const layer of [water, land, live]) Object.assign(layer.canvas, { width: w, height: h });
};
const measure = () => {
  const { width, height } = canvas.getBoundingClientRect();
  view = narrow.matches ? { width, height, left: 12, right: 12, top: picked ? 88 : 84, bottom: picked ? 56 : 16 }
    : { width, height, left: 356, right: picked ? 392 : 40, top: 56, bottom: 136 };
  limits = [core.fit(all, view).k * 0.8, 2.6];
};
const wide = ([a, b, c, d], by) => { const w = (c - a) * by, h = (d - b) * by; return [a - w, b - h, c + w, d + h]; };
const aim = () => {
  if (!picked) return core.fit(all, view);
  const to = core.fit(wide(picked.box, 0.22), view);
  if (chosen?.spot) return { x: to.x + (chosen.spot[0] - to.x) * 0.22, y: to.y + (chosen.spot[1] - to.y) * 0.22, k: to.k * 1.08 };
  return to;
};
const go = (to = aim()) => { goal = { ...to, k: clamp(to.k, ...limits) }; if (calm.matches || !cam) cam = { ...goal }; wake(); };

/* The drawing. */
const tone = {};
let inked = 0;
const probe = document.body.appendChild(el("i", { hidden: true }));
const mix = () => {
  for (const name of ["water", "ripple", "around", "sheet", "lit", "pencil", "hatch", "on", "sign", "bad"]) {
    probe.style.color = `var(--${name})`;
    tone[name] = getComputedStyle(probe).color;
  }
  hatching = null;
  inked++;
};
let hatching = null;

const trace = (path, points, close) => {
  points.forEach(([x, y], i) => i ? path.lineTo(x, y) : path.moveTo(x, y));
  if (close) path.closePath();
  return path;
};
const solid = rings => rings.reduce((p, r) => trace(p, r, true), new Path2D());
const fills = new Map([...city.districts].map(([cd, d]) => [cd, solid(d.rings)]));
const beyond = solid(city.around);

// Each line of water with the box it fills, and as it is drawn for a small map.
const ripples = city.rings.map(lines => lines.map(l => ({ box: core.box(l), path: trace(new Path2D(), l), thin: trace(new Path2D(), core.thin(l, 8)) })));
// At the scale of the whole city a street's small bends are under a pixel.
const small = 0.12, bend = 8;
const roads = new Map(covered.map(b => {
  const lay = lines => lines.reduce((p, l) => trace(p, l), new Path2D());
  const streets = b.covered.streets.streets.map(core.unpack), highways = b.covered.streets.highways.map(core.unpack);
  return [b.id, { shape: fills.get(b.cd), streets: lay(streets), highways: lay(highways), thin: lay(streets.map(l => core.thin(l, bend))) }];
}));
const join = paths => paths.reduce((all, p) => (all.addPath(p), all), new Path2D());

// The covered boards of a borough, one by one and as a single slab.
const slabs = Object.entries(signs).map(([borough, colors]) => {
  const own = covered.filter(b => b.borough === borough), of = part => join(own.map(b => roads.get(b.id)[part]));
  return { colors, own, whole: { shape: of("shape"), streets: of("thin"), highways: of("highways") } };
}).filter(s => s.own.length);

let seed = 7;
const chance = () => (seed = seed * 16807 % 2147483647) / 2147483647;

// A pencil line wavers by the same amount on paper however large the map is
// drawn, so a line is drawn afresh for each doubling of the scale. One that
// bounds covered boards alone is hidden once they stand off the sheet.
const start = covered[0]?.at ?? [8000, 6000];
const pencil = city.arcs.filter(a => a.of.length).map((arc, i) => {
  const [x, y] = arc.points[arc.points.length >> 1];
  return { ...arc, seed: 7 + i * 7919, box: core.box(arc.points), shore: arc.of.length < 2, bare: arc.of.some(cd => !byCd.get(cd)?.covered), wait: Math.hypot(x - start[0], y - start[1]) / 9500, drafts: new Map() };
});
const draft = (arc, level) => {
  if (arc.drafts.has(level)) return arc.drafts.get(level);
  seed = arc.seed;
  const px = 2 ** -level;
  let length = 0;
  const passes = [0.8, 1.3].map(sway => {
    const out = [];
    let ox = 0, oy = 0;
    length = 0;
    arc.points.forEach(([x, y], i) => {
      const [px0, py0] = arc.points[Math.max(0, i - 1)];
      const far = Math.hypot(x - px0, y - py0), n = i ? Math.max(1, Math.ceil(far / (26 * px))) : 1;
      length += far;
      for (let s = 1; s <= n; s++) {
        ox = ox * 0.6 + (chance() - 0.5) * sway * px;
        oy = oy * 0.6 + (chance() - 0.5) * sway * px;
        out.push([px0 + (x - px0) * s / n + ox, py0 + (y - py0) * s / n + oy]);
      }
    });
    if (!arc.shore && out.length > 1) {
      const past = (a, b) => { const l = Math.hypot(b[0] - a[0], b[1] - a[1]) || 1, by = (2 + chance() * 4) * px; return [b[0] + (b[0] - a[0]) / l * by, b[1] + (b[1] - a[1]) / l * by]; };
      out.unshift(past(out[1], out[0]));
      out.push(past(out.at(-2), out.at(-1)));
    }
    return trace(new Path2D(), out);
  });
  const made = { passes, length: length * 1.1 + 12 * px };
  arc.drafts.set(level, made);
  return made;
};

// Neighbors are hatched at different slants, so each district reads apart.
const slants = [32, -38, 74, -8, 52], slant = new Map();
for (const d of city.districts.values()) {
  const near = new Set(city.arcs.filter(a => a.of.includes(d.cd)).flatMap(a => a.of).map(cd => slant.get(cd)));
  slant.set(d.cd, slants.find(s => !near.has(s)) ?? 12);
}
const hatch = () => {
  if (hatching) return hatching;
  const size = 192, gap = 6, tile = el("canvas", { width: size, height: size }), c = tile.getContext("2d");
  c.strokeStyle = tone.hatch;
  seed = 11;
  for (let y = gap / 2; y < size; y += gap) for (let x = -20 * chance(); x < size;) {
    const run = 50 + chance() * 90, dy = (chance() - 0.5) * 1.1;
    c.globalAlpha = 0.35 + chance() * 0.5;
    c.lineWidth = 0.7 + chance() * 0.5;
    for (const wrap of [0, -size]) { c.beginPath(); c.moveTo(x + wrap, y); c.lineTo(x + run + wrap, y + dy); c.stroke(); }
    x += run + 2 + chance() * 7;
  }
  return hatching = ctx.createPattern(tile, "repeat");
};

// Hazard tape, for a board whose site shuts programs out.
let tape = null;
const taped = () => {
  if (tape) return tape;
  const size = 14, tile = el("canvas", { width: size, height: size }), c = tile.getContext("2d");
  c.fillStyle = "#ffc72c";
  c.fillRect(0, 0, size, size);
  c.fillStyle = "#14191b";
  for (const x of [-size, 0, size]) { c.beginPath(); c.moveTo(x, size); c.lineTo(x + size, 0); c.lineTo(x + size * 1.5, 0); c.lineTo(x + size / 2, size); c.fill(); }
  return tape = ctx.createPattern(tile, "repeat");
};

// One heartbeat: how far the trace stands off its line at u, from 0 to 1.
const beat = u => [[0.18, 0.03, 0.14], [0.36, 0.012, -0.16], [0.4, 0.014, 1], [0.44, 0.014, -0.34], [0.66, 0.045, 0.24]].reduce((h, [at, wide, tall]) => h + tall * Math.exp(-(((u - at) / wide) ** 2) / 2), 0);
const scarlet = "#c8102e";

// A heart with a trace across it.
const heart = (size, color, line) => {
  const e = el("canvas", { width: size, height: size }), c = e.getContext("2d");
  c.scale(size / 100, size / 100);
  c.fillStyle = color;
  c.beginPath();
  c.moveTo(50, 90);
  c.bezierCurveTo(16, 64, 6, 48, 6, 33);
  c.bezierCurveTo(6, 8, 40, 4, 50, 27);
  c.bezierCurveTo(60, 4, 94, 8, 94, 33);
  c.bezierCurveTo(94, 48, 84, 64, 50, 90);
  c.fill();
  c.strokeStyle = line;
  c.lineWidth = 6;
  c.lineJoin = c.lineCap = "round";
  c.beginPath();
  for (const [x, y] of [[10, 46], [34, 46], [42, 28], [53, 66], [60, 46], [90, 46]]) c.lineTo(x, y);
  c.globalCompositeOperation = "source-atop";
  c.stroke();
  return e;
};

// The paper a heart monitor prints on, for a calendar left to go stale.
let chart = null;
const charted = () => {
  if (chart) return chart;
  const size = 60, tile = el("canvas", { width: size, height: size }), c = tile.getContext("2d");
  c.fillStyle = "#fff1ee";
  c.fillRect(0, 0, size, size);
  for (let i = 0; i < 10; i++) {
    c.fillStyle = i % 5 ? "rgba(200,16,46,.16)" : "rgba(200,16,46,.42)";
    c.fillRect(i * 6, 0, 1, size);
    c.fillRect(0, i * 6, size, 1);
  }
  return chart = ctx.createPattern(tile, "repeat");
};

// Where each borough's name is lettered: middle, slant, and span in grid units.
const names = [["MANHATTAN", 6320, 4830, -1.03, 3300], ["THE BRONX", 9200, 760, 0.08, 2200], ["QUEENS", 13180, 6250, 1.5, 2300], ["BROOKLYN", 6350, 11330, 0, 1700], ["STATEN ISLAND", 4150, 12200, -0.72, 2500]];

const raised = new Map(boards.map(b => [b.id, 0]));
const lens = new Map(boards.map(b => [b.id, 0]));
let frame = null, nap = null, begun = performance.now(), last = begun;
let opening = calm.matches ? 9 : 0;

const place = (dx = 0, dy = 0) => {
  const [mx, my] = core.middle(view), { x, y, k } = cam;
  ctx.setTransform(dpr * k, 0, 0, dpr * k, dpr * (mx - x * k + dx), dpr * (my - y * k + dy));
};
const wipe = layer => {
  ctx = layer;
  ctx.setTransform(1, 0, 0, 1, 0, 0);
  ctx.globalAlpha = 1;
  ctx.clearRect(0, 0, canvas.width, canvas.height);
  ctx.lineJoin = ctx.lineCap = "round";
};
const flat = () => ctx.setTransform(dpr, 0, 0, dpr, 0, 0);

const washed = { key: "", at: 0 }, laid = { key: "" };
const draw = (now, dt) => {
  const age = opening + (now - begun) / 1000, t = now / 1000, px = 1 / cam.k, sight = core.sight(cam, view, 24);
  const key = [cam.x, cam.y, cam.k, canvas.width, canvas.height, view.left, view.right, view.top, view.bottom, inked, Math.min(age, 4)].join();
  if (washed.key !== key || !calm.matches && now - washed.at > 90) { sea(age, t, px, sight); washed.key = key; washed.at = now; }
  const lit = key + plain.map(b => lens.get(b.id)).join();
  if (laid.key !== lit) { ground(age, px, sight); laid.key = lit; }

  wipe(live);
  for (const b of boards) {
    const up = lens.get(b.id);
    if (up <= 0 || !core.meets(sight, b.box)) continue;
    if (b.covered) plate(b, age, px);
    else if (picked === b) { place(); ctx.globalAlpha = up; ctx.strokeStyle = tone.pencil; ctx.lineWidth = px * 2.4; ctx.stroke(fills.get(b.cd)); }
  }
  for (const [id, w] of alarm) {
    const b = byId.get(id);
    if (core.meets(sight, b.box)) (w.kind === "medical" ? medical : hazard)(b, age, t, px);
  }
  flat();
  marks(dt);
};

const sea = (age, t, px, sight) => {
  wipe(water);
  ctx.fillStyle = tone.water;
  ctx.fillRect(0, 0, canvas.width, canvas.height);
  place();
  ctx.strokeStyle = tone.ripple;
  ctx.lineJoin = "bevel";
  ripples.forEach((lines, i) => {
    const swell = calm.matches ? 0.5 : (0.5 + 0.5 * Math.sin(t * 0.7 - i * 0.85)) ** 2;
    ctx.globalAlpha = ease(age - 0.3 - i * 0.12) * (1 - i / 9) * (0.3 + 0.6 * swell);
    ctx.lineWidth = px * (1.15 - i * 0.07);
    for (const l of lines) if (core.meets(sight, l.box)) ctx.stroke(cam.k < small ? l.thin : l.path);
  });
  ctx.globalAlpha = 1;
  if (!calm.matches) ferry(t, px);
};

const plain = boards.filter(b => !b.covered && !alarm.has(b.id));
const rest = 6;
const ground = (age, px, sight) => {
  const { k } = cam, up = ease((age - 1.7) / 0.9);
  wipe(land);
  place();
  ctx.fillStyle = tone.around;
  ctx.fill(beyond, "evenodd");
  const pattern = hatch();
  for (const [cd, d] of city.districts) {
    const b = byCd.get(cd), warm = b ? lens.get(b.id) : 0, path = fills.get(cd);
    if (b?.covered && up === 1 || !core.meets(sight, d.box)) continue;
    ctx.globalAlpha = 1;
    ctx.fillStyle = tone.sheet;
    ctx.fill(path, "evenodd");
    if (!b || b.covered) continue;
    if (alarm.has(b.id)) {
      const tape = alarm.get(b.id).kind === "medical" ? charted() : taped();
      tape.setTransform(new DOMMatrix().translate(d.at[0], d.at[1]).scale(px * clamp(0.7 + k * 5, 0.8, 2.4)));
      ctx.globalAlpha = ramp(age, 1.2, 2.2);
      ctx.fillStyle = tape;
      ctx.fill(path, "evenodd");
      continue;
    }
    if (warm > 0.01) { ctx.globalAlpha = warm; ctx.fillStyle = tone.lit; ctx.fill(path, "evenodd"); }
    pattern.setTransform(new DOMMatrix().translate(d.at[0], d.at[1]).scale(px).rotate(slant.get(cd)));
    ctx.globalAlpha = ease(age - 0.9 - Math.hypot(d.at[0] - start[0], d.at[1] - start[1]) / 7000) * (1 - warm * 0.8);
    ctx.fillStyle = pattern;
    ctx.fill(path, "evenodd");
  }

  const level = Math.round(Math.log2(k));
  ctx.strokeStyle = tone.pencil;
  if (age < 2.6) {
    for (const arc of pencil) {
      const p = ease((age - arc.wait) / 1.1);
      if (p <= 0) continue;
      const { passes, length } = draft(arc, level);
      ctx.globalAlpha = arc.shore ? 0.95 : 0.8;
      ctx.lineWidth = px * (arc.shore ? 1.5 : 1);
      ctx.setLineDash([length * p, length]);
      ctx.stroke(passes[0]);
    }
    ctx.setLineDash([]);
  }
  const near = pencil.filter(a => a.bare && core.meets(sight, a.box));
  for (const [shore, width] of [[true, 1.5], [false, 1]]) {
    const lines = near.filter(a => a.shore === shore).map(a => draft(a, level).passes);
    for (const pass of [0, 1]) {
      ctx.globalAlpha = pass ? 0.5 * ramp(age, 1.8, 3) : age < 2.6 ? 0 : shore ? 0.95 : 0.8;
      ctx.lineWidth = px * (pass ? 0.8 : width);
      if (ctx.globalAlpha) ctx.stroke(join(lines.map(p => p[pass])));
    }
  }
  flat();
  letter(age, k);
  if (up > 0) stand(age, px, sight, up);
};

// Covered boards stand off the sheet in their street signs' colors. Those of a
// borough stand together, their shadows and sides under every face.
const stand = (age, px, sight, up) => {
  const { k } = cam, high = Math.round(up * rest * 2) / 2, all = slabs.map(({ colors, own, whole }) => {
    const shown = own.filter(b => core.meets(sight, b.box));
    return { colors, shown, parts: k < small && shown.length === own.length ? [whole] : shown.map(b => roads.get(b.id)) };
  });
  const each = (part, draw) => { for (const s of all) for (const p of s.parts) draw(p[part], s.colors); };
  ctx.globalAlpha = 0.32 * up;
  ctx.fillStyle = "#000";
  place(high * 0.9, high * 0.8);
  each("shape", p => ctx.fill(p, "evenodd"));
  ctx.globalAlpha = 1;
  for (let h = 0; h < high; h += 2) { place(0, -h); each("shape", (p, [, , side]) => { ctx.fillStyle = side; ctx.fill(p, "evenodd"); }); }
  place(0, -high);
  each("shape", (p, [face]) => { ctx.fillStyle = face; ctx.fill(p, "evenodd"); });
  // Round joins cost the most of all in a long thin line, and are not seen there.
  ctx.lineJoin = "bevel";
  ctx.save();
  if (age < 3.7) {
    const spread = ease((age - 2) / 1.6);
    ctx.beginPath();
    for (const { shown } of all) for (const { at: [x, y], box: [a, b, c, d] } of shown) { const r = Math.max(Math.hypot(c - a, d - b) * spread, 0.01); ctx.moveTo(x + r, y); ctx.arc(x, y, r, 0, 7); }
    ctx.clip();
  }
  each("streets", (p, [, ink]) => { paved(k, px, ink); ctx.stroke(p); });
  each("highways", (p, [, ink]) => { paved(k, px, ink, true); ctx.stroke(p); });
  ctx.restore();
  ctx.globalAlpha = 1;
  ctx.lineWidth = px * 2.4;
  each("shape", (p, [, ink]) => { ctx.strokeStyle = ink; ctx.stroke(p); });
  flat();
  for (const { shown } of all) for (const b of shown) titled(b, high, up);
};
const paved = (k, px, ink, highway) => {
  ctx.strokeStyle = ink;
  ctx.globalAlpha = 0.25 + 0.5 * ramp(k, 0.06, 0.26);
  ctx.lineWidth = px * (highway ? clamp(k * 7, 1, 9) : clamp(k * 3.4, 0.45, 5));
};
const titled = (b, high, alpha) => {
  const [face, ink] = signs[b.borough], [x, y] = core.screen(cam, view, ...b.at);
  ctx.globalAlpha = alpha;
  ctx.font = `${clamp(12 + cam.k * 62, 15, 58)}px Lettering`;
  ctx.lineWidth = 7;
  ctx.strokeStyle = face;
  ctx.strokeText(b.number, x, y - high);
  ctx.fillStyle = ink;
  ctx.fillText(b.number, x, y - high);
};

const letter = (age, k) => {
  ctx.textAlign = "center";
  ctx.textBaseline = "middle";
  const far = 1 - ramp(k, limits[0] * 2.2, limits[0] * 3.6);
  if (far > 0) {
    ctx.fillStyle = tone.ripple;
    for (const [name, x, y, turn, span] of names) {
      const at = core.screen(cam, view, x, y);
      if (at[0] > view.width - 16) continue;
      ctx.save();
      ctx.translate(...at);
      ctx.rotate(turn);
      const each = span * k / (name.length - 1);
      ctx.font = `${clamp(span * k / 7.5, 12, 60)}px Lettering`;
      ctx.globalAlpha = far * ramp(age, 1.6, 2.6) * 0.8;
      [...name].forEach((c, i) => ctx.fillText(c, (i - (name.length - 1) / 2) * each, 0));
      ctx.restore();
    }
  }
  const size = clamp(9 + k * 34, 11, 30);
  ctx.fillStyle = tone.pencil;
  for (const b of boards) {
    if (b.covered || alarm.has(b.id)) continue;
    const [x, y] = core.screen(cam, view, ...b.at), warm = lens.get(b.id);
    if (x < -90 || y < -40 || x > view.width + 90 || y > view.height + 40) continue;
    ctx.globalAlpha = ramp(age, 1.8, 2.6);
    ctx.font = `${size + warm * 4}px Lettering`;
    ctx.lineWidth = 4;
    ctx.strokeStyle = warm > 0.5 ? tone.lit : tone.sheet;
    ctx.strokeText(b.number, x, y);
    ctx.fillText(b.number, x, y);
  }
};

// The board that is picked or pointed at stands higher, over the rest.
const plate = (b, age, px) => {
  const [face, ink, side] = signs[b.borough], { shape, streets, highways } = roads.get(b.id), { k } = cam;
  const up = ease((age - 1.7) / 0.9), high = Math.round(up * (rest + 5 * raised.get(b.id)) * 2) / 2;
  if (up <= 0) return;
  ctx.globalAlpha = 1;
  ctx.fillStyle = side;
  for (let h = 0; h < high; h += 2) { place(0, -h); ctx.fill(shape, "evenodd"); }
  place(0, -high);
  ctx.fillStyle = face;
  ctx.fill(shape, "evenodd");
  paved(k, px, ink);
  ctx.stroke(streets);
  paved(k, px, ink, true);
  ctx.stroke(highways);
  ctx.globalAlpha = 1;
  ctx.lineWidth = px * 2.4;
  ctx.stroke(shape);
  flat();
  ctx.textAlign = "center";
  ctx.textBaseline = "middle";
  titled(b, high, up * (picked === b ? 1 - ramp(k, 0.1, 0.22) : 1));
};

// The warning triangle, and a slow beacon round the district.
const hazard = (b, age, t, px) => {
  const seen = ramp(age, 1.8, 2.6), { k } = cam;
  if (seen <= 0) return;
  place(0, 0);
  const path = fills.get(b.cd), pulse = calm.matches ? 0 : t / 2.4 % 1;
  ctx.lineJoin = "round";
  ctx.strokeStyle = tone.bad;
  if (pulse) { ctx.globalAlpha = seen * 0.55 * (1 - pulse); ctx.lineWidth = px * (3 + 16 * pulse); ctx.stroke(path); }
  ctx.globalAlpha = seen;
  ctx.lineWidth = px * 2.6;
  ctx.stroke(path);
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  const [x, y] = core.screen(cam, view, ...b.at), r = clamp(9 + k * 60, 11, 44) + lens.get(b.id) * 2;
  ctx.beginPath();
  for (const a of [-90, 30, 150]) ctx.lineTo(x + r * Math.cos(a * Math.PI / 180), y + r * Math.sin(a * Math.PI / 180));
  ctx.closePath();
  ctx.fillStyle = "#ffc72c";
  ctx.strokeStyle = "#14191b";
  ctx.lineWidth = r * 0.55;
  ctx.stroke();
  ctx.strokeStyle = "#ffc72c";
  ctx.lineWidth = r * 0.28;
  ctx.stroke();
  ctx.fill();
  ctx.fillStyle = "#14191b";
  ctx.fillRect(x - r * 0.1, y - r * 0.52, r * 0.2, r * 0.58);
  ctx.fillRect(x - r * 0.1, y + r * 0.18, r * 0.2, r * 0.2);
};

// The trace runs across the district and goes flat, over and over. A heart
// beats on a placard, and the border with it.
const badge = heart(192, "#fff", scarlet);
const medical = (b, age, t, px) => {
  const seen = ramp(age, 1.8, 2.6), { k } = cam, path = fills.get(b.cd);
  if (seen <= 0) return;
  const still = calm.matches, run = still ? 1 : t / 6 % 1.25, thump = still ? 0 : Math.exp(-(t * 1.1 % 1) * 5);
  const [x, y] = core.screen(cam, view, ...b.at), r = clamp(10 + k * 62, 13, 46) + lens.get(b.id) * 2;
  const [left] = core.screen(cam, view, b.box[0], b.box[1]), [right] = core.screen(cam, view, b.box[2], b.box[3]);
  place(0, 0);
  ctx.save();
  ctx.clip(path, "evenodd");
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  const wide = right - left, tall = r * 1.9, line = y + r * 0.35, head = Math.min(run, 1) * wide;
  const at = d => { const u = d / wide; return line - tall * beat(u * 5 % 1) * (u < 0.4 ? 1 : u < 0.6 ? 0.4 : 0); };
  ctx.beginPath();
  for (let d = 0; d <= head; d += 1) ctx.lineTo(left + d, at(d));
  ctx.strokeStyle = scarlet;
  ctx.lineWidth = clamp(r / 9, 1.6, 4);
  ctx.globalAlpha = seen * (1 - ramp(run, 1.12, 1.25));
  ctx.stroke();
  if (run < 1) { ctx.fillStyle = scarlet; ctx.beginPath(); ctx.arc(left + head, at(head), ctx.lineWidth * 1.6, 0, 7); ctx.fill(); }
  ctx.restore();
  place(0, 0);
  ctx.lineJoin = "round";
  ctx.strokeStyle = scarlet;
  if (thump > 0.02) { ctx.globalAlpha = seen * 0.45 * thump; ctx.lineWidth = px * (16 - 9 * thump); ctx.stroke(path); }
  ctx.globalAlpha = seen;
  ctx.strokeStyle = "#fff";
  ctx.lineWidth = px * 5;
  ctx.stroke(path);
  ctx.strokeStyle = scarlet;
  ctx.lineWidth = px * 2.8;
  ctx.stroke(path);
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  for (const [color, by] of [["#fff", 1.16], [scarlet, 1]]) { ctx.fillStyle = color; ctx.beginPath(); ctx.roundRect(x - r * by, y - r * by, 2 * r * by, 2 * r * by, r * 0.36); ctx.fill(); }
  const h = r * (1.5 + 0.14 * thump);
  ctx.drawImage(badge, x - h / 2, y - h * 0.48, h, h);
};

// Corner marks frame what is picked or pointed at, and slide between boards.
let marked = null;
const marks = dt => {
  const b = over && byCd.get(over) || picked;
  if (!b) { marked = null; return; }
  const [x1, y1] = core.screen(cam, view, b.box[0], b.box[1]), [x2, y2] = core.screen(cam, view, b.box[2], b.box[3]);
  const to = [x1 - 12, y1 - 16, x2 + 12, y2 + 12];
  marked = marked && !calm.matches ? marked.map((v, i) => v + (to[i] - v) * (1 - Math.exp(-dt * 16))) : to;
  const [l, t, r, d] = marked, s = Math.min(18, (r - l) / 3, (d - t) / 3);
  ctx.globalAlpha = 1;
  ctx.lineCap = "butt";
  ctx.beginPath();
  for (const [x, y, h, v] of [[l, t, s, s], [r, t, -s, s], [r, d, -s, -s], [l, d, s, -s]]) { ctx.moveTo(x + h, y); ctx.lineTo(x, y); ctx.lineTo(x, y + v); }
  ctx.strokeStyle = "#0009";
  ctx.lineWidth = 5.5;
  ctx.stroke();
  ctx.strokeStyle = tone.sign;
  ctx.lineWidth = 2.5;
  ctx.stroke();
};

// The Staten Island Ferry, there and back.
const dock = [[-74.0722, 40.6448], [-74.0560, 40.6560], [-74.0290, 40.6830], [-74.0135, 40.7000]].map(p => core.project(city, ...p));
const ferry = (t, px) => {
  const turn = t / 46 % 2, s = turn < 1 ? turn : 2 - turn, u = clamp(s * 1.12 - 0.06, 0, 1), v = 1 - u;
  const at = i => v ** 3 * dock[0][i] + 3 * v * v * u * dock[1][i] + 3 * v * u * u * dock[2][i] + u ** 3 * dock[3][i];
  const toward = i => (v * v * (dock[1][i] - dock[0][i]) + 2 * v * u * (dock[2][i] - dock[1][i]) + u * u * (dock[3][i] - dock[2][i])) * (turn < 1 ? 1 : -1);
  ctx.save();
  ctx.translate(at(0), at(1));
  ctx.rotate(Math.atan2(toward(1), toward(0)));
  ctx.scale(px, px);
  if (u > 0 && u < 1) {
    ctx.strokeStyle = tone.ripple;
    ctx.globalAlpha = 0.8;
    ctx.lineWidth = 1;
    ctx.beginPath(); ctx.moveTo(-5, -2); ctx.lineTo(-19, -5); ctx.moveTo(-5, 2); ctx.lineTo(-19, 5); ctx.stroke();
  }
  ctx.globalAlpha = 1;
  ctx.fillStyle = "#f58025";
  ctx.beginPath(); ctx.ellipse(0, 0, 6.5, 2.6, 0, 0, 7); ctx.fill();
  ctx.fillStyle = "#fff";
  ctx.fillRect(-2.5, -1, 5, 2);
  ctx.restore();
};

/* Time passing. */
const tick = now => {
  frame = null;
  const dt = Math.min((now - last) / 1000, 0.05), age = opening + (now - begun) / 1000;
  const flying = !!goal || held.size > 0 && moved > 5;
  if (flying && flown) pace.took(now - last);
  flown = flying;
  let moving = age < 4;
  if (goal) {
    const near = 1 - Math.exp(-dt * 5.5), dk = Math.log(goal.k / cam.k);
    const k = cam.k * Math.exp(dk * near);
    cam = { x: cam.x + (goal.x - cam.x) * near, y: cam.y + (goal.y - cam.y) * near, k };
    if (Math.abs(dk) < 0.001 && Math.hypot(goal.x - cam.x, goal.y - cam.y) * k < 0.3) { cam = goal; goal = null; }
    moving = true;
  }
  for (const b of boards) for (const [state, on] of [[raised, picked === b || over === b.cd], [lens, picked === b || over === b.cd]]) {
    const was = state.get(b.id), to = on ? 1 : 0;
    if (was === to) continue;
    state.set(b.id, calm.matches || Math.abs(to - was) < 0.01 ? to : was + (to - was) * (1 - Math.exp(-dt * 11)));
    moving = true;
  }
  last = now;
  grain(!!goal || held.size > 0 && moved > 5);
  draw(now, dt);
  pinned(age);
  // Still water needs few frames.
  if (moving) wake();
  else if (!calm.matches) { clearTimeout(nap); nap = setTimeout(wake, 45); }
};
let shown = true, flown = false;
const wake = () => { if (!frame && shown && !document.hidden) frame = requestAnimationFrame(tick); };
document.addEventListener("visibilitychange", () => { last = performance.now(); wake(); });
new IntersectionObserver(all => { shown = all.at(-1).isIntersecting; last = performance.now(); wake(); }).observe(canvas);

/* The page over the map. */
const written = (date, options) => new Date(`${date}T12:00:00Z`).toLocaleDateString("en-US", { timeZone: "UTC", ...options });
const short = date => written(date, { month: "short", day: "numeric" });
const clock = at => new Date(at).toLocaleTimeString("en-US", { timeZone: core.zone, hour: "numeric", minute: "2-digit" });
const meets = m => core.hours(m, clock);
let coming = core.ahead(boards, Date.now());

const cells = new Map();
const roster = () => {
  $("count").replaceChildren(el("b", { textContent: `${covered.length} of ${boards.length}` }), " covered so far");
  for (const borough of ["Bronx", "Manhattan", "Queens", "Brooklyn", "Staten Island"]) {
    const grid = el("div");
    for (const b of boards.filter(b => b.borough === borough)) {
      const cell = paint(el("button", { className: b.covered ? "cell done" : alarm.has(b.id) ? `cell ${alarm.get(b.id).kind}` : "cell", type: "button", textContent: b.number, onclick: () => pick(b) }), b);
      cell.setAttribute("aria-label", `${b.label}, ${b.name}, ${b.covered ? "covered" : alarm.get(b.id)?.title.toLowerCase() ?? "not covered yet"}`);
      cell.onpointerenter = cell.onfocus = () => { over = b.cd; wake(); };
      cell.onpointerleave = cell.onblur = () => { over = null; wake(); };
      cells.set(b.id, cell);
      grid.append(cell);
    }
    $("boards").append(el("h2", { textContent: borough }), grid);
  }
};

const card = () => {
  const panel = $("board"), b = picked;
  panel.hidden = !b;
  if (!b) return;
  const close = el("button", { type: "button", textContent: "Close", onclick: () => pick(null) });
  const sign = paint(el("div", { className: b.covered ? "sign" : "sign sketch" }, el("h2", { textContent: b.label, style: "font-size:inherit" }), close), b);
  const body = el("div", { className: "body" }, el("h3", { textContent: b.name }), el("p", { className: "soft", textContent: b.neighborhoods.join(", ") }));
  const c = b.covered, w = alarm.get(b.id);
  if (w) {
    body.append(
      el("div", { className: "next" }, el("strong", { textContent: w.title }), el("p", { textContent: w.why })),
      ...(w.law.length ? [el("h3", { textContent: "State law on public notice" }),
        el("ul", { className: "law" }, ...w.law.map(l => el("li", {}, el("a", { href: l.href, textContent: l.name }), el("p", { textContent: l.says }))))] : []),
      el("div", { className: "do" }, el("a", { href: b.url, textContent: "See the board’s own site" })));
  } else if (!c) {
    body.append(
      el("div", { className: "next" }, el("strong", { textContent: "Not covered yet" }),
        el("p", { textContent: `This map doesn’t read this board’s calendar yet. ${posts[b.posts]}` })),
      el("div", { className: "do" }, el("a", { href: b.url, textContent: "See the board’s own site" })));
  } else {
    const mine = coming.filter(x => x.board === b).map(x => x.meeting), m = chosen ?? mine[0];
    if (m) {
      const off = m.status === "cancelled";
      body.append(el("div", { className: "next" },
        el("p", { className: "soft", textContent: `${core.until(m.date, Date.now())}${m.status === "tentative" ? ", tentative" : ""}` }),
        el("strong", { className: off ? "no" : "", textContent: `${written(m.date, { weekday: "long", month: "long", day: "numeric" })}` }),
        off && el("p", { className: "bad", textContent: "Cancelled" }),
        el("h3", { textContent: m.title }), el("p", { textContent: meets(m) }),
        m.place && el("p", { textContent: m.place }),
        m.address && el("p", {}, el("a", { href: `https://www.google.com/maps/search/?api=1&query=${encodeURIComponent(m.address)}`, textContent: m.address })),
        ...(m.notes ?? []).map(n => el("p", { className: "soft", textContent: n }))));
    } else body.append(el("div", { className: "next" }, el("strong", { textContent: "No meetings are listed ahead" })));
    const feed = c.feed && new URL(c.feed, location.href).href.replace(/^https?:/, "webcal:");
    body.append(el("div", { className: "do" }, el("a", { href: c.page, textContent: "Full calendar" }), feed && el("a", { href: feed, textContent: "Subscribe" })));
    const list = el("ol");
    for (const x of mine) {
      const row = el("button", { type: "button", onclick: () => pick(b, x) }, el("time", { dateTime: x.date, textContent: short(x.date) }), el("span", { textContent: x.status === "cancelled" ? `Cancelled: ${x.title}` : x.title }));
      if (x === m) row.setAttribute("aria-current", "true");
      list.append(el("li", {}, row));
    }
    body.append(list, el("p", { className: "soft", style: "margin-top:12px", textContent: `Checked ${short(c.checked)}. Confirm with the board before you travel${c.phone ? `: ${c.phone}` : ""}.` }));
  }
  const kept = panel.scrollTop, same = panel.dataset.id === b.id;
  panel.replaceChildren(...[sign, w && el("div", { className: `band ${w.kind}` }, el("b", {}, w.kind === "medical" && heart(56, "#fff", scarlet), w.tag)), body].filter(Boolean));
  panel.scrollTop = same ? kept : 0;
  panel.dataset.id = b.id;
};

/* Flags on the map: the places a picked board meets, or the city's next meeting. */
let flags = [];
const flag = () => {
  const spots = new Map(), pool = picked ? coming.filter(x => x.board === picked) : coming.filter(x => x.meeting.status !== "cancelled").slice(0, 1);
  const main = chosen ?? pool[0]?.meeting;
  for (const { board, meeting } of pool) {
    const spot = picked ? meeting.spot : core.tip(board.rings);
    if (!spot) continue;
    const key = spot.join(), lead = meeting === main;
    if (!spots.has(key) || lead) spots.set(key, { board, meeting, spot, lead });
  }
  flags = [...spots.values()].map(f => {
    const text = picked ? f.meeting.place.split(",")[0] : `Next: ${written(f.meeting.date, { weekday: "short", month: "short", day: "numeric" })}`;
    const e = el("button", { type: "button", className: f.lead ? "pin top" : "pin low", onclick: () => pick(f.board, f.meeting) },
      text, el("small", { textContent: picked ? `${short(f.meeting.date)}, ${f.meeting.from ? clock(f.meeting.from) : "time not posted"}` : `${f.board.label}, ${f.meeting.title}` }));
    return { ...f, e };
  });
  $("pins").replaceChildren(...flags.map(f => f.e));
};
const pinned = age => {
  for (const f of flags) {
    const [x, y] = core.screen(cam, view, ...f.spot), lift = 6 + 5 * raised.get(f.board.id), drop = ease((age - 2.6) / 0.5);
    const left = x + (f.wide ??= f.e.offsetWidth) > view.width - Math.max(view.right - 24, 0);
    f.e.classList.toggle("left", left);
    f.e.style.transform = `translate(${x.toFixed(1)}px,${(y - lift - 26 - (1 - drop) * 40).toFixed(1)}px) translate(${left ? "calc(1px - 100%)" : "-1px"},-100%)`;
    f.e.style.opacity = drop;
    f.e.style.visibility = x < 0 || y < 0 || x > view.width || y > view.height ? "hidden" : "";
  }
};

/* The days ahead. */
const span = 62;
let days = [], listed = [];
const calendar = () => {
  const first = core.today(Date.now()), strip = $("days");
  strip.style.setProperty("--n", span);
  const dates = Array.from({ length: span }, (_, i) => new Date(Date.parse(first) + i * 864e5).toISOString().slice(0, 10));
  listed = coming.filter(x => x.meeting.date <= dates.at(-1));
  const most = Math.max(...dates.map(date => listed.filter(x => x.meeting.date === date).length));
  days = dates.map((date, i) => {
    const on = listed.filter(x => x.meeting.date === date);
    const monday = written(date, { weekday: "short" }) === "Mon", opens = i === 0 || date.endsWith("-01");
    const e = el(on.length ? "button" : "div", { className: "day" });
    if (monday) e.classList.add("mon");
    if (opens && !(i === 0 && +date.slice(8) > 26)) e.append(el("i", { textContent: written(date, { month: "long" }) }));
    if (on.length) {
      e.type = "button";
      e.style.setProperty("--tall", `${core.bar(on.length, most)}px`);
      if (on.every(x => x.meeting.status === "tentative")) e.classList.add("maybe");
      if (on.every(x => x.meeting.status === "cancelled")) e.classList.add("off");
      e.append(el("b"));
      e.setAttribute("aria-label", `${written(date, { weekday: "long", month: "long", day: "numeric" })}: ${on.map(x => `${x.board.label} ${x.meeting.title}, ${x.meeting.status}`).join("; ")}`);
      e.onclick = () => { const at = on.findIndex(x => x.meeting === chosen), x = on[(at + 1) % on.length]; pick(x.board, x.meeting); };
    }
    if (monday || on.length) e.append(el("em", { textContent: +date.slice(8), hidden: !monday }));
    return { date, e };
  });
  strip.replaceChildren(...days.map(d => d.e));
};
const note = () => {
  const x = chosen ? coming.find(x => x.meeting === chosen) : coming[0];
  $("now").replaceChildren(...(x ? [el("b", { textContent: chosen ? `${short(x.meeting.date)}: ${x.board.label}` : "The next two months" }), chosen ? x.meeting.title : `${listed.length} ${listed.length === 1 ? "meeting" : "meetings"} ahead`] : ["No meetings are listed ahead."]));
  $("tour").disabled = !listed.length;
  for (const d of days) d.e.classList.toggle("at", d.date === chosen?.date);
  const lit = days.find(d => d.date === chosen?.date)?.e, strip = $("days");
  if (lit) strip.scrollTo({ left: lit.offsetLeft - strip.clientWidth / 2, behavior: calm.matches ? "auto" : "smooth" });
};

let timer;
const stop = () => { touring = false; clearInterval(timer); $("tour").textContent = "Play"; $("tour").setAttribute("aria-pressed", "false"); };
const next = () => {
  const at = listed.findIndex(x => x.meeting === chosen) + 1;
  if (at >= listed.length) { stop(); return pick(null); }
  pick(listed[at].board, listed[at].meeting, true);
};
$("tour").onclick = () => {
  if (touring) return stop();
  touring = true;
  $("tour").textContent = "Pause";
  $("tour").setAttribute("aria-pressed", "true");
  timer = setInterval(next, 2800);
  next();
};

function pick(b, meeting = null, tour = false) {
  if (touring && !tour) stop();
  picked = b;
  chosen = meeting;
  for (const [id, cell] of cells) id === b?.id ? cell.setAttribute("aria-current", "true") : cell.removeAttribute("aria-current");
  history.replaceState(null, "", b ? `#${b.id}` : location.pathname + location.search);
  $("tip").hidden = true;
  over = null;
  card();
  flag();
  note();
  measure();
  go();
  wake();
}

/* Hands on the map. */
const local = e => { const r = canvas.getBoundingClientRect(); return [e.clientX - r.left, e.clientY - r.top]; };
const zoom = (by, [x, y] = core.middle(view)) => {
  const from = goal ?? cam, k = clamp(from.k * by, ...limits), [wx, wy] = core.world(from, view, x, y), [mx, my] = core.middle(view);
  go({ x: wx - (x - mx) / k, y: wy - (y - my) / k, k });
};
const skip = () => { if (opening < 9 && performance.now() - begun < 4000) opening = 9; };
const held = new Map();
let moved = 0;
canvas.onpointerdown = e => { skip(); canvas.setPointerCapture(e.pointerId); held.set(e.pointerId, local(e)); if (held.size === 1) moved = 0; canvas.classList.add("held"); };
canvas.onpointermove = e => {
  const [x, y] = local(e);
  if (held.has(e.pointerId)) {
    const was = held.get(e.pointerId), other = [...held].find(([id]) => id !== e.pointerId)?.[1];
    moved += Math.hypot(x - was[0], y - was[1]);
    if (other) {
      const apart = p => Math.hypot(p[0] - other[0], p[1] - other[1]) || 1, by = apart([x, y]) / apart(was), k = clamp(cam.k * by, ...limits);
      const hub = [(was[0] + other[0]) / 2, (was[1] + other[1]) / 2], to = [(x + other[0]) / 2, (y + other[1]) / 2], [wx, wy] = core.world(cam, view, ...hub), [mx, my] = core.middle(view);
      cam = { x: wx - (to[0] - mx) / k, y: wy - (to[1] - my) / k, k };
    } else if (moved > 5) cam = { ...cam, x: clamp(cam.x - (x - was[0]) / cam.k, all[0], all[2]), y: clamp(cam.y - (y - was[1]) / cam.k, all[1], all[3]) };
    if (moved > 5) { goal = null; if (touring) stop(); }
    held.set(e.pointerId, [x, y]);
    return wake();
  }
  if (e.pointerType === "touch") return;
  const cd = core.locate(city, ...core.world(cam, view, x, y)), b = byCd.get(cd), tip = $("tip");
  canvas.classList.toggle("over", !!b);
  tip.hidden = !cd || b === picked && !!b;
  if (!tip.hidden) {
    tip.replaceChildren(...(b ? [el("b", { textContent: b.label }), b.covered ? b.name : `${b.name}. ${alarm.get(b.id)?.title ?? "Not covered yet"}.`] : [`${parks[cd]}, shared by the districts around it`]));
    const right = x + 270 > view.width;
    tip.style.transform = `translate(${right ? x - 16 : x + 16}px,${y + 18}px)${right ? " translateX(-100%)" : ""}`;
  }
  if (over !== (b?.cd ?? null)) { over = b?.cd ?? null; wake(); }
};
const drop = e => {
  if (!held.delete(e.pointerId) || held.size) return;
  canvas.classList.remove("held");
  wake();
  if (e.type === "pointerup" && moved <= 5) { const b = byCd.get(core.locate(city, ...core.world(cam, view, ...local(e)))); pick(b === picked ? null : b ?? null); }
};
canvas.onpointerup = canvas.onpointercancel = drop;
canvas.onpointerleave = () => { $("tip").hidden = true; over = null; wake(); };
canvas.addEventListener("wheel", e => { e.preventDefault(); skip(); zoom(Math.exp(-e.deltaY * (e.ctrlKey ? 0.01 : 0.0016)), local(e)); }, { passive: false });
$("view").onclick = e => { const by = e.target.dataset?.zoom; if (by) zoom(+by); };
$("whole").onclick = () => pick(null);
document.addEventListener("keydown", e => {
  if (e.key === "Escape" && picked) return pick(null);
  if (document.activeElement !== canvas || e.ctrlKey || e.metaKey || e.altKey) return;
  skip();
  const way = { ArrowLeft: "left", ArrowRight: "right", ArrowUp: "up", ArrowDown: "down" }[e.key];
  if (way) { e.preventDefault(); return pick(picked ? core.step(boards, picked, way) ?? picked : covered[0] ?? boards[0]); }
  if (e.key === "+" || e.key === "=") zoom(1.6);
  if (e.key === "-") zoom(0.625);
  if (e.key === "Enter" && picked) location.href = picked.covered?.page ?? picked.url;
});

$("find").onsubmit = async e => {
  e.preventDefault();
  const said = $("answer"), text = $("address").value.trim();
  if (!text) return;
  said.textContent = "Looking…";
  try {
    const got = await fetch(`https://geosearch.planninglabs.nyc/v2/search?size=1&text=${encodeURIComponent(text)}`, { signal: AbortSignal.timeout(9000) });
    if (!got.ok) throw new Error(got.status);
    const found = (await got.json()).features?.[0], cd = found && core.locate(city, ...core.project(city, ...found.geometry.coordinates)), b = byCd.get(cd);
    if (!b) return void (said.textContent = parks[cd] ? `That’s in ${parks[cd]}, which several boards share.` : "No match in the city. Try adding the borough.");
    said.textContent = `${found.properties.name}, ${found.properties.borough ?? b.borough} is in ${b.label}.`;
    pick(b);
  } catch { said.textContent = "The city’s address service didn’t answer. Try again, or pick a board below."; }
};

/* Setting out. */
for (const q of [calm, narrow]) q.addEventListener("change", () => { flag(); measure(); go(); });
night.addEventListener("change", () => { mix(); wake(); });
new ResizeObserver(() => { const settled = !goal; measure(); if (!cam || settled) cam = null; go(); wake(); }).observe(canvas);
addEventListener("hashchange", () => pick(byId.get(location.hash.slice(1)) ?? null));
mix();
roster();
calendar();
measure();
const first = byId.get(location.hash.slice(1));
if (first) { opening = 9; pick(first); } else { flag(); note(); go(); }
document.fonts.load("20px Lettering").then(() => { inked++; wake(); });
}

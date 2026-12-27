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

const canvas = $("map"), ctx = canvas.getContext("2d");
const calm = matchMedia("(prefers-reduced-motion:reduce)"), night = matchMedia("(prefers-color-scheme:dark)"), narrow = matchMedia("(max-width:860px)");
const clamp = (v, a, b) => Math.min(b, Math.max(a, v));
const ease = t => 1 - (1 - clamp(t, 0, 1)) ** 3;
const ramp = (v, a, b) => clamp((v - a) / (b - a), 0, 1);

/* What is looked at. */
const all = core.box(boards.flatMap(b => [b.box.slice(0, 2), b.box.slice(2)]));
let picked = null, chosen = null, over = null, touring = false;
let view = { width: 1, height: 1, left: 0, right: 0, top: 0, bottom: 0 }, dpr = 1;
let cam = null, goal = null, limits = [0.01, 3];

const measure = () => {
  const { width, height } = canvas.getBoundingClientRect();
  dpr = Math.min(devicePixelRatio || 1, 2);
  if (canvas.width !== Math.round(width * dpr) || canvas.height !== Math.round(height * dpr)) {
    canvas.width = Math.round(width * dpr);
    canvas.height = Math.round(height * dpr);
  }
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
const probe = document.body.appendChild(el("i", { hidden: true }));
const mix = () => {
  for (const name of ["water", "ripple", "around", "sheet", "lit", "pencil", "hatch", "on", "sign", "bad"]) {
    probe.style.color = `var(--${name})`;
    tone[name] = getComputedStyle(probe).color;
  }
  hatching = null;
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
const ripples = city.rings.map(lines => lines.reduce((p, l) => trace(p, l), new Path2D()));
const roads = new Map(covered.map(b => {
  const lay = lines => lines.map(core.unpack).reduce((p, l) => trace(p, l), new Path2D());
  return [b.id, { streets: lay(b.covered.streets.streets), highways: lay(b.covered.streets.highways) }];
}));

let seed = 7;
const chance = () => (seed = seed * 16807 % 2147483647) / 2147483647;

// A pencil line wavers by the same amount on paper however large the map is
// drawn, so the lines are drawn afresh for each doubling of the scale.
const drafts = new Map();
const draft = level => {
  if (drafts.has(level)) return drafts.get(level);
  seed = 7;
  const px = 2 ** -level;
  const lines = city.arcs.filter(a => a.of.length).map(arc => {
    const passes = [0.8, 1.3].map(sway => {
      const out = [];
      let ox = 0, oy = 0, length = 0;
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
      if (arc.of.length > 1 && out.length > 1) {
        const past = (a, b) => { const l = Math.hypot(b[0] - a[0], b[1] - a[1]) || 1, by = (2 + chance() * 4) * px; return [b[0] + (b[0] - a[0]) / l * by, b[1] + (b[1] - a[1]) / l * by]; };
        out.unshift(past(out[1], out[0]));
        out.push(past(out.at(-2), out.at(-1)));
      }
      return { path: trace(new Path2D(), out), length: length * 1.1 + 12 * px };
    });
    const [x, y] = arc.points[arc.points.length >> 1];
    return { passes, shore: arc.of.length < 2, wait: Math.hypot(x - start[0], y - start[1]) / 9500 };
  });
  const join = (pass, shore) => lines.filter(l => l.shore === shore).reduce((p, l) => (p.addPath(l.passes[pass].path), p), new Path2D());
  const made = { lines, shore: [join(0, true), join(1, true)], inner: [join(0, false), join(1, false)] };
  drafts.set(level, made);
  return made;
};
const start = covered[0]?.at ?? [8000, 6000];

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

// The biohazard sign, drawn to its standard proportions.
const biohazard = (size, color) => {
  const e = el("canvas", { width: size, height: size }), c = e.getContext("2d"), blades = [-90, 30, 150].map(a => a * Math.PI / 180);
  const disc = (d, a, r) => { c.beginPath(); c.arc(d * Math.cos(a), d * Math.sin(a), r, 0, 7); c.fill(); };
  c.translate(size / 2, size * 0.54);
  c.scale(size / 54, size / 54);
  c.fillStyle = c.strokeStyle = color;
  for (const a of blades) disc(11, a, 15);
  c.globalCompositeOperation = "destination-out";
  for (const a of blades) disc(15, a, 10.5);
  disc(0, 0, 3);
  for (const a of blades) { c.save(); c.rotate(a); c.fillRect(0, -0.5, 7, 1); c.fillRect(22, -2, 6, 4); c.restore(); }
  c.globalCompositeOperation = "source-over";
  for (const a of blades) { c.save(); c.beginPath(); c.arc(15 * Math.cos(a), 15 * Math.sin(a), 9.5, 0, 7); c.clip(); c.lineWidth = 3.5; c.beginPath(); c.arc(0, 0, 11.75, 0, 7); c.stroke(); c.restore(); }
  return e;
};
const acid = "#b9d936", soot = "#171a14";

// Stained and cracked concrete, for a calendar left to go stale.
let rot = null;
const rotten = () => {
  if (rot) return rot;
  const size = 256, tile = el("canvas", { width: size, height: size }), c = tile.getContext("2d");
  const around = paint => { for (const x of [-size, 0, size]) for (const y of [-size, 0, size]) { c.save(); c.translate(x, y); paint(); c.restore(); } };
  c.fillStyle = "#5b5d50";
  c.fillRect(0, 0, size, size);
  seed = 23;
  for (const [color, count, least, most] of [["35,37,30", 12, 26, 64], ["124,62,26", 11, 14, 44], ["104,128,34", 9, 12, 36]]) for (let i = 0; i < count; i++) {
    const x = chance() * size, y = chance() * size, r = least + chance() * (most - least), tall = 1 + chance() * 0.9, deep = 0.45 + chance() * 0.4;
    around(() => {
      c.translate(x, y);
      c.scale(1, tall);
      const stain = c.createRadialGradient(0, 0, 0, 0, 0, r);
      stain.addColorStop(0, `rgba(${color},${deep})`);
      stain.addColorStop(0.7, `rgba(${color},${deep * 0.7})`);
      stain.addColorStop(1, `rgba(${color},0)`);
      c.fillStyle = stain;
      c.fillRect(-r, -r, 2 * r, 2 * r);
    });
  }
  for (let i = 0; i < 700; i++) { c.fillStyle = chance() < 0.6 ? "rgba(18,20,15,.4)" : "rgba(205,206,186,.28)"; c.fillRect(chance() * size, chance() * size, 1 + chance() * 1.6, 1 + chance() * 1.6); }
  c.lineCap = c.lineJoin = "round";
  const crack = (x, y, turn, steps, width) => {
    const line = [[x, y]], arms = [];
    for (let i = 0; i < steps; i++) {
      turn += (chance() - 0.5) * 1.3;
      x += Math.cos(turn) * 11;
      y += Math.sin(turn) * 11;
      line.push([x, y]);
      if (width > 1 && chance() < 0.3) arms.push([x, y, turn + (chance() < 0.5 ? 1 : -1) * 0.9]);
    }
    around(() => { for (const [color, off] of [["rgba(196,198,178,.35)", 1.2], [soot, 0]]) { c.strokeStyle = color; c.lineWidth = width; c.beginPath(); for (const [a, b] of line) c.lineTo(a + off, b + off); c.stroke(); } });
    for (const [a, b, way] of arms) crack(a, b, way, 4, width * 0.55);
  };
  for (let i = 0; i < 5; i++) crack(chance() * size, chance() * size, chance() * 7, 13, 1.9);
  return rot = ctx.createPattern(tile, "repeat");
};

// Where each borough's name is lettered: middle, slant, and span in grid units.
const names = [["MANHATTAN", 6320, 4830, -1.03, 3300], ["THE BRONX", 9200, 760, 0.08, 2200], ["QUEENS", 13180, 6250, 1.5, 2300], ["BROOKLYN", 6350, 11330, 0, 1700], ["STATEN ISLAND", 4150, 12200, -0.72, 2500]];

const raised = new Map(boards.map(b => [b.id, 0]));
const lens = new Map(boards.map(b => [b.id, 0]));
let frame = null, begun = performance.now(), last = begun, drawn = 0;
let opening = calm.matches ? 9 : 0;

const draw = (now, dt) => {
  const age = opening + (now - begun) / 1000, t = now / 1000, { k } = cam;
  const [mx, my] = core.middle(view);
  const place = (dx = 0, dy = 0) => ctx.setTransform(dpr * k, 0, 0, dpr * k, dpr * (mx - cam.x * k + dx), dpr * (my - cam.y * k + dy));
  const px = 1 / k;
  ctx.setTransform(1, 0, 0, 1, 0, 0);
  ctx.globalAlpha = 1;
  ctx.fillStyle = tone.water;
  ctx.fillRect(0, 0, canvas.width, canvas.height);
  place();
  ctx.lineJoin = ctx.lineCap = "round";

  ctx.strokeStyle = tone.ripple;
  ripples.forEach((path, i) => {
    const swell = calm.matches ? 0.5 : (0.5 + 0.5 * Math.sin(t * 0.7 - i * 0.85)) ** 2;
    ctx.globalAlpha = ease(age - 0.3 - i * 0.12) * (1 - i / 9) * (0.3 + 0.6 * swell);
    ctx.lineWidth = px * (1.15 - i * 0.07);
    ctx.stroke(path);
  });
  ctx.globalAlpha = 1;
  ctx.fillStyle = tone.around;
  ctx.fill(beyond, "evenodd");
  if (!calm.matches) ferry(t, px);

  const pattern = hatch();
  for (const [cd, d] of city.districts) {
    const b = byCd.get(cd), warm = b ? lens.get(b.id) : 0, path = fills.get(cd);
    ctx.globalAlpha = 1;
    ctx.fillStyle = tone.sheet;
    ctx.fill(path, "evenodd");
    if (b?.covered) continue;
    if (!b) continue;
    if (alarm.has(b.id)) {
      const decay = alarm.get(b.id).kind === "decay", tape = decay ? rotten() : taped();
      tape.setTransform(new DOMMatrix().translate(d.at[0], d.at[1]).scale(px * clamp(0.7 + k * 5, 0.8, 2.4)));
      ctx.globalAlpha = ramp(age, 1.2, 2.2);
      ctx.fillStyle = tape;
      ctx.fill(path, "evenodd");
      continue;
    }
    if (warm > 0.01) { ctx.globalAlpha = warm; ctx.fillStyle = tone.lit; ctx.fill(path, "evenodd"); }
    const drift = new DOMMatrix().translate(d.at[0], d.at[1]).scale(px).rotate(slant.get(cd));
    pattern.setTransform(drift);
    ctx.globalAlpha = ease(age - 0.9 - Math.hypot(d.at[0] - start[0], d.at[1] - start[1]) / 7000) * (1 - warm * 0.8);
    ctx.fillStyle = pattern;
    ctx.fill(path, "evenodd");
  }

  const lines = draft(Math.round(Math.log2(k)));
  ctx.strokeStyle = tone.pencil;
  if (age < 2.6) {
    for (const l of lines.lines) {
      const p = ease((age - l.wait) / 1.1), { path, length } = l.passes[0];
      if (p <= 0) continue;
      ctx.globalAlpha = l.shore ? 0.95 : 0.8;
      ctx.lineWidth = px * (l.shore ? 1.5 : 1);
      ctx.setLineDash([length * p, length]);
      ctx.stroke(path);
    }
    ctx.setLineDash([]);
  } else {
    for (const [path, width, alpha] of [[lines.shore[0], 1.5, 0.95], [lines.inner[0], 1, 0.8]]) { ctx.lineWidth = px * width; ctx.globalAlpha = alpha; ctx.stroke(path); }
  }
  ctx.globalAlpha = 0.5 * ramp(age, 1.8, 3);
  ctx.lineWidth = px * 0.8;
  ctx.stroke(lines.shore[1]);
  ctx.stroke(lines.inner[1]);

  if (picked && !picked.covered) {
    ctx.globalAlpha = lens.get(picked.id);
    ctx.lineWidth = px * 2.4;
    ctx.stroke(fills.get(picked.cd));
  }

  ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  letter(age, k);
  for (const b of covered) plate(b, age, place, px);
  for (const [id, w] of alarm) (w.kind === "decay" ? blight : hazard)(byId.get(id), age, t, place, px);
  marks(dt);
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

// A covered board stands off the sheet as a plate in its street sign's colors.
const plate = (b, age, place, px) => {
  const [face, ink, side] = signs[b.borough], path = fills.get(b.cd), { k } = cam;
  const up = ease((age - 1.7) / 0.9), high = Math.round(up * (6 + 5 * raised.get(b.id)) * 2) / 2;
  if (up <= 0) return;
  ctx.globalAlpha = 0.32 * up;
  ctx.fillStyle = "#000";
  place(high * 0.9, high * 0.8);
  ctx.fill(path, "evenodd");
  ctx.globalAlpha = 1;
  ctx.fillStyle = side;
  for (let h = 0; h < high; h++) { place(0, -h); ctx.fill(path, "evenodd"); }
  place(0, -high);
  ctx.globalAlpha = 1;
  ctx.fillStyle = face;
  ctx.fill(path, "evenodd");
  ctx.save();
  ctx.clip(path, "evenodd");
  const [a, c, e, f] = b.box, reach = Math.hypot(e - a, f - c) * ease((age - 2) / 1.6);
  const { streets, highways } = roads.get(b.id), seen = ramp(k, 0.06, 0.26);
  ctx.save();
  ctx.beginPath();
  ctx.arc(...b.at, Math.max(reach, 0.01), 0, 7);
  ctx.clip();
  ctx.strokeStyle = ink;
  ctx.globalAlpha = 0.25 + 0.5 * seen;
  ctx.lineWidth = px * clamp(k * 3.4, 0.45, 5);
  ctx.stroke(streets);
  ctx.lineWidth = px * clamp(k * 7, 1, 9);
  ctx.stroke(highways);
  ctx.restore();
  ctx.globalAlpha = 1;
  ctx.strokeStyle = ink;
  ctx.lineWidth = px * 3.2;
  ctx.stroke(path);
  ctx.restore();

  ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  const [x, y] = core.screen(cam, view, ...b.at), size = clamp(12 + k * 62, 15, 58), clear = picked === b ? 1 - ramp(k, 0.1, 0.22) : 1;
  ctx.globalAlpha = up * clear;
  ctx.font = `${size}px Lettering`;
  ctx.lineWidth = 7;
  ctx.strokeStyle = face;
  ctx.strokeText(b.number, x, y - high);
  ctx.fillStyle = ink;
  ctx.fillText(b.number, x, y - high);
};

// The warning triangle, and a slow beacon round the district.
const hazard = (b, age, t, place, px) => {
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

// A biohazard placard, a failing glow round the district, and spores rising.
const badge = biohazard(192, soot);
const blight = (b, age, t, place, px) => {
  const seen = ramp(age, 1.8, 2.6), { k } = cam, path = fills.get(b.cd);
  if (seen <= 0) return;
  place(0, 0);
  ctx.lineJoin = "round";
  const glow = calm.matches ? 0.5 : 0.25 + 0.75 * Math.max(0, Math.sin(t * 1.9 + b.cd) * Math.sin(t * 0.7));
  ctx.strokeStyle = acid;
  ctx.globalAlpha = seen * 0.45 * glow;
  ctx.lineWidth = px * 11;
  ctx.stroke(path);
  ctx.globalAlpha = seen;
  ctx.strokeStyle = soot;
  ctx.lineWidth = px * 4;
  ctx.stroke(path);
  ctx.strokeStyle = acid;
  ctx.lineWidth = px * 1.6;
  ctx.stroke(path);
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  const [x, y] = core.screen(cam, view, ...b.at), r = clamp(12 + k * 70, 15, 52) + lens.get(b.id) * 2;
  if (!calm.matches) for (let i = 0; i < 9; i++) {
    const u = (t * 0.11 + i * 0.381) % 1, side = Math.sin(i * 2.4) * r * 1.7 + Math.sin(t * 0.8 + i) * 4;
    ctx.globalAlpha = seen * 0.9 * Math.sin(u * Math.PI);
    ctx.fillStyle = acid;
    ctx.beginPath(); ctx.arc(x + side, y + r * 1.2 - u * r * 3.4, 1.1 + i % 3 * 0.6, 0, 7); ctx.fill();
  }
  ctx.globalAlpha = seen;
  ctx.save();
  ctx.translate(x, y);
  ctx.rotate(-0.09);
  for (const [color, by] of [[soot, 1], [acid, 0.9]]) {
    ctx.fillStyle = color;
    ctx.beginPath();
    for (const [a, c] of [[0, -1], [1, 0], [0, 1], [-1, 0]]) ctx.lineTo(a * r * 1.25 * by, c * r * 1.25 * by);
    ctx.closePath();
    ctx.fill();
  }
  ctx.drawImage(badge, -r * 0.62, -r * 0.66, r * 1.24, r * 1.24);
  ctx.restore();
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
  // Still water needs few frames.
  if (moving || now - drawn > 45) { draw(now, dt); pinned(age); drawn = now; }
  if (moving || !calm.matches) wake();
};
const wake = () => { if (!frame && !document.hidden) frame = requestAnimationFrame(tick); };
const soon = () => { drawn = 0; wake(); };
document.addEventListener("visibilitychange", () => { last = performance.now(); wake(); });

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
      cell.onpointerenter = cell.onfocus = () => { over = b.cd; soon(); };
      cell.onpointerleave = cell.onblur = () => { over = null; soon(); };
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
  panel.replaceChildren(...[sign, w && el("div", { className: `band ${w.kind}` }, el("b", {}, w.kind === "decay" && biohazard(56, acid), w.tag)), body].filter(Boolean));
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
let days = [], shown = [];
const calendar = () => {
  const first = core.today(Date.now()), strip = $("days");
  strip.style.setProperty("--n", span);
  const dates = Array.from({ length: span }, (_, i) => new Date(Date.parse(first) + i * 864e5).toISOString().slice(0, 10));
  shown = coming.filter(x => x.meeting.date <= dates.at(-1));
  const most = Math.max(...dates.map(date => shown.filter(x => x.meeting.date === date).length));
  days = dates.map((date, i) => {
    const on = shown.filter(x => x.meeting.date === date);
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
  $("now").replaceChildren(...(x ? [el("b", { textContent: chosen ? `${short(x.meeting.date)}: ${x.board.label}` : "The next two months" }), chosen ? x.meeting.title : `${shown.length} ${shown.length === 1 ? "meeting" : "meetings"} ahead`] : ["No meetings are listed ahead."]));
  $("tour").disabled = !shown.length;
  for (const d of days) d.e.classList.toggle("at", d.date === chosen?.date);
  const lit = days.find(d => d.date === chosen?.date)?.e, strip = $("days");
  if (lit) strip.scrollTo({ left: lit.offsetLeft - strip.clientWidth / 2, behavior: calm.matches ? "auto" : "smooth" });
};

let timer;
const stop = () => { touring = false; clearInterval(timer); $("tour").textContent = "Play"; $("tour").setAttribute("aria-pressed", "false"); };
const next = () => {
  const at = shown.findIndex(x => x.meeting === chosen) + 1;
  if (at >= shown.length) { stop(); return pick(null); }
  pick(shown[at].board, shown[at].meeting, true);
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
  soon();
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
    return soon();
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
  if (over !== (b?.cd ?? null)) { over = b?.cd ?? null; soon(); }
};
const drop = e => {
  if (!held.delete(e.pointerId) || held.size) return;
  canvas.classList.remove("held");
  if (e.type === "pointerup" && moved <= 5) { const b = byCd.get(core.locate(city, ...core.world(cam, view, ...local(e)))); pick(b === picked ? null : b ?? null); }
};
canvas.onpointerup = canvas.onpointercancel = drop;
canvas.onpointerleave = () => { $("tip").hidden = true; over = null; soon(); };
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
night.addEventListener("change", () => { mix(); soon(); });
new ResizeObserver(() => { const settled = !goal; measure(); if (!cam || settled) cam = null; go(); soon(); }).observe(canvas);
addEventListener("hashchange", () => pick(byId.get(location.hash.slice(1)) ?? null));
mix();
roster();
calendar();
measure();
const first = byId.get(location.hash.slice(1));
if (first) { opening = 9; pick(first); } else { flag(); note(); go(); }
document.fonts.load("20px Lettering").then(soon);
}

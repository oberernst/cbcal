// core is the map's arithmetic: no drawing, no page. Points are on the flat
// grid make.py lays, x east and y south.
const core = (() => {
  const clamp = (v, a, b) => Math.min(b, Math.max(a, v));

  const unpack = steps => {
    const out = [];
    let x = 0, y = 0;
    for (let i = 0; i < steps.length; i += 2) out.push([x += steps[i], y += steps[i + 1]]);
    return out;
  };

  const box = points => {
    let a = Infinity, b = Infinity, c = -Infinity, d = -Infinity;
    for (const [x, y] of points) { a = Math.min(a, x); b = Math.min(b, y); c = Math.max(c, x); d = Math.max(d, y); }
    return [a, b, c, d];
  };

  // open lays out the districts from the arcs they share. An arc of one
  // district is shore; an arc of two is a boundary between them.
  const open = raw => {
    const arcs = raw.arcs.map(steps => ({ points: unpack(steps), of: [] }));
    const districts = new Map();
    for (const { cd, arcs: polygons, at } of raw.districts) {
      const rings = polygons.flat().map(ids => ids.flatMap((id, n) => {
        const arc = arcs[id < 0 ? ~id : id];
        if (!arc.of.includes(cd)) arc.of.push(cd);
        return (id < 0 ? arc.points.toReversed() : arc.points).slice(n ? 1 : 0);
      }));
      districts.set(cd, { cd, at, rings, box: box(rings.flat()) });
    }
    return { ...raw, arcs, districts, around: raw.around.map(unpack), rings: raw.rings.map(lines => lines.map(unpack)) };
  };

  const project = (city, lon, lat) => [(lon - city.west) * city.across, (city.north - lat) * city.down];

  const locate = (city, x, y) => {
    for (const { cd, rings, box: [a, b, c, d] } of city.districts.values()) {
      if (x < a || x > c || y < b || y > d) continue;
      let inside = false;
      for (const ring of rings)
        for (let i = 0, j = ring.length - 1; i < ring.length; j = i++) {
          const [x1, y1] = ring[i], [x2, y2] = ring[j];
          if (y1 > y !== y2 > y && x < (x2 - x1) * (y - y1) / (y2 - y1) + x1) inside = !inside;
        }
      if (inside) return cd;
    }
  };

  const ways = { left: [-1, 0], right: [1, 0], up: [0, -1], down: [0, 1] };

  // step is the board nearest one way from another, straight ahead preferred.
  const step = (boards, from, way) => {
    const [ux, uy] = ways[way];
    let best, least = Infinity;
    for (const b of boards) {
      const dx = b.at[0] - from.at[0], dy = b.at[1] - from.at[1];
      const ahead = dx * ux + dy * uy, aside = Math.abs(dx * uy) + Math.abs(dy * ux);
      if (ahead <= 0 || aside > ahead * 1.6) continue;
      const cost = ahead + aside * 1.5;
      if (cost < least) { best = b; least = cost; }
    }
    return best;
  };

  // A view is the canvas's size and how much of each side the panels cover.
  const middle = v => [(v.left + v.width - v.right) / 2, (v.top + v.height - v.bottom) / 2];
  const fit = ([a, b, c, d], v) => ({
    x: (a + c) / 2, y: (b + d) / 2,
    k: Math.min((v.width - v.left - v.right) / (c - a), (v.height - v.top - v.bottom) / (d - b)),
  });
  const screen = (cam, v, x, y) => { const [mx, my] = middle(v); return [(x - cam.x) * cam.k + mx, (y - cam.y) * cam.k + my]; };
  const world = (cam, v, x, y) => { const [mx, my] = middle(v); return [(x - mx) / cam.k + cam.x, (y - my) / cam.k + cam.y]; };

  // sight is the box of the sheet the whole canvas shows, and pad pixels more.
  const sight = (cam, v, pad) => [...world(cam, v, -pad, -pad), ...world(cam, v, v.width + pad, v.height + pad)];
  const meets = ([a, b, c, d], [e, f, g, h]) => a <= g && e <= c && b <= h && f <= d;

  // pace watches how long the frames of a flight take, in milliseconds, and
  // halves the resolution of later ones where the machine falls behind.
  const pace = () => {
    let usual = 16, behind = false;
    return {
      took: gap => { usual += (Math.min(gap, 100) - usual) * 0.1; behind ||= usual > 32; },
      scale: (full, flying) => flying && behind ? full / 2 : full,
    };
  };

  // thin leaves out the points of a line that stand less than gap off it.
  const thin = (points, gap) => {
    if (points.length < 3) return points;
    const [x1, y1] = points[0], [x2, y2] = points.at(-1), long = Math.hypot(x2 - x1, y2 - y1);
    let far = 0, at = 0;
    for (let i = 1; i < points.length - 1; i++) {
      const [x, y] = points[i], u = long && clamp(((x - x1) * (x2 - x1) + (y - y1) * (y2 - y1)) / long ** 2, 0, 1);
      const off = Math.hypot(x - x1 - u * (x2 - x1), y - y1 - u * (y2 - y1));
      if (off > far) { far = off; at = i; }
    }
    return far <= gap ? [points[0], points.at(-1)] : [...thin(points.slice(0, at + 1), gap).slice(0, -1), ...thin(points.slice(at), gap)];
  };

  const zone = "America/New_York";
  const calendar = new Intl.DateTimeFormat("en-CA", { timeZone: zone, year: "numeric", month: "2-digit", day: "2-digit" });
  const today = now => calendar.format(now);
  const apart = (a, b) => Math.round((Date.parse(b) - Date.parse(a)) / 864e5);
  const until = (date, now) => {
    const n = apart(today(now), date);
    return n < 0 ? "Over" : n === 0 ? "Today" : n === 1 ? "Tomorrow" : `In ${n} days`;
  };

  const ahead = (boards, now) => boards
    .flatMap(board => (board.covered?.meetings ?? []).map(meeting => ({ board, meeting })))
    .filter(({ meeting: m }) => m.to ? Date.parse(m.to) > now : m.date >= today(now))
    .sort((a, b) => a.meeting.date.localeCompare(b.meeting.date) || (a.meeting.from ?? "").localeCompare(b.meeting.from ?? ""));

  const hours = (m, clock) => !m.from ? "Time not posted" : m.until ? clock(m.from) : `${clock(m.from)} to ${clock(m.to)}`;

  // A board's highest point on the sheet, whose y grows southward.
  const tip = rings => rings.flat().reduce((a, b) => b[1] < a[1] ? b : a);
  const bar = (n, most) => most <= 5 ? 16 + 6 * n : 16 + 30 * n / most;

  const senate = "https://www.nysenate.gov/legislation/laws/PBO/";
  const notice = { name: "Open Meetings Law § 104", says: "Public notice. A public body that is able to must post the time and place of its meetings conspicuously on its website.", href: `${senate}104` };
  const video = { name: "Open Meetings Law § 103-a", says: "Meetings by video. A local public body that holds them must keep an official website and post the recordings there.", href: `${senate}103-A` };
  const unread = "so this map can’t show its meetings or carry its notices.";
  const blocked = { kind: "tape", tag: "Warning", title: "Calendar blocked", law: [notice, video] };
  const ailing = { kind: "medical", tag: "Medical emergency", title: "Calendar in critical condition", law: [notice] };
  // What is wrong with a board's calendar, as seen in December 2026.
  const warnings = {
    "manhattan-5": { ...blocked, why: `This board’s site puts a browser check in front of its pages. Programs are turned away, ${unread}` },
    "manhattan-11": { ...blocked, why: `This board keeps its calendar on Airtable, which bars programs from reading it, ${unread}` },
    "bronx-12": { ...ailing, why: `In December 2026 this board’s calendar page had no dates on it, and its newest agenda was from May. The patient is the calendar, not the neighborhood.` },
  };
  const warning = b => b.covered ? null : warnings[b.id] ?? null;

  return { hours, open, unpack, box, project, tip, bar, warning, locate, step, middle, fit, screen, world, sight, meets, pace, thin, zone, today, apart, until, ahead };
})();

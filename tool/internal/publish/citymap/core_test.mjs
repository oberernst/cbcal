import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

const read = name => readFileSync(new URL(name, import.meta.url), "utf8");
const core = new Function(read("core.js") + "\nreturn core")();
const city = core.open(JSON.parse(read("city.json")));
const boards = JSON.parse(read("boards.json")).map(b => ({ ...b, at: city.districts.get(b.cd).at }));
const board = id => boards.find(b => b.id === id);

test("a street address falls in its own district", () => {
  for (const [cd, lon, lat] of [[204, -73.911003, 40.843511], [204, -73.919785, 40.83106], [105, -73.9857, 40.7484], [164, -73.9654, 40.7829], [501, -74.0765, 40.6431]])
    assert.equal(core.locate(city, ...core.project(city, lon, lat)), cd);
  assert.equal(core.locate(city, ...core.project(city, -74.04, 40.66)), undefined);
});

test("every label sits inside its district", () => {
  for (const [cd, d] of city.districts) assert.equal(core.locate(city, ...d.at), cd);
});

test("the arrow keys reach every board from any other", () => {
  const reached = new Set(["bronx-4"]);
  for (const id of reached) for (const way of ["left", "right", "up", "down"]) {
    const next = core.step(boards, board(id), way);
    if (next) reached.add(next.id);
  }
  assert.equal(reached.size, 59);
});

test("right goes east", () => {
  assert.ok(core.step(boards, board("bronx-4"), "right").at[0] > board("bronx-4").at[0]);
  assert.equal(core.step(boards, board("staten-island-3"), "left"), undefined);
});

test("a box is fitted in the room the panels leave", () => {
  const view = { width: 1000, height: 600, left: 200, right: 300, top: 0, bottom: 100 };
  const cam = core.fit([0, 0, 100, 100], view);
  const at = (x, y) => core.screen(cam, view, x, y);
  assert.ok(at(0, 0)[0] >= 200 && at(100, 100)[0] <= 700 && at(0, 0)[1] >= 0 && at(100, 100)[1] <= 500);
  const [x, y] = core.world(cam, view, ...at(30, 70));
  assert.ok(Math.abs(x - 30) < 1e-9 && Math.abs(y - 70) < 1e-9);
});

test("days are counted on New York's calendar", () => {
  const late = new Date("2027-01-04T04:30:00Z");
  assert.equal(core.today(late), "2027-01-03");
  assert.equal(core.until("2027-01-03", late), "Today");
  assert.equal(core.until("2027-01-04", late), "Tomorrow");
  assert.equal(core.until("2027-03-15", late), "In 71 days");
});

test("a meeting is ahead until it ends, and a cancelled one still shows", () => {
  const m = (id, from, to, status = "confirmed") => ({ id, date: from.slice(0, 10), from, to, status });
  const some = [{ id: "b", covered: { meetings: [
    m("over", "2027-01-04T18:30:00-05:00", "2027-01-04T20:00:00-05:00"), m("later", "2027-01-06T19:00:00-05:00", "2027-01-06T20:30:00-05:00", "cancelled"),
    { id: "untimed", date: "2027-01-05", status: "tentative" } ] } }, { id: "c" }];
  assert.deepEqual(core.ahead(some, new Date("2027-01-04T19:00:00-05:00")).map(x => x.meeting.id), ["over", "untimed", "later"]);
  assert.deepEqual(core.ahead(some, new Date("2027-01-04T20:01:00-05:00")).map(x => x.meeting.id), ["untimed", "later"]);
});

test("a board's flag stands on its northern tip", () => {
  for (const id of ["manhattan-10", "bronx-8", "brooklyn-14"]) {
    const d = city.districts.get(board(id).cd), [x, y] = core.tip(d.rings);
    assert.equal(y, d.box[1]);
    assert.ok(d.rings.flat().some(p => p[0] === x && p[1] === y));
  }
});

test("a day's bar grows with its meetings, up to the busiest day's", () => {
  assert.deepEqual([1, 2, 3].map(n => core.bar(n, 3)), [22, 28, 34]);
  const tall = [1, 4, 5, 9].map(n => core.bar(n, 9));
  assert.ok(tall.every((h, i) => !i || h > tall[i - 1]));
  assert.equal(tall.at(-1), 46);
});

test("the page's script is one a browser takes", () => {
  assert.doesNotThrow(() => new Function(read("core.js") + read("map.js")));
});

test("a board whose calendar programs cannot read is taped off, and one left to go stale is a medical emergency", () => {
  const of = kind => boards.filter(b => core.warning(b)?.kind === kind).map(b => b.id);
  assert.deepEqual(of("tape"), ["manhattan-5", "manhattan-11"]);
  assert.deepEqual(of("medical"), ["bronx-12", "brooklyn-12"]);
  assert.equal(boards.filter(b => core.warning(b)).length, 4);
  const [five, eleven] = ["manhattan-5", "manhattan-11"].map(id => core.warning(board(id)));
  assert.deepEqual(five.law.map(l => l.href), ["https://www.nysenate.gov/legislation/laws/PBO/104", "https://www.nysenate.gov/legislation/laws/PBO/103-A"]);
  assert.deepEqual(eleven.law, five.law);
  assert.notEqual(eleven.why, five.why);
});

test("an ailing calendar is told apart from its neighborhood, and says where any dates are", () => {
  for (const id of ["bronx-12", "brooklyn-12"]) assert.match(core.warning(board(id)).why, /not the neighborhood/);
  for (const id of ["bronx-12", "brooklyn-12"]) assert.equal(core.warning(board(id)).tag, "Medical emergency");
  assert.match(core.warning(board("brooklyn-12")).why, /home page/);
  assert.match(board("brooklyn-12").url, /index\.page$/);
});

test("a covered board carries no warning", () => {
  for (const b of boards) assert.equal(core.warning({ ...b, covered: {} }), null);
});

test("only an end the board posted is shown", () => {
  const clock = at => at.slice(11, 16), from = "2027-01-04T19:00:00-05:00", to = "2027-01-04T20:30:00-05:00";
  assert.equal(core.hours({ from, to }, clock), "19:00 to 20:30");
  assert.equal(core.hours({ from, to, until: "unposted" }, clock), "19:00");
  assert.equal(core.hours({}, clock), "Time not posted");
});

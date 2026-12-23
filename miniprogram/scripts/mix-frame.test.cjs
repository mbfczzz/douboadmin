const test = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

// The stills to choose a moment by: read once the slider rests, kept, and
// never one the slider has already left.
function open(reply) {
  let due = null;
  const h = harness({ setTimeout: (fn) => ((due = fn), 1), clearTimeout: () => (due = null) });
  const c = h.component("pages/mix/frame"), asked = [], told = [];
  h.service("request").request = async (_path, _method, body) => (asked.push(body.at), reply(body.at));
  Object.assign(c.data, { source: null, at: 0, frames: true });
  c.triggerEvent = (name, detail) => told.push([name, detail.at]);
  const rest = async () => { const fn = due; due = null; await fn?.(); };
  c.read(0, 0); // no video yet: nothing is asked
  return { h, c, asked, told, rest, slide: (value) => ({ detail: { value } }) };
}

test("a still is read when the slider rests, and an older reply never replaces it", async () => {
  const waiting = {};
  const { c, asked, told, rest, slide } = open((at) => new Promise((done) => (waiting[at] = () => done({ image: "still-" + at }))));
  c.load("v");
  c.changing(slide(12)); c.changing(slide(20));
  assert.deepEqual([asked.length, c.data.now], [0, "2.0"]);
  c.change(slide(20));
  const first = rest();
  c.change(slide(31));
  const second = rest();
  waiting[3.1](); await second;
  waiting[2](); await first;
  assert.deepEqual([asked, c.data.image, c.data.loading], [[2, 3.1], "still-3.1", false]);
  assert.deepEqual(told.at(-1), ["at", 3.1]);
  c.change(slide(31));
  await rest();
  assert.equal(asked.length, 2, "kept");
});

test("a video opens at the moment given, and the slider never passes its last frame", async () => {
  const { c, asked, rest } = open((at) => ({ image: "still-" + at }));
  Object.assign(c.data, { source: { id: "v", data: { duration: 11.1 } }, at: 3.2 });
  c.open();
  assert.deepEqual([c.data.value, c.data.now, c.data.last, c.data.seconds], [32, "3.2", 110, 11.1]);
  await rest();
  c.open(); // attached and observed: once
  await rest();
  assert.deepEqual(asked, [3.2]);
});

test("a still that cannot be read leaves the last one and the time usable; without the server's stills none is asked", async () => {
  let fails = false;
  const { c, asked, rest, slide } = open((at) => { if (fails) throw new Error("busy"); return { image: "still-" + at }; });
  c.load("v");
  c.change(slide(10)); await rest();
  fails = true;
  c.change(slide(40)); await rest();
  assert.deepEqual([c.data.image, c.data.missed, c.data.now], ["still-1", true, "4.0"]);
  c.data.frames = false;
  c.change(slide(50)); await rest();
  assert.equal(asked.length, 2);
});

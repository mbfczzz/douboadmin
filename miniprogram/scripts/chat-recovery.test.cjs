const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

async function fixture() {
  const h = harness();
  await h.api.signIn();
  const keys = [], replies = [];
  const input = { kind: "chat", model: "seed", prompt: "继续修改", assets: [] };
  const turn = sessionId => h.api.submitInput({ ...input, sessionId }, "agent", true);
  h.service("request").request = async (path, _, __, key) => {
    if (path === "/jobs/quote") return { billingEnabled: false, units: 0 };
    keys.push(key);
    return new Promise((resolve, reject) => replies.push({ resolve, reject }));
  };
  const send = async id => {
    const promise = turn(id);
    await new Promise(setImmediate);
    return { promise, ...replies.shift() };
  };
  return { h, keys, send };
}

test("two projects with the same model and text retain distinct retry keys", async () => {
  const { keys, send } = await fixture();
  for (const id of ["A", "B", "A", "B"]) {
    const { promise, reject } = await send(id);
    reject(new Error("断网"));
    await assert.rejects(promise, /断网/);
  }
  assert.notEqual(keys[0], keys[1]);
  assert.deepEqual(keys.slice(0, 2), keys.slice(2));
});

test("a late acknowledgement from another project cannot clear the retry key", async () => {
  const { keys, send } = await fixture();
  const a = await send("A");
  const b = await send("B");
  b.reject(new Error("断网"));
  await assert.rejects(b.promise);
  a.resolve({ id: "accepted" });
  await a.promise;
  const retry = await send("B");
  retry.resolve({ id: "recovered" });
  await retry.promise;
  assert.equal(keys[1], keys[2]);
});

test("storage cleanup failure does not mark an accepted chat as failed", async () => {
  const { h, send } = await fixture();
  const a = await send("A");
  h.wx.removeStorageSync = () => { throw new Error("设备异常"); };
  a.resolve({ id: "accepted" });
  assert.equal((await a.promise).id, "accepted");
});

test("upgrading a model-only retry keeps its idempotency key and separates later turns", async () => {
  const { h, keys, send } = await fixture();
  const legacy = "pending-agent:wx-user:seed";
  const input = { kind: "chat", model: "seed", prompt: "继续修改", assets: [], sessionId: "A" };
  h.storage.set(legacy, { fingerprint: JSON.stringify(input), key: "original", input });
  const first = await send("A");
  first.reject(new Error("断网"));
  await assert.rejects(first.promise);
  assert.equal(h.storage.has(legacy), false);
  for (const result of ["replayed", "new"]) {
    const request = await send("A");
    request.resolve({ id: result });
    assert.equal((await request.promise).id, result);
  }
  assert.deepEqual(keys.slice(0, 2), ["original", "original"]);
  assert.notEqual(keys[2], "original");
});

test("a disconnected turn survives a second draft and a different attachment in the same project", async () => {
  const h = harness(), keys = [];
  await h.api.signIn();
  h.service("request").request = async (path, _, input, key) => {
    if (path === "/jobs/quote") return { billingEnabled: false, units: 0 };
    keys.push(key);
    throw Error("断网");
  };
  for (const [prompt, img] of [["原稿","a"], ["改稿","a"], ["原稿","b"], ["原稿","a"], ["改稿","a"]]) {
    const input = { kind: "chat", sessionId: "project", model: "seed", prompt, assets: [img] };
    await assert.rejects(h.api.submitInput(input, "agent", true), /断网/);
  }
  assert.equal(new Set(keys).size, 3);
  assert.deepEqual(keys.slice(0, 2), keys.slice(3));
});

for (const kind of ["chat", "mix"]) {
  test(kind + " identical requests from overlapping pages cannot create two jobs", async () => {
    const h = harness(), keys = [];
    await h.api.signIn();
    const input = kind === "mix" ? { kind, mix: { style: "auto" }, prompt: "同款" }
      : { kind, model: "seed", sessionId: "p", prompt: "继续创作" };
    let complete;
    const slow = new Promise(done => { complete = done; });
    let calls = 0;
    h.service("request").request = async (path, _, __, key) => {
      if (path === "/jobs/quote") {
        if (!calls++) await slow;
        return { billingEnabled: false, units: 0 };
      }
      keys.push(key);
      return { id: key };
    };
    const send = () => h.api.submitInput(input, kind === "mix" ? "mix" : "agent");
    const overlap = Promise.allSettled([send(), send()]);
    await new Promise(setImmediate);
    complete();
    const result = await overlap;
    assert.ok(result.some(r => r.status === "fulfilled"));
    assert.equal(new Set(keys).size, 1);
    await send();
    assert.equal(new Set(keys).size, 2);
  });
}

const { test } = require("node:test");
const assert = require("node:assert/strict");
const { open, plain, tap, settle, config, video, shut } = require("./agent-post-fixture.cjs");

// The one-tap tools where a tap could go wrong: which video is meant, a second tap, a project left meanwhile, a server that cannot do it all.
const file = (id, n) => ({ id, label: "视频" + n, isVideo: true, data: { type: "video/mp4" } });
const titled = { id: "t", status: "succeeded", resultAssetId: "asset-t", createdAt: "2026-12-24T00:00:00Z",
  input: { kind: "mix", prompt: "加字幕", sessionId: "p", assets: ["asset-v"], mix: { style: "post", post: { clips: [{ asset: 0 }], subtitles: {} } } } };
const urls = (h) => h.nav.map((n) => n.url);

test("视频后期 from the skills works on the attached video, else on the one made last, as that was set up", async () => {
  const last = await open([video("v")]);
  await last.p.openSubtitles(tap({ id: "subtitles" }));
  assert.deepEqual(urls(last.h), ["/pages/mix/subtitles?asset=asset-v&session=p"]);

  const again = await open([titled, video("v")]); // what came of the same tool opens as it was set
  await again.p.openSubtitles(tap({ id: "subtitles" }));
  assert.deepEqual(urls(again.h), ["/pages/mix/subtitles?job=t&asset=asset-t&session=p"]);
  const other = await open([titled, video("v")]);
  await other.p.openSubtitles(tap({ id: "remove-subtitles" }));
  assert.deepEqual(urls(other.h), ["/pages/mix/remove-subtitles?asset=asset-t&session=p"]);

  const one = await open([video("v")]);
  one.p.setData({ attached: [file("a1", 1)] });
  await one.p.openSound(tap({ id: "sound-music" }));
  await one.p.openSound(tap({ id: "sound-dance" })); // not a tool of this server
  assert.deepEqual(urls(one.h), ["/pages/mix/sound?action=music&asset=a1&session=p"]);
});

test("with several videos attached it asks which; none chosen, or busy with something else, nothing opens", async () => {
  const { h, p, sheets, pick, component } = await open([video("v")]);
  p.setData({ attached: [file("a1", 1), file("a2", 2)] });
  const opened = p.openSubtitles(tap({ id: "subtitles" }));
  await settle();
  assert.deepEqual([sheets[0].title, plain(sheets[0].items.map((i) => [i.key, i.title]))], ["选择要处理的视频", [["a1", "视频1"], ["a2", "视频2"]]]);
  await pick("a2");
  await opened;
  assert.deepEqual(urls(h), ["/pages/mix/subtitles?asset=a2&session=p"]);

  const closed = await open([video("v")]);
  closed.p.setData({ attached: [file("a1", 1), file("a2", 2)] });
  const left = closed.p.openSubtitles(tap({ id: "remove-subtitles" }));
  await settle();
  shut(closed.component);
  await left;
  for (const busy of ["busy", "uploading", "voiceBusy", "choosing", "starting"]) {
    closed.p.setData({ attached: [], [busy]: true });
    await closed.p.openSubtitles(tap({ id: "subtitles" }));
    closed.p.setData({ [busy]: false });
  }
  assert.deepEqual(urls(closed.h), []);
  assert.equal(component.data.visible, false);
});

test("后期 under the composer opens the tools of the video attached, and of none when there is none", async () => {
  const { p, sheets, component } = await open([video("v")]);
  await p.useSkillAction(tap({ id: "post" }));
  assert.equal(sheets.length, 0);
  p.setData({ attached: [file("a1", 1)] });
  const done = p.useSkillAction(tap({ id: "post" }));
  await settle();
  assert.deepEqual([sheets[0].title, p.data.working], ["处理这条视频", "a1"]);
  await p.addSound(tap({ id: "vg" })); // another card's button while this sheet is open
  await p.moreTools(tap({ id: "vg" }));
  assert.equal(sheets.length, 1);
  shut(component);
  await done;
  assert.equal(p.data.working, "");
});

test("截帧 from 更多 takes a picture for the message; a card with nothing made yet does nothing", async () => {
  const running = { ...video("r"), status: "running", resultAssetId: "" };
  const { h, p, pick, posted, sheets } = await open([running, video("v")]);
  const done = p.moreTools(tap({ id: "vg" }));
  await pick("still");
  assert.deepEqual(urls(h), ["/pages/mix/still?pick=1&asset=asset-v"]);
  h.nav[0].events.picked([]);
  await done;
  assert.deepEqual([p.data.working, p.data.uploading], ["", false]);
  for (const act of ["goOn", "addSubtitles", "addSound", "moreTools", "animate", "runPost"]) await p[act](tap({ id: "rg" }));
  await p.animate(tap({ id: "vg" })); // a video is not a picture to set moving
  await p.runPost(tap({ id: "vg" }));
  assert.deepEqual([posted().length, sheets.length], [0, 1]);
});

test("the project left while a tool is sent: before the points are known nothing goes, after it the job stays where it was asked", async () => {
  for (const [when, jobs] of [["/jobs/quote", 0], ["/jobs", 1]]) {
    const { h, p, posted } = await open([video("v")]);
    const answer = h.wx.request;
    h.wx.request = (o) => {
      if (o.url.endsWith(when) && o.method === "POST") p.setData({ session: { ...p.data.session, id: "q" } });
      answer(o);
    };
    const before = p.data.messages.length;
    await p.addSubtitles(tap({ id: "vg" }));
    assert.deepEqual([posted().map((j) => j.sessionId), p.data.messages.length, p.data.generating, p.data.working], [Array(jobs).fill("p"), before, false, ""], when);
  }
});

test("a 旁白 is offered where something can read it, after what is made at once", async () => {
  const keys = async (post) => {
    const { p, component } = await open([video("v")], { "/mix/config": () => ({ ...config, post }) });
    void p.addSound(tap({ id: "vg" }));
    await settle();
    return plain(component.data.items.map((i) => i.key));
  };
  assert.deepEqual(await keys({ dub: true }), ["both", "music", "effects", "read", "mute", "own"]);
  assert.deepEqual(await keys({ translate: true, voices: ["女声"] }), ["read", "translate", "mute", "own"]);
  assert.deepEqual(await keys({ translate: true }), ["translate", "mute", "own"]);
});

test("what the server can do is asked again after it could not be read", async () => {
  let down = true;
  const { p, errors, sheets, component } = await open([video("v")], { "/mix/config": () => (down ? { error: "服务暂时不可用" } : config) });
  await p.addSound(tap({ id: "vg" }));
  assert.deepEqual([errors, sheets.length, p.data.working], [["服务暂时不可用"], 0, ""]);
  down = false;
  const done = p.addSound(tap({ id: "vg" }));
  await settle();
  assert.equal(sheets.length, 1);
  shut(component);
  await done;
});

test("a picture cut out that cannot join the project says so and frees the composer", async () => {
  const { h, p, errors } = await open([video("v")]);
  h.service("agent").updateSession = async () => { throw new Error("素材保存失败，请重试"); };
  const done = p.captureFrame(tap({ asset: "asset-v" }));
  await settle();
  h.nav[0].events.picked([{ id: "s", version: 1, data: { type: "image/jpeg", url: "/m/s.jpg" } }]);
  await done;
  assert.deepEqual([errors, p.data.uploading, p.data.attached.length], [["素材保存失败，请重试"], false, 0]);
});

test("a second tap of the same finger does not go through to the sheet, or the dialog, that comes up under it", async () => {
  const { h, p, component, posted, pick } = await open([video("v")]);
  const done = p.addSound(tap({ id: "vg" }));
  await pick("separate"); // 分离人声: its two ways come up in the same place
  component.pick(tap({ key: "vocal" }));
  component.close();
  await settle();
  assert.deepEqual([posted().length, component.data.visible, plain(component.data.items.map((i) => i.key))], [0, true, ["vocal", "backing"]]);
  await pick("vocal"); // chosen once it is seen
  await done;
  assert.deepEqual(posted().map((j) => j.mix.post.voice), ["vocal"]);

  const dialog = h.component("components/ui-dialog"), choices = p.selectComponent;
  p.selectComponent = (id) => (id === "#ui-dialog" ? dialog : choices(id));
  const sent = p.addSound(tap({ id: "vg" }));
  await settle();
  component.opened = 0;
  component.pick(tap({ key: "music", value: "核价中…" })); // tapped before its points showed: they are asked
  await settle();
  dialog.confirm(); // the same finger again
  await settle();
  assert.deepEqual([dialog.data.visible, dialog.data.title, dialog.data.amount, posted().length], [true, "本次将使用", "12", 1]);
  dialog.opened = 0;
  dialog.confirm();
  await sent;
  assert.deepEqual([posted().length, posted()[1].mix.aiMusic, posted()[1].expectedCostUnits], [2, true, 1200]);
});

test("points that came after the row was painted are asked before anything is sent", async () => {
  const { h, p, component, posted } = await open([video("v")]);
  const asked = [];
  let yes = false;
  h.wx.showModal = async (o) => (asked.push(o.content), { confirm: yes });
  for (const sends of [0, 1]) {
    const done = p.addSound(tap({ id: "vg" }));
    await settle();
    assert.equal(component.data.items[1].value, "12 积分"); // known by now, but the finger came down on 核价中…
    component.opened = 0;
    component.pick(tap({ key: "music", value: "核价中…" }));
    await done;
    assert.deepEqual([asked.length, posted().length], [sends + 1, sends]);
    yes = true;
  }
  assert.match(asked[0], /12 积分/);
  assert.equal(posted()[0].expectedCostUnits, 1200);
});

test("a tap is of the project and the page it was made on: gone from either before the tools came, nothing opens", async () => {
  for (const leave of [(p) => p.setData({ session: { ...p.data.session, id: "q" } }), (p) => (p.visible = false)]) {
    const { h, p, sheets, posted } = await open([video("v")]);
    const pass = h.wx.request;
    let release;
    h.wx.request = (o) => (o.url.endsWith("/mix/config") ? (release = () => pass(o)) : pass(o));
    const done = p.addSubtitles(tap({ id: "vg" }));
    await settle();
    assert.equal(p.data.working, "asset-v");
    leave(p);
    release();
    await done;
    assert.deepEqual([posted().length, sheets.length, h.nav.length, p.data.working], [0, 0, 0, ""]);
  }
});

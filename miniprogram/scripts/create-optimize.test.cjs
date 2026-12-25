const { test } = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const { harness } = require("./harness.cjs");

// 优化提示词 is a chat task (priced, confirmed, charged like AI写剧本): its
// answer replaces the prompt; 撤销 brings back what was written.
function setup(answer) {
  const h = harness(), sent = [];
  h.service("../utils/config-cache").loadConfig = async () => ({ models: [{ id: "chat-1", kind: "chat" }] });
  h.service("jobs").submitInput = async (input, channel) => {
    sent.push([input, channel]);
    return { id: "j" + sent.length, status: "succeeded", result: typeof answer === "function" ? answer() : answer };
  };
  const page = h.page("create");
  page.visible = true;
  page.setData({ kind: "video", model: "v1", duration: 10, maxPromptChars: 2000, prompt: "@图片1 女孩海边", hasPrompt: true });
  return { h, page, sent };
}

test("创作 optimizes the prompt as a paid chat task and can undo it", async () => {
  const { page, sent } = setup("```text\n“镜头1：@图片1 的女孩在海边慢走，写「夏日」。”\n```");
  await page.optimizePrompt();
  assert.equal(sent.length, 1);
  assert.equal(sent[0][0].kind, "chat");
  assert.equal(sent[0][1], "optimize", "priced and confirmed like AI写剧本, kept apart from its pending one");
  assert.equal(sent[0][0].purpose, "prompt-optimize", "a single question: no earlier chat sent with it");
  assert.match(sent[0][0].prompt, /不写「0–3秒」[^]*最长不超过 2000 字[^]*类型：视频，时长 10 秒[^]*@图片1 女孩海边$/);
  assert.equal(page.data.prompt, "镜头1：@图片1 的女孩在海边慢走，写「夏日」。");
  page.undoOptimize();
  assert.equal(page.data.prompt, "@图片1 女孩海边");
});

test("优化 keeps every material, or changes nothing", async () => {
  for (const bad of ["女孩在海边。", "@图片1 和 @图片2 的女孩。", "@图片 1 的女孩。"]) {
    const { h, page } = setup(bad);
    const shown = [];
    h.wx.showModal = (o) => (shown.push(o.content), o.success && o.success({ confirm: true }));
    h.wx.showToast = (o) => shown.push(o.title);
    await page.optimizePrompt();
    assert.equal(page.data.prompt, "@图片1 女孩海边", bad);
    assert.equal(page.data.optimizing, false);
    assert.ok(shown.some((s) => /素材引用/.test(s)), bad);
  }
});

test("剧本丢失或新增商品图编号时保留原文", async () => {
  for (const result of ["展示面霜", "展示@图片1和@图片2"]) {
    const { page } = setup(result);
    page.setData({ feature: "ad", prompt: "面霜", assets: [{ id: "cream", isImage: true }] });
    await page.aiScript();
    assert.equal(page.data.prompt, "面霜");
    assert.equal(page.data.scriptBusy, false);
  }
});

test("a paid answer is never dropped unseen: a prompt changed meanwhile asks first", async () => {
  for (const [replace, want] of [[true, "镜头1：@图片1 优化后"], [false, "@图片1 女孩海边，夏天"]]) {
    let page;
    const r = setup(() => (page.setData({ prompt: "@图片1 女孩海边，夏天" }), "镜头1：@图片1 优化后"));
    page = r.page;
    const asked = [];
    r.h.wx.showModal = (o) => (asked.push(o.title), o.success({ confirm: replace, cancel: !replace }));
    await page.optimizePrompt();
    assert.deepEqual([asked, page.data.prompt], [["优化结果已返回"], want]);
    if (replace) assert.equal(page.data.promptBefore, "@图片1 女孩海边，夏天", "撤销 brings back what was there");
  }
});

test("a cut answer or a prompt too long for the chat model is not used", async () => {
  const cut = setup("镜头1：@图片1 女孩\n\n（回复达到长度上限，后面的内容被截断了，可以说“继续”接着写）");
  const shown = [];
  cut.h.wx.showToast = (o) => shown.push(o.title);
  cut.h.wx.showModal = (o) => (shown.push(o.content), o.success && o.success({ confirm: true }));
  await cut.page.optimizePrompt();
  assert.equal(cut.page.data.prompt, "@图片1 女孩海边");
  assert.ok(shown.some((t) => /截断/.test(t)));
  const long = setup("x");
  long.h.service("../utils/config-cache").loadConfig = async () => ({ models: [{ id: "chat-1", kind: "chat", settings: { maxPromptChars: 500 } }] });
  long.page.setData({ prompt: "@图片1 " + "海".repeat(400) });
  await long.page.optimizePrompt();
  assert.equal(long.sent.length, 0, "nothing charged");
});

test("生成 and AI写剧本 wait for 优化提示词, and it for AI写剧本", async () => {
  const { h, page, sent } = setup("x");
  const toasts = [];
  h.wx.showToast = (o) => toasts.push(o.title);
  page.setData({ optimizing: true });
  await page.generate();
  assert.deepEqual(toasts, ["正在优化提示词，稍等一下"]);
  page.setData({ feature: "ad", featureScript: true });
  await page.aiScript();
  page.setData({ optimizing: false, scriptBusy: true });
  await page.optimizePrompt();
  assert.equal(sent.length, 0);
});

test("quotes: a pair around it all goes, a picture's 「」 stays", () => {
  const { unwrap, refsOf } = harness().service("../pages/create/optimize");
  assert.equal(unwrap("「夏日」主题，写「特惠」"), "「夏日」主题，写「特惠」");
  assert.equal(unwrap("“@图片1 女孩”"), "@图片1 女孩");
  assert.equal(unwrap("「@图片1 海报，写「特惠」」"), "@图片1 海报，写「特惠」");
  assert.equal(refsOf("@视频1 换成 ＠图片2，再看 @音频 3 和 @视频1").join(), "@图片2,@视频1");
});

test("优化提示词 sits on the count's line, only where a chat model is on", () => {
  const wxml = fs.readFileSync("pages/create/index.wxml", "utf8");
  // Not in 一键复刻: its brief keeps the original's time ranges.
  assert.match(wxml, /<view wx:if="\{\{promptOptimize&&feature!=='remake'&&!featureFixed\}\}" class="optimize-row">/);
  assert.match(wxml, /bindtap="undoOptimize"/);
});

test("优化只把实际引用且可读取的素材交给所选模型，保留原编号", async () => {
  for (const [key, types, ids] of [
    ["deepseek:chat", ["image"], ["cat", "clip"]],
    ["ark:chat", [], ["clip"]],
    ["relay:chat", ["image", "video"], ["cat"]],
    ["relay:text", [], []],
  ]) {
    const { h, page, sent } = setup("用@图片2为主角，参考@视频1，保留@音频1");
    h.service("../utils/config-cache").loadConfig = async () => ({
      models: [{ id: "chat-1", kind: "chat", key, referenceTypes: types }],
    });
    page.setData({ prompt: "@视频1 @图片2 @音频1", assets: [
      { id: "other", isImage: true }, { id: "cat", isImage: true },
      { id: "clip", isVideo: true }, { id: "sound", isAudio: true },
    ] });
    await page.optimizePrompt();
    const input = sent[0][0];
    assert.deepEqual([...input.assets], ids);
    assert.equal(input.prompt.includes("实附图片依次为@图片2"), ids.includes("cat"));
    assert.equal(input.prompt.includes("视频分析依次对应@视频1"), ids.includes("clip"));
  }
});

test("AI写剧本不截断结果，不覆盖后改的文字", async () => {
  for (const change of [false, true]) {
    const { page, sent } = setup(() => {
      if (change) page.setData({ prompt: "我刚刚修改了" });
      return change ? "旧剧本" : "字".repeat(2100);
    });
    page.setData({ feature: "shop" });
    await page.aiScript();
    assert.equal(sent[0][0].purpose, "script-shop");
    assert.equal(page.data.prompt, change ? "我刚刚修改了" : "@图片1 女孩海边");
    assert.equal(page.data.scriptBusy, false);
  }
});

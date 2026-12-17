const test = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

const settings = {
  enabled: true, autoFilm: true, storyboard: true, distinctBatch: true, maxVariants: 5,
  model: { id: "ai-mix", durations: [15, 30], resolutions: ["720p"], ratios: ["9:16"] },
  voiceModels: [{ id: "tts", voices: ["清亮"], name: "配音" }],
};
const version = { name: "亮点先行", voice: "清亮", board: { scenes: [{ asset: 1, start: 0, seconds: 3, text: "门口" }] } };

// A scene mode's brief reaches the director, and fewer versions than asked
// come with the server's reason (an older server sends none: no toast).
test("scene modes brief the director; fewer versions say why", async () => {
  for (const notice of ["只生成1版：其余开场相同", undefined]) {
    const h = harness(), page = h.page("mix"), toasts = [], sent = [];
    await h.api.signIn();
    const assets = [{ id: "a", isImage: false, data: { type: "video/mp4", name: "门口", duration: 20, url: "/v" } }];
    h.api.request = async (path, _m, data) => {
      if (path === "/mix/config") return { ...settings };
      if (path.startsWith("/assets/")) return assets[0];
      sent.push(data);
      return { versions: [version], ...(notice ? { notice } : {}) };
    };
    h.wx.showToast = o => toasts.push(o.title);
    await page.load();
    const mode = page.data.presets.indexOf("服装穿搭");
    assert.ok(mode > 0);
    page.setData({ assets, choosing: true, planCount: 3, preset: mode });
    await page.previewPlans();
    assert.match(sent[0].input.prompt, /区分不同款式/);
    assert.equal(page.data.plans.length, 1);
    assert.deepEqual(toasts.filter(t => t.startsWith("只生成")), notice ? [notice] : []);
  }
});

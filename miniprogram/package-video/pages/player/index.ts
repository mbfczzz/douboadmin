type Work = { id: string; title: string; kind: string; result: string };
type Handed = { src?: string; title?: string };
const FRESH = 10 * 60 * 1000;
// TEMPORARY, 开发版/体验版 only: the plugin's progress bar does not drag; these
// layouts find out whether our box causes it. Removed once that is known.
const LAYOUTS = ["上移", "上移·无transform", "铺满"];
function trialBuild() {
  try { return wx.getAccountInfoSync().miniProgram.envVersion !== "release"; } catch { return false; }
}
function base(raw: string) {
  try { raw = decodeURIComponent(raw); } catch { return ""; }
  return ["https://mbygkj.com", "http://106.15.92.153:8088"].includes(raw) ? raw : "";
}

// Every video of the mini-program plays here, on the approved plugin: a
// featured work by id (fetched, refreshed after 10 minutes), any other one
// handed over by the page that opened this one (utils/play-video.ts).
Page({
  data: { work: null as Work | null, loading: true, loadError: "", canRetry: false, trial: false, layout: 0, layoutName: LAYOUTS[0] },
  id: "",
  api: "",
  loadedAt: 0,
  revision: 0,
  waitTimer: 0,
  onLoad(query: Record<string, string>) {
    this.id = query.id || ""; this.api = base(query.api || "");
    if (trialBuild()) this.setData({ trial: true });
    // Only a featured work can be fetched again; a handed-over video cannot.
    if (this.id) { this.setData({ canRetry: true }); return; }
    this.getOpenerEventChannel?.()?.on?.("video", (v: Handed) => this.show(v));
    // Nothing handed over (say, opened from a link): say so instead of waiting.
    this.waitTimer = setTimeout(() => { if (!this.data.work) this.setData({ loading: false, loadError: "视频地址无效，请返回重试" }); }, 3000) as unknown as number;
  },
  onShow() {
    if (!this.id) { if (this.data.work) this.play(); return; }
    if (!this.data.work || Date.now() - this.loadedAt > FRESH) void this.load(); else this.play();
  },
  onHide() { (this.selectComponent("#short-player") as unknown as { pause?: () => void })?.pause?.(); },
  onUnload() { this.revision++; clearTimeout(this.waitTimer); (this.selectComponent("#short-player") as unknown as { stop?: () => void })?.stop?.(); },
  retry() { if (this.id) void this.load(); },
  switchLayout() { const layout = (this.data.layout + 1) % LAYOUTS.length; this.setData({ layout, layoutName: LAYOUTS[layout] }); },
  play() { (this.selectComponent("#short-player") as unknown as { play?: () => void })?.play?.(); },
  show(v: Handed) {
    clearTimeout(this.waitTimer);
    if (!v || typeof v.src !== "string" || !/^https?:\/\//.test(v.src)) { this.setData({ loading: false, loadError: "视频地址无效，请返回重试" }); return; }
    const title = typeof v.title === "string" && v.title ? v.title : "视频";
    wx.setNavigationBarTitle({ title });
    this.setData({ work: { id: "", title, kind: "video", result: v.src }, loading: false, loadError: "" }, () => this.play());
  },
  async load() {
    const revision = ++this.revision;
    this.setData({ loading: true, loadError: "" });
    try {
      if (!this.api || !/^[a-zA-Z0-9_-]{1,64}$/.test(this.id)) throw new Error("视频地址无效");
      const work = await new Promise<Work>((resolve, reject) => wx.request({
        url: this.api + "/api/featured-works/" + encodeURIComponent(this.id), timeout: 20000,
        success: (r) => r.statusCode === 200 ? resolve(r.data as Work) : reject(new Error((r.data as { error?: string })?.error || "视频作品不可用")),
        fail: () => reject(new Error("连接失败，请稍后重试")),
      }));
      if (work.kind !== "video") throw new Error("视频作品不可用");
      if (!/^https:\/\//.test(work.result)) work.result = this.api + work.result;
      if (revision !== this.revision) return;
      this.loadedAt = Date.now();
      wx.setNavigationBarTitle({ title: work.title || "优秀视频作品" });
      this.setData({ work }, () => this.play());
    } catch (e) {
      if (revision === this.revision) this.setData({ loadError: (e as Error).message });
    } finally {
      if (revision === this.revision) this.setData({ loading: false });
    }
  },
});

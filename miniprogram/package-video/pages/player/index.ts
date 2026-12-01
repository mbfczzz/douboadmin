type Work = { id: string; title: string; kind: string; result: string };
const FRESH = 10 * 60 * 1000;
function base(raw: string) {
  try { raw = decodeURIComponent(raw); } catch { return ""; }
  return ["https://mbygkj.com", "http://106.15.92.153:8088"].includes(raw) ? raw : "";
}

Page({
  data: { work: null as Work | null, loading: true, loadError: "" },
  id: "",
  api: "",
  loadedAt: 0,
  revision: 0,
  onLoad(query: Record<string, string>) { this.id = query.id || ""; this.api = base(query.api || ""); },
  onShow() { if (!this.data.work || Date.now() - this.loadedAt > FRESH) void this.load(); else this.play(); },
  onHide() { (this.selectComponent("#short-player") as unknown as { pause?: () => void })?.pause?.(); },
  onUnload() { this.revision++; (this.selectComponent("#short-player") as unknown as { stop?: () => void })?.stop?.(); },
  play() { (this.selectComponent("#short-player") as unknown as { play?: () => void })?.play?.(); },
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

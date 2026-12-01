type Work = { title: string; result: string };
const read = (value = "") => { try { return decodeURIComponent(value); } catch { return ""; } };

Page({
  data: { work: null as Work | null, loading: true, loadError: "" },
  onLoad(query: Record<string, string>) {
    const result = read(query.src), title = read(query.title) || "优秀视频作品";
    if (!/^https:\/\//.test(result)) return this.setData({ loading: false, loadError: "视频地址无效" });
    wx.setNavigationBarTitle({ title });
    this.setData({ work: { title, result }, loading: false }, () => this.play());
  },
  onShow() { if (this.data.work) this.play(); },
  onHide() { (this.selectComponent("#short-player") as unknown as { pause?: () => void })?.pause?.(); },
  onUnload() { (this.selectComponent("#short-player") as unknown as { stop?: () => void })?.stop?.(); },
  play() { (this.selectComponent("#short-player") as unknown as { play?: () => void })?.play?.(); },
});

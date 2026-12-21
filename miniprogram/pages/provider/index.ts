import { saveQR } from "./save-qr";
import { pullRefresh } from "../../utils/refresh";
import { AuthCancelledError, SessionExpiredError, request, saveFailed } from "../../utils/api";

import type { Code, Child, Center } from "../../services/provider-types";
import { prettyCode } from "../../services/access";
export type { Code, Child, Center } from "../../services/provider-types";

type Member = { id: string; name: string; phone: string; date: string; status: string };
const roles: Record<string, string> = {
  branch: "分公司",
  s1: "一级服务商",
  s2: "二级服务商",
};
const tabs = [
  ["s1", "一级服务商邀请码", "新用户扫码登记为你的一级服务商", "一级服务商"],
  ["s2", "二级服务商邀请码", "新用户扫码登记为你的二级服务商", "二级服务商"],
  [
    "member",
    "合伙人开通码",
    "用户扫码登记为合伙人，直接归属当前服务商",
    "合伙人",
  ],
] as const;

// A provider's own page (服务商中心): its codes, the providers right below it
// and its admin login. With ?mode=promo it is a member's 推广码 instead.
// The server only ever returns this account and what is below it.
Page({
  data: {
    promo: false,
    center: null as Center | null,
    roleName: "",
    tabs: [] as { key: string; label: string; short: string }[],
    tab: "",
    note: "",
    posterTitle: "推广邀请",
    shown: { code: "", raw: "", qr: "" },
    children: [] as (Child & { roleName: string; date: string })[],
    members: [] as Member[],
    memberPage: 0,
    memberLoading: false,
    memberError: "",
    childrenPage: 0,
    childrenTotal: 0,
    childrenLoading: false,
    childrenError: "",
    busy: false,
    loadError: "",
  },
  onLoad(options: Record<string, string>) {
    this.setData({ promo: options.mode === "promo" });
  },
  // Refresh provider scope after leaving the page.
  onShow() {
    if (!this.data.promo || !this.data.shown.code) void this.load();
  },
  onPullDownRefresh() {
    void pullRefresh(() => this.load());
  },
  revision: 0,
  async load() {
    const revision = ++this.revision;
    this.setData({ members: [], memberPage: 0, memberError: "", memberLoading: !this.data.promo });
    try {
      if (this.data.promo) {
        const c = await request<Code>("/promo");
        this.setData({
          note: "好友扫码登记为合伙人，推荐人记为你",
          shown: { code: prettyCode(c.code), raw: c.code, qr: c.qr },
          loadError: "",
        });
        return;
      }
      const center = await request<Center>("/provider?children=paged");
      if (revision !== this.revision) return;
      this.setData({
        memberLoading: false,
        center,
        roleName: center.roleName || roles[center.role] || "服务商",
        tabs: tabs
          .filter(([key]) => center.codes[key])
          .map(([key, label, , short]) => ({ key, label, short })),
        loadError: "",
      });
      this.show(this.data.tab);
      await Promise.all([
        center.role !== "s2" && this.loadChildren(true),
        center.status === "active" && center.members > 0 && this.moreMembers(),
      ]);
    } catch (e) {
      if (revision === this.revision)
        this.setData({ loadError: (e as Error).message, members: [], memberLoading: false });
    }
  },
  childRevision: 0,
  onHide() {
    this.childRevision++;
    this.revision++;
    this.setData({ childrenLoading: false, members: [], memberPage: 0, memberLoading: false });
  },
  onUnload() {
    this.onHide();
  },
  async loadChildren(reset = false) {
    if (this.data.childrenLoading && !reset) return;
    const revision = ++this.childRevision;
    const page = reset ? 1 : this.data.childrenPage + 1;
    if (reset)
      this.setData({ children: [], childrenPage: 0, childrenTotal: 0 });
    this.setData({ childrenLoading: true, childrenError: "" });
    try {
      const result = await request<{
        items: Child[];
        page: number;
        total: number;
      }>(`/provider/children?page=${page}`);
      if (revision !== this.childRevision) return;
      const incoming = result.items.map((c) => ({
        ...c,
        roleName: c.roleName || roles[c.role] || "",
        date: c.createdAt.slice(0, 10),
      }));
      const rows = reset ? incoming : [...this.data.children, ...incoming];
      this.setData({
        children: [...new Map(rows.map((row) => [row.id, row])).values()],
        childrenPage: result.page,
        childrenTotal: result.total,
      });
    } catch (e) {
      if (revision === this.childRevision)
        this.setData({ childrenError: (e as Error).message });
    } finally {
      if (revision === this.childRevision)
        this.setData({ childrenLoading: false });
    }
  },
  async moreMembers() {
    const { center, memberPage, memberLoading } = this.data;
    if (memberLoading || center?.status !== "active" || !center.members) return;
    const revision = this.revision;
    this.setData({ memberLoading: true, memberError: "" });
    try {
      const result = await request<{ items: Member[]; total: number; page: number }>(
        `/provider/members?page=${memberPage + 1}`,
      );
      if (revision !== this.revision) return;
      if (memberPage && (result.total !== center.members || !result.items.length)) {
        await this.load();
        return;
      }
      const rows = [...this.data.members, ...result.items];
      this.setData({
        members: [...new Map(rows.map(row => [row.id, row])).values()],
        memberPage: result.page,
        center: { ...center, members: result.total },
      });
    } catch (e) {
      if (revision !== this.revision) return;
      if (e instanceof AuthCancelledError || e instanceof SessionExpiredError || [401, 403].includes((e as { status?: number })?.status ?? 0))
        this.setData({ members: [], memberPage: 0 });
      this.setData({ memberError: (e as Error).message });
    } finally {
      if (revision === this.revision) this.setData({ memberLoading: false });
    }
  },
  moreChildren() {
    void this.loadChildren();
  },
  switchTab(e: WechatMiniprogram.TouchEvent) {
    this.show(e.currentTarget.dataset.tab);
  },
  show(tab: string) {
    const c = this.data.center;
    if (!c) return;
    const available = tabs.filter(([key]) => c.codes[key]);
    const found = available.find(([key]) => key === tab) || available[0];
    if (!found) return;
    const code = c.codes[found[0]];
    if (!code) return;
    this.setData({
      tab: found[0],
      posterTitle: found[1],
      note: found[2] + "，审核开通后生效",
      shown: { code: prettyCode(code.code), raw: code.code, qr: code.qr },
    });
  },
  copy(e: WechatMiniprogram.TouchEvent) {
    wx.setClipboardData({ data: e.currentTarget.dataset.text });
  },
  async save() {
    const { qr, raw } = this.data.shown;
    if (!qr || this.data.busy) return;
    this.setData({ busy: true });
    try {
      await saveQR(qr, raw, this, { code: raw, title: this.data.posterTitle, owner: this.data.center?.name });
      wx.showToast({ title: "已保存到相册", icon: "success" });
    } catch (e) {
      saveFailed(e);
    } finally {
      this.setData({ busy: false });
    }
  },
});

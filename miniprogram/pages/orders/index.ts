import { tierByAmount } from "../../services/points-art";
import { pullRefresh } from "../../utils/refresh";
import { orderExtras } from "./details";
import {
  request,
  error,
  enterPage,
  hasSession,
  sessionUserId,
  login,
  cancelled,
  date,
  openOrBack,
} from "../../utils/api";
import type { Row } from "../../services/types";
import type { Order } from "../../services/business";
import { money, points, orderStates } from "../../services/business";
import { payExisting } from "../../services/payment";
import { financePage } from "../../services/finance-page";
import type { FinancePage } from "../../services/finance-page";
import {
  activePendingPayments,
  pendingPayments,
  clearPayment,
  paymentMessage,
  watchPayments,
} from "../../services/payment-status";
import { confirmAdditionalPurchase } from "../../services/wallet-checkout";
import { inApp } from "../../services/platform";
Page({
  wallet() {
    openOrBack(this, "/pages/wallet/index");
  },
  toggle(e: WechatMiniprogram.TouchEvent) {
    const id = e.currentTarget.dataset.id;
    this.setData({ open: this.data.open === id ? "" : id });
  },
  copyText(e: WechatMiniprogram.TouchEvent) {
    wx.setClipboardData({ data: String(e.currentTarget.dataset.text || ""), fail: error });
  },
  copyId(e: WechatMiniprogram.TouchEvent) {
    const id = e.currentTarget.dataset.id;
    if (this.data.rows.some((row: Row<Order>) => row.id === id)) wx.setClipboardData({ data: id, fail: error });
  },
  data: {
    app: inApp(), // the Android app: no payment here
    rows: [] as Array<
      Row<Order> & {
        amount: string;
        points: string;
        state: string;
        tone: string;
        time: string;
        canPay: boolean;
        awaiting: boolean;
        photo: string;
      } & ReturnType<typeof orderExtras>
    >,
    open: "", // the order whose details are showing
    loading: true,
    needsLogin: false,
    loadError: "",
    busy: "",
    page: 1,
    pages: 1,
    total: 0,
  },
  revision: 0,
  loadedPage: 1,
  destroyed: false,
  visible: false,
  watching: "",
  stopWatching: undefined as (() => void) | undefined,
  onLoad() {
  },
  onShow() {
    this.visible = true;
    enterPage(this);
    void this.load();
  },
  onHide() {
    this.visible = false;
    this.revision++;
    this.stopWatching?.();
    this.watching = "";
  },
  onUnload() {
    this.onHide();
    this.destroyed = true;
    this.revision++;
  },
  async signIn() {
    try {
      await login();
      await this.load();
    } catch (e) {
      error(e);
    }
  },
  onPullDownRefresh() {
    void pullRefresh(() => this.load());
  },
  async load() {
    if (this.destroyed) return;
    const revision = ++this.revision;
    const owner = this.data.rows[0]?.data?.userId;
    if (owner && owner !== sessionUserId()) {
      this.stopWatching?.();
      this.watching = "";
      this.loadedPage = 1;
      this.setData({ rows: [], page: 1, pages: 1, total: 0 });
    }
    if (!hasSession()) {
      this.setData({
        needsLogin: true,
        rows: [],
        loading: false,
        page: 1,
        pages: 1,
        total: 0,
      });
      return;
    }
    try {
      this.setData({ loading: true });
      const result = financePage(
        await request<FinancePage<Order> | Row<Order>[]>(
          `/orders?page=${this.data.page}&size=20`,
        ),
        this.data.page,
      );
      const rows = result.items;
      if (revision !== this.revision) return;
      this.loadedPage = result.page;
      const owner = rows[0]?.data.userId || "";
      const pendingIds = new Set(pendingPayments(owner));
      const activePendingIds = new Set(activePendingPayments(owner));
      for (const row of rows) {
        if (row.data.status !== "created" && pendingIds.has(row.id)) {
          clearPayment(row.id);
          pendingIds.delete(row.id);
          activePendingIds.delete(row.id);
        }
      }
      this.setData({
        rows: rows.map((r) => {
          const awaiting = activePendingIds.has(r.id),
            expired = Date.parse(r.data.expiresAt) <= Date.now();
          return {
            ...r,
            amount: money(r.data.amountFen),
            photo: tierByAmount(r.data.amountFen),
            points: points(r.data.pointsUnits),
            awaiting,
            tone: r.data.status === "paid" ? "succeeded" : r.data.status === "refunding" || awaiting ? "running" : r.data.status === "created" && !expired ? "warning" : "",
            state:
              r.data.status === "created"
                ? awaiting
                  ? "确认到账中"
                  : expired
                    ? "已过期"
                    : r.data.virtual?.issued
                      ? "需核对支付结果"
                      : "待支付"
                : orderStates[r.data.status] || r.data.status,
            canPay:
              // Each pays only its own: the app its APP 支付 orders, the mini-program the rest.
              inApp() === (r.data.channel === "wechat_app") &&
              r.data.status === "created" &&
              !awaiting &&
              !expired &&
              !r.data.virtual?.issued,
            time: date(r.createdAt),
            ...orderExtras(r),
          };
        }),
        needsLogin: false,
        page: result.page,
        pages: Math.max(1, Math.ceil(result.total / result.size)),
        total: result.total,
        loadError: "",
      });
      const pending = rows
        .filter((r) => pendingIds.has(r.id))
        .map((r) => r.id)
        .sort();
      const watchKey = JSON.stringify(pending);
      if (!pending.length) {
        this.stopWatching?.();
        this.watching = "";
      }
      if (pending.length && this.visible && this.watching !== watchKey) {
        this.stopWatching?.();
        this.watching = watchKey;
        this.stopWatching = watchPayments(
          pending,
          () => {
            this.watching = "";
            void this.load();
          },
          () => {
            this.watching = "";
          },
        );
      }
    } catch (e) {
      if (revision === this.revision) {
        this.setData({ page: this.loadedPage });
        if (!hasSession())
          this.setData({ needsLogin: true, rows: [], loadError: "" });
        else this.setData({ loadError: (e as Error).message });
      }
    } finally {
      if (revision === this.revision) this.setData({ loading: false });
    }
  },
  async changePage(e: WechatMiniprogram.TouchEvent) {
    const page = this.data.page + Number(e.currentTarget.dataset.step);
    if (
      this.data.loading ||
      this.data.busy ||
      page < 1 ||
      page > this.data.pages
    )
      return;
    this.stopWatching?.();
    this.watching = "";
    this.setData({ page });
    await this.load();
    wx.pageScrollTo({ scrollTop: 0, duration: 0 });
  },
  async pay(e: WechatMiniprogram.TouchEvent) {
    if (this.data.busy) return;
    const id = e.currentTarget.dataset.id;
    this.setData({ busy: id });
    try {
      const row = await payExisting(id);
      if (this.destroyed) return;
      wx.showToast({
        title: paymentMessage(row.data.status),
        icon: "none",
      });
    } catch (e) {
      if (!this.destroyed && !cancelled(e)) error(e);
    } finally {
      // Reload either way: a failed or cancelled attempt has changed the order
      // (signed once), and a stale 继续支付 must not be tapped again.
      if (!this.destroyed) {
        this.setData({ busy: "" });
        await this.load().catch(() => undefined);
      }
    }
  },
  async repurchase(e: WechatMiniprogram.TouchEvent) {
    if (this.data.busy) return;
    const id = e.currentTarget.dataset.id;
    const row = this.data.rows.find(
      (item: { id: string; awaiting: boolean; data: Order }) => item.id === id,
    );
    if (!row?.awaiting || !row.data.virtual?.issued) return;
    this.setData({ busy: id });
    try {
      if (await confirmAdditionalPurchase(id, row.data.userId)) {
        this.stopWatching?.();
        this.watching = "";
        await this.load();
        this.wallet();
      }
    } finally {
      if (!this.destroyed) this.setData({ busy: "" });
    }
  },
  async refresh(e: WechatMiniprogram.TouchEvent) {
    if (this.data.busy) return;
    const id = e.currentTarget.dataset.id;
    this.setData({ busy: id });
    try {
      await request("/orders/" + id + "/refresh", "POST", {});
      await this.load();
    } catch (e) {
      if (!this.destroyed) error(e);
    } finally {
      if (!this.destroyed) this.setData({ busy: "" });
    }
  },
});

import { error, request } from "../../utils/api";
import { ask } from "../../services/dialog";
import type { Input } from "../../services/types";
import type { MixEditor as Page } from "../../services/page-contracts";
import type { mixState } from "./state";

type Vary = NonNullable<NonNullable<Input["mix"]>["vary"]>;

// What a 手动混剪 leaves to chance, so that the videos of one batch differ
// (server mixplan/vary.go). All off until chosen.
const kinds = [
  { field: "order", label: "随机顺序" },
  { field: "transitions", label: "随机转场" },
  { field: "filter", label: "随机滤镜" },
  { field: "zoom", label: "随机缩放" },
  { field: "flip", label: "随机翻转" },
];
export const varyState = {
  varyKinds: kinds,
  pieces: [] as { value: number; label: string }[], // 单段时长 offered; none: an older server
  piece: 0, // seconds, 0: as the style has it
  varied: { order: false, transitions: false, filter: false, zoom: false, flip: false } as Record<string, boolean>,
  captionPlaces: [
    { value: "bottom", label: "底部" },
    { value: "middle", label: "中间" },
    { value: "top", label: "顶部" },
  ],
  captionPlace: "bottom",
  copying: false,
};

export const pieceChoices = (pieces: number[] = []) =>
  pieces.length ? [{ value: 0, label: "自动" }, ...pieces.map((n) => ({ value: n, label: n + "秒" }))] : [];

// The choices as the job takes them: only those that are on, and none that
// the server does not offer or that another choice rules out.
export function varyInput(d: typeof mixState): { vary?: Vary } {
  if (d.auto || !d.pieces.length) return {};
  const vary: Record<string, number | boolean> = d.piece && !d.pool ? { piece: d.piece } : {};
  for (const { field } of kinds) if (d.varied[field] && !ruledOut(d, field)) vary[field] = true;
  return Object.keys(vary).length ? { vary: vary as Vary } : {};
}

// 电影色调 fades between its pieces already, but for those too short to (server mixplan/laid.go).
const fades = (d: typeof mixState) => d.style === "cinematic" && !((d.pool ? d.pool.piece : d.piece || 6) < 2);
// What is said in order stays in order.
const ruledOut = (d: typeof mixState, field: string) =>
  (field === "order" && (!!d.pool || d.transcribe || d.arrange)) || (field === "transitions" && fades(d));

export function savedVary(mix?: Input["mix"]) {
  const v = (mix?.vary || {}) as Record<string, number | boolean>;
  return {
    piece: Number(v.piece) || 0,
    varied: Object.fromEntries(kinds.map(({ field }) => [field, !!v[field]])),
    captionPlace: mix?.captionPlace || "bottom",
  };
}

export const varyHandlers = {
  vary(this: Page, e: WechatMiniprogram.TouchEvent) {
    const field = e.currentTarget.dataset.field as string, d = this.data;
    if (ruledOut(d, field))
      return error(new Error(field === "order" ? "画面要跟着说的话走，不能打乱顺序" : "电影色调自带淡入淡出，不用另加转场"));
    this.setData({ varied: { ...d.varied, [field]: !d.varied[field] } });
  },
  // 发布文案 (POST /mix/copy): a title, topics and a line for the goods, from
  // the script; read here and copied, nothing is posted.
  async postCopy(this: Page) {
    const d = this.data, script = (d.auto ? d.brief : d.script).trim();
    if (d.copying) return;
    if (!script) return error(new Error("先写下视频要说什么"));
    this.setData({ copying: true });
    try {
      const out = await request<{ title: string; topics: string[]; deal: string }>("/mix/copy", "POST", { script });
      if (this.destroyed || !this.visible) return;
      const topics = out.topics.map((t) => "#" + t).join(" ");
      const rows = [{ label: "标题", value: out.title }, { label: "话题", value: topics }, { label: "团购文案", value: out.deal }].filter((r) => r.value);
      if (await ask({ title: "发布文案", rows, notes: ["发布前请核对价格和活动信息"], confirmText: "全部复制", cancelText: "关闭" }))
        wx.setClipboardData({ data: rows.map((r) => r.value).join("\n") });
    } catch (e) {
      if (!this.destroyed) error(e);
    } finally {
      if (!this.destroyed) this.setData({ copying: false });
    }
  },
};

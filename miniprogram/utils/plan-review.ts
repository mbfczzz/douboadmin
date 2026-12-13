import { media } from "../services/media";
import type { Row, Asset } from "../services/types";

type Source = Row<Asset>;
type Mapping = Record<string, string>;
type Review = ReturnType<typeof reviewOf>;

// Describe references with their actual prompt clause, never a guessed
// role from a file name or thumbnail. One subject can have several uses.
function useOf(prompt: string, label: string) {
  const ref = new RegExp(`[@＠]\\s*${label.slice(0,2)}\\s*${label.slice(2)}(?!\\d)`);
  const lines = prompt.split(/[。；\n]/).filter((s) => ref.test(s));
  const line = lines.find((s) => /参考|主体|外观|使用|人物|商品|服装|镜头|运镜|配乐|首帧|尾帧|音色/.test(s)) || lines[0];
  if (!line) return "未在正文中指定用途";
  const i = line.search(ref);
  const start = Math.max(0, i - 26), end = i + label.length + 46;
  return (start ? "…" : "") + line.slice(start, end).trim() + (line.length > end ? "…" : "");
}

export function numbered(files: Source[]) {
  const count = { 图片: 0, 视频: 0, 音频: 0 };
  return files.map(({data}) => {
    const kind = data.type.split("/")[0];
    const type = kind === "image" ? "图片" : kind === "audio" ? "音频" : "视频";
    return type + ++count[type];
  });
}

export function reviewOf(prompt: string, files: Source[], original: Mapping) {
  const labels = numbered(files);
  const rows = files.map(({id, data}, i) => {
    const kind = data.type.split("/")[0];
    const label = labels[i], short = label.replace("图片", "图");
    const from = original[id];
    const title = from ? "项目 " + from + " → 精调 " + short : "精调 " + short;
    const thumb = data.thumbnailUrl || (kind === "image" ? data.url : "");
    return { id, title, kind, thumb: thumb ? media(thumb) : "", usage: useOf(prompt, label) };
  });
  return { prompt, rows };
}

type Page = {
  data: { review?: Review | null };
  setData(data: Record<string, unknown>): void;
  previewMaterial?(e: WechatMiniprogram.TouchEvent): void;
  previewReference?(e: WechatMiniprogram.TouchEvent): void;
};

export const reviewHandlers = {
  closeReview(this: Page) {
    this.setData({ review: null });
  },
  reviewFile(this: Page, e: WechatMiniprogram.TouchEvent) {
    const id = e.currentTarget.dataset.id;
    const file = this.data.review?.rows.find((r) => r.id === id);
    if (!file) return;
    if (file.kind === "audio" || !this.previewMaterial) this.setData({ review: null });
    if (this.previewMaterial) this.previewMaterial(e);
    else this.previewReference?.(e);
  },
  copyReview(this: Page) {
    const data = this.data.review?.prompt;
    if (data) wx.setClipboardData({ data });
  },
};

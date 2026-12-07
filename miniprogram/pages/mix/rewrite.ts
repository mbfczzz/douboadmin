import { request, error } from "../../utils/api";
import type { mixState } from "./state";

type Page = {
  data: typeof mixState;
  destroyed: boolean;
  setData(data: Record<string, unknown>): void;
};

// AI 改写文案 (POST /mix/rewrite): the text becomes spoken lines for the
// chosen length; what was written is kept for 撤销 until the next edit.
export async function rewriteScript(page: Page) {
  const d = page.data;
  if (d.rewriting) return;
  if (!d.script.trim()) return error(new Error("先写下想说的内容或关键词"));
  const before = d.script;
  page.setData({ rewriting: true });
  try {
    const out = await request<{ script: string }>("/mix/rewrite", "POST", { script: before, duration: d.duration });
    // An edit made meanwhile wins over the rewrite.
    if (!page.destroyed && page.data.script === before) page.setData({ script: out.script, scriptBefore: before });
  } catch (e) {
    if (!page.destroyed) error(e);
  } finally {
    if (!page.destroyed) page.setData({ rewriting: false });
  }
}

export function undoRewrite(page: Page) {
  if (page.data.scriptBefore) page.setData({ script: page.data.scriptBefore, scriptBefore: "" });
}

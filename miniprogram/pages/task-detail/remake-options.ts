import { allowDraftChange, currentRemake, remakeBusy } from "./remake-draft";
import type { remakeSpecs } from "./remake-plan";
import type { RemakePage as Page } from "./remake-page";

type Spec = ReturnType<typeof remakeSpecs>[number];
type Option = { id: string; label: string; iconName?: string; description?: string };
export const specState = {
  remakeSpecs: [] as Spec[],
  specMenu: { key: "", title: "", value: "", items: [] as Option[] },
};

function option(id: string, label: string): Option {
  if (id === "omni_ref") return { id, label, iconName: "movie-clapper", description: "参考原片动作和运镜，生成同款" };
  if (id === "video_edit") return { id, label, iconName: "edit-1", description: "保留原片时长，修改指定画面" };
  if (id === "recast") return { id, label, iconName: "swap", description: "照着原片换成图里的人或物，要带参考图，生成较慢" };
  return { id, label };
}

export const specHandlers = {
  openRemakeSpec(this: Page, e: WechatMiniprogram.TouchEvent) {
    const d = this.data;
    const spec = d.remakeSpecs.find(s => s.key === e.currentTarget.dataset.key);
    if (!spec || spec.values.length < 2 || remakeBusy(d)) return;
    const current = currentRemake(this, true);
    const model = d.remakeModel, draft = this.draftPlan?.key;
    // A refreshed list can put another control at the same position.
    const active = () => {
      const now = this.data;
      if (!current() || remakeBusy(now) ||
          spec.key !== "method" && (model !== now.remakeModel || draft !== this.draftPlan?.key)) return;
      return now.remakeSpecs.find(s => s.key === spec.key && s.value === spec.value);
    };
    this.activeSpec = active;
    const items = spec.values.map((v, i) => option(String(v), spec.labels[i]));
    this.setData({ specMenu: { key: spec.key, title: spec.label, value: String(spec.value), items } }, () => {
      if (this.activeSpec === active && active()) this.selectComponent("#remake-options")?.show();
    });
  },
  async changeRemakeSpec(this: Page, e: WechatMiniprogram.CustomEvent<{ id: string }>) {
    const active = this.activeSpec;
    this.activeSpec = undefined;
    const spec = active?.();
    const value = spec?.values.find(v => String(v) === e.detail.id);
    if (!spec || value === undefined || value === spec.value) return;
    const rewrites = spec.key === "duration" || spec.key === "method";
    if (rewrites && this.dirtyDraft && !(await allowDraftChange(this))) return;
    if (!active?.()?.values.some(v => v === value)) return;
    this.prefs = { ...this.prefs, [spec.key]: value };
    return this.refreshRemake(false, !rewrites);
  },
};

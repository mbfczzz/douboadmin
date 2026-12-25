import { error } from "../../utils/api";
import { assetKey, writeScript, chatChoices } from "../../services/ai-script";
import { savedModel, saveModel } from "../../utils/model-pick";
import { chatItems } from "../../services/chat-model";
import { refsOf } from "./optimize";
import { loadCases, openCase } from "./feature-cases";
import { ID_OPTIONS, idPrompt, loadIdCases, applyIdCase } from "./id-photo";
import type { Option } from "./id-photo";
import { REMAKE_SOURCE_KEY } from "../../services/hot-import";
import { defaultPromptChars } from "../../services/creation/models";
import { referenceSettings } from "../../services/creation/references";
import type { Model } from "../../services/types";
import { whenShown } from "../../utils/when-shown";
import { ask } from "../../services/dialog";
import { addReference } from "../../services/creation/references";
import { WHITE_MODEL_PROMPT } from "./white-model";
import type { VisibleEditor as Page, ReferenceEditor } from "./editor-types";

// Feature presets opened from the 创作 page (剧情带货, 探店视频, AI证件照) and
// from 一键复刻 (the original video arrives as a draft reference). They are
// this editor with a fixed kind, their own title and hints, plus "AI写剧本"
// (video) or option chips that write the prompt (证件照). Upload, models,
// pricing and generation stay the editor's own.
// upload: the big picture entry's label; cases: the keyword its 模板案例 match;
// least: references of its kind it needs (1 when `needs` is set);
// edit: it edits one video (编辑模式); prompt: written for the user, kept as it is.
type Feature = { title: string; kind: "video" | "image"; placeholder: string; tip: string; script?: string; ratio?: string; options?: Option[]; uses?: "image" | "video"; needs?: string; least?: number; upload?: string; cases?: string; edit?: boolean; prompt?: string };


export const FEATURES: Record<string, Feature> = {
  ad: { title: "剧情带货", kind: "video", uses: "image", upload: "上传商品图", cases: "带货", script: "剧情带货短视频", tip: "建议上传清晰完整的商品图", placeholder: "描述剧情或商品卖点，\n也可以写个想法，点「AI写剧本」。" },
  shop: { title: "探店视频", kind: "video", uses: "image", upload: "上传门店图", cases: "探店", script: "探店打卡短视频", tip: "按描述顺序上传门店、菜品图", placeholder: "介绍门店和想拍的画面，\n例如：拍一个女生在我的奶茶店打卡。" },
  idphoto: { title: "AI证件照", kind: "image", ratio: "3:4", uses: "image", upload: "上传照片", needs: "请先上传一张本人照片", options: ID_OPTIONS, tip: "上传一张正脸清晰的照片", placeholder: "选好背景和服装后自动生成描述，也可以修改。" },
  // From AI试衣 (pages/tryon): @图片1 the person, @图片2 the outfit, prompt written there.
  tryon: { title: "AI试衣", kind: "image", ratio: "3:4", uses: "image", least: 2, needs: "请放入人物照片和服装图各一张", tip: "@图片1 是人物，@图片2 是服装", placeholder: "描述试穿效果，例如保留原背景、换成全身照。" },
  whitemodel: { title: "视频转白模", kind: "video", uses: "video", edit: true, prompt: WHITE_MODEL_PROMPT, upload: "上传视频", tip: "上传一段有人物的视频，人物换成白色模型，动作和镜头不变", placeholder: "" },
  remake: { title: "一键复刻", kind: "video", uses: "video", needs: "请先带入要复刻的视频", tip: "已带入无水印原视频作为参考", placeholder: "描述想怎么复刻，例如换成自己的产品或人物。" },
};


// AI写剧本 and 优化提示词 use the same visible choice and catalog.
export function scriptOptions(models: Model[]) {
  const list = chatChoices(models);
  return { scriptModels: chatItems(list), scriptModel: savedModel("script", list)?.id || "", promptOptimize: !!list.length };
}

export function applyFeature(page: Page, key: string) {
  const f = FEATURES[key];
  if (!f) return;
  // Older drafts carry the original duration for the reference-length check.
  if (key === "remake") {
    const source = wx.getStorageSync(REMAKE_SOURCE_KEY);
    if (source) {
      wx.removeStorageSync(REMAKE_SOURCE_KEY);
      page.setData({ remakeSource: source });
    }
  }
  const choice = { bg: 0, dress: 0, size: 0 };
  const prompt = f.prompt || (f.options ? idPrompt(choice) : "");
  page.setData({
    feature: key, featureTitle: f.title, featureTip: f.tip, featurePlaceholder: f.placeholder,
    featureScript: !!f.script, featureOptions: f.options || [], featureChoice: choice, featureUpload: f.upload || "",
    kind: f.kind, maxPromptChars: defaultPromptChars(f.kind), ratio: f.ratio || (f.kind === "image" ? "1:1" : "9:16"),
    prompt, hasPrompt: !!prompt, manualEdit: !!f.edit, featureFixed: !!f.prompt,
  });
  if (key === "idphoto") loadIdCases(page); // finished examples (id-photo.ts)
  else void loadCases(page, key, f.cases || "");
}

// Presets work from references: start on a model that takes their kind.
export function featureModel<T extends Model>(list: T[], feature: string) {
  const f = FEATURES[feature];
  if (!f?.uses) return undefined;
  const takes = (m: T) => (f.uses === "video" ? referenceSettings(m).allowVideo : referenceSettings(m).allowImage);
  // AI试衣 sends two pictures: a model that takes both, else the first that takes pictures.
  return list.find((m) => takes(m) && referenceSettings(m).maxReferences >= (f.least || 1)) || list.find(takes);
}

// 添加参考: a preset that edits one video picks that video at once.
export function openAssets(page: ReferenceEditor) {
  if (FEATURES[page.data.feature]?.edit && !page.data.assets.some((a) => a.isVideo)) return void addReference(page, "video");
  page.setData({ assetsOpen: true });
}

// A preset that works from a photo (or the remade video) cannot start without it.
export function featureProblem(data: { feature: string; assets: { isImage?: boolean; isVideo?: boolean }[] }) {
  const f = FEATURES[data.feature];
  if (!f?.needs) return "";
  const count = data.assets.filter((a) => (f.uses === "video" ? a.isVideo : a.isImage)).length;
  return count >= (f.least || 1) ? "" : f.needs;
}

export const featureHandlers = {
  chooseScriptModel(this: Page, e: WechatMiniprogram.CustomEvent<{ id: string }>) {
    if (this.data.scriptBusy || this.data.optimizing || !this.data.scriptModels.some(m => m.id === e.detail.id)) return;
    saveModel("script", e.detail.id);
    this.setData({ scriptModel: e.detail.id });
  },
  openCase(this: Page, e: WechatMiniprogram.TouchEvent) {
    const id = e.currentTarget.dataset.id as string;
    if (applyIdCase(this, id)) return;
    return openCase(this, id);
  },
  clearPrompt(this: Page) {
    if (!this.data.busy && !this.data.scriptBusy && !this.data.featureFixed) this.setData({ prompt: "", hasPrompt: false, sessionId: "" });
  },
  chooseOption(this: Page, e: WechatMiniprogram.TouchEvent) {
    const { key, index } = e.currentTarget.dataset as { key: string; index: number };
    if (this.data.busy) return;
    const featureChoice = { ...this.data.featureChoice, [key]: Number(index) };
    const prompt = idPrompt(featureChoice);
    this.setData({ featureChoice, prompt, hasPrompt: true });
  },
  async aiScript(this: Page) {
    const f = FEATURES[this.data.feature];
    if (!f?.script || this.data.scriptBusy || this.data.busy || this.data.optimizing) return; // 优化提示词 first
    const { prompt: before, duration, feature } = this.data;
    const files = this.data.assets.slice();
    let images = 0, videos = 0;
    const labels = files.map((a) => a.isImage ? "@图片" + ++images : a.isVideo ? "@视频" + ++videos : "").filter(Boolean);
    const refs = labels.length ? `逐个引用 ${labels.join("、")} 并写清用途，保留原有音频引用。` : "";
    const idea = this.data.prompt.trim() || "（未填写，请根据参考图自由发挥）";
    const limit = Math.min(this.data.maxPromptChars, 20000);
    const instruction = `你是短视频编剧。为一条 ${this.data.duration || 5} 秒的${f.script}写一段可直接用于 AI 视频生成的画面描述：按时间顺序写清场景、人物动作、镜头运动和要展示的重点，按事件分配篇幅，最长 ${limit} 字。${refs}只输出画面描述本身，不要标题和解释。\n用户的想法：${idea}`;
    this.setData({ scriptBusy: true });
    try {
      // Paid: kept while the page is hidden (a preview, WeChat in the background).
      const script = await writeScript(instruction, () => !this.destroyed, this.data.scriptModel,
        { purpose: "script-" + feature, files });
      if (script && !this.destroyed) await whenShown(this); // a hidden page: its question appears on return
      if (script && !this.destroyed) {
        if (script.includes("回复达到长度上限") || Array.from(script).length > this.data.maxPromptChars) throw new Error("剧本过长，请精简后重试");
        const d = this.data;
        if (d.feature !== feature || assetKey(d.assets) !== assetKey(files)) throw new Error("素材或功能已更换，已保留当前内容");
        // Typed on or another length meanwhile: the user decides (nowhere else shows it).
        if ((d.prompt !== before || d.duration !== duration) &&
          !(await ask({ title: "剧本已写好", content: "写剧本期间内容或时长有改动，要用新剧本替换当前内容吗？", confirmText: "替换", cancelText: "保留当前" }))) return;
        if (this.destroyed) return;
        const expected = refsOf(labels.join(" ") + " " + before);
        if (refsOf(script).join() !== expected.join()) throw new Error("剧本素材引用有误，已保留原文");
        this.setData({ prompt: script, hasPrompt: true });
      }
    } catch (e) {
      await whenShown(this);
      if (!this.destroyed) error(e);
    } finally {
      if (!this.destroyed) this.setData({ scriptBusy: false });
    }
  },
};

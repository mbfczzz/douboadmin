import type { MixBoard, MixScene, Input } from "../../services/types";
import type { MixEditor as Page } from "../../services/page-contracts";
import { request, error, sessionUserId, cancelled, chooseReferenceFile, upload } from "../../utils/api";
import { ask } from "../../services/dialog";
import { playVideo } from "../../utils/play-video";
import { queuePlans } from "./plans";

export type Option = { board: MixBoard; voice: string; name: string; selected: boolean };
export type Sent = Option & { frames?: string[] }; // as the server gives a plan: each cut's own picture too
export const boardState = {
  plans: [] as Option[], plan: 0, planCount: 1, planTotal: 0, choosing: false, change: "",
  preset: 0, groupNames: ["自动", "开场", "展示", "细节", "反馈", "收尾"], roles: {} as Record<string, number>,
  presets: ["自由发挥", "探店宣传", "商品带货", "门店引流", "产品介绍", "真人口播", "旅行记录", "种草分享", "服装穿搭", "美食探店", "质感氛围", "快剪卡点"],
  planAssets: [] as string[], planNames: [] as string[], planVoices: [] as string[], picked: 0, planning: false,
  tweaks: ["节奏快一点", "开头更抓人", "多用细节画面", "换一版文案"],
  spans: [] as string[], planOwner: "", voiceOptions: [] as string[],
  // Each cut's own picture by "<asset id>:<start>" (the server's frames),
  // the plan as the preview plays it, and the cut it is on.
  frames: {} as Record<string, string>, shots: [] as { src: string; seconds: number; text: string }[], cutAt: 0,
};
const briefs = ["", "探店宣传，从招牌特色切入，交代环境、体验、到店理由。",
  "商品带货，前三秒展示效果，再给使用场景、细节和购买理由。",
  "门店引流，先给招牌服务，再展示过程和真实环境，结尾邀请到店。",
  "产品介绍，围绕核心用途、操作和细节展开。",
  "真人口播，优先保留原话，按语义衔接镜头。", "旅行记录，以标志性风景开场，串联路线与感受。",
  "种草分享，从真实使用场景和细节引起兴趣，不夸大效果。", "服装穿搭，区分不同款式，突出版型、领口、腰线和上身效果。",
  "美食探店，先给最诱人的特写，再交代制作过程和环境。", "质感氛围，用长镜和舒缓节奏突出光影、材质和情绪，弱化营销。",
  "快剪卡点，短镜头快切，跟随音乐节奏，开头直接给最强画面。"];

export const fileNames = (d: Page["data"]) => d.assets.map((a,i)=> (i+1)+" · "+(a.data.name || (a.isImage ? "图片" : "视频")));

export function present(plans: Option[], plan = 0) {
  let planTotal = 0;
  const spans = (plans[plan]?.board.scenes || []).map(s => {
    const at = planTotal;
    planTotal = Math.round((at + Number(s.seconds)) * 1000) / 1000;
    return at + "–" + planTotal + " 秒";
  });
  return { plans, plan, planTotal, spans, picked: plans.filter(p => p.selected).length };
}

// The plan's cuts as the preview plays them: each by its own frame, else
// its material's picture, for as long as the cut.
function coverOf(d: Page["data"], s: MixScene) {
  const a = d.assets[s.asset - 1];
  return !a ? "" : d.frames[a.id + ":" + s.start] || a.data.thumbnailUrl || (a.isImage ? a.data.url : "") || "";
}
export const planShots = (d: Page["data"], board?: MixBoard) =>
  (board?.scenes || []).map((s) => ({ src: coverOf(d, s), seconds: Number(s.seconds) || 0, text: s.text || "" }));
function view(page: Page, plans: Option[], plan = 0, frames = page.data.frames) {
  return { ...present(plans, plan), frames, shots: planShots({ ...page.data, frames }, plans[plan]?.board) };
}

function framesOf(page: Page, versions: Sent[], ids: string[]) {
  const frames = { ...page.data.frames };
  for (const v of versions) v.board.scenes.forEach((s, k) => {
    const id = ids[s.asset - 1], f = v.frames?.[k];
    if (id && f) frames[id + ":" + s.start] = f;
  });
  return frames;
}

// A fresh set of plans, all chosen, the first one shown.
export function showPlans(page: Page, versions: Sent[], assets: string[], notice?: string) {
  const plans = versions.map(({ frames: _sent, ...p }) => ({ ...p, selected: true }));
  page.setData({ ...view(page, plans, 0, framesOf(page, versions, assets)), cutAt: 0, planNames: fileNames(page.data),
    planAssets: assets, planOwner: sessionUserId() });
  if (notice) wx.showToast({ title: notice, icon: "none", duration: 3000 }); // fewer versions than asked: why
}

export function resumeBoard(input: Input) {
  const board = input.mix?.board;
  return {
    ...boardState,
    ...(board ? { ...present([{ board, voice: input.voice || "", name: "已保存", selected: true }]),
      planAssets: input.assets, planOwner: sessionUserId() } : {}),
  };
}

export function boardInputs(d: Page["data"], base: Input) {
  if (d.planOwner !== sessionUserId()) throw new Error("账号已切换，请重新选择素材");
  if (JSON.stringify(d.planAssets) !== JSON.stringify(base.assets)) throw new Error("素材已变化，请返回重新出方案");
  return d.plans.filter(p => p.selected).map(({ board, voice }) => {
    if (voice && d.autoVoice && !d.planVoices.includes(voice)) throw new Error("原音色已不可用，请重新选择");
    const narration = !!voice && !!base.mix?.narration;
    return { ...base, voice: narration ? voice : "", mix: {
      ...base.mix!, board, narration, ttsModel: narration ? base.mix!.ttsModel : "",
      captionStyle: d.captionStyle,
    } };
  });
}

export async function makeBoards(page: Page, base: Input) {
  const d = page.data, rev = page.revision, owner = sessionUserId();
  if (d.busy || d.planning || d.uploading || d.restoring || d.rewriting) return;
  if (!d.assets.length || d.musicIssue || d.restoreError) return error(new Error(d.musicIssue || d.restoreError || "先添加素材"));
  if (!d.config?.storyboard || !base.mix || !d.auto) return error(new Error("混剪方案暂不可用"));
  const previous = d.plans[d.plan]?.board;
  if (previous && JSON.stringify(d.planAssets) !== JSON.stringify(base.assets)) return error(new Error("素材已变化，请返回重新出方案"));
  const input = { ...base, prompt: [briefs[d.preset], d.brief, d.change].filter(Boolean).join("\n"), mix: { ...base.mix, board: previous } };
  if (Array.from(input.prompt).length > d.scriptLimit) return error(new Error("创作要求过长，请缩短后再试"));
  const revise = previous && !!d.change.trim();
  const count = revise ? 1 : d.planCount;
  const groups = d.assets.map(a => d.roles[a.id] || 0);
  if (d.config.planQueue && !revise) return queuePlans(page, { input, count, groups });
  page.setData({ planning: true });
  wx.pageScrollTo?.({ scrollTop: 0, duration: 200 }); // the preview shows it reading
  try {
    const { versions, notice } = await request<{ versions: Sent[]; notice?: string }>("/mix/boards", "POST", { input, count, groups });
    if (!page.visible || page.destroyed || rev !== page.revision || owner && owner !== sessionUserId()) return;
    if (!d.auto || JSON.stringify(d.assets.map(a => a.id)) !== JSON.stringify(base.assets)) return;
    if (!versions?.length) throw new Error("没有剪出可用的方案，请调整素材");
    if (revise) {
      const plans = d.plans.slice();
      plans[d.plan] = { ...plans[d.plan], board: versions[0].board };
      page.setData({ ...view(page, plans, d.plan, framesOf(page, versions, base.assets)), change: "", cutAt: 0 });
    } else {
      showPlans(page, versions, base.assets, notice);
    }
    wx.pageScrollTo?.({ scrollTop: 0, duration: 180 });
  } catch (e) {
    if (page.visible && !page.destroyed && rev === page.revision) error(e);
  } finally {
    if (!page.destroyed) page.setData({ planning: false });
  }
}

type Tap = WechatMiniprogram.TouchEvent;
type Change = WechatMiniprogram.CustomEvent<{value: string | number}>;
function update(page: Page, scenes: MixScene[]) {
  const { plans, plan } = page.data;
  const next = plans.slice(), p = next[plan];
  next[plan] = { ...p, board: { ...p.board, scenes } };
  page.setData(view(page, next, plan));
}

// 上移 / 下移 / 插入 / 移除 a cut (locked cuts and those after a locked one stay).
function act(page: Page, action: string, i: number) {
  const d = page.data, scenes = d.plans[d.plan].board.scenes.slice(), s = scenes[i];
  if (action === "lock") scenes[i] = {...s,locked:!s.locked};
  else if (s.locked) return;
  else if (action === "delete" || action === "add") {
    if (scenes.slice(i+1).some(s => s.locked)) return error(new Error("请先解锁后面的镜头"));
    if (action === "delete" && scenes.length>1) scenes.splice(i,1);
    if (action === "add" && scenes.length<24) scenes.splice(i+1,0,{asset:1,text:"",start:0,seconds:2});
  } else {
    const k = i+(action === "up" ? -1 : 1);
    if (!scenes[k] || scenes[k].locked) return;
    [scenes[i],scenes[k]]=[scenes[k],scenes[i]];
  }
  update(page,scenes);
}

export const boardHandlers = {
  async leaveBoard(this: Page) {
    if (this.data.busy || this.data.planning) return;
    if (await ask({title:"返回修改设置？",content:"当前方案会清除，素材和要求会保留。",confirmText:"返回"}))
      this.setData({ ...view(this, []), change: "", choosing: true });
  },
  group(this: Page, e: Change) {
    const id = e.currentTarget.dataset.id;
    this.setData({ roles: { ...this.data.roles, [id]: Number(e.detail.value) } });
  },
  planTab(this: Page, e: Tap) {
    if (!this.data.busy && !this.data.planning) this.setData({ ...view(this, this.data.plans, Number(e.currentTarget.dataset.i)), cutAt: 0 });
  },
  pickPlan(this: Page) {
    if (this.data.planning || this.data.busy) return;
    const { plans, plan } = this.data;
    const next = plans.map((p,i) => i === plan ? {...p,selected: !p.selected} : p);
    this.setData(view(this, next, plan));
  },
  sceneField(this: Page, e: Change) {
    const d = this.data, {i,field} = e.currentTarget.dataset;
    if (d.busy || d.planning) return;
    const scenes = d.plans[d.plan].board.scenes.slice(), s = scenes[i];
    if (s.locked) return;
    const value = e.detail.value;
    if (field === "asset") {
      const asset = Number(value) + 1;
      const file = d.assets[asset - 1];
      if (!file) return;
      const limit = file.isImage ? 5 : file.data.duration || d.duration;
      scenes[i] = { ...s, asset, start: 0, seconds: Math.min(s.seconds, Math.floor(limit*1000)/1000), score:5 };
    } else if (field === "text") { // the preview's words too, once its cuts are there (a restored plan waits for its materials)
      const text = String(value);
      this.setData({ [`plans[${d.plan}].board.scenes[${i}].text`]: text, ...(d.shots[i] ? { [`shots[${i}].text`]: text } : {}) });
      return;
    } else if (field === "start" || field === "seconds") {
      scenes[i] = { ...s, [field]: Number(value) || 0 };
    }
    update(this,scenes);
  },
  sceneAction(this: Page, e: Tap) {
    const d = this.data, { action, i } = e.currentTarget.dataset;
    if (d.busy || d.planning) return;
    const scenes = d.plans[d.plan].board.scenes.slice(), s = scenes[i];
    if (action === "play") {
      const file = d.assets[s.asset - 1];
      if (!file) return;
      if (file.isImage) wx.previewImage({ urls: [file.data.url] });
      else playVideo(this, file.data.url, file.data.name);
      return;
    }
    act(this, String(action), Number(i));
  },
  // The cut's other edits, in a sheet: the row keeps only its common ones.
  async sceneMenu(this: Page, e: Tap) {
    const d = this.data, i = Number(e.currentTarget.dataset.i), scenes = d.plans[d.plan]?.board.scenes || [];
    if (d.busy || d.planning || !scenes[i] || scenes[i].locked) return;
    const items = ([[i > 0, "上移", "up"], [i < scenes.length - 1, "下移", "down"],
      [scenes.length < 24, "在后面加一个镜头", "add"], [scenes.length > 1, "移除这个镜头", "delete"]] as [boolean, string, string][]).filter((x) => x[0]);
    try {
      const { tapIndex } = await wx.showActionSheet({ itemList: items.map((x) => x[1]) });
      if (!this.data.busy && !this.data.planning) act(this, items[tapIndex][2], i);
    } catch { /* closed */ }
  },
  cutPlayed(this: Page, e: WechatMiniprogram.CustomEvent<{ index: number }>) {
    if (this.data.cutAt !== e.detail.index) this.setData({ cutAt: e.detail.index });
  },
  // An expired frame link: the cut shows its material's picture instead.
  frameGone(this: Page, e: Tap) {
    const d = this.data, s = d.plans[d.plan]?.board.scenes[Number(e.currentTarget.dataset.i)];
    const a = s && d.assets[s.asset - 1], key = a ? a.id + ":" + s.start : "";
    if (!key || !d.frames[key]) return;
    const frames = { ...d.frames };
    delete frames[key];
    this.setData(view(this, d.plans, d.plan, frames));
  },
  planVoice(this: Page, e: Change) {
    const d=this.data;
    if (d.planning || d.busy) return;
    this.setData({[`plans[${d.plan}].voice`]: d.planVoices[Number(e.detail.value)-1] || ""});
  },
  tweak(this: Page, e: Tap) {
    const text = String(e.currentTarget.dataset.text);
    if (!this.data.planning && !this.data.busy) this.setData({ change: this.data.change === text ? "" : text });
  },
  revise(this: Page,e:Change) { this.setData({change:String(e.detail.value)}); },
  async brand(this:Page) {
    const d=this.data,owner=sessionUserId();
    if (d.busy || d.planning) return;
    this.setData({busy:true});
    try {
      let logo="";
      if (!d.plans[d.plan].board.logo) {
        const file=await chooseReferenceFile("image");
        logo=(await upload(file.path)).id;
      }
      if (!this.destroyed && owner===sessionUserId())
        this.setData({plans:d.plans.map(p=>({...p,board:{...p.board,logo}}))});
    } catch(e) { if(!cancelled(e)) error(e); }
    finally { if(!this.destroyed) this.setData({busy:false}); }
  },
};

import { request } from "../../services/request";
import { points } from "../../services/business";
import { pickTool, shapeTools, soundTools, submitTool, titleTools, toolPage, videoConfig, videoTools } from "../../services/video-tools";
import type { Tool } from "../../services/video-tools";
import type { MixConfig } from "../../services/mix-config";
import type { ChatMessage, Generation, Input } from "../../services/types";
import { error, openPage } from "../../utils/api";
import { sameWork, work as workOf } from "../../utils/post-plan";
import { rememberRows } from "../../utils/view-cache";
import { sayAbout } from "./send";

// What a finished video can still be given: the buttons on its card, the
// tools for one attached to the message, and the Agent's own 后期 plans.
type Tap = WechatMiniprogram.TouchEvent;
type Page = Parameters<typeof sayAbout>[0] & {
  data: { messages: ChatMessage[]; postPrice: { id: string; text: string; note?: string; units?: number; at?: number }; polishId?: string; working: string; generating: boolean; filmAvailable?: boolean; hasOlder?: boolean };
  visible?: boolean;
  captureFrame(e: Tap): Promise<void>;
};

const SEEN_MS = 400; // as a sheet's rows (components/choice-sheet)
// A version of a video whose own making is on a page of the conversation not loaded yet may have subtitles already.
const unsure = (page: Page, gen?: Generation) => !!gen?.unsure && !!page.data.hasOlder;
const genOf = (page: Page, e: Tap) => page.data.messages.find((m) => m.id === e.currentTarget.dataset.id)?.gen;
// As each job was asked: the server may keep it as the 后期 before it, done again.
const asked: Record<string, string> = {};

// project: the one the tap was made in, when something was waited for since.
async function run(page: Page, input: Input, units?: number, project = page.data.session?.id) {
  const session = page.data.session;
  if (!session || session.id !== project || page.data.generating) return;
  const job = { ...input, sessionId: session.id }, here = () => !page.destroyed && page.visible !== false && page.data.session?.id === session.id;
  if (page.history.some((j) => /queued|running/.test(j.status) && (sameWork(job, j.input) || asked[j.id] === workOf(job)))) throw new Error("这一步正在处理，完成后会出现在对话里");
  page.setData({ generating: true });
  try {
    const made = await submitTool(job, units, here);
    asked[made.id] = workOf(job);
    // Known as sent from here on, whether or not the list can be read again: a second tap makes no second one.
    if (!page.destroyed && page.data.session?.id === session.id && !page.history.some((j) => j.id === made.id)) page.history = [made, ...page.history];
    if (!here()) return;
    rememberRows([made]);
    await page.load(true);
    page.poll();
  } finally {
    if (!page.destroyed) page.setData({ generating: false });
  }
}

// One tap: what is on offer now, one of it chosen, then done.
async function work(page: Page, asset: string, choose: (config: MixConfig) => Promise<Tool | undefined>) {
  if (!asset || page.data.working || page.data.generating) return;
  // What the server can do may take a moment to come: the video is still of the project, and the page, it was tapped on.
  const project = page.data.session?.id, here = () => !page.destroyed && page.visible !== false && page.data.session?.id === project;
  page.setData({ working: asset });
  try {
    const tool = await videoConfig().then((config) => (here() ? choose(config) : undefined));
    if (!tool || !here()) return;
    if (tool.ask) return await sayAbout(page, tool.ask, tool.key === "join" ? "" : asset);
    if (tool.key === "still") return await page.captureFrame({ currentTarget: { dataset: { asset } } } as unknown as Tap);
    if (tool.page) openPage(page, { url: toolPage(tool.page, asset, project) });
    else if (tool.input) await run(page, tool.input, tool.units, project);
  } catch (e) {
    if (!page.destroyed) error(e); // a declined charge stays silent
  } finally {
    if (!page.destroyed) page.setData({ working: "" });
  }
}

// Asked of the Agent, which watches the whole video first.
const READ: Tool = { key: "read", title: "写旁白并配音", hint: "Agent 看完视频写好，再读出来", icon: "microphone", ask: "看完这条视频，写一段贴合画面的旁白，配音并加上字幕" };
const TRIM: Tool = { key: "trim", title: "剪短", hint: "Agent 看完整条，去掉拖沓停顿", icon: "cut", ask: "把这条视频剪短一点，去掉拖沓、停顿和重复的地方" };
const JOIN: Tool = { key: "join", title: "拼成完整一部", hint: "把这个项目的视频按顺序接起来", icon: "merge-cells", ask: "把这个项目里的视频按顺序拼成完整一部" };
const COVER: Tool = { key: "cover", title: "做封面", hint: "Agent 挑最好看的一帧，加标题", icon: "image", ask: "给这条视频做一张封面，挑最好看的画面，加上标题" };
const WORDS: Tool = { key: "words", title: "加花字", hint: "Agent 看完，把重点打在画面上", icon: "letters-t", ask: "看完这条视频，把重点用几处花字打在画面上" };
const STILL: Tool = { key: "still", title: "截帧", hint: "取一张画面，拿去拍下一条", icon: "camera" };

// 配声音, with the 旁白 after what is made at once.
function sounds(config: MixConfig, asset: string): Tool[] {
  const rows = soundTools(config, asset), { post } = config;
  if (!post?.dub && !post?.voices?.length) return rows;
  const at = rows.findIndex((t) => !t.input || t.key === "clean" || t.key === "mute");
  return [...rows.slice(0, at < 0 ? rows.length : at), READ, ...(at < 0 ? [] : rows.slice(at))];
}

const isLast = (g: Generation) => !!g.part && (g.parts || 0) > 1 && g.part >= g.parts!;

export const postHandlers = {
  // 接着拍: the Agent watches this one and plans what follows; after the last part, one whole film.
  goOn(this: Page, e: Tap) {
    const gen = genOf(this, e);
    if (!gen?.asset) return;
    if (isLast(gen)) return sayAbout(this, JOIN.ask!);
    return sayAbout(this, gen.part ? `接着第${gen.part}段往下拍` : "接着这条视频往下拍", gen.asset);
  },
  // 一键精修: the Agent watches it and plans all it needs to be shown, one 确认 for the whole.
  polish(this: Page, e: Tap) {
    const { asset } = genOf(this, e) || {};
    if (asset) return sayAbout(this, "看完这条视频，帮我精修成可以直接发布的成片", asset);
  },
  // 做成视频: the server attaches the picture of this card to the message.
  animate(this: Page, e: Tap) {
    const { picture } = genOf(this, e) || {};
    if (picture) return sayAbout(this, "把刚才这张图做成视频", picture);
  },
  // 加字幕 at once, or its page: where speech cannot be heard here, or to
  // change the ones just put on (改字幕).
  addSubtitles(this: Page, e: Tap) {
    const gen = genOf(this, e), asset = gen?.asset || "";
    // One that may have them already gets its page, not a second set over them.
    return work(this, asset, async (config) => titleTools(config, asset, gen).find((t) => t.key !== "erase" && !(unsure(this, gen) && t.key === "subtitles")));
  },
  addSound(this: Page, e: Tap) {
    const asset = genOf(this, e)?.asset || "";
    return work(this, asset, (config) => pickTool("给视频配声音", sounds(config, asset)));
  },
  // What it is mostly wanted for next comes first.
  moreTools(this: Page, e: Tap) {
    const gen = genOf(this, e), asset = gen?.asset || "";
    const several = this.data.messages.filter((m) => m.gen?.asset && !m.gen.steps).length > 1;
    const told = !!this.data.filmAvailable; // the server takes words said of one video
    return work(this, asset, (config) => pickTool("继续处理这条视频", [...(config.stills ? [STILL] : []), ...(config.post ? [TRIM] : []), ...(config.post && several ? [JOIN] : []),
      ...titleTools(config, asset, gen).filter((t) => t.key !== "subtitles"), ...(told && config.post?.clean ? [WORDS] : []), ...(told ? [COVER] : []), ...shapeTools(config, asset)]));
  },
  // 后期 of a video attached to the message, before anything is written.
  workOver(this: Page, asset: string) {
    const made = this.data.messages.find((m) => m.gen?.asset === asset)?.gen;
    return work(this, asset, (config) => pickTool("处理这条视频", videoTools(config, asset, made).filter((t) => !(unsure(this, made) && t.key === "subtitles"))
      .map((t) => (t.more ? { ...t, more: sounds(config, asset) } : t))));
  },
  // The Agent's 后期 plan, submitted as the server wrote it.
  async runPost(this: Page, e: Tap) {
    const id = String(e.currentTarget.dataset.id || ""), post = this.data.messages.find((m) => m.id === id)?.post;
    if (!post) return;
    // Its points count as seen once they have been on the button a moment: else they are asked before it is sent.
    const { postPrice } = this.data, seen = postPrice.id === id && Date.now() - (postPrice.at || 0) >= SEEN_MS;
    try {
      await run(this, post.input, seen ? postPrice.units : undefined);
    } catch (err) {
      if (!this.destroyed) error(err);
    }
  },
  // The newest one's points, on its button before the tap.
  async pricePost(this: Page) {
    // 一键精修 is on the newest video only, until something was done to it; a part of a drama is first put together.
    const video = this.data.messages.slice().reverse().find((m) => m.gen?.asset), polishId = video && !video.gen!.steps && !((video.gen!.parts || 0) > 1) ? video.id : "";
    if (this.data.polishId !== polishId) this.setData({ polishId });
    const session = this.data.session, newest = this.data.messages.slice().reverse().find((m) => m.post);
    const id = session && newest && !newest.post!.made ? newest.id : "";
    if (this.data.postPrice.id === id) return; // priced, or told why not: asked again when it is tapped, not on every look
    this.setData({ postPrice: { id, text: id ? "核价中…" : "" } });
    if (!id) return;
    const active = () => !this.destroyed && this.data.session?.id === session!.id && this.data.postPrice.id === id;
    try {
      const q = await request<{ units: number; billingEnabled: boolean }>("/jobs/quote", "POST", { ...newest!.post!.input, sessionId: session!.id });
      const units = q.billingEnabled ? q.units : 0;
      if (active()) this.setData({ postPrice: { id, units, text: units ? points(units) + " 积分" : "不扣积分", at: Date.now() } });
    } catch (e) {
      if (active()) this.setData({ postPrice: { id, text: "", note: (e as Error).message } });
    }
  },
};

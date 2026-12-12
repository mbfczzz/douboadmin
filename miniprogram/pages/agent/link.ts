import { request } from "../../utils/api";
import { uid } from "../../services/ids";
import { editorAsset } from "../../utils/editor-assets";
import { join } from "./materials";
import { MAX_ATTACHED, MAX_MATERIALS } from "./constants";
import type { HotVideo } from "../../services/hot-video-types";
import type { Job, Row, Asset } from "../../services/types";

// 一键复刻 as an Agent skill (link: true): a pasted Douyin share link is read
// into the project first — the same import 一键复刻 uses (no watermark, kept
// as the user's material) — then the message goes with that video attached,
// so the Agent watches it (视频理解) and writes an edit of it.

const LINK = /(?:https?:\/\/)?(?:[a-z]+\.)?(?:iesdouyin|douyin)\.com\/[^\s，。！]+/i;
// What a Douyin share text wraps around the link ("4.12 abc:/ 【标题】#话题 …
// 复制此链接，打开Dou音搜索，直接观看视频！"): not the user's words.
const SHARE = /复制此链接|打开Dou音|打开抖音|直接观看视频|在抖音，记录美好生活/;
const WAIT_MS = 2000, GIVE_UP_MS = 5 * 60 * 1000;
const sleep = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));

export const douyinLink = (text: string) => LINK.exec(text)?.[0] || "";
export const linkPattern = LINK.source;
// Keep account links in the message for the server's aboutAccount rule.
export const accountPattern = /\/user\/|账号|主页|博主|作者|粉丝/;
export const accountRequest = (pins: Record<string, boolean>, text: string) =>
  !!pins.douyin && accountPattern.test(text) && !!douyinLink(text);

// The user's own words around a link: a share text's boilerplate (all
// before the link, its closing line) dropped; none left: what the pinned
// skill does with a bare link (a remake, or 拆解反推's take-apart).
export function ownWords(text: string, bare = "复刻这个视频") {
  const link = douyinLink(text);
  let rest = text;
  if (link && SHARE.test(text)) {
    rest = text.slice(text.indexOf(link) + link.length).replace(/^[\s\S]*(?:直接观看视频[！!]?|记录美好生活[！!]?|打开Dou音搜索[，,]?|打开抖音[，,]?看看[^\s]*)/, "");
  } else if (link) rest = text.replace(link, "");
  return rest.replace(/^[\s，,。！!]+|[\s，,]+$/g, "") || bare;
}

type Page = Parameters<typeof join>[0] & { data: { prompt: string; pinnedSkills?: { id: string }[] } };

// The video of the link in the project and the message's attachments; the
// words to send, from the composer as it is now (typed on meanwhile), the
// link and a share text's boilerplate taken out. "" when the project was
// left meanwhile (nothing sent into another one).
export async function readLink(page: Page, text: string): Promise<string> {
  if (page.data.attached.length >= MAX_ATTACHED || page.data.materials.length >= MAX_MATERIALS) {
    throw new Error("请先移除一个素材，再导入视频");
  }
  const link = douyinLink(text), project = page.data.session?.id;
  const stale = () => page.destroyed || page.data.session?.id !== project || douyinLink(page.data.prompt) !== link;
  wx.showToast({ title: "正在读取抖音视频，约需几十秒", icon: "none", duration: 3000 });
  const video = await request<HotVideo>("/hot/link", "POST", { text: link });
  if (video.imagePost) throw new Error("这是图文作品，没有可读取的视频");
  if (stale()) return "";
  let job = await request<Job>("/hot/videos/" + video.id + "/import", "POST", {}, uid());
  const started = Date.now();
  while (job.status === "queued" || job.status === "running") {
    if (Date.now() - started > GIVE_UP_MS) throw new Error("视频还在读取，可稍后在任务队列里查看，读好后点「视频」从我的作品添加");
    await sleep(WAIT_MS);
    if (stale()) return "";
    job = await request<Job>("/jobs/" + job.id);
  }
  if (stale()) return "";
  if (job.status !== "succeeded" || !job.resultAssetId) throw new Error(job.error || "抖音视频读取失败，请检查链接后重试");
  const row = await request<Row<Asset>>("/assets/" + job.resultAssetId);
  if (stale()) return "";
  await join(page, [editorAsset({ ...row, data: { ...row.data, sourceVideoId: video.id } })], []);
  if (stale()) return "";
  const remake = (page.data.pinnedSkills || []).some((s) => s.id === "remake");
  return ownWords(page.data.prompt, remake ? undefined : "拆解这个视频，并反推提示词");
}

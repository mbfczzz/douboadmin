import { request } from "./request";
import { points } from "./business";
import { submitInput } from "./jobs";
import { chooseRow } from "./choice";
import type { Choice } from "./choice";
import type { MixConfig } from "./mix-config";
import type { Input, Job, PostEdit } from "./types";
import type { Reworked } from "../utils/reworked";

// What can be done to a finished video in one tap, for the Agent's cards and
// a task's page. A row is a whole 后期 job (server core/post.go) with its
// points on it, so tapping it is all it takes.
export type Tool = Choice & {
  input?: Input; // the job
  units?: number; // its points, once known
  menu?: Tool[]; // one more choice; they all cost the same
  more?: Tool[]; // or a sheet of its own, each row with its points
  page?: string; // or a page, to set it up oneself
  ask?: string; // or said to the Agent
};
type Edit = Partial<PostEdit> & { ratio?: string; music?: boolean };

const FRESH_MS = 60 * 1000;
let known: { at: number; config: Promise<MixConfig> } | undefined;
export function videoConfig() {
  if (!known || Date.now() - known.at > FRESH_MS) {
    const config = request<MixConfig>("/mix/config", "GET", undefined, undefined, false);
    known = { at: Date.now(), config };
    config.catch(() => (known = undefined));
  }
  return known.config;
}

export function postInput(config: MixConfig, asset: string, { ratio = "", music, ...edit }: Edit): Input {
  return {
    kind: "mix", model: config.model?.id || "", prompt: "", resolution: "", ratio, duration: 0, assets: [asset],
    mix: {
      style: "post", keepOriginalAudio: true, narration: false, captions: false, musicVolume: 0,
      ...(music ? { aiMusic: true } : {}), post: { clips: [{ asset: 0 }], ...edit },
    },
  };
}

const free = { units: 0, value: "不扣积分" }; // done on the server, no model
const watched = "按画面里的动作和环境配上声音";

// 配声音: the first row is the whole of it; what AI cannot make here now is
// left to the pages that take the user's own audio.
export function soundTools(config: MixConfig, asset: string): Tool[] {
  const { post = {}, soundSkills = [], translateLanguages = [] } = config;
  const job = (edit: Edit) => ({ input: postInput(config, asset, edit) });
  const made: Record<string, boolean | undefined> = { effects: post.dub, translate: post.translate, separate: post.separate };
  const own = soundSkills.map((s) => ({ ...s, action: s.id.slice(6) })).filter((s) => !made[s.action]).map((s): Tool => ({
    key: s.id, icon: s.icon, page: "/pages/mix/sound?action=" + s.action, title: s.name, hint: s.hint,
    ...(s.action === "music" && post.dub ? { title: "用自己的音乐", hint: "上传音频，自己定位置和音量", page: "/pages/mix/sound?action=music&own=1" } : {}),
  }));
  const rows: Tool[] = [];
  if (post.dub) rows.push(
    { key: "both", title: "一键配好声音", hint: "音效和背景音乐一次配齐", icon: "sound", ...job({ effects: watched, music: true }) },
    { key: "music", title: "只加背景音乐", hint: "按视频内容写一段配乐", icon: "music", ...job({ music: true }) },
    { key: "effects", title: "只配音效", hint: "跟着画面配脚步、风雨声", icon: "voice-wave", ...job({ effects: watched }) },
  );
  if (post.translate && translateLanguages.length) rows.push({
    key: "translate", title: "翻译成外语", hint: "画面不变，换种语言说", icon: "translate",
    menu: translateLanguages.map((name) => ({ key: name, title: name, icon: "translate", ...job({ translate: name }) })),
  });
  if (post.separate) rows.push({
    key: "separate", title: "分离人声", hint: "只留说话声或背景声", icon: "user-talk", menu: [
      { key: "vocal", title: "只留人声", hint: "去掉背景音乐和环境声", icon: "user-talk", ...job({ voice: "vocal" }) },
      { key: "backing", title: "去掉人声", hint: "只留背景音乐和环境声", icon: "sound", ...job({ voice: "backing" }) },
    ],
  });
  const mute: Tool[] = config.post ? [
    ...(post.clean ? [{ key: "clean", title: "降噪", hint: "压低底噪和电流声", icon: "sound-low", ...job({ clean: true }), ...free }] : []),
    { key: "mute", title: "去掉声音", hint: "只留画面，原来的声音全部去掉", icon: "sound-mute", ...job({ voice: "mute" }), ...free },
  ] : [];
  if (!rows.length) return [...own, ...mute];
  if (own.length < 2) return [...rows, ...mute, ...own];
  return [...rows, ...mute, { key: "own", title: "自己调整", hint: "上传音乐，或换音色重新配音", icon: "adjustment", menu: own }];
}

// 字幕: as it is said, in one tap; or line by line on its page. What was done
// before is put right from the original, never a second time over it.
export type Done = Partial<Pick<Reworked, "titled" | "redo">>;
export function titleTools(config: MixConfig, asset: string, { titled, redo = "" }: Done = {}): Tool[] {
  const { post = {}, subtitles, removeSubtitles } = config, rows: Tool[] = [];
  const job = (edit: Edit) => ({ input: postInput(config, asset, edit), ...free });
  const lines = /\/subtitles\?job/.test(redo) && redo, box = /remove-subtitles\?job/.test(redo) && redo;
  if (post.hear && !titled && !lines) rows.push({ key: "subtitles", title: "加字幕", hint: "听出说的话，自动配字幕", icon: "subtitle", ...job({ subtitles: {} }) });
  if (removeSubtitles && box) rows.push({ key: "erase", title: "重新去字幕", hint: "没去干净，就自己框住再修一次", icon: "brush", page: box });
  else if (post.erase) rows.push({ key: "erase", title: "去字幕", hint: "自动找出字幕，修补画面", icon: "brush", ...job({ erase: true }) });
  else if (removeSubtitles) rows.push({ key: "erase", title: "去字幕", hint: "框选字幕，预览修补效果", icon: "brush", page: "/pages/mix/remove-subtitles" });
  if (subtitles) rows.push({
    key: "lines", title: lines && titled ? "改字幕" : "自己调字幕", icon: "edit", page: lines || "/pages/mix/subtitles",
    hint: titled && !lines ? "画面里已有字幕，先去掉再加" : "逐句改字、改时间和样式",
  });
  return rows;
}

const FRAMES = [["9:16", "竖屏 9:16"], ["16:9", "横屏 16:9"], ["1:1", "方形 1:1"], ["3:4", "竖版 3:4"]];
const SPEEDS = [[0.75, "放慢到 0.75 倍"], [1.25, "加快到 1.25 倍"], [1.5, "加快到 1.5 倍"], [2, "加快到 2 倍"]] as const;
const MOVES: [string, string, string, Edit][] = [["flip", "左右镜像", "swap", { flip: true }], ["turn", "顺时针转 90 度", "rotate", { turn: 90 }], ["left", "逆时针转 90 度", "rotate", { turn: 270 }],
  ["reverse", "倒放", "rollback", { reverse: true }], ["fades", "片头淡入、片尾淡出", "brightness", { fades: "both" }]];
const LOOKS = [["bright", "调亮"], ["vivid", "更鲜艳"], ["warm", "偏暖"], ["cool", "偏冷"], ["film", "电影感"], ["mono", "黑白"]];
export function shapeTools(config: MixConfig, asset: string): Tool[] {
  const { post } = config;
  if (!post) return [];
  const job = (edit: Edit) => ({ input: postInput(config, asset, edit), ...free });
  return [
    ...(post.tight ? [{ key: "tight", title: "剪掉停顿", hint: "口播、对话里的空白自动剪掉", icon: "cut-1", ...job({ tight: true }) }] : []),
    // crop: the picture fills the new frame.
    { key: "ratio", title: "改横竖屏", hint: "铺满画面，裁掉多出的边", icon: "rotate", ...free,
      menu: FRAMES.map(([ratio, title]) => ({ key: ratio, title, icon: "rotate", ...job({ ratio, crop: true }) })) },
    { key: "speed", title: "变速", hint: "放慢或加快，声音一起变", icon: "time", ...free,
      menu: SPEEDS.map(([speed, title]) => ({ key: String(speed), title, icon: "time", ...job({ speed }) })) },
    { key: "look", title: "调色", hint: "调亮、鲜艳、偏暖、黑白", icon: "palette", ...free,
      menu: LOOKS.map(([look, title]) => ({ key: look, title, icon: "palette", ...job({ look: [look] }) })) },
    ...(post.tight || post.clean ? [{ key: "moves", title: "镜像、旋转、倒放", hint: "也能加片头片尾淡入淡出", icon: "swap", ...free,
      menu: MOVES.map(([key, title, icon, edit]) => ({ key, title, icon, ...job(edit) })) }] : []),
  ];
}

// Everything there is for one video, its sound a sheet of its own.
export function videoTools(config: MixConfig, asset: string, done?: Done): Tool[] {
  const sounds = soundTools(config, asset);
  return [...titleTools(config, asset, done), ...(sounds.length ? [{ key: "sound", title: "配声音", hint: "音效、配乐、翻译、分离", icon: "sound", more: sounds }] : []), ...shapeTools(config, asset)];
}

// session: the Agent project the video is in.
export function toolPage(page: string, asset = "", session = "") {
  const query = [asset && "asset=" + encodeURIComponent(asset), session && "session=" + encodeURIComponent(session)].filter(Boolean).join("&");
  return query ? page + (page.includes("?") ? "&" : "?") + query : page;
}

// Sent in the project its video is in; on its own when that was deleted since.
export async function inProject(sessionId: string | undefined, send: (project: { sessionId?: string }) => Promise<Job>) {
  try {
    return await send(sessionId ? { sessionId } : {});
  } catch (e) {
    if (sessionId && /创作项目/.test((e as Error).message)) return send({});
    throw e;
  }
}

// The points of a row, asked for together with the others'; why not, when it
// cannot be done to this video.
async function price(tool: Tool): Promise<Tool> {
  const input = tool.input || tool.menu?.[0].input;
  if (!input || tool.units !== undefined) return tool;
  try {
    const q = await request<{ units: number; billingEnabled: boolean }>("/jobs/quote", "POST", input);
    const units = q.billingEnabled ? q.units : 0;
    return { ...tool, units, value: units ? points(units) + " 积分" : free.value, menu: tool.menu?.map((m) => ({ ...m, units })) };
  } catch (e) {
    return { ...tool, off: true, value: "", hint: (e as Error).message };
  }
}

// The sheet opens at once, the points fill in. undefined: none chosen.
export async function pickTool(title: string, tools: Tool[]): Promise<Tool | undefined> {
  let rows = tools.map((t) => (t.units === undefined && (t.input || t.menu?.[0].input) ? { ...t, value: "核价中…" } : t));
  const later = Promise.all(tools.map(price)).then((priced) => (rows = priced));
  const row = await chooseRow(title, rows, later);
  const found = rows.find((t) => t.key === row?.key);
  // Its points count as shown only if the row had them when it was tapped: else they are asked before it is sent.
  const tool = found && row!.shown !== (found.value || "") ? { ...found, units: undefined, menu: found.menu?.map((m) => ({ ...m, units: undefined })) } : found;
  if (tool?.off) throw new Error(tool.hint);
  if (tool?.more) return pickTool(tool.title, tool.more);
  if (!tool?.menu) return tool;
  return pickTool(tool.units ? `${tool.title} · ${tool.value}` : tool.title, tool.menu);
}

// Its points were on the row: asked again only when they have gone up since
// (or were not known yet).
export function submitTool(input: Input, units?: number, active?: () => boolean): Promise<Job> {
  return submitInput(input, "post", units !== undefined, { rows: [], notes: [], chatCeiling: units, active });
}

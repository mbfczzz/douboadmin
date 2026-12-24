import { cancelled, chooseReferenceFile, enterPage, error, isNavigating, openTask, request, submitInput, upload } from "../../utils/api";
import { playVideo } from "../../utils/play-video";
import { inProject } from "../../services/video-tools";
import { rememberRows } from "../../utils/view-cache";
import type { Asset, Input, Job, Row } from "../../services/types";
import { chooseSource, pickWorks } from "../../utils/work-picker";
import type { MixConfig } from "./state";
import { tier } from "./subtitle-data";
import { whenShown } from "../../utils/when-shown";

// session: the Agent project the video is in, which what is made of it joins;
// own: one's own audio is to go in.
type Options = { job?: string; asset?: string; action?: string; session?: string; own?: string };
type Editor = {
  destroyed: boolean;
  visible: boolean;
  sourceOptions: Options;
  setData(patch: Record<string, unknown>): void;
};

export const mixConfig = () => request<MixConfig>("/mix/config", "GET", undefined, undefined, false);

export async function sourceFile(id: string) {
  const file = await request<Row<Asset>>("/assets/" + encodeURIComponent(id));
  if (file.id !== id) throw new Error("素材不匹配，请重新选择");
  return file;
}

export const sourceState = {
  source: null as Row<Asset> | null,
  config: null as MixConfig | null,
  loading: true, loadError: "", busy: false,
};

type Source = Editor & {
  data: typeof sourceState;
  revision: number;
  load(): Promise<void>;
};

export const sourceHandlers = {
  sourceOptions: {} as Options,
  visible: true,
  destroyed: false,
  revision: 0,
  onLoad(this: Source, options: Options) {
    this.sourceOptions = options;
    void this.load();
  },
  onShow(this: Source) {
    this.visible = true;
    enterPage(this);
  },
  play(this: Source) {
    if (this.data.source) playVideo(this, this.data.source.data.url, "原视频");
  },
};

type Tool = "sound" | "subtitles" | "removeSubtitles";
// Done with this tool on its page, or by the one tap that does the same.
const did = ({ mix }: Input, tool: Tool) => !!(mix?.[tool] || (tool === "subtitles" ? mix?.post?.subtitles : tool === "removeSubtitles" && mix?.post?.erase));

export async function loadSource(page: Source, tool: Tool,
  restore: (config: MixConfig, saved?: Input) => void, use: (file: Row<Asset>, saved?: Input) => void) {
  const run = ++page.revision;
  page.setData({ loading: true, loadError: "" });
  try {
    const { job, asset } = page.sourceOptions;
    const config = await mixConfig();
    if (run !== page.revision) return;
    if (tool !== "sound" && (!config.enabled || !config[tool] || !config.model))
      throw new Error(tool === "subtitles" ? "一键配字幕暂未开放" : "视频去字幕暂未开放");
    const saved = job ? (await request<Job>("/jobs/" + encodeURIComponent(job))).input : undefined;
    if (run !== page.revision) return;
    if (saved && !did(saved, tool)) throw new Error("请重新选择原视频");
    if (saved?.sessionId) page.sourceOptions = { ...page.sourceOptions, session: saved.sessionId };
    restore(config, saved);
    const id = saved?.assets[0] || asset;
    const file = id && await sourceFile(id);
    if (file && run === page.revision) {
      page.setData({ loading: false });
      try {
        use(file, saved);
      } catch (e) {
        error(e); // not a video for this tool: another can be chosen
      }
    }
  } catch (e) {
    if (run === page.revision) page.setData({ loadError: (e as Error).message || "读取失败" });
  } finally {
    if (run === page.revision) page.setData({ loading: false });
  }
}

// say: what to show meanwhile (a long video from the phone takes minutes).
export async function pickVideo(page: Editor & { data: { config: MixConfig | null } }, say: (label: string) => void) {
  say("正在添加…");
  const from = await chooseSource("视频");
  if (!from || page.destroyed) return;
  if (from === "works") return (await pickWorks(page, ["video"], 1))[0];
  const { path, duration = 0 } = await chooseReferenceFile("video");
  if (page.destroyed) return;
  // Too long, and not by what a phone may be wrong about: said before it is sent.
  const { config } = page.data;
  if (config && duration > 1) tier(config, { data: { type: "video/mp4", duration: duration - 1 } } as Row<Asset>);
  let shown = -1, sending = true;
  try {
    return await upload(path, false, undefined, (percent) => {
      if (sending && !page.destroyed && percent !== shown) say(`正在添加 ${(shown = percent)}%`);
    });
  } finally {
    sending = false; // a report that comes late does not bring the label back
  }
}

export async function submitEdit(page: Editor, channel: string, input: () => Input) {
  if (isNavigating(page)) return; // its job is made, and the page that shows it is on its way
  let leaving = false;
  try {
    const jobInput = input();
    page.setData({ busy: true });
    const job = await inProject(page.sourceOptions.session, (project) => submitInput({ ...jobInput, ...project }, channel));
    await whenShown(page); // made while the phone was locked or another page was on top: it opens when this one is back, and is not made twice
    if (page.destroyed) return;
    const pages = typeof getCurrentPages === "function" ? getCurrentPages() : [];
    if (!job.input.sessionId || pages[pages.length - 2]?.route !== "pages/agent/index") return openTask(job.id, page);
    rememberRows([job]);
    leaving = true; // the button stays as it is until this page is gone
    wx.navigateBack(); // it shows in the conversation, as what is done there does
  } catch (e) {
    if (!page.destroyed && !cancelled(e)) error(e);
  } finally {
    if (!page.destroyed && !leaving) page.setData({ busy: false });
  }
}

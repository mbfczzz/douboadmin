import { cancelled, chooseReferenceFile, enterPage, error, openTask, request, submitInput, upload } from "../../utils/api";
import { playVideo } from "../../utils/play-video";
import type { Asset, Input, Job, Row } from "../../services/types";
import { chooseSource, pickWorks } from "../../utils/work-picker";
import type { MixConfig } from "./state";

type Editor = {
  destroyed: boolean;
  visible: boolean;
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
  sourceOptions: { job?: string; asset?: string; action?: string };
  load(): Promise<void>;
};

export const sourceHandlers = {
  sourceOptions: {} as Source["sourceOptions"],
  visible: true,
  destroyed: false,
  revision: 0,
  onLoad(this: Source, options: Source["sourceOptions"]) {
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

export async function loadSource(page: Source, tool: "sound" | "subtitles" | "removeSubtitles",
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
    if (saved && !saved.mix?.[tool]) throw new Error("请重新选择原视频");
    restore(config, saved);
    const id = saved?.assets[0] || asset;
    const file = id && await sourceFile(id);
    if (file && run === page.revision) {
      page.setData({ loading: false });
      use(file, saved);
    }
  } catch (e) {
    if (run === page.revision) page.setData({ loadError: (e as Error).message || "读取失败" });
  } finally {
    if (run === page.revision) page.setData({ loading: false });
  }
}

export async function pickVideo(page: Editor) {
  const from = await chooseSource("视频");
  if (!from || page.destroyed) return;
  if (from === "works") return (await pickWorks(page, ["video"], 1))[0];
  const file = await chooseReferenceFile("video");
  if (!page.destroyed) return upload(file.path);
}

export async function submitEdit(page: Editor, channel: string, input: () => Input) {
  try {
    const jobInput = input();
    page.setData({ busy: true });
    const job = await submitInput(jobInput, channel);
    if (page.visible && !page.destroyed) openTask(job.id, page);
  } catch (e) {
    if (!page.destroyed && !cancelled(e)) error(e);
  } finally {
    if (!page.destroyed) page.setData({ busy: false });
  }
}

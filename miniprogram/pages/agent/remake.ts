import { cancelled, chooseReferenceFile, error, upload } from "../../utils/api";
import { editorAsset } from "../../utils/editor-assets";
import { rerunBreakdown } from "../../services/hot-breakdown";
import { MAX_ATTACHED, MAX_MATERIALS } from "./constants";
import { douyinLink, readLink } from "./link";
import { join } from "./materials";
import { initialSubjects, remakeText } from "./remake-draft";
import type { SubjectRow, Selection } from "./remake-draft";

export const remakeState = {
  remakeOpen: false, remakeLoading: false, remakeProblem: "",
  remakeSource: "", remakeActive: -1, remakeRows: [] as SubjectRow[],
  remakeSources: [] as { id: string; label: string }[],
  remakeSelection: null as Selection | null, remakeSummary: "",
};

type Page = Parameters<typeof join>[0] & {
  data: typeof remakeState & {
    prompt: string; linkSkill: boolean; pinnedOn: Record<string, boolean>;
    editing: string; skillsOpen: boolean; choosing: boolean; voiceBusy: boolean;
    current: { watches?: boolean; key?: string; name: string } | null;
  };
  remakeRun?: number;
  selectComponent?(id: string): { close?(): void } | null;
};
type Tap = WechatMiniprogram.TouchEvent;

function active(page: Page, source: string) {
  const { session, remakeSelection: saved } = page.data;
  return saved && saved.project === session?.id && saved.source === source ? saved : null;
}

async function analyze(page: Page, id: string) {
  const { attached, session } = page.data;
  const original = attached.find((m) => m.id === id && m.isVideo);
  if (!session || !original) return;
  const run = page.remakeRun = (page.remakeRun || 0) + 1;
  const alive = () => !page.destroyed && run === page.remakeRun && page.data.remakeOpen &&
    session.id === page.data.session?.id && page.data.attached.some((m) => m.id === id);
  page.setData({ remakeSource: id, remakeLoading: true, remakeProblem: "", remakeActive: -1, remakeRows: [] });
  try {
    // The existing endpoint reuses completed breakdowns and joins running ones.
    const source = original.data.sourceVideoId || "u" + id;
    const result = await rerunBreakdown(source, id, alive);
    if (!alive()) return;
    const files = page.data.attached;
    const { rows, active: index } = initialSubjects(result?.subjects || [], files);
    if (!rows.length) {
      page.setData({ remakeProblem: result ? "没有识别到明确主体，可以直接描述要换谁。" : "暂时无法识别主体，请重试或自行描述。" });
      return;
    }
    const saved = active(page, id);
    if (saved) for (const row of rows) {
      const old = saved.rows.find((s) => s.name === row.name && s.kind === row.kind);
      row.pick = files.find((m) => m.isImage && m.id === old?.pick)?.id || "";
    }
    page.setData({ remakeRows: rows, remakeActive: index });
  } catch (err) {
    if (alive()) page.setData({ remakeProblem: (err as Error).message || "识别失败，请重试" });
  } finally {
    if (alive()) page.setData({ remakeLoading: false });
  }
}

function show(page: Page) {
  const videos = page.data.attached.filter((m) => m.isVideo);
  if (!videos.length || page.data.remakeOpen || !page.data.pinnedOn.remake) return;
  page.selectComponent?.("#composer")?.close?.();
  const remakeSources = videos.map(({ id, label }) => ({ id, label }));
  page.setData({ remakeOpen: true, remakeSources, remakeSource: "", remakeRows: [], remakeProblem: "", remakeLoading: false, mentionOpen: false });
  const original = videos.length === 1 ? videos[0] : videos.find((v) => active(page, v.id));
  if (original) return analyze(page, original.id);
}

// Both the shortcut and Send import a pasted link only after a tap.
export async function importDraftLink(page: Page) {
  const { current: m, prompt } = page.data;
  if (m && !m.watches && !/^(deepseek|ark):/.test(m.key || "")) {
    error(new Error(`${m.name} 不能看视频，请换用 DeepSeek 或豆包后再复刻`));
    return false;
  }
  page.setData({ uploading: true });
  try {
    const rest = await readLink(page, prompt);
    if (page.destroyed || !rest) return false;
    page.setData({ prompt: rest });
    return true;
  } catch (err) {
    if (!page.destroyed) error(err);
    return false;
  } finally {
    if (!page.destroyed) page.setData({ uploading: false });
  }
}

// A pinned remake also shares videos with analysis, copy and remix skills.
// Don't interrupt their explicit requests with a replacement dialog.
function wantsSubjects(page: Page) {
  const { pinnedOn, prompt, editing, remakeSummary } = page.data;
  if (!pinnedOn.remake || editing) return false;
  if (remakeSummary) return true;
  if (/只检查|只诊断|只优化.{0,6}提示词|只分析|只要文案|只要提示词|只反推/.test(prompt)) return false;
  if (/复刻|同款|换人|换脸|替换|换成我的/.test(prompt)) return true;
  if (/拆解|反推|分析|为什么火|发布文案|写.{0,5}标题|检查提示词|优化提示词/.test(prompt)) return false;
  return !(pinnedOn.remix && /画面风格|改风格|改成.*风|延长|续写/.test(prompt));
}

// null pauses Send to let the user resolve a missing or changed mapping.
export function selectedRemake(page: Page) {
  const { attached } = page.data;
  if (!wantsSubjects(page) || !attached.some((m) => m.isVideo)) return "";
  const saved = page.data.remakeSelection;
  if (saved && active(page, saved.source)) {
    const text = remakeText(saved, attached);
    if (text !== null) return text;
  }
  void show(page);
  return null;
}

function assign(page: Page, pick: string) {
  const { remakeActive, remakeRows, attached } = page.data;
  if (!remakeRows[remakeActive] || (pick && !attached.some((m) => m.id === pick && m.isImage))) return;
  page.setData({ remakeRows: remakeRows.map((r, i) => i === remakeActive ? { ...r, pick } : r) });
}

export const remakeHandlers = {
  inspectRemake(this: Page) {
    const d = this.data;
    if (wantsSubjects(this) && !d.skillsOpen && !d.choosing && !d.voiceBusy && !douyinLink(d.prompt)) return show(this);
  },
  async openRemake(this: Page) {
    const d = this.data;
    if (!d.pinnedOn.remake || d.uploading || d.busy || d.voiceBusy) return;
    if (d.linkSkill && douyinLink(d.prompt) && !(await importDraftLink(this))) return;
    void show(this);
  },
  chooseOriginal(this: Page, e: Tap) {
    const id = e.currentTarget.dataset.id;
    if (!this.data.uploading && id !== this.data.remakeSource) return analyze(this, id || this.data.remakeSource);
  },
  closeRemake(this: Page) {
    if (this.data.uploading) return;
    this.setData({ remakeOpen: false });
  },
  focusSubject(this: Page, e: Tap) {
    if (!this.data.uploading) this.setData({ remakeActive: Number(e.currentTarget.dataset.index) });
  },
  bindSubject(this: Page, e: Tap) {
    if (!this.data.uploading) assign(this, e.currentTarget.dataset.id || "");
  },
  async uploadSubject(this: Page) {
    const { session, uploading, materials, attached, remakeActive } = this.data;
    if (!session || uploading || remakeActive < 0) return;
    if (materials.length >= MAX_MATERIALS || attached.length >= MAX_ATTACHED) return error(new Error("请先移除一个素材再上传"));
    this.setData({ uploading: true });
    try {
      const file = await chooseReferenceFile("image");
      const photo = editorAsset(await upload(file.path));
      if (this.destroyed || this.data.session?.id !== session.id || !this.data.remakeOpen) return;
      await join(this, [photo], []);
      if (!this.destroyed && this.data.session?.id === session.id && this.data.remakeOpen) assign(this, photo.id);
    } catch (err) {
      if (!this.destroyed && !cancelled(err)) error(err);
    } finally {
      if (!this.destroyed) this.setData({ uploading: false });
    }
  },
  confirmSubjects(this: Page, e: Tap) {
    const { session, attached, remakeSource: source, remakeRows: rows, uploading } = this.data;
    if (!session || !source || uploading) return;
    const manual = !!e.currentTarget.dataset.manual;
    const choice = { project: session.id, source, rows: manual ? [] : rows, manual };
    const text = remakeText(choice, attached);
    if (text === null) return error(new Error("素材已变化，请重新选择"));
    if (!manual && !text) return error(new Error("请为要替换的主体选择图片，或点「自行描述」"));
    const summary = choice.rows.filter((s) => s.pick).map((s) => s.name + " → " + attached.find((m) => m.id === s.pick)?.label);
    this.setData({ remakeOpen: false, remakeSelection: choice, remakeSummary: summary.join("、") });
  },
};

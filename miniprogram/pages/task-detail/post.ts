import { error, openPage, openTask } from "../../utils/api";
import type { jobView } from "../../utils/api";
import { inProject, pickTool, submitTool, toolPage, videoConfig, videoTools } from "../../services/video-tools";
import { reworked } from "../../utils/reworked";
import { whenShown } from "../../utils/when-shown";

// 后期 of a finished video, in one tap: what comes out opens as a task of
// its own and stays in the Agent project this one is of.
type Page = {
  data: { job: ReturnType<typeof jobView> | null; busy: boolean; working: boolean }; // working: 后期 is being chosen or sent (its own button shows it)
  destroyed: boolean;
  visible: boolean;
  setData(data: Record<string, unknown>): void;
};

export async function workOver(this: Page) {
  const job = this.data.job, asset = job?.resultAssetId;
  if (!job || !asset || job.deleted || this.data.busy || this.data.working) return;
  this.setData({ working: true });
  try {
    // A new version of a video worked over before may carry subtitles this job knows nothing of
    // (the conversation does, utils/chat.ts): one tap does not put them on a second time.
    const done = reworked(job), unsure = !!done.steps && !done.titled && !done.steps.includes("去字幕");
    const tools = videoTools(await videoConfig(), asset, done).filter((t) => !(unsure && t.key === "subtitles"));
    if (!tools.length) throw new Error("后期处理暂未开放");
    const tool = await pickTool("处理这条视频", tools);
    if (!tool || this.destroyed) return;
    if (tool.page) return void openPage(this, { url: toolPage(tool.page, asset, job.input.sessionId) });
    const here = () => !this.destroyed && this.visible;
    const made = await inProject(job.input.sessionId, (project) => submitTool({ ...tool.input!, ...project }, tool.units, here));
    await whenShown(this); // made while the phone was locked or another page was on top: it opens when this one is back
    if (!this.destroyed) openTask(made.id, this);
  } catch (e) {
    if (!this.destroyed) error(e);
  } finally {
    if (!this.destroyed) this.setData({ working: false });
  }
}

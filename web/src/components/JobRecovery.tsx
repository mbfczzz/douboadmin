import { api, type Job } from "../api";
import { ask } from "../confirm/ask";

// Only jobs still holding points can have them released.
export const releasable = (job: Job) =>
  job.status === "failed" && job.billingState === "reserved";

// 退回积分: after checking upstream delivered nothing, release the hold.
export async function releaseJob(job: Job) {
  const reason = await ask({
    title: "核实后退回积分",
    message:
      "请先在中转站核实该上游任务没有向用户交付结果。退回后此任务不会再扣费或恢复生成。",
    confirmText: "退回积分",
    danger: true,
    reason: {
      label: "处理原因",
      placeholder: "例如：已核实上游未出图",
      minLength: 5,
    },
    run: (reason) =>
      api(`/admin/jobs/${job.id}/release`, {
        method: "POST",
        body: JSON.stringify({ verified: true, reason }),
        confirmation: {
          title: "确认退回积分",
          labels: { verified: "已核实上游未交付", reason: "处理原因" },
        },
      }),
  });
  return reason !== false;
}

// 主动失败: a job still queued or generating can be ended by hand.
export const failable = (job: Job) =>
  job.status === "queued" || job.status === "running";

// The reason is what the user reads in 生成详情, as written; the points go back.
export async function failJob(job: Job) {
  const reason = await ask({
    title: "主动失败",
    message:
      "任务会立即标记为失败，已扣积分自动退回；上游若已在生成，结果也不再交付。下面填写的原因会原样显示在用户的生成详情里。",
    confirmText: "确认失败",
    danger: true,
    reason: {
      label: "失败原因（用户可见）",
      placeholder: "例如：参考图涉及版权，请更换素材后重新提交",
      minLength: 2,
      maxLength: 200,
    },
    run: (reason) =>
      api(`/admin/jobs/${job.id}/fail`, {
        method: "POST",
        body: JSON.stringify({ reason }),
        confirmation: {
          title: "确认主动失败",
          labels: { reason: "失败原因（用户可见）" },
        },
      }),
  });
  return reason !== false;
}

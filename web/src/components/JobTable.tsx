import { ArrowUpRight } from "lucide-react";
import { date, kindText, type Job } from "../api";
import Badge from "./Badge";
import Table from "../business/Table";
import { failable, releasable } from "./JobRecovery";
import JobThumbnail from "./JobThumbnail";
import { points } from "../business/types";

export type JobAction = "detail" | "release" | "fail";

const spentPoints = (job: Job) => {
  if (job.billingState === "reserved") return "待结算";
  if (job.billingState === "released" || job.billingState === "free")
    return "0";
  if (!job.billingState) return "—";
  return points(job.costUnits || 0);
};

// Shared record table: wraps text, and turns into cards when it cannot fit.
export default function JobTable({
  jobs,
  onAction,
  pagination,
  refreshKey,
}: {
  jobs: Job[];
  refreshKey?: number;
  onAction: (kind: JobAction, j: Job) => void;
  pagination?: {
    page: number;
    total: number;
    onChange: (page: number) => void;
  };
}) {
  return (
    <Table
      rows={jobs}
      pagination={pagination}
      framed={false}
      id={(j) => j.id}
      columns={[
        {
          title: "创作内容",
          render: (j) => {
            return (
              <div className="task-name">
                <JobThumbnail job={j} refreshKey={refreshKey} />
                <div>
                  <b title={j.input.prompt}>{j.input.prompt}</b>
                  <small>{j.id.slice(0, 12)}</small>
                </div>
              </div>
            );
          },
        },
        { title: "用户名", render: (j) => j.userName || "—" },
        {
          title: "手机号",
          render: (j) => <span className="mono">{j.userPhone || "—"}</span>,
        },
        {
          title: "消耗积分",
          align: "right",
          render: (j) => spentPoints(j),
        },
        { title: "类型", render: (j) => kindText[j.input.kind] },
        { title: "状态", render: (j) => <Badge state={j.status} /> },
        { title: "创建时间", render: (j) => date(j.createdAt) },
        {
          title: "操作",
          action: true,
          render: (j) => (
            <div className="business-actions">
              <button
                className="text-button"
                onClick={() => onAction("detail", j)}
              >
                详情 <ArrowUpRight size={14} />
              </button>
              {releasable(j) && (
                <button
                  className="text-button danger-text"
                  onClick={() => onAction("release", j)}
                >
                  退回积分
                </button>
              )}
              {failable(j) && (
                <button
                  className="text-button danger-text"
                  onClick={() => onAction("fail", j)}
                >
                  主动失败
                </button>
              )}
            </div>
          ),
        },
      ]}
    />
  );
}

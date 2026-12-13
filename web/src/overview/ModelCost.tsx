import { useState } from "react";
import { ArrowUpRight, RefreshCw } from "lucide-react";
import type { Dashboard } from "../business/types";
import type { PageId } from "../navigation";
import { useResource } from "../hooks/useResource";
import RequestState from "../components/RequestState";
import ModelTable, { cost, type Usage } from "./ModelTable";
import { count, pct, seconds } from "./format";
import "./model-performance.css";

type Props = {
  days: number;
  models: Dashboard["models"];
  navigate: (page: PageId) => void;
};

// Keep the running dashboard lightweight. Load all-time data only on demand.
function History() {
  const { data, loading, error, reload } = useResource<Usage[]>(
    "/admin/dashboard/models",
  );
  return (
    <>
      <RequestState loading={loading && !data} error={error} retry={reload} />
      {data && (
        <ModelCost
          models={data}
          action={
            <button className="secondary" disabled={loading} onClick={reload}>
              <RefreshCw size={14} aria-hidden="true" />
              刷新累计
            </button>
          }
        />
      )}
    </>
  );
}

export function ModelInsights({ days, models, navigate }: Props) {
  const [all, setAll] = useState(false);
  return (
    <section className="panel model-performance" aria-label="模型调用统计">
      <div className="section-head">
        <h2>模型调用明细</h2>
        <div className="model-period" role="group" aria-label="模型统计范围">
          <button aria-pressed={!all} onClick={() => setAll(false)}>
            {days === 1 ? "今天" : "近 " + days + " 天"}
          </button>
          <button aria-pressed={all} onClick={() => setAll(true)}>
            历史累计
          </button>
        </div>
      </div>
      {all ? (
        <History />
      ) : (
        <ModelCost
          models={models}
          action={
            <button className="secondary" onClick={() => navigate("models")}>
              管理模型 <ArrowUpRight size={14} aria-hidden="true" />
            </button>
          }
        />
      )}
    </section>
  );
}

function Summary({ models }: { models: Usage[] }) {
  const sum = (key: keyof Omit<Usage, "name" | "kind" | "model">) =>
    models.reduce((n, m) => n + (m[key] || 0), 0);
  const calls = sum("calls"),
    success = sum("succeeded"),
    fail = sum("failed"),
    pending = sum("pending");
  const metrics = [
    [
      "模型调用",
      count(calls),
      models.filter((m) => m.calls > 0).length +
        " 个模型 · " +
        count(pending) +
        " 次进行中",
      "",
    ],
    [
      "成功次数",
      count(success),
      models.filter((m) => m.succeeded > 0 && !m.failed).length +
        " 个模型成功率 100%",
      "ok",
    ],
    ["失败次数", count(fail), "含已取消的调用", fail ? "bad" : ""],
    [
      "平均耗时",
      seconds(sum("durationMs"), sum("timed")),
      "按 " + count(sum("timed")) + " 次成功调用计算",
      "",
    ],
    [
      "调用成功率",
      pct(success, success + fail),
      "已结束 " + count(success + fail) + " 次",
      "",
    ],
  ];
  return (
    <div className="model-summary" role="list" aria-label="模型调用指标">
      {metrics.map(([label, value, note, tone]) => (
        <div role="listitem" key={label}>
          <span>{label}</span>
          <strong className={tone}>{value}</strong>
          <small>{note}</small>
        </div>
      ))}
    </div>
  );
}

export default function ModelCost({
  models,
  onDetails,
  action,
}: {
  models: Usage[];
  onDetails?: () => void;
  action?: React.ReactNode;
}) {
  const known = models.reduce((n, m) => n + m.known, 0);
  const calls = models.reduce((n, m) => n + m.calls, 0);
  const content = (
    <>
      {models.length > 0 && <Summary models={models} />}
      {!calls && <p className="quiet model-empty">所选时段没有模型调用</p>}
      {models.length > 0 && (
        <ModelTable models={models} preview={!!onDetails} action={action} />
      )}
      {calls > 0 && (
        <p className="quiet model-cost-note">
          成功率按已结束的调用计算，平均耗时只统计有完整计时的成功调用。
          {known > 0 && (
            <>
              估算成本 {cost(models.reduce((n, m) => n + m.estimatedMicros, 0))}
              ，已覆盖 {count(known)} / {count(calls)}{" "}
              次调用，最终以上游账单为准。
            </>
          )}
        </p>
      )}
    </>
  );
  if (!onDetails) return content;
  return (
    <section className="panel overview-section model-performance">
      <div className="section-head">
        <h2>模型调用排行</h2>
        <button className="secondary" onClick={onDetails}>
          查看全部 <ArrowUpRight size={14} aria-hidden="true" />
        </button>
      </div>
      {content}
    </section>
  );
}

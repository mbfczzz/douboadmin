import { ArrowUpRight } from "lucide-react";
import Table from "../business/Table";
import type { Dashboard } from "../business/types";
import type { PageId } from "../navigation";
import { count, pct, seconds } from "./format";
import "./model-performance.css";

type ModelRow = Dashboard["models"][number] & { rank: number };
const cost = (micros: number) => "$" + (micros / 1e6).toFixed(4);

// Period model operations: compact totals, then the top ten by actual calls.
// The upstream key remains the row identity but is never shown to operators.
export default function ModelCost({
  models,
  navigate,
}: {
  models: Dashboard["models"];
  navigate: (page: PageId) => void;
}) {
  const total = models.reduce(
      (sum, model) => ({
        calls: sum.calls + model.calls,
        succeeded: sum.succeeded + (model.succeeded || 0),
        failed: sum.failed + (model.failed || 0),
        pending: sum.pending + (model.pending || 0),
        durationMs: sum.durationMs + (model.durationMs || 0),
        timed: sum.timed + (model.timed || 0),
        known: sum.known + model.known,
        estimatedMicros: sum.estimatedMicros + model.estimatedMicros,
      }),
      {
        calls: 0,
        succeeded: 0,
        failed: 0,
        pending: 0,
        durationMs: 0,
        timed: 0,
        known: 0,
        estimatedMicros: 0,
      },
    ),
    settled = total.succeeded + total.failed,
    rows: ModelRow[] = models
      .slice(0, 10)
      .map((model, index) => ({ ...model, rank: index + 1 })),
    metrics = [
      {
        label: "模型调用",
        value: count(total.calls),
        note: `${models.length} 个模型产生调用`,
      },
      {
        label: "调用成功率",
        value: pct(total.succeeded, settled),
        note: `成功 ${count(total.succeeded)} · 已结束 ${count(settled)}`,
      },
      {
        label: "失败调用",
        value: count(total.failed),
        note: total.failed ? "建议前往生成任务查看原因" : "所选时段无失败调用",
        tone: total.failed ? "tone-danger" : "tone-success",
      },
      {
        label: "进行中",
        value: count(total.pending),
        note: "提交中、生成中或结果保存中",
      },
      {
        label: "平均耗时",
        value: seconds(total.durationMs, total.timed),
        note: `${count(total.timed)} 次成功调用有完整耗时`,
      },
    ];
  return (
    <section className="panel overview-section model-performance">
      <div className="section-head">
        <div>
          <h2>模型调用排行</h2>
          <p className="quiet">按调用次数排序 · 成功率不含进行中的任务</p>
        </div>
        <button className="secondary" onClick={() => navigate("models")}>
          管理模型 <ArrowUpRight size={14} aria-hidden="true" />
        </button>
      </div>
      {!models.length ? (
        <p className="chart-empty quiet">所选时段没有模型调用</p>
      ) : (
        <>
          <div className="model-summary" role="list" aria-label="模型调用指标">
            {metrics.map((metric) => (
              <div
                className={metric.tone || ""}
                role="listitem"
                key={metric.label}
              >
                <span>{metric.label}</span>
                <strong>{metric.value}</strong>
                <small className="quiet">{metric.note}</small>
              </div>
            ))}
          </div>
          <Table
            framed={false}
            paged={false}
            rows={rows}
            id={(model) => model.model}
            columns={[
              {
                title: "排名",
                render: (model) => (
                  <span
                    className={"model-rank" + (model.rank <= 3 ? " top" : "")}
                  >
                    {model.rank}
                  </span>
                ),
              },
              {
                title: "模型",
                render: (model) => (
                  <span className="model-display">
                    <b>{model.name || "历史模型"}</b>
                    <small className="quiet">
                      {model.known === model.calls
                        ? "成本已配置"
                        : `${count(Math.max(0, model.calls - model.known))} 次成本未知`}
                    </small>
                  </span>
                ),
              },
              {
                title: "调用次数",
                align: "right",
                render: (model) => count(model.calls),
              },
              {
                title: "成功率",
                align: "right",
                render: (model) => (
                  <span className="model-outcome">
                    <b>
                      {pct(
                        model.succeeded || 0,
                        (model.succeeded || 0) + (model.failed || 0),
                      )}
                    </b>
                    <small className="quiet">
                      成功 {count(model.succeeded || 0)} · 失败{" "}
                      {count(model.failed || 0)}
                    </small>
                  </span>
                ),
              },
              {
                title: "进行中",
                align: "right",
                render: (model) => count(model.pending || 0),
              },
              {
                title: "平均耗时",
                align: "right",
                render: (model) =>
                  seconds(model.durationMs || 0, model.timed || 0),
              },
              {
                title: "估算成本",
                align: "right",
                render: (model) =>
                  model.known === model.calls
                    ? cost(model.estimatedMicros)
                    : model.known
                      ? `${cost(model.estimatedMicros)}（已知部分）`
                      : "待配置",
              },
            ]}
          />
          <p className="chart-axis quiet model-cost-note">
            估算成本 {cost(total.estimatedMicros)} · 已覆盖 {count(total.known)}{" "}
            / {count(total.calls)} 次调用，最终以上游账单为准。
          </p>
        </>
      )}
    </section>
  );
}

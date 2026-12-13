import { useState, type ReactNode } from "react";
import {
  ArrowDown,
  ArrowUp,
  ArrowUpDown,
  Bot,
  Film,
  Image,
  Music,
  Search,
  Layers,
} from "lucide-react";
import type { Dashboard } from "../business/types";
import Pagination from "../components/Pagination";
import { count, pct, seconds, kindNames } from "./format";
import "./model-table.css";

export type Usage = Dashboard["models"][number];
export const cost = (micros: number) => "$" + (micros / 1e6).toFixed(4);
const kinds: Record<string, typeof Film> = {
  video: Film,
  image: Image,
  chat: Bot,
  audio: Music,
};
const columns = {
  calls: "调用次数",
  succeeded: "成功次数",
  failed: "失败次数",
  pending: "进行中",
  time: "平均耗时",
  rate: "成功率",
  cost: "估算成本",
};
type Field = keyof typeof columns;
const fields = Object.keys(columns) as Field[];
const size = 10;
const label = (m: Usage) => m.name?.trim() || "历史模型";
const category = (m: Usage) => kindNames[m.kind || ""] || "其他";

function metric(m: Usage, key: Field) {
  if (key === "rate") return m.succeeded / (m.succeeded + m.failed);
  if (key === "time") return m.durationMs / m.timed;
  if (key === "cost") return m.known ? m.estimatedMicros : NaN;
  return m[key] || 0;
}

function compare(a: Usage, b: Usage, key: Field, desc: boolean) {
  const x = metric(a, key),
    y = metric(b, key);
  if (Number.isFinite(x) !== Number.isFinite(y))
    return Number.isFinite(x) ? -1 : 1;
  return (
    (desc ? y - x : x - y) ||
    b.calls - a.calls ||
    label(a).localeCompare(label(b), "zh-CN")
  );
}

function value(m: Usage, key: Field) {
  switch (key) {
    case "time":
      return seconds(m.durationMs, m.timed);
    case "rate": {
      const settled = m.succeeded + m.failed;
      return (
        <span className="model-ratio">
          {pct(m.succeeded, settled)}
          {!!settled && (
            <i aria-hidden="true">
              <i style={{ width: (100 * m.succeeded) / settled + "%" }} />
            </i>
          )}
        </span>
      );
    }
    case "cost":
      if (!m.calls) return "—";
      return m.known ? (
        <>
          {cost(m.estimatedMicros)}
          {m.known < m.calls && <small>（已知部分）</small>}
        </>
      ) : (
        "待配置"
      );
    default:
      return count(m[key]);
  }
}

function ModelName({ m, rank }: { m: Usage; rank: number }) {
  const Icon = kinds[m.kind || ""] || Layers;
  return (
    <div className="usage-name">
      <span className="usage-rank">{rank}</span>
      <span aria-hidden="true" className={"usage-icon " + (m.kind || "")}>
        <Icon size={17} />
      </span>
      <div>
        <b>{label(m)}</b>
        <small>
          {[
            kindNames[m.kind || ""],
            m.calls > m.known ? count(m.calls - m.known) + " 次成本未知" : "",
          ]
            .filter(Boolean)
            .join(" · ")}
        </small>
      </div>
    </div>
  );
}

export default function ModelTable({
  models,
  preview,
  action,
}: {
  models: Usage[];
  preview: boolean;
  action?: ReactNode;
}) {
  const [query, setQuery] = useState("");
  const [kind, setKind] = useState("");
  const categories = [...new Set(models.map(category))];
  const [page, setPage] = useState(1);
  const [sort, setSort] = useState<{ key: Field; desc: boolean }>({
    key: "calls",
    desc: true,
  });
  const change = (key: Field, desc: boolean) => {
    setSort({ key, desc });
    setPage(1);
  };
  const search = query.trim().toLowerCase();
  const rows = models
    .filter(
      (m) =>
        (!kind || category(m) === kind) &&
        label(m).toLowerCase().includes(search),
    )
    .sort((a, b) => compare(a, b, sort.key, sort.desc));
  const current = Math.min(page, Math.max(1, Math.ceil(rows.length / size)));
  const offset = (current - 1) * size;
  const visible = rows.slice(offset, offset + size);
  const Direction = sort.desc ? ArrowDown : ArrowUp;
  return (
    <>
      {!preview && (
        <div className="model-tools">
          <label>
            <Search size={16} aria-hidden="true" />
            <input
              aria-label="搜索模型名称"
              type="search"
              placeholder="搜索模型"
              value={query}
              onChange={(e) => {
                setQuery(e.target.value);
                setPage(1);
              }}
            />
          </label>
          {(kind || categories.length > 1) && (
            <select
              aria-label="模型类型"
              value={kind}
              onChange={(e) => {
                setKind(e.target.value);
                setPage(1);
              }}
            >
              <option value="">全部类型</option>
              {categories.map((c) => (
                <option key={c}>{c}</option>
              ))}
            </select>
          )}
          <div className="usage-sort">
            <select
              aria-label="排序指标"
              value={sort.key}
              onChange={(e) => change(e.target.value as Field, true)}
            >
              {fields.map((key) => (
                <option key={key} value={key}>
                  {columns[key]}
                </option>
              ))}
            </select>
            <button
              aria-label={sort.desc ? "切换为升序" : "切换为降序"}
              onClick={() => change(sort.key, !sort.desc)}
            >
              <Direction size={16} />
            </button>
          </div>
          {action}
        </div>
      )}
      {!rows.length ? (
        <p className="model-empty quiet" role="status">
          没有匹配的模型，请调整筛选条件
        </p>
      ) : (
        <table className="usage-table" aria-label="各模型调用数据">
          <thead>
            <tr>
              <th scope="col">模型名称</th>
              {fields.map((key) => {
                const sorted = key === sort.key,
                  Icon = sorted ? Direction : ArrowUpDown;
                return (
                  <th
                    scope="col"
                    key={key}
                    aria-sort={
                      sorted
                        ? sort.desc
                          ? "descending"
                          : "ascending"
                        : undefined
                    }
                  >
                    {preview ? (
                      columns[key]
                    ) : (
                      <button
                        onClick={() => change(key, !sorted || !sort.desc)}
                      >
                        {columns[key]}
                        <Icon size={13} aria-hidden="true" />
                      </button>
                    )}
                  </th>
                );
              })}
            </tr>
          </thead>
          <tbody>
            {visible.map((m, i) => (
              <tr key={m.model}>
                <th scope="row">
                  <ModelName m={m} rank={offset + i + 1} />
                </th>
                {fields.map((key) => (
                  <td
                    key={key}
                    className={
                      "m-" + key + (key === "failed" && m.failed ? " bad" : "")
                    }
                  >
                    <span className="usage-caption">{columns[key]}</span>
                    {value(m, key)}
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      )}
      {!preview && (
        <Pagination
          page={current}
          total={rows.length}
          size={size}
          onChange={setPage}
        />
      )}
    </>
  );
}

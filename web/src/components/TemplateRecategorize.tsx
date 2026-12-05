import { useEffect, useState } from "react";
import { api, type Row, type Template } from "../api";
import { ask } from "../confirm/ask";
import Modal from "./Modal";
import type { Notify } from "../navigation";
import { suggestCategory, templateCategories } from "./template-categories";
import { allTemplates } from "./template-bulk";
import "./recategorize.css";

// 批量分类: every template (drafts too) with a category from the operator's
// list, guessed from its words where it has none of them; checked, then
// saved at once, and the tabs ordered as the list. A category no template
// uses any more disappears from the mini-program by itself.
export default function TemplateRecategorize({
  notify,
  onSaved,
}: {
  notify: Notify;
  onSaved: () => void;
}) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <button className="secondary" onClick={() => setOpen(true)}>
        批量分类
      </button>
      {open && (
        <Dialog
          notify={notify}
          onSaved={onSaved}
          onClose={() => setOpen(false)}
        />
      )}
    </>
  );
}

function Dialog({
  notify,
  onSaved,
  onClose,
}: {
  notify: Notify;
  onSaved: () => void;
  onClose: () => void;
}) {
  const [rows, setRows] = useState<Row<Template>[] | null>(null),
    [chosen, setChosen] = useState<Record<string, string>>({}),
    [busy, setBusy] = useState(""),
    [error, setError] = useState("");
  useEffect(() => {
    allTemplates()
      .then((list) => {
        setRows(list);
        setChosen(
          Object.fromEntries(list.map((r) => [r.id, suggestCategory(r.data)])),
        );
      })
      .catch((e: Error) => setError(e.message));
  }, []);
  const changed = (rows || []).filter(
    (r) => chosen[r.id] && chosen[r.id] !== r.data.category,
  );
  const missing = (rows || []).filter((r) => !chosen[r.id]).length;
  async function save() {
    if (busy || !rows || missing) return;
    const approved = await ask({
      title: "保存模板分类？",
      message: `将修改 ${changed.length} 个模板的分类，并把小程序分类标签按「${templateCategories[0]} → ${templateCategories.at(-1)}」的顺序排列。未再使用的旧分类会自动消失。`,
      confirmText: "确认保存",
    });
    if (approved === false) return;
    setError("");
    const failed: string[] = [];
    for (const [i, r] of changed.entries()) {
      setBusy(`正在保存 ${i + 1}/${changed.length}`);
      try {
        await api("/admin/templates/" + r.id, {
          method: "PUT",
          confirmation: false,
          body: JSON.stringify({
            version: r.version,
            data: { ...r.data, category: chosen[r.id] },
          }),
        });
      } catch (e) {
        failed.push(`${r.data.title}：${(e as Error).message}`);
      }
    }
    try {
      setBusy("正在排列分类");
      // The whole list, used or not (a category's first template later
      // keeps its place); any old one still in use (a save failed) last.
      const order = await api<{ items: string[]; version: number }>(
        "/admin/templates/categories/order",
      );
      const items = [
        ...templateCategories,
        ...order.items.filter((c) => !templateCategories.includes(c)),
      ];
      await api("/admin/templates/categories/order", {
        method: "PUT",
        confirmation: false,
        body: JSON.stringify({ version: order.version, items }),
      });
    } catch (e) {
      failed.push(`分类排序：${(e as Error).message}`);
    }
    setBusy("");
    onSaved();
    if (failed.length) {
      setError(`以下未保存，可重新打开再试：\n${failed.join("\n")}`);
      return;
    }
    notify(`已更新 ${changed.length} 个模板的分类`);
    onClose();
  }
  return (
    <Modal
      title="批量分类"
      className="form-modal"
      onClose={() => !busy && onClose()}
    >
      <div className="edit-form">
        <div className="form-body">
          {error && (
            <div
              className="error"
              role="alert"
              style={{ whiteSpace: "pre-line" }}
            >
              {error}
            </div>
          )}
          <p className="field-hint">
            按标题和简介预选了新分类，请逐个核对；没有预选的需要手动选择。保存后小程序的分类标签随之更新，无需发版。
          </p>
          {!rows && !error && <p className="field-hint">正在读取模板…</p>}
          {rows && (
            <p className="field-hint" aria-live="polite">
              共 {rows.length} 个模板，将修改 {changed.length} 个
              {missing ? `，还有 ${missing} 个未选分类` : ""}。
            </p>
          )}
          <div className="recategorize-list">
            {(rows || []).map((r) => (
              <div
                key={r.id}
                className={`recategorize-row${chosen[r.id] ? "" : " unset"}`}
              >
                <span className="recategorize-title">
                  {r.data.title}
                  <small>
                    原分类：{r.data.category || "无"}
                    {r.data.published ? "" : " · 草稿"}
                  </small>
                </span>
                <select
                  aria-label={`${r.data.title} 的分类`}
                  value={chosen[r.id] || ""}
                  disabled={!!busy}
                  onChange={(e) =>
                    setChosen({ ...chosen, [r.id]: e.target.value })
                  }
                >
                  <option value="">请选择</option>
                  {templateCategories.map((c) => (
                    <option key={c} value={c}>
                      {c}
                    </option>
                  ))}
                </select>
              </div>
            ))}
          </div>
        </div>
        <div className="modal-actions">
          <button
            className="secondary"
            type="button"
            onClick={onClose}
            disabled={!!busy}
          >
            取消
          </button>
          <button
            className="primary"
            onClick={() => void save()}
            disabled={!!busy || !rows || !!missing || !changed.length}
          >
            {busy || (missing ? `还有 ${missing} 个未选` : "保存分类")}
          </button>
        </div>
      </div>
    </Modal>
  );
}

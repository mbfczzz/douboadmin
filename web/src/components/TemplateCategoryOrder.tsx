import { useState } from "react";
import { ArrowDown, ArrowUp, GripVertical } from "lucide-react";
import { api } from "../api";
import { ask } from "../confirm/ask";
import { useResource } from "../hooks/useResource";
import Modal from "./Modal";
import "../models/order.css";

type Order = { items: string[]; version: number };

export default function TemplateCategoryOrder({
  onSaved,
}: {
  onSaved: () => void;
}) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <button className="secondary" onClick={() => setOpen(true)}>
        <GripVertical size={15} />
        分类排序
      </button>
      {open && (
        <CategoryOrderDialog
          onClose={() => setOpen(false)}
          onSaved={onSaved}
        />
      )}
    </>
  );
}

function CategoryOrderDialog({
  onClose,
  onSaved,
}: {
  onClose: () => void;
  onSaved: () => void;
}) {
  const resource = useResource<Order>("/admin/templates/categories/order");
  const [draft, setDraft] = useState<string[]>(),
    [dragged, setDragged] = useState(""),
    [target, setTarget] = useState(""),
    [saving, setSaving] = useState(false),
    [error, setError] = useState("");
  const rows = draft || resource.data?.items || [];
  const changed =
    !!draft && JSON.stringify(draft) !== JSON.stringify(resource.data?.items);

  function move(from: string, to: string) {
    if (saving || from === to) return;
    const start = rows.indexOf(from),
      end = rows.indexOf(to);
    if (start < 0 || end < 0) return;
    const next = [...rows];
    next.splice(end, 0, ...next.splice(start, 1));
    setDraft(next);
  }

  async function save() {
    if (!changed || saving || !resource.data) return;
    setSaving(true);
    setError("");
    try {
      const approved = await ask({
        title: "保存分类排序？",
        message: "保存后，小程序模板标签将自动按此顺序展示，无需重新发布小程序。",
        confirmText: "确认保存",
      });
      if (approved === false) return;
      await api("/admin/templates/categories/order", {
        method: "PUT",
        confirmation: false,
        body: JSON.stringify({ version: resource.data.version, items: rows }),
      });
      onSaved();
      onClose();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setSaving(false);
    }
  }

  return (
    <Modal
      title="模板分类排序"
      subtitle="拖动左侧手柄调整标签顺序；“推荐”始终排在第一位。"
      className="model-order"
      onClose={() => !saving && onClose()}
    >
      <div className="model-order-toolbar">
        <span className="quiet">共 {rows.length} 个分类</span>
      </div>
      <div className="model-order-list">
        {resource.loading && <p role="status">正在加载分类…</p>}
        {resource.error && <p role="alert">{resource.error}</p>}
        <ol
          aria-label="模板分类展示顺序"
          onDragEnd={() => {
            setDragged("");
            setTarget("");
          }}
        >
          {rows.map((name, index) => (
            <li
              key={name}
              data-category={name}
              className={target === name && dragged !== name ? "drop-target" : ""}
              onDragOver={(e) => {
                if (!dragged || saving) return;
                e.preventDefault();
                e.dataTransfer.dropEffect = "move";
                setTarget(name);
              }}
              onDrop={(e) => {
                e.preventDefault();
                move(dragged, name);
                setDragged("");
                setTarget("");
              }}
            >
              <button
                className="icon model-order-grip"
                draggable={!saving}
                disabled={saving}
                aria-label={`拖动 ${name}`}
                onDragStart={(e) => {
                  e.dataTransfer.setData("text/plain", name);
                  e.dataTransfer.effectAllowed = "move";
                  setDragged(name);
                }}
              >
                <GripVertical size={18} />
              </button>
              <span className="quiet">{index + 1}</span>
              <div className="model-order-name"><b>{name}</b></div>
              <button className="icon" aria-label={`上移 ${name}`} disabled={saving || index === 0} onClick={() => move(name, rows[index - 1])}>
                <ArrowUp size={16} />
              </button>
              <button className="icon" aria-label={`下移 ${name}`} disabled={saving || index === rows.length - 1} onClick={() => move(name, rows[index + 1])}>
                <ArrowDown size={16} />
              </button>
            </li>
          ))}
        </ol>
      </div>
      {error && <p className="model-order-error" role="alert">{error}。请重新加载后重试。</p>}
      <footer>
        <button className="secondary" disabled={saving || resource.loading} onClick={() => { setDraft(undefined); setError(""); void resource.reload(); }}>重新加载</button>
        <button className="secondary" disabled={saving} onClick={onClose}>取消</button>
        <button className="primary" disabled={saving || !changed || resource.loading || !!resource.error} onClick={() => void save()}>{saving ? "保存中…" : "保存排序"}</button>
      </footer>
    </Modal>
  );
}

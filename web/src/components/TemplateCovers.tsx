import { useState } from "react";
import { api, type Row, type Model } from "../api";
import { useResource } from "../hooks/useResource";
import Modal from "./Modal";
import type { Notify } from "../navigation";

type Status = { placeholders: number; generating: number; failed: number };

// 生成封面: templates still on a placeholder cover (an imported pack's) get
// a picture from the chosen image model; each becomes its cover when done.
// Failed ones are redrawn by starting again; covers set by hand stay.
export default function TemplateCovers({ notify, onStarted }: { notify: Notify; onStarted: () => void }) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <button className="secondary" onClick={() => setOpen(true)}>
        生成封面
      </button>
      {open && <CoverDialog notify={notify} onStarted={onStarted} onClose={() => setOpen(false)} />}
    </>
  );
}

function CoverDialog({ notify, onStarted, onClose }: { notify: Notify; onStarted: () => void; onClose: () => void }) {
  const models = useResource<Row<Model>[]>("/admin/models");
  const status = useResource<Status>("/admin/templates/covers");
  const images = (models.data || []).filter((m) => m.data.kind === "image" && m.data.published && m.data.available && !m.data.deleted);
  const [model, setModel] = useState(""),
    [busy, setBusy] = useState(false),
    [error, setError] = useState("");
  const chosen = model || images[0]?.id || "";
  const s = status.data;
  const waiting = s ? s.placeholders - s.generating : 0;
  async function start() {
    if (busy || !chosen) return;
    setBusy(true);
    setError("");
    try {
      const r = await api<{ started: number; total: number }>("/admin/templates/covers", {
        method: "POST",
        body: JSON.stringify({ model: chosen }),
      });
      notify(r.started ? `已开始生成 ${r.started} 张封面，完成后自动替换` : "没有需要生成的封面");
      onStarted();
      onClose();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <Modal title="生成封面" className="form-modal" onClose={() => !busy && onClose()}>
      <div className="edit-form">
        <div className="form-body">
          {error && (
            <div className="error" role="alert">
              {error}
            </div>
          )}
          <p className="field-hint">
            为还在用临时封面的模板（导入模板包时的图标封面）各生成一张竖版封面：按模板里的场景与人物描述出图，不含文字和清晰正脸。生成完成后自动替换为该模板的封面；手动换过封面的模板不受影响。每张按所选模型的上游价格计费，由平台承担。
          </p>
          {s && (
            <p className="field-hint" aria-live="polite">
              临时封面 {s.placeholders} 个：生成中 {s.generating} 个
              {s.failed ? `，上次失败 ${s.failed} 个（再次生成会重试）` : ""}。
            </p>
          )}
          <label>
            图片模型
            <select value={chosen} onChange={(e) => setModel(e.target.value)} disabled={busy || !images.length}>
              {images.map((m) => (
                <option key={m.id} value={m.id}>
                  {m.data.name}
                </option>
              ))}
            </select>
          </label>
          {!models.loading && !images.length && <p className="error">没有已上架的图片模型，请先在模型管理中上架。</p>}
        </div>
        <div className="modal-actions">
          <button className="secondary" type="button" onClick={onClose} disabled={busy}>
            取消
          </button>
          <button className="primary" onClick={() => void start()} disabled={busy || !chosen || waiting < 1}>
            {busy ? "正在提交…" : waiting > 0 ? `生成 ${waiting} 张封面` : "开始生成"}
          </button>
        </div>
      </div>
    </Modal>
  );
}

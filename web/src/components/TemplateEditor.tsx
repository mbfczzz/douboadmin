import { useEffect, useRef, useState, type FormEvent } from "react";
import { type Row, type Template, type Model } from "../api";
import { useRecordSave } from "../hooks/useRecordSave";
import Modal from "./Modal";
import TemplateOptions from "./TemplateOptions";
import { templateSummary } from "./templateSummary";
import CoverUpload from "./CoverUpload";
import TemplateImages from "./TemplateImages";
import { canLeave } from "../hooks/unsaved";
import { ask } from "../confirm/ask";
import type { Notify } from "../navigation";
import { templateCategories } from "./template-categories";
interface Props {
  initial: Row<Template>;
  models: Row<Model>[];
  onClose: () => void;
  onSaved: () => void;
  notify: Notify;
}

export default function TemplateEditor({
  initial,
  models,
  onClose,
  onSaved,
  notify,
}: Props) {
  const [data, setData] = useState({ ...initial.data, kind: "video" }),
    [busy, setBusy] = useState(false),
    [uploading, setUploading] = useState(false),
    [dirty, setDirty] = useState(false);
  const record = useRecordSave(
      "templates",
      initial,
      undefined,
      templateSummary(models),
    ),
    error = record.error;
  const errorRef = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (error) errorRef.current?.focus();
  }, [error]);
  function patch(part: Partial<Template>) {
    setData((d) => ({ ...d, ...part }));
    setDirty(true);
  }
  async function close() {
    if (busy) return;
    const ok = uploading
      ? (await ask({
          title: "取消封面上传？",
          message: "封面正在上传，关闭后将取消上传并放弃本次修改。",
          confirmText: "放弃修改",
          danger: true,
        })) !== false
      : await canLeave();
    if (ok) onClose();
  }
  async function save(e: FormEvent) {
    e.preventDefault();
    if (busy || uploading) return;
    setBusy(true);
    try {
      if (!(await record.save({ ...data, kind: "video" }))) return;
      notify("模板已保存");
      onSaved();
      onClose();
    } finally {
      setBusy(false);
    }
  }
  return (
    <Modal
      title={initial.version ? "编辑视频模板" : "新增视频模板"}
      className="form-modal"
      onClose={close}
    >
      <form
        className="edit-form"
        onSubmit={save}
        data-unsaved={dirty || busy || uploading || undefined}
        aria-busy={busy || uploading}
      >
        <div className="form-body">
          <fieldset disabled={busy}>
            {error && (
              <div ref={errorRef} tabIndex={-1} className="error" role="alert">
                {error}
              </div>
            )}
            <label>
              模板名称
              <input
                value={data.title}
                onChange={(e) => patch({ title: e.target.value })}
                required
                maxLength={50}
              />
            </label>
            <CoverUpload
              value={data.cover}
              onChange={(cover, coverAssetId) => patch({ cover, coverAssetId })}
              onBusy={setUploading}
            />
            <label>
              分类
              <select
                value={data.category}
                onChange={(e) => patch({ category: e.target.value })}
              >
                <option value="">请选择分类</option>
                {data.category && !templateCategories.includes(data.category) && (
                  <option value={data.category}>{data.category}（旧分类，请改选）</option>
                )}
                {templateCategories.map((c) => (
                  <option key={c} value={c}>
                    {c}
                  </option>
                ))}
              </select>
            </label>
            <label>
              简介
              <textarea
                rows={2}
                value={data.description}
                onChange={(e) => patch({ description: e.target.value })}
                maxLength={500}
              />
            </label>
            <label>
              生成提示词
              <textarea
                rows={4}
                value={data.prompt}
                onChange={(e) => patch({ prompt: e.target.value })}
                maxLength={20000}
                required
              />
            </label>
            <TemplateOptions value={data} models={models} onChange={patch} />
            {data.kind === "video" && (
              <label>
                效果预览视频（可选）
                <input
                  value={data.preview || ""}
                  type="url"
                  placeholder="https://…"
                  onChange={(e) => patch({ preview: e.target.value })}
                />
              </label>
            )}
            <div className="form-grid">
              <label>
                排序
                <input
                  type="number"
                  min="0"
                  step="1"
                  value={data.sort}
                  onChange={(e) => patch({ sort: Number(e.target.value) })}
                  required
                />
              </label>
              <TemplateImages value={data} onChange={patch} />
            </div>
            <label className="checkbox">
              <input
                type="checkbox"
                checked={data.published}
                onChange={(e) => patch({ published: e.target.checked })}
              />
              保存后发布到小程序
            </label>
          </fieldset>
        </div>
        <div className="modal-actions">
          <button
            className="secondary"
            type="button"
            onClick={close}
            disabled={busy}
          >
            取消
          </button>
          <button className="primary" disabled={busy || uploading}>
            {busy ? "正在保存…" : "保存模板"}
          </button>
        </div>
      </form>
    </Modal>
  );
}

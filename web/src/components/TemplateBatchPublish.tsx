import { useState } from "react";
import { Upload } from "lucide-react";
import { api } from "../api";
import { ask } from "../confirm/ask";
import type { Notify } from "../navigation";
import Modal from "./Modal";
import { allTemplates } from "./template-bulk";

export default function TemplateBatchPublish({
  notify,
  onSaved,
}: {
  notify: Notify;
  onSaved: () => void | Promise<void>;
}) {
  const [busy, setBusy] = useState("");
  const [failures, setFailures] = useState<string[]>([]);

  async function publish() {
    if (busy) return;
    setBusy("正在读取…");
    setFailures([]);
    try {
      const drafts = (await allTemplates()).filter(
        (row) => !row.data.published,
      );
      if (!drafts.length) {
        notify("没有需要上架的草稿");
        return;
      }
      const approved = await ask({
        title: "批量上架模板？",
        message: `将尝试上架 ${drafts.length} 个草稿。模型、参数或封面不符合要求的模板会保留为草稿，并列出原因。`,
        confirmText: "确认上架",
      });
      if (approved === false) return;
      const failed: string[] = [];
      let succeeded = 0;
      for (const [index, row] of drafts.entries()) {
        setBusy(`正在上架 ${index + 1}/${drafts.length}`);
        try {
          await api(`/admin/templates/${row.id}`, {
            method: "PUT",
            confirmation: false,
            body: JSON.stringify({
              version: row.version,
              data: { ...row.data, published: true },
            }),
          });
          succeeded++;
        } catch (error) {
          failed.push(`${row.data.title}：${(error as Error).message}`);
        }
      }
      await onSaved();
      if (failed.length) {
        setFailures(failed);
        notify(`成功上架 ${succeeded} 个，失败 ${failed.length} 个`, "warning");
      } else {
        notify(`已上架 ${succeeded} 个模板`);
      }
    } catch (error) {
      notify((error as Error).message, "error");
    } finally {
      setBusy("");
    }
  }

  return (
    <>
      <button
        className="secondary"
        disabled={!!busy}
        onClick={() => void publish()}
      >
        <Upload size={15} />
        {busy || "批量上架"}
      </button>
      {!!failures.length && (
        <Modal
          title="批量上架结果"
          className="form-modal"
          onClose={() => setFailures([])}
        >
          <div className="edit-form">
            <div className="form-body">
              <p className="field-hint">
                以下模板未上架，修正配置后可以再次批量上架：
              </p>
              <div
                className="error"
                role="alert"
                style={{ whiteSpace: "pre-line" }}
              >
                {failures.join("\n")}
              </div>
            </div>
            <div className="modal-actions">
              <button className="primary" onClick={() => setFailures([])}>
                知道了
              </button>
            </div>
          </div>
        </Modal>
      )}
    </>
  );
}

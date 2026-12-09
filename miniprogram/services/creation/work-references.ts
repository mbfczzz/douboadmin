import { editorAsset } from "../../utils/editor-assets";
import { error } from "../../utils/api";
import { pickWorks } from "../../utils/work-picker";
import type { WorkKind } from "../../utils/work-picker";
import { referenceError, selectedModel } from "./references";
import type { ReferenceEditor as Editor } from "../../pages/create/editor-types";

// 从我的作品选择 (创作): the works picked join the references as an upload
// would, each checked as one is (the model takes its type, how many, how
// long a video); one refused is said, the others still join.
export async function addWorkReferences(page: Editor) {
  const d = page.data;
  if (d.uploading || d.restoring || d.busy || d.modelsLoading || d.modelError) return;
  const model = selectedModel(page);
  const kinds = (["image", "video"] as WorkKind[]).filter((k) => (model?.referenceTypes || []).includes(k) && (model?.kind !== "image" || k === "image"));
  if (!model || !kinds.length) return error(new Error("当前模型不支持此参考素材"));
  const room = d.maxReferences - d.assets.length;
  if (room <= 0) return error(new Error(`最多添加 ${d.maxReferences} 个参考素材`));
  const revision = page.assetRevision;
  page.setData({ assetsOpen: false });
  const rows = await pickWorks(page, kinds, room);
  if (revision !== page.assetRevision || !rows.length) return;
  const current = selectedModel(page); // the model may have changed meanwhile
  if (!current) return error(new Error("模型配置已更新，请重新选择模型"));
  const list = [...page.data.assets];
  let problem = "";
  for (const row of rows) {
    if (list.some((a) => a.id === row.id)) continue; // added already
    const refused = referenceError(current, [...list, row]);
    if (refused) problem = problem || refused;
    else list.push(editorAsset(row));
  }
  if (list.length !== page.data.assets.length) {
    page.setData({ assets: list });
    page.refreshParameters?.();
  }
  if (problem) error(new Error(problem));
}

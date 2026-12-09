import { editorAsset } from "../../utils/editor-assets";
import { error } from "../../utils/api";
import { pickWorks } from "../../utils/work-picker";
import type { WorkKind, KindRoom } from "../../utils/work-picker";
import type { Row, Asset } from "../types";
import { referenceError, referenceRoom, selectedModel } from "./references";
import type { ReferenceEditor as Editor } from "../../pages/create/editor-types";

// 从我的作品选择 (创作): the picker takes as many of each type as the model
// still does and greys works too large or too long for it (后台 settings);
// the works picked join the references as an upload would, each checked
// again as one is; one refused is said, the others still join.
export async function addWorkReferences(page: Editor) {
  const d = page.data;
  if (d.uploading || d.restoring || d.busy || d.modelsLoading || d.modelError) return;
  const model = selectedModel(page);
  const types = (["image", "video"] as WorkKind[]).filter((k) => (model?.referenceTypes || []).includes(k) && (model?.kind !== "image" || k === "image"));
  if (!model || !types.length) return error(new Error("当前模型不支持此参考素材"));
  const room = d.maxReferences - d.assets.length;
  if (room <= 0) return error(new Error(`最多添加 ${d.maxReferences} 个参考素材`));
  // A type the model takes no more of (or refuses beside these) is not offered.
  const fits = (k: WorkKind) => !referenceError(model, [...d.assets, { id: "new", data: { type: k + "/pending", size: 0 } } as Row<Asset>]);
  const rooms: Partial<Record<WorkKind, KindRoom>> = {};
  for (const k of types) rooms[k] = referenceRoom(model, d.assets, k);
  const full = (k: WorkKind) => !!rooms[k]!.total && rooms[k]!.left < 0.5; // the videos' total used up
  const kinds = types.filter((k) => fits(k) && !full(k));
  if (!kinds.length) {
    const refused = referenceError(model, [...d.assets, { id: "new", data: { type: types[0] + "/pending", size: 0 } } as Row<Asset>]);
    return error(new Error(refused || `参考视频合计已达此模型的 ${rooms.video?.total} 秒上限`));
  }
  const revision = page.assetRevision;
  page.setData({ assetsOpen: false });
  // 已选 x / y counts what can go in: no more than the types take together.
  const most = Math.min(room, kinds.reduce((n, k) => n + rooms[k]!.count, 0));
  const rows = await pickWorks(page, kinds, most, rooms, d.assets.map((a) => a.id));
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

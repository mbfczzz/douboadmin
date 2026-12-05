import { api, type Row, type Template } from "../api";

type TemplatePage = { items: Row<Template>[]; total: number };

export async function allTemplates() {
  const rows: Row<Template>[] = [];
  for (let page = 1; page <= 50; page++) {
    const result = await api<TemplatePage>(
      `/admin/templates?page=${page}&size=100`,
    );
    rows.push(...result.items);
    if (rows.length >= result.total || !result.items.length) break;
  }
  return rows;
}

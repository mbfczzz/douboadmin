// Remake priority precedes remembered picks when that mode has a match.
type Pickable = { id: string; name?: string; label?: string; iconURL?: string; description?: string; settings?: { description?: string } };
const KEY = "model-pick:";

export function pickerItems(models: Pickable[]) {
  return models.map((m) => ({ id: m.id, label: m.label || m.name || m.id, iconURL: m.iconURL || "", description: m.description ?? m.settings?.description ?? "" }));
}

export function savedModel<T extends { id: string; preferred?: boolean }>(feature: string, models: T[]): T | undefined {
  if (models[0]?.preferred) return models[0];
  const saved = wx.getStorageSync(KEY + feature) as string;
  return models.find((m) => m.id === saved) || models[0];
}

export function saveModel(feature: string, id: string) {
  wx.setStorageSync(KEY + feature, id);
}

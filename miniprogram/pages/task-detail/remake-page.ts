import type { Config } from "../../services/types";
import type { EditOptions } from "../../services/hot-import";
import type { RemakeEntry } from "../../services/remake-entry";
import type { Breakdown } from "../../services/hot-breakdown";
import type { TaskData } from "./index";
import type { RemakePlan, Settings, Shape } from "./remake-plan";

// Shared by the original, replacement, draft, selection and retry handlers.
export type RemakePage = {
  id: string;
  data: TaskData;
  visible: boolean;
  destroyed: boolean;
  remakeVisit: number;
  breakdown?: Breakdown | null;
  entry?: RemakeEntry;
  draftPlan?: RemakePlan;
  dirtyDraft?: boolean;
  shape?: Shape;
  sourceShape?: Shape;
  prefs?: Settings;
  editError?: string;
  editors?: EditOptions;
  editing?: boolean;
  loadingEditors?: Promise<EditOptions | undefined>;
  editorSource?: string;
  editorReadAt?: number;
  modelLoad?: number;
  remakeConfig?: Config;
  draftLoad?: number;
  reloadBreakdown?: boolean;
  activeSpec?: () => TaskData["remakeSpecs"][number] | undefined;
  selectComponent(id: string): { show(): void } | null;
  setData(data: Record<string, unknown>, done?: () => void): void;
  loadSwaps(): Promise<void>;
  refreshRemake(force?: boolean, returning?: boolean, reviewed?: string): Promise<void>;
};

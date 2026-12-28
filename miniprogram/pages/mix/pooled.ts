import { error } from "../../utils/api";
import { editorAsset } from "../../utils/editor-assets";
import type { MixEditor as Page } from "../../services/page-contracts";
import { poolState } from "./pool-state";
import { LIBRARY_KEY, openLibrary, poolOf } from "./library-data";
import { openPage } from "../../utils/navigation";
import { updatePrice } from "./price";

const off = { transcribe: false, arrange: false, trim: false };

// The library 去合成 was tapped in, as it is now.
export async function takeLibrary(page: Page & { restored: boolean }) {
  const id = wx.getStorageSync(LIBRARY_KEY) as string;
  if (!id) return;
  wx.removeStorageSync(LIBRARY_KEY);
  page.restored = true; // not to be switched to the automatic mix as it loads
  const revision = ++page.assetRevision; // an upload or a restore under way is not for this
  page.setData({ restoring: true, uploading: false, restoreError: "" });
  try {
    const library = await openLibrary(id);
    if (page.destroyed || revision !== page.assetRevision) return;
    const { data, files = [] } = library;
    page.setData({
      assets: files.map((f) => editorAsset(f.asset)),
      pool: poolOf(data),
      poolTitle: data.title,
      poolNote: `${files.length} 个素材 · ${data.slices} 段碎片`,
      auto: false, keepOriginalAudio: false, ...off,
      on: { ...page.data.on, ...off },
    });
    updatePrice(page);
  } catch (e) {
    if (!page.destroyed && revision === page.assetRevision) error(e);
  } finally {
    if (!page.destroyed && revision === page.assetRevision) page.setData({ restoring: false });
  }
}

export const poolHandlers = {
  libraries(this: Page) {
    if (this.data.planning || this.data.busy) return;
    openPage(this, { url: "/pages/mix/libraries" });
  },
  leaveLibrary(this: Page) {
    if (this.data.busy) return;
    this.assetRevision++;
    this.setData({ ...poolState, assets: [], restoring: false, restoreError: "" });
    updatePrice(this);
  },
};

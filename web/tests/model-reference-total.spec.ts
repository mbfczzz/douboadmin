import { expect, test } from "@playwright/test";
import { modelPage, openModels } from "./model-tab-fixture";
import { confirmSubmission } from "./helpers";
import type { Model, Row } from "../src/api";

// 生成能力 → 全能参考 → 参考视频总时长限制: off by default; turned on, the
// seconds are asked for and saved with it.
for (const width of [1440, 390]) {
  test(`the reference-video total is off by default and saved when turned on at ${width}px`, async ({
    page,
  }) => {
    await page.setViewportSize({ width, height: 900 });
    let row = modelPage("video").items[0] as Row<Model>;
    row.data = {
      ...row.data,
      name: "参考视频模型",
      modes: ["omni_ref"],
      referenceTypes: ["video"],
      durations: [5, 10],
      resolutions: ["720p"],
    };
    let saved: Model | undefined;
    await openModels(page, (route) =>
      route.fulfill({ json: { ...modelPage("video"), items: [row] } }),
    );
    await page.route(`**/api/admin/models/${row.id}`, (route) => {
      saved = route.request().postDataJSON().data as Model;
      row = { ...row, version: row.version + 1, data: saved };
      return route.fulfill({ json: row });
    });
    await page.getByRole("button", { name: "生成能力", exact: true }).click();
    const dialog = page.getByRole("dialog", { name: "生成能力 · 参考视频模型", exact: true });
    const toggle = dialog.getByRole("checkbox", { name: /参考视频总时长限制/ });
    await expect(toggle).not.toBeChecked();
    await expect(dialog.getByLabel("参考视频总时长上限（秒）")).toHaveCount(0);
    await toggle.check();
    await expect(dialog).toContainText("开启后，用户生成时服务端把所有参考视频的时长加起来校验");
    await dialog.getByLabel("参考视频总时长上限（秒）").fill("30");
    await page.screenshot({ path: `../.runtime/reference-total-${width}.png`, animations: "disabled" });
    await dialog.getByRole("button", { name: "保存", exact: true }).click();
    await expect(page.locator(".save-confirmation")).toContainText("参考视频总时长限制");
    await confirmSubmission(page);
    await expect(dialog).toHaveCount(0);
    expect(saved?.settings?.referenceVideoTotalEnabled).toBe(true);
    expect(saved?.settings?.referenceVideoTotalSeconds).toBe(30);
  });
}

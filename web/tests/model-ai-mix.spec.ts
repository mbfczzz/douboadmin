import { expect, test } from "@playwright/test";
import { modelPage, openModels } from "./model-tab-fixture";
import type { Model, Row } from "../src/api";

// 模型管理 → AI混剪 (rendered on this server): marked as such, its state says
// what is missing, and it is priced per second of the cut, a row per length.
for (const width of [1440, 390]) {
  test(`AI混剪 is marked, explains its state and is priced by length at ${width}px`, async ({
    page,
  }) => {
    await page.setViewportSize({ width, height: 900 });
    const row = modelPage("mix").items[0] as Row<Model>;
    row.data = {
      ...row.data,
      key: "local:mix",
      name: "AI混剪",
      kind: "mix",
      available: false,
      resolutions: ["720p", "1080p"],
      ratios: ["9:16", "16:9", "1:1"],
      durations: [10, 15, 30],
      modes: [],
      settings: {
        priceMatrix: {
          "10s": { "720p": 10, "1080p": 20 },
          "15s": { "720p": 15, "1080p": 30 },
          "30s": { "720p": 30, "1080p": 60 },
        },
      },
    };
    await openModels(page, (route) =>
      route.fulfill({ json: { ...modelPage("mix"), items: [row] } }),
    );
    const listed = page
      .locator("tbody tr, article")
      .filter({ hasText: "AI混剪" })
      .first();
    await expect(listed).toContainText("服务器剪辑");
    await expect(listed).toContainText("服务器缺少剪辑组件");
    await expect(page.getByRole("tab", { name: "混剪" })).toBeVisible();
    await page.getByRole("button", { name: "定价", exact: true }).click();
    const dialog = page.getByRole("dialog", { name: /^积分定价 ·/ });
    await expect(dialog).toContainText("积分定价（时长 × 清晰度）");
    await expect(
      dialog.getByLabel("30s 1080P 积分", { exact: true }),
    ).toHaveValue("60");
    await expect(
      dialog.getByLabel("720P 每秒积分", { exact: true }),
    ).toBeVisible();
    await expect(dialog).not.toContainText("参考视频计费");
  });
}

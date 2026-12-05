import { expect, test } from "@playwright/test";
import { mockLogin } from "./mock-login";

// 创作模板 → 生成封面: counts of placeholder covers, an image model to pick
// (live ones only), and the request that starts the pictures.
const model = (id: string, name: string, kind: string, published = true) => ({
  id, version: 1, createdAt: "2026-12-05T00:00:00Z",
  data: { id, key: id, name, kind, published, available: true, deleted: false, points: 1, creditCost: 1, recentJobs: 0, sort: 0,
    resolutions: [], ratios: [], qualities: [], modes: [], durations: [], operations: [], paramsSchema: {}, priceModifiers: {},
    referenceTypes: [], syncedAt: "", settings: {} },
});

for (const width of [1440, 390]) {
  test(`placeholder covers are drawn with the chosen image model at ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 });
    await mockLogin(page);
    await page.route("**/api/admin/models", (r) =>
      r.fulfill({ json: [model("seedream", "Seedream 5.5 官方", "image"), model("off", "未上架图片", "image", false), model("video", "视频模型", "video")] }),
    );
    await page.route("**/api/admin/templates?*", (r) => r.fulfill({ json: { items: [], total: 0, page: 1, size: 20 } }));
    const posts: unknown[] = [];
    await page.route("**/api/admin/templates/covers", (route) => {
      if (route.request().method() === "POST") {
        posts.push(route.request().postDataJSON());
        return route.fulfill({ json: { started: 50, total: 51 } });
      }
      return route.fulfill({ json: { placeholders: 51, generating: 1, failed: 2 } });
    });
    await page.goto("/#templates");
    await page.getByRole("button", { name: "生成封面", exact: true }).click();
    const dialog = page.getByRole("dialog", { name: "生成封面" });
    await expect(dialog).toContainText("临时封面 51 个：生成中 1 个，上次失败 2 个（再次生成会重试）");
    await expect(dialog).toContainText("每张按所选模型的上游价格计费，由平台承担");
    await expect(dialog.getByRole("combobox", { name: "图片模型" }).locator("option")).toHaveText(["Seedream 5.5 官方"]);
    await page.screenshot({ path: `../.runtime/template-covers-${width}.png`, animations: "disabled" });
    await dialog.getByRole("button", { name: "生成 50 张封面", exact: true }).click();
    await expect(dialog).toHaveCount(0);
    expect(posts).toEqual([{ model: "seedream" }]);
    await expect(page.getByText("已开始生成 50 张封面，完成后自动替换")).toBeVisible();
  });
}

import { expect, test } from "@playwright/test";
import { mockLogin } from "./mock-login";

for (const width of [1440, 390]) {
  test(`template categories support drag and persist at ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 });
    await mockLogin(page);
    let order = ["餐饮美食", "美容美发", "婚庆", "其他"], version = 3, writes = 0;
    await page.route("**/api/admin/models", (route) => route.fulfill({ json: [] }));
    await page.route("**/api/admin/templates?*", (route) => route.fulfill({ json: { items: [], total: 0 } }));
    await page.route("**/api/admin/templates/categories", (route) => route.fulfill({ json: order }));
    await page.route("**/api/admin/templates/categories/order", (route) => {
      if (route.request().method() === "GET") return route.fulfill({ json: { items: order, version } });
      const body = route.request().postDataJSON();
      expect(body.version).toBe(version);
      expect(body.items).toEqual(["婚庆", "餐饮美食", "美容美发", "其他"]);
      order = body.items;
      version++;
      writes++;
      return route.fulfill({ json: { items: order, version } });
    });
    await page.goto("/#templates");
    await page.getByRole("button", { name: "分类排序", exact: true }).click();
    const dialog = page.getByRole("dialog", { name: "模板分类排序", exact: true });
    await expect(dialog.locator("li")).toHaveCount(4);
    await expect(dialog.getByRole("button", { name: "保存排序", exact: true })).toBeDisabled();
    await dialog.getByRole("button", { name: "拖动 婚庆", exact: true }).dragTo(dialog.locator('[data-category="餐饮美食"]'));
    await expect(dialog.locator("li").first()).toHaveAttribute("data-category", "婚庆");
    await dialog.getByRole("button", { name: "保存排序", exact: true }).click();
    const confirm = page.getByRole("dialog", { name: "保存分类排序？", exact: true });
    await expect(confirm).toContainText("无需重新发布小程序");
    await confirm.getByRole("button", { name: "取消", exact: true }).click();
    expect(writes).toBe(0);
    await dialog.getByRole("button", { name: "保存排序", exact: true }).click();
    await confirm.getByRole("button", { name: "确认保存", exact: true }).click();
    await expect(dialog).toHaveCount(0);
    expect(writes).toBe(1);
    await page.getByRole("button", { name: "分类排序", exact: true }).click();
    await expect(dialog.locator("li").first()).toHaveAttribute("data-category", "婚庆");
    expect(await dialog.evaluate((element) => element.scrollWidth <= element.clientWidth)).toBe(true);
  });
}

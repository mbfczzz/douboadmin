import { expect, test } from "@playwright/test";
import { mockLogin } from "./mock-login";

// 创作模板 → 批量分类: guesses from each template's words, a choice where
// none fits, every change saved at once, and the tabs ordered as the list.
const row = (id: string, title: string, category: string, published = true) => ({
  id, version: 3, createdAt: "2026-12-05T00:00:00Z",
  data: { title, category, kind: "video", cover: "https://cdn.example/c.jpg", prompt: "p", description: "", published, sort: 0,
    model: "m", resolution: "720p", ratio: "9:16", duration: 15, quality: "", mode: "omni_ref", requiredImages: 1, family: "style" },
});

for (const width of [1440, 390]) {
  test(`templates are put in the new categories and the tabs ordered at ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 });
    await mockLogin(page);
    const items = [row("t1", "头疗·手法ASMR开场", "美业"), row("t2", "火锅店探店", "餐饮美食"), row("t3", "城市宣传片", "风景", false)];
    await page.route("**/api/admin/templates?*", (r) => r.fulfill({ json: { items, total: items.length, page: 1, size: 100 } }));
    const puts: { id: string; body: { version: number; data: { category: string } } }[] = [];
    await page.route("**/api/admin/templates/t*", (r) => {
      puts.push({ id: new URL(r.request().url()).pathname.split("/").pop()!, body: r.request().postDataJSON() });
      return r.fulfill({ json: {} });
    });
    let order: unknown;
    await page.route("**/api/admin/templates/categories/order", (r) => {
      if (r.request().method() === "PUT") {
        order = r.request().postDataJSON();
        return r.fulfill({ json: {} });
      }
      return r.fulfill({ json: { items: ["养生头疗", "风景", "餐饮美食"], version: 7 } }); // 风景: a save that failed
    });
    await page.goto("/#templates");
    await page.getByRole("button", { name: "批量分类", exact: true }).click();
    const dialog = page.getByRole("dialog", { name: "批量分类" });
    await expect(dialog.getByLabel("头疗·手法ASMR开场 的分类")).toHaveValue("养生头疗");
    await expect(dialog.getByLabel("火锅店探店 的分类")).toHaveValue("餐饮美食");
    await expect(dialog.getByLabel("城市宣传片 的分类")).toHaveValue("");
    await expect(dialog).toContainText("还有 1 个未选分类");
    await expect(dialog.getByRole("button", { name: "还有 1 个未选" })).toBeDisabled();
    await dialog.getByLabel("城市宣传片 的分类").selectOption("旅游景区");
    await page.screenshot({ path: `../.runtime/template-recategorize-${width}.png`, animations: "disabled" });
    await dialog.getByRole("button", { name: "保存分类", exact: true }).click();
    await page.locator('[role="dialog"].ask-dialog .modal-actions .primary').click();
    await expect(dialog).toHaveCount(0);
    expect(puts.map((p) => [p.id, p.body.version, p.body.data.category])).toEqual([["t1", 3, "养生头疗"], ["t3", 3, "旅游景区"]]);
    expect(order).toEqual({ version: 7, items: ["餐饮美食", "美容美发", "养生头疗", "减肥塑形", "私密养护", "娱乐休闲", "生鲜水果",
      "旅游景区", "鞋服箱包", "医药健康", "酒店", "母婴", "家装", "食品", "商超", "黄金珠宝", "物业", "教育培训", "宠物", "汽车", "婚庆", "风景"] });
    await expect(page.getByText("已更新 2 个模板的分类")).toBeVisible();
  });
}

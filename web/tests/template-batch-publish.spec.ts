import { expect, test } from "@playwright/test";
import { mockLogin } from "./mock-login";

const row = (id: string, title: string, published: boolean) => ({
  id,
  version: 3,
  createdAt: "2026-12-06T00:00:00Z",
  data: {
    title,
    category: "养生头疗",
    kind: "video",
    cover: "https://cdn.example/cover.jpg",
    prompt: "配方",
    description: "",
    published,
    sort: 1,
    model: "video-model",
    resolution: "720p",
    ratio: "9:16",
    duration: 15,
    quality: "",
    mode: "omni_ref",
    requiredImages: 1,
    family: "style",
  },
});

for (const width of [1440, 390]) {
  test(`batch publish keeps invalid drafts and reports them at ${width}px`, async ({
    page,
  }) => {
    await page.setViewportSize({ width, height: 900 });
    await mockLogin(page);
    const items = [
      row("published", "已上架", true),
      row("good", "可上架", false),
      row("bad", "待修正", false),
    ];
    await page.route("**/api/admin/models", (route) =>
      route.fulfill({ json: [] }),
    );
    await page.route("**/api/admin/templates/categories", (route) =>
      route.fulfill({ json: [] }),
    );
    await page.route("**/api/admin/templates?*", (route) =>
      route.fulfill({
        json: { items, total: items.length, page: 1, size: 100 },
      }),
    );
    const writes: {
      id: string;
      body: { version: number; data: { published: boolean } };
    }[] = [];
    await page.route("**/api/admin/templates/*", (route) => {
      const id = new URL(route.request().url()).pathname.split("/").pop()!;
      if (route.request().method() !== "PUT" || !["good", "bad"].includes(id))
        return route.fallback();
      writes.push({ id, body: route.request().postDataJSON() });
      return id === "bad"
        ? route.fulfill({
            status: 400,
            json: { error: "发布前请选择生成模型" },
          })
        : route.fulfill({ json: {} });
    });
    await page.goto("/#templates");
    await page.getByRole("button", { name: "批量上架", exact: true }).click();
    const confirm = page.getByRole("dialog", { name: "批量上架模板？" });
    await expect(confirm).toContainText("将尝试上架 2 个草稿");
    await confirm.getByRole("button", { name: "确认上架" }).click();
    const result = page.getByRole("dialog", { name: "批量上架结果" });
    await expect(result).toContainText("待修正：发布前请选择生成模型");
    await expect(page.getByText("成功上架 1 个，失败 1 个")).toBeVisible();
    expect(
      writes.map((write) => [
        write.id,
        write.body.version,
        write.body.data.published,
      ]),
    ).toEqual([
      ["good", 3, true],
      ["bad", 3, true],
    ]);
    await expect(
      page.getByRole("button", { name: "批量上架", exact: true }),
    ).toBeEnabled();
  });
}

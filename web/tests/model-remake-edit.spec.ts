import { expect, test } from "@playwright/test";
import { modelPage, openModels } from "./model-tab-fixture";
import { confirmSubmission } from "./helpers";
import type { Model, Row } from "../src/api";

for (const width of [1440, 390]) {
  test(`remake edit requires a deliberate opt-in and persists at ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 });
    let row = modelPage("video").items[0] as Row<Model>;
    Object.assign(row.data, {
      name: "测试视频模型", modes: ["t2v", "omni_ref"], referenceTypes: ["video", "image"],
      durations: [5, 10], resolutions: ["720p"], settings: { description: "保留原说明" },
    });
    await openModels(page, route =>
      route.fulfill({ json: { ...modelPage("video"), items: [row] } }),
    );
    await page.route(`**/api/admin/models/${row.id}`, route => {
      const { version, data } = route.request().postDataJSON();
      expect(version).toBe(row.version);
      row = { ...row, version: version + 1, data };
      return route.fulfill({ json: row });
    });
    const dialog = page.getByRole("dialog", { name: /^生成能力 ·/ });
    const toggle = dialog.getByRole("checkbox", { name: /视频编辑/ });
    const reference = dialog.getByRole("checkbox", { name: /参考复刻/ });
    for (const enabled of [true, false]) {
      await page.getByRole("button", { name: "生成能力", exact: true }).click();
      await expect(toggle).toBeChecked({ checked: !enabled });
      await expect(reference).toBeChecked({ checked: enabled });
      await toggle.setChecked(enabled);
      await expect(reference).toBeChecked({ checked: enabled });
      await reference.setChecked(!enabled);
      const preferred = dialog.getByRole("checkbox", { name: "复刻优先" });
      await expect(preferred).not.toBeChecked();
      await expect(dialog).toContainText(enabled ? "适用于编辑模式" : "适用于参考模式");
      await preferred.check();
      if (enabled) {
        await expect(dialog).toContainText("按后台显示顺序排列");
        await page.screenshot({ path: `../.runtime/remake-edit-admin-${width}.png`, animations: "disabled" });
      }
      await dialog.getByRole("button", { name: "保存", exact: true }).click();
      await expect(page.locator(".save-confirmation")).toContainText("一键复刻 · 视频编辑");
      await expect(page.locator(".save-confirmation")).toContainText("一键复刻 · 参考复刻");
      await confirmSubmission(page);
      await expect(dialog).toHaveCount(0);
      expect(row.data.settings?.remakeVideoEditEnabled).toBe(enabled);
      expect(row.data.settings?.remakeReferenceEnabled).toBe(!enabled);
      expect(row.data.settings?.remakePreferred).toBe(true);
      expect(row.data.settings?.description).toBe("保留原说明");
      await expect(page.locator(".model-display-badges").getByText("视频编辑")).toHaveCount(enabled ? 1 : 0);
      await expect(page.locator(".model-display-badges").getByText("参考复刻")).toHaveCount(enabled ? 0 : 1);
    }
  });
}

test("a model without video input cannot offer remake editing", async ({ page }) => {
  await openModels(page, route => route.fulfill({ json: modelPage("video") }));
  await page.getByRole("button", { name: "生成能力", exact: true }).click();
  await expect(page.getByRole("checkbox", { name: /视频编辑/ })).toBeDisabled();
  await expect(page.getByRole("checkbox", { name: /参考复刻/ })).toBeDisabled();
});

test("official video models can opt out of reference remakes without offering native editing", async ({ page }) => {
  const result = modelPage("video");
  Object.assign(result.items[0].data, {
    key: "arkvideo:test", modes: ["omni_ref"], referenceTypes: ["video"], durations: [10], resolutions: ["720p"],
  });
  await openModels(page, route => route.fulfill({ json: result }));
  await page.getByRole("button", { name: "生成能力", exact: true }).click();
  const reference = page.getByRole("checkbox", { name: /参考复刻/ });
  await expect(reference).toBeChecked();
  const priority = page.getByRole("checkbox", { name: "复刻优先" });
  await priority.check();
  await reference.uncheck();
  await expect(priority).not.toBeChecked();
  await expect(priority).toBeDisabled();
  await expect(reference).not.toBeChecked();
  await expect(page.getByRole("checkbox", { name: /视频编辑/ })).toHaveCount(0);
});

test("removing video input clears remake priority without changing other capabilities", async ({page}) => {
  const result = modelPage("video");
  Object.assign(result.items[0].data, {
    modes: ["omni_ref"], referenceTypes: ["video", "image"], durations:[10], resolutions:["720p"],
    settings: { remakePreferred: true },
  });
  await openModels(page, route => route.fulfill({ json:result }));
  await page.getByRole("button", { name:"生成能力", exact:true }).click();
  const priority = page.getByRole("checkbox", { name:"复刻优先" });
  await expect(priority).toBeChecked();
  await page.getByRole("checkbox", { name:/^参考视频\s*支持$/ }).uncheck();
  await expect(priority).not.toBeChecked();
  await expect(priority).toBeDisabled();
  await expect(page.getByRole("checkbox", { name:/^参考图\s*支持$/ })).toBeChecked();
});

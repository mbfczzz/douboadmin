import { expect, test } from "@playwright/test";
import { modelPage, openModels } from "./model-tab-fixture";
import { confirmSubmission } from "./helpers";
import type { Model, Row } from "../src/api";

test("video timeout is independent of estimated time and can be reset", async ({page}) => {
  let row = modelPage("video").items[0] as Row<Model>;
  row.data.settings = { ...row.data.settings, estSeconds: 90 };
  await openModels(page, route => route.fulfill({json: {...modelPage("video"), items:[row]}}));
  await page.route(`**/api/admin/models/${row.id}`, route => {
    row = {...row, version: row.version + 1, data: route.request().postDataJSON().data};
    return route.fulfill({json: row});
  });
  for (const value of [75, 0]) {
    await page.getByRole("button", {name:"基础信息",exact:true}).click();
    const dialog = page.getByRole("dialog", {name:/^基础信息 ·/});
    const input = dialog.getByLabel("任务超时（分钟）", {exact:true});
    await expect(input).toHaveValue(value ? "0" : "75");
    await input.fill(String(value));
    await dialog.getByRole("button", {name:"保存",exact:true}).click();
    await confirmSubmission(page);
    await expect(dialog).toHaveCount(0);
    expect(row.data.settings?.videoTimeoutMinutes).toBe(value);
    expect(row.data.settings?.estSeconds).toBe(90);
  }
});

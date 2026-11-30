import { expect, test } from "@playwright/test";
import { modelPage, openModels } from "./model-tab-fixture";
import { confirmSubmission } from "./helpers";
import type { Model, Row } from "../src/api";

function seedream(): Row<Model> {
  const row = modelPage("image").items[0] as Row<Model>;
  row.data = {
    ...row.data,
    key: "arkimage:doubao-seedream-5-5-261028",
    name: "Seedream 5.5 官方",
    resolutions: ["1k", "2k", "4k"],
    ratios: ["1:1", "16:9", "9:16"],
    modes: ["t2i", "i2i"],
    referenceTypes: ["image"],
    settings: {
      priceMatrix: { default: { "1k": 1.3, "2k": 2.3, "4k": 5.2 } },
      refImagePrice: 0.5,
    },
  };
  return row;
}

// The fixed 火山方舟 rows carry a system 官方 tag (not an operator badge) and
// say where they come from; a relay model does not.
test("Seedream is marked 官方 and its source says sync leaves it alone", async ({
  page,
}) => {
  const relay = modelPage("image", { name: "中转图片模型" }).items[0];
  relay.id = relay.data.id = "relay-image";
  const items = [seedream(), relay];
  await openModels(page, (route) =>
    route.fulfill({ json: { ...modelPage("image"), total: 2, items } }),
  );
  const rows = page.locator(".catalog-table tbody tr");
  await expect(rows.nth(0).locator(".official")).toHaveText("火山方舟官方");
  await expect(rows.nth(1).locator(".official")).toHaveCount(0);
  await rows.nth(0).getByRole("button", { name: "基础信息" }).click();
  const dialog = page.getByRole("dialog", { name: /^基础信息 ·/ });
  await expect(dialog.getByLabel("来源", { exact: true })).toHaveValue(
    "火山方舟官方直连，不随同步上游变化",
  );
});

// Priced per picture by resolution, plus each input picture.
test("Seedream pricing keeps the per-picture table and the reference price", async ({
  page,
}) => {
  let row = seedream();
  await openModels(page, (route) =>
    route.fulfill({ json: { ...modelPage("image"), items: [row] } }),
  );
  await page.route(`**/api/admin/models/${row.id}`, (route) => {
    row = { ...row, version: 2, data: route.request().postDataJSON().data };
    return route.fulfill({ json: row });
  });
  await page.getByRole("button", { name: "定价", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: /^积分定价 ·/ });
  await expect(dialog.getByText("每张参考图另计")).toBeVisible();
  await expect(dialog.getByText(/恢复使用基础信息中的消耗积分/)).toHaveCount(0);
  const ref = dialog.getByLabel("每张参考图积分", { exact: true });
  await expect(ref).toHaveValue("0.5");
  await ref.fill("0.8");
  await dialog.getByRole("button", { name: "保存", exact: true }).click();
  await confirmSubmission(page);
  await expect(dialog).toHaveCount(0);
  expect(row.data.settings?.refImagePrice).toBe(0.8);
  expect(row.data.settings?.priceMatrix?.default).toEqual({
    "1k": 1.3,
    "2k": 2.3,
    "4k": 5.2,
  });
});

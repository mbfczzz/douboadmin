const { test } = require("node:test");
const assert = require("node:assert/strict");
const app = require("../app.json");
const { harness } = require("./harness.cjs");

const routes = [...app.pages, ...(app.subpackages || []).flatMap((pack) => pack.pages.map((page) => pack.root + "/" + page))];
for (const route of routes) {
  test(`${route} compiles and registers a Page`, () => {
    const h = harness();
    const page = h.page(route.startsWith("pages/") ? route.split("/")[1] : "../" + route.replace(/\/index$/, ""));
    assert.ok(page.data);
  });
}

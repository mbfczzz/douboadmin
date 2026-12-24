const { test } = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");

// A <button> whose class no stylesheet of its page has comes out as WeChat's own grey and green one.
const near = (file, ref) => (ref.startsWith("/") ? ref.slice(1) : path.join(path.dirname(file), ref));
const read = (file, include) => (fs.existsSync(file) ? fs.readFileSync(file, "utf8").replace(include, (_, ref) => read(near(file, ref), include)) : "");
const styles = (page) => read(page + ".wxss", /@import\s+"([^"]+)";/g);
const template = (page) => read(page + ".wxml", /<include\s+src="([^"]+)"\s*\/>/g);

test("every class a page gives its buttons is in that page's own stylesheets", () => {
  const app = JSON.parse(fs.readFileSync("app.json", "utf8")), bare = [];
  const pages = [...app.pages, ...(app.subpackages || []).flatMap((s) => s.pages.map((p) => s.root + "/" + p))];
  for (const page of pages) {
    const css = styles("app") + styles(page);
    for (const [, given] of template(page).matchAll(/<button\b[^>]*?\sclass="([^"]*)"/g))
      for (const name of given.replace(/\{\{[^]*?\}\}/g, " ").split(/\s+/).filter(Boolean))
        if (!new RegExp(`\\.${name}(?![\\w-])`).test(css)) bare.push(page + " ." + name);
  }
  assert.deepEqual(bare, []);
});

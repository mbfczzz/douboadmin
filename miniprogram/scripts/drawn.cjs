const assert = require("node:assert/strict");
const vm = require("node:vm");
const { wxmlToJs } = require("miniprogram-compiler");

// A page as its own template draws it from its data: a test presses what a
// finger would, and the handler gets the dataset the template gives it.
function drawn(file, page) {
  const code = wxmlToJs(process.cwd(), { wxmlList: [file], wxsList: [] });
  const ctx = vm.createContext({ window: { __webview_engine_version__: 0.02 } });
  const render = vm.runInContext("(function(){" + code + "})()", ctx)(file);
  const flat = (n) => [n, ...Array.from(n.children || []).flatMap(flat)];
  const says = (n) => (typeof n === "string" ? n : Array.from(n.children || []).map(says).join("")).trim();
  const all = () => flat(render(vm.runInContext("(" + JSON.stringify(page.data) + ")", ctx))).filter((n) => n.attr);
  const handler = (n, on) => n.attr["bind" + on] || n.attr["bind:" + on] || n.attr["catch" + on];
  // What says this (its words, or what a screen reader hears), or has this ".class" or "tag".
  const find = (what, on, nth = 0) => {
    const is = (n) => what === n.tag.replace(/^wx-/, "") || (what[0] === "." ? (n.attr.class || "").split(" ").includes(what.slice(1)) : says(n) === what || n.attr.ariaLabel === what);
    const hits = all().filter((n) => (!on || handler(n, on)) && is(n));
    assert.ok(hits[nth], `nothing to ${on || "see"}: ${what} (${nth})`);
    return hits[nth];
  };
  const fire = (on, what, nth, detail) => {
    const node = find(what, on, nth), dataset = {};
    assert.ok(!node.attr.disabled, `${what} is disabled`);
    for (const [k, v] of Object.entries(node.attr)) if (k.startsWith("data-")) dataset[k.slice(5).replace(/-(\w)/g, (_, c) => c.toUpperCase())] = v;
    assert.equal(typeof page[handler(node, on)], "function", `no handler ${handler(node, on)}`);
    return page[handler(node, on)]({ type: on, currentTarget: { dataset }, detail });
  };
  return {
    find: (what, nth) => find(what, "", nth), words: () => all().filter((n) => says(n)).map(says),
    tap: (what, nth) => fire("tap", what, nth, {}),
    set: (what, value, nth) => fire("change", what, nth, { value }),
    type: (what, value, nth) => fire("input", what, nth, { value }),
  };
}

module.exports = { drawn };

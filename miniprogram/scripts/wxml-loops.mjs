import fs from "node:fs";
import path from "node:path";

// A wx:for inside another one takes over `index` and `item` unless it names
// its own (wx:for-index, wx:for-item): a button in it that is meant for the
// outer row then works on another. WeChat says nothing, so the build does.
const token = /<(\/?)([a-z][\w-]*)((?:\s+[\w:@.-]+(?:\s*=\s*(?:"[^"]*"|'[^']*'))?)*)\s*(\/?)>|([^<]+)/gi;
const attribute = /([\w:@.-]+)\s*=\s*(?:"([^"]*)"|'([^']*)')/g;
const blank = (s) => s.replace(/[^\n]/g, " ");
const names = (word, text) => new RegExp(`\\{\\{[^}]*(?<![\\w.'"])${word}(?![\\w:'"])[^}]*\\}\\}`).test(text);

export function nestedLoopErrors(root) {
  const errors = new Set();
  // open: what each tag still open starts — a loop, or nothing. An included
  // file stands inside the loops around its <include>.
  const scan = (file, open) => {
    const src = fs.readFileSync(file, "utf8").replace(/<!--[^]*?-->|<wxs\b[^>]*>[^]*?<\/wxs>/g, blank);
    for (const m of src.matchAll(token)) {
      const [all, closes, tag, attrs = "", empty, text = ""] = m;
      if (closes) {
        open.pop();
        continue;
      }
      const given = Object.fromEntries([...attrs.matchAll(attribute)].map((a) => [a[1], a[2] ?? a[3]]));
      if (!text) open.push("wx:for" in given ? { index: given["wx:for-index"] || "index", item: given["wx:for-item"] || "item" } : null);
      const uses = text || Object.entries(given).filter(([k]) => k !== "wx:for" && k !== "wx:key").map(([, v]) => v).join(" ");
      for (const name of ["index", "item"]) {
        if (open.filter((loop) => loop?.[name] === name).length < 2 || !names(name, uses)) continue;
        const line = src.slice(0, m.index + all.indexOf("{{")).split("\n").length;
        errors.add(`${path.relative(root, file).split(path.sep).join("/")}:${line}: "${name}" is the inner loop's here; name that loop's own with wx:for-${name}`);
      }
      if (tag === "include" && given.src) scan(given.src.startsWith("/") ? path.join(root, given.src) : path.resolve(path.dirname(file), given.src), open);
      if (!text && empty) open.pop();
    }
  };
  const walk = (dir) => {
    for (const e of fs.readdirSync(dir, { withFileTypes: true })) {
      if (["node_modules", "miniprogram_npm", "scripts", "typings"].includes(e.name)) continue;
      const file = path.join(dir, e.name);
      if (e.isDirectory()) walk(file);
      else if (e.name.endsWith(".wxml")) scan(file, []);
    }
  };
  walk(root);
  return [...errors];
}

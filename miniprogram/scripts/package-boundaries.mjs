import fs from "node:fs";
import path from "node:path";

// 分包 boundaries WeChat enforces at runtime: a page or module in one
// subpackage cannot require, include, @import or use a component from
// another subpackage, and the main package cannot use a subpackage's (only
// downloaded when opened). An independent subpackage cannot use the main
// package either. Type-only imports are erased, so they may cross.
export function packageBoundaryErrors(root) {
  const app = JSON.parse(fs.readFileSync(path.join(root, "app.json"), "utf8"));
  const subs = (app.subpackages || []).map((p) => ({ root: p.root.replace(/\/$/, ""), independent: !!p.independent }));
  const packOf = (file) => {
    const rel = path.relative(root, file).split(path.sep).join("/");
    return subs.filter((s) => rel.startsWith(s.root + "/")).sort((a, b) => b.root.length - a.root.length)[0];
  };
  const resolve = (from, spec, exts) => {
    const base = spec.startsWith("/") ? path.join(root, spec) : path.resolve(path.dirname(from), spec);
    for (const f of [...exts.map((e) => base + e), ...exts.map((e) => path.join(base, "index" + e))])
      if (fs.existsSync(f) && fs.statSync(f).isFile()) return f;
    return null;
  };
  const refs = (file, src) => {
    if (file.endsWith(".ts"))
      return [...src.matchAll(/^\s*(?:import|export)\s+(?!type\b)[^;]*?from\s+["'](\.{1,2}\/[^"']+|\/[^"']+)["']/gm)].map((m) => [m[1], ["", ".ts", ".js"]]);
    if (file.endsWith(".wxml"))
      return [
        ...[...src.matchAll(/<(?:include|import|wxs)\s[^>]*src=["']([^"'{}]+)["']/g)].map((m) => [m[1], ["", ".wxml", ".wxs"]]),
        // A picture from another subpackage shows only once that one is downloaded.
        ...[...src.matchAll(/<(?:image|cover-image)\s[^>]*src=["'](\/[^"'{}]+)["']/g)].map((m) => [m[1], [""]]),
      ];
    if (file.endsWith(".wxss")) return [...src.matchAll(/@import\s+["']([^"']+)["']/g)].map((m) => [m[1], ["", ".wxss"]]);
    if (file.endsWith(".json")) {
      const using = JSON.parse(src).usingComponents || {};
      return Object.values(using).filter((v) => /^[./]/.test(v)).map((v) => [v, [".json"]]);
    }
    return [];
  };
  const errors = [];
  const walk = (dir) => {
    for (const e of fs.readdirSync(dir, { withFileTypes: true })) {
      if (["node_modules", "miniprogram_npm", "scripts", "typings"].includes(e.name)) continue;
      const file = path.join(dir, e.name);
      if (e.isDirectory()) walk(file);
      else if (/\.(ts|wxml|wxss|json)$/.test(e.name) && !e.name.endsWith(".d.ts")) {
        for (const [spec, exts] of refs(file, fs.readFileSync(file, "utf8"))) {
          const target = resolve(file, spec, exts);
          if (!target) continue; // a missing file is reported by the other checks
          const from = packOf(file), to = packOf(target);
          const rel = (f) => path.relative(root, f);
          if (to && to !== from) errors.push(`${rel(file)} uses ${rel(target)} from subpackage ${to.root}: move it to the main package`);
          else if (from?.independent && !to) errors.push(`${rel(file)} (independent subpackage) uses main-package ${rel(target)}`);
        }
      }
    }
  };
  walk(root);
  return errors;
}

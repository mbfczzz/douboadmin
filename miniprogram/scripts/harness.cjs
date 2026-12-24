const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");
const ts = require(process.env.DOUBO_TYPESCRIPT_PATH || "typescript");
function harness(timers = {}) {
  const storage = new Map(),
    cache = new Map(),
    sent = [],
    nav = [];
  let loginCount = 0,
    capturedApp,
    capturedPage,
    capturedComponent;
  const ctx = { storage, sent, nav, pages: [], loginCount: () => loginCount };
  const wx = {
    getWindowInfo: () => ({ windowWidth: 390, windowHeight: 844, screenHeight: 844, statusBarHeight: 24 }),
    getMenuButtonBoundingClientRect: () => ({ left: 294, top: 30, height: 32 }),
    getStorageSync: (k) => storage.get(k),
    setStorageSync: (k, v) => storage.set(k, v),
    removeStorageSync: (k) => storage.delete(k),
    navigateTo: (o) => nav.push(o),
    showToast() {},
    showModal: async () => ({ confirm: false }), // a long message, read whole (utils/ui error)
    setBackgroundColor() {},
    stopPullDownRefresh() {},
    login: async () => ({ code: "fresh-code-" + ++loginCount }),
    request: (o) => {
      sent.push(o);
      queueMicrotask(() =>
        o.success({
          statusCode: 200,
          data: {
            token: "opaque-token",
            userId: "wx-user",
            expiresIn: 86400,
            provider: "wechat",
            isNewUser: false,
          },
        }),
      );
    },
  };
  function load(file) {
    file = path.resolve(file);
    if (cache.has(file)) return cache.get(file);
    const module = { exports: {} };
    let source = fs.readFileSync(file, "utf8");
    if (timers.productionCandidate === false && file.endsWith(path.join("miniprogram", "config.ts")))
      source = source.replace("const PRODUCTION_CANDIDATE = true", "const PRODUCTION_CANDIDATE = false");
    const compiled = ts.transpileModule(source, {
      reportDiagnostics: true,
      compilerOptions: {
        module: ts.ModuleKind.CommonJS,
        target: ts.ScriptTarget.ES2020,
      },
    });
    assert.deepEqual(
      (compiled.diagnostics || []).map((d) =>
        ts.flattenDiagnosticMessageText(d.messageText, " "),
      ),
      [],
      `${file} must compile with TypeScript ${ts.version}`,
    );
    const bootstrap = timers.legacyBuiltins ? "delete Array.prototype.flatMap; delete String.prototype.matchAll;\n" : "";
    vm.runInNewContext(
      bootstrap + compiled.outputText,
      {
        module,
        exports: module.exports,
        wx,
        Date: timers.Date || Date,
        Math,
        Promise,
        Error,
        console: timers.console || console,
        setTimeout: timers.setTimeout || setTimeout,
        clearTimeout: timers.clearTimeout || clearTimeout,
        getCurrentPages: () => ctx.pages,
        App: (o) => {
          capturedApp = o;
        },
        Page: (o) => {
          capturedPage = o;
        },
        Component: (o) => {
          capturedComponent = o;
        },
        setInterval: timers.setInterval || (() => 1),
        clearInterval: timers.clearInterval || (() => {}),
        require: (id) => load(path.resolve(path.dirname(file), id + ".ts")),
      },
      { filename: file },
    );
    if (file.endsWith(path.join("utils", "api.ts")))
      module.exports = { ...module.exports };
    cache.set(file, module.exports);
    return module.exports;
  }
  function page(name, file = "index.ts") {
    capturedPage = undefined;
    load(path.join(process.cwd(), "pages", name, file));
    assert.ok(capturedPage);
    return {
      ...capturedPage,
      data: JSON.parse(JSON.stringify(capturedPage.data)),
      selectComponent: () => null, // no child components render here
      setData(v, done) {
        for (const [k, value] of Object.entries(v)) {
          const keys = k.match(/[^.[\]]+/g);
          let at = this.data;
          for (const key of keys.slice(0, -1)) at = at[key];
          at[keys[keys.length - 1]] = value;
        }
        done?.();
      },
    };
  }
  function app() {
    capturedApp = undefined;
    load(path.join(process.cwd(), "app.ts"));
    assert.ok(capturedApp);
    return capturedApp;
  }
  function component(name) {
    capturedComponent = undefined;
    load(path.join(process.cwd(), name, "index.ts"));
    assert.ok(capturedComponent);
    return {
      ...capturedComponent.methods,
      pageLifetimes: capturedComponent.pageLifetimes || {},
      lifetimes: capturedComponent.lifetimes || {},
      observers: capturedComponent.observers || {},
      data: JSON.parse(JSON.stringify(capturedComponent.data || {})),
      setData(v, done) {
        Object.assign(this.data, v);
        done?.();
      },
    };
  }
  return {
    ...ctx,
    wx,
    app,
    page,
    component,
    service: (name) => load(path.join(process.cwd(), "services", name + ".ts")),
    api: load(path.join(process.cwd(), "utils/api.ts")),
  };
}

module.exports = { harness };

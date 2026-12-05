// Run with Node's test runner and Playwright on the module path; see README.md.
// Both Antigravity subscription proxy plugins are withdrawn for violating
// Google's Terms of Service: when /api/providers reports them in `withdrawn`,
// the Providers page renders a warning banner telling the user to remove them
// and does not offer any one-click move onto agy-cli.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");

const assets = path.resolve(__dirname, "../assets");
const withdrawn = [
  { id: "antigravity", name: "Antigravity", instead: "Gemini API key or official Antigravity" },
  { id: "agy-cli", name: "Antigravity (local agy CLI)", instead: "Gemini API key or official Antigravity" },
];

function serve(lang) {
  return async (route) => {
    const url = new URL(route.request().url());
    const json = (data) => route.fulfill({ json: data });
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"${lang}",theme:"light",web:true};` });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return json({ agents: [], profiles: [], settings: { lang, theme: "light" } });
    if (url.pathname === "/api/providers") return json({ providers: [], presets: [], excluded: [], gateway: { running: true, window: true }, plugins: [], withdrawn });
    if (url.pathname === "/api/groups") return json({ groups: [] });
    if (url.pathname.startsWith("/api/")) return json({});
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    try { await route.fulfill({ body: await fs.readFile(file), contentType }); } catch { await route.fulfill({ status: 404, body: "" }); }
  };
}

const L = {
  en: {
    suspended: "Antigravity's plugin can get your account suspended",
    why: "Proxying Antigravity subscriptions violates Google's Terms of Service",
    btn: "Remove in Plugins",
  },
  zh: {
    suspended: "Antigravity 插件可能让你的账号被封禁",
    why: "反代 Antigravity 订阅违反 Google 服务条款",
    btn: "前往插件页移除",
  },
};

const launch = (engine) => engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" });

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  for (const lang of Object.keys(L)) {
    test(`${engine} ${lang}: withdrawn Antigravity proxy plugins show a ToS warning with no move action`, async (t) => {
      const w = L[lang];
      const browser = await launch(engine);
      t.after(() => browser.close());
      const ctx = await browser.newContext({ viewport: { width: 420, height: 760 }, reducedMotion: "reduce" });
      const page = await ctx.newPage();
      page.setDefaultTimeout(5000);
      page.setDefaultNavigationTimeout(60000);
      const errors = [];
      page.on("pageerror", (e) => errors.push(e.message));
      await page.route("**/*", serve(lang));
      await page.goto("http://owl.test/?view=providers");

      const wd = page.locator("#movable .withdrawn");
      await wd.first().waitFor();
      assert.equal(await wd.count(), 2, "both withdrawn plugins should warn");
      assert.equal(await page.locator("#movable .agy-move").count(), 0, "agy-move banner must not appear");
      const text = await wd.first().innerText();
      assert.ok(text.includes(w.suspended), `missing title: ${text}`);
      assert.ok(text.includes(w.why), `missing ToS reason: ${text}`);
      assert.equal(await wd.first().locator("button.action").innerText(), w.btn);
      assert.deepEqual(errors, []);
    });
  }
}

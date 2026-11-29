// Run with Node's test runner and Playwright on the module path; see README.md.
// One menu slot: a row menu (a Quota card's ⋯, an agent row's, a model
// chip's) and an app menu (a picker held by holdMenu, the days-range menu)
// are the same menu. Opening either puts the other away, so two are never
// up together. Opened by the keyboard, a row menu was a slot of its own
// (agentMenu), and openProtoMenu closed only protoMenu: the app menu stayed,
// and both were up. Every language, Chromium and WebKit; no backend, the
// API is faked.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");

const assets = path.resolve(__dirname, "../assets");
const QUOTAS = [
  { provider: "claude", name: "Claude", icon: "claude-color", plan: "max", windows: [{ name: "5h", used: 70, resetSecs: 3 * 3600 }] },
  { provider: "opencode-zen-free", name: "OpenCode Zen", icon: "opencode", plan: "OpenCode Zen Free", windows: [] },
];

function serve(lang) {
  return async (route) => {
    const url = new URL(route.request().url());
    const json = (data) => route.fulfill({ json: data });
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"${lang}",theme:"light",web:true};` });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return json({ agents: [], clients: [], profiles: [], settings: { lang, theme: "light" }, fx: { rate: 7.2, at: new Date().toISOString() } });
    if (url.pathname === "/api/usage/quotas") return json(QUOTAS);
    if (url.pathname === "/api/usage") return json({ calls: 0, errors: 0, input: 0, output: 0, reasoning: 0, cache_read: 0, cache_write: 0, unpriced: 0, cost: 0, bucket: "day", series: [], path: "~/.config/owl/usage.jsonl", agents: [], models: [] });
    if (url.pathname === "/api/providers") return json({ providers: [], presets: [], excluded: [], models: [], gateway: { running: false } });
    if (url.pathname === "/api/sessions") return json({ sessions: [], dirs: [] });
    if (url.pathname === "/api/sessions/stats") return json({ from: "", to: "", days: [], agents: {} });
    if (url.pathname === "/api/groups") return json({ groups: [], models: [] });
    if (url.pathname.startsWith("/api/")) return json({});
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    const body = await fs.readFile(file).catch(() => null);
    await (body ? route.fulfill({ body, contentType }) : route.fulfill({ status: 404, body: "" }));
  };
}

// the keyboard's menu key sends contextmenu at the focused control, which is
// what Shift+F10 does on every engine but what Playwright can't press
const menuKey = (locator) => locator.evaluate((e) => e.dispatchEvent(new MouseEvent("contextmenu", { bubbles: true, cancelable: true })));

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  for (const lang of ["en", "zh", "zh-TW", "ja", "de"]) {
    test(`${engine} ${lang}: one menu slot, a row menu and an app menu never up together`, async (t) => {
      const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch());
      const page = await (await browser.newContext({ viewport: { width: 1200, height: 760 }, reducedMotion: "reduce" })).newPage();
      t.after(async () => {
        if (process.env.ARTIFACT_DIR) {
          await fs.mkdir(process.env.ARTIFACT_DIR, { recursive: true });
          await page.screenshot({ path: path.join(process.env.ARTIFACT_DIR, `${engine}-${lang}-one-menu.png`) });
        }
        await browser.close();
      });
      page.setDefaultTimeout(5000);
      page.setDefaultNavigationTimeout(60000);
      const errors = [];
      page.on("pageerror", (e) => errors.push(e.message));
      await page.route("**/*", serve(lang));
      await page.goto("http://owl.test/?view=usage");
      await page.locator("#subscriptionUsage .subscription-card").first().waitFor({ timeout: 20000 });
      const card = page.locator("#subscriptionUsage .subscription-card").first();
      const more = card.locator(".subscription-head .us-more");
      const days = page.locator("#period .range-opt");
      const pops = () => page.locator(".pop.row-menu, .pop.proto-menu").count();
      const rowMenus = () => page.locator(".pop.row-menu").count();
      const protoMenus = () => page.locator(".pop.proto-menu").count();
      const scrolled = () => page.evaluate(() => [window.scrollY, ...[...document.querySelectorAll("*")].filter((e) => e.scrollTop > 0).map((e) => e.className + ":" + e.scrollTop)].join(" "));

      // an app menu up: the days-range picker, in the period strip
      await days.click();
      await page.locator(".pop.proto-menu").waitFor();
      assert.equal(await pops(), 1);
      assert.equal(await days.getAttribute("aria-expanded"), "true");
      // the keyboard opens the card's row menu over it (the ⋯ has the focus,
      // Enter is its click): one menu, never two
      const at = await scrolled();
      await more.focus();
      await page.keyboard.press("Enter");
      await page.locator(".pop.row-menu").waitFor();
      assert.equal(await pops(), 1, "a row menu opened over an app menu leaves one menu");
      assert.equal(await protoMenus(), 0, "the app menu is put away");
      assert.equal(await rowMenus(), 1);
      // Escape closes it, puts the focus back on the ⋯ without scrolling the
      // page, and the picker it replaced says it is shut
      await page.keyboard.press("Escape");
      await page.locator(".pop.row-menu, .pop.proto-menu").waitFor({ state: "detached" });
      assert.equal(await pops(), 0);
      assert.equal(await more.evaluate((e) => document.activeElement === e), true, "Escape leaves the focus on the ⋯");
      assert.equal(await scrolled(), at, "Escape scrolled the page");
      assert.equal(await days.getAttribute("aria-expanded"), "false");

      // the other way: a row menu up, then the app menu, one menu again. The
      // click is the control's own, without the mousedown that would have put
      // a menu away by reaching outside it: the slot itself must do it
      await more.focus();
      await page.keyboard.press("Enter");
      await page.locator(".pop.row-menu").waitFor();
      assert.equal(await pops(), 1);
      await days.evaluate((e) => e.click());
      await page.locator(".pop.proto-menu").waitFor();
      assert.equal(await pops(), 1, "an app menu opened over a row menu leaves one menu");
      assert.equal(await rowMenus(), 0, "the row menu is put away");
      assert.equal(await protoMenus(), 1);
      await page.keyboard.press("Escape");
      await page.locator(".pop.row-menu, .pop.proto-menu").waitFor({ state: "detached" });
      assert.equal(await pops(), 0);
      assert.equal(await days.evaluate((e) => document.activeElement === e), true, "Escape leaves the focus on the picker");
      assert.equal(await days.getAttribute("aria-expanded"), "false");

      // openRowMenu puts an open app menu away by itself, not only where the
      // caller closed one first: the slot is what makes the two exclusive
      await days.click();
      await page.locator(".pop.proto-menu").waitFor();
      assert.equal(await pops(), 1);
      await page.evaluate(() => window.openRowMenu(document.querySelector("#period .range-opt"), [{ name: "x", icon: "", run() {} }]));
      await page.locator(".pop.row-menu").waitFor();
      assert.equal(await pops(), 1, "openRowMenu puts the app menu away itself");
      assert.equal(await protoMenus(), 0);
      await page.keyboard.press("Escape");
      await page.locator(".pop.row-menu, .pop.proto-menu").waitFor({ state: "detached" });
      assert.equal(await pops(), 0);

      // Tab still closes a row menu (its own key), the arrows walk it. A menu
      // key on the card opens the same menu, its anchor the card's head
      await menuKey(card);
      await page.locator(".pop.row-menu").waitFor();
      await page.keyboard.press("ArrowDown");
      assert.equal(await page.locator(".pop.row-menu .rm-item").evaluateAll((bs) => bs.indexOf(document.activeElement) >= 0), true);
      await page.keyboard.press("Tab");
      await page.locator(".pop.row-menu, .pop.proto-menu").waitFor({ state: "detached" });
      assert.equal(await pops(), 0);

      assert.deepEqual(errors, []);
    });
  }
}
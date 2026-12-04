// Run with Node's test runner and Playwright on the module path; see README.md.
// The header's tabs have one thumb that glides to the open tab. A page with
// no tab of its own (Settings) has nothing for it to sit under; it was left
// where the last tab was, unseen, and its place still counted in the nav:
// narrow the window there and it stuck out, the nav's scrollWidth past its
// clientWidth (issue #43). It is parked at no width now, and placed again
// when a tab is opened at the narrow width. Chromium and WebKit, five
// languages; no backend, the API is faked here.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");

const assets = process.env.OWL_GUI_ASSETS ? path.resolve(process.env.OWL_GUI_ASSETS) : path.resolve(__dirname, "../assets");

function serve(lang) {
  const state = { agents: [], profiles: [], settings: { lang, theme: "light" } };
  return async (route) => {
    const req = route.request(), url = new URL(req.url());
    const json = (data) => route.fulfill({ json: data });
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"${lang}",theme:"light",web:false};` });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return json(state);
    if (url.pathname === "/api/settings") { if (req.method() === "POST") Object.assign(state.settings, req.postDataJSON()); return json(state.settings); }
    if (url.pathname === "/api/providers") return json({ providers: [], presets: [], excluded: [], gateway: { running: true, window: true } });
    if (url.pathname === "/api/groups") return json({ groups: [], models: [] });
    if (url.pathname === "/api/plugins") return json({ plugins: [] });
    if (url.pathname.startsWith("/api/")) return json({});
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    await route.fulfill({ body: await fs.readFile(file), contentType });
  };
}

const settled = (page) => page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))));
const navBox = (page) => page.evaluate(() => {
  const nav = document.querySelector("#nav"), th = nav.querySelector(":scope > .thumb");
  const nb = nav.getBoundingClientRect(), tb = th?.getBoundingClientRect();
  const on = nav.querySelector("button[data-view].on");
  const ob = on?.getBoundingClientRect();
  return { scrollWidth: nav.scrollWidth, clientWidth: nav.clientWidth, right: nb.right,
    thumb: tb && { left: tb.left, width: tb.width, right: tb.right, opacity: getComputedStyle(th).opacity },
    on: ob && { left: ob.left, width: ob.width } };
});

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  test(engine + ": the tab slider keeps no room on a page with no tab, and is placed again", async (t) => {
    const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
    t.after(() => browser.close());
    for (const lang of ["en", "zh", "zh-TW", "ja", "de"]) {
      await t.test(lang, async () => {
        const context = await browser.newContext({ viewport: { width: 1000, height: 760 }, reducedMotion: "reduce" });
        const errors = [];
        const page = await context.newPage();
        page.setDefaultTimeout(5000);
        page.setDefaultNavigationTimeout(60000);
        page.on("pageerror", (e) => { if (!/ResizeObserver loop completed/.test(e.message)) errors.push(e.message); });
        await page.route("**/*", serve(lang));
        await page.goto("http://owl.test/");
        await page.waitForSelector("#nav button[data-view].on");
        // the far-right tab the header shows at this width: its place is the
        // one the thumb would keep when Settings has none
        const tabs = page.locator("#nav button[data-view]:visible");
        const tab = tabs.last();
        const view = await tab.getAttribute("data-view");
        await tab.click();
        await page.waitForSelector(`#nav button[data-view="${view}"].on`);
        await page.waitForTimeout(400);
        let m = await navBox(page);
        assert.equal(m.thumb.opacity, "1");
        assert(Math.abs(m.thumb.left - m.on.left) < 1 && Math.abs(m.thumb.width - m.on.width) < 1, "the thumb sits under the open tab");
        // Settings has no tab: the thumb parks, and a narrow window then
        // finds no room of its in the nav
        await page.locator("#prefs").click();
        await page.waitForFunction(() => !document.querySelector("#view-settings").hidden);
        await page.setViewportSize({ width: 560, height: 760 });
        await settled(page);
        await page.waitForTimeout(150);
        m = await navBox(page);
        assert.equal(m.thumb.opacity, "0");
        assert(m.scrollWidth <= m.clientWidth + 1, `the nav overflows with the parked slider: ${JSON.stringify(m)}`);
        assert(m.thumb.width < 1 && m.thumb.right <= m.right + 0.5, `the parked slider keeps room: ${JSON.stringify(m)}`);
        // a tab opened at this width gets the thumb again, and a resize
        // after it keeps the thumb on it
        await page.locator('#nav button[data-view="agents"]').click();
        await page.waitForSelector('#nav button[data-view="agents"].on');
        await page.waitForTimeout(400);
        m = await navBox(page);
        assert.equal(m.thumb.opacity, "1");
        assert(Math.abs(m.thumb.left - m.on.left) < 1 && Math.abs(m.thumb.width - m.on.width) < 1, `the thumb came back to the tab: ${JSON.stringify(m)}`);
        await page.setViewportSize({ width: 900, height: 760 });
        await settled(page);
        await page.waitForTimeout(150);
        m = await navBox(page);
        assert(Math.abs(m.thumb.left - m.on.left) < 1 && Math.abs(m.thumb.width - m.on.width) < 1, `the thumb follows its tab on a resize: ${JSON.stringify(m)}`);
        await context.close();
        assert.deepEqual(errors, []);
      });
    }
  });
}
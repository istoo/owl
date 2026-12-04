// Run with Node's test runner and Playwright on the module path; see README.md.
// An effort slider open on an agent's field marks the field drawn in its
// place after the row is drawn again, and a drag back still saves while the
// first answer is on its way. The picker holds the control it opened on;
// the row is drawn again here under it (a clone, as a draw replaces it),
// and the picker's field is the state's, whose value is still the old one.
// Chromium and WebKit, English. The API is faked.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");

const assets = path.resolve(__dirname, "../assets");
const row = '.row.agent[data-id="codex"]';
const field = `${row} .ag-exp [data-key="effort"]`;

function fixtures() {
  const model = [{ value: "owl/codex/gpt-5.5", ref: "codex/gpt-5.5", label: "GPT-5.5", group: "ChatGPT" }];
  const effort = ["low", "medium", "high"].map((v) => ({ value: v, label: v }));
  return {
    agents: [{ id: "codex", name: "Codex", path: "/test/codex", wired: true, fields: [
      { key: "model", label: "model", value: "owl/codex/gpt-5.5", options: model },
      { key: "effort", label: "effort", value: "medium", options: effort },
    ] }],
    providers: { providers: [], presets: [], excluded: [], gateway: { running: true, window: true } },
  };
}

function server(posts, gate) {
  const { agents, providers } = fixtures();
  const state = () => ({ agents, profiles: [], settings: { lang: "en", theme: "light" } });
  return async (route) => {
    const req = route.request(), url = new URL(req.url());
    const json = (data) => route.fulfill({ json: data });
    // the rows are the page's; agentlive must not draw them under the test
    if (url.pathname === "/agentlive.js") return route.fulfill({ contentType: "text/javascript", body: "export function start() {}" });
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: 'window.bootPrefs = {lang:"en",theme:"light",web:true};' });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (req.method() === "POST" && url.pathname === "/api/set") {
      const body = req.postDataJSON();
      posts.push(body);
      // held, as a slow answer is: the field's own mark is read before it
      if (gate.hold) await new Promise((r) => gate.waiters.push(r));
      const f = agents[0].fields.find((x) => x.key === body.field);
      if (f) f.value = body.value;
      return json(state());
    }
    if (req.method() === "POST" && url.pathname.startsWith("/api/")) return json({});
    if (url.pathname === "/api/state") return json(state());
    if (url.pathname === "/api/providers") return json(providers);
    if (url.pathname.startsWith("/api/")) return json({});
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    await route.fulfill({ body: await fs.readFile(file), contentType });
  };
}

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  test(engine + ": an effort picked on a field drawn again marks it, and a drag back saves", async (t) => {
    const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
    t.after(() => browser.close());
    const errors = [], posts = [], gate = { hold: true, waiters: [] };
    const page = await (await browser.newContext({ viewport: { width: 1100, height: 700 }, reducedMotion: "reduce" })).newPage();
    page.setDefaultTimeout(5000);
    page.setDefaultNavigationTimeout(60000);
    page.on("pageerror", (e) => errors.push(e.message));
    await page.route("**/*", server(posts, gate));
    await page.goto("http://owl.test/?view=agents");
    await page.locator(row).waitFor();
    await page.locator(`${row} .ag-link`).click();
    await page.locator(`${row} .ag-exp`).waitFor();
    await page.locator(field).click();
    await page.locator("#effortControl:not([hidden])").waitFor();

    // a state answer with the same value replaces the state's field objects,
    // then the row is drawn again under the open picker: the control it
    // opened on leaves the page, and the one drawn in its place is found by
    // pickAnchorNow, whose field is the new state's, still at the old value
    const was = await page.locator(field).elementHandle();
    await page.evaluate((sel) => {
      state = { ...state, agents: state.agents.map((a) => ({ ...a, fields: a.fields.map((f) => ({ ...f, options: (f.options || []).map((o) => ({ ...o })) })) })) };
      const el = document.querySelector(sel);
      el.replaceWith(el.cloneNode(true));
    }, row);
    assert(!(await was.evaluate((e) => e.isConnected)), "the control the picker opened on left the page");

    const lit = () => page.locator(`${field} .effort-ic rect[opacity="1"]`).count();
    const words = () => page.locator(`${field} .v`).textContent();
    const drag = (v) => page.locator("#effortRange").evaluate((r, v) => {
      r.value = String(v);
      r.dispatchEvent(new Event("input", { bubbles: true }));
      r.dispatchEvent(new Event("change", { bubbles: true }));
    }, v);

    // high: the field drawn again carries the new level, in its words and
    // in its bars (four lit of four, where medium is three)
    await drag(3);
    assert.equal(await words(), "high", "the field drawn again says the new effort");
    assert.equal(await lit(), 4, "the field drawn again lights the new effort");

    // the first answer is in, and the page has not drawn the rows again:
    // the picker must know it asked for high, or the drag back to medium is
    // taken as the value it already had and nothing is saved
    gate.waiters.shift()();
    await page.waitForFunction(() => document.querySelector("#status")?.textContent);
    await drag(2);
    for (let i = 0; i < 60 && posts.length < 2; i++) await page.waitForTimeout(50);
    assert.deepEqual(posts.map((b) => b.value), ["high", "medium"], "the drag back saves");
    gate.hold = false;
    for (const r of gate.waiters.splice(0)) r();
    await page.waitForTimeout(300);
    assert.equal(await words(), "medium");
    assert.equal(await lit(), 3);
    assert.deepEqual(errors, []);
  });
}
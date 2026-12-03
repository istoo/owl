// A page's own uncaught error and unhandled rejection go to owl's log
// (POST /api/page-error), so a report of "it broke" has a line to read:
// the WebView's console is not a file a user can send. Only the window's
// own errors are sent — a resource that failed to load is the page's own
// business — one report for a place, and ten in a minute. A page that
// loaded cleanly sends nothing, which the other GUI tests' request counts
// rely on.
const assert = require("node:assert/strict");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");
const { fixture } = require("./fixtures/caller-keys.cjs");

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  test(`${engine}: a page's uncaught errors reach owl's log, once each and at most ten a minute`, async (t) => {
    const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
    t.after(() => browser.close());
    const page = await (await browser.newContext({ viewport: { width: 1100, height: 800 }, reducedMotion: "reduce" })).newPage();
    page.setDefaultTimeout(6000);
    page.setDefaultNavigationTimeout(60000);
    const reports = [];
    const base = fixture("en", "light", []);
    await page.route("**/*", (route, req) => {
      const url = new URL(req.url());
      if (url.pathname === "/api/page-error") {
        reports.push(req.postDataJSON());
        return route.fulfill({ status: 204 });
      }
      if (url.pathname === "/missing-probe.png") return route.fulfill({ status: 404, body: "" });
      if (url.pathname === "/probe-throw.js") return route.fulfill({ contentType: "text/javascript", body: `throw new Error("probe asset");` });
      return base(route);
    });
    await page.goto("http://owl.test/");
    await page.waitForSelector("#nav button.on, #prefs.on");

    // a page that loaded sends nothing
    assert.equal(reports.length, 0, "a page that loaded posts no error");

    // an image that failed is not the window's error: the page handles it
    await page.evaluate(() => new Promise((resolve) => {
      const img = new Image();
      img.onerror = () => resolve();
      img.onload = () => resolve();
      img.src = "/missing-probe.png";
    }));
    assert.equal(reports.length, 0, "a resource that failed to load is reported");

    // an error thrown by an asset names the asset, not the whole URL
    const fromAsset = page.waitForResponse((r) => r.url().includes("/api/page-error"));
    await page.evaluate(() => new Promise((resolve) => {
      const s = document.createElement("script");
      s.src = "/probe-throw.js?x=1";
      s.onload = s.onerror = resolve;
      document.head.append(s);
    }));
    await fromAsset;
    assert.equal(reports.length, 1);
    assert.equal(reports[0].message, "probe asset");
    assert.equal(reports[0].source, "probe-throw.js", "the source is the asset's name alone");

    // an uncaught exception, with where it happened
    const first = page.waitForResponse((r) => r.url().includes("/api/page-error"));
    await page.evaluate(() => {
      window.probeFailure = () => { throw new Error("probe failure"); };
      setTimeout(window.probeFailure, 0);
    });
    await first;
    assert.equal(reports.length, 2);
    assert.equal(reports[1].kind, "error");
    assert.match(reports[1].message, /probe failure/);
    assert.equal(typeof reports[1].source, "string");
    assert.equal(/[?#]/.test(reports[1].source), false, "the source keeps no query");
    assert.equal(typeof reports[1].line, "number");
    assert.equal(typeof reports[1].col, "number");

    // the same place again is not reported again, for this page's life
    await page.evaluate(() => new Promise((resolve) => {
      setTimeout(() => { setTimeout(window.probeFailure, 0); resolve(); }, 0);
    }));
    await page.waitForTimeout(150);
    assert.equal(reports.length, 2, "the same error was reported twice");

    // an unhandled rejection
    const rejected = page.waitForResponse((r) => r.url().includes("/api/page-error"));
    await page.evaluate(() => { Promise.reject(new Error("probe rejection")); });
    await rejected;
    assert.equal(reports.length, 3);
    assert.equal(reports[2].kind, "rejection");
    assert.match(reports[2].message, /probe rejection/);

    // ten a minute: three are in, so seven more of twenty distinct ones
    await page.evaluate(() => {
      for (let i = 0; i < 20; i++) setTimeout(() => { throw new Error("probe mass " + i); }, 0);
    });
    const until = Date.now() + 5000;
    while (reports.length < 10 && Date.now() < until) await page.waitForTimeout(50);
    await page.waitForTimeout(300);
    assert.equal(reports.length, 10, "the minute's ten reports were not held to");
  });
}
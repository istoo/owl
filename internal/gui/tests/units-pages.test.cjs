// Run with Node's test runner and Playwright on the module path; see README.md.
// K / M / B is the app's one way to shorten a count (fmtN), and a Chinese
// reader who picks 万 / 亿 in Settings (chineseUnits) gets 万 / 亿 wherever
// a count is shown. The Routing page's tokens, the Plugins page's weekly
// downloads and stars, the Library's RTK savings and market installs, and
// the Context card's "used of window" used to shorten their own way, each
// saying k or K and its own decimals, and ignored the setting (P8). They
// all go through fmtN now. With chineseUnits on, zh says 万; with it off,
// zh says K / M / B as the rest of the app does. Chromium and WebKit; the
// API is faked, and no live config is read.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");
const { navTo } = require("./reader.cjs");

const assets = path.resolve(__dirname, "../assets");
const now = new Date();
const ago = (m) => new Date(now.getTime() - m * 60000).toISOString();
const HOME = "/Users/tester";

const seat = { id: "codex:a", provider: "codex", name: "Codex", who: "ann@example.com", kind: "account", agent: "codex", model: "gpt-6.1-sol" };
// one request of 123,000 tokens: 12.3 万 in Chinese units, 123K in K / M / B
const trace = {
  mine: true, now: now.toISOString(), seq: 1, totals: { requests: 1, rerouted: 0, errors: 0 },
  routes: [{
    id: 1, seq: 1, time: ago(1), agent: "codex", model: "gpt-6.1-sol", provider: "codex", effort: "low", order: [seat],
    tries: [{ id: seat.id, model: seat.model, start: ago(1), effort: "low", done: true, status: 200, ms: 1200 }],
    done: true, status: 200, ms: 1200, ttft: 600, tokens: 123000,
  }],
};

// a plugin on npm with 48,213 downloads a week and 25,000 stars
const listing = {
  package: "opencode-copilot-auth", name: "GitHub Copilot", icon: "githubcopilot", providers: ["github-copilot"],
  summary: { en: "Your GitHub Copilot plan.", zh: "你的 GitHub Copilot 套餐。" },
  github: { repo: "sst/opencode-copilot-auth", url: "https://github.com/sst/opencode-copilot-auth", owner: "thdxr", stars: 25000 },
  npm: { version: "0.0.9", weekly: 48213, publisher: "thdxr", license: "MIT", repository: "https://github.com/sst/opencode-copilot-auth" },
};

const agent = (id, name) => ({ id, name, icon: "", skills: `${HOME}/.${id}/skills`, mcp: `${HOME}/.${id}/mcp.json` });
const libView = () => ({
  dir: `${HOME}/.owl/library`, backups: `${HOME}/.owl/backups`, home: HOME,
  agents: [agent("codex", "Codex")], instructions: { agents: [], sets: [] },
  foundServers: [], projects: [], foundSkills: [], skills: [], servers: [],
});

// a request of 21,400 tokens in a 272,000-token window: 2.1 万 of 27.2 万,
// or 21.4K of 272K
const prompt = {
  window: 272000, tokens: 21400, counted: true, turns: 3,
  parts: [
    { kind: "system", tokens: 9000, items: [{ name: "prompt", tokens: 9000 }] },
    { kind: "chat", tokens: 12400, items: [{ name: "turn", tag: "turns", n: 3, tokens: 12400 }] },
  ],
};
const contextData = {
  days: 7,
  agents: [{ agent: "codex", requests: 1, sessions: 1, errors: 0, calls: 1, median: 21400, p90: 21400, baseline: 9000, window: 272000, cache: 0.5, growth: 0, peakFill: 0.08, compacts: 0,
    shares: { system: 0.4, chat: 0.6 }, mcp: 0, score: 80, scores: [], tags: [], models: ["gpt-5.6"], latestId: 1, latestTime: ago(4) }],
  sessions: [{ agent: "codex", key: "01a117b1-aecd-76e2-9b2f-3c1d", title: "Fix checkout", model: "gpt-5.6", first: ago(12), last: ago(4), requests: 1, peak: 21400, window: 272000,
    latest: prompt, latestId: 1, points: [{ id: 1, time: ago(4), tokens: 21400 }] }],
};

function serve(store) {
  return async (route) => {
    const url = new URL(route.request().url());
    const json = (data) => route.fulfill({ json: data });
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"zh",theme:"light",web:true};` });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return json({ agents: [agent("codex", "Codex")], profiles: [], settings: store.settings });
    if (url.pathname === "/api/settings") return json(store.settings);
    if (url.pathname === "/api/gateway/trace") {
      if (url.searchParams.get("wait")) await new Promise((r) => setTimeout(r, 20e3));
      return json(trace);
    }
    if (url.pathname === "/api/gateway/history") return json({ cut: false, days: [], routes: [] });
    if (url.pathname === "/api/groups") return json({ groups: [], models: [] });
    if (url.pathname === "/api/providers") return json({ providers: [], presets: [], excluded: [], gateway: { running: true, window: true }, plugins: [] });
    if (url.pathname === "/api/plugins/market") return json({ listings: [listing], state: { bun: true, bunVersion: "1.3.0", plugins: [] } });
    if (url.pathname === "/api/plugins/listings") return json({ listings: [listing] });
    if (url.pathname === "/api/plugins/search") return json({ hits: [{ package: listing.package, version: "0.0.9" }] });
    if (url.pathname === "/api/plugins/page") return json({ readme: "# GitHub Copilot\n", updated: now.toISOString() });
    if (url.pathname === "/api/plugins") return json({ bun: true, bunVersion: "1.3.0", plugins: [] });
    if (url.pathname === "/api/library") return json(libView());
    if (url.pathname === "/api/library/rtk") return json({ path: `${HOME}/.local/bin/rtk`, version: "0.51.0", url: "https://www.rtk-ai.app",
      agents: [{ id: "codex", name: "Codex", icon: "", on: true }], gain: { commands: 42, input: 900000, saved: 123000, pct: 86.3 } });
    if (url.pathname === "/api/library/market/skills") return json({ items: [{ id: "acme/skills/pdf", name: "pdf", source: "acme/skills", skillId: "pdf", installs: 12300, description: "PDFs" }] });
    if (url.pathname === "/api/library/market/servers") return json({ items: [] });
    if (url.pathname === "/api/library/market/about") return json({});
    if (url.pathname === "/api/context") return json(contextData);
    if (url.pathname === "/api/usage/quotas") return json([]);
    if (url.pathname === "/api/usage") return json({ calls: 0, errors: 0, input: 0, output: 0, cache_read: 0, cache_write: 0, reasoning: 0, unpriced: 0, cost: 0, bucket: "hour", series: [], agents: [], models: [] });
    if (url.pathname === "/api/usage/requests") return json({ period: "today", rows: [], offset: 0, total: 0, calls: 0, errors: 0, input: 0, output: 0, cache_read: 0, cache_write: 0, reasoning: 0, cost: 0, unpriced: 0, bucket: "hour", series: [], by: { provider: [], agent: [], model: [] } });
    if (url.pathname === "/api/sessions") return json({ sessions: [], dirs: [] });
    if (url.pathname.startsWith("/api/")) return json({});
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    await route.fulfill({ body: await fs.readFile(file).catch(() => ""), contentType, status: 200 });
  };
}

// the counts each page shows, with the units on (万) or off (K/M/B)
const want = (wan) => ({
  routing: wan ? "12.3 万" : "123K",
  stars: wan ? "2.5 万" : "25.0K",
  week: wan ? "4.8 万/周" : "48.2K/周",
  saved: wan ? "12.3 万" : "123K",
  installs: wan ? "1.2 万" : "12.3K",
  used: wan ? "2.1 万" : "21.4K",
  window: wan ? "/ 27.2 万 token" : "/ 272K token",
});

async function counts(page, wan) {
  const w = want(wan);

  // Routing: a request's tokens
  await navTo(page, "routing");
  const tokens = page.locator(".rt-req .rt-metric.tokens .v").first();
  await tokens.waitFor();
  assert.equal((await tokens.textContent()).trim(), w.routing, "Routing's tokens");

  // Plugins: a card's stars and weekly downloads
  await navTo(page, "plugins");
  await page.locator("#view-plugins .pm-find input").fill("copilot");
  const card = page.locator('#view-plugins .pm-card[data-pkg="' + listing.package + '"]');
  await card.locator(".pm-dl").nth(1).waitFor();
  assert.equal((await card.locator(".pm-dl").nth(0).innerText()).trim(), w.stars, "Plugins' stars");
  assert.equal((await card.locator(".pm-dl").nth(1).innerText()).trim(), w.week, "Plugins' weekly downloads");

  // Library: RTK's savings, then the market's installs
  await navTo(page, "library");
  await page.locator(':is(.lib-tabs button, .nav-s):visible', { hasText: "RTK" }).click();
  const gain = page.locator("#view-library .lib-rtk-gain");
  await gain.waitFor();
  await page.waitForFunction((s) => document.querySelector("#view-library .lib-rtk-gain")?.textContent.includes(s), w.saved);
  assert((await gain.textContent()).includes(w.saved), "Library's RTK savings: " + (await gain.textContent()));
  await page.locator(':is(.lib-tabs button, .nav-s):visible', { hasText: "技能" }).click();
  const installs = page.locator('#view-library .mk-card[data-id="acme/skills/pdf"] .mk-installs span');
  await installs.waitFor();
  assert.equal((await installs.textContent()).trim(), w.installs, "the market's installs");

  // Context: the used and window counts
  await navTo(page, "usage");
  await page.locator(":is(#usageTab .opt, .nav-s):visible").nth(3).click();
  const row = page.locator(".ctx-sess-row", { hasText: "Fix checkout" });
  await row.waitFor();
  await row.click();
  const big = page.locator(".ctx-sess.open .ctx-card .ctx-big").first();
  await big.locator("b").waitFor();
  assert.equal((await big.locator("b").textContent()).trim(), w.used, "the Context card's used tokens");
  assert.equal((await big.locator("span").first().textContent()).trim(), w.window, "the Context card's window");
  // a part's share of the window is a fraction of the request's count, and
  // an item can have none: the Context page's counts are whole and never
  // negative, as its own formatter had them (fmtN prints a count under 1000
  // as it is given)
  const odd = await page.evaluate(() => [512.333, 999.4, undefined, -3, null].map((n) => window.ctxFmt(n)));
  assert.deepEqual(odd, ["512", "999", "0", "0", "0"], "the Context page's counts of a fraction, none and less than none");
}

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  test(engine + ": Routing, Plugins, Library and Context counts follow Settings' 万/亿", async (t) => {
    const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
    t.after(() => browser.close());
    const ctx = await browser.newContext({ viewport: { width: 1000, height: 800 }, reducedMotion: "reduce" });
    t.after(() => ctx.close());
    const errors = [];
    const store = { settings: { lang: "zh", theme: "light", chineseUnits: true } };
    // a document of its own each way: a plugin's page drawn once keeps its
    // numbers, as it does in the app until it is opened again
    const phase = async (on) => {
      store.settings.chineseUnits = on;
      const page = await ctx.newPage();
      page.setDefaultTimeout(5000);
      page.setDefaultNavigationTimeout(60000);
      page.on("pageerror", (e) => errors.push(e.message));
      await page.route("**/*", serve(store));
      await page.goto("http://owl.test/");
      await page.waitForFunction(() => typeof applyPrefs === "function" && document.querySelector("#nav"));
      await page.evaluate((on) => applyPrefs({ lang: "zh", theme: "light", chineseUnits: on }), on);
      await counts(page, on);
      await page.close();
    };
    await phase(true);
    await phase(false);

    assert.deepEqual(errors, []);
  });
}
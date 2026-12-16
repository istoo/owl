// Run with Node's test runner and Playwright on the module path; see README.md.
// Regression guard for dark-mode --faint contrast, light-mode --green/--red
// contrast, and icon-only button accessible names.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");

const assets = path.resolve(__dirname, "../assets");

function server(lang, theme) {
  return async (route) => {
    const url = new URL(route.request().url());
    const json = (data) => route.fulfill({ json: data });
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"${lang}",theme:"${theme}",web:false};` });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return json({ agents: [], profiles: [], settings: { lang, theme } });
    if (url.pathname === "/api/providers") return json({ providers: [], presets: [], excluded: [], gateway: { running: true, window: true } });
    if (url.pathname === "/api/groups") return json({ groups: [] });
    if (url.pathname === "/api/plugins") return json({ plugins: [] });
    if (url.pathname.startsWith("/api/")) return json({});
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    await route.fulfill({ body: await fs.readFile(file), contentType });
  };
}

const rgb = (s, under = [255, 255, 255]) => {
  const sm = s.match(/color\(srgb\s+([\d.]+)\s+([\d.]+)\s+([\d.]+)(?:\s*\/\s*([\d.]+))?\)/);
  if (sm) {
    const c = sm.slice(1, 4).map((v) => Number(v) * 255);
    const a = sm[4] == null ? 1 : Number(sm[4]);
    return c.map((v, i) => v * a + under[i] * (1 - a));
  }
  const m = s.match(/rgba?\(([\d.]+)[, ]+([\d.]+)[, ]+([\d.]+)(?:[, /]+([\d.]+))?\)/);
  assert.ok(m, `not a colour: ${s}`);
  const c = m.slice(1, 4).map(Number);
  const a = m[4] == null ? 1 : Number(m[4]);
  return c.map((v, i) => v * a + under[i] * (1 - a));
};
const lum = ([r, g, b]) => [r, g, b].map((v) => {
  v /= 255;
  return v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4;
}).reduce((y, v, i) => y + v * [0.2126, 0.7152, 0.0722][i], 0);
const ratio = (a, b) => {
  const x = lum(a), y = lum(b);
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
};

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  test(`${engine}: dark --faint, light --green/--red meet 4.5:1 and header icon buttons carry aria-label`, async (t) => {
    const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
    t.after(() => browser.close());

    const darkCtx = await browser.newContext({ viewport: { width: 1100, height: 800 }, colorScheme: "dark", reducedMotion: "reduce" });
    const darkPage = await darkCtx.newPage();
    darkPage.setDefaultTimeout(5000);
    await darkPage.route("**/*", server("zh", "dark"));
    await darkPage.goto("http://owl.test/");
    await darkPage.locator("#nav").waitFor();

    const darkPairs = await darkPage.evaluate(() => {
      const box = document.createElement("span");
      box.style.position = "fixed";
      box.style.left = "-100px";
      document.body.append(box);
      const pair = (token, ground, label) => {
        box.style.color = `var(${token})`;
        box.style.background = `var(${ground})`;
        const cs = getComputedStyle(box);
        return [label || `${token} on ${ground}`, cs.color, cs.backgroundColor];
      };
      const out = [
        pair("--faint", "--bg"),
        pair("--faint", "--card"),
        pair("--muted", "--bg"),
        pair("--muted", "--card"),
      ];
      document.body.classList.add("panel");
      out.push(pair("--faint", "--card", "panel --faint on --card"));
      document.body.classList.remove("panel");
      box.remove();
      return out;
    });
    for (const [name, fg, bg] of darkPairs) {
      const c = ratio(rgb(fg), rgb(bg));
      assert.ok(c >= 4.5, `dark ${name}: ${c.toFixed(2)}:1 (${fg} on ${bg})`);
    }

    const labels = await darkPage.evaluate(() =>
      ["#updateHide", "#sync", "#prefs"].map((sel) => {
        const el = document.querySelector(sel);
        return [sel, el?.getAttribute("aria-label") || ""];
      }),
    );
    for (const [sel, label] of labels) {
      assert.ok(label.length > 0, `${sel} must have a non-empty aria-label`);
    }
    assert.equal(labels.find(([s]) => s === "#prefs")[1], "设置");
    // Every remaining icon-only header button with data-tt must have an aria-label.
    const missing = await darkPage.evaluate(() =>
      [...document.querySelectorAll("header.top button[data-tt]")]
        .filter((b) => !b.getAttribute("aria-label"))
        .map((b) => b.id || b.className),
    );
    assert.deepEqual(missing, [], `header icon buttons missing aria-label: ${missing.join(", ")}`);

    // Tray panel mode keeps #open and must give it a translated aria-label.
    const panelPage = await darkCtx.newPage();
    panelPage.setDefaultTimeout(5000);
    await panelPage.route("**/*", server("zh", "dark"));
    await panelPage.goto("http://owl.test/?mode=panel");
    await panelPage.locator("#open").waitFor();
    const openLabel = await panelPage.locator("#open").getAttribute("aria-label");
    assert.ok(openLabel && openLabel.length > 0, "#open in panel mode must have a non-empty aria-label");
    await darkCtx.close();

    const lightCtx = await browser.newContext({ viewport: { width: 1100, height: 800 }, colorScheme: "light", reducedMotion: "reduce" });
    const lightPage = await lightCtx.newPage();
    lightPage.setDefaultTimeout(5000);
    await lightPage.route("**/*", server("en", "light"));
    await lightPage.goto("http://owl.test/");
    await lightPage.locator("#nav").waitFor();

    const lightPairs = await lightPage.evaluate(() => {
      const box = document.createElement("span");
      box.style.position = "fixed";
      box.style.left = "-100px";
      document.body.append(box);
      const pair = (token, ground) => {
        box.style.color = `var(${token})`;
        box.style.background = `var(${ground})`;
        const cs = getComputedStyle(box);
        return [`${token} on ${ground}`, cs.color, cs.backgroundColor];
      };
      const out = [
        pair("--green", "--card"),
        pair("--green", "--bg"),
        pair("--green", "--green-soft"),
        pair("--red", "--card"),
        pair("--red", "--bg"),
        pair("--red", "--red-soft"),
      ];
      box.remove();
      return out;
    });
    for (const [name, fg, bg] of lightPairs) {
      const c = ratio(rgb(fg), rgb(bg));
      assert.ok(c >= 4.5, `light ${name}: ${c.toFixed(2)}:1 (${fg} on ${bg})`);
    }

    // Context Map light-mode tile label & value must stay >= 4.5:1 on every palette hue.
    const ctxTilePairs = await lightPage.evaluate(() => {
      const map = document.createElement("div");
      map.className = "ctx-map";
      map.style.position = "fixed";
      map.style.left = "-9999px";
      const out = [];
      for (const cls of ["k-system", "k-tools", "k-skills", "k-memory", "k-files", "k-results", "k-chat"]) {
        const tile = document.createElement("div");
        tile.className = "ctx-tile " + cls;
        const n = document.createElement("span");
        n.className = "n";
        n.textContent = "System";
        const v = document.createElement("span");
        v.className = "v";
        v.textContent = "12.2K";
        tile.append(n, v);
        map.append(tile);
      }
      document.body.append(map);
      for (const tile of map.querySelectorAll(".ctx-tile")) {
        const bg = getComputedStyle(tile).backgroundColor;
        const n = getComputedStyle(tile.querySelector(".n")).color;
        const v = getComputedStyle(tile.querySelector(".v")).color;
        out.push([tile.className + " .n", n, bg], [tile.className + " .v", v, bg]);
      }
      map.remove();
      return out;
    });
    for (const [name, fg, bg] of ctxTilePairs) {
      const c = ratio(rgb(fg), rgb(bg));
      assert.ok(c >= 4.5, `light ${name}: ${c.toFixed(2)}:1 (${fg} on ${bg})`);
    }
    await lightCtx.close();
  });
}

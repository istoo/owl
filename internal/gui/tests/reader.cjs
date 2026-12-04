const { wheelRest } = require("./fixtures/wheel-rest.cjs");

// The app deliberately undoes unsolicited scrollIntoView (including Playwright's
// automatic scroll). Bring a control into sight with real wheel input first.
// Wholly in sight: one cut off by a fraction of a pixel at the view's foot
// was scrolled the rest of the way by Playwright's click itself, before the
// app saw the click, and the page moved 1px under it (860 to 861 on the
// Usage page's Fetch from archive, once the archive switch in its header
// had moved the rows 4px down).
async function inView(page, locator) {
  await locator.waitFor({state:"visible"});
  if (await locator.evaluate(e => !e.closest("#view-usage"))) return;
  const view = page.locator("#view-usage");
  const v = await view.boundingBox();
  await page.mouse.move(v.x + v.width / 2, v.y + v.height / 2);
  for (let i = 0; i < 80; i++) {
    const b = await locator.boundingBox();
    if (!b) { await page.waitForTimeout(40); continue; }
    // one taller than the view: its top in sight
    if (b.y >= v.y && (b.y + b.height <= v.y + v.height || (b.height > v.height && b.y < v.y + v.height))) {
      await wheelRest(page, "#view-usage");
      return;
    }
    const delta = b.y < v.y ? -20 : 20;
    await page.mouse.wheel(0, delta);
    await page.waitForTimeout(40);
  }
  throw new Error("control did not come into sight: " + JSON.stringify({view:v,target:await locator.boundingBox(),scroll:await view.evaluate(e=>e.scrollTop)}));
}

// reach is inView for any page: the reader wheels the view the control is
// in (its .view) until the control is wholly in that view and nothing drawn
// over it (a sticky bar, the window's foot) takes the point Playwright will
// press. Playwright's own scroll is put back by the app, as any scroll that
// isn't the reader's, and one partly in sight it doesn't scroll at all, so
// its press can wait on a control out of sight or under a bar till it times
// out (in WebKit; Chromium gets through some of these by a few pixels).
// Each wheel step waits for its scroll to land before the control is
// looked at again: a wheel's scroll reaches the page a frame or more after
// it is sent, and on a busy machine a fixed pause read where the control
// was before it. The next step was sent on that stale reading, the view
// went past the control, under the header, and the click that followed
// was on a control out of sight (#2370).
async function reach(page, locator) {
  await locator.waitFor({ state: "visible" });
  const id = await viewOf(page, locator);
  if (!id) return;
  const v = await page.locator("#" + id).boundingBox();
  await page.mouse.move(v.x + v.width / 2, v.y + v.height / 2);
  let stalls = 0;
  // 20px a wheel: 120 of them reached only 2,400px down, and once Settings'
  // lines wrapped whole (arculongus on Discord) Allowances' last account
  // was further than that at 420px. The view's end stops it sooner.
  for (let i = 0; i < 400; i++) {
    // found and read in one call (evaluateAll): locator.evaluate finds the
    // control in one call and reads it in the next, and a part the page
    // draws again in between (Routing's account rows, a row whose numbers
    // moved) hands it the element just replaced, out of the page, a box of
    // zeros at the window's top that reads as in sight (#2658)
    const at = await locator.evaluateAll((es) => {
      const e = es.length === 1 ? es[0] : null, view = e?.closest(".view");
      if (!view) return null;
      const b = e.getBoundingClientRect(), v = view.getBoundingClientRect();
      const x = b.left + b.width / 2, y = b.top + b.height / 2;
      const inside = b.top >= v.top && b.bottom <= v.bottom, hit = document.elementFromPoint(x, y);
      return { clear: inside && !!hit && (e === hit || e.contains(hit)), down: y > v.top + v.height / 2 };
    });
    // drawn again between two looks, or not drawn yet: look again
    if (!at) { await page.waitForTimeout(40); continue; }
    // the wheel's coast runs a moment past its last step (the app's flings,
    // 250ms), and a fixed 300 was short on a loaded Linux runner: the place
    // was taken between two of the coast's scrolls (#13)
    if (at.clear) { await wheelRest(page, "#" + id); return; }
    // landed, or the view is at its end and the wheel moves nothing: three
    // of those in turn and the control can't be brought clear
    stalls = (await wheeled(page, id, at.down ? 20 : -20)) ? 0 : stalls + 1;
    if (stalls >= 3) break;
  }
  throw new Error("control did not come clear into sight: " + JSON.stringify({ view: v, target: await locator.boundingBox() }));
}

// viewOf: the id of the view the control is in ("" for none), read once
// it is in the page: an element just drawn again over is out of it, and in
// no view (#2658)
async function viewOf(page, locator) {
  for (let i = 0; i < 50; i++) {
    const id = await locator.evaluateAll((es) => es.length === 1 ? es[0].closest(".view")?.id || "" : null);
    if (id != null) return id;
    await page.waitForTimeout(40);
  }
  throw new Error("control not in the page: " + locator);
}

// wheeled sends one wheel over the view and waits for its scroll to land;
// false when the view didn't move in a second (it is at its end). The
// wheel is sent over a point of the view with no box of its own that
// scrolls under it: one under the pointer takes the wheel first, as
// Routing's steps did once they scrolled in 200px (ca9b5048e), and the
// view never moved.
async function wheeled(page, id, dy) {
  const { was, x, y } = await page.locator("#" + id).evaluate((v) => {
    const r = v.getBoundingClientRect();
    const scrolls = (e) => e.scrollHeight > e.clientHeight && /auto|scroll/.test(getComputedStyle(e).overflowY);
    for (let fy = 0.5; fy < 1; fy += 0.1) for (const fx of [0.5, 0.15, 0.85, 0.02]) for (const s of [1, -1]) {
      const x = r.left + r.width * fx, y = r.top + r.height * (s > 0 ? fy : 1 - fy);
      let e = document.elementFromPoint(x, y);
      if (!e || !v.contains(e)) continue;
      while (e !== v && !scrolls(e)) e = e.parentElement;
      if (e === v) return { was: v.scrollTop, x, y };
    }
    return { was: v.scrollTop, x: r.left + r.width / 2, y: r.top + r.height / 2 };
  });
  await page.mouse.move(x, y);
  await page.mouse.wheel(0, dy);
  return page.waitForFunction(([id, was]) => document.getElementById(id).scrollTop !== was, [id, was], { timeout: 1000 }).then(() => true, () => false);
}

// wheelTo scrolls the page the way a reader does, down till the control's
// top is at y or above, so a click that moved the page would show; then
// reach makes sure it is clear in sight. Each wheel lands before the
// control is looked at again (#2370).
async function wheelTo(page, locator, y) {
  await locator.waitFor({ state: "visible" });
  const id = await viewOf(page, locator);
  const v = await page.locator("#" + id).boundingBox();
  await page.mouse.move(v.x + v.width / 2, v.y + v.height / 2);
  for (let i = 0; i < 80; i++) {
    const top = await locator.evaluateAll((es) => es.length === 1 && es[0].closest(".view") ? es[0].getBoundingClientRect().top : null);
    if (top == null) { await page.waitForTimeout(40); continue; }
    if (top <= y) break;
    if (!(await wheeled(page, id, 50))) break;
  }
  await reach(page, locator);
}

async function click(page, locator) {
  await inView(page, locator);
  await locator.click();
}

// Settings is drawn from each read of the settings, and opening the page
// reads them twice: the page's own read, then the window's load() once the
// state is in. Every row is replaced by the second draw, so a row found
// after the first is detached under whatever the test does to it next
// (#1653: scrollIntoViewIfNeeded in WebKit on a busy machine). Call
// watchSettingsReads before page.goto; settingsDrawn then waits until load()
// has asked for its read and every read asked for has been drawn. A page is
// watched once however many times it is opened.
const watched = new WeakSet();
async function watchSettingsReads(page) {
  if (watched.has(page)) return;
  watched.add(page);
  await page.addInitScript(() => {
    const reads = window.__settingsReads = { asked: 0, drawn: 0 };
    const fetch0 = window.fetch;
    window.fetch = function (input, init) {
      const p = fetch0.apply(this, arguments);
      const url = new URL(typeof input === "string" ? input : input.url, location.href);
      if (url.pathname !== "/api/settings" || (init?.method || "GET") !== "GET") return p;
      reads.asked++;
      // drawn a task after its body is in: loadSettings draws in the
      // microtasks that follow
      const drawn = () => setTimeout(() => reads.drawn++);
      return p.then((res) => {
        const text = res.text;
        res.text = function () { return text.call(this).finally(drawn); };
        return res;
      }, (e) => { drawn(); throw e; });
    };
  });
}

// load.done is set in the same run of load() that then asks for the
// settings, with no wait between, so once it is set the read is counted.
const settingsDrawn = (page) => page.waitForFunction(() => load.done && __settingsReads.asked === __settingsReads.drawn);

// openPart opens a part of Settings (a tab, or its entry in the sidebar's
// strip) the way the keyboard does. A click waits for the tab to hold still
// over two animation frames, and on a loaded machine WebKit draws no frames
// for seconds while the page itself runs on, so the click can sit out the
// test's whole timeout over a tab that isn't moving (#2150). Enter on the
// focused button clicks it with no frame to wait for.
async function openPart(page, id) {
  await page.locator(`:is(#setTab-${id}, .nav-s[data-of=setTab-${id}]):visible`).press("Enter");
}

// openAdvanced opens the Advanced fold at the foot of a part of Settings
// (settingsadv.js) the way a reader does, its summary pressed with Enter,
// unless it is open already (it is, while a row in it is set to something
// other than its default). Rows in it are on the page but not in sight
// until then.
async function openAdvanced(page, id) {
  const fold = page.locator(`#setPage-${id} > details.set-adv`);
  // in sight, not only drawn: the network tab's fold stays out of sight till
  // the gateway group's first answers are in (gwAdvancedHeld), and a key
  // pressed on a summary that is not shown goes nowhere
  await fold.waitFor({ state: "visible" });
  if (!(await fold.evaluate((d) => d.open))) await fold.locator(":scope > summary").press("Enter");
  await page.waitForFunction((id) => document.querySelector(`#setPage-${id} > details.set-adv`).open, id);
  await settled(page);
}

// agentRow is a connected agent as /api/state lists it, opened by its
// Details; openAgentSettings opens it on the Agents page, where its own
// settings are (Settings had them till the owner, 10-20), and waits till
// they are read and drawn. Watch the settings reads first.
const agentRow = (id, name) => ({ id, name, icon: id, wired: true, fields: [{ key: "model", label: "model", value: "relay/m1", options: [{ value: "relay/m1", label: "m1", ref: "relay/m1" }] }] });
async function openAgentSettings(page, id = "codex") {
  const link = page.locator(`.row.agent[data-id="${id}"] .ag-link`);
  await reach(page, link);
  await link.click();
  await page.locator(`.row.agent[data-id="${id}"] .ag-prefs`).waitFor();
  await page.waitForFunction(() => __settingsReads.asked > 0 && __settingsReads.asked === __settingsReads.drawn);
}

// settled waits for the page's motion to end: a routing group opening
// into its editor moves its height and parts for ~700ms (91b0be836), and
// where a control will be is read once that has stopped. Two frames pass
// first: WebKit lists an animation a click started only a frame later, so
// a look right after the click found none and went on.
async function settled(page) {
  await page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))));
  await page.waitForFunction(() => !document.getAnimations().some((a) => a.playState === "running" && Number.isFinite(a.effect?.getComputedTiming().endTime)));
}

// clickAt presses a control where it is drawn, by coordinate, as the
// reader's pointer does. A locator's click scrolls what it clicks into view
// from Playwright's isolated world first, and under a click's hold that
// scroll is kept but not recorded as the reader's place, so a later redraw
// restores a place from before the wheel (#14, Linux WebKit: codex-predictions
// and model-load moved 240 to 271px). The control's box and the point
// elementFromPoint returns are read in one call, and the point must be the
// control or inside it; a control drawn again between two looks is looked at
// again until its box is the same twice, as pickItem does.
async function clickAt(page, locator) {
  const r = await clickAtOnce(page, locator, 200);
  if (!r.done) throw new Error("the control never came clear to press: " + r.why);
}

// clickAtOnce is the look-and-press above, for a few frames: done when it
// pressed, else why the last look could not.
async function clickAtOnce(page, locator, frames) {
  await locator.waitFor({ state: "visible" });
  let last = "";
  for (let i = 0; i < frames; i++) {
    const at = await locator.evaluateAll((es) => {
      const e = es.length === 1 ? es[0] : null;
      if (!e) return null;
      const b = e.getBoundingClientRect();
      if (!b.width || !b.height) return null;
      const x = b.left + b.width / 2, y = b.top + b.height / 2;
      const hit = document.elementFromPoint(x, y);
      return { x, y, clear: !!hit && (e === hit || e.contains(hit)), box: [b.left, b.top, b.width, b.height], hit: hit ? hit.tagName + "#" + (hit.id || "") + "." + (typeof hit.className === "string" ? hit.className : "") : "" };
    });
    if (at?.clear) {
      const now = JSON.stringify(at.box);
      if (now === last) { await page.mouse.click(at.x, at.y); return { done: true }; }
      last = now;
    } else last = at ? at.box + " under " + at.hit : "";
    await page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))));
  }
  return { done: false, why: last };
}

// pressHere presses a control the reader has to wheel into sight: a redraw
// of the page can move it under the head or the foot a moment after a wheel
// brought it clear (Linux WebKit, #14), and a press by coordinate must land
// on it. reach wheels the view until the control is clear, the view's place
// is read, and the press is made; one covered again between the two is
// reached again, its place read again. Returns the place the press was made
// from, so a test can say the click itself moved nothing.
async function pressHere(page, locator) {
  for (let i = 0; i < 4; i++) {
    await reach(page, locator);
    const place = await locator.evaluateAll((es) => (es.length === 1 ? es[0].closest(".view")?.scrollTop ?? 0 : null));
    if (place != null && (await clickAtOnce(page, locator, 8)).done) return place;
  }
  throw new Error("the control stayed covered by a redraw: " + locator);
}

// pickItem presses an item of an open picker where the reader sees it.
// A model picker is drawn again when its first read of /api/model-speeds
// answers (readSpeeds, once a minute and after every load), so an item
// found before that is detached by the time its box is asked for, and
// Playwright gives null (#4274: searcher-pick's Automatic after a reload).
// The item is found again each frame until its box is the same twice.
async function pickItem(page, locator) {
  let last = "";
  for (let i = 0; i < 200; i++) {
    const b = await locator.boundingBox().catch(() => null);
    const now = JSON.stringify(b);
    if (b && now === last) {
      await page.mouse.click(b.x + b.width / 2, b.y + b.height / 2);
      return;
    }
    last = now;
    await page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))));
  }
  throw new Error("the picker's item never settled: " + last);
}

// footTop: where what covers the page's end begins, the window's foot or,
// on a phone (owl web), the tab bar fixed over it (phonetabs.js): a click
// meant for the page lands above it
function footTop(page) {
  return page.evaluate(() => {
    const nav = document.querySelector(".top #nav");
    const bar = nav && getComputedStyle(nav).position === "fixed" ? nav.getBoundingClientRect().top : innerHeight;
    return Math.min(innerHeight, bar, document.querySelector("footer.foot")?.getBoundingClientRect().top ?? innerHeight);
  });
}

// navTo opens a page by its tab: at a narrow width the tab is under More,
// which reaches it. The open page's own tab stays in the row.
async function navTo(page, view) {
  const b = page.locator(`#nav button[data-view="${view}"]`).first();
  // the row's fit runs after the window is laid out (renderNavOver, a
  // script of its own loaded when the window starts), and a page drawn as
  // it comes leaves some tabs out: on a loaded runner a narrow window's
  // Usage tab was still one the fit had not moved under More when the
  // click was tried, and Playwright waited its 5s on a tab that would
  // never show (#23). Waited for the state, not a stretch of time.
  await page.waitForFunction((view) => {
    const t = document.querySelector(`#nav button[data-view="${view}"]`);
    if (!t) return true;
    return t.getClientRects().length > 0 || t.classList.contains("nav-over");
  }, view, { timeout: 15000 }).catch(() => {});
  if (await b.isVisible()) return b.click();
  // the fit runs a frame after a resize, and a page redraw can close More's
  // menu under the click: wait for the row, and open the menu again if so.
  // A phone's tab bar has its own More (phonetabs.js); the header's is #navMore.
  // Both sit in #nav on a phone, the header's hidden: the one shown is clicked.
  const more = page.locator("#nav .tb-more:visible, #navMore:visible");
  await more.waitFor({ state: "visible", timeout: 1000 }).catch(() => {});
  if (await b.isVisible()) return b.click();
  const name = (await b.textContent()).trim();
  for (let i = 0; i < 3; i++) {
    await more.click();
    try { await page.locator(".nav-more-menu .pm-item", { hasText: name }).click({ timeout: 3000 }); return; } catch { /* a redraw closed the menu */ }
  }
  await page.locator(".nav-more-menu .pm-item", { hasText: name }).click();
}

// openPage opens a page from the navigation as the reader does: its tab, or,
// on a phone's tab bar where it is past the fifth, More and then its row in
// More's menu (phonetabs.js).
async function openPage(page, view) {
  const tab = page.locator(`#nav [data-view="${view}"]`);
  if (await tab.isVisible()) await tab.click();
  else {
    await page.locator("#nav .tb-more").click();
    const name = (await tab.textContent()).trim();
    await page.locator(".nav-more-menu .pm-item", { hasText: name }).first().click();
  }
  await page.locator(`#view-${view}`).waitFor();
}

module.exports = { footTop, openPage, settled, inView, reach, wheelTo, click, clickAt, pressHere, openPart, openAdvanced, watchSettingsReads, settingsDrawn, agentRow, openAgentSettings, pickItem, navTo };

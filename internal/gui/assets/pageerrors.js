// The page's own uncaught errors go to owl's log (POST /api/page-error).
// The console a WebView keeps is not a file a user can send, so a report
// of "it broke" had nothing to look at; the log Settings › About names is
// the one place both the user and owl can read. Loaded right after
// compat.js (which must stay the page's first script, old-webkit.test.cjs)
// and before layout.js, fonts.js, i18n.js, kernel.js, the plugins' scripts
// and app.js, so what any of them throws is caught too.
//
// Only an uncaught exception or an unhandled rejection is reported: a
// resource that failed to load (an image, a script) fires error on its own
// element, which the page already handles, and is not this window's. The
// report itself never raises: a failed send is dropped, not shown.
(() => {
  const MOST = 10, PER = 60e3; // at most 10 reports in any minute
  const seen = new Set(); // one report for a place, for this page's life
  const sent = []; // when the last reports went, for any 60 s at most 10

  // characters, not bytes or UTF-16 units, so no character is cut in two
  const clip = (s, n) => {
    const a = Array.from(String(s));
    return a.length > n ? a.slice(0, n).join("") : a.join("");
  };
  // the asset's own name: no origin, no query, no fragment
  const asset = (u) => {
    let s = String(u || "");
    try { s = new URL(s, location.href).pathname; } catch (e) { s = s.split("?")[0].split("#")[0]; }
    return clip(s.replace(/^\/+/, ""), 200);
  };
  const said = (v) => {
    try {
      if (v && typeof v === "object" && "message" in v) return String(v.message);
      return String(v);
    } catch (e) {
      return "a value that can't be read";
    }
  };
  const stackOf = (v) => {
    try { return v && typeof v === "object" && typeof v.stack === "string" ? v.stack : ""; } catch (e) { return ""; }
  };
  const report = (kind, message, source, line, col, stack) => {
    try {
      const msg = clip(message, 2000);
      const key = kind + "\u0000" + msg + "\u0000" + source + "\u0000" + line + "\u0000" + col;
      if (seen.has(key)) return;
      const now = Date.now();
      while (sent.length && now - sent[0] >= PER) sent.shift();
      if (sent.length >= MOST) return;
      if (seen.size >= 200) seen.clear(); // a page that errs for hours holds no more
      seen.add(key);
      sent.push(now);
      const body = JSON.stringify({ kind, message: msg, source, line, col, stack: clip(stack, 4096) });
      fetch("/api/page-error", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body,
        keepalive: true,
      }).catch(() => {});
    } catch (e) { /* a report never breaks the page */ }
  };

  addEventListener("error", (e) => {
    try {
      if (e.target !== window) return; // a resource that failed: the page handles it
      const at = e.error;
      report("error", at != null ? said(at) : String(e.message || "uncaught error"),
        asset(e.filename), Math.max(0, e.lineno | 0), Math.max(0, e.colno | 0), stackOf(at));
    } catch (x) { /* no report of no report */ }
  });
  addEventListener("unhandledrejection", (e) => {
    try {
      report("rejection", e.reason == null ? "unhandled rejection" : said(e.reason), "", 0, 0, stackOf(e.reason));
    } catch (x) { /* no report of no report */ }
  });
})();
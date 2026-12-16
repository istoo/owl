// owl's addition to DeepSeek's chat page: the key on this computer,
// and which of owl's models answers. The page asks for one model of
// DeepSeek's; owl answers with the one picked here, which it reads
// from the owl_chat_model cookie.
(function () {
  "use strict";
  var KEY = "chat-demo:api-key";
  var COOKIE = "owl_chat_model";
  var PICKED = "owl:chat-model";
  var local = /^(localhost|127\.0\.0\.1|\[::1\])$/.test(location.hostname);
  var store = {
    get: function (k) { try { return localStorage.getItem(k); } catch (e) { return null; } },
    set: function (k, v) { try { localStorage.setItem(k, v); } catch (e) {} },
  };
  // on this computer the page needs no key of the user's: owl takes
  // its own agent's
  if (local && !store.get(KEY)) store.set(KEY, "owl-deepseek-chat");

  function setCookie(id) {
    document.cookie = COOKIE + "=" + encodeURIComponent(id) + "; Path=/deepseek-chat; SameSite=Strict; Max-Age=31536000";
  }
  var picked = store.get(PICKED);
  if (picked) setCookie(picked);

  var css = [
    "#owl-model{position:fixed;top:12px;right:64px;z-index:2147483000;font:13px/1.2 system-ui,-apple-system,sans-serif;color-scheme:light dark}",
    "#owl-model button{all:unset;box-sizing:border-box;cursor:pointer}",
    "#owl-model .mm-btn{display:inline-flex;align-items:center;gap:6px;height:30px;padding:0 10px;border-radius:8px;max-width:260px;color:#3a3a3c;color:light-dark(#3a3a3c,#e5e5ea);background:transparent;transition:background-color .15s ease}",
    "#owl-model .mm-btn span{overflow:hidden;text-overflow:ellipsis;white-space:nowrap}",
    "#owl-model .mm-btn svg{flex:none;opacity:.6}",
    "@media (hover:hover) and (pointer:fine){#owl-model .mm-btn:hover{background:rgba(127,127,127,.12)}}",
    "#owl-model .mm-btn:focus-visible{outline:2px solid #4f46e5;outline-offset:1px}",
    "#owl-model .mm-btn:active{transform:scale(.97)}",
    "#owl-model .mm-menu{position:absolute;top:36px;right:0;min-width:220px;max-width:min(360px,calc(100vw - 24px));max-height:min(420px,calc(100vh - 72px));overflow:auto;padding:4px;border-radius:10px;background:#fff;background:light-dark(#fff,#2c2c2e);box-shadow:0 0 0 .5px rgba(0,0,0,.12),0 8px 28px rgba(0,0,0,.16);transform-origin:top right;opacity:0;transform:scale(.95);transition:opacity .15s cubic-bezier(.23,1,.32,1),transform .15s cubic-bezier(.23,1,.32,1);pointer-events:none}",
    "#owl-model.open .mm-menu{opacity:1;transform:none;pointer-events:auto;transition-duration:.2s}",
    "#owl-model .mm-search{display:block;width:calc(100% - 8px);margin:4px 4px 6px;padding:6px 8px;border:1px solid rgba(127,127,127,.28);border-radius:6px;background:transparent;color:#1c1c1e;color:light-dark(#1c1c1e,#f2f2f7);font:inherit;box-sizing:border-box}",
    "#owl-model .mm-search:focus{outline:2px solid #4f46e5;outline-offset:-1px}",
    "#owl-model .mm-empty{padding:10px;text-align:center;color:rgba(127,127,127,.85);font-size:12px}",
    "#owl-model .mm-item{display:flex;align-items:center;gap:8px;width:100%;padding:7px 10px;border-radius:6px;color:#1c1c1e;color:light-dark(#1c1c1e,#f2f2f7)}",
    "#owl-model .mm-item[hidden]{display:none}",
    "#owl-model .mm-item span{flex:1;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}",
    "#owl-model .mm-item:hover,#owl-model .mm-item:focus-visible{background:rgba(127,127,127,.14)}",
    "#owl-model .mm-item .mm-on{visibility:hidden}",
    "#owl-model .mm-item[aria-checked=true] .mm-on{visibility:visible}",
    "@media (max-width:640px){#owl-model{right:56px}}",
    "@media (prefers-reduced-motion:reduce){#owl-model .mm-menu{transform:none}}",
  ].join("\n");

  var chevron = '<svg width="10" height="10" viewBox="0 0 10 10" aria-hidden="true"><path d="M2 3.5 5 6.5 8 3.5" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"/></svg>';
  var check = '<svg class="mm-on" width="12" height="12" viewBox="0 0 12 12" aria-hidden="true"><path d="M2.5 6.2 5 8.5 9.5 3.5" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"/></svg>';

  function el(tag, cls, html) {
    var e = document.createElement(tag);
    if (cls) e.className = cls;
    if (html) e.innerHTML = html;
    return e;
  }

  var styleEl = null;
  var mountedBox = null;
  var onDocDown = null;

  function unmount() {
    if (onDocDown) {
      document.removeEventListener("mousedown", onDocDown);
      onDocDown = null;
    }
    if (mountedBox && mountedBox.parentNode) mountedBox.parentNode.removeChild(mountedBox);
    mountedBox = null;
  }

  function mount(list) {
    unmount();
    if (!list.data || !list.data.length) return;
    picked = store.get(PICKED);
    var current = list.data.some(function (m) { return m.id === picked; }) ? picked : list["default"];
    if (current) setCookie(current);
    if (!styleEl) {
      styleEl = el("style");
      styleEl.id = "owl-model-style";
      styleEl.textContent = css;
      document.head.appendChild(styleEl);
    }
    var box = el("div");
    box.id = "owl-model";
    var btn = el("button", "mm-btn");
    btn.setAttribute("aria-haspopup", "menu");
    btn.setAttribute("aria-expanded", "false");
    var name = el("span");
    btn.appendChild(name);
    btn.insertAdjacentHTML("beforeend", chevron);
    var menu = el("div", "mm-menu");
    menu.setAttribute("role", "menu");

    var search = null;
    var empty = null;
    if (list.data.length > 8) {
      search = el("input", "mm-search");
      search.type = "search";
      search.placeholder = "Filter models…";
      search.setAttribute("aria-label", "Filter models");
      menu.appendChild(search);
      empty = el("div", "mm-empty");
      empty.textContent = "No matching models";
      empty.hidden = true;
    }

    var shown = function (id) {
      var m = list.data.filter(function (x) { return x.id === id; })[0];
      return (m && (m.display_name || m.id)) || id;
    };
    var items = [];
    list.data.forEach(function (m) {
      var it = el("button", "mm-item");
      it.setAttribute("role", "menuitemradio");
      it.dataset.id = m.id;
      it.dataset.q = ((m.display_name || "") + " " + m.id).toLowerCase();
      it.title = m.id;
      var s = el("span");
      s.textContent = m.display_name || m.id;
      it.appendChild(s);
      it.insertAdjacentHTML("beforeend", check);
      it.addEventListener("click", function () {
        current = m.id;
        picked = m.id;
        store.set(PICKED, m.id);
        setCookie(m.id);
        draw();
        toggle(false);
        btn.focus();
      });
      items.push(it);
      menu.appendChild(it);
    });
    if (empty) menu.appendChild(empty);

    function filter(q) {
      var needle = (q || "").trim().toLowerCase();
      var visible = 0;
      for (var i = 0; i < items.length; i++) {
        var match = !needle || items[i].dataset.q.indexOf(needle) !== -1;
        items[i].hidden = !match;
        if (match) visible++;
      }
      if (empty) empty.hidden = visible > 0;
    }
    if (search) {
      search.addEventListener("input", function () { filter(search.value); });
      search.addEventListener("keydown", function (e) {
        if (e.key === "ArrowDown") {
          var vis = items.filter(function (it) { return !it.hidden; });
          if (vis.length) { vis[0].focus(); e.preventDefault(); }
        } else if (e.key === "Enter") {
          var vis2 = items.filter(function (it) { return !it.hidden; });
          if (vis2.length === 1) { vis2[0].click(); e.preventDefault(); }
        }
      });
    }

    function draw() {
      name.textContent = shown(current);
      btn.title = current;
      for (var i = 0; i < items.length; i++) {
        items[i].setAttribute("aria-checked", String(items[i].dataset.id === current));
      }
    }
    function toggle(open) {
      box.classList.toggle("open", open);
      btn.setAttribute("aria-expanded", String(open));
      if (open) {
        if (search) {
          search.value = "";
          filter("");
          search.focus();
        } else {
          var on = menu.querySelector('[aria-checked="true"]');
          if (on) { on.scrollIntoView({ block: "nearest" }); on.focus(); }
        }
      } else if (search) {
        search.value = "";
        filter("");
      }
    }
    btn.addEventListener("click", function () { toggle(!box.classList.contains("open")); });
    onDocDown = function (e) { if (!box.contains(e.target)) toggle(false); };
    document.addEventListener("mousedown", onDocDown);
    box.addEventListener("keydown", function (e) {
      if (e.key === "Escape") { toggle(false); btn.focus(); return; }
      if (e.key !== "ArrowDown" && e.key !== "ArrowUp") return;
      if (search && document.activeElement === search) return;
      var vis = items.filter(function (it) { return !it.hidden; });
      if (!vis.length) return;
      var i = vis.indexOf(document.activeElement);
      if (i < 0) { toggle(true); e.preventDefault(); return; }
      i = (i + (e.key === "ArrowDown" ? 1 : -1) + vis.length) % vis.length;
      vis[i].focus();
      e.preventDefault();
    });
    draw();
    box.appendChild(btn);
    box.appendChild(menu);
    document.body.appendChild(box);
    mountedBox = box;
  }

  var loadedKey = null;
  var tries = 0;
  var timer = 0;
  var delay = 1000;
  var inflight = false;

  function schedule(ms) {
    if (timer) clearTimeout(timer);
    if (document.hidden) return;
    timer = setTimeout(function () { timer = 0; load(); }, ms);
  }

  function load(force) {
    if (inflight) return;
    var key = store.get(KEY);
    if (!key) {
      if (loadedKey !== null) {
        loadedKey = null;
        unmount();
      }
      if (tries++ < 600) {
        delay = Math.min(delay * 2, 15000);
        schedule(delay);
      }
      return;
    }
    if (!force && key === loadedKey && mountedBox) return;
    inflight = true;
    fetch("models", { headers: { Authorization: "Bearer " + key } })
      .then(function (r) { return r.ok ? r.json() : null; })
      .then(function (list) {
        inflight = false;
        if (list) {
          loadedKey = key;
          tries = 0;
          delay = 1000;
          mount(list);
        } else if (tries++ < 600) {
          delay = Math.min(Math.max(delay * 2, 2000), 15000);
          schedule(delay);
        }
      })
      .catch(function () {
        inflight = false;
        if (tries++ < 600) {
          delay = Math.min(Math.max(delay * 2, 2000), 15000);
          schedule(delay);
        }
      });
  }

  // Reload the model list when the API key changes (either from another tab
  // via storage events or in this tab via localStorage.setItem).
  window.addEventListener("storage", function (e) {
    if (!e || e.key === KEY || e.key === null) {
      tries = 0;
      delay = 1000;
      load(true);
    }
  });
  try {
    var origSet = Storage.prototype.setItem;
    Storage.prototype.setItem = function (k, v) {
      var prev = this === localStorage && k === KEY ? store.get(KEY) : null;
      origSet.apply(this, arguments);
      if (this === localStorage && k === KEY && v !== prev) {
        tries = 0;
        delay = 1000;
        load(true);
      }
    };
  } catch (e) {}

  document.addEventListener("visibilitychange", function () {
    if (!document.hidden && (!mountedBox || store.get(KEY) !== loadedKey)) {
      delay = 1000;
      load(false);
    }
  });

  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", function () { load(false); });
  else load(false);
})();

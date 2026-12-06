// Patch account rows in place once login/usage returns, so an open menu,
// hover or click on an account row is never dropped by a full editor redraw.
// Falls back to redraw() when a plugin account's error flips signed-out state.
export function patchAccountQuotas(agent, quota, p, ctx) {
  const list = document.querySelector(`.editor .accts[data-agent="${CSS.escape(agent)}"]`);
  if (!list) return false;
  const sub = ctx.subOf(agent);
  const a = p?.account;
  if (!a) return false;
  const ls = ctx.loginsInOrder(a, p);
  const unusable = (l) => agent === "claude" && !!l.lapsed;
  const several = ls.filter((l) => !unusable(l) && ((l.active && !l.paused) || l.on)).length > 1;
  const byUser = new Map(ls.map((l) => [l.user, l]));
  // If a plugin account flipped into signed-out because of the new quota error,
  // its row buttons (Sign in again / Remove) change; fall back to full redraw.
  if (sub?.plugin) {
    for (const l of ls) {
      if (unusable(l)) continue;
      const row = list.querySelector(`:scope > .acc[data-account-id="${CSS.escape(l.user)}"]`);
      const wasOut = !!row?.classList.contains("signed-out");
      const nowOut = !!l.lapsed || ctx.SIGN_IN_GONE.test(quota?.[l.user]?.error || "");
      if (wasOut !== nowOut) return false;
    }
  }
  for (const row of list.querySelectorAll(":scope > .acc[data-account-id]")) {
    const user = row.dataset.accountId;
    const l = byUser.get(user);
    if (!l) continue;
    const capFor = (w) => ctx.windowCapOf(p, l.user, w);
    const aq = ctx.accountQuota(
      l.lapsed ? { [l.user]: { error: ctx.t(l.lapsed) } } : quota,
      l.user,
      capFor,
      p ? (m, w) => ctx.windowCapMeter(m, p, l.user, w) : null,
      agent
    );
    if (l.until) aq.append(Object.assign(ctx.planSpan({ until: l.until }), { className: "aq-until" }));
    const oldAq = row.querySelector(":scope > .aq");
    if (oldAq) oldAq.replaceWith(aq);
    else row.append(aq);
    // the row holds its readings when they take two lines (#220), exactly as
    // renderAccounts adds it
    row.classList.add("with-aq");
    // Attach the refresh button once quota is known (for non-lapsed rows).
    const line = row.querySelector(":scope > .acc-line");
    if (line && quota && !l.lapsed && !line.querySelector(".quota-refresh")) {
      const plan = line.querySelector(".plan");
      if (plan) plan.after(ctx.accountRefresh(agent, p, l.user));
    }
    // Update the cap-held note in place without recreating the row.
    if (line) {
      const direct = l.active && !several && (agent === "claude" || agent === "codex") ? a.agentName : "";
      const held = ctx.capHeldOf(quota?.[l.user], capFor);
      const oldHeld = line.querySelector(".acap-held");
      if (held) {
        const note = ctx.capHeldNote(held, held.cap, several, direct);
        if (oldHeld) oldHeld.replaceWith(note);
        else {
          const grow = line.querySelector(".grow");
          if (grow) grow.before(note);
        }
      } else if (oldHeld) {
        oldHeld.remove();
      }
    }
  }
  return true;
}

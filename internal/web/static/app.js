(function () {
  var root = document.documentElement;
  function store(k, v) {
    try {
      if (v === undefined) return localStorage.getItem(k);
      localStorage.setItem(k, v);
    } catch (_) {
      // Ignore storage errors.
    }
    return null;
  }

  // Theme choice in the column footer (row and icon-mode cycle button).
  var control = document.querySelector("[data-theme-control]");
  var cycle = document.querySelector("[data-theme-cycle]");
  if (control || cycle) {
    var themeKey = "nidhi-seermai.theme";
    var order = ["auto", "light", "dark"];
    var choices = control ? control.querySelectorAll("[data-theme-value]") : [];
    var current = function () {
      var v = root.getAttribute("data-theme");
      return v === "light" || v === "dark" ? v : "auto";
    };
    var mark = function (value) {
      choices.forEach(function (c) {
        c.setAttribute("aria-pressed", c.getAttribute("data-theme-value") === value ? "true" : "false");
      });
      if (cycle) {
        var label = cycle.getAttribute("data-label-" + value);
        if (label) {
          cycle.setAttribute("aria-label", label);
          cycle.title = label;
        }
      }
    };
    var apply = function (value) {
      if (value === "light" || value === "dark") root.setAttribute("data-theme", value);
      else root.removeAttribute("data-theme");
      mark(value);
      try {
        if (value === "auto") localStorage.removeItem(themeKey);
        else localStorage.setItem(themeKey, value);
      } catch (_) {
        // Ignore storage errors.
      }
    };
    mark(current());
    choices.forEach(function (c) {
      c.addEventListener("click", function () { apply(c.getAttribute("data-theme-value")); });
    });
    if (cycle) {
      cycle.addEventListener("click", function () {
        apply(order[(order.indexOf(current()) + 1) % order.length]);
      });
    }
  }

  // Left column: full and icon modes, slide-in drawer under 768 px, remembered group folds.
  var side = document.getElementById("app-sidebar");
  var toggle = document.getElementById("nav-toggle");
  var content = document.getElementById("app-content");
  var scrim = document.getElementById("app-scrim");
  if (!side || !toggle || !content || !scrim) return;
  var phone = window.matchMedia("(max-width: 767.98px)");
  var wide = window.matchMedia("(min-width: 1024px)");
  var groups = [].slice.call(side.querySelectorAll("details.nav-group"));
  var isOpen = function () { return side.classList.contains("is-open"); };
  var mode = function () {
    var m = root.getAttribute("data-nav");
    return m === "full" || m === "icon" ? m : wide.matches ? "full" : "icon";
  };
  var iconMode = function () { return !phone.matches && mode() === "icon"; };
  var folded = function () {
    try { return JSON.parse(store("nidhi-seermai.nav.groups") || "[]"); } catch (_) { return []; }
  };

  // Icon mode shows only links, so every group must be open; full mode restores the saved folds.
  // The group holding the current page is always open.
  function sync() {
    var f = folded();
    groups.forEach(function (g) {
      g.open = iconMode() || f.indexOf(g.getAttribute("data-group")) < 0 || !!g.querySelector('[aria-current="page"]');
      g.firstElementChild.tabIndex = iconMode() ? -1 : 0; // the heading is only a divider in icon mode
    });
    side.inert = phone.matches && !isOpen();
    var d = toggle.dataset;
    var expanded = phone.matches ? isOpen() : mode() === "full";
    var label = phone.matches ? (expanded ? d.labelClose : d.labelOpen) : expanded ? d.labelCollapse : d.labelExpand;
    toggle.setAttribute("aria-expanded", expanded);
    toggle.setAttribute("aria-label", label);
    toggle.title = label;
  }
  groups.forEach(function (g) {
    g.addEventListener("toggle", function () {
      if (iconMode()) return;
      var names = groups.filter(function (x) { return !x.open; }).map(function (x) { return x.getAttribute("data-group"); });
      store("nidhi-seermai.nav.groups", JSON.stringify(names));
    });
  });

  function setDrawer(open, returnFocus) {
    side.classList.toggle("is-open", open);
    scrim.hidden = !open;
    content.inert = open;
    document.querySelector(".skip-link").inert = open;
    sync();
    if (open) side.querySelector("[data-nav-close]").focus();
    else if (returnFocus) toggle.focus();
  }
  toggle.addEventListener("click", function () {
    if (phone.matches) return setDrawer(!isOpen(), true);
    var next = mode() === "full" ? "icon" : "full";
    root.setAttribute("data-nav", next);
    store("nidhi-seermai.nav", next);
    sync();
  });
  side.querySelector("[data-nav-close]").addEventListener("click", function () { setDrawer(false, true); });
  scrim.addEventListener("click", function () { setDrawer(false, true); });
  side.addEventListener("click", function (e) {
    if (phone.matches && isOpen() && e.target.closest("a")) setDrawer(false, false);
  });
  document.addEventListener("keydown", function (e) {
    if (e.key === "Escape" && isOpen()) setDrawer(false, true);
  });
  [phone, wide].forEach(function (q) {
    q.addEventListener("change", function () {
      if (!phone.matches && isOpen()) setDrawer(false, false);
      else sync();
    });
  });
  sync();
})();

(function () {
  var host = document.getElementById("receipt-dialog-host");
  if (!host) return;
  var opener = null;
  document.addEventListener("htmx:beforeRequest", function (e) {
    if (e.detail && e.detail.target === host) opener = e.detail.elt;
  });
  host.addEventListener("htmx:afterSwap", function () {
    var dlg = host.querySelector("dialog");
    if (!dlg) return;
    if (typeof dlg.showModal !== "function") {
      if (opener && opener.href) window.location.assign(opener.href);
      return;
    }
    document.documentElement.classList.add("modal-is-open");
    dlg.addEventListener("click", function (ev) {
      if (ev.target === dlg || ev.target.closest("[data-receipt-close]")) dlg.close();
    });
    dlg.addEventListener("close", function () {
      document.documentElement.classList.remove("modal-is-open");
      dlg.remove();
      if (opener && opener.isConnected) opener.focus();
      opener = null;
    });
    dlg.showModal();
  });
  function fallback(e) {
    var d = e.detail;
    if (!d || d.target !== host) return;
    if (d.xhr && d.xhr.getResponseHeader && d.xhr.getResponseHeader("HX-Redirect")) return;
    if (d.elt && d.elt.href) window.location.assign(d.elt.href);
  }
  document.addEventListener("htmx:responseError", fallback);
  document.addEventListener("htmx:sendError", fallback);
})();
// In-app confirmation dialog (OOR-036). Replaces the browser confirm() that htmx
// opens for hx-confirm. Without dialog support, htmx falls back to confirm().
(function () {
  var dlg = document.getElementById("confirm-dialog");
  if (!dlg || typeof dlg.showModal !== "function") return;
  var msg = document.getElementById("confirm-dialog-message");
  var okBtn = dlg.querySelector("[data-confirm-ok]");
  var cancelBtn = dlg.querySelector("[data-confirm-cancel]");
  if (!msg || !okBtn || !cancelBtn) return;

  function actionLabel(elt) {
    var btn = null;
    if (elt.tagName === "FORM") btn = elt.querySelector('button[type="submit"]');
    else if (elt.tagName === "BUTTON") btn = elt;
    if (!btn) return "";
    var copy = btn.cloneNode(true);
    var icons = copy.querySelectorAll("svg");
    for (var i = 0; i < icons.length; i++) icons[i].remove();
    return (copy.textContent || "").replace(/\s+/g, " ").trim();
  }

  document.addEventListener("htmx:confirm", function (e) {
    var d = e.detail;
    if (!d || !d.question) return;
    if (dlg.open) return;
    var label = actionLabel(d.elt);
    if (!label) return;
    e.preventDefault();

    var opener = d.elt;
    var proceed = false;
    msg.textContent = d.question;
    okBtn.textContent = label;

    function onClick(ev) {
      if (ev.target === okBtn) {
        proceed = true;
        dlg.close();
      } else if (ev.target === dlg || ev.target === cancelBtn) {
        dlg.close();
      }
    }
    function onClose() {
      dlg.removeEventListener("click", onClick);
      dlg.removeEventListener("close", onClose);
      document.documentElement.classList.remove("modal-is-open");
      if (proceed) {
        d.issueRequest(true);
      } else if (opener && opener.isConnected) {
        var target = opener.tagName === "FORM" ? opener.querySelector('button[type="submit"]') : opener;
        if (target) target.focus();
      }
    }
    dlg.addEventListener("click", onClick);
    dlg.addEventListener("close", onClose);
    document.documentElement.classList.add("modal-is-open");
    dlg.showModal();
    cancelBtn.focus();
  });
})();
// Select the text of any field marked data-select-on-load (Duplicate, NS-068) so
// the owner can type over it, on load and after an htmx swap.
(function () {
  function select(root) {
    var el = root.querySelector ? root.querySelector("[data-select-on-load]") : null;
    if (el && typeof el.select === "function") el.select();
  }
  select(document);
  document.addEventListener("htmx:afterSwap", function (e) {
    if (e.detail && e.detail.target) select(e.detail.target);
  });
})();
// Form drafts (NS-071). A form marked data-draft="<name>" keeps what was typed in
// localStorage, per browser and per account scope (body[data-draft-scope]), under
// "nidhi-seermai.draft.<scope>.<name>" as {v:1, t:<ms>, f:{field:value}}. Saved
// values go back only into fields that are still blank; a value the server put in a
// field (Mark paid pre-fill, a validation re-render) is never overwritten. Drafts
// never leave the browser. Every storage call is guarded: without localStorage the
// forms behave as they did before.
(function () {
  var PREFIX = "nidhi-seermai.draft.";
  var PENDING = "nidhi-seermai.draftpending";
  var APPLIED = "nidhi-seermai.draftapplied";
  var SKIP = "nidhi-seermai.draftskip";
  var UNDO = "nidhi-seermai.draftundo";
  var MAX_AGE = 30 * 24 * 60 * 60 * 1000;
  var MAX_RANGE_DAYS = 1096;
  var PAUSE = 300;
  var TYPED = /^(text|number|date|search|email|tel|url|month|week|time|datetime-local|checkbox|radio)$/;
  var timers = {};
  var carry = new WeakMap(); // form -> {field: value} for values already in place from the draft or the server
  var undoState = null;
  var applyUndo = null;

  function scope() {
    return (document.body && document.body.getAttribute("data-draft-scope")) || "";
  }
  function key(name) { return PREFIX + scope() + "." + name; }
  function sget(k) { try { return sessionStorage.getItem(k); } catch (_) { return null; } }
  function sset(k, v) { try { sessionStorage.setItem(k, v); } catch (_) { /* storage unavailable */ } }
  function sdel(k) { try { sessionStorage.removeItem(k); } catch (_) { /* storage unavailable */ } }
  function read(name) {
    if (!scope()) return null;
    try {
      var raw = localStorage.getItem(key(name));
      if (!raw) return null;
      var d = JSON.parse(raw);
      if (!d || d.v !== 1 || typeof d.t !== "number" || !d.f || typeof d.f !== "object" || Date.now() - d.t > MAX_AGE) {
        localStorage.removeItem(key(name));
        return null;
      }
      return d;
    } catch (_) {
      return null;
    }
  }
  function write(name, f) {
    if (!scope()) return;
    try { localStorage.setItem(key(name), JSON.stringify({ v: 1, t: Date.now(), f: f })); } catch (_) { /* storage unavailable */ }
  }
  function remove(name) {
    if (!scope()) return;
    try { localStorage.removeItem(key(name)); } catch (_) { /* storage unavailable */ }
  }
  function removeAll() {
    try {
      for (var i = localStorage.length - 1; i >= 0; i--) {
        var k = localStorage.key(i);
        if (k && k.indexOf(PREFIX) === 0) localStorage.removeItem(k);
      }
    } catch (_) { /* storage unavailable */ }
    sdel(PENDING);
    sdel(APPLIED);
    sdel(SKIP);
    sdel(UNDO);
  }

  function formsOf(name) {
    return [].filter.call(document.querySelectorAll("form[data-draft]"), function (f) {
      return f.getAttribute("data-draft") === name;
    });
  }
  // Fields a draft may hold: typed values only. Hidden, file, password, button and
  // CSRF-like inputs are never listed, so they can never be stored.
  function fieldsOf(form) {
    return [].filter.call(form.elements, function (el) {
      if (!el.name || el.disabled) return false;
      if (el.tagName === "SELECT") return !el.multiple;
      if (el.tagName === "TEXTAREA") return true;
      return el.tagName === "INPUT" && TYPED.test(el.type);
    });
  }
  function isCheck(el) { return el.type === "checkbox" || el.type === "radio"; }
  function defaultIndex(sel) {
    for (var i = 0; i < sel.options.length; i++) if (sel.options[i].defaultSelected) return i;
    return 0;
  }
  // differs: the field no longer shows what the server rendered.
  function differs(el) {
    if (isCheck(el)) return el.checked !== el.defaultChecked;
    if (el.tagName === "SELECT") return el.selectedIndex !== defaultIndex(el);
    return el.value !== el.defaultValue;
  }
  // blankDefault: the server left the field empty, unchecked, or on its first option.
  // data-draft-default marks a value the server rendered only as the plain default
  // (a date that is today on a fresh form), which counts as blank.
  function blankDefault(el) {
    if (el.hasAttribute("data-draft-default")) return true;
    if (isCheck(el)) return !el.defaultChecked;
    if (el.tagName === "SELECT") {
      var i = defaultIndex(el);
      return i === 0 || el.options[i].value === "";
    }
    return el.defaultValue === "";
  }
  function valueOf(el) {
    if (isCheck(el)) return el.checked ? (el.type === "radio" ? el.value : true) : "";
    return el.value;
  }
  // Mirrors internal/money.Parse: positive rupees with optional ₹ prefix,
  // commas, decimal point (<=2 places, or <=5 with k/K), up to MaxMinor.
  function parseAmountMinor(input) {
    var s = String(input || "").trim();
    if (!s || s.charAt(0) === "-") return null;
    if (s.charAt(0) === "\u20b9") {
      s = s.slice(1).trim();
      if (!s || s.charAt(0) === "-") return null;
    }
    var shift = 2, last = s.charAt(s.length - 1);
    if (last === "k" || last === "K") {
      shift = 5;
      s = s.slice(0, -1);
      if (!s) return null;
    }
    var intDigits = "", fracDigits = "", seenDot = false;
    for (var i = 0; i < s.length; i++) {
      var ch = s.charAt(i);
      if (ch >= "0" && ch <= "9") {
        if (seenDot) fracDigits += ch; else intDigits += ch;
      } else if (ch === ",") {
        var prev = s.charAt(i - 1), next = s.charAt(i + 1);
        if (seenDot || i === 0 || i === s.length - 1 || prev === "," || prev === "." || next === ".") return null;
      } else if (ch === ".") {
        if (seenDot) return null;
        seenDot = true;
      } else {
        return null;
      }
    }
    if (!intDigits.length && !fracDigits.length) return null;
    if (fracDigits.length > shift) return null;
    intDigits = intDigits.replace(/^0+/, "");
    var minor = 0, MAX_MINOR = 99999999999;
    for (i = 0; i < intDigits.length; i++) {
      var d = intDigits.charCodeAt(i) - 48;
      if (minor > Math.floor((MAX_MINOR - d) / 10)) return null;
      minor = minor * 10 + d;
    }
    for (i = 0; i < shift; i++) {
      var fd = i < fracDigits.length ? fracDigits.charCodeAt(i) - 48 : 0;
      if (minor > Math.floor((MAX_MINOR - fd) / 10)) return null;
      minor = minor * 10 + fd;
    }
    return minor > 0 ? minor : null;
  }
  function collectApply(form) {
    var f = {};
    fieldsOf(form).forEach(function (el) {
      if (el.getAttribute("aria-invalid") === "true" && !differs(el)) return;
      var v = valueOf(el);
      if (v === "" || (el.type === "radio" && !el.checked)) return;
      if ((el.name === "min" || el.name === "max") && parseAmountMinor(v) === null) return;
      if ((el.name === "from" || el.name === "to") && !parseUTCDate(v)) return;
      f[el.name] = v;
    });
    if (f.from && f.to && !validRange(f.from, f.to)) {
      delete f.from;
      delete f.to;
    }
    var defFrom = form.getAttribute("data-default-from") || "";
    var defTo = form.getAttribute("data-default-to") || "";
    if (defFrom && defTo && f.from === defFrom && f.to === defTo) {
      delete f.from;
      delete f.to;
    }
    return f;
  }
  function collect(form) {
    if (form.hasAttribute("data-draft-apply")) return collectApply(form);
    var f = {}, owned = carry.get(form) || {};
    fieldsOf(form).forEach(function (el) {
      var v = valueOf(el);
      if (v === "" || (el.type === "radio" && !el.checked)) return;
      if ((el.name in owned) || (differs(el) && blankDefault(el))) f[el.name] = v;
    });
    return f;
  }
  function save(name) {
    delete timers[name];
    if (!scope()) return;
    var f = {};
    formsOf(name).forEach(function (form) { Object.assign(f, collect(form)); });
    if (Object.keys(f).length) write(name, f); else remove(name);
  }
  function schedule(name) {
    clearTimeout(timers[name]);
    timers[name] = setTimeout(function () { save(name); }, PAUSE);
  }
  function dirty(name) {
    return formsOf(name).some(function (form) { return fieldsOf(form).some(differs); }) || !!read(name);
  }

  function bar(form) { return form.querySelector("[data-draft-bar]"); }
  function line(form, which) {
    var b = bar(form);
    return b ? b.querySelector(which === "restored" ? "[data-draft-restored]" : "[data-draft-cleared]") : null;
  }
  function hideBar(form) {
    var b = bar(form);
    if (!b) return;
    b.hidden = true;
    [].forEach.call(b.querySelectorAll(".draft-line"), function (p) { p.hidden = true; });
  }
  // The bar opens first and the status line follows, so a screen reader sees the
  // text arrive in a live region that is already on the page.
  function showLine(form, which) {
    var b = bar(form), p = line(form, which);
    if (!b || !p) return;
    [].forEach.call(b.querySelectorAll(".draft-line"), function (x) { x.hidden = true; });
    b.hidden = false;
    setTimeout(function () { if (form.isConnected && !b.hidden) p.hidden = false; }, 60);
  }

  function restore(form) {
    var name = form.getAttribute("data-draft"), d = read(name), owned = {}, n = 0;
    if (d) {
      fieldsOf(form).forEach(function (el) {
        if (!(el.name in d.f)) return;
        var v = d.f[el.name];
        if (isCheck(el)) {
          var want = el.type === "radio" ? v === el.value : v === true;
          if (!want) return;
          if (el.checked) { owned[el.name] = v; return; }
          if (el.type === "radio" && fieldsOf(form).some(function (r) { return r.name === el.name && r.defaultChecked; })) return;
          if (!el.defaultChecked && !differs(el)) { el.checked = true; owned[el.name] = v; n++; }
          return;
        }
        if (typeof v !== "string") return;
        if (el.value === v) { owned[el.name] = v; return; }
        if (!blankDefault(el) || differs(el)) return; // the server put a value here: it wins
        if (el.tagName === "SELECT") {
          var opt = [].filter.call(el.options, function (o) { return o.value === v; })[0];
          if (!opt) return; // the option no longer exists
          el.value = v;
        } else {
          el.value = v;
        }
        owned[el.name] = v;
        n++;
      });
    }
    carry.set(form, owned);
    if (n > 0) showLine(form, "restored");
  }
  function parseUTCDate(s) {
    if (typeof s !== "string" || !/^\d{4}-\d{2}-\d{2}$/.test(s)) return null;
    var p = s.split("-"), y = +p[0], m = +p[1], d = +p[2];
    var dt = new Date(Date.UTC(y, m - 1, d));
    if (dt.getUTCFullYear() !== y || dt.getUTCMonth() !== m - 1 || dt.getUTCDate() !== d) return null;
    return dt;
  }
  function validRange(from, to) {
    var fdt = parseUTCDate(from), tdt = parseUTCDate(to);
    if (!fdt || !tdt) return false;
    var days = (tdt.getTime() - fdt.getTime()) / 86400000;
    return days >= 0 && days < MAX_RANGE_DAYS;
  }
  function buildApplyURL(form, rawFields) {
    var defFrom = form.getAttribute("data-default-from") || "";
    var defTo = form.getAttribute("data-default-to") || "";
    var kept = {}, hasExtra = false;
    fieldsOf(form).forEach(function (el) {
      var v = rawFields[el.name];
      if (typeof v !== "string" || v === "") return;
      if (el.tagName === "SELECT") {
        if (![].some.call(el.options, function (o) { return o.value === v; })) return;
      } else if (el.name === "from" || el.name === "to") {
        if (!parseUTCDate(v)) return;
      } else if (el.name === "min" || el.name === "max") {
        if (parseAmountMinor(v) === null) return;
      }
      kept[el.name] = v;
      if (el.name !== "from" && el.name !== "to") hasExtra = true;
    });
    if (kept.min && kept.max && parseAmountMinor(kept.min) > parseAmountMinor(kept.max)) {
      delete kept.min;
      delete kept.max;
      hasExtra = fieldsOf(form).some(function (el) {
        return el.name !== "from" && el.name !== "to" && (el.name in kept);
      });
    }
    var from = kept.from || "", to = kept.to || "";
    if (from && to && !validRange(from, to)) {
      from = "";
      to = "";
    }
    if (!from && defFrom) from = defFrom;
    if (!to && defTo) to = defTo;
    if (from && to && !validRange(from, to)) {
      from = defFrom;
      to = defTo;
    }
    var customDates = !!(from && to && (from !== defFrom || to !== defTo));
    if (!hasExtra && !customDates) return "";
    var params = new URLSearchParams();
    params.set("f", "1");
    if (from && to) {
      params.set("from", from);
      params.set("to", to);
    }
    fieldsOf(form).forEach(function (el) {
      if (el.name === "from" || el.name === "to") return;
      if (el.name in kept) params.set(el.name, kept[el.name]);
    });
    return (form.getAttribute("action") || "/ledger") + "?" + params.toString();
  }
  function initApplyForm(form) {
    var name = form.getAttribute("data-draft");
    var search = location.search;
    if (!search || search === "?") {
      var skip = sget(SKIP);
      sdel(SKIP);
      var rawUndo = sget(UNDO);
      if (skip === name && rawUndo) {
        try {
          var u = JSON.parse(rawUndo);
          if (u && u.scope === scope() && u.name === name && u.f && typeof u.f === "object") {
            applyUndo = u;
            showLine(form, "cleared");
            return;
          }
        } catch (_) { /* ignore malformed stash */ }
      }
      sdel(UNDO);
      var d = read(name);
      if (d) {
        var url = buildApplyURL(form, d.f);
        if (url) {
          sset(APPLIED, name);
          location.replace(url);
          return;
        }
        remove(name);
      }
      return;
    }
    sdel(SKIP);
    sdel(UNDO);
    var applied = sget(APPLIED);
    sdel(APPLIED);
    if (applied === name) showLine(form, "restored");
    save(name);
  }
  function init(rootEl) {
    if (!scope()) return;
    if (undoState && !undoState.origin.isConnected) undoState = null;
    [].forEach.call((rootEl || document).querySelectorAll("form[data-draft]"), function (form) {
      if (form.hasAttribute("data-draft-ready")) return;
      form.setAttribute("data-draft-ready", "");
      if (form.hasAttribute("data-draft-apply")) initApplyForm(form);
      else restore(form);
    });
  }

  function focusFirst(form) {
    var el = fieldsOf(form)[0];
    if (el && typeof el.focus === "function") el.focus({ preventScroll: true });
  }
  function clearForm(name, origin) {
    var forms = formsOf(name);
    undoState = {
      name: name,
      origin: origin,
      items: [].concat.apply([], forms.map(function (f) {
        return fieldsOf(f).map(function (el) { return { el: el, checked: el.checked, value: el.value }; });
      })),
      carries: forms.map(function (f) { return [f, carry.get(f)]; })
    };
    clearTimeout(timers[name]);
    delete timers[name];
    forms.forEach(function (f) {
      f.reset();
      carry.set(f, {});
      hideBar(f);
    });
    remove(name);
    showLine(origin, "cleared");
  }
  function undo(origin) {
    var u = undoState;
    undoState = null;
    if (!u) return;
    u.items.forEach(function (it) {
      if (!it.el.isConnected) return;
      if (isCheck(it.el)) it.el.checked = it.checked; else it.el.value = it.value;
    });
    u.carries.forEach(function (c) { if (c[0].isConnected && c[1]) carry.set(c[0], c[1]); });
    hideBar(origin);
    save(u.name);
  }

  function clearApplyForm(name, form) {
    clearTimeout(timers[name]);
    delete timers[name];
    var f = collectApply(form);
    if (!Object.keys(f).length) {
      var d = read(name);
      if (d) f = d.f;
    }
    if (Object.keys(f).length) {
      sset(UNDO, JSON.stringify({ scope: scope(), name: name, f: f }));
    }
    sset(SKIP, name);
    remove(name);
    sdel(APPLIED);
    location.assign(form.getAttribute("action") || "/ledger");
  }
  function undoApply(name, form) {
    var u = applyUndo;
    applyUndo = null;
    sdel(UNDO);
    if (!u || u.name !== name || !u.f || !Object.keys(u.f).length) {
      hideBar(form);
      return;
    }
    write(name, u.f);
    var url = buildApplyURL(form, u.f);
    if (!url) {
      remove(name);
      hideBar(form);
      return;
    }
    sset(APPLIED, name);
    location.replace(url);
  }

  document.addEventListener("input", edited);
  document.addEventListener("change", edited);
  function edited(e) {
    var form = e.target.closest && e.target.closest("form[data-draft]");
    if (!form || !fieldsOf(form).some(function (el) { return el === e.target; })) return;
    if (form.hasAttribute("data-draft-apply") && (applyUndo || sget(UNDO))) {
      applyUndo = null;
      sdel(UNDO);
      hideBar(form);
    }
    if (undoState) { // a new edit drops the undo
      hideBar(undoState.origin);
      undoState = null;
    }
    schedule(form.getAttribute("data-draft"));
  }

  document.addEventListener("click", function (e) {
    var t = e.target.closest ? e.target.closest("[data-draft-clear], [data-draft-undo], form[data-draft] a[href='/add'], form[data-draft-apply] a[href='/ledger']") : null;
    if (!t) return;
    var form = t.closest("form[data-draft]");
    if (!form) return;
    var name = form.getAttribute("data-draft");
    if (form.hasAttribute("data-draft-apply")) {
      if (t.hasAttribute("data-draft-clear")) clearApplyForm(name, form);
      else if (t.hasAttribute("data-draft-undo")) undoApply(name, form);
      else {
        clearTimeout(timers[name]);
        delete timers[name];
        remove(name);
        sdel(APPLIED);
        sdel(SKIP);
        sdel(UNDO);
        applyUndo = null;
      }
      return;
    }
    if (t.hasAttribute("data-draft-clear")) { clearForm(name, form); focusFirst(form); }
    else if (t.hasAttribute("data-draft-undo")) { undo(form); focusFirst(form); }
    else remove(name); // the Add form's Clear link reloads /add: drop the draft first
  });

  // Esc clears a form that has something to clear, unless opted out
  // (data-draft-no-esc), another control already used the key (quick-add
  // suggestions), or a dialog is open.
  document.addEventListener("keydown", function (e) {
    if (e.key !== "Escape" || e.defaultPrevented || e.isComposing) return;
    if (document.querySelector("dialog[open]")) return;
    var form = e.target.closest && e.target.closest("form[data-draft]");
    if (!form) return;
    if (form.hasAttribute("data-draft-no-esc")) {
      if (e.target.type === "search") e.preventDefault();
      return;
    }
    var list = document.getElementById("quick-suggest");
    if (list && !list.hidden) return;
    var name = form.getAttribute("data-draft");
    if (!dirty(name)) return;
    e.preventDefault();
    clearForm(name, form);
  });

  // Save pending typing before a request leaves, so a quick Enter loses nothing.
  // A plain (non-htmx) Mark paid post cannot be judged here: note it and decide on
  // the next page. Sign-out removes every draft of every account.
  document.addEventListener("submit", function (e) {
    var form = e.target;
    if (!form || !form.matches) return;
    if (form.matches('form[action="/logout"]')) { removeAll(); return; }
    if (!form.matches("form[data-draft]")) return;
    var name = form.getAttribute("data-draft");
    if (timers[name]) { clearTimeout(timers[name]); save(name); }
    if (form.hasAttribute("data-draft-clear-on-success") && !form.hasAttribute("hx-post")) {
      try { sessionStorage.setItem(PENDING, key(name)); } catch (_) { /* storage unavailable */ }
    }
  });
  // A saved response (2xx) clears the draft before the swap, so the fresh form that
  // comes back is not refilled. A 422 keeps it. The quick-add form is not marked
  // data-draft-clear-on-success: /parse also answers 200 but only proposes.
  document.addEventListener("htmx:beforeSwap", function (e) {
    var d = e.detail, form = d && d.requestConfig && d.requestConfig.elt;
    if (!form || !form.matches || !form.matches("form[data-draft-clear-on-success]")) return;
    var status = d.xhr ? d.xhr.status : 0;
    if (status < 200 || status > 299) return;
    var name = form.getAttribute("data-draft");
    clearTimeout(timers[name]);
    delete timers[name];
    remove(name);
  });
  document.addEventListener("htmx:afterSwap", function () { init(document); });
  document.addEventListener("htmx:oobAfterSwap", function () { init(document); });

  // The previous page posted a covered form without htmx. If this page shows the
  // same form again the save failed validation and the draft stays; otherwise it was saved.
  function settlePending() {
    try {
      var k = sessionStorage.getItem(PENDING);
      if (!k) return;
      sessionStorage.removeItem(PENDING);
      var own = PREFIX + scope() + ".";
      if (!scope() || k.indexOf(own) !== 0) return;
      var name = k.slice(own.length);
      if (!formsOf(name).length) localStorage.removeItem(k);
    } catch (_) { /* storage unavailable */ }
  }
  if (document.querySelector("[data-clear-drafts]")) removeAll();
  settlePending();
  init(document);
})();
// Summary period dropdown (NS-098, SF-4): choosing a preset applies it at once.
// The Custom option has an empty value and is ignored.
(function () {
  var sel = document.querySelector("[data-summary-period]");
  if (!sel) return;
  sel.addEventListener("change", function () {
    var href = sel.value;
    if (href && href.indexOf("/summary?") === 0) {
      window.location.assign(href);
    }
  });
})();

// Calculator dialog (NS-115): no arithmetic, formatting or text building here.
(function () {
  var dlg = document.getElementById("calc-dialog");
  if (!dlg || typeof dlg.showModal !== "function") return;
  var tape = document.getElementById("calc-tape");
  var expr = document.getElementById("calc-expr");
  var statusEl = document.getElementById("calc-status");
  var announceEl = document.getElementById("calc-announce");
  var useBtn = dlg.querySelector("[data-calc-use]");
  var workingBox = dlg.querySelector("[data-calc-working]");
  var workingWrap = dlg.querySelector("[data-calc-working-wrap]");
  if (!tape || !expr || !statusEl || !useBtn || !workingBox || !workingWrap) return;

  var openerBtn = null, amountInput = null, noteInput = null, usedClose = false;
  var announceSetTimer = null, announceClearTimer = null;

  function cancelAnnounce() {
    if (announceSetTimer !== null) {
      clearTimeout(announceSetTimer);
      announceSetTimer = null;
    }
    if (announceClearTimer !== null) {
      clearTimeout(announceClearTimer);
      announceClearTimer = null;
    }
  }

  function announce(text) {
    if (!announceEl) return;
    cancelAnnounce();
    announceEl.textContent = "";
    if (!text) return;
    announceSetTimer = setTimeout(function () {
      announceSetTimer = null;
      announceEl.textContent = text;
      announceClearTimer = setTimeout(function () {
        announceClearTimer = null;
        announceEl.textContent = "";
      }, 5000);
    }, 100);
  }

  document.addEventListener("click", function (e) {
    var t = e.target;
    if (!t || !t.closest) return;
    var openBtn = t.closest("[data-calc-open]");
    if (openBtn) {
      var wrap = openBtn.closest("[data-calc]");
      var input = wrap ? wrap.querySelector("input") : null;
      if (!input) return;
      openerBtn = openBtn;
      amountInput = input;
      var form = openBtn.closest("form");
      noteInput = form ? form.querySelector('[name="note"]') : null;
      workingWrap.hidden = !noteInput;
      workingBox.checked = false;
      statusEl.textContent = "";
      cancelAnnounce();
      if (announceEl) announceEl.textContent = "";
      dlg.showModal();
      expr.focus();
      return;
    }
    if (t === dlg || (dlg.contains(t) && t.closest("[data-calc-close]"))) {
      dlg.close();
      return;
    }
    if (dlg.contains(t) && t.closest("[data-calc-clear]")) {
      tape.textContent = "";
      var ans = document.getElementById("calc-ans");
      if (ans) ans.value = "";
      useBtn.disabled = true;
      statusEl.textContent = "";
      expr.focus();
      return;
    }
    if (dlg.contains(t) && t.closest("[data-calc-use]")) {
      if (useBtn.disabled || !amountInput) return;
      var last = tape.lastElementChild;
      if (!last || !last.hasAttribute("data-result-plain") || last.hasAttribute("data-use-error")) return;
      var plain = last.getAttribute("data-result-plain");
      var nextNote = null;
      if (!workingWrap.hidden && workingBox.checked && noteInput) {
        var parts = [].map.call(tape.querySelectorAll("li[data-working]"), function (li) {
          return li.getAttribute("data-working");
        });
        var working = parts.join(" ; ");
        var sep = noteInput.tagName === "TEXTAREA" ? "\n" : " ; ";
        nextNote = noteInput.value ? noteInput.value + sep + working : working;
        if (Array.from(nextNote).length > 500) {
          statusEl.textContent = dlg.getAttribute("data-note-too-long") || "";
          return;
        }
      }
      amountInput.value = plain;
      amountInput.dispatchEvent(new Event("input", { bubbles: true }));
      if (nextNote !== null) {
        noteInput.value = nextNote;
        noteInput.dispatchEvent(new Event("input", { bubbles: true }));
      }
      var statusText = last.getAttribute("data-status") || "";
      statusEl.textContent = statusText;
      usedClose = true;
      dlg.close();
      amountInput.focus();
      announce(statusText);
    }
  });

  dlg.addEventListener("close", function () {
    if (!usedClose && openerBtn && openerBtn.isConnected) openerBtn.focus();
    usedClose = false;
  });

  document.addEventListener("htmx:afterSwap", function (e) {
    if (e.target !== tape) return;
    expr.value = "";
    expr.focus();
    var last = tape.lastElementChild;
    useBtn.disabled = !(last && last.hasAttribute("data-result-plain") && !last.hasAttribute("data-use-error"));
    tape.scrollTop = tape.scrollHeight;
    statusEl.textContent = "";
  });
})();

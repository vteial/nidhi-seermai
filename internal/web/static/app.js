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

  // Theme choice in the account panel.
  var control = document.querySelector("[data-theme-control]");
  if (control) {
    var themeKey = "nidhi-seermai.theme";
    var choices = control.querySelectorAll("[data-theme-value]");
    var mark = function (value) {
      choices.forEach(function (c) {
        c.setAttribute("aria-pressed", c.getAttribute("data-theme-value") === value ? "true" : "false");
      });
    };
    var saved = store(themeKey);
    mark(saved === "light" || saved === "dark" ? saved : "auto");
    choices.forEach(function (c) {
      c.addEventListener("click", function () {
        var value = c.getAttribute("data-theme-value");
        if (value === "light" || value === "dark") root.setAttribute("data-theme", value);
        else root.removeAttribute("data-theme");
        mark(value);
        try {
          if (value === "auto") localStorage.removeItem(themeKey);
          else localStorage.setItem(themeKey, value);
        } catch (_) {
          // Ignore storage errors.
        }
      });
    });
  }

  // Account panel (right-hand dialog opened from the avatar).
  var panel = document.getElementById("account-panel");
  var avatar = document.querySelector("[data-account-open]");
  if (panel && avatar && typeof panel.showModal === "function") {
    avatar.addEventListener("click", function () {
      root.classList.add("modal-is-open");
      panel.showModal();
    });
    panel.addEventListener("click", function (e) {
      if (e.target === panel || e.target.closest("[data-account-close]")) panel.close();
    });
    panel.addEventListener("close", function () {
      root.classList.remove("modal-is-open");
      avatar.focus();
    });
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

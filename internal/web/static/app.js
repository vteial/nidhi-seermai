(function () {
  var key = "nidhi-seermai.theme";
  var menus = document.querySelectorAll(".app-header details.dropdown");

  // Opening one header menu closes the other; a click outside or Escape closes both.
  menus.forEach(function (menu) {
    menu.addEventListener("toggle", function () {
      if (!menu.open) return;
      menus.forEach(function (other) {
        if (other !== menu) other.open = false;
      });
    });
  });
  document.addEventListener("click", function (e) {
    menus.forEach(function (menu) {
      if (menu.open && !menu.contains(e.target)) menu.open = false;
    });
  });
  document.addEventListener("keydown", function (e) {
    if (e.key !== "Escape") return;
    menus.forEach(function (menu) {
      if (!menu.open) return;
      menu.open = false;
      var summary = menu.querySelector("summary");
      if (summary) summary.focus();
    });
  });

  var control = document.querySelector("[data-theme-control]");
  if (!control) {
    return;
  }

  function applyTheme(value) {
    if (value === "light" || value === "dark") {
      document.documentElement.setAttribute("data-theme", value);
    } else {
      document.documentElement.removeAttribute("data-theme");
    }
  }

  var current = "auto";
  try {
    var saved = localStorage.getItem(key);
    if (saved === "light" || saved === "dark") {
      current = saved;
    }
  } catch (_) {
    // Ignore storage errors.
  }

  var choices = control.querySelectorAll("[data-theme-value]");
  function mark(value) {
    choices.forEach(function (choice) {
      choice.setAttribute("aria-pressed", choice.getAttribute("data-theme-value") === value ? "true" : "false");
    });
  }
  mark(current);
  choices.forEach(function (choice) {
    choice.addEventListener("click", function () {
      var value = choice.getAttribute("data-theme-value");
      applyTheme(value);
      mark(value);
      try {
        if (value === "auto") {
          localStorage.removeItem(key);
        } else {
          localStorage.setItem(key, value);
        }
      } catch (_) {
        // Ignore storage errors.
      }
      control.open = false;
      var summary = control.querySelector("summary");
      if (summary) summary.focus();
    });
  });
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

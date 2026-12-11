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

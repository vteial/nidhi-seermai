(function () {
  var key = "oorangadi.theme";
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

  var inputs = control.querySelectorAll('input[name="theme"]');
  inputs.forEach(function (input) {
    input.checked = input.value === current;
    input.addEventListener("change", function () {
      if (!input.checked) {
        return;
      }
      var choice = input.value;
      applyTheme(choice);
      try {
        localStorage.setItem(key, choice);
      } catch (_) {
        // Ignore storage errors.
      }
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

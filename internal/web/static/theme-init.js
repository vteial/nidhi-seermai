(function () {
  try {
    var key = "nidhi-seermai.theme";
    var oldKey = "oorangadi.theme";
    var pref = localStorage.getItem(key);
    if (pref !== "light" && pref !== "dark") {
      var old = localStorage.getItem(oldKey);
      // One-time carry-over from the pre-rename key (v1.6.0).
      if (pref === null && (old === "light" || old === "dark")) {
        localStorage.setItem(key, old);
        pref = old;
      }
    }
    if (localStorage.getItem(oldKey) !== null) localStorage.removeItem(oldKey);
    if (pref === "light" || pref === "dark") {
      document.documentElement.setAttribute("data-theme", pref);
    } else {
      document.documentElement.removeAttribute("data-theme");
    }
  } catch (_) {
    // Ignore storage errors when localStorage is unavailable.
  }
})();

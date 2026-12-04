(function () {
  try {
    var pref = localStorage.getItem("oorangadi.theme");
    if (pref === "light" || pref === "dark") {
      document.documentElement.setAttribute("data-theme", pref);
    } else {
      document.documentElement.removeAttribute("data-theme");
    }
  } catch (_) {
    // Ignore storage errors when localStorage is unavailable.
  }
})();

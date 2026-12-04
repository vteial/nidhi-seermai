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

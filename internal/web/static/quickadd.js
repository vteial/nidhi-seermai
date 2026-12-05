// Category suggestions for "#" tokens in the quick-add box (FR-AI9).
// Progressive enhancement: names come from data-categories, never from the network.
(function () {
  "use strict";
  var items = [], active = -1, start = 0;

  function $(id) { return document.getElementById(id); }
  function words(s) { return s.toLowerCase().split(/[^\p{L}\p{M}\p{N}]+/u).filter(Boolean); }
  function slug(name) {
    return (name.trim().split(/\s+/)[0] || "").toLowerCase().replace(/[^\p{L}\p{M}\p{N}]/gu, "");
  }

  function close() {
    var input = $("quick-text"), ul = $("quick-suggest");
    if (ul) { ul.hidden = true; ul.textContent = ""; }
    if (input) { input.setAttribute("aria-expanded", "false"); input.removeAttribute("aria-activedescendant"); }
    items = []; active = -1;
  }

  function mark() {
    var input = $("quick-text"), kids = $("quick-suggest").children;
    for (var i = 0; i < kids.length; i++) { kids[i].setAttribute("aria-selected", i === active ? "true" : "false"); }
    if (active >= 0) { input.setAttribute("aria-activedescendant", kids[active].id); }
    else { input.removeAttribute("aria-activedescendant"); }
  }

  function refresh() {
    var input = $("quick-text"), ul = $("quick-suggest");
    if (!input || !ul) { return; }
    var caret = input.selectionStart, m = /(^|\s)#([^\s#]*)$/.exec(input.value.slice(0, caret));
    if (!m) { return close(); }
    var typed = m[2].toLowerCase(), names = [];
    try { names = JSON.parse(input.getAttribute("data-categories") || "[]"); } catch (_) { names = []; }
    items = names.filter(function (n) {
      return n.toLowerCase().indexOf(typed) === 0 || words(n).some(function (w) { return w.indexOf(typed) === 0; });
    }).slice(0, 6);
    start = caret - typed.length - 1;
    active = -1;
    if (!items.length) { return close(); }
    ul.textContent = "";
    items.forEach(function (n, i) {
      var li = document.createElement("li");
      li.id = "quick-opt-" + i; li.setAttribute("role", "option"); li.setAttribute("data-i", i); li.textContent = n;
      ul.appendChild(li);
    });
    ul.hidden = false; input.setAttribute("aria-expanded", "true"); mark();
  }

  function accept(i) {
    var input = $("quick-text"), word = "#" + slug(items[i]) + " ";
    input.value = input.value.slice(0, start) + word + input.value.slice(input.selectionStart);
    input.selectionStart = input.selectionEnd = start + word.length;
    close(); input.focus();
  }

  document.addEventListener("keydown", function (e) {
    var ul = $("quick-suggest");
    if (e.target.id !== "quick-text" || !ul || ul.hidden || !items.length) { return; }
    var n = items.length;
    if (e.key === "ArrowDown") { active = (active + 1) % n; mark(); e.preventDefault(); }
    else if (e.key === "ArrowUp") { active = active <= 0 ? n - 1 : active - 1; mark(); e.preventDefault(); }
    else if (e.key === "Enter" && active >= 0) { e.preventDefault(); accept(active); }
    else if (e.key === "Tab" && !e.shiftKey) { e.preventDefault(); accept(active >= 0 ? active : 0); }
    else if (e.key === "Escape") { e.preventDefault(); close(); }
  });
  document.addEventListener("input", function (e) { if (e.target.id === "quick-text") { refresh(); } });
  document.addEventListener("keyup", function (e) {
    if (e.target.id === "quick-text" && /^(ArrowLeft|ArrowRight|Home|End)$/.test(e.key)) { refresh(); }
  });
  document.addEventListener("mousedown", function (e) { if (e.target.closest("#quick-suggest")) { e.preventDefault(); } });
  document.addEventListener("click", function (e) {
    var li = e.target.closest("#quick-suggest li");
    if (li) { accept(+li.getAttribute("data-i")); } else if (e.target.id === "quick-text") { refresh(); } else { close(); }
  });
  document.addEventListener("focusout", function (e) {
    if (e.target.id === "quick-text" && !(e.relatedTarget && e.relatedTarget.closest("#quick-suggest"))) { close(); }
  });
})();

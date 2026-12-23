(function () {
  "use strict";
  var nav = document.getElementById("toc");
  if (!nav) return;
  var list = nav.querySelector("ul");

  // Headings from the content column only, so the rail never lists itself.
  var scope = document.querySelector("[data-toc-scope]") || document;
  var heads = Array.prototype.slice.call(scope.querySelectorAll("h2, h3"))
                   .filter(function (h) { return !h.closest(".toc"); });

  // Threshold: more than two sections, OR longer than one
  // screen. A two-section page that fits on screen does not need a rail, and a
  // rail on a short page is furniture.
  var longer = document.documentElement.scrollHeight > window.innerHeight * 1.25;
  if (heads.length < 3 && !(heads.length >= 2 && longer)) return;

  function slug(t) {
    return t.toLowerCase().trim().replace(/[^\w\s-]/g, "").replace(/\s+/g, "-").slice(0, 60);
  }

  var seen = {};
  heads.forEach(function (h) {
    if (!h.id) {
      var base = slug(h.textContent) || "section";
      seen[base] = (seen[base] || 0) + 1;
      h.id = seen[base] > 1 ? base + "-" + seen[base] : base;
    }
    var li = document.createElement("li");
    var a = document.createElement("a");
    a.href = "#" + h.id;
    a.textContent = h.textContent.trim();
    a.setAttribute("data-depth", h.tagName === "H3" ? "3" : "2");
    li.appendChild(a);
    list.appendChild(li);
  });

  nav.setAttribute("data-shown", "");

  var links = {};
  Array.prototype.forEach.call(list.querySelectorAll("a"), function (a) {
    links[a.getAttribute("href").slice(1)] = a;
  });

  function markOnly(id) {
    for (var k in links) links[k].removeAttribute("aria-current");
    if (links[id]) links[id].setAttribute("aria-current", "true");
  }

  // Mark what is being READ, not what was last clicked: the topmost heading
  // that has passed the top of the viewport. A plain "is it visible" test
  // marks whichever section entered last, which on a fast scroll is the wrong
  // one and on a short final section is never the right one.
  function current() {
    var best = heads[0], i;
    for (i = 0; i < heads.length; i++) {
      if (heads[i].getBoundingClientRect().top <= 96) best = heads[i];
      else break;
    }
    // At the very bottom, the last section is the one you are in even if its
    // heading never crossed the line.
    if (window.innerHeight + window.scrollY >= document.documentElement.scrollHeight - 4) {
      best = heads[heads.length - 1];
    }
    return best && best.id;
  }

  var ticking = false;
  function onScroll() {
    if (ticking) return;
    ticking = true;
    window.requestAnimationFrame(function () { markOnly(current()); ticking = false; });
  }

  window.addEventListener("scroll", onScroll, { passive: true });
  window.addEventListener("resize", onScroll, { passive: true });
  markOnly(current());
}());

// On a narrow screen the contents list starts folded.
{
  const d = document.querySelector(".toc details");
  if (d && innerWidth < 960) d.open = false;
}

// Enlarge shows a copy of the whole figure, circles included. The copy drops
// its ids, so links to a circle still find the one on the page.
{
  const dlg = document.getElementById("dlg");
  for (const b of document.querySelectorAll(".enlarge")) {
    b.onclick = () => {
      const copy = b.closest("figure").querySelector(".term-scroll").cloneNode(true);
      for (const e of copy.querySelectorAll("[id]")) e.removeAttribute("id");
      dlg.querySelector(".slot").replaceChildren(copy);
      dlg.showModal();
    };
  }
  dlg.querySelector(".closebtn").onclick = () => dlg.close();
}

// The menu scrolls sideways on a phone; start it at the current page.
{
  const nav = document.querySelector(".site"), here = nav.querySelector("[aria-current]");
  if (here) nav.scrollLeft = here.offsetLeft - nav.offsetLeft - (nav.clientWidth - here.clientWidth) / 2;
}

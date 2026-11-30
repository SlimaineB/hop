(function () {
  "use strict";

  const page = document.getElementById("server-page");
  if (!page || page.dataset.checking !== "1") return;

  const params = new URLSearchParams(window.location.search);
  const name = params.get("name");
  if (!name) return;
  if (params.get("check") === "1") return;

  const url = new URL(window.location.href);
  url.searchParams.set("check", "1");

  const loading = document.getElementById("server-checking");

  fetch(url.toString(), { headers: { Accept: "text/html" } })
    .then(function (response) {
      if (!response.ok) throw new Error("HTTP " + response.status);
      return response.text();
    })
    .then(function (html) {
      const doc = new DOMParser().parseFromString(html, "text/html");
      const next = doc.getElementById("server-page");
      if (next) page.replaceWith(next);
    })
    .catch(function (error) {
      if (loading) {
        loading.innerHTML =
          '<div class="card-head"><h2>Checks</h2><span class="pill err">error</span></div>' +
          '<p class="muted">Checks unavailable: ' +
          window.hop.escapeHTML(error.message || "unknown error") +
          "</p>";
      }
    });
})();

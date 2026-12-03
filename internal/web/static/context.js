(function () {
  "use strict";

  function toast(message, error) {
    if (window.hop && typeof window.hop.toast === "function") {
      window.hop.toast(message, error);
    } else if (error) {
      console.error(message);
    }
  }

  const select = document.getElementById("hop-context-select");
  if (select) {
    const current = select.value;
    select.addEventListener("change", function () {
      const name = select.value;
      select.disabled = true;
      select.setAttribute("aria-busy", "true");
      fetch("/__hop/context", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        credentials: "same-origin",
        body: JSON.stringify({ name: name })
      }).then(function (response) {
        if (!response.ok) throw new Error("context switch failed");
        window.location.reload();
      }).catch(function (error) {
        select.value = current;
        select.disabled = false;
        select.removeAttribute("aria-busy");
        toast("Could not switch hop context", true);
        console.error(error);
      });
    });
  }

  const add = document.getElementById("hop-context-add");
  if (!add) return;

  add.addEventListener("click", function () {
    const name = window.prompt("New hop context name");
    if (name === null) return;
    const trimmed = name.trim();
    if (!trimmed) return;
    add.disabled = true;
    fetch("/__hop/contexts", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      credentials: "same-origin",
      body: JSON.stringify({ name: trimmed })
    }).then(function (response) {
      if (!response.ok) {
        return response.text().then(function (message) {
          throw new Error(message || "context creation failed");
        });
      }
      window.location.reload();
    }).catch(function (error) {
      add.disabled = false;
      toast("Could not create hop context", true);
      console.error(error);
    });
  });
})();

(function () {
  "use strict";

  document.addEventListener("hop:config-changed", function (event) {
    if (!event.detail || event.detail.section !== "connections") return;
    window.location.reload();
  });
})();

(function () {
  "use strict";

  const dialog = document.getElementById("alias-command-dialog");
  const title = document.getElementById("alias-command-title");
  const commandLine = document.getElementById("alias-command-line");
  const output = document.getElementById("alias-command-output");
  const status = document.getElementById("alias-command-status");
  const timeoutNode = document.getElementById("alias-command-timeout");
  const stop = document.getElementById("alias-command-stop");
  const closeButtons = document.querySelectorAll("[data-alias-command-close]");
  let controller = null;

  function setStatus(text, tone) {
    if (!status) return;
    status.textContent = text || "";
    status.className = "ap-command-status" + (tone ? " " + tone : "");
  }

  function appendOutput(text) {
    if (!output || !text) return;
    output.appendChild(document.createTextNode(text));
    output.scrollTop = output.scrollHeight;
  }

  function closeDialog() {
    if (controller) controller.abort();
    if (dialog && dialog.open) dialog.close();
  }

  function openDialog(name, command, timeout) {
    if (!dialog) return;
    title.textContent = name || "Command";
    commandLine.textContent = command || "";
    output.textContent = "";
    timeoutNode.textContent = timeout ? "timeout " + timeout : "";
    setStatus("starting", "");
    if (stop) stop.disabled = false;
    if (dialog.showModal && !dialog.open) dialog.showModal();
  }

  function handleEvent(line) {
    const raw = String(line || "").trim();
    if (!raw) return;
    let event;
    try {
      event = JSON.parse(raw);
    } catch (_) {
      appendOutput(raw + "\n");
      return;
    }
    if (event.type === "output") {
      appendOutput(event.data || "");
      return;
    }
    if (event.type === "start") {
      setStatus("running" + (event.timeout ? " · " + event.timeout : ""), "");
      return;
    }
    if (event.type === "exit") {
      const code = Number(event.code || 0);
      if (event.error) appendOutput("\n[" + event.error + "]\n");
      if (!output.textContent) appendOutput("(no output)\n");
      setStatus(code === 0 ? "done · exit 0" : "exit " + code, code === 0 ? "ok" : "err");
      if (stop) stop.disabled = true;
    }
  }

  async function runAlias(button) {
    const name = button.getAttribute("data-alias-run") || "";
    if (!name) return;
    const card = button.closest("[data-alias-name]");
    const commandNode = card ? card.querySelector(".alias-target code") : null;
    const command = commandNode ? commandNode.textContent : "";
    if (button.getAttribute("data-alias-confirm") === "1") {
      if (!window.confirm('Run "' + name + '"?\n\n' + command)) return;
    }
    if (controller) controller.abort();
    const current = new AbortController();
    controller = current;
    button.disabled = true;
    openDialog(name, command, card ? card.getAttribute("data-alias-timeout") || "" : "");
    try {
      const response = await fetch("/api/alias/command", {
        method: "POST",
        headers: { "Content-Type": "application/json", Accept: "application/x-ndjson" },
        body: JSON.stringify({ name: name }),
        signal: current.signal
      });
      if (!response.ok) {
        const payload = await response.json().catch(function () { return {}; });
        throw new Error(payload.error || "command request failed (" + response.status + ")");
      }
      if (!response.body) throw new Error("streaming output is not supported by this browser");
      const reader = response.body.getReader();
      const decoder = new TextDecoder();
      let buffer = "";
      while (true) {
        const chunk = await reader.read();
        if (chunk.done) break;
        buffer += decoder.decode(chunk.value, { stream: true });
        const lines = buffer.split("\n");
        buffer = lines.pop() || "";
        lines.forEach(function (line) {
          if (controller === current) handleEvent(line);
        });
      }
      buffer += decoder.decode();
      if (buffer.trim() && controller === current) handleEvent(buffer);
    } catch (error) {
      if (controller !== current) return;
      if (error.name === "AbortError") {
        setStatus("stopped", "warn");
      } else {
        setStatus(error.message || "failed", "err");
        appendOutput("\n[error] " + (error.message || "failed") + "\n");
      }
    } finally {
      button.disabled = false;
      if (controller === current) {
        controller = null;
        if (stop) stop.disabled = true;
      }
    }
  }

  document.querySelectorAll("[data-alias-run]").forEach(function (button) {
    button.addEventListener("click", function () {
      runAlias(button);
    });
  });
  closeButtons.forEach(function (button) {
    button.addEventListener("click", closeDialog);
  });
  if (stop) {
    stop.addEventListener("click", function () {
      if (controller) controller.abort();
    });
  }
  if (dialog) {
    dialog.addEventListener("close", function () {
      if (controller) controller.abort();
    });
  }

  const runName = new URLSearchParams(window.location.search).get("run");
  if (runName) {
    const target = Array.prototype.slice.call(document.querySelectorAll("[data-alias-run]")).find(function (button) {
      return button.getAttribute("data-alias-run") === runName;
    });
    if (target) {
      const clean = window.location.pathname + window.location.hash;
      history.replaceState(null, "", clean);
      target.click();
    }
  }
})();

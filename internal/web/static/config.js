(function () {
  "use strict";

  const el = function (id) { return document.getElementById(id); };
  const editor = el("config-yaml");
  const saveButton = el("config-save");
  const reloadButton = el("config-reload");
  const status = el("config-status");
  const message = el("config-message");
  const pathNode = el("config-path");
  const metaNode = el("config-meta");
  const warningNode = el("config-warning");
  const summaryNode = el("config-summary");
  const lineCount = el("config-line-count");
  const revisionNode = el("config-revision");
  const fileState = el("config-file-state");
  const contextsSection = el("config-contexts");
  const contextsList = el("config-contexts-list");
  const contextsNote = el("config-contexts-note");
  const contextsSave = el("config-contexts-save");
  const loginsSection = el("config-logins");
  const loginsList = el("config-logins-list");
  const loginsNote = el("config-logins-note");
  const loginForm = el("config-login-form");
  const loginName = el("config-login-name");
  const loginTitle = el("config-login-title");
  const loginCommand = el("config-login-command");
  const loginDescription = el("config-login-description");
  const fields = [
    ["apps", "Apps"],
    ["servers", "Servers"],
    ["shortcuts", "Shortcuts"],
    ["providers", "Providers"],
    ["kubeconfigs", "Kubeconfigs"],
    ["workspaces", "Workspaces"],
    ["git_roots", "Git roots"],
    ["registries", "Registries"],
    ["plugins", "Plugins"]
  ];
  const state = {
    revision: "",
    original: "",
    readOnly: false,
    dirty: false,
    busy: false,
    loaded: false,
    kubeContexts: null,
    kubeDirty: false,
    kubeReadOnly: false,
    loginReadOnly: false
  };

  function setStatus(text, tone) {
    status.textContent = text || "";
    status.className = "config-status" + (tone ? " " + tone : "");
  }

  function setMessage(text, tone) {
    message.textContent = text || "";
    message.className = "config-message" + (tone ? " " + tone : "");
  }

  function setBusy(value) {
    state.busy = value;
    reloadButton.disabled = value;
    saveButton.disabled = value || state.readOnly || !state.dirty;
    editor.readOnly = value || state.readOnly;
  }

  function updateDirty() {
    state.dirty = editor.value !== state.original;
    saveButton.disabled = state.busy || state.readOnly || !state.dirty;
    updateLineCount();
    if (!state.loaded) return;
    if (state.dirty) {
      setStatus("modified", "warn");
    } else {
      setStatus(state.readOnly ? "read only" : "synced", state.readOnly ? "warn" : "ok");
    }
  }

  function updateLineCount() {
    const count = editor.value ? editor.value.split("\n").length : 0;
    lineCount.textContent = count + (count === 1 ? " line" : " lines");
  }

  function fmtTime(value) {
    if (!value) return "";
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return "";
    return date.toLocaleString();
  }

  function renderSummary(summary) {
    summaryNode.textContent = "";
    fields.forEach(function (entry) {
      const item = document.createElement("span");
      item.className = "config-summary-item";
      const value = document.createElement("b");
      value.textContent = String(Number((summary || {})[entry[0]] || 0));
      const label = document.createElement("em");
      label.textContent = entry[1];
      item.appendChild(value);
      item.appendChild(label);
      summaryNode.appendChild(item);
    });
  }

  function renderKubeContexts(view) {
    if (!contextsSection || !contextsList) return;
    const contexts = (view && view.contexts) || [];
    const readOnly = Boolean(view && view.read_only);
    state.kubeContexts = view || null;
    state.kubeReadOnly = readOnly;
    state.kubeDirty = false;
    contextsList.textContent = "";
    if (!contexts.length) {
      const empty = document.createElement("p");
      empty.className = "config-context-empty";
      empty.textContent = (view && view.error) || "No Kubernetes contexts found in the configured kubeconfigs.";
      contextsList.appendChild(empty);
    }
    contexts.forEach(function (context) {
      const label = document.createElement("label");
      label.className = "config-context-item";
      label.dataset.context = context.name;
      const input = document.createElement("input");
      input.type = "checkbox";
      input.checked = Boolean(context.included);
      input.disabled = readOnly;
      input.addEventListener("change", function () {
        state.kubeDirty = true;
        updateContextDirty();
      });
      const name = document.createElement("span");
      name.className = "context-name";
      name.textContent = context.display || context.name;
      name.title = context.name;
      const meta = document.createElement("span");
      meta.className = "context-meta";
      meta.textContent = context.env || context.cluster || "";
      label.appendChild(input);
      label.appendChild(name);
      label.appendChild(meta);
      contextsList.appendChild(label);
    });
    if (contextsNote) {
      if (readOnly) {
        contextsNote.textContent = "This instance has no editable config file.";
      } else if (view && view.error) {
        contextsNote.textContent = view.error;
      } else {
        contextsNote.textContent = "Uncheck a context to add it to kube.exclude_contexts.";
      }
    }
    contextsSection.hidden = false;
    updateContextDirty();
  }

  function updateContextDirty() {
    if (!contextsSave) return;
    contextsSave.disabled = state.kubeReadOnly || !state.kubeDirty;
    if (contextsSection) contextsSection.classList.toggle("dirty", state.kubeDirty);
    contextsSave.textContent = "Save selection";
  }

  function loadKubeContexts() {
    if (!contextsSection) return;
    fetch("/api/kube-contexts", { headers: { Accept: "application/json" } })
      .then(function (response) {
        return response.json().catch(function () { return {}; }).then(function (body) {
          if (!response.ok) throw new Error(body.error || "kube contexts request failed");
          return body;
        });
      })
      .then(renderKubeContexts)
      .catch(function (error) {
        contextsSection.hidden = false;
        contextsList.textContent = "";
        const empty = document.createElement("p");
        empty.className = "config-context-empty";
        empty.textContent = error.message;
        contextsList.appendChild(empty);
      });
  }

  function saveKubeContexts() {
    if (!state.kubeContexts || state.kubeReadOnly || !state.kubeDirty) return;
    const excluded = [];
    contextsList.querySelectorAll(".config-context-item").forEach(function (item) {
      const input = item.querySelector("input");
      if (input && !input.checked) excluded.push(item.dataset.context);
    });
    contextsSave.disabled = true;
    fetch("/api/kube-contexts", {
      method: "POST",
      headers: { Accept: "application/json", "Content-Type": "application/json" },
      body: JSON.stringify({ exclude: excluded })
    })
      .then(function (response) {
        return response.json().catch(function () { return {}; }).then(function (body) {
          if (!response.ok) throw new Error(body.error || "save failed");
          return body;
        });
      })
      .then(function (view) {
        renderKubeContexts(view);
        setMessage("Kubernetes context selection saved. Reload the page (multi-context) or restart hop web (single-context) to apply it.", "ok");
      })
      .catch(function (error) {
        contextsSave.disabled = false;
        setMessage(error.message, "err");
      });
  }

  function renderLogins(view) {
    if (!loginsSection || !loginsList) return;
    const services = (view && view.services) || [];
    const readOnly = Boolean(view && view.read_only);
    state.loginReadOnly = readOnly;
    loginsList.textContent = "";
    services.forEach(function (service) {
      const item = document.createElement("div");
      item.className = "config-context-item config-login-item";
      const name = document.createElement("span");
      name.className = "context-name";
      name.textContent = service.title && service.title !== service.name ? service.name + " · " + service.title : service.name;
      const meta = document.createElement("span");
      meta.className = "context-meta";
      meta.textContent = service.source === "config" ? "custom" : "builtin";
      const command = document.createElement("span");
      command.className = "config-login-command";
      command.textContent = service.command;
      command.title = service.description || service.command;
      item.appendChild(name);
      item.appendChild(meta);
      item.appendChild(command);
      if (service.source === "config" && !readOnly) {
        const remove = document.createElement("button");
        remove.type = "button";
        remove.className = "config-login-remove";
        remove.textContent = "Remove";
        remove.addEventListener("click", function () { removeLogin(service.name); });
        item.appendChild(remove);
      }
      loginsList.appendChild(item);
    });
    if (loginsNote) {
      loginsNote.textContent = readOnly
        ? "This instance has no editable config file; builtins only."
        : "Builtins (aws, gh, gcloud, az, docker, vault) are always available. Add your own command below.";
    }
    loginsSection.hidden = false;
    if (loginForm) loginForm.hidden = readOnly;
  }

  function loadLogins() {
    if (!loginsSection) return;
    fetch("/api/config/logins", { headers: { Accept: "application/json" } })
      .then(function (response) {
        return response.json().catch(function () { return {}; }).then(function (body) {
          if (!response.ok) throw new Error(body.error || "login providers request failed");
          return body;
        });
      })
      .then(renderLogins)
      .catch(function (error) {
        loginsSection.hidden = false;
        loginsList.textContent = "";
        const empty = document.createElement("p");
        empty.className = "config-context-empty";
        empty.textContent = error.message;
        loginsList.appendChild(empty);
      });
  }

  function submitLogin(event) {
    event.preventDefault();
    if (state.loginReadOnly) return;
    const payload = {
      name: loginName.value.trim(),
      title: loginTitle.value.trim(),
      command: loginCommand.value.trim(),
      description: loginDescription.value.trim()
    };
    if (!payload.name || !payload.command) {
      setMessage("Login name and command are required.", "err");
      return;
    }
    fetch("/api/config/logins", {
      method: "POST",
      headers: { Accept: "application/json", "Content-Type": "application/json" },
      body: JSON.stringify(payload)
    })
      .then(function (response) {
        return response.json().catch(function () { return {}; }).then(function (body) {
          if (!response.ok) throw new Error(body.error || "save failed");
          return body;
        });
      })
      .then(function (view) {
        renderLogins(view);
        loginForm.reset();
        setMessage("Login provider saved. Reloading config…", "ok");
        load();
      })
      .catch(function (error) { setMessage(error.message, "err"); });
  }

  function removeLogin(name) {
    if (!window.confirm("Remove login provider \"" + name + "\"?")) return;
    fetch("/api/config/logins?name=" + encodeURIComponent(name), { method: "DELETE", headers: { Accept: "application/json" } })
      .then(function (response) {
        return response.json().catch(function () { return {}; }).then(function (body) {
          if (!response.ok) throw new Error(body.error || "remove failed");
          return body;
        });
      })
      .then(function (view) {
        renderLogins(view);
        setMessage("Login provider removed. Reloading config…", "ok");
        load();
      })
      .catch(function (error) { setMessage(error.message, "err"); });
  }

  function applyView(view) {
    state.revision = view.revision || "";
    state.original = view.yaml || "";
    state.readOnly = Boolean(view.read_only);
    state.loaded = true;
    editor.value = state.original;
    editor.disabled = false;
    pathNode.textContent = view.path || "demo / read-only";
    renderSummary(view.summary);
    revisionNode.textContent = state.revision ? "rev " + state.revision.slice(0, 10) : "";

    const parts = [];
    if (view.read_only) {
      parts.push("read only");
    } else if (view.exists) {
      parts.push("loaded from disk");
    } else {
      parts.push("new file · save to create");
    }
    if (view.updated_at) parts.push("updated " + fmtTime(view.updated_at));
    if (view.error) parts.push("parse warning");
    metaNode.textContent = parts.join(" · ");

    const warning = view.error || "";
    warningNode.hidden = !warning;
    warningNode.textContent = warning;

    fileState.textContent = view.path ? view.path.split("/").pop() : "Demo configuration";
    setStatus(view.error ? "parse warning" : view.read_only ? "read only" : "synced", view.error || view.read_only ? "warn" : "ok");
    setMessage(view.read_only ? "This instance has no editable config file." : "Loaded. Edit YAML, then save.", view.read_only ? "err" : "");
    state.dirty = false;
    setBusy(false);
    updateDirty();
    loadKubeContexts();
    loadLogins();
  }

  function load() {
    if (state.busy) return;
    setBusy(true);
    setStatus("loading", "");
    setMessage("Reading config…", "");
    fetch("/api/config", { headers: { Accept: "application/json" } })
      .then(function (response) {
        return response.json().catch(function () { return {}; }).then(function (body) {
          if (!response.ok) throw new Error(body.error || "config request failed (" + response.status + ")");
          return body;
        });
      })
      .then(applyView)
      .catch(function (error) {
        state.loaded = true;
        editor.disabled = true;
        saveButton.disabled = true;
        setStatus("error", "err");
        setMessage(error.message, "err");
        warningNode.hidden = false;
        warningNode.textContent = error.message;
      })
      .finally(function () {
        setBusy(false);
      });
  }

  function save() {
    if (state.busy || state.readOnly || !state.dirty) return;
    setBusy(true);
    setStatus("validating", "");
    setMessage("Saving…", "");
    fetch("/api/config", {
      method: "POST",
      headers: {
        Accept: "application/json",
        "Content-Type": "application/json"
      },
      body: JSON.stringify({ revision: state.revision, yaml: editor.value })
    })
      .then(function (response) {
        return response.json().catch(function () { return {}; }).then(function (body) {
          if (!response.ok) {
            const error = new Error(body.error || "save failed (" + response.status + ")");
            error.status = response.status;
            throw error;
          }
          return body;
        });
      })
      .then(function (view) {
        state.revision = view.revision || state.revision;
        editor.value = view.yaml || editor.value;
        state.original = editor.value;
        state.dirty = false;
        revisionNode.textContent = state.revision ? "rev " + state.revision.slice(0, 10) : "";
        metaNode.textContent = "saved " + fmtTime(view.updated_at || new Date().toISOString());
        renderSummary(view.summary);
        warningNode.hidden = true;
        setMessage("Config saved to disk. Restart hop to apply changes that are read at startup.", "ok");
        setBusy(false);
        updateDirty();
        setStatus("saved", "ok");
        loadKubeContexts();
        loadLogins();
      })
      .catch(function (error) {
        setStatus(error.status === 409 ? "stale" : "error", "err");
        setMessage(error.message, "err");
        setBusy(false);
      });
  }

  function reload() {
    if (state.busy) return;
    if (state.dirty && !window.confirm("Discard unsaved changes and reload from disk?")) return;
    load();
  }

  editor.addEventListener("input", updateDirty);
  editor.addEventListener("keydown", function (event) {
    if (event.key === "Tab") {
      event.preventDefault();
      const start = editor.selectionStart;
      const end = editor.selectionEnd;
      editor.setRangeText("  ", start, end, "end");
      updateDirty();
    }
  });
  saveButton.addEventListener("click", save);
  reloadButton.addEventListener("click", reload);
  if (contextsSave) contextsSave.addEventListener("click", saveKubeContexts);
  if (loginForm) loginForm.addEventListener("submit", submitLogin);
  document.addEventListener("keydown", function (event) {
    if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "s") {
      event.preventDefault();
      save();
    }
  });
  window.addEventListener("beforeunload", function (event) {
    if (!state.dirty && !state.kubeDirty) return;
    event.preventDefault();
    event.returnValue = "";
  });

  load();
})();

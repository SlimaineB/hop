(function () {
  "use strict";

  let toastTimer = null;

  function toast(message, isError) {
    const element = document.getElementById("toast");
    if (!element) return;
    element.textContent = message;
    element.classList.toggle("error", Boolean(isError));
    element.hidden = false;
    requestAnimationFrame(function () {
      element.classList.add("show");
    });
    if (toastTimer) clearTimeout(toastTimer);
    toastTimer = setTimeout(function () {
      element.classList.remove("show");
      setTimeout(function () {
        element.hidden = true;
      }, 180);
    }, 2200);
  }

  async function copyText(text) {
    if (navigator.clipboard && window.isSecureContext) {
      try {
        await navigator.clipboard.writeText(text);
        return true;
      } catch (_) {
        // fall through to the legacy path
      }
    }
    try {
      const area = document.createElement("textarea");
      area.value = text;
      area.setAttribute("readonly", "");
      area.style.position = "fixed";
      area.style.opacity = "0";
      document.body.appendChild(area);
      area.select();
      const ok = document.execCommand("copy");
      document.body.removeChild(area);
      return ok;
    } catch (_) {
      return false;
    }
  }

  function initTabs() {
    document.querySelectorAll("[data-tabs]").forEach(function (root) {
      const tabs = Array.prototype.slice.call(root.querySelectorAll('[role="tab"]'));
      if (!tabs.length) return;
      const tablist = root.querySelector('[role="tablist"]');

      function panelFor(tab) {
        const id = tab.getAttribute("aria-controls");
        return id ? document.getElementById(id) : null;
      }

      function select(tab, focus, updateHash) {
        tabs.forEach(function (candidate) {
          const selected = candidate === tab;
          candidate.setAttribute("aria-selected", selected ? "true" : "false");
          candidate.tabIndex = selected ? 0 : -1;
          const panel = panelFor(candidate);
          if (panel) panel.hidden = !selected;
        });
        const activePanel = panelFor(tab);
        root.setAttribute("data-active-tab", activePanel ? activePanel.id.replace(/^panel-/, "") : "");
        if (focus) tab.focus();
        if (updateHash) {
          const slug = activePanel ? activePanel.id.replace(/^panel-/, "") : "";
          if (slug) {
            try {
              history.replaceState(null, "", "#" + slug);
            } catch (_) {
              window.location.hash = slug;
            }
          }
        }
      }

      tabs.forEach(function (tab) {
        tab.addEventListener("click", function () {
          select(tab, false, true);
        });
      });

      if (tablist) {
        tablist.addEventListener("keydown", function (event) {
          const current = tabs.indexOf(document.activeElement);
          if (current < 0) return;
          let next = current;
          if (event.key === "ArrowRight") next = (current + 1) % tabs.length;
          else if (event.key === "ArrowLeft") next = (current - 1 + tabs.length) % tabs.length;
          else if (event.key === "Home") next = 0;
          else if (event.key === "End") next = tabs.length - 1;
          else return;
          event.preventDefault();
          select(tabs[next], true, true);
        });
      }

      let initial = tabs.find(function (tab) {
        return tab.getAttribute("aria-selected") === "true";
      }) || tabs[0];
      const hash = window.location.hash.replace(/^#/, "");
      if (hash) {
        tabs.forEach(function (tab) {
          const panel = panelFor(tab);
          if (panel && panel.id.replace(/^panel-/, "") === hash) initial = tab;
        });
      }
      select(initial, false, false);
    });
  }

  document.addEventListener("click", function (event) {
    const button = event.target.closest("[data-copy]");
    if (!button) return;
    event.preventDefault();
    const text = button.getAttribute("data-copy") || "";
    copyText(text).then(function (ok) {
      toast(ok ? "Copied to clipboard" : "Copy failed", !ok);
    });
  });

  function escapeHTML(value) {
    return String(value == null ? "" : value).replace(/[&<>"']/g, function (character) {
      switch (character) {
        case "&": return "&amp;";
        case "<": return "&lt;";
        case ">": return "&gt;";
        case '"': return "&quot;";
        case "'": return "&#39;";
        default: return character;
      }
    });
  }

  function safeHref(value) {
    if (!value) return "";
    try {
      const url = new URL(value, window.location.origin);
      if (url.protocol === "http:" || url.protocol === "https:") {
        return url.href;
      }
    } catch (_) {
      return "";
    }
    return "";
  }

  function fmtNum(value) {
    return Number(value || 0).toLocaleString("en-US");
  }

  function fmtAge(iso) {
    if (!iso) return "—";
    const date = new Date(iso);
    if (Number.isNaN(date.getTime())) return "—";
    let seconds = Math.max(0, Math.floor((Date.now() - date.getTime()) / 1000));
    if (seconds < 60) return seconds + "s";
    const minutes = Math.floor(seconds / 60);
    if (minutes < 60) return minutes + "m";
    const hours = Math.floor(minutes / 60);
    if (hours < 24) return hours + "h";
    const days = Math.floor(hours / 24);
    if (days < 30) return days + "d";
    const months = Math.floor(days / 30);
    if (months < 12) return months + "mo";
    return Math.floor(months / 12) + "y";
  }

  function fmtDuration(ms) {
    const value = Number(ms || 0);
    if (value < 1) return "<1ms";
    if (value < 1000) return Math.round(value) + "ms";
    if (value < 60000) return (value / 1000).toFixed(2) + "s";
    return (value / 60000).toFixed(1) + "min";
  }

  function fmtCPU(value) {
    const millis = Number(value || 0);
    if (millis >= 1000) return (millis / 1000).toFixed(2) + "c";
    return Math.round(millis) + "m";
  }

  function fmtBytes(value) {
    const bytes = Number(value || 0);
    if (bytes <= 0) return "0 B";
    const units = ["B", "KiB", "MiB", "GiB", "TiB", "PiB"];
    let size = bytes;
    let unit = 0;
    while (size >= 1024 && unit < units.length - 1) {
      size /= 1024;
      unit++;
    }
    return (size >= 100 ? size.toFixed(0) : size >= 10 ? size.toFixed(1) : size.toFixed(2)) + " " + units[unit];
  }

  function shellQuote(value) {
    const text = String(value == null ? "" : value);
    if (text === "") return "''";
    if (/^[A-Za-z0-9_./:@%+=-]+$/.test(text)) return text;
    return "'" + text.replace(/'/g, "'\\''") + "'";
  }

  function applyTheme(theme) {
    const next = theme === "light" ? "light" : "dark";
    document.documentElement.setAttribute("data-theme", next);
    const button = document.getElementById("theme-toggle");
    if (button) {
      const label = next === "dark" ? "Switch to light theme" : "Switch to dark theme";
      button.setAttribute("aria-label", label);
      button.setAttribute("title", label);
    }
    try { localStorage.setItem("hop-theme", next); } catch (_) {}
  }

  const themeButton = document.getElementById("theme-toggle");
  if (themeButton) {
    applyTheme(document.documentElement.getAttribute("data-theme"));
    themeButton.addEventListener("click", function () {
      applyTheme(document.documentElement.getAttribute("data-theme") === "light" ? "dark" : "light");
    });
  }

  initTabs();


  const isMac = /Mac|iPhone|iPad|iPod/.test(navigator.platform || "");
  document.querySelectorAll(".topbar-search kbd").forEach(function (element) {
    element.textContent = isMac ? "⌘K" : "Ctrl K";
  });

  const palette = document.getElementById("palette");
  const paletteInput = document.getElementById("palette-input");
  const paletteResults = document.getElementById("palette-results");
  let paletteTimer = null;
  let paletteController = null;
  let paletteItems = [];
  let paletteIndex = 0;
  let paletteAliases = [];
  let paletteAliasesLoaded = false;
  let paletteAliasesPromise = null;

  function paletteKindPath(kind) {
    switch (kind) {
      case "pods": return "/kubernetes";
      case "servers": return "/servers";
      case "containers": return "/containers";
      case "repos": return "/git";
      case "packages": return "/images";
      case "deps": return "/packages";
      case "tickets": return "/tickets";
      case "aliases": return "/aliases";
      default: return "/search";
    }
  }

  function paletteTarget(section, item) {
    const payload = item.payload || {};
    if (section.kind === "aliases") {
      const alias = payload.alias || {};
      if ((alias.kind || "") === "link") {
        const href = safeHref(alias.url);
        if (href) return href;
      }
      return "/aliases#alias-" + encodeURIComponent(alias.name || item.title || "");
    }
    if (section.kind === "pods") {
      const pod = payload.pod || {};
      if (pod.context && pod.namespace && pod.name) {
        return "/pod?context=" + encodeURIComponent(pod.context) +
          "&namespace=" + encodeURIComponent(pod.namespace) +
          "&name=" + encodeURIComponent(pod.name);
      }
    }
    if (section.kind === "servers") {
      const server = payload.server || {};
      if (server.name) return "/server?name=" + encodeURIComponent(server.name);
    }
    const href = safeHref(item.url);
    if (href) return href;
    const path = paletteKindPath(section.kind);
    const query = item.title || "";
    return path + (query ? "?q=" + encodeURIComponent(query) : "");
  }

  function paletteSubtitle(section, item) {
    const parts = [];
    if (item.subtitle) parts.push(item.subtitle);
    if (item.description) parts.push(item.description);
    if (!parts.length) parts.push(section.title || section.kind);
    return parts.join(" · ");
  }

  function paletteAliasEntries(query) {
    const terms = String(query || "").toLowerCase().split(/\s+/).filter(Boolean);
    const out = [];
    paletteAliases.forEach(function (alias) {
      let target = alias.kind === "link" ? (alias.url || "") : (alias.command || "");
      if (alias.server) target += " " + alias.server;
      const text = [alias.name, alias.description, (alias.keywords || []).join(" "), target, alias.kind]
        .join(" ").toLowerCase();
      if (terms.length && !terms.every(function (term) { return text.indexOf(term) !== -1; })) return;
      out.push({
        section: { kind: "aliases", title: "Aliases" },
        item: {
          title: alias.name,
          icon: alias.icon || "",
          subtitle: alias.kind === "link" ? alias.url : alias.command,
          description: alias.description || (alias.keywords || []).join(" · "),
          payload: { alias: alias }
        }
      });
    });
    return out;
  }

  function loadPaletteAliases() {
    if (paletteAliasesLoaded) return Promise.resolve(paletteAliases);
    if (paletteAliasesPromise) return paletteAliasesPromise;
    paletteAliasesPromise = fetch("/api/aliases", { headers: { Accept: "application/json" } })
      .then(function (response) {
        if (!response.ok) return {};
        return response.json().catch(function () { return {}; });
      })
      .then(function (data) {
        paletteAliases = Array.isArray(data.aliases) ? data.aliases : [];
        paletteAliasesLoaded = true;
        return paletteAliases;
      })
      .catch(function () {
        paletteAliasesLoaded = true;
        return paletteAliases;
      });
    return paletteAliasesPromise;
  }

  function renderAliasPalette(query, remoteItems) {
    const aliases = paletteAliasEntries(query);
    paletteItems = aliases.concat(remoteItems || []).slice(0, 12);
    paletteIndex = 0;
    renderPalette();
  }

  const footerAliasesNode = document.getElementById("footer-aliases");
  let footerAliasItems = [];
  let footerAliases = [];
  let footerAliasLimit = 8;
  let footerClickTimer = null;
  let footerResizeTimer = null;
  const footerAliasModifier = /Mac|iPhone|iPad/.test(navigator.platform || "") ? "⌥" : "Alt+";
  const aliasEditor = {
    dialog: null,
    title: null,
    note: null,
    save: null,
    kind: null,
    alias: null,
    readOnly: true,
    saving: false
  };

  function aliasIconMarkup(alias) {
    const iconValue = String(alias.icon || "");
    if (/^(?:https?:)?\/\//i.test(iconValue) || /^\/(?!\/)/.test(iconValue) || /^data:image\//i.test(iconValue)) {
      return '<span class="footer-alias-icon"><img src="' + escapeHTML(iconValue) + '" alt=""></span>';
    }
    return '<span class="footer-alias-icon">' + escapeHTML(iconValue || (alias.kind === "link" ? "↗" : ">")) + "</span>";
  }

  function footerAliasCapacity() {
    const width = window.innerWidth || document.documentElement.clientWidth || 0;
    if (width <= 600) return 2;
    if (width <= 720) return 3;
    if (width <= 940) return 5;
    return 8;
  }

  function renderFooterAliases(aliases) {
    if (!footerAliasesNode) return;
    footerAliasItems = Array.isArray(aliases) ? aliases : [];
    footerAliasLimit = footerAliasCapacity();
    footerAliases = footerAliasItems.slice(0, footerAliasLimit);
    if (!footerAliases.length) {
      footerAliasesNode.hidden = true;
      footerAliasesNode.innerHTML = "";
      return;
    }
    let html = "";
    footerAliases.forEach(function (alias, index) {
      const shortcut = footerAliasModifier + (index + 1);
      const action = alias.kind === "link" ? "Open" : "Run";
      html += '<button class="footer-alias" type="button" data-footer-alias="' + index +
        '" aria-keyshortcuts="Alt+' + (index + 1) + '" title="' + escapeHTML(action + " " + alias.name + " (" + shortcut + ") · double-click or right-click to edit") + '">' +
        '<kbd>' + escapeHTML(shortcut) + '</kbd>' +
        aliasIconMarkup(alias) +
        '<span>' + escapeHTML(alias.name || "alias") + '</span>' +
        '</button>';
    });
    if (footerAliasItems.length > footerAliasLimit) {
      html += '<a class="footer-alias footer-alias-more" href="/aliases">+' + (footerAliasItems.length - footerAliasLimit) + '</a>';
    }
    footerAliasesNode.innerHTML = html;
    footerAliasesNode.hidden = false;
  }

  function refreshFooterAliases() {
    paletteAliasesLoaded = false;
    paletteAliasesPromise = null;
    return loadPaletteAliases().then(function (aliases) {
      renderFooterAliases(aliases);
      return aliases;
    });
  }

  function activateFooterAlias(alias) {
    if (!alias) return;
    if (alias.kind === "link") {
      const href = safeHref(alias.url);
      if (href) {
        window.open(href, "_blank", "noopener");
        return;
      }
    }
    const name = alias.name || "";
    window.location.assign("/aliases" + (name ? "?run=" + encodeURIComponent(name) : ""));
  }

  function aliasEditField(key) {
    return aliasEditor.dialog ? aliasEditor.dialog.querySelector('[data-alias-edit="' + key + '"]') : null;
  }

  function syncAliasEditorKind() {
    if (!aliasEditor.dialog || !aliasEditor.kind) return;
    const kind = aliasEditor.kind.value;
    aliasEditor.dialog.querySelectorAll("[data-alias-kind]").forEach(function (node) {
      node.hidden = node.getAttribute("data-alias-kind") !== kind;
    });
  }

  function ensureAliasEditor() {
    if (aliasEditor.dialog) return aliasEditor.dialog;
    const dialog = document.createElement("dialog");
    dialog.className = "alias-edit-dialog";
    dialog.id = "alias-edit-dialog";
    dialog.innerHTML = '<form class="alias-edit-form">' +
      '<header class="alias-edit-head">' +
        '<div><span class="section-kicker">footer alias</span><h2>Edit alias</h2></div>' +
        '<button class="ghost small" type="button" data-alias-edit-close aria-label="Close alias editor">Close</button>' +
      '</header>' +
      '<div class="alias-edit-grid">' +
        '<label><span>Name</span><input data-alias-edit="name" readonly></label>' +
        '<label><span>Type</span><select data-alias-edit="kind"><option value="link">Link</option><option value="command">Command</option></select></label>' +
        '<label class="alias-edit-wide" data-alias-kind="link"><span>URL</span><input data-alias-edit="url" placeholder="https://example.com" autocomplete="off"></label>' +
        '<label class="alias-edit-wide" data-alias-kind="command"><span>Command</span><input data-alias-edit="command" placeholder="systemctl restart checkout-api" autocomplete="off"></label>' +
        '<label><span>Icon</span><input data-alias-edit="icon" placeholder="📊 or https://example.com/icon.svg" autocomplete="off"></label>' +
        '<label><span>Keywords</span><input data-alias-edit="keywords" placeholder="metrics, dashboards" autocomplete="off"></label>' +
        '<label class="alias-edit-wide"><span>Description</span><input data-alias-edit="description" placeholder="What this alias does" autocomplete="off"></label>' +
        '<label data-alias-kind="command"><span>Server</span><input data-alias-edit="server" placeholder="local or VM name" autocomplete="off"></label>' +
        '<label data-alias-kind="command"><span>Timeout</span><input data-alias-edit="timeout" placeholder="5m" autocomplete="off"></label>' +
        '<label class="alias-edit-check" data-alias-kind="command"><input type="checkbox" data-alias-edit="confirm"><span>Ask before running</span></label>' +
      '</div>' +
      '<p class="alias-edit-note" data-alias-edit-note></p>' +
      '<footer class="alias-edit-foot">' +
        '<button class="ghost" type="button" data-alias-edit-close>Cancel</button>' +
        '<button class="primary" type="submit" data-alias-edit-save>Save</button>' +
      '</footer>' +
      '</form>';
    document.body.appendChild(dialog);
    aliasEditor.dialog = dialog;
    aliasEditor.title = dialog.querySelector("h2");
    aliasEditor.note = dialog.querySelector("[data-alias-edit-note]");
    aliasEditor.save = dialog.querySelector("[data-alias-edit-save]");
    aliasEditor.kind = dialog.querySelector('[data-alias-edit="kind"]');
    dialog.querySelectorAll("[data-alias-edit-close]").forEach(function (button) {
      button.addEventListener("click", function () { dialog.close(); });
    });
    aliasEditor.kind.addEventListener("change", syncAliasEditorKind);
    dialog.querySelector("form").addEventListener("submit", function (event) {
      event.preventDefault();
      saveAliasEditor();
    });
    dialog.addEventListener("close", function () {
      aliasEditor.alias = null;
      aliasEditor.saving = false;
    });
    return dialog;
  }

  function setAliasEditorValue(key, value) {
    const input = aliasEditField(key);
    if (!input) return;
    if (input.type === "checkbox") input.checked = Boolean(value);
    else input.value = value == null ? "" : String(value);
  }

  async function openAliasEditor(alias) {
    if (!alias) return;
    const dialog = ensureAliasEditor();
    aliasEditor.alias = alias;
    let view = null;
    let loadError = "";
    try {
      const response = await fetch("/api/config/visual", { headers: { Accept: "application/json" } });
      const payload = await response.json().catch(function () { return {}; });
      if (!response.ok) throw new Error(payload.error || "config request failed (" + response.status + ")");
      view = payload;
    } catch (error) {
      loadError = error.message || "config request failed";
    }
    const sections = (view && Array.isArray(view.sections)) ? view.sections : [];
    const section = sections.find(function (item) { return item.id === "aliases"; });
    const item = section && Array.isArray(section.items)
      ? section.items.find(function (candidate) { return String(candidate.name || "").toLowerCase() === String(alias.name || "").toLowerCase(); })
      : null;
    const source = item || {
      name: alias.name,
      icon: alias.icon,
      url: alias.url,
      command: alias.command,
      description: alias.description,
      keywords: alias.keywords,
      server: alias.server,
      confirm: alias.confirm,
      timeout: alias.timeout
    };
    aliasEditor.readOnly = !view || Boolean(view.read_only);
    aliasEditor.title.textContent = "Edit " + (alias.name || "alias");
    setAliasEditorValue("name", source.name || alias.name || "");
    setAliasEditorValue("icon", source.icon || "");
    setAliasEditorValue("url", source.url || "");
    setAliasEditorValue("command", source.command || "");
    setAliasEditorValue("description", source.description || "");
    setAliasEditorValue("keywords", Array.isArray(source.keywords) ? source.keywords.join(", ") : (source.keywords || ""));
    setAliasEditorValue("server", source.server || "");
    setAliasEditorValue("timeout", source.timeout || "");
    setAliasEditorValue("confirm", source.confirm === true);
    let kind = alias.kind === "link" ? "link" : "command";
    if (source.url && !source.command) kind = "link";
    if (source.command && !source.url) kind = "command";
    aliasEditor.kind.value = kind;
    dialog.querySelectorAll("input, select").forEach(function (input) {
      input.disabled = aliasEditor.readOnly;
    });
    const nameInput = aliasEditField("name");
    if (nameInput) nameInput.readOnly = true;
    aliasEditor.save.disabled = aliasEditor.readOnly;
    aliasEditor.save.textContent = "Save";
    aliasEditor.note.textContent = aliasEditor.readOnly
      ? (loadError ? "Could not load editable config: " + loadError : "Read-only or demo config. Start hop web with a writable config to edit aliases.")
      : "Changes are written to the hop config and reflected in the footer immediately.";
    syncAliasEditorKind();
    if (!dialog.open) dialog.showModal();
    const focus = aliasEditor.readOnly ? dialog.querySelector("[data-alias-edit-close]") : (kind === "link" ? aliasEditField("url") : aliasEditField("command"));
    if (focus) focus.focus();
  }

  async function saveAliasEditor() {
    if (!aliasEditor.alias || aliasEditor.readOnly || aliasEditor.saving) return;
    const name = (aliasEditField("name") && aliasEditField("name").value || "").trim();
    const kind = aliasEditor.kind.value;
    const url = (aliasEditField("url") && aliasEditField("url").value || "").trim();
    const command = (aliasEditField("command") && aliasEditField("command").value || "").trim();
    if (!name) {
      toast("Alias name is required", true);
      return;
    }
    if (kind === "link" && !url) {
      toast("URL is required for a link alias", true);
      return;
    }
    if (kind === "command" && !command) {
      toast("Command is required for a command alias", true);
      return;
    }
    const keywords = (aliasEditField("keywords") && aliasEditField("keywords").value || "")
      .split(",")
      .map(function (item) { return item.trim(); })
      .filter(Boolean);
    const item = {
      name: name,
      icon: (aliasEditField("icon") && aliasEditField("icon").value || "").trim(),
      url: kind === "link" ? url : "",
      command: kind === "command" ? command : "",
      description: (aliasEditField("description") && aliasEditField("description").value || "").trim(),
      keywords: keywords,
      server: kind === "command" ? (aliasEditField("server") && aliasEditField("server").value || "").trim() : "",
      confirm: kind === "command" && Boolean(aliasEditField("confirm") && aliasEditField("confirm").checked),
      timeout: kind === "command" ? (aliasEditField("timeout") && aliasEditField("timeout").value || "").trim() : ""
    };
    aliasEditor.saving = true;
    aliasEditor.save.disabled = true;
    aliasEditor.save.textContent = "Saving…";
    try {
      const response = await fetch("/api/config/visual", {
        method: "POST",
        headers: { Accept: "application/json", "Content-Type": "application/json" },
        body: JSON.stringify({ section: "aliases", item: item })
      });
      const payload = await response.json().catch(function () { return {}; });
      if (!response.ok) throw new Error(payload.error || "save failed");
      await refreshFooterAliases();
      aliasEditor.dialog.close();
      toast("Alias saved");
    } catch (error) {
      aliasEditor.note.textContent = error.message || "save failed";
      toast(error.message || "save failed", true);
    } finally {
      aliasEditor.saving = false;
      aliasEditor.save.disabled = aliasEditor.readOnly;
      aliasEditor.save.textContent = "Save";
    }
  }

  if (footerAliasesNode) {
    footerAliasesNode.addEventListener("click", function (event) {
      const button = event.target.closest("[data-footer-alias]");
      if (!button) return;
      event.preventDefault();
      if (footerClickTimer) clearTimeout(footerClickTimer);
      const index = Number(button.getAttribute("data-footer-alias"));
      footerClickTimer = setTimeout(function () {
        footerClickTimer = null;
        activateFooterAlias(footerAliases[index]);
      }, 250);
    });
    footerAliasesNode.addEventListener("dblclick", function (event) {
      const button = event.target.closest("[data-footer-alias]");
      if (!button) return;
      event.preventDefault();
      if (footerClickTimer) {
        clearTimeout(footerClickTimer);
        footerClickTimer = null;
      }
      openAliasEditor(footerAliases[Number(button.getAttribute("data-footer-alias"))]);
    });
    footerAliasesNode.addEventListener("contextmenu", function (event) {
      const button = event.target.closest("[data-footer-alias]");
      if (!button) return;
      event.preventDefault();
      if (footerClickTimer) {
        clearTimeout(footerClickTimer);
        footerClickTimer = null;
      }
      openAliasEditor(footerAliases[Number(button.getAttribute("data-footer-alias"))]);
    });
    window.addEventListener("resize", function () {
      if (footerResizeTimer) clearTimeout(footerResizeTimer);
      footerResizeTimer = setTimeout(function () {
        footerResizeTimer = null;
        if (footerAliasItems.length) renderFooterAliases(footerAliasItems);
      }, 150);
    });
    loadPaletteAliases().then(renderFooterAliases);
  }

  function renderPalette() {
    if (!paletteResults) return;
    if (!paletteItems.length) {
      const query = paletteInput ? paletteInput.value.trim() : "";
      paletteResults.innerHTML = '<div class="palette-empty">' +
        (query ? "No match across enabled sources." : "Type to search across every enabled source.") +
        "</div>";
      return;
    }
    let html = "";
    paletteItems.forEach(function (entry, index) {
      const item = entry.item;
      const iconValue = String(item.icon || "");
      const icon = iconValue || String(entry.section.kind || "?").slice(0, 2);
      const iconHTML = /^(?:https?:)?\/\//i.test(iconValue) || /^\/(?!\/)/.test(iconValue) || /^data:image\//i.test(iconValue)
        ? '<span class="palette-item-icon"><img src="' + escapeHTML(iconValue) + '" alt=""></span>'
        : '<span class="palette-item-icon">' + escapeHTML(icon) + "</span>";
      html += '<button class="palette-item' + (index === paletteIndex ? " active" : "") +
        '" type="button" data-palette-index="' + index + '">' +
        iconHTML +
        '<span class="palette-item-copy">' +
        '<span class="palette-item-title">' + escapeHTML(item.title || item.id || "—") + "</span>" +
        '<span class="palette-item-sub">' + escapeHTML(paletteSubtitle(entry.section, item)) + "</span>" +
        "</span>" +
        '<span class="palette-kind">' + escapeHTML(entry.section.title || entry.section.kind || "") + "</span>" +
        "</button>";
    });
    paletteResults.innerHTML = html;
  }

  function paletteMove(delta) {
    if (!paletteItems.length) return;
    paletteIndex = (paletteIndex + delta + paletteItems.length) % paletteItems.length;
    renderPalette();
    const active = paletteResults && paletteResults.querySelector(".palette-item.active");
    if (active && active.scrollIntoView) active.scrollIntoView({ block: "nearest" });
  }

  function openPalette() {
    if (!palette) return;
    palette.hidden = false;
    document.body.classList.add("palette-open");
    if (paletteInput) {
      paletteInput.value = "";
      paletteInput.focus();
    }
    paletteItems = [];
    paletteIndex = 0;
    renderPalette();
    loadPaletteAliases().then(function () {
      if (!palette || palette.hidden) return;
      if (paletteInput && paletteInput.value.trim() !== "") return;
      renderAliasPalette("", []);
    });
  }

  function closePalette() {
    if (!palette) return;
    palette.hidden = true;
    document.body.classList.remove("palette-open");
    if (paletteController) paletteController.abort();
    if (paletteTimer) {
      clearTimeout(paletteTimer);
      paletteTimer = null;
    }
  }

  function selectPalette(index) {
    const entry = paletteItems[index];
    if (!entry) return;
    const target = paletteTarget(entry.section, entry.item);
    closePalette();
    if (/^https?:\/\//i.test(target)) {
      window.open(target, "_blank", "noopener");
    } else {
      window.location.assign(target);
    }
  }

  async function searchPalette(raw) {
    const query = String(raw || "").trim();
    if (!query) {
      if (paletteController) {
        paletteController.abort();
        paletteController = null;
      }
      await loadPaletteAliases();
      if (paletteInput && paletteInput.value.trim() !== "") return;
      renderAliasPalette("", []);
      return;
    }
    await loadPaletteAliases();
    if (paletteInput && paletteInput.value.trim() !== query) return;
    renderAliasPalette(query, []);
    const aliasEntries = paletteAliasEntries(query);
    if (paletteController) paletteController.abort();
    const controller = new AbortController();
    paletteController = controller;
    const params = new URLSearchParams();
    params.set("q", query);
    params.set("limit", "8");
    params.set("tickets", "1");
    try {
      const response = await fetch("/api/unified?" + params.toString(), {
        signal: controller.signal,
        headers: { Accept: "application/json" }
      });
      const data = await response.json().catch(function () { return {}; });
      if (!response.ok) throw new Error(data.error || "HTTP " + response.status);
      if (controller !== paletteController) return;
      const remoteItems = [];
      (data.sections || []).forEach(function (section) {
        (section.items || []).forEach(function (item) {
          remoteItems.push({ section: section, item: item });
        });
      });
      paletteItems = aliasEntries.concat(remoteItems).slice(0, 12);
      paletteIndex = 0;
      renderPalette();
    } catch (error) {
      if (error.name === "AbortError") return;
      if (!paletteResults) return;
      if (aliasEntries.length) {
        paletteItems = aliasEntries.slice(0, 12);
        paletteIndex = 0;
        renderPalette();
        return;
      }
      paletteItems = [];
      paletteResults.innerHTML = '<div class="palette-empty">' + escapeHTML(error.message || "Search failed") + "</div>";
    }
  }

  document.querySelectorAll("[data-palette-open]").forEach(function (button) {
    button.addEventListener("click", openPalette);
  });
  document.querySelectorAll("[data-palette-close]").forEach(function (element) {
    element.addEventListener("click", closePalette);
  });
  if (paletteInput) {
    paletteInput.addEventListener("input", function () {
      if (paletteTimer) clearTimeout(paletteTimer);
      paletteTimer = setTimeout(function () {
        searchPalette(paletteInput.value);
      }, 180);
    });
    paletteInput.addEventListener("keydown", function (event) {
      if (event.key === "ArrowDown") {
        event.preventDefault();
        paletteMove(1);
        return;
      }
      if (event.key === "ArrowUp") {
        event.preventDefault();
        paletteMove(-1);
        return;
      }
      if (event.key === "Enter") {
        event.preventDefault();
        selectPalette(paletteIndex);
        return;
      }
      if (event.key === "Escape") {
        event.preventDefault();
        closePalette();
      }
    });
  }
  if (paletteResults) {
    paletteResults.addEventListener("click", function (event) {
      const button = event.target.closest("[data-palette-index]");
      if (!button) return;
      selectPalette(Number(button.getAttribute("data-palette-index")));
    });
  }
  document.addEventListener("keydown", function (event) {
    if (footerAliases.length && event.altKey && !event.ctrlKey && !event.metaKey && !event.shiftKey) {
      const target = event.target;
      const typing = target && (target.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(target.tagName || ""));
      const dialogOpen = document.querySelector("dialog[open]");
      if (!typing && !dialogOpen && (!palette || palette.hidden)) {
        const number = Number(event.key) || Number((event.code || "").replace(/^Digit/, ""));
        if (number >= 1 && number <= footerAliases.length) {
          event.preventDefault();
          activateFooterAlias(footerAliases[number - 1]);
          return;
        }
      }
    }
    if ((event.metaKey || event.ctrlKey) && String(event.key).toLowerCase() === "k") {
      event.preventDefault();
      if (palette && palette.hidden) openPalette();
      else closePalette();
      return;
    }
    if (event.key === "Escape") {
      if (palette && !palette.hidden) {
        closePalette();
      }
    }
  });

  window.hop = {
    toast: toast,
    copyText: copyText,
    escapeHTML: escapeHTML,
    safeHref: safeHref,
    fmtNum: fmtNum,
    fmtAge: fmtAge,
    fmtDuration: fmtDuration,
    fmtCPU: fmtCPU,
    fmtBytes: fmtBytes,
    shellQuote: shellQuote
  };
})();

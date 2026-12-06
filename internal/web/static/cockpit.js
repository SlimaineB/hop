(function () {
  "use strict";

  const DEV_ENV = /(^|[-_/ ])(dev|development|local|sandbox|test|testing|qa|uat|review|preview|branch)([-_/ ]|$)/i;
  const OPS_ENV = /(^|[-_/ ])(prod|production|prd|live|ops|operate|preprod|pre-prod|stage|staging|perf|load)([-_/ ]|$)/i;
  const WORLD_W = 1400;
  const WORLD_H = 820;
  const LIVE_MS = 30000;
  const GOLDEN = 2.399963229728653;

  const ROUTES = [
    { match: /^\/dashboard$|^\/$/, view: "overview", label: "Monitoring" },
    { match: /^\/attention$/, view: "attention", label: "Attention" },
    { match: /^\/doctor$/, view: "doctor", label: "Doctor" },
    { match: /^\/kubernetes$|^\/pod$|^\/pods$/, view: "kubernetes", label: "Kubernetes" },
    { match: /^\/git$/, view: "repos", label: "Git" },
    { match: /^\/images$/, view: "packages", label: "Images" },
    { match: /^\/packages$/, view: "deps", label: "Packages" },
    { match: /^\/tickets$/, view: "tickets", label: "Tickets" },
    { match: /^\/servers$|^\/server$/, view: "servers", label: "Servers" },
    { match: /^\/connections$/, view: "connections", label: "Connections" },
    { match: /^\/files$/, view: "files", label: "Files" },
    { match: /^\/containers$/, view: "containers", label: "Containers" },
    { match: /^\/diagnostics$/, view: "diagnostics", label: "Diagnostics" },
    { match: /^\/config$/, view: "config", label: "Config" },
    { match: /^\/search$/, view: "search", label: "Search" }
  ];

  const MENU_ITEMS = [
    { key: "repos", title: "Git", short: "RE", side: "dev", view: "repos", href: "/git?embed=1", description: "Browse and manage Git repos" },
    { key: "images", title: "Images", short: "IM", side: "dev", view: "packages", href: "/images?embed=1", description: "Search and manage container images" },
    { key: "packages", title: "Packages", short: "PK", side: "dev", view: "deps", href: "/packages?embed=1", description: "Search Python, npm, Maven and Gradle dependencies" },
    { key: "tickets", title: "Tickets", short: "TI", side: "dev", view: "tickets", href: "/tickets?embed=1", description: "Search, open and create tickets" },
    { key: "config", title: "Config", short: "CF", side: "dev", view: "config", href: "/config?embed=1", description: "Edit contexts, providers and sources" },
    { key: "overview", title: "Monitoring", short: "MO", side: "ops", view: "overview", href: "/dashboard?embed=1", description: "Fleet health, activity and attention" },
    { key: "attention", title: "Attention", short: "AT", side: "ops", view: "attention", href: "/attention?embed=1", description: "Unified triage across pods, apps and servers" },
    { key: "doctor", title: "Doctor", short: "DR", side: "dev", view: "doctor", href: "/doctor?embed=1", description: "Check config and integrations" },
    { key: "servers", title: "Servers", short: "SV", side: "ops", view: "servers", href: "/servers?embed=1", description: "Inspect VMs and remote hosts" },
    { key: "connections", title: "Connections", short: "CN", side: "ops", view: "connections", href: "/connections?embed=1", description: "Manage reusable SSH targets and credentials" },
    { key: "files", title: "Files", short: "FL", side: "ops", view: "files", href: "/files?embed=1", description: "Browse and copy files, buckets and VMs" },
    { key: "kubernetes", title: "Kubernetes", short: "K8", side: "ops", view: "kubernetes", href: "/kubernetes?embed=1", description: "Pods, logs, metrics and shells" },
    { key: "containers", title: "Containers", short: "CT", side: "ops", view: "containers", href: "/containers?embed=1", description: "Docker and Podman containers" },
    { key: "diagnostics", title: "Diagnostics", short: "DX", side: "ops", view: "diagnostics", href: "/diagnostics?embed=1", description: "Run health checks and scans" }
  ];

  const state = {
    overview: null,
    apps: [],
    menus: [],
    selected: null,
    filter: "",
    side: "all",
    live: true,
    labels: true,
    diagnostics: new Map(),
    diagAt: null,
    loading: false,
    scanning: false,
    error: "",
    fetchedAt: null,
    interacted: false,
    zoom: 1,
    panX: 0,
    panY: 0,
    view: "orbit",
    viewLabel: "Orbit",
    frameHref: ""
  };

  const nodes = new Map();
  let liveTimer = null;
  let ageTimer = null;
  let toastTimer = null;

  const el = function (id) { return document.getElementById(id); };
  const field = el("app-field");
  const world = el("world");
  const stage = el("stage");
  const cockpit = el("cockpit");
  const tooltip = el("tooltip");
  const empty = el("empty");
  const orbitView = el("orbit-view");
  const frameView = el("frame-view");
  const frame = el("frame");
  const frameLoading = el("frame-loading");

  function clamp(value, min, max) {
    return Math.max(min, Math.min(max, value));
  }

  function hash(text) {
    let value = 2166136261;
    for (let i = 0; i < text.length; i++) {
      value ^= text.charCodeAt(i);
      value = Math.imul(value, 16777619);
    }
    return value >>> 0;
  }

  function fmtNum(value) {
    return new Intl.NumberFormat().format(Number(value || 0));
  }

  function fmtCPU(value) {
    const millis = Number(value || 0);
    if (millis >= 1000) return (millis / 1000).toFixed(millis >= 10000 ? 0 : 1) + " cores";
    return Math.round(millis) + "m";
  }

  function fmtBytes(value) {
    const bytes = Number(value || 0);
    if (bytes <= 0) return "0 B";
    const units = ["B", "KiB", "MiB", "GiB", "TiB", "PiB"];
    let index = 0;
    let size = bytes;
    while (size >= 1024 && index < units.length - 1) {
      size /= 1024;
      index++;
    }
    return size.toFixed(size >= 100 ? 0 : size >= 10 ? 1 : 2) + " " + units[index];
  }

  function initials(text) {
    const clean = String(text || "").replace(/[^a-z0-9]+/gi, " ").trim();
    if (!clean) return "--";
    const parts = clean.split(/\s+/);
    if (parts.length > 1) return (parts[0].charAt(0) + parts[1].charAt(0)).toUpperCase();
    return clean.slice(0, 2).toUpperCase();
  }

  function displayName(value) {
    const text = String(value || "").trim();
    return text || "unknown";
  }

  function isImageIcon(icon) {
    return /^(?:https?:)?\/\//i.test(icon) || /^\/(?!\/)/.test(icon) || /^data:image\//i.test(icon);
  }

  function fillSigil(node, app) {
    if (!node) return;
    node.textContent = "";
    node.classList.toggle("is-glyph", false);
    node.classList.toggle("has-image", false);
    const icon = String(app.icon || "").trim();
    if (icon && isImageIcon(icon)) {
      const img = document.createElement("img");
      img.src = icon;
      img.alt = "";
      img.loading = "lazy";
      node.appendChild(img);
      node.classList.add("has-image");
      return;
    }
    if (icon) {
      node.textContent = icon;
      node.classList.add("is-glyph");
      return;
    }
    node.textContent = app.short || initials(app.title);
  }

  function sideFor(bucket, key) {
    const envs = bucket.envs || {};
    let dev = 0;
    let ops = 0;
    Object.keys(envs).forEach(function (env) {
      const weight = Math.max(1, Number(envs[env] || 0));
      if (DEV_ENV.test(env)) dev += weight;
      if (OPS_ENV.test(env)) ops += weight;
    });
    if (dev && ops) return "bridge";
    if (dev) return "dev";
    if (ops) return "ops";
    const text = key + " " + (bucket.title || "");
    if (DEV_ENV.test(text)) return "dev";
    if (OPS_ENV.test(text)) return "ops";
    return hash(key) % 2 === 0 ? "dev" : "ops";
  }

  function hueFor(key, side) {
    const value = hash(key);
    if (side === "dev") return 166 + (value % 44);
    if (side === "ops") return 304 + (value % 50);
    return 36 + (value % 30);
  }

  function statusFor(bucket) {
    const failed = Number(bucket.failed || 0);
    const notReady = Number(bucket.not_ready || 0);
    const restarts = Number(bucket.restarts || 0);
    if (failed > 0 || (notReady > 0 && Number(bucket.ready || 0) === 0)) return "critical";
    if (notReady > 0 || restarts >= 10) return "warning";
    if (Number(bucket.pods || 0) > 0) return "ok";
    return "unknown";
  }

  function diagFor(key) {
    return state.diagnostics.get(String(key || "").toLowerCase()) || null;
  }

  function effectiveStatus(app) {
    const diag = diagFor(app.key);
    if (diag) {
      if (diag.verdict === "critical") return "critical";
      if (diag.verdict === "warning" && app.status !== "critical") return "warning";
      if (diag.verdict === "info" && app.status === "unknown") return "ok";
    }
    return app.status;
  }

  function healthFor(status) {
    if (status === "critical") return { key: "down", label: "Down" };
    if (status === "warning") return { key: "degraded", label: "Degraded" };
    if (status === "ok") return { key: "healthy", label: "Healthy" };
    return { key: "unknown", label: "Unknown" };
  }

  function sideLabel(side) {
    if (side === "dev") return "develop";
    if (side === "ops") return "operate";
    return "mixed";
  }

  function buildMenus() {
    return MENU_ITEMS.map(function (item) {
      return {
        id: "menu:" + item.key,
        key: item.key,
        title: item.title,
        short: item.short,
        side: item.side,
        status: "ok",
        hue: hueFor(item.key, item.side),
        envs: [],
        envCounts: {},
        pods: 0,
        ready: 0,
        notReady: 0,
        failed: 0,
        running: 0,
        pending: 0,
        restarts: 0,
        contexts: 0,
        namespaces: 0,
        cpu: 0,
        memory: 0,
        x: 0,
        y: 0,
        el: null,
        menu: true,
        summary: item.description,
        href: item.href,
        view: item.view
      };
    });
  }

  function buildApps(overview) {
    const buckets = (overview.groups && overview.groups.app) || [];
    return buckets.map(function (bucket) {
      const key = displayName(bucket.key || bucket.title);
      const envs = bucket.envs || {};
      const envList = Object.keys(envs).sort(function (left, right) {
        return envs[right] - envs[left] || left.localeCompare(right);
      });
      const side = sideFor(bucket, key);
      const app = {
        id: "app:" + key,
        key: key,
        title: displayName(bucket.title || key),
        icon: String(bucket.icon || "").trim(),
        links: Array.isArray(bucket.links) ? bucket.links : [],
        side: side,
        status: statusFor(bucket),
        hue: hueFor(key, side),
        envs: envList,
        envCounts: envs,
        pods: Number(bucket.pods || 0),
        ready: Number(bucket.ready || 0),
        notReady: Number(bucket.not_ready || 0),
        failed: Number(bucket.failed || 0),
        running: Number(bucket.running || 0),
        pending: Number(bucket.pending || 0),
        restarts: Number(bucket.restarts || 0),
        contexts: Number(bucket.contexts || 0),
        namespaces: Number(bucket.namespaces || 0),
        cpu: Number(bucket.cpu_millicores || 0),
        memory: Number(bucket.memory_bytes || 0),
        x: 0,
        y: 0,
        el: null
      };
      const bits = [];
      if (app.failed) bits.push(app.failed + " failed");
      if (app.notReady) bits.push(app.notReady + " not ready");
      if (app.restarts >= 10) bits.push(app.restarts + " restarts");
      if (!bits.length) bits.push(app.ready + "/" + app.pods + " ready");
      bits.push(app.contexts + " ctx");
      bits.push(app.namespaces + " ns");
      app.summary = bits.join(" · ");
      return app;
    }).sort(function (left, right) {
      return left.key.localeCompare(right.key);
    });
  }

  function layoutMenus(apps) {
    const count = apps.length;
    if (!count) return;
    const radius = 152;
    apps.forEach(function (app, index) {
      const angle = -Math.PI / 2 + (index * Math.PI * 2) / count;
      app.x = 700 + Math.cos(angle) * radius * 1.16;
      app.y = 410 + Math.sin(angle) * radius * 0.9;
    });
  }

  function layoutApps(apps) {
    const count = apps.length;
    if (!count) return;
    const spacing = Math.min(58, 340 / Math.sqrt(Math.max(1, count)));
    apps.forEach(function (app, index) {
      const angle = index * GOLDEN;
      const radius = 286 + spacing * Math.sqrt(index + 0.5);
      app.x = 700 + Math.cos(angle) * Math.min(560, radius * 1.16);
      app.y = 410 + Math.sin(angle) * Math.min(320, radius * 0.82);
    });
  }

  function nodeSize(app) {
    if (app.menu) return 64;
    const base = 50 + Math.min(22, Math.sqrt(Math.max(1, app.pods)) * 8);
    const penalty = state.apps.length > 80 ? 0.9 : 1;
    return Math.round(base * penalty);
  }

  function matchesFilter(app) {
    const needle = state.filter.trim().toLowerCase();
    if (state.side !== "all" && app.side !== state.side) return false;
    if (!needle) return true;
    if (app.key.toLowerCase().indexOf(needle) >= 0) return true;
    if (app.title.toLowerCase().indexOf(needle) >= 0) return true;
    if (String(app.summary || "").toLowerCase().indexOf(needle) >= 0) return true;
    return app.envs.some(function (env) { return env.toLowerCase().indexOf(needle) >= 0; });
  }

  function createNode(app) {
    const button = document.createElement("button");
    button.type = "button";
    button.className = "app-node";
    button.setAttribute("aria-label", app.title);

    const sigil = document.createElement("span");
    sigil.className = "app-sigil";
    fillSigil(sigil, app);
    button.appendChild(sigil);

    const label = document.createElement("span");
    label.className = "app-label";
    label.textContent = app.title;
    button.appendChild(label);

    button.addEventListener("pointerenter", function (event) { showTooltip(app, event); });
    button.addEventListener("pointermove", function (event) { moveTooltip(event); });
    button.addEventListener("pointerleave", hideTooltip);
    button.addEventListener("focus", function () { showTooltipAtNode(app); });
    button.addEventListener("blur", hideTooltip);
    button.addEventListener("click", function (event) {
      event.stopPropagation();
      if (app.menu) {
        showView(app.view, app.href, app.title);
        return;
      }
      selectApp(app.id);
    });

    return button;
  }

  function applyNode(button, app) {
    const status = effectiveStatus(app);
    const diag = diagFor(app.key);
    button.dataset.id = app.id;
    button.dataset.key = app.key;
    button.dataset.side = app.side;
    button.style.left = app.x.toFixed(1) + "px";
    button.style.top = app.y.toFixed(1) + "px";
    button.style.setProperty("--node-size", nodeSize(app) + "px");
    button.style.setProperty("--node-scale", (0.9 + Math.min(0.18, app.pods * 0.018)).toFixed(3));
    button.style.setProperty("--node-hue", String(app.hue));
    button.style.setProperty("--node-delay", Math.min(900, hash(app.key) % 700) + "ms");
    const health = healthFor(status);
    button.dataset.status = health.key;
    button.setAttribute("aria-label", app.title + " · " + health.label + " · " + app.summary);
    button.title = app.title + "\n" + health.label + " · " + app.summary;
    button.classList.toggle("is-critical", status === "critical");
    button.classList.toggle("is-warning", status === "warning");
    button.classList.toggle("is-ok", status === "ok");
    button.classList.toggle("is-scanned", Boolean(diag));
    button.classList.toggle("is-selected", state.selected === app.id);
    button.classList.toggle("is-dim", !matchesFilter(app));
    const label = button.querySelector(".app-label");
    if (label) label.textContent = app.title;
    fillSigil(button.querySelector(".app-sigil"), app);
    app.el = button;
  }

  function allNodes() {
    return state.menus.concat(state.apps);
  }

  function findNode(id) {
    return allNodes().find(function (item) { return item.id === id; });
  }

  function renderApps() {
    const items = allNodes();
    const seen = new Set();
    items.forEach(function (app) {
      seen.add(app.id);
      let button = nodes.get(app.id);
      if (!button) {
        button = createNode(app);
        applyNode(button, app);
        nodes.set(app.id, button);
        field.appendChild(button);
      } else {
        applyNode(button, app);
      }
    });
    nodes.forEach(function (button, id) {
      if (seen.has(id)) return;
      button.remove();
      nodes.delete(id);
    });
    empty.hidden = items.length > 0;
    applyFilter();
    if (state.selected && !findNode(state.selected)) {
      closeInspector();
    } else if (state.selected) {
      const app = findNode(state.selected);
      if (app) renderInspector(app);
    }
  }

  function applyFilter() {
    allNodes().forEach(function (app) {
      if (!app.el) return;
      app.el.classList.toggle("is-dim", !matchesFilter(app));
    });
    if (state.selected) {
      const app = findNode(state.selected);
      if (app) renderInspector(app);
    }
  }

  function showTooltip(app, event) {
    const diag = diagFor(app.key);
    tooltip.textContent = "";
    const name = document.createElement("b");
    name.textContent = app.title;
    const meta = document.createElement("span");
    meta.textContent = app.menu ? sideLabel(app.side) + " · " + app.summary : sideLabel(app.side) + " · " + healthFor(effectiveStatus(app)).label + " · " + (diag ? diag.summary : app.summary);
    tooltip.appendChild(name);
    tooltip.appendChild(meta);
    tooltip.hidden = false;
    moveTooltip(event);
  }

  function moveTooltip(event) {
    if (tooltip.hidden) return;
    tooltip.style.left = event.clientX + "px";
    tooltip.style.top = (event.clientY - 4) + "px";
  }

  function showTooltipAtNode(app) {
    if (!app.el) return;
    const rect = app.el.getBoundingClientRect();
    const diag = diagFor(app.key);
    tooltip.textContent = "";
    const name = document.createElement("b");
    name.textContent = app.title;
    const meta = document.createElement("span");
    meta.textContent = app.menu ? sideLabel(app.side) + " · " + app.summary : sideLabel(app.side) + " · " + healthFor(effectiveStatus(app)).label + " · " + (diag ? diag.summary : app.summary);
    tooltip.appendChild(name);
    tooltip.appendChild(meta);
    tooltip.hidden = false;
    tooltip.style.left = (rect.left + rect.width / 2) + "px";
    tooltip.style.top = (rect.top - 4) + "px";
  }

  function hideTooltip() {
    tooltip.hidden = true;
  }

  function selectApp(id) {
    state.selected = id;
    const app = findNode(id);
    if (!app) return;
    allNodes().forEach(function (item) {
      if (item.el) item.el.classList.toggle("is-selected", item.id === id);
    });
    renderInspector(app);
    if (app.el) app.el.focus({ preventScroll: true });
    markInteracted();
  }

  function renderInspector(app) {
    const box = el("inspector");
    const diag = diagFor(app.key);
    box.hidden = false;
    box.style.setProperty("--inspect-hue", String(app.hue));
    fillSigil(el("inspect-sigil"), app);
    el("inspect-name").textContent = app.title;
    el("inspect-side").textContent = sideLabel(app.side) + (app.menu ? " menu" : " application");
    const status = effectiveStatus(app);
    const health = healthFor(status);
    const healthBadge = el("inspect-health");
    healthBadge.hidden = Boolean(app.menu);
    healthBadge.className = "cx-inspector-health health-" + health.key;
    healthBadge.textContent = health.label;
    box.dataset.status = health.key;
    el("inspect-summary").textContent = app.menu ? app.summary : (diag ? diag.summary + " · " + app.summary : app.summary);
    el("inspect-pods").textContent = app.menu ? "—" : fmtNum(app.pods);
    el("inspect-ready").textContent = app.menu ? "—" : fmtNum(app.ready);
    el("inspect-restarts").textContent = app.menu ? "—" : fmtNum(app.restarts);
    el("inspect-cpu").textContent = app.menu ? "—" : fmtCPU(app.cpu);
    el("inspect-memory").textContent = app.menu ? "—" : fmtBytes(app.memory);
    el("inspect-namespaces").textContent = app.menu ? "—" : fmtNum(app.namespaces);
    const envBox = el("inspect-envs");
    envBox.textContent = "";
    if (app.menu) {
      const chip = document.createElement("span");
      chip.className = "cx-env-chip";
      chip.textContent = app.side;
      envBox.appendChild(chip);
    } else if (!app.envs.length) {
      const chip = document.createElement("span");
      chip.className = "cx-env-chip";
      chip.textContent = "env unmapped";
      envBox.appendChild(chip);
    } else {
      app.envs.forEach(function (env) {
        const chip = document.createElement("span");
        chip.className = "cx-env-chip";
        if (DEV_ENV.test(env)) chip.classList.add("is-dev");
        if (OPS_ENV.test(env)) chip.classList.add("is-ops");
        chip.textContent = env + " × " + fmtNum(app.envCounts[env]);
        envBox.appendChild(chip);
      });
    }
    const linksBox = el("inspect-links");
    linksBox.textContent = "";
    if (!app.menu) {
      const portal = document.createElement("a");
      portal.className = "cx-inspector-link-row is-portal";
      portal.href = "/app?name=" + encodeURIComponent(app.key);
      portal.target = "_blank";
      portal.rel = "noopener";
      const portalGlyph = document.createElement("span");
      portalGlyph.className = "cx-link-icon";
      portalGlyph.textContent = "◎";
      portal.appendChild(portalGlyph);
      const portalLabel = document.createElement("span");
      portalLabel.textContent = "app portal";
      portal.appendChild(portalLabel);
      linksBox.appendChild(portal);
      const pods = document.createElement("a");
      const podsURL = new URL("/kubernetes", window.location.origin);
      podsURL.searchParams.set("embed", "1");
      podsURL.searchParams.set("q", app.key);
      pods.href = podsURL.pathname + podsURL.search;
      pods.className = "cx-inspector-link-row";
      pods.dataset.view = "kubernetes";
      pods.dataset.label = "Kubernetes";
      const podsGlyph = document.createElement("span");
      podsGlyph.className = "cx-link-icon";
      podsGlyph.textContent = "▦";
      const podsLabel = document.createElement("span");
      podsLabel.textContent = "pods";
      pods.appendChild(podsGlyph);
      pods.appendChild(podsLabel);
      pods.addEventListener("click", function (event) {
        event.preventDefault();
        showView("kubernetes", pods.getAttribute("href"), "Kubernetes");
      });
      linksBox.appendChild(pods);
      const configure = document.createElement("button");
      configure.type = "button";
      configure.className = "cx-inspector-link-row";
      configure.dataset.pageConfig = "apps";
      configure.dataset.pageConfigName = app.key;
      configure.dataset.pageConfigTitle = "Applications";
      const configureGlyph = document.createElement("span");
      configureGlyph.className = "cx-link-icon";
      configureGlyph.textContent = "⚙";
      const configureLabel = document.createElement("span");
      configureLabel.textContent = "configure app";
      configure.appendChild(configureGlyph);
      configure.appendChild(configureLabel);
      linksBox.appendChild(configure);
      (app.links || []).forEach(function (item) {
        if (!item || !item.url) return;
        const href = document.createElement("a");
        href.className = "cx-inspector-link-row";
        href.href = item.url;
        href.target = "_blank";
        href.rel = "noopener";
        const icon = String(item.icon || "").trim();
        if (icon) {
          if (isImageIcon(icon)) {
            const img = document.createElement("img");
            img.className = "cx-link-icon";
            img.src = icon;
            img.alt = "";
            img.loading = "lazy";
            href.appendChild(img);
          } else {
            const glyph = document.createElement("span");
            glyph.className = "cx-link-icon";
            glyph.textContent = icon;
            href.appendChild(glyph);
          }
        }
        const label = document.createElement("span");
        label.textContent = item.name || item.kind || "open";
        href.appendChild(label);
        if (item.command) href.title = item.command;
        linksBox.appendChild(href);
      });
    }
    const link = el("inspect-link");
    if (app.menu) {
      link.href = app.href;
      link.dataset.view = app.view;
      link.dataset.label = app.title;
      el("inspect-link-label").textContent = "open " + app.title.toLowerCase();
      return;
    }
    const target = new URL("/app", window.location.origin);
    target.searchParams.set("name", app.key);
    target.searchParams.set("embed", "1");
    link.href = target.pathname + target.search;
    link.dataset.view = "app";
    link.dataset.label = "App portal";
    el("inspect-link-label").textContent = "open app";
  }

  function closeInspector() {
    state.selected = null;
    el("inspector").hidden = true;
    allNodes().forEach(function (app) {
      if (app.el) app.el.classList.remove("is-selected");
    });
  }

  function setSummary() {
    const overview = state.overview;
    const totals = (overview && overview.totals) || {};
    const apps = state.apps;
    const menus = state.menus;
    const dev = menus.filter(function (item) { return item.side === "dev"; }).length;
    const ops = menus.filter(function (item) { return item.side === "ops"; }).length;
    const appDev = apps.filter(function (app) { return app.side === "dev"; }).length;
    const appOps = apps.filter(function (app) { return app.side === "ops"; }).length;
    const appBridge = apps.filter(function (app) { return app.side === "bridge"; }).length;
    const pods = Number(totals.pods || 0);
    const ready = Number(totals.ready || 0);
    const attention = Number(totals.failed || 0) + Number(totals.not_ready || 0);
    el("stat-pods").textContent = fmtNum(pods);
    el("stat-pods-sub").textContent = Number(totals.contexts || 0) + " ctx · " + Number(totals.namespaces || 0) + " ns";
    el("stat-ready").textContent = pods ? Math.round((ready / pods) * 100) + "%" : "—";
    el("stat-ready-sub").textContent = fmtNum(ready) + " ready";
    el("stat-attention").textContent = fmtNum(attention);
    el("stat-attention-sub").textContent = fmtNum(overview ? overview.issue_total || 0 : 0) + " triage";
    el("stat-apps").textContent = fmtNum(apps.length);
    el("stat-apps-sub").textContent = appDev + " dev · " + appOps + " ops" + (appBridge ? " · " + appBridge + " mixed" : "");
    el("stat-servers").textContent = fmtNum(totals.servers || 0);
    el("stat-servers-sub").textContent = fmtNum(totals.servers_down || 0) + " down · " + fmtNum(totals.servers_warn || 0) + " warn";
    el("dev-meta").textContent = dev + " dev";
    el("ops-meta").textContent = ops + " ops";
    const health = { down: 0, degraded: 0, healthy: 0 };
    apps.forEach(function (app) {
      const key = healthFor(effectiveStatus(app)).key;
      if (health[key] !== undefined) health[key] += 1;
    });
    el("orbit-healthy").textContent = fmtNum(health.healthy);
    el("orbit-degraded").textContent = fmtNum(health.degraded);
    el("orbit-down").textContent = fmtNum(health.down);
    renderPulse();
  }

  function renderPulse() {
    const pulse = el("live-btn");
    const status = el("cx-status");
    if (!pulse || !status) return;
    pulse.classList.toggle("is-live", state.live && !state.error);
    pulse.classList.toggle("is-error", Boolean(state.error));
    pulse.setAttribute("aria-pressed", String(state.live));
    if (state.error) {
      status.textContent = "offline";
      return;
    }
    if (state.loading) {
      status.textContent = "syncing";
      return;
    }
    if (!state.fetchedAt) {
      status.textContent = state.live ? "live" : "paused";
      return;
    }
    const seconds = Math.max(0, Math.round((Date.now() - state.fetchedAt.getTime()) / 1000));
    if (!state.live) {
      status.textContent = "paused · " + seconds + "s ago";
      return;
    }
    status.textContent = "live · " + seconds + "s ago";
  }

  function loadOverview(force) {
    if (state.loading) return;
    state.loading = true;
    state.error = "";
    renderPulse();
    const url = "/api/dashboard" + (force ? "?refresh=1" : "");
    fetch(url, { headers: { Accept: "application/json" } })
      .then(function (response) {
        if (!response.ok) {
          return response.json().catch(function () { return {}; }).then(function (body) {
            throw new Error(body.error || "dashboard request failed (" + response.status + ")");
          });
        }
        return response.json();
      })
      .then(function (overview) {
        state.overview = overview;
        state.fetchedAt = new Date(overview.fetched_at || Date.now());
        state.apps = buildApps(overview);
        layoutApps(state.apps);
        renderApps();
        setSummary();
        if (state.view === "orbit") {
          if (state.interacted) applyTransform();
          else fitWorld();
        }
        const errors = overview.errors || [];
        if (errors.length) {
          toast(errors.length + " source warning" + (errors.length > 1 ? "s" : "") + " · " + errors[0], true);
        }
      })
      .catch(function (error) {
        state.error = error.message || "dashboard unavailable";
        renderPulse();
        toast(state.error, true);
      })
      .finally(function () {
        state.loading = false;
        renderPulse();
      });
  }

  function applyTransform() {
    world.style.transform = "translate(-50%, -50%) translate(" + state.panX.toFixed(1) + "px, " + state.panY.toFixed(1) + "px) scale(" + state.zoom.toFixed(4) + ")";
  }

  function fitWorld() {
    const width = stage.clientWidth || Math.max(240, window.innerWidth - 230);
    const height = stage.clientHeight || Math.max(200, window.innerHeight - 220);
    const safeW = Math.max(180, width - (width < 620 ? 30 : 80));
    const safeH = Math.max(160, height - (height < 480 ? 70 : 110));
    state.zoom = clamp(Math.min(safeW / WORLD_W, safeH / WORLD_H), 0.28, 1.08);
    state.panX = 0;
    state.panY = 0;
    state.interacted = false;
    applyTransform();
  }

  function zoomBy(factor, clientX, clientY) {
    const rect = stage.getBoundingClientRect();
    if (!rect.width || !rect.height) return;
    const cx = (clientX == null ? rect.left + rect.width / 2 : clientX) - rect.left - rect.width / 2;
    const cy = (clientY == null ? rect.top + rect.height / 2 : clientY) - rect.top - rect.height / 2;
    const next = clamp(state.zoom * factor, 0.24, 2.4);
    const ratio = next / state.zoom;
    state.panX = cx - (cx - state.panX) * ratio;
    state.panY = cy - (cy - state.panY) * ratio;
    state.zoom = next;
    state.interacted = true;
    applyTransform();
  }

  function markInteracted() {
    if (state.interacted) return;
    state.interacted = true;
    cockpit.classList.add("has-interacted");
  }

  function toast(message, isError) {
    const box = el("toast");
    box.textContent = message;
    box.classList.toggle("is-error", Boolean(isError));
    box.hidden = false;
    clearTimeout(toastTimer);
    toastTimer = setTimeout(function () { box.hidden = true; }, 4200);
  }

  function setLive(value) {
    state.live = value;
    if (liveTimer) {
      clearInterval(liveTimer);
      liveTimer = null;
    }
    if (value) {
      liveTimer = setInterval(function () { loadOverview(false); }, LIVE_MS);
    }
    renderPulse();
  }

  function setLabels(value) {
    state.labels = value;
    cockpit.classList.toggle("show-labels", value);
    el("labels-btn").setAttribute("aria-pressed", String(value));
    try { localStorage.setItem("hop-cockpit-labels", value ? "1" : "0"); } catch (_) {}
  }

  function themeName() {
    return document.documentElement.getAttribute("data-theme") === "light" ? "light" : "dark";
  }

  function syncFrameTheme() {
    try {
      frame.contentDocument.documentElement.setAttribute("data-theme", themeName());
    } catch (_) {}
  }

  function toggleTheme() {
    const next = themeName() === "light" ? "dark" : "light";
    document.documentElement.setAttribute("data-theme", next);
    try { localStorage.setItem("hop-theme", next); } catch (_) {}
    syncFrameTheme();
  }

  function openHelp() {
    el("help").hidden = false;
  }

  function closeHelp() {
    el("help").hidden = true;
  }

  function setSide(side) {
    state.side = side;
    document.querySelectorAll("#side-switch button").forEach(function (button) {
      button.classList.toggle("on", button.dataset.side === side);
    });
    applyFilter();
  }

  function setTitle(label) {
    state.viewLabel = label || "Orbit";
    el("view-title").textContent = state.viewLabel;
    document.title = state.viewLabel + " · cockpit · hop";
  }

  function setActive(view) {
    document.querySelectorAll(".cx-rail-item[data-view]").forEach(function (item) {
      item.classList.toggle("is-active", item.dataset.view === view);
    });
  }

  function withoutEmbed(raw) {
    const url = new URL(raw, window.location.origin);
    url.searchParams.delete("embed");
    return url.pathname + url.search + url.hash;
  }

  function withEmbed(raw) {
    const url = new URL(raw, window.location.origin);
    url.searchParams.set("embed", "1");
    return url.pathname + url.search + url.hash;
  }

  function setOpenExternal(href) {
    el("open-external").href = href || "/";
  }

  function viewFromPath(pathname) {
    for (let i = 0; i < ROUTES.length; i++) {
      if (ROUTES[i].match.test(pathname)) return ROUTES[i];
    }
    return null;
  }

  function frameLoaded() {
    frameLoading.hidden = true;
    let href = "";
    let pathname = "";
    let search = "";
    let hash = "";
    try {
      const location = frame.contentWindow.location;
      href = location.href;
      pathname = location.pathname;
      search = location.search;
      hash = location.hash;
    } catch (_) {
      return;
    }
    if (!href || href === "about:blank") return;
    const params = new URLSearchParams(search);
    if (params.get("embed") !== "1") {
      frameLoading.hidden = false;
      frame.src = withEmbed(href);
      return;
    }
    syncFrameTheme();
    const route = viewFromPath(pathname);
    if (route) {
      state.view = route.view;
      setActive(route.view);
      setTitle(route.label);
    } else {
      state.view = "frame";
      setActive("");
      setTitle(document.title.replace(/ · cockpit · hop$/, "") || "Workspace");
    }
    state.frameHref = pathname + search + hash;
    setOpenExternal(withoutEmbed(href));
    saveViewState();
  }

  function showView(view, href, label) {
    hideTooltip();
    if (view === "orbit") {
      state.view = "orbit";
      orbitView.hidden = false;
      frameView.hidden = true;
      setActive("orbit");
      setTitle("Orbit");
      setOpenExternal("/");
      requestAnimationFrame(function () {
        if (state.interacted) applyTransform();
        else fitWorld();
      });
      saveViewState();
      return;
    }

    state.view = view;
    orbitView.hidden = true;
    frameView.hidden = false;
    setActive(view);
    setTitle(label || "Workspace");

    if (href) {
      const target = new URL(withEmbed(href), window.location.origin);
      const next = target.pathname + target.search + target.hash;
      state.frameHref = next;
      setOpenExternal(withoutEmbed(target.href));
      if (frame.src !== target.href) {
        frameLoading.hidden = false;
        frame.src = target.href;
      } else {
        frameLoading.hidden = true;
      }
    }
    saveViewState();
  }

  const VIEW_KEY = "hop-cockpit-view";

  function hashViewState() {
    const raw = window.location.hash.replace(/^#/, "");
    if (raw.indexOf("view=") !== 0) return null;
    const parts = raw.split("&");
    const view = decodeURIComponent(parts[0].slice("view=".length));
    let href = "";
    for (let i = 1; i < parts.length; i++) {
      if (parts[i].indexOf("href=") === 0) href = decodeURIComponent(parts[i].slice("href=".length));
    }
    return { view: view, href: href, label: view };
  }

  function saveViewState() {
    try {
      sessionStorage.setItem(VIEW_KEY, JSON.stringify({
        view: state.view,
        href: state.frameHref,
        label: state.viewLabel
      }));
    } catch (_) {}
    try {
      const hash = state.view === "orbit" ? "" :
        "#view=" + encodeURIComponent(state.view) + "&href=" + encodeURIComponent(state.frameHref || "");
      window.history.replaceState(null, "", window.location.pathname + window.location.search + hash);
    } catch (_) {}
  }

  function restoreViewState() {
    let saved = hashViewState();
    if (!saved) {
      try { saved = JSON.parse(sessionStorage.getItem(VIEW_KEY) || "null"); } catch (_) {}
    }
    if (!saved || !saved.view || saved.view === "orbit") return;
    if (!saved.href) return;
    if (!saved.label || saved.label === saved.view) {
      for (let i = 0; i < ROUTES.length; i++) {
        if (ROUTES[i].view === saved.view) {
          saved.label = ROUTES[i].label;
          break;
        }
      }
    }
    showView(saved.view, saved.href, saved.label);
  }

  function refreshCurrent() {
    if (state.view === "orbit") {
      loadOverview(true);
    } else {
      try {
        frame.contentWindow.location.reload();
      } catch (_) {
        frame.src = frame.src;
      }
    }
  }

  function globalSearch(query) {
    const target = new URL("/search", window.location.origin);
    target.searchParams.set("embed", "1");
    if (query) target.searchParams.set("q", query);
    showView("search", target.pathname + target.search, "Search");
  }

  function bindRails() {
    document.querySelectorAll("[data-dock]").forEach(function (rail) {
      const items = Array.prototype.slice.call(rail.querySelectorAll(".cx-rail-item"));
      if (!items.length) return;
      const isLeft = rail.classList.contains("cx-rail-left");
      rail.addEventListener("pointermove", function (event) {
        items.forEach(function (item) {
          const rect = item.getBoundingClientRect();
          const center = rect.top + rect.height / 2;
          const distance = Math.abs(event.clientY - center);
          const reach = Math.max(80, rect.height * 2.6);
          const influence = Math.max(0, 1 - distance / reach);
          const scale = 1 + influence * 0.16;
          const shift = influence * (isLeft ? 4 : -4);
          item.style.setProperty("--rail-scale", scale.toFixed(3));
          item.style.setProperty("--rail-shift", shift.toFixed(1) + "px");
        });
      });
      rail.addEventListener("pointerleave", function () {
        items.forEach(function (item) {
          item.style.removeProperty("--rail-scale");
          item.style.removeProperty("--rail-shift");
        });
      });
    });
  }

  function bindStage() {
    let dragging = false;
    let startX = 0;
    let startY = 0;
    let originX = 0;
    let originY = 0;

    stage.addEventListener("pointerdown", function (event) {
      if (event.button !== 0) return;
      if (event.target.closest(".app-node") || event.target.closest(".cx-inspector") || event.target.closest(".cx-empty")) return;
      dragging = true;
      startX = event.clientX;
      startY = event.clientY;
      originX = state.panX;
      originY = state.panY;
      stage.classList.add("is-dragging");
      stage.setPointerCapture(event.pointerId);
      markInteracted();
    });

    stage.addEventListener("pointermove", function (event) {
      if (!dragging) return;
      state.panX = originX + event.clientX - startX;
      state.panY = originY + event.clientY - startY;
      applyTransform();
    });

    function stopDrag(event) {
      if (!dragging) return;
      dragging = false;
      stage.classList.remove("is-dragging");
      if (event.pointerId != null && stage.hasPointerCapture(event.pointerId)) {
        stage.releasePointerCapture(event.pointerId);
      }
    }

    stage.addEventListener("pointerup", stopDrag);
    stage.addEventListener("pointercancel", stopDrag);

    stage.addEventListener("wheel", function (event) {
      event.preventDefault();
      zoomBy(event.deltaY < 0 ? 1.12 : 0.89, event.clientX, event.clientY);
      markInteracted();
    }, { passive: false });

    stage.addEventListener("click", function (event) {
      if (event.target.closest(".app-node")) return;
      closeInspector();
      hideTooltip();
    });
  }

  function bindControls() {
    el("global-form").addEventListener("submit", function (event) {
      event.preventDefault();
      globalSearch(el("global-input").value.trim());
    });

    el("filter-form").addEventListener("submit", function (event) { event.preventDefault(); });
    el("filter-input").addEventListener("input", function (event) {
      state.filter = event.target.value;
      applyFilter();
    });

    document.querySelectorAll("#side-switch button").forEach(function (button) {
      button.addEventListener("click", function () { setSide(button.dataset.side); });
    });

    document.querySelectorAll(".cx-rail-item[data-view]").forEach(function (item) {
      item.addEventListener("click", function (event) {
        event.preventDefault();
        showView(item.dataset.view, item.dataset.href, item.dataset.label);
      });
    });

    el("live-btn").addEventListener("click", function () { setLive(!state.live); });
    el("theme-btn").addEventListener("click", toggleTheme);
    el("labels-btn").addEventListener("click", function () { setLabels(!state.labels); });
    el("help-btn").addEventListener("click", openHelp);
    document.querySelectorAll("[data-help-close]").forEach(function (node) {
      node.addEventListener("click", closeHelp);
    });
    el("inspector-close").addEventListener("click", closeInspector);
    el("inspect-link").addEventListener("click", function (event) {
      event.preventDefault();
      const target = event.currentTarget;
      const href = target.getAttribute("href");
      if (!href) return;
      showView(target.dataset.view || "kubernetes", href, target.dataset.label || "Kubernetes");
    });

    el("zoom-in").addEventListener("click", function () { zoomBy(1.18, null, null); markInteracted(); });
    el("zoom-out").addEventListener("click", function () { zoomBy(0.85, null, null); markInteracted(); });
    el("zoom-fit").addEventListener("click", function () { fitWorld(); });
    el("frame").addEventListener("load", frameLoaded);
    document.querySelector(".cx-brand").addEventListener("click", function (event) {
      event.preventDefault();
      showView("orbit");
    });
  }

  function bindKeys() {
    document.addEventListener("hop:config-changed", function (event) {
      const section = event.detail && event.detail.section;
      if (section === "apps" || section === "servers" || section === "cloud_vms") loadOverview(true);
    });
    document.addEventListener("keydown", function (event) {
      const target = event.target;
      const typing = target && (target.tagName === "INPUT" || target.tagName === "TEXTAREA" || target.isContentEditable);
      if (event.key === "Escape") {
        if (!el("help").hidden) {
          closeHelp();
          return;
        }
        if (typing) {
          target.value = "";
          if (target === el("filter-input")) {
            state.filter = "";
            applyFilter();
          }
          target.blur();
          return;
        }
        if (state.selected) {
          closeInspector();
          return;
        }
        return;
      }
      if (typing) return;
      if (event.key === "/") {
        event.preventDefault();
        el("global-input").focus();
        return;
      }
      if (event.key === "f") {
        if (state.view !== "orbit") return;
        event.preventDefault();
        el("filter-input").focus();
        return;
      }
      if (event.key === "r") {
        event.preventDefault();
        refreshCurrent();
        return;
      }
      if (event.key === "g") {
        if (state.view !== "orbit") return;
        event.preventDefault();
        fitWorld();
        return;
      }
      if (event.key === "+" || event.key === "=") {
        if (state.view !== "orbit") return;
        event.preventDefault();
        zoomBy(1.18, null, null);
        return;
      }
      if (event.key === "-") {
        if (state.view !== "orbit") return;
        event.preventDefault();
        zoomBy(0.85, null, null);
        return;
      }
      if (event.key === "l") {
        event.preventDefault();
        setLabels(!state.labels);
        return;
      }
      if (event.key === "?") {
        event.preventDefault();
        openHelp();
      }
    });
  }

  function init() {
    let labels = true;
    try {
      const saved = localStorage.getItem("hop-cockpit-labels");
      if (saved !== null) labels = saved === "1";
    } catch (_) {}
    setLabels(labels);
    bindRails();
    bindStage();
    bindControls();
    bindKeys();
    state.menus = buildMenus();
    layoutMenus(state.menus);
    renderApps();
    setLive(true);
    loadOverview(false);
    restoreViewState();
    fitWorld();
    ageTimer = setInterval(renderPulse, 5000);
    window.addEventListener("resize", function () {
      if (state.view === "orbit" && !state.interacted) fitWorld();
    });
    window.addEventListener("beforeunload", function () {
      clearInterval(liveTimer);
      clearInterval(ageTimer);
    });
  }

  init();
})();

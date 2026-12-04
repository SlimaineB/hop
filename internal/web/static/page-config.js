(function () {
  "use strict";

  const root = document.getElementById("page-config");
  if (!root) return;

  const titleNode = document.getElementById("page-config-title");
  const descriptionNode = document.getElementById("page-config-description");
  const tabsNode = document.getElementById("page-config-tabs");
  const searchNode = document.getElementById("page-config-search");
  const countNode = document.getElementById("page-config-count");
  const reloadNode = document.getElementById("page-config-reload");
  const addNode = document.getElementById("page-config-add");
  const messageNode = document.getElementById("page-config-message");
  const formHost = document.getElementById("page-config-form");
  const listNode = document.getElementById("page-config-list");
  const pagerNode = document.getElementById("page-config-pager");
  const toolsNode = root.querySelector(".page-config-tools");
  const PAGE_SIZE = 10;

  const ADD_LABELS = {
    connections: "connection",
    servers: "server",
    apps: "app",
    shortcuts: "shortcut",
    aliases: "alias",
    providers: "provider",
    login: "login provider",
    git_roots: "root",
    git_clone: "clone root",
    git_repos: "repository",
    kubeconfigs: "kubeconfig",
    container_registries: "registry",
    packages_images: "image",
    s3_sources: "S3 source",
    cloud_vms: "cloud provider",
    file_sources: "source",
    workspaces: "workspace",
    plugins: "plugin"
  };

  const TESTABLE_SECTIONS = {
    connections: true,
    servers: true,
    apps: true,
    shortcuts: true,
    providers: true,
    git_roots: true,
    git_clone: true,
    git_repos: true,
    kubeconfigs: true,
    container_registries: true,
    s3_sources: true,
    cloud_vms: true,
    file_sources: true
  };

  const APP_LIST_EDITORS = [
    {
      key: "links",
      label: "Links",
      addLabel: "Add link",
      rowLabel: "link",
      fields: [
        { key: "name", label: "Name", placeholder: "Dashboard" },
        { key: "kind", label: "Kind", placeholder: "link, server or kubernetes" },
        { key: "icon", label: "Icon", placeholder: "🔗 or https://example.com/icon.svg" },
        { key: "url", label: "URL", placeholder: "https://app.example.com or /pod" },
        { key: "server", label: "Server / connection", placeholder: "prod-api-01", emptyLabel: "none" },
        { key: "context", label: "Kubernetes context", placeholder: "prod-eu" },
        { key: "namespace", label: "Namespace", placeholder: "payments" }
      ],
      children: [
        {
          key: "credentials",
          label: "Credentials",
          addLabel: "Add credential",
          rowLabel: "credential",
          newRow: function () { return { secret: true }; },
          fields: [
            { key: "name", label: "Name", placeholder: "admin" },
            { key: "value", label: "Value", placeholder: "literal, env:NAME or $(command)" },
            { key: "field", label: "Field", placeholder: "password or data.token" },
            { key: "secret", label: "Mask value", type: "bool" }
          ]
        }
      ]
    },
    {
      key: "kubernetes",
      label: "Kubernetes targets",
      addLabel: "Add target",
      rowLabel: "target",
      fields: [
        { key: "context", label: "Context", placeholder: "prod-eu" },
        { key: "namespace", label: "Namespace", placeholder: "payments" },
        { key: "query", label: "Query", placeholder: "app=checkout" }
      ]
    },
    {
      key: "dependencies",
      label: "Dependencies",
      addLabel: "Add dependency",
      rowLabel: "dependency",
      fields: [
        { key: "name", label: "Name", placeholder: "redis" },
        { key: "type", label: "Type", placeholder: "redis, postgres, http…" },
        { key: "dsn", label: "DSN", placeholder: "redis://cache:6379" },
        { key: "dsn_env", label: "DSN env", placeholder: "CHECKOUT_CACHE_DSN" },
        { key: "dsn_command", label: "DSN command", placeholder: "op read op://vault/app/dsn" }
      ]
    },
    {
      key: "commands",
      label: "Custom commands",
      addLabel: "Add command",
      rowLabel: "command",
      newRow: function () { return { confirm: true }; },
      fields: [
        { key: "name", label: "Name", placeholder: "Restart worker" },
        { key: "description", label: "Description", placeholder: "Restart the background worker" },
        { key: "command", label: "Command", placeholder: "systemctl restart checkout-worker" },
        { key: "server", label: "Server / connection", placeholder: "local or prod-api", emptyLabel: "local" },
        { key: "confirm", label: "Require confirmation", type: "bool" },
        { key: "timeout", label: "Timeout", placeholder: "30s" }
      ]
    },
    {
      key: "probes",
      label: "Probes",
      addLabel: "Add probe",
      rowLabel: "probe",
      fields: [
        { key: "id", label: "ID", placeholder: "http-health" },
        { key: "title", label: "Title", placeholder: "HTTP health" },
        { key: "type", label: "Type", placeholder: "http, tcp, command…" },
        { key: "severity", label: "Severity", placeholder: "warning or critical" },
        { key: "server", label: "Server / connection", placeholder: "local or prod-api", emptyLabel: "local" },
        { key: "url", label: "URL", placeholder: "http://127.0.0.1:8080/healthz" },
        { key: "host", label: "Host", placeholder: "127.0.0.1" },
        { key: "port", label: "Port", placeholder: "8080", type: "number" },
        { key: "path", label: "Path", placeholder: "/healthz" },
        { key: "pattern", label: "Pattern", placeholder: "ok" },
        { key: "since", label: "Since", placeholder: "15m" },
        { key: "command", label: "Command", placeholder: "curl -fsS localhost/healthz" },
        { key: "timeout", label: "Timeout", placeholder: "3s" },
        { key: "remedy", label: "Remedy", placeholder: "Restart the service" }
      ]
    }
  ];

  const state = {
    ids: [],
    view: null,
    sections: [],
    selected: "",
    readOnly: false,
    loading: false,
    error: "",
    query: "",
    pages: {},
    form: null,
    confirm: null,
    saving: false,
    autoAdd: "",
    scoped: null,
    title: "",
    returnFocus: null,
    kubeView: null,
    kubeSelected: {},
    kubeEnv: {},
    kubeEnvironments: [],
    kubeDirty: false
  };

  function requestJSON(url, options) {
    return fetch(url, options || {})
      .then(function (response) {
        return response.json().catch(function () { return {}; }).then(function (body) {
          if (!response.ok) throw new Error(body.error || "request failed (" + response.status + ")");
          return body;
        });
      });
  }

  function setMessage(text, tone) {
    messageNode.textContent = text || "";
    messageNode.className = "page-config-message" + (tone ? " " + tone : "");
  }

  function applyView(view, kubeView) {
    state.view = view || {};
    state.readOnly = Boolean(state.view.read_only);
    if (kubeView) state.kubeView = kubeView;
    const wanted = state.ids;
    const byID = {};
    (state.view.sections || []).forEach(function (section) { byID[section.id] = section; });
    if (wanted.indexOf("kube_contexts") !== -1) {
      const current = state.kubeView || {};
      const contexts = (current.contexts || []).map(function (context) {
        return {
          name: context.name,
          cluster: context.cluster,
          env: context.env,
          env_override: context.env_override || "",
          display: context.display,
          included: Boolean(context.included)
        };
      });
      state.kubeEnvironments = (current.environments || []).slice();
      const envSeen = {};
      state.kubeEnvironments.forEach(function (value) { envSeen[value] = true; });
      contexts.forEach(function (context) {
        [context.env, context.env_override].forEach(function (value) {
          if (!value || envSeen[value]) return;
          envSeen[value] = true;
          state.kubeEnvironments.push(value);
        });
      });
      byID.kube_contexts = {
        id: "kube_contexts",
        title: "Kubernetes contexts",
        description: current.error || "Choose which clusters this hop context scans. Unchecked contexts are written to kube.exclude_contexts.",
        fields: [],
        items: contexts,
        virtual: "kube_contexts",
        kube: current
      };
      state.kubeSelected = {};
      state.kubeEnv = {};
      contexts.forEach(function (context) {
        state.kubeSelected[context.name] = Boolean(context.included);
        if (context.env_override) state.kubeEnv[context.name] = context.env_override;
      });
      state.kubeDirty = false;
    }
    state.sections = wanted.map(function (id) { return byID[id]; }).filter(Boolean);
    if (!state.sections.some(function (section) { return section.id === state.selected; })) {
      state.selected = state.sections.length ? state.sections[0].id : "";
    }
  }

  function sectionById(id) {
    for (let i = 0; i < state.sections.length; i += 1) {
      if (state.sections[i].id === id) return state.sections[i];
    }
    return null;
  }

  function currentSection() {
    return sectionById(state.selected);
  }

  function openScopedForm() {
    if (!state.scoped) return false;
    const section = sectionById(state.scoped.section);
    let item = null;
    (section && section.items ? section.items : []).forEach(function (candidate) {
      if (!item && String(candidate.name || "") === state.scoped.name) item = candidate;
    });
    if (!item) {
      const missing = state.scoped.name;
      const label = section ? addLabel(section) : "entry";
      state.scoped = null;
      state.form = null;
      setMessage("Could not find " + label + " " + missing + " in the editable config.", "err");
      return false;
    }
    state.selected = section.id;
    state.form = {
      sectionId: section.id,
      name: item.name || state.scoped.name,
      values: item,
      isNew: false
    };
    return true;
  }

  function queryTerms() {
    return String(state.query || "").toLowerCase().split(/\s+/).filter(Boolean);
  }

  function itemSearchText(item) {
    const parts = [item && item.name];
    Object.keys(item || {}).forEach(function (key) {
      if (key === "name") return;
      const value = item[key];
      if (Array.isArray(value)) parts.push(value.join(" "));
      else if (value == null) parts.push("");
      else parts.push(String(value));
    });
    return parts.join(" ").toLowerCase();
  }

  function itemMeta(section, item) {
    const value = item || {};
    const text = function (key) { return value[key] == null ? "" : String(value[key]).trim(); };
    const list = function (key) { return Array.isArray(value[key]) ? value[key].join(", ") : text(key); };
    const parts = [];
    switch (section.id) {
      case "servers":
        parts.push(text("host") || text("ssh"));
        parts.push(text("env"));
        if (text("user")) parts.push(text("user"));
        break;
      case "apps":
        parts.push(text("host") && text("port") ? text("host") + ":" + text("port") : text("health_url"));
        parts.push(text("env"));
        break;
      case "shortcuts":
        parts.push(text("url"));
        break;
      case "aliases":
        parts.push(text("url") || text("command"));
        break;
      case "providers":
        parts.push(text("type"));
        parts.push(text("base_url"));
        break;
      case "login":
        parts.push(text("command"));
        break;
      case "git_roots":
      case "git_repos":
      case "kubeconfigs":
      case "packages_images":
        break;
      case "container_registries":
        parts.push(text("host"));
        parts.push(text("type"));
        break;
      case "s3_sources":
        parts.push(text("bucket"));
        parts.push(text("profile"));
        parts.push(text("endpoint"));
        break;
      case "cloud_vms":
        parts.push(text("region"));
        parts.push(text("profile"));
        parts.push(text("type") || "ec2");
        break;
      case "file_sources":
        parts.push(text("type"));
        parts.push(text("root") || text("host") || text("server"));
        break;
      case "workspaces":
        parts.push(text("context"));
        parts.push(text("env"));
        break;
      case "plugins":
        parts.push(text("kind"));
        parts.push(text("command"));
        break;
      default:
        Object.keys(value).forEach(function (key) {
          if (key === "name" || parts.length >= 2) return;
          const candidate = list(key);
          if (candidate) parts.push(candidate);
        });
    }
    return parts.filter(Boolean).join(" · ");
  }

  function addLabel(section) {
    return ADD_LABELS[section.id] || "entry";
  }

  function renderTabs() {
    tabsNode.textContent = "";
    if (state.sections.length < 2) return;
    state.sections.forEach(function (section) {
      const button = document.createElement("button");
      button.type = "button";
      button.className = "page-config-tab" + (section.id === state.selected ? " active" : "");
      button.setAttribute("role", "tab");
      button.setAttribute("aria-selected", section.id === state.selected ? "true" : "false");
      button.appendChild(document.createTextNode(section.title || section.id));
      const count = document.createElement("b");
      count.textContent = String((section.items || []).length);
      button.appendChild(count);
      button.addEventListener("click", function () {
        state.selected = section.id;
        state.query = "";
        state.form = null;
        state.confirm = null;
        searchNode.value = "";
        render();
        searchNode.focus();
      });
      tabsNode.appendChild(button);
    });
  }

  function render() {
    const section = currentSection();
    const scoped = Boolean(state.scoped);
    root.classList.toggle("page-config-scoped", scoped);
    tabsNode.hidden = scoped;
    if (toolsNode) toolsNode.hidden = scoped;
    listNode.hidden = scoped;
    pagerNode.hidden = scoped;
    titleNode.textContent = scoped
      ? "Edit " + (state.scoped.name || "application")
      : state.title ? "Configure " + state.title : "Configure";
    if (state.loading) {
      descriptionNode.textContent = "Loading current config…";
    } else if (state.error) {
      descriptionNode.textContent = state.error;
    } else if (scoped) {
      descriptionNode.textContent = "Changes apply only to this entry.";
    } else if (section) {
      descriptionNode.textContent = section.description || "Edit the entries used by this page.";
    } else {
      descriptionNode.textContent = "No editable config is attached to this page.";
    }

    renderTabs();

    const virtualKubeSection = Boolean(section && section.virtual === "kube_contexts");
    searchNode.disabled = !section || state.loading;
    reloadNode.disabled = state.loading || state.saving;
    addNode.disabled = state.readOnly || state.loading || state.saving || !section || virtualKubeSection;
    addNode.textContent = section ? "Add " + addLabel(section) : "Add";
    searchNode.placeholder = virtualKubeSection ? "Filter Kubernetes contexts…" : section ? "Filter " + String(section.title || "entries").toLowerCase() + "…" : "Filter entries…";

    formHost.textContent = "";
    listNode.textContent = "";
    pagerNode.textContent = "";
    countNode.textContent = "";
    const virtualKube = Boolean(section && section.virtual === "kube_contexts");
    addNode.hidden = virtualKube;

    if (state.loading) {
      renderEmpty("Reading config files…");
      return;
    }
    if (state.error) {
      renderEmpty(state.error);
      return;
    }
    if (!section) {
      renderEmpty("Nothing to configure here.");
      return;
    }

    if (state.readOnly) {
      setMessage("This UI instance has no editable config.", "warn");
    }
    if (virtualKube) {
      renderKubeContexts(section);
      return;
    }

    if (state.form && state.form.sectionId === section.id) {
      renderForm(section);
    }
    if (!scoped) renderList(section);
  }

  function renderEmpty(text) {
    const empty = document.createElement("p");
    empty.className = "page-config-empty";
    empty.textContent = text;
    listNode.appendChild(empty);
  }

  function buildPager(page, pages, go) {
    const pager = document.createElement("div");
    pager.className = "pager";
    const prev = document.createElement("button");
    prev.type = "button";
    prev.className = "ghost";
    prev.textContent = "Previous";
    prev.disabled = page <= 1;
    prev.addEventListener("click", function () { go(page - 1); });
    const label = document.createElement("span");
    label.className = "muted small";
    label.textContent = "Page " + page + " / " + pages;
    const next = document.createElement("button");
    next.type = "button";
    next.className = "ghost";
    next.textContent = "Next";
    next.disabled = page >= pages;
    next.addEventListener("click", function () { go(page + 1); });
    pager.appendChild(prev);
    pager.appendChild(label);
    pager.appendChild(next);
    return pager;
  }

  function renderList(section) {
    const items = section.items || [];
    const terms = queryTerms();
    const filtered = items.filter(function (item) {
      if (!terms.length) return true;
      const haystack = itemSearchText(item);
      return terms.every(function (term) { return haystack.indexOf(term) !== -1; });
    });
    const pages = Math.max(1, Math.ceil(filtered.length / PAGE_SIZE));
    let page = state.pages[section.id] || 1;
    if (page > pages) page = pages;
    if (page < 1) page = 1;
    state.pages[section.id] = page;
    const start = (page - 1) * PAGE_SIZE;
    const slice = filtered.slice(start, start + PAGE_SIZE);

    countNode.textContent = (terms.length ? filtered.length + " of " + items.length : items.length) +
      (items.length === 1 ? " entry" : " entries");

    listNode.textContent = "";
    if (!filtered.length) {
      renderEmpty(items.length ? "No entries match this filter." : "No " + addLabel(section) + " configured yet.");
    }

    slice.forEach(function (item) {
      listNode.appendChild(renderItem(section, item));
    });

    pagerNode.textContent = "";
    if (pages > 1) {
      pagerNode.appendChild(buildPager(page, pages, function (next) {
        state.pages[section.id] = next;
        renderList(section);
      }));
    }
  }

  function renderItem(section, item) {
    const row = document.createElement("article");
    row.className = "page-config-item";

    const main = document.createElement("div");
    main.className = "page-config-item-main";
    const name = document.createElement("strong");
    name.className = "page-config-item-name";
    name.textContent = item.name || "(unnamed)";
    name.title = item.name || "";
    const meta = document.createElement("span");
    meta.className = "page-config-item-meta";
    meta.textContent = itemMeta(section, item) || "configured";
    main.appendChild(name);
    main.appendChild(meta);

    const actions = document.createElement("div");
    actions.className = "page-config-item-actions";

    if (state.confirm && state.confirm.sectionId === section.id && state.confirm.name === item.name) {
      const confirm = document.createElement("div");
      confirm.className = "page-config-confirm";
      const label = document.createElement("span");
      label.textContent = "Delete?";
      const cancel = document.createElement("button");
      cancel.type = "button";
      cancel.className = "ghost";
      cancel.textContent = "Cancel";
      cancel.addEventListener("click", function () {
        state.confirm = null;
        renderList(section);
      });
      const remove = document.createElement("button");
      remove.type = "button";
      remove.className = "page-config-danger";
      remove.textContent = "Delete";
      remove.disabled = state.saving;
      remove.addEventListener("click", function () {
        deleteItem(section, item.name);
      });
      confirm.appendChild(label);
      confirm.appendChild(cancel);
      confirm.appendChild(remove);
      actions.appendChild(confirm);
    } else {
      if (!state.readOnly) {
        const edit = document.createElement("button");
        edit.type = "button";
        edit.className = "ghost";
        edit.textContent = "Edit";
        edit.addEventListener("click", function () {
          state.form = { sectionId: section.id, name: item.name || "", values: item };
          state.confirm = null;
          render();
          const input = formHost.querySelector("input");
          if (input) input.focus();
        });
        const remove = document.createElement("button");
        remove.type = "button";
        remove.className = "ghost";
        remove.textContent = "Delete";
        remove.addEventListener("click", function () {
          state.confirm = { sectionId: section.id, name: item.name || "" };
          renderList(section);
        });
        actions.appendChild(edit);
        actions.appendChild(remove);
      } else {
        const readOnly = document.createElement("span");
        readOnly.className = "page-config-item-meta";
        readOnly.textContent = "read only";
        actions.appendChild(readOnly);
      }
    }

    row.appendChild(main);
    row.appendChild(actions);
    return row;
  }

  function maySaveKube(section) {
    return !state.saving && !state.readOnly && !(section.kube && section.kube.read_only);
  }

  function updateKubeSave() {
    const button = document.getElementById("page-config-kube-save");
    if (!button) return;
    const section = currentSection();
    button.disabled = !section || !maySaveKube(section) || !state.kubeDirty;
  }

  function renderKubeContexts(section) {
    const readOnly = Boolean(section.kube && section.kube.read_only) || state.readOnly;
    if (readOnly) setMessage("Kubernetes context selection is read-only here.", "warn");

    const actions = document.createElement("div");
    actions.className = "page-config-kube-actions";
    const note = document.createElement("span");
    note.textContent = "Unchecked clusters are excluded. Set an environment when the context name is not enough.";
    const save = document.createElement("button");
    save.type = "button";
    save.id = "page-config-kube-save";
    save.className = "primary";
    save.textContent = "Save contexts";
    save.disabled = readOnly || !state.kubeDirty;
    save.addEventListener("click", function () {
      saveKubeContexts(section, save);
    });
    actions.appendChild(note);
    actions.appendChild(save);
    formHost.appendChild(actions);

    const items = section.items || [];
    const terms = queryTerms();
    const filtered = items.filter(function (item) {
      if (!terms.length) return true;
      const hay = [item.name, item.cluster, item.env, item.env_override, item.display].join(" ").toLowerCase();
      return terms.every(function (term) { return hay.indexOf(term) !== -1; });
    });
    const pages = Math.max(1, Math.ceil(filtered.length / PAGE_SIZE));
    let page = state.pages[section.id] || 1;
    if (page > pages) page = pages;
    if (page < 1) page = 1;
    state.pages[section.id] = page;
    const start = (page - 1) * PAGE_SIZE;
    const slice = filtered.slice(start, start + PAGE_SIZE);

    countNode.textContent = (terms.length ? filtered.length + " of " + items.length : items.length) +
      (items.length === 1 ? " context" : " contexts");

    listNode.textContent = "";
    if (!filtered.length) {
      renderEmpty(items.length ? "No contexts match this filter." : "No Kubernetes contexts found. Add a kubeconfig first.");
    }

    slice.forEach(function (item) {
      const row = document.createElement("div");
      row.className = "page-config-kube-item";
      const input = document.createElement("input");
      input.type = "checkbox";
      input.setAttribute("aria-label", "Include " + (item.display || item.name));
      input.checked = Boolean(state.kubeSelected[item.name]);
      input.disabled = readOnly;
      input.addEventListener("change", function () {
        state.kubeSelected[item.name] = input.checked;
        state.kubeDirty = true;
        updateKubeSave();
      });
      const main = document.createElement("span");
      main.className = "page-config-kube-main";
      const name = document.createElement("strong");
      name.textContent = item.display || item.name;
      name.title = item.name;
      const meta = document.createElement("span");
      meta.textContent = [item.name, item.cluster, item.env].filter(Boolean).join(" · ");
      main.appendChild(name);
      main.appendChild(meta);

      const env = document.createElement("select");
      env.className = "page-config-kube-env";
      env.setAttribute("aria-label", "Environment for " + (item.display || item.name));
      env.disabled = readOnly;
      const auto = document.createElement("option");
      auto.value = "";
      auto.textContent = item.env ? "auto · " + item.env : "auto";
      env.appendChild(auto);
      const seen = {};
      state.kubeEnvironments.concat(item.env_override || "", item.env || "").forEach(function (value) {
        if (!value || seen[value]) return;
        seen[value] = true;
        const option = document.createElement("option");
        option.value = value;
        option.textContent = value;
        env.appendChild(option);
      });
      env.value = state.kubeEnv[item.name] || "";
      env.addEventListener("change", function () {
        if (env.value) state.kubeEnv[item.name] = env.value;
        else delete state.kubeEnv[item.name];
        state.kubeDirty = true;
        updateKubeSave();
      });

      row.appendChild(input);
      row.appendChild(main);
      row.appendChild(env);
      listNode.appendChild(row);
    });

    pagerNode.textContent = "";
    if (pages > 1) {
      pagerNode.appendChild(buildPager(page, pages, function (next) {
        state.pages[section.id] = next;
        renderKubeContexts(section);
      }));
    }
  }

  function saveKubeContexts(section, button) {
    if (!maySaveKube(section) || !state.kubeDirty) return;
    const excluded = [];
    ((state.kubeView && state.kubeView.contexts) || []).forEach(function (context) {
      if (!state.kubeSelected[context.name]) excluded.push(context.name);
    });
    state.saving = true;
    button.disabled = true;
    setMessage("Saving Kubernetes contexts…", "");
    requestJSON("/api/kube-contexts", {
      method: "POST",
      headers: { Accept: "application/json", "Content-Type": "application/json" },
      body: JSON.stringify({ exclude: excluded, env: state.kubeEnv })
    })
      .then(function (view) {
        state.saving = false;
        applyView(state.view, view);
        state.selected = section.id;
        render();
        setMessage("Kubernetes contexts saved.", "ok");
        notifyConfigChange("kube_contexts", "");
      })
      .catch(function (error) {
        state.saving = false;
        setMessage(error.message, "err");
        updateKubeSave();
      });
  }

  function startAdd(values) {
    const section = currentSection();
    if (!section || state.readOnly || section.virtual === "kube_contexts") return;
    state.form = { sectionId: section.id, name: "", values: values || {}, isNew: true };
    state.confirm = null;
    render();
    const input = formHost.querySelector("input");
    if (input) input.focus();
  }

  function valueFor(item, field) {
    const value = item[field.key];
    if (field.type === "list") {
      if (Array.isArray(value)) return value.join(", ");
      return value == null ? "" : String(value);
    }
    return value == null ? "" : String(value);
  }

  function nestedArray(value) {
    return Array.isArray(value) ? value : [];
  }

  function nestedObject(value) {
    return value && typeof value === "object" && !Array.isArray(value) ? value : {};
  }

  function renderAppNestedLists(form, section) {
    if (section.id !== "apps") return;
    if (!state.form.values || typeof state.form.values !== "object") state.form.values = {};
    const values = state.form.values;
    const serverField = (section.fields || []).filter(function (field) { return field.key === "server"; })[0];
    const serverOptions = serverField && Array.isArray(serverField.options) ? serverField.options : [];
    APP_LIST_EDITORS.forEach(function (editor) {
      editor.fields.forEach(function (field) {
        if (field.key === "server") field.options = serverOptions;
      });
    });
    const root = document.createElement("div");
    root.className = "page-config-nested-lists";
    function paint() {
      root.textContent = "";
      renderNestedLists(root, values, APP_LIST_EDITORS, paint);
    }
    paint();
    form.appendChild(root);
  }

  function renderNestedLists(container, owner, editors, repaint) {
    editors.forEach(function (editor) {
      const rows = nestedArray(owner[editor.key]);
      owner[editor.key] = rows;
      const block = document.createElement("section");
      block.className = "page-config-nested";
      const head = document.createElement("div");
      head.className = "page-config-nested-head";
      const title = document.createElement("strong");
      title.textContent = editor.label;
      const count = document.createElement("span");
      count.textContent = rows.length + (rows.length === 1 ? " entry" : " entries");
      const add = document.createElement("button");
      add.type = "button";
      add.className = "ghost page-config-nested-add";
      add.textContent = editor.addLabel;
      add.addEventListener("click", function () {
        rows.push(editor.newRow ? editor.newRow() : {});
        repaint();
      });
      head.appendChild(title);
      head.appendChild(count);
      head.appendChild(add);
      block.appendChild(head);
      if (!rows.length) {
        const empty = document.createElement("p");
        empty.className = "page-config-nested-empty";
        empty.textContent = "No " + editor.label.toLowerCase() + " yet.";
        block.appendChild(empty);
      } else {
        const list = document.createElement("div");
        list.className = "page-config-nested-list";
        rows.forEach(function (row, index) {
          if (!row || typeof row !== "object" || Array.isArray(row)) {
            row = {};
            rows[index] = row;
          }
          list.appendChild(renderNestedRow(editor, row, index, rows, repaint));
        });
        block.appendChild(list);
      }
      container.appendChild(block);
    });
  }

  function renderNestedRow(editor, row, index, rows, repaint) {
    const wrapper = document.createElement("div");
    wrapper.className = "page-config-nested-row";
    const head = document.createElement("div");
    head.className = "page-config-nested-row-head";
    const label = document.createElement("strong");
    label.textContent = row.name || (editor.rowLabel + " " + (index + 1));
    const remove = document.createElement("button");
    remove.type = "button";
    remove.className = "ghost page-config-nested-remove";
    remove.textContent = "Remove";
    remove.addEventListener("click", function () {
      rows.splice(index, 1);
      repaint();
    });
    head.appendChild(label);
    head.appendChild(remove);
    wrapper.appendChild(head);

    const fields = document.createElement("div");
    fields.className = "page-config-nested-fields";
    editor.fields.forEach(function (field) {
      fields.appendChild(renderNestedField(row, field, function () {
        if (field.key === "name") label.textContent = row.name || (editor.rowLabel + " " + (index + 1));
      }));
    });
    wrapper.appendChild(fields);

    if ((editor.children || []).length) {
      const children = document.createElement("div");
      children.className = "page-config-nested-children";
      renderNestedLists(children, row, editor.children, repaint);
      wrapper.appendChild(children);
    }
    return wrapper;
  }

  function renderNestedField(row, field, onChange) {
    const label = document.createElement("label");
    label.className = "page-config-field";
    const caption = document.createElement("span");
    caption.textContent = field.label;
    label.appendChild(caption);
    const hasOptions = Array.isArray(field.options) && field.options.length > 0;
    const input = document.createElement(hasOptions ? "select" : "input");
    input.dataset.nestedKey = field.key;
    if (hasOptions) {
      const empty = document.createElement("option");
      empty.value = "";
      empty.textContent = field.emptyLabel || "empty";
      input.appendChild(empty);
      field.options.forEach(function (option) {
        const node = document.createElement("option");
        node.value = option;
        node.textContent = option;
        input.appendChild(node);
      });
      input.value = row[field.key] == null ? "" : String(row[field.key]);
    } else {
      input.type = field.type === "number" ? "number" : field.type === "bool" ? "checkbox" : "text";
      if (field.placeholder) input.placeholder = field.placeholder;
      if (field.type === "bool") {
        input.checked = row[field.key] === true;
      } else {
        input.value = row[field.key] == null ? "" : String(row[field.key]);
      }
    }
    const apply = function () {
      if (field.type === "bool" && !hasOptions) {
        row[field.key] = input.checked;
      } else if (field.type === "number" && !hasOptions) {
        if (input.value === "") delete row[field.key];
        else row[field.key] = Number(input.value);
      } else {
        row[field.key] = input.value.trim();
      }
      onChange();
    };
    input.addEventListener("input", apply);
    input.addEventListener("change", apply);
    label.appendChild(input);
    return label;
  }

  function renderForm(section) {
    const form = document.createElement("form");
    form.className = "page-config-form";
    form.noValidate = false;

    const head = document.createElement("div");
    head.className = "page-config-form-head";
    const heading = document.createElement("strong");
    heading.textContent = state.form.isNew ? "New " + addLabel(section) : "Edit " + state.form.name;
    const hint = document.createElement("span");
    hint.textContent = "Saved to " + section.title;
    head.appendChild(heading);
    head.appendChild(hint);
    form.appendChild(head);

    const values = state.form.values || {};
    if (state.form.isNew && (section.presets || []).length) {
      const presets = document.createElement("div");
      presets.className = "page-config-presets";
      section.presets.forEach(function (preset) {
        const button = document.createElement("button");
        button.type = "button";
        button.className = "ghost page-config-preset";
        button.textContent = preset.label;
        if (preset.description) button.title = preset.description;
        button.addEventListener("click", function () {
          state.form = {
            sectionId: section.id,
            name: String((preset.values || {}).name || ""),
            values: Object.assign({}, preset.values || {}),
            isNew: true
          };
          render();
          const input = formHost.querySelector("input");
          if (input) input.focus();
        });
        presets.appendChild(button);
      });
      form.appendChild(presets);
    }

    const fields = document.createElement("div");
    fields.className = "page-config-fields";
    section.fields.forEach(function (field) {
      const label = document.createElement("label");
      label.className = "page-config-field";
      const caption = document.createElement("span");
      caption.textContent = field.label + (field.required ? " *" : "");
      label.appendChild(caption);

      const hasOptions = Array.isArray(field.options) && field.options.length > 0;
      const input = document.createElement(hasOptions ? "select" : "input");
      input.dataset.key = field.key;
      if (hasOptions) {
        const empty = document.createElement("option");
        empty.value = "";
        empty.textContent = "local (empty)";
        input.appendChild(empty);
        field.options.forEach(function (option) {
          const node = document.createElement("option");
          node.value = option;
          node.textContent = option;
          input.appendChild(node);
        });
        input.value = valueFor(values, field);
      } else {
        input.type = field.type === "number" ? "number" : field.type === "bool" ? "checkbox" : "text";
        if (field.type === "bool") {
          input.checked = values[field.key] === true;
        } else {
          input.value = valueFor(values, field);
          input.placeholder = field.placeholder || "";
        }
      }
      if (field.required) input.required = true;
      if (field.key === "name" && !state.form.isNew) {
        input.readOnly = true;
        input.title = "The name is the stable key for this entry.";
      }
      label.appendChild(input);
      if (field.help) {
        const help = document.createElement("span");
        help.className = "page-config-field-help";
        help.textContent = field.help;
        label.appendChild(help);
      }
      fields.appendChild(label);
    });
    form.appendChild(fields);
    renderAppNestedLists(form, section);

    const actions = document.createElement("div");
    actions.className = "page-config-form-actions";
    if (TESTABLE_SECTIONS[section.id]) {
      const test = document.createElement("button");
      test.type = "button";
      test.className = "ghost page-config-test";
      test.textContent = "Test connection";
      test.disabled = state.saving;
      const testResult = document.createElement("span");
      testResult.className = "page-config-test-result";
      test.addEventListener("click", function () {
        testForm(section, form, test, testResult);
      });
      actions.appendChild(test);
      actions.appendChild(testResult);
    }
    const cancel = document.createElement("button");
    cancel.type = "button";
    cancel.className = "ghost";
    cancel.textContent = "Cancel";
    cancel.addEventListener("click", function () {
      if (state.scoped) {
        close();
        return;
      }
      state.form = null;
      render();
    });
    const save = document.createElement("button");
    save.type = "submit";
    save.className = "primary";
    save.textContent = state.form.isNew ? "Add" : "Save";
    save.disabled = state.saving;
    actions.appendChild(cancel);
    actions.appendChild(save);
    form.appendChild(actions);

    form.addEventListener("submit", function (event) {
      event.preventDefault();
      saveForm(section, form);
    });

    formHost.appendChild(form);
  }

  function testForm(section, form, button, resultNode) {
    if (state.saving) return;
    const item = collect(form, section);
    const label = item.name || section.title || "entry";
    const original = button.textContent;
    button.disabled = true;
    button.textContent = "Testing…";
    setTestResult(resultNode, "Testing " + label + "…", "");
    requestJSON("/api/config/test", {
      method: "POST",
      headers: { Accept: "application/json", "Content-Type": "application/json" },
      body: JSON.stringify({ section: section.id, item: item })
    })
      .then(function (result) {
        button.disabled = state.saving;
        button.textContent = original;
        const detail = result.detail ? " · " + result.detail : "";
        const latency = result.latency_ms ? " · " + result.latency_ms + "ms" : "";
        setTestResult(resultNode, result.message + detail + latency, result.ok ? "ok" : "err");
      })
      .catch(function (error) {
        button.disabled = state.saving;
        button.textContent = original;
        setTestResult(resultNode, error.message, "err");
      });
  }

  function setTestResult(node, text, tone) {
    if (!node) return;
    node.textContent = text || "";
    node.className = "page-config-test-result" + (tone ? " " + tone : "");
  }

  function collect(form, section) {
    const item = {};
    section.fields.forEach(function (field) {
      const input = form.querySelector('[data-key="' + field.key + '"]');
      if (!input) return;
      if (field.type === "bool") {
        item[field.key] = input.checked;
        return;
      }
      const raw = String(input.value || "").trim();
      if (field.type === "number") {
        if (raw !== "") item[field.key] = Number(raw);
        return;
      }
      if (field.type === "list") {
        item[field.key] = raw ? raw.split(/[,\n]/).map(function (part) { return part.trim(); }).filter(Boolean) : [];
        return;
      }
      item[field.key] = raw;
    });
    if (section.id === "apps" && state.form && state.form.values) {
      APP_LIST_EDITORS.forEach(function (editor) {
        const value = state.form.values[editor.key];
        if (Array.isArray(value) && value.length) item[editor.key] = value;
      });
    }
    return item;
  }

  function refreshKubeView() {
    if (state.ids.indexOf("kube_contexts") === -1) return Promise.resolve(null);
    return requestJSON("/api/kube-contexts", { headers: { Accept: "application/json" } }).catch(function (error) {
      return { read_only: true, contexts: [], error: error.message };
    });
  }

  function saveForm(section, form) {
    if (state.saving || state.readOnly) return;
    const item = collect(form, section);
    if (!String(item.name || "").trim()) {
      setMessage("Name is required.", "err");
      return;
    }
    state.saving = true;
    setMessage("Saving " + item.name + "…", "");
    const save = form.querySelector('button[type="submit"]');
    if (save) save.disabled = true;
    requestJSON("/api/config/visual", {
      method: "POST",
      headers: { Accept: "application/json", "Content-Type": "application/json" },
      body: JSON.stringify({ section: section.id, item: item })
    })
      .then(function (view) {
        return refreshKubeView().then(function (kubeView) {
          applyView(view, kubeView);
          state.form = null;
          state.confirm = null;
          state.saving = false;
          state.selected = section.id;
          if (!state.scoped || !openScopedForm()) state.form = null;
          render();
          setMessage("Saved " + item.name + ".", "ok");
          notifyConfigChange(section.id, item.name);
        });
      })
      .catch(function (error) {
        state.saving = false;
        setMessage(error.message, "err");
        if (save) save.disabled = false;
      });
  }

  function deleteItem(section, name) {
    if (state.saving || state.readOnly) return;
    state.saving = true;
    setMessage("Deleting " + name + "…", "");
    requestJSON("/api/config/visual?section=" + encodeURIComponent(section.id) + "&name=" + encodeURIComponent(name), {
      method: "DELETE",
      headers: { Accept: "application/json" }
    })
      .then(function (view) {
        return refreshKubeView().then(function (kubeView) {
          applyView(view, kubeView);
          state.confirm = null;
          state.saving = false;
          state.selected = section.id;
          render();
          setMessage("Deleted " + name + ".", "ok");
          notifyConfigChange(section.id, name);
        });
      })
      .catch(function (error) {
        state.saving = false;
        setMessage(error.message, "err");
        renderList(section);
      });
  }

  function notifyConfigChange(sectionId, name) {
    if (window.hop && window.hop.toast) {
      window.hop.toast(name ? "Config saved · " + name : "Config saved");
    }
    document.dispatchEvent(new CustomEvent("hop:config-changed", {
      detail: { section: sectionId, name: name }
    }));
  }

  function load() {
    state.loading = true;
    state.error = "";
    setMessage("", "");
    render();
    const wantsKube = state.ids.indexOf("kube_contexts") !== -1;
    const visual = requestJSON("/api/config/visual", { headers: { Accept: "application/json" } });
    const kube = wantsKube
      ? requestJSON("/api/kube-contexts", { headers: { Accept: "application/json" } }).catch(function (error) {
        return { read_only: true, contexts: [], error: error.message };
      })
      : Promise.resolve(null);
    Promise.all([visual, kube])
      .then(function (results) {
        state.loading = false;
        applyView(results[0], results[1]);
        if (state.scoped) openScopedForm();
        render();
        if (state.autoAdd) {
          const section = sectionById(state.autoAdd);
          state.autoAdd = "";
          if (section && !state.readOnly && section.virtual !== "kube_contexts") {
            state.selected = section.id;
            render();
            startAdd();
          }
        }
      })
      .catch(function (error) {
        state.loading = false;
        state.error = error.message;
        render();
      });
  }

  function open(trigger) {
    const ids = String(trigger.getAttribute("data-page-config") || "").split(",")
      .map(function (value) { return value.trim(); })
      .filter(Boolean);
    if (!ids.length) return;
    state.ids = ids;
    state.title = trigger.getAttribute("data-page-config-title") || "";
    state.autoAdd = trigger.getAttribute("data-page-config-add") || "";
    const scopedName = String(trigger.getAttribute("data-page-config-name") || "").trim();
    state.scoped = scopedName ? { section: ids[0], name: scopedName } : null;
    state.selected = ids[0];
    state.view = null;
    state.sections = [];
    state.query = "";
    state.pages = {};
    state.form = null;
    state.confirm = null;
    state.saving = false;
    state.readOnly = false;
    state.error = "";
    state.returnFocus = trigger;
    state.kubeView = null;
    state.kubeSelected = {};
    state.kubeEnv = {};
    state.kubeEnvironments = [];
    state.kubeDirty = false;
    searchNode.value = "";
    root.hidden = false;
    document.body.classList.add("page-config-open");
    load();
    window.setTimeout(function () {
      if (state.scoped) {
        const input = formHost.querySelector("input:not([readonly])");
        if (input) {
          input.focus();
          return;
        }
      }
      searchNode.focus();
    }, 80);
  }

  function close() {
    if (root.hidden) return;
    root.hidden = true;
    document.body.classList.remove("page-config-open");
    state.loading = false;
    state.saving = false;
    state.form = null;
    state.confirm = null;
    state.scoped = null;
    setMessage("", "");
    if (state.returnFocus && document.contains(state.returnFocus)) state.returnFocus.focus();
  }

  document.addEventListener("click", function (event) {
    const trigger = event.target.closest("[data-page-config]");
    if (trigger) {
      event.preventDefault();
      open(trigger);
      return;
    }
    if (event.target.closest("[data-page-config-close]")) {
      event.preventDefault();
      close();
    }
  });

  document.addEventListener("keydown", function (event) {
    if (event.key === "Escape" && !root.hidden) {
      event.preventDefault();
      close();
    }
  });

  searchNode.addEventListener("input", function () {
    state.query = searchNode.value;
    const section = currentSection();
    if (!section) return;
    state.pages[section.id] = 1;
    if (section.virtual === "kube_contexts") {
      render();
      searchNode.focus();
      return;
    }
    renderList(section);
  });

  addNode.addEventListener("click", function () {
    startAdd();
  });

  reloadNode.addEventListener("click", function () {
    if (state.saving) return;
    load();
  });
})();

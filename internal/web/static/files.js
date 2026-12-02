(function () {
  "use strict";

  const h = window.hop.escapeHTML;
  const toast = window.hop.toast;
  const el = function (id) { return document.getElementById(id); };
  const ZONES = ["a", "b"];
  const TYPE_TABS = [
    { id: "all", label: "All" },
    { id: "folders", label: "Folders" },
    { id: "images", label: "Images" },
    { id: "documents", label: "Documents" },
    { id: "archives", label: "Archives" },
    { id: "audio", label: "Audio" },
    { id: "video", label: "Video" },
    { id: "other", label: "Other" }
  ];
  const TYPE_EXTENSIONS = {
    images: "avif bmp gif heic ico jpeg jpg png svg tif tiff webp",
    documents: "csv doc docx epub htm html json log markdown md ods odt pdf ppt pptx rtf txt xls xlsx xml yaml yml",
    archives: "7z bz2 deb gz iso jar rar rpm tar tgz war xz zip zst",
    audio: "aac flac m4a mp3 ogg opus wav wma",
    video: "avi flv m4v mkv mov mp4 mpeg mpg webm wmv"
  };
  const EXT_TO_TYPE = Object.keys(TYPE_EXTENSIONS).reduce(function (acc, type) {
    TYPE_EXTENSIONS[type].split(" ").forEach(function (ext) { acc[ext] = type; });
    return acc;
  }, {});
  const BACKEND_ORDER = ["local", "scp", "s3"];
  const ENTRY_LIMIT = 300;

  const state = {
    sources: [],
    zones: {
      a: newZone(),
      b: newZone()
    },
    activeZone: "a",
    detailZone: null,
    drag: null,
    busy: false,
    statToken: 0,
    confirmCopies: true,
    copyMode: false,
    s3Buckets: [],
    s3BucketsLoaded: false,
    s3BucketsLoading: false,
    s3BucketsError: "",
    pendingCopy: null,
    modalFocus: null,
    pendingDelete: null,
    deleteFocus: null
  };

  function newZone() {
    return {
      source: "",
      backend: "",
      target: "",
      path: "",
      entries: [],
      errors: [],
      selected: null,
      loading: false,
      loaded: false,
      filter: "",
      type: "all"
    };
  }

  function api(path, options) {
    const opts = Object.assign({}, options || {});
    opts.headers = Object.assign({ Accept: "application/json" }, (options && options.headers) || {});
    return fetch(path, opts).then(function (response) {
      return response.json().catch(function () { return {}; }).then(function (data) {
        if (!response.ok) throw new Error(data.error || "HTTP " + response.status);
        return data;
      });
    });
  }

  function sourceInfo(name) {
    return state.sources.find(function (source) { return source.name === name; }) || null;
  }

  function sourceType(name) {
    const info = sourceInfo(name);
    return info ? info.type : "";
  }

  function isBucketRoot(entry) {
    if (!entry || !entry.bucket) return false;
    const info = sourceInfo(entry.source);
    if (info && info.bucket) return false;
    return entry.path === entry.bucket;
  }

  function typeLabel(type) {
    if (type === "s3") return "S3";
    if (type === "scp") return "SSH";
    if (type === "local") return "Local";
    return type || "Source";
  }

  function fileType(entry) {
    if (!entry || entry.is_dir) return "folders";
    const name = String(entry.name || entry.path || "").toLowerCase();
    const dot = name.lastIndexOf(".");
    const ext = dot > 0 ? name.slice(dot + 1) : "";
    return EXT_TO_TYPE[ext] || "other";
  }

  function typeTabLabel(id) {
    const tab = TYPE_TABS.find(function (item) { return item.id === id; });
    return tab ? tab.label : "Other";
  }

  function backendTypes() {
    const present = {};
    state.sources.forEach(function (source) { present[source.type] = true; });
    const ordered = BACKEND_ORDER.filter(function (type) { return present[type]; });
    Object.keys(present).sort().forEach(function (type) {
      if (BACKEND_ORDER.indexOf(type) === -1) ordered.push(type);
    });
    return ordered;
  }

  function sourcesForBackend(type) {
    return state.sources.filter(function (source) { return source.type === type; });
  }

  function searchTerms(query) {
    return String(query || "").trim().toLowerCase().split(/\s+/).filter(Boolean);
  }

  function matchesTerms(haystack, terms) {
    const value = String(haystack || "").toLowerCase();
    return terms.every(function (term) { return value.indexOf(term) !== -1; });
  }

  function sourceTitle(source) {
    const parts = [source.name, typeLabel(source.type) + " source"];
    if (source.env) parts.push(source.env + " env");
    if (source.bucket) parts.push("bucket " + source.bucket);
    if (Array.isArray(source.buckets) && source.buckets.length) parts.push("buckets " + source.buckets.join(", "));
    return parts.join(" · ");
  }

  function sourceEnvBadge(source) {
    const env = String(source.env || "").trim().toLowerCase();
    if (!env) return "";
    const safe = /^[a-z0-9_-]+$/.test(env) ? env : "other";
    return '<span class="files-source-env env env-' + safe + '">' + h(env) + "</span>";
  }

  function renderSourcePicker(zone) {
    const st = state.zones[zone];
    const backends = backendTypes();
    if (st.backend && backends.indexOf(st.backend) === -1) st.backend = backends[0] || "";

    const nav = el("backends-" + zone);
    if (nav) {
      nav.innerHTML = backends.map(function (type) {
        const count = sourcesForBackend(type).length;
        const active = st.backend === type;
        return '<button class="files-backend' + (active ? " is-active" : "") + '" type="button"' +
          ' data-backend="' + h(type) + '" aria-pressed="' + (active ? "true" : "false") + '">' +
          h(typeLabel(type)) + '<span>' + count + "</span></button>";
      }).join("");
    }

    const current = el("current-source-" + zone);
    if (current) {
      const info = sourceInfo(st.source);
      current.textContent = info ? sourceTitle(info) : "Choose a source";
      current.title = info ? sourceTitle(info) : "";
    }

    const all = sourcesForBackend(st.backend);
    const list = el("sources-" + zone);
    const showPicker = all.length > 1;
    if (!list) return;
    list.hidden = !showPicker;
    if (!showPicker) {
      list.innerHTML = "";
      return;
    }

    let visible = all;
    if (st.source) {
      const index = visible.findIndex(function (source) { return source.name === st.source; });
      if (index > 0) {
        visible = [visible[index]].concat(visible.slice(0, index), visible.slice(index + 1));
      }
    }
    list.innerHTML = visible.map(function (source) {
      const active = source.name === st.source;
      return '<button class="files-source-chip' + (active ? " is-active" : "") + '" type="button"' +
        ' data-source="' + h(source.name) + '" role="option" aria-selected="' + (active ? "true" : "false") + '"' +
        ' title="' + h(sourceTitle(source)) + '">' +
        '<span class="files-source-name">' + h(source.name) + "</span>" + sourceEnvBadge(source) +
        "</button>";
    }).join("");
  }

  function resetSource(zone) {
    const st = state.zones[zone];
    st.source = "";
    st.target = "";
    st.path = "";
    st.entries = [];
    st.errors = [];
    st.selected = null;
    st.loading = false;
    st.loaded = false;
    st.filter = "";
    st.type = "all";
    if (state.detailZone === zone) state.detailZone = null;
  }

  function setBackend(zone, type) {
    const st = state.zones[zone];
    if (!type || st.backend === type) return;
    st.backend = type;
    const sources = sourcesForBackend(type);
    if (sources.length === 1) {
      selectSource(zone, sources[0]);
      return;
    }
    const current = sourceInfo(st.source);
    if (current && current.type === type) {
      renderSourcePicker(zone);
      renderZone(zone);
      renderDetail();
      updateCopyButtons();
      return;
    }
    resetSource(zone);
    setActiveZone(zone);
    renderSourcePicker(zone);
    renderZone(zone);
    renderDetail();
    updateCopyButtons();
  }

  function selectSource(zone, source) {
    if (!source) return;
    const st = state.zones[zone];
    st.backend = source.type;
    st.source = source.name;
    st.target = source.name + ":";
    st.path = "";
    st.entries = [];
    st.errors = [];
    st.selected = null;
    st.loading = false;
    st.loaded = false;
    st.filter = "";
    st.type = "all";
    if (state.detailZone === zone) state.detailZone = null;
    setActiveZone(zone);
    syncFilter(zone);
    renderSourcePicker(zone);
    renderDetail();
    loadZone(zone);
  }

  function fmtBytes(value) {
    const bytes = Number(value || 0);
    if (!Number.isFinite(bytes) || bytes < 0) return "—";
    if (bytes === 0) return "0 B";
    const units = ["B", "KiB", "MiB", "GiB", "TiB", "PiB"];
    let index = 0;
    let size = bytes;
    while (size >= 1024 && index < units.length - 1) {
      size /= 1024;
      index++;
    }
    return size.toFixed(size >= 100 ? 0 : size >= 10 ? 1 : 2) + " " + units[index];
  }

  function fmtTime(value) {
    if (!value || String(value).indexOf("0001-") === 0) return "—";
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return "—";
    return date.toLocaleString();
  }

  function entryTarget(entry) {
    return entry.source + ":" + entry.path;
  }

  function joinTarget(base, name) {
    if (!base) return name;
    if (base.slice(-1) === ":") return base + name;
    return base.replace(/\/+$/, "") + "/" + name;
  }

  function isRoot(zone) {
    const path = (state.zones[zone].path || "").replace(/\/+$/, "");
    return !path || path === "." || path === "/";
  }

  function isS3BucketEntry(entry) {
    return Boolean(entry) && entry.type === "s3" && entry.is_dir &&
      Boolean(entry.bucket) && entry.name === entry.bucket;
  }

  function isGlobalS3Search(zone) {
    const st = state.zones[zone];
    if (st.backend !== "s3" || !isRoot(zone) || !searchTerms(st.filter).length) return false;
    const info = sourceInfo(st.source);
    return !(info && (info.bucket || (Array.isArray(info.buckets) && info.buckets.length)));
  }

  function loadS3Buckets() {
    if (state.s3BucketsLoaded || state.s3BucketsLoading) return;
    state.s3BucketsLoading = true;
    state.s3BucketsError = "";
    api("/api/files/list?type=s3").then(function (data) {
      state.s3Buckets = (data.entries || []).filter(isS3BucketEntry);
      if (data.errors && data.errors.length) state.s3BucketsError = data.errors[0];
    }).catch(function (error) {
      state.s3Buckets = [];
      state.s3BucketsError = error.message || "Unable to search S3 buckets";
    }).then(function () {
      state.s3BucketsLoading = false;
      state.s3BucketsLoaded = true;
      ZONES.forEach(function (zone) {
        if (isGlobalS3Search(zone)) renderZone(zone);
      });
    });
  }

  function parentTarget(zone) {
    const st = state.zones[zone];
    const base = st.source + ":";
    const path = (st.path || "").replace(/\/+$/, "");
    if (!path || path === "." || path === "/") return base;
    const parts = path.split("/");
    parts.pop();
    const parent = parts.join("/");
    return parent ? base + parent : base;
  }

  function canDropInto(zone) {
    const st = state.zones[zone];
    if (!st.source || !st.target) return false;
    const info = sourceInfo(st.source);
    if (info && info.type === "s3" && !info.bucket && isRoot(zone)) {
      return false;
    }
    return true;
  }

  function searchEntries(zone) {
    const st = state.zones[zone];
    const terms = searchTerms(st.filter);
    if (isGlobalS3Search(zone)) {
      return state.s3Buckets.filter(function (entry) {
        return matchesTerms((entry.name || entry.path) + " " + entry.source, terms);
      });
    }
    if (!terms.length) return st.entries;
    return st.entries.filter(function (entry) {
      return matchesTerms(entry.name || entry.path, terms);
    });
  }

  function visibleEntries(zone) {
    const st = state.zones[zone];
    const entries = searchEntries(zone);
    if (!st.type || st.type === "all") return entries;
    return entries.filter(function (entry) {
      return fileType(entry) === st.type;
    });
  }

  function typeCounts(zone) {
    const counts = { all: 0 };
    TYPE_TABS.forEach(function (tab) {
      if (tab.id !== "all") counts[tab.id] = 0;
    });
    searchEntries(zone).forEach(function (entry) {
      counts.all++;
      const type = fileType(entry);
      counts[type] = (counts[type] || 0) + 1;
    });
    return counts;
  }

  function renderTypeTabs(zone) {
    const nav = el("types-" + zone);
    if (!nav) return;
    const st = state.zones[zone];
    const counts = typeCounts(zone);
    const active = st.type || "all";
    nav.innerHTML = TYPE_TABS.map(function (tab) {
      const selected = tab.id === active;
      return '<button class="files-type' + (selected ? " is-active" : "") + '" type="button"' +
        ' data-type="' + h(tab.id) + '" aria-pressed="' + (selected ? "true" : "false") + '"' +
        ' title="Show ' + h(tab.label.toLowerCase()) + '">' +
        h(tab.label) + '<span>' + (counts[tab.id] || 0) + "</span></button>";
    }).join("");
  }

  function setType(zone, type) {
    const st = state.zones[zone];
    st.type = type || "all";
    if (st.selected) {
      const visible = visibleEntries(zone);
      const found = visible.some(function (entry) {
        return entryTarget(entry) === st.selected.target;
      });
      if (!found) {
        st.selected = null;
        if (state.detailZone === zone) state.detailZone = null;
      }
    }
    setActiveZone(zone);
    renderZone(zone);
    renderDetail();
    updateCopyButtons();
  }

  function entryForRow(zone, row) {
    const target = row.dataset.target;
    return searchEntries(zone).find(function (entry) {
      return entryTarget(entry) === target;
    }) || null;
  }

  function pickDefaults() {
    const s3 = state.sources.find(function (source) { return source.type === "s3"; });
    const scp = state.sources.find(function (source) { return source.type === "scp"; });
    const local = state.sources.find(function (source) { return source.type === "local"; });
    let a = s3 ? s3.name : state.sources[0].name;
    let b = a;
    if (s3 && scp) b = scp.name;
    else if (s3 && local) b = local.name;
    else if (scp) b = scp.name;
    else if (state.sources.length > 1) {
      b = state.sources.find(function (source) { return source.name !== a; }).name;
    }
    return { a: a, b: b };
  }

  function loadSources() {
    return api("/api/files/sources").then(function (data) {
      state.sources = data.sources || [];
      if (!state.sources.length) {
        showError("No file or S3 sources are configured.");
        return;
      }
      const defaults = pickDefaults();
      ZONES.forEach(function (zone) {
        const st = state.zones[zone];
        const name = defaults[zone];
        const info = sourceInfo(name);
        st.source = name;
        st.backend = info ? info.type : "";
        st.target = name + ":";
      });
      renderZone("a");
      renderZone("b");
      return state.copyMode ? Promise.all([loadZone("a"), loadZone("b")]) : loadZone("a");
    });
  }

  function loadZone(zone) {
    const st = state.zones[zone];
    if (!st.target) return Promise.resolve();
    st.loading = true;
    st.errors = [];
    renderZone(zone);
    return api("/api/files/list?target=" + encodeURIComponent(st.target)).then(function (data) {
      st.entries = data.entries || [];
      st.errors = data.errors || [];
      st.source = data.source || st.source;
      st.path = data.path || "";
      st.target = data.target || st.target;
      if (st.selected) {
        const match = st.entries.find(function (entry) {
          return entryTarget(entry) === st.selected.target;
        });
        st.selected = match ? { entry: match, target: entryTarget(match) } : null;
        if (!match && state.detailZone === zone) state.detailZone = null;
      }
    }).catch(function (error) {
      st.entries = [];
      st.errors = [error.message || "Unable to list this target"];
    }).then(function () {
      st.loading = false;
      st.loaded = true;
      renderZone(zone);
      renderDetail();
    });
  }

  function renderZone(zone) {
    const st = state.zones[zone];
    renderSourcePicker(zone);
    if (st.source) {
      renderCrumbs(zone);
      renderTypeTabs(zone);
    } else {
      el("crumbs-" + zone).innerHTML = "";
      el("types-" + zone).innerHTML = "";
    }
    syncFilter(zone);
    updateFilterPlaceholder(zone);

    const visible = visibleEntries(zone);
    const globalSearch = isGlobalS3Search(zone);
    const list = el("list-" + zone);
    if (!st.source) {
      list.innerHTML = '<div class="files-empty"><strong>Choose a source</strong>Pick a backend and a source above, or search for a bucket.</div>';
    } else if (globalSearch && state.s3BucketsLoading) {
      list.innerHTML = '<div class="dash-loading">Searching all S3 buckets…</div>';
    } else if (globalSearch && state.s3BucketsError && !state.s3Buckets.length) {
      list.innerHTML = '<div class="files-empty"><strong>Cannot search S3 buckets</strong>' + h(state.s3BucketsError) + "</div>";
    } else if (globalSearch && !visible.length) {
      list.innerHTML = '<div class="files-empty"><strong>No matches</strong>No S3 bucket matches “' + h(st.filter) + '”.</div>';
    } else if (st.loading) {
      list.innerHTML = '<div class="dash-loading">Loading ' + h(st.target || "sources") + "…</div>";
    } else if (st.errors.length && !st.entries.length) {
      list.innerHTML = '<div class="files-empty"><strong>Cannot list this target</strong>' + h(st.errors[0]) + "</div>";
    } else if (!st.entries.length) {
      list.innerHTML = '<div class="files-empty"><strong>Empty</strong>No files or prefixes here.</div>';
    } else if (!visible.length) {
      const typeLabelText = typeTabLabel(st.type);
      const detail = st.filter ? "Nothing matches “" + h(st.filter) + "”." : "No " + h(typeLabelText.toLowerCase()) + " here.";
      list.innerHTML = '<div class="files-empty"><strong>No matches</strong>' + detail + "</div>";
    } else {
      const shown = visible.slice(0, ENTRY_LIMIT);
      list.innerHTML = shown.map(function (entry) {
        return rowHTML(entry, zone);
      }).join("") + (visible.length > ENTRY_LIMIT
        ? '<div class="files-more">Showing first ' + ENTRY_LIMIT + " of " + visible.length + " matches — refine search.</div>"
        : "");
    }

    let count = "—";
    if (globalSearch && state.s3BucketsLoaded && !state.s3BucketsLoading) {
      count = visible.length + (visible.length === 1 ? " bucket" : " buckets");
    } else if (st.source && !st.loading) {
      const filtered = Boolean(st.filter) || (st.type && st.type !== "all");
      if (filtered) count = visible.length + " of " + st.entries.length;
      else count = st.entries.length + (st.entries.length === 1 ? " entry" : " entries");
    }
    el("count-" + zone).textContent = count;
    el("path-" + zone).textContent = globalSearch ? "all S3 buckets" : st.target || "—";
    el("path-" + zone).title = globalSearch ? "Searching every S3 bucket across all profiles" : st.target || "";
    el("drop-" + zone).classList.toggle("is-busy", !st.source || st.loading || state.busy);

    const up = document.querySelector('.files-up[data-zone="' + zone + '"]');
    if (up) up.disabled = !st.source || st.loading || isRoot(zone);
    const refresh = document.querySelector('.files-refresh-zone[data-zone="' + zone + '"]');
    if (refresh) refresh.disabled = !st.source || st.loading;

    markSelection();
    updateCopyButtons();
  }

  function renderCrumbs(zone) {
    const st = state.zones[zone];
    const root = el("crumbs-" + zone);
    const parts = [{ label: st.source || "root", target: (st.source || "") + ":" }];
    const path = (st.path || "").replace(/\/+$/, "");
    const absolute = sourceType(st.source) === "local" && path.charAt(0) === "/";
    if (path && path !== ".") {
      let acc = "";
      path.split("/").filter(Boolean).forEach(function (segment) {
        acc = acc ? acc + "/" + segment : segment;
        parts.push({
          label: segment,
          target: st.source + ":" + (absolute ? "/" + acc : acc)
        });
      });
    }
    root.innerHTML = parts.map(function (part, index) {
      const current = index === parts.length - 1;
      const button = '<button class="files-crumb ' + (current ? "is-current" : "") + '" type="button" data-target="' + h(part.target) + '">' + h(part.label) + "</button>";
      return (index ? '<span class="files-crumb-sep">/</span>' : "") + button;
    }).join("");
  }

  function rowHTML(entry, zone) {
    const st = state.zones[zone];
    const target = entryTarget(entry);
    const selected = st.selected && st.selected.target === target;
    const dir = Boolean(entry.is_dir);
    const name = entry.name || entry.path || "—";
    const meta = [typeLabel(entry.type), dir ? "folder" : typeTabLabel(fileType(entry))];
    if (entry.bucket && entry.name === entry.bucket && isGlobalS3Search(zone)) meta.push(entry.source);
    if (entry.bucket) meta.push("bucket " + entry.bucket);
    return '<div class="files-row ' + (dir ? "is-dir " : "") + (selected ? "is-selected" : "") + '"' +
      ' draggable="' + (state.copyMode ? "true" : "false") + '" data-zone="' + zone + '" data-target="' + h(target) + '" role="option"' +
      ' aria-selected="' + (selected ? "true" : "false") + '" title="' + h(target) + '">' +
      '<span class="files-grip" aria-hidden="true">' + grip() + "</span>" +
      '<span class="files-icon">' + icon(dir) + "</span>" +
      '<span class="files-name">' + h(name) + "<small>" + h(meta.join(" · ")) + "</small></span>" +
      '<span class="files-size">' + (dir ? "—" : fmtBytes(entry.size)) + "</span>" +
      '<span class="files-time">' + h(fmtTime(entry.mod_time)) + "</span>" +
      "</div>";
  }

  function grip() {
    return '<svg viewBox="0 0 10 16" width="8" height="14" fill="currentColor" aria-hidden="true"><circle cx="2" cy="3" r="1"></circle><circle cx="8" cy="3" r="1"></circle><circle cx="2" cy="8" r="1"></circle><circle cx="8" cy="8" r="1"></circle><circle cx="2" cy="13" r="1"></circle><circle cx="8" cy="13" r="1"></circle></svg>';
  }

  function icon(dir) {
    if (dir) {
      return '<svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V7Z"></path></svg>';
    }
    return '<svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M6 3h8l4 4v14H6V3Z"></path><path d="M14 3v4h4"></path></svg>';
  }

  function setActiveZone(zone) {
    state.activeZone = zone;
    markSelection();
  }

  function markSelection() {
    document.querySelectorAll(".files-row").forEach(function (row) {
      const st = state.zones[row.dataset.zone];
      const selected = st && st.selected;
      const on = Boolean(selected && selected.target === row.dataset.target);
      row.classList.toggle("is-selected", on);
      row.setAttribute("aria-selected", on ? "true" : "false");
    });
    document.querySelectorAll(".files-zone").forEach(function (node) {
      node.classList.toggle("is-active", node.dataset.zone === state.activeZone);
    });
  }

  function selectEntry(zone, entry) {
    const target = entryTarget(entry);
    state.zones[zone].selected = { entry: entry, target: target };
    state.activeZone = zone;
    state.detailZone = zone;
    markSelection();
    renderDetail();
    updateCopyButtons();
    loadStat(zone, target);
  }

  function loadStat(zone, target) {
    const token = ++state.statToken;
    api("/api/files/stat?target=" + encodeURIComponent(target)).then(function (data) {
      if (token !== state.statToken) return;
      const selected = state.zones[zone].selected;
      if (!selected || selected.target !== target) return;
      if (data.entry) selected.entry = data.entry;
      updateSelectedRow(zone);
      renderDetail();
      updateCopyButtons();
    }).catch(function () {});
  }

  function updateSelectedRow(zone) {
    const selected = state.zones[zone].selected;
    if (!selected) return;
    document.querySelectorAll('.files-row[data-zone="' + zone + '"]').forEach(function (row) {
      if (row.dataset.target !== selected.target) return;
      const size = row.querySelector(".files-size");
      const time = row.querySelector(".files-time");
      if (size) size.textContent = selected.entry.is_dir ? "—" : fmtBytes(selected.entry.size);
      if (time) time.textContent = fmtTime(selected.entry.mod_time);
    });
  }

  function clearSelection() {
    state.zones.a.selected = null;
    state.zones.b.selected = null;
    state.detailZone = null;
    markSelection();
    renderDetail();
    updateCopyButtons();
  }

  function closeDetail() {
    state.detailZone = null;
    renderDetail();
  }

  function navigate(zone, target) {
    const st = state.zones[zone];
    st.target = target;
    st.path = "";
    st.entries = [];
    st.errors = [];
    st.selected = null;
    st.filter = "";
    if (state.detailZone === zone) state.detailZone = null;
    setActiveZone(zone);
    syncFilter(zone);
    renderDetail();
    loadZone(zone);
  }

  function openEntry(zone, entry) {
    if (!entry || !entry.is_dir) return;
    const st = state.zones[zone];
    if (entry.source && entry.source !== st.source) {
      st.source = entry.source;
      const info = sourceInfo(entry.source);
      if (info) st.backend = info.type;
    }
    navigate(zone, entryTarget(entry));
  }

  function renderDetail() {
    const detail = el("files-detail");
    const workbench = el("files-workbench");
    const zone = state.detailZone;
    if (!zone || !state.zones[zone].selected) {
      detail.hidden = true;
      if (workbench) workbench.classList.remove("has-detail");
      document.body.classList.remove("files-detail-open");
      return;
    }
    const selected = state.zones[zone].selected;
    const entry = selected.entry;
    detail.hidden = false;
    if (workbench) workbench.classList.add("has-detail");
    document.body.classList.add("files-detail-open");
    el("detail-name").textContent = entry.name || entry.path || "—";

    const info = sourceInfo(entry.source);
    const rows = [
      ["Backend", typeLabel(info ? info.type : entry.type) + " · " + entry.source],
      ["Target", selected.target],
      ["Size", entry.is_dir ? "—" : fmtBytes(entry.size)],
      ["Modified", fmtTime(entry.mod_time)],
      ["Kind", entry.is_dir ? "Folder / prefix" : "File"]
    ];
    if (entry.bucket) rows.splice(2, 0, ["Bucket", entry.bucket]);
    el("detail-meta").innerHTML = rows.map(function (row) {
      return "<div><dt>" + h(row[0]) + '</dt><dd title="' + h(row[1]) + '">' + h(row[1]) + "</dd></div>";
    }).join("");

    const open = el("detail-open");
    open.hidden = !entry.is_dir;
    const download = el("detail-download");
    download.hidden = entry.is_dir;
    if (entry.is_dir) {
      download.removeAttribute("href");
    } else {
      download.href = "/api/files/download?target=" + encodeURIComponent(selected.target);
    }

    const other = zone === "a" ? "b" : "a";
    const copy = el("detail-copy");
    if (state.copyMode) {
      copy.textContent = zone === "a" ? "Copy to target →" : "← Copy to source";
      copy.disabled = state.busy || !canDropInto(other);
      copy.title = canDropInto(other) ? "" : "Open a bucket or folder in the other pane first";
    } else {
      copy.textContent = "Copy…";
      copy.disabled = state.busy;
      copy.title = "Open the source and target panes to choose a destination";
    }

    const del = el("detail-delete");
    const bucketRoot = isBucketRoot(entry);
    del.disabled = state.busy || bucketRoot;
    del.title = bucketRoot ? "Open the bucket and delete its contents instead" : "";
  }

  function updateCopyButtons() {
    ZONES.forEach(function (zone) {
      const button = document.querySelector('.files-copy-here[data-zone="' + zone + '"]');
      if (!button) return;
      const other = zone === "a" ? "b" : "a";
      const selected = state.zones[other].selected;
      const enabled = !state.busy && Boolean(selected) && canDropInto(zone);
      button.disabled = !enabled;
      if (!selected) {
        button.title = "Select a file or folder in the other pane first";
      } else if (!canDropInto(zone)) {
        button.title = "Open a bucket or folder in this pane first";
      } else {
        button.title = "Copy " + (selected.entry.name || selected.entry.path) + " into " + (state.zones[zone].target || "this folder");
      }
    });
  }

  function setCopyMode(on) {
    state.copyMode = Boolean(on);
    document.body.classList.toggle("files-copy-mode", state.copyMode);
    const button = el("files-copy-mode");
    if (button) {
      button.textContent = state.copyMode ? "Done" : "Copy";
      button.title = state.copyMode ? "Close the source and target panes" : "Open the source and target panes to copy";
      button.setAttribute("aria-pressed", state.copyMode ? "true" : "false");
    }
    const sourceLabel = el("zone-label-a");
    if (sourceLabel) sourceLabel.textContent = state.copyMode ? "Source" : "Files";
    if (state.copyMode) {
      const target = state.zones.b;
      if (!target.loaded && !target.loading) loadZone("b");
    } else {
      state.drag = null;
      if (state.detailZone === "b") state.detailZone = null;
      hideDropTargets();
    }
    renderZone("a");
    renderZone("b");
    renderDetail();
    updateCopyButtons();
  }

  function copyHere(zone) {
    const other = zone === "a" ? "b" : "a";
    const selected = state.zones[other].selected;
    if (!selected) {
      toast("Select a file or folder in the other pane first", true);
      return;
    }
    if (!canDropInto(zone)) {
      toast("Open a bucket or folder in this pane first", true);
      return;
    }
    const dst = joinTarget(state.zones[zone].target, selected.entry.name || selected.entry.path);
    if (selected.target === dst) {
      toast("Source and destination are the same", true);
      return;
    }
    requestCopy(selected.target, dst, Boolean(selected.entry.is_dir), zone);
  }

  function copyProblem(src, dst, recursive) {
    if (src === dst) return "Source and destination are the same";
    if (recursive) {
      const base = src.replace(/\/+$/, "");
      if (dst === base || dst.indexOf(base + "/") === 0) return "Cannot copy a folder into itself";
    }
    return "";
  }

  function loadCopyPreference() {
    try {
      const saved = localStorage.getItem("hop.files.confirmCopy");
      state.confirmCopies = saved !== "0";
    } catch (_) {
      state.confirmCopies = true;
    }
    const toggle = el("files-confirm-copy");
    if (toggle) toggle.checked = state.confirmCopies;
  }

  function setConfirmCopies(value) {
    state.confirmCopies = Boolean(value);
    try {
      localStorage.setItem("hop.files.confirmCopy", state.confirmCopies ? "1" : "0");
    } catch (_) {}
    const toggle = el("files-confirm-copy");
    if (toggle) toggle.checked = state.confirmCopies;
  }

  function requestCopy(src, dst, recursive, targetZone) {
    if (state.busy) return;
    const problem = copyProblem(src, dst, recursive);
    if (problem) {
      toast(problem, true);
      return;
    }
    if (!state.confirmCopies) {
      copyTargets(src, dst, recursive, targetZone);
      return;
    }
    state.pendingCopy = { src: src, dst: dst, recursive: recursive, targetZone: targetZone };
    state.modalFocus = document.activeElement;
    el("files-copy-from").textContent = src;
    el("files-copy-to").textContent = dst;
    el("files-copy-kind").textContent = recursive ? "Folder / prefix (recursive)" : "File";
    el("files-copy-again").checked = false;
    el("files-copy-modal").hidden = false;
    document.body.classList.add("files-modal-open");
    el("files-copy-confirm").focus();
  }

  function closeCopyConfirm() {
    state.pendingCopy = null;
    el("files-copy-modal").hidden = true;
    document.body.classList.remove("files-modal-open");
    const focus = state.modalFocus;
    state.modalFocus = null;
    if (focus && focus.focus) {
      try {
        focus.focus();
      } catch (_) {}
    }
  }

  function confirmCopy() {
    const pending = state.pendingCopy;
    const again = el("files-copy-again").checked;
    closeCopyConfirm();
    if (!pending) return;
    if (again) setConfirmCopies(false);
    copyTargets(pending.src, pending.dst, pending.recursive, pending.targetZone);
  }

  function requestDelete(zone) {
    if (state.busy) return;
    const selected = state.zones[zone] && state.zones[zone].selected;
    if (!selected) return;
    if (isBucketRoot(selected.entry)) {
      toast("Open the bucket and delete its contents instead", true);
      return;
    }
    state.pendingDelete = {
      zone: zone,
      target: selected.target,
      entry: selected.entry,
      recursive: Boolean(selected.entry.is_dir)
    };
    state.deleteFocus = document.activeElement;
    el("files-delete-target").textContent = selected.target;
    el("files-delete-kind").textContent = selected.entry.is_dir ? "Folder / prefix (recursive)" : "File";
    el("files-delete-warning").textContent = selected.entry.is_dir
      ? "This folder and everything inside will be permanently deleted."
      : "This file will be permanently deleted.";
    el("files-delete-modal").hidden = false;
    document.body.classList.add("files-modal-open");
    el("files-delete-cancel").focus();
  }

  function closeDeleteConfirm() {
    state.pendingDelete = null;
    el("files-delete-modal").hidden = true;
    if (el("files-copy-modal").hidden) document.body.classList.remove("files-modal-open");
    const focus = state.deleteFocus;
    state.deleteFocus = null;
    if (focus && focus.focus) {
      try {
        focus.focus();
      } catch (_) {}
    }
  }

  function confirmDelete() {
    const pending = state.pendingDelete;
    closeDeleteConfirm();
    if (!pending) return;
    deleteTarget(pending.zone, pending.target, pending.recursive, pending.entry);
  }

  function deleteTarget(zone, target, recursive, entry) {
    if (state.busy) return Promise.resolve();
    state.busy = true;
    renderZone(zone);
    renderDetail();
    updateCopyButtons();
    toast(recursive ? "Deleting folder…" : "Deleting file…");
    return api("/api/files/delete", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ target: target, recursive: recursive })
    }).then(function () {
      ZONES.forEach(function (item) {
        const selected = state.zones[item].selected;
        if (selected && selected.target === target) state.zones[item].selected = null;
      });
      if (state.detailZone === zone) state.detailZone = null;
      markSelection();
      toast("Deleted " + (entry.name || entry.path || target));
      return loadZone(zone);
    }).catch(function (error) {
      toast("Delete failed: " + (error.message || "error"), true);
    }).then(function () {
      state.busy = false;
      renderZone(zone);
      renderDetail();
      updateCopyButtons();
    });
  }

  function copyTargets(src, dst, recursive, targetZone) {
    if (state.busy) return Promise.resolve();
    const problem = copyProblem(src, dst, recursive);
    if (problem) {
      toast(problem, true);
      return Promise.resolve();
    }
    state.busy = true;
    renderZone(targetZone);
    renderDetail();
    updateCopyButtons();
    toast(recursive ? "Copying folder…" : "Copying file…");
    return api("/api/files/copy", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        src: src,
        dst: dst,
        recursive: recursive,
        concurrency: 16,
        part_concurrency: 8,
        part_size_mb: 16
      })
    }).then(function (data) {
      if (data.errors && data.errors.length) {
        toast("Copied with errors: " + data.errors[0], true);
      } else {
        const objects = Number(data.objects || 0);
        toast("Copied " + objects + " object" + (objects === 1 ? "" : "s") + " (" + fmtBytes(data.bytes) + ")");
      }
      return loadZone(targetZone);
    }).catch(function (error) {
      toast("Copy failed: " + (error.message || "error"), true);
    }).then(function () {
      state.busy = false;
      renderZone(targetZone);
      renderDetail();
      updateCopyButtons();
    });
  }

  function bindZone(zone) {
    const list = el("list-" + zone);
    const crumbs = el("crumbs-" + zone);
    const types = el("types-" + zone);
    const drop = el("drop-" + zone);
    const backends = el("backends-" + zone);
    const sourceList = el("sources-" + zone);
    const filter = el("filter-" + zone);
    const filterForm = el("filter-form-" + zone);

    drop.addEventListener("mousedown", function () { setActiveZone(zone); });

    crumbs.addEventListener("click", function (event) {
      const button = event.target.closest(".files-crumb");
      if (!button) return;
      navigate(zone, button.dataset.target);
    });

    types.addEventListener("click", function (event) {
      const button = event.target.closest(".files-type");
      if (!button) return;
      setType(zone, button.dataset.type);
    });

    list.addEventListener("click", function (event) {
      const row = event.target.closest(".files-row");
      if (!row) return;
      const entry = entryForRow(zone, row);
      if (entry) selectEntry(zone, entry);
    });

    list.addEventListener("dblclick", function (event) {
      const row = event.target.closest(".files-row");
      if (!row) return;
      const entry = entryForRow(zone, row);
      if (entry && entry.is_dir) openEntry(zone, entry);
    });

    list.addEventListener("dragstart", function (event) {
      if (!state.copyMode) {
        event.preventDefault();
        return;
      }
      const row = event.target.closest(".files-row");
      if (!row) return;
      const entry = entryForRow(zone, row);
      if (!entry) return;
      const payload = {
        src: entryTarget(entry),
        name: entry.name || entry.path,
        is_dir: Boolean(entry.is_dir),
        zone: zone
      };
      state.drag = payload;
      row.classList.add("is-dragging");
      showDropTargets(zone);
      try {
        event.dataTransfer.setData("application/x-hop-file", JSON.stringify(payload));
        event.dataTransfer.setData("text/plain", payload.src);
        event.dataTransfer.effectAllowed = "copy";
      } catch (_) {}
    });

    list.addEventListener("dragend", function () {
      document.querySelectorAll(".files-row.is-dragging").forEach(function (row) {
        row.classList.remove("is-dragging");
      });
      state.drag = null;
      hideDropTargets();
    });

    if (backends) {
      backends.addEventListener("click", function (event) {
        const button = event.target.closest(".files-backend");
        if (!button) return;
        setBackend(zone, button.dataset.backend);
      });
    }

    if (sourceList) {
      sourceList.addEventListener("click", function (event) {
        const button = event.target.closest(".files-source-chip");
        if (!button) return;
        const info = sourceInfo(button.dataset.source);
        if (info) selectSource(zone, info);
      });
    }

    if (filterForm) {
      filterForm.addEventListener("submit", function (event) {
        event.preventDefault();
        setFilter(zone, filter.value);
        filter.blur();
      });
    }

    filter.addEventListener("input", function (event) {
      setFilter(zone, event.target.value);
    });

    filter.addEventListener("focus", function () { setActiveZone(zone); });

    filter.addEventListener("keydown", function (event) {
      if (event.key !== "Escape") return;
      event.preventDefault();
      filter.value = "";
      setFilter(zone, "");
      filter.blur();
    });

    document.querySelector('.files-up[data-zone="' + zone + '"]').addEventListener("click", function () {
      if (isRoot(zone)) return;
      navigate(zone, parentTarget(zone));
    });

    document.querySelector('.files-refresh-zone[data-zone="' + zone + '"]').addEventListener("click", function () {
      if (isGlobalS3Search(zone)) {
        state.s3BucketsLoaded = false;
        loadS3Buckets();
      }
      loadZone(zone);
    });

    document.querySelector('.files-copy-here[data-zone="' + zone + '"]').addEventListener("click", function () {
      copyHere(zone);
    });

    bindDrop(zone);
  }

  function setFilter(zone, value) {
    const st = state.zones[zone];
    st.filter = value || "";
    if (st.selected) {
      const visible = visibleEntries(zone);
      const found = visible.some(function (entry) {
        return entryTarget(entry) === st.selected.target;
      });
      if (!found) {
        st.selected = null;
        if (state.detailZone === zone) state.detailZone = null;
      }
    }
    setActiveZone(zone);
    if (isGlobalS3Search(zone)) loadS3Buckets();
    renderZone(zone);
    renderDetail();
    updateCopyButtons();
  }

  function syncFilter(zone) {
    const input = el("filter-" + zone);
    if (!input) return;
    const value = state.zones[zone].filter || "";
    if (input.value !== value) input.value = value;
  }

  function updateFilterPlaceholder(zone) {
    const st = state.zones[zone];
    const input = el("filter-" + zone);
    if (!input) return;
    const info = sourceInfo(st.source);
    let placeholder = "Search files and folders…  /";
    if (info && info.type === "s3") {
      placeholder = info.bucket || !isRoot(zone) ? "Search objects…  /" : "Search all S3 buckets…  /";
    }
    input.placeholder = placeholder;
    input.disabled = !st.source;
  }

  function bindDrop(zone) {
    const drop = el("drop-" + zone);
    drop.addEventListener("dragover", function (event) {
      if (!state.drag || state.drag.zone === zone || !canDropInto(zone) || state.zones[zone].loading || state.busy) return;
      event.preventDefault();
      event.dataTransfer.dropEffect = "copy";
      drop.classList.add("is-over");
    });
    drop.addEventListener("dragleave", function (event) {
      if (!drop.contains(event.relatedTarget)) drop.classList.remove("is-over");
    });
    drop.addEventListener("drop", function (event) {
      event.preventDefault();
      drop.classList.remove("is-over");
      let payload = state.drag;
      try {
        const raw = event.dataTransfer.getData("application/x-hop-file");
        if (raw) payload = JSON.parse(raw);
      } catch (_) {}
      state.drag = null;
      hideDropTargets();
      if (!payload) return;
      if (payload.zone === zone) {
        toast("Drop the file on the other pane to copy it", true);
        return;
      }
      if (!canDropInto(zone)) {
        toast("Open a bucket or folder in this pane first", true);
        return;
      }
      const dst = joinTarget(state.zones[zone].target, payload.name);
      if (payload.src === dst) {
        toast("Source and destination are the same", true);
        return;
      }
      requestCopy(payload.src, dst, Boolean(payload.is_dir), zone);
    });
  }

  function showDropTargets(sourceZone) {
    if (!state.copyMode) return;
    ZONES.forEach(function (zone) {
      const overlay = el("overlay-" + zone);
      const drop = el("drop-" + zone);
      if (!overlay || !drop) return;
      const target = zone !== sourceZone && canDropInto(zone) && !state.zones[zone].loading && !state.busy;
      overlay.hidden = !target;
      drop.classList.toggle("is-drop-target", target);
      if (target) {
        const label = el("overlay-target-" + zone);
        if (label) label.textContent = state.zones[zone].target || "this folder";
      }
    });
  }

  function hideDropTargets() {
    ZONES.forEach(function (zone) {
      const overlay = el("overlay-" + zone);
      if (overlay) overlay.hidden = true;
      const drop = el("drop-" + zone);
      if (drop) drop.classList.remove("is-drop-target", "is-over");
    });
  }

  function swapZones() {
    const a = state.zones.a;
    const b = state.zones.b;
    const tmp = { source: a.source, backend: a.backend, target: a.target, path: a.path };
    a.source = b.source;
    a.backend = b.backend;
    a.target = b.target;
    a.path = b.path;
    b.source = tmp.source;
    b.backend = tmp.backend;
    b.target = tmp.target;
    b.path = tmp.path;
    a.selected = null;
    b.selected = null;
    a.filter = "";
    b.filter = "";
    a.type = "all";
    b.type = "all";
    a.entries = [];
    b.entries = [];
    a.errors = [];
    b.errors = [];
    state.detailZone = null;
    state.activeZone = "a";
    renderDetail();
    loadZone("a");
    loadZone("b");
  }

  function scrollSelectedIntoView(zone) {
    const selected = state.zones[zone].selected;
    if (!selected) return;
    document.querySelectorAll('.files-row[data-zone="' + zone + '"]').forEach(function (row) {
      if (row.dataset.target === selected.target) row.scrollIntoView({ block: "nearest" });
    });
  }

  function downloadTarget(target) {
    const link = document.createElement("a");
    link.href = "/api/files/download?target=" + encodeURIComponent(target);
    link.download = "";
    document.body.appendChild(link);
    link.click();
    link.remove();
  }

  function showError(message) {
    const html = '<div class="files-empty"><strong>Files unavailable</strong>' + h(message) + "</div>";
    el("list-a").innerHTML = html;
    el("list-b").innerHTML = html;
    el("types-a").innerHTML = "";
    el("types-b").innerHTML = "";
    el("backends-a").innerHTML = "";
    el("backends-b").innerHTML = "";
    el("sources-a").innerHTML = "";
    el("sources-b").innerHTML = "";
    el("current-source-a").textContent = "Unavailable";
    el("current-source-b").textContent = "Unavailable";
    el("count-a").textContent = "—";
    el("count-b").textContent = "—";
    toast(message, true);
  }

  function init() {
    ZONES.forEach(bindZone);
    loadCopyPreference();

    el("files-copy-mode").addEventListener("click", function () {
      setCopyMode(!state.copyMode);
    });

    el("files-confirm-copy").addEventListener("change", function (event) {
      setConfirmCopies(event.target.checked);
    });
    el("files-copy-cancel").addEventListener("click", closeCopyConfirm);
    document.querySelector("[data-copy-cancel]").addEventListener("click", closeCopyConfirm);
    el("files-copy-confirm").addEventListener("click", confirmCopy);

    el("files-delete-cancel").addEventListener("click", closeDeleteConfirm);
    document.querySelector("[data-delete-cancel]").addEventListener("click", closeDeleteConfirm);
    el("files-delete-confirm").addEventListener("click", confirmDelete);
    el("detail-delete").addEventListener("click", function () {
      if (state.detailZone) requestDelete(state.detailZone);
    });

    el("files-refresh").addEventListener("click", function () {
      loadZone("a");
      if (state.copyMode) loadZone("b");
    });
    el("files-swap").addEventListener("click", swapZones);

    document.querySelectorAll("[data-detail-close]").forEach(function (node) {
      node.addEventListener("click", closeDetail);
    });

    el("detail-open").addEventListener("click", function () {
      const zone = state.detailZone;
      const selected = zone && state.zones[zone].selected;
      if (selected && selected.entry.is_dir) openEntry(zone, selected.entry);
    });

    el("detail-copy").addEventListener("click", function () {
      const zone = state.detailZone;
      const selected = zone && state.zones[zone].selected;
      if (!selected) return;
      if (!state.copyMode) {
        setCopyMode(true);
        toast("Choose a destination in the target pane, then click Copy here");
        return;
      }
      const other = zone === "a" ? "b" : "a";
      if (!canDropInto(other)) {
        toast("Open a bucket or folder in the other pane first", true);
        return;
      }
      const dst = joinTarget(state.zones[other].target, selected.entry.name);
      if (selected.target === dst) {
        toast("Source and destination are the same", true);
        return;
      }
      requestCopy(selected.target, dst, Boolean(selected.entry.is_dir), other);
    });

    document.addEventListener("keydown", function (event) {
      const deleteModal = el("files-delete-modal");
      if (deleteModal && !deleteModal.hidden) {
        if (event.key === "Escape") {
          event.preventDefault();
          closeDeleteConfirm();
        }
        return;
      }
      const modal = el("files-copy-modal");
      if (modal && !modal.hidden) {
        if (event.key === "Escape") {
          event.preventDefault();
          closeCopyConfirm();
        }
        return;
      }
      const target = event.target;
      const tag = target && target.tagName ? target.tagName : "";
      const typing = tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT" || (target && target.isContentEditable);
      if (typing) return;
      if (event.key === "Escape") {
        if (state.detailZone) {
          closeDetail();
          return;
        }
        if (state.copyMode) {
          setCopyMode(false);
          return;
        }
        clearSelection();
        return;
      }
      const zone = state.activeZone;
      if (!zone) return;
      const st = state.zones[zone];
      const visible = visibleEntries(zone).slice(0, ENTRY_LIMIT);
      if (event.key === "/") {
        const input = el("filter-" + zone);
        if (!input) return;
        event.preventDefault();
        input.focus();
        input.select();
        return;
      }
      if (event.key === "Enter") {
        if (!st.selected) return;
        event.preventDefault();
        if (st.selected.entry.is_dir) openEntry(zone, st.selected.entry);
        else downloadTarget(st.selected.target);
        return;
      }
      if (event.key === "Backspace") {
        if (isRoot(zone)) return;
        event.preventDefault();
        navigate(zone, parentTarget(zone));
        return;
      }
      if (event.key !== "ArrowDown" && event.key !== "ArrowUp") return;
      if (!visible.length) return;
      event.preventDefault();
      let index = -1;
      if (st.selected) {
        index = visible.findIndex(function (entry) {
          return entryTarget(entry) === st.selected.target;
        });
      }
      if (event.key === "ArrowDown") index = Math.min(visible.length - 1, index + 1);
      else index = index <= 0 ? 0 : index - 1;
      selectEntry(zone, visible[index]);
      scrollSelectedIntoView(zone);
    });

    loadSources().catch(function (error) {
      showError(error.message || "Unable to load file sources");
    });
  }

  document.addEventListener("hop:config-changed", function () {
    loadSources().catch(function (error) {
      showError(error.message || "Unable to load file sources");
    });
  });

  init();
})();

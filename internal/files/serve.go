package files

import (
	"fmt"
	"html"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strconv"
	"strings"
)

// NewHTTPHandler serves a directory from any Source. Directory indexes and
// file bodies are streamed through the source, so S3 and SSH sources work too.
func NewHTTPHandler(source Source, root string) http.Handler {
	return &httpHandler{source: source, root: root}
}

type httpHandler struct {
	source Source
	root   string
}

func (h *httpHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	rel, err := cleanURLPath(r.URL.Path)
	if err != nil {
		http.Error(w, "invalid path", http.StatusBadRequest)
		return
	}
	full := h.source.Join(h.root, rel)
	entry, err := h.source.Stat(r.Context(), full)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if entry.IsDir {
		entries, err := h.source.List(r.Context(), full)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		h.renderIndex(w, r, rel, entries)
		return
	}
	reader, err := h.source.Open(r.Context(), full)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer reader.Close()
	if entry.Size > 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(entry.Size, 10))
	}
	if !entry.ModTime.IsZero() {
		w.Header().Set("Last-Modified", entry.ModTime.UTC().Format(http.TimeFormat))
	}
	contentType := mime.TypeByExtension(path.Ext(entry.Name))
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	w.Header().Set("Content-Type", contentType)
	if r.Method == http.MethodHead {
		return
	}
	_, _ = io.Copy(w, reader)
}

func (h *httpHandler) renderIndex(w http.ResponseWriter, r *http.Request, rel string, entries []Entry) {
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].IsDir != entries[j].IsDir {
			return entries[i].IsDir
		}
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})
	title := h.source.Name()
	if h.root != "" {
		title += ":" + h.root
	}
	if rel != "" {
		title += "/" + rel
	}
	var body strings.Builder
	body.WriteString("<!doctype html><html><head><meta charset=\"utf-8\">")
	body.WriteString("<meta name=\"viewport\" content=\"width=device-width,initial-scale=1\">")
	body.WriteString("<title>")
	body.WriteString(html.EscapeString(title))
	body.WriteString("</title><style>")
	body.WriteString(`body{font:14px/1.5 -apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif;margin:2rem;color:#1f2933;background:#f8fafc}h1{font-size:1.35rem;margin:0 0 .25rem}.meta{color:#64748b;margin:0 0 1.25rem}table{border-collapse:collapse;width:100%;max-width:960px;background:#fff;border:1px solid #e2e8f0;border-radius:8px;overflow:hidden}th,td{text-align:left;padding:.55rem .75rem;border-bottom:1px solid #eef2f6}th{font-size:.75rem;text-transform:uppercase;letter-spacing:.04em;color:#64748b;background:#f1f5f9}tr:last-child td{border-bottom:0}td.size,th.size{text-align:right;white-space:nowrap}td.mod,th.mod{white-space:nowrap;color:#64748b}a{color:#0f62fe;text-decoration:none}a:hover{text-decoration:underline}.empty{color:#64748b;padding:1rem 0}`)
	body.WriteString("</style></head><body><h1>")
	body.WriteString(html.EscapeString(title))
	body.WriteString("</h1><p class=\"meta\">")
	body.WriteString(html.EscapeString(h.source.Type()))
	body.WriteString(" · ")
	body.WriteString(strconv.Itoa(len(entries)))
	body.WriteString(" entries</p><table><thead><tr><th>Name</th><th class=\"size\">Size</th><th class=\"mod\">Modified</th></tr></thead><tbody>")
	if rel != "" {
		parent := path.Dir(rel)
		if parent == "." {
			parent = ""
		}
		parentURL := path.Join("/", parent)
		if parentURL != "/" {
			parentURL += "/"
		}
		body.WriteString("<tr><td><a href=\"")
		body.WriteString(html.EscapeString(escapeURLPath(parentURL)))
		body.WriteString("\">../</a></td><td class=\"size\">-</td><td class=\"mod\">-</td></tr>")
	}
	for _, entry := range entries {
		href := path.Join(r.URL.Path, entry.Name)
		if entry.IsDir {
			href += "/"
		}
		display := entry.Name
		if entry.IsDir {
			display += "/"
		}
		size := "-"
		if !entry.IsDir {
			size = FormatSize(entry.Size)
		}
		modified := "-"
		if !entry.ModTime.IsZero() {
			modified = entry.ModTime.Format("2006-01-02 15:04")
		}
		body.WriteString("<tr><td><a href=\"")
		body.WriteString(html.EscapeString(escapeURLPath(href)))
		body.WriteString("\">")
		body.WriteString(html.EscapeString(display))
		body.WriteString("</a></td><td class=\"size\">")
		body.WriteString(size)
		body.WriteString("</td><td class=\"mod\">")
		body.WriteString(modified)
		body.WriteString("</td></tr>")
	}
	if len(entries) == 0 {
		body.WriteString("<tr><td class=\"empty\" colspan=\"3\">empty directory</td></tr>")
	}
	body.WriteString("</tbody></table></body></html>")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if r.Method == http.MethodHead {
		return
	}
	_, _ = io.WriteString(w, body.String())
}

func cleanURLPath(raw string) (string, error) {
	cleaned := path.Clean("/" + raw)
	if cleaned == "/" {
		return "", nil
	}
	rel := strings.TrimPrefix(cleaned, "/")
	if rel == ".." || strings.HasPrefix(rel, "../") {
		return "", fmt.Errorf("invalid path")
	}
	return rel, nil
}

func escapeURLPath(value string) string {
	parts := strings.Split(value, "/")
	for index, part := range parts {
		parts[index] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}

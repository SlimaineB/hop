package attention

import (
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/SlimaineB/hop/internal/dashboard"
	"github.com/SlimaineB/hop/internal/diag"
)

type Severity string

const (
	SeverityCritical Severity = "critical"
	SeverityWarning  Severity = "warning"
)

type Item struct {
	ID       string   `json:"id"`
	Kind     string   `json:"kind"`
	Severity Severity `json:"severity"`
	Title    string   `json:"title"`
	Subtitle string   `json:"subtitle,omitempty"`
	Detail   string   `json:"detail,omitempty"`
	Hint     string   `json:"hint,omitempty"`
	Env      string   `json:"env,omitempty"`
	Source   string   `json:"source,omitempty"`
	Age      string   `json:"age,omitempty"`
	URL      string   `json:"url,omitempty"`
	Action   string   `json:"action,omitempty"`
}

type Summary struct {
	Total    int `json:"total"`
	Critical int `json:"critical"`
	Warning  int `json:"warning"`
	Pods     int `json:"pods"`
	Apps     int `json:"apps"`
	Servers  int `json:"servers"`
}

type View struct {
	GeneratedAt time.Time `json:"generated_at"`
	Summary     Summary   `json:"summary"`
	Items       []Item    `json:"items"`
	Truncated   bool      `json:"truncated,omitempty"`
	Errors      []string  `json:"errors,omitempty"`
}

func Build(overview *dashboard.Overview, reports []*diag.Report) View {
	view := View{GeneratedAt: time.Now(), Items: []Item{}}
	if overview != nil {
		view.Errors = append(view.Errors, overview.Errors...)
		for _, issue := range overview.Issues {
			view.Items = append(view.Items, podItem(issue))
		}
		for _, card := range overview.Servers {
			if item, ok := serverItem(card); ok {
				view.Items = append(view.Items, item)
			}
		}
		if overview.IssueTotal > len(overview.Issues) {
			view.Truncated = true
		}
	}
	for _, report := range reports {
		if report == nil {
			continue
		}
		if item, ok := appItem(*report); ok {
			view.Items = append(view.Items, item)
		}
	}
	sort.SliceStable(view.Items, func(i, j int) bool {
		left, right := view.Items[i], view.Items[j]
		if severityRank(left.Severity) != severityRank(right.Severity) {
			return severityRank(left.Severity) < severityRank(right.Severity)
		}
		if left.Kind != right.Kind {
			return kindRank(left.Kind) < kindRank(right.Kind)
		}
		return strings.ToLower(left.Title) < strings.ToLower(right.Title)
	})
	for _, item := range view.Items {
		view.Summary.Total++
		switch item.Severity {
		case SeverityCritical:
			view.Summary.Critical++
		case SeverityWarning:
			view.Summary.Warning++
		}
		switch item.Kind {
		case "pod":
			view.Summary.Pods++
		case "app":
			view.Summary.Apps++
		case "server":
			view.Summary.Servers++
		}
	}
	return view
}

func podItem(issue dashboard.PodIssue) Item {
	severity := SeverityWarning
	if issue.Phase == "Failed" || !issue.Ready || issue.Severity >= 100 {
		severity = SeverityCritical
	}
	detail := strings.TrimSpace(issue.Reason)
	if detail == "" {
		detail = strings.TrimSpace(issue.Phase)
	}
	if issue.Restarts > 0 {
		detail = joinParts(detail, fmt.Sprintf("%d restarts", issue.Restarts))
	}
	subtitle := joinParts(issue.Namespace, issue.App)
	query := url.Values{}
	query.Set("context", issue.Context)
	query.Set("namespace", issue.Namespace)
	query.Set("name", issue.Name)
	return Item{
		ID:       "pod:" + issue.Context + "/" + issue.Namespace + "/" + issue.Name,
		Kind:     "pod",
		Severity: severity,
		Title:    issue.Name,
		Subtitle: subtitle,
		Detail:   detail,
		Env:      issue.Env,
		Source:   issue.Context,
		Age:      issue.Age,
		URL:      "/pod?" + query.Encode(),
		Action:   "Open pod",
	}
}

func serverItem(card dashboard.ServerCard) (Item, bool) {
	var severity Severity
	switch card.Status {
	case "err":
		severity = SeverityCritical
	case "warn":
		severity = SeverityWarning
	default:
		return Item{}, false
	}
	subtitle := card.Host
	if card.User != "" && card.Host != "" {
		subtitle = card.User + "@" + card.Host
	}
	return Item{
		ID:       "server:" + card.Name,
		Kind:     "server",
		Severity: severity,
		Title:    card.Name,
		Subtitle: subtitle,
		Detail:   serverDetail(card),
		Env:      card.Env,
		Source:   card.Source,
		URL:      "/server?name=" + url.QueryEscape(card.Name),
		Action:   "Inspect server",
	}, true
}

func appItem(report diag.Report) (Item, bool) {
	var severity Severity
	switch report.Verdict {
	case diag.SeverityCritical:
		severity = SeverityCritical
	case diag.SeverityWarning:
		severity = SeverityWarning
	default:
		return Item{}, false
	}
	hint := ""
	for _, finding := range report.Findings {
		if strings.TrimSpace(finding.Remedy) != "" {
			hint = finding.Remedy
			break
		}
	}
	return Item{
		ID:       "app:" + report.Target,
		Kind:     "app",
		Severity: severity,
		Title:    report.Target,
		Subtitle: report.Kind,
		Detail:   report.Summary,
		Hint:     hint,
		Env:      report.Env,
		Source:   "app",
		URL:      "/app?name=" + url.QueryEscape(report.Target),
		Action:   "Open app",
	}, true
}

func serverDetail(card dashboard.ServerCard) string {
	parts := make([]string, 0, 4)
	if strings.TrimSpace(card.Error) != "" {
		parts = append(parts, card.Error)
	}
	if len(card.FailedUnits) > 0 {
		parts = append(parts, fmt.Sprintf("%d failed units", len(card.FailedUnits)))
	}
	if card.DiskPercent != "" {
		parts = append(parts, "disk "+card.DiskPercent)
	}
	if card.MemoryTotal > 0 {
		percent := int(card.MemoryUsed * 100 / card.MemoryTotal)
		if percent >= 85 {
			parts = append(parts, fmt.Sprintf("memory %d%%", percent))
		}
	}
	if card.HealthURL != "" && !card.HealthOK {
		parts = append(parts, "health check failed")
	}
	if card.NetworkChecked && !card.NetworkReachable {
		parts = append(parts, "network unreachable")
	}
	if len(parts) == 0 {
		parts = append(parts, "checks need attention")
	}
	return strings.Join(parts, " · ")
}

func joinParts(values ...string) string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" && !contains(out, value) {
			out = append(out, value)
		}
	}
	return strings.Join(out, " · ")
}

func contains(values []string, value string) bool {
	for _, item := range values {
		if item == value {
			return true
		}
	}
	return false
}

func severityRank(value Severity) int {
	if value == SeverityCritical {
		return 0
	}
	return 1
}

func kindRank(value string) int {
	switch value {
	case "pod":
		return 0
	case "app":
		return 1
	case "server":
		return 2
	default:
		return 3
	}
}

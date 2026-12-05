package config

import (
	"strings"
	"testing"
	"time"
)

func TestRenderUsesRequestedTimeRange(t *testing.T) {
	from := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	to := time.Date(2026, 11, 25, 14, 0, 0, 0, time.UTC)
	links := Links{
		Grafana: Grafana{
			URL:     "https://grafana.example.com",
			LogsURL: "{grafana}/explore?from={from_unix}&to={to_unix}&from_ms={from_ms}&to_ms={to_ms}&start={from_q}&end={to_q}",
		},
		Loki: Loki{
			URL:        "https://loki.example.com",
			Query:      `{namespace="{namespace}", pod="{pod}"}`,
			ExploreURL: "{grafana}/explore?left={loki}&from={from}&to={to}",
		},
		Mimir: Mimir{
			URL:        "https://mimir.example.com",
			ExploreURL: "{mimir}/graph?from={from_unix}&to={to_unix}",
		},
	}

	rendered := links.Render(TemplateData{
		Context:   "prod-eu",
		Cluster:   "prod-eu-1",
		Env:       "prod",
		Namespace: "apps",
		Pod:       "api-123",
		Container: "api",
		Owner:     "api",
		From:      from,
		To:        to,
	})

	if !strings.Contains(rendered.GrafanaLogs, "from=1795608000") {
		t.Fatalf("grafana logs url missing from unix: %s", rendered.GrafanaLogs)
	}
	if !strings.Contains(rendered.GrafanaLogs, "to=1795615200") {
		t.Fatalf("grafana logs url missing to unix: %s", rendered.GrafanaLogs)
	}
	if !strings.Contains(rendered.GrafanaLogs, "from_ms=1795608000000") {
		t.Fatalf("grafana logs url missing from ms: %s", rendered.GrafanaLogs)
	}
	if !strings.Contains(rendered.LokiExplore, "2026-11-25T12:00:00Z") {
		t.Fatalf("loki explore url missing RFC3339 from: %s", rendered.LokiExplore)
	}
	if !strings.Contains(rendered.MimirExplore, "from=1795608000") {
		t.Fatalf("mimir explore url missing from unix: %s", rendered.MimirExplore)
	}
	if rendered.LokiQuery != `{namespace="apps", pod="api-123"}` {
		t.Fatalf("loki query = %s", rendered.LokiQuery)
	}
}

func TestRenderAppUsesAppLinksAndQuery(t *testing.T) {
	links := Links{
		Grafana: Grafana{
			URL:           "https://grafana.example.com",
			LogsURL:       "{grafana}/logs?namespace={namespace}&pod={pod}",
			AppLogsURL:    "{grafana}/logs?namespace={namespace}&app={app}",
			AppMetricsURL: "{grafana}/metrics?namespace={namespace}&app={app}",
		},
		Loki: Loki{
			URL:           "https://loki.example.com",
			Query:         `{namespace="{namespace}", pod="{pod}"}`,
			ExploreURL:    "{grafana}/explore?namespace={namespace}&pod={pod}",
			AppQuery:      `{namespace="{namespace}", app=~"{app}"}`,
			AppExploreURL: "{grafana}/explore?namespace={namespace}&app={app}",
		},
		Mimir: Mimir{
			URL:           "https://mimir.example.com",
			Query:         `sum(rate(container_cpu_usage_seconds_total{namespace="{namespace}", pod="{pod}"}[5m]))`,
			ExploreURL:    "{grafana}/explore?namespace={namespace}&pod={pod}",
			AppQuery:      `sum(rate(container_cpu_usage_seconds_total{namespace="{namespace}", app=~"{app}"}[5m]))`,
			AppExploreURL: "{grafana}/explore?namespace={namespace}&app={app}",
		},
	}

	rendered := links.RenderApp(TemplateData{
		Namespace: "payments",
		Pod:       "checkout-1",
		App:       "checkout",
	})

	if rendered.GrafanaAppLogs != "https://grafana.example.com/logs?namespace=payments&app=checkout" {
		t.Fatalf("grafana app logs = %s", rendered.GrafanaAppLogs)
	}
	if rendered.GrafanaAppMetrics != "https://grafana.example.com/metrics?namespace=payments&app=checkout" {
		t.Fatalf("grafana app metrics = %s", rendered.GrafanaAppMetrics)
	}
	if rendered.LokiAppExplore != "https://grafana.example.com/explore?namespace=payments&app=checkout" {
		t.Fatalf("loki app explore = %s", rendered.LokiAppExplore)
	}
	if rendered.LokiAppQuery != `{namespace="payments", app=~"checkout"}` {
		t.Fatalf("loki app query = %s", rendered.LokiAppQuery)
	}
	if rendered.MimirAppQuery != `sum(rate(container_cpu_usage_seconds_total{namespace="payments", app=~"checkout"}[5m]))` {
		t.Fatalf("mimir app query = %s", rendered.MimirAppQuery)
	}
}

func TestRenderAppFallsBackToDefaultLokiQuery(t *testing.T) {
	links := Links{Loki: Loki{URL: "https://loki.example.com", ExploreURL: "{loki}/explore"}}
	rendered := links.RenderApp(TemplateData{Namespace: "apps", App: "api"})
	if rendered.LokiAppQuery != `{namespace="apps", app=~"api"}` {
		t.Fatalf("loki app query = %s", rendered.LokiAppQuery)
	}
}

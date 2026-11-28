package metrics_test

import (
	"encoding/json"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/adapter/metrics"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/measurement"
)

// The committed dashboard imports anywhere (its Prometheus is a variable)
// and only asks for metrics the backend exposes, so a rename can't leave a
// panel silently empty.
func TestDashboard(t *testing.T) {
	d := loadDashboard(t)
	if d.UID != "plant-overview" {
		t.Errorf("uid = %q, want plant-overview (the console links to it)", d.UID)
	}
	if !hasDatasourceVariable(d) {
		t.Errorf("no datasource variable of type prometheus named %q", datasourceVar)
	}
	if !hasPanels(d) {
		t.Fatal("no panels")
	}

	exposed := exposedNames(t)
	for _, p := range d.Panels {
		if p.Datasource.UID != "${"+datasourceVar+"}" {
			t.Errorf("panel %q uses datasource %q, want the variable", p.Title, p.Datasource.UID)
		}
		if !asksForSomething(p.Targets) {
			t.Errorf("panel %q asks for nothing", p.Title)
		}
		for _, tg := range p.Targets {
			for _, name := range metricNames.FindAllString(tg.Expr, -1) {
				if !slices.Contains(exposed, baseName(name)) {
					t.Errorf("panel %q asks for %s, which the backend doesn't expose", p.Title, name)
				}
			}
		}
	}
}

// target is one of a panel's queries.
type target struct {
	Expr string `json:"expr"`
}

type dashboard struct {
	UID        string `json:"uid"`
	Templating struct {
		List []struct {
			Name  string `json:"name"`
			Type  string `json:"type"`
			Query string `json:"query"`
		} `json:"list"`
	} `json:"templating"`
	Panels []panel `json:"panels"`
}

// panel is one of the dashboard's panels.
type panel struct {
	Title      string `json:"title"`
	Datasource struct {
		UID string `json:"uid"`
	} `json:"datasource"`
	Targets     []target `json:"targets"`
	FieldConfig struct {
		Defaults struct {
			Decimals *int `json:"decimals"`
		} `json:"defaults"`
	} `json:"fieldConfig"`
}

// loadDashboard reads and parses the committed dashboard.
func loadDashboard(t *testing.T) dashboard {
	t.Helper()
	raw, err := os.ReadFile(dashboardFile)
	if err != nil {
		t.Fatalf("read dashboard: %v", err)
	}
	var d dashboard
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatalf("dashboard isn't JSON: %v", err)
	}
	return d
}

// Fan control's switches are shown per rule: every query of the switch
// counter keeps its rule label, so two rules' switches never add up as one.
func TestDashboardShowsFanSwitchesPerRule(t *testing.T) {
	d := loadDashboard(t)
	var checked int
	for _, p := range d.Panels {
		for _, tg := range p.Targets {
			if !strings.Contains(tg.Expr, "plantwatch_fan_auto_switches_total") {
				continue
			}
			checked++
			if !strings.Contains(tg.Expr, "sum by (rule)") {
				t.Errorf("panel %q query %q doesn't keep the rule label", p.Title, tg.Expr)
			}
		}
	}
	if checked == 0 {
		t.Fatal("no panel queries Fan control's switches")
	}
}

// A panel counting things (an increase of a counter) shows whole numbers:
// increase() extrapolates to the range's edges (1 switch reads 1.0014), so
// each such query is rounded and the panel shows no decimals.
func TestDashboardCountsAreWholeNumbers(t *testing.T) {
	d := loadDashboard(t)
	var checked int
	for _, p := range d.Panels {
		if !slices.ContainsFunc(p.Targets, isCount) {
			continue
		}
		checked++
		if !showsWholeNumbers(p) {
			t.Errorf("panel %q counts things but doesn't set 0 decimals", p.Title)
		}
		for _, tg := range p.Targets {
			if isUnroundedCount(tg) {
				t.Errorf("panel %q query %q counts things but isn't rounded", p.Title, tg.Expr)
			}
		}
	}
	if checked == 0 {
		t.Fatal("no panel counts anything")
	}
}

// isCount reports whether tg counts things: an increase of a counter.
func isCount(tg target) bool {
	return strings.Contains(tg.Expr, "increase(")
}

// isUnroundedCount reports whether tg counts things without rounding the
// whole count.
func isUnroundedCount(tg target) bool {
	return isCount(tg) && !isWrappedIn(tg.Expr, "round")
}

// isWrappedIn reports whether expr is one call of fn around everything else:
// "round(sum(increase(x)))" is, "round(x) + increase(y)" isn't.
func isWrappedIn(expr, fn string) bool {
	inner, ok := strings.CutPrefix(expr, fn+"(")
	if !ok {
		return false
	}
	depth := 1
	for i, c := range inner {
		switch c {
		case '(':
			depth++
		case ')':
			depth--
		}
		if depth == 0 {
			return i == len(inner)-1 // fn's own closing parenthesis ends expr
		}
	}
	return false
}

// showsWholeNumbers reports whether p shows its values with no decimals.
func showsWholeNumbers(p panel) bool {
	decimals := p.FieldConfig.Defaults.Decimals
	return decimals != nil && *decimals == 0
}

func hasDatasourceVariable(d dashboard) bool {
	for _, v := range d.Templating.List {
		if v.Name == datasourceVar && v.Type == "datasource" && v.Query == "prometheus" {
			return true
		}
	}
	return false
}

// exposedNames are the metric families a scrape declares (# HELP lines),
// once something has been observed for each (a labelled metric appears only then).
func exposedNames(t *testing.T) []string {
	t.Helper()
	m := metrics.New(nil, labels, []string{"fan-1"}, func() int { return 0 })
	m.ObservePoll(device.Sensor, "", time.Millisecond)
	_ = m.PublishStatus(device.Health{Device: device.Sensor, Status: device.StatusOnline})
	_ = m.Publish([]measurement.Measurement{{Device: device.Sensor, Quantity: measurement.QuantityTemperature, Value: 20}})
	_ = m.PublishRelayStates([]bool{true})
	_ = m.PublishEvent(fanSwitched("fan-1", true))
	m.ObserveRequest(http.MethodGet, "/api/relays", http.StatusOK, time.Millisecond)
	var names []string
	for _, l := range strings.Split(scrape(t, m), "\n") {
		if rest, ok := strings.CutPrefix(l, "# HELP "); ok {
			name, _, _ := strings.Cut(rest, " ")
			names = append(names, name)
		}
	}
	return names
}

// baseName is a histogram series' family name (…_bucket, _sum, _count).
func baseName(series string) string {
	for _, suffix := range []string{"_bucket", "_sum", "_count"} {
		if base, ok := strings.CutSuffix(series, suffix); ok && strings.HasSuffix(base, "_seconds") {
			return base
		}
	}
	return series
}

func hasPanels(d dashboard) bool {
	return len(d.Panels) > 0
}

func asksForSomething(targets []target) bool {
	return len(targets) > 0
}

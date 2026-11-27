package metrics_test

import "regexp"

// dashboardFile is the provisioned Grafana dashboard (Mandatory 3: importable JSON).
const dashboardFile = "../../../infrastructure/grafana/dashboards/plant-overview.json"

// datasourceVar is the dashboard variable every panel takes its Prometheus from.
const datasourceVar = "datasource"

// metricNames finds the platform's metric names in a PromQL expression.
var metricNames = regexp.MustCompile(`plantwatch_[a-z_]+`)

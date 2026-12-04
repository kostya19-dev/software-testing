package grafana

import (
	"compress/gzip"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const startMs = 1795879953000

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeRun(t *testing.T, results, id, scenario string, withRequests bool) {
	t.Helper()
	dir := filepath.Join(results, id)
	writeFile(t, filepath.Join(dir, "manifest.json"),
		`{"id":"`+id+`","scenario":"`+scenario+`","services":{"api":{"cpus":1,"memory_mb":512}}}`)
	writeFile(t, filepath.Join(dir, "load", "meta.json"), `{"start_unix_ms":1795879953000}`)
	writeFile(t, filepath.Join(dir, "load", "vus.csv"), "at_ms,vus\n1795879953000,0\n1795879954000,10\n")
	writeFile(t, filepath.Join(dir, "resources-timeseries.json"),
		`{"cpu_cores":{"api":{"t":[1795879953.5,1795879954.5],"v":[0.1,0.3]}}}`)
	writeFile(t, filepath.Join(dir, "resources.json"), `{"overall":{"api":{"cpu_cores":{"mean":0.2,"max":0.3},"memory_mb":{"mean":10,"max":12}}}}`)
	writeFile(t, filepath.Join(dir, "summary.json"), `{"slo":{"p95_ms":500},"overall":{"requests":3,"failed_requests":0},
		"operations":[{"name":"pay_appointment","latency_ms":{"count":2,"p50":200,"p95":250}}],
		"stability":{"steady":{"rps_mean":3,"p50_ms":2,"p95_ms":240,"p99_ms":250,"failure_rate":0,"within_slo":true}}}`)
	if !withRequests {
		return
	}
	file, err := os.Create(filepath.Join(dir, "load", "requests.csv.gz"))
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(file)
	_, _ = gz.Write([]byte("at_ms,latency_us,operation,status,expected,invalid\n" +
		"1795879953100,2000,login,200,1,0\n" +
		"1795879953200,210000,pay_appointment,201,1,0\n" +
		"1795879954100,190000,pay_appointment,201,1,0\n"))
	_ = gz.Close()
	_ = file.Close()
}

func TestExportTakesLatestRunOfEachScenario(t *testing.T) {
	results := t.TempDir()
	writeRun(t, results, "20261127-100000-fixed-old", "fixed", true)
	writeRun(t, results, "20261128-100000-fixed-new", "fixed", true)
	writeRun(t, results, "20261128-100500-fixed-nopay-new", "fixed-nopay", true)

	out := filepath.Join(results, "grafana")
	result, err := Export(results, out)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(result.Runs, ",") != "20261128-100000-fixed-new,20261128-100500-fixed-nopay-new" {
		t.Fatalf("runs: %v", result.Runs)
	}
	data, err := os.ReadFile(result.Path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{
		`lab8_rps{scenario="fixed",title="С оплатой через mock"} 2 1767225600.000`,
		`lab8_rps{scenario="fixed",title="С оплатой через mock"} 1 1767225601.000`,
		`lab8_op_latency_ms{op_title="создание платежа",operation="pay_appointment",q="p95",scenario="fixed",title="С оплатой через mock"} 210 1767225600.000`,
		`lab8_cpu_cores{component="api",scenario="fixed-nopay",title="Эталон без оплаты"} 0.3 1767225601.500`,
		`lab8_quota_cpus{component="api",scenario="fixed",title="С оплатой через mock"} 1 1767225600.000`,
		`lab8_run_within_slo{scenario="fixed",title="С оплатой через mock"} 1 1767225600.000`,
		`lab8_vus{scenario="fixed",title="С оплатой через mock"} 10 1767225601.000`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("metrics.om has no line %q", want)
		}
	}
	if !strings.HasSuffix(text, "# EOF\n") {
		t.Error("metrics.om must end with # EOF")
	}
}

func TestExportWithoutRequestsReportsIncompleteData(t *testing.T) {
	results := t.TempDir()
	writeRun(t, results, "20261128-100000-fixed-new", "fixed", false)

	result, err := Export(results, filepath.Join(results, "grafana"))
	if !errors.Is(err, ErrNoLoadData) {
		t.Fatalf("got %v, want ErrNoLoadData", err)
	}
	if _, statErr := os.Stat(result.Path); !os.IsNotExist(statErr) {
		t.Fatal("an incomplete export must not overwrite metrics.om")
	}
}

func TestExportWithoutRunsFails(t *testing.T) {
	if _, err := Export(t.TempDir(), t.TempDir()); err == nil {
		t.Fatal("export of an empty results directory must fail")
	}
}

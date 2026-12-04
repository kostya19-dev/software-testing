package grafana

import (
	"compress/gzip"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
)

const (
	MetricsFile = "metrics.om"
	Epoch       = 1767225600.0
	opWindow    = 5
)

var ErrNoLoadData = errors.New("нет load/requests.csv.gz: посекундные графики нагрузки не построить")

var runTitles = map[string]string{
	"fixed":       "С оплатой через mock",
	"fixed-nopay": "Эталон без оплаты",
}

var operationTitles = map[string]string{
	"register":           "регистрация",
	"login":              "вход",
	"browse_schedule":    "расписание",
	"book_appointment":   "запись на приём",
	"my_appointments":    "мои записи",
	"cancel_appointment": "отмена записи",
	"start_visit":        "начало приёма",
	"complete_visit":     "завершение приёма",
	"visit_history":      "история визитов",
	"pay_appointment":    "создание платежа",
	"payment_status":     "статус платежа",
}

var resourceMetrics = []struct{ source, name, help string }{
	{"cpu_cores", "lab8_cpu_cores", "CPU контейнера, ядер"},
	{"memory_mb", "lab8_memory_mb", "Память контейнера, МБ"},
	{"cpu_throttled", "lab8_cpu_throttled_seconds", "Троттлинг CPU, с за секунду"},
}

type Result struct {
	Runs     []string
	Samples  int
	Path     string
	Complete bool
}

type manifest struct {
	ID       string `json:"id"`
	Scenario string `json:"scenario"`
	Services map[string]struct {
		CPUs     float64 `json:"cpus"`
		MemoryMB float64 `json:"memory_mb"`
	} `json:"services"`
}

type stats struct {
	Count float64 `json:"count"`
	Mean  float64 `json:"mean"`
	Max   float64 `json:"max"`
	P50   float64 `json:"p50"`
	P95   float64 `json:"p95"`
	P99   float64 `json:"p99"`
}

type summary struct {
	SLO struct {
		P95Ms       float64 `json:"p95_ms"`
		FailureRate float64 `json:"failure_rate"`
	} `json:"slo"`
	Overall struct {
		Requests       float64 `json:"requests"`
		FailedRequests float64 `json:"failed_requests"`
	} `json:"overall"`
	Operations []struct {
		Name        string  `json:"name"`
		Latency     stats   `json:"latency_ms"`
		FailureRate float64 `json:"failure_rate"`
	} `json:"operations"`
	Stability struct {
		Steady struct {
			RPSMean     float64 `json:"rps_mean"`
			P50Ms       float64 `json:"p50_ms"`
			P95Ms       float64 `json:"p95_ms"`
			P99Ms       float64 `json:"p99_ms"`
			FailureRate float64 `json:"failure_rate"`
			WithinSLO   bool    `json:"within_slo"`
		} `json:"steady"`
	} `json:"stability"`
}

type series struct {
	T []float64  `json:"t"`
	V []*float64 `json:"v"`
}

func Export(resultsDir, outDir string) (Result, error) {
	runs, err := latestRuns(resultsDir)
	if err != nil {
		return Result{}, err
	}
	m := NewMetrics()
	result := Result{Path: filepath.Join(outDir, MetricsFile), Complete: true}
	for _, run := range runs {
		dir := filepath.Join(resultsDir, run.ID)
		labels := Labels{"scenario": run.Scenario, "title": title(run.Scenario)}
		start, err := loadStart(dir)
		if err != nil {
			return result, fmt.Errorf("%s: %w", run.ID, err)
		}
		if err := exportResources(m, dir, labels, start); err != nil {
			return result, fmt.Errorf("%s: %w", run.ID, err)
		}
		switch err := exportLoad(m, filepath.Join(dir, "load"), labels, start); {
		case errors.Is(err, os.ErrNotExist):
			result.Complete = false
		case err != nil:
			return result, fmt.Errorf("%s: %w", run.ID, err)
		}
		if err := exportSummary(m, dir, labels); err != nil {
			return result, fmt.Errorf("%s: %w", run.ID, err)
		}
		for component, service := range run.Services {
			l := labels.With("component", component)
			m.Add("lab8_quota_cpus", "Квота CPU контейнера (cpus), ядер", l, Epoch, service.CPUs)
			m.Add("lab8_quota_memory_mb", "Лимит памяти контейнера, МБ", l, Epoch, service.MemoryMB)
		}
		result.Runs = append(result.Runs, run.ID)
	}
	result.Samples = m.Samples()
	if !result.Complete {
		return result, ErrNoLoadData
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return result, err
	}
	return result, m.Write(result.Path)
}

func title(scenario string) string {
	if t, ok := runTitles[scenario]; ok {
		return t
	}
	return scenario
}

func latestRuns(resultsDir string) ([]manifest, error) {
	entries, err := os.ReadDir(resultsDir)
	if err != nil {
		return nil, err
	}
	latest := map[string]manifest{}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(resultsDir, entry.Name(), "manifest.json"))
		if err != nil {
			continue
		}
		var run manifest
		if json.Unmarshal(data, &run) != nil || run.ID == "" {
			continue
		}
		if previous, ok := latest[run.Scenario]; !ok || run.ID > previous.ID {
			latest[run.Scenario] = run
		}
	}
	if len(latest) == 0 {
		return nil, fmt.Errorf("в %s нет прогонов: сначала make load", resultsDir)
	}
	runs := make([]manifest, 0, len(latest))
	for _, run := range latest {
		runs = append(runs, run)
	}
	slices.SortFunc(runs, func(a, b manifest) int {
		switch {
		case a.Scenario < b.Scenario:
			return -1
		case a.Scenario > b.Scenario:
			return 1
		}
		return 0
	})
	return runs, nil
}

func loadStart(dir string) (float64, error) {
	var meta struct {
		StartUnixMs float64 `json:"start_unix_ms"`
	}
	data, err := os.ReadFile(filepath.Join(dir, "load", "meta.json"))
	if err != nil {
		return 0, err
	}
	if err := json.Unmarshal(data, &meta); err != nil || meta.StartUnixMs <= 0 {
		return 0, fmt.Errorf("load/meta.json без start_unix_ms")
	}
	return meta.StartUnixMs / 1000, nil
}

func exportResources(m *Metrics, dir string, labels Labels, start float64) error {
	data, err := os.ReadFile(filepath.Join(dir, "resources-timeseries.json"))
	if err != nil {
		return err
	}
	var timeseries map[string]map[string]series
	if err := json.Unmarshal(data, &timeseries); err != nil {
		return err
	}
	for _, metric := range resourceMetrics {
		for component, s := range timeseries[metric.source] {
			l := labels.With("component", component)
			for i, t := range s.T {
				if i >= len(s.V) || s.V[i] == nil || t < start {
					continue
				}
				m.Add(metric.name, metric.help, l, Epoch+t-start, *s.V[i])
			}
		}
	}

	var usage struct {
		Overall map[string]map[string]stats `json:"overall"`
	}
	data, err = os.ReadFile(filepath.Join(dir, "resources.json"))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, &usage); err != nil {
		return err
	}
	for component, byMetric := range usage.Overall {
		l := labels.With("component", component)
		m.Add("lab8_run_cpu_cores", "CPU за прогон, среднее, ядер", l, Epoch, byMetric["cpu_cores"].Mean)
		m.Add("lab8_run_cpu_max_cores", "CPU за прогон, максимум, ядер", l, Epoch, byMetric["cpu_cores"].Max)
		m.Add("lab8_run_memory_mb", "Память за прогон, среднее, МБ", l, Epoch, byMetric["memory_mb"].Mean)
		m.Add("lab8_run_memory_max_mb", "Память за прогон, максимум, МБ", l, Epoch, byMetric["memory_mb"].Max)
	}
	return nil
}

func exportSummary(m *Metrics, dir string, labels Labels) error {
	data, err := os.ReadFile(filepath.Join(dir, "summary.json"))
	if err != nil {
		return err
	}
	var s summary
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	steady := s.Stability.Steady
	m.Add("lab8_run_requests", "Запросов за прогон", labels, Epoch, s.Overall.Requests)
	m.Add("lab8_run_failed_requests", "Отказов за прогон", labels, Epoch, s.Overall.FailedRequests)
	m.Add("lab8_run_rps", "RPS в фазе постоянной нагрузки", labels, Epoch, steady.RPSMean)
	m.Add("lab8_run_failure_ratio", "Доля отказов в фазе постоянной нагрузки", labels, Epoch, steady.FailureRate)
	m.Add("lab8_run_within_slo", "SLO выполнено (1) или нет (0)", labels, Epoch, boolValue(steady.WithinSLO))
	for q, v := range map[string]float64{"p50": steady.P50Ms, "p95": steady.P95Ms, "p99": steady.P99Ms} {
		m.Add("lab8_run_latency_ms", "Задержка в фазе постоянной нагрузки, мс", labels.With("q", q), Epoch, v)
	}
	m.Add("lab8_slo_p95_ms", "SLO: p95 не больше, мс", labels, Epoch, s.SLO.P95Ms)
	for _, op := range s.Operations {
		l := labels.With("operation", op.Name, "op_title", operationTitle(op.Name))
		m.Add("lab8_run_op_requests", "Запросов операции за прогон", l, Epoch, op.Latency.Count)
		m.Add("lab8_run_op_latency_ms", "Задержка операции за прогон, мс", l.With("q", "p50"), Epoch, op.Latency.P50)
		m.Add("lab8_run_op_latency_ms", "Задержка операции за прогон, мс", l.With("q", "p95"), Epoch, op.Latency.P95)
	}
	return nil
}

func operationTitle(name string) string {
	if t, ok := operationTitles[name]; ok {
		return t
	}
	return name
}

func boolValue(v bool) float64 {
	if v {
		return 1
	}
	return 0
}

type bucket struct {
	requests  int
	failed    int
	latencies []float64
}

func (b *bucket) add(latency float64, ok bool) {
	b.requests++
	if !ok {
		b.failed++
	}
	b.latencies = append(b.latencies, latency)
}

func exportLoad(m *Metrics, dir string, labels Labels, start float64) error {
	seconds := map[int]*bucket{}
	windows := map[string]map[int]*bucket{}
	err := eachRow(filepath.Join(dir, "requests.csv.gz"), true, func(r []string) {
		at := parse(r[0])/1000 - start
		if at < 0 || len(r) < 5 {
			return
		}
		latency, ok := parse(r[1])/1000, r[4] == "1"
		second := int(at)
		if seconds[second] == nil {
			seconds[second] = &bucket{}
		}
		seconds[second].add(latency, ok)
		if windows[r[2]] == nil {
			windows[r[2]] = map[int]*bucket{}
		}
		window := second / opWindow * opWindow
		if windows[r[2]][window] == nil {
			windows[r[2]][window] = &bucket{}
		}
		windows[r[2]][window].add(latency, ok)
	})
	if err != nil {
		return err
	}
	for at, b := range seconds {
		ts := Epoch + float64(at)
		slices.Sort(b.latencies)
		m.Add("lab8_rps", "Запросов в секунду", labels, ts, float64(b.requests))
		m.Add("lab8_failed_rps", "Отказов в секунду", labels, ts, float64(b.failed))
		m.Add("lab8_latency_ms", "Задержка за секунду, мс", labels.With("q", "p50"), ts, percentile(b.latencies, 0.50))
		m.Add("lab8_latency_ms", "Задержка за секунду, мс", labels.With("q", "p95"), ts, percentile(b.latencies, 0.95))
	}
	for operation, byWindow := range windows {
		l := labels.With("operation", operation, "op_title", operationTitle(operation))
		for at, b := range byWindow {
			slices.Sort(b.latencies)
			ts := Epoch + float64(at)
			m.Add("lab8_op_latency_ms", "Задержка операции в окне 5 с, мс", l.With("q", "p95"), ts, percentile(b.latencies, 0.95))
			m.Add("lab8_op_rps", "Запросов операции в секунду, окно 5 с", l, ts, float64(b.requests)/opWindow)
		}
	}
	return eachRow(filepath.Join(dir, "vus.csv"), false, func(r []string) {
		if at := parse(r[0])/1000 - start; at >= 0 && len(r) > 1 {
			m.Add("lab8_vus", "Виртуальных пользователей", labels, Epoch+at, parse(r[1]))
		}
	})
}

func percentile(sorted []float64, q float64) float64 {
	if len(sorted) == 0 {
		return math.NaN()
	}
	return sorted[min(len(sorted)-1, int(float64(len(sorted))*q))]
}

func eachRow(path string, gzipped bool, handle func([]string)) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	var source io.Reader = file
	if gzipped {
		decompressed, err := gzip.NewReader(file)
		if err != nil {
			return err
		}
		defer decompressed.Close()
		source = decompressed
	}
	reader := csv.NewReader(source)
	reader.ReuseRecord = true
	if _, err := reader.Read(); err != nil {
		return err
	}
	for {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		handle(record)
	}
}

func parse(value string) float64 {
	number, _ := strconv.ParseFloat(value, 64)
	return number
}

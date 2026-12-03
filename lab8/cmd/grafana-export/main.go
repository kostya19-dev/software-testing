package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"lab8/internal/grafana"
)

func main() {
	results := flag.String("results", "results", "каталог с прогонами нагрузки")
	out := flag.String("out", filepath.Join("results", "grafana"), "куда записать metrics.om")
	flag.Parse()

	result, err := grafana.Export(*results, *out)
	switch {
	case errors.Is(err, grafana.ErrNoLoadData):
		if _, statErr := os.Stat(result.Path); statErr == nil {
			fmt.Printf("%v; использую готовый %s\n", err, result.Path)
			return
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	case err != nil:
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("Прогоны для Grafana: %s\n%d точек в %s\n", strings.Join(result.Runs, ", "), result.Samples, result.Path)
}

package jobcontract

import (
	"encoding/json"
	"slices"

	"github.com/894x/llm-test-studio/internal/jsonpointer"
	"github.com/894x/llm-test-studio/internal/testspec"
)

func requiresMetrics(assertions []testspec.Assertion, metrics ...string) bool {
	for _, assertion := range assertions {
		if referencesMetric(assertion.Source, assertion.Pointer, metrics) {
			return true
		}
		if ref := assertion.ExpectedFrom; ref != nil && referencesMetric(ref.Source, ref.Pointer, metrics) {
			return true
		}
		if assertion.Operator == "sum_equals" {
			var config struct {
				Total string   `json:"total"`
				Parts []string `json:"parts"`
			}
			if json.Unmarshal(assertion.Value, &config) == nil {
				for _, pointer := range append(config.Parts, config.Total) {
					if referencesMetric(assertion.Source, assertion.Pointer+pointer, metrics) {
						return true
					}
				}
			}
		}
		for _, children := range [][]testspec.Assertion{assertion.All, assertion.Any, assertion.Each} {
			if requiresMetrics(children, metrics...) {
				return true
			}
		}
	}
	return false
}

func referencesMetric(source, pointer string, metrics []string) bool {
	parts, valid := jsonpointer.Parse(pointer)
	if !valid || len(parts) == 0 {
		return false
	}
	if !slices.Contains(metrics, parts[len(parts)-1]) {
		return false
	}
	if source == "metrics" {
		return len(parts) == 1
	}
	exchangeSource := source == "requests" || source == "item"
	nestedMetric := len(parts) >= 2 && parts[len(parts)-2] == "metrics"
	return exchangeSource && nestedMetric
}

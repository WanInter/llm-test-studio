package reporting

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/894x/llm-test-studio/internal/domain"
	"github.com/894x/llm-test-studio/internal/testspec"
)

func TestReportDimensionLabels(t *testing.T) {
	for _, test := range []struct{ dimension, english, chinese string }{
		{dimension: "channel.media", english: "Channel media", chinese: "渠道媒体"},
		{dimension: "channel.ocr", english: "Channel OCR", chinese: "渠道 OCR"},
		{dimension: "channel.cache", english: "Channel cache", chinese: "渠道缓存"},
		{dimension: "channel.compatibility", english: "Channel compatibility", chinese: "渠道兼容性"},
		{dimension: "kimi.contract", english: "Kimi platform contract", chinese: "Kimi 开放平台契约"},
		{dimension: "observation", english: "Observation only", chinese: "仅观察"},
		{dimension: "multimodal", english: "multimodal", chinese: "multimodal"},
	} {
		for locale, want := range map[string]string{"en-US": test.english, "zh-CN": test.chinese} {
			if got := reportDimensionLabel(test.dimension, locale); got != want {
				t.Errorf("%s %s label = %q, want %q", locale, test.dimension, got, want)
			}
		}
	}
}

func TestRequiredDimensionsUseFrozenCaseCountForExports(t *testing.T) {
	for _, test := range []struct {
		name       string
		statuses   []testspec.VerdictStatus
		passed     uint64
		failed     uint64
		unverified uint64
		ratio      string
		rate       string
	}{
		{
			name: "evidence missing", passed: 3, failed: 2, unverified: 1, ratio: "3/6", rate: "60.00%",
			statuses: []testspec.VerdictStatus{"passed", "passed", "passed", "failed", "failed", "indeterminate"},
		},
		{
			name: "case not run", passed: 3, failed: 2, unverified: 1, ratio: "3/6", rate: "60.00%",
			statuses: []testspec.VerdictStatus{"passed", "passed", "passed", "failed", "failed"},
		},
		{
			name: "all blocked", unverified: 6, ratio: "0/6", rate: "N/A",
			statuses: []testspec.VerdictStatus{
				"indeterminate", "indeterminate", "indeterminate", "indeterminate", "indeterminate", "indeterminate",
			},
		},
		{
			name: "all measured passed but one not run", passed: 5, unverified: 1, ratio: "5/6", rate: "100.00%",
			statuses: []testspec.VerdictStatus{"passed", "passed", "passed", "passed", "passed"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			snapshot := domain.RunEntrySnapshot{EntryID: "entry", Cases: []domain.CaseRevisionRef{}, CaseDefinitions: []domain.TestCase{}}
			results := []domain.Result{}
			for i, dimension := range []string{
				"channel.media", "channel.media", "channel.media", "channel.media", "channel.media", "channel.media",
				"channel.ocr", "observation",
			} {
				id := fmt.Sprintf("case-%d", i)
				snapshot.Cases = append(snapshot.Cases, domain.CaseRevisionRef{CaseID: id, Revision: 1})
				snapshot.CaseDefinitions = append(snapshot.CaseDefinitions, domain.TestCase{Dimension: dimension})
				var status testspec.VerdictStatus
				switch {
				case i < len(test.statuses):
					status = test.statuses[i]
				case dimension == "channel.ocr":
					status = testspec.VerdictPassed
				case dimension == "observation":
					status = testspec.VerdictNotApplicable
				default:
					continue
				}
				results = append(results, domain.Result{
					EntryID: snapshot.EntryID, CaseID: id, RequestID: "request-" + id,
					Verification: testspec.Verdict{Status: status},
				})
			}
			report := domain.Report{
				PlanSnapshot: domain.RunSnapshot{Entries: []domain.RunEntrySnapshot{snapshot}},
				EntryReports: []domain.EntryReport{{EntryID: snapshot.EntryID, TargetKind: domain.PlanTargetSuite}},
			}
			entries, _, err := hierarchicalDetail(report, results)
			if err != nil {
				t.Fatal(err)
			}
			statistics := summarizeDimensions(entries)
			media := statistics[0]
			if media.Dimension != "channel.media" || media.CaseCount != 6 ||
				media.PassedCaseCount != test.passed || media.FailedCaseCount != test.failed ||
				media.IndeterminateCaseCount+media.NotRunCaseCount != test.unverified {
				t.Fatalf("media counts = %+v", media)
			}
			if statistics[1].PassedCaseCount != 1 || statistics[2].ObservedCaseCount != 1 {
				t.Fatalf("OCR/observation not counted separately: %+v", statistics[1:])
			}
			detail := Detail{Report: report, Entries: entries, DimensionStatistics: statistics}
			for _, locale := range []string{"en-US", "zh-CN"} {
				html, err := renderHTML(detail, "dimension-test", locale)
				if err != nil {
					t.Fatal(err)
				}
				label, rate := "Channel media", test.rate
				if locale == "zh-CN" {
					label = "渠道媒体"
				}
				if rate == "N/A" {
					rate = "—"
				}
				want := fmt.Sprintf("<td>%s</td><td>%s</td><td>%d</td><td>%s</td>", label, test.ratio, test.unverified, rate)
				if !strings.Contains(string(html), want) {
					t.Fatalf("%s HTML missing %s", locale, want)
				}
			}
			imageLines := strings.Join(formalReportImageLines(detail), "\n")
			want := fmt.Sprintf("DIMENSION Channel media  VERIFIED PASS RATE %s  CASES 6\nPASSED / REQUIRED %s  UNVERIFIED %d",
				test.rate, test.ratio, test.unverified)
			if !strings.Contains(imageLines, want) {
				t.Fatalf("PNG/PDF layout missing %s", want)
			}
		})
	}
}

func TestDimensionStatisticsCountCasesInsteadOfRequests(t *testing.T) {
	request := func(status testspec.VerdictStatus, phase string) domain.Result {
		return domain.Result{
			Verification: testspec.Verdict{Status: status},
			Dimensions:   map[string]string{"phase": phase},
		}
	}
	caseDetail := func(dimension string, requests ...domain.Result) CaseDetail {
		return CaseDetail{
			CaseID: "same-case", Dimension: dimension,
			Verification: domain.SummarizeVerification(requests), RequestResults: requests,
		}
	}
	passed := request(testspec.VerdictPassed, "")
	failed := request(testspec.VerdictFailed, "")
	entries := []EntryDetail{
		{TargetKind: domain.PlanTargetSuite, Cases: []CaseDetail{
			caseDetail("tools", passed, passed, passed),
			caseDetail("tools", passed, failed),
			caseDetail("tools", request(testspec.VerdictPassed, "warmup")),
			caseDetail("protocol", request(testspec.VerdictNotApplicable, "")),
			caseDetail("multimodal", passed, request(testspec.VerdictIndeterminate, "")),
			caseDetail("custom", request(testspec.VerdictFailed, "checkpoint")),
		}},
		{TargetKind: domain.PlanTargetCase, Cases: []CaseDetail{caseDetail("tools", passed)}},
		{TargetKind: domain.PlanTargetPerformance, Cases: []CaseDetail{caseDetail("performance", passed)}},
	}
	before, err := json.Marshal(entries)
	if err != nil {
		t.Fatal(err)
	}
	rate := 200.0 / 3
	want := []DimensionStatistic{
		{Dimension: "custom", CaseCount: 1, NotRunCaseCount: 1},
		{Dimension: "multimodal", CaseCount: 1, IndeterminateCaseCount: 1},
		{Dimension: "protocol", CaseCount: 1, ObservedCaseCount: 1},
		{Dimension: "tools", CaseCount: 4, PassedCaseCount: 2, FailedCaseCount: 1,
			NotRunCaseCount: 1, PassRatePercent: &rate},
	}
	if got := summarizeDimensions(entries); !reflect.DeepEqual(got, want) {
		t.Fatalf("dimension statistics = %#v, want %#v", got, want)
	}
	after, err := json.Marshal(entries)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("statistics mutated report detail")
	}
	if got := summarizeDimensions([]EntryDetail{}); got == nil || len(got) != 0 {
		t.Fatalf("empty statistics = %#v", got)
	}
}

func TestHistoricalReportDimensionsUseFrozenSnapshotAndPreserveSealedDocument(t *testing.T) {
	data, err := os.ReadFile("testdata/legacy-sla-precision-c561055d.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Report  domain.Report
		Results []domain.Result
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	before, err := json.Marshal(fixture)
	if err != nil {
		t.Fatal(err)
	}
	service := New(&fakeDocumentCatalog{report: fixture.Report, results: fixture.Results})
	detail, err := service.Detail(t.Context(), fixture.Report.ID)
	if err != nil {
		t.Fatal(err)
	}
	wantDimension := fixture.Report.PlanSnapshot.Entries[0].CaseDefinitions[0].Dimension
	if len(detail.DimensionStatistics) != 1 || detail.DimensionStatistics[0].Dimension != wantDimension ||
		detail.Entries[0].Cases[0].Dimension != wantDimension {
		t.Fatalf("historical dimension statistics = %#v", detail.DimensionStatistics)
	}
	if !reflect.DeepEqual(detail.Report, fixture.Report) || detail.Report.Conclusion.Passed {
		t.Fatal("reading dimensions changed the historical failure")
	}
	for _, locale := range []string{"en-US", "zh-CN"} {
		html, err := renderHTML(detail, "dimension-test", locale)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(html), exportHTMLLabels(locale).DimensionStatistics) ||
			!strings.Contains(string(html), wantDimension) {
			t.Fatalf("%s HTML omits dimension statistics", locale)
		}
	}
	exported, err := renderJSON(detail, "dimension-test")
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Report              json.RawMessage      `json:"report"`
		DimensionStatistics []DimensionStatistic `json:"dimension_statistics"`
	}
	if err := json.Unmarshal(exported, &document); err != nil {
		t.Fatal(err)
	}
	sealedReport, err := json.Marshal(fixture.Report)
	if err != nil {
		t.Fatal(err)
	}
	var exportedReport bytes.Buffer
	if err := json.Compact(&exportedReport, document.Report); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(document.DimensionStatistics, detail.DimensionStatistics) ||
		!bytes.Equal(exportedReport.Bytes(), sealedReport) {
		t.Fatal("JSON export changed the sealed report or omitted statistics")
	}
	if lines := strings.Join(formalReportImageLines(detail), "\n"); !strings.Contains(lines, "COMPATIBILITY BY DIMENSION") || !strings.Contains(lines, "DIMENSION "+wantDimension) {
		t.Fatal("PNG/PDF layout omits dimension statistics")
	}
	after, err := json.Marshal(fixture)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("historical source was modified")
	}
}

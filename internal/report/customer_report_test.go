package report

import (
	"bytes"
	"coast-monitoring/internal/service"
	"encoding/xml"
	"image/png"
	"math"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
)

func TestCustomerPooledCoverageMorphologyAndLongSpined(t *testing.T) {
	d := templateFixture()
	line := &d.Transects[0]
	line.Points = nil
	for seg, total := range []int{40, 20} {
		for i := 0; i < total; i++ {
			code := "RC"
			if i < 10 {
				code = []string{"HC-a", "HC-b"}[seg]
			}
			line.Points = append(line.Points, service.ReefDataPoint{Segment: seg + 1, Position: float64(seg*25) + float64(i)/2, Layer: "surface", Code: code})
		}
	}
	data := buildEventData(d)
	_, cover, _, _ := data.summary("line_HC")
	if math.Abs(cover.(float64)-100.0/3) > 1e-10 {
		t.Fatal(cover)
	}
	_, form, _, _ := data.summary("line_HC-a")
	if form != float64(50) {
		t.Fatal("morphology denominator must be ABC", form)
	}
	raw, err := lineTemplate(data)
	if err != nil {
		t.Fatal(err)
	}
	parts := readWorkbook(t, raw)
	graph := cells(t, parts["xl/worksheets/sheet2.xml"])
	if !strings.Contains(graph["B5"].Formula, "/SUM(DATA!B83") {
		t.Fatal("Excel would recalculate a different mean", graph["B5"])
	}
	export := cells(t, parts["xl/worksheets/sheet4.xml"])
	_ = export // sheet names are validated separately below.
	raw, err = lineFieldReport(data)
	if err != nil {
		t.Fatal(err)
	}
	hq := cells(t, readWorkbook(t, raw)["xl/worksheets/sheet1.xml"])
	if !strings.Contains(hq["M52"].Formula, "/I62") {
		t.Fatal("HQ is not pooled", hq["M52"])
	}
	line.Points[0].Code = "HC"
	data = buildEventData(d)
	_, form, _, _ = data.summary("line_HC-a")
	if form != nil {
		t.Fatal("mixed plain/form HC must exclude morphology")
	}
	invert := &d.Transects[2]
	invert.Belt = nil
	for seg := 1; seg <= 4; seg++ {
		for i, name := range []string{"Diadema", "Echinothrix"} {
			counts := [][]int{{0, 4, 3, 0}, {0, 5, 4, 2}}
			invert.Belt = append(invert.Belt, service.ReefDataBelt{Segment: seg, NameEN: name, Count: counts[i][seg-1]})
		}
	}
	data = buildEventData(d)
	total, mean, _, _ := data.summary("long_spined")
	if total != float64(18) || mean != 4.5 {
		t.Fatal(total, mean)
	}
	invert.Belt[0].RecordStatus = "not_recorded"
	data = buildEventData(d)
	if data.values["long_spined"][0] != nil {
		t.Fatal("missing urchin member became zero")
	}
}

func TestCustomerSummaryKeepsSameDepthEventsAndLaterHistory(t *testing.T) {
	a, b, c, later := templateFixture(), templateFixture(), templateFixture(), templateFixture()
	b.Event.ID = 43
	b.Event.EventID = "second-cylinder"
	b.Event.EventTime = "14:30"
	b.Event.ActivityType = "ecodiver"
	c.Event.ID = 44
	c.Event.EventID = "other-site"
	c.Event.SiteID = 2
	c.Event.SiteName = "第二站"
	c.Event.EventTime = "16:00"
	later.Event.ID = 45
	later.Event.EventID = "later-published"
	later.Event.SurveyDate = "2026-04-11"
	b.Transects[0].Points[0].Code = "RC"
	selected := []service.ReefDataDetail{a, b, c}
	history := []service.ReefDataDetail{a, b, c, later}
	raw, err := TemplateWorkbookWithHistory(selected, history, "summary")
	if err != nil {
		t.Fatal(err)
	}
	parts := readWorkbook(t, raw)
	first := cells(t, parts["xl/worksheets/sheet1.xml"])
	if first["B2"].Number == "" || first["C2"].Number == "" || first["B2"].Number == first["C2"].Number {
		t.Fatal("same-depth cylinders overwritten", first["B2"], first["C2"])
	}
	if !strings.Contains(first["B12"].Formula, "B2:B3") || !strings.Contains(first["C12"].Formula, "C2:C3") {
		t.Fatal("live coral formula missing")
	}
	if !strings.Contains(parts["xl/workbook.xml"], " (2)") {
		t.Fatal("third selection page missing")
	}
	if !strings.Contains(parts["xl/worksheets/sheet1.xml"], "other-site") {
		t.Fatal("complete selected manifest missing")
	}
	historic := cells(t, parts["xl/worksheets/sheet2.xml"])
	if historic["E2"].Number == "" || !strings.Contains(historic["E12"].Formula, "E2:E3") {
		t.Fatal("newer published history missing or formula stale", historic["E12"])
	}
	// Every relationship in relocated pages must resolve to a real part.
	for name, body := range parts {
		if !strings.HasSuffix(name, ".rels") {
			continue
		}
		var rels struct {
			Items []struct {
				Target string `xml:"Target,attr"`
				Mode   string `xml:"TargetMode,attr"`
			} `xml:"Relationship"`
		}
		if err = xml.Unmarshal([]byte(body), &rels); err != nil {
			t.Fatal(err)
		}
		owner := path.Join(path.Dir(path.Dir(name)), strings.TrimSuffix(path.Base(name), ".rels"))
		if name == "_rels/.rels" {
			owner = ""
		}
		for _, r := range rels.Items {
			if r.Mode == "External" {
				continue
			}
			target := strings.TrimPrefix(r.Target, "/")
			if !strings.HasPrefix(r.Target, "/") {
				target = path.Clean(path.Join(path.Dir(owner), r.Target))
			}
			if _, ok := parts[target]; !ok {
				t.Fatalf("dangling %s -> %s", name, target)
			}
		}
	}
	if dir := os.Getenv("REEF_REPORT_PREVIEW_DIR"); dir != "" {
		if err = os.WriteFile(filepath.Join(dir, "comparison-history.xlsx"), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCustomerPNGUsesCurrentStatistics(t *testing.T) {
	d := buildEventData(templateFixture())
	charts := map[string][]byte{}
	err := reportPNGs([]*eventData{d}, []*eventData{d}, func(name string, body []byte) error { charts[name] = body; return nil })
	if err != nil {
		t.Fatal(err)
	}
	if len(charts) < 6 {
		t.Fatalf("missing actual-method charts: %d", len(charts))
	}
	for name, body := range charts {
		cfg, err := png.DecodeConfig(bytes.NewReader(body))
		if err != nil || cfg.Width < 1200 || cfg.Height < 900 {
			t.Fatalf("invalid PNG %s: %+v %v", name, cfg, err)
		}
	}
	mean, se := chartStat(d, "line_HC")
	if mean == nil || se == nil || *mean != 21.875 {
		t.Fatal("PNG source disagrees with workbook")
	}
	if dir := os.Getenv("REEF_REPORT_PREVIEW_DIR"); dir != "" {
		for name, body := range charts {
			if err = os.WriteFile(filepath.Join(dir, path.Base(name)), body, 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
}

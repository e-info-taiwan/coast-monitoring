package report

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"coast-monitoring/internal/service"
)

func TestTaiBIFExchangeRows(t *testing.T) {
	d := templateFixture()
	rawCode := "0"
	bleached := true
	d.Transects[0].Points = []service.ReefDataPoint{
		{Segment: 3, Position: 61, Layer: "surface", Code: "OT", RawInputCode: &rawCode},
		{Segment: 3, Position: 61, Layer: "down", Code: "SC"},
		{Segment: 3, Position: 61.5, Layer: "surface", Code: "SI(HC-a)", IsBleached: &bleached},
	}
	fish := &d.Transects[1]
	fish.Belt = []service.ReefDataBelt{
		{ID: 71, Segment: 3, NameEN: "Butterflyfish", Size: ">=5cm", Count: 4},
		{ID: 72, Segment: 3, NameEN: "Butterflyfish", Size: "<5cm", Count: 0},
		{ID: 73, Segment: 4, NameZH: "蝶魚", NameEN: "Butterflyfish", Size: "<5cm", RecordStatus: "not_recorded"},
	}
	fish.Participants = []service.ReefDataParticipant{{Role: "member", NameZH: "測試員"}}
	d.Transects[2].Belt = nil
	raw, err := FormatArchive([]service.ReefDataDetail{d}, "taibif")
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	csvs := map[string][][]string{}
	if len(z.File) != 5 {
		t.Fatal(len(z.File))
	}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(f.Name, ".xlsx") {
			sheet := cells(t, readWorkbook(t, body)["xl/worksheets/sheet1.xml"])
			if sheet["G2"].Number != "0" || sheet["H2"].Text != "OT" || sheet["C2"].Number == "" || sheet["H3"].Text != "SI" || sheet["I3"].Text != "a" || sheet["J3"].Text != "HC" || sheet["K3"].Text != "Bleached" || sheet["D4"].Text != "" {
				t.Fatal("unexpected substrate rows")
			}
			continue
		}
		rows, err := csv.NewReader(bytes.NewReader(body)).ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		csvs[f.Name[strings.LastIndex(f.Name, "_")+1:]] = rows
	}
	core, occ, mof, emof := csvs["Event-Core.csv"], csvs["Occurance.csv"], csvs["MoF.csv"], csvs["eMoF.csv"]
	if len(core) != 5 || len(occ) != 4 || len(mof) != 5 || len(emof) != 2 {
		t.Fatal("record counts", len(core), len(occ), len(mof), len(emof))
	}
	if core[3][10] != "RC_20251212_LD15_0930_5" || core[3][0] != occ[1][1] || occ[1][2] != "Chaetodontidae" || occ[1][12] != "測試員" || occ[1][13] != "4" || occ[2][13] != "0" || occ[3][13] != "" {
		t.Fatal(occ)
	}
	if emof[1][0] != occ[1][1] || emof[1][1] != occ[1][0] || emof[1][4] != "at least 5" || emof[1][5] != "cm" || mof[1][0] != core[1][0] || mof[1][3] != "0" {
		t.Fatal(emof, mof)
	}
	if v, u := taiSize("約1m"); v != "約1" || u != "m" {
		t.Fatal(v, u)
	}
	if _, err = FormatArchive([]service.ReefDataDetail{d}, "unknown"); !errors.Is(err, service.ErrValidation) {
		t.Fatal(err)
	}
}

func TestTaiBIFRawCodesAndExactHeaders(t *testing.T) {
	d := templateFixture()
	d.Transects[0].Points = nil
	cases := []struct{ code, raw, number, text string }{
		{"OT", "10", "10", ""}, {"OT", "0", "0", ""}, {"OT", "OT", "", "OT"},
		{"OT", "", "", "OT"}, {"HC", "HC", "", "HC"}, {"SC", "2", "2", ""},
		{"NA", "NA", "", "NA"}, {"HC-a", "a", "", "a"}, {"SI(HC)", "SI(HC)", "", "SI(HC)"},
	}
	for i, c := range cases {
		raw := c.raw
		d.Transects[0].Points = append(d.Transects[0].Points, service.ReefDataPoint{Segment: 1, Position: float64(i) / 2, Layer: "surface", Code: c.code, RawInputCode: &raw})
	}
	raw, err := taiLine(buildEventData(d))
	if err != nil {
		t.Fatal(err)
	}
	sheet := cells(t, readWorkbook(t, raw)["xl/worksheets/sheet1.xml"])
	for i, name := range []string{"site", "site_en", "date", "event_id", "segment", "distance_m", "substrate_code\n\n(底層主類別)", "substrate\n\n(底層主類別)", "coral_morphology\n\n(型態)", "silt_underlying\n\n(被覆蓋底質)", "coral_health_status\n\n(白化/疾病)"} {
		if sheet[column(i+1)+"1"].Text != name {
			t.Fatal("nonstandard header", name)
		}
	}
	for i, c := range cases {
		cell := sheet[fmt.Sprintf("G%d", i+2)]
		if cell.Number != c.number || cell.Text != c.text {
			t.Fatalf("raw %q / code %q: got %+v", c.raw, c.code, cell)
		}
	}
}

func TestTaiBIFLifeStagesTaxonomyAndRawImpacts(t *testing.T) {
	d := templateFixture()
	d.Transects[1].Participants = []service.ReefDataParticipant{{Role: "member", NameZH: "測試甲"}, {Role: "member", NameZH: "測試乙"}}
	d.Transects[1].Belt = []service.ReefDataBelt{
		{ID: 1, Segment: 1, NameEN: "Sweetlips", Count: 2},
		{ID: 2, Segment: 2, NameEN: "Sweetlips", Count: 3},
		{ID: 3, Segment: 2, NameEN: "Sweetlips", Size: "juvenile", Count: 1},
		{ID: 4, Segment: 3, NameEN: "Butterflyfish", Size: ">=5cm", Count: 1},
	}
	d.Transects[2].Belt = []service.ReefDataBelt{{ID: 5, Segment: 1, NameEN: "Sharks", Count: 0}}
	d.Transects[2].Impacts = []service.ReefDataImpact{{ID: 6, Segment: 1, NameEN: "Fishnet trash", ValueType: "level", SourceUnit: "count", HasRawCount: true, RawValue: 5}}
	files := map[string][][]string{}
	err := taiBelt(buildEventData(d), func(name string, raw []byte) error {
		rows, err := csv.NewReader(bytes.NewReader(raw)).ReadAll()
		files[name] = rows
		return err
	}, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	occ := files["fixture_Occurance.csv"]
	byID := map[string][]string{}
	for _, row := range occ[1:] {
		byID[row[0]] = row
	}
	parent := "RC_20251212_LD15_0930_5"
	for _, tc := range []struct{ id, stage string }{{parent + "_1_OCC1", ""}, {parent + "_2_OCC2", "adult"}, {parent + "_2_OCC3", "juvenile"}} {
		if row := byID[tc.id]; len(row) != 15 || row[14] != tc.stage {
			t.Fatalf("life stage inferred across segments: %s %+v", tc.id, row)
		}
	}
	butterfly := byID[parent+"_3_OCC4"]
	if strings.Join(butterfly[3:8], ",") != "Animalia,Chordata,Teleostei,Perciformes,Chaetodontidae" || butterfly[12] != "測試甲 | 測試乙" {
		t.Fatal("taxonomy/recorders", butterfly)
	}
	if byID[parent+"_1_OCC5"][12] != "" {
		t.Fatal("rare species recorder must remain blank")
	}
	mof := files["fixture_MoF.csv"]
	if len(mof) != 2 || mof[1][3] != "5" || mof[1][4] != "count" {
		t.Fatal("raw impact converted to grade", mof)
	}
	emof := files["fixture_eMoF.csv"]
	for _, row := range emof[1:] {
		if row[0] != byID[row[1]][1] {
			t.Fatal("orphan measurement", row)
		}
		if row[1] == parent+"_3_OCC4" && (row[4] != "at least 5" || row[5] != "cm") {
			t.Fatal("5 cm boundary", row)
		}
	}
}

func TestTaiBIFPointDiseaseDoesNotInventHealthyHistory(t *testing.T) {
	d := templateFixture()
	yes := true
	d.Transects[0].Points = []service.ReefDataPoint{
		{Segment: 1, Position: 0, Layer: "surface", Code: "HC", DiseaseStatus: &yes},
		{Segment: 1, Position: 0.5, Layer: "surface", Code: "SI(SC)", DiseaseStatus: &yes},
		{Segment: 1, Position: 1, Layer: "surface", Code: "HC"},
	}
	raw, err := taiLine(buildEventData(d))
	if err != nil {
		t.Fatal(err)
	}
	sheet := cells(t, readWorkbook(t, raw)["xl/worksheets/sheet1.xml"])
	if sheet["K2"].Text != "Disease" || sheet["K3"].Text != "Disease" || sheet["K4"].Text != "NA" {
		t.Fatal("point disease/unknown lost", sheet["K2"], sheet["K3"], sheet["K4"])
	}
}

func TestTaiBIFMudMorphologyReviewedUnknownAndDisease(t *testing.T) {
	d := templateFixture()
	cases := []struct {
		raw, code, status, want string
		disease                 *bool
	}{
		{"9a", "SI(HC-a)", "", "NA", nil},
		{"9b", "SI(HC-b)", "bleached", "Bleached", nil},
		{"9c", "SI(HC-c)", "not_bleached", "Normal", nil},
		{"9a", "SI(HC-a)", "", "Disease", func() *bool { v := true; return &v }()},
	}
	d.Transects[0].Points = nil
	for i, c := range cases {
		p := service.ReefDataPoint{Segment: 1, Position: float64(i) / 2, Layer: "surface", Code: c.code, RawInputCode: &c.raw, HealthReviewed: true, DiseaseStatus: c.disease}
		if c.status != "" {
			p.HealthStatus = &c.status
		}
		d.Transects[0].Points = append(d.Transects[0].Points, p)
	}
	raw, err := taiLine(buildEventData(d))
	if err != nil {
		t.Fatal(err)
	}
	sheet := cells(t, readWorkbook(t, raw)["xl/worksheets/sheet1.xml"])
	for i, c := range cases {
		row := fmt.Sprint(i + 2)
		if sheet["G"+row].Text != c.raw || sheet["H"+row].Text != "SI" || sheet["I"+row].Text != string(c.raw[1]) || sheet["J"+row].Text != "HC" || sheet["K"+row].Text != c.want {
			t.Fatalf("mud export mismatch %s: %+v %+v %+v %+v %+v", c.raw, sheet["G"+row], sheet["H"+row], sheet["I"+row], sheet["J"+row], sheet["K"+row])
		}
	}
}

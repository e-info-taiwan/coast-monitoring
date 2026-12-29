package report

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"coast-monitoring/internal/service"
)

func taiLine(d *eventData) ([]byte, error) {
	b, err := openTemplate("taibif-line")
	if err != nil {
		return nil, err
	}
	s := b.sheets[0]
	for i, header := range []string{"site", "site_en", "date", "event_id", "segment", "distance_m", "substrate_code\n\n(底層主類別)", "substrate\n\n(底層主類別)", "coral_morphology\n\n(型態)", "silt_underlying\n\n(被覆蓋底質)", "coral_health_status\n\n(白化/疾病)"} {
		s.set(column(i+1)+"1", header)
	}
	e := d.detail.Event
	id, err := exchangeID(e)
	if err != nil {
		return nil, err
	}
	points := append([]service.ReefDataPoint{}, d.line.Points...)
	sort.Slice(points, func(i, j int) bool {
		if points[i].Segment != points[j].Segment {
			return points[i].Segment < points[j].Segment
		}
		return points[i].Position < points[j].Position
	})
	row := 2
	for _, p := range points {
		if p.Layer != "surface" {
			continue
		}
		base, morph, under := substrate(p.Code)
		health := ""
		if service.IsCoralPoint(p.Code) {
			health = "NA"
			if p.DiseaseStatus != nil && *p.DiseaseStatus {
				health = "Disease"
			} else if p.HealthStatus != nil {
				if *p.HealthStatus == service.HealthStatusBleached {
					health = "Bleached"
				} else if *p.HealthStatus == service.HealthStatusNotBleached {
					health = "Normal"
				}
			} else if p.IsBleached != nil {
				if *p.IsBleached {
					health = "Bleached"
				} else {
					health = "Normal"
				}
			}
		}
		raw := taiRawCode(p)
		s.copyStyle("C"+strconv.Itoa(row), "C2")
		for i, v := range []any{e.SiteName, e.SiteEnglish, excelDate(e.SurveyDate), id, p.Segment, p.Position, raw, base, morph, under, health} {
			s.set(column(i+1)+strconv.Itoa(row), v)
		}
		row++
	}
	return b.bytes()
}

// Raw input may contain a number, a morphology token, or a canonical code from
// a historical import. Keep recorded numeric aliases (including 0 = OT) intact.
// Missing observations remain NA; they are never converted to OT.
func taiRawCode(p service.ReefDataPoint) any {
	code := p.Code
	if p.RawInputCode != nil && strings.TrimSpace(*p.RawInputCode) != "" {
		code = strings.TrimSpace(*p.RawInputCode)
	}
	if n, err := strconv.Atoi(code); err == nil {
		return n
	}
	return code
}

func taiSize(raw string) (string, string) {
	val := strings.TrimSpace(raw)
	unit := ""
	for _, suffix := range []struct{ text, unit string }{{"公分", "cm"}, {"公尺", "m"}, {"cm", "cm"}, {"mm", "mm"}, {"m", "m"}} {
		if strings.HasSuffix(val, suffix.text) {
			val = strings.TrimSpace(strings.TrimSuffix(val, suffix.text))
			unit = suffix.unit
			break
		}
	}
	for _, prefix := range []struct{ sign, text string }{{">=", "at least "}, {"<=", "at most "}, {"<", "less than "}, {">", "more than "}} {
		if strings.HasPrefix(val, prefix.sign) {
			return prefix.text + strings.TrimSpace(strings.TrimPrefix(val, prefix.sign)), unit
		}
	}
	if lo, hi, ok := strings.Cut(val, "-"); ok {
		if _, err := strconv.ParseFloat(lo, 64); err == nil {
			if _, err := strconv.ParseFloat(hi, 64); err == nil {
				return "between " + lo + " and " + hi, unit
			}
		}
	}
	return val, unit
}

const beltProtocol = "20 m belt transect with 5 m width, see: Hodgson, G., Hill, J., Kiene, W., Maun, L., Mihaly, J., Liebeler, J., Shuman, C. and Torres, R. Reef Check Instruction Manual: A Guide to Reef Check Coral Reef Monitoring. Reef Check Foundation, Pacific Palisades, California, USA. ISBN 0-9723051-1-4"

func taiRecorders(t *service.ReefDataTransect) string {
	var out []string
	for _, p := range t.Participants {
		if p.Role != "member" {
			continue
		}
		name := strings.TrimSpace(p.NameZH)
		if name == "" {
			continue
		}
		out = append(out, name)
	}
	return strings.Join(out, " | ")
}

func taiBelt(d *eventData, write func(string, []byte) error, base string) error {
	e := d.detail.Event
	parentID, err := exchangeID(e)
	if err != nil {
		return err
	}
	admin, ok := taiAdministration[e.SiteCode]
	if !ok {
		return fmt.Errorf("%w: %s 缺正式英文縣市／行政區對照", service.ErrValidation, e.SiteCode)
	}
	date, _ := time.Parse("2006-01-02", e.SurveyDate)
	dateLabel := date.Format("1/2/2006")
	_, _, lat, lon := metadata(d)
	coord := func(v any) string {
		if v == nil {
			return ""
		}
		return fmt.Sprint(v)
	}
	dateTime := dateLabel
	if excelTime(e.EventTime) != nil {
		dateTime += " " + strings.ReplaceAll(e.EventTime, "-", ":")
	}
	events := [][]string{{"eventID", "eventDate", "samplingProtocol", "sampleSizeValue", "sampleSizeUnit", "countryCode", "decimalLatitude", "decimalLongitude", "geodeticDatum", "coordinateUncertaintyInMeters", "parentEventID", "verbatimDepth", "verbatimEventDate", "county", "municipality", "locality", "verbatimLocality", "eventRemarks"}}
	occ := [][]string{{"occurrenceID", "eventID", "scientificName", "kingdom", "phylum", "class", "order", "family", "taxonRank", "vernacularName", "taxonRemarks", "basisOfRecord", "recordedBy", "individualCount", "lifeStage"}}
	mof := [][]string{{"eventID", "measurementID", "measurementType", "measurementValue", "measurementUnit", "measurementRemarks"}}
	emof := [][]string{{"eventID", "occurrenceID", "measurementID", "measurementType", "measurementValue", "measurementUnit"}}
	for seg := 1; seg <= 4; seg++ {
		eventID := fmt.Sprintf("%s_%d", parentID, seg)
		remark := fmt.Sprintf("segment %d", seg)
		if d.invert != nil && d.invert.OtherDamageNote != "" {
			remark += ", " + d.invert.OtherDamageNote
		}
		events = append(events, []string{eventID, dateLabel, beltProtocol, "100", "square metre", "TW", coord(lat), coord(lon), "WGS84", "", parentID, fmt.Sprint(e.DepthM), dateTime, admin[0], admin[1], e.SiteEnglish, e.SiteName, remark})
		for _, t := range []*service.ReefDataTransect{d.fish, d.invert} {
			if t == nil {
				continue
			}
			recorders := taiRecorders(t)
			for _, r := range t.Belt {
				if r.Segment != seg || r.Aggregate {
					continue
				}
				id := fmt.Sprintf("%s_OCC%d", eventID, r.ID)
				key := beltKey(r)
				if strings.EqualFold(strings.TrimSpace(r.NameEN), "Other") && r.Count == 0 {
					continue
				}
				info := taiTaxa[key]
				if key == "sweetlips_combined" {
					for _, other := range t.Belt {
						if other.Segment == r.Segment && beltKey(other) == "sweetlips_small" {
							info = taiTaxa["sweetlips_large"]
							break
						}
					}
				}

				if info.name == "" {
					info.name = r.NameEN
					if info.name == "" {
						info.name = r.NameZH
					}
				}
				count := ""
				if observed(r.RecordStatus) {
					count = strconv.Itoa(r.Count)
				}
				taxonomy, ok := taiTaxonomy[info.scientific]
				if !ok {
					return fmt.Errorf("%w: %s %s 缺正式分類對照", service.ErrValidation, e.EventID, r.NameEN)
				}
				recorder := recorders
				if key == "sharks" || key == "turtles" || key == "mantas" {
					recorder = ""
				}
				occ = append(occ, []string{id, eventID, info.scientific, taxonomy[0], taxonomy[1], taxonomy[2], taxonomy[3], taxonomy[4], info.rank, info.name, info.remarks, "HumanObservation", recorder, count, info.stage})
				if count == "" || r.Count == 0 {
					continue
				}
				size := r.ObservedSize
				if size == "" {
					size = r.Size
				}
				if size != "" {
					kind := "total length"
					if strings.HasPrefix(beltKey(r), "clam_") {
						kind = "shell length"
					}
					v, unit := taiSize(size)
					emof = append(emof, []string{eventID, id, fmt.Sprintf("%s_MID%d", id, r.ID), kind, v, unit})
				}
			}
			for _, r := range t.Impacts {
				if r.Segment != seg {
					continue
				}
				key := impactKey(r)
				name := taiImpactNames[key]
				if name == "" {
					name = r.NameEN
					if name == "" {
						name = r.NameZH
					}
				}
				unit := r.ValueType
				if r.SourceUnit == "count" || (r.SourceUnit == "" && r.HasRawCount) {
					unit = "count"
				} else if r.SourceUnit == "level" {
					unit = "historical_level"
				} else if unit == "percent" || r.SourceUnit == "percent" {
					unit = "percentage"
				}
				value := ""
				if observed(r.RecordStatus) {
					value = strconv.FormatFloat(r.RawValue, 'f', -1, 64)
				}
				note := ""
				if key == "damage_other" {
					note = "Other than damage caused by boat anchor and dynamite"
				}
				mof = append(mof, []string{eventID, fmt.Sprintf("%s_Impact_MID%d", eventID, r.ID), name, value, unit, note})
			}
		}
	}
	for _, file := range []struct {
		name string
		rows [][]string
	}{{"Event-Core", events}, {"Occurance", occ}, {"MoF", mof}, {"eMoF", emof}} {
		var data bytes.Buffer
		c := csv.NewWriter(&data)
		c.UseCRLF = true
		if err := c.WriteAll(file.rows); err != nil {
			return err
		}
		if err := write(base+"_"+file.name+".csv", data.Bytes()); err != nil {
			return err
		}
	}
	return nil
}

var taiImpactNames = map[string]string{"anchor": "boat anchor", "dynamite": "dynamite", "damage_other": "other coral damage", "fishnet": "fishnet trash", "trash": "general trash", "bleach_population": "bleaching%population", "bleach_colony": "bleaching%colony", "black_band": "disease%coral black band", "white_band": "disease%coral white band"}

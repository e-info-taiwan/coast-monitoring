package report

import (
	"archive/zip"
	"bytes"
	"coast-monitoring/internal/service"
	"encoding/csv"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var fishSummaryKeys = []string{"butterfly_total", "sweetlips_total", "snapper_total", "barramundi", "grouper_large", "grouper_small", "humphead", "bumphead", "parrot_large", "moray"}
var fishSizeKeys = []string{"butterfly_large", "butterfly_small", "sweetlips_large", "sweetlips_small", "snapper_large", "snapper_small", "parrot_large", "parrot_small", "grouper_large", "grouper_small"}
var invertSummaryKeys = []string{"shrimp", "diadema", "echinothrix", "pencil", "collector", "cucumber", "crown", "clam_total", "triton", "lobster"}

func summaryPage(data, history []*eventData, allSelected []*eventData) ([]byte, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("%w: 沒有報告資料", service.ErrValidation)
	}
	b, err := openTemplate("summary")
	if err != nil {
		return nil, err
	}
	groups := []reportSeriesGroup{}
	groupSeen := map[reportSeriesGroup]bool{}
	for _, d := range data {
		g := reportGroup(d)
		if !groupSeen[g] {
			groups = append(groups, g)
			groupSeen[g] = true
		}
	}
	filtered := []*eventData{}
	for _, d := range history {
		if groupSeen[reportGroup(d)] {
			filtered = append(filtered, d)
		}
	}
	history = filtered
	latest := data[len(data)-1].detail.Event.SurveyDate
	sheetName := strings.ReplaceAll(latest, "-", "")
	if len(sheetName) != 8 {
		sheetName = "本次調查"
	}
	b.rename("20260411", sheetName)
	s := b.byName[sheetName]
	headings := []int{1, 28, 41, 68, 93, 115, 140, 161}
	for i := 0; i < 2; i++ {
		col := column(i + 2)
		for _, row := range headings {
			var v any
			if i < len(data) {
				v = comparisonLabel(data[i])
			}
			s.set(col+strconv.Itoa(row), v)
		}
	}
	lineKeys := make([]string, 0, 11)
	for _, k := range append(append([]string{}, substrateCodes...), "live_coral") {
		lineKeys = append(lineKeys, "line_"+k)
	}
	blocks := []struct {
		mean, se int
		keys     []string
	}{{2, 15, lineKeys}, {29, 34, []string{"line_HC-a", "line_HC-b", "line_HC-c"}}, {42, 55, fishSummaryKeys}, {69, 81, fishSizeKeys}, {94, 101, []string{"grouper_small", "grouper_30_40", "grouper_40_50", "grouper_50_60", "grouper_60"}}, {116, 128, invertSummaryKeys}, {141, 149, []string{"clam_small", "clam_10_20", "clam_20_30", "clam_30_40", "clam_40_50", "clam_50"}}, {162, 169, []string{"anchor_level", "dynamite_level", "damage_other_level", "fishnet_level", "trash_level"}}}
	for i, selected := range data {
		for _, block := range blocks {
			for j, key := range block.keys {
				_, m, _, se := selected.summary(key)
				s.set(column(i+2)+strconv.Itoa(block.mean+j), m)
				if block.se+j <= 24 || block.mean != 2 {
					s.set(column(i+2)+strconv.Itoa(block.se+j), se)
				}
			}
		}
	}
	s.set("A126", "長刺海膽（魔鬼＋刺棘）")
	s.set("A138", "長刺海膽（魔鬼＋刺棘） SE")
	for i, d := range data {
		_, m, _, se := d.summary("long_spined")
		s.set(column(i+2)+"126", m)
		s.set(column(i+2)+"138", se)
	}
	for i := range data {
		col := column(i + 2)
		s.formula(col+"12", fmt.Sprintf(`IF(COUNT(%s2:%s3)=2,SUM(%s2:%s3),"")`, col, col, col, col), s.get(col+"12"))
	}
	// The first comparison sheet carries the complete selection, including later pages.
	for i, d := range allSelected {
		s.set("E"+strconv.Itoa(190+i), comparisonLabel(d))
		s.set("F"+strconv.Itoa(190+i), d.detail.Event.EventID)
	}

	p := "xl/charts/chart3.xml"
	raw := string(b.parts[p])
	raw = strings.ReplaceAll(raw, "$125", "$126")
	raw = strings.ReplaceAll(raw, "$137", "$138")
	b.parts[p] = []byte(raw)
	// A common timeline aligns both depth blocks without merging separate cylinders.
	var slots []string
	slotDates := map[string]string{}
	slotCounts := map[string]int{}
	byDepth := map[reportSeriesGroup]map[string]*eventData{}
	for _, d := range history {
		depth := reportGroup(d)
		if byDepth[depth] == nil {
			byDepth[depth] = map[string]*eventData{}
		}
		base := d.detail.Event.SurveyDate + " " + d.detail.Event.EventTime
		key := base
		ordinal := 1
		for byDepth[depth][key] != nil {
			ordinal++
			key = fmt.Sprintf("%s #%d", base, ordinal)
		}
		byDepth[depth][key] = d
		if _, ok := slotDates[key]; !ok {
			slots = append(slots, key)
			slotDates[key] = d.detail.Event.SurveyDate
			slotCounts[d.detail.Event.SurveyDate]++
		}
	}
	sort.Strings(slots)
	fill := func(name string, headers, meanRows, seRows []int, keys []string, startCol int) {
		ws := b.byName[name]
		for i, depth := range groups {
			for colIndex, key := range slots {
				col := column(startCol + colIndex)
				header := excelDate(slotDates[key])
				if slotCounts[slotDates[key]] > 1 {
					header = key
				}
				ref := col + strconv.Itoa(headers[i])
				ws.set(ref, header)
				ws.copyStyle(ref, column(startCol)+strconv.Itoa(headers[i]))
				d := byDepth[depth][key]
				for j, metric := range keys {
					var m, se any
					if d != nil {
						_, m, _, se = d.summary(metric)
					}
					ref := col + strconv.Itoa(meanRows[i]+j)
					ws.set(ref, m)
					ws.copyStyle(ref, column(startCol)+strconv.Itoa(meanRows[i]+j))
					ref = col + strconv.Itoa(seRows[i]+j)
					ws.set(ref, se)
					ws.copyStyle(ref, column(startCol)+strconv.Itoa(seRows[i]+j))
				}
			}
			label := depth.label()
			for _, row := range []int{headers[i], seRows[i] - 1} {
				ws.set("A"+strconv.Itoa(row), label)
			}
		}
	}
	fill("Summary (line)", []int{1, 74}, []int{2, 75}, []int{18, 88}, lineKeys[:10], 3)
	// Live coral and its comparison series use the common timeline.
	line := b.byName["Summary (line)"]
	for i, depth := range groups {
		for j, key := range slots {
			d := byDepth[depth][key]
			var m any
			if d != nil {
				_, m, _, _ = d.summary("line_live_coral")
			}
			col := column(j + 3)
			row := []int{12, 85}[i]
			first := []int{2, 75}[i]
			line.formula(col+strconv.Itoa(row), fmt.Sprintf(`IF(COUNT(%s%d:%s%d)=2,SUM(%s%d:%s%d),"")`, col, first, col, first+1, col, first, col, first+1), m)
			if i == 1 {
				line.formula(column(j+3)+"15", fmt.Sprintf(`IF(ISNUMBER(%s85),%s85,"")`, column(j+3), column(j+3)), m)
			}
			line.set(column(j+3)+"13", 25)
			line.set(column(j+3)+"14", 50)
		}
	}
	if len(groups) > 1 {
		line.set("B15", groups[1].label())
	} else {
		line.set("B15", nil)
	}
	fill("Summary (fish)", []int{1, 68}, []int{2, 69}, []int{14, 81}, fishSummaryKeys, 3)
	fill("Summary (fish size)", []int{1, 68}, []int{2, 69}, []int{14, 81}, fishSizeKeys, 3)
	fill("Summary (Invertebrates)", []int{1, 67}, []int{2, 68}, []int{15, 81}, invertSummaryKeys, 3)
	fill("Impacts", []int{1, 51}, []int{2, 52}, []int{10, 60}, []string{"anchor_level", "dynamite_level", "damage_other_level", "fishnet_level", "trash_level"}, 2)
	for _, name := range []string{"Summary (fish)", "Summary (fish size)"} {
		b.byName[name].set("B1", groups[0].label())
	}
	if len(groups) < 2 {
		for name, refs := range map[string][]string{"Summary (line)": {"A74", "A87"}, "Summary (fish)": {"A68", "A80"}, "Summary (fish size)": {"A68", "A80"}, "Summary (Invertebrates)": {"A67", "A80"}, "Impacts": {"A51", "A59"}} {
			for _, ref := range refs {
				b.byName[name].set(ref, nil)
			}
		}
	}
	// The correlation helper is also refreshed; no example values may remain.
	line.set("B145", "硬珊瑚與魔鬼海膽")
	for i, depth := range groups {
		for j, key := range slots {
			d := byDepth[depth][key]
			var hc, diadema any
			if d != nil {
				_, hc, _, _ = d.summary("line_HC")
				_, diadema, _, _ = d.summary("diadema")
			}
			line.set(column(j+3)+strconv.Itoa(146+i), hc)
			line.set(column(j+3)+strconv.Itoa(148+i), diadema)
		}
		line.set("B"+strconv.Itoa(146+i), depth.label()+" HC")
		line.set("B"+strconv.Itoa(148+i), depth.label()+" 魔鬼海膽")
	}
	// Refresh chart range endpoints, including SE ranges. They had different lengths in the example.
	horizontal := regexp.MustCompile(`(\$?)([A-Z]+)(\$?[0-9]+):(\$?)([A-Z]+)(\$?[0-9]+)`)
	for name, raw := range b.parts {
		if !strings.HasPrefix(name, "xl/charts/chart") || !strings.HasSuffix(name, ".xml") {
			continue
		}
		text := string(raw)
		text = chartFormulaRE.ReplaceAllStringFunc(text, func(f string) string {
			if strings.Contains(f, "'"+sheetName+"'!") {
				return f
			}
			return horizontal.ReplaceAllStringFunc(f, func(r string) string {
				m := horizontal.FindStringSubmatch(r)
				if m[3] != m[6] || colNumber(m[2]) > 3 {
					return r
				}
				start := 3
				if strings.Contains(f, "Impacts!") {
					start = 2
				}
				last := start + len(slots) - 1
				if last < start {
					last = start
				}
				return m[1] + m[2] + m[3] + ":" + m[4] + column(last) + m[6]
			})
		})
		b.parts[name] = []byte(text)
	}
	// The two date-per-series comparison charts must have exactly the current timeline's series.
	for _, n := range []int{19, 26} {
		p := fmt.Sprintf("xl/charts/chart%d.xml", n)
		raw, ok := b.parts[p]
		if !ok {
			continue
		}
		serRE := regexp.MustCompile(`(?s)<c:ser>.*?</c:ser>`)
		all := serRE.FindAllString(string(raw), -1)
		if len(all) == 0 {
			continue
		}
		first := all[0]
		templateCol := "C"
		colRef := regexp.MustCompile(`\$` + templateCol + `\$`)
		var series strings.Builder
		for j := range slots {
			ser := colRef.ReplaceAllStringFunc(first, func(string) string { return "$" + column(j+3) + "$" })
			ser = regexp.MustCompile(`<c:(idx|order) val="[0-9]+"/>`).ReplaceAllStringFunc(ser, func(v string) string {
				return regexp.MustCompile(`"[0-9]+"`).ReplaceAllString(v, fmt.Sprintf(`"%d"`, j))
			})
			series.WriteString(ser)
		}
		text := serRE.ReplaceAllString(string(raw), "")
		at := strings.Index(text, "<c:dLbls>")
		if at < 0 {
			at = strings.Index(text, "<c:gapWidth")
		}
		if at < 0 {
			at = strings.Index(text, "<c:axId")
		}
		if at >= 0 {
			text = text[:at] + series.String() + text[at:]
		}
		b.parts[p] = []byte(text)
	}
	title := data[0].detail.Event.SiteName + " " + latest
	b.titles(title, map[int]string{1: "底質覆蓋率", 2: "指標性魚類族群密度", 3: "指標性無脊椎族群密度", 4: "石斑魚尺寸分布", 5: "硨磲貝尺寸分布", 6: "環境衝擊程度", 7: "魚類尺寸分布", 8: "硬珊瑚型態佔比"})
	historyTitle := "歷年調查"
	if len(history) > 0 {
		historyTitle += " " + history[0].detail.Event.SurveyDate + "～" + history[len(history)-1].detail.Event.SurveyDate
	}
	b.titles(historyTitle, map[int]string{9: "歷年底質覆蓋率", 10: "歷年底質覆蓋率", 11: "歷年活珊瑚覆蓋率", 12: "硬珊瑚與魔鬼海膽", 17: "歷年魚類密度", 18: "歷年魚類密度", 19: "魚類密度比較", 24: "歷年魚類尺寸", 25: "歷年魚類尺寸", 26: "魚類尺寸比較", 27: "歷年無脊椎密度", 28: "歷年無脊椎密度", 29: "歷年環境衝擊", 30: "歷年環境衝擊"})
	labels := map[int]string{9: "歷年底質覆蓋率", 10: "歷年底質覆蓋率", 17: "歷年魚類密度", 18: "歷年魚類密度", 19: "魚類密度比較", 24: "歷年魚類尺寸", 25: "歷年魚類尺寸", 26: "魚類尺寸比較", 27: "歷年無脊椎密度", 28: "歷年無脊椎密度", 29: "歷年環境衝擊", 30: "歷年環境衝擊"}
	for _, n := range []int{9, 10, 17, 18, 19, 24, 25, 26, 27, 28, 29, 30} {
		index := 0
		for _, deep := range []int{9, 17, 19, 24, 26, 27, 29} {
			if n == deep {
				index = 1
			}
		}
		depthLabel := "未選取深度"
		if index < len(groups) {
			depthLabel = groups[index].label()
		}
		b.title(fmt.Sprintf("xl/charts/chart%d.xml", n), historyTitle+" · "+depthLabel+" · "+labels[n])
	}
	return b.bytes()
}
func containsDepth(values []float64, v float64) bool {
	for _, n := range values {
		if n == v {
			return true
		}
	}
	return false
}

// TemplateWorkbook exposes the reference workbooks individually, preserving their sheet names.
func TemplateWorkbook(details []service.ReefDataDetail, kind string) ([]byte, error) {
	return TemplateWorkbookWithHistory(details, details, kind)
}
func TemplateWorkbookWithHistory(details, history []service.ReefDataDetail, kind string) ([]byte, error) {
	data := sortedEvents(details)
	switch kind {
	case "summary":
		if len(data) == 0 {
			return nil, fmt.Errorf("%w: 沒有報告資料", service.ErrValidation)
		}
		return summaryTemplateWithHistory(data, sortedEvents(history))
	case "line", "belt", "site", "detail-line", "detail-belt":
		if len(data) != 1 {
			return nil, fmt.Errorf("%w: 逐次範本需指定單一場次", service.ErrValidation)
		}
		switch kind {
		case "line":
			return lineFieldReport(data[0])
		case "belt":
			return beltFieldReport(data[0])
		case "site":
			return siteFieldReport(data[0])
		case "detail-line":
			return lineTemplate(data[0])
		default:
			return beltTemplate(data[0])
		}
	default:
		return nil, fmt.Errorf("%w: 無效報告類型", service.ErrValidation)
	}
}
func safeReportName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, name)
	name = strings.Trim(name, " .")
	if name == "" {
		return "ReefCheck"
	}
	return name
}

// TemplateArchive returns separate original-format files, avoiding sheet-name collisions.
func TemplateArchive(details []service.ReefDataDetail) ([]byte, error) {
	return FormatArchive(details, "")
}

// FormatArchive generates the selected recipient’s files from the same saved event details.
func FormatArchive(details []service.ReefDataDetail, format string) ([]byte, error) {
	return FormatArchiveWithHistory(details, details, format)
}
func FormatArchiveWithHistory(details, history []service.ReefDataDetail, format string) ([]byte, error) {
	if format != "" && format != "headquarters" && format != "taibif" && format != "internal" {
		return nil, fmt.Errorf("%w: 無效報表格式", service.ErrValidation)
	}

	data := sortedEvents(details)
	exchangeSeen := map[string]bool{}
	if format == "taibif" {
		for _, d := range data {
			id, err := exchangeID(d.detail.Event)
			if err != nil {
				return nil, err
			}
			if exchangeSeen[id] {
				return nil, fmt.Errorf("%w: 交換 ID 重複 %s，請核對氣瓶", service.ErrValidation, id)
			}
			exchangeSeen[id] = true
		}
	}
	csvRows := map[string][][]string{}
	collectCSV := func(name string, body []byte) error {
		rows, err := csv.NewReader(bytes.NewReader(body)).ReadAll()
		if err != nil {
			return err
		}
		key := name[strings.LastIndex(name, "_")+1:]
		if len(csvRows[key]) == 0 {
			csvRows[key] = rows
		} else {
			csvRows[key] = append(csvRows[key], rows[1:]...)
		}
		return nil
	}
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	generatedAt := time.Now().UTC()
	write := func(name string, data []byte) error {
		w, e := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: generatedAt})
		if e != nil {
			return e
		}
		_, e = w.Write(data)
		return e
	}
	for _, d := range data {
		e := d.detail.Event

		base := safeReportName(fmt.Sprintf("%s_%s_%s_%gm_%d", e.SiteName, e.SurveyDate, e.EventTime, e.DepthM, e.ID))
		workbook := func(suffix string, generate func(*eventData) ([]byte, error)) error {
			raw, err := generate(d)
			if err != nil {
				return err
			}
			return write(base+suffix+".xlsx", raw)
		}
		switch format {
		case "taibif":
			if d.line != nil {
				if err := workbook("_Substrate-long", taiLine); err != nil {
					return nil, err
				}
			}
			if d.fish != nil || d.invert != nil {
				if err := taiBelt(d, collectCSV, base); err != nil {
					return nil, err
				}
			}
			if d.line == nil && d.fish == nil && d.invert == nil {
				return nil, fmt.Errorf("%w: %s 尚無穿越線紀錄", service.ErrValidation, e.EventID)
			}
		case "internal":
			if d.line != nil {
				if err := workbook("_LineAnalysis", lineTemplate); err != nil {
					return nil, err
				}
			}
			if d.fish != nil || d.invert != nil {
				if err := workbook("_BeltAnalysis", beltTemplate); err != nil {
					return nil, err
				}
			}
		default:
			if err := workbook("_Site", siteFieldReport); err != nil {
				return nil, err
			}
			if d.line != nil {
				if err := workbook("_LineTransect", lineFieldReport); err != nil {
					return nil, err
				}
			}
			if d.fish != nil || d.invert != nil {
				if err := workbook("_BeltTransect", beltFieldReport); err != nil {
					return nil, err
				}
			}
		}
	}
	for _, name := range []string{"Event-Core.csv", "Occurance.csv", "MoF.csv", "eMoF.csv"} {
		rows := csvRows[name]
		if len(rows) == 0 {
			continue
		}
		keyColumn := 0
		if name == "MoF.csv" {
			keyColumn = 1
		}
		if name == "eMoF.csv" {
			keyColumn = 2
		}
		seen := map[string]bool{}
		for _, row := range rows[1:] {
			id := row[keyColumn]
			if id == "" || seen[id] {
				return nil, fmt.Errorf("%w: %s 識別碼重複或空白：%s", service.ErrValidation, name, id)
			}
			seen[id] = true
		}
		var buf bytes.Buffer
		writer := csv.NewWriter(&buf)
		writer.UseCRLF = true
		if err := writer.WriteAll(rows); err != nil {
			return nil, err
		}
		if err := write(name, buf.Bytes()); err != nil {
			return nil, err
		}
	}
	if format == "" || format == "internal" {
		raw, err := summaryTemplateWithHistory(data, sortedEvents(history))
		if err != nil {
			return nil, err
		}
		if err = write("ReefCheck_Summary_Comparison.xlsx", raw); err != nil {
			return nil, err
		}
		if format == "internal" {
			if err = reportPNGs(data, sortedEvents(history), write); err != nil {
				return nil, err
			}
		}
	}

	if format == "" {
		if err := write("報告說明.txt", []byte("每場次包含 Site，依調查方法附 Line、Belt。Summary 比較本次所有選取場次，並帶入各樣點與深度完整已發布歷史；超過兩場分比較頁。\n空白＝未記錄；0＝觀察到零。Line 表層以標準底質代碼呈現，NA 不列入覆蓋率分母。詳細資料可由單場次下載。\n")); err != nil {
			return nil, err
		}
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

package report

import (
	"archive/zip"
	"bytes"
	"coast-monitoring/internal/service"
	"encoding/xml"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type reportSeriesGroup struct {
	site  int
	depth float64
	name  string
}

func reportGroup(d *eventData) reportSeriesGroup {
	return reportSeriesGroup{d.detail.Event.SiteID, d.detail.Event.DepthM, d.detail.Event.SiteName}
}
func (g reportSeriesGroup) label() string { return fmt.Sprintf("%s %gm", g.name, g.depth) }
func comparisonLabel(d *eventData) string {
	e := d.detail.Event
	activity := e.ActivityType
	if activity == "" {
		activity = e.ActivityName
	}
	return strings.TrimSpace(fmt.Sprintf("%s %gm · %s %s · %s · %s", e.SiteName, e.DepthM, e.SurveyDate, e.EventTime, activity, e.PublicationStatus))
}
func summaryTemplate(data []*eventData) ([]byte, error) {
	return summaryTemplateWithHistory(data, data)
}
func summaryTemplateWithHistory(data, history []*eventData) ([]byte, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("%w: 沒有報告資料", service.ErrValidation)
	}
	// A selected correction wins over the corresponding published history record.
	unique := map[string]*eventData{}
	key := func(d *eventData) string {
		if d.detail.Event.ID > 0 {
			return strconv.Itoa(d.detail.Event.ID)
		}
		return d.detail.Event.EventID
	}
	for _, d := range history {
		unique[key(d)] = d
	}
	for _, d := range data {
		unique[key(d)] = d
	}
	history = nil
	for _, d := range unique {
		history = append(history, d)
	}
	sort.Slice(history, func(i, j int) bool {
		a, b := history[i].detail.Event, history[j].detail.Event
		return a.SurveyDate+" "+a.EventTime+fmt.Sprint(a.ID) < b.SurveyDate+" "+b.EventTime+fmt.Sprint(b.ID)
	})
	pages := [][]byte{}
	for start := 0; start < len(data); start += 2 {
		end := start + 2
		if end > len(data) {
			end = len(data)
		}
		page, err := summaryPage(data[start:end], history, data)
		if err != nil {
			return nil, err
		}
		pages = append(pages, page)
	}
	return combineSummaryPages(pages)
}

type xlsxRelation struct {
	ID     string `xml:"Id,attr"`
	Type   string `xml:"Type,attr"`
	Target string `xml:"Target,attr"`
}
type xlsxRelations struct {
	Items []xlsxRelation `xml:"Relationship"`
}
type xlsxSheet struct {
	Name string `xml:"name,attr"`
	ID   string `xml:"id,attr"`
}

func workbookParts(data []byte) (map[string][]byte, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	parts := map[string][]byte{}
	for _, f := range z.File {
		r, e := f.Open()
		if e != nil {
			return nil, e
		}
		body, e := io.ReadAll(r)
		r.Close()
		if e != nil {
			return nil, e
		}
		parts[f.Name] = body
	}
	return parts, nil
}
func xmlAttribute(s string) string {
	var out bytes.Buffer
	_ = xml.EscapeText(&out, []byte(s))
	return out.String()
}

// Keep the original sheet layouts and charts on each comparison page. All
// relationships stay inside this workbook; there are no external workbook links.
func combineSummaryPages(pages [][]byte) ([]byte, error) {
	if len(pages) == 1 {
		return pages[0], nil
	}
	parts, err := workbookParts(pages[0])
	if err != nil {
		return nil, err
	}
	sheetCount := strings.Count(string(parts["xl/workbook.xml"]), "<sheet ")
	overrideRE := regexp.MustCompile(`<Override\b[^>]*/>`)
	for pageIndex, raw := range pages[1:] {
		n := pageIndex + 2
		prefix := fmt.Sprintf("pages%d/", n)
		source, err := workbookParts(raw)
		if err != nil {
			return nil, err
		}
		if !bytes.Equal(source["xl/styles.xml"], parts["xl/styles.xml"]) || !bytes.Equal(source["xl/sharedStrings.xml"], parts["xl/sharedStrings.xml"]) {
			return nil, fmt.Errorf("Summary page style mismatch")
		}
		var book struct {
			Sheets []xlsxSheet `xml:"sheets>sheet"`
		}
		var rels xlsxRelations
		if err = xml.Unmarshal(source["xl/workbook.xml"], &book); err != nil {
			return nil, err
		}
		if err = xml.Unmarshal(source["xl/_rels/workbook.xml.rels"], &rels); err != nil {
			return nil, err
		}
		targets := map[string]string{}
		for _, rel := range rels.Items {
			targets[rel.ID] = rel.Target
		}
		renamed := map[string]string{}
		for _, s := range book.Sheets {
			suffix := fmt.Sprintf(" (%d)", n)
			name := []rune(s.Name)
			if len(name)+len([]rune(suffix)) > 31 {
				name = name[:31-len([]rune(suffix))]
			}
			renamed[s.Name] = string(name) + suffix
		}
		for name, body := range source {
			if name == "[Content_Types].xml" || name == "_rels/.rels" || name == "xl/workbook.xml" || name == "xl/_rels/workbook.xml.rels" || strings.HasPrefix(name, "docProps/") {
				continue
			}
			text := string(body)
			if strings.HasSuffix(name, ".xml") {
				for old, newName := range renamed {
					for _, quote := range []string{"'", "&apos;"} {
						text = strings.ReplaceAll(text, quote+old+quote+"!", quote+newName+quote+"!")
					}
					if !strings.Contains(old, " ") {
						text = strings.ReplaceAll(text, ">"+old+"!", ">'"+newName+"'!")
						text = strings.ReplaceAll(text, "="+old+"!", "='"+newName+"'!")
					}
				}
			}
			if strings.HasSuffix(name, ".rels") {
				// Absolute OOXML targets must follow the relocated package parts.
				text = regexp.MustCompile(`Target="/([^\"]+)"`).ReplaceAllString(text, `Target="/`+prefix+`$1"`)
			}
			parts[prefix+name] = []byte(text)
		}
		var sheetXML, relXML strings.Builder
		for i, s := range book.Sheets {
			rid := fmt.Sprintf("summaryPage%dSheet%d", n, i+1)
			sheetID := sheetCount + i + 1
			fmt.Fprintf(&sheetXML, `<sheet name="%s" sheetId="%d" r:id="%s"/>`, xmlAttribute(renamed[s.Name]), sheetID, rid)
			target := strings.TrimPrefix(targets[s.ID], "/")
			if !strings.HasPrefix(target, "xl/") {
				target = "xl/" + target
			}
			fmt.Fprintf(&relXML, `<Relationship Id="%s" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="/%s%s"/>`, rid, prefix, target)
		}
		wb := strings.Replace(string(parts["xl/workbook.xml"]), "</sheets>", sheetXML.String()+"</sheets>", 1)
		// Preserve per-sheet print areas with the new local sheet indices.
		nameRE := regexp.MustCompile(`(?s)<definedName\b[^>]*>.*?</definedName>`)
		idRE := regexp.MustCompile(`localSheetId="([0-9]+)"`)
		var defs strings.Builder
		for _, def := range nameRE.FindAllString(string(source["xl/workbook.xml"]), -1) {
			if !idRE.MatchString(def) {
				continue
			}
			def = idRE.ReplaceAllStringFunc(def, func(v string) string {
				m := idRE.FindStringSubmatch(v)
				idx, _ := strconv.Atoi(m[1])
				return fmt.Sprintf(`localSheetId="%d"`, idx+sheetCount)
			})
			for old, newName := range renamed {
				def = strings.ReplaceAll(def, "'"+old+"'!", "'"+newName+"'!")
				def = strings.ReplaceAll(def, "&apos;"+old+"&apos;!", "&apos;"+newName+"&apos;!")
				def = strings.ReplaceAll(def, ">"+old+"!", ">'"+newName+"'!")
			}
			defs.WriteString(def)
		}
		if strings.Contains(wb, "</definedNames>") {
			wb = strings.Replace(wb, "</definedNames>", defs.String()+"</definedNames>", 1)
		}
		parts["xl/workbook.xml"] = []byte(wb)
		parts["xl/_rels/workbook.xml.rels"] = []byte(strings.Replace(string(parts["xl/_rels/workbook.xml.rels"]), "</Relationships>", relXML.String()+"</Relationships>", 1))
		ct := string(parts["[Content_Types].xml"])
		for _, override := range overrideRE.FindAllString(string(source["[Content_Types].xml"]), -1) {
			m := regexp.MustCompile(`PartName="/([^\"]+)"`).FindStringSubmatch(override)
			if len(m) < 2 {
				continue
			}
			if _, ok := parts[prefix+m[1]]; !ok {
				continue
			}
			ct = strings.Replace(ct, "</Types>", strings.Replace(override, `PartName="/`, `PartName="/`+prefix, 1)+"</Types>", 1)
		}
		parts["[Content_Types].xml"] = []byte(ct)
		sheetCount += len(book.Sheets)
	}
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	names := []string{}
	for name := range parts {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		w, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: time.Now().UTC()})
		if err != nil {
			return nil, err
		}
		if _, err = w.Write(parts[name]); err != nil {
			return nil, err
		}
	}
	if err = z.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

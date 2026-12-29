package report

import (
	"bytes"
	"fmt"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"sort"
	"strings"
	"sync"
)

type reportChartDefinition struct {
	key, title, unit string
	keys, labels     []string
}

var reportChartDefinitions = []reportChartDefinition{
	{"substrate_cover", "底質覆蓋率", "%", []string{"line_HC", "line_SC", "line_RKC", "line_NIA", "line_SP", "line_RC", "line_RB", "line_SD", "line_SI", "line_OT"}, substrateCodes},
	{"coral_morphology", "硬珊瑚型態佔比", "%", []string{"line_HC-a", "line_HC-b", "line_HC-c"}, []string{"A 空隙型", "B 葉片型", "C 堅實型"}},
	{"fish_density", "指標性魚類族群密度", "隻／100 m²", fishSummaryKeys, []string{"蝶魚", "石鱸", "笛鯛", "老鼠斑", "石斑 ≥30 cm", "石斑 <30 cm", "蘇眉", "隆頭鸚哥", "鸚哥 ≥20 cm", "裸胸鯙"}},
	{"fish_size", "魚類尺寸分布", "隻／100 m²", fishSizeKeys, []string{"蝶魚 ≥5", "蝶魚 <5", "石鱸", "石鱸幼魚", "笛鯛 ≥20", "笛鯛 <20", "鸚哥 ≥20", "鸚哥 <20", "石斑 ≥30", "石斑 <30"}},
	{"grouper_size", "石斑魚尺寸分布", "隻／100 m²", []string{"grouper_small", "grouper_30_40", "grouper_40_50", "grouper_50_60", "grouper_60"}, []string{"<30 cm", "30–40 cm", "40–50 cm", "50–60 cm", ">60 cm"}},
	{"invert_density", "指標性無脊椎族群密度", "隻／100 m²", invertSummaryKeys, []string{"清潔蝦", "魔鬼海膽", "刺棘海膽", "鉛筆海膽", "馬糞海膽", "海參", "棘冠海星", "硨磲貝", "大法螺", "龍蝦"}},
	{"clam_size", "硨磲貝尺寸分布", "隻／100 m²", []string{"clam_small", "clam_10_20", "clam_20_30", "clam_30_40", "clam_40_50", "clam_50"}, []string{"<10 cm", "10–20 cm", "20–30 cm", "30–40 cm", "40–50 cm", ">50 cm"}},
	{"impact_level", "環境衝擊程度", "級（0–3）", []string{"anchor_level", "dynamite_level", "damage_other_level", "fishnet_level", "trash_level"}, []string{"船／錨損害", "炸藥損害", "其他損害", "漁網垃圾", "一般垃圾"}},
}

type rasterSeries struct {
	label          string
	values, errors []*float64
}
type rasterChart struct {
	title, unit string
	categories  []string
	series      []rasterSeries
	history     bool
}

var reportFont struct {
	once sync.Once
	face *opentype.Font
	err  error
}

func pngChartFont() (*opentype.Font, error) {
	reportFont.once.Do(func() {
		paths := []string{os.Getenv("REEF_REPORT_FONT"), "/usr/share/fonts/noto/NotoSansCJK-Regular.ttc", "/usr/share/fonts/noto-cjk/NotoSansCJK-Regular.ttc", "/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc", "/System/Library/Fonts/Supplemental/Arial Unicode.ttf"}
		for _, path := range paths {
			if path == "" {
				continue
			}
			data, e := os.ReadFile(path)
			if e != nil {
				continue
			}
			collection, e := opentype.ParseCollection(data)
			if e != nil {
				continue
			}
			reportFont.face, e = collection.Font(0)
			if e == nil {
				return
			}
		}
		reportFont.err = fmt.Errorf("缺少圖表中文字型，請安裝 Noto Sans CJK 或設定 REEF_REPORT_FONT")
	})
	return reportFont.face, reportFont.err
}
func chartStat(d *eventData, key string) (*float64, *float64) {
	_, mean, _, se := d.summary(key)
	var m, e *float64
	if v, ok := mean.(float64); ok {
		m = &v
	}
	if v, ok := se.(float64); ok {
		e = &v
	}
	return m, e
}
func (c rasterChart) hasData() bool {
	for _, s := range c.series {
		for _, v := range s.values {
			if v != nil {
				return true
			}
		}
	}
	return false
}
func reportPNGs(selected, history []*eventData, write func(string, []byte) error) error {
	emit := func(name string, c rasterChart) error {
		if !c.hasData() {
			return nil
		}
		raw, err := renderChartPNG(c)
		if err != nil {
			return err
		}
		return write("Charts/"+name+".png", raw)
	}
	for start := 0; start < len(selected); start += 2 {
		end := start + 2
		if end > len(selected) {
			end = len(selected)
		}
		for _, def := range reportChartDefinitions {
			c := rasterChart{title: def.title, unit: def.unit, categories: def.labels}
			for _, d := range selected[start:end] {
				series := rasterSeries{label: comparisonLabel(d)}
				for _, key := range def.keys {
					m, se := chartStat(d, key)
					series.values = append(series.values, m)
					series.errors = append(series.errors, se)
				}
				c.series = append(c.series, series)
			}
			if err := emit(fmt.Sprintf("comparison_%02d_%s", start/2+1, def.key), c); err != nil {
				return err
			}
		}
	}
	groups := map[reportSeriesGroup]map[string]*eventData{}
	for _, d := range selected {
		groups[reportGroup(d)] = map[string]*eventData{}
	}
	for _, d := range history {
		if entries, ok := groups[reportGroup(d)]; ok {
			entries[d.detail.Event.EventID] = d
		}
	}
	for _, d := range selected {
		groups[reportGroup(d)][d.detail.Event.EventID] = d
	}
	ordered := []reportSeriesGroup{}
	for g := range groups {
		ordered = append(ordered, g)
	}
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].site != ordered[j].site {
			return ordered[i].site < ordered[j].site
		}
		return ordered[i].depth < ordered[j].depth
	})
	defs := []reportChartDefinition{reportChartDefinitions[0], {"live_coral_history", "歷年活珊瑚覆蓋率", "%", []string{"line_live_coral"}, []string{"HC＋SC"}}, reportChartDefinitions[2], reportChartDefinitions[5], reportChartDefinitions[7]}
	for _, g := range ordered {
		data := []*eventData{}
		for _, d := range groups[g] {
			data = append(data, d)
		}
		sort.Slice(data, func(i, j int) bool {
			return data[i].detail.Event.SurveyDate+data[i].detail.Event.EventTime < data[j].detail.Event.SurveyDate+data[j].detail.Event.EventTime
		})
		for _, def := range defs {
			c := rasterChart{title: g.label() + " · 歷年" + strings.TrimPrefix(def.title, "歷年"), unit: def.unit, history: true}
			for _, d := range data {
				c.categories = append(c.categories, d.detail.Event.SurveyDate+" "+d.detail.Event.EventTime)
			}
			for i, key := range def.keys {
				series := rasterSeries{label: def.labels[i]}
				for _, d := range data {
					m, se := chartStat(d, key)
					series.values = append(series.values, m)
					series.errors = append(series.errors, se)
				}
				c.series = append(c.series, series)
			}
			if err := emit(fmt.Sprintf("history_%d_%gm_%s", g.site, g.depth, def.key), c); err != nil {
				return err
			}
		}
	}
	return nil
}

func renderChartPNG(c rasterChart) ([]byte, error) {
	f, err := pngChartFont()
	if err != nil {
		return nil, err
	}
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: 18, DPI: 96, Hinting: font.HintingFull})
	if err != nil {
		return nil, err
	}
	defer face.Close()
	titleFace, err := opentype.NewFace(f, &opentype.FaceOptions{Size: 24, DPI: 96, Hinting: font.HintingFull})
	if err != nil {
		return nil, err
	}
	defer titleFace.Close()
	width, height := 1600, 900+len(c.series)*30
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	ink := color.RGBA{30, 48, 50, 255}
	grid := color.RGBA{210, 220, 220, 255}
	palette := []color.RGBA{{35, 112, 121, 255}, {213, 113, 59, 255}, {101, 135, 61, 255}, {141, 91, 157, 255}, {48, 120, 195, 255}, {185, 66, 79, 255}, {150, 127, 41, 255}, {109, 112, 116, 255}, {200, 95, 155, 255}, {61, 158, 143, 255}}
	text := func(x, y int, s string, large bool) {
		ff := face
		if large {
			ff = titleFace
		}
		drawer := font.Drawer{Dst: img, Src: image.NewUniform(ink), Face: ff, Dot: fixed.P(x, y)}
		drawer.DrawString(s)
	}
	line := func(x1, y1, x2, y2 int, col color.RGBA) {
		dx, dy := x2-x1, y2-y1
		steps := int(math.Max(math.Abs(float64(dx)), math.Abs(float64(dy))))
		if steps == 0 {
			steps = 1
		}
		for i := 0; i <= steps; i++ {
			x := x1 + dx*i/steps
			y := y1 + dy*i/steps
			draw.Draw(img, image.Rect(x-1, y-1, x+2, y+2), image.NewUniform(col), image.Point{}, draw.Src)
		}
	}
	text(80, 55, c.title, true)
	text(80, 95, "平均值 ± SE · "+c.unit, false)
	left, right, top, bottom := 100, 1540, 135, 665
	maximum := 0.0
	for _, s := range c.series {
		for i, v := range s.values {
			if v != nil {
				n := *v
				if i < len(s.errors) && s.errors[i] != nil {
					n += *s.errors[i]
				}
				maximum = math.Max(maximum, n)
			}
		}
	}
	if maximum == 0 {
		maximum = 1
	}
	maximum = math.Ceil(maximum*1.1*10) / 10
	if c.unit == "級（0–3）" {
		maximum = 3
	}
	y := func(v float64) int { return bottom - int(v/maximum*float64(bottom-top)) }
	for i := 0; i <= 5; i++ {
		v := maximum * float64(i) / 5
		yy := y(v)
		line(left, yy, right, yy, grid)
		text(15, yy+7, fmt.Sprintf("%.3g", v), false)
	}
	count := len(c.categories)
	if count == 0 {
		return nil, fmt.Errorf("圖表沒有分類")
	}
	step := float64(right-left) / float64(count)
	for i, label := range c.categories {
		if c.history && i%int(math.Max(1, math.Ceil(float64(count)/9))) != 0 && i != count-1 {
			continue
		}
		x := left + int((float64(i)+0.5)*step)
		words := strings.SplitN(label, " ", 2)
		text(x-40, bottom+40, words[0], false)
		if len(words) > 1 {
			text(x-40, bottom+70, words[1], false)
		}
	}
	for j, s := range c.series {
		col := palette[j%len(palette)]
		previousX, previousY, hasPrevious := 0, 0, false
		for i, v := range s.values {
			if v == nil {
				hasPrevious = false
				continue
			}
			center := left + int((float64(i)+0.5)*step)
			x := center
			yy := y(*v)
			if c.history {
				if hasPrevious {
					line(previousX, previousY, x, yy, col)
				}
				draw.Draw(img, image.Rect(x-3, yy-3, x+4, yy+4), image.NewUniform(col), image.Point{}, draw.Src)
				previousX, previousY, hasPrevious = x, yy, true
			} else {
				barWidth := math.Min(55, step*0.8/float64(len(c.series)))
				x = center + int((float64(j)-float64(len(c.series)-1)/2)*barWidth)
				draw.Draw(img, image.Rect(x-int(barWidth/2)+2, yy, x+int(barWidth/2)-2, bottom), image.NewUniform(col), image.Point{}, draw.Src)
				if *v == 0 {
					line(x-5, bottom, x+5, bottom, col)
				}
			}
			if i < len(s.errors) && s.errors[i] != nil {
				hi, lo := y(*v+*s.errors[i]), y(math.Max(0, *v-*s.errors[i]))
				line(x, hi, x, lo, ink)
				line(x-5, hi, x+5, hi, ink)
				line(x-5, lo, x+5, lo, ink)
			}
		}
		yy := 790 + j*30
		draw.Draw(img, image.Rect(90, yy-16, 113, yy+2), image.NewUniform(col), image.Point{}, draw.Src)
		label := s.label
		if len([]rune(label)) > 90 {
			label = string([]rune(label)[:90]) + "…"
		}
		text(125, yy, label, false)
	}
	text(80, height-28, "空白表示未調查／無法計算；有效 0 保留。資料依樣點、深度與氣瓶分開計算。", false)
	var out bytes.Buffer
	if err = png.Encode(&out, img); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

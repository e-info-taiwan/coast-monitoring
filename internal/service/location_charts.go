package service

type ReefLocation struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	SiteCount int    `json:"site_count"`
	Version   string `json:"version"`
}
type LocationChartIndicator struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}
type LocationChart struct {
	Key          string                   `json:"chart_key"`
	Title        string                   `json:"title"`
	Period       string                   `json:"period"`
	Unit         string                   `json:"unit"`
	UnitLabel    string                   `json:"unit_label"`
	RenderType   string                   `json:"render_type"`
	Visible      bool                     `json:"is_visible"`
	Version      string                   `json:"version"`
	Indicators   []LocationChartIndicator `json:"indicators"`
	Series       []PublicReefSeries       `json:"series"`
	Availability bool                     `json:"availability"`
}
type LocationDisplay struct {
	Location ReefLocation    `json:"location"`
	Sites    []ReefDataSite  `json:"sites"`
	Charts   []LocationChart `json:"charts"`
	Years    []int           `json:"years"`
	Year     *int            `json:"year"`
}
type LocationChartSettingInput struct {
	ChartKey string `json:"chart_key"`
	Visible  bool   `json:"is_visible"`
	Version  string `json:"version"`
}

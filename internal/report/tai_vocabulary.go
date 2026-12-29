package report

import (
	"coast-monitoring/internal/service"
	_ "embed"
	"encoding/json"
	"fmt"
)

// Vocabulary only, extracted from the customer's 2026-12-16 exchange files.
// No personal names or survey values are embedded.
//
//go:embed tai-taxonomy.json
var taxonomyJSON []byte

//go:embed tai-administration.json
var administrationJSON []byte
var taiTaxonomy = func() map[string][5]string {
	var m map[string][5]string
	_ = json.Unmarshal(taxonomyJSON, &m)
	return m
}()
var taiAdministration = func() map[string][2]string {
	var m map[string][2]string
	_ = json.Unmarshal(administrationJSON, &m)
	return m
}()

func exchangeID(e service.ReefDataEvent) (string, error) {
	id, err := service.ReefEventID(e.SiteCode, e.SurveyDate, e.EventTime, e.DepthM)
	if err != nil {
		return "", fmt.Errorf("%w: 樣點 %s、日期 %s、氣瓶 %s：%v", service.ErrValidation, e.SiteName, e.SurveyDate, e.EventID, err)
	}
	return id, nil
}

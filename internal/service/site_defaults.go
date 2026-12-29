package service

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Public field allowlist: personal names, email and credentials cannot enter
// the public snapshot through an arbitrary JSON object.
type SiteDefaults struct {
	Country                        string   `json:"country,omitempty"`
	Orientation                    string   `json:"orientation,omitempty"`
	DistanceShoreM                 *float64 `json:"distance_shore_m,omitempty"`
	DistanceRiverKM                *float64 `json:"distance_river_km,omitempty"`
	RiverMouthWidth                string   `json:"river_mouth_width,omitempty"`
	PopulationDistanceKM           *float64 `json:"population_distance_km,omitempty"`
	PopulationThousands            *float64 `json:"population_thousands,omitempty"`
	BestReef                       *bool    `json:"best_reef,omitempty"`
	SiteChoice                     []string `json:"site_choice,omitempty"`
	SiteChoiceOther                string   `json:"site_choice_other,omitempty"`
	Shelter                        string   `json:"shelter,omitempty"`
	HumanImpact                    string   `json:"human_impact,omitempty"`
	Silt                           string   `json:"silt,omitempty"`
	DynamiteFishing                string   `json:"dynamite_fishing,omitempty"`
	PoisonFishing                  string   `json:"poison_fishing,omitempty"`
	AquariumFishing                string   `json:"aquarium_fishing,omitempty"`
	FoodInvertebrateCollection     string   `json:"food_invertebrate_collection,omitempty"`
	SouvenirInvertebrateCollection string   `json:"souvenir_invertebrate_collection,omitempty"`
	Tourism                        string   `json:"tourism,omitempty"`
	Sewage                         string   `json:"sewage,omitempty"`
	IndustrialPollution            string   `json:"industrial_pollution,omitempty"`
	CommercialFishing              string   `json:"commercial_fishing,omitempty"`
	LiveFishTrade                  string   `json:"live_fish_trade,omitempty"`
	RecreationalFishing            string   `json:"recreational_fishing,omitempty"`
	Yachts                         string   `json:"yachts,omitempty"`
	OtherImpact                    string   `json:"other_impact,omitempty"`
	Protected                      *bool    `json:"protected,omitempty"`
	ProtectionEnforced             *bool    `json:"protection_enforced,omitempty"`
	Poaching                       string   `json:"poaching,omitempty"`
	ProhibitedActivities           []string `json:"prohibited_activities,omitempty"`
	ProhibitedOther                string   `json:"prohibited_other,omitempty"`
	Sponsors                       string   `json:"sponsors,omitempty"`
}

func (s SiteDefaults) Validate() error {
	bad := func(field string) error { return fmt.Errorf("%w: 場址預設欄位 %s 無效", ErrValidation, field) }
	allowed := func(v string, options ...string) bool {
		if v == "" {
			return true
		}
		for _, o := range options {
			if v == o {
				return true
			}
		}
		return false
	}
	if !allowed(s.Orientation, "N-S", "E-W", "NE-SW", "SE-NW") {
		return bad("orientation")
	}
	if !allowed(s.Shelter, "Always", "Sometimes", "Exposed") {
		return bad("shelter")
	}
	if !allowed(s.Silt, "Never", "Occasionally", "Often", "Always") {
		return bad("silt")
	}
	if !allowed(s.Yachts, "None", "Few(1-2)", "Med(3-5)", "Many(>5)") {
		return bad("yachts")
	}
	if !allowed(s.Poaching, "None", "Low(<1/month)", "Med(>1/month and <1/week)", "High(1+/week)") {
		return bad("poaching")
	}
	for _, v := range []string{s.HumanImpact, s.DynamiteFishing, s.PoisonFishing, s.AquariumFishing, s.FoodInvertebrateCollection, s.SouvenirInvertebrateCollection, s.Tourism, s.Sewage, s.IndustrialPollution, s.CommercialFishing, s.LiveFishTrade, s.RecreationalFishing} {
		if !allowed(v, "None", "Low", "Med", "High") {
			return bad("human impact")
		}
	}
	for _, v := range []*float64{s.DistanceShoreM, s.DistanceRiverKM, s.PopulationDistanceKM, s.PopulationThousands} {
		if v != nil && (!finite(*v) || *v < 0) {
			return bad("distance/population")
		}
	}
	for _, v := range s.SiteChoice {
		if !allowed(v, "MPA", "Impacted", "Dive Site", "Research", "Other") {
			return bad("site_choice")
		}
	}
	for _, v := range s.ProhibitedActivities {
		if !allowed(v, "Spearfishing", "Anchoring", "Commerial fishing", "Diving", "Recreational fishing", "Invertebrate/shell collecting", "Other(Please specify)") {
			return bad("prohibited_activities")
		}
	}
	raw, _ := json.Marshal(s)
	if len(raw) > 16000 {
		return bad("text length")
	}
	return nil
}
func (m ReefCheckEntryMetadata) ValidateObservationInfo(required bool) error {
	bad := func(s string) error { return fmt.Errorf("%w: %s", ErrValidation, s) }
	if required || m.EndTime != "" {
		if _, e := time.Parse("15:04", m.EndTime); e != nil || len(m.EndTime) != 5 {
			return bad("請填寫調查結束時間（HH:MM）")
		}
	}
	if required && m.DestructiveStorm == nil {
		return bad("請選擇是否發生重大破壞性風暴")
	}
	if m.DestructiveStorm != nil && *m.DestructiveStorm && strings.TrimSpace(m.LastStorm) == "" {
		return bad("有重大風暴時請填上次發生時間")
	}
	if m.SiteSnapshot != nil {
		return m.SiteSnapshot.Validate()
	}
	return nil
}

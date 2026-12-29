package main

import (
	"coast-monitoring/internal/service"
	"fmt"
	"strconv"
	"strings"
)

func importPointHealth(row map[string]string, code, layer string) (*string, *bool, *bool, error) {
	boolean := func(key string) (*bool, error) {
		raw := strings.TrimSpace(row[key])
		if raw == "" || strings.EqualFold(raw, "null") {
			return nil, nil
		}
		v, err := strconv.ParseBool(raw)
		if err != nil {
			return nil, fmt.Errorf("invalid %s %q", key, raw)
		}
		return &v, nil
	}
	bleached, err := boolean("is_bleached")
	if err != nil {
		return nil, nil, nil, err
	}
	disease, err := boolean("disease_status")
	if err != nil {
		return nil, nil, nil, err
	}
	var health *string
	raw := strings.TrimSpace(row["health_status"])
	if raw != "" && !strings.EqualFold(raw, "null") {
		if raw != "bleached" && raw != "not_bleached" {
			return nil, nil, nil, fmt.Errorf("invalid health_status %q", raw)
		}
		health = &raw
		b := raw == "bleached"
		if bleached != nil && *bleached != b {
			return nil, nil, nil, fmt.Errorf("health_status contradicts is_bleached")
		}
		bleached = &b
	} else if bleached != nil {
		raw = "not_bleached"
		if *bleached {
			raw = "bleached"
		}
		health = &raw
	}
	if (health != nil || disease != nil) && (layer != "surface" || !service.IsCoralPoint(code)) {
		return nil, nil, nil, fmt.Errorf("non-coral point %s cannot carry health/disease status", code)
	}
	return health, bleached, disease, nil
}

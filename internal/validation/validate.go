// Package validation checks config values and reference integrity.
package validation

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"github.com/dyl-05/configc/internal/model"
	"github.com/dyl-05/configc/internal/store"
)

// ErrInvalid indicates a config payload failed validation.
var ErrInvalid = errors.New("invalid config payload")

// ValidateValue checks that a raw value matches the declared kind.
func ValidateValue(kind, value string) error {
	switch strings.TrimSpace(kind) {
	case "int":
		if _, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64); err != nil {
			return ErrInvalid
		}
	case "bool":
		if _, err := strconv.ParseBool(strings.TrimSpace(value)); err != nil {
			return ErrInvalid
		}
	case "json":
		var probe any
		if err := json.Unmarshal([]byte(value), &probe); err != nil {
			return ErrInvalid
		}
	case "text":
		if strings.TrimSpace(value) == "" {
			return ErrInvalid
		}
	default:
		return ErrInvalid
	}
	return nil
}

// ValidateRefs verifies every referenced config exists in the store.
func ValidateRefs(refs []string, st *store.ConfigStore) error {
	for _, ref := range refs {
		if strings.TrimSpace(ref) == "" {
			return ErrInvalid
		}
		if !st.Exists(ref) {
			return ErrInvalid
		}
	}
	return nil
}

// ValidateItem checks a full item payload before persistence.
func ValidateItem(item *model.ConfigItem, st *store.ConfigStore) error {
	if item == nil || strings.TrimSpace(item.Name) == "" {
		return ErrInvalid
	}
	if err := ValidateValue(item.Kind, item.Value); err != nil {
		return err
	}
	if err := ValidateRefs(item.Refs, st); err != nil {
		return err
	}
	return nil
}

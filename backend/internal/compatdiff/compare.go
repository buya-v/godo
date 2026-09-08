// Package compatdiff defines the stable observation format used to compare
// behavior from the pinned Odoo reference with godo.
package compatdiff

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
)

// Observation is the result of one compatibility scenario.
type Observation struct {
	Scenario    string                 `json:"scenario"`
	Capability  string                 `json:"capability"`
	Operation   string                 `json:"operation"`
	Result      interface{}            `json:"result,omitempty"`
	Error       *ObservedError         `json:"error,omitempty"`
	SideEffects []SideEffect           `json:"side_effects,omitempty"`
	Metadata    map[string]interface{} `json:"metadata,omitempty"`
}

// ObservedError is a portable error representation. Message is optional
// because implementations may format equivalent errors differently.
type ObservedError struct {
	Category string `json:"category"`
	Code     string `json:"code,omitempty"`
	Message  string `json:"message,omitempty"`
}

// SideEffect describes a record mutation or externally visible event.
type SideEffect struct {
	Kind   string                 `json:"kind"`
	Model  string                 `json:"model,omitempty"`
	Values map[string]interface{} `json:"values,omitempty"`
}

// Options controls fields that are intentionally ignored for a scenario.
type Options struct {
	IgnoreErrorMessage bool
	IgnoreMetadataKeys []string
}

// Compare returns nil when two observations are behaviorally equivalent
// under opts. Inputs are normalized without mutating the caller's values.
func Compare(reference, candidate Observation, opts Options) error {
	left := normalize(reference, opts)
	right := normalize(candidate, opts)
	if reflect.DeepEqual(left, right) {
		return nil
	}

	leftJSON, _ := json.MarshalIndent(left, "", "  ")
	rightJSON, _ := json.MarshalIndent(right, "", "  ")
	return fmt.Errorf("compatibility mismatch for %s:\nreference:\n%s\ncandidate:\n%s", reference.Scenario, leftJSON, rightJSON)
}

func normalize(observation Observation, opts Options) Observation {
	copy := observation
	copy.Result = normalizeValue(observation.Result)
	copy.Metadata = cloneMap(observation.Metadata)
	for _, key := range opts.IgnoreMetadataKeys {
		delete(copy.Metadata, key)
	}
	if len(copy.Metadata) == 0 {
		copy.Metadata = nil
	}
	if observation.Error != nil {
		errCopy := *observation.Error
		if opts.IgnoreErrorMessage {
			errCopy.Message = ""
		}
		copy.Error = &errCopy
	}
	copy.SideEffects = append([]SideEffect(nil), observation.SideEffects...)
	for index := range copy.SideEffects {
		copy.SideEffects[index].Values = cloneMap(copy.SideEffects[index].Values)
	}
	sort.SliceStable(copy.SideEffects, func(i, j int) bool {
		left, _ := json.Marshal(copy.SideEffects[i])
		right, _ := json.Marshal(copy.SideEffects[j])
		return bytes.Compare(left, right) < 0
	})
	return copy
}

func normalizeValue(value interface{}) interface{} {
	switch typed := value.(type) {
	case map[string]interface{}:
		return cloneMap(typed)
	case []interface{}:
		result := make([]interface{}, len(typed))
		for index, item := range typed {
			result[index] = normalizeValue(item)
		}
		return result
	default:
		return value
	}
}

func cloneMap(source map[string]interface{}) map[string]interface{} {
	if source == nil {
		return nil
	}
	result := make(map[string]interface{}, len(source))
	for key, value := range source {
		result[key] = normalizeValue(value)
	}
	return result
}

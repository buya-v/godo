package recordset

import (
	"fmt"
)

// RecordSet represents a set of records
type RecordSet struct {
	model string
	ids   []int64
	env   interface{} // Environment
}

// New creates a new empty recordset
func New(model string, env interface{}) *RecordSet {
	return &RecordSet{
		model: model,
		ids:   []int64{},
		env:   env,
	}
}

// Browse creates a recordset from IDs
func Browse(model string, ids []int64, env interface{}) *RecordSet {
	owned := append([]int64(nil), ids...)
	return &RecordSet{
		model: model,
		ids:   owned,
		env:   env,
	}
}

// Model returns the model name
func (rs *RecordSet) Model() string {
	return rs.model
}

// IDs returns the record IDs
func (rs *RecordSet) IDs() []int64 {
	return append([]int64(nil), rs.ids...)
}

// Len returns the number of records
func (rs *RecordSet) Len() int {
	return len(rs.ids)
}

// IsEmpty returns whether the recordset is empty
func (rs *RecordSet) IsEmpty() bool {
	return len(rs.ids) == 0
}

// First returns the first record ID
func (rs *RecordSet) First() int64 {
	if len(rs.ids) > 0 {
		return rs.ids[0]
	}
	return 0
}

// Last returns the last record ID
func (rs *RecordSet) Last() int64 {
	if len(rs.ids) > 0 {
		return rs.ids[len(rs.ids)-1]
	}
	return 0
}

// EnsureOne returns the sole record ID and errors unless the recordset has
// exactly one record, matching Odoo's ensure_one contract.
func (rs *RecordSet) EnsureOne() (int64, error) {
	if len(rs.ids) != 1 {
		return 0, fmt.Errorf("expected singleton: %s contains %d records", rs.model, len(rs.ids))
	}
	return rs.ids[0], nil
}

// Filter filters the recordset
func (rs *RecordSet) Filter(fn func(id int64) bool) *RecordSet {
	var filtered []int64
	for _, id := range rs.ids {
		if fn(id) {
			filtered = append(filtered, id)
		}
	}
	return &RecordSet{
		model: rs.model,
		ids:   filtered,
		env:   rs.env,
	}
}

// Concat concatenates another recordset.
// Returns the original recordset unchanged if models don't match.
func (rs *RecordSet) Concat(other *RecordSet) *RecordSet {
	if other.model != rs.model {
		return Browse(rs.model, rs.ids, rs.env)
	}

	// Merge IDs, avoiding duplicates
	idMap := make(map[int64]bool)
	merged := append([]int64(nil), rs.ids...)
	for _, id := range rs.ids {
		idMap[id] = true
	}
	for _, id := range other.ids {
		if !idMap[id] {
			merged = append(merged, id)
			idMap[id] = true
		}
	}
	return Browse(rs.model, merged, rs.env)
}

// ConcatSafe concatenates another recordset with error handling.
// Returns an error if the recordsets have different models.
func (rs *RecordSet) ConcatSafe(other *RecordSet) (*RecordSet, error) {
	if other.model != rs.model {
		return nil, fmt.Errorf("cannot concatenate recordsets of different models: %s and %s", rs.model, other.model)
	}

	// Merge IDs, avoiding duplicates
	idMap := make(map[int64]bool)
	for _, id := range rs.ids {
		idMap[id] = true
	}
	for _, id := range other.ids {
		if !idMap[id] {
			rs.ids = append(rs.ids, id)
		}
	}

	return rs.Concat(other), nil
}

// Subtract removes records from another recordset
func (rs *RecordSet) Subtract(other *RecordSet) *RecordSet {
	if other.model != rs.model {
		return rs
	}

	otherMap := make(map[int64]bool)
	for _, id := range other.ids {
		otherMap[id] = true
	}

	var filtered []int64
	for _, id := range rs.ids {
		if !otherMap[id] {
			filtered = append(filtered, id)
		}
	}

	return &RecordSet{
		model: rs.model,
		ids:   filtered,
		env:   rs.env,
	}
}

// Intersect returns the intersection of two recordsets
func (rs *RecordSet) Intersect(other *RecordSet) *RecordSet {
	if other.model != rs.model {
		return New(rs.model, rs.env)
	}

	otherMap := make(map[int64]bool)
	for _, id := range other.ids {
		otherMap[id] = true
	}

	var intersected []int64
	for _, id := range rs.ids {
		if otherMap[id] {
			intersected = append(intersected, id)
		}
	}

	return &RecordSet{
		model: rs.model,
		ids:   intersected,
		env:   rs.env,
	}
}

// Exists checks if a record exists in the recordset
func (rs *RecordSet) Exists(id int64) bool {
	for _, rid := range rs.ids {
		if rid == id {
			return true
		}
	}
	return false
}

// String returns a string representation
func (rs *RecordSet) String() string {
	return fmt.Sprintf("%s(%d)", rs.model, len(rs.ids))
}

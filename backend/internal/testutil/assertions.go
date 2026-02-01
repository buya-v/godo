package testutil

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/db"
)

// AssertionHelper provides assertion helpers for tests
type AssertionHelper struct {
	T *testing.T
}

// NewAssertionHelper creates a new assertion helper
func NewAssertionHelper(t *testing.T) *AssertionHelper {
	return &AssertionHelper{T: t}
}

// Equal asserts two values are equal
func (ah *AssertionHelper) Equal(expected, actual interface{}, msgAndArgs ...interface{}) bool {
	ah.T.Helper()
	if !reflect.DeepEqual(expected, actual) {
		ah.T.Errorf("Not equal: \n"+
			"expected: %v\n"+
			"actual  : %v\n"+
			"%s", expected, actual, formatMsgAndArgs(msgAndArgs...))
		return false
	}
	return true
}

// NotEqual asserts two values are not equal
func (ah *AssertionHelper) NotEqual(expected, actual interface{}, msgAndArgs ...interface{}) bool {
	ah.T.Helper()
	if reflect.DeepEqual(expected, actual) {
		ah.T.Errorf("Should not be equal: %v\n%s", expected, formatMsgAndArgs(msgAndArgs...))
		return false
	}
	return true
}

// Nil asserts a value is nil
func (ah *AssertionHelper) Nil(value interface{}, msgAndArgs ...interface{}) bool {
	ah.T.Helper()
	if !isNil(value) {
		ah.T.Errorf("Expected nil, but got: %v\n%s", value, formatMsgAndArgs(msgAndArgs...))
		return false
	}
	return true
}

// NotNil asserts a value is not nil
func (ah *AssertionHelper) NotNil(value interface{}, msgAndArgs ...interface{}) bool {
	ah.T.Helper()
	if isNil(value) {
		ah.T.Errorf("Expected value not to be nil\n%s", formatMsgAndArgs(msgAndArgs...))
		return false
	}
	return true
}

// True asserts a value is true
func (ah *AssertionHelper) True(value bool, msgAndArgs ...interface{}) bool {
	ah.T.Helper()
	if !value {
		ah.T.Errorf("Should be true\n%s", formatMsgAndArgs(msgAndArgs...))
		return false
	}
	return true
}

// False asserts a value is false
func (ah *AssertionHelper) False(value bool, msgAndArgs ...interface{}) bool {
	ah.T.Helper()
	if value {
		ah.T.Errorf("Should be false\n%s", formatMsgAndArgs(msgAndArgs...))
		return false
	}
	return true
}

// NoError asserts there is no error
func (ah *AssertionHelper) NoError(err error, msgAndArgs ...interface{}) bool {
	ah.T.Helper()
	if err != nil {
		ah.T.Errorf("Received unexpected error: %v\n%s", err, formatMsgAndArgs(msgAndArgs...))
		return false
	}
	return true
}

// Error asserts there is an error
func (ah *AssertionHelper) Error(err error, msgAndArgs ...interface{}) bool {
	ah.T.Helper()
	if err == nil {
		ah.T.Errorf("Expected an error but got nil\n%s", formatMsgAndArgs(msgAndArgs...))
		return false
	}
	return true
}

// ErrorContains asserts an error contains a substring
func (ah *AssertionHelper) ErrorContains(err error, substr string, msgAndArgs ...interface{}) bool {
	ah.T.Helper()
	if err == nil {
		ah.T.Errorf("Expected an error but got nil\n%s", formatMsgAndArgs(msgAndArgs...))
		return false
	}
	if !strings.Contains(err.Error(), substr) {
		ah.T.Errorf("Error message should contain '%s', but was: %s\n%s", substr, err.Error(), formatMsgAndArgs(msgAndArgs...))
		return false
	}
	return true
}

// Contains asserts a string contains a substring
func (ah *AssertionHelper) Contains(s, substr string, msgAndArgs ...interface{}) bool {
	ah.T.Helper()
	if !strings.Contains(s, substr) {
		ah.T.Errorf("'%s' should contain '%s'\n%s", s, substr, formatMsgAndArgs(msgAndArgs...))
		return false
	}
	return true
}

// NotContains asserts a string does not contain a substring
func (ah *AssertionHelper) NotContains(s, substr string, msgAndArgs ...interface{}) bool {
	ah.T.Helper()
	if strings.Contains(s, substr) {
		ah.T.Errorf("'%s' should not contain '%s'\n%s", s, substr, formatMsgAndArgs(msgAndArgs...))
		return false
	}
	return true
}

// Len asserts a collection has a specific length
func (ah *AssertionHelper) Len(collection interface{}, length int, msgAndArgs ...interface{}) bool {
	ah.T.Helper()
	v := reflect.ValueOf(collection)
	if v.Kind() != reflect.Slice && v.Kind() != reflect.Array && v.Kind() != reflect.Map && v.Kind() != reflect.String {
		ah.T.Errorf("Cannot get length of %T\n%s", collection, formatMsgAndArgs(msgAndArgs...))
		return false
	}
	if v.Len() != length {
		ah.T.Errorf("Expected length %d, but got %d\n%s", length, v.Len(), formatMsgAndArgs(msgAndArgs...))
		return false
	}
	return true
}

// Empty asserts a collection is empty
func (ah *AssertionHelper) Empty(collection interface{}, msgAndArgs ...interface{}) bool {
	ah.T.Helper()
	v := reflect.ValueOf(collection)
	if v.Kind() != reflect.Slice && v.Kind() != reflect.Array && v.Kind() != reflect.Map && v.Kind() != reflect.String {
		ah.T.Errorf("Cannot check if %T is empty\n%s", collection, formatMsgAndArgs(msgAndArgs...))
		return false
	}
	if v.Len() != 0 {
		ah.T.Errorf("Expected empty, but got %d elements\n%s", v.Len(), formatMsgAndArgs(msgAndArgs...))
		return false
	}
	return true
}

// NotEmpty asserts a collection is not empty
func (ah *AssertionHelper) NotEmpty(collection interface{}, msgAndArgs ...interface{}) bool {
	ah.T.Helper()
	v := reflect.ValueOf(collection)
	if v.Kind() != reflect.Slice && v.Kind() != reflect.Array && v.Kind() != reflect.Map && v.Kind() != reflect.String {
		ah.T.Errorf("Cannot check if %T is empty\n%s", collection, formatMsgAndArgs(msgAndArgs...))
		return false
	}
	if v.Len() == 0 {
		ah.T.Errorf("Expected not empty, but was empty\n%s", formatMsgAndArgs(msgAndArgs...))
		return false
	}
	return true
}

// Greater asserts a > b
func (ah *AssertionHelper) Greater(a, b interface{}, msgAndArgs ...interface{}) bool {
	ah.T.Helper()
	result, err := compare(a, b)
	if err != nil {
		ah.T.Errorf("Cannot compare %T with %T: %v\n%s", a, b, err, formatMsgAndArgs(msgAndArgs...))
		return false
	}
	if result <= 0 {
		ah.T.Errorf("%v should be greater than %v\n%s", a, b, formatMsgAndArgs(msgAndArgs...))
		return false
	}
	return true
}

// GreaterOrEqual asserts a >= b
func (ah *AssertionHelper) GreaterOrEqual(a, b interface{}, msgAndArgs ...interface{}) bool {
	ah.T.Helper()
	result, err := compare(a, b)
	if err != nil {
		ah.T.Errorf("Cannot compare %T with %T: %v\n%s", a, b, err, formatMsgAndArgs(msgAndArgs...))
		return false
	}
	if result < 0 {
		ah.T.Errorf("%v should be greater than or equal to %v\n%s", a, b, formatMsgAndArgs(msgAndArgs...))
		return false
	}
	return true
}

// Less asserts a < b
func (ah *AssertionHelper) Less(a, b interface{}, msgAndArgs ...interface{}) bool {
	ah.T.Helper()
	result, err := compare(a, b)
	if err != nil {
		ah.T.Errorf("Cannot compare %T with %T: %v\n%s", a, b, err, formatMsgAndArgs(msgAndArgs...))
		return false
	}
	if result >= 0 {
		ah.T.Errorf("%v should be less than %v\n%s", a, b, formatMsgAndArgs(msgAndArgs...))
		return false
	}
	return true
}

// LessOrEqual asserts a <= b
func (ah *AssertionHelper) LessOrEqual(a, b interface{}, msgAndArgs ...interface{}) bool {
	ah.T.Helper()
	result, err := compare(a, b)
	if err != nil {
		ah.T.Errorf("Cannot compare %T with %T: %v\n%s", a, b, err, formatMsgAndArgs(msgAndArgs...))
		return false
	}
	if result > 0 {
		ah.T.Errorf("%v should be less than or equal to %v\n%s", a, b, formatMsgAndArgs(msgAndArgs...))
		return false
	}
	return true
}

// InDelta asserts two floats are within delta of each other
func (ah *AssertionHelper) InDelta(expected, actual, delta float64, msgAndArgs ...interface{}) bool {
	ah.T.Helper()
	diff := expected - actual
	if diff < 0 {
		diff = -diff
	}
	if diff > delta {
		ah.T.Errorf("Expected %v to be within %v of %v, but difference was %v\n%s",
			actual, delta, expected, diff, formatMsgAndArgs(msgAndArgs...))
		return false
	}
	return true
}

// Database Assertions

// RecordExists asserts a record exists in the database
func (ah *AssertionHelper) RecordExists(ctx context.Context, pool *db.Pool, table string, id int64, msgAndArgs ...interface{}) bool {
	ah.T.Helper()
	var count int
	err := pool.QueryRow(ctx, fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE id = $1", table), id).Scan(&count)
	if err != nil {
		ah.T.Errorf("Database error: %v\n%s", err, formatMsgAndArgs(msgAndArgs...))
		return false
	}
	if count == 0 {
		ah.T.Errorf("Record with id %d not found in %s\n%s", id, table, formatMsgAndArgs(msgAndArgs...))
		return false
	}
	return true
}

// RecordNotExists asserts a record does not exist in the database
func (ah *AssertionHelper) RecordNotExists(ctx context.Context, pool *db.Pool, table string, id int64, msgAndArgs ...interface{}) bool {
	ah.T.Helper()
	var count int
	err := pool.QueryRow(ctx, fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE id = $1", table), id).Scan(&count)
	if err != nil {
		ah.T.Errorf("Database error: %v\n%s", err, formatMsgAndArgs(msgAndArgs...))
		return false
	}
	if count > 0 {
		ah.T.Errorf("Record with id %d should not exist in %s\n%s", id, table, formatMsgAndArgs(msgAndArgs...))
		return false
	}
	return true
}

// RecordCount asserts the number of records matching a condition
func (ah *AssertionHelper) RecordCount(ctx context.Context, pool *db.Pool, table string, expectedCount int, where string, args ...interface{}) bool {
	ah.T.Helper()
	query := fmt.Sprintf("SELECT COUNT(*) FROM %s", table)
	if where != "" {
		query += " WHERE " + where
	}
	var count int
	err := pool.QueryRow(ctx, query, args...).Scan(&count)
	if err != nil {
		ah.T.Errorf("Database error: %v", err)
		return false
	}
	if count != expectedCount {
		ah.T.Errorf("Expected %d records in %s, but found %d", expectedCount, table, count)
		return false
	}
	return true
}

// FieldEquals asserts a database field equals an expected value
func (ah *AssertionHelper) FieldEquals(ctx context.Context, pool *db.Pool, table string, id int64, field string, expected interface{}, msgAndArgs ...interface{}) bool {
	ah.T.Helper()
	var actual interface{}
	err := pool.QueryRow(ctx, fmt.Sprintf("SELECT %s FROM %s WHERE id = $1", field, table), id).Scan(&actual)
	if err != nil {
		ah.T.Errorf("Database error: %v\n%s", err, formatMsgAndArgs(msgAndArgs...))
		return false
	}
	if !reflect.DeepEqual(actual, expected) {
		ah.T.Errorf("Field %s: expected %v, got %v\n%s", field, expected, actual, formatMsgAndArgs(msgAndArgs...))
		return false
	}
	return true
}

// Timing Assertions

// WithinDuration asserts a duration is within expected bounds
func (ah *AssertionHelper) WithinDuration(expected, actual time.Time, delta time.Duration, msgAndArgs ...interface{}) bool {
	ah.T.Helper()
	diff := expected.Sub(actual)
	if diff < 0 {
		diff = -diff
	}
	if diff > delta {
		ah.T.Errorf("Times are not within %v of each other:\n"+
			"expected: %v\n"+
			"actual  : %v\n"+
			"diff    : %v\n"+
			"%s", delta, expected, actual, diff, formatMsgAndArgs(msgAndArgs...))
		return false
	}
	return true
}

// Eventually asserts a condition becomes true within a timeout
func (ah *AssertionHelper) Eventually(condition func() bool, timeout, interval time.Duration, msgAndArgs ...interface{}) bool {
	ah.T.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if condition() {
			return true
		}
		time.Sleep(interval)
	}
	ah.T.Errorf("Condition not met within %v\n%s", timeout, formatMsgAndArgs(msgAndArgs...))
	return false
}

// Never asserts a condition never becomes true within a timeout
func (ah *AssertionHelper) Never(condition func() bool, timeout, interval time.Duration, msgAndArgs ...interface{}) bool {
	ah.T.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if condition() {
			ah.T.Errorf("Condition became true but should never be true\n%s", formatMsgAndArgs(msgAndArgs...))
			return false
		}
		time.Sleep(interval)
	}
	return true
}

// Helper functions

func isNil(value interface{}) bool {
	if value == nil {
		return true
	}
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Ptr, reflect.Slice:
		return v.IsNil()
	}
	return false
}

func compare(a, b interface{}) (int, error) {
	aVal := reflect.ValueOf(a)
	bVal := reflect.ValueOf(b)

	// Convert to comparable types
	switch aVal.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		aInt := aVal.Int()
		bInt := bVal.Int()
		if aInt < bInt {
			return -1, nil
		} else if aInt > bInt {
			return 1, nil
		}
		return 0, nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		aUint := aVal.Uint()
		bUint := bVal.Uint()
		if aUint < bUint {
			return -1, nil
		} else if aUint > bUint {
			return 1, nil
		}
		return 0, nil
	case reflect.Float32, reflect.Float64:
		aFloat := aVal.Float()
		bFloat := bVal.Float()
		if aFloat < bFloat {
			return -1, nil
		} else if aFloat > bFloat {
			return 1, nil
		}
		return 0, nil
	case reflect.String:
		aStr := aVal.String()
		bStr := bVal.String()
		return strings.Compare(aStr, bStr), nil
	}

	return 0, fmt.Errorf("cannot compare %T with %T", a, b)
}

func formatMsgAndArgs(msgAndArgs ...interface{}) string {
	if len(msgAndArgs) == 0 {
		return ""
	}
	if len(msgAndArgs) == 1 {
		if msg, ok := msgAndArgs[0].(string); ok {
			return msg
		}
		return fmt.Sprintf("%v", msgAndArgs[0])
	}
	if format, ok := msgAndArgs[0].(string); ok {
		return fmt.Sprintf(format, msgAndArgs[1:]...)
	}
	return fmt.Sprintf("%v", msgAndArgs)
}

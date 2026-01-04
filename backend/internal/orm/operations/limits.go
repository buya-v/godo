package operations

import "fmt"

const (
	// MaxBulkOperationSize is the maximum number of records that can be
	// modified in a single bulk operation (write, unlink).
	// This prevents accidental mass updates/deletes.
	MaxBulkOperationSize = 1000
)

// ErrBulkOperationLimitExceeded is returned when a bulk operation exceeds the limit
var ErrBulkOperationLimitExceeded = fmt.Errorf("bulk operation limit exceeded: maximum %d records allowed", MaxBulkOperationSize)

// CheckBulkLimit validates that a bulk operation doesn't exceed the limit
func CheckBulkLimit(count int) error {
	if count > MaxBulkOperationSize {
		return fmt.Errorf("bulk operation limit exceeded: attempted to modify %d records (maximum %d allowed)", count, MaxBulkOperationSize)
	}
	return nil
}

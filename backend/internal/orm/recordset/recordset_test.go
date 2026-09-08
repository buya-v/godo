package recordset

import (
	"testing"
)

func TestNew(t *testing.T) {
	rs := New("res.partner", nil)

	if rs == nil {
		t.Fatal("expected non-nil recordset")
	}
	if rs.model != "res.partner" {
		t.Errorf("expected model 'res.partner', got %s", rs.model)
	}
	if len(rs.ids) != 0 {
		t.Errorf("expected empty ids, got %d", len(rs.ids))
	}
}

func TestBrowse(t *testing.T) {
	ids := []int64{1, 2, 3}
	rs := Browse("res.partner", ids, nil)

	if rs.model != "res.partner" {
		t.Errorf("expected model 'res.partner', got %s", rs.model)
	}
	if len(rs.ids) != 3 {
		t.Errorf("expected 3 ids, got %d", len(rs.ids))
	}
}

func TestRecordSet_DoesNotExposeMutableIDs(t *testing.T) {
	input := []int64{1, 2}
	rs := Browse("res.partner", input, nil)
	input[0] = 99
	ids := rs.IDs()
	ids[1] = 88
	if got := rs.IDs(); got[0] != 1 || got[1] != 2 {
		t.Fatalf("recordset IDs were aliased or exposed: %v", got)
	}
}

func TestRecordSet_Model(t *testing.T) {
	rs := New("res.users", nil)
	if rs.Model() != "res.users" {
		t.Errorf("expected 'res.users', got %s", rs.Model())
	}
}

func TestRecordSet_IDs(t *testing.T) {
	ids := []int64{10, 20, 30}
	rs := Browse("res.partner", ids, nil)

	result := rs.IDs()
	if len(result) != 3 {
		t.Errorf("expected 3 ids, got %d", len(result))
	}
	if result[0] != 10 || result[1] != 20 || result[2] != 30 {
		t.Errorf("unexpected ids: %v", result)
	}
}

func TestRecordSet_Len(t *testing.T) {
	rs := Browse("res.partner", []int64{1, 2, 3, 4, 5}, nil)
	if rs.Len() != 5 {
		t.Errorf("expected len 5, got %d", rs.Len())
	}

	emptyRs := New("res.partner", nil)
	if emptyRs.Len() != 0 {
		t.Errorf("expected len 0, got %d", emptyRs.Len())
	}
}

func TestRecordSet_IsEmpty(t *testing.T) {
	emptyRs := New("res.partner", nil)
	if !emptyRs.IsEmpty() {
		t.Error("expected IsEmpty to be true")
	}

	rs := Browse("res.partner", []int64{1}, nil)
	if rs.IsEmpty() {
		t.Error("expected IsEmpty to be false")
	}
}

func TestRecordSet_First(t *testing.T) {
	rs := Browse("res.partner", []int64{10, 20, 30}, nil)
	if rs.First() != 10 {
		t.Errorf("expected first 10, got %d", rs.First())
	}

	emptyRs := New("res.partner", nil)
	if emptyRs.First() != 0 {
		t.Errorf("expected first 0 for empty, got %d", emptyRs.First())
	}
}

func TestRecordSet_Last(t *testing.T) {
	rs := Browse("res.partner", []int64{10, 20, 30}, nil)
	if rs.Last() != 30 {
		t.Errorf("expected last 30, got %d", rs.Last())
	}

	emptyRs := New("res.partner", nil)
	if emptyRs.Last() != 0 {
		t.Errorf("expected last 0 for empty, got %d", emptyRs.Last())
	}
}

func TestRecordSet_EnsureOne(t *testing.T) {
	if id, err := Browse("res.partner", []int64{42}, nil).EnsureOne(); err != nil || id != 42 {
		t.Fatalf("expected singleton 42, got id=%d err=%v", id, err)
	}
	for _, rs := range []*RecordSet{New("res.partner", nil), Browse("res.partner", []int64{1, 2}, nil)} {
		if _, err := rs.EnsureOne(); err == nil {
			t.Fatalf("expected singleton error for %v", rs.IDs())
		}
	}
}

func TestRecordSet_Filter(t *testing.T) {
	rs := Browse("res.partner", []int64{1, 2, 3, 4, 5, 6}, nil)

	// Filter even numbers
	filtered := rs.Filter(func(id int64) bool {
		return id%2 == 0
	})

	if filtered.Len() != 3 {
		t.Errorf("expected 3 filtered, got %d", filtered.Len())
	}

	// Check that it's 2, 4, 6
	ids := filtered.IDs()
	if ids[0] != 2 || ids[1] != 4 || ids[2] != 6 {
		t.Errorf("unexpected filtered ids: %v", ids)
	}

	// Original should be unchanged
	if rs.Len() != 6 {
		t.Error("original recordset should be unchanged")
	}
}

func TestRecordSet_Filter_Empty(t *testing.T) {
	rs := Browse("res.partner", []int64{1, 2, 3}, nil)

	// Filter nothing
	filtered := rs.Filter(func(id int64) bool {
		return false
	})

	if !filtered.IsEmpty() {
		t.Error("expected empty filtered recordset")
	}
}

func TestRecordSet_Concat(t *testing.T) {
	rs1 := Browse("res.partner", []int64{1, 2, 3}, nil)
	rs2 := Browse("res.partner", []int64{3, 4, 5}, nil)

	result := rs1.Concat(rs2)

	// Should have 5 unique IDs (1, 2, 3, 4, 5)
	if result.Len() != 5 {
		t.Errorf("expected 5 ids after concat, got %d", result.Len())
	}
	if rs1.Len() != 3 {
		t.Errorf("concat mutated original recordset, got %d ids", rs1.Len())
	}
}

func TestRecordSet_Concat_DifferentModels(t *testing.T) {
	rs1 := Browse("res.partner", []int64{1, 2}, nil)
	rs2 := Browse("res.users", []int64{3, 4}, nil)

	result := rs1.Concat(rs2)

	// Should return original unchanged
	if result.Len() != 2 {
		t.Errorf("expected 2 ids (unchanged), got %d", result.Len())
	}
}

func TestRecordSet_ConcatSafe(t *testing.T) {
	rs1 := Browse("res.partner", []int64{1, 2}, nil)
	rs2 := Browse("res.partner", []int64{2, 3}, nil)

	result, err := rs1.ConcatSafe(rs2)

	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if result.Len() != 3 {
		t.Errorf("expected 3 ids, got %d", result.Len())
	}
}

func TestRecordSet_ConcatSafe_DifferentModels(t *testing.T) {
	rs1 := Browse("res.partner", []int64{1, 2}, nil)
	rs2 := Browse("res.users", []int64{3, 4}, nil)

	_, err := rs1.ConcatSafe(rs2)

	if err == nil {
		t.Error("expected error for different models")
	}
}

func TestRecordSet_Subtract(t *testing.T) {
	rs1 := Browse("res.partner", []int64{1, 2, 3, 4, 5}, nil)
	rs2 := Browse("res.partner", []int64{2, 4}, nil)

	result := rs1.Subtract(rs2)

	// Should have 1, 3, 5
	if result.Len() != 3 {
		t.Errorf("expected 3 ids after subtract, got %d", result.Len())
	}
	if !result.Exists(1) || !result.Exists(3) || !result.Exists(5) {
		t.Error("expected ids 1, 3, 5 to remain")
	}
}

func TestRecordSet_Subtract_DifferentModels(t *testing.T) {
	rs1 := Browse("res.partner", []int64{1, 2, 3}, nil)
	rs2 := Browse("res.users", []int64{2}, nil)

	result := rs1.Subtract(rs2)

	// Should return original unchanged
	if result.Len() != 3 {
		t.Errorf("expected 3 ids (unchanged), got %d", result.Len())
	}
}

func TestRecordSet_Intersect(t *testing.T) {
	rs1 := Browse("res.partner", []int64{1, 2, 3, 4}, nil)
	rs2 := Browse("res.partner", []int64{3, 4, 5, 6}, nil)

	result := rs1.Intersect(rs2)

	// Should have 3, 4
	if result.Len() != 2 {
		t.Errorf("expected 2 ids after intersect, got %d", result.Len())
	}
	if !result.Exists(3) || !result.Exists(4) {
		t.Error("expected ids 3, 4 in intersection")
	}
}

func TestRecordSet_Intersect_DifferentModels(t *testing.T) {
	rs1 := Browse("res.partner", []int64{1, 2, 3}, nil)
	rs2 := Browse("res.users", []int64{2, 3}, nil)

	result := rs1.Intersect(rs2)

	// Should return empty recordset
	if !result.IsEmpty() {
		t.Error("expected empty recordset for different models")
	}
}

func TestRecordSet_Intersect_NoOverlap(t *testing.T) {
	rs1 := Browse("res.partner", []int64{1, 2}, nil)
	rs2 := Browse("res.partner", []int64{3, 4}, nil)

	result := rs1.Intersect(rs2)

	if !result.IsEmpty() {
		t.Error("expected empty recordset for no overlap")
	}
}

func TestRecordSet_Exists(t *testing.T) {
	rs := Browse("res.partner", []int64{10, 20, 30}, nil)

	if !rs.Exists(10) {
		t.Error("expected 10 to exist")
	}
	if !rs.Exists(20) {
		t.Error("expected 20 to exist")
	}
	if !rs.Exists(30) {
		t.Error("expected 30 to exist")
	}
	if rs.Exists(40) {
		t.Error("expected 40 to not exist")
	}
}

func TestRecordSet_String(t *testing.T) {
	rs := Browse("res.partner", []int64{1, 2, 3}, nil)

	str := rs.String()
	if str != "res.partner(3)" {
		t.Errorf("expected 'res.partner(3)', got %s", str)
	}
}

func TestRecordSet_String_Empty(t *testing.T) {
	rs := New("res.partner", nil)

	str := rs.String()
	if str != "res.partner(0)" {
		t.Errorf("expected 'res.partner(0)', got %s", str)
	}
}

func TestRecordSet_EmptyOperations(t *testing.T) {
	rs1 := New("res.partner", nil)
	rs2 := Browse("res.partner", []int64{1, 2}, nil)

	// Concat empty with non-empty
	result := rs1.Concat(rs2)
	if result.Len() != 2 {
		t.Errorf("concat: expected 2, got %d", result.Len())
	}

	// Subtract from empty
	rs3 := New("res.partner", nil)
	result2 := rs3.Subtract(rs2)
	if !result2.IsEmpty() {
		t.Error("subtract from empty should be empty")
	}

	// Intersect with empty
	rs4 := New("res.partner", nil)
	result3 := rs4.Intersect(rs2)
	if !result3.IsEmpty() {
		t.Error("intersect with empty should be empty")
	}
}

func TestRecordSet_SingleRecord(t *testing.T) {
	rs := Browse("res.partner", []int64{42}, nil)

	if rs.Len() != 1 {
		t.Errorf("expected len 1, got %d", rs.Len())
	}
	if rs.First() != 42 {
		t.Errorf("expected first 42, got %d", rs.First())
	}
	if rs.Last() != 42 {
		t.Errorf("expected last 42, got %d", rs.Last())
	}
	if rs.IsEmpty() {
		t.Error("expected not empty")
	}
}

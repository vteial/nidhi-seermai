package ledger

import (
	"errors"
	"testing"
)

func TestMapSaveErrorMapsUniqueConstraint(t *testing.T) {
	err := mapSaveError("create", errors.New("constraint failed: UNIQUE constraint failed: index 'idx_categories_account_lower_name' (2067)"))
	var le *Error
	if !errors.As(err, &le) || le.Reason != ReasonCategoryNameDuplicate {
		t.Fatalf("err = %v, want duplicate", err)
	}
	other := errors.New("disk I/O error")
	if got := mapSaveError("create", other); !errors.Is(got, other) || errors.Is(got, ErrCategoryNameDuplicate) {
		t.Fatalf("other error mapped wrongly: %v", got)
	}
	if mapSaveError("create", nil) != nil {
		t.Fatal("nil must stay nil")
	}
}

func TestFoldNameUnicode(t *testing.T) {
	same := [][2]string{{"Food", "FOOD"}, {"Café", "CAFÉ"}, {"ǆ", "ǅ"}, {"செல்", "செல்"}}
	for _, p := range same {
		if foldName(p[0]) != foldName(p[1]) {
			t.Errorf("foldName(%q) != foldName(%q)", p[0], p[1])
		}
	}
	if foldName("Food") == foldName("Fool") {
		t.Error("different names fold equal")
	}
}

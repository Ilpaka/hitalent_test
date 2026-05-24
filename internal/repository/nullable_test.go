package repository

import (
	"encoding/json"
	"testing"
)

// wrapper для тестов: симулируем PATCH-DTO с одним опциональным полем
type patchDTO struct {
	Name     *string         `json:"name,omitempty"`
	ParentID Nullable[int64] `json:"parent_id"`
}

func TestNullable_UnmarshalJSON(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		input     string
		wantSet   bool
		wantNil   bool
		wantValue int64
	}{
		{
			name:    "field missing → Set=false",
			input:   `{"name":"x"}`,
			wantSet: false,
			wantNil: true,
		},
		{
			name:    "field is null → Set=true, Value=nil",
			input:   `{"name":"x","parent_id":null}`,
			wantSet: true,
			wantNil: true,
		},
		{
			name:      "field has value → Set=true, Value=*42",
			input:     `{"name":"x","parent_id":42}`,
			wantSet:   true,
			wantNil:   false,
			wantValue: 42,
		},
		{
			name:    "only parent_id present, null",
			input:   `{"parent_id":null}`,
			wantSet: true,
			wantNil: true,
		},
		{
			name:    "empty object → Set=false",
			input:   `{}`,
			wantSet: false,
			wantNil: true,
		},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var d patchDTO
			if err := json.Unmarshal([]byte(tc.input), &d); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if d.ParentID.Set != tc.wantSet {
				t.Fatalf("Set: got %v, want %v", d.ParentID.Set, tc.wantSet)
			}
			if tc.wantNil {
				if d.ParentID.Value != nil {
					t.Fatalf("Value: got %v, want nil", *d.ParentID.Value)
				}
			} else {
				if d.ParentID.Value == nil {
					t.Fatalf("Value: got nil, want %d", tc.wantValue)
				}
				if *d.ParentID.Value != tc.wantValue {
					t.Fatalf("Value: got %d, want %d", *d.ParentID.Value, tc.wantValue)
				}
			}
		})
	}
}

func TestNullable_UnmarshalJSON_TypeMismatch(t *testing.T) {
	t.Parallel()
	var n Nullable[int64]
	err := json.Unmarshal([]byte(`"not a number"`), &n)
	if err == nil {
		t.Fatal("expected error for string→int64")
	}
}

func TestNullable_MarshalJSON(t *testing.T) {
	t.Parallel()
	v := int64(5)
	tests := []struct {
		name string
		n    Nullable[int64]
		want string
	}{
		{name: "unset", n: Nullable[int64]{}, want: "null"},
		{name: "set null", n: Nullable[int64]{Set: true, Value: nil}, want: "null"},
		{name: "set value", n: Nullable[int64]{Set: true, Value: &v}, want: "5"},
	}
	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := json.Marshal(tc.n)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			if string(got) != tc.want {
				t.Fatalf("got %s, want %s", got, tc.want)
			}
		})
	}
}

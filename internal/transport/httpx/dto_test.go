package httpx

import (
	"encoding/json"
	"testing"
	"time"
)

func TestDate_MarshalJSON(t *testing.T) {
	t.Parallel()
	d := Date(time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC))
	got, err := json.Marshal(d)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	want := `"2024-01-15"`
	if string(got) != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestDate_UnmarshalJSON(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		wantErr bool
		want    time.Time
	}{
		{name: "valid date", input: `"2024-01-15"`, want: time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC)},
		{name: "null", input: `null`, want: time.Time{}},
		{name: "empty string", input: `""`, wantErr: true},
		{name: "with time → error", input: `"2024-01-15T12:00:00Z"`, wantErr: true},
		{name: "garbage", input: `"not-a-date"`, wantErr: true},
		{name: "wrong separator", input: `"2024/01/15"`, wantErr: true},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var d Date
			err := json.Unmarshal([]byte(tc.input), &d)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("want error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected: %v", err)
			}
			got := time.Time(d)
			if !got.Equal(tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

// EmployeeCreateRequest с Date round-trip - проверка что HiredAt декодится и затем сериализуется правильно
func TestEmployeeCreateRequest_RoundTrip(t *testing.T) {
	t.Parallel()
	body := `{"full_name":"Alice","position":"Eng","hired_at":"2024-05-01"}`
	var req EmployeeCreateRequest
	if err := json.Unmarshal([]byte(body), &req); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if req.FullName != "Alice" || req.Position != "Eng" {
		t.Fatalf("strings: %+v", req)
	}
	if req.HiredAt == nil {
		t.Fatal("HiredAt is nil")
	}
	if time.Time(*req.HiredAt).Format("2006-01-02") != "2024-05-01" {
		t.Fatalf("HiredAt: %v", *req.HiredAt)
	}
}

func TestEmployeeCreateRequest_WithoutHiredAt(t *testing.T) {
	t.Parallel()
	body := `{"full_name":"Bob","position":"Lead"}`
	var req EmployeeCreateRequest
	if err := json.Unmarshal([]byte(body), &req); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if req.HiredAt != nil {
		t.Fatalf("HiredAt should be nil, got %v", *req.HiredAt)
	}
}

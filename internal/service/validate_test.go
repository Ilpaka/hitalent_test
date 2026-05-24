package service

import (
	"errors"
	"strings"
	"testing"

	"github.com/ilpaka/hitalent/internal/repository"
)

func TestValidateName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		input     string
		want      string
		wantErr   bool
		errTarget error
	}{
		{name: "happy", input: "Engineering", want: "Engineering"},
		{name: "trim spaces", input: "  Engineering  ", want: "Engineering"},
		{name: "trim tabs/newlines", input: "\t\n Engineering \r\n", want: "Engineering"},
		{name: "min length 1", input: "A", want: "A"},
		{name: "empty", input: "", wantErr: true, errTarget: repository.ErrInvalidInput},
		{name: "only spaces", input: "    ", wantErr: true, errTarget: repository.ErrInvalidInput},
		{name: "max length 200 latin", input: strings.Repeat("a", 200), want: strings.Repeat("a", 200)},
		{name: "max length 200 cyrillic", input: strings.Repeat("я", 200), want: strings.Repeat("я", 200)},
		{name: "201 latin → error", input: strings.Repeat("a", 201), wantErr: true, errTarget: repository.ErrInvalidInput},
		{name: "201 cyrillic → error", input: strings.Repeat("я", 201), wantErr: true, errTarget: repository.ErrInvalidInput},
		// 150 кириллических символов = 300 байт - должен пройти (проверка char_length vs len)
		{name: "150 cyrillic chars (300 bytes) is ok", input: strings.Repeat("я", 150), want: strings.Repeat("я", 150)},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := validateName("name", tc.input)

			if tc.wantErr {
				if err == nil {
					t.Fatalf("want error, got nil (got=%q)", got)
				}
				if tc.errTarget != nil && !errors.Is(err, tc.errTarget) {
					t.Fatalf("want errors.Is(err, %v), got %v", tc.errTarget, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("want %q, got %q", tc.want, got)
			}
		})
	}
}

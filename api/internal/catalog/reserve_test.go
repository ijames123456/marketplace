package catalog

import (
	"context"
	"errors"
	"testing"
)

func TestReserveStock(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name      string
		id        string
		qty       int
		wantStock int
		wantErr   error
		wantValid bool
	}{
		{"reserves and decrements", "p1", 2, 3, nil, false},
		{"exact remaining stock", "p1", 5, 0, nil, false},
		{"too many", "p1", 6, 0, ErrInsufficientStock, false},
		{"unknown product", "zzz", 1, 0, ErrNotFound, false},
		{"zero qty", "p1", 0, 0, nil, true},
		{"negative qty", "p1", -1, 0, nil, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc := newTestService() // fresh state for every case
			p, err := svc.ReserveStock(ctx, tc.id, tc.qty)
			switch {
			case tc.wantValid:
				var ve *ValidationError
				if !errors.As(err, &ve) {
					t.Fatalf("want *ValidationError, got %v", err)
				}
			case tc.wantErr != nil:
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("want %v, got %v", tc.wantErr, err)
				}
			default:
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				stored, err := svc.GetProduct(ctx, tc.id)
				if err != nil {
					t.Fatalf("get after reserve: %v", err)
				}
				if p.Stock != tc.wantStock || stored.Stock != tc.wantStock {
					t.Errorf("returned %d, stored %d, want %d", p.Stock, stored.Stock, tc.wantStock)
				}
			}
		})
	}
}

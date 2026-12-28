package application

import (
	"context"
	"reflect"
	"testing"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

type fakeMonthlyUsage struct{ totals []usage.MonthlyTotal }

func (f fakeMonthlyUsage) MonthlyTotals(context.Context) ([]usage.MonthlyTotal, error) {
	return f.totals, nil
}

func TestUsageService_MonthlyTotals(t *testing.T) {
	want := []usage.MonthlyTotal{{Month: "2026-12", Generations: 1, CostMicroUSD: 2400}}
	got, err := NewUsageService(fakeMonthlyUsage{totals: want}, nil, nil).MonthlyTotals(context.Background())
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("MonthlyTotals = %+v, %v; want %+v", got, err, want)
	}
}

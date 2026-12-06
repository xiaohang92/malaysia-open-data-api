package fuel

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/xiaohang92/malaysia-open-data-api/internal/domain"
	"github.com/xiaohang92/malaysia-open-data-api/internal/errorx"
	"github.com/xiaohang92/malaysia-open-data-api/internal/model"
	"github.com/xiaohang92/malaysia-open-data-api/internal/svc"
	"github.com/xiaohang92/malaysia-open-data-api/internal/types"
)

func TestFuelCodesLogic(t *testing.T) {
	resp, err := NewFuelCodesLogic(context.Background(), &svc.ServiceContext{}).FuelCodes()
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Items) != 8 || resp.Items[0].Code != "ron95" || resp.Items[0].Unit != "RM/litre" {
		t.Errorf("items = %+v", resp.Items)
	}
	if resp.Meta.Source != fuelpriceSource || resp.Meta.License != fuelpriceLicense {
		t.Errorf("meta = %+v", resp.Meta)
	}
}

func TestFuelLatestLogicOrderingAndDataAsOf(t *testing.T) {
	prices := newLogicModels()
	requested := []string{"ron95", "ron97"}
	prices.dates[dateKey("level", requested)] = date("1999-01-03")
	prices.rowsByDate = []model.FuelPrice{
		{FuelCode: "ron97", ValueRm: 2.20},
		{FuelCode: "ron95", ValueRm: 1.10},
	}
	ctx := &svc.ServiceContext{FuelQueryModel: prices}
	resp, err := NewFuelLatestLogic(context.Background(), ctx).FuelLatest(&types.FuelLatestReq{Fuel: "ron97,ron95,ron97", Series: "level"})
	if err != nil {
		t.Fatal(err)
	}
	if resp.EffectiveDate != "1999-01-03" || len(resp.Prices) != 2 || resp.Prices[0].Fuel != "ron95" || resp.Prices[1].Fuel != "ron97" {
		t.Errorf("latest response = %+v", resp)
	}
	if len(prices.latestCalls) == 0 || strings.Join(prices.latestCalls[0], ",") != "ron95,ron97" {
		t.Errorf("first LatestDate fuel codes = %v", prices.latestCalls)
	}
	if resp.Meta.DataAsOf != "1999-01-04" {
		t.Errorf("meta.data_as_of = %q, want dataset maximum", resp.Meta.DataAsOf)
	}
}

func TestFuelLatestRejectsUnknownFuelAndReturnsNotFound(t *testing.T) {
	prices := newLogicModels()
	logic := NewFuelLatestLogic(context.Background(), &svc.ServiceContext{FuelQueryModel: prices})
	_, err := logic.FuelLatest(&types.FuelLatestReq{Fuel: "ron95,ron100", Series: "level"})
	if err == nil {
		t.Fatal("FuelLatest accepted unknown fuel")
	}
	status, body := errorx.Handler(context.Background(), err)
	if resp, ok := body.(errorx.Response); !ok || status != 400 || resp.Code != 40002 {
		t.Fatalf("unknown fuel maps to %d, %#v; want 400/40002", status, body)
	}
	_, err = logic.FuelLatest(&types.FuelLatestReq{Fuel: "ron95", Series: "level"})
	status, body = errorx.Handler(context.Background(), err)
	if resp, ok := body.(errorx.Response); !ok || status != 404 || resp.Code != 40401 {
		t.Fatalf("empty data maps to %d, %#v; want 404/40401", status, body)
	}
}

func TestFuelHistoryLogicBoundsAndEmptyItems(t *testing.T) {
	prices := newLogicModels()
	prices.historyRows = []model.FuelPrice{{EffectiveDate: date("1999-01-03"), ValueRm: 1.23}}
	prices.historyTotal = 5
	ctx := &svc.ServiceContext{FuelQueryModel: prices}
	resp, err := NewFuelHistoryLogic(context.Background(), ctx).FuelHistory(&types.FuelHistoryReq{
		Fuel: "ron95", Series: "level", From: "1999-01-01", To: "1999-01-04", Page: 2, PageSize: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Total != 5 || resp.Page != 2 || resp.Items[0].EffectiveDate != "1999-01-03" {
		t.Errorf("history response = %+v", resp)
	}
	if prices.from == nil || prices.to == nil || prices.from.Format("2006-01-02") != "1999-01-01" || prices.to.Format("2006-01-02") != "1999-01-04" {
		t.Errorf("history bounds = %v..%v", prices.from, prices.to)
	}

	prices.historyRows = nil
	prices.historyTotal = 0
	resp, err = NewFuelHistoryLogic(context.Background(), ctx).FuelHistory(&types.FuelHistoryReq{Fuel: "ron95", Series: "level", Page: 1, PageSize: 50})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Items == nil || len(resp.Items) != 0 || resp.Total != 0 {
		t.Errorf("empty history response = %+v", resp)
	}
}

func TestFuelHistoryRejectsBadRange(t *testing.T) {
	prices := newLogicModels()
	logic := NewFuelHistoryLogic(context.Background(), &svc.ServiceContext{FuelQueryModel: prices})
	for _, req := range []*types.FuelHistoryReq{
		{Fuel: "ron95,ron97", Series: "level", Page: 1, PageSize: 10},
		{Fuel: "ron95", Series: "level", From: "1999-01-02", To: "1999-01-01", Page: 1, PageSize: 10},
		{Fuel: "ron95", Series: "invalid", Page: 1, PageSize: 10},
		{Fuel: "ron95", Series: "level", Page: 1, PageSize: 201},
	} {
		if _, err := logic.FuelHistory(req); err == nil {
			t.Errorf("FuelHistory(%+v) succeeded, want error", req)
		}
	}
}

type logicFuelPrices struct {
	dates        map[string]time.Time
	rowsByDate   []model.FuelPrice
	historyRows  []model.FuelPrice
	historyTotal int64
	latestCalls  [][]string
	from, to     *time.Time
}

func (m *logicFuelPrices) LatestResult(_ context.Context, series string, codes []string) (model.FuelQueryResult, error) {
	m.latestCalls = append(m.latestCalls, append([]string(nil), codes...))
	effectiveDate, ok := m.dates[dateKey(series, codes)]
	if !ok {
		return model.FuelQueryResult{}, model.ErrNotFound
	}
	rows := append([]model.FuelPrice(nil), m.rowsByDate...)
	for i := range rows {
		rows[i].EffectiveDate = effectiveDate
	}
	return model.FuelQueryResult{
		Rows:       rows,
		DataAsOf:   sql.NullTime{Time: date("1999-01-04"), Valid: true},
		IngestedAt: sql.NullTime{Time: time.Date(1999, 1, 4, 3, 0, 0, 0, time.UTC), Valid: true},
	}, nil
}

func (m *logicFuelPrices) HistoryResult(_ context.Context, _, _ string, from, to *time.Time, _, _ int) (model.FuelQueryResult, error) {
	m.from, m.to = from, to
	return model.FuelQueryResult{Rows: m.historyRows, Total: m.historyTotal}, nil
}

func newLogicModels() *logicFuelPrices {
	all := domain.FuelCodes()
	codes := make([]string, 0, len(all))
	for _, item := range all {
		codes = append(codes, item.Code)
	}
	return &logicFuelPrices{dates: map[string]time.Time{
		dateKey("level", codes):         date("1999-01-04"),
		dateKey("change_weekly", codes): date("1999-01-02"),
	}}
}

func dateKey(series string, codes []string) string { return series + ":" + strings.Join(codes, ",") }

func date(value string) time.Time {
	parsed, _ := time.Parse("2006-01-02", value)
	return parsed
}

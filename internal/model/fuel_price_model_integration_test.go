//go:build integration

package model

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

func integrationCache(t *testing.T) cache.CacheConf {
	t.Helper()
	host := os.Getenv("MYDATA_TEST_REDIS_ADDR")
	if host == "" {
		t.Fatal("MYDATA_TEST_REDIS_ADDR must point to a dedicated test Redis")
	}
	return cache.CacheConf{{RedisConf: redis.RedisConf{Host: host, Type: "node", NonBlock: true}, Weight: 100}}
}

func newIntegrationFuelPriceModel(t *testing.T) FuelPriceModel {
	t.Helper()

	dsn := os.Getenv("MYDATA_TEST_DSN")
	if dsn == "" {
		t.Skip("MYDATA_TEST_DSN is not set")
	}
	cacheConf := integrationCache(t)
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil {
		t.Fatalf("parse MYDATA_TEST_DSN: %v", err)
	}
	if !strings.HasSuffix(cfg.DBName, "_test") {
		t.Fatalf("MYDATA_TEST_DSN database must end with _test, got %q", cfg.DBName)
	}
	if cfg.DBName != "mydata_test" {
		t.Fatalf("MYDATA_TEST_DSN database must be mydata_test, got %q", cfg.DBName)
	}
	if !cfg.MultiStatements || !cfg.ParseTime || cfg.Loc == nil || cfg.Loc.String() != "UTC" {
		t.Fatal("MYDATA_TEST_DSN must include multiStatements=true, parseTime=true, and loc=UTC")
	}
	query := strings.SplitN(dsn, "?", 2)
	if len(query) != 2 {
		t.Fatal("MYDATA_TEST_DSN must explicitly include loc=UTC")
	}
	params, err := url.ParseQuery(query[1])
	if err != nil {
		t.Fatalf("parse MYDATA_TEST_DSN parameters: %v", err)
	}
	if params.Get("loc") != "UTC" {
		t.Fatal("MYDATA_TEST_DSN must explicitly include loc=UTC")
	}

	schemaPath := filepath.Join("..", "..", "sql", "001_init.sql")
	schema, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatalf("read %s: %v", schemaPath, err)
	}
	ctx := context.Background()
	adminCfg := cfg.Clone()
	adminCfg.DBName = ""
	adminDB, err := sql.Open("mysql", adminCfg.FormatDSN())
	if err != nil {
		t.Fatalf("open MySQL admin connection: %v", err)
	}
	defer adminDB.Close()
	if err := adminDB.PingContext(ctx); err != nil {
		t.Fatalf("connect to MySQL: %v", err)
	}
	if _, err := adminDB.ExecContext(ctx, "DROP DATABASE IF EXISTS `mydata_test`"); err != nil {
		t.Fatalf("drop mydata_test: %v", err)
	}
	if _, err := adminDB.ExecContext(ctx, "CREATE DATABASE `mydata_test`"); err != nil {
		t.Fatalf("create mydata_test: %v", err)
	}

	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatalf("open mydata_test connection: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.ExecContext(ctx, string(schema)); err != nil {
		t.Fatalf("apply sql/001_init.sql: %v", err)
	}
	return NewFuelPriceModel(sqlx.NewSqlConnFromDB(db), cacheConf, 300, time.Minute)
}

func integrationDate(t *testing.T, value string) time.Time {
	t.Helper()
	date, err := time.Parse("2006-01-02", value)
	if err != nil {
		t.Fatalf("parse test date %q: %v", value, err)
	}
	return date
}

func TestBatchUpsert(t *testing.T) {
	model := newIntegrationFuelPriceModel(t)
	ctx := context.Background()
	rows := []FuelPrice{
		{EffectiveDate: integrationDate(t, "1999-01-01"), SeriesType: "level", FuelCode: "ron95", ValueRm: 1.10},
		{EffectiveDate: integrationDate(t, "1999-01-02"), SeriesType: "level", FuelCode: "ron97", ValueRm: 1.20},
		{EffectiveDate: integrationDate(t, "1999-01-03"), SeriesType: "level", FuelCode: "diesel", ValueRm: 1.30},
	}
	if err := model.BatchUpsert(ctx, rows); err != nil {
		t.Fatalf("initial BatchUpsert: %v", err)
	}
	initial, err := model.ListAllForDataset(ctx)
	if err != nil {
		t.Fatalf("list initial rows: %v", err)
	}
	if len(initial) != len(rows) {
		t.Fatalf("initial row count = %d, want %d", len(initial), len(rows))
	}

	time.Sleep(1100 * time.Millisecond)
	if err := model.BatchUpsert(ctx, rows); err != nil {
		t.Fatalf("repeat BatchUpsert: %v", err)
	}
	unchanged, err := model.ListAllForDataset(ctx)
	if err != nil {
		t.Fatalf("list rows after identical upsert: %v", err)
	}
	if len(unchanged) != len(rows) {
		t.Fatalf("row count after identical upsert = %d, want %d", len(unchanged), len(rows))
	}
	initialByCode := make(map[string]FuelPrice, len(initial))
	for _, row := range initial {
		initialByCode[row.FuelCode] = row
	}
	unchangedByCode := make(map[string]FuelPrice, len(unchanged))
	for _, row := range unchanged {
		unchangedByCode[row.FuelCode] = row
		if !row.UpdatedAt.Equal(initialByCode[row.FuelCode].UpdatedAt) {
			t.Errorf("%s updated_at changed after identical upsert: %v -> %v", row.FuelCode, initialByCode[row.FuelCode].UpdatedAt, row.UpdatedAt)
		}
	}

	changedRows := append([]FuelPrice(nil), rows...)
	changedRows[0].ValueRm = 2.22
	if err := model.BatchUpsert(ctx, changedRows); err != nil {
		t.Fatalf("changed BatchUpsert: %v", err)
	}
	updated, err := model.ListAllForDataset(ctx)
	if err != nil {
		t.Fatalf("list rows after changed upsert: %v", err)
	}
	if len(updated) != len(rows) {
		t.Fatalf("row count after changed upsert = %d, want %d", len(updated), len(rows))
	}
	changedCount := 0
	for _, row := range updated {
		previous := unchangedByCode[row.FuelCode]
		if !row.UpdatedAt.Equal(previous.UpdatedAt) {
			changedCount++
			if row.FuelCode != "ron95" {
				t.Errorf("unexpected updated_at change for %s", row.FuelCode)
			}
			if row.ValueRm != 2.22 {
				t.Errorf("updated value = %v, want 2.22", row.ValueRm)
			}
		} else if row.ValueRm != previous.ValueRm {
			t.Errorf("unchanged value for %s = %v, want %v", row.FuelCode, row.ValueRm, previous.ValueRm)
		}
	}
	if changedCount != 1 {
		t.Errorf("rows with changed updated_at = %d, want 1", changedCount)
	}
}

func TestApplyIngestIsAtomic(t *testing.T) {
	priceModel := newIntegrationFuelPriceModel(t)
	db, err := sql.Open("mysql", os.Getenv("MYDATA_TEST_DSN"))
	if err != nil {
		t.Fatalf("open MySQL connection: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ingestModel := NewIngestRunModel(sqlx.NewSqlConnFromDB(db), integrationCache(t))
	ctx := context.Background()

	date := integrationDate(t, "1999-01-01")
	row := FuelPrice{EffectiveDate: date, SeriesType: "level", FuelCode: "ron95", ValueRm: 1.23}
	finished := time.Now().UTC()
	run := &IngestRun{DatasetId: "fuelprice", Status: "success", StartedAt: finished.Add(-time.Second), FinishedAt: finished}
	if err := priceModel.ApplyIngest(ctx, []FuelPrice{row}, run); err != nil {
		t.Fatalf("ApplyIngest success: %v", err)
	}
	if rows, err := priceModel.ListByDate(ctx, date, row.SeriesType, []string{row.FuelCode}); err != nil || len(rows) != 1 {
		t.Fatalf("read committed fuel price: %v, %v", rows, err)
	}
	committedRun, err := ingestModel.LatestForDataset(ctx, "fuelprice")
	if err != nil {
		t.Fatalf("read committed ingest run: %v", err)
	}
	if _, err := db.ExecContext(ctx, `CREATE TRIGGER reject_ingest_run BEFORE INSERT ON ingest_run FOR EACH ROW SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'forced integration test failure'`); err != nil {
		t.Fatalf("create rollback trigger: %v", err)
	}
	t.Cleanup(func() { _, _ = db.ExecContext(context.Background(), "DROP TRIGGER IF EXISTS reject_ingest_run") })

	rollbackDate := integrationDate(t, "1999-01-02")
	rollbackRow := FuelPrice{EffectiveDate: rollbackDate, SeriesType: "level", FuelCode: "ron95", ValueRm: 4.56}
	rollbackRun := &IngestRun{DatasetId: "fuelprice", Status: "success", StartedAt: finished.Add(time.Second), FinishedAt: finished.Add(2 * time.Second)}
	if err := priceModel.ApplyIngest(ctx, []FuelPrice{rollbackRow}, rollbackRun); err == nil {
		t.Fatal("ApplyIngest with rejected ingest_run insert succeeded, want transaction failure")
	}
	if rows, err := priceModel.ListByDate(ctx, rollbackDate, rollbackRow.SeriesType, []string{rollbackRow.FuelCode}); err != nil || len(rows) != 0 {
		t.Fatalf("fuel price after rollback = %v, %v, want no rows", rows, err)
	}
	latest, err := ingestModel.LatestForDataset(ctx, "fuelprice")
	if err != nil || latest.Id != committedRun.Id {
		t.Fatalf("latest run after rollback = %+v, %v; want first run id %d", latest, err, committedRun.Id)
	}
}

func TestLatestDate(t *testing.T) {
	model := newIntegrationFuelPriceModel(t)
	ctx := context.Background()
	if _, err := model.LatestDate(ctx, "level", []string{"ron95"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("LatestDate on empty table error = %v, want ErrNotFound", err)
	}
	rows := []FuelPrice{
		{EffectiveDate: integrationDate(t, "1999-01-01"), SeriesType: "level", FuelCode: "ron95", ValueRm: 1.10},
		{EffectiveDate: integrationDate(t, "1999-01-03"), SeriesType: "level", FuelCode: "diesel", ValueRm: 1.30},
		{EffectiveDate: integrationDate(t, "1999-01-04"), SeriesType: "level", FuelCode: "ron97", ValueRm: 1.20},
	}
	if err := model.BatchUpsert(ctx, rows); err != nil {
		t.Fatalf("BatchUpsert: %v", err)
	}
	got, err := model.LatestDate(ctx, "level", []string{"ron95", "diesel"})
	if err != nil {
		t.Fatalf("LatestDate: %v", err)
	}
	if want := integrationDate(t, "1999-01-03"); !got.Equal(want) {
		t.Errorf("LatestDate = %s, want %s", got.Format("2006-01-02"), want.Format("2006-01-02"))
	}
	if _, err := model.LatestDate(ctx, "level", []string{"diesel_eastmsia"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("LatestDate for absent fuels error = %v, want ErrNotFound", err)
	}
}

func TestListByDate(t *testing.T) {
	model := newIntegrationFuelPriceModel(t)
	ctx := context.Background()
	rows := []FuelPrice{
		{EffectiveDate: integrationDate(t, "1999-01-02"), SeriesType: "level", FuelCode: "ron97", ValueRm: 1.20},
		{EffectiveDate: integrationDate(t, "1999-01-01"), SeriesType: "level", FuelCode: "diesel", ValueRm: 1.30},
		{EffectiveDate: integrationDate(t, "1999-01-02"), SeriesType: "level", FuelCode: "diesel", ValueRm: 1.30},
		{EffectiveDate: integrationDate(t, "1999-01-02"), SeriesType: "level", FuelCode: "ron95", ValueRm: 1.10},
	}
	if err := model.BatchUpsert(ctx, rows); err != nil {
		t.Fatalf("BatchUpsert: %v", err)
	}
	got, err := model.ListByDate(ctx, integrationDate(t, "1999-01-02"), "level", []string{"ron97", "ron95", "diesel"})
	if err != nil {
		t.Fatalf("ListByDate: %v", err)
	}
	want := []string{"diesel", "ron95", "ron97"}
	if len(got) != len(want) {
		t.Fatalf("ListByDate returned %d rows, want %d", len(got), len(want))
	}
	for i, row := range got {
		if row.EffectiveDate.Format("2006-01-02") != "1999-01-02" {
			t.Errorf("row %d date = %s, want 1999-01-02", i, row.EffectiveDate.Format("2006-01-02"))
		}
		if row.FuelCode != want[i] {
			t.Errorf("row %d fuel_code = %s, want %s", i, row.FuelCode, want[i])
		}
	}
}

func TestHistory(t *testing.T) {
	model := newIntegrationFuelPriceModel(t)
	ctx := context.Background()
	rows := make([]FuelPrice, 0, 5)
	for day, value := range []float64{1.10, 1.20, 1.30, 1.40, 1.50} {
		date := time.Date(1999, time.January, day+1, 0, 0, 0, 0, time.UTC)
		rows = append(rows, FuelPrice{EffectiveDate: date, SeriesType: "level", FuelCode: "ron95", ValueRm: value})
	}
	if err := model.BatchUpsert(ctx, rows); err != nil {
		t.Fatalf("BatchUpsert: %v", err)
	}
	from := integrationDate(t, "1999-01-02")
	to := integrationDate(t, "1999-01-04")
	page1, total, err := model.History(ctx, "ron95", "level", &from, &to, 1, 2)
	if err != nil {
		t.Fatalf("History page 1: %v", err)
	}
	if total != 3 || len(page1) != 2 {
		t.Fatalf("History page 1 rows/total = %d/%d, want 2/3", len(page1), total)
	}
	if page1[0].EffectiveDate.Format("2006-01-02") != "1999-01-04" || page1[1].EffectiveDate.Format("2006-01-02") != "1999-01-03" {
		t.Errorf("History page 1 dates = %s, %s; want 1999-01-04, 1999-01-03", page1[0].EffectiveDate.Format("2006-01-02"), page1[1].EffectiveDate.Format("2006-01-02"))
	}
	page2, total, err := model.History(ctx, "ron95", "level", &from, &to, 2, 2)
	if err != nil {
		t.Fatalf("History page 2: %v", err)
	}
	if total != 3 || len(page2) != 1 || page2[0].EffectiveDate.Format("2006-01-02") != "1999-01-02" {
		t.Errorf("History page 2 rows/total = %d/%d, want 1/3 with 1999-01-02", len(page2), total)
	}

	noFrom := integrationDate(t, "1999-01-10")
	noTo := integrationDate(t, "1999-01-11")
	empty, total, err := model.History(ctx, "ron95", "level", &noFrom, &noTo, 1, 2)
	if err != nil {
		t.Fatalf("History empty interval: %v", err)
	}
	if len(empty) != 0 || total != 0 {
		t.Errorf("History empty interval rows/total = %d/%d, want 0/0", len(empty), total)
	}
}

func TestDateRoundTrip(t *testing.T) {
	model := newIntegrationFuelPriceModel(t)
	ctx := context.Background()
	date, err := time.Parse("2006-01-02", "1999-01-01")
	if err != nil {
		t.Fatalf("parse date: %v", err)
	}
	row := FuelPrice{EffectiveDate: date, SeriesType: "level", FuelCode: "ron95", ValueRm: 1.10}
	if err := model.BatchUpsert(ctx, []FuelPrice{row}); err != nil {
		t.Fatalf("BatchUpsert: %v", err)
	}
	got, err := model.FindOneByEffectiveDateSeriesTypeFuelCode(ctx, date, "level", "ron95")
	if err != nil {
		t.Fatalf("FindOneByEffectiveDateSeriesTypeFuelCode: %v", err)
	}
	if formatted := got.EffectiveDate.Format("2006-01-02"); formatted != "1999-01-01" {
		t.Errorf("round-trip date = %s, want 1999-01-01", formatted)
	}
}

func TestFuelQueryCacheFollowsCommittedIngest(t *testing.T) {
	prices := newIntegrationFuelPriceModel(t)
	ctx := context.Background()
	versions := redis.MustNewRedis(integrationCache(t)[0].RedisConf)
	if _, err := versions.DelCtx(ctx, fuelVersionKey); err != nil {
		t.Fatal(err)
	}
	date := integrationDate(t, "1999-01-01")
	fuels := []string{"ron95"}
	if _, err := prices.LatestResult(ctx, "level", fuels); !errors.Is(err, ErrNotFound) {
		t.Fatalf("latest on empty dataset: %v", err)
	}
	finished := date.Add(time.Hour)
	row := FuelPrice{EffectiveDate: date, SeriesType: "level", FuelCode: "ron95", ValueRm: 3.72}
	run := &IngestRun{DatasetId: "fuelprice", Status: "success", StartedAt: date, FinishedAt: finished}
	if err := prices.ApplyIngest(ctx, []FuelPrice{row}, run); err != nil {
		t.Fatal(err)
	}
	latest, err := prices.LatestResult(ctx, "level", fuels)
	if err != nil || len(latest.Rows) != 1 || latest.Rows[0].ValueRm != 3.72 {
		t.Fatalf("latest after initial ingest: %+v, %v", latest, err)
	}
	history, err := prices.HistoryResult(ctx, "ron95", "level", &date, &date, 1, 50)
	if err != nil || history.Total != 1 || len(history.Rows) != 1 || history.Rows[0].ValueRm != 3.72 {
		t.Fatalf("history before revision: %+v, %v", history, err)
	}
	row.ValueRm = 3.73
	run.FinishedAt = finished.Add(time.Hour)
	if err := prices.ApplyIngest(ctx, []FuelPrice{row}, run); err != nil {
		t.Fatal(err)
	}
	history, err = prices.HistoryResult(ctx, "ron95", "level", &date, &date, 1, 50)
	if err != nil || len(history.Rows) != 1 || history.Rows[0].ValueRm != 3.73 {
		t.Fatalf("history after revision: %+v, %v", history, err)
	}
	run.Status = "unchanged"
	run.FinishedAt = finished.Add(2 * time.Hour)
	if err := prices.ApplyIngest(ctx, nil, run); err != nil {
		t.Fatal(err)
	}
	latest, err = prices.LatestResult(ctx, "level", fuels)
	if err != nil || !latest.IngestedAt.Valid || !latest.IngestedAt.Time.Equal(run.FinishedAt) {
		t.Fatalf("latest after unchanged ingest: %+v, %v", latest, err)
	}
}

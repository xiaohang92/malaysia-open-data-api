package model

import (
	"context"
	"crypto/rand"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ FuelPriceModel = (*customFuelPriceModel)(nil)

type (
	// FuelPriceModel is an interface to be customized, add more methods here,
	// and implement the added methods in customFuelPriceModel.
	FuelPriceModel interface {
		fuelPriceModel
		LatestResult(context.Context, string, []string) (FuelQueryResult, error)
		HistoryResult(context.Context, string, string, *time.Time, *time.Time, int, int) (FuelQueryResult, error)
		LatestDate(ctx context.Context, seriesType string, fuelCodes []string) (time.Time, error)
		ListByDate(ctx context.Context, date time.Time, seriesType string, fuelCodes []string) ([]FuelPrice, error)
		History(ctx context.Context, fuelCode, seriesType string, from, to *time.Time, page, pageSize int) ([]FuelPrice, int64, error)
		ListAllForDataset(ctx context.Context) ([]FuelPrice, error)
		BatchUpsert(ctx context.Context, rows []FuelPrice) error
		ApplyIngest(ctx context.Context, rows []FuelPrice, run *IngestRun) error
		withSession(session sqlx.Session) FuelPriceModel
	}

	customFuelPriceModel struct {
		*defaultFuelPriceModel
		versions   *redis.Redis
		versionTTL int
	}
)

// NewFuelPriceModel returns a model for the database table.
func NewFuelPriceModel(conn sqlx.SqlConn, c cache.CacheConf, versionTTL int, resultTTL time.Duration) FuelPriceModel {
	return &customFuelPriceModel{
		defaultFuelPriceModel: newFuelPriceModel(conn, c, cache.WithExpiry(resultTTL)),
		versions:              redis.MustNewRedis(c[0].RedisConf),
		versionTTL:            versionTTL,
	}
}

func (m *customFuelPriceModel) withSession(session sqlx.Session) FuelPriceModel {
	return &customFuelPriceModel{defaultFuelPriceModel: &defaultFuelPriceModel{
		CachedConn: m.WithSession(session),
		table:      m.table,
	}}
}

func (m *customFuelPriceModel) LatestDate(ctx context.Context, seriesType string, fuelCodes []string) (time.Time, error) {
	if len(fuelCodes) == 0 {
		return time.Time{}, ErrNotFound
	}
	args := make([]any, 1, len(fuelCodes)+1)
	args[0] = seriesType
	args = append(args, stringArgs(fuelCodes)...)
	query := fmt.Sprintf("select max(`effective_date`) as `latest_date` from %s where `series_type` = ? and `fuel_code` in (%s)", m.table, inPlaceholders(len(fuelCodes)))
	var latest struct {
		Date sql.NullTime `db:"latest_date"`
	}
	if err := m.QueryRowNoCacheCtx(ctx, &latest, query, args...); err != nil {
		return time.Time{}, err
	}
	if !latest.Date.Valid {
		return time.Time{}, ErrNotFound
	}
	return latest.Date.Time, nil
}

func (m *customFuelPriceModel) ListByDate(ctx context.Context, date time.Time, seriesType string, fuelCodes []string) ([]FuelPrice, error) {
	if len(fuelCodes) == 0 {
		return []FuelPrice{}, nil
	}
	args := []any{date, seriesType}
	args = append(args, stringArgs(fuelCodes)...)
	query := fmt.Sprintf("select %s from %s where `effective_date` = ? and `series_type` = ? and `fuel_code` in (%s) order by `fuel_code`", fuelPriceRows, m.table, inPlaceholders(len(fuelCodes)))
	var rows []FuelPrice
	if err := m.QueryRowsNoCacheCtx(ctx, &rows, query, args...); err != nil {
		return nil, err
	}
	return rows, nil
}

func (m *customFuelPriceModel) History(ctx context.Context, fuelCode, seriesType string, from, to *time.Time, page, pageSize int) ([]FuelPrice, int64, error) {
	if page < 1 || pageSize < 1 {
		return nil, 0, fmt.Errorf("page and pageSize must be positive")
	}
	where := []string{"`fuel_code` = ?", "`series_type` = ?"}
	args := []any{fuelCode, seriesType}
	if from != nil {
		where = append(where, "`effective_date` >= ?")
		args = append(args, *from)
	}
	if to != nil {
		where = append(where, "`effective_date` <= ?")
		args = append(args, *to)
	}
	condition := strings.Join(where, " and ")
	var total int64
	if err := m.QueryRowNoCacheCtx(ctx, &total, fmt.Sprintf("select count(*) from %s where %s", m.table, condition), args...); err != nil {
		return nil, 0, err
	}
	args = append(args, pageSize, (page-1)*pageSize)
	query := fmt.Sprintf("select %s from %s where %s order by `effective_date` desc limit ? offset ?", fuelPriceRows, m.table, condition)
	var rows []FuelPrice
	if err := m.QueryRowsNoCacheCtx(ctx, &rows, query, args...); err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (m *customFuelPriceModel) ListAllForDataset(ctx context.Context) ([]FuelPrice, error) {
	var rows []FuelPrice
	query := fmt.Sprintf("select %s from %s order by `effective_date`, `series_type`, `fuel_code`", fuelPriceRows, m.table)
	if err := m.QueryRowsNoCacheCtx(ctx, &rows, query); err != nil {
		return nil, err
	}
	return rows, nil
}

func (m *customFuelPriceModel) BatchUpsert(ctx context.Context, rows []FuelPrice) error {
	if len(rows) == 0 {
		return nil
	}
	values := strings.TrimSuffix(strings.Repeat("(?, ?, ?, ?),", len(rows)), ",")
	query := fmt.Sprintf("insert into %s (`effective_date`, `series_type`, `fuel_code`, `value_rm`) values %s as new on duplicate key update `value_rm` = new.`value_rm`", m.table, values)
	args := make([]any, 0, len(rows)*4)
	for _, row := range rows {
		args = append(args, row.EffectiveDate, row.SeriesType, row.FuelCode, row.ValueRm)
	}
	_, err := m.ExecNoCacheCtx(ctx, query, args...)
	return err
}

func (m *customFuelPriceModel) ApplyIngest(ctx context.Context, rows []FuelPrice, run *IngestRun) error {
	if run == nil {
		return fmt.Errorf("ingest run is nil")
	}
	err := m.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		if err := m.withSession(session).BatchUpsert(ctx, rows); err != nil {
			return err
		}
		// The generated Insert deletes a Redis key before the SQL transaction commits.
		_, err := session.ExecCtx(ctx, "insert into `ingest_run` ("+ingestRunRowsExpectAutoSet+") values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
			run.DatasetId, run.Status, run.StartedAt, run.FinishedAt, run.HttpStatus, run.HttpEtag, run.BodySha256, run.RowsParsed, run.RowsInserted, run.RowsUpdated, run.RowsUnchanged, run.RowsMissingUpstream, run.Warnings, run.ErrorMessage)
		return err
	})
	if err == nil && (run.Status == "success" || run.Status == "unchanged") {
		if cacheErr := m.versions.SetexCtx(ctx, fuelVersionKey, rand.Text(), m.versionTTL); cacheErr != nil {
			// shortcut: the old version can survive until expiry, add durable invalidation if that window is unacceptable.
			logx.WithContext(ctx).Errorw("fuel prices committed but cache version update failed", logx.Field("error", cacheErr))
		}
	}
	return err
}

func inPlaceholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

func stringArgs(values []string) []any {
	args := make([]any, len(values))
	for i, value := range values {
		args[i] = value
	}
	return args
}

package model

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

const fuelVersionKey = "mydata:v1:dataver:fuelprice"

var ErrFuelQueryUnavailable = errors.New("fuel query unavailable")

type FuelQueryResult struct {
	Rows       []FuelPrice
	Total      int64
	DataAsOf   sql.NullTime
	IngestedAt sql.NullTime
}

func (m *customFuelPriceModel) LatestResult(ctx context.Context, series string, fuels []string) (FuelQueryResult, error) {
	if len(fuels) == 0 {
		return FuelQueryResult{}, ErrNotFound
	}
	filter := "`series_type` = ? AND `fuel_code` IN (" + inPlaceholders(len(fuels)) + ")"
	query := "WITH matching AS (SELECT effective_date, fuel_code, value_rm FROM fuel_price WHERE " + filter + "), " +
		"page AS (SELECT * FROM matching WHERE effective_date = (SELECT MAX(effective_date) FROM matching)) "
	return m.fuelResult(ctx, "latest:"+series+":"+strings.Join(fuels, ","), query, "0", true, append([]any{series}, stringArgs(fuels)...)...)
}

func (m *customFuelPriceModel) HistoryResult(ctx context.Context, fuel, series string, from, to *time.Time, page, size int) (FuelQueryResult, error) {
	predicates := []string{"fuel_code = ?", "series_type = ?"}
	args := []any{fuel, series}
	fromKey, toKey := "-", "-"
	if from != nil {
		predicates = append(predicates, "effective_date >= ?")
		args = append(args, *from)
		fromKey = from.Format("2006-01-02")
	}
	if to != nil {
		predicates = append(predicates, "effective_date <= ?")
		args = append(args, *to)
		toKey = to.Format("2006-01-02")
	}
	query := "WITH matching AS (SELECT effective_date, fuel_code, value_rm FROM fuel_price WHERE " + strings.Join(predicates, " AND ") + "), " +
		"page AS (SELECT * FROM matching ORDER BY effective_date DESC LIMIT ? OFFSET ?) "
	key := fmt.Sprintf("history:%s:%s:%s:%s:%d:%d", fuel, series, fromKey, toKey, page, size)
	return m.fuelResult(ctx, key, query, "(SELECT COUNT(*) FROM matching)", false, append(args, size, (page-1)*size)...)
}

func (m *customFuelPriceModel) fuelResult(ctx context.Context, key, cte, count string, requireRows bool, args ...any) (FuelQueryResult, error) {
	version, err := m.fuelVersion(ctx)
	if err != nil {
		return FuelQueryResult{}, fmt.Errorf("%w: read cache version: %w", ErrFuelQueryUnavailable, err)
	}

	var result FuelQueryResult
	err = m.QueryRowCtx(ctx, &result, "mydata:v1:fuel:"+key+":"+version, func(ctx context.Context, conn sqlx.SqlConn, dest any) error {
		var rows []struct {
			Date       sql.NullTime    `db:"effective_date"`
			Fuel       sql.NullString  `db:"fuel_code"`
			Value      sql.NullFloat64 `db:"value_rm"`
			Total      int64           `db:"total"`
			DataAsOf   sql.NullTime    `db:"data_as_of"`
			IngestedAt sql.NullTime    `db:"ingested_at"`
		}
		query := cte + "SELECT page.*, " + count + " AS total, " +
			"(SELECT MAX(effective_date) FROM fuel_price) AS data_as_of, " +
			"(SELECT finished_at FROM ingest_run WHERE dataset_id = 'fuelprice' AND status IN ('success', 'unchanged') ORDER BY finished_at DESC, id DESC LIMIT 1) AS ingested_at " +
			"FROM (SELECT 1) AS anchor LEFT JOIN page ON TRUE ORDER BY page.effective_date DESC, page.fuel_code"
		if err := conn.QueryRowsCtx(ctx, &rows, query, args...); err != nil {
			return err
		}
		first := rows[0]
		if requireRows && !first.Date.Valid {
			return ErrNotFound
		}
		out := dest.(*FuelQueryResult)
		out.Total, out.DataAsOf, out.IngestedAt = first.Total, first.DataAsOf, first.IngestedAt
		out.Rows = make([]FuelPrice, 0, len(rows))
		for _, row := range rows {
			if row.Date.Valid {
				out.Rows = append(out.Rows, FuelPrice{EffectiveDate: row.Date.Time, FuelCode: row.Fuel.String, ValueRm: row.Value.Float64})
			}
		}
		return nil
	})
	if err != nil && !errors.Is(err, ErrNotFound) {
		return FuelQueryResult{}, fmt.Errorf("%w: %w", ErrFuelQueryUnavailable, err)
	}
	return result, err
}

func (m *customFuelPriceModel) fuelVersion(ctx context.Context) (string, error) {
	version, err := m.versions.GetCtx(ctx, fuelVersionKey)
	if err != nil || version != "" {
		return version, err
	}
	version = rand.Text()
	created, err := m.versions.SetnxExCtx(ctx, fuelVersionKey, version, m.versionTTL)
	if err != nil || created {
		return version, err
	}
	version, err = m.versions.GetCtx(ctx, fuelVersionKey)
	if err == nil && version == "" {
		err = errors.New("cache version expired during initialization")
	}
	return version, err
}

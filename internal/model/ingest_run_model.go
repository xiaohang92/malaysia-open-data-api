package model

import (
	"context"
	"errors"
	"fmt"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ IngestRunModel = (*customIngestRunModel)(nil)

type (
	// IngestRunModel is an interface to be customized, add more methods here,
	// and implement the added methods in customIngestRunModel.
	IngestRunModel interface {
		ingestRunModel
		LatestForDataset(ctx context.Context, datasetID string) (*IngestRun, error)
		LatestSuccessfulForDataset(ctx context.Context, datasetID string) (*IngestRun, error)
		withSession(session sqlx.Session) IngestRunModel
	}

	customIngestRunModel struct {
		*defaultIngestRunModel
	}
)

// NewIngestRunModel returns a model for the database table.
func NewIngestRunModel(conn sqlx.SqlConn, c cache.CacheConf) IngestRunModel {
	return &customIngestRunModel{
		defaultIngestRunModel: newIngestRunModel(conn, c),
	}
}

func (m *customIngestRunModel) withSession(session sqlx.Session) IngestRunModel {
	return &customIngestRunModel{defaultIngestRunModel: &defaultIngestRunModel{
		CachedConn: m.WithSession(session),
		table:      m.table,
	}}
}

func (m *customIngestRunModel) LatestForDataset(ctx context.Context, datasetID string) (*IngestRun, error) {
	var row IngestRun
	query := fmt.Sprintf("select %s from %s where `dataset_id` = ? order by `finished_at` desc, `id` desc limit 1", ingestRunRows, m.table)
	if err := m.QueryRowNoCacheCtx(ctx, &row, query, datasetID); err != nil {
		if errors.Is(err, sqlx.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &row, nil
}

func (m *customIngestRunModel) LatestSuccessfulForDataset(ctx context.Context, datasetID string) (*IngestRun, error) {
	var row IngestRun
	query := fmt.Sprintf("select %s from %s where `dataset_id` = ? and `status` in ('success', 'unchanged') order by `finished_at` desc, `id` desc limit 1", ingestRunRows, m.table)
	if err := m.QueryRowNoCacheCtx(ctx, &row, query, datasetID); err != nil {
		if errors.Is(err, sqlx.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &row, nil
}

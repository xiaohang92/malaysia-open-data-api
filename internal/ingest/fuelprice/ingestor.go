package fuelprice

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/xiaohang92/malaysia-open-data-api/internal/config"
	"github.com/xiaohang92/malaysia-open-data-api/internal/model"
)

const datasetID = "fuelprice"

type Ingestor struct {
	fetcher *Fetcher
	prices  storeModel
	runs    previousRunReader
	store   *Store
}

type previousRunReader interface {
	LatestSuccessfulForDataset(context.Context, string) (*model.IngestRun, error)
}

func NewIngestor(cfg config.FuelpriceConfig, prices model.FuelPriceModel, runs model.IngestRunModel) *Ingestor {
	return newIngestor(NewFetcher(cfg), prices, runs)
}

func newIngestor(fetcher *Fetcher, prices storeModel, runs previousRunReader) *Ingestor {
	return &Ingestor{fetcher: fetcher, prices: prices, runs: runs, store: NewStore(prices)}
}

func (i *Ingestor) Run(ctx context.Context) error {
	started := time.Now().UTC()
	run := &model.IngestRun{DatasetId: datasetID, StartedAt: started}
	previous, err := i.runs.LatestSuccessfulForDataset(ctx, datasetID)
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		return fmt.Errorf("find previous successful ingest run: %w", err)
	}

	var etag string
	if previous != nil && previous.HttpEtag.Valid {
		etag = previous.HttpEtag.String
	}
	fetched, err := i.fetcher.Fetch(ctx, etag)
	if err != nil {
		var fetchErr *FetchError
		if errors.As(err, &fetchErr) {
			run.HttpStatus = sql.NullInt64{Int64: int64(fetchErr.StatusCode), Valid: true}
		}
		return i.fail(ctx, run, err)
	}
	run.HttpStatus = sql.NullInt64{Int64: int64(fetched.StatusCode), Valid: true}
	if fetched.ETag != "" {
		run.HttpEtag = sql.NullString{String: fetched.ETag, Valid: true}
	} else if fetched.NotModified && previous != nil {
		run.HttpEtag = previous.HttpEtag
	}

	if fetched.NotModified {
		run.Status = "unchanged"
		if previous != nil {
			run.BodySha256 = previous.BodySha256
		}
		return i.saveRun(ctx, run)
	}

	digest := sha256.Sum256(fetched.Body)
	run.BodySha256 = sql.NullString{String: fmt.Sprintf("%x", digest), Valid: true}
	if previous != nil && previous.BodySha256.Valid && previous.BodySha256.String == run.BodySha256.String {
		run.Status = "unchanged"
		return i.saveRun(ctx, run)
	}

	records, warnings, err := Parse(bytes.NewReader(fetched.Body))
	if err != nil {
		return i.fail(ctx, run, fmt.Errorf("parse fuel price CSV: %w", err))
	}
	if len(warnings) > 0 {
		run.Warnings = sql.NullString{String: truncate(strings.Join(warnings, "; "), 1024), Valid: true}
	}
	run.Status = "success"
	run.FinishedAt = time.Now().UTC()
	if err := i.store.Apply(ctx, records, run); err != nil {
		return i.fail(ctx, run, err)
	}
	return nil
}

func (i *Ingestor) fail(ctx context.Context, run *model.IngestRun, cause error) error {
	run.Status = "failed"
	run.FinishedAt = time.Now().UTC()
	run.RowsParsed = 0
	run.RowsInserted = 0
	run.RowsUpdated = 0
	run.RowsUnchanged = 0
	run.RowsMissingUpstream = 0
	run.ErrorMessage = sql.NullString{String: truncate(cause.Error(), 1024), Valid: true}
	if err := i.saveRun(ctx, run); err != nil {
		return errors.Join(cause, fmt.Errorf("record failed ingest run: %w", err))
	}
	return cause
}

func (i *Ingestor) saveRun(ctx context.Context, run *model.IngestRun) error {
	if run.FinishedAt.IsZero() {
		run.FinishedAt = time.Now().UTC()
	}
	return i.prices.ApplyIngest(ctx, nil, run)
}

func truncate(value string, max int) string {
	if len(value) > max {
		return value[:max]
	}
	return value
}

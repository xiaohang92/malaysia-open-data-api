package fuelprice

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"net/http"
	"testing"

	"github.com/xiaohang92/malaysia-open-data-api/internal/model"
)

func TestIngestor304CarriesKnownHashAndETag(t *testing.T) {
	previous := &model.IngestRun{BodySha256: sql.NullString{String: "known-hash", Valid: true}, HttpEtag: sql.NullString{String: `"v1"`, Valid: true}}
	fetcher := newTestFetcher("https://example.invalid/fuelprice.csv", 0)
	fetcher.client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if got := req.Header.Get("If-None-Match"); got != `"v1"` {
			t.Errorf("If-None-Match = %q, want v1", got)
		}
		return response(req, http.StatusNotModified, "", ""), nil
	})
	models := &fakeIngestModels{previous: previous}
	if err := newIngestor(fetcher, models, models).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := models.savedRuns[0]
	if got.Status != "unchanged" || got.BodySha256 != previous.BodySha256 || got.HttpEtag != previous.HttpEtag || got.HttpStatus.Int64 != http.StatusNotModified {
		t.Errorf("saved run = %+v", got)
	}
	if models.listCalls != 0 {
		t.Errorf("ListAllForDataset called %d times on 304", models.listCalls)
	}
}

func TestIngestor200WithSameHashSkipsParsingAndStore(t *testing.T) {
	body := "unchanged response body"
	digest := sha256.Sum256([]byte(body))
	previous := &model.IngestRun{BodySha256: sql.NullString{String: fmt.Sprintf("%x", digest), Valid: true}}
	fetcher := newTestFetcher("https://example.invalid/fuelprice.csv", 0)
	fetcher.client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return response(req, http.StatusOK, `"v2"`, body), nil
	})
	models := &fakeIngestModels{previous: previous}
	if err := newIngestor(fetcher, models, models).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := models.savedRuns[0]
	if got.Status != "unchanged" || got.BodySha256.String != fmt.Sprintf("%x", digest) || got.HttpEtag.String != `"v2"` || got.RowsParsed != 0 {
		t.Errorf("saved run = %+v", got)
	}
	if models.listCalls != 0 {
		t.Errorf("ListAllForDataset called %d times for identical body", models.listCalls)
	}
}

func TestIngestorParsesStoresAndRecordsFailure(t *testing.T) {
	body := "series_type,date,ron95,ron97,diesel\nlevel,1999-01-01,1.10,,\n"
	fetcher := newTestFetcher("https://example.invalid/fuelprice.csv", 0)
	fetcher.client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return response(req, http.StatusOK, `"v1"`, body), nil
	})
	models := &fakeIngestModels{}
	if err := newIngestor(fetcher, models, models).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(models.savedRows) != 1 || len(models.savedRuns) != 1 {
		t.Fatalf("saved %d rows and %d runs, want 1 and 1", len(models.savedRows), len(models.savedRuns))
	}
	success := models.savedRuns[0]
	if success.Status != "success" || success.RowsParsed != 1 || success.RowsInserted != 1 || !success.BodySha256.Valid || !success.Warnings.Valid {
		t.Errorf("success run = %+v", success)
	}

	badFetcher := newTestFetcher("https://example.invalid/fuelprice.csv", 0)
	badFetcher.client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return response(req, http.StatusOK, "", "series_type,date,ron95,ron97,diesel\nlevel,1999-02-30,1.10,,\n"), nil
	})
	badModels := &fakeIngestModels{}
	if err := newIngestor(badFetcher, badModels, badModels).Run(context.Background()); err == nil {
		t.Fatal("Run() succeeded on invalid date")
	}
	failed := badModels.savedRuns[0]
	if failed.Status != "failed" || !failed.ErrorMessage.Valid || !failed.BodySha256.Valid {
		t.Errorf("failed run = %+v", failed)
	}
	if badModels.listCalls != 0 || len(badModels.savedRows) != 0 {
		t.Errorf("invalid input reached store: lists=%d rows=%d", badModels.listCalls, len(badModels.savedRows))
	}
}

type fakeIngestModels struct {
	previous    *model.IngestRun
	previousErr error
	listCalls   int
	savedRows   []model.FuelPrice
	savedRuns   []*model.IngestRun
}

func (m *fakeIngestModels) LatestSuccessfulForDataset(context.Context, string) (*model.IngestRun, error) {
	return m.previous, m.previousErr
}

func (m *fakeIngestModels) ListAllForDataset(context.Context) ([]model.FuelPrice, error) {
	m.listCalls++
	return nil, nil
}

func (m *fakeIngestModels) ApplyIngest(_ context.Context, rows []model.FuelPrice, run *model.IngestRun) error {
	m.savedRows = append(m.savedRows, rows...)
	copy := *run
	m.savedRuns = append(m.savedRuns, &copy)
	return nil
}

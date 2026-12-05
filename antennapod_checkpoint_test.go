package podcasts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	sdk "github.com/beamfall/plugin-sdk"
	_ "modernc.org/sqlite"
)

func TestAntennaPodKeysetQueryPlansDoNotSort(t *testing.T) {
	for _, fixture := range []string{"legacy-2.0.1.sql", "current-3.11.4.sql"} {
		t.Run(fixture, func(t *testing.T) {
			path := seedFixtureDB(t, fixture)
			db, closeDB, err := openReadOnlySQLite(path)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = closeDB() }()
			for name, query := range map[string]string{
				"fresh":  antennaPodStateByMediaIDQuery,
				"resume": antennaPodStateAfterMediaIDQuery,
			} {
				t.Run(name, func(t *testing.T) {
					args := []any(nil)
					if name == "resume" {
						args = []any{int64(1)}
					}
					for _, detail := range antennaPodQueryPlan(t, db, query, args...) {
						if strings.Contains(strings.ToUpper(detail), "TEMP B-TREE") {
							t.Fatalf("query plan uses temporary sorting: %s", detail)
						}
					}
				})
			}
		})
	}
}

func TestAntennaPodKeysetCheckpointResumesOnlySuffix(t *testing.T) {
	const rows = 600
	path := seedAntennaPodRows(t, rows)
	source := NewAntennaPodSource(path, nil).(antennaPodSource)

	var firstPage []sdk.ForeignItem
	var firstCheckpoint string
	stop := errors.New("stop after durable page")
	err := source.Stream(t.Context(), "", func(_ context.Context, page []sdk.ForeignItem, checkpoint string) error {
		firstPage = append(firstPage, page...)
		firstCheckpoint = checkpoint
		return stop
	})
	if !errors.Is(err, stop) {
		t.Fatalf("first page error = %v, want %v", err, stop)
	}
	if len(firstPage) != podcastImportPageItems || firstCheckpoint != antennaPodCheckpointV1Prefix+"256" {
		t.Fatalf("first page = %d items at %q, want %d at %q", len(firstPage), firstCheckpoint, podcastImportPageItems, antennaPodCheckpointV1Prefix+"256")
	}

	var resumed []sdk.ForeignItem
	var checkpoints []string
	err = source.Stream(t.Context(), firstCheckpoint, func(_ context.Context, page []sdk.ForeignItem, checkpoint string) error {
		resumed = append(resumed, page...)
		checkpoints = append(checkpoints, checkpoint)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resumed) != rows-podcastImportPageItems {
		t.Fatalf("resumed items = %d, want %d", len(resumed), rows-podcastImportPageItems)
	}
	for index, item := range resumed {
		wantGUID := fmt.Sprintf("guid-%04d", podcastImportPageItems+index+1)
		if item.ItemState.GUID != wantGUID {
			t.Fatalf("resumed item %d GUID = %q, want %q", index, item.ItemState.GUID, wantGUID)
		}
	}
	if got, want := checkpoints[len(checkpoints)-1], antennaPodCheckpointV1Prefix+strconv.Itoa(rows); got != want {
		t.Fatalf("final checkpoint = %q, want %q", got, want)
	}
}

func TestAntennaPodLegacyCheckpointPreservesOldOrder(t *testing.T) {
	const rows = 600
	path := seedAntennaPodRows(t, rows)
	source := NewAntennaPodSource(path, nil).(antennaPodSource)

	var resumed []sdk.ForeignItem
	var checkpoints []string
	err := source.Stream(t.Context(), "256", func(_ context.Context, page []sdk.ForeignItem, checkpoint string) error {
		resumed = append(resumed, page...)
		checkpoints = append(checkpoints, checkpoint)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resumed) != rows-256 {
		t.Fatalf("numeric resume returned %d items, want %d", len(resumed), rows-256)
	}
	// The fixture's feed URLs are reverse to its primary keys. The legacy
	// URL order therefore resumes at ID rows-256 and counts down to ID 1.
	for index, item := range resumed {
		wantID := rows - 256 - index
		wantGUID := fmt.Sprintf("guid-%04d", wantID)
		if item.ItemState.GUID != wantGUID {
			t.Fatalf("legacy item %d GUID = %q, want %q", index, item.ItemState.GUID, wantGUID)
		}
	}
	if got, want := checkpoints[0], antennaPodLegacyCheckpointPrefix+"512"; got != want {
		t.Fatalf("first migrated checkpoint = %q, want %q", got, want)
	}
	if got, want := checkpoints[len(checkpoints)-1], antennaPodLegacyCheckpointPrefix+strconv.Itoa(rows); got != want {
		t.Fatalf("final migrated checkpoint = %q, want %q", got, want)
	}

	var late []sdk.ForeignItem
	err = source.Stream(t.Context(), antennaPodLegacyCheckpointPrefix+"512", func(_ context.Context, page []sdk.ForeignItem, _ string) error {
		late = append(late, page...)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(late) != rows-512 {
		t.Fatalf("versioned legacy resume returned %d items, want %d", len(late), rows-512)
	}
	for index := range late {
		if late[index].ItemState.GUID != resumed[256+index].ItemState.GUID {
			t.Fatalf("versioned legacy item %d = %q, numeric suffix = %q", index, late[index].ItemState.GUID, resumed[256+index].ItemState.GUID)
		}
	}
}

func TestAntennaPodCheckpointValidationFailsBeforeEmit(t *testing.T) {
	path := seedAntennaPodRows(t, 10)
	source := NewAntennaPodSource(path, nil).(antennaPodSource)
	for _, checkpoint := range []string{
		"bad",
		"-1",
		"antennapod:v0:-1",
		"antennapod:v0:11",
		"antennapod:v1:11",
		"antennapod:v2:1",
	} {
		t.Run(checkpoint, func(t *testing.T) {
			emitted := false
			err := source.Stream(t.Context(), checkpoint, func(context.Context, []sdk.ForeignItem, string) error {
				emitted = true
				return nil
			})
			if err == nil {
				t.Fatalf("checkpoint %q returned nil error", checkpoint)
			}
			if emitted {
				t.Fatalf("checkpoint %q emitted before failing", checkpoint)
			}
		})
	}
}

func BenchmarkAntennaPodLateKeysetResume(b *testing.B) {
	const rows = 10_000
	path := seedAntennaPodRows(b, rows)
	source := NewAntennaPodSource(path, nil).(antennaPodSource)
	checkpoint := antennaPodCheckpointV1Prefix + "9000"
	b.ResetTimer()
	for range b.N {
		count := 0
		err := source.Stream(context.Background(), checkpoint, func(_ context.Context, page []sdk.ForeignItem, _ string) error {
			count += len(page)
			return nil
		})
		if err != nil {
			b.Fatal(err)
		}
		if count != rows-9000 {
			b.Fatalf("resumed rows = %d, want %d", count, rows-9000)
		}
	}
}

func antennaPodQueryPlan(t *testing.T, db *sql.DB, query string, args ...any) []string {
	t.Helper()
	rows, err := db.QueryContext(t.Context(), "EXPLAIN QUERY PLAN "+query, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var details []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		details = append(details, detail)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return details
}

func seedAntennaPodRows(t testing.TB, count int) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "antennapod-many.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.Exec(`
		CREATE TABLE Feeds (id INTEGER PRIMARY KEY, download_url TEXT NOT NULL);
		CREATE TABLE FeedItems (id INTEGER PRIMARY KEY, feed INTEGER NOT NULL, item_identifier TEXT NOT NULL, read INTEGER NOT NULL);
		CREATE TABLE FeedMedia (id INTEGER PRIMARY KEY, feeditem INTEGER NOT NULL, position INTEGER NOT NULL, duration INTEGER NOT NULL);
	`); err != nil {
		t.Fatal(err)
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	for id := 1; id <= count; id++ {
		feedURL := fmt.Sprintf("https://feeds.example.test/%06d.xml", count-id)
		guid := fmt.Sprintf("guid-%04d", id)
		if _, err := tx.Exec(`INSERT INTO Feeds(id, download_url) VALUES (?, ?)`, id, feedURL); err != nil {
			_ = tx.Rollback()
			t.Fatal(err)
		}
		if _, err := tx.Exec(`INSERT INTO FeedItems(id, feed, item_identifier, read) VALUES (?, ?, ?, 0)`, id, id, guid); err != nil {
			_ = tx.Rollback()
			t.Fatal(err)
		}
		if _, err := tx.Exec(`INSERT INTO FeedMedia(id, feeditem, position, duration) VALUES (?, ?, 0, 1)`, id, id); err != nil {
			_ = tx.Rollback()
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	return path
}

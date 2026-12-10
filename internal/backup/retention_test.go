package backup

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func pairKeys(prefix, cluster string, at time.Time, id string) (string, string) {
	base := strings.Join([]string{
		strings.Trim(prefix, "/"),
		cluster,
		at.Format("2006"),
		at.Format("01"),
		at.Format("02"),
		at.Format("20060102T150405Z") + "-" + id,
	}, "/")
	return base + snapshotSuffix, base + manifestSuffix
}

func objectsForPairs(prefix, cluster string, times []time.Time) []Object {
	var objects []Object
	for i, at := range times {
		snapshot, manifest := pairKeys(prefix, cluster, at, string(rune('a'+i)))
		objects = append(objects,
			Object{Key: snapshot, LastModified: at},
			Object{Key: manifest, LastModified: at},
		)
	}
	return objects
}

func TestPruneBackupsDisabled(t *testing.T) {
	store := newMemObjects()
	store.list = objectsForPairs("backups", "cluster-1", []time.Time{time.Unix(1, 0)})
	pruned, err := PruneBackups(context.Background(), store, "backups", "cluster-1", RetentionPolicy{MinSnapshots: 1}, time.Unix(100, 0))
	if err != nil || pruned != 0 || len(store.deletes) != 0 {
		t.Fatalf("pruned=%d err=%v deletes=%v", pruned, err, store.deletes)
	}
}

func TestPruneBackupsKeepsMinimumAndCount(t *testing.T) {
	store := newMemObjects()
	times := []time.Time{
		time.Date(2026, 12, 10, 4, 0, 0, 0, time.UTC),
		time.Date(2026, 12, 10, 3, 0, 0, 0, time.UTC),
		time.Date(2026, 12, 10, 2, 0, 0, 0, time.UTC),
		time.Date(2026, 12, 10, 1, 0, 0, 0, time.UTC),
	}
	store.list = objectsForPairs("backups", "cluster-1", times)
	pruned, err := PruneBackups(context.Background(), store, "backups", "cluster-1",
		RetentionPolicy{MaxSnapshots: 2, MinSnapshots: 1}, time.Date(2026, 12, 10, 5, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("PruneBackups: %v", err)
	}
	if pruned != 2 || len(store.deletes) != 4 {
		t.Fatalf("pruned=%d deletes=%v", pruned, store.deletes)
	}
	for _, key := range store.deletes {
		if !strings.Contains(key, "20261210T010000Z") && !strings.Contains(key, "20261210T020000Z") {
			t.Fatalf("deleted wrong object %q", key)
		}
	}
}

func TestPruneBackupsMinimumFloorWins(t *testing.T) {
	store := newMemObjects()
	times := []time.Time{
		time.Date(2026, 12, 10, 3, 0, 0, 0, time.UTC),
		time.Date(2026, 12, 10, 2, 0, 0, 0, time.UTC),
		time.Date(2026, 12, 10, 1, 0, 0, 0, time.UTC),
	}
	store.list = objectsForPairs("backups", "cluster-1", times)
	pruned, err := PruneBackups(context.Background(), store, "backups", "cluster-1",
		RetentionPolicy{MaxSnapshots: 1, MinSnapshots: 2}, time.Date(2026, 12, 10, 4, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("PruneBackups: %v", err)
	}
	if pruned != 1 || len(store.deletes) != 2 {
		t.Fatalf("pruned=%d deletes=%v", pruned, store.deletes)
	}
	for _, key := range store.deletes {
		if !strings.Contains(key, "20261210T010000Z") {
			t.Fatalf("deleted wrong object %q", key)
		}
	}
}

func TestPruneBackupsMaxAge(t *testing.T) {
	store := newMemObjects()
	times := []time.Time{
		time.Date(2026, 12, 10, 3, 0, 0, 0, time.UTC),
		time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
	}
	store.list = objectsForPairs("backups", "cluster-1", times)
	pruned, err := PruneBackups(context.Background(), store, "backups", "cluster-1",
		RetentionPolicy{MaxAge: 24 * time.Hour, MinSnapshots: 1}, time.Date(2026, 12, 10, 4, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("PruneBackups: %v", err)
	}
	if pruned != 2 || len(store.deletes) != 4 {
		t.Fatalf("pruned=%d deletes=%v", pruned, store.deletes)
	}
}

func TestPruneBackupsScopeAndIncompletePairs(t *testing.T) {
	store := newMemObjects()
	store.list = []Object{
		{Key: "other/cluster-1/2026/12/10/20261210T010000Z-a.snapshot.json.gz"},
		{Key: "other/cluster-1/2026/12/10/20261210T010000Z-a.manifest.json"},
		{Key: "backups/cluster-2/2026/12/10/20261210T010000Z-b.snapshot.json.gz"},
		{Key: "backups/cluster-2/2026/12/10/20261210T010000Z-b.manifest.json"},
		{Key: "backups/cluster-1/2026/12/10/20261210T010000Z-c.snapshot.json.gz"},
	}
	pruned, err := PruneBackups(context.Background(), store, "backups", "cluster-1",
		RetentionPolicy{MaxSnapshots: 1, MinSnapshots: 1}, time.Date(2026, 12, 10, 5, 0, 0, 0, time.UTC))
	if err != nil || pruned != 0 || len(store.deletes) != 0 {
		t.Fatalf("pruned=%d err=%v deletes=%v", pruned, err, store.deletes)
	}
}

func TestPruneBackupsDeleteFailureKeepsBackup(t *testing.T) {
	store := newMemObjects()
	store.deleteErr = errors.New("denied")
	store.list = objectsForPairs("backups", "cluster-1", []time.Time{
		time.Date(2026, 12, 10, 2, 0, 0, 0, time.UTC),
		time.Date(2026, 12, 10, 1, 0, 0, 0, time.UTC),
	})
	pruned, err := PruneBackups(context.Background(), store, "backups", "cluster-1",
		RetentionPolicy{MaxSnapshots: 1, MinSnapshots: 1}, time.Date(2026, 12, 10, 3, 0, 0, 0, time.UTC))
	if err == nil || pruned != 0 {
		t.Fatalf("pruned=%d err=%v", pruned, err)
	}
	if len(store.deletes) != 0 {
		t.Fatalf("deletes = %v", store.deletes)
	}
}

func TestServiceRetentionPrunesAfterUpload(t *testing.T) {
	service, objects, _ := testService(t)
	service.opts.Retention = RetentionPolicy{MaxSnapshots: 1, MinSnapshots: 1}
	oldSnapshot, oldManifest := pairKeys("ans-backups", "cluster-1", time.Date(2026, 11, 27, 1, 0, 0, 0, time.UTC), "old")
	objects.list = []Object{{Key: oldSnapshot}, {Key: oldManifest}}
	status, err := service.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if status.Pruned != 1 || status.RetentionError != "" {
		t.Fatalf("status = %+v", status)
	}
	if len(objects.deletes) != 2 || !strings.Contains(objects.deletes[0], "20261127T010000Z") {
		t.Fatalf("deletes = %v", objects.deletes)
	}
	if got := service.Status().Retention; !got.Enabled || got.MaxSnapshots != 1 || got.MinSnapshots != 1 {
		t.Fatalf("retention status = %+v", got)
	}
}

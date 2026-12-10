package backup

import (
	"context"
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"
	"time"
)

const (
	snapshotSuffix = ".snapshot.json.gz"
	manifestSuffix = ".manifest.json"
	keyTimeLayout  = "20060102T150405Z"
)

// RetentionPolicy controls opt-in pruning. Zero MaxSnapshots and MaxAge disable
// pruning; MinSnapshots is the hard safety floor.
type RetentionPolicy struct {
	MaxSnapshots int
	MaxAge       time.Duration
	MinSnapshots int
}

// Enabled reports whether either limit is configured.
func (p RetentionPolicy) Enabled() bool {
	return p.MaxSnapshots > 0 || p.MaxAge > 0
}

// ObjectDeleteStore is the optional deletion surface used by retention.
type ObjectDeleteStore interface {
	Delete(ctx context.Context, key string) error
}

// PruneBackups removes complete snapshot/manifest pairs under
// prefix/clusterID according to policy. It never touches other prefixes or
// cluster IDs, and it leaves incomplete pairs alone.
func PruneBackups(ctx context.Context, objects ObjectStore, prefix, clusterID string, policy RetentionPolicy, now time.Time) (int, error) {
	if !policy.Enabled() {
		return 0, nil
	}
	deleter, ok := objects.(ObjectDeleteStore)
	if !ok {
		return 0, errors.New("backup object store does not support deletion")
	}
	scope := strings.Trim(prefix, "/") + "/" + clusterID + "/"
	listed, err := objects.List(ctx, scope)
	if err != nil {
		return 0, err
	}

	type pair struct {
		base     string
		snapshot string
		manifest string
		created  time.Time
	}
	pairs := make(map[string]*pair)
	for _, object := range listed {
		if !strings.HasPrefix(object.Key, scope) {
			continue
		}
		var base string
		switch {
		case strings.HasSuffix(object.Key, snapshotSuffix):
			base = strings.TrimSuffix(object.Key, snapshotSuffix)
		case strings.HasSuffix(object.Key, manifestSuffix):
			base = strings.TrimSuffix(object.Key, manifestSuffix)
		default:
			continue
		}
		item := pairs[base]
		if item == nil {
			item = &pair{base: base, created: object.LastModified}
			pairs[base] = item
		}
		if strings.HasSuffix(object.Key, snapshotSuffix) {
			item.snapshot = object.Key
		} else {
			item.manifest = object.Key
		}
		if created, ok := keyCreatedAt(base); ok {
			item.created = created
		} else if object.LastModified.After(item.created) {
			item.created = object.LastModified
		}
	}

	ordered := make([]*pair, 0, len(pairs))
	for _, item := range pairs {
		ordered = append(ordered, item)
	}
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].created.Equal(ordered[j].created) {
			return ordered[i].base > ordered[j].base
		}
		return ordered[i].created.After(ordered[j].created)
	})

	kept := 0
	pruned := 0
	var errs []error
	for _, item := range ordered {
		if item.snapshot == "" || item.manifest == "" || item.created.IsZero() {
			continue
		}
		if kept < policy.MinSnapshots {
			kept++
			continue
		}
		byCount := policy.MaxSnapshots > 0 && kept >= policy.MaxSnapshots
		byAge := policy.MaxAge > 0 && now.Sub(item.created) > policy.MaxAge
		if !byCount && !byAge {
			kept++
			continue
		}
		if err := deleter.Delete(ctx, item.snapshot); err != nil {
			errs = append(errs, fmt.Errorf("delete %s: %w", item.snapshot, err))
			kept++
			continue
		}
		if err := deleter.Delete(ctx, item.manifest); err != nil {
			errs = append(errs, fmt.Errorf("delete %s: %w", item.manifest, err))
			kept++
			continue
		}
		pruned++
	}
	return pruned, errors.Join(errs...)
}

func keyCreatedAt(base string) (time.Time, bool) {
	name := path.Base(base)
	dash := strings.IndexByte(name, '-')
	if dash <= 0 {
		return time.Time{}, false
	}
	created, err := time.Parse(keyTimeLayout, name[:dash])
	if err != nil {
		return time.Time{}, false
	}
	return created, true
}

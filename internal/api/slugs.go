package api

import (
	"fmt"
	"strings"

	"github.com/anchor-safe/ans/internal/model"
)

func resolveCreateIdentity(slugField, legacyName, displayName string) (slug, display string) {
	slug = strings.TrimSpace(slugField)
	legacy := strings.TrimSpace(legacyName)
	display = strings.TrimSpace(displayName)
	if slug == "" {
		slug = legacy
	} else if display == "" && legacy != "" && legacy != slug {
		display = legacy
	}
	if display == "" {
		display = slug
	}
	return slug, display
}

func normalizeMetadata(displayName, description, owner string, tags []string) (string, string, string, []string, error) {
	displayName = strings.TrimSpace(displayName)
	description = strings.TrimSpace(description)
	owner = strings.TrimSpace(owner)
	if !model.ValidDisplayName(displayName) {
		return "", "", "", nil, fmt.Errorf("invalid display name")
	}
	if !model.ValidDescription(description) {
		return "", "", "", nil, fmt.Errorf("description is too long")
	}
	if !model.ValidOwner(owner) {
		return "", "", "", nil, fmt.Errorf("invalid owner")
	}
	normalized, err := model.NormalizeTags(tags)
	if err != nil {
		return "", "", "", nil, fmt.Errorf("invalid tags")
	}
	return displayName, description, owner, normalized, nil
}

func suggestAvailableSlug(base string, taken map[string]struct{}, maxLen int) string {
	if _, exists := taken[base]; !exists {
		return base
	}
	for n := 2; n < 10000; n++ {
		suffix := fmt.Sprintf("-%d", n)
		prefix := base
		if len(prefix)+len(suffix) > maxLen {
			cut := maxLen - len(suffix)
			if cut < 1 {
				cut = 1
			}
			prefix = strings.TrimRight(prefix[:cut], "-.")
			if prefix == "" {
				prefix = "x"
			}
		}
		candidate := prefix + suffix
		if _, exists := taken[candidate]; !exists {
			return candidate
		}
	}
	return base + "-2"
}

func takenSet[T any](names map[string]T) map[string]struct{} {
	out := make(map[string]struct{}, len(names))
	for name := range names {
		out[name] = struct{}{}
	}
	return out
}

func takenStrings(values ...string) map[string]struct{} {
	out := make(map[string]struct{}, len(values))
	for _, value := range values {
		out[value] = struct{}{}
	}
	return out
}

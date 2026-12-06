package server

import (
	"context"
	"strings"
	"sync"
	"time"

	"mangaku/internal/source"
)

type listingKey struct {
	source, kind, query, languages string
	page                           int
	adult                          bool
}

type cachedListing struct {
	listing source.Listing
	expires time.Time
}

type listingCache struct {
	mu      sync.Mutex
	entries map[listingKey]cachedListing
}

func (s *Server) sourceListing(ctx context.Context, src source.Source, kind, query string, page int, langs []string, adult bool) (source.Listing, error) {
	info := src.Info()
	key := listingKey{info.ID, kind, query, strings.Join(langs, ","), page, adult}
	cacheable := info.Kind != "local" && len(query) <= 120
	cache := &s.listings
	if cacheable {
		cache.mu.Lock()
		hit, found := cache.entries[key]
		cache.mu.Unlock()
		if found && time.Now().Before(hit.expires) {
			return hit.listing, nil
		}
	}
	var result source.Listing
	var err error
	switch kind {
	case "popular":
		result, err = src.Popular(ctx, page)
	case "latest":
		result, err = src.Latest(ctx, page)
	default:
		result, err = src.Search(ctx, query, page)
	}
	if !cacheable || err != nil || len(result.Items) > 100 {
		return result, err
	}
	now := time.Now()
	ttl := 2 * time.Minute
	if kind == "search" {
		ttl = 30 * time.Second
	}
	cache.mu.Lock()
	if cache.entries == nil {
		cache.entries = make(map[listingKey]cachedListing)
	}
	if len(cache.entries) >= 256 {
		for key, entry := range cache.entries {
			if !now.Before(entry.expires) {
				delete(cache.entries, key)
			}
		}
	}
	if len(cache.entries) < 256 {
		cache.entries[key] = cachedListing{result, now.Add(ttl)}
	}
	cache.mu.Unlock()
	return result, nil
}

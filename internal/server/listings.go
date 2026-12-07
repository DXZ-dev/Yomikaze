package server

import (
	"context"
	"encoding/json"
	"golang.org/x/sync/singleflight"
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

var liveSearchSlots = make(chan struct{}, 24)

type listingCache struct {
	searches singleflight.Group
	mu       sync.Mutex
	entries  map[listingKey]cachedListing
}

func (s *Server) sourceListing(ctx context.Context, src source.Source, kind, query string, page int, langs []string, adult bool) (source.Listing, error) {
	if kind != "search" || src.Info().Kind == "local" {
		return s.fetchListing(ctx, src, kind, query, page, langs, adult)
	}
	hit, ok := s.recentListing(listingKey{src.Info().ID, kind, query, strings.Join(langs, ","), page, adult})
	if ok {
		return hit, nil
	}
	key, _ := json.Marshal([]any{src.Info().ID, query, page, langs, adult})
	result := s.listings.searches.DoChan(string(key), func() (any, error) {
		shared, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		select {
		case liveSearchSlots <- struct{}{}:
			defer func() { <-liveSearchSlots }()
		case <-shared.Done():
			return source.Listing{}, shared.Err()
		}
		return s.fetchListing(shared, src, kind, query, page, langs, adult)
	})
	select {
	case <-ctx.Done():
		return source.Listing{}, ctx.Err()
	case r := <-result:
		if r.Err != nil {
			return source.Listing{}, r.Err
		}
		return r.Val.(source.Listing), nil
	}
}

func (s *Server) recentListing(key listingKey) (source.Listing, bool) {
	s.listings.mu.Lock()
	defer s.listings.mu.Unlock()
	hit, found := s.listings.entries[key]
	return hit.listing, found && time.Now().Before(hit.expires)
}

func (s *Server) fetchListing(ctx context.Context, src source.Source, kind, query string, page int, langs []string, adult bool) (source.Listing, error) {
	info := src.Info()
	key := listingKey{info.ID, kind, query, strings.Join(langs, ","), page, adult}
	cacheable := info.Kind != "local" && len(query) <= 120
	cache := &s.listings
	if cacheable {
		if hit, ok := s.recentListing(key); ok {
			return hit, nil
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
			if !now.Before(entry.expires.Add(30 * time.Minute)) {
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

// staleSourceListing preserves the last successful result when its source is unavailable.
func (s *Server) staleSourceListing(info source.Info, kind, query string, page int, langs []string, adult bool) (source.Listing, bool) {
	key := listingKey{info.ID, kind, query, strings.Join(langs, ","), page, adult}
	s.listings.mu.Lock()
	defer s.listings.mu.Unlock()
	hit, found := s.listings.entries[key]
	return hit.listing, found && len(hit.listing.Items) > 0 && time.Now().Before(hit.expires.Add(30*time.Minute))
}

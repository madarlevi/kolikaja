// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package stockphotos

import (
	"container/list"
	"sync"
	"time"
)

// Moderators' search answers are kept for a while (docs/DECISIONS.md T-76), so searching the same
// words again (reopening the picker, or the web app and the Android app) and choosing one of the
// results do not spend the source's request budget again.
const (
	searchCacheTTL     = time.Hour
	searchCacheEntries = 256
)

// searchCache is a least-recently-used cache of search answers by source, language and query.
type searchCache struct {
	mu    sync.Mutex
	ll    *list.List
	items map[string]*list.Element
}

type searchItem struct {
	key     string
	src     string
	photos  []Photo
	expires time.Time
}

func newSearchCache() *searchCache {
	return &searchCache{ll: list.New(), items: map[string]*list.Element{}}
}

func searchKey(src, lang, query string) string { return src + "\x00" + lang + "\x00" + query }

// get returns a cached answer (possibly empty) and whether there was one.
func (c *searchCache) get(src, lang, query string, now time.Time) ([]Photo, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.items[searchKey(src, lang, query)]
	if !ok {
		return nil, false
	}
	it := el.Value.(*searchItem)
	if !now.Before(it.expires) {
		c.ll.Remove(el)
		delete(c.items, it.key)
		return nil, false
	}
	c.ll.MoveToFront(el)
	return it.photos, true
}

func (c *searchCache) put(src, lang, query string, photos []Photo, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	key := searchKey(src, lang, query)
	if el, ok := c.items[key]; ok {
		c.ll.Remove(el)
		delete(c.items, key)
	}
	c.items[key] = c.ll.PushFront(&searchItem{key: key, src: src, photos: photos, expires: now.Add(searchCacheTTL)})
	for c.ll.Len() > searchCacheEntries {
		old := c.ll.Back()
		c.ll.Remove(old)
		delete(c.items, old.Value.(*searchItem).key)
	}
}

// photo returns a photo of src with the given ID from a cached answer that has not expired.
func (c *searchCache) photo(src, id string, now time.Time) (Photo, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for el := c.ll.Front(); el != nil; el = el.Next() {
		it := el.Value.(*searchItem)
		if it.src != src || !now.Before(it.expires) {
			continue
		}
		for _, p := range it.photos {
			if p.ID == id {
				return p, true
			}
		}
	}
	return Photo{}, false
}

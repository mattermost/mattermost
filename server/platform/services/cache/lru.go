// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package cache

import (
	"container/list"
	"slices"
	"sync"
	"time"

	"github.com/tinylib/msgp/msgp"
	"github.com/vmihailenco/msgpack/v5"

	"github.com/mattermost/mattermost/server/public/model"
)

// LRU is a thread-safe fixed size LRU cache.
type LRU struct {
	lock                   sync.RWMutex
	size                   int
	len                    int
	currentGeneration      int64
	evictList              *list.List
	items                  map[string]*list.Element
	defaultExpiry          time.Duration
	name                   string
	invalidateClusterEvent model.ClusterEvent

	// tags maps each tag to the keys that carry it, for keys with at most
	// maxIndexedTags tags. wide holds the keys with more tags than that; each
	// keeps its own tag set in entry.wideTags. Both are updated whenever a key
	// is set, removed, evicted or purged, so they never hold a key the cache
	// doesn't.
	tags map[string]map[string]struct{}
	wide map[string]struct{}
}

// maxIndexedTags is the most tags a key can have and still be indexed per
// tag. Indexing a tag costs a map insert under the cache lock when the key is
// set and a delete when it is removed, so a key with thousands of tags (a
// large channel tagged with its members) would hold the lock for
// milliseconds. Such a key instead gets a tag set built before the lock is
// taken, and is added to or removed from the index in one step. RemoveByTag
// checks each of these wide keys with one map lookup.
const maxIndexedTags = 128

// entry is used to hold a value in the evictList.
type entry struct {
	key        string
	value      []byte
	expires    time.Time
	generation int64
	// tags holds the key's tags when there are at most maxIndexedTags of
	// them, and wideTags holds them when there are more. At most one is set.
	tags     []string
	wideTags map[string]struct{}
}

// NewLRU creates an LRU of the given size.
func NewLRU(opts *CacheOptions) Cache {
	return &LRU{
		name:                   opts.Name,
		size:                   opts.Size,
		evictList:              list.New(),
		items:                  make(map[string]*list.Element),
		defaultExpiry:          opts.DefaultExpiry,
		invalidateClusterEvent: opts.InvalidateClusterEvent,
	}
}

// Purge is used to completely clear the cache.
func (l *LRU) Purge() error {
	l.lock.Lock()
	defer l.lock.Unlock()

	l.len = 0
	l.currentGeneration++
	// Purged entries keep their tags until they are set again or removed;
	// untag tolerates the missing index entries.
	l.tags = nil
	l.wide = nil
	return nil
}

// SetWithDefaultExpiry adds the given key and value to the store with the default expiry. If
// the key already exists, it will overwrite the previous value
func (l *LRU) SetWithDefaultExpiry(key string, value any) error {
	return l.SetWithExpiry(key, value, l.defaultExpiry)
}

// SetWithExpiry adds the given key and value to the cache with the given expiry. If the key
// already exists, it will overwrite the previous value
func (l *LRU) SetWithExpiry(key string, value any, ttl time.Duration) error {
	return l.set(key, value, ttl, nil)
}

// SetWithExpiryAndTags adds the given key and value to the cache with the given expiry and
// tags. If the key already exists, it will overwrite the previous value and tags.
func (l *LRU) SetWithExpiryAndTags(key string, value any, ttl time.Duration, tags ...string) error {
	return l.set(key, value, ttl, tags)
}

// RemoveByTag deletes every key that carries the tag and returns the unexpired keys it
// removed.
func (l *LRU) RemoveByTag(tag string) ([]string, error) {
	l.lock.Lock()
	defer l.lock.Unlock()

	var victims []*list.Element
	for key := range l.tags[tag] {
		if ent, ok := l.items[key]; ok {
			victims = append(victims, ent)
		}
	}
	for key := range l.wide {
		if ent, ok := l.items[key]; ok {
			if _, tagged := ent.Value.(*entry).wideTags[tag]; tagged {
				victims = append(victims, ent)
			}
		}
	}

	now := time.Now()
	var removed []string
	for _, ent := range victims {
		e := ent.Value.(*entry)
		if e.generation == l.currentGeneration && (e.expires.IsZero() || now.Before(e.expires)) {
			removed = append(removed, e.key)
		}
		l.removeElement(ent)
	}
	return removed, nil
}

// Get the content stored in the cache for the given key, and decode it into the value interface.
// return ErrKeyNotFound if the key is missing from the cache
func (l *LRU) Get(key string, value any) error {
	return l.get(key, value)
}

func (l *LRU) GetMulti(keys []string, values []any) []error {
	errs := make([]error, 0, len(values))
	for i, key := range keys {
		errs = append(errs, l.get(key, values[i]))
	}

	return errs
}

// Remove deletes the value for a key.
func (l *LRU) Remove(key string) error {
	l.lock.Lock()
	defer l.lock.Unlock()

	if ent, ok := l.items[key]; ok {
		l.removeElement(ent)
	}
	return nil
}

func (l *LRU) RemoveMulti(keys []string) error {
	l.lock.Lock()
	defer l.lock.Unlock()

	// Note, this is a copy of l.Remove. But we want to avoid
	// fine-grained locking for every single removal. Therefore,
	// we copy a bit of code for simplicity.
	for _, key := range keys {
		if ent, ok := l.items[key]; ok {
			l.removeElement(ent)
		}
	}

	return nil
}

// Scan passes the whole slice of keys to the callback in LRU mode.
// We don't need this callback style for LRU, but since we share
// the same interface with Redis, we maintain parity.
func (l *LRU) Scan(f func([]string) error) error {
	l.lock.RLock()
	keys := make([]string, l.len)
	i := 0
	for ent := l.evictList.Back(); ent != nil; ent = ent.Prev() {
		e := ent.Value.(*entry)
		if e.generation == l.currentGeneration {
			keys[i] = e.key
			i++
		}
	}
	l.lock.RUnlock()

	return f(keys)
}

// Len returns the number of items in the cache.
func (l *LRU) Len() (int, error) {
	l.lock.RLock()
	defer l.lock.RUnlock()
	return l.len, nil
}

// GetInvalidateClusterEvent returns the cluster event configured when this cache was created.
func (l *LRU) GetInvalidateClusterEvent() model.ClusterEvent {
	return l.invalidateClusterEvent
}

// Name returns the name of the cache
func (l *LRU) Name() string {
	return l.name
}

func (l *LRU) set(key string, value any, ttl time.Duration, tags []string) error {
	var expires time.Time
	if ttl > 0 {
		expires = time.Now().Add(ttl)
	}

	var buf []byte
	var err error
	// We use a fast path for hot structs.
	if msgpVal, ok := value.(msgp.Marshaler); ok {
		buf, err = msgpVal.MarshalMsg(nil)
	} else {
		// Slow path for other structs.
		buf, err = msgpack.Marshal(value)
	}
	if err != nil {
		return err
	}

	// Build a wide key's tag set before taking the lock, so that the lock is
	// held for one map operation however many tags the key has.
	var wideTags map[string]struct{}
	if len(tags) > maxIndexedTags {
		wideTags = make(map[string]struct{}, len(tags))
		for _, t := range tags {
			wideTags[t] = struct{}{}
		}
		tags = nil
	}

	l.lock.Lock()
	defer l.lock.Unlock()

	// Check for existing item, ignoring expiry since we'd update anyway.
	if ent, ok := l.items[key]; ok {
		l.evictList.MoveToFront(ent)
		e := ent.Value.(*entry)
		e.value = buf
		e.expires = expires
		// Re-setting a live key with the same tags, as GetSession does for
		// every request, leaves the index alone. A purged key was dropped
		// from the index, so it is always re-tagged.
		if e.generation != l.currentGeneration || wideTags != nil || e.wideTags != nil || !slices.Equal(e.tags, tags) {
			l.untag(e)
			e.tags = tags
			e.wideTags = wideTags
			l.tag(e)
		}
		if e.generation != l.currentGeneration {
			e.generation = l.currentGeneration
			l.len++
		}
		return nil
	}

	// Add new item
	ent := &entry{key: key, value: buf, expires: expires, generation: l.currentGeneration, tags: tags, wideTags: wideTags}
	l.tag(ent)
	entry := l.evictList.PushFront(ent)
	l.items[key] = entry
	l.len++

	if l.evictList.Len() > l.size {
		l.removeElement(l.evictList.Back())
	}
	return nil
}

func (l *LRU) get(key string, value any) error {
	val, err := l.getItem(key)
	if err != nil {
		return err
	}

	// We use a fast path for hot structs.
	if msgpVal, ok := value.(msgp.Unmarshaler); ok {
		_, err := msgpVal.UnmarshalMsg(val)
		return err
	}

	// Slow path for other structs.
	return msgpack.Unmarshal(val, value)
}

func (l *LRU) getItem(key string) ([]byte, error) {
	l.lock.Lock()
	defer l.lock.Unlock()

	ent, ok := l.items[key]
	if !ok {
		return nil, ErrKeyNotFound
	}
	e := ent.Value.(*entry)
	if e.generation != l.currentGeneration || (!e.expires.IsZero() && time.Now().After(e.expires)) {
		l.removeElement(ent)
		return nil, ErrKeyNotFound
	}
	l.evictList.MoveToFront(ent)
	return e.value, nil
}

func (l *LRU) removeElement(e *list.Element) {
	l.evictList.Remove(e)
	kv := e.Value.(*entry)
	if kv.generation == l.currentGeneration {
		l.len--
	}
	delete(l.items, kv.key)
	l.untag(kv)
}

// tag adds e's key to the index of each of its tags. The caller must hold the write lock.
func (l *LRU) tag(e *entry) {
	if e.wideTags != nil {
		if l.wide == nil {
			l.wide = make(map[string]struct{})
		}
		l.wide[e.key] = struct{}{}
		return
	}
	if len(e.tags) == 0 {
		return
	}
	if l.tags == nil {
		l.tags = make(map[string]map[string]struct{})
	}
	for _, t := range e.tags {
		keys, ok := l.tags[t]
		if !ok {
			keys = make(map[string]struct{})
			l.tags[t] = keys
		}
		keys[e.key] = struct{}{}
	}
}

// untag removes e's key from the index of each of its tags. The caller must hold the write lock.
func (l *LRU) untag(e *entry) {
	if e.wideTags != nil {
		delete(l.wide, e.key)
	}
	for _, t := range e.tags {
		keys, ok := l.tags[t]
		if !ok {
			continue
		}
		delete(keys, e.key)
		if len(keys) == 0 {
			delete(l.tags, t)
		}
	}
}

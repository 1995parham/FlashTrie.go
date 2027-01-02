package fltrie

import (
	"errors"
	"fmt"
	"iter"

	"github.com/1995parham/FlashTrie.go/pctrie"
	"github.com/1995parham/FlashTrie.go/trie"
)

var (
	ErrAlreadyBuilt  = errors.New("flash trie is already built")
	ErrInvalidHeight = errors.New("route is longer than config KeyBits")
	ErrInvalidRoute  = errors.New("encoded route length does not match config KeyBits")
)

// Adapter encodes a query key into a full-length binary string for lookup.
type Adapter[K any] interface {
	Encode(key K) (string, error)
	KeyBits() uint
}

// Config holds the parameters for a FlashTrie.
type Config struct {
	KeyBits   uint // total key length in bits (32 for IPv4, 128 for IPv6, etc.)
	Stride    uint // bits per subdivision level (default: 8)
	CompSize  int  // pctrie compression factor (default: 2)
	TrieDepth uint // number of stride-levels covered by direct trie (default: 2)
}

type hashElement[V any] struct {
	pctrie *pctrie.PCTrie[V]
	value  *V // root value of the subtrie
}

// FLTrie represents flash trie structure.
type FLTrie[K, V any] struct {
	adapter Adapter[K]
	config  Config
	trie    *trie.Trie[V]
	pctries []map[string]*hashElement[V]
	built   bool
}

// New creates empty and unbuilt flash trie.
func New[K, V any](adapter Adapter[K], cfg Config) *FLTrie[K, V] {
	// Calculate number of pctrie levels
	numDivideLevels := cfg.KeyBits / cfg.Stride
	if cfg.KeyBits%cfg.Stride != 0 {
		numDivideLevels++
	}

	// The extra level holds the routes that are as long as the key itself (a /32 in IPv4).
	numPCTrieLevels := numDivideLevels - cfg.TrieDepth + 1

	return &FLTrie[K, V]{
		adapter: adapter,
		config:  cfg,
		built:   false,
		trie:    trie.New[V](),
		pctries: make([]map[string]*hashElement[V], numPCTrieLevels),
	}
}

// Add adds new route into unbuilt flash trie.
// Given route must be in binary regex format e.g. *, 11*.
func (fl *FLTrie[K, V]) Add(route string, value V) error {
	if fl.built {
		return ErrAlreadyBuilt
	}

	fl.trie.Add(route, value)

	return nil
}

// Build builds flash trie multi-level hierarchy.
// Routes can have any length up to KeyBits; a longer one fails with ErrInvalidHeight.
func (fl *FLTrie[K, V]) Build() error {
	// Height counts the nodes on the longest path, so it is one more than the longest route.
	if longest := fl.trie.Height - 1; longest > fl.config.KeyBits {
		return fmt.Errorf("%w: longest route has %d bits, keys have %d", ErrInvalidHeight, longest, fl.config.KeyBits)
	}

	if fl.built {
		return ErrAlreadyBuilt
	}

	fl.built = true

	tries := fl.trie.Divide(fl.config.Stride)

	numLevels := uint(len(tries))
	for lvl := fl.config.TrieDepth; lvl < numLevels; lvl++ {
		idx := lvl - fl.config.TrieDepth

		fl.pctries[idx] = make(map[string]*hashElement[V])
		for _, sub := range tries[lvl] {
			fl.pctries[idx][sub.Prefix] = &hashElement[V]{
				pctrie: pctrie.New[V](sub, fl.config.CompSize),
				value:  sub.Root.Value,
			}
		}
	}

	return nil
}

// All returns an iterator over all (prefix, value) pairs stored in the trie.
func (fl *FLTrie[K, V]) All() iter.Seq2[string, V] {
	return fl.trie.All()
}

// Lookup looks up given key and returns found value.
func (fl *FLTrie[K, V]) Lookup(key K) (V, bool, error) {
	var zero V

	if !fl.built {
		return zero, false, nil
	}

	route, err := fl.adapter.Encode(key)
	if err != nil {
		return zero, false, fmt.Errorf("adapter encode: %w", err)
	}

	if uint(len(route)) != fl.config.KeyBits {
		return zero, false, fmt.Errorf("%w: got %d, want %d", ErrInvalidRoute, len(route), fl.config.KeyBits)
	}

	firstLevelBits := fl.config.TrieDepth * fl.config.Stride

	var result V

	hasResult := false

	// Level 1 (direct trie)
	if val, found := fl.trie.Lookup(route[:firstLevelBits]); found {
		result = val
		hasResult = true
	}

	// Dynamic pctrie levels: a deeper level holds longer routes, so its result wins.
	for i := range fl.pctries {
		val, found, err := fl.lookupLevel(i, route)
		if err != nil {
			return zero, false, err
		}

		if found {
			result, hasResult = val, true
		}
	}

	return result, hasResult, nil
}

// lookupLevel looks up an encoded key in one pctrie level.
func (fl *FLTrie[K, V]) lookupLevel(idx int, route string) (V, bool, error) {
	var zero V

	lvl := uint(idx) + fl.config.TrieDepth // nolint: gosec
	prefixEnd := min(lvl*fl.config.Stride, fl.config.KeyBits)

	he, ok := fl.pctries[idx][route[:prefixEnd]]
	if !ok {
		return zero, false, nil
	}

	// At the last level nothing is left of the key, and only the root of the subtrie can match.
	if prefixEnd < fl.config.KeyBits {
		val, found, err := he.pctrie.Lookup(route[prefixEnd:])
		if err != nil {
			return zero, false, fmt.Errorf("level %d lookup: %w", lvl, err)
		}

		if found {
			return val, true, nil
		}
	}

	if he.value != nil {
		return *he.value, true, nil
	}

	return zero, false, nil
}

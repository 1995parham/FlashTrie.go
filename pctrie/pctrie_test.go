package pctrie_test

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/1995parham/FlashTrie.go/pctrie"
	"github.com/1995parham/FlashTrie.go/trie"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBasic2(t *testing.T) {
	t.Parallel()

	tr := trie.New[string]()

	tr.Add("*", "A")
	tr.Add("1*", "B")
	tr.Add("00*", "C")
	tr.Add("11*", "D")
	tr.Add("100*", "E")

	pc := pctrie.New[string](tr, 4)
	assert.Equal(t, "101", pc.Bitmap.String())

	for i := range pc.Bitmap.Len() {
		if pc.Bitmap.Get(i) {
			require.NotEmpty(t, pc.NextHops[i], "Invalid NextHops at %d", i)
		} else {
			require.Empty(t, pc.NextHops[i], "Invalid NextHops at %d", i)
		}
	}
}

// TestAgainstTrie compares random compressed tries with the tries they come from.
func TestAgainstTrie(t *testing.T) {
	t.Parallel()

	const bits = 5

	rnd := rand.New(rand.NewPCG(1, 2)) // nolint: gosec

	for _, compSize := range []int{2, 4, 8} {
		for range 300 {
			tr := trie.New[string]()
			tr.Height = bits + 1

			for range rnd.IntN(8) {
				length := rnd.IntN(bits + 1)
				route := fmt.Sprintf("%0*b", bits, rnd.IntN(1<<bits))[:length] + "*"
				tr.Add(route, route)
			}

			pc := pctrie.New[string](tr, compSize)

			for key := range 1 << bits {
				route := fmt.Sprintf("%0*b", bits, key)

				got, found, err := pc.Lookup(route)
				require.NoError(t, err)

				// The value of the root is not in the bitmap: fltrie keeps it beside the compressed trie.
				if !found && tr.Root.Value != nil {
					got, found = *tr.Root.Value, true
				}

				want, wantFound := tr.Lookup(route)
				require.Equal(t, wantFound, found, "compSize %d, key %s", compSize, route)
				require.Equal(t, want, got, "compSize %d, key %s", compSize, route)
			}
		}
	}
}

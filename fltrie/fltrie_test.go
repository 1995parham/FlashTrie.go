package fltrie_test

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"net/netip"
	"strings"
	"testing"

	"github.com/1995parham/FlashTrie.go/fltrie"
	"github.com/1995parham/FlashTrie.go/ipv4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func buildTestFLTrie(t *testing.T) *fltrie.FLTrie[netip.Addr, string] {
	t.Helper()

	fl := fltrie.New[netip.Addr, string](ipv4.NewAdapter(), ipv4.DefaultConfig())

	routes := []struct{ cidr, nh string }{
		{"0.0.0.0/31", "A"},
		{"192.168.73.0/24", "B"},
		{"192.168.75.0/24", "C"},
		{"192.168.72.0/24", "D"},
		{"192.0.0.0/8", "E"},
		{"172.0.0.0/8", "F"},
	}

	for _, r := range routes {
		parsed, err := ipv4.ParseCIDR(r.cidr)
		require.NoError(t, err)
		require.NoError(t, fl.Add(parsed, r.nh))
	}

	require.NoError(t, fl.Build())

	return fl
}

func TestBasic(t *testing.T) {
	t.Parallel()

	fl := buildTestFLTrie(t)

	result, found, err := fl.Lookup(netip.MustParseAddr("192.168.73.10"))
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, "B", result)
}

func TestAddAfterBuild(t *testing.T) {
	t.Parallel()

	fl := buildTestFLTrie(t)

	err := fl.Add("1*", "X")
	require.ErrorIs(t, err, fltrie.ErrAlreadyBuilt)
}

func TestBuildTooLongRoute(t *testing.T) {
	t.Parallel()

	fl := fltrie.New[netip.Addr, string](ipv4.NewAdapter(), ipv4.DefaultConfig())
	require.NoError(t, fl.Add(strings.Repeat("1", 33)+"*", "A"))

	err := fl.Build()
	require.ErrorIs(t, err, fltrie.ErrInvalidHeight)
}

func TestEmptyTable(t *testing.T) {
	t.Parallel()

	fl := fltrie.New[netip.Addr, string](ipv4.NewAdapter(), ipv4.DefaultConfig())
	require.NoError(t, fl.Build())

	_, found, err := fl.Lookup(netip.MustParseAddr("192.168.73.10"))
	require.NoError(t, err)
	assert.False(t, found)
}

// TestEveryPrefixLength builds one table for each prefix length, with the default route beside it.
func TestEveryPrefixLength(t *testing.T) {
	t.Parallel()

	inside := netip.MustParseAddr("192.168.73.10")
	outside := netip.MustParseAddr("64.0.0.1")

	for bits := range 33 {
		fl := fltrie.New[netip.Addr, string](ipv4.NewAdapter(), ipv4.DefaultConfig())

		for cidr, hop := range map[string]string{"0.0.0.0/0": "default", fmt.Sprintf("%s/%d", inside, bits): "route"} {
			if bits == 0 && hop == "default" {
				continue
			}

			route, err := ipv4.ParseCIDR(cidr)
			require.NoError(t, err)
			require.NoError(t, fl.Add(route, hop))
		}

		require.NoError(t, fl.Build(), "/%d", bits)

		hop, found, err := fl.Lookup(inside)
		require.NoError(t, err)
		assert.True(t, found)
		assert.Equal(t, "route", hop, "/%d", bits)

		if bits > 0 {
			hop, found, err = fl.Lookup(outside)
			require.NoError(t, err)
			assert.True(t, found)
			assert.Equal(t, "default", hop, "/%d", bits)
		}
	}
}

// TestAgainstLinearSearch compares random tables with a search through all the routes.
func TestAgainstLinearSearch(t *testing.T) {
	t.Parallel()

	rnd := rand.New(rand.NewPCG(1, 2)) // nolint: gosec

	// The addresses stay in a few networks, so that the routes overlap.
	randomAddr := func() netip.Addr {
		return netip.AddrFrom4([4]byte{10, byte(rnd.IntN(3)), byte(rnd.IntN(3)), byte(rnd.IntN(256))})
	}

	for range 200 {
		fl := fltrie.New[netip.Addr, string](ipv4.NewAdapter(), ipv4.DefaultConfig())
		routes := make(map[netip.Prefix]string)

		for range rnd.IntN(30) {
			prefix := netip.PrefixFrom(randomAddr(), rnd.IntN(33)).Masked()
			routes[prefix] = prefix.String()
		}

		for prefix, hop := range routes {
			route, err := ipv4.ParseCIDR(prefix.String())
			require.NoError(t, err)
			require.NoError(t, fl.Add(route, hop))
		}

		require.NoError(t, fl.Build())

		for range 100 {
			addr := randomAddr()
			want, longest := "", -1

			for prefix, hop := range routes {
				if prefix.Contains(addr) && prefix.Bits() > longest {
					want, longest = hop, prefix.Bits()
				}
			}

			got, found, err := fl.Lookup(addr)
			require.NoError(t, err)
			require.Equal(t, longest >= 0, found, "%s in %v", addr, routes)
			require.Equal(t, want, got, "%s in %v", addr, routes)
		}
	}
}

func TestBuildTwice(t *testing.T) {
	t.Parallel()

	fl := buildTestFLTrie(t)

	err := fl.Build()
	require.ErrorIs(t, err, fltrie.ErrAlreadyBuilt)
}

func TestAll(t *testing.T) {
	t.Parallel()

	fl := buildTestFLTrie(t)

	got := maps.Collect(fl.All())

	// 6 explicit routes + the trie root inherits a value during construction
	assert.GreaterOrEqual(t, len(got), 6, "should iterate over at least the 6 added routes")
}

func BenchmarkBuild(b *testing.B) {
	routes := []struct{ cidr, nh string }{
		{"0.0.0.0/31", "A"},
		{"192.168.73.0/24", "B"},
		{"192.168.75.0/24", "C"},
		{"192.168.72.0/24", "D"},
		{"192.0.0.0/8", "E"},
		{"172.0.0.0/8", "F"},
	}

	parsedRoutes := make([]struct{ route, nh string }, len(routes))

	for i, r := range routes {
		parsed, err := ipv4.ParseCIDR(r.cidr)
		if err != nil {
			b.Fatal(err)
		}

		parsedRoutes[i] = struct{ route, nh string }{parsed, r.nh}
	}

	b.ResetTimer()

	for b.Loop() {
		fl := fltrie.New[netip.Addr, string](ipv4.NewAdapter(), ipv4.DefaultConfig())
		for _, r := range parsedRoutes {
			_ = fl.Add(r.route, r.nh)
		}

		_ = fl.Build()
	}
}

func BenchmarkLookup(b *testing.B) {
	fl := fltrie.New[netip.Addr, string](ipv4.NewAdapter(), ipv4.DefaultConfig())

	routes := []struct{ cidr, nh string }{
		{"0.0.0.0/31", "A"},
		{"192.168.73.0/24", "B"},
		{"192.168.75.0/24", "C"},
		{"192.168.72.0/24", "D"},
		{"192.0.0.0/8", "E"},
		{"172.0.0.0/8", "F"},
	}

	for _, r := range routes {
		parsed, err := ipv4.ParseCIDR(r.cidr)
		if err != nil {
			b.Fatal(err)
		}

		_ = fl.Add(parsed, r.nh)
	}

	if err := fl.Build(); err != nil {
		b.Fatal(err)
	}

	addr := netip.MustParseAddr("192.168.73.10")

	b.ResetTimer()

	for b.Loop() {
		_, _, _ = fl.Lookup(addr)
	}
}

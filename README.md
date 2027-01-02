# FlashTrie.go

<p align="center">
<img alt="FlashTrie: the longest prefix, found fast, in Go. A panda in running clothes runs along a bright path of five nodes in a tree." src=".github/assets/banner.webp" width="100%">
</p>

[![ci](https://img.shields.io/github/actions/workflow/status/1995parham/FlashTrie.go/test.yaml?branch=main&style=flat-square&logo=githubactions&logoColor=white&label=ci)](https://github.com/1995parham/FlashTrie.go/actions/workflows/test.yaml)
[![coverage](https://img.shields.io/codecov/c/gh/1995parham/FlashTrie.go?style=flat-square&logo=codecov&logoColor=white)](https://codecov.io/gh/1995parham/FlashTrie.go)
[![Go reference](https://img.shields.io/badge/go-reference-00ADD8?style=flat-square&logo=go&logoColor=white)](https://pkg.go.dev/github.com/1995parham/FlashTrie.go)
[![License: GPL-3.0](https://img.shields.io/badge/license-GPL--3.0-A78BFA?style=flat-square)](LICENSE)

A router has many routes, and for each packet it needs the most specific one that fits. This is called longest-prefix matching. FlashTrie.go does it in Go with [FlashTrie](https://doi.org/10.1109/TNET.2012.2188643), an algorithm made for hardware that routes more than 100 Gb/s.

- 🎯 **Any kind of key.** IPv4, IPv6 and geohash are ready. Another kind needs two small methods.
- 🧬 **Real types.** The table is generic, so a lookup gives you your own type back.
- 📦 **Small steps.** The longest part of a key is checked with hash maps, not bit by bit.
- ✅ **Tested against a plain search.** Random tables must give the same answer as a check of every route.

## Quick start

```bash
go get github.com/1995parham/FlashTrie.go@latest
```

Add the routes, build the table once, then look up as often as you like:

```go
package main

import (
	"fmt"
	"log"
	"net/netip"

	"github.com/1995parham/FlashTrie.go/fltrie"
	"github.com/1995parham/FlashTrie.go/ipv4"
)

func main() {
	table := fltrie.New[netip.Addr, string](ipv4.NewAdapter(), ipv4.DefaultConfig())

	for cidr, hop := range map[string]string{"0.0.0.0/0": "A", "192.168.73.0/24": "B"} {
		route, err := ipv4.ParseCIDR(cidr)
		if err != nil {
			log.Fatal(err)
		}

		if err := table.Add(route, hop); err != nil {
			log.Fatal(err)
		}
	}

	if err := table.Build(); err != nil {
		log.Fatal(err)
	}

	hop, found, err := table.Lookup(netip.MustParseAddr("192.168.73.10"))
	fmt.Println(hop, found, err) // B true <nil>
}
```

> [!NOTE]
> A table cannot change after `Build`. When your routes change, make a new one.

### Try it without code

From a clone of this repository, this asks for a file of routes. Type `sample` for [`sample.yml`](sample.yml):

```console
$ go run ./cmd/flashtrie
Routes file name (without .yml extension): sample
>>> lookup 192.168.73.10 8.8.8.8
192.168.73.10 -> B
8.8.8.8 -> A
```

## Keys

| Package | Key | Bits | Good for |
| --- | --- | --- | --- |
| `ipv4` | `netip.Addr` | 32 | IPv4 routes |
| `ipv6` | `netip.Addr` | 128 | IPv6 routes |
| `geohash` | `geohash.Coord` | 60 | finding the region of a place |

<details>
<summary><b>IPv6 and geohash examples</b></summary>

<br>

```go
routes := fltrie.New[netip.Addr, string](ipv6.NewAdapter(), ipv6.DefaultConfig())

route, _ := ipv6.ParseCIDR("2001:db8::/32")
routes.Add(route, "next-hop-A")
routes.Build()

hop, found, _ := routes.Lookup(netip.MustParseAddr("2001:db8::1")) // next-hop-A true
```

```go
regions := fltrie.New[geohash.Coord, string](geohash.NewAdapter(12), geohash.DefaultConfig())

region, _ := geohash.ParseGeohash("u4pru") // Aalborg, Denmark
regions.Add(region, "Aalborg")
regions.Build()

name, found, _ := regions.Lookup(geohash.Coord{Lat: 57.64911, Lng: 10.40744}) // Aalborg true
```

</details>

For your own kind of key, write an adapter that turns it into a string of `0` and `1` with a fixed length:

```go
type Adapter[K any] interface {
	Encode(key K) (string, error)
	KeyBits() uint
}
```

## How it works

```mermaid
flowchart LR
    K(["192.168.73.10"]) -->|32 bits| T["bits 1 to 16<br/>a plain trie"]
    T --> H1["bits 17 to 24<br/>hash map, small trie"]
    H1 --> H2["bits 25 to 32<br/>hash map, small trie"]
    H2 --> R(["the longest match wins"])

    classDef key fill:#FDE047,stroke:#854D0E,color:#1F1300
    classDef step fill:#67E8F9,stroke:#0E7490,color:#082F49
    class K,R key
    class T,H1,H2 step
```

`Build` cuts one big tree into levels of 8 bits. The first levels stay a plain tree. In the later ones, a hash map finds the right small tree by the bits before it, and that tree is packed into a bitmap. `fltrie.Config` sets the size of a level and how many levels stay plain.

| Package | What it has |
| --- | --- |
| `fltrie` | the table: `New`, `Add`, `Build`, `Lookup`, `All` |
| `trie` | the plain binary trie, and how it is cut into levels |
| `pctrie` | the small packed trie with its bitmap |

## Development

```bash
just test    # the tests, with coverage
just bench   # the benchmarks
just lint    # golangci-lint
```

## Reference

M. Bando, Y. Lin and H. J. Chao, "FlashTrie: Beyond 100-Gb/s IP Route Lookup Using Hash-Based Prefix-Compressed Trie", IEEE/ACM Transactions on Networking 20(4), 2012, pages 1262 to 1275.

## License

[GPL-3.0](LICENSE). The illustration in the banner was made with an image model.

package tour

import (
	"fmt" // an import path is one string token
	"strings"
)

type Store interface{ Get(id ID) *Counter } // exported interface with an exported method

type store interface{ get() int } // interface

type Counter struct { // exported struct
	Name  string // exported field
	count int    // field
}

type counter struct{ n int } // struct

type ID string // other type definition: only structs and interfaces have exported colors

const Limit = 10 // exported package constant

const limit = 5 // package constant

var Registry = map[ID]*Counter{} // exported package variable

var registry = map[string]int{} // package variable

func (c *Counter) Add(words []string) int { // c is the receiver, words a parameter
	const step = 1            // local constant
	added := 0                // declared at the function's top level: not scoped
	for _, w := range words { // w is declared by the for: scoped, it ends with the loop
		if w := strings.TrimSpace(w); w != "" { // the inner w shadows the loop's w, at both places
			added += step
		}
	}
	c.count = min(c.count+added, Limit) // min below shadows the built-in, so this use is marked too
	return len(words)                   // len is built in
}

func Print(c *Counter) { fmt.Println(c.Name) } // exported function; fmt is a package

func total() int { return limit + len(registry) } // function

func min(a, b int) int { // shadows the built-in min
	if a < b {
		return a
	}
	return b
}

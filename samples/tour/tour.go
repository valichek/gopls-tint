package tour

import (
	"fmt"
	"strings"
)

type Store interface{ Get(id ID) *Counter }

type store interface{ get() int }

type Counter struct {
	Name  string
	count int
}

type counter struct{ n int }

type ID string

const Limit = 10

const limit = 5

const max = 3

var Registry = map[ID]*Counter{}

var registry = map[string]int{}

func (c *Counter) Add(words []string) int {
	const step = 1
	added := 0
	for _, w := range words {
		if w := strings.TrimSpace(w); w != "" {
			added += step
		}
	}
	c.count = min(c.count+added, Limit)
	return len(words)
}

func Print(c *Counter) { fmt.Println(c.Name) }

func total() int { return limit + len(registry) }

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

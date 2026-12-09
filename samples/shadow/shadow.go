package shadow

import "strings"

type Counter struct {
	Name  string
	count int
}

const Limit = 10

var registry = map[string]*Counter{}

func (c *Counter) Add(words []string) int {
	added := 0
	for _, w := range words {
		if w := strings.TrimSpace(w); w != "" && added < Limit {
			added++
		}
	}
	c.count = min(c.count+added, Limit)
	registry[c.Name] = c
	return c.count
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

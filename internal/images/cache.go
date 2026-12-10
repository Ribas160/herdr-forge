package images

import "slices"

// Cache keeps decoded pictures by URL, least recently used first out, within a byte budget.
type Cache struct {
	budget int64
	used   int64
	order  []string
	items  map[string]Picture
}

func NewCache(budget int64) *Cache {
	return &Cache{budget: budget, items: map[string]Picture{}}
}

func (c *Cache) Get(key string) (Picture, bool) {
	picture, ok := c.items[key]

	if ok {
		c.touch(key)
	}

	return picture, ok
}

// Put stores a picture and returns the keys it pushed out. A picture over the whole budget is not kept.
func (c *Cache) Put(key string, picture Picture) []string {
	c.remove(key)

	if picture.Cost() > c.budget {
		return []string{key}
	}

	var evicted []string

	for c.used+picture.Cost() > c.budget && len(c.order) > 0 {
		oldest := c.order[0]
		c.remove(oldest)
		evicted = append(evicted, oldest)
	}

	c.items[key] = picture
	c.order = append(c.order, key)
	c.used += picture.Cost()

	return evicted
}

func (c *Cache) touch(key string) {
	c.order = append(slices.DeleteFunc(c.order, func(k string) bool { return k == key }), key)
}

func (c *Cache) remove(key string) {
	picture, ok := c.items[key]

	if !ok {
		return
	}

	delete(c.items, key)
	c.order = slices.DeleteFunc(c.order, func(k string) bool { return k == key })
	c.used -= picture.Cost()
}

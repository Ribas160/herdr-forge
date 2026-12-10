package images

import (
	"image"
	"reflect"
	"testing"
)

func picture(bytes int) Picture {
	return Picture{Data: make([]byte, bytes)}
}

func TestCacheEvictsLeastRecentlyUsed(t *testing.T) {
	cache := NewCache(100)
	cache.Put("a", picture(40))
	cache.Put("b", picture(40))
	cache.Get("a")

	evicted := cache.Put("c", picture(40))

	if !reflect.DeepEqual(evicted, []string{"b"}) {
		t.Errorf("evicted %v, want b", evicted)
	}

	for key, want := range map[string]bool{"a": true, "b": false, "c": true} {
		if _, ok := cache.Get(key); ok != want {
			t.Errorf("Get(%s) ok = %v, want %v", key, ok, want)
		}
	}
}

func TestCacheRefusesPicturesOverTheBudget(t *testing.T) {
	cache := NewCache(100)
	cache.Put("a", picture(10))

	if evicted := cache.Put("huge", Picture{Image: image.NewNRGBA(image.Rect(0, 0, 10, 10))}); !reflect.DeepEqual(evicted, []string{"huge"}) {
		t.Errorf("evicted %v, want the huge picture itself", evicted)
	}

	if _, ok := cache.Get("a"); !ok {
		t.Error("a small picture was dropped for one that never fit")
	}
}

func TestCacheReplacesAKey(t *testing.T) {
	cache := NewCache(100)
	cache.Put("a", picture(60))
	cache.Put("a", picture(60))

	if cache.used != 60 || len(cache.order) != 1 {
		t.Errorf("used %d, order %v after replacing a", cache.used, cache.order)
	}
}

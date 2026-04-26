package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"golang.org/x/sync/semaphore"
)

const (
	apiBase     = "https://hacker-news.firebaseio.com/v0"
	maxStories  = 50
	maxParallel = 10
	httpTimeout = 10 * time.Second
)

type Item struct {
	ID          int    `json:"id"`
	Type        string `json:"type"`
	By          string `json:"by"`
	Time        int64  `json:"time"`
	Title       string `json:"title"`
	URL         string `json:"url"`
	Score       int    `json:"score"`
	Descendants int    `json:"descendants"`
	Kids        []int  `json:"kids"`
	Text        string `json:"text"`
	Dead        bool   `json:"dead"`
	Deleted     bool   `json:"deleted"`
	Parent      int    `json:"parent"`

	Failed bool `json:"-"`
}

type HNClient interface {
	TopStories(ctx context.Context) ([]int, error)
	Item(ctx context.Context, id int) (*Item, error)
}

type httpClient struct {
	hc *http.Client
}

func NewHNClient() HNClient {
	return &httpClient{hc: &http.Client{Timeout: httpTimeout}}
}

func (c *httpClient) TopStories(ctx context.Context) ([]int, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, apiBase+"/topstories.json", nil)
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("topstories: status %d", resp.StatusCode)
	}
	var ids []int
	if err := json.NewDecoder(resp.Body).Decode(&ids); err != nil {
		return nil, err
	}
	return ids, nil
}

func (c *httpClient) Item(ctx context.Context, id int) (*Item, error) {
	url := fmt.Sprintf("%s/item/%d.json", apiBase, id)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("item %d: status %d", id, resp.StatusCode)
	}
	var it Item
	if err := json.NewDecoder(resp.Body).Decode(&it); err != nil {
		return nil, err
	}
	return &it, nil
}

type Cache struct {
	mu    sync.Mutex
	items map[int]*Item
}

func NewCache() *Cache { return &Cache{items: make(map[int]*Item)} }

func (c *Cache) Get(id int) (*Item, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	it, ok := c.items[id]
	return it, ok
}

func (c *Cache) Put(it *Item) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.items[it.ID] = it
}

// FetchItems fetches the given ids in parallel (limited) using the cache.
// Returns items in the same order as ids. Failed items have Failed=true and
// minimal fields.
func FetchItems(ctx context.Context, client HNClient, cache *Cache, ids []int) []*Item {
	out := make([]*Item, len(ids))
	sem := semaphore.NewWeighted(maxParallel)
	var wg sync.WaitGroup
	for i, id := range ids {
		if it, ok := cache.Get(id); ok {
			out[i] = it
			continue
		}
		wg.Add(1)
		i, id := i, id
		go func() {
			defer wg.Done()
			if err := sem.Acquire(ctx, 1); err != nil {
				out[i] = &Item{ID: id, Failed: true, Title: "<failed to load>"}
				return
			}
			defer sem.Release(1)
			it, err := client.Item(ctx, id)
			if err != nil || it == nil {
				out[i] = &Item{ID: id, Failed: true, Title: "<failed to load>"}
				return
			}
			cache.Put(it)
			out[i] = it
		}()
	}
	wg.Wait()
	return out
}

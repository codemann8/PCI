package procs

import (
	"runtime"
	"sync"
)

// Icons loads executable icons as PNG bytes on one background thread and
// caches them by path. A nil entry means the OS had no icon; the UI shows
// a generic one.
type Icons struct {
	mu      sync.Mutex
	cache   map[string][]byte
	waiting map[string][]func([]byte)
	reqs    chan string
}

// NewIcons starts the loader thread.
func NewIcons() *Icons {
	c := &Icons{cache: map[string][]byte{}, waiting: map[string][]func([]byte){}, reqs: make(chan string, 1024)}
	go c.worker()
	return c
}

// Cached returns a loaded icon. ok is false when it has not been loaded yet.
func (c *Icons) Cached(path string) (png []byte, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	png, ok = c.cache[path]
	return png, ok
}

// Load calls done from the loader thread once the icon is known.
func (c *Icons) Load(path string, done func([]byte)) {
	c.mu.Lock()
	if png, ok := c.cache[path]; ok {
		c.mu.Unlock()
		done(png)
		return
	}
	first := len(c.waiting[path]) == 0
	c.waiting[path] = append(c.waiting[path], done)
	c.mu.Unlock()
	if first {
		c.reqs <- path
	}
}

func (c *Icons) worker() {
	// Shell icon calls want one COM-initialised thread on Windows.
	runtime.LockOSThread()
	iconThreadInit()
	for path := range c.reqs {
		png := safeLoad(path)
		c.mu.Lock()
		c.cache[path] = png
		done := c.waiting[path]
		delete(c.waiting, path)
		c.mu.Unlock()
		for _, fn := range done {
			fn(png)
		}
	}
}

func safeLoad(path string) (png []byte) {
	defer func() {
		if recover() != nil {
			png = nil
		}
	}()
	return loadIcon(path)
}

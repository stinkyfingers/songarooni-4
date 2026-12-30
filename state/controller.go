package state

import (
	"fmt"
	"sync"

	"songarooni/config"
	"songarooni/show"
)

type Controller struct {
	mu sync.Mutex

	selected *config.Channel
	queued   *config.Channel
	lastErr  string

	display  show.Display
	Config   config.Config
	shutdown func()
}

func NewController(display show.Display, cfg config.Config, shutdown func()) *Controller {
	return &Controller{
		mu:       sync.Mutex{},
		display:  display,
		Config:   cfg,
		shutdown: shutdown,
	}
}

// Data returns the features catalog in file order.
func (c *Controller) Data() []config.Channel {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.Config.Channels
}

// Select chooses feature by id id as the selected song.
func (c *Controller) Select(name string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.Config.Channels == nil {
		return fmt.Errorf("channels is nil")
	}

	channel, err := c.Config.GetChannel(name)
	if err != nil || channel == nil {
		return fmt.Errorf("no channel with name %s", name)
	}
	c.selected = channel
	c.queued = nil
	c.lastErr = ""
	c.display.Dequeue() // clear any queued channel when a new selection is made
	c.display.Show(channel)
	return nil
}

func (c *Controller) Queue(name string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.Config.Channels == nil {
		return fmt.Errorf("channels is nil")
	}
	channel, err := c.Config.GetChannel(name)
	if err != nil || channel == nil {
		return fmt.Errorf("no channel with name %s", name)
	}
	c.queued = channel
	c.lastErr = ""
	updateChan := make(chan *config.Channel, 1)
	go func() {
		for ch := range updateChan {
			c.mu.Lock()
			c.selected = ch
			c.queued = nil
			c.lastErr = ""
			c.mu.Unlock()
		}
	}()
	c.display.Queue(channel, updateChan)
	return nil
}

// GetState returns a snapshot of the current state.
func (c *Controller) GetState() State {
	c.mu.Lock()
	defer c.mu.Unlock()

	s := State{
		Error: c.lastErr,
	}
	if c.selected != nil {
		s.Channel = *c.selected
	}
	if c.queued != nil {
		s.Queued = *c.queued
	}
	return s
}

func (c *Controller) ShutDown() {
	c.shutdown()
}

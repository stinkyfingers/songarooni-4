package state

import "songarooni/config"

type State struct {
	Channel config.Channel `json:"channel"`
	Queued  config.Channel `json:"queued"`

	Error string `json:"error,omitempty"`
}

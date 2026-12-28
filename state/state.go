package state

import "songarooni/config"

type State struct {
	HasSelection bool `json:"hasSelection"`

	Channel config.Channel `json:"channel"`
	Error   string         `json:"error,omitempty"`
}

package main

import (
	"context"
	"fmt"
	"time"

	"github.com/stampzilla/stampzilla-go/v2/nodes/stampzilla-server/models/devices"
)

const (
	// pressDuration is how long a press is held true, and then false, before the next one. Rules
	// run when their expression changes to true, so the server has to see both values. It must be
	// longer than the 10ms the node waits to group updates.
	pressDuration = 100 * time.Millisecond
	maxPresses    = 32
)

type press struct {
	id string
	on bool
}

// presses turns button presses into short pulses in the state of the button, one at a time, so
// that several fast presses are all seen by the rules.
type presses struct {
	queue    chan press
	update   func(id string, state devices.State)
	duration time.Duration
}

func newPresses(update func(string, devices.State)) *presses {
	return &presses{
		queue:    make(chan press, maxPresses),
		update:   update,
		duration: pressDuration,
	}
}

// Add queues a press. It never blocks, since it is called from the loop reading from the KNX bus.
func (p *presses) Add(id string, on bool) error {
	select {
	case p.queue <- press{id: id, on: on}:
		return nil
	default:
		return fmt.Errorf("too many queued button presses, dropping press on %s", id)
	}
}

// Run sends the queued presses until ctx is done.
func (p *presses) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case press := <-p.queue:
			key := "pressedOff"
			if press.on {
				key = "pressedOn"
			}
			p.update(press.id, devices.State{key: true})
			time.Sleep(p.duration)
			p.update(press.id, devices.State{key: false})
			time.Sleep(p.duration)
		}
	}
}

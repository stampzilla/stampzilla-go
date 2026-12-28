package main

import (
	"context"
	"testing"
	"time"

	"github.com/stampzilla/stampzilla-go/v2/nodes/stampzilla-server/models/devices"
	"github.com/stampzilla/stampzilla-go/v2/pkg/node"
	"github.com/stretchr/testify/assert"
	"github.com/vapourismo/knx-go/knx"
	"github.com/vapourismo/knx-go/knx/cemi"
	"github.com/vapourismo/knx-go/knx/dpt"
)

func buttonEvent(t *testing.T, cmd knx.GroupCommand, on bool) knx.GroupEvent {
	t.Helper()
	addr, err := cemi.NewGroupAddrString("1/2/3")
	assert.NoError(t, err)
	return knx.GroupEvent{Command: cmd, Destination: addr, Data: dpt.DPT_1001(on).Pack()}
}

func TestButtonPresses(t *testing.T) {
	tunnel := newTunnel(node.NewWithClient(nil))
	tunnel.AddButton("1/2/3", "button.sofa")

	updates := make(chan devices.State, 10)
	tunnel.presses.duration = time.Millisecond
	tunnel.presses.update = func(id string, state devices.State) {
		assert.Equal(t, "button.sofa", id)
		updates <- state
	}

	// not presses
	assert.NoError(t, tunnel.decodeKNX(buttonEvent(t, knx.GroupRead, false)))
	assert.NoError(t, tunnel.decodeKNX(buttonEvent(t, knx.GroupResponse, true)))

	// the same value several times is several presses
	assert.NoError(t, tunnel.decodeKNX(buttonEvent(t, knx.GroupWrite, true)))
	assert.NoError(t, tunnel.decodeKNX(buttonEvent(t, knx.GroupWrite, true)))
	assert.NoError(t, tunnel.decodeKNX(buttonEvent(t, knx.GroupWrite, false)))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go tunnel.presses.Run(ctx)

	for _, want := range []devices.State{
		{"pressedOn": true},
		{"pressedOn": false},
		{"pressedOn": true},
		{"pressedOn": false},
		{"pressedOff": true},
		{"pressedOff": false},
	} {
		select {
		case got := <-updates:
			assert.Equal(t, want, got)
		case <-time.After(5 * time.Second):
			t.Fatal("timeout waiting for press")
		}
	}
	assert.Empty(t, updates)
}

func TestButtonIsNotReadOnConnect(t *testing.T) {
	tunnel := newTunnel(node.NewWithClient(nil))
	tunnel.AddButton("1/2/3", "button.sofa")
	assert.Empty(t, tunnel.GroupNames())

	tunnel.ClearAllLinks()
	assert.Error(t, tunnel.decodeKNX(buttonEvent(t, knx.GroupWrite, true)))
}

func TestTooManyPressesDoesNotBlock(t *testing.T) {
	p := newPresses(func(string, devices.State) {})
	for i := 0; i < maxPresses; i++ {
		assert.NoError(t, p.Add("button.sofa", true))
	}
	assert.Error(t, p.Add("button.sofa", true))
}

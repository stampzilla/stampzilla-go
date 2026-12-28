package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stampzilla/stampzilla-go/v2/nodes/stampzilla-server/e2e"
	"github.com/stampzilla/stampzilla-go/v2/nodes/stampzilla-server/logic"
	"github.com/stampzilla/stampzilla-go/v2/nodes/stampzilla-server/models/devices"
	"github.com/stampzilla/stampzilla-go/v2/nodes/stampzilla-server/servermain"
	"github.com/stretchr/testify/assert"
	"nhooyr.io/websocket"
	"nhooyr.io/websocket/wsjson"
)

// reportDelay is longer than the time between presses in the test, so that a press also has to
// work before WLED has reported the result of the previous one.
const reportDelay = 300 * time.Millisecond

// fakeWLED cycles presets like WLED does, and reports its state after reportDelay.
type fakeWLED struct {
	sync.Mutex
	on     bool
	bri    int
	preset int // selected preset, -1 when the state has been changed since
	cycle  int // last selected preset
}

func (f *fakeWLED) get() (bool, int, int) {
	f.Lock()
	defer f.Unlock()
	return f.on, f.bri, f.preset
}

func (f *fakeWLED) handle(req map[string]any) {
	f.Lock()
	defer f.Unlock()
	if on, ok := req["on"].(bool); ok && on != f.on {
		f.on = on
		f.preset = -1
	}
	if bri, ok := req["bri"].(float64); ok && int(bri) != f.bri {
		f.bri = int(bri)
		f.preset = -1
	}
	if ps, ok := req["ps"].(float64); ok {
		f.cycle = int(ps)
		f.preset = f.cycle
	}
	if req["ps"] == "1~3~" {
		f.cycle = f.cycle%3 + 1
		f.preset = f.cycle
	}
}

func (f *fakeWLED) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(rw, r, nil)
	if err != nil {
		return
	}
	for {
		req := map[string]any{}
		if err := wsjson.Read(r.Context(), conn, &req); err != nil {
			return
		}
		f.handle(req)
		time.AfterFunc(reportDelay, func() {
			on, bri, preset := f.get()
			_ = wsjson.Write(r.Context(), conn, map[string]any{
				"state": map[string]any{"on": on, "bri": bri, "ps": preset},
			})
		})
	}
}

// startTest starts the server and the node, connected to a fake WLED.
func startTest(t *testing.T) (*servermain.Main, *fakeWLED, devices.ID) {
	main, _, cleanup := e2e.SetupWebsocketTest(t)
	t.Cleanup(cleanup)
	e2e.AcceptCertificateRequest(t, main)

	wled := &fakeWLED{preset: -1}
	server := httptest.NewServer(wled)
	t.Cleanup(server.Close)

	n, _ := start()
	if n == nil {
		t.Fatal("failed to start node")
	}
	t.Cleanup(func() {
		n.Stop()
		n.Wait()
	})

	e2e.WaitFor(t, time.Second, "node in store", func() bool {
		return main.Store.GetNode(n.UUID) != nil
	})
	serverNode := main.Store.GetNode(n.UUID)
	serverNode.Config = json.RawMessage(`{"host":"` + server.URL + `"}`)
	main.Store.Logic.WebsocketSender.SendToID(n.UUID, "setup", serverNode)

	light := devices.ID{Node: n.UUID, ID: deviceID}
	e2e.WaitFor(t, 5*time.Second, "wled online", func() bool {
		dev := main.Store.Devices.Get(light)
		return dev != nil && dev.Copy().Online
	})
	return main, wled, light
}

// TestStateChangeBeforeReport requests changes faster than WLED reports, none of which may be
// dropped because of what the node has stored.
func TestStateChangeBeforeReport(t *testing.T) {
	main, wled, light := startTest(t)

	for i, tt := range []struct {
		request devices.State
		on      bool
		bri     int
		preset  int
	}{
		{devices.State{"preset": 3}, true, 0, 3},
		{devices.State{"preset": 2}, true, 0, 2},
		{devices.State{"preset": 3}, true, 0, 3},
		{devices.State{"on": false}, false, 0, -1},
		{devices.State{"preset": 3}, true, 0, 3},
		{devices.State{"brightness": 1.0}, true, 255, -1},
		{nil, true, 255, -1}, // let WLED report brightness 1
		{devices.State{"brightness": 0.2, "preset": 3}, true, 51, 3},
		{devices.State{"brightness": 1.0}, true, 255, -1},
		{devices.State{"preset": 3}, true, 255, 3},
		{nil, true, 255, 3}, // let WLED report preset 3
		{devices.State{"preset": 2}, true, 255, 2},
		{devices.State{"preset": 3}, true, 255, 3},
		{nil, true, 255, 3},
		// a scene recorded when the light was turned off
		{devices.State{"on": false, "preset": -1}, false, 255, -1},
	} {
		if tt.request == nil {
			time.Sleep(2 * reportDelay)
		} else {
			err := main.Store.Logic.WebsocketSender.SendToID(light.Node, "state-change", map[devices.ID]devices.State{light: tt.request})
			assert.NoError(t, err)
			time.Sleep(50 * time.Millisecond)
		}
		on, bri, preset := wled.get()
		assert.Equal(t, tt.on, on, "on after request %d", i)
		assert.Equal(t, tt.bri, bri, "bri after request %d", i)
		assert.Equal(t, tt.preset, preset, "preset after request %d", i)
	}
}

// TestButtonCyclesPresets presses a button like the one from stampzilla-knx, with rules that
// select the next preset or turn off.
func TestButtonCyclesPresets(t *testing.T) {
	main, wled, light := startTest(t)

	button := func(state devices.State) {
		main.Store.Logic.UpdateDevice(&devices.Device{
			ID:    devices.ID{Node: "knx", ID: "button.sofa"},
			State: state,
		})
	}
	button(devices.State{"pressedOn": false, "pressedOff": false})

	main.Store.AddOrUpdateSavedStates(logic.SavedStates{
		"next": {UUID: "next", State: map[devices.ID]devices.State{light: {"preset": "1~3~"}}},
		"off":  {UUID: "off", State: map[devices.ID]devices.State{light: {"on": false}}},
	})
	main.Store.AddOrUpdateRules(logic.Rules{
		"on":  {Uuid_: "on", Enabled: true, Expression_: "devices['knx.button.sofa'].pressedOn", Actions_: []string{"next"}},
		"off": {Uuid_: "off", Enabled: true, Expression_: "devices['knx.button.sofa'].pressedOff", Actions_: []string{"off"}},
	})

	for i, tt := range []struct {
		press  string
		on     bool
		preset int
	}{
		{"pressedOn", true, 1},
		{"pressedOn", true, 2},
		{"pressedOn", true, 3},
		{"pressedOn", true, 1},
		{"pressedOff", false, -1},
		{"pressedOff", false, -1},
		{"pressedOn", true, 2},
		{"pressedOff", false, -1},
	} {
		button(devices.State{tt.press: true})
		time.Sleep(100 * time.Millisecond)
		button(devices.State{tt.press: false})
		time.Sleep(100 * time.Millisecond)

		on, _, preset := wled.get()
		assert.Equal(t, tt.on, on, "press %d", i)
		assert.Equal(t, tt.preset, preset, "press %d", i)
	}
}

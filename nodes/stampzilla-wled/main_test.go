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
	preset int // selected preset, -1 when the state has been changed since
	cycle  int // last selected preset
}

func (f *fakeWLED) get() (bool, int) {
	f.Lock()
	defer f.Unlock()
	return f.on, f.preset
}

func (f *fakeWLED) handle(req map[string]any) {
	f.Lock()
	defer f.Unlock()
	if on, ok := req["on"].(bool); ok && on != f.on {
		f.on = on
		f.preset = -1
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
			on, preset := f.get()
			_ = wsjson.Write(r.Context(), conn, map[string]any{
				"state": map[string]any{"on": on, "bri": 128, "ps": preset},
			})
		})
	}
}

// TestButtonCyclesPresets presses a button like the one from stampzilla-knx, with rules that
// select the next preset or turn off.
func TestButtonCyclesPresets(t *testing.T) {
	main, _, cleanup := e2e.SetupWebsocketTest(t)
	defer cleanup()
	e2e.AcceptCertificateRequest(t, main)

	wled := &fakeWLED{preset: -1}
	server := httptest.NewServer(wled)
	defer server.Close()

	n, _ := start()
	if n == nil {
		t.Fatal("failed to start node")
	}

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

		on, preset := wled.get()
		assert.Equal(t, tt.on, on, "press %d", i)
		assert.Equal(t, tt.preset, preset, "press %d", i)
	}

	n.Stop()
	n.Wait()
}

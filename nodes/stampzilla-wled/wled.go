package main

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/stampzilla/stampzilla-go/v2/nodes/stampzilla-server/models/devices"
)

// noPreset is what WLED reports when no preset is selected, or the state was changed since.
const noPreset = -1

// maxPreset is the highest preset ID in WLED.
const maxPreset = 250

// wledMessage is the shape of JSON pushed by WLED over the WebSocket
// (equivalent to GET /json/si — state + info objects).
type wledMessage struct {
	State struct {
		On  bool `json:"on"`
		Bri int  `json:"bri"`
		Ps  *int `json:"ps"`
	} `json:"state"`
}

// briFromFloat converts a 0.0–1.0 brightness to the WLED 0–255 bri integer.
func briFromFloat(b float64) int {
	if b < 0 {
		b = 0
	}
	if b > 1 {
		b = 1
	}
	return int(math.Round(b * 255))
}

// wsURL builds the ws:// (or wss://) URL for the WLED /ws endpoint.
// host may be a bare IP/hostname ("192.168.1.100"), a bare HTTP URL
// ("http://192.168.1.100"), or an already-formed ws:// URL.
func wsURL(host string) string {
	host = strings.TrimRight(host, "/")

	var scheme, rest string
	switch {
	case strings.HasPrefix(host, "https://"):
		scheme, rest = "wss", host[len("https://"):]
	case strings.HasPrefix(host, "http://"):
		scheme, rest = "ws", host[len("http://"):]
	case strings.HasPrefix(host, "wss://"):
		scheme, rest = "wss", host[len("wss://"):]
	case strings.HasPrefix(host, "ws://"):
		scheme, rest = "ws", host[len("ws://"):]
	default:
		scheme, rest = "ws", host
	}

	// Strip any existing path — we always append /ws.
	if i := strings.Index(rest, "/"); i != -1 {
		rest = rest[:i]
	}

	return scheme + "://" + rest + "/ws"
}

// parseWLEDState decodes a raw WLED WebSocket message into a devices.State
// containing "on" (bool) and "brightness" (float64 0.0–1.0).
func parseWLEDState(msg []byte) (devices.State, error) {
	var m wledMessage
	if err := json.Unmarshal(msg, &m); err != nil {
		return nil, fmt.Errorf("wled: parseWLEDState: %w", err)
	}
	state := devices.State{
		"on":         m.State.On,
		"brightness": float64(m.State.Bri) / 255.0,
	}
	if m.State.Ps != nil {
		// float64 since numbers in requests from the server are, and they are compared to this.
		state["preset"] = float64(*m.State.Ps)
	}
	return state, nil
}

// presetCycle matches WLED's syntax to step through a range of presets: "1~5~" for the next,
// "1~5~-" for the previous and "1~5r" for a random one.
var presetCycle = regexp.MustCompile(`^\d{1,3}~\d{1,3}(~-?|r)$`)

// parsePreset converts a requested preset to the value of WLED's "ps". It is a preset ID, as a
// number or a string (what the scene editor in the UI saves), or a presetCycle.
func parsePreset(v any) (any, error) {
	switch v := v.(type) {
	case float64:
		if v == math.Trunc(v) && v >= 1 && v <= maxPreset {
			return int(v), nil
		}
	case string:
		if presetCycle.MatchString(v) {
			return v, nil
		}
		if id, err := strconv.Atoi(v); err == nil && id >= 1 && id <= maxPreset {
			return id, nil
		}
	}
	return nil, fmt.Errorf("wled: invalid preset %v", v)
}

// buildPayload converts a requested state to a WLED state object. A preset always turns the light
// on, also when on is false in the same request: most presets do so by themselves, but one can be
// saved in WLED without on and brightness. noPreset, which a recorded scene can contain, is ignored.
func buildPayload(state devices.State) (map[string]any, error) {
	payload := map[string]any{}
	state.Bool("on", func(on bool) {
		payload["on"] = on
	})
	state.Float("brightness", func(b float64) {
		payload["bri"] = briFromFloat(b)
	})
	if v, ok := state["preset"]; ok && v != float64(noPreset) {
		ps, err := parsePreset(v)
		if err != nil {
			return nil, err
		}
		payload["ps"] = ps
		payload["on"] = true
	}
	return payload, nil
}

// sentState is the state to store when payload has been sent for the requested state, until WLED
// reports its own. The node drops a request for a value that is already stored, so what was sent
// has to be stored right away. The preset is cleared instead: any change deselects it in WLED, and
// neither a stored "1~5~" nor the previous preset may cause the next request for it to be dropped.
func sentState(state devices.State, payload map[string]any) devices.State {
	sent := state.Clone()
	sent["preset"] = float64(noPreset)
	if on, ok := payload["on"]; ok {
		sent["on"] = on
	}
	return sent
}

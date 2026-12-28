# stampzilla-knx

Connects to a KNX IP gateway with a tunnel.

## Buttons

```json
{
  "gateway": {"address": "192.168.x.x:3671"},
  "buttons": [
    {"id": "sofa", "address": "1/2/3"}
  ]
}
```

Configure the push button in ETS to write 1 when one side is pressed and 0 when the other side is, each time (not toggle, and nothing on release). Give it a group address of its own, so that it does not also switch something else.

Each press sets a state on the device `button.<id>` to true for 100 ms, so a rule runs on every press even if the button sends the same value each time:

state | set when the button writes
--- | ---
pressedOn | 1
pressedOff | 0

### Example: step through WLED presets

Two rules and two scenes, with [stampzilla-wled](../stampzilla-wled/README.md):

rule expression | scene for the WLED device
--- | ---
`devices['<knx node uuid>.button.sofa'].pressedOn` | `preset` = `1~5~`
`devices['<knx node uuid>.button.sofa'].pressedOff` | `on` = `false`

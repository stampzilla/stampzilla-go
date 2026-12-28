# stampzilla-wled

Controls a [WLED](https://kno.wled.ge) device over its websocket. See `config.example.json`.

state | type | description
--- | --- | ---
on | bool |
brightness | float 0-1 |
preset | int 1-250 or string | The selected preset, -1 when none is

Set `preset` in a scene to select a preset saved in WLED. An effect is selected by saving it as a preset. The light is always turned on too, even if the scene also has `on` = `false`. It can also be a range, with WLED's own syntax:

value | selects
--- | ---
`1~5~` | the next preset of 1 to 5, starting over after 5
`1~5~-` | the previous one
`1~5r` | a random one

Use a range without gaps, since WLED also steps to IDs that have no preset.

`preset` is not shown when a scene is edited from a rule. Edit the scene itself, add the WLED device and then the key `preset`.

package models

import (
	"encoding/json"
	"testing"

	"github.com/lesismal/melody"
	"github.com/stretchr/testify/assert"
)

func TestConnectionMarshalJSON(t *testing.T) {
	session := &melody.Session{}
	conn := &Connection{
		Type:       "gui",
		Attributes: map[string]interface{}{"identity": "1"},
		Session:    session,
	}

	b, err := json.Marshal(map[string]*Connection{"a": conn})
	assert.NoError(t, err)
	assert.Contains(t, string(b), `"attributes":{"identity":"1"}`)

	session.Set("ready", true)
	session.Set("subscriptions", []string{"devices"})

	b, err = json.Marshal(map[string]*Connection{"a": conn})
	assert.NoError(t, err)
	assert.Contains(t, string(b), `"type":"gui"`)
	assert.Contains(t, string(b), `"attributes":{"identity":"1","ready":true,"subscriptions":["devices"]}`)
	assert.Len(t, conn.Attributes, 1)
}

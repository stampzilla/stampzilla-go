package models

import (
	"encoding/json"
	"maps"

	"github.com/lesismal/melody"
)

// sessionAttributes are the attributes that change while a session is connected.
var sessionAttributes = []string{"ready", "subscriptions"}

type Connection struct {
	Type       string `json:"type"`
	RemoteAddr string `json:"remoteAddr"`
	NodeUuid   string `json:"nodeUuid,omitEmpty"`
	// Attributes are the keys the session had when it connected. It must not be Session.Keys
	// itself, which can only be read safely with Session.Get.
	Attributes map[string]interface{} `json:"attributes"`

	Session *melody.Session `json:"-"`
}

// MarshalJSON adds the current sessionAttributes to the attributes.
func (c *Connection) MarshalJSON() ([]byte, error) {
	type connection Connection // without MarshalJSON
	conn := connection(*c)

	if c.Session != nil {
		conn.Attributes = make(map[string]interface{})
		maps.Copy(conn.Attributes, c.Attributes)
		for _, key := range sessionAttributes {
			if v, ok := c.Session.Get(key); ok {
				conn.Attributes[key] = v
			}
		}
	}

	return json.Marshal(conn)
}

package e2e

import (
	"encoding/json"
	"fmt"
	"io/ioutil"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/posener/wstest"
	"github.com/stampzilla/stampzilla-go/v2/nodes/stampzilla-server/models/devices"
	"github.com/stretchr/testify/assert"
)

func TestDownloadCA(t *testing.T) {
	main, cleanup := setupServer(t)
	defer cleanup()
	w := makeRequest(t, main.HTTPServer, "GET", "http://localhost/ca.crt", nil)

	resp := w.Result()
	body, _ := ioutil.ReadAll(resp.Body)
	defer resp.Body.Close()

	assert.Equal(t, "application/x-x509-ca-cert", resp.Header.Get("Content-Type"))
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, string(body), "BEGIN CERTIFICATE")
}

func TestInsecureWebsocket(t *testing.T) {
	main, cleanup := setupServer(t)
	defer cleanup()

	d := wstest.NewDialer(main.HTTPServer)
	d.Subprotocols = []string{"node"}
	c, resp, err := d.Dial("ws://example.org/ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	msgType, msgByte, err := c.ReadMessage()
	if err != nil {
		t.Fatal(err)
	}
	msg := string(msgByte)

	assert.Equal(t, websocket.TextMessage, msgType)
	assert.Contains(t, msg, `"type":"server-info"`)
	assert.Contains(t, msg, `"uuid":"123"`)
	assert.Contains(t, msg, `"name":"testserver"`)

	// Verify store has saved the connection
	assert.Len(t, main.Store.GetConnections(), 1)
	for _, v := range main.Store.GetConnections() {
		assert.Equal(t, "node", v.Attributes["protocol"])
	}
	c.Close()

	WaitFor(t, 1*time.Second, "connections should be zero after connection close", func() bool {
		return len(main.Store.GetConnections()) == 0
	})
}

// TestInsecureWebsocketRequestCertificate is a full end to end test between a node and the server going through a node initial connection process etc.
func TestInsecureWebsocketRequestCertificate(t *testing.T) {
	main, node, cleanup := SetupWebsocketTest(t)
	defer cleanup()

	AcceptCertificateRequest(t, main)

	err := node.Connect()
	assert.NoError(t, err)

	WaitFor(t, 1*time.Second, "nodes should be 1", func() bool {
		return len(main.Store.GetNodes()) == 1
	})

	assert.Contains(t, main.Store.GetNodes(), node.UUID)
	assert.Len(t, main.Store.GetConnections(), 1)
	assert.Equal(t, true, main.Store.GetNode(node.UUID).Connected())

	go func() {
		<-time.After(50 * time.Millisecond)
		node.Stop()
	}()
	node.Wait()

	WaitFor(t, 1*time.Second, "connections should be 0", func() bool {
		return len(main.Store.GetConnections()) == 0
	})
	assert.Len(t, main.Store.GetConnections(), 0)
	assert.Equal(t, false, main.Store.GetNode(node.UUID).Connected())
}

func TestNodeToServerDevices(t *testing.T) {
	main, node, cleanup := SetupWebsocketTest(t)
	defer cleanup()

	AcceptCertificateRequest(t, main)

	err := node.Connect()
	assert.NoError(t, err)

	dev1 := &devices.Device{
		Name: "Device1",
		ID: devices.ID{
			ID: "1",
		},
		Online: true,
		Traits: []string{"OnOff"},
		State: devices.State{
			"on": false,
		},
	}
	node.AddOrUpdate(dev1)
	WaitFor(t, 1*time.Second, "should have some devices", func() bool {
		return len(main.Store.Devices.All()) != 0
	})

	// log.Println("devs", main.Store.Devices.All())

	// Make sure node and server has the correct device key which is unique with nodeuuid + device id
	assert.Contains(t, main.Store.Devices.All(), devices.ID{Node: node.UUID, ID: "1"})
	assert.Contains(t, node.Devices.All(), devices.ID{Node: node.UUID, ID: "1"})
}

func TestNodeToServerSubscribeDevices(t *testing.T) {
	main, node, cleanup := SetupWebsocketTest(t)
	defer cleanup()

	AcceptCertificateRequest(t, main)

	err := node.Connect()
	assert.NoError(t, err)

	dev1 := &devices.Device{
		Name: "Device1",
		ID: devices.ID{
			ID: "1",
		},
		Online: true,
		Traits: []string{"OnOff"},
		State: devices.State{
			"on": false,
		},
	}
	node.AddOrUpdate(dev1)

	WaitFor(t, 1*time.Second, "should have some devices", func() bool {
		return len(main.Store.Devices.All()) != 0
	})

	deviceSubscriptionData := ""
	var mu sync.Mutex
	node.On("devices", func(d json.RawMessage) error {
		mu.Lock()
		deviceSubscriptionData = string(d)
		mu.Unlock()
		return nil
	})

	WaitFor(t, 1*time.Second, "should have gotten devices subscription data", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return deviceSubscriptionData != ""
	})

	assert.Contains(t, deviceSubscriptionData, `{"on":false}`)
}

func TestSecureUpdateDestinations(t *testing.T) {
	main, node, cleanup := SetupWebsocketTest(t)
	defer cleanup()
	AcceptCertificateRequest(t, main)

	node.Protocol = "gui"

	err := node.Connect()
	assert.NoError(t, err)

	addAdminPerson(t, main, node)

	b := []byte(`{
"type": "update-destinations",
  "body": {
	"0285d687-5782-4fd1-8d1d-3dc6568e08e9": {
	  "uuid": "0285d687-5782-4fd1-8d1d-3dc6568e08e9",
	  "name": "Pushbullet - stamps webl\u00e4sare",
	  "type": "pushbullet",
	  "labels": null,
	  "sender": "f4bb5dc9-0919-4c8c-911a-7595cf906bee",
	  "destinations": [
		"ujvGicKJKREsjAiVsKnSTs",
		"ujvGicKJKREsjz7O3P0Jl6"
	  ]
	}
  }
}
	`)

	// The server first rejects the gui connection with 4001 because the admin
	// person is added after connecting, and the client then reconnects. A write
	// during that window fails or is dropped, so keep sending until it is stored.
	WaitFor(t, 5*time.Second, "we should have 1 destination", func() bool {
		if len(main.Store.GetDestinations()) == 1 {
			return true
		}
		_ = node.Client.WriteMessage(websocket.TextMessage, b)
		return false
	})
	if !assert.Len(t, main.Store.GetDestinations(), 1) {
		return
	}

	assert.Equal(t, "0285d687-5782-4fd1-8d1d-3dc6568e08e9", main.Store.Destinations.Get("0285d687-5782-4fd1-8d1d-3dc6568e08e9").UUID)
	assert.Len(t, main.Store.Destinations.Get("0285d687-5782-4fd1-8d1d-3dc6568e08e9").Destinations, 2)
}

func TestSecureUnknownRequest(t *testing.T) {
	main, node, cleanup := SetupWebsocketTest(t)
	defer cleanup()
	AcceptCertificateRequest(t, main)
	err := node.Connect()
	assert.NoError(t, err)

	var cnt uint64
	b := []byte(`{
			"request":"1",
			"type": "unknown-request",
			"body": ""
		}
	`)
	node.On("failure", func(data json.RawMessage) error {
		fmt.Println("data is", string(data))
		assert.Equal(t, `"unknown request: unknown-request"`, string(data))
		atomic.AddUint64(&cnt, 1)
		return nil
	})

	WaitFor(t, 1*time.Second, "connections should be 1", func() bool {
		return len(main.Store.GetConnections()) == 1
	})
	err = node.Client.WriteMessage(websocket.TextMessage, b)
	if err != nil {
		t.Fatal(err)
	}

	WaitFor(t, 1*time.Second, "we should have got 1 failure callback", func() bool {
		return atomic.LoadUint64(&cnt) > 0
	})
}

// TestConnectionsWhileSessionChanges encodes the connections, like when they are sent to the UI,
// while a session is being changed, like when a client subscribes.
func TestConnectionsWhileSessionChanges(t *testing.T) {
	main, node, cleanup := SetupWebsocketTest(t)
	defer cleanup()
	AcceptCertificateRequest(t, main)
	assert.NoError(t, node.Connect())

	WaitFor(t, 1*time.Second, "node should be connected", func() bool {
		return main.Store.Connection(node.UUID) != nil
	})
	session := main.Store.Connection(node.UUID).Session

	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 20000; i++ {
			session.Set("subscriptions", []string{"devices"})
		}
	}()
	for running := true; running; {
		select {
		case <-done:
			running = false
		default:
		}
		_, err := json.Marshal(main.Store.GetConnections())
		assert.NoError(t, err)
	}

	b, err := json.Marshal(main.Store.GetConnections())
	assert.NoError(t, err)
	assert.Contains(t, string(b), `"subscriptions":["devices"]`)
	assert.Contains(t, string(b), `"identity":"`+node.UUID+`"`)
}

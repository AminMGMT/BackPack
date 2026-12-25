package core

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestAnEmptyControlMessageIsAnErrorAndNotACrash(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close()
		c.WriteMessage(websocket.BinaryMessage, []byte{SG_HB})
		c.WriteMessage(websocket.BinaryMessage, nil)
		c.ReadMessage()
	}))
	defer server.Close()
	raw, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	raw.SetReadDeadline(time.Now().Add(3 * time.Second))
	c := &WSConn{Conn: raw}

	if signal, err := c.ReadSignal(); err != nil || signal != SG_HB {
		t.Fatalf("got %d, %v", signal, err)
	}
	if _, err := c.ReadSignal(); err == nil || !strings.Contains(err.Error(), "empty") {
		t.Fatalf("an empty message gave %v", err)
	}
}

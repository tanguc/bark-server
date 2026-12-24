package apns

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sideshow/apns2"
)

// a JSON number as group used to panic and, in a batch push, stop the server
func TestGroupOfAnyType(t *testing.T) {
	var got struct {
		Aps struct {
			ThreadID string `json:"thread-id"`
		} `json:"aps"`
	}
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&got)
	}))
	defer fake.Close()
	old := clients
	defer func() { clients = old }()
	clients = make(chan *apns2.Client, 1)
	clients <- &apns2.Client{HTTPClient: fake.Client(), Host: fake.URL}

	for want, group := range map[string]interface{}{"servers": "servers", "5": 5.0, "true": true} {
		code, err := Push(&PushMessage{DeviceToken: "x", Body: "b", ExtParams: map[string]interface{}{"group": group}})
		if code != 200 || err != nil || got.Aps.ThreadID != want {
			t.Errorf("group %v: code %d, err %v, thread %q", group, code, err, got.Aps.ThreadID)
		}
	}
}

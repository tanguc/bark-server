package apns

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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

func TestLoadIdentity(t *testing.T) {
	file := filepath.Join(t.TempDir(), "key.p8")
	if err := os.WriteFile(file, []byte("pem"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{}
	load := func() (identity, error) { return loadIdentity(func(k string) string { return env[k] }) }

	if id, err := load(); err != nil || id != upstream {
		t.Errorf("nothing set: got topic %q, err %v", id.topic, err)
	}
	all := map[string]string{
		"BARK_SERVER_APNS_KEY_FILE": file,
		"BARK_SERVER_APNS_KEY_ID":   "KEY",
		"BARK_SERVER_APNS_TEAM_ID":  "TEAM",
		"BARK_SERVER_APNS_TOPIC":    "com.example.app",
	}
	for k, v := range all {
		env[k] = v
	}
	if id, err := load(); err != nil || id != (identity{"pem", "KEY", "TEAM", "com.example.app"}) {
		t.Errorf("all set: got topic %q, err %v", id.topic, err)
	}
	for k, v := range all {
		delete(env, k)
		if _, err := load(); err == nil {
			t.Errorf("%s missing: no error", k)
		}
		env[k] = v
	}
	env["BARK_SERVER_APNS_KEY_FILE"] = file + ".none"
	if _, err := load(); err == nil {
		t.Error("unreadable key: no error")
	}
}

// the topic must follow the app, for the phone and the watch
func TestTopic(t *testing.T) {
	var got string
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got = r.Header.Get("apns-topic") }))
	defer fake.Close()
	oldClients, oldID := clients, current
	defer func() { clients, current = oldClients, oldID }()
	clients = make(chan *apns2.Client, 1)
	clients <- &apns2.Client{HTTPClient: fake.Client(), Host: fake.URL}
	current.topic = "com.example.app"

	for device, want := range map[string]string{"": "com.example.app", "watchos": "com.example.app.watch"} {
		if _, err := Push(&PushMessage{DeviceToken: "x", Body: "b", DeviceType: device}); err != nil || got != want {
			t.Errorf("device %q: topic %q, err %v", device, got, err)
		}
	}
}

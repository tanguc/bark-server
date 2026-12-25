package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/finb/bark-server/v2/database"
	"github.com/gofiber/fiber/v2"
)

type oneDevice struct{ database.Database }

func (oneDevice) DeviceTokenByKey(key string) (*database.DeviceRecord, error) {
	if key != "known" {
		return nil, errors.New("key not found")
	}
	return &database.DeviceRecord{Token: "token", Type: "ios"}, nil
}

func TestTestPush(t *testing.T) {
	oldDB, oldSend := db, sendTestPush
	defer func() { db, sendTestPush = oldDB, oldSend }()
	db = oneDevice{}
	key := "known"
	var got []map[string]interface{}
	sendTestPush = func(p map[string]interface{}) (int, error) { got = append(got, p); return 200, nil }

	a := fiber.New()
	routerAuth("u", "p", a, "/")
	for _, r := range routes {
		if r.Name == "test" {
			r.Func(a)
		}
	}
	post := func(path string) int {
		resp, err := a.Test(httptest.NewRequest(http.MethodPost, path, nil))
		if err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode
	}
	if c := post("/test/" + key + "?title=HACKED&body=HACKED&url=https://example.com"); c != 200 {
		t.Fatalf("first test: %d", c)
	}
	if len(got) != 1 || len(got[0]) != 4 || got[0]["title"] != "Test notification" || got[0]["device_key"] != key {
		t.Fatalf("the request changed the message: %v", got)
	}
	if c := post("/test/" + key); c != 429 {
		t.Errorf("second test at once: %d, want 429", c)
	}
	if c := post("/test/unknown"); c != 404 {
		t.Errorf("unknown key: %d, want 404", c)
	}
	if c := post("/test/" + key + "/title"); c != 418 {
		t.Errorf("longer path without password: %d, want 418", c)
	}
	if len(got) != 1 {
		t.Errorf("%d pushes sent, want 1", len(got))
	}
}

func TestAllowTestPush(t *testing.T) {
	now := time.Now()
	if !allowTestPush("k1", now) || allowTestPush("k1", now.Add(9*time.Second)) || !allowTestPush("k1", now.Add(11*time.Second)) {
		t.Error("one test every 10 seconds expected")
	}
}

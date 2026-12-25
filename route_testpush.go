package main

import (
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"
)

const (
	testPushInterval = 10 * time.Second
	testPushMaxKeys  = 10000
)

var (
	testPushMu   sync.Mutex
	testPushLast = map[string]time.Time{}
	sendTestPush = push
)

// weight above the push routes: /test/<key> would otherwise be read as device key "test"
func init() {
	registerRouteWithWeight("test", 60, func(router fiber.Router) {
		router.Post("/test/:device_key", doTestPush)
	})
}

// doTestPush needs no password, so nothing in the message comes from the request
func doTestPush(c *fiber.Ctx) error {
	// fiber reuses the buffer behind Params after the request
	key := strings.Clone(c.Params("device_key"))
	record, err := db.DeviceTokenByKey(key)
	if err != nil || record.Token == "" {
		return c.Status(404).JSON(failed(404, "unknown device key"))
	}
	if !allowTestPush(key, time.Now()) {
		return c.Status(429).JSON(failed(429, "wait a few seconds before the next test"))
	}
	if _, err := sendTestPush(map[string]interface{}{
		"device_key": key,
		"title":      "Test notification",
		"body":       "This device receives notifications from your server.",
		"group":      "Test",
	}); err != nil {
		return c.Status(500).JSON(failed(500, "push failed"))
	}
	return c.JSON(success())
}

// one test per device every testPushInterval; the map stays bounded
func allowTestPush(key string, now time.Time) bool {
	testPushMu.Lock()
	defer testPushMu.Unlock()
	if last, ok := testPushLast[key]; ok && now.Sub(last) < testPushInterval {
		return false
	}
	if len(testPushLast) >= testPushMaxKeys {
		for k, t := range testPushLast {
			if now.Sub(t) >= testPushInterval {
				delete(testPushLast, k)
			}
		}
		if len(testPushLast) >= testPushMaxKeys {
			return false
		}
	}
	testPushLast[key] = now
	return true
}

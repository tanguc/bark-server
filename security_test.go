package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
)

func TestIsAuthFree(t *testing.T) {
	for p, want := range map[string]bool{
		"/ping": true, "/healthz": true, "/register": true, "/register/abc": true, "/register/": true,
		"/pingABC": false, "/pingABC/title/body": false, "/registerABC/body": false, "/healthzABC": false,
		"/register/title/body": false, "/push": false, "/info": false, "/abc": false,
		"/test/abc": true, "/test": false, "/test/title/body": false, "/testABC/body": false,
	} {
		if got := isAuthFree(p, "/"); got != want {
			t.Errorf("%s: got %v, want %v", p, got, want)
		}
	}
}

func TestPushNeedsPassword(t *testing.T) {
	a := fiber.New()
	routerAuth("u", "p", a, "/")
	a.All("/*", func(c *fiber.Ctx) error { return c.SendString("reached") })
	for _, c := range []struct {
		path, pass string
		want       int
	}{{"/push", "", 418}, {"/push", "bad", 418}, {"/push", "p", 200}, {"/info", "", 418}, {"/pingABC/x", "", 418}, {"/ping", "", 200}, {"/register", "", 200}} {
		r := httptest.NewRequest(http.MethodPost, c.path, nil)
		if c.pass != "" {
			r.SetBasicAuth("u", c.pass)
		}
		resp, err := a.Test(r)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != c.want {
			t.Errorf("%s with %q: got %d, want %d", c.path, c.pass, resp.StatusCode, c.want)
		}
	}
}

func TestLogHidesKeysAndText(t *testing.T) {
	var out bytes.Buffer
	a := fiber.New()
	a.Use(accessLogger(&out))
	a.Post("/:device_key/:title/:body", func(c *fiber.Ctx) error { return c.SendString("ok") })
	req := httptest.NewRequest(http.MethodPost, "/SECRETKEY/SECRETTITLE/SECRETBODY?x=SECRETQUERY", bytes.NewBufferString("SECRETFORM"))
	if _, err := a.Test(req); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "POST") {
		t.Fatalf("no log line: %q", out.String())
	}
	if strings.Contains(out.String(), "SECRET") {
		t.Fatalf("the log leaks the request: %s", out.String())
	}
}

func TestMCPIsGone(t *testing.T) {
	for _, r := range routes {
		if r.Name == "mcp" {
			t.Fatal("the mcp route must stay removed")
		}
	}
}

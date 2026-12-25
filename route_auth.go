package main

import (
	"path"
	"strings"

	"github.com/gofiber/fiber/v2"
	fiberbasicauth "github.com/gofiber/fiber/v2/middleware/basicauth"
	"github.com/mritd/logger"
)

func routerAuth(user, passwd string, router fiber.Router, urlPrefix string) {
	if user == "" && passwd == "" {
		logger.Info("Bark Server Has No Basic Auth.")
		return
	}

	logger.Info("Bark Server Has Basic Auth Enabled.")
	basicAuth := fiberbasicauth.New(fiberbasicauth.Config{
		Users: map[string]string{user: passwd},
		Realm: "Coffee Time",
		Unauthorized: func(c *fiber.Ctx) error {
			if isAuthFree(c.Path(), urlPrefix) {
				return c.Next()
			}
			return c.Status(418).SendString("I'm a teapot")
		},
	})

	router.Use("/+", basicAuth)
}

// isAuthFree matches whole path segments: a prefix match would also open every
// push route whose device key starts with one of these words
func isAuthFree(p, urlPrefix string) bool {
	for _, item := range []string{"/ping", "/register", "/healthz"} {
		if strings.TrimSuffix(p, "/") == path.Join(urlPrefix, item) {
			return true
		}
	}
	for _, item := range []string{"/register", "/test"} {
		if key, ok := strings.CutPrefix(p, path.Join(urlPrefix, item)+"/"); ok && !strings.Contains(key, "/") {
			return true
		}
	}
	return false
}

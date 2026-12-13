package settings

import (
	"crypto/subtle"
	"os"

	"github.com/gofiber/fiber/v2"
	"github.com/kigongo-vincent/howwebiz-api/modules/base"
)

// Register mounts the settings endpoints under the given router group.
// All endpoints require the admin SDJ key (X-SDJ-Key header = SDJ_KEY env).
//
//	GET  /settings   list all configurable keys and their status
//	PUT  /settings   update one or more keys {"CRAWL_ENABLED":"true", …}
func Register(r *base.RouteRegister, s *Store) {
	g := r.Router.Group("/settings", requireSDJKey())

	g.Get("", func(c *fiber.Ctx) error {
		return c.JSON(base.APIResponse{Data: s.Values(), Message: "ok"})
	})

	// PUT /settings — body is a flat JSON object: {"KEY": "value", …}
	// Only keys in Known are accepted; unknown keys are silently skipped.
	g.Put("", func(c *fiber.Ctx) error {
		var body map[string]string
		if err := c.BodyParser(&body); err != nil {
			return base.API_FAIL(c, fiber.StatusBadRequest, "body must be a JSON object of key→value pairs")
		}
		allowed := map[string]bool{}
		for _, km := range Known {
			allowed[km.Key] = true
		}
		for k, v := range body {
			if !allowed[k] {
				continue
			}
			if err := s.Set(k, v); err != nil {
				return base.API_FAIL(c, fiber.StatusInternalServerError, "failed to save "+k)
			}
		}
		return c.JSON(base.APIResponse{Data: s.Values(), Message: "saved"})
	})
}

// requireSDJKey guards settings endpoints: the request must carry an
// X-SDJ-Key header that matches the SDJ_KEY env var.
func requireSDJKey() fiber.Handler {
	return func(c *fiber.Ctx) error {
		want := os.Getenv("SDJ_KEY")
		if want == "" {
			return base.API_FAIL(c, fiber.StatusServiceUnavailable, "SDJ_KEY is not configured on the server")
		}
		got := c.Get("X-SDJ-Key")
		if got == "" || subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
			return base.API_FAIL(c, fiber.StatusUnauthorized, "invalid or missing X-SDJ-Key")
		}
		return c.Next()
	}
}

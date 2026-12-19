package tests

import (
	"net/http"
	"testing"

	"github.com/jwm-dev/shiftlog-devops/app"
)

// Deliberately incorrect for the class failure-gate demonstration.
func TestDeliberateGate(t *testing.T) {
	check(t, app.Handler(&fake{}, "gate"), "GET", "/healthz", "", http.StatusTeapot)
}

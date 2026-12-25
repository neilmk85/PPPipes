package handler

import (
	"log/slog"
	"net/http"
	"os"
	"os/exec"

	"github.com/nilesh/pos-backend/internal/util"
)

// Demo-only endpoints. They do nothing unless the server was started with
// DEMO_MODE=true, which only the demo installation sets.

func demoModeEnabled() bool { return os.Getenv("DEMO_MODE") == "true" }

// DemoStatus tells the web app whether this installation is the demo.
func DemoStatus(w http.ResponseWriter, r *http.Request) {
	util.SendSuccess(w, "Demo status", map[string]bool{"enabled": demoModeEnabled()})
}

// DemoReset starts the demo reset job (re-copies the live data into the demo
// database and removes all logins). The job runs as its own systemd unit so it
// can stop and restart this server.
func DemoReset(w http.ResponseWriter, r *http.Request) {
	if !demoModeEnabled() {
		util.SendError(w, http.StatusNotFound, "Not available")
		return
	}
	out, err := exec.Command("systemctl", "start", "--no-block", "ppp-demo-reset.service").CombinedOutput()
	if err != nil {
		slog.Error("[Demo] reset failed to start", "error", err, "output", string(out))
		util.SendError(w, http.StatusInternalServerError, "Could not start the reset")
		return
	}
	slog.Info("[Demo] reset started")
	util.SendSuccess(w, "Reset started", map[string]bool{"started": true})
}

// BlockInDemo refuses the wrapped endpoint on the demo installation (used to
// stop visitors changing or resetting passwords there). No effect elsewhere.
func BlockInDemo(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if demoModeEnabled() {
			util.SendError(w, http.StatusForbidden, "Password changes are disabled on the demo")
			return
		}
		next.ServeHTTP(w, r)
	})
}

package emojix

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os/exec"
	"strings"
	"testing"
)

func TestHomeScript_AlreadyRunningRefusesNewSettings(t *testing.T) {
	for _, tool := range []string{"bash", "ss", "curl"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool, " is missing")
		}
	}
	running := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer running.Close()
	u, _ := url.Parse(running.URL)

	home := func(args ...string) (string, error) {
		cmd := exec.Command("bash", append([]string{"home.sh"}, args...)...)
		cmd.Env = append(cmd.Environ(), "HOME_PORT="+u.Port(), "HOME_DATA="+t.TempDir())
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	if out, err := home(); err != nil || !strings.Contains(out, "already running") {
		t.Errorf("without flags: %v %s", err, out)
	}
	if out, err := home("-rounds", "3"); err == nil || !strings.Contains(out, "not applied") {
		t.Errorf("with flags: %v %s", err, out)
	}
}

package tailnet

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const status = `{"BackendState":"Running","Self":{"DNSName":"Den.example.ts.net.","UserID":7},"User":{"7":{"LoginName":"owner@example.com"},"8":{"LoginName":"guest@example.com"}}}`

func TestThisComputerIsRead(t *testing.T) {
	n, err := read([]byte(status))
	if err != nil || n != (node{"den.example.ts.net", "owner@example.com"}) {
		t.Fatalf("%+v, %v", n, err)
	}
	if n.host(443) != "den.example.ts.net" || n.host(8443) != "den.example.ts.net:8443" {
		t.Error(n.host(443), n.host(8443))
	}
	tagged, err := read([]byte(strings.Replace(status, `"UserID":7`, `"UserID":7,"Tags":["tag:server"]`, 1)))
	if err != nil || tagged.owner != "" {
		t.Errorf("a computer that belongs to the network has the owner %q, %v", tagged.owner, err)
	}
	for _, bad := range []string{"", strings.Replace(status, "Running", "Stopped", 1), strings.Replace(status, "Den.example.ts.net.", "", 1)} {
		if _, err := read([]byte(bad)); err == nil {
			t.Errorf("no complaint about %q", bad)
		}
	}
}

// pretend puts a tailscale on the PATH that serves by running a script.
func pretend(t *testing.T, serve string) string {
	t.Helper()
	dir := t.TempDir()
	script := "#!/bin/sh\nif [ \"$1\" = status ]; then echo '" + status + "'; exit; fi\necho \"$@\" > " + dir + "/asked\n" + serve
	if err := os.WriteFile(filepath.Join(dir, "tailscale"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	return dir
}

func TestARouteLastsUntilItIsClosed(t *testing.T) {
	// As on a Mac, the command only starts the program that holds the route.
	dir := pretend(t, "/bin/sh ./real\n")
	real := "trap 'touch " + mark + "; exit' TERM\necho 'https://den.example.ts.net:8443/'\nwhile :; do sleep 0.05; done\n"
	if err := os.WriteFile(filepath.Join(dir, "real"), []byte(real), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	r, err := Open(t.Context(), 8443, "127.0.0.1:9")
	if err != nil {
		t.Fatal(err)
	}
	if r.URL() != "https://den.example.ts.net:8443/" || r.Owner != "owner@example.com" {
		t.Error(r.URL(), r.Owner)
	}
	if asked, _ := os.ReadFile("asked"); strings.TrimSpace(string(asked)) != "serve --yes --https=8443 http://127.0.0.1:9" {
		t.Errorf("asked tailscale to %s", asked)
	}
	r.Close()
	if _, err := os.Stat(mark); err != nil {
		t.Error("tailscale wasn't asked to stop, so it can't take its route away")
	}
}

const mark = "stopped"

func TestARefusalIsPassedOn(t *testing.T) {
	pretend(t, "echo 'listener already exists for port 443' >&2; exit 1\n")
	began := time.Now()
	_, err := Open(t.Context(), 443, "127.0.0.1:9")
	if err == nil || !strings.Contains(err.Error(), "already exists") || !strings.Contains(err.Error(), "--tailscale-port") {
		t.Errorf("%v", err)
	}
	if time.Since(began) > patience/2 {
		t.Error("waited for something that had already failed")
	}
}

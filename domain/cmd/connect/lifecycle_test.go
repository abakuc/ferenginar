package main

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	l "github.com/abakuc/latinum/sdk/go/latinum"
)

func TestExternalServerSurvives(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" && r.URL.Path == "/ready-check" {
			w.WriteHeader(204)
			return
		}
		if r.Method != "GET" || r.URL.Path != "/ready" || r.Header.Get("Authorization") != "Bearer scoped" {
			t.Error("unexpected operation")
			w.WriteHeader(403)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		fmt.Fprint(w, `{"contract":"latinum.synthetic.v1","profile":"aws","synthetic":true,"scale":7,"tenant":"synthetic-1","ready":true,"capabilities":["register","transfer","reserve","post","partial","void","reconcile","statements"],"dependencies":{"broker":true,"store":true,"ledger":true,"policy":true,"identity":true}}`)
	}))
	defer srv.Close()
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	tokenFile := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(tokenFile, []byte(`["scoped"]`), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LATINUM_URL", srv.URL)
	t.Setenv("LATINUM_ALLOWED_ORIGIN", srv.URL)
	t.Setenv("LATINUM_TOKENS_FILE", tokenFile)
	for _, outcome := range []error{nil, l.ErrMismatch, context.Canceled} {
		ctx, cancel := context.WithCancel(t.Context())
		err := selectTarget(ctx, "aws", 1, nil, func(v target) error {
			v.pool = pool
			client, err := v.connect(ctx, 0)
			if err != nil {
				return err
			}
			defer client.Close()
			if outcome == context.Canceled {
				cancel()
				return client.Ready(ctx)
			}
			return outcome
		})
		cancel()
		if err != outcome {
			t.Fatal(err)
		}
		res, err := srv.Client().Get(srv.URL + "/ready-check")
		if err == nil {
			res.Body.Close()
			if res.StatusCode != 204 {
				t.Fatal(res.Status)
			}
		}
		if err != nil {
			t.Fatal("external server lost", err)
		}
	}
}

// Run only on a disposable runner. Occupy the corresponding host ports
// before launch to detect accidental port publishing or external attachment.
func TestOwnedCancellation(t *testing.T) {
	profile := os.Getenv("FERENGINAR_LIFECYCLE_PROFILE")
	if profile == "" {
		t.Skip("disposable installation only")
	}
	for _, port := range []int{3001, 5556, 5672, 8888} {
		listener, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
		if err != nil {
			t.Fatal(err)
		}
		defer listener.Close()
	}
	log, err := os.CreateTemp(t.TempDir(), "installation")
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var dir string
	err = runLocal(ctx, profile, 1, log, func(v target) error {
		dir = v.dir
		client, err := v.connect(ctx, 0)
		if err != nil {
			return err
		}
		defer client.Close()
		cancel()
		return client.Ready(ctx)
	})
	if dir == "" || !errors.Is(err, context.Canceled) || err.Error() != context.Canceled.Error() {
		t.Fatalf("unexpected outcome: %v", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("owned files remain")
	}
	b, err := os.ReadFile(log.Name())
	if err != nil || !strings.Contains(string(b), "Cleaned latinum-"+profile+"-") {
		t.Fatal("unconfirmed cleanup")
	}
}

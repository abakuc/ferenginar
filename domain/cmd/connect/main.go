package main

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	l "github.com/abakuc/latinum/sdk/go/latinum"
)

// The distribution digest is reviewed separately from the server response.
const revision = "cbc7ba4515e43a5285de490363cfb96bcc572288"
const checksum = "6dc529f3b6cc6658ed2b22a956488b2af680a080e78c1a6d175c0937b833b497"

type target struct {
	url, origin, dir, tokens, profile string
	pool                              *x509.CertPool
	// Images the local installation pins by digest.
	images []string
}

func (t target) connect(ctx context.Context, index int) (*l.Client, error) {
	config := l.Config{URL: t.url, AllowedOrigin: t.origin, Profile: t.profile, Tenant: fmt.Sprintf("synthetic-%d", index+1), RootCAs: t.pool, Token: func(context.Context) (string, error) { return readTokens(t.tokens, index) }}
	if t.dir != "" {
		return l.ConnectLocal(ctx, config, filepath.Join(t.dir, "api.sock"))
	}
	return l.Connect(ctx, config)
}
func runLocal(ctx context.Context, profile string, n int, log *os.File, use func(target) error) (err error) {
	root, err := os.MkdirTemp("/tmp", "fg-")
	if err != nil {
		return err
	}
	mayRemove := true
	defer func() {
		if mayRemove {
			err = errors.Join(err, os.RemoveAll(root))
		} else {
			err = errors.Join(err, fmt.Errorf("check private installation at %s", root))
		}
	}()
	archive := filepath.Join(root, "source.tar.gz")
	dist := filepath.Join(root, "dist")
	handle := filepath.Join(root, "owned")
	for _, dir := range []string{dist, handle} {
		if err = os.Mkdir(dir, 0700); err != nil {
			return err
		}
	}
	run := func(name string, args ...string) error {
		cmd := exec.CommandContext(ctx, name, args...)
		cmd.Stdout = log
		cmd.Stderr = log
		return cmd.Run()
	}
	if err = run("curl", "-q", "-fsS", "--proto", "=https", "--max-time", "120", "--max-filesize", "67108864", "-o", archive, "https://codeload.github.com/abakuc/latinum/tar.gz/"+revision); err != nil {
		return fmt.Errorf("distribution download: %w", err)
	}
	b, err := os.ReadFile(archive)
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(b)) != checksum {
		return errors.New("unverified Latinum distribution")
	}
	if err = run("tar", "xzf", archive, "-C", dist, "--strip-components=1", "--no-same-owner"); err != nil {
		return err
	}
	compose, err := os.ReadFile(filepath.Join(dist, "local", "compose.yaml"))
	if err != nil {
		return err
	}
	cmd := exec.Command("bash", "local/run.sh", profile, "--consumer", handle, fmt.Sprint(n))
	cmd.Dir = dist
	// The disposable installation needs local tools, never cloud credentials.
	for _, key := range []string{"HOME", "PATH", "USER", "LANG", "GOFLAGS", "GOWORK", "CARGO_HOME", "RUSTUP_HOME", "DOCKER_HOST", "DOCKER_CONTEXT", "BUILDX_BUILDER", "BUILDKIT_HOST", "LATINUM_ENDPOINT", "LATINUM_STORE_URL", "AWS_ENDPOINT_URL", "AWS_ENDPOINT_URL_DYNAMODB", "FIRESTORE_EMULATOR_HOST", "CLOUDFLARE_API_BASE_URL", "TIGERBEETLE_ADDRESS", "RABBITMQ_URL", "AMQP_URL", "PGHOST", "DATABASE_URL"} {
		if value, ok := os.LookupEnv(key); ok {
			cmd.Env = append(cmd.Env, key+"="+value)
		}
	}
	cmd.Stdout = log
	cmd.Stderr = log
	// Ctrl-C cancels requests, then asks the owner to tear down its own stack.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err = cmd.Start(); err != nil {
		return err
	}
	mayRemove = false
	done := make(chan struct{})
	var exit error
	go func() { exit = cmd.Wait(); close(done) }()
	owned, _ := l.StartedHere(func() error {
		if e := os.WriteFile(filepath.Join(handle, "stop"), nil, 0600); e != nil {
			return e
		}
		select {
		case <-done:
			mayRemove = true
			b, e := os.ReadFile(log.Name())
			if exit != nil || e != nil || !strings.Contains(string(b), "\nCleaned latinum-"+profile+"-") {
				return errors.New("local cleanup unconfirmed")
			}
			return nil
		case <-time.After(5 * time.Minute):
			return errors.New("local cleanup timed out")
		}
	})
	defer func() { err = errors.Join(err, owned.Close()) }()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-done:
			return errors.New("local installation exited before readiness")
		case <-time.After(300 * time.Millisecond):
			if _, e := os.Stat(filepath.Join(handle, "ready")); e == nil {
				dir := filepath.Join(handle, "private")
				pool := x509.NewCertPool()
				cert, e := os.ReadFile(filepath.Join(dir, "cert.pem"))
				if e != nil || !pool.AppendCertsFromPEM(cert) {
					return errors.New("missing installation certificate")
				}
				return use(target{"https://localhost", "https://localhost", dir, filepath.Join(dir, "tokens.json"), profile, pool, images(compose)})
			}
		}
	}
}
func selectTarget(ctx context.Context, profile string, n int, log *os.File, use func(target) error) error {
	if profile != "aws" && profile != "cloudflare" && profile != "gcp" {
		return errors.New("expected PROVIDER=aws, cloudflare or gcp")
	}
	url, origin, tokens := os.Getenv("LATINUM_URL"), os.Getenv("LATINUM_ALLOWED_ORIGIN"), os.Getenv("LATINUM_TOKENS_FILE")
	if url != "" {
		if l.ExternalOrigin(url, origin) != nil || tokens == "" {
			return l.ErrUnavailable
		}
		return use(target{url, origin, "", tokens, profile, nil, nil})
	}
	if origin != "" || tokens != "" {
		return l.ErrUnavailable
	}
	return runLocal(ctx, profile, n, log, use)
}
func run(ctx context.Context, path, profile string) (err error) {
	report := exec.CommandContext(ctx, "./out/market", "--mode", "report", "--compared-jsonl", "--file", path)
	report.Env = []string{"PATH=" + os.Getenv("PATH")}
	trace, err := report.Output()
	if err != nil {
		return errors.New("trace comparison failed")
	}
	games, err := plans(trace)
	if err != nil {
		return err
	}
	raw, err := os.ReadFile("domain/package.yaml")
	if err != nil {
		return err
	}
	open := func(ext string) (*os.File, error) {
		return os.OpenFile(path+ext, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	}
	out, err := open(".receipts")
	if err != nil {
		return err
	}
	defer out.Close()
	log, err := open(".install.log")
	if err != nil {
		return err
	}
	defer log.Close()
	enc := json.NewEncoder(out)
	if err = enc.Encode(map[string]any{"trace": fmt.Sprintf("%x", sha256.Sum256(trace)), "profile": profile, "local": os.Getenv("LATINUM_URL") == ""}); err != nil {
		return err
	}
	err = selectTarget(ctx, profile, len(games), log, func(t target) error {
		for i, g := range games {
			client, e := t.connect(ctx, i)
			if e != nil {
				return e
			}
			e = execute(ctx, client, g, fmt.Sprintf("synthetic-%d", i+1), raw, enc)
			client.Close()
			if e != nil {
				return e
			}
			fmt.Printf("Game %d · %d instructions matched · positions %v · zero pending\n", g.ID, len(g.Terms), g.Positions)
		}
		return nil
	})
	if err != nil {
		_ = enc.Encode(map[string]string{"outcome": "incomplete"})
		return err
	}
	if err = enc.Encode(map[string]string{"outcome": "compared"}); err != nil {
		return err
	}
	return out.Sync()
}
func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	limit := 20 * time.Minute
	bench := len(os.Args) == 6 && os.Args[1] == "benchmark"
	if bench {
		// Three installations, and reconciliation slows as the journal grows.
		limit = 75 * time.Minute
	}
	ctx, stop := context.WithTimeout(ctx, limit)
	defer stop()
	if bench {
		if err := runBench(ctx, os.Args[2], os.Args[3], os.Args[4], os.Args[5]); err != nil {
			fmt.Fprintln(os.Stderr, "Benchmark invalid:", err)
			os.Exit(1)
		}
		fmt.Println("Every run reconciled. Times are from local emulators only.")
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "compete-plan" {
		_, _ = os.Stdout.Write(competePlan())
		return
	}
	if len(os.Args) == 4 && os.Args[1] == "compete" {
		if err := runCompete(ctx, os.Args[2], os.Args[3]); err != nil {
			fmt.Fprintln(os.Stderr, "Competing instructions did not pass:", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) == 4 {
		s, ok := scenarios[os.Args[1]]
		if !ok {
			fmt.Fprintln(os.Stderr, "expected stress, money, money-complete or compete")
			os.Exit(2)
		}
		if err := runScenario(ctx, s, os.Args[2], os.Args[3]); err != nil {
			fmt.Fprintln(os.Stderr, s.title, "did not pass:", err)
			os.Exit(1)
		}
		fmt.Println("Synthetic comparison complete. No independent qualification.")
		return
	}
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: connect [stress|money] TRACE PROFILE, or connect benchmark WORKLOAD PLAN PROFILE REVISION")
		os.Exit(2)
	}
	if err := run(ctx, os.Args[1], os.Args[2]); err != nil {
		fmt.Fprintln(os.Stderr, "Connected run incomplete:", err)
		os.Exit(1)
	}
	fmt.Println("Synthetic comparison complete. No independent qualification.")
}

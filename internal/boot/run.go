package boot

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// Supervisor launches the version in force and watches it.
type Supervisor struct {
	Store Store
	// Args are the server's: `serve --http … --dir …`, as they came.
	Args []string
	// Health is where to ask whether it is serving yet.
	Health string
	// Grace is how long a new version is given to answer. Past that with no
	// answer, it is considered not to have worked.
	Grace time.Duration
	// Settle is how long it has to keep answering before it is called good.
	// Without it, a version that starts, answers once and dies in a loop would
	// be marked last-good and there would be nowhere to go back to.
	Settle time.Duration
}

// Run does not return until somebody really asks to stop.
func (s *Supervisor) Run() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	for {
		tag := s.Store.Current()
		if tag == "" {
			return i18n.Errorf("there is no version installed in %s", s.Store.Dir)
		}
		healthy, code, err := s.once(ctx, tag)
		if ctx.Err() != nil {
			return nil // we were asked to stop; the child already left with us
		}
		if err != nil {
			log.Printf("boot: %s no pudo lanzarse: %v", tag, err)
		}

		d := Decide(tag, s.Store.LastGood(), s.Store.Next(), healthy, code)
		log.Printf("boot: %s", d.Why)
		if d.Tag != tag {
			if err := s.Store.SetCurrent(d.Tag); err != nil {
				return err
			}
		}
		// The request is consumed whatever happens: one that survived the attempt
		// would retry the same broken version on every start, forever.
		if s.Store.Next() != "" {
			_ = s.Store.ClearNext()
		}
		if d.Rollback {
			// Noted, so restarting the container with the same image does not try
			// it again (see `Seed`).
			if err := s.Store.SetFailed(tag); err != nil {
				log.Printf("boot: no pude anotar %s como fallida: %v", tag, err)
			}
			// A breather before relaunching, so as not to fill the disk with logs
			// if what fails is the environment and not the version.
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(2 * time.Second):
			}
		}
	}
}

// once launches a version and waits for it to end. Returns whether it served.
func (s *Supervisor) once(ctx context.Context, tag string) (healthy bool, code int, err error) {
	cmd := exec.Command(s.Store.Binary(tag), s.Args...)
	cmd.Stdout, cmd.Stderr, cmd.Stdin = os.Stdout, os.Stderr, os.Stdin
	cmd.Env = append(os.Environ(), ChildEnv+"=1")
	if err := cmd.Start(); err != nil {
		return false, 0, err
	}
	log.Printf("boot: sirviendo %s (pid %d)", tag, cmd.Process.Pid)

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	// The signal is passed to the child and awaited: killing it outright would
	// leave the database half closed.
	go func() {
		<-ctx.Done()
		if cmd.Process != nil {
			_ = cmd.Process.Signal(syscall.SIGTERM)
		}
	}()

	good := make(chan struct{})
	go func() {
		if s.await(ctx, cmd) {
			close(good)
		}
	}()

	select {
	case <-good:
		healthy = true
		if s.Store.LastGood() != tag {
			if err := s.Store.SetLastGood(tag); err != nil {
				log.Printf("boot: no pude anotar %s como buena: %v", tag, err)
			} else {
				log.Printf("boot: %s answered for %s; it is now the last good version", tag, s.Settle)
			}
		}
		err = <-done
	case err = <-done:
	}
	return healthy, exitCode(err), err
}

// await says whether the version served AND held.
func (s *Supervisor) await(ctx context.Context, cmd *exec.Cmd) bool {
	client := &http.Client{Timeout: 2 * time.Second}
	deadline := time.Now().Add(s.Grace)
	var since time.Time
	for time.Now().Before(deadline) || !since.IsZero() {
		if ctx.Err() != nil {
			return false
		}
		if alive(client, s.Health) {
			if since.IsZero() {
				since = time.Now()
			}
			if time.Since(since) >= s.Settle {
				return true
			}
		} else {
			// It answered and stopped: the settle clock goes back to zero.
			since = time.Time{}
			if time.Now().After(deadline) {
				return false
			}
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(time.Second):
		}
	}
	return false
}

func alive(c *http.Client, url string) bool {
	res, err := c.Get(url)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	return res.StatusCode == http.StatusOK
}

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	var ee *exec.ExitError
	if ok := asExit(err, &ee); ok {
		return ee.ExitCode()
	}
	return -1
}

func asExit(err error, target **exec.ExitError) bool {
	if ee, ok := err.(*exec.ExitError); ok {
		*target = ee
		return true
	}
	return false
}

// HealthURL works out where to ask from the listen address.
//
// `0.0.0.0` and `::` mean "on all", not an address that can be called: the
// loopback is asked, which is where it always is.
func HealthURL(addr string) string {
	if addr == "" {
		addr = "127.0.0.1:8090"
	}
	host, port, ok := strings.Cut(addr, ":")
	if !ok {
		host, port = "127.0.0.1", addr
	}
	if host == "" || host == "0.0.0.0" || host == "::" || host == "[::]" {
		host = "127.0.0.1"
	}
	return "http://" + host + ":" + port + "/api/version"
}

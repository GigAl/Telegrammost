package browser

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"sync/atomic"
	"syscall"
	"time"

	"telegrammost/internal/domain"
)

const externalLinkTimeout = 15 * time.Second

type externalLinkDispatcher struct {
	queue    chan string
	ctx      context.Context
	cancel   context.CancelFunc
	run      func(context.Context, string) error
	report   func(error)
	timeout  time.Duration
	sequence atomic.Uint64
	done     chan struct{}
}

func newExternalLinkDispatcher(run func(context.Context, string) error, report func(error)) *externalLinkDispatcher {
	ctx, cancel := context.WithCancel(context.Background())
	d := &externalLinkDispatcher{queue: make(chan string, 4), ctx: ctx, timeout: externalLinkTimeout, cancel: cancel, run: run, report: report, done: make(chan struct{})}
	go func() {
		defer close(d.done)
		for {
			if ctx.Err() != nil {
				return
			}
			select {
			case <-ctx.Done():
				return
			case link := <-d.queue:
				if ctx.Err() != nil {
					return
				}
				id := d.sequence.Add(1)
				log.Printf("external link launch requested id=%d", id)
				request, cancelRequest := context.WithTimeout(ctx, d.timeout)
				err := d.run(request, link)
				timedOut := request.Err() == context.DeadlineExceeded
				cancelRequest()
				if err != nil {
					log.Printf("external link launch failed id=%d timeout=%t", id, timedOut)
				} else {
					log.Printf("external link handed to browser id=%d", id)
				}
				if d.report != nil && ctx.Err() == nil {
					d.report(err)
				}
			}
		}
	}()
	return d
}

func (d *externalLinkDispatcher) enqueue(link string) error {
	safe, err := externalHTTPURL(link)
	if err != nil {
		return err
	}
	if d.ctx.Err() != nil {
		return fmt.Errorf("link opener stopped")
	}
	select {
	case <-d.done:
		return fmt.Errorf("link opener stopped")
	default:
	}
	select {
	case d.queue <- safe:
		return nil
	default:
		return fmt.Errorf("browser launch queue is full")
	}
}

func launchExternalHelper(ctx context.Context, link string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, exe, "-open-external-url", link)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return cmd.Run() // Only this owned helper is terminated on timeout, never a browser.
}

func (d *externalLinkDispatcher) close() {
	d.cancel()
	select {
	case <-d.done:
	case <-time.After(2 * time.Second):
	}
}

var externalHTTPURL = domain.ExternalHTTPURL

type Dispatcher = externalLinkDispatcher

func New(report func(error)) *Dispatcher {
	return newExternalLinkDispatcher(launchExternalHelper, report)
}
func (d *externalLinkDispatcher) Enqueue(link string) error { return d.enqueue(link) }
func (d *externalLinkDispatcher) Close()                    { d.close() }

//go:build windows

package main

import (
	"context"
	"log"
	"time"

	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/eventlog"
)

func isWindowsService() (bool, error) {
	return svc.IsWindowsService()
}

func runAsService() error {
	// When running as service, write logs to a file next to the exe.
	_ = setupFileLogging()

	name := "PrintixRelay"
	return svc.Run(name, &windowsService{serviceName: name})
}

type windowsService struct {
	serviceName string
}

func (m *windowsService) Execute(args []string, r <-chan svc.ChangeRequest, s chan<- svc.Status) (bool, uint32) {
	el, _ := eventlog.Open(m.serviceName)
	if el != nil {
		defer el.Close()
	}

	const accepts = svc.AcceptStop | svc.AcceptShutdown
	s <- svc.Status{State: svc.StartPending}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errCh := make(chan error, 1)
	go func() {
		errCh <- runRelay(ctx, true)
	}()

	s <- svc.Status{State: svc.Running, Accepts: accepts}

	for {
		select {
		case err := <-errCh:
			if err != nil {
				log.Printf("SERVICE: relay exited with error: %v", err)
				if el != nil {
					_ = el.Error(1, err.Error())
				}
			}
			s <- svc.Status{State: svc.StopPending}
			return false, 0
		case c := <-r:
			switch c.Cmd {
			case svc.Interrogate:
				s <- c.CurrentStatus
			case svc.Stop, svc.Shutdown:
				log.Printf("SERVICE: stop requested")
				if el != nil {
					_ = el.Info(1, "stop requested")
				}
				s <- svc.Status{State: svc.StopPending}
				cancel()
				// Wait for relay to exit (with a bounded wait).
				select {
				case <-errCh:
				case <-time.After(30 * time.Second):
				}
				return false, 0
			default:
			}
		}
	}
}

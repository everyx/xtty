package intent

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/godbus/dbus/v5"
)

// Handlers receive validated requests on godbus method goroutines, which may
// run concurrently; apps must dispatch them to their UI goroutine themselves.
type Handlers struct {
	Launch   func(Request)
	Activate func()
	Open     func([]string)
}

type terminalService struct {
	h Handlers
}

func (s *terminalService) LaunchCommand(commands []map[string]dbus.Variant, desktopEntry []byte, options map[string]dbus.Variant, _ map[string]dbus.Variant) *dbus.Error {
	req, failures := decodeLaunch(commands, desktopEntry, options)
	if len(req.Commands) > 0 && s.h.Launch != nil {
		s.h.Launch(req)
	}
	if len(failures) > 0 {
		return invalidArgs("%s", strings.Join(failures, "; "))
	}
	if s.h.Launch == nil {
		return dbus.MakeFailedError(errors.New("terminal intent is unavailable"))
	}
	return nil
}

type applicationService struct {
	h Handlers
}

func (s *applicationService) Activate(_ map[string]dbus.Variant) *dbus.Error {
	if s.h.Activate != nil {
		s.h.Activate()
	}
	return nil
}

func (s *applicationService) Open(uris []string, _ map[string]dbus.Variant) *dbus.Error {
	if s.h.Open != nil {
		s.h.Open(uris)
	}
	return nil
}

func (s *applicationService) ActivateAction(_ string, _ []dbus.Variant, _ map[string]dbus.Variant) *dbus.Error {
	return invalidArgs("unknown action")
}

// Serve exports the Terminal Intent and Application interfaces on ObjectPath
// and claims BusName on conn.
func Serve(conn *dbus.Conn, h Handlers) error {
	if conn == nil {
		return errors.New("intent: nil D-Bus connection")
	}
	if err := conn.Export(&terminalService{h: h}, ObjectPath, TerminalInterface); err != nil {
		return err
	}
	if err := conn.Export(&applicationService{h: h}, ObjectPath, ApplicationInterface); err != nil {
		return err
	}
	reply, err := conn.RequestName(BusName, dbus.NameFlagDoNotQueue)
	if err != nil {
		return err
	}
	if reply != dbus.RequestNameReplyPrimaryOwner {
		return fmt.Errorf("intent: bus name %s is already owned", BusName)
	}
	return nil
}

// Connect opens the session bus, serves the intent interfaces, and closes the
// connection when ctx ends. It does not autostart a session bus.
func Connect(ctx context.Context, h Handlers) error {
	if ctx != nil && ctx.Err() != nil {
		return ctx.Err()
	}
	conn, err := dbus.SessionBusPrivateNoAutoStartup()
	if err != nil {
		return err
	}
	if err := conn.Auth(nil); err != nil {
		_ = conn.Close()
		return err
	}
	if err := conn.Hello(); err != nil {
		_ = conn.Close()
		return err
	}
	if err := Serve(conn, h); err != nil {
		_ = conn.Close()
		return err
	}
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			_ = conn.Close()
			return err
		}
		go func() {
			<-ctx.Done()
			_ = conn.Close()
		}()
	}
	return nil
}

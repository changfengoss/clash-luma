package device

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

const serviceName = "LumaTUN"
const endpoint = "Resident-v1"

func servicePath() (string, error) {
	root, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "LumaTUNService.exe"), nil
}

func validOwner(s string) bool {
	sid, err := windows.StringToSid(s)
	return err == nil && sid.IsValid() && sid.String() == s
}

func serverPID(c net.Conn) (uint32, error) {
	f, ok := c.(interface{ Fd() uintptr })
	if !ok {
		return 0, permission
	}
	var pid uint32
	err := windows.GetNamedPipeServerProcessId(windows.Handle(f.Fd()), &pid)
	return pid, err
}

// Derive the allowed SID from the requesting desktop process, including
// when a different administrator supplies the UAC credentials.
func peerOwner(c net.Conn) (string, error) {
	pid, err := serverPID(c)
	if err != nil {
		return "", err
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(h)
	var token windows.Token
	if err := windows.OpenProcessToken(h, windows.TOKEN_QUERY, &token); err != nil {
		return "", err
	}
	defer token.Close()
	user, err := token.GetTokenUser()
	if err != nil {
		return "", err
	}
	return user.User.Sid.String(), nil
}

func queryService() (svc.Status, error) {
	m, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return svc.Status{}, err
	}
	defer windows.CloseServiceHandle(m)
	name, _ := windows.UTF16PtrFromString(serviceName)
	h, err := windows.OpenService(m, name, windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return svc.Status{}, err
	}
	s := mgr.Service{Name: serviceName, Handle: h}
	defer s.Close()
	return s.Query()
}

func registered() (bool, error) {
	_, err := queryService()
	if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return false, nil
	}
	return err == nil, err
}

func dialResident() (net.Conn, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	c, err := winio.DialPipeAccess(ctx, path(endpoint), windows.FILE_READ_DATA|windows.FILE_WRITE_DATA|windows.FILE_READ_ATTRIBUTES|windows.SYNCHRONIZE)
	if err != nil {
		return nil, err
	}
	// Never send packets to an endpoint not owned by the running SCM service.
	pid, err := serverPID(c)
	s, queryErr := queryService()
	if err != nil || queryErr != nil || s.State != svc.Running || pid == 0 || s.ProcessId != pid {
		c.Close()
		return nil, permission
	}
	return c, nil
}

func installResident(owner string) error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	exe, err := servicePath()
	if err != nil {
		return err
	}
	if err = installCopy(exe); err != nil {
		return err
	}
	s, err := m.CreateService(serviceName, exe, mgr.Config{StartType: mgr.StartAutomatic, DisplayName: "Luma TUN", Description: "在当前用户开启 Luma TUN 时管理虚拟网卡。"}, "--tun-helper", "run:"+owner)
	if err != nil {
		os.Remove(exe)
		return err
	}
	defer s.Close()
	if err = s.Start(); err != nil {
		s.Delete()
		os.Remove(exe)
		return err
	}
	return nil
}

func removeResident() error {
	exe, err := servicePath()
	if err != nil {
		return err
	}
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(serviceName)
	if err != nil {
		return err
	}
	defer s.Close()
	cfg, err := s.Config()
	if err != nil {
		return err
	}
	prefix := syscall.EscapeArg(exe) + " --tun-helper run:"
	if !strings.HasPrefix(cfg.BinaryPathName, prefix) || !validOwner(strings.TrimPrefix(cfg.BinaryPathName, prefix)) {
		return permission
	}
	st, err := s.Query()
	if err != nil {
		return err
	}
	if st.State != svc.Stopped {
		if _, err = s.Control(svc.Stop); err != nil && !errors.Is(err, windows.ERROR_SERVICE_NOT_ACTIVE) {
			return err
		}
		for range 100 {
			st, err = s.Query()
			if err != nil {
				return err
			}
			if st.State == svc.Stopped {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		if st.State != svc.Stopped {
			return errBusy
		}
	}
	// The service process may be unwinding for a moment after reporting stopped.
	for range 30 {
		err = removeIfPresent(exe)
		if err == nil {
			return s.Delete()
		}
		time.Sleep(100 * time.Millisecond)
	}
	return err
}

type serviceHandler struct{ owner string }

func runResident(owner string) error { return svc.Run(serviceName, serviceHandler{owner}) }
func (h serviceHandler) Execute(_ []string, requests <-chan svc.ChangeRequest, changes chan<- svc.Status) (bool, uint32) {
	changes <- svc.Status{State: svc.StartPending}
	// Give the interactive user only data access. Generic write would include
	// FILE_CREATE_PIPE_INSTANCE. go-winio also rejects remote clients.
	acl := "D:P(A;;GA;;;SY)(A;;0x00100083;;;" + h.owner + ")"
	l, err := winio.ListenPipe(path(endpoint), &winio.PipeConfig{SecurityDescriptor: acl, InputBufferSize: 256 << 10, OutputBufferSize: 256 << 10})
	if err != nil {
		return true, 1
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- (&broker{serve: serveTun}).run(ctx, l, func(net.Conn) bool { return true }) }()
	running := svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	changes <- running
	for {
		select {
		case req, ok := <-requests:
			if !ok || req.Cmd == svc.Stop || req.Cmd == svc.Shutdown {
				changes <- svc.Status{State: svc.StopPending}
				cancel()
				<-done
				return false, 0
			}
			if req.Cmd == svc.Interrogate {
				changes <- running
			}
		case <-done:
			return true, 2
		}
	}
}

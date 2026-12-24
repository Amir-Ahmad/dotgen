package engine

import (
	"encoding/gob"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
)

// One helper per plan/apply. Only destination checks and installs cross the
// privilege boundary; the helper never loads config or runs template commands.
type rootSession struct {
	command func() (*exec.Cmd, error)
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	enc     *gob.Encoder
	dec     *gob.Decoder
}

type rootRequest struct {
	Op             Operation
	Content        []byte
	Mode           os.FileMode
	Force, Install bool
}

type rootReply struct {
	Status Status
	Error  string
}

func newRootSession() *rootSession {
	if os.Geteuid() == 0 {
		return &rootSession{}
	}
	return &rootSession{command: becomeCommand}
}

func becomeCommand() (*exec.Cmd, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	runner := os.Getenv("DOTGEN_BECOME")
	if runner == "" {
		runner = "sudo"
	}
	return exec.Command(runner, exe, "become-helper"), nil
}

func (s *rootSession) required(op Operation) bool {
	return op.Become && s.command != nil
}

func (s *rootSession) inspect(op Operation, content []byte, force bool) (Status, error) {
	status, err := inspectDestination(op, content, force)
	if !s.required(op) || !errors.Is(err, os.ErrPermission) {
		return status, err
	}
	if err := s.start(); err != nil {
		return "", fmt.Errorf("%s: %w", op.Target, err)
	}
	return s.call(rootRequest{Op: op, Content: content, Force: force})
}

func (s *rootSession) start() error {
	if s.cmd != nil {
		return nil
	}
	cmd, err := s.command()
	if err != nil {
		return err
	}
	cmd.Stderr = os.Stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		stdin.Close()
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("starting become helper: %w", err)
	}
	s.cmd, s.stdin = cmd, stdin
	s.enc, s.dec = gob.NewEncoder(stdin), gob.NewDecoder(stdout)
	// Start alone doesn't mean authentication succeeded. Wait before any writes.
	var ready bool
	if err := s.dec.Decode(&ready); err != nil {
		return fmt.Errorf("become helper failed to start (%s): %w", cmd.Path, err)
	}
	if !ready {
		return errors.New("become helper not ready")
	}
	return nil
}

func (s *rootSession) close() {
	if s.cmd != nil {
		s.stdin.Close()
		s.cmd.Wait()
	}
}

func (s *rootSession) call(req rootRequest) (Status, error) {
	if err := s.enc.Encode(req); err != nil {
		return "", fmt.Errorf("sending become request: %w", err)
	}
	var reply rootReply
	if err := s.dec.Decode(&reply); err != nil {
		return "", fmt.Errorf("reading become reply: %w", err)
	}
	if reply.Error != "" {
		return "", errors.New(reply.Error)
	}
	return reply.Status, nil
}

// ServeBecome handles requests from the unprivileged dotgen process.
func ServeBecome(r io.Reader, w io.Writer) error {
	dec, enc := gob.NewDecoder(r), gob.NewEncoder(w)
	if err := enc.Encode(true); err != nil {
		return err
	}
	for {
		var req rootRequest
		if err := dec.Decode(&req); err == io.EOF {
			return nil
		} else if err != nil {
			return err
		}
		if !req.Op.Become {
			return errors.New("unexpected unprivileged operation")
		}
		var reply rootReply
		var err error
		if req.Install {
			err = install(req.Op, fileOutput{req.Content, req.Mode})
		} else {
			reply.Status, err = inspectDestination(req.Op, req.Content, req.Force)
		}
		if err != nil {
			reply.Error = err.Error()
		}
		if err := enc.Encode(reply); err != nil {
			return err
		}
	}
}

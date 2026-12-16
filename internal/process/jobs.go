package process

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	maxRunning = 4
	maxTracked = 16 // retain a few completed jobs for later status checks
)

// Jobs belongs to one conversation. Only the sequential tool loop changes
// this list. The model gets IDs like job-1, never arbitrary operating system PIDs.
type Jobs struct {
	nextID  int
	tracked []*job
}

type job struct {
	id      string
	command string
	cancel  context.CancelFunc
	output  *capture
	done    chan struct{}
	result  string // read only after done closes
}

func (jobs *Jobs) Start(ctx context.Context, shell Shell, dir, command string, timeout time.Duration, clean func(string) string) (string, error) {
	if err := jobs.makeRoom(); err != nil {
		return "", err
	}
	// Zero removes only the timer. Stop and session cancellation still work.
	var cancel context.CancelFunc
	if timeout == 0 {
		ctx, cancel = context.WithCancel(ctx)
	} else {
		ctx, cancel = context.WithTimeout(ctx, timeout)
	}
	output := &capture{clean: clean, limit: shell.CaptureBytes}
	cmd, cleanup, err := shell.launch(ctx, dir, command, output)
	if err != nil {
		cancel()
		return "", err
	}

	jobs.nextID++
	server := &job{
		id:      fmt.Sprintf("job-%d", jobs.nextID),
		command: command,
		cancel:  cancel,
		output:  output,
		done:    make(chan struct{}),
	}
	jobs.tracked = append(jobs.tracked, server)

	// A goroutine waits instead of blocking the agent. It is the only place
	// that calls Wait for this job. Signal completion after child cleanup.
	go func() {
		err := cmd.Wait()
		cleanup()
		switch {
		case ctx.Err() == context.DeadlineExceeded:
			server.result = "timed out after " + timeout.String()
		case ctx.Err() == context.Canceled:
			server.result = "stopped"
		case err != nil:
			server.result = "exited: " + err.Error()
		default:
			server.result = "exited: exit status 0"
		}
		cancel()
		close(server.done)
	}()
	return server.id, nil
}

// List reads the live registry, independent of conversation compaction.
func (jobs *Jobs) List() string {
	var lines []string
	for _, j := range jobs.tracked {
		state := "running"
		if !j.running() {
			state = j.result
		}
		lines = append(lines, fmt.Sprintf("%s: %s | %.160s", j.id, state, j.command))
	}
	if len(lines) == 0 {
		return "No session jobs."
	}
	return strings.Join(lines, "\n")
}

func (jobs *Jobs) Done(id string) (<-chan struct{}, error) {
	j, err := jobs.find(id)
	if err != nil {
		return nil, err
	}
	return j.done, nil
}

func (server *job) running() bool {
	select {
	case <-server.done:
		return false
	default:
		return true
	}
}

func (jobs *Jobs) find(id string) (*job, error) {
	for _, server := range jobs.tracked {
		if server.id == id {
			return server, nil
		}
	}
	return nil, fmt.Errorf("unknown process_id %q in this session", id)
}

func (jobs *Jobs) Status(id string) (string, error) {
	server, err := jobs.find(id)
	if err != nil {
		return "", err
	}
	state := "running"
	if !server.running() {
		state = server.result
	}
	return fmt.Sprintf("process_id=%s: %s\n%s", id, state, server.output.snapshot()), nil
}

func (jobs *Jobs) Stop(id string) (string, error) {
	server, err := jobs.find(id)
	if err != nil {
		return "", err
	}
	server.cancel()
	<-server.done
	return jobs.Status(id)
}

// StopAll runs on every session exit. Cancel everyone before waiting for any
// one job so that a slow cleanup doesn't delay stopping the other servers.
func (jobs *Jobs) StopAll() {
	for _, server := range jobs.tracked {
		server.cancel()
	}
	for _, server := range jobs.tracked {
		<-server.done
	}
}

func (jobs *Jobs) makeRoom() error {
	running, oldestFinished := 0, -1
	for index, server := range jobs.tracked {
		if server.running() {
			running++
		} else if oldestFinished == -1 {
			oldestFinished = index
		}
	}
	if running >= maxRunning {
		return errors.New("background job limit reached; stop a job before starting another")
	}
	if len(jobs.tracked) == maxTracked {
		jobs.tracked = append(jobs.tracked[:oldestFinished], jobs.tracked[oldestFinished+1:]...)
	}
	return nil
}

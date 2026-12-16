package tools

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// Poll only a literal loopback destination. Do not inherit proxies, follow
// redirects, return bodies or rely on the machine's localhost DNS settings.
func (tools Registry) waitHTTP(ctx context.Context, args bashArguments) (string, error) {
	if tools.StrictShell {
		return "", errors.New("strict shell: use a preapproved verification command")
	}
	if tools.Jobs == nil || args.ProcessID == "" || args.Command != "" {
		return "", errors.New("wait requires process_id and url, not command")
	}
	done, err := tools.Jobs.Done(args.ProcessID)
	if err != nil {
		return "", err
	}
	u, err := url.Parse(args.URL)
	if err != nil || u.Scheme != "http" || u.User != nil || u.Fragment != "" || len(args.URL) > 2048 ||
		(tools.Clean != nil && tools.Clean(args.URL) != args.URL) {
		return "", errors.New("use a credential-free loopback HTTP URL")
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port < 1 || port > 65535 {
		return "", errors.New("specify a port from 1 to 65535")
	}
	switch u.Hostname() {
	case "localhost", "127.0.0.1", "::1":
	default:
		return "", errors.New("wait accepts only localhost, 127.0.0.1 or [::1]")
	}
	want := 200
	if args.ExpectedStatus != nil {
		want = *args.ExpectedStatus
	}
	maxSeconds := min(120, int(tools.Timeout/time.Second))
	seconds := min(30, maxSeconds)
	if args.Timeout != nil {
		seconds = *args.Timeout
	}
	if seconds < 1 || seconds > maxSeconds || want < 100 || want > 599 {
		return "", fmt.Errorf("wait timeout must be 1–%d seconds and expected_status 100–599", maxSeconds)
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(seconds)*time.Second)
	defer cancel()
	go func() {
		select {
		case <-done:
			cancel()
		case <-ctx.Done():
		}
	}()
	transport := &http.Transport{DisableKeepAlives: true, MaxResponseHeaderBytes: 32 << 10}
	if u.Hostname() == "localhost" {
		transport.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
			var dialer net.Dialer
			conn, err := dialer.DialContext(ctx, network, "127.0.0.1:"+u.Port())
			if err == nil {
				return conn, nil
			}
			return dialer.DialContext(ctx, network, "[::1]:"+u.Port())
		}
	}
	client := &http.Client{Transport: transport, Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	last := "no HTTP response"
	for {
		select {
		case <-done:
			status, _ := tools.Jobs.Status(args.ProcessID)
			return status, errors.New("job ended before readiness")
		default:
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return "", errors.New("invalid readiness URL")
		}
		resp, err := client.Do(req)
		if err == nil {
			resp.Body.Close()
			last = fmt.Sprintf("HTTP %d", resp.StatusCode)
			if resp.StatusCode == want {
				select {
				case <-done:
					continue
				default:
				}
				return args.ProcessID + ": ready; " + last, nil
			}
		}
		select {
		case <-done:
			continue
		case <-ctx.Done():
			select {
			case <-done:
				continue
			default:
			}
			return "", fmt.Errorf("waiting for HTTP %d: %w (%s); inspect job status", want, ctx.Err(), last)
		case <-time.After(500 * time.Millisecond):
		}
	}
}

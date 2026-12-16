package permissions

import (
	"regexp"
	"slices"
	"strings"
)

var loopback = regexp.MustCompile(`^https?://(localhost|127\.0\.0\.1|\[::1\])(:[0-9]{1,5})?(/[^\s\\{}[\]]*)?$`)
var curlSwitches = regexp.MustCompile(`^-[sSfiIvq]+$`)
var number = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?$`)

// Exactly one loopback URL. No redirects, config files, uploads, proxy
// overrides, output files or @file reads. Unknown flags require approval.
func localCurl(args []string) bool {
	found := false
	for len(args) > 0 {
		arg := args[0]
		args = args[1:]
		if loopback.MatchString(arg) && !found {
			found = true
			continue
		}
		if curlSwitches.MatchString(arg) || slices.Contains([]string{
			"--silent", "--show-error", "--fail", "--fail-with-body", "--include", "--head", "--retry-connrefused",
		}, arg) {
			continue
		}
		if len(args) == 0 {
			return false
		}
		value := args[0]
		args = args[1:]
		switch arg {
		case "-o", "--output":
			if value != "/dev/null" && value != "-" {
				return false
			}
		case "-w", "--write-out":
			if strings.HasPrefix(value, "@") || strings.Contains(value, "%output") {
				return false
			}
		case "-X", "--request":
			if !slices.Contains([]string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"}, value) {
				return false
			}
		case "-H", "--header", "-d", "--data", "--data-raw", "--data-binary", "--json":
			if strings.HasPrefix(value, "@") {
				return false
			}
		case "-m", "--max-time", "--connect-timeout", "--retry", "--retry-delay", "--retry-max-time":
			if !number.MatchString(value) {
				return false
			}
		default:
			return false
		}
	}
	return found
}

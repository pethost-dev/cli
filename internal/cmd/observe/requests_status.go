package observe

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/pethost-dev/cli/internal/fail"
)

// statusOf reads --status for cmd as the API's status_class: 5 for "5xx", 404 for "404"; 0 = any.
// The machine judges it.
func statusOf(cmd *cobra.Command, value string) (uint32, error) {
	if value == "" {
		return 0, nil
	}

	if len(value) == 3 && value[0] >= '1' && value[0] <= '9' {
		digits := strings.TrimSuffix(strings.ToLower(value), "xx")
		if status, err := strconv.ParseUint(digits, 10, 32); err == nil {
			return uint32(status), nil
		}
	}

	message := fmt.Sprintf("%s: --status %q is neither a class of statuses such as 5xx nor one status such as 404", cmd.CommandPath(), value)
	return 0, fail.Usage(message, cmd.UseLine())
}

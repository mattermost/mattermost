package pluginapi

import (
	"time"
)

var backoffTimeouts = []time.Duration{
	50 * time.Millisecond,
	100 * time.Millisecond,
	200 * time.Millisecond,
	200 * time.Millisecond,
	400 * time.Millisecond,
	400 * time.Millisecond,
}

// progressiveRetry executes a BackoffOperation and waits an increasing time before retrying the operation.
func progressiveRetry(operation func() error) error {
	var err error

	for _, timeout := range backoffTimeouts {
		err = operation()
		if err == nil {
			return nil
		}

		time.Sleep(timeout)
	}

	return err
}

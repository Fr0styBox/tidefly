// Package renewal defines how an agent proves it holds its current key when it
// asks for a new certificate.
package renewal

import (
	"fmt"
	"time"
)

// MaxSkew is how far the time of a proof may differ from the plane's clock.
const MaxSkew = 5 * time.Minute

// Message returns the bytes an agent signs.
func Message(workerID string, unixTime int64) []byte {
	return fmt.Appendf(nil, "tidefly certificate renewal\n%s\n%d", workerID, unixTime)
}

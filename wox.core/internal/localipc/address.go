package localipc

import (
	"net"

	"github.com/google/uuid"
)

// ListenPrivate uses a unique endpoint for one short-lived child or automation run.
func ListenPrivate(dataDir string) (net.Listener, error) {
	return listen(dataDir, "ipc-"+uuid.NewString(), false)
}

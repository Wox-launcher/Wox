//go:build !darwin || !cgo

package extension

import "fmt"

const supportsDefaultApplication = false

func defaultApplication(target string) (Application, error) {
	return Application{}, fmt.Errorf("default application lookup is unavailable on this platform")
}

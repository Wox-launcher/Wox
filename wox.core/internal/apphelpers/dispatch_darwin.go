package apphelpers

import (
	"os"
	"wox/internal/selfexec"
	"wox/util/ocr"
	"wox/util/permission"
)

func registerPlatform(handlers map[selfexec.Task]func() int) {
	handlers[permission.ProbeHelperTask] = func() int { return permission.RunProbeHelper(os.Stdin, os.Stdout) }
	handlers[ocr.VisionHelperTask] = func() int { return ocr.RunMacOSVisionOCRHelper(os.Stdin, os.Stdout) }
}

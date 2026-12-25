package hardware

import "io/fs"

func readTicks(root fs.FS) (ticks, error) { return procTicks(root) }
func readGPULoad(root fs.FS) int          { return sysGPULoad(root) }

package main

import "github.com/brendha/drivesync/engine/internal/daemon"

func main() {
	daemon.Run(daemon.Options{
		BinaryName:     "drivesyncd",
		DefaultEdition: "drivesync",
	})
}

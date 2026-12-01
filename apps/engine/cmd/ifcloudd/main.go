package main

import "github.com/brendha/drivesync/engine/internal/daemon"

const defaultIFCloudPublicFolderID = "1yVrG16xj8cmRhofsM6IyVbt4Jtl9ssYV"

func main() {
	daemon.Run(daemon.Options{
		BinaryName:            "ifcloudd",
		DefaultEdition:        "ifcloud",
		DefaultPublicFolderID: defaultIFCloudPublicFolderID,
	})
}

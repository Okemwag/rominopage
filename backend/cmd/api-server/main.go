package main

import "romino-backend/cmd/api-server/bootstrap"

// api-server is the main HTTP + gRPC entrypoint for public and internal APIs.
func main() {
	bootstrap.Run()
}


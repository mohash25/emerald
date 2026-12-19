package main

import (
	"os"
	"strconv"

	"emerald/internal/realtime"
)

func configuredRealtime() (*realtime.Bridge, error) {
	port, key := os.Getenv("EMERALD_REALTIME_PORT"), os.Getenv("EMERALD_REALTIME_KEY")
	if port == "" && key == "" {
		return nil, nil
	}
	number, err := strconv.Atoi(port)
	if err != nil {
		return nil, err
	}
	return realtime.NewBridge(number, key)
}

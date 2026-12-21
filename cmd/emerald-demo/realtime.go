package main

import (
	"os"
	"strconv"

	"emerald/internal/realtime"
)

// configuredRealtime builds the optional Redis and Socket.IO bridge from the demo environment.
func configuredRealtime() (*realtime.Bridge, error) {
	port, key := os.Getenv("EMERALD_REALTIME_PORT"), os.Getenv("EMERALD_REALTIME_KEY")
	redisURL := os.Getenv("EMERALD_REALTIME_REDIS_URL")
	if port == "" && key == "" && redisURL == "" {
		return nil, nil
	}
	number, err := strconv.Atoi(port)
	if err != nil {
		return nil, err
	}
	return realtime.NewBridge(number, key, redisURL, os.Getenv("EMERALD_REALTIME_CHANNEL"))
}

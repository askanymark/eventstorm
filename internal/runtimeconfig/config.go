package runtimeconfig

import (
	"fmt"
	"log/slog"
	"math"
	"os"
	"strconv"
	"time"
)

func Logger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(os.Stdout, nil))
}

func String(key, fallback string) string {
	if value, set := os.LookupEnv(key); set {
		return value
	}
	return fallback
}

func Duration(key string, fallback time.Duration) (time.Duration, error) {
	value := String(key, fallback.String())
	duration, err := time.ParseDuration(value)
	if err != nil || duration <= 0 {
		return 0, fmt.Errorf("%s must be a positive duration", key)
	}
	return duration, nil
}

func Float(key string, fallback float64) (float64, error) {
	value, err := strconv.ParseFloat(String(key, strconv.FormatFloat(fallback, 'g', -1, 64)), 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, fmt.Errorf("%s must be a finite number", key)
	}
	return value, nil
}

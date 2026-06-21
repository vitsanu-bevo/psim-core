package config

import "os"

type Config struct {
	Port             string
	DatabaseURL      string
	RedisURL         string
	NatsURL          string
	JWTSecret        string
	CorsOrigins      string
	LogLevel         string
	DataDir          string // fallback local storage
	SeaweedFSURL    string // SeaweedFS Filer URL  e.g. http://localhost:8888
	SeaweedFSBucket string // bucket name under /buckets/
	AuthServiceURL       string // Auth microservice URL e.g. http://localhost:3101
	AuthAppCode          string // App code for role scoping
	StreamingServiceURL  string // bevo-streaming URL e.g. http://localhost:3300
	DeviceHubURL         string // psim-device-hub URL e.g. http://localhost:3500
}

func Load() *Config {
	return &Config{
		Port:            getEnv("PORT", "3400"),
		DatabaseURL:     getEnv("DATABASE_URL", "postgresql://authuser:authpass@localhost:5433/psimdb?sslmode=disable"),
		RedisURL:        getEnv("REDIS_URL", "redis://localhost:6379"),
		NatsURL:         getEnv("NATS_URL", "nats://localhost:4222"),
		JWTSecret:       getEnv("JWT_SECRET", "fff501c9b968c74eee02f80d9187f622060364d55f6f89ad681a3d7d41e8470a"),
		CorsOrigins:     getEnv("CORS_ORIGINS", "*"),
		LogLevel:        getEnv("LOG_LEVEL", "info"),
		DataDir:         getEnv("DATA_DIR", "./data"),
		SeaweedFSURL:    getEnv("SEAWEEDFS_URL",    "http://localhost:8888"),
		SeaweedFSBucket: getEnv("SEAWEEDFS_BUCKET", "app-psim"),
		AuthServiceURL:      getEnv("AUTH_SERVICE_URL", "http://localhost:3101"),
		AuthAppCode:         getEnv("AUTH_APP_CODE",    "psim-app"),
		StreamingServiceURL: getEnv("STREAMING_SERVICE_URL", "http://localhost:3300"),
		DeviceHubURL:        getEnv("DEVICE_HUB_URL", "http://localhost:3500"),
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

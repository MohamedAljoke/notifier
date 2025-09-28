package main

import "os"

type Config struct {
	Port string
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func LoadConfig() *Config {
	return &Config{
		Port: getEnv("PORT", "8082"),
	}
}

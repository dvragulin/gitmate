package logging

import (
	"log/slog"
	"net/url"
	"os"
	"strings"

	"gitmate/internal/config"
	"gopkg.in/natefinch/lumberjack.v2"
)

func Open(path string, cfg config.Logging) (*slog.Logger, func() error, error) {
	if err := config.PrivateFile(path); err != nil {
		return nil, nil, err
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return nil, nil, err
	}
	if err := file.Close(); err != nil {
		return nil, nil, err
	}
	var level slog.Level
	if err := level.UnmarshalText([]byte(cfg.Level)); err != nil {
		return nil, nil, err
	}
	writer := &lumberjack.Logger{Filename: path, MaxSize: cfg.MaxSizeMB, MaxBackups: cfg.MaxBackups}
	return slog.New(slog.NewJSONHandler(writer, &slog.HandlerOptions{Level: level})), writer.Close, nil
}

func Redactor(instances []config.Source) func(string) string {
	var pairs []string
	seen := make(map[string]bool)
	for _, inst := range instances {
		if secret := os.Getenv(inst.TokenEnv); secret != "" {
			for _, text := range []string{secret, url.QueryEscape(secret), url.PathEscape(secret)} {
				if !seen[text] {
					pairs = append(pairs, text, "[REDACTED]")
					seen[text] = true
				}
			}
		}
	}
	return strings.NewReplacer(pairs...).Replace
}

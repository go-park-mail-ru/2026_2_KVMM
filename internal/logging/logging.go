// Package logging содержит общую настройку логирования приложения
package logging

import (
	"context"
	"fmt"
	"os"
	"strings"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

var defaultLogger = zap.NewNop()

// SetDefault сохраняет общий логер приложения для обработчиков и usecase
func SetDefault(logger *zap.Logger) {
	if logger != nil {
		defaultLogger = logger
	}
}

// Logger возвращает общий логер приложения
func Logger() *zap.Logger {
	return defaultLogger
}

// LogUseCaseError записывает ошибку usecase на debug-уровне
func LogUseCaseError(component, operation string, err error) {
	if err == nil {
		return
	}
	defaultLogger.Debug("usecase operation failed",
		zap.String("component", component),
		zap.String("operation", operation),
		zap.Error(err),
	)
}

// LogUseCaseErrorContext записывает ошибку usecase вместе с ID запроса
func LogUseCaseErrorContext(ctx context.Context, component, operation string, err error) {
	if err == nil {
		return
	}
	LoggerWithContext(ctx).Debug("usecase operation failed",
		zap.String("component", component),
		zap.String("operation", operation),
		zap.Error(err),
	)
}

// LoggerWithContext возвращает логер с полями из context.Context
func LoggerWithContext(ctx context.Context) *zap.Logger {
	if requestID := RequestID(ctx); requestID != "" {
		return defaultLogger.With(zap.String("request_id", requestID))
	}
	return defaultLogger
}

// Options содержит настройки структурированного логирования сервиса.
type Options struct {
	Mode          string
	Directory     string
	Service       string
	RetentionDays int
}

// New создаёт JSON-логер без записи в файл. Нужен для unit-тестов и обратной совместимости.
func New(modes ...string) (*zap.Logger, bool, error) {
	mode := "prod"
	if len(modes) > 0 {
		mode = modes[0]
	}
	return NewWithOptions(Options{Mode: mode})
}

// NewWithOptions создаёт JSON-логер в stdout и, при указанной директории, в ежедневный JSONL-файл.
func NewWithOptions(options Options) (*zap.Logger, bool, error) {
	mode := strings.ToLower(strings.TrimSpace(options.Mode))
	if mode == "" {
		mode = "prod"
	}

	var level zapcore.Level
	var debug bool
	switch mode {
	case "debug":
		level = zap.DebugLevel
		debug = true
	case "prod", "production":
		level = zap.InfoLevel
	default:
		return nil, false, fmt.Errorf("unsupported LOG_MODE %q: use debug or prod", options.Mode)
	}

	encoderConfig := zap.NewProductionEncoderConfig()
	encoderConfig.EncodeTime = zapcore.ISO8601TimeEncoder
	encoderConfig.EncodeDuration = zapcore.StringDurationEncoder
	encoder := zapcore.NewJSONEncoder(encoderConfig)
	writeSyncers := []zapcore.WriteSyncer{zapcore.AddSync(os.Stdout)}
	if directory := strings.TrimSpace(options.Directory); directory != "" {
		sink, err := newDailyFileSink(directory, options.Service, options.RetentionDays)
		if err != nil {
			return nil, false, fmt.Errorf("create log file sink: %w", err)
		}
		writeSyncers = append(writeSyncers, sink)
	}

	cores := make([]zapcore.Core, 0, len(writeSyncers))
	for _, sink := range writeSyncers {
		cores = append(cores, zapcore.NewCore(encoder, sink, level))
	}
	logger := zap.New(zapcore.NewTee(cores...), zap.AddCaller(), zap.AddStacktrace(zap.ErrorLevel))
	if service := strings.TrimSpace(options.Service); service != "" {
		logger = logger.With(zap.String("service", service))
	}
	return logger, debug, nil
}

// DebugEnabled сообщает, включены ли подробные записи текущего логера.
func DebugEnabled() bool {
	return defaultLogger.Core().Enabled(zap.DebugLevel)
}

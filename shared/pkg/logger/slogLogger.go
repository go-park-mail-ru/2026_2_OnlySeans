package logger

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"slices"
	"strings"
)

type SlogLogger struct {
	appLogger *slog.Logger
}

func NewLogger(w io.Writer, level LogLevelType, format string) (*SlogLogger, error) {
	var lvl slog.Level

	switch LogLevelType(strings.ToLower(strings.TrimSpace(string(level)))) {
	case LogLevelDebug:
		lvl = slog.LevelDebug
	case LogLevelInfo:
		lvl = slog.LevelInfo
	case LogLevelWarn:
		lvl = slog.LevelWarn
	case LogLevelError:
		lvl = slog.LevelError
	default:
		return nil, fmt.Errorf("invalid log level %q: want debug, info, warn or error", level)
	}

	opts := &slog.HandlerOptions{
		Level: lvl,
	}

	var handler slog.Handler

	switch strings.ToLower(strings.TrimSpace(format)) {
	case FormatText:
		handler = slog.NewTextHandler(w, opts)
	case FormatJSON:
		handler = slog.NewJSONHandler(w, opts)
	default:
		return nil, fmt.Errorf("invalid log format %q: want text or json", format)
	}

	appLogger := slog.New(handler)

	return &SlogLogger{
		appLogger: appLogger,
	}, nil
}

func (l *SlogLogger) Info(msg string, fields map[string]any) {
	l.log(slog.LevelInfo, msg, fields)
}

func (l *SlogLogger) Debug(msg string, fields map[string]any) {
	l.log(slog.LevelDebug, msg, fields)
}

func (l *SlogLogger) Warn(msg string, fields map[string]any) {
	l.log(slog.LevelWarn, msg, fields)
}

func (l *SlogLogger) Error(msg string, fields map[string]any) {
	l.log(slog.LevelError, msg, fields)
}

func (l *SlogLogger) InfoContext(ctx context.Context, msg string, fields map[string]any) {
	l.logContext(ctx, slog.LevelInfo, msg, fields)
}

func (l *SlogLogger) DebugContext(ctx context.Context, msg string, fields map[string]any) {
	l.logContext(ctx, slog.LevelDebug, msg, fields)
}

func (l *SlogLogger) WarnContext(ctx context.Context, msg string, fields map[string]any) {
	l.logContext(ctx, slog.LevelWarn, msg, fields)
}

func (l *SlogLogger) ErrorContext(ctx context.Context, msg string, fields map[string]any) {
	l.logContext(ctx, slog.LevelError, msg, fields)
}

func toAttrs(fields map[string]any) []slog.Attr {
	slogFields := make([]slog.Attr, 0, len(fields))

	keys := slices.Sorted(maps.Keys(fields))
	for _, key := range keys {
		slogFields = append(slogFields, slog.Any(key, fields[key]))
	}

	return slogFields
}

func (l *SlogLogger) log(level slog.Level, msg string, fields map[string]any) {
	l.logContext(context.Background(), level, msg, fields)
}

func (l *SlogLogger) logContext(ctx context.Context, level slog.Level, msg string, fields map[string]any) {
	attrs := toAttrs(fields)
	if id := RequestID(ctx); id != "" {
		attrs = slices.DeleteFunc(attrs, func(attr slog.Attr) bool { return attr.Key == "request_id" })
		attrs = append(attrs, slog.String("request_id", id))
	}

	l.appLogger.LogAttrs(ctx, level, msg, attrs...)
}

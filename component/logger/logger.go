package logger

import (
	"fmt"
	"os"
	"time"

	"github.com/mrlovelybob/gps-common/component/config"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"gopkg.in/natefinch/lumberjack.v2"
)

func New(cfg config.LogConfig) (*zap.Logger, func(string), error) {
	level := zap.NewAtomicLevel()
	if err := level.UnmarshalText([]byte(cfg.Level)); err != nil {
		return nil, nil, fmt.Errorf("invalid log.level: %w", err)
	}

	encoderConfig := zap.NewProductionEncoderConfig()
	encoderConfig.TimeKey = "ts"
	encoderConfig.EncodeTime = zapcore.ISO8601TimeEncoder
	encoderConfig.MessageKey = "msg"

	var encoder zapcore.Encoder
	if cfg.Encoding == "console" {
		encoder = zapcore.NewConsoleEncoder(encoderConfig)
	} else {
		encoder = zapcore.NewJSONEncoder(encoderConfig)
	}

	outSyncer := buildSyncers(cfg.OutputPaths, cfg.MaxSize, cfg.MaxAge, cfg.MaxBackups, cfg.Compress)
	errSyncer := buildSyncers(cfg.ErrorOutputPaths, cfg.MaxSize, cfg.MaxAge, cfg.MaxBackups, cfg.Compress)

	core := zapcore.NewCore(encoder, outSyncer, level)
	core = zapcore.NewSamplerWithOptions(core, time.Second, 100, 100)

	opts := []zap.Option{
		zap.ErrorOutput(errSyncer),
	}
	if !cfg.DisableCaller {
		opts = append(opts, zap.AddCaller())
	}
	if !cfg.DisableStack {
		opts = append(opts, zap.AddStacktrace(zapcore.ErrorLevel))
	}

	log := zap.New(core, opts...)

	setLevel := func(newLevel string) {
		var l zapcore.Level
		if err := l.UnmarshalText([]byte(newLevel)); err == nil {
			level.SetLevel(l)
		}
	}

	return log, setLevel, nil
}

// NewMetrics 创建独立的指标日志 logger（不带采样，独立文件输出）
func NewMetrics(cfg config.MetricsLogConfig) (*zap.Logger, error) {
	level := zap.NewAtomicLevel()
	if err := level.UnmarshalText([]byte(cfg.Level)); err != nil {
		return nil, fmt.Errorf("invalid metrics log.level: %w", err)
	}

	encoderConfig := zap.NewProductionEncoderConfig()
	encoderConfig.TimeKey = "ts"
	encoderConfig.EncodeTime = zapcore.ISO8601TimeEncoder
	encoderConfig.MessageKey = "msg"

	var encoder zapcore.Encoder
	if cfg.Encoding == "console" {
		encoder = zapcore.NewConsoleEncoder(encoderConfig)
	} else {
		encoder = zapcore.NewJSONEncoder(encoderConfig)
	}

	syncer := buildSyncers(cfg.OutputPaths, cfg.MaxSize, cfg.MaxAge, cfg.MaxBackups, cfg.Compress)
	core := zapcore.NewCore(encoder, syncer, level)

	return zap.New(core, zap.AddCaller()), nil
}

func buildSyncers(paths []string, maxSize, maxAge, maxBackups int, compress bool) zapcore.WriteSyncer {
	var syncers []zapcore.WriteSyncer
	for _, p := range paths {
		switch p {
		case "stdout":
			syncers = append(syncers, zapcore.AddSync(os.Stdout))
		case "stderr":
			syncers = append(syncers, zapcore.AddSync(os.Stderr))
		default:
			syncers = append(syncers, zapcore.AddSync(&lumberjack.Logger{
				Filename:   p,
				MaxSize:    maxSize,
				MaxAge:     maxAge,
				MaxBackups: maxBackups,
				Compress:   compress,
			}))
		}
	}
	return zapcore.NewMultiWriteSyncer(syncers...)
}

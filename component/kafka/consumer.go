package kafka

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/mrlovelybob/gps-common/component/config"

	"github.com/confluentinc/confluent-kafka-go/v2/kafka"
	"go.uber.org/zap"
)

var ErrSkipMessage = errors.New("skip message")

type MessageHandler interface {
	Handle(ctx context.Context, msg *kafka.Message) error
}

type Consumer struct {
	log     *zap.Logger
	brokers string
	handler MessageHandler
}

func NewConsumer(log *zap.Logger, brokers []string) (*Consumer, error) {
	return &Consumer{
		log:     log,
		brokers: strings.Join(brokers, ","),
	}, nil
}

func (c *Consumer) StartTopics(ctx context.Context, topics map[string]config.TopicConfig, handler MessageHandler) (func() error, error) {
	if len(c.brokers) == 0 {
		return nil, errors.New("kafka brokers is empty")
	}

	c.handler = handler

	var (
		wg      sync.WaitGroup
		closers []func()
	)

	for topicName, tc := range topics {
		consumer, err := c.newConsumer(tc)
		if err != nil {
			return nil, fmt.Errorf("new consumer (%s): %w", topicName, err)
		}
		closers = append(closers, func() { consumer.Close() })

		wg.Add(1)
		go func(topicName string, tc config.TopicConfig, consumer *kafka.Consumer) {
			defer wg.Done()
			c.consumeLoop(ctx, topicName, tc, consumer)
		}(topicName, tc, consumer)
	}

	closeFn := func() error {
		for _, cl := range closers {
			cl()
		}
		wg.Wait()
		return nil
	}

	return closeFn, nil
}

type workItem struct {
	msg *kafka.Message
}

func (c *Consumer) consumeLoop(ctx context.Context, topicName string, tc config.TopicConfig, consumer *kafka.Consumer) {
	log := c.log.With(zap.String("kafkaTopicAlias", topicName))

	concurrency := tc.Concurrency
	if concurrency <= 0 {
		concurrency = runtime.NumCPU() * 4
	}

	// Fixed worker pool, avoids per-record goroutine create/destroy
	workCh := make(chan workItem, concurrency*2)
	var workerWg sync.WaitGroup
	for i := 0; i < concurrency; i++ {
		workerWg.Add(1)
		go func() {
			defer workerWg.Done()
			for wi := range workCh {
				err := func() (err error) {
					defer func() {
						if r := recover(); r != nil {
							log.Error("handle record panic",
								zap.Any("panic", r),
								zap.ByteString("stack", debug.Stack()),
								zap.String("topic", *wi.msg.TopicPartition.Topic),
								zap.Int32("partition", wi.msg.TopicPartition.Partition),
								zap.Int64("offset", int64(wi.msg.TopicPartition.Offset)),
							)
							err = fmt.Errorf("panic: %v", r)
						}
					}()
					return c.handler.Handle(ctx, wi.msg)
				}()

				if err != nil {
					if errors.Is(err, ErrSkipMessage) {
						log.Debug("message skipped",
							zap.String("topic", *wi.msg.TopicPartition.Topic),
							zap.Int32("partition", wi.msg.TopicPartition.Partition),
							zap.Int64("offset", int64(wi.msg.TopicPartition.Offset)),
							zap.ByteString("key", wi.msg.Key),
						)
					} else {
						log.Error("handle record failed",
							zap.Error(err),
							zap.String("topic", *wi.msg.TopicPartition.Topic),
							zap.Int32("partition", wi.msg.TopicPartition.Partition),
							zap.Int64("offset", int64(wi.msg.TopicPartition.Offset)),
							zap.ByteString("key", wi.msg.Key),
							zap.ByteString("value", wi.msg.Value),
						)
					}
				}
			}
		}()
	}

	exitCleanup := func() {
		close(workCh)
		workerWg.Wait()
	}

	for {
		select {
		case <-ctx.Done():
			log.Info("context canceled, exit consume loop")
			exitCleanup()
			return
		default:
		}

		msg, err := consumer.ReadMessage(100 * time.Millisecond)
		if err != nil {
			var kafkaErr kafka.Error
			if errors.As(err, &kafkaErr) {
				if kafkaErr.Code() == kafka.ErrTimedOut {
					continue
				}
				if kafkaErr.IsFatal() {
					log.Error("kafka fatal error, exit consume loop", zap.Error(err))
					exitCleanup()
					return
				}
			}
			log.Error("read message error", zap.Error(err))
			continue
		}

		// 直接提交offset，不等待处理完成
		if _, err := consumer.CommitMessage(msg); err != nil {
			log.Error("commit message failed", zap.Error(err))
		}

		select {
		case workCh <- workItem{msg: msg}:
		case <-ctx.Done():
			exitCleanup()
			return
		}
	}
}

func (c *Consumer) newConsumer(tc config.TopicConfig) (*kafka.Consumer, error) {
	if tc.Topic == "" {
		return nil, errors.New("topic is empty")
	}
	if tc.GroupID == "" {
		return nil, errors.New("groupId is empty")
	}

	cm := kafka.ConfigMap{
		"bootstrap.servers":             c.brokers,
		"group.id":                      tc.GroupID,
		"auto.offset.reset":             "latest",
		"enable.auto.commit":            false,
		"enable.auto.offset.store":      false,
		"partition.assignment.strategy": "cooperative-sticky",
		"go.logs.channel.enable":        true,
	}
	if tc.MinBytes > 0 {
		cm["fetch.min.bytes"] = tc.MinBytes
	}
	if tc.MaxBytes > 0 {
		cm["fetch.max.bytes"] = tc.MaxBytes
	}
	if tc.MaxWaitMs > 0 {
		cm["fetch.wait.max.ms"] = tc.MaxWaitMs
	}

	consumer, err := kafka.NewConsumer(&cm)
	if err != nil {
		return nil, err
	}

	if err := consumer.SubscribeTopics([]string{tc.Topic}, c.rebalanceCb); err != nil {
		consumer.Close()
		return nil, err
	}

	return consumer, nil
}

func (c *Consumer) rebalanceCb(consumer *kafka.Consumer, event kafka.Event) error {
	switch e := event.(type) {
	case kafka.RevokedPartitions:
		c.log.Info("partitions revoked", zap.Any("partitions", e.Partitions))
	case kafka.AssignedPartitions:
		c.log.Info("partitions assigned", zap.Any("partitions", e.Partitions))
	}
	return nil
}

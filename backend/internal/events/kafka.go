package events

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/segmentio/kafka-go"
)

func wait(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

// The single KRaft node is also the controller for this local deployment.
func (s Store) EnsureTopics(ctx context.Context, addr string) error {
	ctx, cancel := context.WithTimeout(ctx, s.Config.Timeout)
	defer cancel()
	conn, err := kafka.DialContext(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	if err = conn.SetDeadline(deadline); err != nil {
		return err
	}
	err = conn.CreateTopics(
		kafka.TopicConfig{Topic: s.Config.OrdersTopic, NumPartitions: 1, ReplicationFactor: 1},
		kafka.TopicConfig{Topic: s.Config.PaymentsTopic, NumPartitions: 1, ReplicationFactor: 1})
	if err != nil {
		return err
	}
	// CreateTopics can succeed before the new partitions have elected a leader.
	for _, name := range []string{s.Config.OrdersTopic, s.Config.PaymentsTopic} {
		for {
			leader, err := kafka.DialLeader(ctx, "tcp", addr, name, 0)
			if err == nil {
				leader.Close()
				break
			}
			if !wait(ctx, s.Config.Poll) {
				return err
			}
		}
	}
	return nil
}

func (s Store) Writer(addr string) *kafka.Writer {
	return &kafka.Writer{Addr: kafka.TCP(addr), Balancer: &kafka.Hash{}, BatchSize: 1, MaxAttempts: 1,
		RequiredAcks: kafka.RequireAll, ReadTimeout: s.Config.Timeout, WriteTimeout: s.Config.Timeout,
		Transport: &kafka.Transport{DialTimeout: s.Config.Timeout}}
}

func (s Store) Reader(addr string) *kafka.Reader {
	return kafka.NewReader(kafka.ReaderConfig{Brokers: []string{addr}, GroupID: s.Config.Group,
		GroupTopics: []string{s.Config.OrdersTopic, s.Config.PaymentsTopic}, StartOffset: kafka.FirstOffset,
		MinBytes: 1, MaxBytes: 10 << 20, MaxWait: s.Config.Poll, CommitInterval: 0})
}

// One in-flight record. Retry the current effect or offset before fetching
// anything else, so committing a later offset cannot skip a failed message.
func (s Store) consume(ctx context.Context, reader *kafka.Reader) {
	for ctx.Err() == nil {
		m, err := reader.FetchMessage(ctx)
		if err != nil {
			if ctx.Err() == nil {
				slog.Warn("fetch notification", "error", err)
				wait(ctx, s.Config.Poll)
			}
			continue
		}
		for ctx.Err() == nil {
			handle, cancel := context.WithTimeout(ctx, s.Config.Timeout+time.Duration(s.Config.InvalidRetries)*s.Config.Poll)
			err = s.Handle(handle, m)
			cancel()
			if err == nil {
				break
			}
			slog.Warn("persist notification", "error", err)
			wait(ctx, s.Config.Poll)
		}
		for ctx.Err() == nil {
			commit, cancel := context.WithTimeout(ctx, s.Config.Timeout)
			err = reader.CommitMessages(commit, m)
			cancel()
			if err == nil {
				break
			}
			slog.Warn("commit notification offset", "error", err)
			wait(ctx, s.Config.Poll)
		}
	}
}

func (s Store) Run(ctx context.Context, addr string) {
	for ctx.Err() == nil {
		if err := s.EnsureTopics(ctx, addr); err == nil {
			break
		} else {
			slog.Warn("prepare Kafka topics", "error", err)
		}
		wait(ctx, s.Config.MaxBackoff)
	}
	if ctx.Err() != nil {
		return
	}
	writer := s.Writer(addr)
	defer writer.Close()
	reader := s.Reader(addr)
	var wg sync.WaitGroup
	wg.Go(func() { defer reader.Close(); s.consume(ctx, reader) })
	for ctx.Err() == nil {
		if err := s.Publish(ctx, writer); err != nil && ctx.Err() == nil {
			slog.Error("publish outbox", "error", err)
		}
		wait(ctx, s.Config.Poll)
	}
	wg.Wait()
}

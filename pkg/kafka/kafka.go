// Package kafka wraps the segmentio/kafka-go client with the small amount
// of configuration this project needs, so service adapters stay focused on
// their own events rather than broker plumbing.
//
// The model in one paragraph: a Kafka cluster stores append-only logs called
// topics. A topic is split into partitions for parallelism; each partition
// is an ordered, numbered sequence of messages. Producers append messages;
// consumers read them while tracking their position (offset) per partition.
// Consumer groups let several processes share the work — partitions are
// assigned to members of the group, so each message is processed exactly
// once per group.
package kafka

import (
	"context"
	"fmt"
	"time"

	"github.com/segmentio/kafka-go"
)

// NewWriter returns a producer for one topic. It dials the first broker it
// can reach, spreads messages across partitions round-robin, and waits for
// the broker to acknowledge every write (acks=all behaviour) so a produced
// event is not silently lost.
func NewWriter(brokers []string, topic string) *kafka.Writer {
	return &kafka.Writer{
		Addr:     kafka.TCP(brokers...),
		Topic:    topic,
		Balancer: &kafka.RoundRobin{},
		// Fail fast if no broker answers; callers own the retry policy.
		WriteTimeout: 10 * time.Second,
		// Ask the broker to flush to disk before acknowledging.
		RequiredAcks: kafka.RequireAll,
	}
}

// Publish writes one message. key decides which partition the message goes
// to (same key = same partition = ordered processing); nil lets the writer
// spread freely. value is the JSON-encoded event payload.
func Publish(ctx context.Context, w *kafka.Writer, key []byte, value []byte) error {
	if err := w.WriteMessages(ctx, kafka.Message{
		Key:   key,
		Value: value,
		Time:  time.Now(),
	}); err != nil {
		return fmt.Errorf("kafka publish: %w", err)
	}
	return nil
}

// NewReader returns a consumer reading topic as part of the consumer group
// groupID. Group members share partitions, so scaling the notification
// service to several replicas splits the work instead of duplicating it.
// StartOffset controls what happens the first time a group reads the topic:
// Oldest replays the whole log, Newest skips history.
func NewReader(brokers []string, topic, groupID string) *kafka.Reader {
	return kafka.NewReader(kafka.ReaderConfig{
		Brokers: brokers,
		Topic:   topic,
		GroupID: groupID,
		// How long a fetch may wait for MinBytes worth of data.
		MaxWait:  5 * time.Second,
		MinBytes: 1,
		MaxBytes: 10e6,
	})
}

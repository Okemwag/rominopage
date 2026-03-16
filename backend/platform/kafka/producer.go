package kafka

import (
	"context"

	"github.com/segmentio/kafka-go"
)

// NewWriter creates a Kafka writer for a given topic.
func NewWriter(brokers []string, topic string) *kafka.Writer {
	return &kafka.Writer{
		Addr:     kafka.TCP(brokers...),
		Topic:    topic,
		Balancer: &kafka.LeastBytes{},
	}
}

// NewReader creates a Kafka reader for a given topic and group.
func NewReader(brokers []string, topic, groupID string) *kafka.Reader {
	return kafka.NewReader(kafka.ReaderConfig{
		Brokers: brokers,
		Topic:   topic,
		GroupID: groupID,
	})
}

// CloseSafe closes a kafka closer, ignoring nil receivers.
type closer interface {
	Close() error
}

func CloseSafe(_ context.Context, c closer) error {
	if c == nil {
		return nil
	}
	return c.Close()
}


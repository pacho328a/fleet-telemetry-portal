// Package kafkabus connects the services through the Kafka protocol.
package kafkabus

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/pacho328a/fleet-telemetry-portal/backend/internal/app"
	"github.com/pacho328a/fleet-telemetry-portal/backend/internal/domain"
)

// Topics.
const (
	TopicPositions  = "telemetry.positions"
	TopicDeadLetter = "telemetry.dlq"
	TopicUpdates    = "fleet.updates"
)

// EnsureTopics creates the topics, waiting for the broker to be up.
func EnsureTopics(ctx context.Context, brokers []string) error {
	client, err := kgo.NewClient(kgo.SeedBrokers(brokers...))
	if err != nil {
		return err
	}
	defer client.Close()
	admin := kadm.NewClient(client)
	for topic, partitions := range map[string]int32{TopicPositions: 12, TopicDeadLetter: 1, TopicUpdates: 1} {
		for {
			res, err := admin.CreateTopic(ctx, partitions, 1, nil, topic)
			if err == nil || errors.Is(res.Err, kerr.TopicAlreadyExists) {
				break
			}
			select {
			case <-ctx.Done():
				return errors.Join(ctx.Err(), err)
			case <-time.After(2 * time.Second):
			}
		}
	}
	return nil
}

// Producer publishes positions and updates.
type Producer struct{ client *kgo.Client }

// NewProducer is idempotent and waits for all replicas (franz-go defaults).
func NewProducer(brokers []string) (*Producer, error) {
	client, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.RecordDeliveryTimeout(3*time.Second),
		kgo.ProducerLinger(5*time.Millisecond),
	)
	if err != nil {
		return nil, err
	}
	return &Producer{client}, nil
}

// Close flushes and disconnects.
func (p *Producer) Close() { p.client.Close() }

// send returns by the deadline even if the client is still retrying: ProduceSync
// does not, once records are in flight. A record delivered later is only a
// duplicate of the retry, which consumers ignore.
func (p *Producer) send(ctx context.Context, records []*kgo.Record) error {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	done := make(chan error, len(records))
	for _, r := range records {
		p.client.Produce(ctx, r, func(_ *kgo.Record, err error) { done <- err })
	}
	for range records {
		select {
		case err := <-done:
			if err != nil {
				return err
			}
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

// PublishPositions keys by vehicle, so each vehicle stays ordered in one partition.
func (p *Producer) PublishPositions(ctx context.Context, positions []domain.Position) error {
	records := make([]*kgo.Record, len(positions))
	for i, pos := range positions {
		value, err := json.Marshal(pos)
		if err != nil {
			return err
		}
		records[i] = &kgo.Record{Topic: TopicPositions, Key: []byte(pos.VehicleID), Value: value}
	}
	return p.send(ctx, records)
}

// Notify broadcasts dashboard updates.
func (p *Producer) Notify(ctx context.Context, updates ...app.Update) error {
	records := make([]*kgo.Record, len(updates))
	for i, u := range updates {
		value, err := json.Marshal(u)
		if err != nil {
			return err
		}
		records[i] = &kgo.Record{Topic: TopicUpdates, Value: value}
	}
	return p.send(ctx, records)
}

// ConsumePositions processes batches until ctx ends. Offsets are committed only
// after handle succeeds; unreadable or invalid messages go to the dead letter topic.
func ConsumePositions(ctx context.Context, brokers []string, group string, producer *Producer,
	handle func(context.Context, []domain.Position) error) error {
	client, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.ConsumerGroup(group),
		kgo.ConsumeTopics(TopicPositions),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
		kgo.DisableAutoCommit(),
		kgo.BlockRebalanceOnPoll(),
	)
	if err != nil {
		return err
	}
	defer client.CloseAllowingRebalance()

	for {
		fetches := client.PollRecords(ctx, 500)
		if ctx.Err() != nil {
			return nil
		}
		fetches.EachError(func(topic string, partition int32, err error) {
			slog.Error("fetch", "topic", topic, "partition", partition, "err", err)
		})
		records := fetches.Records()
		var batch []domain.Position
		var dead []*kgo.Record
		for _, r := range records {
			var p domain.Position
			err := json.Unmarshal(r.Value, &p)
			if err == nil {
				// Re-validate: the topic may have producers other than our ingest API.
				err = p.Validate(time.Now())
			}
			if err != nil {
				dead = append(dead, &kgo.Record{Topic: TopicDeadLetter, Key: r.Key, Value: r.Value,
					Headers: []kgo.RecordHeader{{Key: "error", Value: []byte(err.Error())}}})
				continue
			}
			batch = append(batch, p)
		}

		// Transient failures are retried in place: skipping would lose data.
		ok := retry(ctx, func() error {
			if len(dead) > 0 {
				if err := producer.send(ctx, dead); err != nil {
					return err
				}
			}
			if len(batch) > 0 {
				return handle(ctx, batch)
			}
			return nil
		})
		if !ok {
			return nil
		}
		if err := client.CommitRecords(ctx, records...); err != nil && ctx.Err() == nil {
			slog.Error("commit", "err", err) // Redelivery is harmless: handling is idempotent.
		}
		client.AllowRebalance()
	}
}

func retry(ctx context.Context, fn func() error) bool {
	for delay := 500 * time.Millisecond; ; delay = min(delay*2, 15*time.Second) {
		err := fn()
		if err == nil {
			return true
		}
		slog.Error("processing batch, will retry", "err", err, "in", delay)
		select {
		case <-ctx.Done():
			return false
		case <-time.After(delay):
		}
	}
}

// ConsumeUpdates delivers live updates to one API instance. No consumer group:
// every instance must receive every update.
func ConsumeUpdates(ctx context.Context, brokers []string, deliver func([]byte)) error {
	client, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.ConsumeTopics(TopicUpdates),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtEnd()),
	)
	if err != nil {
		return err
	}
	defer client.Close()
	for {
		fetches := client.PollFetches(ctx)
		if ctx.Err() != nil {
			return nil
		}
		fetches.EachRecord(func(r *kgo.Record) { deliver(r.Value) })
	}
}

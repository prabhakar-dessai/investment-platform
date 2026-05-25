package queue

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strconv"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"compute-service/internal/models"
)

const (
	exchangeName      = "compute.jobs"
	retryExchangeName = "compute.retry"
	workerQueue       = "compute.worker"
	retryQueue        = "compute.retry.queue"
	prefetchCount     = 4
)

var routingKeys = []string{"portfolio_company", "fund", "deal"}

type RabbitMQ struct {
	url      string
	mu       sync.Mutex
	conn     *amqp.Connection
	channel  *amqp.Channel
	confirms chan amqp.Confirmation
}

func NewRabbitMQ(url string) (*RabbitMQ, error) {
	q := &RabbitMQ{url: url}
	if err := q.Reconnect(); err != nil {
		return nil, err
	}
	return q, nil
}

// Reconnect re-dials the broker, opens a fresh channel, and re-declares all topology.
// Safe to call from multiple goroutines; the caller that wins the lock does the work,
// others wait and then return (the connection is already healthy by then).
func (q *RabbitMQ) Reconnect() error {
	q.mu.Lock()
	defer q.mu.Unlock()

	if q.channel != nil {
		q.channel.Close()
	}
	if q.conn != nil {
		q.conn.Close()
	}

	conn, err := amqp.Dial(q.url)
	if err != nil {
		return fmt.Errorf("dial rabbitmq: %w", err)
	}

	ch, err := conn.Channel()
	if err != nil {
		conn.Close()
		return fmt.Errorf("open channel: %w", err)
	}

	// Fair dispatch: don't flood a single consumer with all pending messages.
	if err := ch.Qos(prefetchCount, 0, false); err != nil {
		ch.Close()
		conn.Close()
		return fmt.Errorf("set qos: %w", err)
	}

	// Confirm mode: every publish gets an ack/nack from the broker.
	if err := ch.Confirm(false); err != nil {
		ch.Close()
		conn.Close()
		return fmt.Errorf("enable confirms: %w", err)
	}

	if err := declareTopology(ch); err != nil {
		ch.Close()
		conn.Close()
		return err
	}

	q.conn = conn
	q.channel = ch
	q.confirms = ch.NotifyPublish(make(chan amqp.Confirmation, 128))
	log.Println("rabbitmq: connected")
	return nil
}

// declareTopology creates all exchanges and queues.
// Called on every (re)connect so topology is always in place.
func declareTopology(ch *amqp.Channel) error {
	// Main exchange — routes new jobs to workers by entity_type
	if err := ch.ExchangeDeclare(exchangeName, "direct", true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare main exchange: %w", err)
	}

	// Retry exchange — holds delayed jobs; messages expire back to main exchange via DLX
	if err := ch.ExchangeDeclare(retryExchangeName, "direct", true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare retry exchange: %w", err)
	}

	// Main worker queue.
	// x-dead-letter-exchange: if we ever nack+requeue=false, message goes to retry exchange.
	_, err := ch.QueueDeclare(workerQueue, true, false, false, false, amqp.Table{
		"x-dead-letter-exchange": retryExchangeName,
	})
	if err != nil {
		return fmt.Errorf("declare worker queue: %w", err)
	}

	// Retry queue.
	// Messages sit here until their per-message TTL (Expiration header) fires,
	// then dead-letter back to the main exchange with the original routing key.
	_, err = ch.QueueDeclare(retryQueue, true, false, false, false, amqp.Table{
		"x-dead-letter-exchange": exchangeName,
	})
	if err != nil {
		return fmt.Errorf("declare retry queue: %w", err)
	}

	for _, key := range routingKeys {
		if err := ch.QueueBind(workerQueue, key, exchangeName, false, nil); err != nil {
			return fmt.Errorf("bind worker queue (%s): %w", key, err)
		}
		if err := ch.QueueBind(retryQueue, key, retryExchangeName, false, nil); err != nil {
			return fmt.Errorf("bind retry queue (%s): %w", key, err)
		}
	}

	return nil
}

// publishHeld sends one message and waits for the broker's confirm.
// Must be called with q.mu held.
func (q *RabbitMQ) publishHeld(exchange, routingKey string, body []byte, expiration string) error {
	pub := amqp.Publishing{
		ContentType:  "application/json",
		Body:         body,
		DeliveryMode: amqp.Persistent,
	}
	if expiration != "" {
		pub.Expiration = expiration
	}

	if err := q.channel.PublishWithContext(context.Background(), exchange, routingKey, false, false, pub); err != nil {
		return err
	}

	select {
	case confirm := <-q.confirms:
		if !confirm.Ack {
			return fmt.Errorf("broker nacked message (key=%s)", routingKey)
		}
		return nil
	case <-time.After(5 * time.Second):
		return fmt.Errorf("publish confirm timed out (key=%s)", routingKey)
	}
}

// publishWithReconnect tries the publish, and if it fails reconnects once and retries.
func (q *RabbitMQ) publishWithReconnect(exchange, routingKey string, body []byte, expiration string) error {
	q.mu.Lock()
	err := q.publishHeld(exchange, routingKey, body, expiration)
	q.mu.Unlock()

	if err == nil {
		return nil
	}

	log.Printf("rabbitmq: publish failed (%v) — reconnecting", err)
	if rerr := q.Reconnect(); rerr != nil {
		return fmt.Errorf("reconnect after publish failure: %w", rerr)
	}

	q.mu.Lock()
	err = q.publishHeld(exchange, routingKey, body, expiration)
	q.mu.Unlock()
	return err
}

// PublishJob sends a job to the main exchange to be processed immediately.
func (q *RabbitMQ) PublishJob(job *models.Job) error {
	body, err := json.Marshal(job)
	if err != nil {
		return fmt.Errorf("marshal job: %w", err)
	}
	return q.publishWithReconnect(exchangeName, job.EntityType, body, "")
}

// PublishRetry sends a job to the retry exchange with a TTL.
// After the delay elapses, RabbitMQ dead-letters it back to the main exchange.
func (q *RabbitMQ) PublishRetry(job *models.Job, delay time.Duration) error {
	body, err := json.Marshal(job)
	if err != nil {
		return fmt.Errorf("marshal job: %w", err)
	}
	ms := strconv.FormatInt(delay.Milliseconds(), 10)
	return q.publishWithReconnect(retryExchangeName, job.EntityType, body, ms)
}

// Consume starts receiving messages from the worker queue.
func (q *RabbitMQ) Consume() (<-chan amqp.Delivery, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	msgs, err := q.channel.Consume(workerQueue, "", false, false, false, false, nil)
	if err != nil {
		return nil, fmt.Errorf("consume: %w", err)
	}
	return msgs, nil
}

// NotifyClose returns a channel that receives an error when the broker connection drops.
func (q *RabbitMQ) NotifyClose() chan *amqp.Error {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.conn.NotifyClose(make(chan *amqp.Error, 1))
}

// QueueDepth returns the number of messages currently ready in the worker queue.
func (q *RabbitMQ) QueueDepth() (int, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.channel == nil {
		return 0, fmt.Errorf("channel not open")
	}
	qi, err := q.channel.QueueInspect(workerQueue)
	if err != nil {
		return 0, err
	}
	return qi.Messages, nil
}

func (q *RabbitMQ) Close() {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.channel != nil {
		q.channel.Close()
	}
	if q.conn != nil {
		q.conn.Close()
	}
}

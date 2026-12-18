package stream

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/liujitcn/kratos-kit/queue/data"
)

type insightEventTestQueue struct {
	appended []struct {
		stream  string
		message data.Message
	}
	appendErr error
}

type insightEventDelayedQueue struct {
	insightEventTestQueue
	scheduled []struct {
		stream    string
		message   data.Message
		executeAt time.Time
	}
}

func (q *insightEventTestQueue) Append(stream string, message data.Message) error {
	if q.appendErr != nil {
		return q.appendErr
	}
	q.appended = append(q.appended, struct {
		stream  string
		message data.Message
	}{stream: stream, message: message})
	return nil
}

func (*insightEventTestQueue) Register(string, data.ConsumerFunc) {}

func (*insightEventTestQueue) Run() {}

func (*insightEventTestQueue) Shutdown() {}

func (q *insightEventDelayedQueue) Schedule(stream string, message data.Message, executeAt time.Time) error {
	q.scheduled = append(q.scheduled, struct {
		stream    string
		message   data.Message
		executeAt time.Time
	}{stream: stream, message: message, executeAt: executeAt})
	return nil
}

func (*insightEventDelayedQueue) Cancel(string, string) error { return nil }

// TestInsightEventBusPublish 验证资源事件会写入跨实例队列且不依赖当前实例的 SSE 连接。
func TestInsightEventBusPublish(t *testing.T) {
	queue := new(insightEventTestQueue)
	bus := NewInsightEventBus(nil, queue)
	err := bus.Publish(context.Background(), 42, "event-1", ResourceChangedEvent, map[string]any{"kind": "Pod"})
	if err != nil {
		t.Fatalf("Publish() error = %v", err)
	}
	if len(queue.appended) != 1 || queue.appended[0].stream != InsightEventStream {
		t.Fatalf("Publish() appended = %+v", queue.appended)
	}
	values := queue.appended[0].message.Values
	if values["tenant_id"] != "42" || values["event_id"] != "event-1" || values["event_type"] != ResourceChangedEvent || values["attempt"] != "0" {
		t.Fatalf("Publish() values = %+v", values)
	}
	var payload map[string]any
	if err = json.Unmarshal([]byte(values["payload"].(string)), &payload); err != nil {
		t.Fatalf("payload json error = %v", err)
	}
	if payload["kind"] != "Pod" {
		t.Fatalf("payload = %+v", payload)
	}
	if payload["event_id"] != "event-1" || payload["type"] != ResourceChangedEvent {
		t.Fatalf("event metadata = %+v", payload)
	}
}

// TestInsightEventBusPublishRejectsInvalidIdentity 验证无效事件不会进入队列。
func TestInsightEventBusPublishRejectsInvalidIdentity(t *testing.T) {
	queue := new(insightEventTestQueue)
	bus := NewInsightEventBus(nil, queue)
	for name, args := range map[string]struct {
		tenantID  int64
		eventID   string
		eventType string
	}{
		"tenant":     {eventID: "event-1", eventType: ResourceChangedEvent},
		"event id":   {tenantID: 42, eventType: ResourceChangedEvent},
		"event type": {tenantID: 42, eventID: "event-1"},
	} {
		t.Run(name, func(t *testing.T) {
			if err := bus.Publish(context.Background(), args.tenantID, args.eventID, args.eventType, nil); err == nil {
				t.Fatal("invalid event identity should fail")
			}
		})
	}
	if len(queue.appended) != 0 {
		t.Fatalf("invalid events appended = %+v", queue.appended)
	}
}

// TestInsightEventBusRetryAndDLQ 验证事件重试次数递增并在达到上限后进入死信流。
func TestInsightEventBusRetryAndDLQ(t *testing.T) {
	message := data.Message{Values: map[string]any{
		"tenant_id":  "42",
		"event_id":   "event-1",
		"event_type": ResourceChangedEvent,
		"payload":    `{}`,
		"attempt":    "2",
	}}
	queue := new(insightEventTestQueue)
	bus := NewInsightEventBus(nil, queue)
	err := bus.retryOrDeadLetter(message, insightEvent{}, errors.New("publish failed"))
	if err != nil {
		t.Fatalf("retryOrDeadLetter() retry error = %v", err)
	}
	if len(queue.appended) != 1 || queue.appended[0].stream != InsightEventStream {
		t.Fatalf("retry stream = %+v", queue.appended)
	}
	if queue.appended[0].message.Values["attempt"] != "3" {
		t.Fatalf("retry attempt = %v", queue.appended[0].message.Values["attempt"])
	}

	queue.appended = nil
	message.Values["attempt"] = strconv.Itoa(maxInsightEventRetries)
	err = bus.retryOrDeadLetter(message, insightEvent{}, errors.New("publish failed"))
	if err != nil {
		t.Fatalf("retryOrDeadLetter() dlq error = %v", err)
	}
	if len(queue.appended) != 1 || queue.appended[0].stream != InsightEventDLQStream {
		t.Fatalf("dlq stream = %+v", queue.appended)
	}
}

// TestInsightEventBusRetryUsesBackoff 验证支持延迟队列时不会立即热循环重试。
func TestInsightEventBusRetryUsesBackoff(t *testing.T) {
	queue := new(insightEventDelayedQueue)
	bus := NewInsightEventBus(nil, queue)
	message := data.Message{ID: "redis-1", Values: map[string]any{
		"tenant_id":  "42",
		"event_id":   "event-1",
		"event_type": ResourceChangedEvent,
		"payload":    `{}`,
		"attempt":    "0",
	}}
	started := time.Now()
	if err := bus.retryOrDeadLetter(message, insightEvent{}, errors.New("publish failed")); err != nil {
		t.Fatalf("retryOrDeadLetter() error = %v", err)
	}
	if len(queue.scheduled) != 1 {
		t.Fatalf("scheduled messages = %+v", queue.scheduled)
	}
	item := queue.scheduled[0]
	if item.stream != InsightEventStream || item.message.ID != "insight:redis-1:retry:1" {
		t.Fatalf("scheduled message = %+v", item)
	}
	if item.executeAt.Before(started.Add(insightEventRetryDelay)) {
		t.Fatalf("retry scheduled too early: %s", item.executeAt.Sub(started))
	}
	if got := insightEventRetryBackoff(2); got != 4*insightEventRetryDelay {
		t.Fatalf("backoff(2) = %s", got)
	}
}

// TestInsightEventBusConsumerUnavailable 验证 SSE 消费端未就绪时仍按事件重试，而不是静默丢失。
func TestInsightEventBusConsumerUnavailable(t *testing.T) {
	queue := new(insightEventTestQueue)
	bus := NewInsightEventBus(nil, queue)
	err := bus.consume(data.Message{Values: map[string]any{
		"tenant_id":  "42",
		"event_id":   "event-1",
		"event_type": ResourceChangedEvent,
		"payload":    `{}`,
		"attempt":    "0",
	}})
	if err != nil {
		t.Fatalf("consume() error = %v", err)
	}
	if len(queue.appended) != 1 || queue.appended[0].message.Values["attempt"] != "1" {
		t.Fatalf("consume() retry = %+v", queue.appended)
	}
}

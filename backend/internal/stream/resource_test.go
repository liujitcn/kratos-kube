package stream

import (
	"testing"

	kitqueue "github.com/liujitcn/kratos-kit/queue"
	"github.com/liujitcn/kratos-kit/queue/data"
)

// TestResourceStreamIdentity 验证旧版通道参数不能改变已认证的用户或租户范围。
func TestResourceStreamIdentity(t *testing.T) {
	stream := NewResource()
	channel, err := stream.Resolve("tenant:2", 7)
	if err != nil || channel != ResourceStreamID+":user:7" {
		t.Fatal(channel, err)
	}
	channel, err = stream.ResolveTenant("tenant:2", 7, 3)
	if err != nil || channel != ResourceStreamID+":tenant:3" {
		t.Fatal(channel, err)
	}
	for _, ids := range [][2]int64{{0, 3}, {7, 0}} {
		if _, err = stream.ResolveTenant("", ids[0], ids[1]); err == nil {
			t.Fatal("无效身份不应订阅刷新通知")
		}
	}
}

// TestLegacyResourceNotice 验证存量队列事件降为不携带资源身份的刷新通知。
func TestLegacyResourceNotice(t *testing.T) {
	const id = "10:pod-a:23"
	message := data.Message{Values: map[string]any{"event_id": id, "tenant_id": "10", "event_type": ResourceChangedEvent, "payload": `{"resource_version":"23","uid":"pod-a","observed_at":"2026-03-04T05:06:07Z"}`}}
	event, err := decodeInsightEvent(message)
	if err != nil {
		t.Fatal(err)
	}
	payload := insightEventPayload(event.Payload, event.EventID, event.Type)
	if len(payload) != 3 || payload["event_id"] == id || payload["observed_at"] != "2026-03-04T05:06:07Z" || payload["type"] != ResourceChangedEvent {
		t.Fatalf("通知内容异常 %v", payload)
	}
	message.Values["event_id"] = event.EventID
	var again insightEvent
	again, err = decodeInsightEvent(message)
	if err != nil || again.EventID != event.EventID {
		t.Fatal("事件去重标识不稳定", err)
	}
}

type retryQueue struct {
	kitqueue.Queue
	stream  string
	message data.Message
}

// Append 记录重试和死信消息，不连接外部队列。
func (q *retryQueue) Append(stream string, message data.Message) error {
	q.stream, q.message = stream, message
	return nil
}

// TestEmptyInsightMessage 验证消息字段缺失时走有限重试并进入死信队列。
func TestEmptyInsightMessage(t *testing.T) {
	q := &retryQueue{}
	bus := NewInsightEventBus(nil, q)
	for i := range maxInsightEventRetries + 1 {
		err := bus.consume(q.message)
		if err != nil {
			t.Fatal(err)
		}
		if i < maxInsightEventRetries && q.stream != InsightEventStream {
			t.Fatalf("重试提前终止 %d", i)
		}
	}
	if q.stream != InsightEventDLQStream || q.message.Values["error"] == nil {
		t.Fatal("未进入死信队列")
	}
}

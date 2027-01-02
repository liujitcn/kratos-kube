package stream

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strconv"
	"time"

	corequeue "github.com/liujitcn/kratos-core/queue"
	"github.com/liujitcn/kratos-core/sse"
	kitqueue "github.com/liujitcn/kratos-kit/queue"
	"github.com/liujitcn/kratos-kit/queue/data"
	queueTransport "github.com/liujitcn/kratos-kit/transport/queue"
)

const (
	// InsightEventStream 是 集群洞察 资源业务事件的跨实例传播流。
	InsightEventStream = "cluster.insight.resource.event"
	// InsightEventDLQStream 是无法在限定次数内处理的 集群洞察 事件死信流。
	InsightEventDLQStream  = "cluster.insight.resource.event.dlq"
	maxInsightEventRetries = 3
	insightEventRetryDelay = time.Second
)

// InsightEventBus 将资源投影事件发布到 Redis Stream，并由消费者转发到权限隔离的 SSE 流。
type InsightEventBus struct {
	runtime *sse.SSE
	queue   kitqueue.Queue
}

type insightEvent struct {
	TenantID int64
	EventID  string
	Type     string
	Payload  map[string]any
	Attempt  int
}

// NewInsightEventBus 创建 集群洞察 资源事件总线。
func NewInsightEventBus(runtime *sse.SSE, queue kitqueue.Queue) *InsightEventBus {
	return &InsightEventBus{runtime: runtime, queue: queue}
}

// Consumer 返回 集群洞察 资源事件消费者定义。
func (b *InsightEventBus) Consumer() corequeue.Consumer {
	return corequeue.Consumer{Stream: queueTransport.Stream(InsightEventStream), Handler: b.consume}
}

// Publish 将资源业务事件写入 Stream；未配置队列时保留单实例 SSE 直发兜底。
func (b *InsightEventBus) Publish(ctx context.Context, tenantID int64, eventID, eventType string, payload map[string]any) error {
	if b == nil {
		return nil
	}
	if tenantID <= 0 {
		return errors.New("insight 事件租户标识无效")
	}
	if eventID == "" {
		return errors.New("insight 事件标识为空")
	}
	if eventType != ResourceChangedEvent && eventType != ResourceResyncedEvent {
		return errors.New("insight 事件类型无效")
	}
	eventID = fmt.Sprintf("%x", sha256.Sum256([]byte(eventID)))
	if b.queue == nil {
		if b.runtime == nil || !b.runtime.PublishEnabled() {
			return nil
		}
		b.runtime.PublishJSON(ctx, fmt.Sprintf("%s:tenant:%d", ResourceStreamID, tenantID), eventType, insightEventPayload(payload, eventID, eventType))
		return nil
	}
	rawPayload, err := json.Marshal(insightEventPayload(payload, eventID, eventType))
	if err != nil {
		return err
	}
	return b.queue.Append(InsightEventStream, data.Message{Values: map[string]any{
		"tenant_id":  strconv.FormatInt(tenantID, 10),
		"event_id":   eventID,
		"event_type": eventType,
		"payload":    string(rawPayload),
		"attempt":    "0",
	}})
}

// consume 将队列事件转换为 SSE，并在处理失败时执行有限重试和死信转移。
func (b *InsightEventBus) consume(message data.Message) error {
	event, err := decodeInsightEvent(message)
	if err != nil {
		return b.retryOrDeadLetter(message, insightEvent{}, err)
	}
	if b.runtime == nil || !b.runtime.PublishEnabled() {
		return b.retryOrDeadLetter(message, event, errors.New("insight SSE 发布器未初始化"))
	}
	channel := fmt.Sprintf("%s:tenant:%d", ResourceStreamID, event.TenantID)
	b.runtime.PublishJSON(context.Background(), channel, event.Type, insightEventPayload(event.Payload, event.EventID, event.Type))
	return nil
}

// retryOrDeadLetter 将不可解析或无法投递的事件重新排队，超过上限后写入 DLQ。
func (b *InsightEventBus) retryOrDeadLetter(message data.Message, event insightEvent, cause error) error {
	if b.queue == nil {
		return cause
	}
	attempt := event.Attempt
	if attempt == 0 {
		attempt = parseInsightEventAttempt(message.Values["attempt"])
	}
	values := make(map[string]any, len(message.Values)+2)
	maps.Copy(values, message.Values)
	if attempt < maxInsightEventRetries {
		values["attempt"] = strconv.Itoa(attempt + 1)
		retryMessage := data.Message{Values: values}
		var err error
		if delayedQueue, ok := b.queue.(kitqueue.DelayedQueue); ok {
			retryMessage.ID = insightEventRetryID(message, attempt+1)
			err = delayedQueue.Schedule(InsightEventStream, retryMessage, time.Now().Add(insightEventRetryBackoff(attempt)))
		} else {
			err = b.queue.Append(InsightEventStream, retryMessage)
		}
		if err != nil {
			return errors.Join(cause, err)
		}
		return nil
	}
	values["attempt"] = strconv.Itoa(attempt)
	values["error"] = cause.Error()
	return b.queue.Append(InsightEventDLQStream, data.Message{Values: values})
}

// insightEventPayload 仅保留刷新通知字段，旧队列消息中的资源详情也不得透传。
func insightEventPayload(payload map[string]any, eventID, eventType string) map[string]any {
	result := map[string]any{"event_id": eventID, "type": eventType}
	if observed, ok := payload["observed_at"].(string); ok {
		if timestamp, err := time.Parse(time.RFC3339Nano, observed); err == nil {
			result["observed_at"] = timestamp.UTC().Format(time.RFC3339Nano)
		}
	}
	return result
}

// insightEventRetryBackoff 返回第 n 次重试前的指数退避时间。
func insightEventRetryBackoff(attempt int) time.Duration {
	if attempt < 0 {
		attempt = 0
	}
	return insightEventRetryDelay * time.Duration(1<<min(attempt, maxInsightEventRetries-1))
}

// insightEventRetryID 为延迟队列生成稳定的重试计划标识。
func insightEventRetryID(message data.Message, attempt int) string {
	base := message.ID
	if base == "" {
		base = stringValue(message.Values["event_id"])
	}
	if base == "" {
		raw, err := json.Marshal(message.Values)
		if err == nil {
			base = fmt.Sprintf("invalid-%x", sha256.Sum256(raw))
		} else {
			base = "invalid-unknown"
		}
	}
	return fmt.Sprintf("insight:%s:retry:%d", base, attempt)
}

// decodeInsightEvent 解析 Redis 和内存队列共用的字符串字段。
func decodeInsightEvent(message data.Message) (insightEvent, error) {
	tenantID, err := strconv.ParseInt(stringValue(message.Values["tenant_id"]), 10, 64)
	if err != nil || tenantID <= 0 {
		return insightEvent{}, errors.New("insight 事件租户标识无效")
	}
	eventID := stringValue(message.Values["event_id"])
	if eventID == "" {
		return insightEvent{}, errors.New("insight 事件标识为空")
	}
	eventType := stringValue(message.Values["event_type"])
	if eventType != ResourceChangedEvent && eventType != ResourceResyncedEvent {
		return insightEvent{}, errors.New("insight 事件类型无效")
	}
	var payload map[string]any
	err = json.Unmarshal([]byte(stringValue(message.Values["payload"])), &payload)
	if err != nil {
		return insightEvent{}, fmt.Errorf("insight 事件内容无效: %w", err)
	}
	// 历史事件使用包含集群和资源身份的复合标识。
	var digest []byte
	digest, err = hex.DecodeString(eventID)
	if err != nil || len(digest) != sha256.Size {
		eventID = fmt.Sprintf("%x", sha256.Sum256([]byte(eventID)))
	}
	return insightEvent{TenantID: tenantID, EventID: eventID, Type: eventType, Payload: payload, Attempt: parseInsightEventAttempt(message.Values["attempt"])}, nil
}

// parseInsightEventAttempt 兼容 Redis 返回字符串和内存队列返回整数的重试次数。
func parseInsightEventAttempt(value any) int {
	text := stringValue(value)
	attempt, err := strconv.Atoi(text)
	if err != nil || attempt < 0 {
		return 0
	}
	return attempt
}

// stringValue 将队列字段安全转换为文本，拒绝把敏感对象格式化到事件中。
func stringValue(value any) string {
	switch value := value.(type) {
	case string:
		return value
	case []byte:
		return string(value)
	case nil:
		return ""
	default:
		return fmt.Sprint(value)
	}
}

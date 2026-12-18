package stream

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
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
	if eventType == "" {
		return errors.New("insight 事件类型为空")
	}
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
	if attempt < maxInsightEventRetries {
		values := cloneMessageValues(message.Values)
		values["attempt"] = strconv.Itoa(attempt + 1)
		retryMessage := data.Message{Values: values}
		if delayedQueue, ok := b.queue.(kitqueue.DelayedQueue); ok {
			retryMessage.ID = insightEventRetryID(message, attempt+1)
			if err := delayedQueue.Schedule(InsightEventStream, retryMessage, time.Now().Add(insightEventRetryBackoff(attempt))); err != nil {
				return errors.Join(cause, err)
			}
			return nil
		}
		if err := b.queue.Append(InsightEventStream, retryMessage); err != nil {
			return errors.Join(cause, err)
		}
		return nil
	}
	values := cloneMessageValues(message.Values)
	values["attempt"] = strconv.Itoa(attempt)
	values["error"] = cause.Error()
	return b.queue.Append(InsightEventDLQStream, data.Message{Values: values})
}

// insightEventPayload 添加事件元数据，避免客户端只能依赖 SSE event 名称识别和去重事件。
func insightEventPayload(payload map[string]any, eventID, eventType string) map[string]any {
	result := make(map[string]any, len(payload)+2)
	for key, value := range payload {
		result[key] = value
	}
	result["event_id"] = eventID
	result["type"] = eventType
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
	if eventType == "" {
		return insightEvent{}, errors.New("insight 事件类型为空")
	}
	var payload map[string]any
	err = json.Unmarshal([]byte(stringValue(message.Values["payload"])), &payload)
	if err != nil {
		return insightEvent{}, fmt.Errorf("insight 事件内容无效: %w", err)
	}
	return insightEvent{TenantID: tenantID, EventID: eventID, Type: eventType, Payload: payload, Attempt: parseInsightEventAttempt(message.Values["attempt"])}, nil
}

// cloneMessageValues 复制队列消息字段，避免重试时修改消费者收到的底层 map。
func cloneMessageValues(values map[string]any) map[string]any {
	cloned := make(map[string]any, len(values)+1)
	for key, value := range values {
		cloned[key] = value
	}
	return cloned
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

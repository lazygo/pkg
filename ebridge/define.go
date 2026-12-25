package ebridge

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
)

// EventData 描述在事件桥中传递的请求、响应或主动推送事件。
type EventData = struct {
	RID    uint64          `json:"rid"`              // 请求响应配对ID；需要响应时必须非零
	URI    string          `json:"uri"`              // 内部路由URI，或主动推送时的业务主题
	Header http.Header     `json:"header,omitempty"` // 透传给内部请求的Header
	Body   json.RawMessage `json:"body"`             // 请求或响应Body
}

// Transport 抽象事件传输通道，读写单位都是完整事件。
// 实现负责具体的消息编码、传输和关闭，Event只处理连接管理、路由与响应配对。
type Transport interface {
	// WriteEvent 写出完整事件，用于响应回送、主动推送或宿主回调。
	WriteEvent(data *EventData) error
	// ReadEvent 阻塞读取完整事件，并响应ctx取消。
	ReadEvent(ctx context.Context) (*EventData, error)
	// Close 关闭传输通道并释放底层资源。
	Close() error
}

// Requester 抽象请求注入及同 RID 响应等待能力。
type Requester interface {
	// Inject 将请求注入处理队列，由事件消费方通过 ReadEvent 取出。
	Inject(ctx context.Context, req *EventData) error
	// WaitResponse 返回等待指定 RID 响应的函数和取消函数。
	WaitResponse(ctx context.Context, rid string) (func() (*EventData, error), func())
}

// Bridge 组合事件传输和请求响应能力。
type Bridge interface {
	Transport
	Requester
}

var (
	// ErrEventRIDRequired 表示请求响应配对缺少非零 RID。
	ErrEventRIDRequired = errors.New("rid is required")
	// ErrChannelClosed 表示事件接收通道已关闭。
	ErrChannelClosed = errors.New("channel closed")
)

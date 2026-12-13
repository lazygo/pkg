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

// SendReceiveCloser 抽象WebSocket、CallBridge等事件传输通道。
// 实现负责具体的消息编码、传输和关闭，Event只处理连接管理、路由与响应配对。
type SendReceiveCloser interface {
	// Send 发送一个完整事件，用于响应回送、主动推送或宿主回调。
	Send(data *EventData) error
	// Receive 阻塞接收事件，并响应ctx取消。
	Receive(ctx context.Context) (*EventData, error)
	// Close 关闭传输通道并释放底层资源。
	Close() error
}

// Bridge 定义支持请求发送和响应等待的事件桥。
type Bridge interface {
	SendReceiveCloser
	// SendRequest 发送需要宿主处理的请求。
	SendRequest(ctx context.Context, req *EventData) error
	// Waiter 返回等待指定 RID 响应的函数和取消函数。
	Waiter(ctx context.Context, rid string) (func() (*EventData, error), func())
}

var (
	// ErrEventRIDRequired 表示请求响应配对缺少非零 RID。
	ErrEventRIDRequired = errors.New("rid is required")
	// ErrChannelClosed 表示事件接收通道已关闭。
	ErrChannelClosed = errors.New("channel closed")
)

package ebridge

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
)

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

type Bridge interface {
	SendReceiveCloser
	SendRequest(ctx context.Context, req *EventData) error
	Waiter(ctx context.Context, rid string) (func() (*EventData, error), func())
}

var (
	ErrEventRIDRequired = errors.New("rid is required") // ErrEventRIDRequired 表示请求响应配对缺少非零RID。
	ErrChannelClosed    = errors.New("channel closed")
)

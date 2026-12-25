package ebridge

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/coder/websocket"
	"github.com/lazygo/pkg/waiter"
)

var (
	_ Transport = (*WsBridge)(nil)
	_ Bridge    = (*CallBridge)(nil)
)

// WsBridge 基于 WebSocket 连接实现事件收发。
type WsBridge struct {
	ctx  context.Context
	conn *websocket.Conn
}

// NewWsBridge 使用指定上下文和 WebSocket 连接创建事件桥。
func NewWsBridge(ctx context.Context, conn *websocket.Conn) *WsBridge {
	return &WsBridge{ctx: ctx, conn: conn}
}

// ReadEvent 读取并解析下一条 WebSocket 事件，收到文本 ping 时自动回复 pong。
func (b *WsBridge) ReadEvent(ctx context.Context) (*EventData, error) {
	for {
		_, msg, err := b.conn.Read(b.ctx)
		if err != nil {
			return nil, err
		}

		if len(msg) == 4 && strings.ToLower(string(msg)) == "ping" {
			b.conn.Write(b.ctx, websocket.MessageText, []byte("pong"))
			continue
		}

		var req EventData
		err = json.Unmarshal(msg, &req)
		if err != nil {
			continue
		}
		return &req, nil
	}
}

// WriteEvent 将事件编码为 JSON，并通过 WebSocket 文本消息发送。
func (b *WsBridge) WriteEvent(data *EventData) error {
	msg, err := json.Marshal(data)
	if err != nil {
		return err
	}
	err = b.conn.Write(b.ctx, websocket.MessageText, msg)
	if err != nil {
		return err
	}
	return nil
}

// Close 以正常关闭状态关闭 WebSocket 连接。
func (b *WsBridge) Close() error {
	return b.conn.Close(websocket.StatusNormalClosure, "normal closure")
}

// CallBridge 通过通道和回调传递事件，并处理请求与响应的 RID 配对。
type CallBridge struct {
	ctx      context.Context
	ch       chan *EventData
	callback func(*EventData)
	waiter   *waiter.Waiter[*EventData]
}

// NewCallBridge 创建基于通道和回调的事件桥，callback 用于处理未匹配到等待响应的事件。
func NewCallBridge(ctx context.Context, callback func(*EventData)) *CallBridge {
	return &CallBridge{
		ctx:      ctx,
		ch:       make(chan *EventData),
		callback: callback,
		waiter:   waiter.NewWaiter[*EventData](),
	}
}

// Inject 将请求写入接收通道，上下文取消时返回对应错误。
func (b *CallBridge) Inject(ctx context.Context, req *EventData) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case b.ch <- req:
		return nil
	}
}

// WaitResponse 返回等待指定 RID 响应的函数和取消函数。
// RID 为空或为 "0" 时，等待函数返回 ErrEventRIDRequired。
func (b *CallBridge) WaitResponse(ctx context.Context, rid string) (func() (*EventData, error), func()) {
	if rid == "" || rid == "0" {
		return func() (*EventData, error) { return nil, ErrEventRIDRequired }, func() {}
	}
	return b.waiter.Get(ctx, rid)
}

// ReadEvent 从通道接收事件，通道关闭时返回 ErrChannelClosed。
func (b *CallBridge) ReadEvent(ctx context.Context) (*EventData, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case data, ok := <-b.ch:
		if !ok {
			return nil, ErrChannelClosed
		}
		return data, nil
	}
}

// WriteEvent 优先按非零 RID 将事件投递给等待中的请求，未匹配时调用 callback。
func (b *CallBridge) WriteEvent(req *EventData) error {
	if req.RID > 0 {
		ok, err := b.waiter.Put(b.ctx, strconv.FormatUint(req.RID, 10), req)
		if err != nil {
			return err
		}
		if ok {
			return nil
		}
	}
	// RID 为 0 或没有匹配的等待请求时，交给回调处理。
	b.callback(req)
	return nil
}

// Close 关闭事件接收通道。
func (b *CallBridge) Close() error {
	close(b.ch)
	return nil
}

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
	_ SendReceiveCloser = (*WsBridge)(nil)
	_ SendReceiveCloser = (*CallBridge)(nil)
)

type WsBridge struct {
	ctx  context.Context
	conn *websocket.Conn
}

func (b *WsBridge) Receive(ctx context.Context) (*EventData, error) {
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

func (b *WsBridge) Send(data *EventData) error {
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

func (b *WsBridge) Close() error {
	return b.conn.Close(websocket.StatusNormalClosure, "normal closure")
}

type CallBridge struct {
	ctx      context.Context
	ch       chan *EventData
	callback func(*EventData)
	waiter   *waiter.Waiter[*EventData]
}

func (b *CallBridge) SendRequest(ctx context.Context, req *EventData) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case b.ch <- req:
		return nil
	}
}

func (b *CallBridge) Waiter(ctx context.Context, rid string) (func() (*EventData, error), func()) {
	if rid == "" || rid == "0" {
		return func() (*EventData, error) { return nil, ErrEventRIDRequired }, func() {}
	}
	return b.waiter.Get(ctx, rid)
}

func (b *CallBridge) Receive(ctx context.Context) (*EventData, error) {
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

func (b *CallBridge) Send(req *EventData) error {
	// 解析数据判断是给cb还是写入给pipe
	if req.RID > 0 {
		ok, err := b.waiter.Put(b.ctx, strconv.FormatUint(req.RID, 10), req)
		if err != nil {
			return err
		}
		if ok {
			// 写入成功，直接返回
			return nil
		}
	}
	// rid = 0 或 put失败，则写入pipe
	b.callback(req)
	return nil
}

func (b *CallBridge) Close() error {
	close(b.ch)
	return nil
}

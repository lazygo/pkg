//go:build cgo
// +build cgo

package cbridge

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"
	"unsafe"
)

/*
#include "bridge.h"
*/
import "C"

var eventQueue = make(chan *EventData, 2<<10)

// EventQueue 返回宿主轮询模式的只读事件队列。
func EventQueue() <-chan *EventData {
	return eventQueue
}

// request 宿主 -> 库方向：把宿主的事件/请求注入库内事件系统，并按 rid 等待响应。
// C-API Request（同步）与 AsyncSend（异步 goroutine）共用此实现。
func Request(callBridge CallBridge, rid uint64, uri string, headers http.Header, body []byte) ([]byte, error) {
	if callBridge == nil {
		return nil, errors.New("host call bridge is not initialized")
	}
	req := &EventData{
		RID:    rid,
		URI:    uri,
		Header: headers,
		Body:   body,
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	wait, cancel := callBridge.Waiter(ctx, strconv.FormatUint(rid, 10))
	err := callBridge.SendRequest(ctx, req)
	if err != nil {
		cancel()
		return nil, err
	}
	response, err := wait()
	if err != nil {
		return nil, err
	}
	return response.Body, nil
}

// CallHandle 按投递模式将请求回调、发送或放入宿主轮询队列。
// handle为回调函数指针或窗口句柄的整数值，具体含义由投递模式决定。
func CallHandle(mode uint, handle uintptr, rid uint64, uri string, reqBody []byte) error {
	switch mode {
	case C.DELIVERY_MODE_CALLBACK:
		cURI := GoStringTChar(uri)
		defer C.free(unsafe.Pointer(cURI))
		cBody := GoStringTChar(string(reqBody))
		defer C.free(unsafe.Pointer(cBody))
		C.InvokeCallback(C.uintptr_t(handle), C.uint64_t(rid), (*C.TCHAR)(cURI), (*C.TCHAR)(cBody))
		return nil
	case C.DELIVERY_MODE_SEND_MESSAGE:
		cURI := GoStringTChar(uri)
		defer C.free(unsafe.Pointer(cURI))
		cBody := GoStringTChar(string(reqBody))
		defer C.free(unsafe.Pointer(cBody))
		ret := C.InvokeSend(C.uintptr_t(handle), C.uint64_t(rid), (*C.TCHAR)(cURI), (*C.TCHAR)(cBody))
		if ret != 0 {
			return fmt.Errorf("send message fail: %d", ret)
		}
		return nil
	case C.DELIVERY_MODE_EVENT_LOOP:
		event := &EventData{
			RID:    rid,
			URI:    uri,
			Header: http.Header{},
			Body:   reqBody,
		}
		select {
		default:
			// 清理eventQueue，防止eventQueue满
			select {
			case <-eventQueue:
			default:
			}
			return errors.New("event queue is full")
		case eventQueue <- event:
			return nil
		}
	}
	return errors.New("invalid mode")
}

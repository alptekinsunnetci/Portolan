// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

// Command cbridge is the C interface of the core, built with
// -buildmode=c-archive into the static library the macOS app links
// (app/Sources/CCore/msccore.h). The functions take and return JSON strings
// as described in core/bridge/api.go (MSC_RDPFrame copies pixels instead);
// every returned string is allocated with malloc and must be released with
// MSC_Free.
package main

/*
#include <stdlib.h>
*/
import "C"

import (
	"time"
	"unsafe"

	"github.com/alptekinsunnetci/Portolan/core/bridge"
)

// MSC_Init starts the core; see bridge.Init.
//
//export MSC_Init
func MSC_Init(paramsJSON *C.char) *C.char {
	return C.CString(string(bridge.Init([]byte(C.GoString(paramsJSON)))))
}

// MSC_Call runs one request; see bridge.Call.
//
//export MSC_Call
func MSC_Call(requestJSON *C.char) *C.char {
	return C.CString(string(bridge.Call([]byte(C.GoString(requestJSON)))))
}

// MSC_NextEvents waits up to timeoutMs milliseconds for events; see
// bridge.NextEvents.
//
//export MSC_NextEvents
func MSC_NextEvents(timeoutMs C.int) *C.char {
	return C.CString(string(bridge.NextEvents(time.Duration(timeoutMs) * time.Millisecond)))
}

// MSC_RDPFrame copies the desktop picture of a Remote Desktop session into
// dst, a buffer of dstLen bytes owned by the caller; see bridge.RDPFrame. It
// returns 1 when the picture was copied, 0 when there is none and -1 when
// dst is too small. *width and *height are set except when it returns 0.
//
//export MSC_RDPFrame
func MSC_RDPFrame(sessionID *C.char, dst *C.uchar, dstLen C.int, width, height *C.int) C.int {
	var buf []byte
	if dst != nil && dstLen > 0 {
		buf = unsafe.Slice((*byte)(unsafe.Pointer(dst)), int(dstLen))
	}
	w, h, status := bridge.RDPFrame(C.GoString(sessionID), buf)
	if width != nil {
		*width = C.int(w)
	}
	if height != nil {
		*height = C.int(h)
	}
	return C.int(status)
}

// MSC_Free releases a string returned by the other functions.
//
//export MSC_Free
func MSC_Free(p *C.char) {
	if p != nil {
		C.free(unsafe.Pointer(p))
	}
}

func main() {}

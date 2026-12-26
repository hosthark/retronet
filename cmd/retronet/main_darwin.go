//go:build darwin && cgo

package main

/*
#cgo LDFLAGS: -framework Cocoa
void runMenu(int available);
*/
import "C"

import (
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"runtime"
	"time"

	"github.com/hosthark/retronet/internal/gateway"
	"golang.org/x/net/netutil"
)

var service = gateway.New()

func init() { runtime.LockOSThread() }

//export approvePage
func approvePage(raw *C.char) C.int {
	if service.Approve(C.GoString(raw)) {
		return 1
	}
	return 0
}

//export pageCount
func pageCount() C.int { return C.int(service.Count()) }

//export connectReader
func connectReader() C.int {
	if service.Connect() {
		return 1
	}
	return 0
}

//export disconnectReader
func disconnectReader(clear C.int) { service.Disconnect(clear != 0) }

func main() {
	listener, err := net.Listen("tcp4", gateway.Address)
	if err != nil {
		C.runMenu(0)
		return
	}
	// IE5 can open the connection several seconds before sending its first
	// request. Bound that wait independently of the upstream fetch timeout.
	const clientReadTimeout = 15 * time.Second
	server := &http.Server{Handler: service, ReadHeaderTimeout: clientReadTimeout, ReadTimeout: clientReadTimeout,
		WriteTimeout: 15 * time.Second, IdleTimeout: 5 * time.Second, MaxHeaderBytes: 8192, ErrorLog: log.New(io.Discard, "", 0)}
	server.SetKeepAlivesEnabled(false)
	go func() {
		if err := server.Serve(netutil.LimitListener(listener, 8)); err != http.ErrServerClosed {
			os.Exit(1)
		}
	}()
	C.runMenu(1)
	service.Disconnect(true)
	server.Close()
}

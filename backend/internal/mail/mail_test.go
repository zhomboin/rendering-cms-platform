package mail

import (
	"context"
	"net"
	"testing"
	"time"
)

func TestSMTPStopsWaitingWhenRequestIsCanceled(t *testing.T) {
	listener, err := net.ListenTCP("tcp", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	if err := listener.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	addr := listener.Addr().(*net.TCPAddr)
	sender := NewSMTPSender(SMTPConfig{Host: addr.IP.String(), Port: addr.Port, Username: "user@example.invalid", Password: "test-only"})
	result := make(chan error, 1)
	go func() { result <- sender.SendLoginCode(ctx, "reader@example.invalid", "123456", time.Minute) }()
	conn, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	cancel()
	select {
	case err := <-result:
		if err == nil {
			t.Fatal("未收到 SMTP 握手仍报告发信成功")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("请求取消后 SMTP 仍在等待服务器")
	}
}

package mail_test

import (
	"bufio"
	"context"
	"net"
	"strings"
	"testing"

	"github.com/omar/bookclub/internal/mail"
)

// fakeSMTP accepts one message without TLS or auth and returns its DATA.
// Without answerQuit it drops the connection at QUIT.
func fakeSMTP(t *testing.T, answerQuit bool) (addr string, got <-chan string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	ch := make(chan string, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		r := bufio.NewReader(conn)
		w := func(s string) { conn.Write([]byte(s + "\r\n")) }
		w("220 fake")
		var data strings.Builder
		inData := false
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			if inData {
				if line == ".\r\n" {
					inData = false
					ch <- data.String()
					w("250 ok")
					continue
				}
				data.WriteString(line)
				continue
			}
			cmd := strings.ToUpper(strings.TrimSpace(line))
			switch {
			case strings.HasPrefix(cmd, "EHLO"), strings.HasPrefix(cmd, "HELO"):
				w("250 fake")
			case strings.HasPrefix(cmd, "DATA"):
				inData = true
				w("354 go")
			case strings.HasPrefix(cmd, "QUIT"):
				if answerQuit {
					w("221 bye")
				}
				return
			default:
				w("250 ok")
			}
		}
	}()
	return ln.Addr().String(), ch
}

func TestSMTPSender_SendsMultipartMessage(t *testing.T) {
	addr, got := fakeSMTP(t, true)
	host, port, _ := net.SplitHostPort(addr)
	s := &mail.SMTPSender{Host: host, Port: port, From: "Book Club <club@example.com>", TLS: "none"}

	err := s.Send(context.Background(), mail.Message{
		To:      "alice@example.com",
		Subject: "Hello Ünïcode",
		Text:    "plain body",
		HTML:    "<p>html body</p>",
		Headers: map[string]string{"List-Unsubscribe": "<https://x/unsub>"},
	})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	data := <-got
	for _, want := range []string{
		"To: alice@example.com",
		"From: \"Book Club\" <club@example.com>",
		"Subject: =?utf-8?",
		"List-Unsubscribe: <https://x/unsub>",
		"multipart/alternative",
		"plain body",
		"<p>html body</p>",
	} {
		if !strings.Contains(data, want) {
			t.Errorf("message lacks %q:\n%s", want, data)
		}
	}
}

// The server accepted the message before QUIT; an error would make callers
// send it again.
func TestSMTPSender_IgnoresFailedQuit(t *testing.T) {
	addr, got := fakeSMTP(t, false)
	host, port, _ := net.SplitHostPort(addr)
	s := &mail.SMTPSender{Host: host, Port: port, From: "club@example.com", TLS: "none"}
	if err := s.Send(context.Background(), mail.Message{To: "alice@example.com", Subject: "s", Text: "t"}); err != nil {
		t.Errorf("Send: %v", err)
	}
	<-got
}

func TestBuild_EncodesSenderName(t *testing.T) {
	data, err := mail.Build("Bücherclub <club@example.com>", mail.Message{To: "alice@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if want := "From: =?utf-8?q?B=C3=BCcherclub?= <club@example.com>"; !strings.Contains(string(data), want) {
		t.Errorf("message lacks %q:\n%s", want, data)
	}
}

func TestRecorder(t *testing.T) {
	r := &mail.Recorder{}
	_ = r.Send(context.Background(), mail.Message{To: "a@x", Subject: "s"})
	if len(r.Sent()) != 1 || r.Last().To != "a@x" {
		t.Errorf("unexpected: %+v", r.Sent())
	}
}

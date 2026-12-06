// Copyright (c) 2026, Glenr Technologies (Pvt) Ltd. (https://glenr.io).
//
// Glenr Technologies (Pvt) Ltd. licenses this file to you under the Apache License,
// Version 2.0 (the "License"); you may not use this file except
// in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing,
// software distributed under the License is distributed on an
// "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
// KIND, either express or implied. See the License for the
// specific language governing permissions and limitations
// under the License.

package mail

import (
	"context"
	"net"
	"net/textproto"
	"strconv"
	"strings"
	"testing"

	"github.com/glenr-technologies/dawnline/internal/config"
	"github.com/glenr-technologies/dawnline/internal/store"
)

// fakeSMTP accepts one message and returns what it received.
func fakeSMTP(t *testing.T) (port int, got chan string) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	got = make(chan string, 1)
	go func() {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		tp := textproto.NewConn(conn)
		tp.PrintfLine("220 localhost ready")
		var log strings.Builder
		for {
			line, err := tp.ReadLine()
			if err != nil {
				return
			}
			log.WriteString(line + "\n")
			switch cmd := strings.ToUpper(strings.Fields(line)[0]); cmd {
			case "EHLO":
				tp.PrintfLine("250 localhost")
			case "DATA":
				tp.PrintfLine("354 go ahead")
				body, _ := tp.ReadDotLines()
				log.WriteString(strings.Join(body, "\n"))
				tp.PrintfLine("250 ok")
			case "QUIT":
				tp.PrintfLine("221 bye")
				got <- log.String()
				return
			default:
				tp.PrintfLine("250 ok")
			}
		}
	}()
	_, p, _ := net.SplitHostPort(l.Addr().String())
	port, _ = strconv.Atoi(p)
	return port, got
}

func TestSMTPSend(t *testing.T) {
	port, got := fakeSMTP(t)
	s := &SMTP{Cfg: config.SMTP{Host: "127.0.0.1", Port: port, From: "support@example.com"}, FromName: "Support"}
	err := s.Send(context.Background(), Message{
		To:      store.Recipient{Email: "alice@example.com", Name: "Alice\r\nBcc: evil@example.com"},
		Subject: "[ACME-1] New reply: Ünicode\r\nBcc: evil@example.com",
		Body:    "Line one\n.\nLine three",
	})
	if err != nil {
		t.Fatal(err)
	}
	log := <-got
	for _, want := range []string{
		"MAIL FROM:<support@example.com>", "RCPT TO:<alice@example.com>",
		`From: "Support" <support@example.com>`, "Subject: =?utf-8?q?", "Line one\n.\nLine three",
	} {
		if !strings.Contains(log, want) {
			t.Errorf("missing %q in:\n%s", want, log)
		}
	}
	// Line breaks in names and subjects cannot add headers.
	if strings.Contains(log, "\nBcc:") || strings.Count(log, "RCPT TO") != 1 {
		t.Errorf("header injection:\n%s", log)
	}
}

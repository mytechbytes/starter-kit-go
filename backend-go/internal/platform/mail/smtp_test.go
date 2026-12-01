package mail

import (
	"bufio"
	"context"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"

	"starterkit/internal/platform/config"
)

// server speaks just enough SMTP to receive one message, and remembers what it was told.
type server struct {
	mu       sync.Mutex
	commands []string
	data     string
	// refuse answers a command starting with this by refusing it.
	refuse string
}

func (s *server) said() (commands []string, data string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.commands...), s.data
}

func (s *server) start(t *testing.T) config.Mail {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go s.talk(conn)
		}
	}()
	host, port, _ := net.SplitHostPort(listener.Addr().String())
	number, _ := strconv.Atoi(port)
	return config.Mail{Host: host, Port: number, TLS: "none", From: "App <no-reply@example.com>"}
}

func (s *server) talk(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	in := bufio.NewReader(conn)
	say := func(line string) { _, _ = conn.Write([]byte(line + "\r\n")) }
	say("220 test ready")
	for {
		line, err := in.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		s.mu.Lock()
		s.commands = append(s.commands, line)
		refuse := s.refuse != "" && strings.HasPrefix(line, s.refuse)
		s.mu.Unlock()
		switch verb := strings.ToUpper(strings.SplitN(line, " ", 2)[0]); {
		case refuse:
			say("550 no")
		case verb == "EHLO":
			say("250-test")
			say("250 AUTH PLAIN")
		case verb == "AUTH":
			say("235 welcome")
		case verb == "DATA":
			say("354 go on")
			var data strings.Builder
			for {
				part, err := in.ReadString('\n')
				if err != nil || part == ".\r\n" {
					break
				}
				data.WriteString(part)
			}
			s.mu.Lock()
			s.data = data.String()
			s.mu.Unlock()
			say("250 kept")
		case verb == "QUIT":
			say("221 bye")
			return
		default:
			say("250 ok")
		}
	}
}

var hello = Message{To: "Sam <sam@example.com>", Subject: "नमस्ते", Text: "Hello Sam"}

func TestAMessageReachesTheServer(t *testing.T) {
	s := &server{}
	c := s.start(t)
	c.Username, c.Password = "app", "secret"
	if err := NewSMTP(c).Send(context.Background(), hello); err != nil {
		t.Fatal(err)
	}
	commands, data := s.said()
	all := strings.Join(commands, "\n")
	for _, want := range []string{"AUTH PLAIN", "MAIL FROM:<no-reply@example.com>", "RCPT TO:<sam@example.com>", "QUIT"} {
		if !strings.Contains(all, want) {
			t.Errorf("never said %q in\n%s", want, all)
		}
	}
	if !strings.Contains(data, "Hello Sam") || !strings.Contains(data, "Subject: =?utf-8?q?") {
		t.Errorf("sent %q", data)
	}
}

// A server that cannot encrypt gets nothing: not the password, not the message.
func TestNothingIsSentInTheClearWhenEncryptionIsAskedFor(t *testing.T) {
	s := &server{}
	c := s.start(t)
	c.TLS, c.Username, c.Password = "starttls", "app", "secret"
	s.refuse = "STARTTLS"
	if err := NewSMTP(c).Send(context.Background(), hello); err == nil {
		t.Fatal("sent")
	}
	commands, data := s.said()
	for _, command := range commands {
		if strings.HasPrefix(command, "AUTH") || strings.HasPrefix(command, "MAIL") {
			t.Errorf("went on to %q", command)
		}
	}
	if data != "" {
		t.Error("the message left")
	}
}

func TestFailuresAreReported(t *testing.T) {
	for _, step := range []string{"AUTH", "MAIL", "RCPT", "DATA"} {
		s := &server{refuse: step}
		c := s.start(t)
		c.Username, c.Password = "app", "secret"
		if err := NewSMTP(c).Send(context.Background(), hello); err == nil {
			t.Errorf("a refusal of %s went unnoticed", step)
		}
	}
	c := (&server{}).start(t)
	if err := NewSMTP(c).Send(context.Background(), Message{To: "not an address"}); err == nil {
		t.Error("sent to no address")
	}
	bad := c
	bad.From = "nobody"
	if err := NewSMTP(bad).Send(context.Background(), hello); err == nil {
		t.Error("sent from no address")
	}
	for _, mode := range []string{"none", "tls"} {
		gone := c
		gone.TLS, gone.Port = mode, 1
		if err := NewSMTP(gone).Send(context.Background(), hello); err == nil {
			t.Errorf("%s: reached a server that is not there", mode)
		}
	}
}

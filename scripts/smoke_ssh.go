//go:build ignore

package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"net"
	"os"
	"strings"
	"time"

	xssh "golang.org/x/crypto/ssh"

	"Codex/internal/ssh"
)

func main() {
	signer, _ := mustKey()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	host, portStr, _ := net.SplitHostPort(ln.Addr().String())
	port := 0
	fmt.Sscanf(portStr, "%d", &port)

	serverCfg := &xssh.ServerConfig{NoClientAuth: true}
	serverCfg.AddHostKey(signer)

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go handleConn(conn, serverCfg)
		}
	}()
	time.Sleep(50 * time.Millisecond)

	mgr := ssh.NewManager()
	defer mgr.DisconnectAll()

	fmt.Fprintln(os.Stderr, "calling Connect")
	conn, err := mgr.Connect(ssh.ConnectionConfig{
		ID: "test", Host: host, User: "u", Port: port, Password: "x",
	})
	fmt.Fprintln(os.Stderr, "Connect returned", err)
	if err != nil {
		panic("connect: " + err.Error())
	}

	out, _, err := conn.Exec("echo hello-ssh")
	fmt.Fprintln(os.Stderr, "exec returned", err, "out=", out)
	if err != nil {
		panic("exec: " + err.Error())
	}
	if strings.TrimSpace(out) != "hello-ssh" {
		panic("exec output mismatch: " + out)
	}
	fmt.Println("smoke ok: ssh connect + exec")
}

func handleConn(conn net.Conn, serverCfg *xssh.ServerConfig) {
	sconn, chans, reqs, err := xssh.NewServerConn(conn, serverCfg)
	if err != nil {
		return
	}
	defer sconn.Close()
	go xssh.DiscardRequests(reqs)
	for newChan := range chans {
		if newChan.ChannelType() != "session" {
			newChan.Reject(xssh.UnknownChannelType, "unsupported")
			continue
		}
		go func(ch xssh.NewChannel) {
			channel, reqs, err := ch.Accept()
			if err != nil {
				return
			}
			defer channel.Close()
			for req := range reqs {
				if req.Type != "exec" {
					_ = req.Reply(req.WantReply, nil)
					continue
				}
				var payload struct{ Command string }
				_ = xssh.Unmarshal(req.Payload, &payload)
				out := ""
				if strings.HasPrefix(payload.Command, "echo ") {
					out = strings.TrimPrefix(payload.Command, "echo ") + "\n"
				}
				_ = req.Reply(true, nil)
				_, _ = channel.Write([]byte(out))
				_, _ = channel.SendRequest("exit-status", false, xssh.Marshal(struct{ ExitStatus uint32 }{0}))
				return // closing the channel signals end-of-exec to the client
			}
		}(newChan)
	}
}

func mustKey() (signer xssh.Signer, privPEM []byte) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	enc := x509.MarshalPKCS1PrivateKey(priv)
	privPEM = pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: enc})
	signer, err = xssh.ParsePrivateKey(privPEM)
	if err != nil {
		panic(err)
	}
	return
}

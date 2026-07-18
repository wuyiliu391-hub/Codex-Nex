//go:build ignore

package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"

	"Codex/internal/llm"
)

// smoke_llm verifies the protocol-dispatch layer by standing up a fake
// OpenAI-compatible SSE server and confirming ChatStream honours ChatParams
// (temperature/max_tokens are sent on the wire) and that an unknown protocol
// defaults to the OpenAI shape.
func main() {
	var capturedBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		capturedBody = string(b)
		if strings.Contains(capturedBody, "\"stream\":false") {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"choices":[{"message":{"content":"once"}}]}`)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"hi\"},\"finish_reason\":null}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	// Unknown protocol defaults to openai_chat.
	c := llm.NewClientWithProtocol(srv.URL, "k", "totally-unknown")
	c = c.SetParams(llm.ChatParams{Temperature: 0.7, MaxTokens: 128, TopP: 0.9})

	var got string
	err := c.ChatStream(context.Background(), "m", []llm.Message{{Role: "user", Content: "hi"}}, nil, func(e llm.StreamEvent) {
		if e.Type == "delta" {
			got += e.Text
		}
	})
	if err != nil {
		panic(err)
	}
	if got != "hi" {
		panic("expected delta 'hi', got: " + got)
	}
	if !strings.Contains(capturedBody, "\"temperature\":0.7") {
		panic("temperature not on wire: " + capturedBody)
	}
	if !strings.Contains(capturedBody, "\"max_tokens\":128") {
		panic("max_tokens not on wire: " + capturedBody)
	}
	if !strings.Contains(capturedBody, "\"top_p\":0.9") {
		panic("top_p not on wire: " + capturedBody)
	}
	fmt.Println("smoke ok: protocol dispatch + ChatParams on wire")

	// ChatOnce path
	c2 := llm.NewClientWithProtocol(srv.URL, "k", "openai_chat")
	got2, err := c2.ChatOnce(context.Background(), "m", []llm.Message{{Role: "user", Content: "hi"}})
	if err != nil {
		panic(err)
	}
	if got2 != "once" {
		panic("ChatOnce expected 'once', got: " + got2)
	}
	fmt.Println("smoke ok: ChatOnce ->", got2)
}

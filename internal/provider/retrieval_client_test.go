package provider

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestOnlyLoopbackRetrievalDialsAreBounded(t *testing.T) {
	for _, tc := range []struct {
		net, addr string
		local     bool
	}{
		{"tcp", "127.0.0.1:8000", true}, {"tcp6", "[::1]:443", true}, {"tcp4", "127.0.0.2:443", true}, {"tcp", "LOCALHOST:9999", true},
		{"unix", "/tmp/app.sock", false}, {"tcp", "host.test:443", false}, {"tcp", "localhost.example:80", false}, {"tcp", "bad", false},
	} {
		var called bool
		dial := localDial(func(ctx context.Context, n, a string) (net.Conn, error) {
			called = true
			deadline, set := ctx.Deadline()
			if n != tc.net || a != tc.addr || set != tc.local || set && time.Until(deadline) > localConnectLimit {
				t.Errorf("%s set=%v", tc.addr, set)
			}
			return nil, nil
		})
		_, _ = dial(context.Background(), tc.net, tc.addr)
		if !called {
			t.Fatal("no dial")
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()
	old, _ := ctx.Deadline()
	_, _ = localDial(func(ctx context.Context, _, _ string) (net.Conn, error) {
		if deadline, ok := ctx.Deadline(); !ok || !deadline.Equal(old) {
			t.Fatal("extended enclosing deadline")
		}
		return nil, nil
	})(ctx, "tcp", "127.0.0.1:8000")
	if retrievalClient("https://embed.test/v1", time.Second).Transport != nil {
		t.Fatal("changed non-local transport")
	}
}

func TestLocalInferenceCanOutlastDialBudget(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(localConnectLimit + 150*time.Millisecond)
		_, _ = w.Write([]byte(`{"data":[{"index":0,"embedding":[1,0]}]}`))
	}))
	defer server.Close()
	p := NewOpenAIEmbedProvider(server.URL, "key", "test", 2)
	if p.client.Timeout != 30*time.Second || p.client.Transport == nil || p.client.Transport == http.DefaultTransport {
		t.Fatal("expected separate local transport and original request budget")
	}
	if _, err := p.Embed(t.Context(), []string{"abc"}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []*http.Client{NewLocalRerankProvider(server.URL, "test").client, NewOpenAIRerankProvider(server.URL, "key", "test").client} {
		if c.Transport == nil || c.Timeout != 10*time.Second {
			t.Fatal("reranker request budget changed")
		}
	}
}

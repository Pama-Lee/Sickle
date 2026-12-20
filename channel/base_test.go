package channel

import (
	"Sickle/entity"
	applog "Sickle/log"
	"bytes"
	"errors"
	"log"
	"net/http"
	"strings"
	"testing"
)

type fakeTransport func(*http.Request) (*http.Response, error)

func (f fakeTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

type fakeBody struct{ *strings.Reader }

func (fakeBody) Close() error { return errors.New("private-close-error") }

func TestForwardLogs(t *testing.T) {
	writer, cfg, transport := log.Writer(), applog.ServerConfig, http.DefaultTransport
	t.Cleanup(func() {
		log.SetOutput(writer)
		applog.ServerConfig, http.DefaultTransport = cfg, transport
	})
	applog.ServerConfig = &entity.Config{}
	applog.ServerConfig.Log.Level = "debug"
	var out bytes.Buffer
	log.SetOutput(&out)
	item := DestinationQueueConfig{
		Method:     "POST",
		WebhookURL: "https://private-host.invalid/private-path?key=private-key",
		Headers:    map[string]string{"Authorization": "private-header"},
		Data:       map[string]interface{}{"text": "private-data"},
	}
	for _, fail := range []bool{true, false} {
		out.Reset()
		called := false
		http.DefaultTransport = fakeTransport(func(req *http.Request) (*http.Response, error) {
			called = true
			if req.URL.String() != item.WebhookURL || req.Header.Get("Authorization") != "private-header" {
				t.Fatal("forwarding target or headers changed")
			}
			if fail {
				return nil, errors.New("private-transport-error")
			}
			return &http.Response{StatusCode: 200, Body: fakeBody{strings.NewReader(`{"echo":"private-response"}`)}}, nil
		})
		forwardOne(item)
		if !called || strings.Contains(out.String(), "private-") {
			t.Fatal("forwarding skipped or sensitive data logged")
		}
		if fail != strings.Contains(out.String(), "Webhook forwarding failed") ||
			fail == strings.Contains(out.String(), "Webhook response received") {
			t.Fatal("unexpected forwarding status")
		}
	}
}

package bootstrap

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/vendelev/sre-metrics/pkg/oteltest"
	collectortrace "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/proto"
)

func TestTracingPreservesRequestQuery(t *testing.T) {
	traces := newTracing()
	defer func() {
		if err := traces.shutdown(context.Background()); err != nil {
			t.Error(err)
		}
	}()
	handler := traces.handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("value") != "example" {
			t.Error("обработчик не получил исходный query")
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/events?value=example", nil))
	if response.Code != http.StatusAccepted {
		t.Fatalf("HTTP %d вместо 202", response.Code)
	}
}

func TestHTTPTraceExport(t *testing.T) {
	metrics := oteltest.NewReceiver(t)
	cfg, settings, process := actualConfig(t, metrics)
	messages := make(chan []byte, 1)
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "ошибка чтения", http.StatusBadRequest)
			return
		}
		messages <- body
		w.WriteHeader(http.StatusOK)
	}))
	defer receiver.Close()
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", receiver.URL)
	t.Setenv("OTEL_SERVICE_NAME", "test-user-login")
	t.Setenv("OTEL_TRACES_SAMPLER", "always_on")
	c := &testClock{now: time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)}
	app := testApp(t, process, cfg, settings, c)
	running := runActual(t, app)
	req, err := http.NewRequest(
		http.MethodPost,
		"http://"+running.address.String()+"/metrics/b/user-login/events?token=synthetic-secret",
		strings.NewReader(serviceEventJSON(1, 100, "login_started", c.Now())),
	)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("traceparent", "00-0123456789abcdef0123456789abcdef-0123456789abcdef-01")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("HTTP %d вместо 202", resp.StatusCode)
	}
	if err := running.stop(t); err != nil {
		t.Fatal(err)
	}
	var body []byte
	select {
	case body = <-messages:
	case <-time.After(time.Second):
		t.Fatal("трейс не экспортирован")
	}
	var request collectortrace.ExportTraceServiceRequest
	if err := proto.Unmarshal(body, &request); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(request.String(), "synthetic-secret") {
		t.Fatal("query попал в экспортированный трейс")
	}
	if len(request.ResourceSpans) != 1 || len(request.ResourceSpans[0].ScopeSpans) != 1 ||
		len(request.ResourceSpans[0].ScopeSpans[0].Spans) != 1 {
		t.Fatal("ожидался один серверный span")
	}
	resource := request.ResourceSpans[0].Resource
	var service string
	for _, attribute := range resource.Attributes {
		if attribute.Key == "service.name" {
			service = attribute.Value.GetStringValue()
		}
	}
	span := request.ResourceSpans[0].ScopeSpans[0].Spans[0]
	if service != "test-user-login" || span.Kind != tracepb.Span_SPAN_KIND_SERVER ||
		!bytes.Equal(span.TraceId, []byte{1, 35, 69, 103, 137, 171, 205, 239, 1, 35, 69, 103, 137, 171, 205, 239}) ||
		!bytes.Equal(span.ParentSpanId, []byte{1, 35, 69, 103, 137, 171, 205, 239}) {
		t.Fatalf("неверный ресурс или контекст серверного span: %s %v", service, span)
	}
}

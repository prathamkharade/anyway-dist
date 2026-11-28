package notify

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMSG91SendsTemplateVars(t *testing.T) {
	var got struct {
		TemplateID string              `json:"template_id"`
		Recipients []map[string]string `json:"recipients"`
	}
	var key string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key = r.Header.Get("authkey")
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = w.Write([]byte(`{"type":"success","message":"ok"}`))
	}))
	defer srv.Close()

	g := MSG91{AuthKey: "k", TemplateID: "tpl", Endpoint: srv.URL}
	if err := g.Send(context.Background(), SMS{To: "+919876543210", Vars: map[string]string{"otp": "123456"}}); err != nil {
		t.Fatal(err)
	}
	if key != "k" || got.TemplateID != "tpl" || len(got.Recipients) != 1 ||
		got.Recipients[0]["mobiles"] != "919876543210" || got.Recipients[0]["otp"] != "123456" {
		t.Fatalf("unexpected request: key=%q body=%+v", key, got)
	}
}

func TestMSG91Error(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"type":"error","message":"invalid authkey"}`))
	}))
	defer srv.Close()
	if err := (MSG91{AuthKey: "bad", TemplateID: "t", Endpoint: srv.URL}).Send(context.Background(), SMS{To: "+919876543210"}); err == nil {
		t.Fatal("expected error")
	}
}

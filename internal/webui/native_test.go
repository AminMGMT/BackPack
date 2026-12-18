package webui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTheNativeFormListsItsMethodsAndFillsTheChosenOne(t *testing.T) {
	s := &server{}
	w := httptest.NewRecorder()
	s.handleNativeOptions(w, httptest.NewRequest(http.MethodGet, "/api/native/options?kind=fou-gre", nil))
	var out struct {
		Methods  []map[string]string `json:"methods"`
		Defaults map[string]any      `json:"defaults"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != 200 {
		t.Fatalf("%d %v %s", w.Code, err, w.Body)
	}
	if len(out.Methods) < 6 || out.Methods[0]["value"] != "awg" || out.Defaults["localIp"] == nil {
		t.Errorf("options = %+v", out)
	}
	w = httptest.NewRecorder()
	s.handleNativeOptions(w, httptest.NewRequest(http.MethodGet, "/api/native/options", nil))
	if strings.Contains(w.Body.String(), `"defaults"`) {
		t.Error("defaults came back with no method asked for")
	}
}

func TestTheNativeCreateRefusesABadFormBeforeWritingAnything(t *testing.T) {
	s := &server{}
	post := func(method, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, "/api/native/create", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		s.handleNativeCreate(w, r)
		return w
	}
	if w := post(http.MethodGet, ""); w.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET = %d", w.Code)
	}
	if w := post(http.MethodPost, `{"kind":"awg","name":"bad name"}`); w.Code != http.StatusBadRequest {
		t.Errorf("a bad name = %d %s", w.Code, w.Body)
	}
	if w := post(http.MethodPost, `{"kind":"fou-gre","name":"k1","localHost":"192.0.2.1"}`); w.Code != http.StatusBadRequest {
		t.Errorf("no kharej address = %d %s", w.Code, w.Body)
	}
	if w := post(http.MethodPost, `not json`); w.Code != http.StatusBadRequest {
		t.Errorf("not JSON = %d", w.Code)
	}
}

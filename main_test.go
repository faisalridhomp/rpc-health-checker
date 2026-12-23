package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func mockRPC(chainID, block string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req rpcRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		result := block
		if req.Method == "eth_chainId" {
			result = chainID
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"jsonrpc": "2.0", "id": req.ID, "result": result,
		})
	}))
}

func TestCheckEndpointUp(t *testing.T) {
	srv := mockRPC("0x38", "0x2a") // chain 56 (BSC), block 42
	defer srv.Close()
	res := checkEndpoint(&http.Client{Timeout: 2 * time.Second}, srv.URL)
	if !res.Up || res.ChainID != 56 || res.Block != 42 {
		t.Fatalf("unexpected result: %+v", res)
	}
}

func TestCheckEndpointDown(t *testing.T) {
	srv := mockRPC("0x1", "0x1")
	url := srv.URL
	srv.Close() // nothing listening now
	res := checkEndpoint(&http.Client{Timeout: time.Second}, url)
	if res.Up || res.Error == "" {
		t.Fatalf("expected down with error, got %+v", res)
	}
}

func TestCheckEndpointHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusInternalServerError)
	}))
	defer srv.Close()
	res := checkEndpoint(&http.Client{Timeout: time.Second}, srv.URL)
	if res.Up {
		t.Fatalf("expected down, got %+v", res)
	}
}

func TestCheckAllSortsUpFirst(t *testing.T) {
	good := mockRPC("0x1", "0x64")
	defer good.Close()
	bad := mockRPC("0x1", "0x1")
	badURL := bad.URL
	bad.Close()

	results := checkAll([]string{badURL, good.URL}, time.Second)
	if len(results) != 2 || !results[0].Up || results[1].Up {
		t.Fatalf("expected up endpoint first, got %+v", results)
	}
}

// rpc-health-checker: concurrent health check for EVM JSON-RPC endpoints.
//
// For each endpoint it calls eth_chainId and eth_blockNumber, measures
// latency, and prints a table sorted fastest-first (or JSON with --json).
// Standard library only.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Result struct {
	Endpoint  string  `json:"endpoint"`
	Up        bool    `json:"up"`
	ChainID   int64   `json:"chain_id,omitempty"`
	Block     int64   `json:"block_number,omitempty"`
	LatencyMS float64 `json:"latency_ms"`
	Error     string  `json:"error,omitempty"`
}

type rpcRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int    `json:"id"`
	Method  string `json:"method"`
	Params  []any  `json:"params"`
}

type rpcResponse struct {
	Result string `json:"result"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func callRPC(client *http.Client, endpoint, method string) (int64, error) {
	body, _ := json.Marshal(rpcRequest{JSONRPC: "2.0", ID: 1, Method: method, Params: []any{}})
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return 0, err
	}
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("http %d", resp.StatusCode)
	}
	var rpc rpcResponse
	if err := json.Unmarshal(data, &rpc); err != nil {
		return 0, fmt.Errorf("bad json: %w", err)
	}
	if rpc.Error != nil {
		return 0, fmt.Errorf("rpc error %d: %s", rpc.Error.Code, rpc.Error.Message)
	}
	n, err := strconv.ParseInt(strings.TrimPrefix(rpc.Result, "0x"), 16, 64)
	if err != nil {
		return 0, fmt.Errorf("bad hex result %q", rpc.Result)
	}
	return n, nil
}

func checkEndpoint(client *http.Client, endpoint string) Result {
	start := time.Now()
	res := Result{Endpoint: endpoint}
	chainID, err := callRPC(client, endpoint, "eth_chainId")
	if err != nil {
		res.LatencyMS = float64(time.Since(start).Microseconds()) / 1000
		res.Error = err.Error()
		return res
	}
	block, err := callRPC(client, endpoint, "eth_blockNumber")
	res.LatencyMS = float64(time.Since(start).Microseconds()) / 1000
	if err != nil {
		res.Error = err.Error()
		return res
	}
	res.Up = true
	res.ChainID = chainID
	res.Block = block
	return res
}

// checkAll checks every endpoint concurrently and returns results sorted
// fastest-first, with down endpoints last.
func checkAll(endpoints []string, timeout time.Duration) []Result {
	client := &http.Client{Timeout: timeout}
	results := make([]Result, len(endpoints))
	var wg sync.WaitGroup
	for i, ep := range endpoints {
		wg.Add(1)
		go func(i int, ep string) {
			defer wg.Done()
			results[i] = checkEndpoint(client, ep)
		}(i, ep)
	}
	wg.Wait()
	sort.SliceStable(results, func(i, j int) bool {
		if results[i].Up != results[j].Up {
			return results[i].Up
		}
		return results[i].LatencyMS < results[j].LatencyMS
	})
	return results
}

func printTable(results []Result) {
	fmt.Printf("%-8s %-10s %-12s %-10s %s\n", "STATUS", "CHAIN", "BLOCK", "LATENCY", "ENDPOINT")
	for _, r := range results {
		if r.Up {
			fmt.Printf("%-8s %-10d %-12d %-10s %s\n", "up", r.ChainID, r.Block,
				fmt.Sprintf("%.0fms", r.LatencyMS), r.Endpoint)
		} else {
			fmt.Printf("%-8s %-10s %-12s %-10s %s  (%s)\n", "DOWN", "-", "-",
				fmt.Sprintf("%.0fms", r.LatencyMS), r.Endpoint, r.Error)
		}
	}
}

func main() {
	asJSON := flag.Bool("json", false, "output JSON instead of a table")
	timeout := flag.Duration("timeout", 5*time.Second, "per-endpoint timeout")
	file := flag.String("file", "", "read endpoints from file, one per line (# = comment)")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: rpc-health-checker [--json] [--timeout 5s] [--file endpoints.txt] <url> [url...]\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	endpoints := flag.Args()
	if *file != "" {
		data, err := os.ReadFile(*file)
		if err != nil {
			fmt.Fprintln(os.Stderr, "cannot read file:", err)
			os.Exit(2)
		}
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if line != "" && !strings.HasPrefix(line, "#") {
				endpoints = append(endpoints, line)
			}
		}
	}
	if len(endpoints) == 0 {
		flag.Usage()
		os.Exit(2)
	}

	results := checkAll(endpoints, *timeout)
	if *asJSON {
		out, _ := json.MarshalIndent(results, "", "  ")
		fmt.Println(string(out))
	} else {
		printTable(results)
	}
	for _, r := range results {
		if r.Up {
			return
		}
	}
	os.Exit(1) // every endpoint down
}

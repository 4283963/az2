package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

type TestConfig struct {
	URL           string
	Concurrency   int
	Duration      time.Duration
	QPS           int
}

type DeclareRequest struct {
	DeclarationNo     string `json:"declarationNo"`
	PackageNo         string `json:"packageNo"`
	EcommercePlatform string `json:"ecommercePlatform"`
	LogisticsCompany  string `json:"logisticsCompany"`
	RecipientName     string `json:"recipientName"`
	RecipientPhone    string `json:"recipientPhone"`
	RecipientIDCard   string `json:"recipientIdCard"`
	RecipientAddress  string `json:"recipientAddress"`
	CustomsPort       string `json:"customsPort"`
	Items             []Item `json:"items"`
}

type Item struct {
	HSCode        string  `json:"hsCode"`
	ItemName      string  `json:"itemName"`
	Quantity      int     `json:"quantity"`
	UnitPrice     float64 `json:"unitPrice"`
	Currency      string  `json:"currency"`
	OriginCountry string  `json:"originCountry"`
	Weight        float64 `json:"weight"`
}

type Metrics struct {
	totalRequests int64
	successCount  int64
	failCount     int64
	totalLatency  int64
	minLatency    int64
	maxLatency    int64
}

func main() {
	url := flag.String("url", "http://localhost:8080/api/v1/declare", "Target URL")
	concurrency := flag.Int("c", 100, "Concurrency level")
	duration := flag.Duration("d", 60*time.Second, "Test duration")
	qps := flag.Int("qps", 800, "Target QPS")
	flag.Parse()

	config := TestConfig{
		URL:         *url,
		Concurrency: *concurrency,
		Duration:    *duration,
		QPS:         *qps,
	}

	fmt.Printf("Starting stress test...\n")
	fmt.Printf("URL: %s\n", config.URL)
	fmt.Printf("Concurrency: %d\n", config.Concurrency)
	fmt.Printf("Duration: %v\n", config.Duration)
	fmt.Printf("Target QPS: %d\n", config.QPS)
	fmt.Println("========================================")

	runStressTest(config)
}

func runStressTest(cfg TestConfig) {
	var metrics Metrics
	metrics.minLatency = 1<<63 - 1

	httpClient := &http.Client{
		Transport: &http.Transport{
			MaxIdleConns:        cfg.Concurrency * 2,
			MaxIdleConnsPerHost: cfg.Concurrency,
			IdleConnTimeout:     90 * time.Second,
			DisableKeepAlives:   false,
		},
		Timeout: 30 * time.Second,
	}

	var wg sync.WaitGroup
	stopChan := make(chan struct{})
	ticker := time.NewTicker(time.Second)

	interval := time.Second / time.Duration(cfg.QPS)
	if interval < time.Microsecond {
		interval = time.Microsecond
	}

	go func() {
		time.Sleep(cfg.Duration)
		close(stopChan)
		ticker.Stop()
	}()

	go func() {
		for range ticker.C {
			printMetrics(&metrics)
		}
	}()

	requestChan := make(chan struct{}, cfg.Concurrency)

	counter := int64(0)
	for {
		select {
		case <-stopChan:
			close(requestChan)
			wg.Wait()
			fmt.Println("\n========================================")
			fmt.Println("Test completed! Final Results:")
			printFinalMetrics(&metrics, cfg.Duration)
			return
		default:
			requestChan <- struct{}{}
			wg.Add(1)
			go func(reqNum int64) {
				defer wg.Done()
				defer func() { <-requestChan }()

				sendRequest(httpClient, cfg.URL, reqNum, &metrics)
			}(atomic.AddInt64(&counter, 1))

			time.Sleep(interval)
		}
	}
}

func sendRequest(client *http.Client, url string, reqNum int64, metrics *Metrics) {
	startTime := time.Now()

	payload := generatePayload(reqNum)
	body, _ := json.Marshal(payload)

	req, err := http.NewRequest("POST", url, bytes.NewBuffer(body))
	if err != nil {
		atomic.AddInt64(&metrics.failCount, 1)
		log.Printf("Request %d failed to create: %v", reqNum, err)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connection", "keep-alive")

	resp, err := client.Do(req)
	latency := time.Since(startTime).Milliseconds()

	atomic.AddInt64(&metrics.totalRequests, 1)
	atomic.AddInt64(&metrics.totalLatency, latency)

	if latency < atomic.LoadInt64(&metrics.minLatency) {
		atomic.StoreInt64(&metrics.minLatency, latency)
	}
	if latency > atomic.LoadInt64(&metrics.maxLatency) {
		atomic.StoreInt64(&metrics.maxLatency, latency)
	}

	if err != nil {
		atomic.AddInt64(&metrics.failCount, 1)
		if reqNum%100 == 0 {
			log.Printf("Request %d failed: %v", reqNum, err)
		}
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusCreated {
		atomic.AddInt64(&metrics.successCount, 1)
	} else {
		atomic.AddInt64(&metrics.failCount, 1)
		if reqNum%100 == 0 {
			log.Printf("Request %d returned status: %d", reqNum, resp.StatusCode)
		}
	}
}

func generatePayload(reqNum int64) DeclareRequest {
	ts := time.Now().UnixNano()
	return DeclareRequest{
		DeclarationNo:     fmt.Sprintf("STRESS%d_%d", reqNum, ts),
		PackageNo:         fmt.Sprintf("PKG%d_%d", reqNum, ts),
		EcommercePlatform: "STRESS_TEST",
		LogisticsCompany:  "STRESS_LOGISTICS",
		RecipientName:     "测试用户",
		RecipientPhone:    "13800138000",
		RecipientIDCard:   "110101199001011234",
		RecipientAddress:  "北京市朝阳区测试地址",
		CustomsPort:       "SHANGHAI",
		Items: []Item{
			{
				HSCode:        "85171210",
				ItemName:      "压力测试商品",
				Quantity:      1,
				UnitPrice:     1000.00,
				Currency:      "CNY",
				OriginCountry: "CN",
				Weight:        0.5,
			},
		},
	}
}

func printMetrics(metrics *Metrics) {
	total := atomic.LoadInt64(&metrics.totalRequests)
	success := atomic.LoadInt64(&metrics.successCount)
	fail := atomic.LoadInt64(&metrics.failCount)
	totalLat := atomic.LoadInt64(&metrics.totalLatency)
	minLat := atomic.LoadInt64(&metrics.minLatency)
	maxLat := atomic.LoadInt64(&metrics.maxLatency)

	avgLat := int64(0)
	if total > 0 {
		avgLat = totalLat / total
	}

	successRate := float64(0)
	if total > 0 {
		successRate = float64(success) / float64(total) * 100
	}

	fmt.Printf("\rTotal: %d | Success: %d | Fail: %d | SuccessRate: %.2f%% | AvgLat: %dms | MinLat: %dms | MaxLat: %dms",
		total, success, fail, successRate, avgLat, minLat, maxLat)
}

func printFinalMetrics(metrics *Metrics, duration time.Duration) {
	total := atomic.LoadInt64(&metrics.totalRequests)
	success := atomic.LoadInt64(&metrics.successCount)
	fail := atomic.LoadInt64(&metrics.failCount)
	totalLat := atomic.LoadInt64(&metrics.totalLatency)
	minLat := atomic.LoadInt64(&metrics.minLatency)
	maxLat := atomic.LoadInt64(&metrics.maxLatency)

	avgLat := int64(0)
	if total > 0 {
		avgLat = totalLat / total
	}

	successRate := float64(0)
	if total > 0 {
		successRate = float64(success) / float64(total) * 100
	}

	actualQPS := float64(total) / duration.Seconds()

	fmt.Printf("Total Requests:      %d\n", total)
	fmt.Printf("Successful:          %d\n", success)
	fmt.Printf("Failed:              %d\n", fail)
	fmt.Printf("Success Rate:        %.2f%%\n", successRate)
	fmt.Printf("Actual QPS:          %.2f\n", actualQPS)
	fmt.Printf("Average Latency:     %dms\n", avgLat)
	fmt.Printf("Min Latency:         %dms\n", minLat)
	fmt.Printf("Max Latency:         %dms\n", maxLat)
	fmt.Printf("Test Duration:       %v\n", duration)
}

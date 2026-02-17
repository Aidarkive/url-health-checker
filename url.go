package main

import (
	"context"
	"crypto/tls"
	"encoding/csv"
	"fmt"
	"github.com/aafeher/go-sitemap-parser"
	"github.com/temoto/robotstxt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	workers    = 50 
	userAgent  = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"
	OutputFile = "scan_results.csv"
)

var globalClient *http.Client

func init() {
	t := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   5 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   5 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		TLSClientConfig:       &tls.Config{InsecureSkipVerify: false},
	}

	globalClient = &http.Client{
		Transport: t,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("redirect loop")
			}
			return nil
		},
	}
}

type HealthReport struct {
	URL         string
	Healthy     bool
	Issues      []string
	StatusCode  int
	LatencyDNS  time.Duration
	LatencyTTFB time.Duration
}

func main() {
	var targetUrl string
	fmt.Print("Enter target url (e.g. apple.com): ")
	fmt.Scan(&targetUrl)

	targetUrl = normalise(targetUrl)
	fmt.Printf("🎯 Target locked: %s\n", targetUrl)

	t0 := time.Now()

	// 1. Discovery Phase
	fmt.Println("🔍 Scanning sitemaps...")
	routes, err := discoverRoutes(targetUrl)
	if err != nil {
		log.Printf("Failed to get routes: %v", err)
	}
	
	if len(routes) == 0 {
		fmt.Println("⚠️  No routes found. Checking root only.")
		routes = []string{targetUrl}
	} else {
		fmt.Printf("📋 Found %d unique routes. Saving results to '%s'\n", len(routes), OutputFile)
	}

	// 2. Prepare CSV File
	file, err := os.Create(OutputFile)
	if err != nil {
		log.Fatal("Could not create CSV file:", err)
	}
	defer file.Close()

	writer := csv.NewWriter(file)
	defer writer.Flush()

	writer.Write([]string{"URL", "Status", "Healthy", "DNS_ms", "TTFB_ms", "Issues"})

	// 3. Worker Pool
	jobs := make(chan string, len(routes))
	results := make(chan HealthReport, len(routes))
	var wg sync.WaitGroup

	for w := 1; w <= workers; w++ {
		wg.Add(1)
		go worker(jobs, results, &wg)
	}

	for _, route := range routes {
		jobs <- route
	}
	close(jobs)

	go func() {
		wg.Wait()
		close(results)
	}()

	// 4. Process Results
	var success, fails int
	processed := 0
	total := len(routes)

	for report := range results {
		processed++
		fmt.Printf("\r⏳ Progress: %d / %d (%d%%)", processed, total, (processed*100)/total)

		issueStr := ""
		if len(report.Issues) > 0 {
			issueStr = strings.Join(report.Issues, "; ")
		}

		writer.Write([]string{
			report.URL,
			strconv.Itoa(report.StatusCode),
			strconv.FormatBool(report.Healthy),
			fmt.Sprintf("%d", report.LatencyDNS.Milliseconds()),
			fmt.Sprintf("%d", report.LatencyTTFB.Milliseconds()),
			issueStr,
		})

		if report.Healthy {
			success++
		} else {
			fails++
		}
	}

	fmt.Printf("\n\n--- Final Summary ---\n✅ Healthy: %d\n❌ Issues:  %d\n", success, fails)
	fmt.Printf("📂 Output: %s\n", OutputFile)
	fmt.Printf("⏱️  Total time: %v\n", time.Since(t0))
}

func discoverRoutes(target string) ([]string, error) {
	robotsURL := target + "/robots.txt"
	req, _ := http.NewRequest("GET", robotsURL, nil)
	req.Header.Set("User-Agent", userAgent)
	
	resp, err := globalClient.Do(req)
	var sitemaps []string

	if err == nil && resp.StatusCode == 200 {
		defer resp.Body.Close()
		robots, _ := robotstxt.FromResponse(resp)
		if robots != nil {
			sitemaps = robots.Sitemaps
		}
	}
	
	if len(sitemaps) == 0 {
		sitemaps = []string{target + "/sitemap.xml"}
	}

	var allRoutes []string
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 5)

	for _, smURL := range sitemaps {
		wg.Add(1)
		go func(url string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			parser := sitemap.New()
			parser.SetFetchTimeout(10)
			parser.SetUserAgent(userAgent)
			
			sm, err := parser.Parse(url, nil)
			if err == nil {
				found := sm.GetURLs()
				mu.Lock()
				for _, u := range found {
					allRoutes = append(allRoutes, u.Loc)
				}
				mu.Unlock()
			}
		}(smURL)
	}
	wg.Wait()
	return unique(allRoutes), nil
}

func performHealth(target string) HealthReport {
	report := HealthReport{URL: target, Healthy: true}
	u, err := url.Parse(target)
	if err != nil {
		report.Healthy = false; report.Issues = append(report.Issues, "Invalid URL")
		return report
	}

	var dnsStart, dnsDone, wroteRequest, gotFirstByte time.Time
	var ttfbOnce sync.Once

	trace := &httptrace.ClientTrace{
		DNSStart: func(_ httptrace.DNSStartInfo) { dnsStart = time.Now() },
		DNSDone:  func(_ httptrace.DNSDoneInfo) { dnsDone = time.Now() },
		WroteRequest: func(_ httptrace.WroteRequestInfo) {
			ttfbOnce.Do(func() { wroteRequest = time.Now() })
		},
		GotFirstResponseByte: func() {
			if gotFirstByte.IsZero() { gotFirstByte = time.Now() }
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	req, _ := http.NewRequestWithContext(ctx, "GET", target, nil)
	req = req.WithContext(httptrace.WithClientTrace(req.Context(), trace))
	req.Header.Set("User-Agent", userAgent)

	start := time.Now()
	resp, err := globalClient.Do(req)

	if err != nil {
		report.Healthy = false
		if strings.Contains(err.Error(), "redirect loop") {
			report.Issues = append(report.Issues, "Redirect Loop")
		} else {
			report.Issues = append(report.Issues, "Conn Failed")
		}
		return report
	}

	io.CopyN(io.Discard, resp.Body, 4096)
	resp.Body.Close()

	if !dnsStart.IsZero() && !dnsDone.IsZero() {
		report.LatencyDNS = dnsDone.Sub(dnsStart)
	}
	if !wroteRequest.IsZero() && !gotFirstByte.IsZero() {
		report.LatencyTTFB = gotFirstByte.Sub(wroteRequest)
	} else if !gotFirstByte.IsZero() {
		report.LatencyTTFB = gotFirstByte.Sub(start)
	}

	report.StatusCode = resp.StatusCode
	if resp.StatusCode >= 400 {
		report.Healthy = false
		report.Issues = append(report.Issues, fmt.Sprintf("Status %d", resp.StatusCode))
	}

	if resp.TLS != nil && resp.TLS.Version < tls.VersionTLS12 {
		report.Healthy = false
		report.Issues = append(report.Issues, "Weak TLS")
	} else if u.Scheme == "https" && resp.TLS == nil {
		report.Healthy = false
		report.Issues = append(report.Issues, "No TLS")
	}

	if report.LatencyTTFB > 1000*time.Millisecond {
		report.Issues = append(report.Issues, "Slow TTFB")
	}

	return report
}

func worker(jobs <-chan string, results chan<- HealthReport, wg *sync.WaitGroup) {
	defer wg.Done()
	for urlStr := range jobs {
		results <- performHealth(urlStr)
	}
}


func normalise(target string) string {
	target = strings.TrimSpace(target)
	if !strings.HasPrefix(target, "http://") && !strings.HasPrefix(target, "https://") {
		return "https://" + target
	}
	return target
}

func unique(slice []string) []string {
	keys := make(map[string]bool)
	list := []string{}
	for _, entry := range slice {
		if _, value := keys[entry]; !value {
			keys[entry] = true
			list = append(list, entry)
		}
	}
	return list
}
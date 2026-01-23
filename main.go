package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	printixApiBaseUrl = "https://api.printix.net/cloudprint"
	printixTokenUrl   = "https://auth.printix.net/oauth/token"
)

var (
	printixClientID      string
	printixClientSecret  string
	printixTenantID      string
	printixPrinterID     string
	printixQueueID       string
	printixQueueMap      map[string]printixQueueConfig
	printixSubmitDefault submitOptions
)

type submitOptions map[string]any

type printixQueueConfig struct {
	PrinterID string        `json:"printer_id"`
	QueueID   string        `json:"queue_id"`
	Submit    submitOptions `json:"submit"`
}

type printixTokenResponse struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int    `json:"expires_in"`
}

type printixSubmitResponse struct {
	Links struct {
		UploadCompleted struct {
			Href string `json:"href"`
		} `json:"uploadCompleted"`
	} `json:"_links"`
	Success     bool   `json:"success"`
	Message     string `json:"message"`
	UploadLinks []struct {
		URL     string            `json:"url"`
		Headers map[string]string `json:"headers"`
	} `json:"uploadLinks"`
}

var titleSanitizer = regexp.MustCompile(`[^a-zA-Z0-9 _\-\.]`)

type lpdJob struct {
	Host string
	Que  string
	Job  int
	Data []byte
}

type lpdServer struct {
	ln  net.Listener
	Job chan lpdJob
}

func newLPDServer(address string) (*lpdServer, error) {
	ln, err := net.Listen("tcp", address)
	if err != nil {
		return nil, err
	}
	s := &lpdServer{ln: ln, Job: make(chan lpdJob, 10)}
	go s.acceptLoop()
	return s, nil
}

func (s *lpdServer) acceptLoop() {
	for {
		c, err := s.ln.Accept()
		if err != nil {
			close(s.Job)
			return
		}
		log.Printf("LPD: connection from %s", c.RemoteAddr().String())
		go s.handleConn(c)
	}
}

func (s *lpdServer) Close() error {
	return s.ln.Close()
}

func (s *lpdServer) handleConn(c net.Conn) {
	defer c.Close()
	r := bufio.NewReader(c)

	cmd, err := r.ReadByte()
	if err != nil {
		return
	}

	log.Printf("LPD: cmd=0x%02x from %s", cmd, c.RemoteAddr().String())

	switch cmd {
	case 0x01:
		_, _ = readUntilLF(r)
		_, _ = c.Write([]byte{0x00})
		return
	case 0x02:
		s.handleReceiveJob(c, r)
		return
	case 0x03, 0x04:
		q, _ := readUntilLF(r)
		log.Printf("LPD: status request cmd=0x%02x queue=%q", cmd, q)
		_, _ = c.Write([]byte("Queue ready\n"))
		return
	default:
		log.Printf("LPD: unsupported cmd=0x%02x - closing", cmd)
		return
	}
}

func (s *lpdServer) handleReceiveJob(c net.Conn, r *bufio.Reader) {
	queue, err := readUntilLF(r)
	if err != nil {
		return
	}
	log.Printf("LPD: receive job start queue=%q", queue)
	_, _ = c.Write([]byte{0x00})
	_ = c.SetReadDeadline(time.Now().Add(2 * time.Minute))

	job := lpdJob{Host: strings.Split(c.RemoteAddr().String(), ":")[0], Que: queue}

	for {
		subCmd, err := r.ReadByte()
		if err != nil {
			return
		}

		switch subCmd {
		case 0x01:
			_, _ = c.Write([]byte{0x00})
			return
		case 0x02:
			if err := readControlFile(c, r, &job); err != nil {
				log.Printf("LPD: control file error: %v", err)
				return
			}
		case 0x03:
			data, err := readDataFile(c, r)
			if err != nil {
				log.Printf("LPD: data file error: %v", err)
				return
			}
			job.Data = data
			log.Printf("LPD: job received queue=%q job=%d bytes=%d", job.Que, job.Job, len(job.Data))
			s.Job <- job
			return
		default:
			log.Printf("LPD: unsupported subcmd=0x%02x - closing", subCmd)
			return
		}
	}
}

func readUntilLF(r *bufio.Reader) (string, error) {
	b, err := r.ReadBytes(0x0A)
	if err != nil {
		return "", err
	}
	if len(b) > 0 && b[len(b)-1] == 0x0A {
		b = b[:len(b)-1]
	}
	return string(b), nil
}

func readCountUntilSpace(r *bufio.Reader) (int, error) {
	b, err := r.ReadBytes(0x20)
	if err != nil {
		return 0, err
	}
	if len(b) > 0 && b[len(b)-1] == 0x20 {
		b = b[:len(b)-1]
	}
	if len(b) == 0 {
		return 0, errors.New("missing count")
	}
	count, err := strconv.Atoi(string(b))
	if err != nil {
		return 0, err
	}
	return count, nil
}

func readControlFile(c net.Conn, r *bufio.Reader, job *lpdJob) error {
	count, err := readCountUntilSpace(r)
	if err != nil {
		return err
	}
	name, err := readUntilLF(r)
	if err != nil {
		return err
	}
	log.Printf("LPD: control file header name=%q count=%d", name, count)

	// ACK the header before reading payload (Windows LPR expects this)
	_, _ = c.Write([]byte{0x00})

	buf := make([]byte, count)
	if _, err := io.ReadFull(r, buf); err != nil {
		return err
	}
	term, err := r.ReadByte()
	if err != nil {
		return err
	}
	if term != 0x00 {
		return errors.New("missing control file terminator")
	}
	if count >= 6 {
		if string(buf[0:3]) == "cfA" {
			if n, err := strconv.Atoi(string(buf[3:6])); err == nil {
				job.Job = n
			}
		}
	}
	// ACK payload received
	_, _ = c.Write([]byte{0x00})
	return nil
}

func readDataFile(c net.Conn, r *bufio.Reader) ([]byte, error) {
	count, err := readCountUntilSpace(r)
	if err != nil {
		return nil, err
	}
	name, err := readUntilLF(r)
	if err != nil {
		return nil, err
	}
	log.Printf("LPD: data file header name=%q count=%d", name, count)

	// ACK the header before reading payload (Windows LPR expects this)
	_, _ = c.Write([]byte{0x00})

	// If Windows doesn't know the job size it may send a huge number.
	if count > 100000000 {
		log.Printf("LPD: data file count looks invalid (%d), reading until EOF", count)
		b, err := io.ReadAll(r)
		if err != nil {
			return nil, err
		}
		// ACK payload received (best effort)
		_, _ = c.Write([]byte{0x00})
		return b, nil
	}

	data := make([]byte, count)
	if _, err := io.ReadFull(r, data); err != nil {
		return nil, err
	}
	term, err := r.ReadByte()
	if err != nil {
		return nil, err
	}
	if term != 0x00 {
		return nil, errors.New("missing terminator")
	}
	// ACK payload received
	_, _ = c.Write([]byte{0x00})
	return data, nil
}

func loadDotEnvFromExeDir() error {
	exePath, err := os.Executable()
	if err != nil {
		return err
	}

	envPath := filepath.Join(filepath.Dir(exePath), ".env")
	return loadDotEnvFromPath(envPath)
}

func loadDotEnvFromPath(envPath string) error {
	f, err := os.Open(envPath)
	if err != nil {
		return err
	}
	defer f.Close()

	s := bufio.NewScanner(f)
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		v = strings.Trim(v, "\"'")
		if k == "" {
			continue
		}
		_ = os.Setenv(k, v)
	}

	if err := s.Err(); err != nil {
		return err
	}

	return nil
}

type tokenCache struct {
	mu      sync.Mutex
	token   string
	expires time.Time
}

var (
	httpClient   = &http.Client{Timeout: 30 * time.Second}
	printixToken tokenCache
)

func main() {
	isService, err := isWindowsService()
	if err == nil && isService {
		_ = runAsService()
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := runRelay(ctx, false); err != nil {
		log.Fatal(err)
	}
}

func setupFileLogging() error {
	exePath, err := os.Executable()
	if err != nil {
		return err
	}
	logPath := filepath.Join(filepath.Dir(exePath), "printix-relay.log")
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	log.SetOutput(f)
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)
	return nil
}

func runRelay(ctx context.Context, serviceMode bool) error {
	loaded := false
	if err := loadDotEnvFromPath(".env"); err == nil {
		loaded = true
	}
	if !loaded {
		if err := loadDotEnvFromExeDir(); err == nil {
			loaded = true
		}
	}
	if loaded {
		log.Printf("ENV: loaded .env")
	} else {
		log.Printf("ENV: no .env loaded")
	}

	printixClientID = os.Getenv("PRINTIX_CLIENT_ID")
	printixClientSecret = os.Getenv("PRINTIX_CLIENT_SECRET")
	printixTenantID = os.Getenv("PRINTIX_TENANT_ID")
	printixPrinterID = os.Getenv("PRINTIX_PRINTER_ID")
	printixQueueID = os.Getenv("PRINTIX_QUEUE_ID")
	printixQueueMap = nil
	printixSubmitDefault = nil
	if v := strings.TrimSpace(os.Getenv("PRINTIX_SUBMIT_DEFAULT_JSON")); v != "" {
		var m submitOptions
		if err := json.Unmarshal([]byte(v), &m); err != nil {
			return fmt.Errorf("PRINTIX_SUBMIT_DEFAULT_JSON ungültig: %w", err)
		}
		printixSubmitDefault = m
	}
	if v := strings.TrimSpace(os.Getenv("PRINTIX_QUEUE_MAP_JSON")); v != "" {
		var m map[string]printixQueueConfig
		if err := json.Unmarshal([]byte(v), &m); err != nil {
			return fmt.Errorf("PRINTIX_QUEUE_MAP_JSON ungültig: %w", err)
		}
		printixQueueMap = make(map[string]printixQueueConfig, len(m))
		for k, cfg := range m {
			printixQueueMap[normalizeQueueName(k)] = cfg
		}
	}

	log.Printf("CFG: tenant_id=%q printer_id=%q queue_id=%q client_id_set=%t client_secret_set=%t", printixTenantID, printixPrinterID, printixQueueID, printixClientID != "", printixClientSecret != "")

	if printixClientID == "" || printixClientSecret == "" {
		return errors.New("PRINTIX_CLIENT_ID / PRINTIX_CLIENT_SECRET fehlen")
	}
	if printixTenantID == "" || printixPrinterID == "" || printixQueueID == "" {
		return errors.New("PRINTIX_TENANT_ID / PRINTIX_PRINTER_ID / PRINTIX_QUEUE_ID fehlen")
	}

	server, err := newLPDServer("0.0.0.0:515")
	if err != nil {
		return fmt.Errorf("LPD Server Fehler: %w", err)
	}
	defer server.Close()

	if !serviceMode {
		fmt.Println("Printix Relay aktiv auf Port 515...")
	}
	log.Printf("RELAY: listening on 0.0.0.0:515")

	// Shutdown watcher
	go func() {
		<-ctx.Done()
		_ = server.Close()
	}()

	for {
		select {
		case <-ctx.Done():
			return nil
		case job, ok := <-server.Job:
			if !ok {
				return nil
			}
			nq := normalizeQueueName(job.Que)
			printerID, queueID, submit := resolvePrintixTarget(nq)
			log.Printf("Job erhalten (host=%s queue=%s->%s job=%d, %d bytes). Sende an Printix (printer_id=%s queue_id=%s)...", job.Host, job.Que, nq, job.Job, len(job.Data), printerID, queueID)
			err = sendToPrintix(job.Data, job.Job, printerID, queueID, submit)
			if err != nil {
				log.Printf("Printix API Fehler: %v", err)
			} else {
				log.Println("Erfolgreich an Printix übermittelt.")
			}
		}
	}
}

func normalizeQueueName(q string) string {
	q = strings.TrimSpace(q)
	q = strings.ToLower(q)
	q = strings.Join(strings.Fields(q), " ")
	return q
}

func resolvePrintixTarget(normalizedQueue string) (printerID string, queueID string, submit submitOptions) {
	printerID = printixPrinterID
	queueID = printixQueueID
	submit = mergeSubmitOptions(printixSubmitDefault, nil)
	if normalizedQueue == "" || printixQueueMap == nil {
		return printerID, queueID, submit
	}
	cfg, ok := printixQueueMap[normalizedQueue]
	if !ok {
		return printerID, queueID, submit
	}
	if cfg.PrinterID != "" {
		printerID = cfg.PrinterID
	}
	if cfg.QueueID != "" {
		queueID = cfg.QueueID
	}
	submit = mergeSubmitOptions(printixSubmitDefault, cfg.Submit)
	return printerID, queueID, submit
}

func mergeSubmitOptions(base submitOptions, override submitOptions) submitOptions {
	if base == nil && override == nil {
		return nil
	}
	out := submitOptions{}
	for k, v := range base {
		out[k] = v
	}
	for k, v := range override {
		out[k] = v
	}
	return out
}

func sendToPrintix(pdfData []byte, jobID int, printerID string, queueID string, submit submitOptions) error {
	token, err := getPrintixAccessToken()
	if err != nil {
		return err
	}

	title := fmt.Sprintf("PxPrint %d", jobID)
	title = titleSanitizer.ReplaceAllString(title, "")

	submitURL := fmt.Sprintf("%s/tenants/%s/printers/%s/queues/%s/submit", printixApiBaseUrl, url.PathEscape(printixTenantID), url.PathEscape(printerID), url.PathEscape(queueID))
	if submit == nil {
		submit = submitOptions{}
	}
	if _, ok := submit["color"]; !ok {
		submit["color"] = false
	}
	if _, ok := submit["duplex"]; !ok {
		submit["duplex"] = "NONE"
	}
	if _, ok := submit["page_orientation"]; !ok {
		submit["page_orientation"] = "AUTO"
	}
	if _, ok := submit["copies"]; !ok {
		submit["copies"] = 1
	}
	if _, ok := submit["media_size"]; !ok {
		submit["media_size"] = "A4"
	}
	if _, ok := submit["scaling"]; !ok {
		submit["scaling"] = "NOSCALE"
	}
	body, err := json.Marshal(submit)
	if err != nil {
		return err
	}
	log.Printf("PRINTIX: submit start title=%q bytes=%d", title, len(pdfData))
	submitReq, err := http.NewRequest("POST", submitURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	q := submitReq.URL.Query()
	q.Set("title", title)
	q.Set("releaseImmediately", "true")
	submitReq.URL.RawQuery = q.Encode()

	submitReq.Header.Set("Authorization", "Bearer "+token)
	submitReq.Header.Set("Content-Type", "application/json")
	submitReq.Header.Set("Accept", "application/json")
	submitReq.Header.Set("version", "1.1")

	submitResp, err := httpClient.Do(submitReq)
	if err != nil {
		return err
	}
	defer submitResp.Body.Close()
	log.Printf("PRINTIX: submit response status=%s", submitResp.Status)

	if submitResp.StatusCode < 200 || submitResp.StatusCode >= 300 {
		b, _ := io.ReadAll(submitResp.Body)
		return fmt.Errorf("submit error: %s: %s", submitResp.Status, string(b))
	}

	var sr printixSubmitResponse
	if err := json.NewDecoder(submitResp.Body).Decode(&sr); err != nil {
		return err
	}
	log.Printf("PRINTIX: submit parsed success=%t uploadLinks=%d", sr.Success, len(sr.UploadLinks))
	if !sr.Success {
		return fmt.Errorf("submit failed: %s", sr.Message)
	}
	if len(sr.UploadLinks) < 1 || sr.UploadLinks[0].URL == "" {
		return fmt.Errorf("submit response missing uploadLinks[0].url")
	}
	if sr.Links.UploadCompleted.Href == "" {
		return fmt.Errorf("submit response missing _links.uploadCompleted.href")
	}

	putReq, err := http.NewRequest("PUT", sr.UploadLinks[0].URL, bytes.NewReader(pdfData))
	if err != nil {
		return err
	}
	for hk, hv := range sr.UploadLinks[0].Headers {
		putReq.Header.Set(hk, hv)
	}
	putReq.Header.Set("Content-Type", "application/pdf")

	putResp, err := httpClient.Do(putReq)
	if err != nil {
		return err
	}
	defer putResp.Body.Close()
	log.Printf("PRINTIX: upload response status=%s", putResp.Status)
	if putResp.StatusCode < 200 || putResp.StatusCode >= 300 {
		b, _ := io.ReadAll(putResp.Body)
		return fmt.Errorf("upload error: %s: %s", putResp.Status, string(b))
	}

	completeReq, err := http.NewRequest("POST", sr.Links.UploadCompleted.Href, nil)
	if err != nil {
		return err
	}
	completeReq.Header.Set("Authorization", "Bearer "+token)
	completeReq.Header.Set("Accept", "application/json")

	completeResp, err := httpClient.Do(completeReq)
	if err != nil {
		return err
	}
	defer completeResp.Body.Close()
	log.Printf("PRINTIX: completeUpload response status=%s", completeResp.Status)
	if completeResp.StatusCode < 200 || completeResp.StatusCode >= 300 {
		b, _ := io.ReadAll(completeResp.Body)
		return fmt.Errorf("completeUpload error: %s: %s", completeResp.Status, string(b))
	}

	return nil
}

func getPrintixAccessToken() (string, error) {
	printixToken.mu.Lock()
	defer printixToken.mu.Unlock()

	if printixToken.token != "" && time.Now().Before(printixToken.expires) {
		return printixToken.token, nil
	}
	log.Printf("PRINTIX: requesting new access token")

	form := url.Values{}
	form.Set("grant_type", "client_credentials")
	form.Set("client_id", printixClientID)
	form.Set("client_secret", printixClientSecret)

	req, err := http.NewRequest("POST", printixTokenUrl, bytes.NewBufferString(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	log.Printf("PRINTIX: token response status=%s", resp.Status)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("token endpoint error: %s: %s", resp.Status, string(b))
	}

	var tr printixTokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&tr); err != nil {
		return "", err
	}
	if tr.AccessToken == "" {
		return "", fmt.Errorf("token endpoint response missing access_token")
	}

	printixToken.token = tr.AccessToken
	expiresIn := time.Duration(tr.ExpiresIn) * time.Second
	if expiresIn <= 0 {
		expiresIn = time.Hour
	}
	printixToken.expires = time.Now().Add(expiresIn - 30*time.Second)

	return printixToken.token, nil
}

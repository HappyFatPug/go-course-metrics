package agent

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/HappyFatPug/go-course-metrics/internal/config"
	models "github.com/HappyFatPug/go-course-metrics/internal/model"
	"github.com/HappyFatPug/go-course-metrics/pkg/compress"
	"github.com/HappyFatPug/go-course-metrics/pkg/crypt"
)

type Client struct {
	c          *http.Client
	scheme     string
	host       string
	port       uint
	logger     *slog.Logger
	useGzip    bool
	maxRetries int
	baseDelay  time.Duration
	secretKey  string
}

func NewClient(config *config.AgentClientConfig, logger *slog.Logger) *Client {
	return &Client{
		scheme: config.Scheme,
		host:   config.NetAddr.Host,
		port:   uint(config.NetAddr.Port),
		c: &http.Client{
			Timeout: 1 * time.Second,
		},
		logger:     logger,
		useGzip:    config.UseGzip,
		maxRetries: 3,
		baseDelay:  1 * time.Second,
		secretKey:  config.SecretKey,
	}
}

func (client *Client) postMetricsPlural(ctx context.Context, metrics []models.Metrics) error {
	endpoint := fmt.Sprintf("%s://%s:%d/updates/", client.scheme, client.host, client.port)

	body, err := json.Marshal(metrics)
	if err != nil {
		return err
	}

	var req *http.Request

	if client.useGzip {
		cBody, err := compress.Compress(body)

		if err != nil {
			return err
		}

		req, err = http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(cBody))
		if err != nil {
			return err
		}

		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Content-Encoding", "gzip")
		req.Header.Set("Accept-Encoding", "gzip")

	} else {
		req, err = http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
	}

	if err = client.signBody(req, body); err != nil {
		return err
	}

	resp, err := client.callRetry(ctx, req)
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%d code received", resp.StatusCode)
	}

	defer resp.Body.Close()
	return nil
}

func (client *Client) postMetrics(ctx context.Context, m *models.Metrics) (*models.Metrics, error) {
	endpoint := fmt.Sprintf("%s://%s:%d/update/", client.scheme, client.host, client.port)

	body, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}

	var req *http.Request

	if client.useGzip {
		cBody, err := compress.Compress(body)

		if err != nil {
			return nil, err
		}

		req, err = http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(cBody))
		if err != nil {
			return nil, err
		}

		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Content-Encoding", "gzip")
		req.Header.Set("Accept-Encoding", "gzip")

	} else {
		req, err = http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
	}

	if err = client.signBody(req, body); err != nil {
		return nil, err
	}

	resp, err := client.callRetry(ctx, req)

	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, err
	}
	client.logger.Debug("Metrics sent", slog.String("ID", m.ID), slog.Int("code", resp.StatusCode))

	defer resp.Body.Close()
	var respBody []byte
	if resp.Header.Get("Content-Encoding") == "gzip" {
		respBody, err = compress.Decompress(resp.Body)
		if err != nil {
			return nil, err
		}
	} else {
		respBody, err = io.ReadAll(resp.Body)
		if err != nil {
			return nil, err
		}
	}

	var respM models.Metrics
	err = json.Unmarshal(respBody, &respM)
	if err != nil {
		return nil, err
	}
	return &respM, nil
}

func (client *Client) callRetry(ctx context.Context, req *http.Request) (*http.Response, error) {
	classifier := NewAgentClientErrorClassifier()
	var lastErr error

	for retry := 0; retry <= client.maxRetries; retry++ {
		resp, err := client.c.Do(req)
		if err == nil {
			return resp, nil
		}
		lastErr = err

		if classifier.Classify(err) == NonRetriable || client.maxRetries == 0 {
			return nil, err
		} else {
			delay := client.baseDelay * time.Duration(1+2*retry)
			client.logger.Warn("http request error",
				slog.String("msg", err.Error()),
				slog.String("url", req.URL.String()),
				slog.String("retry_delay", delay.String()))

			nBody, getBodyErr := req.GetBody()
			if getBodyErr != nil {
				return nil, getBodyErr
			}
			req.Body = nBody

			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return nil, ctx.Err()
			case <-timer.C:
			}
		}
	}

	client.logger.Warn("max retries reached",
		slog.String("url", req.URL.String()),
		slog.String("msg", lastErr.Error()))
	return nil, lastErr
}

func (client *Client) signBody(req *http.Request, body []byte) error {
	if client.secretKey != "" {
		sign, err := crypt.GetSign(client.secretKey, body)
		if err != nil {
			return err
		}
		req.Header.Add("HashSHA256", base64.StdEncoding.EncodeToString(sign))
	}
	return nil
}

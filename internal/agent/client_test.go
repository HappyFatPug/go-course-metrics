package agent

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"

	models "github.com/HappyFatPug/go-course-metrics/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPostMetrics(t *testing.T) {
	var gaugeValue = 0.11
	var counterValue float64 = 11

	testCases := []struct {
		name        string
		m           *models.Metrics
		wantURLPath string
		wantError   bool
	}{
		{
			name: "counter post",
			m: &models.Metrics{
				ID:    "test counter",
				MType: models.Counter,
				Value: &counterValue,
			},
			wantURLPath: "/update/",
			wantError:   false,
		},
		{
			name: "gauge post",
			m: &models.Metrics{
				ID:    "test gauge",
				MType: models.Gauge,
				Value: &gaugeValue,
			},
			wantURLPath: "/update/",
			wantError:   false,
		},
	}

	for _, test := range testCases {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Exactly(t, test.wantURLPath, r.URL.Path)

				dec := json.NewDecoder(r.Body)
				var requestMetric models.Metrics

				err := dec.Decode(&requestMetric)
				if test.wantError {
					assert.Error(t, err)
				} else {
					assert.NoError(t, err)
				}

				assert.Equal(t, test.m.ID, requestMetric.ID)
				assert.Equal(t, test.m.MType, requestMetric.MType)
				assert.Equal(t, *test.m.Value, *requestMetric.Value)

				w.Header().Set("content-type", "application/json")
				w.WriteHeader(http.StatusOK)
				enc := json.NewEncoder(w)
				err = enc.Encode(requestMetric)
				assert.NoError(t, err)
			}))
			defer server.Close()

			parsedTestURL, err := url.Parse(server.URL)
			require.NoError(t, err)

			port, err := strconv.ParseUint(parsedTestURL.Port(), 10, 64)
			require.NoError(t, err)

			client := Client{
				c:      server.Client(),
				scheme: parsedTestURL.Scheme,
				host:   parsedTestURL.Hostname(),
				port:   uint(port),
				logger: slog.Default(),
			}

			_, err = client.postMetrics(t.Context(), test.m)
			if test.wantError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestRetryAgent(t *testing.T) {
	testCases := []struct {
		name         string
		success      bool
		retries      int
		retryDelay   time.Duration
		clientTimout time.Duration
		successAfter int
	}{
		{
			name:    "ok",
			success: true,
		},
		{
			name:         "fail by timeout",
			success:      false,
			retries:      3,
			retryDelay:   10 * time.Millisecond,
			clientTimout: 5 * time.Millisecond,
		},
		{
			name:         "ok after retries",
			success:      false,
			retries:      10,
			retryDelay:   10 * time.Millisecond,
			clientTimout: 5 * time.Millisecond,
			successAfter: 3,
		},
	}

	for _, test := range testCases {
		t.Run(test.name, func(t *testing.T) {
			counter := 0
			var handler http.Handler
			if test.success {
				handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					counter++
				})
			} else if test.successAfter == 0 {
				handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					counter++
					<-r.Context().Done()
				})
			} else {
				handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					counter++
					if counter <= test.successAfter {
						<-r.Context().Done()
					}
				})
			}

			srv := httptest.NewServer(handler)

			client := &http.Client{
				Timeout: test.clientTimout,
			}

			parsedTestURL, err := url.Parse(srv.URL)
			require.NoError(t, err)

			port, err := strconv.ParseUint(parsedTestURL.Port(), 10, 64)
			require.NoError(t, err)

			agentClient := Client{
				c:          client,
				scheme:     parsedTestURL.Scheme,
				host:       parsedTestURL.Hostname(),
				port:       uint(port),
				logger:     slog.Default(),
				maxRetries: test.retries,
				baseDelay:  test.retryDelay,
			}

			request, err := http.NewRequest(http.MethodGet, srv.URL, bytes.NewReader(nil))
			assert.NoError(t, err)

			start := time.Now()
			resp, err := agentClient.callRetry(t.Context(), request)
			duration := time.Since(start)

			srv.Close()

			if resp != nil {
				defer resp.Body.Close()
			}

			if test.success {
				assert.NoError(t, err)
				assert.Equal(t, http.StatusOK, resp.StatusCode)

			} else if test.successAfter == 0 {
				minDuration := test.retryDelay * time.Duration(test.retries+(test.retries*(test.retries+1))/2)

				assert.ErrorIs(t, err, context.DeadlineExceeded)
				assert.Equal(t, test.retries+1, counter)
				assert.GreaterOrEqual(t, duration, minDuration)
			} else {
				minDuration := test.retryDelay * time.Duration(test.successAfter+(test.successAfter*(test.successAfter+1))/2)

				assert.NoError(t, err)
				assert.Equal(t, http.StatusOK, resp.StatusCode)
				assert.Equal(t, test.successAfter+1, counter)
				assert.GreaterOrEqual(t, duration, minDuration)
			}
		})
	}
}

func TestHashSign(t *testing.T) {
	testCases := []struct {
		name      string
		secretKey string
		clientKey string
		body      string
		success   bool
	}{
		{
			name:      "ok",
			secretKey: "secret",
			clientKey: "secret",
			body:      "test body",
			success:   true,
		},
		{
			name:      "fail",
			secretKey: "secret",
			clientKey: "othersecret",
			body:      "test body",
			success:   false,
		},
		{
			name: "ok, no hash",
			body: "test body",
		},
	}

	for _, test := range testCases {
		t.Run(test.name, func(t *testing.T) {
			agentClient := Client{
				logger:    slog.Default(),
				secretKey: test.clientKey,
			}

			request, err := http.NewRequest(http.MethodGet, "", bytes.NewReader([]byte(test.body)))
			assert.NoError(t, err)

			err = agentClient.signBody(request, []byte(test.body))
			require.NoError(t, err)

			sign := request.Header.Get("HashSHA256")
			if test.secretKey != "" {
				assert.True(t, sign != "")

				hexSign, err := base64.StdEncoding.DecodeString(sign)
				require.NoError(t, err)

				requestBody, err := io.ReadAll(request.Body)
				require.NoError(t, err)

				h := hmac.New(sha256.New, []byte(test.secretKey))
				h.Write(requestBody)
				calculated := h.Sum(nil)

				if test.success {
					assert.True(t, hmac.Equal(calculated, hexSign))

				} else {
					assert.False(t, hmac.Equal(calculated, hexSign))
				}

			} else {
				assert.True(t, sign == "")
			}
		})
	}
}

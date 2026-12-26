package middleware

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHMACMiddleware(t *testing.T) {
	cases := []struct {
		name       string
		clientKey  string
		serverKey  string
		clientBody []byte
		serverBody []byte
	}{
		{
			name:       "ok",
			clientKey:  "secret",
			serverKey:  "secret",
			clientBody: []byte("client body"),
			serverBody: []byte("server body"),
		},
		{
			name:       "different keys",
			clientKey:  "secret",
			serverKey:  "other secret",
			clientBody: []byte("client body"),
			serverBody: []byte("server body"),
		},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			handlerF := func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("content-type", "application/json")
				w.WriteHeader(http.StatusOK)
				_, err := w.Write(test.serverBody)
				require.NoError(t, err)
			}

			handler := HMACMiddleware(test.serverKey, slog.Default())(http.HandlerFunc(handlerF))
			srv := httptest.NewServer(handler)
			defer srv.Close()

			r, err := http.NewRequest("POST", srv.URL, bytes.NewReader(test.clientBody))
			require.NoError(t, err)

			h := hmac.New(sha256.New, []byte(test.clientKey))
			_, err = h.Write(test.clientBody)
			require.NoError(t, err)

			r.Header.Set("HashSHA256", base64.StdEncoding.EncodeToString(h.Sum(nil)))

			resp, err := srv.Client().Do(r)
			require.NoError(t, err)

			if test.clientKey == test.serverKey {
				assert.Equal(t, http.StatusOK, resp.StatusCode)

				serverSign := resp.Header.Get("HashSHA256")
				fmt.Println("serverSign", serverSign)
				assert.NotEqual(t, "", serverSign)

				serverSignHex, err := base64.StdEncoding.DecodeString(serverSign)
				assert.NoError(t, err)

				serverH := hmac.New(sha256.New, []byte(test.serverKey))
				bodyContent, err := io.ReadAll(resp.Body)
				require.NoError(t, err)

				defer resp.Body.Close()

				_, err = serverH.Write(bodyContent)
				require.NoError(t, err)

				assert.True(t, hmac.Equal(serverSignHex, serverH.Sum(nil)))
			} else {
				assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
			}
		})
	}
}

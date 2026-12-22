package middleware

import (
	"bytes"
	"encoding/base64"
	"io"
	"log/slog"
	"net/http"

	"github.com/HappyFatPug/go-course-metrics/pkg/crypt"
	"github.com/gorilla/mux"
)

type HMACResponseWriter struct {
	http.ResponseWriter
	statusCode int
	buf        bytes.Buffer
	h          *crypt.Hash
}

func (w *HMACResponseWriter) Write(data []byte) (int, error) {
	_, err := w.h.Write(data)
	if err != nil {
		return 0, err
	}
	return w.buf.Write(data)
}

func (w *HMACResponseWriter) WriteHeader(code int) {
	w.statusCode = code
}

func HMACMiddleware(secretKey string, logger *slog.Logger) mux.MiddlewareFunc {
	return func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

			if secretKey != "" {
				clientSign := r.Header.Get("HashSHA256")

				if clientSign == "" {
					logger.Debug("no required body sign provided")
					w.WriteHeader(http.StatusBadRequest)
					return
				}

				clientSignHex, err := base64.StdEncoding.DecodeString(clientSign)
				if err != nil {
					logger.Debug("client sign decode error", slog.String("msg", err.Error()))
					w.WriteHeader(http.StatusBadRequest)
					return
				}

				requestBody, err := io.ReadAll(r.Body)
				if err != nil {
					logger.Error("body read error", slog.String("msg", err.Error()))
					w.WriteHeader(http.StatusInternalServerError)
					return
				}

				ok, err := crypt.CheckSign(secretKey, requestBody, clientSignHex)
				if err != nil {
					logger.Error("check sign error", slog.String("msg", err.Error()))
					w.WriteHeader(http.StatusInternalServerError)
					return
				}

				if !ok {
					logger.Debug("invalid client sign", slog.String("got", clientSign))
					w.WriteHeader(http.StatusBadRequest)
					return
				}

				r.Body.Close()
				r.Body = io.NopCloser(bytes.NewBuffer(requestBody))

				hmacW := HMACResponseWriter{
					ResponseWriter: w,
					h:              crypt.NewHash(secretKey),
				}
				h.ServeHTTP(&hmacW, r)

				w.Header().Add("HashSHA256", base64.StdEncoding.EncodeToString(hmacW.h.Sum(nil)))
				w.WriteHeader(hmacW.statusCode)
				_, err = w.Write(hmacW.buf.Bytes())
				if err != nil {
					logger.Error("original writer write error", slog.String("msg", err.Error()))
					w.WriteHeader(http.StatusInternalServerError)
					return
				}

			} else {
				h.ServeHTTP(w, r)
			}
		})
	}
}

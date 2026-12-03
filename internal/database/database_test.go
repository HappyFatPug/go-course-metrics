package database

import (
	"log/slog"
	"syscall"
	"testing"
	"time"

	"github.com/HappyFatPug/go-course-metrics/internal/database/mock"
	"github.com/golang/mock/gomock"
	"github.com/stretchr/testify/assert"
)

func TestRetry(t *testing.T) {
	testCases := []struct {
		name         string
		dbConnOK     bool
		retries      int
		successAfter int
		retryDelay   time.Duration
	}{
		{
			name:     "ok",
			dbConnOK: true,
		},
		{
			name:       "db conn refused",
			dbConnOK:   false,
			retries:    3,
			retryDelay: 10 * time.Millisecond,
		},
		{
			name:         "ok after retries",
			dbConnOK:     false,
			retries:      100,
			retryDelay:   10 * time.Millisecond,
			successAfter: 3,
		},
	}

	for _, test := range testCases {
		t.Run(test.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			dbConn := mock.NewMockDBConnection(ctrl)

			if test.dbConnOK {
				dbConn.EXPECT().PingContext(gomock.Any()).Return(nil).Times(1)
			} else if test.successAfter == 0 {
				dbConn.EXPECT().PingContext(gomock.Any()).Return(syscall.ECONNREFUSED).Times(test.retries + 1)
			} else {
				first := dbConn.EXPECT().PingContext(gomock.Any()).Return(syscall.ECONNREFUSED).Times(test.successAfter)
				dbConn.EXPECT().PingContext(gomock.Any()).Return(nil).Times(1).After(first)
			}

			db := &DB{
				db:         dbConn,
				logger:     slog.Default(),
				maxRetries: test.retries,
				baseDelay:  test.retryDelay,
			}

			start := time.Now()
			err := db.PingContext(t.Context())
			duration := time.Since(start)

			if test.dbConnOK {
				assert.NoError(t, err)
			} else if test.successAfter == 0 {
				need_duration := test.retryDelay * time.Duration(test.retries+(test.retries*(test.retries+1))/2)

				assert.Error(t, err)
				assert.GreaterOrEqual(t, duration, need_duration)
			} else {
				need_duration := test.retryDelay * time.Duration(test.successAfter+(test.successAfter*(test.successAfter+1))/2)

				assert.NoError(t, err)
				assert.GreaterOrEqual(t, duration, need_duration)
			}
		})
	}
}

package repository

import (
	"slices"
	"testing"

	models "github.com/HappyFatPug/go-course-metrics/internal/model"
	"github.com/stretchr/testify/assert"
)

func TestInMemMetricsRepositorySave(t *testing.T) {
	var counterValue int64 = 444
	var gaugeValue = 445.33
	testCases := []struct {
		name      string
		m         *models.Metrics
		wantError bool
	}{
		{
			name:      "save counter ok",
			wantError: false,
			m:         &models.Metrics{ID: "1", MType: models.Counter, Delta: &counterValue},
		},
		{
			name:      "save gauge ok",
			wantError: false,
			m:         &models.Metrics{ID: "1", MType: models.Gauge, Value: &gaugeValue},
		},
		{
			name:      "wrong type",
			wantError: true,
			m:         &models.Metrics{ID: "1", MType: "unknown", Value: &gaugeValue},
		},
	}

	for _, test := range testCases {
		t.Run(test.name, func(t *testing.T) {
			repo := NewInMemMetricsRepository()

			if test.wantError {
				assert.Error(t, repo.SaveUpdate(t.Context(), test.m))
			} else {
				assert.NoError(t, repo.SaveUpdate(t.Context(), test.m))
			}
		})
	}
}

func TestInMemMetricsRepositoryFind(t *testing.T) {
	testCases := []struct {
		name     string
		mType    string
		mName    string
		wantFind bool
	}{
		{
			name:     "find ok",
			mType:    models.Counter,
			mName:    "testCounter",
			wantFind: true,
		},
		{
			name:     "find not ok",
			mType:    models.Gauge,
			mName:    "testCounter",
			wantFind: false,
		},
		{
			name:     "wrong type",
			mType:    "wrongType",
			mName:    "testCounter",
			wantFind: false,
		},
	}

	for _, test := range testCases {
		t.Run(test.name, func(t *testing.T) {
			repo := NewInMemMetricsRepository()
			var testCounterValue int64 = 11
			repo.SaveUpdate(t.Context(), &models.Metrics{ID: "testCounter", MType: models.Counter, Delta: &testCounterValue})
			var testGaugeValue = 44.33
			repo.SaveUpdate(t.Context(), &models.Metrics{ID: "testGauge", MType: models.Gauge, Value: &testGaugeValue})

			_, found := repo.Find(t.Context(), test.mType, test.mName)
			assert.Equal(t, test.wantFind, found)
		})
	}
}

func TestInMemMetricsRepositoryGetAll(t *testing.T) {
	repo := NewInMemMetricsRepository()

	var testCounterValue int64 = 11
	repo.SaveUpdate(t.Context(), &models.Metrics{ID: "testCounter", MType: models.Counter, Delta: &testCounterValue})
	var testGaugeValue = 44.33
	repo.SaveUpdate(t.Context(), &models.Metrics{ID: "testGauge", MType: models.Gauge, Value: &testGaugeValue})

	metrics := repo.GetAll(t.Context())

	assert.Len(t, metrics, 2)

	for _, m := range metrics {
		assert.True(t, slices.Contains([]string{"testCounter", "testGauge"}, m.ID))
		assert.True(t, slices.Contains([]string{"11", "44.33"}, m.ValueStr()))
	}
}

func TestInMemMetricsRepositoryPop(t *testing.T) {
	repo := NewInMemMetricsRepository()

	var testCounterValue int64 = 1
	testName := "testCounter"

	repo.SaveUpdate(t.Context(), &models.Metrics{ID: testName, MType: models.Counter, Delta: &testCounterValue})

	m1, ok := repo.Find(t.Context(), models.Counter, testName)
	assert.True(t, ok)
	assert.Equal(t, testCounterValue, *m1.Delta)

	m2, ok := repo.Pop(t.Context(), models.Counter, testName)
	assert.True(t, ok)
	assert.Equal(t, testCounterValue, *m2.Delta)

	m3, ok := repo.Pop(t.Context(), models.Counter, testName)
	assert.False(t, ok)
	assert.Nil(t, m3)

	m4, ok := repo.Find(t.Context(), models.Counter, testName)
	assert.False(t, ok)
	assert.Nil(t, m4)
}

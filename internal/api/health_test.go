// Пример теста. Нужна запущенная база: DATABASE_URL, как в README.
package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"fleet/internal/api"
	"fleet/internal/db"
)

func TestHealthAnswersAndSeesTheDatabase(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Connect(ctx)
	require.NoError(t, err)
	t.Cleanup(func() { _ = pool.Close() })
	require.NoError(t, db.Migrate(ctx, pool))

	response := httptest.NewRecorder()
	api.NewRouter(pool).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/health", nil))

	assert.Equal(t, http.StatusOK, response.Code)
	// only "status": the contract adds "records" here, and the test must not break on it
	var body map[string]any
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &body))
	assert.Equal(t, "ok", body["status"])
}

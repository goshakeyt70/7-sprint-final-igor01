package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCafeNegative(t *testing.T) {
	handler := setupServer()

	requests := []struct {
		request string
		status  int
		message string
	}{
		{"/cafe", http.StatusBadRequest, "unknown city"},
		{"/cafe?city=omsk", http.StatusBadRequest, "unknown city"},
		{"/cafe?city=tula&count=na", http.StatusBadRequest, "incorrect count"},
	}
	for _, v := range requests {
		response := httptest.NewRecorder()
		req := httptest.NewRequest("GET", v.request, nil)
		handler.ServeHTTP(response, req)

		assert.Equal(t, v.status, response.Code)
		assert.Equal(t, v.message, strings.TrimSpace(response.Body.String()))
	}
}

func TestCafeWhenOk(t *testing.T) {
	handler := setupServer()

	requests := []string{
		"/cafe?count=2&city=moscow",
		"/cafe?city=tula",
		"/cafe?city=moscow&search=ложка",
	}
	for _, v := range requests {
		response := httptest.NewRecorder()
		req := httptest.NewRequest("GET", v, nil)

		handler.ServeHTTP(response, req)

		assert.Equal(t, http.StatusOK, response.Code)
	}
}

// TestCafeSearch проверяет поиск кафе по ключевым словам
func TestCafeSearch(t *testing.T) {
	// инициализация маршрутизатора
	handler := setupServer()

	// таблица тестовых сценариев для проверки различных поисковых запросов
	requests := []struct {
		search    string
		wantCount int
	}{
		{"фасоль", 0},
		{"кофе", 2},
		{"вилка", 1},
	}

	for _, tt := range requests {
		// запуск изолированного подтеста для каждого поискового запроса
		t.Run(fmt.Sprintf("search_term:%s", tt.search), func(t *testing.T) {
			url := fmt.Sprintf("/cafe?city=moscow&search=%s", tt.search)

			req := httptest.NewRequest("GET", url, nil)
			response := httptest.NewRecorder()

			handler.ServeHTTP(response, req)

			// верификация успешного выполнения запроса
			require.Equal(t, http.StatusOK, response.Code)

			body := strings.TrimSpace(response.Body.String())

			// обработка сценария с отсутствием результата
			if tt.wantCount == 0 {
				assert.Empty(t, body, "expected empty body for non-matching search term")
				return
			}

			// проверка общего количества найденных записей
			cafes := strings.Split(body, ",")
			assert.Equal(t, tt.wantCount, len(cafes), "search result count mismatch")

			// проверка релевантности: каждое найденное название должно содержать искомую строку
			// реализовано без учета регистра символов (case-insensitive)
			for _, cafe := range cafes {
				contains := strings.Contains(strings.ToLower(cafe), strings.ToLower(tt.search))

				assert.True(t, contains, fmt.Sprintf("cafe name '%s' does not contain search term '%s",
					cafe, tt.search))
			}

		})
	}
}

// TestCafeCount проверяет корректность выдачи по гоородам и лимит параметра count
// при переполнении (overflow)
func TestCafeCount(t *testing.T) {
	handler := setupServer()

	// набор тестовых данных для верификации межрегиональной логики
	cities := []string{"moscow", "tula"}

	for _, city := range cities {
		// totalInCity определяет ожидаемый предел выборки при превышении
		// параметра count (overflow)
		totalInCity := len(cafeList[city])

		// табличное определение тест-кейсов для проверки различных сценариев фильтрации
		requests := []struct {
			name  string
			count int
			want  int
		}{
			{name: "empty response on zero count", count: 0, want: 0},
			{name: "single item request", count: 1, want: 1},
			{name: "multiple items request", count: 2, want: 2},
			{name: "overflow count returns max available", count: 100, want: min(100, totalInCity)},
		}
		for _, tt := range requests {
			// изоляция сценариев через подтесты позволяет точно локализовать ошибку при падении
			testName := fmt.Sprintf("City:%s/Case:%s/Count%d", city, tt.name, tt.count)

			t.Run(testName, func(t *testing.T) {
				url := fmt.Sprintf("/cafe?city=%s&count=%d", city, tt.count)

				req := httptest.NewRequest(http.MethodGet, url, nil)
				response := httptest.NewRecorder()

				handler.ServeHTTP(response, req)

				// контроль успешного завершения запроса (HTTP 200 OK)
				require.Equal(t, http.StatusOK, response.Code, "expected status 200 OK")

				body := strings.TrimSpace(response.Body.String())

				var actualCount int

				if body != "" {
					// преобразуем строку ответа в список для подсчета количества записей
					cafes := strings.Split(body, ",")
					actualCount = len(cafes)
				}
				// детальное логирование для верификации фактических данных в режиме verbose (-v)
				t.Logf("Location: %s | Requested: %d | Got: %d | Expected: %d",
					city, tt.count, actualCount, tt.want)

				assert.Equal(t, tt.want, actualCount, "the number of cafes in the response does "+
					"not match the expected value")
			})
		}
	}
}

// TestSetupServer проверяет корректность инициализации маршрутизатора
// и регистрацию путей
func TestSetupServer(t *testing.T) {
	// проверка успешного создания экземпляра мультиплексора
	mux := setupServer()
	if mux == nil {
		t.Fatal("setupServer() returned nil: router initialization failed")
	}

	// верификация регистрации маршрута /cafe
	// отправка тестового запроса напрямую в mux позволяет
	// убедиться, что обработчик привязан верно
	req := httptest.NewRequest(http.MethodGet, "/cafe", nil)
	w := httptest.NewRecorder()

	mux.ServeHTTP(w, req)

	// статус 404 будет означать ошибку в конфигурации маршрутов
	// внутри setupServer
	if w.Code == http.StatusNotFound {
		t.Errorf("route /cafe is not registered in setupServer")
	}
}

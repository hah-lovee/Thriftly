package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hah-lovee/Thriftly/internal/postgres"
	"github.com/hah-lovee/Thriftly/internal/shop"
	"github.com/hah-lovee/Thriftly/internal/user"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

// ============================================================================
// Инфраструктура: тестовый сервер поверх реальной БД (TEST_DATABASE_URL).
// ============================================================================

// testEnv — собранный роутер (auth → user → service → postgres) на httptest.
type testEnv struct {
	server *httptest.Server
	pg     *pgxpool.Pool
}

// newTestEnv собирает полный стек на тестовой базе.
// База недоступна → t.Skip (интеграционные тесты опциональны).
func newTestEnv(t *testing.T) *testEnv {
	t.Helper()

	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
		return nil
	}

	pg, err := pgxpool.New(context.Background(), url)
	require.NoError(t, err)
	if err := pg.Ping(context.Background()); err != nil {
		pg.Close()
		t.Skip("test database is not available: " + err.Error())
		return nil
	}

	svc := shop.NewService(postgres.NewShop(pg), nil, 24*time.Hour)
	router := NewRouter(
		DevAuthenticator{},
		postgres.NewUsers(pg),
		user.GenUUID,
		NewHandler(svc, ""),
		"", // CORS в интеграционных тестах не проверяем
	)

	return &testEnv{server: httptest.NewServer(router), pg: pg}
}

func (e *testEnv) close() {
	e.server.Close()
	e.pg.Close()
}

// ============================================================================
// HTTP-хелперы.
// ============================================================================

// asUser — заголовки dev-авторизации; при needAdmin=true назначает
// пользователя админом в БД (публичной регистрации админа нет — контракт 1.2).
func (e *testEnv) asUser(ctx context.Context, t *testing.T, telegramID int64, username string, needAdmin bool) http.Header {
	t.Helper()

	u, err := postgres.NewUsers(e.pg).GetOrCreateByTelegramID(ctx, telegramID, username, user.GenUUID())
	require.NoError(t, err)
	if needAdmin {
		_, err = e.pg.Exec(ctx, `UPDATE users SET admin = true WHERE id = $1`, string(u.ID()))
		require.NoError(t, err)
	}

	h := http.Header{}
	h.Set("X-Telegram-ID", fmt.Sprintf("%d", telegramID))
	if username != "" {
		h.Set("X-Telegram-Username", username)
	}
	return h
}

func (e *testEnv) post(t *testing.T, path string, headers http.Header, body string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, e.server.URL+path, strings.NewReader(body))
	require.NoError(t, err)
	req.Header = headers
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := e.server.Client().Do(req)
	require.NoError(t, err)
	return resp
}

func (e *testEnv) get(t *testing.T, path string, headers http.Header) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, e.server.URL+path, nil)
	require.NoError(t, err)
	req.Header = headers
	resp, err := e.server.Client().Do(req)
	require.NoError(t, err)
	return resp
}

func decode(t *testing.T, resp *http.Response, v any) {
	t.Helper()
	defer resp.Body.Close()
	require.NoError(t, json.NewDecoder(resp.Body).Decode(v))
}

func errorBody(t *testing.T, resp *http.Response) (status int, code string) {
	t.Helper()
	defer resp.Body.Close()
	var raw struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&raw))
	return resp.StatusCode, raw.Error.Code
}

// createFixture админом создаёт завоз и товар, регистрирует очистку.
func (e *testEnv) createFixture(ctx context.Context, t *testing.T, admin http.Header, name string, price int64) (shipmentID, productID string) {
	t.Helper()

	resp := e.post(t, "/api/shipments", admin, fmt.Sprintf(`{"date":%q}`, time.Now().UTC().Format(time.RFC3339)))
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	var sh struct {
		ID string `json:"id"`
	}
	decode(t, resp, &sh)

	resp = e.post(t, "/api/shipments/"+sh.ID+"/products", admin,
		fmt.Sprintf(`{"name":%q,"priceKopecks":%d,"production":"X","description":"fixture"}`, name, price))
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	var p struct {
		ID string `json:"id"`
	}
	decode(t, resp, &p)

	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = e.pg.Exec(ctx, `DELETE FROM bookings WHERE product_id = $1`, p.ID)
		_, _ = e.pg.Exec(ctx, `DELETE FROM products WHERE id = $1`, p.ID)
		_, _ = e.pg.Exec(ctx, `DELETE FROM shipments WHERE id = $1`, sh.ID)
	})
	return sh.ID, p.ID
}

// insertBooking напрямую вставляет бронь в БД (для состояний, которых
// сервис не создаёт: просроченная, с NULL-username пользователя).
// Регистрирует t.Cleanup — удаляет бронь и пользователя после теста.
func (e *testEnv) insertBooking(ctx context.Context, t *testing.T, productID, userID, status string, deadline time.Time) string {
	t.Helper()

	id := uuid.NewString()
	_, err := e.pg.Exec(ctx, `
		INSERT INTO bookings (id, product_id, user_id, status, deadline)
		VALUES ($1, $2, $3, $4, $5)
	`, id, productID, userID, status, deadline)
	require.NoError(t, err)

	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = e.pg.Exec(ctx, `DELETE FROM bookings WHERE id = $1`, id)
		_, _ = e.pg.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID)
	})

	return id
}

// scanUserID возвращает id пользователя по telegram_id
// (после asUser он гарантированно существует).
func (e *testEnv) scanUserID(ctx context.Context, t *testing.T, telegramID int64) string {
	t.Helper()

	var id string
	err := e.pg.QueryRow(ctx, `SELECT id::text FROM users WHERE telegram_id = $1`, telegramID).Scan(&id)
	require.NoError(t, err)
	return id
}

// ============================================================================
// 1. Сквозной сценарий.
// ============================================================================

// TestBookingLifecycle_E2E: завоз → товар → бронь A → вторая бронь Б (409)
// → подтверждение (админ) → повторное подтверждение (409) → отмена A →
// новая бронь B. Коды по контракту 4.7/4.9/4.11.
func TestBookingLifecycle_E2E(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()

	admin := env.asUser(ctx, t, 700000101, "admin", true)
	clientA := env.asUser(ctx, t, 700000102, "alice", false)
	clientB := env.asUser(ctx, t, 700000103, "bob", false)

	_, productID := env.createFixture(ctx, t, admin, "E2E Jacket", 500000)

	// 1. Клиент A бронирует: 201, pending.
	resp := env.post(t, "/api/products/"+productID+"/bookings", clientA, "")
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	var booking struct {
		ID        string `json:"id"`
		ProductID string `json:"productId"`
		Status    string `json:"status"`
		Deadline  string `json:"deadline"`
	}
	decode(t, resp, &booking)
	require.Equal(t, "pending", booking.Status)
	require.Equal(t, productID, booking.ProductID)
	require.NotEmpty(t, booking.ID)

	// Дедлайн ≈ now + 24h (BOOKING_TTL сервиса).
	deadline, err := time.Parse(time.RFC3339, booking.Deadline)
	require.NoError(t, err)
	require.WithinDuration(t, time.Now().Add(24*time.Hour), deadline, time.Minute)

	// 2. Клиент Б пытается забронировать тот же товар: 409 product_already_booked.
	resp = env.post(t, "/api/products/"+productID+"/bookings", clientB, "")
	status, code := errorBody(t, resp)
	require.Equal(t, http.StatusConflict, status)
	require.Equal(t, "product_already_booked", code)

	// 3. Админ подтверждает: 200, confirmed.
	resp = env.post(t, "/api/bookings/"+booking.ID+"/confirm", admin, "")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var confirmed struct {
		Status string `json:"status"`
	}
	decode(t, resp, &confirmed)
	require.Equal(t, "confirmed", confirmed.Status)

	// 4. Повторное подтверждение: 409 booking_invalid_status_transition.
	resp = env.post(t, "/api/bookings/"+booking.ID+"/confirm", admin, "")
	status, code = errorBody(t, resp)
	require.Equal(t, http.StatusConflict, status)
	require.Equal(t, "booking_invalid_status_transition", code)

	// 5. Клиент A отменяет свою подтверждённую бронь: 200, cancelled.
	resp = env.post(t, "/api/bookings/"+booking.ID+"/cancel", clientA, "")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var cancelled struct {
		Status string `json:"status"`
	}
	decode(t, resp, &cancelled)
	require.Equal(t, "cancelled", cancelled.Status)

	// 6. Товар снова свободен — клиент Б успешно бронирует: 201.
	resp = env.post(t, "/api/products/"+productID+"/bookings", clientB, "")
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	var second struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	decode(t, resp, &second)
	require.Equal(t, "pending", second.Status)
	require.NotEqual(t, booking.ID, second.ID, "повторная бронь — новая запись, а не восстановление старой")
}

// ============================================================================
// 2. Одновременные заявки: HTTP-гонка.
// ============================================================================

// TestBooking_HTTPRace: 100 клиентов одновременно бронируют один товар
// через HTTP. Ровно один 201, остальные — 409 product_already_booked,
// никаких других кодов.
func TestBooking_HTTPRace(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()

	admin := env.asUser(ctx, t, 700000201, "admin", true)
	_, productID := env.createFixture(ctx, t, admin, "Race Jacket", 100000)

	const goroutines = 100
	start := make(chan struct{})
	ready := make(chan struct{}, goroutines)
	results := make(chan int, goroutines) // коды ответов

	var wg sync.WaitGroup
	for i := range goroutines {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()

			// Каждый «клиент» — свой telegram_id.
			headers := http.Header{}
			headers.Set("X-Telegram-ID", fmt.Sprintf("%d", 700001000+int64(idx)))
			headers.Set("X-Telegram-Username", fmt.Sprintf("racer%d", idx))

			req, err := http.NewRequest(http.MethodPost,
				env.server.URL+"/api/products/"+productID+"/bookings", nil)
			if err == nil {
				req.Header = headers
				ready <- struct{}{} // сигнал: готов к старту
				<-start             // барьер: ждем одновременного старта

				resp, doErr := env.server.Client().Do(req)
				if doErr != nil {
					results <- -1
					return
				}
				results <- resp.StatusCode
				resp.Body.Close()
				return
			}
			results <- -1
		}(i)
	}

	// Барьер: ждём готовности всех горутин, затем открываем старт одновременно.
	for i := 0; i < goroutines; i++ {
		<-ready
	}
	close(start)
	wg.Wait()
	close(results)

	var created, conflict, other int
	for st := range results {
		switch st {
		case http.StatusCreated:
			created++
		case http.StatusConflict:
			conflict++
		default:
			other++
			t.Logf("неожиданный код: %d", st)
		}
	}

	require.Equal(t, 1, created, "ровно одна бронь должна создаться")
	require.Equal(t, goroutines-1, conflict, "остальные должны получить 409")
	require.Equal(t, 0, other, "никаких других кодов не допустимо")

	// В БД ровно одна бронь на товар.
	var n int
	err := env.pg.QueryRow(ctx, `SELECT COUNT(*) FROM bookings WHERE product_id = $1`, productID).Scan(&n)
	require.NoError(t, err)
	require.Equal(t, 1, n)
}

// ============================================================================
// 3. Просроченная бронь: confirm/reject → 409 booking_deadline_passed.
// ============================================================================

func TestBooking_Expired_CannotBeConfirmedOrRejected(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()

	admin := env.asUser(ctx, t, 700000301, "admin", true)
	_ = env.asUser(ctx, t, 700000302, "claire", false) // пользователь нужен в БД, заголовки не используются
	_, productID := env.createFixture(ctx, t, admin, "Expired Jacket", 200000)

	// Вставляем просроченную pending-бронь напрямую: NewBooking
	// не даёт создать бронь с прошедшим дедлайном, а в базе такие
	// строки появляются сами — когда дедлайн истекает.
	userID := env.scanUserID(ctx, t, 700000302)
	bookingID := env.insertBooking(ctx, t, productID, userID, "pending", time.Now().UTC().Add(-time.Second))

	// Подтвердить просроченную нельзя.
	resp := env.post(t, "/api/bookings/"+bookingID+"/confirm", admin, "")
	status, code := errorBody(t, resp)
	require.Equal(t, http.StatusConflict, status)
	require.Equal(t, "booking_deadline_passed", code)

	// Отклонить просроченную тоже нельзя (контракт 4.12).
	resp = env.post(t, "/api/bookings/"+bookingID+"/reject", admin, "")
	status, code = errorBody(t, resp)
	require.Equal(t, http.StatusConflict, status)
	require.Equal(t, "booking_deadline_passed", code)

	// Статус в БД не изменился (rollback).
	var dbStatus string
	err := env.pg.QueryRow(ctx, `SELECT status FROM bookings WHERE id = $1`, bookingID).Scan(&dbStatus)
	require.NoError(t, err)
	require.Equal(t, "pending", dbStatus)
}

// ============================================================================
// 4. Чужая бронь: cancel не-владельцем → 403 forbidden.
// ============================================================================

func TestBooking_Cancel_OtherUsersBooking_Forbidden(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()

	admin := env.asUser(ctx, t, 700000401, "admin", true)
	owner := env.asUser(ctx, t, 700000402, "owner", false)
	stranger := env.asUser(ctx, t, 700000403, "stranger", false)
	_, productID := env.createFixture(ctx, t, admin, "Owner Jacket", 300000)

	// Владелец бронирует.
	resp := env.post(t, "/api/products/"+productID+"/bookings", owner, "")
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	var booking struct {
		ID string `json:"id"`
	}
	decode(t, resp, &booking)

	// Не-владелец отменяет: 403 forbidden.
	resp = env.post(t, "/api/bookings/"+booking.ID+"/cancel", stranger, "")
	status, code := errorBody(t, resp)
	require.Equal(t, http.StatusForbidden, status)
	require.Equal(t, "forbidden", code)

	// Бронь осталась pending — отмена не прошла.
	var dbStatus string
	err := env.pg.QueryRow(ctx, `SELECT status FROM bookings WHERE id = $1`, booking.ID).Scan(&dbStatus)
	require.NoError(t, err)
	require.Equal(t, "pending", dbStatus)

	// Владелец отменяет успешно: 200 cancelled.
	resp = env.post(t, "/api/bookings/"+booking.ID+"/cancel", owner, "")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var cancelled struct {
		Status string `json:"status"`
	}
	decode(t, resp, &cancelled)
	require.Equal(t, "cancelled", cancelled.Status)
}

// ============================================================================
// 5. GET /api/bookings: user.username может быть null.
// ============================================================================

func TestBooking_AdminList_UsernameNullable(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()

	// Админ; пользователь с именем; пользователь без username (NULL в БД).
	admin := env.asUser(ctx, t, 700000501, "admin", true)
	_ = env.asUser(ctx, t, 700000502, "durov", false)
	_ = env.asUser(ctx, t, 700000503, "", false)

	// Оба пользователя должны существовать в БД до вставки броней.
	namedID := env.scanUserID(ctx, t, 700000502)
	unnamedID := env.scanUserID(ctx, t, 700000503)
	require.NotEmpty(t, namedID)
	require.NotEmpty(t, unnamedID)

	// Убеждаемся, что username у unnamed в БД — NULL.
	var username *string
	err := env.pg.QueryRow(ctx, `SELECT username FROM users WHERE id = $1`, unnamedID).Scan(&username)
	require.NoError(t, err)
	require.Nil(t, username, "в БД username должен быть NULL")

	// Два товара — по одной брони на пользователя (уникальный индекс
	// запрещает две активные брони на один товар).
	_, prod1 := env.createFixture(ctx, t, admin, "Named Jacket", 100000)
	_, prod2 := env.createFixture(ctx, t, admin, "Unnamed Jacket", 200000)

	bookingNamed := env.insertBooking(ctx, t, prod1, namedID, "pending", time.Now().UTC().Add(time.Hour))
	bookingUnnamed := env.insertBooking(ctx, t, prod2, unnamedID, "pending", time.Now().UTC().Add(2*time.Hour))

	// Админ получает очередь.
	resp := env.get(t, "/api/bookings", admin)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var list struct {
		Items []struct {
			ID     string `json:"id"`
			Status string `json:"status"`
			User   struct {
				ID         string  `json:"id"`
				Username   *string `json:"username"`
				TelegramID int64   `json:"telegramId"`
			} `json:"user"`
			Product struct {
				ID     string `json:"id"`
				Name   string `json:"name"`
				Status string `json:"status"`
			} `json:"product"`
		} `json:"items"`
		HasMore bool `json:"hasMore"`
	}
	decode(t, resp, &list)

	byID := make(map[string]struct {
		Status string
		User   struct {
			ID         string  `json:"id"`
			Username   *string `json:"username"`
			TelegramID int64   `json:"telegramId"`
		}
		Product struct {
			ID     string `json:"id"`
			Name   string `json:"name"`
			Status string `json:"status"`
		}
	}, len(list.Items))
	for _, item := range list.Items {
		byID[item.ID] = struct {
			Status string
			User   struct {
				ID         string  `json:"id"`
				Username   *string `json:"username"`
				TelegramID int64   `json:"telegramId"`
			}
			Product struct {
				ID     string `json:"id"`
				Name   string `json:"name"`
				Status string `json:"status"`
			}
		}{item.Status, item.User, item.Product}
	}

	// Пользователь с именем: строка, не null.
	itemNamed := byID[bookingNamed]
	require.NotNil(t, itemNamed.User.Username)
	require.Equal(t, "durov", *itemNamed.User.Username)
	require.Equal(t, int64(700000502), itemNamed.User.TelegramID)

	// Пользователь без имени: username = null (контракт 3.3).
	itemUnnamed := byID[bookingUnnamed]
	require.Nil(t, itemUnnamed.User.Username, "username без значения должен быть JSON null")
	require.Equal(t, int64(700000503), itemUnnamed.User.TelegramID)

	// Вложенный товар с вычисленным статусом.
	require.Equal(t, "Unnamed Jacket", itemUnnamed.Product.Name)
	require.Equal(t, "booked", itemUnnamed.Product.Status, "активная бронь → booked")
}

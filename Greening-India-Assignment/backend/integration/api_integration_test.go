//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
	"go.uber.org/zap"

	"taskflow/backend/internal/config"
	"taskflow/backend/internal/db"
	"taskflow/backend/internal/handlers"
	"taskflow/backend/internal/repo"
	"taskflow/backend/internal/router"
)

const jwtTestSecret = "integration-test-jwt-secret-min-32-chars!!"

func migrationsPath(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Join(filepath.Dir(file), "..", "migrations")
}

func startTestAPI(t *testing.T) string {
	t.Helper()
	ctx := context.Background()

	pgC, err := postgres.Run(ctx, "postgres:16-alpine",
		postgres.WithDatabase("taskflow"),
		postgres.WithUsername("taskflow"),
		postgres.WithPassword("taskflow"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(60*time.Second)),
	)
	if err != nil {
		t.Fatalf("postgres container: %v", err)
	}
	t.Cleanup(func() {
		_ = testcontainers.TerminateContainer(pgC)
	})

	dsn, err := pgC.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("connection string: %v", err)
	}
	if err := db.RunMigrations(dsn, migrationsPath(t)); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	t.Cleanup(pool.Close)

	cfg := &config.Config{
		HTTPAddr:    "localhost:0",
		DatabaseURL: dsn,
		JWTSecret:   jwtTestSecret,
		CORSOrigin:  "http://localhost:8080",
		RunSeed:     false,
	}
	s := handlers.NewServer(cfg, repo.New(pool), zap.NewNop())
	srv := httptest.NewServer(router.NewEngine(cfg, s))
	t.Cleanup(srv.Close)

	return srv.URL
}

func postJSON(t *testing.T, url, body, token string) *http.Response {
	t.Helper()
	return doReq(t, http.MethodPost, url, body, token)
}

func get(t *testing.T, url, token string) *http.Response {
	t.Helper()
	return doReq(t, http.MethodGet, url, "", token)
}

func patchJSON(t *testing.T, url, body, token string) *http.Response {
	t.Helper()
	return doReq(t, http.MethodPatch, url, body, token)
}

func del(t *testing.T, url, token string) *http.Response {
	t.Helper()
	return doReq(t, http.MethodDelete, url, "", token)
}

func doReq(t *testing.T, method, url, body, token string) *http.Response {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var rdr io.Reader
	if body != "" {
		rdr = bytes.NewReader([]byte(body))
	}
	req, err := http.NewRequestWithContext(ctx, method, url, rdr)
	if err != nil {
		t.Fatal(err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestIntegration_RegisterAndLogin(t *testing.T) {
	base := startTestAPI(t)
	email := "int-" + uuid.NewString() + "@example.com"
	regBody := `{"name":"Integration User","email":"` + email + `","password":"password12345"}`
	res := postJSON(t, base+"/auth/register", regBody, "")
	defer res.Body.Close()
	if res.StatusCode != http.StatusCreated {
		b, _ := io.ReadAll(res.Body)
		t.Fatalf("register: status %d body %s", res.StatusCode, b)
	}
	var reg struct {
		Token string `json:"token"`
		User  struct {
			Email string `json:"email"`
		} `json:"user"`
	}
	if err := json.NewDecoder(res.Body).Decode(&reg); err != nil {
		t.Fatal(err)
	}
	if reg.Token == "" || reg.User.Email != email {
		t.Fatalf("unexpected register response %+v", reg)
	}

	loginBody := `{"email":"` + email + `","password":"password12345"}`
	res2 := postJSON(t, base+"/auth/login", loginBody, "")
	defer res2.Body.Close()
	if res2.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(res2.Body)
		t.Fatalf("login: status %d body %s", res2.StatusCode, b)
	}
}

func TestIntegration_ProjectsAndTasksFlow(t *testing.T) {
	base := startTestAPI(t)
	email := "flow-" + uuid.NewString() + "@example.com"
	res := postJSON(t, base+"/auth/register",
		`{"name":"Flow","email":"`+email+`","password":"password12345"}`, "")
	defer res.Body.Close()
	var auth struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(res.Body).Decode(&auth); err != nil {
		t.Fatal(err)
	}
	token := auth.Token

	res = postJSON(t, base+"/projects", `{"name":"P1","description":"d"}`, token)
	defer res.Body.Close()
	if res.StatusCode != http.StatusCreated {
		b, _ := io.ReadAll(res.Body)
		t.Fatalf("create project: %d %s", res.StatusCode, b)
	}
	var proj struct {
		ID uuid.UUID `json:"id"`
	}
	if err := json.NewDecoder(res.Body).Decode(&proj); err != nil {
		t.Fatal(err)
	}

	res = postJSON(t, base+"/projects/"+proj.ID.String()+"/tasks",
		`{"title":"T1","priority":"high"}`, token)
	defer res.Body.Close()
	if res.StatusCode != http.StatusCreated {
		b, _ := io.ReadAll(res.Body)
		t.Fatalf("create task: %d %s", res.StatusCode, b)
	}
	var task struct {
		ID     uuid.UUID `json:"id"`
		Status string    `json:"status"`
	}
	if err := json.NewDecoder(res.Body).Decode(&task); err != nil {
		t.Fatal(err)
	}
	if task.Status != "todo" {
		t.Fatalf("status want todo got %q", task.Status)
	}

	res = patchJSON(t, base+"/tasks/"+task.ID.String(),
		`{"status":"in_progress"}`, token)
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(res.Body)
		t.Fatalf("patch task: %d %s", res.StatusCode, b)
	}

	res = get(t, base+"/projects/"+proj.ID.String()+"/tasks?status=in_progress", token)
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(res.Body)
		t.Fatalf("list tasks: %d %s", res.StatusCode, b)
	}
	var list struct {
		Tasks []struct {
			ID string `json:"id"`
		} `json:"tasks"`
	}
	if err := json.NewDecoder(res.Body).Decode(&list); err != nil {
		t.Fatal(err)
	}
	if len(list.Tasks) != 1 || list.Tasks[0].ID != task.ID.String() {
		t.Fatalf("filter list: %+v", list)
	}

	res = del(t, base+"/tasks/"+task.ID.String(), token)
	defer res.Body.Close()
	if res.StatusCode != http.StatusNoContent {
		b, _ := io.ReadAll(res.Body)
		t.Fatalf("delete task: %d %s", res.StatusCode, b)
	}
}

func TestIntegration_UnauthorizedAndValidation(t *testing.T) {
	base := startTestAPI(t)

	res := get(t, base+"/projects", "")
	defer res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("want 401 got %d", res.StatusCode)
	}
	var e struct {
		Error string `json:"error"`
	}
	_ = json.NewDecoder(res.Body).Decode(&e)
	if e.Error != "unauthorized" {
		t.Fatalf("body error: %q", e.Error)
	}

	res = postJSON(t, base+"/auth/register", `{"name":"","email":"bad","password":"x"}`, "")
	defer res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("want 400 got %d", res.StatusCode)
	}
	var v struct {
		Error  string            `json:"error"`
		Fields map[string]string `json:"fields"`
	}
	if err := json.NewDecoder(res.Body).Decode(&v); err != nil {
		t.Fatal(err)
	}
	if v.Error != "validation failed" || v.Fields == nil {
		t.Fatalf("unexpected validation body %+v", v)
	}
}

// paginatedProjects matches GET /projects list JSON (cursor fields may be null).
type paginatedProjects struct {
	Projects []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"projects"`
	Total      int         `json:"total"`
	Limit      int         `json:"limit"`
	HasNext    bool        `json:"has_next"`
	HasPrev    bool        `json:"has_prev"`
	NextCursor interface{} `json:"next_cursor"`
	PrevCursor interface{} `json:"prev_cursor"`
}

func cursorString(v interface{}) (string, bool) {
	if v == nil {
		return "", false
	}
	s, ok := v.(string)
	return s, ok && s != ""
}

func registerToken(t *testing.T, base, email string) string {
	t.Helper()
	res := postJSON(t, base+"/auth/register",
		`{"name":"Pagination User","email":"`+email+`","password":"password12345"}`, "")
	defer res.Body.Close()
	if res.StatusCode != http.StatusCreated {
		b, _ := io.ReadAll(res.Body)
		t.Fatalf("register: %d %s", res.StatusCode, b)
	}
	var auth struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(res.Body).Decode(&auth); err != nil {
		t.Fatal(err)
	}
	if auth.Token == "" {
		t.Fatal("empty token")
	}
	return auth.Token
}

func decodeProjectsPage(t *testing.T, res *http.Response) paginatedProjects {
	t.Helper()
	defer res.Body.Close()
	var out paginatedProjects
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestIntegration_ProjectsPagination(t *testing.T) {
	base := startTestAPI(t)
	email := "pag-proj-" + uuid.NewString() + "@example.com"
	token := registerToken(t, base, email)

	for i := range 5 {
		name := fmt.Sprintf("Pag-Proj-%d", i)
		res := postJSON(t, base+"/projects", `{"name":"`+name+`"}`, token)
		b, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		if res.StatusCode != http.StatusCreated {
			t.Fatalf("create project %d: %d %s", i, res.StatusCode, b)
		}
		time.Sleep(2 * time.Millisecond)
	}

	res := get(t, base+"/projects?limit=2", token)
	if res.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(res.Body)
		t.Fatalf("list projects page1: %d %s", res.StatusCode, b)
	}
	p1 := decodeProjectsPage(t, res)
	if len(p1.Projects) != 2 {
		t.Fatalf("page1 want 2 projects got %d", len(p1.Projects))
	}
	if p1.Total != 5 {
		t.Fatalf("total want 5 got %d", p1.Total)
	}
	if !p1.HasNext {
		t.Fatal("page1 expected has_next true")
	}
	next, ok := cursorString(p1.NextCursor)
	if !ok {
		t.Fatalf("page1 expected next_cursor string, got %#v", p1.NextCursor)
	}

	u := base + "/projects?limit=2&starting_after=" + url.QueryEscape(next)
	res = get(t, u, token)
	if res.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(res.Body)
		t.Fatalf("list projects page2: %d %s", res.StatusCode, b)
	}
	p2 := decodeProjectsPage(t, res)
	if len(p2.Projects) != 2 {
		t.Fatalf("page2 want 2 projects got %d", len(p2.Projects))
	}
	if p2.Total != 5 {
		t.Fatalf("page2 total want 5 got %d", p2.Total)
	}
	seen := map[string]bool{}
	for _, p := range p1.Projects {
		seen[p.ID] = true
	}
	for _, p := range p2.Projects {
		if seen[p.ID] {
			t.Fatalf("duplicate project id across pages: %s", p.ID)
		}
		seen[p.ID] = true
	}
	if !p2.HasNext {
		t.Fatal("page2 expected has_next true (one more page)")
	}
	next2, ok := cursorString(p2.NextCursor)
	if !ok {
		t.Fatalf("page2 expected next_cursor, got %#v", p2.NextCursor)
	}

	u = base + "/projects?limit=2&starting_after=" + url.QueryEscape(next2)
	res = get(t, u, token)
	if res.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(res.Body)
		t.Fatalf("list projects page3: %d %s", res.StatusCode, b)
	}
	p3 := decodeProjectsPage(t, res)
	if len(p3.Projects) != 1 {
		t.Fatalf("page3 want 1 project got %d", len(p3.Projects))
	}
	if p3.HasNext {
		t.Fatal("page3 expected has_next false")
	}
	if _, ok := cursorString(p3.NextCursor); ok {
		t.Fatalf("page3 expected empty next_cursor, got %#v", p3.NextCursor)
	}
	for _, p := range p3.Projects {
		if seen[p.ID] {
			t.Fatalf("duplicate project id on page3: %s", p.ID)
		}
		seen[p.ID] = true
	}
	if len(seen) != 5 {
		t.Fatalf("want 5 distinct project ids, got %d", len(seen))
	}
}

func TestIntegration_TasksPagination(t *testing.T) {
	base := startTestAPI(t)
	email := "pag-task-" + uuid.NewString() + "@example.com"
	token := registerToken(t, base, email)

	res := postJSON(t, base+"/projects", `{"name":"Task Pag Project"}`, token)
	defer res.Body.Close()
	if res.StatusCode != http.StatusCreated {
		b, _ := io.ReadAll(res.Body)
		t.Fatalf("create project: %d %s", res.StatusCode, b)
	}
	var proj struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(res.Body).Decode(&proj); err != nil {
		t.Fatal(err)
	}

	for i := range 5 {
		body := fmt.Sprintf(`{"title":"Pag-Task-%d","priority":"low"}`, i)
		res := postJSON(t, base+"/projects/"+proj.ID+"/tasks", body, token)
		rb, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		if res.StatusCode != http.StatusCreated {
			t.Fatalf("create task %d: %d %s", i, res.StatusCode, rb)
		}
		time.Sleep(2 * time.Millisecond)
	}

	type paginatedTasks struct {
		Tasks []struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		} `json:"tasks"`
		Total      int         `json:"total"`
		Limit      int         `json:"limit"`
		HasNext    bool        `json:"has_next"`
		HasPrev    bool        `json:"has_prev"`
		NextCursor interface{} `json:"next_cursor"`
	}

	u := base + "/projects/" + proj.ID + "/tasks?limit=2"
	res = get(t, u, token)
	if res.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(res.Body)
		t.Fatalf("list tasks page1: %d %s", res.StatusCode, b)
	}
	var firstPage paginatedTasks
	if err := json.NewDecoder(res.Body).Decode(&firstPage); err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if len(firstPage.Tasks) != 2 || firstPage.Total != 5 || !firstPage.HasNext {
		t.Fatalf("page1: %+v", firstPage)
	}
	next, ok := cursorString(firstPage.NextCursor)
	if !ok {
		t.Fatalf("page1 next_cursor: %#v", firstPage.NextCursor)
	}

	u = base + "/projects/" + proj.ID + "/tasks?limit=2&starting_after=" + url.QueryEscape(next)
	res = get(t, u, token)
	if res.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(res.Body)
		t.Fatalf("list tasks page2: %d %s", res.StatusCode, b)
	}
	var secondPage paginatedTasks
	if err := json.NewDecoder(res.Body).Decode(&secondPage); err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if len(secondPage.Tasks) != 2 || !secondPage.HasNext {
		t.Fatalf("page2: %+v", secondPage)
	}
	ids := map[string]bool{}
	for _, x := range firstPage.Tasks {
		ids[x.ID] = true
	}
	for _, x := range secondPage.Tasks {
		if ids[x.ID] {
			t.Fatalf("duplicate task id: %s", x.ID)
		}
		ids[x.ID] = true
	}
	next2, ok := cursorString(secondPage.NextCursor)
	if !ok {
		t.Fatal("page2 next_cursor missing")
	}

	u = base + "/projects/" + proj.ID + "/tasks?limit=2&starting_after=" + url.QueryEscape(next2)
	res = get(t, u, token)
	if res.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(res.Body)
		t.Fatalf("list tasks page3: %d %s", res.StatusCode, b)
	}
	var thirdPage paginatedTasks
	if err := json.NewDecoder(res.Body).Decode(&thirdPage); err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if len(thirdPage.Tasks) != 1 || thirdPage.HasNext {
		t.Fatalf("page3: %+v", thirdPage)
	}
	for _, x := range thirdPage.Tasks {
		if ids[x.ID] {
			t.Fatalf("duplicate task id page3: %s", x.ID)
		}
		ids[x.ID] = true
	}
	if len(ids) != 5 {
		t.Fatalf("want 5 task ids got %d", len(ids))
	}
}

func TestIntegration_PaginationInvalidCursor(t *testing.T) {
	base := startTestAPI(t)
	email := "pag-bad-" + uuid.NewString() + "@example.com"
	token := registerToken(t, base, email)

	res := get(t, base+"/projects?limit=10&starting_after=not-a-valid-cursor", token)
	defer res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		b, _ := io.ReadAll(res.Body)
		t.Fatalf("want 400 got %d %s", res.StatusCode, b)
	}
	var v struct {
		Error  string            `json:"error"`
		Fields map[string]string `json:"fields"`
	}
	if err := json.NewDecoder(res.Body).Decode(&v); err != nil {
		t.Fatal(err)
	}
	if v.Error != "validation failed" || v.Fields["starting_after"] == "" {
		t.Fatalf("unexpected body %+v", v)
	}
}

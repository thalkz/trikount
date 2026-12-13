package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	_ "github.com/mattn/go-sqlite3"
	"github.com/thalkz/trikount/database"
)

func TestMutationsRequirePost(t *testing.T) {
	origDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	tmpDir := t.TempDir()
	for _, dir := range []string{"www", "assets", "migrations"} {
		if err := os.Symlink(filepath.Join(origDir, dir), filepath.Join(tmpDir, dir)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origDir)

	closeDB, err := database.Setup()
	if err != nil {
		t.Fatalf("database setup failed: %v", err)
	}
	defer closeDB()

	gin.SetMode(gin.TestMode)
	r := setupRouter()

	doGet := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}

	doPost := func(path string, form url.Values) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}

	// 1. GET /create?name=Evil must NOT create a project
	w := doGet("/create?name=Evil")
	if w.Code != http.StatusOK {
		t.Fatalf("GET /create?name=Evil expected 200 form page, got %d", w.Code)
	}

	// 2. POST /create creates project and redirects with 303
	w = doPost("/create", url.Values{"name": {"Voyage"}})
	if w.Code != http.StatusSeeOther {
		t.Fatalf("POST /create expected 303, got %d: %s", w.Code, w.Body.String())
	}
	loc := w.Header().Get("Location")
	projectId := strings.Split(loc, "/")[2]

	// 3. GET /t/:id/members/add?name=Ghost must NOT add members
	w = doGet(fmt.Sprintf("/t/%s/members/add?name=Ghost", projectId))
	if w.Code != http.StatusOK {
		t.Fatalf("GET add members expected 200, got %d", w.Code)
	}
	members, err := database.GetMembers(projectId)
	if err != nil || len(members) != 0 {
		t.Fatalf("GET add members mutated DB: count=%d err=%v", len(members), err)
	}

	// 4. POST /t/:id/members/add adds members
	w = doPost(fmt.Sprintf("/t/%s/members/add", projectId), url.Values{"name": {"Alice", "Bob", "Charlie"}})
	if w.Code != http.StatusSeeOther {
		t.Fatalf("POST add members expected 303, got %d: %s", w.Code, w.Body.String())
	}
	members, _ = database.GetMembers(projectId)
	if len(members) != 3 {
		t.Fatalf("expected 3 members, got %d", len(members))
	}

	// 5. GET /t/:id/expenses/add?save=on&... must ONLY pre-fill, never create an expense
	w = doGet(fmt.Sprintf("/t/%s/expenses/add?save=on&name=Remboursement&amount=12.50&date=2026-12-13&paid_by=1&2=on&is_transfer=on", projectId))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Remboursement") {
		t.Fatalf("GET add expense prefill failed: code=%d", w.Code)
	}
	expenses, _ := database.GetExpenses(projectId)
	if len(expenses) != 0 {
		t.Fatalf("GET add expense mutated DB: count=%d", len(expenses))
	}

	// 6. POST /t/:id/expenses/add creates an expense
	w = doPost(fmt.Sprintf("/t/%s/expenses/add", projectId), url.Values{
		"name":    {"Restaurant"},
		"amount":  {"40.00"},
		"date":    {"2026-12-13"},
		"paid_by": {"1"},
		"1":       {"on"},
		"2":       {"on"},
	})
	if w.Code != http.StatusSeeOther {
		t.Fatalf("POST add expense expected 303, got %d: %s", w.Code, w.Body.String())
	}
	expenses, _ = database.GetExpenses(projectId)
	if len(expenses) != 1 {
		t.Fatalf("expected 1 expense, got %d", len(expenses))
	}

	// 7. GET edit/delete/settings mutations must NOT mutate DB
	w = doGet(fmt.Sprintf("/t/%s/expenses/1/edit?name=Hacked&amount=999&date=2026-12-13&paid_by=1&1=on", projectId))
	if w.Code != http.StatusOK {
		t.Fatalf("GET edit expense expected 200, got %d", w.Code)
	}
	exp, _ := database.GetExpense(projectId, 1)
	if exp.Title != "Restaurant" {
		t.Fatalf("GET edit expense mutated DB: title=%q", exp.Title)
	}

	w = doGet(fmt.Sprintf("/t/%s/expenses/1?delete=on", projectId))
	if w.Code != http.StatusOK {
		t.Fatalf("GET expense with delete=on expected 200, got %d", w.Code)
	}
	if _, err := database.GetExpense(projectId, 1); err != nil {
		t.Fatalf("GET expense?delete=on deleted expense!")
	}

	w = doGet(fmt.Sprintf("/t/%s/settings?name=Hacked&delete=on&remove_member=3", projectId))
	if w.Code != http.StatusOK {
		t.Fatalf("GET settings with mutation params expected 200, got %d", w.Code)
	}
	proj, err := database.GetProject(projectId)
	if err != nil || proj.Name != "Voyage" {
		t.Fatalf("GET settings mutated project: proj=%+v err=%v", proj, err)
	}

	// 8. POST edit expense works
	w = doPost(fmt.Sprintf("/t/%s/expenses/1/edit", projectId), url.Values{
		"name":        {"Dinner"},
		"amount":      {"50.00"},
		"date":        {"2026-12-13"},
		"paid_by":     {"1"},
		"1":           {"on"},
		"2":           {"on"},
		"is_transfer": {"on"},
	})
	if w.Code != http.StatusSeeOther {
		t.Fatalf("POST edit expense expected 303, got %d: %s", w.Code, w.Body.String())
	}
	exp, _ = database.GetExpense(projectId, 1)
	if exp.Title != "Dinner" || !exp.IsTransfer {
		t.Fatalf("POST edit expense failed: %+v", exp)
	}

	// 9. POST settings: rename, remove inactive member, delete expense, delete project
	w = doPost(fmt.Sprintf("/t/%s/settings", projectId), url.Values{"name": {"Lisbonne"}})
	if w.Code != http.StatusSeeOther {
		t.Fatalf("POST rename expected 303, got %d", w.Code)
	}
	proj, _ = database.GetProject(projectId)
	if proj.Name != "Lisbonne" {
		t.Fatalf("expected renamed project Lisbonne, got %q", proj.Name)
	}

	w = doPost(fmt.Sprintf("/t/%s/settings", projectId), url.Values{"remove_member": {"3"}})
	if w.Code != http.StatusSeeOther {
		t.Fatalf("POST remove_member expected 303, got %d", w.Code)
	}
	members, _ = database.GetMembers(projectId)
	if len(members) != 2 {
		t.Fatalf("expected 2 members after removal, got %d", len(members))
	}

	w = doPost(fmt.Sprintf("/t/%s/expenses/1", projectId), url.Values{"delete": {"on"}})
	if w.Code != http.StatusSeeOther {
		t.Fatalf("POST delete expense expected 303, got %d", w.Code)
	}
	expenses, _ = database.GetExpenses(projectId)
	if len(expenses) != 0 {
		t.Fatalf("expected 0 expenses after delete, got %d", len(expenses))
	}

	w = doPost(fmt.Sprintf("/t/%s/settings", projectId), url.Values{"delete": {"on"}})
	if w.Code != http.StatusSeeOther {
		t.Fatalf("POST delete project expected 303, got %d", w.Code)
	}
	exists, _ := database.CheckExists(projectId)
	if exists {
		t.Fatalf("expected project to be deleted")
	}
}

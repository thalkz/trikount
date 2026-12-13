package database

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	_ "github.com/mattn/go-sqlite3"
	"github.com/thalkz/trikount/models"
)

func setupTestDB(t *testing.T) {
	t.Helper()

	origDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Dir(origDir)
	tmpDir := t.TempDir()
	if err := os.Symlink(filepath.Join(repoRoot, "migrations"), filepath.Join(tmpDir, "migrations")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}

	closeDB, err := Setup()
	if err != nil {
		os.Chdir(origDir)
		t.Fatalf("Setup failed: %v", err)
	}

	t.Cleanup(func() {
		closeDB()
		os.Chdir(origDir)
	})
}

func TestCheckExists(t *testing.T) {
	setupTestDB(t)

	exists, err := CheckExists("abc123")
	if err != nil {
		t.Fatalf("CheckExists missing failed: %v", err)
	}
	if exists {
		t.Fatalf("expected project not to exist")
	}

	if err := CreateProject("abc123", "Trip", time.Now()); err != nil {
		t.Fatalf("CreateProject failed: %v", err)
	}

	exists, err = CheckExists("abc123")
	if err != nil {
		t.Fatalf("CheckExists existing failed: %v", err)
	}
	if !exists {
		t.Fatalf("expected project to exist")
	}
}

func TestGetProjectsParameterizedNoSQLInjection(t *testing.T) {
	setupTestDB(t)

	now := time.Now()
	if err := CreateProject("proj01", "Visible", now); err != nil {
		t.Fatal(err)
	}
	if err := CreateProject("secret", "Secret", now); err != nil {
		t.Fatal(err)
	}

	// Empty input should return empty slice without error
	empty, err := GetProjects([]string{"", ""})
	if err != nil {
		t.Fatalf("GetProjects empty failed: %v", err)
	}
	if len(empty) != 0 {
		t.Fatalf("expected 0 projects for empty ids, got %d", len(empty))
	}

	// SQL injection attempt via cookie values must not leak other projects
	injected, err := GetProjects([]string{"') OR 1=1 --", "proj01"})
	if err != nil {
		t.Fatalf("GetProjects injection payload failed: %v", err)
	}
	if len(injected) != 1 || injected[0].Id != "proj01" {
		t.Fatalf("expected only proj01, got %+v", injected)
	}
}

func TestAddExpenseAndRemoveMember(t *testing.T) {
	setupTestDB(t)

	if err := CreateProject("p1", "Coloc", time.Now()); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Alice", "Bob", "Charlie"} {
		if err := AddMember("p1", name); err != nil {
			t.Fatal(err)
		}
	}

	members, err := GetMembers("p1")
	if err != nil || len(members) != 3 {
		t.Fatalf("GetMembers failed: err=%v len=%d", err, len(members))
	}

	alice, bob, charlie := members[0], members[1], members[2]

	splits := []models.ExpenseSplit{
		{Member: *alice, Weight: 1},
		{Member: *bob, Weight: 1},
	}
	if err := AddExpense("p1", "Dinner", 60.0, alice.Id, splits, models.SplitTypeEqual, false, time.Now()); err != nil {
		t.Fatalf("AddExpense failed: %v", err)
	}

	// Active payer (Alice) and active spender (Bob) cannot be removed
	if err := RemoveMember("p1", alice.Id); err == nil {
		t.Fatalf("expected error removing active payer Alice")
	}
	if err := RemoveMember("p1", bob.Id); err == nil {
		t.Fatalf("expected error removing active spender Bob")
	}

	// Inactive member (Charlie) can be removed
	if err := RemoveMember("p1", charlie.Id); err != nil {
		t.Fatalf("expected inactive Charlie to be removed, got: %v", err)
	}

	remaining, err := GetMembers("p1")
	if err != nil || len(remaining) != 2 {
		t.Fatalf("expected 2 remaining members, got %d (err=%v)", len(remaining), err)
	}
}

func TestPushSubscriptionsAndConfig(t *testing.T) {
	setupTestDB(t)

	if err := CreateProject("p1", "Ski", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := CreateProject("p2", "Plage", time.Now()); err != nil {
		t.Fatal(err)
	}

	ep := "https://push.example.com/sub/1"
	if err := SavePushSubscription("p1", 1, ep, "pub1", "auth1"); err != nil {
		t.Fatalf("SavePushSubscription failed: %v", err)
	}
	// Upsert same (project, endpoint) updates member_id and keys
	if err := SavePushSubscription("p1", 2, ep, "pub2", "auth2"); err != nil {
		t.Fatalf("SavePushSubscription upsert failed: %v", err)
	}
	// Same endpoint can subscribe to a second project independently
	if err := SavePushSubscription("p2", -1, ep, "pub2", "auth2"); err != nil {
		t.Fatalf("SavePushSubscription p2 failed: %v", err)
	}

	has, err := HasPushSubscription("p1", ep)
	if err != nil || !has {
		t.Fatalf("expected p1 subscription to exist: has=%v err=%v", has, err)
	}

	subs, err := GetPushSubscriptions("p1")
	if err != nil || len(subs) != 1 || subs[0].MemberId != 2 || subs[0].P256dh != "pub2" {
		t.Fatalf("unexpected p1 subs: %+v err=%v", subs, err)
	}

	// Unsubscribing from p1 does not affect p2
	if err := DeletePushSubscription("p1", ep); err != nil {
		t.Fatalf("DeletePushSubscription failed: %v", err)
	}
	hasP1, _ := HasPushSubscription("p1", ep)
	hasP2, _ := HasPushSubscription("p2", ep)
	if hasP1 || !hasP2 {
		t.Fatalf("expected p1=false p2=true, got p1=%v p2=%v", hasP1, hasP2)
	}

	// Deleting a project cleans up its push subscriptions
	if err := DeleteProject("p2"); err != nil {
		t.Fatalf("DeleteProject failed: %v", err)
	}
	subsP2, _ := GetPushSubscriptions("p2")
	if len(subsP2) != 0 {
		t.Fatalf("expected p2 subs cleaned up on project delete, got %d", len(subsP2))
	}

	// App config round-trip
	val, err := GetConfig("vapid_public_key")
	if err != nil || val != "" {
		t.Fatalf("expected empty missing config, got %q err=%v", val, err)
	}
	if err := SetConfig("vapid_public_key", "abc123"); err != nil {
		t.Fatalf("SetConfig failed: %v", err)
	}
	val, err = GetConfig("vapid_public_key")
	if err != nil || val != "abc123" {
		t.Fatalf("expected abc123, got %q err=%v", val, err)
	}
}

func TestUnequalSplitsSharesAndExact(t *testing.T) {
	setupTestDB(t)

	if err := CreateProject("p1", "Ski", time.Now()); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Alice", "Bob", "Charlie"} {
		if err := AddMember("p1", name); err != nil {
			t.Fatal(err)
		}
	}
	members, err := GetMembers("p1")
	if err != nil || len(members) != 3 {
		t.Fatalf("GetMembers failed: %v", err)
	}
	alice, bob, charlie := members[0], members[1], members[2]

	// 1. Shares split: 100€ paid by Alice; Alice=2 parts (50€), Bob=1 part (25€), Charlie=1 part (25€)
	shareSplits := []models.ExpenseSplit{
		{Member: *alice, Weight: 2},
		{Member: *bob, Weight: 1},
		{Member: *charlie, Weight: 1},
	}
	if err := AddExpense("p1", "Chalet", 100.0, alice.Id, shareSplits, models.SplitTypeShares, false, time.Now()); err != nil {
		t.Fatalf("AddExpense shares failed: %v", err)
	}

	// 2. Exact split: 45€ paid by Bob; Alice=30€, Bob=15€ (Charlie not involved)
	exactSplits := []models.ExpenseSplit{
		{Member: *alice, Weight: 30.0},
		{Member: *bob, Weight: 15.0},
	}
	if err := AddExpense("p1", "Resto", 45.0, bob.Id, exactSplits, models.SplitTypeExact, false, time.Now()); err != nil {
		t.Fatalf("AddExpense exact failed: %v", err)
	}

	// Verify GetExpense preserves split type and individual weights
	exp1, err := GetExpense("p1", 1)
	if err != nil {
		t.Fatalf("GetExpense 1 failed: %v", err)
	}
	if exp1.SplitType != models.SplitTypeShares || len(exp1.Splits) != 3 {
		t.Fatalf("unexpected exp1: type=%q splits=%d", exp1.SplitType, len(exp1.Splits))
	}
	if math.Abs(exp1.SplitAmount(exp1.MemberWeight(alice.Id))-50.0) > 0.001 {
		t.Fatalf("expected Alice share 50, got %v", exp1.SplitAmount(exp1.MemberWeight(alice.Id)))
	}

	// Verify GetExpenseWithParts returns weighted parts for Alice (30€ on Resto, 50€ on Chalet)
	aliceParts, err := GetExpenseWithParts("p1", alice.Id)
	if err != nil || len(aliceParts) != 2 {
		t.Fatalf("GetExpenseWithParts failed: len=%d err=%v", len(aliceParts), err)
	}
	// Ordered by id desc: Resto (30€) then Chalet (50€)
	if math.Abs(aliceParts[0].Part-30.0) > 0.001 || math.Abs(aliceParts[1].Part-50.0) > 0.001 {
		t.Fatalf("unexpected Alice parts: [0]=%v [1]=%v", aliceParts[0].Part, aliceParts[1].Part)
	}

	// Verify balances:
	// Alice: paid 100, spent 50 + 30 = 80 -> +20
	// Bob:   paid 45,  spent 25 + 15 = 40 -> +5
	// Charlie: paid 0, spent 25 + 0 = 25  -> -25
	bal, err := GetBalance("p1")
	if err != nil {
		t.Fatalf("GetBalance failed: %v", err)
	}
	wantBal := map[int]float64{
		alice.Id:   20.0,
		bob.Id:     5.0,
		charlie.Id: -25.0,
	}
	for _, m := range bal.Members {
		if math.Abs(m.Balance()-wantBal[m.Id]) > 0.001 {
			t.Fatalf("balance mismatch for %s: got %.2f want %.2f", m.Name, m.Balance(), wantBal[m.Id])
		}
	}

	// Verify EditExpense can switch split type and update weights
	newSplits := []models.ExpenseSplit{
		{Member: *alice, Weight: 1},
		{Member: *charlie, Weight: 3},
	}
	if err := EditExpense("p1", 1, "Chalet", 100.0, alice.Id, newSplits, models.SplitTypeShares, false, time.Now()); err != nil {
		t.Fatalf("EditExpense failed: %v", err)
	}
	exp1Updated, _ := GetExpense("p1", 1)
	if len(exp1Updated.Splits) != 2 || math.Abs(exp1Updated.SplitAmount(exp1Updated.MemberWeight(charlie.Id))-75.0) > 0.001 {
		t.Fatalf("unexpected updated splits: %+v", exp1Updated.Splits)
	}
}

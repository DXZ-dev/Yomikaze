package app

import "testing"

func TestAdminLogAndStats(t *testing.T) {
	a, uid := newTestApp(t)
	a.LogAdmin("tester", "hizo algo a", "otro")
	l := a.AdminLog(10)
	if len(l) != 1 || l[0].Admin != "tester" || l[0].Target != "otro" {
		t.Fatalf("log: %+v", l)
	}
	st := a.AdminStats()
	if st.Users["admin"] != 1 || st.NoEmail != 1 {
		t.Fatalf("stats: %+v", st)
	}
	if _, err := a.RevokeSessions(uid); err != nil {
		t.Fatal(err)
	}
	if a.UsernameByID(uid) != "tester" || a.UsernameByID(9999) != "#9999" {
		t.Fatal("UsernameByID")
	}
}

package app

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAchievementsTiers(t *testing.T) {
	a, _ := newTestApp(t)
	u, err := a.CreateUser("lector", "clave-segura-1", "user")
	if err != nil {
		t.Fatal(err)
	}
	l := a.Achievements(u.ID, BuildXP(120, 2))
	done := map[string]bool{}
	for _, x := range l {
		done[x.ID] = x.Done
		if x.Have > x.Goal {
			t.Fatalf("%s: have %d > goal %d", x.ID, x.Have, x.Goal)
		}
	}
	if !done["chap1"] || !done["chap25"] || !done["chap100"] || done["chap500"] || !done["series1"] || done["series5"] {
		t.Fatalf("logros mal calculados: %v", done)
	}
}

func TestAdminStatsUsageAndDigestOptIn(t *testing.T) {
	a, _ := newTestApp(t)
	st := a.AdminStats()
	if st.TopSeries == nil || st.ReadsPerDay == nil || st.SourceHealth == nil {
		t.Fatal("las listas de uso no deben ser nil (el panel las recorre)")
	}
	u, _ := a.CreateUser("avisos", "clave-segura-1", "user")
	if a.MailNotify(u.ID) {
		t.Fatal("por defecto no se envían correos")
	}
	if err := a.SetMailNotify(u.ID, true); err != nil || !a.MailNotify(u.ID) {
		t.Fatalf("no se activó: %v", err)
	}
	if n := a.SendDigests("https://x"); n != 0 {
		t.Fatalf("sin SMTP no debe enviar nada, envió %d", n)
	}
}

func TestMigrateToEngineRewritesRefs(t *testing.T) {
	a, _ := newTestApp(t)
	for _, q := range []string{
		`INSERT INTO manga(id,source,ref,title,cover_ref) VALUES (100,'sw-1','7','Uno','/api/v1/manga/7/thumbnail'),(101,'sw-1','8','Dos','/x'),(102,'mangadex','7','Otro','c'),(103,'sw-1','9','Dos repetido','/y')`,
		`INSERT INTO chapters(id,manga_id,ref,title,number,lang) VALUES (200,100,'55','C1',1,''),(201,100,'56','C2',2,'')`,
	} {
		if _, err := a.DB.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if strings.Contains(string(b), "mangas(") {
			w.Write([]byte(`{"data":{"mangas":{"nodes":[{"id":7,"url":"/m/uno"},{"id":8,"url":"8"},{"id":9,"url":"8"}]}}}`))
		} else {
			w.Write([]byte(`{"data":{"chapters":{"nodes":[{"id":55,"url":"/c/1"},{"id":56,"url":"/c/2"}]}}}`))
		}
	}))
	defer srv.Close()
	a.Cfg.DataDir = t.TempDir()
	m, c, err := a.MigrateToEngine(context.Background(), srv.URL, "", false)
	if err != nil || m != 2 || c != 2 { // la obra 103 es una copia repetida de la 101 y se borra
		t.Fatalf("migrar: %d %d %v", m, c, err)
	}
	var ref, cov, other string
	_ = a.DB.QueryRow(`SELECT ref, cover_ref FROM manga WHERE id=100`).Scan(&ref, &cov)
	_ = a.DB.QueryRow(`SELECT ref FROM manga WHERE id=102`).Scan(&other)
	if ref != "/m/uno" || cov != "" || other != "7" {
		t.Fatalf("refs: %q %q %q", ref, cov, other)
	}
	var cref string
	_ = a.DB.QueryRow(`SELECT ref FROM chapters WHERE id=200`).Scan(&cref)
	if cref != "/c/1" {
		t.Fatalf("capítulo: %q", cref)
	}
	if _, _, err := a.MigrateToEngine(context.Background(), srv.URL, "", false); err == nil {
		t.Fatal("la segunda migración debe rechazarse")
	}
}

package collector

import (
	"fmt"
	"net/netip"
	"strings"
	"testing"

	"github.com/ArthurTab/boxray/internal/fact"
)

func TestDependencies(t *testing.T) {
	for _, tt := range []struct{ env, want string }{
		{"DATABASE_URL=postgres://u:secret@db/app?x=1", "postgres db:5432"},
		{"DATABASE_URL=postgresql+asyncpg://u:sec@ret@db:5433/app", "postgres db:5433"},
		{"DATABASE_URL=postgres://admin:1234#secret@db:5432/a", ""},
		{"DATABASE_URL=postgres://admin:1234/secret@db:5432/a", ""},
		{"DATABASE_URL=postgres://admin:1234?secret@db:5432/a", ""},
		{"URL=jdbc:postgresql://postgres:5432/dtrack", "postgres postgres:5432"},
		{"URL=jdbc:sqlserver://sql:1433;user=a;password=secret", "sqlserver sql:1433"},
		{"URL=mongodb://u:secret@a,b:27018/x", "mongodb a:27017 mongodb b:27018"},
		{"URL=mongodb+srv://u:secret@a.example.com/x", ""},
		{"URL=http://prometheus:9090/x", "http prometheus:9090"},
		{"URL=https://example.com", "http example.com:443"},
		{"DB_PORT=tcp://172.17.0.2:5432", "postgres 172.17.0.2:5432"},
		{"URL=unix:///run/x.sock", ""},
		{"postgres://u:secret@db?x=1", ""},
		{"CORS_ORIGINS=http://front:80", ""},
		{"VIRTUAL_HOST=a.example.com", ""},
		{"HOST=db PORT=80", ""},
		{"DB_HOST=db", " db:0"},
		{"DB_HOST=db DB_PORT=5432", "postgres db:5432"},
		{"db_host=db:3306", "mysql db:3306"},
		{"POSTGRES_HOST=db", "postgres db:5432"},
		{"UPGRADE_HOST=db", " db:0"},
		{"PAPERLESS_DBHOST=db PAPERLESS_DBPORT=5433", " db:5433"},
		{"SMTP_HOST=mail", "smtp mail:0"},
		{"SMTP_ADDRESS=submission://mail:587", "smtp mail:587"},
		{"FRONTEND_URL=http://192.0.2.1:3000 APP_URL=http://localhost:3000", ""},
		{"PGHOST=db PGPORT=5433", "postgres db:5433"},
		{"REDIS_HOST=0.0.0.0", ""},
		{"REDIS_HOST=/run/redis.sock", ""},
		{"REDIS_HOST=[::1]", "redis ::1:6379"},
		{"REDIS_HOST=", ""},
		{"REDIS_HOST=redis:6379:0:secret", ""},
		{"REDIS_URL=redis://default:secret:x", ""},
		{"URL=jdbc:mysql://address=(password=ab,secret,gh)(host=db)/x", ""},
		{"A_URL=redis://a A_URL=redis://b", "redis b:6379"},
	} {
		var got []string
		for _, f := range Dependencies(fact.Ref{}, "", strings.Fields(tt.env)) {
			d := f.(fact.Dependency)
			got = append(got, fmt.Sprintf("%s %s:%d", d.Protocol, d.To.Host, d.To.Port))
		}
		if s := strings.Join(got, " "); s != tt.want {
			t.Errorf("%s: got %q, want %q", tt.env, s, tt.want)
		}
	}
}

func FuzzDependencies(f *testing.F) {
	f.Add("A_URL=jdbc:mysql+x://u:p@a:1,b;c", "PGHOST=[::1]")
	f.Fuzz(func(t *testing.T, a, b string) {
		for _, d := range Dependencies(fact.Ref{}, "", []string{a, b}) {
			d := d.(fact.Dependency)
			if _, err := netip.ParseAddr(d.To.Host); strings.ContainsAny(d.To.Host, "@/?#()=") || strings.Contains(d.To.Host, ":") && err != nil || !variableName.MatchString(d.Via) {
				t.Errorf("%+v", d)
			}
		}
	})
}

func TestManyVariables(t *testing.T) {
	var env []string
	for i := range 100_000 {
		env = append(env, fmt.Sprintf("a%d_HOST=redis:1", i))
	}
	if n := len(Dependencies(fact.Ref{}, "", env)); n != maxVariables {
		t.Errorf("got %d", n)
	}
}

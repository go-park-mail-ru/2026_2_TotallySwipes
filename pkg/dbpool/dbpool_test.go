package dbpool

import (
	"testing"
	"time"
)

func TestFromEnvDefaults(t *testing.T) {
	for _, name := range []string{"DB_MAX_OPEN_CONNS", "DB_MAX_IDLE_CONNS", "DB_CONN_MAX_LIFETIME", "DB_CONN_MAX_IDLE_TIME"} {
		t.Setenv(name, "")
	}

	limits, err := FromEnv(10)
	if err != nil {
		t.Fatal(err)
	}

	if limits != Defaults(10) {
		t.Fatalf("got %+v, want %+v", limits, Defaults(10))
	}
}

func TestFromEnvOverrides(t *testing.T) {
	t.Setenv("DB_MAX_OPEN_CONNS", "7")
	t.Setenv("DB_MAX_IDLE_CONNS", "3")
	t.Setenv("DB_CONN_MAX_LIFETIME", "10m")
	t.Setenv("DB_CONN_MAX_IDLE_TIME", "1m")

	limits, err := FromEnv(10)
	if err != nil {
		t.Fatal(err)
	}

	want := Limits{MaxOpen: 7, MaxIdle: 3, MaxLifetime: 10 * time.Minute, MaxIdleTime: time.Minute}
	if limits != want {
		t.Fatalf("got %+v, want %+v", limits, want)
	}
}

func TestFromEnvIdleFollowsOpen(t *testing.T) {
	t.Setenv("DB_MAX_OPEN_CONNS", "4")
	t.Setenv("DB_MAX_IDLE_CONNS", "")

	limits, err := FromEnv(10)
	if err != nil {
		t.Fatal(err)
	}

	if limits.MaxIdle != 4 {
		t.Fatalf("MaxIdle = %d, want 4", limits.MaxIdle)
	}
}

func TestFromEnvRejectsInvalid(t *testing.T) {
	cases := map[string]string{
		"DB_MAX_OPEN_CONNS":     "0",
		"DB_CONN_MAX_LIFETIME":  "-1s",
		"DB_CONN_MAX_IDLE_TIME": "soon",
	}

	for name, value := range cases {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, value)

			if _, err := FromEnv(10); err == nil {
				t.Fatalf("%s=%q accepted", name, value)
			}
		})
	}

	t.Run("idle above open", func(t *testing.T) {
		t.Setenv("DB_MAX_OPEN_CONNS", "2")
		t.Setenv("DB_MAX_IDLE_CONNS", "5")

		if _, err := FromEnv(10); err == nil {
			t.Fatal("idle above open accepted")
		}
	})
}

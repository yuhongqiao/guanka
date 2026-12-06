package app

import (
	"testing"
	"time"
)

func TestParseDeploymentTime(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{name: "rfc3339", raw: "2026-11-27T01:30:00Z", want: "2026-11-27T09:30:00+08:00"},
		{name: "minutes", raw: "2026-11-27T09:30", want: "2026-11-27T09:30:00+08:00"},
		{name: "seconds", raw: "2026-11-27T09:30:15", want: "2026-11-27T09:30:15+08:00"},
		{name: "date", raw: "2026-11-27", want: "2026-11-27T00:00:00+08:00"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseDeploymentTime(tc.raw, loc)
			if err != nil {
				t.Fatal(err)
			}
			if text := got.In(loc).Format(time.RFC3339); text != tc.want {
				t.Fatalf("got %s", text)
			}
		})
	}
	if _, err := parseDeploymentTime("later", loc); err == nil {
		t.Fatal("accepted a bad time")
	}
}

func TestDeploymentWhenUsesTheClockZone(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 1, 12, 59, 0, 0, loc)
	svc := &Service{now: func() time.Time { return now }}
	got, err := svc.deploymentWhen("")
	if err != nil || !got.Equal(now) {
		t.Fatalf("empty %v %v", got, err)
	}
	got, err = svc.deploymentWhen("2026-11-27T09:30")
	if err != nil || svc.clockText(got) != "2026-11-27 09:30" {
		t.Fatalf("past %v %v", got, err)
	}
	if _, err := svc.deploymentWhen("2026-12-01T13:00"); err == nil {
		t.Fatal("accepted a later time")
	}
	if _, err := svc.deploymentWhen("nope"); err == nil {
		t.Fatal("accepted a bad time")
	}
}

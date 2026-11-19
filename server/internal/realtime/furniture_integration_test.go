package realtime_test

import (
	"context"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/golang-jwt/jwt/v5"
	"github.com/project-mission/project-mission/server/internal/auth"
	"github.com/project-mission/project-mission/server/internal/protocol"
	"github.com/project-mission/project-mission/server/internal/realtime"
	"github.com/project-mission/project-mission/server/internal/world"
)

func TestSharedFurnitureGateway(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	content, err := world.LoadContent("../../../content/world.json")
	if err != nil {
		t.Fatal(err)
	}
	// Move the trusted fixture spawn to a clear cafe seat, keeping real colliders.
	for _, b := range content.Zones[0].Buildings {
		for _, f := range b.Furniture {
			if b.ID == "cafe" && f.ID == "cafe_sofa" {
				s := f.Interaction.Seats[0].Position
				x := f.Position.X + s.X*math.Cos(f.Rotation) + s.Z*math.Sin(f.Rotation)
				z := f.Position.Z - s.X*math.Sin(f.Rotation) + s.Z*math.Cos(f.Rotation)
				content.Zones[0].Spawn = protocol.Vector{X: b.Position.X + x*math.Cos(b.Yaw) + z*math.Sin(b.Yaw), Z: b.Position.Z - x*math.Sin(b.Yaw) + z*math.Cos(b.Yaw)}
			}
		}
	}
	clock, err := world.NewClock(time.Now(), 24*time.Minute, content.Clock)
	if err != nil {
		t.Fatal(err)
	}
	w, err := world.Start(ctx, content, clock)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	key := strings.Repeat("f", 32)
	tokens, err := auth.NewTokens(key, time.Minute, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	h := realtime.NewHandler(ctx, w, tokens, securityAccounts{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	defer func() { _ = h.Shutdown(context.WithoutCancel(ctx)) }()
	mux := http.NewServeMux()
	h.Routes(mux)
	server := httptest.NewServer(mux)
	defer server.Close()
	url := "ws" + strings.TrimPrefix(server.URL, "http") + "/api/v1/ws"
	connect := func(id string) *websocket.Conn {
		t.Helper()
		now := time.Now()
		claims := auth.Claims{Use: "access", RegisteredClaims: jwt.RegisteredClaims{
			Issuer: "project-mission", Subject: id, Audience: jwt.ClaimStrings{"project-mission-client"},
			ID: "10000000-0000-4000-8000-000000000001", IssuedAt: jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(time.Minute)),
		}}
		raw, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(key))
		if err != nil {
			t.Fatal(err)
		}
		return dial(ctx, t, url, raw)
	}
	const aID, bID = "20000000-0000-4000-8000-000000000001", "20000000-0000-4000-8000-000000000002"
	a, b := connect(aID), connect(bID)
	const sitLeft = `{"version":1,"type":"furniture_interact","target_id":"cafe:cafe_sofa:left"}`
	send(ctx, t, a, sitLeft)
	if m := readType(ctx, t, a, "error"); m.Error.Code != "not_joined" {
		t.Fatal(m.Error)
	}
	join := func(c *websocket.Conn) {
		t.Helper()
		send(ctx, t, c, `{"version":1,"type":"join_zone","zone_id":"hub"}`)
		for _, e := range readType(ctx, t, c, "snapshot").Entities {
			if e.Pose != nil {
				t.Fatal("join retained a pose")
			}
		}
	}
	join(a)
	join(b)
	waitPose := func(c *websocket.Conn, id, seat string) {
		t.Helper()
		for {
			m := readType(ctx, t, c, "delta")
			for _, e := range append(m.Added, m.Updated...) {
				if e.ID == id && (seat == "" && e.Pose == nil || e.Pose != nil && e.Pose.Kind == "sit" && e.Pose.TargetID == seat) {
					return
				}
			}
		}
	}
	send(ctx, t, a, sitLeft)
	waitPose(a, aID, "cafe:cafe_sofa:left")
	waitPose(b, aID, "cafe:cafe_sofa:left")
	send(ctx, t, b, sitLeft)
	if m := readType(ctx, t, b, "error"); m.Error.Code != "seat_occupied" {
		t.Fatal(m.Error)
	}
	send(ctx, t, b, `{"version":1,"type":"furniture_interact","target_id":"cafe:cafe_sofa:right"}`)
	waitPose(a, bID, "cafe:cafe_sofa:right")
	send(ctx, t, a, `{"version":1,"type":"furniture_stand"}`)
	waitPose(b, aID, "")
	send(ctx, t, a, sitLeft)
	waitPose(b, aID, "cafe:cafe_sofa:left")
	send(ctx, t, a, `{"version":1,"type":"input","seq":1,"move":{"x":0,"z":-0.05}}`)
	waitPose(b, aID, "")
	send(ctx, t, b, `{"version":1,"type":"furniture_interact","target_id":"missing"}`)
	if m := readType(ctx, t, b, "error"); m.Error.Code != "invalid_input" {
		t.Fatal(m.Error)
	}
	// Disconnect must release the reservation before another client claims it.
	_ = b.CloseNow()
	for {
		m := readType(ctx, t, a, "delta")
		if slices.Contains(m.Removed, bID) {
			break
		}
	}
	send(ctx, t, a, `{"version":1,"type":"furniture_interact","target_id":"cafe:cafe_sofa:right"}`)
	waitPose(a, aID, "cafe:cafe_sofa:right")
}

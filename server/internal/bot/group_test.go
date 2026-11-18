package bot

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/project-mission/project-mission/server/internal/missions"
)

func TestGroupTerminalCommandOrdering(t *testing.T) {
	for _, tc := range []struct {
		name    string
		frames  []string
		playing bool
		wantErr bool
	}{
		{
			name: "pending commands precede cleanup",
			frames: []string{
				`{"version":1,"type":"error","error":{"code":"mission_state"}}`,
				`{"version":1,"type":"error","error":{"code":"objective_unavailable"}}`,
				`{"version":1,"type":"error","error":{"code":"mission_not_found"}}`,
				`{"version":1,"type":"error","error":{"code":"not_joined"}}`,
				`{"version":1,"type":"mission","mission":{"run_id":"team","lifecycle":"success"}}`,
				`{"version":1,"type":"mission","mission":{"run_id":"team","lifecycle":"cleanup"}}`,
			},
		},
		{
			name: "missing membership during gameplay",
			frames: []string{
				`{"version":1,"type":"error","error":{"code":"mission_not_found"}}`,
			},
			playing: true, wantErr: true,
		},
		{
			name: "unexpected rejection during cleanup",
			frames: []string{
				`{"version":1,"type":"error","error":{"code":"rate_limited"}}`,
			},
			wantErr: true,
		},
		{
			name: "foreign cleanup",
			frames: []string{
				`{"version":1,"type":"mission","mission":{"run_id":"foreign","lifecycle":"cleanup"}}`,
			},
			wantErr: true,
		},
		{
			name: "disconnect without cleanup",
			frames: []string{
				`{"version":1,"type":"error","error":{"code":"mission_not_found"}}`,
			},
			wantErr: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				conn, err := websocket.Accept(w, r, nil)
				if err != nil {
					t.Error(err)
					return
				}
				defer func() { _ = conn.CloseNow() }()
				for _, frame := range tc.frames {
					if err := conn.Write(r.Context(), websocket.MessageText, []byte(frame)); err != nil {
						return
					}
				}
				_ = conn.Close(websocket.StatusNormalClosure, "fixture complete")
			}))
			defer server.Close()
			conn, response, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(server.URL, "http"), nil)
			if response != nil && response.Body != nil {
				_ = response.Body.Close()
			}
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = conn.CloseNow() }()
			c := &client{conn: conn}
			if tc.playing {
				_, err = readGroupState(ctx, c, missions.Definition{})
			} else {
				err = waitGroupCleanup(ctx, c, "team")
			}
			if (err != nil) != tc.wantErr {
				t.Fatalf("terminal ordering error: %v", err)
			}
		})
	}
}

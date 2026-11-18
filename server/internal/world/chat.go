package world

import "context"

// ChatAudience is a copy of the current authoritative zone membership.
type ChatAudience struct {
	ZoneID     string
	Characters []string
}

// SocialAudience validates the exact subscription, including house transfers.
func (w *World) SocialAudience(ctx context.Context, sub *Subscription) (*ChatAudience, error) {
	r := w.request(command{ctx: ctx, kind: "chat_audience", sub: sub})
	return r.audience, r.err
}

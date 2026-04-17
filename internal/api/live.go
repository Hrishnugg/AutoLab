package api

import (
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/Hrishnugg/AutoLab/internal/live"
)

var wsUpgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return isAllowedLiveOrigin(r.Header.Get("Origin"))
	},
}

func (h *Handler) LiveWebSocket(w http.ResponseWriter, r *http.Request) {
	if h.live == nil {
		http.Error(w, "live broker not configured", http.StatusServiceUnavailable)
		return
	}
	if !isAllowedLiveOrigin(r.Header.Get("Origin")) {
		http.Error(w, "forbidden origin", http.StatusForbidden)
		return
	}

	conn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	conn.EnableWriteCompression(true)
	conn.SetReadLimit(64 << 10)
	conn.SetReadDeadline(time.Now().Add(45 * time.Second))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(45 * time.Second))
	})

	_, events, unsubscribe := h.live.Subscribe()
	defer unsubscribe()

	var writeMu sync.Mutex
	if err := writeWSJSON(conn, &writeMu, live.HelloMessage{
		Type:   "hello",
		At:     time.Now().UTC(),
		Topics: live.SupportedTopics(),
	}); err != nil {
		return
	}

	subscriptionUpdates := make(chan live.Subscription, 1)
	readDone := make(chan struct{})

	go func() {
		defer close(readDone)
		for {
			var message live.SubscribeMessage
			if err := conn.ReadJSON(&message); err != nil {
				return
			}
			if strings.TrimSpace(message.Type) != "subscribe" {
				continue
			}

			subscription := live.NewSubscription(message.Topics, message.Refs)
			select {
			case subscriptionUpdates <- subscription:
			default:
				select {
				case <-subscriptionUpdates:
				default:
				}
				subscriptionUpdates <- subscription
			}
		}
	}()

	currentSubscription := live.NewSubscription(nil, nil)
	pingTicker := time.NewTicker(15 * time.Second)
	defer pingTicker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-readDone:
			return
		case subscription := <-subscriptionUpdates:
			currentSubscription = subscription
		case event, ok := <-events:
			if !ok {
				return
			}
			if !currentSubscription.Matches(event) {
				continue
			}
			if err := writeWSJSON(conn, &writeMu, event); err != nil {
				return
			}
		case <-pingTicker.C:
			if err := writeWSPing(conn, &writeMu); err != nil {
				return
			}
		}
	}
}

func writeWSJSON(conn *websocket.Conn, writeMu *sync.Mutex, payload any) error {
	writeMu.Lock()
	defer writeMu.Unlock()

	if err := conn.SetWriteDeadline(time.Now().Add(10 * time.Second)); err != nil {
		return err
	}
	return conn.WriteJSON(payload)
}

func writeWSPing(conn *websocket.Conn, writeMu *sync.Mutex) error {
	writeMu.Lock()
	defer writeMu.Unlock()

	return conn.WriteControl(
		websocket.PingMessage,
		[]byte("ping"),
		time.Now().Add(10*time.Second),
	)
}

func isAllowedLiveOrigin(origin string) bool {
	if strings.TrimSpace(origin) == "" {
		return false
	}

	parsed, err := url.Parse(origin)
	if err != nil {
		return false
	}

	host := strings.Trim(parsed.Hostname(), "[]")
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

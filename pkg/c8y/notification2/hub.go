package notification2

import "strings"

const (
	// SourceWildcard is the source pattern which matches every source.
	SourceWildcard = "*"
	// ActionWildcard is the action pattern which matches every action.
	ActionWildcard = "*"
)

// hub maintains the set of active subscriptions and broadcasts messages to the clients.
type hub struct {
	// Registered clients.
	clients map[*ClientSubscription]bool

	// Inbound messages from the clients.
	broadcast chan Message

	// Register requests from the clients.
	register chan *ClientSubscription

	// Unregister requests from clients by channel name.
	unregister chan *ClientSubscription
}

func newHub() *hub {
	return &hub{
		broadcast:  make(chan Message),
		register:   make(chan *ClientSubscription),
		unregister: make(chan *ClientSubscription),
		clients:    make(map[*ClientSubscription]bool),
	}
}

// run dispatches messages until done is closed.
func (h *hub) run(done <-chan struct{}) {
	for {
		select {
		case <-done:
			return
		case client := <-h.register:
			h.clients[client] = true
		case subscription := <-h.unregister:
			// Delete clients with the same channel pattern
			for client := range h.clients {
				if subscription.Pattern == SourceWildcard || subscription.Pattern == client.Pattern {
					delete(h.clients, client)
				}
			}
		case message := <-h.broadcast:
			for client := range h.clients {
				matchesPattern := client.Pattern == "" || client.Pattern == SourceWildcard || strings.Contains(message.Description, client.Pattern)
				matchesAction := client.Action == "" || client.Action != "" && (client.Action == ActionWildcard || strings.Contains(message.Action, client.Action))

				if matchesPattern && matchesAction {
					select {
					case client.Out <- message:
					case <-done:
						return
					}
				}
			}
		}
	}
}

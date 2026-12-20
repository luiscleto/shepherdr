package server

import "net/http"

const ticketEditPath = ticketsPath + "edit"

// ticketEditRequest changes a task the person created. A part that is left out
// stays as it is, and empty details clear them.
type ticketEditRequest struct {
	Number int     `json:"number"`
	Title  *string `json:"title"`
	// Text is the details, as for a new ticket.
	Text *string `json:"text"`
}

// ticketEdit changes a task's title and details, and answers as ticketChange does.
func (s *Server) ticketEdit() http.HandlerFunc {
	valid := func(body ticketEditRequest) bool { return body.Number >= 1 && (body.Title != nil || body.Text != nil) }
	return personChange(s, valid, func(writer http.ResponseWriter, request *http.Request, body ticketEditRequest) error {
		return withCommitAuthority(request, func() error {
			_, err := s.tickets.Person().Edit(body.Number, body.Title, body.Text)
			s.writeTicket(writer, body.Number, err)
			return nil
		})
	})
}

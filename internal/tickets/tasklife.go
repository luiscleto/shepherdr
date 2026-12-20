package tickets

import "strings"

// askReview makes the caller's Started task For you. The answer goes to the
// caller, whoever created the task.
func (a Agent) askReview(t *Ticket, question Question) error {
	switch {
	case !question.Review:
		return refuse(WrongState, "#%d is a task, not a question; ask for its review with --review, or add a comment", t.Number)
	case question.Title != nil || question.Options != nil:
		return refuse(Invalid, "the review of a task takes only --body, which says what to look at; leave out --title and --option")
	case !a.assignee(t):
		return refuse(NotAllowed, "only the terminal #%d is assigned to can ask for its review", t.Number)
	case t.State == ForYou:
		return refuse(WrongState, "#%d already waits for the person's review; to ask with another text, take it back first with shepherdr ticket start %d", t.Number, t.Number)
	}
	if err := unfinished(t); err != nil {
		return err
	}
	if t.State != Started {
		return refuse(WrongState, "#%d is %s. Start it before you ask for a review", t.Number, t.State.Label())
	}
	if err := a.unanswered(); err != nil {
		return err
	}
	asking := Asking{By: a.who, At: now()}
	if question.Body != nil {
		asking.Text = *question.Body
	}
	t.Review, t.Answer = &asking, nil
	t.Revision++
	t.move(ForYou, Entry{Who: a.who, What: ReviewAsked})
	return nil
}

// Pause says the caller keeps its Started task but isn't working on it now.
func (a Agent) Pause(number int) (Ticket, error) {
	return a.addTo(number, func(t *Ticket) error {
		if err := a.own(t, "pause it"); err != nil {
			return err
		}
		switch {
		case t.Kind != Task:
			return refuse(WrongState, "#%d is a question, and only a task can be paused", number)
		case t.State == Paused:
			return nil
		case t.State == ForYou:
			return refuse(WrongState, "#%d is waiting for the person's answer", number)
		case t.State != Started:
			return refuse(WrongState, "#%d is %s, and only a Started task can be paused", number, t.State.Label())
		}
		t.move(Paused, Entry{Who: a.who, What: PausedIt})
		return nil
	})
}

// Edit changes the title or details of a task the caller created. What is nil
// stays.
func (a Agent) Edit(number int, task Question) (Ticket, error) {
	task, err := task.Check()
	if err != nil {
		return Ticket{}, err
	}
	if task.Review || task.Options != nil || task.Project != nil {
		return Ticket{}, refuse(Invalid, "only a task's title and details can be edited")
	}
	return a.addTo(number, func(t *Ticket) error {
		switch {
		case t.Kind != Task:
			return refuse(WrongState, "#%d is a question; change your own with shepherdr ticket ask %d", number, number)
		case !t.AskedBy.is(a.who):
			return refuse(NotAllowed, "only the terminal that created #%d can edit it", number)
		}
		if err := unfinished(t); err != nil {
			return err
		}
		if !t.edit(a.who, task.Title, task.Body) {
			return refuse(Invalid, "nothing in #%d changed; give a new --title or --body", number)
		}
		return nil
	})
}

// Edit changes the title or details of a task the person created. What is nil
// stays. An agent's task is shown as that agent's words, so the person can't
// change it.
func (p Person) Edit(number int, title, body *string) (Ticket, error) {
	if title != nil {
		line, err := checkLine("the title", *title, maxTitle)
		if err != nil {
			return Ticket{}, err
		}
		title = &line
	}
	if body != nil {
		text, err := personText("the details", *body)
		if err != nil {
			return Ticket{}, err
		}
		body = &text
	}
	return p.store.change(number, func(t *Ticket) error {
		if t.Kind != Task || t.AskedBy.Kind != ThePerson {
			return refuse(NotAllowed, "you can only edit a task you created")
		}
		if err := unfinished(t); err != nil {
			return err
		}
		t.edit(person, title, body)
		return nil
	})
}

// edit reports whether anything changed.
func (t *Ticket) edit(who Who, title, body *string) bool {
	var parts []string
	if title != nil && *title != t.Title {
		t.Title = *title
		parts = append(parts, "title")
	}
	if body != nil && *body != t.Body {
		t.Body = *body
		parts = append(parts, "body")
	}
	if len(parts) == 0 {
		return false
	}
	t.Revision++
	t.add(Entry{Who: who, What: TaskChanged, Text: strings.Join(parts, ", ")})
	return true
}

package herdr

// SetState puts a Home in place as if it had been read. Only recorders have it.
func (p *Projector) SetState(state State) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.state = state
}

package synth

// ADSR is an envelope: it rises to 1 in Attack seconds, falls to Sustain
// in Decay, holds while the note is held, and falls to 0 in Release.
type ADSR struct {
	Attack, Decay, Sustain, Release float64
}

func (v *Voice) adsr() ADSR { return ADSR{v.Attack, v.Decay, v.Sustain, v.Release} }

// envelope is the volume of a note of v, t seconds after its start, held
// for gate seconds.
func envelope(v *Voice, t, gate float64) float64 { return v.adsr().level(t, gate) }

// monoEnvelope is the volume of a note that starts at level from instead
// of silence: the attack rises from there, so a note that cuts another
// does not click.
func monoEnvelope(v Voice, t, gate, from float64) float64 {
	return v.adsr().legato(t, gate, from)
}

// level is the envelope t seconds after the start of a note held for gate.
func (e ADSR) level(t, gate float64) float64 {
	if t < gate {
		return e.held(t)
	}
	r := t - gate
	if r >= e.Release {
		return 0
	}
	return e.held(gate) * (1 - r/e.Release)
}

// held is the envelope while the note is held.
func (e ADSR) held(t float64) float64 {
	if t < e.Attack {
		return t / e.Attack
	}
	t -= e.Attack
	if t < e.Decay {
		return 1 - (1-e.Sustain)*t/e.Decay
	}
	return e.Sustain
}

// legato is level for a note that starts where the envelope was, from.
func (e ADSR) legato(t, gate, from float64) float64 {
	held := func(t float64) float64 {
		if t < e.Attack {
			return from + (1-from)*t/e.Attack
		}
		return e.held(t)
	}
	if t < gate {
		return held(t)
	}
	rel := t - gate
	if rel >= e.Release {
		return 0
	}
	return held(gate) * (1 - rel/e.Release)
}

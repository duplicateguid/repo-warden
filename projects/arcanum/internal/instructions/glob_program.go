package instructions

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// A glob is matched by a small program of its own, run over all the ways the
// glob can match side by side, and not by the regexp package: every step the
// program takes is counted and paid for, where a regular expression's work for
// a byte of text depends on the expression and cannot be seen. A glob like
// "*" followed by a hundred "?" so costs what it takes, and another costs
// little.

type globOp uint8

const (
	// opRune matches one given character, opSegment any but a slash, opAny any
	// but a line break, and opSet one of a set.
	opRune globOp = iota
	opSegment
	opAny
	opSet
	// opSplit goes on at the next instruction and at another one, opJump at
	// another one only, and opMatch is the end of the glob.
	opSplit
	opJump
	opMatch
)

type globInst struct {
	op  globOp
	r   rune
	to  int
	set *runeSet
}

// runeSet is the "[...]" of a glob: pairs of first and last characters.
type runeSet struct {
	negated bool
	ranges  []rune
}

func (s *runeSet) has(r rune) bool {
	for i := 0; i+1 < len(s.ranges); i += 2 {
		if s.ranges[i] <= r && r <= s.ranges[i+1] {
			return !s.negated
		}
	}
	return s.negated
}

// globProgram matches a slash-separated relative path: "**" spans directories,
// "*" and "?" stay within one, "{a,b}" is either, braces without a comma are
// themselves and "[...]" is one of a set.
type globProgram struct {
	insts []globInst
	// now and next are the instructions reached before and after a character.
	// on holds, for each instruction, the turn in which it was last reached,
	// which keeps it from being followed twice in a turn. They are kept
	// between matches, so that a match takes no memory.
	now, next []int
	on        []int
	turn      int
}

type globCompiler struct {
	pattern string
	insts   []globInst
	// literal holds where the braces are that stand for themselves.
	literal map[int]bool
}

// openBrace is a "{" of a glob that is not closed yet.
type openBrace struct {
	at    int
	comma bool
}

// literalBraces finds the pairs of braces with no comma between them, as in
// "app/{id}/page.tsx". Those are not alternatives: a shell and the tools that
// expand braces leave them as they are.
func literalBraces(pattern string) map[int]bool {
	var open []openBrace
	literal := map[int]bool{}
	for i := 0; i < len(pattern); i++ {
		switch pattern[i] {
		case '[':
			// What is in a set is not a brace or a comma of the glob.
			if end := strings.IndexByte(pattern[i:], ']'); end > 1 {
				i += end
			}
		case '{':
			open = append(open, openBrace{at: i})
		case ',':
			if n := len(open); n > 0 {
				open[n-1].comma = true
			}
		case '}':
			open = closeBrace(open, i, literal)
		}
	}
	return literal
}

// closeBrace takes off the brace that the one at i closes, and notes both as
// literal if no comma was between them.
func closeBrace(open []openBrace, i int, literal map[int]bool) []openBrace {
	n := len(open)
	if n == 0 {
		return open
	}
	if last := open[n-1]; !last.comma {
		literal[last.at], literal[i] = true, true
	}
	return open[:n-1]
}

// compileGlob fails for a glob that is malformed, or that it cannot be sure to
// read as the tools do.
func compileGlob(pattern string) (*globProgram, bool) {
	if !utf8.ValidString(pattern) || !plainGlob(pattern) {
		return nil, false
	}
	c := &globCompiler{pattern: pattern, literal: literalBraces(pattern)}
	if end, ok := c.sequence(0, false); !ok || end != len(pattern) {
		return nil, false
	}
	c.emit(globInst{op: opMatch})
	n := len(c.insts)
	return &globProgram{insts: c.insts, now: make([]int, 0, n), next: make([]int, 0, n), on: make([]int, n)}, true
}

// plainGlob reports that the glob has none of the syntax that some tools read
// and this program does not: an escape with a backslash, a group like "@(a|b)",
// and a range in braces like "{1..3}".
func plainGlob(pattern string) bool {
	if strings.Contains(pattern, `\`) {
		return false
	}
	for i := 1; i < len(pattern); i++ {
		if pattern[i] == '(' && strings.IndexByte("@+!?*", pattern[i-1]) >= 0 {
			return false
		}
	}
	open := strings.IndexByte(pattern, '{')
	return open < 0 || !strings.Contains(pattern[open:], "..")
}

func (c *globCompiler) emit(inst globInst) int {
	c.insts = append(c.insts, inst)
	return len(c.insts) - 1
}

// sequence compiles the glob from i to its end or, inside braces, to the comma
// or the brace that ends an alternative. It returns where it stopped.
func (c *globCompiler) sequence(i int, braced bool) (int, bool) {
	for i < len(c.pattern) {
		ok := true
		switch ch := c.pattern[i]; {
		case ch == '*':
			i += c.stars(i)
		case ch == '?':
			c.emit(globInst{op: opSegment})
			i++
		case ch == '[':
			i, ok = c.set(i)
		case ch == '{' && !c.literal[i]:
			i, ok = c.alternatives(i + 1)
		case ch == '}' && !c.literal[i] || ch == ',' && braced:
			return i, braced
		default:
			r, size := utf8.DecodeRuneInString(c.pattern[i:])
			c.emit(globInst{op: opRune, r: r})
			i += size
		}
		if !ok {
			return i, false
		}
	}
	return i, !braced
}

// loop compiles "any number of" the characters that op matches.
func (c *globCompiler) loop(op globOp) {
	split := c.emit(globInst{op: opSplit})
	c.emit(globInst{op: op})
	c.emit(globInst{op: opJump, to: split})
	c.insts[split].to = len(c.insts)
}

// stars compiles the stars at i, and says how many bytes of the glob they are.
func (c *globCompiler) stars(i int) int {
	rest := c.pattern[i:]
	if !strings.HasPrefix(rest, matchAll) {
		c.loop(opSegment)
		return 1
	}
	wholeSegment := i == 0 || c.pattern[i-1] == '/'
	switch {
	case wholeSegment && strings.HasPrefix(rest, matchAll+"/"):
		// Any directories, or none.
		skip := c.emit(globInst{op: opSplit})
		c.loop(opAny)
		c.emit(globInst{op: opRune, r: '/'})
		c.insts[skip].to = len(c.insts)
		return len(matchAll) + 1
	case wholeSegment && len(rest) == len(matchAll):
		c.loop(opAny)
	default:
		c.loop(opSegment)
	}
	return len(matchAll)
}

// alternatives compiles the "a,b}" at i, and returns where the glob goes on.
func (c *globCompiler) alternatives(i int) (int, bool) {
	var exits []int
	for {
		split := c.emit(globInst{op: opSplit})
		end, ok := c.sequence(i, true)
		if !ok || end >= len(c.pattern) {
			return end, false
		}
		i = end + 1
		if c.pattern[end] == '}' {
			// The last alternative has no other after it.
			c.insts[split] = globInst{op: opJump, to: split + 1}
			break
		}
		exits = append(exits, c.emit(globInst{op: opJump}))
		c.insts[split].to = len(c.insts)
	}
	for _, exit := range exits {
		c.insts[exit].to = len(c.insts)
	}
	return i, true
}

// set compiles the "[...]" at i. A "[" that is never closed is an ordinary
// character. It fails for a set that the tools may read otherwise: an empty
// one, one with a "[" in it, or a range that runs backwards.
func (c *globCompiler) set(i int) (int, bool) {
	end := strings.IndexByte(c.pattern[i:], ']')
	if end < 2 {
		c.emit(globInst{op: opRune, r: '['})
		return i + 1, true
	}
	body := []rune(c.pattern[i+1 : i+end])
	set := &runeSet{}
	if body[0] == '!' || body[0] == '^' {
		set.negated, body = true, body[1:]
	}
	for k := 0; k < len(body); k++ {
		first, last := body[k], body[k]
		if k+2 < len(body) && body[k+1] == '-' {
			last = body[k+2]
			k += 2
		}
		if first == '[' || last == '[' || last < first {
			return i, false
		}
		set.ranges = append(set.ranges, first, last)
	}
	c.emit(globInst{op: opSet, set: set})
	return i + end + 1, len(set.ranges) > 0
}

// add puts the instruction at pc among those reached next, following the
// splits and jumps from it. It returns how many instructions it went through.
func (p *globProgram) add(pc int) (steps int) {
	for p.on[pc] != p.turn {
		p.on[pc] = p.turn
		steps++
		switch inst := p.insts[pc]; inst.op {
		case opJump:
			pc = inst.to
		case opSplit:
			steps += p.add(pc + 1)
			pc = inst.to
		case opRune, opSegment, opAny, opSet, opMatch:
			p.next = append(p.next, pc)
			return steps
		}
	}
	return steps
}

// swap makes the instructions reached next the current ones, and begins a
// turn.
func (p *globProgram) swap() {
	p.now, p.next = p.next, p.now[:0]
	p.turn++
}

// accepts reports whether the instruction takes the character.
func (inst globInst) accepts(r rune) bool {
	switch inst.op {
	case opRune:
		return r == inst.r
	case opSegment:
		return r != '/'
	case opAny:
		return r != '\n'
	case opSet:
		return inst.set.has(r)
	case opSplit, opJump, opMatch:
	}
	return false
}

// take gives the character to the current instructions, and makes those
// reached from the ones that take it the current ones. It returns how many
// instructions and members of sets it went through.
func (p *globProgram) take(r rune) (steps int) {
	for _, pc := range p.now {
		inst := p.insts[pc]
		if inst.op == opSet {
			// A set is gone through to see whether it has the character.
			steps += len(inst.set.ranges)
		}
		if inst.accepts(r) {
			steps += p.add(pc + 1)
		}
	}
	p.swap()
	return steps
}

// run takes the characters of path. m pays for every instruction gone through,
// a character at a time; told is false once it cannot. The instructions then
// reached are in p.now: none if nothing that starts with path can match.
func (p *globProgram) run(m *meter, path string) (told bool) {
	p.next = p.next[:0]
	p.turn++
	steps := p.add(0)
	p.swap()
	for _, r := range path {
		if !m.spend(1 + (steps+len(p.now))/globStepShare) {
			return false
		}
		steps = p.take(r)
		if len(p.now) == 0 {
			return true
		}
	}
	return m.spend(1 + steps/globStepShare)
}

// match reports whether the glob matches the whole of path. told is false if m
// ran out, when the answer is not known.
func (p *globProgram) match(m *meter, path string) (matched, told bool) {
	if !p.run(m, path) {
		return false, false
	}
	return slices.ContainsFunc(p.now, p.ends), true
}

// reaches reports whether the glob could match a path that goes on from dir,
// which ends with a slash or is empty.
func (p *globProgram) reaches(m *meter, dir string) (reached, told bool) {
	if !p.run(m, dir) {
		return false, false
	}
	return slices.ContainsFunc(p.now, func(pc int) bool { return !p.ends(pc) }), true
}

// ends reports that the instruction at pc is the end of the glob.
func (p *globProgram) ends(pc int) bool { return p.insts[pc].op == opMatch }

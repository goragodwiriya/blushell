package main

import (
	"errors"
	"sync"
	"time"
)

// Prompt is one round of keyboard-interactive questions from a server,
// such as a one-time code after the key or password. A round without
// questions only carries a message, such as "push sent to your phone".
type Prompt struct {
	ID          int
	Host        string // user@host:port of the server that asks
	Name        string
	Instruction string
	Questions   []Question
	Sudo        bool // sudo's password for root access, not the login
}

type Question struct {
	Text string
	Echo bool // false: hide the answer, like a password
}

var (
	errDeclined   = errors.New("ยกเลิกการยืนยันตัวตนแล้ว")
	errUnanswered = errors.New("ไม่ได้ตอบคำถามของเซิร์ฟเวอร์ภายในเวลาที่กำหนด ลองเชื่อมต่อใหม่")
)

// promptWait bounds how long a login waits for the user: the server keeps
// its own login grace time (OpenSSH: two minutes) and gives up first.
var promptWait = 3 * time.Minute

// prompts carries the server's questions to the window as blu:prompt
// events and the answers back through Answer. blu:prompt-end closes a
// question that is no longer waited for.
type prompts struct {
	mu      sync.Mutex
	next    int
	waiting map[int]chan []string
	emit    func(name string, data any) // nil without a window: questions are declined
}

func (q *prompts) attach(emit func(name string, data any)) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.emit = emit
}

func (q *prompts) ask(p Prompt) ([]string, error) {
	q.mu.Lock()
	emit := q.emit
	if emit == nil {
		q.mu.Unlock()
		if len(p.Questions) == 0 {
			return nil, nil
		}
		return nil, errDeclined
	}
	if len(p.Questions) == 0 {
		q.mu.Unlock()
		if p.Name != "" || p.Instruction != "" {
			emit("blu:prompt", p)
		}
		return nil, nil
	}
	q.next++
	p.ID = q.next
	answer := make(chan []string, 1)
	if q.waiting == nil {
		q.waiting = make(map[int]chan []string)
	}
	q.waiting[p.ID] = answer
	q.mu.Unlock()
	emit("blu:prompt", p)
	timer := time.NewTimer(promptWait)
	defer timer.Stop()
	select {
	case answers := <-answer:
		if answers == nil {
			return nil, errDeclined
		}
		if len(answers) != len(p.Questions) {
			return nil, errors.New("จำนวนคำตอบไม่ตรงกับคำถามของเซิร์ฟเวอร์")
		}
		return answers, nil
	case <-timer.C:
		if q.take(p.ID) != nil {
			emit("blu:prompt-end", p.ID)
		}
		return nil, errUnanswered
	}
}

func (q *prompts) take(id int) chan []string {
	q.mu.Lock()
	defer q.mu.Unlock()
	answer := q.waiting[id]
	delete(q.waiting, id)
	return answer
}

// decline ends every waiting question, as when the workspace disconnects.
func (q *prompts) decline() {
	q.mu.Lock()
	defer q.mu.Unlock()
	for id, answer := range q.waiting {
		answer <- nil
		if q.emit != nil {
			q.emit("blu:prompt-end", id)
		}
	}
	clear(q.waiting)
}

// Answer returns the user's answers to question round id, in order; ok
// false declines the round and so the login. False means the round no
// longer waits, because it timed out or the workspace disconnected.
func (d *Desktop) Answer(id int, answers []string, ok bool) bool {
	answer := d.prompts.take(id)
	if answer == nil {
		return false
	}
	if !ok {
		answers = nil
	} else if answers == nil {
		answers = []string{}
	}
	answer <- answers
	return true
}

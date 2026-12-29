//go:build acceptance

// Command standin plays the Agent Programs the acceptance tests of Agent Wake need. It is copied under the usual name
// of each program (claude, codex, opencode, junie, agy) and never talks to a model: its turns begin and end when it is
// woken, typed to, or told so by the test.
//
// At every turn moment it calls what the real program calls: Claude Code the hooks of the settings file it was started
// with, the others "cajex inbox --hook <protocol>" and "cajex agent report-session --hook <protocol>" with the event on
// standard input. What the hooks print is what "the agent sees".
//
// It keeps a folder of its own below $WAKE_SHARED ("run-<pid>"): args, token, state.json (rewritten at every change, so
// a test can read it also while the program is frozen) and the socket "ctl" the test sends orders to.
package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/google/uuid"
	"golang.org/x/term"
)

// Turn is one turn of the agent: what began it and everything its hooks showed it.
type Turn struct {
	// Cause is "task", "wake", "typed" or "order" (the test's).
	Cause string   `json:"cause"`
	Seen  []string `json:"seen"`
	Ended bool     `json:"ended"`
}

// State is what the test reads of the program.
type State struct {
	Working bool     `json:"working"`
	Turns   []Turn   `json:"turns"`
	Wakes   []string `json:"wakes"`
	// Disturbed are wakes that arrived in the middle of a turn.
	Disturbed []string `json:"disturbed"`
	Typed     string   `json:"typed"`
	// Problems are hook commands that failed, to explain a test that goes wrong.
	Problems []string `json:"problems"`
	// Refused is every hand-out the program did not take.
	Refused []string `json:"refused,omitempty"`
}

// Order is what a test (or the stand-in's own helper commands) tells the program to do.
type Order struct {
	// Do is "finish", "begin", "ignore", "refuse", "show", "exit" or, from a helper command, "wake".
	Do    string `json:"do"`
	Count int    `json:"count,omitempty"`
	Text  string `json:"text,omitempty"`
}

// Answer is how the order ended.
type Answer struct {
	Continued bool   `json:"continued"`
	Problem   string `json:"problem,omitempty"`
}

// hookRun is one command run for the program; hookResult is how it ended.
type hookRun struct {
	Arguments []string `json:"arguments"`
	Input     string   `json:"input"`
}

type hookResult struct {
	Code   int    `json:"code"`
	Stdout string `json:"stdout"`
	Stderr string `json:"stderr"`
}

// serverRequest is what Codex's private server is asked.
type serverRequest struct {
	Register string   `json:"register,omitempty"`
	Hook     *hookRun `json:"hook,omitempty"`
	Thread   string   `json:"thread,omitempty"`
	Message  string   `json:"message,omitempty"`
}

// connection is how a running Antigravity session is reached, as it writes it to its connection file.
type connection struct {
	PID       int    `json:"pid"`
	HTTPPort  int    `json:"httpPort"`
	CSRFToken string `json:"csrfToken"`
}

// sent is what "agy agentapi send-message" passes to the session.
type sent struct {
	Token     string   `json:"token"`
	Arguments []string `json:"arguments"`
}

var versions = map[string]string{
	"claude": "2.1.357 (Claude Code)", "codex": "codex-cli 0.150.0", "opencode": "2.3.2", "agy": "1.6.3", "junie": "26.12.2",
}

func main() {
	name, arguments := filepath.Base(os.Args[0]), os.Args[1:]
	options := arguments
	if end := slices.Index(arguments, "--"); end >= 0 {
		options = arguments[:end]
	}
	switch {
	case slices.Contains(options, "--version"):
		fmt.Println(versions[name])
	case name == "codex" && slices.Contains(options, "app-server"):
		exitOn(serveCodex(strings.TrimPrefix(valueAfter(options, "--listen"), "unix://")))
	case name == "codex" && slices.Contains(options, "queue"):
		exitOn(queueCodex(options))
	case name == "agy" && slices.Contains(options, "agentapi"):
		exitOn(sendToAntigravity(options))
	case script() != "":
		os.Exit(runScript(script(), arguments))
	case !term.IsTerminal(int(os.Stdin.Fd())):
		// a question (models, usage, ...) this stand-in has no answer to
		fmt.Fprintln(os.Stderr, "not supported")
		os.Exit(1)
	default:
		exitOn(runSession(name, arguments))
	}
}

// script is the shell script this program is to run instead of a session: the file "<this program>.script".
func script() string {
	own, err := os.Executable()
	if err != nil {
		return ""
	}
	content, err := os.ReadFile(own + ".script") // #nosec G304 -- written by the test beside this program
	if err != nil {
		return ""
	}
	return string(content)
}

// runScript runs the script beneath this program, as a program runs its hooks. The script sees what Codex is given with
// or without a private server: "--remote <socket>" is left out.
func runScript(script string, arguments []string) int {
	own, err := os.Executable()
	exitOn(err)
	if i := slices.Index(arguments, "--remote"); i >= 0 && i+1 < len(arguments) {
		arguments = slices.Delete(slices.Clone(arguments), i, i+2)
	}
	shell := exec.Command("/bin/sh", append([]string{"-c", script, own}, arguments...)...) // #nosec G204 -- the test's own script
	shell.Stdin, shell.Stdout, shell.Stderr = os.Stdin, os.Stdout, os.Stderr
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT)
	exitOn(shell.Start())
	go func() {
		for received := range signals {
			_ = shell.Process.Signal(received)
		}
	}()
	_ = shell.Wait()
	return shell.ProcessState.ExitCode()
}

func exitOn(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func valueAfter(arguments []string, option string) string {
	for i, argument := range arguments {
		if argument == option && i+1 < len(arguments) {
			return arguments[i+1]
		}
		if value, ok := strings.CutPrefix(argument, option+"="); ok {
			return value
		}
	}
	return ""
}

// ---- the session -------------------------------------------------------------------------------------

type session struct {
	name     string
	run      string
	id       string
	resumed  bool
	settings string
	cajex    string
	// server is the socket of Codex's private server; empty without one.
	server string

	// moment is held from the beginning of a turn moment until its hooks have ended.
	moment sync.Mutex

	mu        sync.Mutex
	state     State
	changing  bool // a turn is just beginning or ending
	continued bool // the last end of a turn was held back by a hook
	ignore    int
	refuse    int // how many of the next hand-outs OpenCode does not take into the conversation
	waiting   bool
	children  map[*exec.Cmd]struct{}
	leftovers []string
}

func runSession(name string, arguments []string) error {
	shared := os.Getenv("WAKE_SHARED")
	if shared == "" {
		return errors.New("WAKE_SHARED is not set")
	}
	cajex, err := os.ReadFile(filepath.Join(shared, "cajex")) // #nosec G304 G703 -- the test's own folder
	if err != nil {
		return err
	}
	s := &session{
		name: name, run: filepath.Join(shared, "run-"+strconv.Itoa(os.Getpid())), cajex: string(cajex),
		settings: valueAfter(arguments, "--settings"), server: strings.TrimPrefix(valueAfter(arguments, "--remote"), "unix://"),
		children: map[*exec.Cmd]struct{}{},
	}
	s.id, s.resumed = conversationOf(name, arguments)
	if err := os.MkdirAll(s.run, 0o700); err != nil {
		return err
	}
	if err := errors.Join(
		os.WriteFile(filepath.Join(s.run, "args"), []byte(strings.Join(arguments, "\n")), 0o600),
		os.WriteFile(filepath.Join(s.run, "token"), []byte(os.Getenv("CAJEX_AGENT_TOKEN")), 0o600),
	); err != nil {
		return err
	}
	previous, err := term.MakeRaw(int(os.Stdin.Fd()))
	if err != nil {
		return err
	}
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT)
	orders, err := net.Listen("unix", filepath.Join(s.run, "ctl"))
	if err != nil {
		return err
	}
	s.change(func() {})
	fmt.Printf("%s is here\r\n", name)

	ended := make(chan struct{}, 1)
	if err := s.connect(); err != nil {
		return err
	}
	go s.readTerminal()
	s.started()
	if strings.Contains(strings.Join(arguments, "\n"), "TASK") {
		s.begin("task")
	}
	go accept(orders, func(c net.Conn) { s.obey(c, ended) })
	if err := os.WriteFile(filepath.Join(s.run, "ready"), nil, 0o600); err != nil {
		return err
	}

	select {
	case <-signals:
	case <-ended:
	}
	_ = term.Restore(int(os.Stdin.Fd()), previous)
	s.mu.Lock()
	defer s.mu.Unlock()
	for child := range s.children {
		_ = child.Process.Kill()
	}
	for _, file := range s.leftovers {
		_ = os.Remove(file)
	}
	return nil
}

var uuidForm = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

// conversationOf is the conversation the program was told to work in, or a new one, and whether it goes on with it.
func conversationOf(name string, arguments []string) (id string, resumed bool) {
	switch name {
	case "claude":
		if id = valueAfter(arguments, "--resume"); id != "" {
			return id, true
		}
		if id = valueAfter(arguments, "--session-id"); id != "" {
			return id, false
		}
	case "agy":
		if id = valueAfter(arguments, "--conversation"); id != "" {
			return id, true
		}
	case "opencode":
		if id = valueAfter(arguments, "--session"); id != "" {
			return id, true
		}
		return "ses_" + strings.ToUpper(strings.ReplaceAll(uuid.NewString(), "-", ""))[:26], false
	case "codex":
		if slices.Contains(arguments, "resume") {
			if at := slices.IndexFunc(arguments, uuidForm.MatchString); at >= 0 {
				return arguments[at], true
			}
		}
	}
	return uuid.NewString(), false
}

// change alters the state and writes it down for the test.
func (s *session) change(alter func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	alter()
	content, err := json.Marshal(s.state)
	if err != nil {
		panic(err)
	}
	next := filepath.Join(s.run, ".state")
	if err := os.WriteFile(next, content, 0o600); err == nil {
		_ = os.Rename(next, filepath.Join(s.run, "state.json"))
	}
}

func (s *session) problem(what string) {
	s.change(func() { s.state.Problems = append(s.state.Problems, what) })
}

// readTerminal takes what is typed: Enter begins a turn unless one is under way, as a prompt does; Esc ends the turn.
func (s *session) readTerminal() {
	chunk := make([]byte, 1024)
	for {
		n, err := os.Stdin.Read(chunk)
		if n > 0 {
			text := string(chunk[:n])
			s.change(func() { s.state.Typed += text })
			if text == "\x1b" {
				go s.interrupted()
			}
			if strings.ContainsAny(text, "\r\n") {
				go s.begin("typed")
			}
		}
		if err != nil {
			return
		}
	}
}

func accept(listener net.Listener, handle func(net.Conn)) {
	for {
		c, err := listener.Accept()
		if err != nil {
			return
		}
		go func() {
			defer func() { _ = c.Close() }()
			handle(c)
		}()
	}
}

func (s *session) obey(c net.Conn, ended chan<- struct{}) {
	var order Order
	if json.NewDecoder(c).Decode(&order) != nil {
		return
	}
	answer := Answer{}
	switch order.Do {
	case "begin":
		s.begin("order")
	case "finish":
		answer = s.finish()
	case "ignore":
		s.mu.Lock()
		s.ignore = order.Count
		s.mu.Unlock()
	case "refuse":
		s.mu.Lock()
		s.refuse = order.Count
		s.mu.Unlock()
	case "show":
		fmt.Print(strings.ReplaceAll(order.Text, "\n", "\r\n") + "\r\n")
	case "wake":
		go s.wake(order.Text)
	case "exit":
		// The answer goes out first: once the session has ended, nothing is left to send it.
		defer func() { ended <- struct{}{} }()
	default:
		answer.Problem = "unknown order " + order.Do
	}
	_ = json.NewEncoder(c).Encode(answer)
}

// ---- turns ---------------------------------------------------------------------------------------------

func (s *session) started() {
	s.moment.Lock()
	defer s.moment.Unlock()
	source := "startup"
	if s.resumed {
		source = "resume"
	}
	switch s.name {
	case "claude":
		s.claudeHooks("SessionStart", source, map[string]any{"source": source})
	case "codex":
		s.report(map[string]any{"hook_event_name": "SessionStart", "source": source, "session_id": s.id})
		s.inbox(map[string]any{"hook_event_name": "SessionStart", "source": source, "session_id": s.id})
	case "agy":
		s.report(map[string]any{"hookEventName": "SessionStart", "conversationId": s.id})
		s.inbox(map[string]any{"hookEventName": "SessionStart", "conversationId": s.id})
	case "opencode":
		s.report(map[string]any{"sessionID": s.id})
		s.inbox(map[string]any{"type": "session.created", "sessionID": s.id})
		s.waitInLine()
	}
}

// begin begins a turn unless one is under way.
func (s *session) begin(cause string) {
	s.moment.Lock()
	defer s.moment.Unlock()
	s.mu.Lock()
	working := s.state.Working
	s.mu.Unlock()
	if working {
		return
	}
	s.change(func() {
		s.changing, s.continued = true, false
		s.state.Working = true
		s.state.Turns = append(s.state.Turns, Turn{Cause: cause, Seen: []string{}})
	})
	s.see(s.turnBegan())
	s.change(func() { s.changing = false })
}

// see adds what a hook showed to the turn under way.
func (s *session) see(text string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	s.change(func() {
		turn := &s.state.Turns[len(s.state.Turns)-1]
		turn.Seen = append(turn.Seen, text)
	})
}

func (s *session) turnBegan() string {
	switch s.name {
	case "claude":
		return s.claudeHooks("UserPromptSubmit", "", map[string]any{"prompt": "go on"}).text()
	case "codex":
		return s.inbox(map[string]any{"hook_event_name": "UserPromptSubmit", "session_id": s.id, "prompt": "go on"}).text()
	case "agy":
		s.report(map[string]any{"hookEventName": "PreInvocation", "invocationNum": 0, "conversationId": s.id})
		return s.inbox(map[string]any{"hookEventName": "PreInvocation", "invocationNum": 0, "conversationId": s.id}).text()
	case "opencode":
		return s.taken(s.inbox(map[string]any{"type": "session.execution.started", "sessionID": s.id})).text()
	}
	return ""
}

// taken is what of a hand-out OpenCode takes into the conversation: nothing when the test had it refuse, which its
// plugin then tells Cajex.
func (s *session) taken(handedOut hookResult) hookResult {
	if strings.TrimSpace(handedOut.Stdout) == "" {
		return handedOut
	}
	s.mu.Lock()
	refused := s.refuse > 0
	if refused {
		s.refuse--
	}
	s.mu.Unlock()
	if !refused {
		return handedOut
	}
	if told := s.inbox(map[string]any{"type": "cajex.handout.refused", "sessionID": s.id}); told.Stdout != "" {
		s.problem("telling of a refused hand-out printed: " + told.Stdout)
	}
	s.change(func() { s.state.Refused = append(s.state.Refused, handedOut.Stdout) })
	return hookResult{}
}

// finish is the agent having done its work: its hooks may show it more, and then it goes on.
func (s *session) finish() Answer {
	s.moment.Lock()
	defer s.moment.Unlock()
	s.mu.Lock()
	working, again := s.state.Working, s.continued
	s.changing = true
	s.mu.Unlock()
	if !working {
		s.change(func() { s.changing = false })
		return Answer{Problem: "no turn is under way"}
	}
	var shown hookResult
	switch s.name {
	case "claude":
		shown = s.claudeHooks("Stop", "", map[string]any{"stop_hook_active": again})
	case "codex":
		shown = s.inbox(map[string]any{"hook_event_name": "Stop", "session_id": s.id, "stop_hook_active": again})
	case "agy":
		shown = s.inbox(map[string]any{"hookEventName": "Stop", "conversationId": s.id, "continuationActive": again})
	case "opencode":
		shown = s.taken(s.inbox(map[string]any{"type": "session.execution.succeeded", "sessionID": s.id}))
	}
	goesOn := shown.goesOn(s.name)
	if goesOn {
		s.see(shown.text())
	}
	s.change(func() {
		s.changing, s.continued, s.state.Working = false, goesOn, goesOn
		if !goesOn {
			s.state.Turns[len(s.state.Turns)-1].Ended = true
		}
	})
	if goesOn && s.name == "opencode" {
		// what the plugin puts in is a new execution of the same session
		s.see(s.turnBegan())
	}
	if s.name == "opencode" {
		s.waitInLine()
	}
	return Answer{Continued: goesOn}
}

// interrupted is the Developer ending the turn under way with Esc. Antigravity runs no hook then.
func (s *session) interrupted() {
	s.moment.Lock()
	defer s.moment.Unlock()
	s.mu.Lock()
	working := s.state.Working
	s.changing = working
	s.mu.Unlock()
	if !working {
		return
	}
	switch s.name {
	case "claude":
		s.claudeHooks("Interrupt", "", map[string]any{})
	case "codex":
		s.inbox(map[string]any{"hook_event_name": "Interrupt", "session_id": s.id})
	case "opencode":
		s.inbox(map[string]any{"type": "session.execution.interrupted", "sessionID": s.id})
	}
	s.change(func() {
		s.changing, s.continued, s.state.Working = false, false, false
		s.state.Turns[len(s.state.Turns)-1].Ended = true
	})
	if s.name == "opencode" {
		s.waitInLine()
	}
}

// wake is the program being woken from outside: an idle one begins a turn, unless the test had it ignore wakes.
func (s *session) wake(text string) {
	ignored := false
	s.change(func() {
		s.state.Wakes = append(s.state.Wakes, text)
		if s.state.Working && !s.changing {
			s.state.Disturbed = append(s.state.Disturbed, text)
		}
		if s.ignore > 0 {
			s.ignore--
			ignored = true
		}
	})
	if !ignored {
		s.begin("wake")
	}
	if s.name == "opencode" {
		s.waitInLine()
	}
}

// goesOn reports whether what the hook answered at the end of a turn keeps the program going.
func (r hookResult) goesOn(program string) bool {
	if program == "opencode" {
		return r.Code == 0 && strings.TrimSpace(r.Stdout) != ""
	}
	var verdict struct {
		Decision string `json:"decision"`
	}
	_ = json.Unmarshal([]byte(r.Stdout), &verdict)
	return verdict.Decision == map[string]string{"claude": "block", "codex": "block", "agy": "continue"}[program]
}

// text is what the agent sees of the output: the texts inside a JSON answer, else the output itself.
func (r hookResult) text() string {
	var answer any
	if json.Unmarshal([]byte(r.Stdout), &answer) != nil {
		return r.Stdout
	}
	texts := []string{}
	var collect func(value any)
	collect = func(value any) {
		switch v := value.(type) {
		case string:
			texts = append(texts, v)
		case []any:
			for _, item := range v {
				collect(item)
			}
		case map[string]any:
			for key, item := range v {
				if key != "decision" {
					collect(item)
				}
			}
		}
	}
	collect(answer)
	return strings.Join(texts, "\n")
}

// ---- hooks -------------------------------------------------------------------------------------------------

func (s *session) inbox(event map[string]any) hookResult {
	return s.cajexHook([]string{"inbox", "--hook", s.protocol()}, event)
}

func (s *session) report(event map[string]any) {
	s.cajexHook([]string{"agent", "report-session", "--hook", s.protocol()}, event)
}

func (s *session) protocol() string {
	if s.name == "agy" {
		return "antigravity"
	}
	return s.name
}

func (s *session) cajexHook(arguments []string, event map[string]any) hookResult {
	input, err := json.Marshal(event)
	if err != nil {
		panic(err)
	}
	hook := hookRun{Arguments: append([]string{s.cajex}, arguments...), Input: string(input)}
	var result hookResult
	if s.server == "" {
		result = s.runHook(hook)
	} else if err := askServer(s.server, serverRequest{Hook: &hook}, &result); err != nil {
		result = hookResult{Code: -1, Stderr: err.Error()}
	}
	if result.Code != 0 {
		s.problem(fmt.Sprintf("%v ended with %d: %s", arguments, result.Code, result.Stderr))
	}
	return result
}

// runHook runs a command beneath this process and waits for it.
func (s *session) runHook(hook hookRun) hookResult {
	cmd := exec.Command(hook.Arguments[0], hook.Arguments[1:]...) // #nosec G204 -- the hook commands Cajex gave
	cmd.Stdin = strings.NewReader(hook.Input)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Start(); err != nil {
		return hookResult{Code: -1, Stderr: err.Error()}
	}
	s.mu.Lock()
	s.children[cmd] = struct{}{}
	s.mu.Unlock()
	_ = cmd.Wait()
	s.mu.Lock()
	delete(s.children, cmd)
	s.mu.Unlock()
	return hookResult{Code: cmd.ProcessState.ExitCode(), Stdout: stdout.String(), Stderr: stderr.String()}
}

// claudeHooks runs the event's hooks of the settings file as Claude Code does: one with asyncRewake runs beside the
// session, and wakes it when it ends with exit code 2.
func (s *session) claudeHooks(event, source string, details map[string]any) hookResult {
	var settings struct {
		Hooks map[string][]struct {
			Matcher string `json:"matcher"`
			Hooks   []struct {
				Command     string `json:"command"`
				AsyncRewake bool   `json:"asyncRewake"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	content, err := os.ReadFile(s.settings)
	if err == nil {
		err = json.Unmarshal(content, &settings)
	}
	if err != nil {
		s.problem("the settings file: " + err.Error())
		return hookResult{}
	}
	details["hook_event_name"], details["session_id"] = event, s.id
	input, err := json.Marshal(details)
	if err != nil {
		panic(err)
	}
	merged := hookResult{}
	for _, group := range settings.Hooks[event] {
		if source != "" && group.Matcher != "" && group.Matcher != "*" && !regexp.MustCompile("^(?:"+group.Matcher+")$").MatchString(source) {
			continue
		}
		for _, hook := range group.Hooks {
			run := hookRun{Arguments: []string{"/bin/sh", "-c", hook.Command}, Input: string(input)}
			if hook.AsyncRewake {
				go func() {
					if result := s.runHook(run); result.Code == 2 {
						s.wake(result.Stderr)
					} else if result.Code != 0 {
						s.problem(fmt.Sprintf("the waiter ended with %d: %s", result.Code, result.Stderr))
					}
				}()
				continue
			}
			result := s.runHook(run)
			if result.Code != 0 {
				s.problem(fmt.Sprintf("%s hook ended with %d: %s", event, result.Code, result.Stderr))
			}
			if strings.TrimSpace(result.Stdout) != "" {
				merged = result
			}
		}
	}
	return merged
}

// waitInLine keeps one waiter of the OpenCode plugin running; what it prints wakes the session.
func (s *session) waitInLine() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.waiting {
		return
	}
	s.waiting = true
	go func() {
		result := s.runHook(hookRun{Arguments: []string{s.cajex, "inbox", "--wait", "--hook", "opencode"}, Input: "{}"})
		s.mu.Lock()
		s.waiting = false
		s.mu.Unlock()
		switch {
		case result.Code != 0:
			s.problem(fmt.Sprintf("the waiter ended with %d: %s", result.Code, result.Stderr))
		case strings.TrimSpace(result.Stdout) != "":
			s.wake(result.Stdout)
		}
	}()
}

// ---- being reached from outside ----------------------------------------------------------------------------

// connect opens what the program can be reached by: Antigravity's connection file, Codex's private server.
func (s *session) connect() error {
	switch {
	case s.name == "agy":
		return s.openAntigravity()
	case s.name == "codex" && s.server != "":
		deadline := time.Now().Add(10 * time.Second)
		for {
			err := askServer(s.server, serverRequest{Register: filepath.Join(s.run, "ctl"), Thread: s.id}, &struct{}{})
			if err == nil || time.Now().After(deadline) {
				return err
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	return nil
}

func (s *session) openAntigravity() error {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	secret := make([]byte, 16)
	if _, err := rand.Read(secret); err != nil {
		return err
	}
	address, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		return errors.New("the listener has no TCP address")
	}
	token := hex.EncodeToString(secret)
	content, err := json.Marshal(connection{PID: os.Getpid(), HTTPPort: address.Port, CSRFToken: token})
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	beside, err := connectionsFolder()
	if err != nil {
		return err
	}
	name := "cli_" + strconv.Itoa(address.Port) + ".json"
	folder := filepath.Join(home, ".gemini", "antigravity-cli", "daemon")
	for _, place := range []string{folder, beside} {
		if err := os.MkdirAll(place, 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(place, name), content, 0o600); err != nil {
			return err
		}
		s.leftovers = append(s.leftovers, filepath.Join(place, name))
	}
	go accept(listener, func(c net.Conn) {
		var message sent
		if json.NewDecoder(c).Decode(&message) != nil {
			return
		}
		switch {
		case message.Token != token:
			s.problem("a message with a wrong token")
		case !slices.ContainsFunc(message.Arguments, func(a string) bool { return strings.Contains(a, s.id) }):
			s.problem(fmt.Sprintf("a message for another conversation: %q", message.Arguments))
		default:
			// the text is the longest argument; the others are the sub-command, options and the conversation
			text := slices.MaxFunc(message.Arguments, func(a, b string) int { return len(a) - len(b) })
			go s.wake(text)
		}
		_, _ = io.WriteString(c, "{}\n")
	})
	return nil
}

// connectionsFolder is where every session notes its connection beside the programs, so that "agy agentapi" can tell
// which session its environment names, whatever the variables are called.
func connectionsFolder() (string, error) {
	program, err := os.Executable()
	return filepath.Join(filepath.Dir(program), "connections"), err
}

// sendToAntigravity is "agy agentapi send-message": address and token come from the environment. As the real one, it
// reports success also for a conversation nobody knows.
func sendToAntigravity(arguments []string) error {
	folder, err := connectionsFolder()
	if err != nil {
		return err
	}
	files, err := filepath.Glob(filepath.Join(folder, "cli_*.json"))
	if err != nil {
		return err
	}
	given := func(value string) bool {
		return slices.ContainsFunc(os.Environ(), func(kv string) bool {
			_, held, _ := strings.Cut(kv, "=")
			return strings.Contains(held, value)
		})
	}
	for _, file := range files {
		var to connection
		content, err := os.ReadFile(file) // #nosec G304 -- a file of the stand-ins
		if err != nil || json.Unmarshal(content, &to) != nil {
			continue
		}
		if !given(strconv.Itoa(to.HTTPPort)) || !given(to.CSRFToken) {
			continue
		}
		if slices.ContainsFunc(arguments, func(a string) bool { return strings.Contains(a, to.CSRFToken) }) {
			return errors.New("the token must not be an argument")
		}
		c, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(to.HTTPPort)), 5*time.Second)
		if err != nil {
			return err
		}
		return ask(c, sent{Token: to.CSRFToken, Arguments: arguments}, &struct{}{})
	}
	return errors.New("the environment names no running session")
}

// serveCodex is "codex app-server --listen unix://<socket>": it runs the session's hooks beneath itself and passes
// queued messages to the session's screen.
func serveCodex(socket string) error {
	listener, err := net.Listen("unix", socket)
	if err != nil {
		return err
	}
	runner := &session{children: map[*exec.Cmd]struct{}{}}
	var mu sync.Mutex
	registered := serverRequest{}
	go accept(listener, func(c net.Conn) {
		var request serverRequest
		if json.NewDecoder(c).Decode(&request) != nil {
			return
		}
		switch {
		case request.Register != "":
			mu.Lock()
			registered = request
			mu.Unlock()
			_ = json.NewEncoder(c).Encode(struct{}{})
		case request.Hook != nil:
			_ = json.NewEncoder(c).Encode(runner.runHook(*request.Hook))
		default:
			mu.Lock()
			screen := registered
			mu.Unlock()
			if screen.Thread == "" || screen.Thread != request.Thread {
				_ = json.NewEncoder(c).Encode(Answer{Problem: "no such thread"})
				return
			}
			answer := Answer{}
			if err := askServer(screen.Register, Order{Do: "wake", Text: request.Message}, &answer); err != nil {
				answer.Problem = err.Error()
			}
			_ = json.NewEncoder(c).Encode(answer)
		}
	})
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT)
	<-signals
	return listener.Close()
}

// queueCodex is "codex queue --remote unix://<socket> --thread <id> --message <text>".
func queueCodex(arguments []string) error {
	answer := Answer{}
	err := askServer(strings.TrimPrefix(valueAfter(arguments, "--remote"), "unix://"), serverRequest{
		Thread: valueAfter(arguments, "--thread"), Message: valueAfter(arguments, "--message"),
	}, &answer)
	if err == nil && answer.Problem != "" {
		return errors.New(answer.Problem)
	}
	return err
}

func askServer(socket string, question, answer any) error {
	c, err := net.DialTimeout("unix", socket, 5*time.Second)
	if err != nil {
		return err
	}
	return ask(c, question, answer)
}

// ask sends one question over the connection, reads the answer and closes it.
func ask(c net.Conn, question, answer any) error {
	defer func() { _ = c.Close() }()
	if err := json.NewEncoder(c).Encode(question); err != nil {
		return err
	}
	return json.NewDecoder(c).Decode(answer)
}

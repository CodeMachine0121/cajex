package terminals

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/mock"

	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/tuitest"
	"github.com/CodeMachine0121/cajex/tui/window"
)

// TestTerminalsPage_Golden holds the drawn page byte for byte. How to rewrite the files: see tuitest.AssertGolden.
func TestTerminalsPage_Golden(t *testing.T) {
	const width, height = 100, 20
	main := ShellDto{ShellID: "sh-1", ProjectID: "p1", Name: "main", WorkingDirectory: "/home/dev/alpha"}
	second := ShellDto{ShellID: "sh-2", ProjectID: "p1", Name: "main (2)", WorkingDirectory: "/home/dev/alpha"}
	third := ShellDto{ShellID: "sh-3", ProjectID: "p1", Name: "日本語", WorkingDirectory: "/srv/beta"}
	exited := second
	exited.Exited = true
	nested := tabOf("tab-1", splitOf(SplitSideBySide, leafOf("sh-1"), splitOf(SplitStacked, leafOf("sh-2"), leafOf("sh-3"))))
	nestedLeft := tabOf("tab-1", splitOf(SplitSideBySide, splitOf(SplitStacked, leafOf("sh-1"), leafOf("sh-2")), leafOf("sh-3")))
	stacked := tabOf("tab-1", splitOf(SplitStacked, splitOf(SplitSideBySide, leafOf("sh-1"), leafOf("sh-2")), leafOf("sh-3")))
	tabs := []TerminalTabVo{tabOf("tab-1", leafOf("sh-1")), tabOf("tab-2", leafOf("sh-2"))}
	press := func(names ...string) func(*TerminalsPage) {
		return func(terminals *TerminalsPage) {
			for _, name := range names {
				settle(terminals, terminals.HandleKey(tuitest.Key(name)))
			}
		}
	}
	openChooser := func(terminals *TerminalsPage) {
		settle(terminals, terminals.HandleKey(tea.KeyPressMsg{Code: 't', Mod: tea.ModCtrl}))
	}
	tests := []struct {
		name          string
		width, height int
		shells        []ShellDto
		tabs          []TerminalTabVo
		arrange       func(*TerminalsPage)
	}{
		{"empty", width, height, nil, nil, press()},
		{"one-tab", width, height, []ShellDto{main}, nil, press()},
		{"one-tab-typing", width, height, []ShellDto{main}, nil, press("enter")},
		{"two-tabs-second-exited", width, height, []ShellDto{main, exited}, tabs, press("]")},
		{"narrow-with-reminder-only", 80, height, []ShellDto{main, exited}, tabs, press("enter")},
		{"narrow-cut", 30, height, []ShellDto{main, exited}, tabs, press("enter")},
		{"split-nested", width, height, []ShellDto{main, second, third}, []TerminalTabVo{nested}, press()},
		{"split-nested-typing", width, height, []ShellDto{main, second, third}, []TerminalTabVo{nested}, press("l", "enter")},
		{"split-nested-left", width, height, []ShellDto{main, second, third}, []TerminalTabVo{nestedLeft}, press()},
		{"split-stacked", width, height, []ShellDto{main, exited, third}, []TerminalTabVo{stacked}, press("j")},
		{"split-tiny", 7, 6, []ShellDto{main, second, third}, []TerminalTabVo{nested}, press()},
		{"scrolled-back", width, height, []ShellDto{main}, nil, func(terminals *TerminalsPage) {
			settle(terminals, terminals.HandleWheel(tea.MouseWheelMsg{Button: tea.MouseWheelUp, X: 5, Y: 8}))
		}},
		{"chooser", width, height, []ShellDto{main}, nil, openChooser},
		{"chooser-second-row", width, height, []ShellDto{main}, nil, func(terminals *TerminalsPage) {
			openChooser(terminals)
			press("down")(terminals)
		}},
		{"chooser-narrow", 40, height, []ShellDto{main}, nil, openChooser},
		{"rename", width, height, []ShellDto{main}, nil, press("n")},
		{"rename-narrow", 20, height, []ShellDto{main}, nil, press("n")},
		{"rows-0", width, 0, []ShellDto{main}, nil, press()},
		{"rows-2", width, 2, []ShellDto{main}, nil, press()},
		{"rows-3-empty", width, 3, nil, nil, press()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			proxy := new(MockShellProxy)
			proxy.On("ListShells", mock.Anything, "p1").Return(tt.shells, tt.tabs, nil)
			proxy.On("ResizeShell", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()
			for _, shell := range tt.shells {
				proxy.On("StreamShellOutput", mock.Anything, shell.ShellID, mock.Anything).Run(func(args mock.Arguments) {
					args.Get(2).(func([]byte))([]byte("\x1b[32m" + shell.ShellID + "\x1b[0m" + taggedLines))
					if !shell.Exited {
						<-args.Get(0).(context.Context).Done()
					}
				}).Return(nil).Maybe()
			}
			current := window.NewWindowDomain()
			current.Apply(window.WindowSnapshotDto{
				ProjectID: "p1", Projects: []window.ProjectDto{{ProjectID: "p1", Name: "alpha", RootPath: "/home/dev/alpha", Open: true}},
				Worktrees: []window.WorktreeDto{{WorktreeID: "w1", OwnerName: "auth-worker", Branch: "cajex/auth", CheckoutPath: "/home/dev/alpha/.worktrees/w1"}},
			})
			terminals := NewTerminalsPage(proxy, current, "/home/dev")
			t.Cleanup(terminals.Close)
			settle(terminals, terminals.Update(tea.WindowSizeMsg{Width: tt.width, Height: tt.height}))
			settle(terminals, terminals.Show(page.TargetVo{}))
			settle(terminals, terminals.Update(page.SnapshotChangedMsg{}))

			tt.arrange(terminals)

			tuitest.AssertGolden(t, tt.name, terminals.View(tt.width, tt.height))
		})
	}
}

// taggedLines is more output than a screen of the tests is high.
const taggedLines = "\r\n01\r\n02\r\n03\r\n04\r\n05\r\n06\r\n07\r\n08\r\n09\r\n10\r\n11\r\n12\r\n13\r\n14\r\n15\r\n16\r\n17\r\n18\r\n19\r\n20\r\n21\r\n22"

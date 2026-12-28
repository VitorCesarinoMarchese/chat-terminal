# Alice (left) and Bob (right), each in the real client.
Output demo.gif
Set Shell bash
Set FontSize 16
Set Width 1500
Set Height 620
Set Padding 10
Set TypingSpeed 45ms
Set Framerate 20

Hide
Type "export TUI_DB_PATH=$(mktemp -d)/state.db; tmux -L demo -f /dev/null new-session -d chat-terminal \; set -g status off \; set -g escape-time 0 \; split-window -h chat-terminal \; select-pane -L \; attach"
Enter
Sleep 2s
Show

# Both register.
Type "r"
Sleep 400ms
Type "alice"
Tab
Type "password123"
Tab
Type "password123"
Tab
Enter
Sleep 700ms
Ctrl+B
Type "o"
Type "r"
Sleep 400ms
Type "bob"
Tab
Type "password123"
Tab
Type "password123"
Tab
Enter
Sleep 700ms

# Alice sends a friend request.
Ctrl+B
Type "o"
Type "a"
Sleep 400ms
Type "bob"
Tab
Enter
Sleep 1200ms
Tab
Enter
Sleep 400ms

# Bob accepts it and opens the chat.
Ctrl+B
Type "o"
Type "r"
Sleep 1200ms
Enter
Sleep 800ms
Type "q"
Sleep 400ms
Type "c"
Sleep 700ms
Enter
Sleep 700ms

# Alice opens it too.
Ctrl+B
Type "o"
Type "c"
Sleep 700ms
Enter
Sleep 900ms
Type "hi bob!"
Enter
Sleep 1s
Ctrl+B
Type "o"
Type "hey alice, live from another terminal"
Enter
Sleep 1500ms

# Alice leaves, Bob keeps writing.
Ctrl+B
Type "o"
Escape
Sleep 700ms
Ctrl+B
Type "o"
Type "you will see this when you come back"
Enter
Sleep 1s

# Alice comes back to the full history.
Ctrl+B
Type "o"
Enter
Sleep 3500ms

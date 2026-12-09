# Record the kvx demo:  make demo  (needs vhs, ttyd and ffmpeg)
# Everything shown is fake data from internal/azure/fake.go.

Output assets/demo.gif

Set Shell zsh
Set FontSize 16
Set Width 1200
Set Height 640
Set Padding 12
Set Theme "Catppuccin Mocha"
Set TypingSpeed 60ms

Hide
Type "clear" Enter
Show

Type "kvx --demo" Sleep 400ms Enter
Sleep 2s

# Pick a subscription.
Down Sleep 600ms
Up Sleep 600ms
Enter Sleep 1.5s

# Open a vault, then move to its secrets.
Tab Sleep 1.5s

# Fuzzy-find a secret.
Type "/" Sleep 500ms
Type "dbc" Sleep 1.5s
Enter Sleep 800ms
Escape Sleep 800ms

# Look at the detail pane and reveal the value.
Tab Sleep 1s
Type "v" Sleep 2.5s

# Copy it to the clipboard over OSC 52.
Type "c" Sleep 2s

# Re-mask, then look at the version history.
Type "v" Sleep 1.2s
Type "H" Sleep 2.5s
Down Sleep 1s
Enter Sleep 2.5s

Type "q" Sleep 1s

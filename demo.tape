# Record the kvx demo:  make demo  (needs vhs, ttyd and ffmpeg)
# Everything shown is fake data from internal/azure/fake.go.

Output assets/demo.gif

Set Shell zsh
Set FontSize 16
Set Width 1300
Set Height 620
Set Padding 12
Set Theme "Catppuccin Mocha"
Set TypingSpeed 70ms

Hide
Type "clear" Enter
Show

Type "kvx --demo --subscription contoso-dev" Sleep 400ms Enter
Sleep 2s

# Browse a vault and fuzzy-find a secret.
Tab Sleep 1.2s
Type "/" Sleep 400ms
Type "dbc" Sleep 1.5s
Enter Sleep 600ms

# Reveal it: too wide for the pane, so it opens full width on one line,
# ready to select and copy.
Tab Sleep 1s
Type "v" Sleep 3s
Escape Sleep 1s

# Find a secret across every vault in the subscription.
Type "F" Sleep 1.5s
Type "key" Sleep 2s
Enter Sleep 600ms
Enter Sleep 2.5s

# Version history of the selected secret.
Type "H" Sleep 2.5s
Escape Sleep 800ms

Type "q" Sleep 1s
